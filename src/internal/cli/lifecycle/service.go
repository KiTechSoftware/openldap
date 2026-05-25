package lifecycle

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
)

// ---------- Public Entrypoint ----------

func Service(ctx context.Context, action string, jsonOutput bool, isContainer bool, daemon bool) *LifecycleReport {
	start := time.Now()
	report := startReport("service:" + action)
	log.InfoCtx(ctx, "Handling service action: %s (isContainer=%v)", action, isContainer)

	if daemon {
		handleDaemonMode(ctx, action, report)
		report.SetDuration(start)
		return report
	}

	if isContainer {
		handleContainerMode(ctx, action, report)
		report.SetDuration(start)
		return report
	}

	handleSystemMode(ctx, action, report)

	report.SetDuration(start)
	return report
}

// ---------- Daemon Mode ----------

func handleDaemonMode(ctx context.Context, action string, report *LifecycleReport) {
	switch action {
	case "start":
		daemonStart(ctx, report)
	case "stop":
		containerStop(ctx, report)
	case "restart":
		daemonRestart(ctx, report)
	default:
		report.Fail(fmt.Sprintf("unsupported action: %s", action), nil)
	}
}

func daemonStart(ctx context.Context, report *LifecycleReport) {
	manualStart(ctx, report, true)
}

func daemonRestart(ctx context.Context, report *LifecycleReport) {
	containerStop(ctx, report)
	stopFailed := !report.Success
	time.Sleep(1 * time.Second)
	containerStart(ctx, report)
	if report.Success {
		report.SuccessMsg("slapd restarted successfully (container mode)")
	} else if !stopFailed {
		report.Fail("failed to restart slapd", nil)
	}
}

// ---------- Container Mode ----------

func handleContainerMode(ctx context.Context, action string, report *LifecycleReport) {
	switch action {
	case "status":
		containerStatus(ctx, report)
	case "start":
		containerStart(ctx, report)
	case "stop":
		containerStop(ctx, report)
	case "restart":
		containerRestart(ctx, report)
	default:
		report.Fail(fmt.Sprintf("unsupported action: %s", action), nil)
	}
}

func containerStatus(ctx context.Context, report *LifecycleReport) {
	if err := lifecycleLdapIsActive(ctx); err != nil {
		report.Fail("slapd not running", err)
	} else {
		report.SuccessMsg("slapd is active")
	}
}

func containerStart(ctx context.Context, report *LifecycleReport) {
	manualStart(ctx, report, false)
}

func manualStart(ctx context.Context, report *LifecycleReport, daemon bool) {
	if lifecycleLdapIsActive(ctx) == nil {
		log.InfoCtx(ctx, "slapd already running")
		report.SuccessMsg("slapd already running")
		return
	}
	env := loadLdapEnv()

	if err := lifecycleRunContext(ctx, "mkdir", "-p", "/run/slapd"); err != nil {
		report.Fail("failed to create /run/slapd directory", err)
		return
	}

	if err := lifecycleRunContext(ctx, "chown", fmt.Sprintf("%s:%s", env.User, env.Group), "/run/slapd"); err != nil {
		report.Fail("failed to change ownership of /run/slapd", err)
		return
	}

	log.InfoCtx(ctx, "Starting slapd manually (container mode)...")

	// Validate TLS setup if enabled
	if env.EnableTLS {
		if !fileExists(env.CertFile) || !fileExists(env.KeyFile) {
			msg := fmt.Sprintf("TLS is enabled but certificate or key file not found (cert=%s, key=%s)",
				env.CertFile, env.KeyFile)
			log.ErrorCtx(ctx, "%s", msg)
			report.Fail(msg, nil)
			return
		}
		if env.CAFile != "" && !fileExists(env.CAFile) {
			msg := fmt.Sprintf("TLS CA file configured but not found (ca=%s)", env.CAFile)
			log.ErrorCtx(ctx, "%s", msg)
			report.Fail(msg, nil)
			return
		}
		log.InfoCtx(ctx, "TLS enabled: cert=%s key=%s ca=%s", env.CertFile, env.KeyFile, env.CAFile)
	}

	// Build listener URLs dynamically
	listeners := fmt.Sprintf("ldap://0.0.0.0:%s ldapi:///", env.Port)
	if env.EnableTLS {
		listeners = fmt.Sprintf("%s ldaps://0.0.0.0:%s", listeners, env.LdapsPort)
	}

	var args []string
	args = append(args, "-h", listeners)
	if env.User != "" {
		args = append(args, "-u", env.User)
	}
	if env.Group != "" {
		args = append(args, "-g", env.Group)
	}
	// if env.DataDir != "" {
	// 	args = append(args, "-F", env.ConfigDir)
	// }
	// if env.LogDir != "" {
	// 	args = append(args, "-l", env.LogDir)
	// }
	if daemon {
		args = append(args, "-d", "stats")
	}

	if err := lifecycleRunContext(ctx, "/usr/sbin/slapd", args...); err != nil {
		report.Fail("failed to start slapd manually", err)
	} else {
		report.SuccessMsg("slapd started successfully (container mode)")
	}
}

