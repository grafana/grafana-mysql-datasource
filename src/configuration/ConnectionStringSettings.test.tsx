import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';

import { type DataSourceSettings } from '@grafana/data';

import { type MySQLOptions, type MySQLSecureOptions } from '../types';

import { ConnectionStringSettings } from './ConnectionStringSettings';

type Options = DataSourceSettings<MySQLOptions, MySQLSecureOptions>;

const baseOptions = (overrides: Partial<Options> = {}) =>
  ({
    jsonData: { connectionType: 'connectionString' },
    secureJsonData: {},
    secureJsonFields: {},
    ...overrides,
  }) as Options;

const setup = (options: Options) => {
  const onOptionsChange = jest.fn();
  render(<ConnectionStringSettings options={options} onOptionsChange={onOptionsChange} width={40} />);
  return { onOptionsChange };
};

describe('ConnectionStringSettings', () => {
  it('stores the full string as secure data and a redacted copy in jsonData', () => {
    const { onOptionsChange } = setup(baseOptions());
    const input = screen.getByLabelText('Connection string');

    fireEvent.change(input, { target: { value: 'root:secret@tcp(localhost:3306)/metrics' } });
    fireEvent.blur(input);

    const saved: Options = onOptionsChange.mock.calls[0][0];
    expect(saved.secureJsonData?.connectionString).toBe('root:secret@tcp(localhost:3306)/metrics');
    expect(saved.jsonData.connectionString).toBe('root:****@tcp(localhost:3306)/metrics');
  });

  it('shows parsed fields without revealing the password', () => {
    setup(baseOptions());

    fireEvent.change(screen.getByLabelText('Connection string'), {
      target: { value: 'mysql://root:secret@db.example.com/metrics' },
    });

    const feedback = screen.getByTestId('connection-string-feedback');
    expect(feedback).toHaveTextContent('db.example.com');
    expect(feedback).toHaveTextContent('[set]');
    expect(feedback).not.toHaveTextContent('secret');
  });

  it('shows an error and does not save an invalid string', () => {
    const { onOptionsChange } = setup(baseOptions());
    const input = screen.getByLabelText('Connection string');

    fireEvent.change(input, { target: { value: 'postgresql://root:secret@localhost/metrics' } });
    fireEvent.blur(input);

    expect(screen.getByText(/Unsupported scheme "postgresql"/)).toBeInTheDocument();
    expect(onOptionsChange).not.toHaveBeenCalled();
  });

  it('shows the redacted copy of a saved string and resets both copies', () => {
    const { onOptionsChange } = setup(
      baseOptions({
        jsonData: {
          connectionType: 'connectionString',
          connectionString: 'root:****@tcp(localhost)/metrics',
        } as MySQLOptions,
        secureJsonFields: { connectionString: true },
      })
    );

    expect(screen.getByLabelText('Saved connection string')).toHaveValue('root:****@tcp(localhost)/metrics');

    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));

    const saved: Options = onOptionsChange.mock.calls[0][0];
    expect(saved.jsonData.connectionString).toBe('');
    expect(saved.secureJsonFields.connectionString).toBe(false);
    expect(saved.secureJsonData?.connectionString).toBe('');
  });
});
