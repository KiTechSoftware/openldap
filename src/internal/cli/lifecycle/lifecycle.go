package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kitechsoftware/ldappy/internal/common/config"
	"github.com/kitechsoftware/ldappy/internal/common/security"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/kitechsoftware/ldappy/internal/common/ui/text"
)

const builtInSchemaDir = "/usr/share/ldappy/schema.d"

// ---------- LifecycleReport ----------

type LifecycleReport struct {
	Action   string `json:"action"`
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	ErrorMsg string `json:"error,omitempty"`
	Duration string `json:"duration,omitempty"`
}

// ---------- Uninstall / Purge / Install / Upgrade ----------

func Uninstall(ctx context.Context, jsonOutput bool) *LifecycleReport {
	start := time.Now()
	report := startReport("uninstall")
	log.WarnCtx(ctx, "Uninstalling OpenLDAP packages while preserving data and configuration...")

	failed := false
	var lastErr error

	steps := [][]string{
		{"systemctl", "stop", "slapd"},
		{"bash", "-c", "DEBIAN_FRONTEND=noninteractive apt remove -y slapd ldap-utils"},
		{"bash", "-c", "apt autoremove -y"},
	}

	for _, cmdArgs := range steps {
		if err := lifecycleRunContext(ctx, cmdArgs[0], cmdArgs[1:]...); err != nil {
			failed = true
			lastErr = err
			log.WarnCtx(ctx, "Step failed (continuing): %v", err)
		}
	}

	if failed {
		report.SetDuration(start)
		return report.Fail("some uninstall steps failed; software may still be installed", lastErr)
	}

	report.SuccessMsg("OpenLDAP packages removed; LDAP data and configuration preserved")
	report.SetDuration(start)
	return report
}

func Purge(ctx context.Context, jsonOutput bool) *LifecycleReport {
	start := time.Now()
	report := startReport("purge")
	log.WarnCtx(ctx, "Purging any existing OpenLDAP installation...")

	failed := false
	var lastErr error

	steps := [][]string{
		{"systemctl", "stop", "slapd"},
		{"bash", "-c", "DEBIAN_FRONTEND=noninteractive apt purge -y slapd ldap-utils"},
		{"bash", "-c", "apt autoremove -y"},
		{"bash", "-c", "rm -rf /etc/ldap /var/lib/ldap /var/backups/ldappy/*"},
	}

	for _, cmdArgs := range steps {
		if err := lifecycleRunContext(ctx, cmdArgs[0], cmdArgs[1:]...); err != nil {
			failed = true
			lastErr = err
			log.WarnCtx(ctx, "Step failed (continuing): %v", err)
		}
	}

	_ = lifecycleRunContext(ctx, "bash", "-c", `echo "PURGE" | debconf-communicate slapd || true`)

	if failed {
		report.SetDuration(start)
		return report.
			Fail("some purge steps failed; system may not be clean", lastErr)
	}

	report.SuccessMsg("system cleaned and ready for fresh installation")
	report.SetDuration(start)
	return report
}

