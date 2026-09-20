import React from "react";
import { Field, Input, Select, TextArea } from "@grafana/ui";
import type { Signal, VariableQuery } from "../types";

interface Props {
  query: VariableQuery;
  onChange: (query: VariableQuery, definition: string) => void;
}

export function VariableQueryEditor({ query, onChange }: Props) {
  const update = (values: Partial<VariableQuery>) => {
    const next = { ...query, ...values };
    onChange(
      next,
      next.type === "sql"
        ? (next.sql ?? "")
        : `${next.signal ?? "logs"}: ${next.field ?? "service.name"}`,
    );
  };
  return (
    <div>
      <Field label="Variable query type">
        <Select
          aria-label="Variable query type"
          value={query.type ?? "field_values"}
          options={[
            { label: "Attribute values", value: "field_values" },
            { label: "SQL query", value: "sql" },
          ]}
          onChange={(v) => update({ type: v.value as VariableQuery["type"] })}
        />
      </Field>
      {query.type === "sql" ? (
        <Field
          label="Variable SQL"
          description="Return one column, or columns named __text and __value. Add LIMIT to bound results."
        >
          <TextArea
            aria-label="Variable SQL"
            rows={5}
            value={query.sql ?? ""}
            placeholder="SELECT DISTINCT service_name AS __text FROM ... LIMIT 1000"
            onChange={(e) => update({ sql: e.currentTarget.value })}
          />
        </Field>
      ) : (
        <>
          <Field label="Signal">
            <Select<Signal>
              aria-label="Variable signal"
              value={query.signal ?? "logs"}
              options={["logs", "traces", "metrics"].map((value) => ({
                label: value,
                value: value as Signal,
              }))}
              onChange={(v) => update({ signal: v.value })}
            />
          </Field>
          <Field label="Attribute name">
            <Input
              aria-label="Attribute name"
              value={query.field ?? "service.name"}
              onChange={(e) => update({ field: e.currentTarget.value })}
            />
          </Field>
          <Field label="Attribute context">
            <Select
              aria-label="Attribute context"
              value={query.fieldContext ?? "resource"}
              options={["resource", "attribute", "scope", ""].map((value) => ({
                label: value || "Any",
                value,
              }))}
              onChange={(v) => update({ fieldContext: v.value })}
            />
          </Field>
          {query.signal === "metrics" && (
            <Field label="Metric name">
              <Input
                aria-label="Variable metric name"
                value={query.metric ?? ""}
                onChange={(e) => update({ metric: e.currentTarget.value })}
              />
            </Field>
          )}
          <Field
            label="Filter"
            description="Optional SigNoz filter. Dashboard variables are supported."
          >
            <Input
              aria-label="Variable filter"
              value={query.filter ?? ""}
              onChange={(e) => update({ filter: e.currentTarget.value })}
            />
          </Field>
        </>
      )}
    </div>
  );
}
