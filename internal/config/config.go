// Package config reads kipitdocs's settings from KIPITDOCS_* environment variables.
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
	// CookieSecure marks the session cookie Secure (__Host-) and turns on HSTS: on by default with an https AppURL.
	CookieSecure bool
	// RealIPHeader is the header a reverse proxy puts the client IP in, e.g.
	// CF-Connecting-IP; read only on requests from TrustedProxies.
	RealIPHeader   string
	TrustedProxies []netip.Prefix
	// SMTP* is the server email goes through (invites, password resets). With no host, the app sends no email.
	SMTPHost, SMTPSecurity, SMTPUsername, SMTPPassword, SMTPFrom string
	SMTPPort                                                     int
	// OIDC* is the OpenID Connect provider (kipitid) people sign in at; with no issuer, they sign in with passwords.
	OIDCIssuer, OIDCClientID, OIDCClientSecret string
	// LocalLoginOff (KIPITDOCS_LOCAL_LOGIN=false) stops passwords and passkeys signing in: the provider is the only way in.
	LocalLoginOff bool
	// SecretKey (KIPITDOCS_SECRET_KEY) seals the authenticator apps' keys in the database; without it, no one can turn
	// an authenticator app on (passkeys still serve as a second factor).
	SecretKey string
	// AdminMFAOptional lets admins without a second factor act as admins (KIPITDOCS_ADMIN_MFA=false).
	AdminMFAOptional bool
	// AuditRetention is how long the audit log is kept (KIPITDOCS_AUDIT_RETENTION_DAYS); accounts.KeepAudit for ever.
	AuditRetention time.Duration
	// S3 is the bucket the documents' files go to; nil keeps them in FilesPath.
	S3 *S3
	// Version is the running build (set by main, not the environment).
	Version string
}

// S3 is an S3-compatible bucket (KIPITDOCS_S3_*).
type S3 struct{ Endpoint, Bucket, AccessKeyID, SecretAccessKey, Region string }

func Load() (Config, error) {
	addr := env("KIPITDOCS_ADDR", ":8080")
	_, port, _ := net.SplitHostPort(addr)
	appURL := strings.TrimRight(env("KIPITDOCS_APP_URL", "http://localhost:"+port), "/")
	c := Config{
		Addr:                addr,
		DataDir:             env("KIPITDOCS_DATA_DIR", "/data"),
		LogLevel:            env("KIPITDOCS_LOG_LEVEL", "info"),
		SetupToken:          env("KIPITDOCS_SETUP_TOKEN", ""),
		RegistrationEnabled: env("KIPITDOCS_REGISTRATION_ENABLED", "false") == "true",
		AppURL:              appURL,
		CookieSecure:        env("KIPITDOCS_COOKIE_SECURE", strconv.FormatBool(strings.HasPrefix(appURL, "https://"))) == "true",
		RealIPHeader:        strings.TrimSpace(env("KIPITDOCS_REAL_IP_HEADER", "")),
		TrustedProxies:      prefixes(env("KIPITDOCS_TRUSTED_PROXIES", "")),

		SMTPHost:     env("KIPITDOCS_SMTP_HOST", ""),
		SMTPSecurity: env("KIPITDOCS_SMTP_SECURITY", "starttls"),
		SMTPUsername: env("KIPITDOCS_SMTP_USERNAME", ""),
		SMTPPassword: env("KIPITDOCS_SMTP_PASSWORD", ""),
		SMTPFrom:     env("KIPITDOCS_SMTP_FROM", ""),

		OIDCIssuer:       strings.TrimRight(env("KIPITDOCS_OIDC_ISSUER", ""), "/"),
		OIDCClientID:     env("KIPITDOCS_OIDC_CLIENT_ID", ""),
		OIDCClientSecret: env("KIPITDOCS_OIDC_CLIENT_SECRET", ""),
		LocalLoginOff:    env("KIPITDOCS_LOCAL_LOGIN", "true") == "false",
		SecretKey:        env("KIPITDOCS_SECRET_KEY", ""),
		AdminMFAOptional: env("KIPITDOCS_ADMIN_MFA", "true") == "false",
	}
	var err error
	if c.SMTPPort, err = strconv.Atoi(env("KIPITDOCS_SMTP_PORT", "587")); err != nil {
		return c, errors.New("KIPITDOCS_SMTP_PORT must be a number")
	}
	days, err := strconv.Atoi(env("KIPITDOCS_AUDIT_RETENTION_DAYS", "365"))
	if err != nil || days < 0 || days > 36500 {
		return c, errors.New("KIPITDOCS_AUDIT_RETENTION_DAYS must be a number of days, or 0 to keep the audit log for ever")
	}
	if c.AuditRetention = time.Duration(days) * 24 * time.Hour; days == 0 {
		c.AuditRetention = accounts.KeepAudit
	}
	if c.RealIPHeader != "" && len(c.TrustedProxies) == 0 {
		return c, errors.New("KIPITDOCS_REAL_IP_HEADER needs KIPITDOCS_TRUSTED_PROXIES: the proxies allowed to set it")
	}
	if (c.OIDCIssuer == "") != (c.OIDCClientID == "") || (c.OIDCIssuer == "") != (c.OIDCClientSecret == "") {
		return c, errors.New("KIPITDOCS_OIDC_ISSUER, KIPITDOCS_OIDC_CLIENT_ID and KIPITDOCS_OIDC_CLIENT_SECRET go together")
	}
	if c.LocalLoginOff && c.OIDCIssuer == "" {
		return c, errors.New("KIPITDOCS_LOCAL_LOGIN=false needs KIPITDOCS_OIDC_ISSUER: no one could sign in")
	}
	if endpoint := strings.TrimRight(env("KIPITDOCS_S3_ENDPOINT", ""), "/"); endpoint != "" {
		c.S3 = &S3{Endpoint: endpoint, Bucket: env("KIPITDOCS_S3_BUCKET", "kipitdocs"), AccessKeyID: env("KIPITDOCS_S3_ACCESS_KEY_ID", ""),
			SecretAccessKey: env("KIPITDOCS_S3_SECRET_ACCESS_KEY", ""), Region: env("KIPITDOCS_S3_REGION", "us-east-1")}
		if c.S3.AccessKeyID == "" || c.S3.SecretAccessKey == "" {
			return c, errors.New("KIPITDOCS_S3_ENDPOINT needs KIPITDOCS_S3_ACCESS_KEY_ID and KIPITDOCS_S3_SECRET_ACCESS_KEY")
		}
	}
	return c, nil
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "kipitdocs.db")
}

// FilesPath is the directory of the documents' files; with S3, of those kept before it.
func (c Config) FilesPath() string {
	return filepath.Join(c.DataDir, "files")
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
