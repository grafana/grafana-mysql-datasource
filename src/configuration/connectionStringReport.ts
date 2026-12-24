import { type DataSourceSettings } from '@grafana/data';

import { type MySQLOptions } from '../types';

import { normalizeTLSMode, type ParsedConnection } from './connectionString';

export interface ReportEntry {
  name: string;
  detail: string;
}

export interface ConnectionStringReport {
  overridden: ReportEntry[];
  ignored: ReportEntry[];
}

/** Parameters the backend always drops because they allow unsafe behavior. */
const UNSAFE_PARAMS: Record<string, string> = {
  allowAllFiles: 'Allows reading any file on the Grafana server',
  allowOldPasswords: 'Uses the insecure pre-4.1 password hash',
  multiStatements: 'Allows several statements per query',
};

/**
 * Describes how Grafana changes a parsed connection string. Mirrors applyEnforcedSettings in
 * pkg/mysql/connstring.go; keep both in sync.
 */
export function buildConnectionStringReport(
  connection: ParsedConnection,
  options: DataSourceSettings<MySQLOptions>
): ConnectionStringReport {
  const { params } = connection;
  const jsonData = options.jsonData;
  const overridden: ReportEntry[] = [];
  const ignored: ReportEntry[] = [];

  const enforce = (name: string, expected: string, detail: string) => {
    if (params[name] !== undefined && params[name] !== expected) {
      overridden.push({ name: `${name}=${params[name]}`, detail });
    }
  };

  enforce('parseTime', 'true', 'Always true: Grafana needs native time values');
  enforce('loc', 'UTC', 'Always UTC: Grafana handles time zones');
  enforce('allowNativePasswords', 'true', 'Always true');

  if (params.allowCleartextPasswords !== undefined) {
    overridden.push({
      name: `allowCleartextPasswords=${params.allowCleartextPasswords}`,
      detail: `Uses the "Allow Cleartext Passwords" setting (${jsonData.allowCleartextPasswords ? 'on' : 'off'})`,
    });
  }

  const tlsFromSettings = jsonData.tlsAuth || jsonData.tlsAuthWithCACert || jsonData.tlsSkipVerify;
  if (params.tls !== undefined && tlsFromSettings) {
    overridden.push({ name: `tls=${normalizeTLSMode(params.tls)}`, detail: 'Uses the TLS settings below' });
  }

  if (params.time_zone !== undefined && jsonData.timezone) {
    overridden.push({ name: `time_zone=${params.time_zone}`, detail: 'Uses the "Session timezone" setting' });
  }

  for (const [name, reason] of Object.entries(UNSAFE_PARAMS)) {
    if (params[name] !== undefined) {
      ignored.push({ name: `${name}=${params[name]}`, detail: `Disabled for security: ${reason.toLowerCase()}` });
    }
  }

  const unusedFields: Array<[string, unknown]> = [
    ['Host URL', options.url],
    ['Database name', jsonData.database],
    ['Username', options.user],
    ['Password', options.secureJsonFields?.password],
  ];
  for (const [name, value] of unusedFields) {
    if (value) {
      ignored.push({ name, detail: 'Saved value is not used in connection string mode' });
    }
  }

  return { overridden, ignored };
}
