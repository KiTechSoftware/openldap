package handlers

import (
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"
)

func normalizeDN(dn string) (string, error) {
	parsed, err := ldap.ParseDN(strings.TrimSpace(dn))
	if err != nil {
		return "", fmt.Errorf("invalid DN %q: %w", dn, err)
	}
	return strings.ToLower(parsed.String()), nil
}

func validateDNWithinBase(dn, baseDN string) (string, error) {
	normalizedDN, err := normalizeDN(dn)
	if err != nil {
		return "", err
	}
	normalizedBase, err := normalizeDN(baseDN)
	if err != nil {
		return "", err
	}
	if normalizedDN != normalizedBase && !strings.HasSuffix(normalizedDN, ","+normalizedBase) {
		return "", fmt.Errorf("dn %q is outside configured base %q", dn, baseDN)
	}
	return dn, nil
}

func qualifyAndValidateDN(dn, baseDN string) (string, error) {
	if strings.TrimSpace(dn) == "" {
		return "", fmt.Errorf("dn is required")
	}
	if _, err := validateDNWithinBase(dn, baseDN); err == nil {
		return dn, nil
	}
	qualified := fmt.Sprintf("%s,%s", dn, baseDN)
	return validateDNWithinBase(qualified, baseDN)
}

func validateFilter(filter string, maxLen int) error {
	if strings.TrimSpace(filter) == "" {
		return fmt.Errorf("filter is required")
	}
	if maxLen > 0 && len(filter) > maxLen {
		return fmt.Errorf("filter exceeds maximum length")
	}
	if _, err := ldap.CompileFilter(filter); err != nil {
		return fmt.Errorf("invalid LDAP filter: %w", err)
	}
	return nil
}

