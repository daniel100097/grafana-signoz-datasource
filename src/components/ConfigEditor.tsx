import React from "react";
import type { DataSourcePluginOptionsEditorProps } from "@grafana/data";
import {
  Alert,
  Field,
  FieldSet,
  Input,
  SecretInput,
  Switch,
  TextArea,
} from "@grafana/ui";
import type { SigNozOptions, SigNozSecureOptions } from "../types";

type Props = DataSourcePluginOptionsEditorProps<
  SigNozOptions,
  SigNozSecureOptions
>;

export function ConfigEditor({ options, onOptionsChange }: Props) {
  const update = (values: Partial<SigNozOptions>) =>
    onOptionsChange({
      ...options,
      jsonData: { ...options.jsonData, ...values },
    });
  const secret = (values: Partial<SigNozSecureOptions>) =>
    onOptionsChange({
      ...options,
      secureJsonData: { ...options.secureJsonData, ...values },
    });
  const resetSecret = (key: keyof SigNozSecureOptions) =>
    onOptionsChange({
      ...options,
      secureJsonFields: { ...options.secureJsonFields, [key]: false },
      secureJsonData: { ...options.secureJsonData, [key]: "" },
    });
  return (
    <div style={{ maxWidth: 800 }}>
      <Alert title="Connect to the SigNoz API" severity="info">
        Use your SigNoz application URL and a service account API key with
        permission to read telemetry. Queries run from the Grafana server.
        Requires the SigNoz v5 query API.
      </Alert>
      <FieldSet label="Connection">
        <Field
          label="SigNoz URL"
          description="Include any reverse-proxy base path. Example: https://your-instance.signoz.cloud"
        >
          <Input
            id="signoz-url"
            aria-label="SigNoz URL"
            placeholder="https://your-instance.signoz.cloud"
            value={options.jsonData.url ?? ""}
            onChange={(e) => update({ url: e.currentTarget.value })}
          />
        </Field>
        <Field
          label="API key"
          description="Stored encrypted by Grafana and sent only by the backend in the SIGNOZ-API-KEY header."
        >
          <SecretInput
            aria-label="API key"
            value={options.secureJsonData?.apiKey ?? ""}
            isConfigured={Boolean(options.secureJsonFields?.apiKey)}
            onChange={(e) => secret({ apiKey: e.currentTarget.value })}
            onReset={() => resetSecret("apiKey")}
          />
        </Field>
      </FieldSet>
      <FieldSet label="Query defaults">
        {(
          [
            ["timeout", "Request timeout (seconds)", 30, 1, 300],
            ["minStep", "Minimum step (seconds)", 15, 1, 3600],
            ["defaultLimit", "Default row limit", 1000, 1, 10000],
            ["maxResponseMB", "Maximum response (MiB)", 32, 1, 128],
          ] as const
        ).map(([key, label, fallback, min, max]) => (
          <Field key={key} label={label}>
            <Input
              aria-label={label}
              type="number"
              min={min}
              max={max}
              width={20}
              value={options.jsonData[key] ?? fallback}
              onChange={(e) =>
                update({
                  [key]:
                    e.currentTarget.value === ""
                      ? undefined
                      : Number(e.currentTarget.value),
                })
              }
            />
          </Field>
        ))}
      </FieldSet>
      <FieldSet label="TLS">
        <Field label="Use a custom CA certificate">
          <Switch
            aria-label="Use a custom CA certificate"
            value={options.jsonData.tlsAuthWithCACert ?? false}
            onChange={(e) =>
              update({ tlsAuthWithCACert: e.currentTarget.checked })
            }
          />
        </Field>
        {options.jsonData.tlsAuthWithCACert && (
          <Field
            label="CA certificate"
            description={
              options.secureJsonFields?.tlsCACert
                ? "A CA certificate is saved. Enter a replacement to update it."
                : "PEM-encoded CA certificate."
            }
          >
            <TextArea
              aria-label="CA certificate"
              rows={5}
              value={options.secureJsonData?.tlsCACert ?? ""}
              onChange={(e) => secret({ tlsCACert: e.currentTarget.value })}
            />
          </Field>
        )}
        <Field
          label="Skip TLS certificate verification"
          description="For development with a self-signed certificate. Prefer a custom CA for production."
        >
          <Switch
            aria-label="Skip TLS certificate verification"
            value={options.jsonData.tlsSkipVerify ?? false}
            onChange={(e) => update({ tlsSkipVerify: e.currentTarget.checked })}
          />
        </Field>
      </FieldSet>
    </div>
  );
}
