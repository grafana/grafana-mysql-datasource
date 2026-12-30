import { parseConnectionString, redactConnectionString } from './connectionString';
import fixtures from './testdata/connectionStrings.json';

describe('parseConnectionString', () => {
  it.each(fixtures.valid)('parses $name', ({ raw, protocol, host, port, user, password, database, params }) => {
    const result = parseConnectionString(raw);

    expect(result).toEqual({
      ok: true,
      connection: { protocol, host, user, password, database, params, ...(port ? { port } : {}) },
    });
  });

  it.each(fixtures.invalid)('rejects $name without leaking credentials', ({ raw }) => {
    const result = parseConnectionString(raw);

    expect(result.ok).toBe(false);
    expect(JSON.stringify(result)).not.toContain('s3cr3t');
  });

  it.each(['true', '1', 'False', 'preferred', 'SKIP-VERIFY'])('accepts tls=%s', (mode) => {
    expect(parseConnectionString(`root@tcp(localhost)/db?tls=${mode}`).ok).toBe(true);
  });
});

describe('redactConnectionString', () => {
  it.each(fixtures.valid)('redacts $name', ({ raw, redacted }) => {
    expect(redactConnectionString(raw)).toBe(redacted);
  });

  it('never keeps the password', () => {
    for (const { raw, password } of fixtures.valid) {
      if (password) {
        expect(redactConnectionString(raw)).not.toContain(password);
      }
    }
  });
});