func containerStop(ctx context.Context, report *LifecycleReport) {
	log.InfoCtx(ctx, "Stopping slapd manually (container mode)...")
	pidFile := "/run/slapd/slapd.pid"
	if fileExists(pidFile) {
		if err := lifecycleRunContext(ctx, "bash", "-c", "kill -TERM $(cat "+pidFile+")"); err == nil {
			if err := waitForSlapdStop(ctx, pidFile, 10*time.Second); err != nil {
				report.Fail("failed waiting for slapd to stop", err)
				return
			}
			report.SuccessMsg("slapd stopped successfully (pidfile)")
			return
		}
	}
	report.Fail("failed to stop slapd manually: /run/slapd/slapd.pid not found or invalid", nil)
}

func waitForSlapdStop(ctx context.Context, pidFile string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !fileExists(pidFile) {
			return nil
		}
		if err := lifecycleRunContext(ctx, "bash", "-c", "kill -0 $(cat "+pidFile+") >/dev/null 2>&1"); err != nil {
			_ = os.Remove(pidFile)
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("timed out waiting for slapd pidfile %s to exit", pidFile)
}

func containerRestart(ctx context.Context, report *LifecycleReport) {
	containerStop(ctx, report)
	stopFailed := !report.Success
	time.Sleep(1 * time.Second)
	containerStart(ctx, report)
	if report.Success {
		report.SuccessMsg("slapd restarted successfully (container mode)")
	} else if !stopFailed {
		report.Fail("failed to restart slapd", nil)
	}
}

// ---------- System Mode ----------

func handleSystemMode(ctx context.Context, action string, report *LifecycleReport) {
	systemctlAvailable := lifecycleCommandExists("systemctl") && fileExists("/run/systemd/system")

	if !systemctlAvailable {
		log.WarnCtx(ctx, "Systemd not available; falling back to manual container mode")
		handleContainerMode(ctx, action, report)
		return
	}

	switch action {
	case "status":
		if err := lifecycleLdapIsActive(ctx); err != nil {
			report.Fail("slapd not running", err)
		} else {
			report.SuccessMsg("slapd is active")
		}
	default:
		runSystemctl(ctx, action, report)
	}
}

func runSystemctl(ctx context.Context, action string, report *LifecycleReport) {
	log.DebugCtx(ctx, "Using systemctl for service action")
	if err := lifecycleRunContext(ctx, "systemctl", action, "slapd"); err != nil {
		report.Fail(fmt.Sprintf("Failed to run systemctl %s slapd", action), err)
	} else {
		report.SuccessMsg(fmt.Sprintf("slapd %sed successfully (systemd)", action))
	}
}

// ---------- Environment Configuration ----------

type ldapEnv struct {
	DataDir    string
	ConfigDir  string
	LogDir     string
	LdappyDir  string
	User       string
	Group      string
	Port       string
	LdapsPort  string
	DebugLevel string
	CertDir    string
	CertFile   string
	KeyFile    string
	CAFile     string
	EnableTLS  bool
}

func loadLdapEnv() ldapEnv {
	env := ldapEnv{
		DataDir:    getEnv("LDAP_DATA_DIR", "/var/lib/ldap"),
		ConfigDir:  getEnv("LDAP_CONFIG_DIR", "/etc/ldap/slapd.d"),
		LogDir:     getEnv("LDAP_LOG_DIR", "/var/log/ldap"),
		LdappyDir:  getEnv("LDAPPY_DIR", "/etc/ldappy"),
		User:       getEnv("LDAP_USER", "openldap"),
		Group:      getEnv("LDAP_GROUP", "openldap"),
		Port:       getEnv("LDAP_PORT", "389"),
		LdapsPort:  getEnv("LDAPS_PORT", "636"),
		DebugLevel: getEnv("LDAP_DEBUG_LEVEL", "0"),
		CertDir:    getEnv("LDAP_CERT_DIR", "/etc/ssl/ldap"),
	}
	env.CertFile = getEnv("LDAP_CERT_FILE", env.CertDir+"/server.crt")
	env.KeyFile = getEnv("LDAP_KEY_FILE", env.CertDir+"/server.key")
	env.CAFile = getEnv("LDAP_CA_FILE", getEnv("LDAP_TLS_CA_FILE", ""))
	env.EnableTLS = isEnvTrue("LDAP_ENABLE_TLS")
	return env
}

// ---------- Utility Functions ----------

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func isEnvTrue(key string) bool {
	val := os.Getenv(key)
	return val == "1" || val == "true" || val == "TRUE" || val == "yes" || val == "on"
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}
