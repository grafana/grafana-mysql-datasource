//go:build integration

package integration

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/grafana/grafana-mysql-datasource/pkg/mysql"
)

const host = "127.0.0.1"

type target struct {
	name string
	port int
}

var targets = []target{
	{"mysql-5.7", 35057},
	{"mysql-8.0", 35080},
	{"mysql-8.4", 35084},
	{"mysql-9", 35090},
	{"mariadb-10.5", 35105},
	{"mariadb-10.6", 35106},
	{"mariadb-10.11", 35111},
	{"mariadb-11.4", 35114},
	{"mariadb-11.8", 35118},
	{"mariadb-12", 35120},
	{"percona-5.7", 35257},
	{"percona-8.0", 35280},
	{"percona-8.4", 35284},
}

var down map[string]error

func TestMain(m *testing.M) {
	if os.Getenv("REQUIRE_ALL_SERVERS") == "1" {
		if err := waitForTargets(2 * time.Minute); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	} else {
		down = probeTargets(context.Background())
		if len(down) == len(targets) {
			for _, tgt := range targets {
				fmt.Fprintf(os.Stderr, "target %s: %v\n", tgt.name, down[tgt.name])
			}
			fmt.Fprintln(os.Stderr, "Start them with: docker compose -f tests/integration/docker-compose.yaml up -d --wait")
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

func selectOne(ctx context.Context, tgt target) error {
	ctx, cancel := context.WithTimeoutCause(ctx, 5*time.Second, fmt.Errorf("select 1 on %s: attempt timed out after 5s", tgt.name))
	defer cancel()

	db, err := sql.Open("mysql", testDSN(tgt))
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer func() { _ = db.Close() }()

	var one int
	if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		return fmt.Errorf("select 1: %w", err)
	}
	return nil
}

func waitForTargets(timeout time.Duration) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for _, tgt := range targets {
		for {
			err := selectOne(context.Background(), tgt)
			if err == nil {
				break
			}
			select {
			case <-deadline.C:
				return fmt.Errorf("target %s: %w", tgt.name, err)
			case <-ticker.C:
			}
		}
	}
	return nil
}

func probeTargets(ctx context.Context) map[string]error {
	failed := make(map[string]error)
	for _, tgt := range targets {
		if err := selectOne(ctx, tgt); err != nil {
			failed[tgt.name] = err
		}
	}
	return failed
}

func forEachTarget(t *testing.T, f func(t *testing.T, tgt target)) {
	t.Helper()
	for _, tgt := range targets {
		t.Run(tgt.name, func(t *testing.T) {
			if err, ok := down[tgt.name]; ok {
				t.Skipf("target %s not up: %v", tgt.name, err)
			}
			f(t, tgt)
		})
	}
}

func testDSN(tgt target) string {
	return fmt.Sprintf("grafana:password@tcp(%s)/grafana_ds_tests?collation=utf8mb4_unicode_ci&sql_mode=ANSI_QUOTES&parseTime=true&loc=UTC",
		net.JoinHostPort(host, strconv.Itoa(tgt.port)))
}

func setupDB(t testing.TB, tgt target) *sql.DB {
	t.Helper()
	db, err := sql.Open("mysql", testDSN(tgt))
	if err != nil {
		t.Fatalf("sql.Open(mysql, %s) error = %v, want nil", tgt.name, err)
	}
	db.SetMaxOpenConns(0)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(14400 * time.Second)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func instanceSettings(tgt target) backend.DataSourceInstanceSettings {
	return backend.DataSourceInstanceSettings{
		UID:                     "mysql-test",
		Name:                    "mysql-test",
		Type:                    "mysql",
		URL:                     net.JoinHostPort(host, strconv.Itoa(tgt.port)),
		User:                    "grafana",
		Database:                "grafana_ds_tests",
		JSONData:                []byte(`{"maxOpenConns":0,"maxIdleConns":2,"connMaxLifetime":14400}`),
		DecryptedSecureJSONData: map[string]string{"password": "password"},
	}
}

type datasourceHandler interface {
	backend.QueryDataHandler
	instancemgmt.InstanceDisposer
}

func newDatasource(t testing.TB, settings backend.DataSourceInstanceSettings, rowLimit int64) datasourceHandler {
	t.Helper()
	cfg := config.NewGrafanaCfg(map[string]string{
		config.SQLRowLimit:                      strconv.FormatInt(rowLimit, 10),
		config.SQLMaxOpenConnsDefault:           "0",
		config.SQLMaxIdleConnsDefault:           "2",
		config.SQLMaxConnLifetimeSecondsDefault: "14400",
		config.UserFacingDefaultError:           "",
	})
	ctx := config.WithGrafanaConfig(t.Context(), cfg)

	inst, err := mysql.NewInstanceSettings(backend.NewLoggerWith("logger", "mysql.test"))(ctx, settings)
	if err != nil {
		t.Fatalf("NewInstanceSettings(%s) error = %v, want nil", settings.URL, err)
	}
	h, ok := inst.(datasourceHandler)
	if !ok {
		t.Fatalf("NewInstanceSettings(%s) = %T, want datasourceHandler", settings.URL, inst)
	}
	t.Cleanup(h.Dispose)
	return h
}
