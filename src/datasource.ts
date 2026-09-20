import {
  CoreApp,
  DataQueryRequest,
  DataFrame,
  DataSourceInstanceSettings,
  FieldType,
  LegacyMetricFindQueryOptions,
  MetricFindValue,
  ScopedVars,
  dateTime,
} from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';
import { lastValueFrom } from 'rxjs';
import { interpolateQuery, isQueryReady, metadataValues } from './interpolation';
import { DEFAULT_QUERY, SigNozOptions, SigNozQuery, VariableQuery } from './types';

export class DataSource extends DataSourceWithBackend<SigNozQuery, SigNozOptions> {
  readonly defaultLimit: number;
  annotations = {
    getDefaultQuery: (): Partial<SigNozQuery> => ({
      mode: 'builder',
      signal: 'logs',
      format: 'logs',
      builder: { limit: 100 },
    }),
  };

  constructor(settings: DataSourceInstanceSettings<SigNozOptions>) {
    super(settings);
    this.defaultLimit = settings.jsonData.defaultLimit ?? 1000;
  }

  getDefaultQuery(_app: CoreApp): Partial<SigNozQuery> {
    return { ...DEFAULT_QUERY };
  }

  filterQuery(query: SigNozQuery): boolean {
    return isQueryReady(query);
  }

  applyTemplateVariables(query: SigNozQuery, scopedVars: ScopedVars): SigNozQuery {
    return interpolateQuery(query, (text, format) => getTemplateSrv().replace(text, scopedVars, format));
  }

  getQueryDisplayText(query: SigNozQuery): string {
    if (query.mode === 'trace') {
      return `Trace ${query.traceId ?? ''}`;
    }
    if (query.mode === 'builder') {
      return `${query.signal}: ${query.builder?.metric || query.builder?.aggregation || 'search'} ${query.builder?.filter ?? ''}`.trim();
    }
    return query.mode === 'raw' ? (query.rawQuery ?? '') : (query.expression ?? '');
  }

  async metricNames(searchText: string, start?: number, end?: number) {
    const response = await this.getResource<{ data: { metrics: Array<{ metricName: string; description?: string }> } }>(
      'metrics',
      { searchText, start, end }
    );
    return (response.data.metrics ?? []).map((metric) => ({
      label: metric.metricName,
      value: metric.metricName,
      description: metric.description,
    }));
  }

  async metricFindQuery(
    query: VariableQuery | string,
    options?: LegacyMetricFindQueryOptions
  ): Promise<MetricFindValue[]> {
    const model: VariableQuery = typeof query === 'string' ? { type: 'sql', sql: query } : query;
    const end = options?.range?.to ?? dateTime();
    const start = options?.range?.from ?? dateTime(end.valueOf() - 3600000);
    const replace = (text: string, format = 'raw') => getTemplateSrv().replace(text, options?.scopedVars, format);
    if (model.type !== 'sql') {
      const response = await this.getResource('fields/values', {
        signal: model.signal ?? 'logs',
        name: replace(model.field ?? 'service.name'),
        fieldContext: model.fieldContext ?? 'resource',
        fieldDataType: 'string',
        metricName: replace(model.metric ?? ''),
        existingQuery: replace(model.filter ?? '', 'sqlstring'),
        startUnixMilli: start.valueOf(),
        endUnixMilli: end.valueOf(),
      });
      return metadataValues(response);
    }
    if (!model.sql?.trim()) {
      return [];
    }
    const result = await lastValueFrom(
      this.query({
        requestId: 'signoz-variable',
        interval: '60s',
        intervalMs: 60000,
        maxDataPoints: 1000,
        range: { from: start, to: end, raw: { from: start, to: end } },
        scopedVars: options?.scopedVars ?? {},
        targets: [
          {
            refId: 'variable',
            mode: 'sql',
            format: 'table',
            expression: model.sql,
          },
        ],
      } as DataQueryRequest<SigNozQuery>)
    );
    if (result.errors?.length) {
      throw new Error(result.errors.map((e) => e.message).join('; '));
    }
    const items = new Map<string, MetricFindValue>();
    for (const frame of result.data as DataFrame[]) {
      const textField =
        frame.fields.find((f) => f.name === '__text') ??
        frame.fields.find((f) => f.type === FieldType.string) ??
        frame.fields[0];
      const valueField = frame.fields.find((f) => f.name === '__value') ?? textField;
      for (let i = 0; textField && i < frame.length; i++) {
        if (textField.values[i] != null) {
          const text = String(textField.values[i]);
          const value = String(valueField.values[i] ?? text);
          items.set(value, { text, value });
        }
      }
    }
    return [...items.values()];
  }
}