// ---------- Install ----------
func Install(ctx context.Context, cfg *config.Config, isContainer, jsonOutput bool) *LifecycleReport {
	start := time.Now()
	report := startReport("install")
	log.InfoCtx(ctx, "Installing OpenLDAP (slapd)...")

	configDir := "/etc/ldap/slapd.d"
	existedBefore := dirExists(configDir)

	if err := runStep(ctx, "apt update", "bash", "-c", "DEBIAN_FRONTEND=noninteractive apt update -y"); err != nil {
		return report.Fail("apt update failed", err)
	}

	pkgs := "slapd ldap-utils ca-certificates openssl procps"
	if isContainer {
		pkgs += " --no-install-recommends"
	}
	if err := runStep(ctx, "apt install", "bash", "-c",
		fmt.Sprintf("DEBIAN_FRONTEND=noninteractive apt install -y %s", pkgs)); err != nil {
		return report.Fail("apt install failed", err)
	}

	if !isContainer {
		log.InfoCtx(ctx, "Running initial OpenLDAP configuration (non-container environment)...")
		// If the directory didn’t exist before install, Debian just created a default config.
		// Force a proper re-init to seed ldappy's configuration.
		if !existedBefore {
			log.WarnCtx(ctx, "Detected fresh slapd installation — forcing initialization.")
		} else {
			log.InfoCtx(ctx, "Existing OpenLDAP config detected — preserving configuration.")
		}

		confReport := Init(ctx, cfg, jsonOutput, !existedBefore)
		if !confReport.Success {
			return confReport
		}

		if err := runStep(ctx, "enable/start slapd", "systemctl", "enable", "--now", "slapd"); err != nil {
			report.SetDuration(start)
			return report.Fail("failed to enable/start slapd", err)
		}
	} else {
		log.WarnCtx(ctx, "Skipping configuration — running inside container.")
	}

	runStep(ctx, "enable/start slapd", "systemctl", "enable", "--now", "slapd")

	if err := configurePasswordHashing(ctx, report); err != nil {
		log.WarnCtx(ctx, "Password hashing configuration failed: %v", err)
	}

	report.SuccessMsg("OpenLDAP installed successfully")
	report.SetDuration(start)
	return report
}

func Upgrade(ctx context.Context, jsonOutput bool) *LifecycleReport {
	start := time.Now()
	report := startReport("upgrade")
	log.InfoCtx(ctx, "Upgrading OpenLDAP packages...")

	if err := runStep(ctx, "apt update", "apt", "update"); err != nil {
		report.SetDuration(start)
		return report.Fail("apt update failed", err)
	}
	if err := runStep(ctx, "upgrade slapd/ldap-utils", "apt", "-y", "--only-upgrade", "slapd", "ldap-utils"); err != nil {
		report.SetDuration(start)
		return report.Fail("upgrade failed", err)
	}

	_ = lifecycleRunContext(ctx, "systemctl", "restart", "slapd")
	report.SuccessMsg("Upgrade complete and slapd restarted")
	report.SetDuration(start)
	return report
}

// ---------- Initialization ----------

