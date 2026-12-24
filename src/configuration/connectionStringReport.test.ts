import { type DataSourceSettings } from '@grafana/data';

import { type MySQLOptions } from '../types';

import { type ParsedConnection } from './connectionString';
import { buildConnectionStringReport } from './connectionStringReport';

const connection = (params: Record<string, string>): ParsedConnection => ({
  protocol: 'tcp',
  host: 'localhost',
  port: '3306',
  user: 'root',
  password: 'secret',
  database: 'metrics',
  params,
});

const settings = (overrides: Partial<DataSourceSettings<MySQLOptions>> = {}) =>
  ({ jsonData: {}, secureJsonFields: {}, ...overrides }) as DataSourceSettings<MySQLOptions>;

describe('buildConnectionStringReport', () => {
  it('reports nothing for a plain connection string', () => {
    expect(buildConnectionStringReport(connection({ parseTime: 'true' }), settings())).toEqual({
      overridden: [],
      ignored: [],
    });
  });

  it('reports parameters controlled by Grafana', () => {
    const report = buildConnectionStringReport(
      connection({
        parseTime: 'false',
        loc: 'Local',
        allowCleartextPasswords: 'true',
        tls: 'true',
        time_zone: "'+05:00'",
      }),
      settings({ jsonData: { tlsAuthWithCACert: true, timezone: 'Europe/Berlin' } as MySQLOptions })
    );

    expect(report.overridden.map((e) => e.name)).toEqual([
      'parseTime=false',
      'loc=Local',
      'allowCleartextPasswords=true',
      'tls=true',
      "time_zone='+05:00'",
    ]);
  });

  it('reports unsafe parameters and unused params-mode fields as ignored', () => {
    const report = buildConnectionStringReport(
      connection({ allowAllFiles: 'true', multiStatements: 'true' }),
      settings({
        url: 'old-host:3306',
        user: 'old-user',
        jsonData: { database: 'old-db' } as MySQLOptions,
        secureJsonFields: { password: true },
      })
    );

    expect(report.ignored.map((e) => e.name)).toEqual([
      'allowAllFiles=true',
      'multiStatements=true',
      'Host URL',
      'Database name',
      'Username',
      'Password',
    ]);
  });
});
