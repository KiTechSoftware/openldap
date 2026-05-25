package security

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/kitechsoftware/ldappy/internal/common/shell"
)

// GeneratePassword creates a cryptographically secure random password.
func GeneratePassword(n int) (string, error) {
	bytes := make([]byte, n)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random password: %w", err)
	}
	pass := base64.RawURLEncoding.EncodeToString(bytes)
	if len(pass) > n {
		pass = pass[:n]
	}
	return pass, nil
}

// HashPassword hashes a password with default context and SHA512/SSHA logic.
func HashPassword(pass string) (string, error) {
	return HashPasswordContext(context.Background(), pass)
}

// HashPasswordContext hashes the password using OpenLDAP’s slappasswd command.
// Preferred scheme: {CRYPT} with SHA-512 crypt salt, with legacy {SSHA} only
// when explicitly allowed.
// This function only produces hashes that OpenLDAP can natively verify.
func HashPasswordContext(ctx context.Context, pass string) (string, error) {
	return HashPasswordWithPolicy(ctx, pass, "{CRYPT}", false)
}

func HashPasswordWithPolicy(ctx context.Context, pass, preferredScheme string, allowSSHAFallback bool) (string, error) {
	if pass == "" {
		return "", fmt.Errorf("password cannot be empty")
	}
	if preferredScheme == "" {
		preferredScheme = "{CRYPT}"
	}
	if preferredScheme == "{SSHA}" && !allowSSHAFallback {
		return "", fmt.Errorf("{SSHA} requires explicit compatibility opt-in")
	}

	if _, err := shell.CommandContext(ctx, "which", "slappasswd"); err != nil {
		if allowSSHAFallback {
			return hashPasswordSSHA(pass), nil
		}
		return "", fmt.Errorf("slappasswd is required for %s password hashing", preferredScheme)
	}

	schemes := []string{preferredScheme}
	if preferredScheme != "{SHA512}" {
		schemes = append(schemes, "{SHA512}")
	}
	if allowSSHAFallback {
		schemes = append(schemes, "{SSHA}")
	}

	for _, scheme := range schemes {
		args := []string{"-h", scheme, "-s", pass}
		if scheme == "{CRYPT}" {
			args = []string{"-c", "$6$%.16s", "-s", pass}
		} else if scheme == "{SSHA512}" || scheme == "{SHA512}" {
			args = append([]string{"-o", "module-load=pw-sha2"}, args...)
		}
		out, err := shell.CommandContext(ctx, "slappasswd", args...)
		if err == nil && strings.HasPrefix(strings.TrimSpace(out), scheme) {
			return strings.TrimSpace(out), nil
		}
	}

	if allowSSHAFallback {
		return hashPasswordSSHA(pass), nil
	}
	return "", fmt.Errorf("failed to hash password with OpenLDAP-supported schemes %s", strings.Join(schemes, ", "))
}

// hashPasswordSSHA provides a pure-Go {SSHA} fallback.
func hashPasswordSSHA(pass string) string {
	salt := make([]byte, 4)
	_, _ = rand.Read(salt)
	h := sha1.Sum(append([]byte(pass), salt...))
	return fmt.Sprintf("{SSHA}%s", base64.StdEncoding.EncodeToString(append(h[:], salt...)))
}
