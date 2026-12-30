/**
 * Parses MySQL connection strings for editor feedback. The backend (pkg/mysql/connstring.go) parses the
 * stored string again and is the source of truth; keep both parsers in sync.
 *
 * Supported formats:
 *   Go DSN:    user:pass@tcp(host:3306)/db?param=value
 *   URL:       mysql://user:pass@host:3306/db?param=value
 *   Key/value: host=host;port=3306;user=user;password=pass;database=db
 */

export const REDACTED_PASSWORD = '****';

const DEFAULT_PORT = '3306';
const URL_SCHEME_PATTERN = /^([a-zA-Z][a-zA-Z0-9+.-]*):\/\//;
const KEY_VALUE_PATTERN = /^\s*(host|server|port|user|uid|username|password|pwd|database|dbname|db|protocol)\s*=/i;
const PASSWORD_KEYS = ['password', 'pwd'];
const ALLOWED_TLS_MODES = ['true', 'false', 'preferred', 'skip-verify'];

export interface ParsedConnection {
  protocol: string;
  host: string;
  port?: string;
  user: string;
  password: string;
  database: string;
  params: Record<string, string>;
}

export type ParseResult = { ok: true; connection: ParsedConnection } | { ok: false; error: string };

class ConnectionStringError extends Error {}

export function parseConnectionString(raw: string): ParseResult {
  const input = raw.trim();
  if (input === '') {
    return { ok: false, error: 'Connection string is empty.' };
  }

  try {
    const connection = URL_SCHEME_PATTERN.test(input)
      ? parseURL(input)
      : KEY_VALUE_PATTERN.test(input)
        ? parseKeyValue(input)
        : parseDSN(input);
    validate(connection);
    return { ok: true, connection };
  } catch (e) {
    if (e instanceof ConnectionStringError) {
      return { ok: false, error: e.message };
    }
    // Unexpected errors may contain parts of the input, which includes credentials.
    return { ok: false, error: 'Connection string could not be parsed.' };
  }
}

/** Returns the connection string with its password replaced by REDACTED_PASSWORD, keeping the original format. */
export function redactConnectionString(raw: string): string {
  const input = raw.trim();

  if (URL_SCHEME_PATTERN.test(input)) {
    const authorityStart = input.indexOf('://') + 3;
    const pathStart = input.indexOf('/', authorityStart);
    const authority = input.slice(authorityStart, pathStart === -1 ? undefined : pathStart);
    const at = authority.lastIndexOf('@');
    const colon = authority.indexOf(':');
    if (at === -1 || colon === -1 || colon > at) {
      return input;
    }
    return input.slice(0, authorityStart + colon + 1) + REDACTED_PASSWORD + input.slice(authorityStart + at);
  }

  if (KEY_VALUE_PATTERN.test(input)) {
    const separator = input.includes(';') ? ';' : /\s+/;
    return input
      .split(separator)
      .map((pair) => {
        const [key] = pair.split('=', 1);
        return PASSWORD_KEYS.includes(key.trim().toLowerCase()) ? `${key}=${REDACTED_PASSWORD}` : pair;
      })
      .join(input.includes(';') ? ';' : ' ');
  }

  const credentials = locateDSNCredentials(input);
  if (!credentials || credentials.colon === -1) {
    return input;
  }
  return input.slice(0, credentials.colon + 1) + REDACTED_PASSWORD + input.slice(credentials.at);
}

function parseDSN(input: string): ParsedConnection {
  const slash = input.lastIndexOf('/');
  if (slash === -1) {
    throw new ConnectionStringError('Invalid DSN: missing "/" before the database name.');
  }

  const credentials = locateDSNCredentials(input);
  const userInfo = credentials ? input.slice(0, credentials.at) : '';
  const colon = userInfo.indexOf(':');
  const netAddr = input.slice(credentials ? credentials.at + 1 : 0, slash);
  const [database, query = ''] = splitOnce(input.slice(slash + 1), '?');

  let protocol = 'tcp';
  let address = '';
  if (netAddr !== '') {
    const match = /^(\w+)(?:\((.*)\))?$/.exec(netAddr);
    if (!match) {
      throw new ConnectionStringError('Invalid DSN: expected protocol(address), for example tcp(localhost:3306).');
    }
    protocol = match[1];
    address = match[2] ?? '';
  }

  const connection: ParsedConnection = {
    protocol,
    host: '',
    user: colon === -1 ? userInfo : userInfo.slice(0, colon),
    password: colon === -1 ? '' : userInfo.slice(colon + 1),
    database,
    params: parseQuery(query),
  };
  return withAddress(connection, address || (protocol === 'unix' ? '/tmp/mysql.sock' : '127.0.0.1'));
}

