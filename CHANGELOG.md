# Changelog

## Unreleased

- Chore: Add dsconfig schema for MySQL data source ([#176](https://github.com/grafana/grafana-mysql-datasource/pull/176))

## 13.1.8

- Fix security vulnerabilities in golang.org/x/net, moment, ip-address, fast-uri and glob
- Chore: Update backend and frontend dependencies

## 13.1.7

- Fix proxy identifier across private networks
- Chore: Add Linux s390x and Windows arm64 build targets
- Chore: Add E2E tests from core Grafana

## 13.1.6

- Fix security vulnerabilities (GHSA-cg2g-xh64-v4q7, GHSA-mrv2-3pqr-j5jr, CVE-2026-93749, CVE-2023-54404)
- Fix a connection freeze between Grafana and the plugin under heavy query load by updating google.golang.org/grpc to v1.85.0 ([grpc/grpc-go#9330](https://github.com/grpc/grpc-go/issues/9330))

## 13.1.5

- Bump backend dependency

## 13.1.4

- Fix security vulnerabilities (CVE-2026-102276, CVE-2026-102278, CVE-2026-102990)

## 13.1.3

- Fix security vulnerabilities (CVE-2026-53668, CVE-2026-84375)

## 13.1.2

- Resolve high-severity CVEs in `google.golang.org/grpc`, `browserslist`, `fast-uri`, and `@opentelemetry/core` ([#143](https://github.com/grafana/grafana-mysql-datasource/pull/143), [#117](https://github.com/grafana/grafana-mysql-datasource/pull/117))

## 13.1.1

- Fixes CVE-2026-19475 ([#142](https://github.com/grafana/grafana-mysql-datasource/pull/142))

## 13.1.0

- Categorize MySQL health check errors and provide actionable connection guidance ([#133](https://github.com/grafana/grafana-mysql-datasource/pull/133))
- Add a dispatch-only caller for the bundled image pipeline ([#137](https://github.com/grafana/grafana-mysql-datasource/pull/137))

## 13.0.3

- Bump go v1.26.7 and grafana-plugin-sdk-go v0.296.4 and update backend dependencies 
  ([#138](https://github.com/grafana/grafana-mysql-datasource/pull/138)) 

## 13.0.2

- Dependency updates

## 13.0.1

- Preserve SQLCommenter tags in stripSQLComments ([#123](https://github.com/grafana/grafana-mysql-datasource/pull/123))
- Remove remaining ptr constructor helper functions ([#121](https://github.com/grafana/grafana-mysql-datasource/pull/121))
- Unpin github.com/go-sql-driver/mysql ([#121](https://github.com/grafana/grafana-mysql-datasource/pull/121))
- Dependency updates

## 13.0.0

- Initial public release of the external version
