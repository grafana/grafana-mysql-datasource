import { css } from '@emotion/css';
import React, { useState } from 'react';

import {
  type DataSourcePluginOptionsEditorProps,
  type GrafanaTheme2,
  updateDatasourcePluginResetOption,
} from '@grafana/data';
import { Button, Field, Input, Stack, Text, useStyles2 } from '@grafana/ui';

import { type MySQLOptions, type MySQLSecureOptions } from '../types';

import { parseConnectionString, redactConnectionString, type ParsedConnection } from './connectionString';
import { buildConnectionStringReport, type ReportEntry } from './connectionStringReport';

type Props = DataSourcePluginOptionsEditorProps<MySQLOptions, MySQLSecureOptions> & { width: number };

export const ConnectionStringSettings = (props: Props) => {
  const { options, onOptionsChange, width } = props;
  const [draft, setDraft] = useState('');
  const isConfigured = Boolean(options.secureJsonFields?.connectionString);

  // The secure value is write-only, so saved configurations are described from the redacted copy.
  const source = isConfigured ? (options.jsonData.connectionString ?? '') : draft;
  const result = source ? parseConnectionString(source) : undefined;
  const error = !isConfigured && result && !result.ok ? result.error : undefined;

  const onCommit = () => {
    const parsed = parseConnectionString(draft);
    if (!parsed.ok) {
      return;
    }
    onOptionsChange({
      ...options,
      jsonData: { ...options.jsonData, connectionString: redactConnectionString(draft) },
      secureJsonData: { ...options.secureJsonData, connectionString: draft.trim() },
    });
  };

  const onReset = () => {
    setDraft('');
    updateDatasourcePluginResetOption(
      { ...props, options: { ...options, jsonData: { ...options.jsonData, connectionString: '' } } },
      'connectionString'
    );
  };

  return (
    <Stack direction="column" gap={2}>
      <Field
        noMargin
        required
        label="Connection string"
        description="Go DSN (user:pass@tcp(host:3306)/db), mysql:// URL, or key=value pairs. TLS certificates are configured separately."
        invalid={Boolean(error)}
        error={error}
      >
        {isConfigured ? (
          <Input
            width={width}
            readOnly
            value={options.jsonData.connectionString || 'configured'}
            aria-label="Saved connection string"
            addonAfter={
              <Button variant="secondary" onClick={onReset}>
                Reset
              </Button>
            }
          />
        ) : (
          <Input
            width={width}
            type="password"
            autoComplete="off"
            spellCheck={false}
            value={draft}
            placeholder="user:password@tcp(localhost:3306)/database"
            aria-label="Connection string"
            onChange={(e) => setDraft(e.currentTarget.value)}
            onBlur={onCommit}
          />
        )}
      </Field>

      {result?.ok && <ConnectionStringFeedback connection={result.connection} options={options} />}
    </Stack>
  );
};

const ConnectionStringFeedback = ({
  connection,
  options,
}: {
  connection: ParsedConnection;
  options: Props['options'];
}) => {
  const styles = useStyles2(getStyles);
  const { overridden, ignored } = buildConnectionStringReport(connection, options);

  const parsed: ReportEntry[] = [
    { name: 'Protocol', detail: connection.protocol },
    { name: connection.protocol === 'unix' ? 'Socket' : 'Host', detail: connection.host },
    ...(connection.port ? [{ name: 'Port', detail: connection.port }] : []),
    { name: 'User', detail: connection.user || '(not set)' },
    { name: 'Password', detail: connection.password ? '[set]' : '[not set]' },
    { name: 'Database', detail: connection.database || '(not set)' },
    ...Object.entries(connection.params).map(([name, value]) => ({ name, detail: value })),
  ];

  return (
    <div className={styles.feedback} data-testid="connection-string-feedback">
      <FeedbackSection title="Parsed" entries={parsed} />
      <FeedbackSection title="Overridden by Grafana" entries={overridden} />
      <FeedbackSection title="Ignored" entries={ignored} />
    </div>
  );
};

const FeedbackSection = ({ title, entries }: { title: string; entries: ReportEntry[] }) => {
  const styles = useStyles2(getStyles);
  if (entries.length === 0) {
    return null;
  }
  return (
    <section aria-label={title}>
      <Text element="h6" weight="medium">
        {title}
      </Text>
      <dl className={styles.list}>
        {entries.map(({ name, detail }) => (
          <React.Fragment key={name}>
            <dt>
              <code>{name}</code>
            </dt>
            <dd>{detail}</dd>
          </React.Fragment>
        ))}
      </dl>
    </section>
  );
};

const getStyles = (theme: GrafanaTheme2) => ({
  feedback: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(2),
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    maxWidth: theme.spacing(80),
  }),
  list: css({
    display: 'grid',
    gridTemplateColumns: 'max-content 1fr',
    columnGap: theme.spacing(2),
    rowGap: theme.spacing(0.5),
    margin: 0,
    dd: { margin: 0, wordBreak: 'break-all' },
  }),
});
