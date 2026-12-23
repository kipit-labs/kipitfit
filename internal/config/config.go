// Package config reads kipitfit's settings from KIPITFIT_* environment variables.
package config

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

type Config struct {
	// Addr is the HTTP listen address for the app and API.
	Addr string
	// DataDir holds the SQLite database. Must be on a local disk (never NFS/SMB).
	DataDir string
	// LogLevel is one of debug, info, warn, error.
	LogLevel string
	// SetupToken, if set, replaces the random token printed on first start
	// that is required to create the admin account.
	SetupToken string
	// RegistrationEnabled lets anyone create an account once the admin
	// exists. Off, only the admin's invites let people in.
	RegistrationEnabled bool
	// AppURL is the public URL, used in invite links.
	AppURL string
	// CookieSecure marks the session cookie Secure and turns on HSTS: set it
	// behind HTTPS.
	CookieSecure bool
	// RealIPHeader is the header a reverse proxy puts the client IP in, e.g.
	// CF-Connecting-IP; read only on requests from TrustedProxies.
	RealIPHeader   string
	TrustedProxies []netip.Prefix
	// S3* locate the bucket for exercise media (pack pictures). With no
	// endpoint, media is off and the app shows equipment icons.
	S3Endpoint, S3Bucket, S3AccessKeyID, S3SecretAccessKey, S3Region string
	// SMTP* is the server email goes through (invites, password resets). With no host, the app sends no email.
	SMTPHost, SMTPSecurity, SMTPUsername, SMTPPassword, SMTPFrom string
	SMTPPort                                                     int
	// OIDC* is the OpenID Connect provider (kipitid) people sign in at; with no issuer, they sign in with passwords.
	OIDCIssuer, OIDCClientID, OIDCClientSecret string
	// LocalLoginOff (KIPITFIT_LOCAL_LOGIN=false) stops passwords and passkeys signing in: the provider is the only way in.
	LocalLoginOff bool
	// SecretKey (KIPITFIT_SECRET_KEY) seals the authenticator apps' keys in the database; without it, no one can turn
	// an authenticator app on (passkeys still serve as a second factor).
	SecretKey string
	// AdminMFAOptional lets admins without a second factor act as admins (KIPITFIT_ADMIN_MFA=false).
	AdminMFAOptional bool
	// AuditRetention is how long the audit log is kept (KIPITFIT_AUDIT_RETENTION_DAYS); accounts.KeepAudit for ever.
	AuditRetention time.Duration

	// Version is the running build (set by main, not the environment).
	Version string
}

func Load() (Config, error) {
	addr := env("KIPITFIT_ADDR", ":8080")
	_, port, _ := net.SplitHostPort(addr)
	c := Config{
		Addr:                addr,
		DataDir:             env("KIPITFIT_DATA_DIR", "/data"),
		LogLevel:            env("KIPITFIT_LOG_LEVEL", "info"),
		SetupToken:          env("KIPITFIT_SETUP_TOKEN", ""),
		RegistrationEnabled: env("KIPITFIT_REGISTRATION_ENABLED", "false") == "true",
		AppURL:              strings.TrimRight(env("KIPITFIT_APP_URL", "http://localhost:"+port), "/"),
		CookieSecure:        env("KIPITFIT_COOKIE_SECURE", "false") == "true",
		RealIPHeader:        strings.TrimSpace(env("KIPITFIT_REAL_IP_HEADER", "")),
		TrustedProxies:      prefixes(env("KIPITFIT_TRUSTED_PROXIES", "")),

		S3Endpoint:        strings.TrimRight(env("KIPITFIT_S3_ENDPOINT", ""), "/"),
		S3Bucket:          env("KIPITFIT_S3_BUCKET", "kipitfit"),
		S3AccessKeyID:     env("KIPITFIT_S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey: env("KIPITFIT_S3_SECRET_ACCESS_KEY", ""),
		// RustFS and MinIO accept any region; R2 wants "auto".
		S3Region: env("KIPITFIT_S3_REGION", "us-east-1"),

		SMTPHost:     env("KIPITFIT_SMTP_HOST", ""),
		SMTPSecurity: env("KIPITFIT_SMTP_SECURITY", "starttls"),
		SMTPUsername: env("KIPITFIT_SMTP_USERNAME", ""),
		SMTPPassword: env("KIPITFIT_SMTP_PASSWORD", ""),
		SMTPFrom:     env("KIPITFIT_SMTP_FROM", ""),

		OIDCIssuer:       strings.TrimRight(env("KIPITFIT_OIDC_ISSUER", ""), "/"),
		OIDCClientID:     env("KIPITFIT_OIDC_CLIENT_ID", ""),
		OIDCClientSecret: env("KIPITFIT_OIDC_CLIENT_SECRET", ""),
		LocalLoginOff:    env("KIPITFIT_LOCAL_LOGIN", "true") == "false",
		SecretKey:        env("KIPITFIT_SECRET_KEY", ""),
		AdminMFAOptional: env("KIPITFIT_ADMIN_MFA", "true") == "false",
	}
	var err error
	if c.SMTPPort, err = strconv.Atoi(env("KIPITFIT_SMTP_PORT", "587")); err != nil {
		return c, errors.New("KIPITFIT_SMTP_PORT must be a number")
	}
	days, err := strconv.Atoi(env("KIPITFIT_AUDIT_RETENTION_DAYS", "365"))
	if err != nil || days < 0 || days > 36500 {
		return c, errors.New("KIPITFIT_AUDIT_RETENTION_DAYS must be a number of days, or 0 to keep the audit log for ever")
	}
	if c.AuditRetention = time.Duration(days) * 24 * time.Hour; days == 0 {
		c.AuditRetention = accounts.KeepAudit
	}
	if c.RealIPHeader != "" && len(c.TrustedProxies) == 0 {
		return c, errors.New("KIPITFIT_REAL_IP_HEADER needs KIPITFIT_TRUSTED_PROXIES: the proxies allowed to set it")
	}
	if (c.OIDCIssuer == "") != (c.OIDCClientID == "") || (c.OIDCIssuer == "") != (c.OIDCClientSecret == "") {
		return c, errors.New("KIPITFIT_OIDC_ISSUER, KIPITFIT_OIDC_CLIENT_ID and KIPITFIT_OIDC_CLIENT_SECRET go together")
	}
	if c.LocalLoginOff && c.OIDCIssuer == "" {
		return c, errors.New("KIPITFIT_LOCAL_LOGIN=false needs KIPITFIT_OIDC_ISSUER: no one could sign in")
	}
	return c, nil
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "kipitfit.db")
}

// prefixes parses a comma-separated list of CIDRs or addresses, skipping
// invalid entries.
func prefixes(list string) []netip.Prefix {
	var out []netip.Prefix
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(f); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