func Init(ctx context.Context, cfg *config.Config, jsonOutput bool, force bool) *LifecycleReport {
	start := time.Now()
	report := startReport("init")
	configDir := "/etc/ldap/slapd.d"

	if !force {
		if _, err := os.Stat(configDir); err == nil {
			log.SuccessCtx(ctx, "OpenLDAP already initialized — skipping setup (%s exists)", configDir)
			report.SuccessMsg("OpenLDAP already configured, skipping initialization")
			report.SetDuration(start)
			return report
		}
	}

	log.InfoCtx(ctx, "Initializing OpenLDAP configuration...")

	// 1. Generate admin password if not provided
	if cfg.LDAP.AdminPassword == "" {
		p, err := security.GeneratePassword(16)
		if err != nil {
			return report.Fail("failed to generate admin password", err)
		}
		cfg.LDAP.AdminPassword = p
		_ = cfg.Save()
		log.WarnCtx(ctx, "Generated random LDAP admin password and saved it to the ldappy config; use --print-credentials only in trusted terminals.")
	}

	// 2. Hash admin password using the configured OpenLDAP-compatible policy.
	hashedPassword := cfg.LDAP.AdminPassword
	if cfg.Modules.PasswordHashing {
		h, err := security.HashPasswordWithPolicy(ctx, cfg.LDAP.AdminPassword, cfg.LDAP.PasswordHash, cfg.LDAP.AllowSSHAFallback)
		if err != nil {
			return report.Fail("failed to hash admin password", err)
		}
		hashedPassword = h
		log.SuccessCtx(ctx, "Admin password hashed with OpenLDAP-compatible scheme")
	}

	// 3. Run non-interactive dpkg reconfigure
	seed := fmt.Sprintf(`slapd slapd/internal/adminpw password %[1]s
slapd slapd/internal/generated_adminpw password %[1]s
slapd slapd/password1 password %[1]s
slapd slapd/password2 password %[1]s
slapd slapd/domain string %[2]s
slapd shared/organization string %[3]s
slapd slapd/backend select MDB
slapd slapd/no_configuration boolean false
`, cfg.LDAP.AdminPassword, cfg.LDAP.Domain, cfg.LDAP.Organization)

	_ = lifecycleEchoToContext(ctx, "bash", seed, "-c", "debconf-set-selections")
	if err := runStep(ctx, "dpkg-reconfigure slapd",
		"bash", "-c", "DEBIAN_FRONTEND=noninteractive dpkg-reconfigure slapd"); err != nil {
		return report.Fail("slapd reconfiguration failed", err)
	}

	reloadReport := Service(ctx, "restart", false, true, false)
	if !reloadReport.Success {
		return reloadReport
	}

	if cfg.Modules.PasswordHashing {
		if err := ensurePasswordHashScheme(ctx, cfg.LDAP.PasswordHash); err != nil {
			return report.Fail("failed to configure OpenLDAP password hash module", err)
		}
	}
	if err := ensureRequiredSchemas(ctx); err != nil {
		return report.Fail("failed to configure required OpenLDAP schemas", err)
	}
	if err := ensureRecommendedOverlays(ctx); err != nil {
		return report.Fail("failed to configure recommended OpenLDAP overlays", err)
	}

	// 4. Inject admin hash into both config & data DB
	setRootLDIF := fmt.Sprintf(`
dn: olcDatabase={1}mdb,cn=config
changetype: modify
replace: olcRootPW
olcRootPW: %s
`, hashedPassword)

	if err := lifecycleEchoToContext(ctx, "bash", setRootLDIF, "-c",
		"ldapmodify -Y EXTERNAL -H ldapi:/// >/dev/null 2>&1"); err != nil {
		log.WarnCtx(ctx, "Failed to set olcRootPW in MDB DB: %v", err)
	}

	// 5. Add base DN if missing
	baseLDIF := fmt.Sprintf(`
dn: %s
objectClass: top
objectClass: dcObject
objectClass: organization
o: %s
dc: %s
`, cfg.LDAP.BaseDN, cfg.LDAP.Organization, strings.Split(cfg.LDAP.Domain, ".")[0])

	lifecycleEchoToContext(ctx, "bash", baseLDIF, "-c",
		"ldapadd -Y EXTERNAL -H ldapi:/// >/dev/null 2>&1 || true")

	// 6. Add admin entry under base DN
	adminLDIF := fmt.Sprintf(`
dn: cn=%s,%s
objectClass: simpleSecurityObject
objectClass: organizationalRole
cn: %s
description: Directory Administrator
userPassword: %s
`, cfg.LDAP.AdminUser, cfg.LDAP.BaseDN, cfg.LDAP.AdminUser, hashedPassword)

	lifecycleEchoToContext(ctx, "bash", adminLDIF, "-c",
		"ldapadd -Y EXTERNAL -H ldapi:/// >/dev/null 2>&1 || true")

	if err := applyBootstrap(ctx, cfg); err != nil {
		return report.Fail("bootstrap schema/LDIF failed", err)
	}

	// restart slapd to apply changes
	serviceReport := Service(ctx, "restart", false, false, false)
	if !serviceReport.Success {
		log.WarnCtx(ctx, "Failed to restart slapd using init system - trying again manually")
		serviceReport = Service(ctx, "restart", false, true, false)
	}
	if !serviceReport.Success {
		return serviceReport
	}

	// 7. Verify admin credentials actually work
	passwordFile, cleanup, err := writeSecretTempFile(cfg.LDAP.AdminPassword)
	if err != nil {
		return report.Fail("admin bind verification failed", err)
	}
	defer cleanup()
	verifyCmd := fmt.Sprintf(
		"ldapwhoami -x -D 'cn=%s,%s' -y '%s' >/dev/null 2>&1",
		cfg.LDAP.AdminUser, cfg.LDAP.BaseDN, passwordFile,
	)
	if err := retry(ctx, 30, time.Second, func() error {
		return lifecycleRunContext(ctx, "bash", "-c", verifyCmd)
	}); err != nil {
		return report.Fail("admin bind verification failed", fmt.Errorf("ldapwhoami failed with provided credentials"))
	}

	log.SuccessCtx(ctx, "Verified admin bind for cn=%s,%s", cfg.LDAP.AdminUser, cfg.LDAP.BaseDN)
	cfg.Save()
	report.SuccessMsg("OpenLDAP initialized successfully")
	report.SetDuration(start)
	return report
}