function parseURL(input: string): ParsedConnection {
  const scheme = URL_SCHEME_PATTERN.exec(input)![1].toLowerCase();
  if (scheme !== 'mysql') {
    throw new ConnectionStringError(`Unsupported scheme "${scheme}". Use mysql://.`);
  }

  let url: URL;
  try {
    url = new URL(input);
  } catch {
    throw new ConnectionStringError('Invalid mysql:// URL.');
  }
  if (url.hostname === '') {
    throw new ConnectionStringError('Invalid mysql:// URL: host is required.');
  }

  return {
    protocol: 'tcp',
    host: url.hostname,
    port: url.port || DEFAULT_PORT,
    user: safeDecode(url.username),
    password: safeDecode(url.password),
    database: safeDecode(url.pathname.replace(/^\//, '')),
    params: parseQuery(url.search.replace(/^\?/, '')),
  };
}

function parseKeyValue(input: string): ParsedConnection {
  const pairs = input.includes(';') ? input.split(';') : input.split(/\s+/);
  const connection: ParsedConnection = { protocol: '', host: '', user: '', password: '', database: '', params: {} };
  let port = '';

  for (const pair of pairs.map((p) => p.trim()).filter(Boolean)) {
    const [key, value] = splitOnce(pair, '=');
    if (value === undefined) {
      throw new ConnectionStringError('Invalid key/value pair: expected key=value.');
    }
    const trimmedValue = value.trim();
    switch (key.trim().toLowerCase()) {
      case 'host':
      case 'server':
        connection.host = trimmedValue;
        break;
      case 'port':
        port = trimmedValue;
        break;
      case 'protocol':
        connection.protocol = trimmedValue.toLowerCase();
        break;
      case 'user':
      case 'uid':
      case 'username':
        connection.user = trimmedValue;
        break;
      case 'password':
      case 'pwd':
        connection.password = trimmedValue;
        break;
      case 'database':
      case 'dbname':
      case 'db':
        connection.database = trimmedValue;
        break;
      default:
        connection.params[key.trim()] = trimmedValue;
    }
  }

  if (connection.host === '') {
    throw new ConnectionStringError('Host is required.');
  }
  if (connection.protocol === 'unix' || (connection.protocol === '' && connection.host.startsWith('/'))) {
    return { ...connection, protocol: 'unix' };
  }
  return { ...connection, protocol: connection.protocol || 'tcp', port: port || DEFAULT_PORT };
}

function validate(connection: ParsedConnection) {
  if (connection.protocol !== 'tcp' && connection.protocol !== 'unix') {
    throw new ConnectionStringError(`Unsupported protocol "${connection.protocol}". Use tcp or unix.`);
  }
  const tls = connection.params.tls;
  if (tls !== undefined && !ALLOWED_TLS_MODES.includes(normalizeTLSMode(tls))) {
    throw new ConnectionStringError(
      'Unsupported tls value. Use true, false, preferred, or skip-verify. Configure certificates in the TLS settings.'
    );
  }
}

/** Mirrors the driver's boolean parsing for the tls parameter. */
export function normalizeTLSMode(value: string): string {
  if (['1', 'true', 'TRUE', 'True'].includes(value)) {
    return 'true';
  }
  if (['0', 'false', 'FALSE', 'False'].includes(value)) {
    return 'false';
  }
  return value.toLowerCase();
}

/** Finds the user info boundaries the same way the Go driver does: the last "@" before the last "/". */
function locateDSNCredentials(input: string): { at: number; colon: number } | undefined {
  const slash = input.lastIndexOf('/');
  const at = slash === -1 ? -1 : input.lastIndexOf('@', slash);
  if (at === -1) {
    return undefined;
  }
  const colon = input.slice(0, at).indexOf(':');
  return { at, colon };
}

function withAddress(connection: ParsedConnection, address: string): ParsedConnection {
  if (connection.protocol !== 'tcp') {
    return { ...connection, host: address };
  }
  const match = /^(\[[^\]]+\]|[^:]*)(?::(\d*))?$/.exec(address);
  return { ...connection, host: match?.[1] ?? address, port: match?.[2] || DEFAULT_PORT };
}

function parseQuery(query: string): Record<string, string> {
  return Object.fromEntries(new URLSearchParams(query).entries());
}

function splitOnce(value: string, separator: string): [string, string | undefined] {
  const index = value.indexOf(separator);
  return index === -1 ? [value, undefined] : [value.slice(0, index), value.slice(index + 1)];
}

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    throw new ConnectionStringError('Invalid percent-encoding in mysql:// URL.');
  }
}
