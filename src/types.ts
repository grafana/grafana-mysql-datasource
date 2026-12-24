import { type SQLOptions } from '@grafana/sql';

export type ConnectionType = 'params' | 'connectionString';

export interface MySQLOptions extends SQLOptions {
  allowCleartextPasswords?: boolean;
  connectionType?: ConnectionType;
  /** Display copy of the connection string with the password redacted. Never contains secrets. */
  connectionString?: string;
}

export interface MySQLSecureOptions {
  password?: string;
  connectionString?: string;
}
