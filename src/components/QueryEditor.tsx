import React from 'react';
import type { QueryEditorProps, SelectableValue } from '@grafana/data';
import { Alert, AsyncSelect, Button, Field, Input, Select, Stack, TextArea } from '@grafana/ui';
import type { DataSource } from '../datasource';
import { BuilderQuery, QueryMode, RAW_EXAMPLE, ResultFormat, SigNozOptions, SigNozQuery, Signal } from '../types';

type Props = QueryEditorProps<DataSource, SigNozQuery, SigNozOptions>;
const modes: Array<SelectableValue<QueryMode>> = [
  { label: 'PromQL', value: 'promql' },
  { label: 'Query builder', value: 'builder' },
  { label: 'ClickHouse SQL', value: 'sql' },
  { label: 'Raw SigNoz JSON', value: 'raw' },
  { label: 'Trace ID', value: 'trace' },
];
const list = (text: string) => text.split(',');

export function QueryEditor({ query, onChange, onRunQuery, datasource, range }: Props) {
  const mode = query.mode ?? 'promql';
  const signal = query.signal ?? 'metrics';
  const format =
    query.format ??
    (mode === 'trace'
      ? 'trace'
      : mode === 'sql' || signal === 'traces'
        ? 'table'
        : signal === 'logs'
          ? 'logs'
          : 'time_series');
  const builder = query.builder ?? {};
  const update = (change: Partial<SigNozQuery>) => onChange({ ...query, ...change });
  const updateBuilder = (change: Partial<BuilderQuery>) => update({ builder: { ...builder, ...change } });
  const formats: Array<SelectableValue<ResultFormat>> = [
    { label: 'Time series', value: 'time_series' },
    { label: 'Table', value: 'table' },
  ];
  if (signal === 'logs' && mode !== 'promql') {
    formats.push({ label: 'Logs', value: 'logs' });
  }
  if (signal === 'traces' && mode !== 'promql') {
    formats.push({ label: 'Trace', value: 'trace' });
  }
  let jsonError = '';
  if (mode === 'raw' && query.rawQuery !== undefined && query.rawQuery !== '') {
    try {
      JSON.parse(query.rawQuery);
    } catch {
      jsonError = 'Enter valid JSON. Paste a v5 query_range request from SigNoz; Grafana supplies the time range.';
    }
  }
  const runOnKey = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey || e.shiftKey)) {
      e.preventDefault();
      onRunQuery();
    }
  };
  const selectString = (label: string, key: keyof BuilderQuery, values: string[], fallback: string) => (
    <Field label={label}>
      <Select
        aria-label={label}
        width={24}
        options={values.map((value) => ({ label: value, value }))}
        value={String(builder[key] ?? fallback)}
        onChange={(v) => updateBuilder({ [key]: v.value })}
      />
    </Field>
  );
  return (
    <div style={{ padding: '8px 0' }}>
      <Stack direction="row" wrap="wrap" gap={2}>
        <Field label="Query type">
          <Select
            aria-label="Query type"
            width={25}
            options={modes}
            value={mode}
            onChange={(v) =>
              update({
                mode: v.value,
                signal: v.value === 'trace' ? 'traces' : signal,
                format: v.value === 'trace' ? 'trace' : v.value === 'sql' ? 'table' : 'time_series',
              })
            }
          />
        </Field>
        {(mode === 'builder' || mode === 'raw' || mode === 'sql') && (
          <Field label="Signal">
            <Select<Signal>
              aria-label="Signal"
              width={20}
              options={(['metrics', 'logs', 'traces'] as const).map((value) => ({
                label: value,
                value,
              }))}
              value={signal}
              onChange={(v) =>
                update({
                  signal: v.value,
                  format: v.value === 'logs' ? 'logs' : v.value === 'traces' ? 'table' : 'time_series',
                })
              }
            />
          </Field>
        )}
        {mode !== 'trace' && (
          <Field label="Result format">
            <Select
              aria-label="Result format"
              width={20}
              options={formats}
              value={format}
              onChange={(v) => update({ format: v.value })}
            />
          </Field>
        )}
      </Stack>
      {mode === 'trace' && (
        <Field
          label="Trace ID"
          description="32 hexadecimal characters. Looks up the trace independently of the dashboard time range."
        >
          <Input
            aria-label="Trace ID"
            onKeyDown={runOnKey}
            value={query.traceId ?? ''}
            placeholder="0123456789abcdef0123456789abcdef"
            onChange={(e) => update({ traceId: e.currentTarget.value.trim() })}
          />
        </Field>
      )}
      {(mode === 'promql' || mode === 'sql') && (
        <Field
          label={mode === 'sql' ? 'SQL query' : 'PromQL expression'}
          description={
            mode === 'sql'
              ? 'Executed by SigNoz. Use $__timeFilter(timestamp) and $__timeInterval(timestamp) for time-aware SQL.'
              : 'Example: sum by (service_name) (rate(signoz_calls_total[$__rate_interval]))'
          }
        >
          <TextArea
            aria-label={mode === 'sql' ? 'SQL query' : 'PromQL expression'}
            onKeyDown={runOnKey}
            rows={5}
            style={{ fontFamily: 'monospace' }}
            value={query.expression ?? ''}
            placeholder={mode === 'sql' ? 'SELECT 1 AS value' : 'vector(1)'}
            onChange={(e) => update({ expression: e.currentTarget.value })}
          />
        </Field>
      )}
      {mode === 'raw' && (
        <Field
          label="SigNoz v5 request"
          invalid={Boolean(jsonError)}
          error={jsonError}
          description="Supports composite queries, formulas, joins, and advanced builder settings. The backend always supplies start/end from Grafana and fills omitted steps."
        >
          <TextArea
            aria-label="SigNoz v5 request"
            onKeyDown={runOnKey}
            rows={12}
            style={{ fontFamily: 'monospace' }}
            value={query.rawQuery ?? ''}
            placeholder={RAW_EXAMPLE}
            onChange={(e) => update({ rawQuery: e.currentTarget.value })}
          />
        </Field>
      )}
      {mode === 'builder' && (
        <>
          {signal === 'metrics' ? (
            <>
              <Field label="Metric name">
                <AsyncSelect<string>
                  aria-label="Metric name"
                  placeholder="Search or enter a metric name"
                  value={builder.metric ?? ''}
                  defaultOptions
                  allowCustomValue
                  loadOptions={(text) => datasource.metricNames(text, range?.from.valueOf(), range?.to.valueOf())}
                  onChange={(value) => updateBuilder({ metric: value.value })}
                  onCreateOption={(value) => updateBuilder({ metric: value })}
                />
              </Field>
              <Stack direction="row" wrap="wrap" gap={2}>
                {selectString(
                  'Time aggregation',
                  'timeAggregation',
                  ['avg', 'sum', 'min', 'max', 'count', 'rate', 'increase', 'latest'],
                  'avg'
                )}
                {selectString(
                  'Space aggregation',
                  'spaceAggregation',
                  ['sum', 'avg', 'min', 'max', 'count', 'p50', 'p90', 'p95', 'p99'],
                  'sum'
                )}
                {selectString('Temporality', 'temporality', ['Unspecified', 'Cumulative', 'Delta'], 'Unspecified')}
              </Stack>
            </>
          ) : (
            (format === 'time_series' || format === 'table') && (
              <Field
                label="Aggregation"
                description={
                  format === 'table'
                    ? 'Leave empty to list individual records, or use count(), avg(duration_nano), etc.'
                    : 'Examples: count(), rate(), p99(duration_nano). Defaults to count().'
                }
              >
                <Input
                  aria-label="Aggregation"
                  onKeyDown={runOnKey}
                  placeholder={format === 'table' ? 'List records (no aggregation)' : 'count()'}
                  value={builder.aggregation ?? ''}
                  onChange={(e) => updateBuilder({ aggregation: e.currentTarget.value })}
                />
              </Field>
            )
          )}
          <Field
            label="Filter"
            description="SigNoz filter syntax. Example: service.name = 'checkout' AND severity_text = 'ERROR'. For variables: service.name IN [${service:sqlstring}]."
          >
            <TextArea
              aria-label="Filter"
              onKeyDown={runOnKey}
              rows={2}
              value={builder.filter ?? ''}
              onChange={(e) => updateBuilder({ filter: e.currentTarget.value })}
            />
          </Field>
          <Field label="Group by" description="Comma-separated attribute names, for example service.name, host.name.">
            <Input
              aria-label="Group by"
              onKeyDown={runOnKey}
              value={builder.groupBy?.join(',') ?? ''}
              onChange={(e) => updateBuilder({ groupBy: list(e.currentTarget.value) })}
            />
          </Field>
          <Stack direction="row" wrap="wrap" gap={2}>
            <Field label="Row limit">
              <Input
                aria-label="Row limit"
                onKeyDown={runOnKey}
                type="number"
                width={18}
                min={1}
                max={10000}
                value={builder.limit ?? datasource.defaultLimit}
                onChange={(e) =>
                  updateBuilder({
                    limit: e.currentTarget.value === '' ? undefined : Number(e.currentTarget.value),
                  })
                }
              />
            </Field>
            {signal !== 'metrics' && selectString('Order', 'order', ['desc', 'asc'], 'desc')}
          </Stack>
          <details>
            <summary>Advanced record options</summary>
            <Field label="Select fields" description="Comma-separated names. Empty selects all available fields.">
              <Input
                aria-label="Select fields"
                onKeyDown={runOnKey}
                value={builder.selectFields?.join(',') ?? ''}
                onChange={(e) => updateBuilder({ selectFields: list(e.currentTarget.value) })}
              />
            </Field>
            <Field label="Offset">
              <Input
                aria-label="Offset"
                onKeyDown={runOnKey}
                type="number"
                min={0}
                value={builder.offset ?? 0}
                onChange={(e) => updateBuilder({ offset: Number(e.currentTarget.value) })}
              />
            </Field>
            <Field
              label="Cursor"
              description="Paste nextCursor from Query Inspector to retrieve another page without changing the time range."
            >
              <Input
                aria-label="Cursor"
                onKeyDown={runOnKey}
                value={builder.cursor ?? ''}
                onChange={(e) => updateBuilder({ cursor: e.currentTarget.value })}
              />
            </Field>
          </details>
        </>
      )}
      {mode !== 'trace' && (
        <Stack direction="row" wrap="wrap" gap={2}>
          <Field label="Legend" description="Use {{service.name}} or {{query}}.">
            <Input
              aria-label="Legend"
              onKeyDown={runOnKey}
              width={35}
              placeholder="Automatic"
              value={query.legend ?? ''}
              onChange={(e) => update({ legend: e.currentTarget.value })}
            />
          </Field>
          <Field label="Minimum step (seconds)" description="0 uses the datasource default and Grafana interval.">
            <Input
              aria-label="Minimum query step"
              onKeyDown={runOnKey}
              width={20}
              type="number"
              min={0}
              value={query.step ?? 0}
              onChange={(e) => update({ step: Number(e.currentTarget.value) })}
            />
          </Field>
        </Stack>
      )}
      {format === 'trace' && mode !== 'trace' && (
        <Alert title="Trace search" severity="info">
          Use a filter for a single trace to render its spans. For a complete trace lookup, use the Trace ID query type.
        </Alert>
      )}
      <Stack direction="row" gap={1}>
        <Button aria-label="Run SigNoz query" size="sm" icon="play" onClick={onRunQuery} disabled={Boolean(jsonError)}>
          Run query
        </Button>
        {(mode === 'promql' || mode === 'sql' || mode === 'raw') && (
          <Button
            size="sm"
            variant="secondary"
            onClick={() =>
              update(
                mode === 'raw'
                  ? { rawQuery: RAW_EXAMPLE }
                  : {
                      expression: mode === 'sql' ? 'SELECT 1 AS value' : 'vector(1)',
                    }
              )
            }
          >
            Load example
          </Button>
        )}
      </Stack>
    </div>
  );
}
