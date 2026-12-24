package mysql

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"
	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana-mysql-datasource/pkg/mysql/sqleng"
)

// connectionStringFixtures are shared with the frontend parser tests to keep both parsers in sync.
type connectionStringFixtures struct {
	Valid []struct {
		Name     string            `json:"name"`
		Raw      string            `json:"raw"`
		Protocol string            `json:"protocol"`
		Host     string            `json:"host"`
		Port     string            `json:"port"`
		User     string            `json:"user"`
		Password string            `json:"password"`
		Database string            `json:"database"`
		Params   map[string]string `json:"params"`
	} `json:"valid"`
	Invalid []struct {
		Name string `json:"name"`
		Raw  string `json:"raw"`
	} `json:"invalid"`
}

func loadConnectionStringFixtures(t *testing.T) connectionStringFixtures {
	t.Helper()
	content, err := os.ReadFile("../../src/configuration/testdata/connectionStrings.json")
	require.NoError(t, err)
	var fixtures connectionStringFixtures
	require.NoError(t, json.Unmarshal(content, &fixtures))
	return fixtures
}

func TestParseConnectionString(t *testing.T) {
	for _, tt := range loadConnectionStringFixtures(t).Valid {
		t.Run(tt.Name, func(t *testing.T) {
			cfg, err := parseConnectionString(tt.Raw)
			require.NoError(t, err)

			addr := tt.Host
			if tt.Protocol == "tcp" {
				addr = net.JoinHostPort(strings.Trim(tt.Host, "[]"), tt.Port)
			}
			require.Equal(t, tt.Protocol, cfg.Net)
			require.Equal(t, addr, cfg.Addr)
			require.Equal(t, tt.User, cfg.User)
			require.Equal(t, tt.Password, cfg.Passwd)
			require.Equal(t, tt.Database, cfg.DBName)
			for k, v := range tt.Params {
				if k == "tls" {
					require.Equal(t, v, cfg.TLSConfig)
					continue
				}
				require.Equal(t, v, cfg.Params[k])
			}
		})
	}
}

func TestParseConnectionStringRejectsInvalidInput(t *testing.T) {
	for _, tt := range loadConnectionStringFixtures(t).Invalid {
		t.Run(tt.Name, func(t *testing.T) {
			_, err := parseConnectionString(tt.Raw)
			require.ErrorIs(t, err, errInvalidConnectionString)
			require.NotContains(t, err.Error(), "s3cr3t")
		})
	}
}

func TestParseConnectionStringAcceptsTLSModes(t *testing.T) {
	for _, mode := range []string{"true", "false", "preferred", "skip-verify"} {
		t.Run(mode, func(t *testing.T) {
			cfg, err := parseConnectionString("root@tcp(localhost)/metrics?tls=" + mode)
			require.NoError(t, err)
			require.Equal(t, mode, cfg.TLSConfig)
		})
	}
}

func TestApplyEnforcedSettings(t *testing.T) {
	cfg, err := parseConnectionString("root:secret@tcp(localhost)/metrics?parseTime=false&loc=Local&allowAllFiles=true" +
		"&allowOldPasswords=true&multiStatements=true&allowCleartextPasswords=true&tls=true&time_zone=%27%2B05%3A00%27")
	require.NoError(t, err)

	applyEnforcedSettings(cfg, sqleng.JsonData{Timezone: "Europe/Berlin"}, "ds7")

	require.True(t, cfg.ParseTime)
	require.Equal(t, time.UTC, cfg.Loc)
	require.True(t, cfg.AllowNativePasswords)
	require.False(t, cfg.AllowCleartextPasswords)
	require.False(t, cfg.AllowAllFiles)
	require.False(t, cfg.AllowOldPasswords)
	require.False(t, cfg.MultiStatements)
	require.Equal(t, defaultCollation, cfg.Collation)
	require.Equal(t, "ds7", cfg.TLSConfig)
	require.Equal(t, "'Europe/Berlin'", cfg.Params["time_zone"])
}

func TestApplyEnforcedSettingsKeepsUserValuesWhenGrafanaHasNone(t *testing.T) {
	cfg, err := parseConnectionString("root@tcp(localhost)/metrics?collation=utf8mb4_bin&tls=preferred&time_zone=%27%2B05%3A00%27")
	require.NoError(t, err)

	applyEnforcedSettings(cfg, sqleng.JsonData{AllowCleartextPasswords: true}, "")

	require.True(t, cfg.AllowCleartextPasswords)
	require.Equal(t, "utf8mb4_bin", cfg.Collation)
	require.Equal(t, "preferred", cfg.TLSConfig)
	require.Equal(t, "'+05:00'", cfg.Params["time_zone"])

	_, err = mysql.ParseDSN(cfg.FormatDSN())
	require.NoError(t, err)
}

func TestBuildParamsDSNIsUnchanged(t *testing.T) {
	dsInfo := sqleng.DataSourceInfo{
		URL:                     "localhost:3306",
		User:                    "grafana",
		Database:                "metrics",
		DecryptedSecureJSONData: map[string]string{"password": "secret"},
		JsonData:                sqleng.JsonData{AllowCleartextPasswords: true, Timezone: "+02:00"},
	}

	require.Equal(t,
		"grafana:secret@tcp(localhost:3306)/metrics?collation=utf8mb4_unicode_ci&parseTime=true&loc=UTC"+
			"&allowNativePasswords=true&allowCleartextPasswords=true&tls=skip-verify&time_zone='%2B02%3A00'",
		buildParamsDSN(dsInfo, "tcp", "skip-verify"),
	)
}

func TestApplyConnectionStringToDSInfoDoesNotMutateSettings(t *testing.T) {
	original := map[string]string{secureConnectionStringKey: "root:secret@tcp(localhost)/metrics"}
	dsInfo := sqleng.DataSourceInfo{DecryptedSecureJSONData: original}
	cfg, err := parseConnectionString(original[secureConnectionStringKey])
	require.NoError(t, err)

	applyConnectionStringToDSInfo(&dsInfo, cfg)

	require.Equal(t, "localhost:3306", dsInfo.URL)
	require.Equal(t, "root", dsInfo.User)
	require.Equal(t, "metrics", dsInfo.Database)
	require.Equal(t, "secret", dsInfo.DecryptedSecureJSONData["password"])
	require.NotContains(t, original, "password")
}

func TestNewInstanceSettingsConnectionStringErrors(t *testing.T) {
	cfg := config.NewGrafanaCfg(map[string]string{
		config.SQLMaxOpenConnsDefault:           "0",
		config.SQLMaxIdleConnsDefault:           "2",
		config.SQLMaxConnLifetimeSecondsDefault: "14400",
		config.SQLRowLimit:                      "1000000",
		config.UserFacingDefaultError:           "",
	})
	ctx := config.WithGrafanaConfig(context.Background(), cfg)
	factory := NewInstanceSettings(backend.NewLoggerWith("logger", "mysql.connstring.test"))

	_, err := factory(ctx, backend.DataSourceInstanceSettings{
		JSONData:                []byte(`{"connectionType":"connectionString"}`),
		DecryptedSecureJSONData: map[string]string{secureConnectionStringKey: "postgresql://root:s3cr3t@localhost/metrics"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), string(sqleng.HealthErrorCategoryConfig))
	require.Contains(t, err.Error(), instanceConnectionStringErrorMessage)
	require.False(t, strings.Contains(err.Error(), "s3cr3t"))
}
