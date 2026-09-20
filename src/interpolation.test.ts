import { describe, expect, it } from 'vitest';
import { interpolateJSON, interpolateQuery, isQueryReady, metadataValues } from './interpolation';

describe('query interpolation', () => {
  it('preserves valid JSON when variable values contain quotes and newlines', () => {
    const result = interpolateJSON('{"query":"$value","limit":10,"enabled":true}', (text) =>
      text.replace('$value', 'quote"\nnewline')
    );
    expect(JSON.parse(result)).toEqual({
      query: 'quote"\nnewline',
      limit: 10,
      enabled: true,
    });
  });
  it('leaves malformed JSON available for backend validation', () => {
    expect(interpolateJSON('{bad', () => '')).toBe('{bad');
  });
  it('uses SQL escaping for filters and SQL, regex escaping for PromQL', () => {
    const formats: Array<string | undefined> = [];
    const result = interpolateQuery(
      {
        refId: 'A',
        mode: 'sql',
        expression: '$service',
        builder: { filter: '$service', groupBy: ['$attribute'] },
      },
      (text, format) => {
        formats.push(format);
        return text.replace('$service', "'checkout'");
      }
    );
    expect(result.expression).toBe("'checkout'");
    expect(result.builder?.filter).toBe("'checkout'");
    expect(formats[0]).toBe('sqlstring');
    const prom = interpolateQuery({ refId: 'A', expression: '$service' }, (text, format) => `${format}:${text}`);
    expect(prom.expression).toBe('regex:$service');
  });
  it('does not mutate saved query state', () => {
    const query = {
      refId: 'A',
      builder: { groupBy: ['$group'], filter: '$filter' },
    };
    interpolateQuery(query, () => 'changed');
    expect(query.builder.groupBy).toEqual(['$group']);
  });
  it('preserves backend interval macros when interpolating dashboard variables', () => {
    const result = interpolateQuery(
      { refId: 'A', expression: 'rate($metric[$__rate_interval]) + $__interval_ms' },
      (text) =>
        text.replace('$metric', 'requests_total').replaceAll('$__rate_interval', '1s').replaceAll('$__interval_ms', '1')
    );
    expect(result.expression).toBe('rate(requests_total[$__rate_interval]) + $__interval_ms');
  });
});

describe('metadata variables', () => {
  it('flattens SigNoz typed values and removes duplicates', () => {
    expect(
      metadataValues({
        data: {
          values: {
            stringValues: ['beta', 'alpha', 'beta'],
            numberValues: [3],
            boolValues: [false],
          },
        },
      })
    ).toEqual([
      { text: '3', value: '3' },
      { text: 'alpha', value: 'alpha' },
      { text: 'beta', value: 'beta' },
      { text: 'false', value: 'false' },
    ]);
  });
  it('handles empty metadata without inventing values', () => {
    expect(metadataValues({ data: { values: null } })).toEqual([]);
  });
  it('ignores malformed response shapes and non-scalar values', () => {
    expect(metadataValues(null)).toEqual([]);
    expect(metadataValues({ data: ['invalid'] })).toEqual([]);
    expect(metadataValues({ data: { values: { stringValues: 'invalid' } } })).toEqual([]);
    expect(metadataValues({ data: { values: [null, {}, ['nested'], 'service', 0, false] } })).toEqual([
      { text: '0', value: '0' },
      { text: 'false', value: 'false' },
      { text: 'service', value: 'service' },
    ]);
  });
});

describe('query readiness', () => {
  it('skips hidden and unconfigured queries', () => {
    expect(isQueryReady({ refId: 'A', hide: true, expression: 'up' })).toBe(false);
    expect(isQueryReady({ refId: 'A' })).toBe(false);
    expect(isQueryReady({ refId: 'A', mode: 'trace' })).toBe(false);
    expect(isQueryReady({ refId: 'A', mode: 'builder', signal: 'metrics' })).toBe(false);
  });
  it('allows an empty log filter', () => {
    expect(isQueryReady({ refId: 'A', mode: 'builder', signal: 'logs' })).toBe(true);
  });
});
