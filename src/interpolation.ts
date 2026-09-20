import type { SigNozQuery } from "./types";

export type ReplaceVariables = (text: string, format?: string) => string;

// Parse JSON first so quotes/newlines in variable values cannot corrupt its syntax.
export function interpolateJSON(
  text: string,
  replace: ReplaceVariables,
): string {
  const walk = (value: unknown): unknown => {
    if (typeof value === "string") {
      return replace(value);
    }
    if (Array.isArray(value)) {
      return value.map(walk);
    }
    if (value && typeof value === "object") {
      return Object.fromEntries(
        Object.entries(value).map(([key, item]) => [key, walk(item)]),
      );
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

export function interpolateQuery(
  query: SigNozQuery,
  replace: ReplaceVariables,
): SigNozQuery {
  const builder = query.builder;
  return {
    ...query,
    expression: replace(
      query.expression ?? "",
      query.mode === "sql" ? "sqlstring" : "regex",
    ),
    rawQuery: query.rawQuery
      ? interpolateJSON(query.rawQuery, replace)
      : undefined,
    traceId: replace(query.traceId ?? "", "raw"),
    legend: replace(query.legend ?? "", "text"),
    builder: builder
      ? {
          ...builder,
          metric: replace(builder.metric ?? "", "raw"),
          aggregation: replace(builder.aggregation ?? "", "raw"),
          filter: replace(builder.filter ?? "", "sqlstring"),
          groupBy: builder.groupBy?.map((v) => replace(v, "raw")),
          selectFields: builder.selectFields?.map((v) => replace(v, "raw")),
        }
      : undefined,
  };
}

export function metadataValues(
  response: unknown,
): Array<{ text: string; value: string }> {
  const object = response as { data?: { values?: unknown } };
  const values = object?.data?.values;
  const flat = Array.isArray(values)
    ? values
    : values && typeof values === "object"
      ? Object.values(values).flatMap((v) => (Array.isArray(v) ? v : []))
      : [];
  return [
    ...new Set(
      flat
        .filter((v) => ["string", "number", "boolean"].includes(typeof v))
        .map(String),
    ),
  ]
    .sort()
    .map((value) => ({ text: value, value }));
}

export function isQueryReady(query: SigNozQuery): boolean {
  if (query.hide) {
    return false;
  }
  switch (query.mode ?? "promql") {
    case "builder":
      return (
        query.signal !== "metrics" || Boolean(query.builder?.metric?.trim())
      );
    case "trace":
      return Boolean(query.traceId?.trim());
    case "raw":
      return Boolean(query.rawQuery?.trim());
    default:
      return Boolean(query.expression?.trim());
  }
}
