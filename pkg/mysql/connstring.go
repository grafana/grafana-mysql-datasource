package mysql

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/grafana/grafana-mysql-datasource/pkg/mysql/sqleng"
)

const (
	connectionTypeConnectionString = "connectionString"
	secureConnectionStringKey      = "connectionString"

	defaultMySQLPort = "3306"
	defaultCollation = "utf8mb4_unicode_ci"
)

// errInvalidConnectionString is returned for any parsing failure. Errors never include the raw
// connection string, as it contains credentials.
var errInvalidConnectionString = errors.New("invalid connection string")

var (
	urlSchemePattern = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*)://`)
	keyValuePattern  = regexp.MustCompile(`(?i)^\s*(host|server|port|user|uid|username|password|pwd|database|dbname|db|protocol)\s*=`)
)

// TLS modes accepted from the connection string. Named TLS configs are rejected so a connection
// string cannot reference TLS configs registered by other datasources.
var allowedTLSModes = map[string]bool{"": true, "true": true, "false": true, "preferred": true, "skip-verify": true}

// parseConnectionString parses a MySQL connection string in one of the supported formats:
//
//	Go DSN:    user:pass@tcp(host:3306)/db?param=value
//	URL:       mysql://user:pass@host:3306/db?param=value
//	Key/value: host=host;port=3306;user=user;password=pass;database=db
func parseConnectionString(raw string) (*mysql.Config, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w: empty", errInvalidConnectionString)
	}

	var (
		cfg *mysql.Config
		err error
	)
	switch {
	case urlSchemePattern.MatchString(raw):
		cfg, err = parseURLConnectionString(raw)
	case keyValuePattern.MatchString(raw):
		cfg, err = parseKeyValueConnectionString(raw)
	default:
		cfg, err = parseDSNConnectionString(raw)
	}
	if err != nil {
		return nil, err
	}

	if cfg.Net != "tcp" && cfg.Net != "unix" {
		return nil, fmt.Errorf("%w: unsupported protocol", errInvalidConnectionString)
	}
	if !allowedTLSModes[cfg.TLSConfig] {
		return nil, fmt.Errorf("%w: unsupported tls value", errInvalidConnectionString)
	}
	return cfg, nil
}

func parseDSNConnectionString(raw string) (*mysql.Config, error) {
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		// Driver errors may echo parts of the input, so they are not wrapped.
		return nil, fmt.Errorf("%w: malformed DSN", errInvalidConnectionString)
	}
	return cfg, nil
}

func parseURLConnectionString(raw string) (*mysql.Config, error) {
	scheme := strings.ToLower(urlSchemePattern.FindStringSubmatch(raw)[1])
	if scheme != "mysql" {
		return nil, fmt.Errorf("%w: unsupported scheme %q", errInvalidConnectionString, scheme)
	}

	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("%w: malformed URL", errInvalidConnectionString)
	}

	cfg, err := configFromParams(u.Query())
	if err != nil {
		return nil, err
	}
	cfg.Net = "tcp"
	cfg.Addr = hostPort(u.Hostname(), u.Port())
	cfg.DBName = strings.TrimPrefix(u.Path, "/")
	if u.User != nil {
		cfg.User = u.User.Username()
		cfg.Passwd, _ = u.User.Password()
	}
	return cfg, nil
}

func parseKeyValueConnectionString(raw string) (*mysql.Config, error) {
	separator := func(r rune) bool { return r == ';' }
	if !strings.Contains(raw, ";") {
		separator = func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }
	}

	var host, port, protocol, user, password, database string
	params := url.Values{}
	for _, pair := range strings.FieldsFunc(raw, separator) {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, fmt.Errorf("%w: malformed key/value pair", errInvalidConnectionString)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch strings.ToLower(key) {
		case "host", "server":
			host = value
		case "port":
			port = value
		case "protocol":
			protocol = strings.ToLower(value)
		case "user", "uid", "username":
			user = value
		case "password", "pwd":
			password = value
		case "database", "dbname", "db":
			database = value
		default:
			params.Set(key, value)
		}
	}
	if host == "" {
		return nil, fmt.Errorf("%w: host is required", errInvalidConnectionString)
	}

	cfg, err := configFromParams(params)
	if err != nil {
		return nil, err
	}
	if protocol == "unix" || (protocol == "" && strings.HasPrefix(host, "/")) {
		cfg.Net, cfg.Addr = "unix", host
	} else {
		cfg.Net, cfg.Addr = protocol, hostPort(host, port)
		if cfg.Net == "" {
			cfg.Net = "tcp"
		}
	}
	cfg.User, cfg.Passwd, cfg.DBName = user, password, database
	return cfg, nil
}

// configFromParams lets the driver interpret query parameters so all formats share the same
// parameter semantics as the Go DSN format.
func configFromParams(params url.Values) (*mysql.Config, error) {
	dsn := "/"
	if len(params) > 0 {
		dsn += "?" + params.Encode()
	}
	return parseDSNConnectionString(dsn)
}

func hostPort(host, port string) string {
	if port == "" {
		port = defaultMySQLPort
	}
	return net.JoinHostPort(host, port)
}

// applyConnectionStringToDSInfo mirrors the parsed connection details into the datasource info so
// consumers such as the secure socks proxy identifier and health check behave as in params mode.
func applyConnectionStringToDSInfo(dsInfo *sqleng.DataSourceInfo, cfg *mysql.Config) {
	dsInfo.URL = cfg.Addr
	dsInfo.User = cfg.User
	dsInfo.Database = cfg.DBName

	secure := maps.Clone(dsInfo.DecryptedSecureJSONData)
	if secure == nil {
		secure = map[string]string{}
	}
	secure["password"] = cfg.Passwd
	dsInfo.DecryptedSecureJSONData = secure
}

// applyEnforcedSettings overrides connection string values that Grafana must control, either
// because the plugin depends on them or because they are unsafe.
func applyEnforcedSettings(cfg *mysql.Config, jsonData sqleng.JsonData, tlsMode string) {
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.AllowNativePasswords = true
	cfg.AllowCleartextPasswords = jsonData.AllowCleartextPasswords
	if cfg.Collation == "" {
		cfg.Collation = defaultCollation
	}

	cfg.AllowAllFiles = false
	cfg.AllowOldPasswords = false
	cfg.MultiStatements = false

	if tlsMode != "" {
		cfg.TLSConfig = tlsMode
	}
	// The driver re-resolves TLS from TLSConfig when the formatted DSN is opened.
	cfg.TLS = nil

	if jsonData.Timezone != "" {
		if cfg.Params == nil {
			cfg.Params = map[string]string{}
		}
		cfg.Params["time_zone"] = "'" + jsonData.Timezone + "'"
	}
}