func applyBootstrap(ctx context.Context, cfg *config.Config) error {
	builtInSchemaAvailable := false
	if info, err := os.Stat(builtInSchemaDir); err == nil && info.IsDir() {
		builtInSchemaAvailable = true
	}
	if !builtInSchemaAvailable && cfg.Bootstrap.SchemaDir == "" && cfg.Bootstrap.LDIFDir == "" {
		return nil
	}
	if cfg.Bootstrap.MarkerDir == "" {
		cfg.Bootstrap.MarkerDir = filepath.Join(config.ConfigDir(), "bootstrap.d")
	}
	if err := os.MkdirAll(cfg.Bootstrap.MarkerDir, 0o755); err != nil {
		return fmt.Errorf("failed to create bootstrap marker dir: %w", err)
	}
	schemaDirs := []string{}
	if builtInSchemaAvailable {
		schemaDirs = append(schemaDirs, builtInSchemaDir)
	}
	if cfg.Bootstrap.SchemaDir != "" && filepath.Clean(cfg.Bootstrap.SchemaDir) != filepath.Clean(builtInSchemaDir) {
		schemaDirs = append(schemaDirs, cfg.Bootstrap.SchemaDir)
	}
	for _, schemaDir := range schemaDirs {
		if err := applyBootstrapDir(ctx, schemaDir, cfg.Bootstrap.MarkerDir, "schema", func(path string) error {
			return lifecycleRunContext(ctx, "ldapadd", "-Y", "EXTERNAL", "-H", "ldapi:///", "-f", path)
		}); err != nil {
			return err
		}
	}
	if cfg.Bootstrap.LDIFDir != "" {
		passwordFile, cleanup, err := writeSecretTempFile(cfg.LDAP.AdminPassword)
		if err != nil {
			return err
		}
		defer cleanup()
		adminDN := fmt.Sprintf("cn=%s,%s", cfg.LDAP.AdminUser, cfg.LDAP.BaseDN)
		if err := applyBootstrapDir(ctx, cfg.Bootstrap.LDIFDir, cfg.Bootstrap.MarkerDir, "ldif", func(path string) error {
			return lifecycleRunContext(ctx, "ldapadd", "-x", "-D", adminDN, "-y", passwordFile, "-f", path)
		}); err != nil {
			return err
		}
	}
	return nil
}

func applyBootstrapDir(ctx context.Context, dir, markerDir, kind string, apply func(path string) error) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.ldif"))
	if err != nil {
		return fmt.Errorf("failed to list %s files: %w", kind, err)
	}
	sort.Strings(files)
	for _, file := range files {
		marker, err := bootstrapMarkerPath(markerDir, kind, file)
		if err != nil {
			return err
		}
		if _, err := os.Stat(marker); err == nil {
			log.InfoCtx(ctx, "Skipping already applied %s bootstrap file: %s", kind, file)
			continue
		}
		log.InfoCtx(ctx, "Applying %s bootstrap file: %s", kind, file)
		if err := apply(file); err != nil {
			return fmt.Errorf("failed to apply %s bootstrap file %s: %w", kind, file, err)
		}
		if err := os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
			return fmt.Errorf("failed to write bootstrap marker: %w", err)
		}
	}
	return nil
}

var markerUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func bootstrapMarkerPath(markerDir, kind, file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	name := markerUnsafe.ReplaceAllString(filepath.Base(file), "_")
	return filepath.Join(markerDir, fmt.Sprintf("%s-%s-%s.applied", kind, name, hex.EncodeToString(sum[:])[:16])), nil
}

