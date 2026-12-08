//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/experimental"
	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana-mysql-datasource/pkg/mysql/sqleng"

	_ "github.com/go-sql-driver/mysql"
)

var updateGoldenFiles = false

func TestIntegrationMySQLSnapshots(t *testing.T) {
	sqlQueryCommentRe := regexp.MustCompile(`^-- (.+)\n`)

	readSqlFile := func(path string) (string, []string) {
		// the file-path is not coming from the outside,
		// it is hardcoded in this file.
		//nolint:gosec
		sqlBytes, err := os.ReadFile(path)
		require.NoError(t, err)

		sql := string(sqlBytes)

		// first line of the file contains the sql query to run, commented out
		match := sqlQueryCommentRe.FindStringSubmatch(sql)
		require.Len(t, match, 2)

		rawSQL := strings.TrimSpace(match[1])

		// mysql is unable to send multiple queries in a single `Query()`,
		// so we split the queries. we split by an "empty new line"
		sqls := strings.Split(sql, "\n\n")

		return rawSQL, sqls
	}

	makeQuery := func(rawSQL string, format string) backend.QueryDataRequest {
		queryData := map[string]string{
			"rawSql": rawSQL,
			"format": format,
		}

		queryBytes, err := json.Marshal(queryData)
		require.NoError(t, err)

		return backend.QueryDataRequest{
			Queries: []backend.DataQuery{
				{
					JSON:  queryBytes,
					RefID: "A",
					TimeRange: backend.TimeRange{
						From: time.Date(2023, 12, 24, 14, 15, 22, 123456, time.UTC),
						To:   time.Date(2023, 12, 24, 14, 45, 13, 876543, time.UTC),
					},
				},
			},
		}
	}

	tt := []struct {
		name   string
		format string
	}{
		{format: "time_series", name: "simple"},
		{format: "time_series", name: "no_rows_long"},
		{format: "time_series", name: "no_rows_wide"},
		{format: "time_series", name: "7x_compat_metric_label"},
		{format: "time_series", name: "convert_to_float64"},
		{format: "time_series", name: "convert_to_float64_not"},
		{format: "time_series", name: "fill_null"},
		{format: "time_series", name: "fill_previous"},
		{format: "time_series", name: "fill_value"},
		{format: "time_series", name: "fill_value_wide"},
		{format: "table", name: "simple"},
		{format: "table", name: "no_rows"},
		{format: "table", name: "types_numeric"},
		{format: "table", name: "types_char"},
		{format: "table", name: "types_datetime"},
		{format: "table", name: "types_other"},
		{format: "table", name: "timestamp_convert_bigint"},
		{format: "table", name: "timestamp_convert_integer"},
		{format: "table", name: "timestamp_convert_float"},
		{format: "table", name: "timestamp_convert_double"},
	}

	forEachTarget(t, func(t *testing.T, tgt target) {
		for _, test := range tt {
			require.True(t, test.format == "table" || test.format == "time_series")
			t.Run(test.name, func(t *testing.T) {
				origInterpolate := sqleng.Interpolate
				t.Cleanup(func() {
					sqleng.Interpolate = origInterpolate
				})

				sqleng.Interpolate = func(query backend.DataQuery, timeRange backend.TimeRange, timeInterval string, sql string) string {
					return sql
				}

				db := setupDB(t, tgt)
				handler := newDatasource(t, instanceSettings(tgt), 1000000)

				t.Cleanup((func() {
					_, err := db.Exec("DROP TABLE IF EXISTS tbl")
					require.NoError(t, err)
					err = db.Close()
					require.NoError(t, err)
				}))

				sqlFilePath := filepath.Join("testdata", test.format, test.name+".sql")
				goldenFileName := filepath.Join(test.format, test.name+".golden")

				rawSQL, sqls := readSqlFile(sqlFilePath)

				_, err := db.Exec("DROP TABLE IF EXISTS tbl")
				require.NoError(t, err)

				for _, sql := range sqls {
					_, err = db.Exec(sql)
					require.NoError(t, err)
				}

				query := makeQuery(rawSQL, test.format)

				result, err := handler.QueryData(context.Background(), &query)
				require.Len(t, result.Responses, 1)
				response, found := result.Responses["A"]
				require.True(t, found)
				require.NoError(t, err)
				experimental.CheckGoldenJSONResponse(t, "testdata", goldenFileName, &response, updateGoldenFiles)
			})
		}
	})
}
