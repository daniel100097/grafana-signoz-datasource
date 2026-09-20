import type { DataSourceJsonData } from '@grafana/data';
import type { DataQuery } from '@grafana/schema';

export type QueryMode = 'promql' | 'builder' | 'sql' | 'raw' | 'trace';
export type Signal = 'metrics' | 'logs' | 'traces';
export type ResultFormat = 'time_series' | 'table' | 'logs' | 'trace';

export interface BuilderQuery {
  metric?: string;
  aggregation?: string;
  timeAggregation?: string;
  spaceAggregation?: string;
  temporality?: string;
  filter?: string;
  groupBy?: string[];
  selectFields?: string[];
  order?: 'asc' | 'desc';
  limit?: number;
  offset?: number;
  cursor?: string;
}

export interface SigNozQuery extends DataQuery {
  mode?: QueryMode;
  signal?: Signal;
  format?: ResultFormat;
  expression?: string;
  rawQuery?: string;
  traceId?: string;
  legend?: string;
  step?: number;
  builder?: BuilderQuery;
}

export interface SigNozOptions extends DataSourceJsonData {
  url?: string;
  timeout?: number;
  minStep?: number;
  defaultLimit?: number;
  maxResponseMB?: number;
  tlsSkipVerify?: boolean;
  tlsAuthWithCACert?: boolean;
}

export interface SigNozSecureOptions {
  apiKey?: string;
  tlsCACert?: string;
}

export interface VariableQuery {
  type?: 'field_values' | 'sql';
  signal?: Signal;
  field?: string;
  fieldContext?: string;
  metric?: string;
  filter?: string;
  sql?: string;
}

export const DEFAULT_QUERY: Partial<SigNozQuery> = {
  mode: 'promql',
  signal: 'metrics',
  format: 'time_series',
  expression: '',
};

export const RAW_EXAMPLE = JSON.stringify(
  {
    requestType: 'time_series',
    compositeQuery: {
      queries: [{ type: 'promql', spec: { name: 'A', query: 'vector(1)' } }],
    },
  },
  null,
  2
);