func writeSecretTempFile(secret string) (string, func(), error) {
	f, err := os.CreateTemp("", "ldappy-secret-*")
	if err != nil {
		return "", nil, err
	}
	path := f.Name()
	cleanup := func() { _ = os.Remove(path) }
	if err := os.Chmod(path, 0o600); err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, err
	}
	if _, err := f.WriteString(secret); err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func ensurePasswordHashScheme(ctx context.Context, scheme string) error {
	if scheme != "{SSHA512}" && scheme != "{SHA512}" {
		return nil
	}
	loadLDIF := `
dn: cn=module{0},cn=config
changetype: modify
add: olcModuleLoad
olcModuleLoad: pw-sha2.la
`
	_ = lifecycleEchoToContext(ctx, "bash", loadLDIF, "-c",
		"ldapmodify -Q -Y EXTERNAL -H ldapi:/// >/dev/null 2>&1 || true")

	return nil
}

func ensureRequiredSchemas(ctx context.Context) error {
	required := []struct {
		name string
		path string
	}{
		{name: "core", path: "/etc/ldap/schema/core.ldif"},
		{name: "cosine", path: "/etc/ldap/schema/cosine.ldif"},
		{name: "inetorgperson", path: "/etc/ldap/schema/inetorgperson.ldif"},
		{name: "nis", path: "/etc/ldap/schema/nis.ldif"},
	}

	for _, schema := range required {
		if schemaConfigExists(ctx, schema.name) {
			continue
		}
		if _, err := os.Stat(schema.path); err != nil {
			return fmt.Errorf("required schema %s is unavailable at %s: %w", schema.name, schema.path, err)
		}
		log.InfoCtx(ctx, "Applying required schema: %s", schema.name)
		if err := lifecycleRunContext(ctx, "ldapadd", "-Q", "-Y", "EXTERNAL", "-H", "ldapi:///", "-f", schema.path); err != nil {
			return fmt.Errorf("failed to apply schema %s: %w", schema.name, err)
		}
	}
	return nil
}

func schemaConfigExists(ctx context.Context, name string) bool {
	query := fmt.Sprintf("ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b cn=schema,cn=config -LLL '(cn=*%s*)' dn | grep '^dn:' >/dev/null", name)
	return lifecycleRunContext(ctx, "bash", "-c", query) == nil
}

func ensureRecommendedOverlays(ctx context.Context) error {
	for _, module := range []string{"memberof.la", "refint.la", "ppolicy.la"} {
		if err := loadModule(ctx, module); err != nil {
			return err
		}
	}

	overlays := []struct {
		name string
		ldif string
	}{
		{
			name: "memberof",
			ldif: `
dn: olcOverlay=memberof,olcDatabase={1}mdb,cn=config
objectClass: olcOverlayConfig
objectClass: olcMemberOf
olcOverlay: memberof
olcMemberOfDangling: ignore
olcMemberOfRefInt: TRUE
olcMemberOfGroupOC: groupOfNames
olcMemberOfMemberAD: member
olcMemberOfMemberOfAD: memberOf
`,
		},
		{
			name: "refint",
			ldif: `
dn: olcOverlay=refint,olcDatabase={1}mdb,cn=config
objectClass: olcOverlayConfig
objectClass: olcRefintConfig
olcOverlay: refint
olcRefintAttribute: member
olcRefintAttribute: manager
olcRefintAttribute: owner
`,
		},
		{
			name: "ppolicy",
			ldif: `
dn: olcOverlay=ppolicy,olcDatabase={1}mdb,cn=config
objectClass: olcOverlayConfig
objectClass: olcPPolicyConfig
olcOverlay: ppolicy
olcPPolicyHashCleartext: TRUE
olcPPolicyUseLockout: TRUE
`,
		},
	}

	for _, overlay := range overlays {
		if overlayExists(ctx, overlay.name) {
			continue
		}
		log.InfoCtx(ctx, "Configuring recommended overlay: %s", overlay.name)
		if err := lifecycleEchoToContext(ctx, "bash", overlay.ldif, "-c", "ldapadd -Q -Y EXTERNAL -H ldapi:/// >/dev/null"); err != nil {
			return fmt.Errorf("failed to configure overlay %s: %w", overlay.name, err)
		}
	}
	return nil
}

