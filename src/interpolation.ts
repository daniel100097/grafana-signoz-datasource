import type { SigNozQuery } from './types';

export type ReplaceVariables = (text: string, format?: string) => string;

// These macros use the backend's effective step, including during alert evaluation.
const backendMacro =
  /(\$__(?:from_ns|to_ns|interval_ms|interval_s|rate_interval|range_ms|range_s|timeFilter|timeInterval|interval|range|from|to)\b)/gu;

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function isUnknownArray(value: unknown): value is unknown[] {
  return Array.isArray(value);
}

export function preserveBackendMacros(replace: ReplaceVariables): ReplaceVariables {
  return (text, format) =>
    text
      .split(backendMacro)
      .map((part, index) => (index % 2 ? part : replace(part, format)))
      .join('');
}

// Parse JSON first so quotes/newlines in variable values cannot corrupt its syntax.
export function interpolateJSON(text: string, replace: ReplaceVariables): string {
  const walk = (value: unknown): unknown => {
    if (typeof value === 'string') {
      return replace(value);
    }
    if (isUnknownArray(value)) {
      return value.map((item) => walk(item));
    }
    if (isRecord(value)) {
      return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, walk(item)]));
    }
    return value;
  };
  try {
    return JSON.stringify(walk(JSON.parse(text)));
  } catch {
    // Preserve malformed input for the backend's actionable validation error.
    return text;
  }
}

export function interpolateQuery(query: SigNozQuery, replace: ReplaceVariables): SigNozQuery {
  replace = preserveBackendMacros(replace);
  const builder = query.builder;
  return {
    ...query,
    expression: replace(query.expression ?? '', query.mode === 'sql' ? 'sqlstring' : 'regex'),
    rawQuery:
      query.rawQuery !== undefined && query.rawQuery !== '' ? interpolateJSON(query.rawQuery, replace) : undefined,
    traceId: replace(query.traceId ?? '', 'raw'),
    legend: replace(query.legend ?? '', 'text'),
    builder: builder
      ? {
          ...builder,
          metric: replace(builder.metric ?? '', 'raw'),
          aggregation: replace(builder.aggregation ?? '', 'raw'),
          filter: replace(builder.filter ?? '', 'sqlstring'),
          groupBy: builder.groupBy?.map((v) => replace(v, 'raw')),
          selectFields: builder.selectFields?.map((v) => replace(v, 'raw')),
        }
      : undefined,
  };
}

export function metadataValues(response: unknown): Array<{ text: string; value: string }> {
  const values = isRecord(response) && isRecord(response.data) ? response.data.values : undefined;
  const flat = isUnknownArray(values)
    ? values
    : isRecord(values)
      ? Object.values(values).flatMap((v) => (isUnknownArray(v) ? v : []))
      : [];
  return [...new Set(flat.filter((v) => ['string', 'number', 'boolean'].includes(typeof v)).map(String))]
    .toSorted()
    .map((value) => ({ text: value, value }));
}

export function isQueryReady(query: SigNozQuery): boolean {
  if (query.hide === true) {
    return false;
  }
  switch (query.mode ?? 'promql') {
    case 'builder':
      return (query.signal ?? 'metrics') !== 'metrics' || Boolean(query.builder?.metric?.trim());
    case 'trace':
      return Boolean(query.traceId?.trim());
    case 'raw':
      return Boolean(query.rawQuery?.trim());
    case 'promql':
    case 'sql':
      return Boolean(query.expression?.trim());
    default:
      return false;
  }
}