func loadModule(ctx context.Context, module string) error {
	ldif := fmt.Sprintf(`
dn: cn=module{0},cn=config
changetype: modify
add: olcModuleLoad
olcModuleLoad: %s
`, module)
	_ = lifecycleEchoToContext(ctx, "bash", ldif, "-c", "ldapmodify -Q -Y EXTERNAL -H ldapi:/// >/dev/null 2>&1 || true")
	if !moduleLoaded(ctx, module) {
		return fmt.Errorf("module %s is not loaded", module)
	}
	return nil
}

func moduleLoaded(ctx context.Context, module string) bool {
	query := fmt.Sprintf("ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b cn=config -LLL '(objectClass=olcModuleList)' olcModuleLoad | grep '%s' >/dev/null", module)
	return lifecycleRunContext(ctx, "bash", "-c", query) == nil
}

func overlayExists(ctx context.Context, overlay string) bool {
	query := fmt.Sprintf("ldapsearch -Q -Y EXTERNAL -H ldapi:/// -b olcDatabase={1}mdb,cn=config -LLL '(olcOverlay=%s)' dn | grep '^dn:' >/dev/null", overlay)
	return lifecycleRunContext(ctx, "bash", "-c", query) == nil
}

func retry(ctx context.Context, attempts int, delay time.Duration, fn func() error) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := fn(); err != nil {
			lastErr = err
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			continue
		}
		return nil
	}
	return lastErr
}

// ---------- Reporting Helpers ----------

func startReport(action string) *LifecycleReport {
	return &LifecycleReport{
		Action: action,
	}
}

func (r *LifecycleReport) SuccessMsg(msg string) *LifecycleReport {
	r.Success = true
	r.Message = msg
	return r
}

func (r *LifecycleReport) Fail(msg string, err error) *LifecycleReport {
	r.Success = false
	r.Message = msg
	if err != nil {
		r.ErrorMsg = err.Error()
	}
	return r
}

func (r *LifecycleReport) Finish(jsonOutput bool) *LifecycleReport {
	if r.Duration == "" {
		r.Duration = "unknown"
	}
	if jsonOutput {
		log.JSON(r)
		return r
	}
	d := fmt.Sprintf(" (%s)", r.Duration)
	switch {
	case r.Success:
		log.Success("%s — %s%s", text.Title(r.Action), r.Message, d)
	case r.ErrorMsg != "":
		log.Error("%s — %s%s", text.Title(r.Action), r.ErrorMsg, d)
	default:
		log.Warn("%s — %s%s", text.Title(r.Action), r.Message, d)
	}
	return r
}

func (r *LifecycleReport) SetDuration(start time.Time) {
	r.Duration = time.Since(start).Round(time.Millisecond).String()
}

// ---------- Utilities ----------

func runStep(ctx context.Context, step string, cmd string, args ...string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	log.DebugCtx(ctx, "Running step: %s", step)
	return lifecycleRunContext(ctx, cmd, args...)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func configurePasswordHashing(ctx context.Context, report *LifecycleReport) error {
	log.InfoCtx(ctx, "Configuring OpenLDAP password hashing (SHA-512 crypt preferred)...")

	// Try to load the pw-sha2 module (safe if already loaded)
	loadLDIF := `
dn: cn=module{0},cn=config
changetype: modify
add: olcModuleLoad
olcModuleLoad: pw-sha2.la
`
	_ = lifecycleEchoToContext(ctx, "bash", loadLDIF, "-c",
		"ldapmodify -Q -Y EXTERNAL -H ldapi:/// >/dev/null 2>&1 || true")

	scheme := "{CRYPT}"

	setLDIF := fmt.Sprintf(`
	dn: olcDatabase={-1}frontend,cn=config
changetype: modify
replace: olcPasswordHash
olcPasswordHash: %s
`, scheme)

	if err := lifecycleEchoToContext(ctx, "bash", setLDIF, "-c",
		"ldapmodify -Q -Y EXTERNAL -H ldapi:///"); err != nil {
		return fmt.Errorf("failed to set olcPasswordHash=%s: %w", scheme, err)
	}

	log.SuccessCtx(ctx, "Configured olcPasswordHash=%s", scheme)
	report.SuccessMsg(fmt.Sprintf("Configured password hashing: %s", scheme))
	return nil
}
