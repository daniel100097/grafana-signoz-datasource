import { expect, test, type Response } from '@playwright/test';

function isQueryResponse(response: Response): boolean {
  return response.url().includes('/api/ds/query') && response.request().method() === 'POST';
}

test.beforeEach(async ({ page }) => {
  await page.goto('/login');
  await page.getByLabel(/Email or username|Username or email/iu).fill('admin');
  await page.getByLabel('Password', { exact: true }).fill('admin');
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  const skip = page.getByRole('button', { name: 'Skip', exact: true });
  await expect(skip).toBeVisible();
  await skip.click();
});

test('configuration editor authenticates without exposing the key', async ({ page }) => {
  await page.goto('/connections/datasources/edit/signoz-demo');
  await expect(page.getByLabel('SigNoz URL', { exact: true })).toHaveValue('http://signoz-fixture:8080');
  await expect(page.getByLabel('API key', { exact: true })).not.toHaveValue('fixture-key-for-local-tests');
  await page.getByRole('button', { name: 'Save & test' }).click();
  await expect(page.getByText('Successfully authenticated with SigNoz and queried the v5 API')).toBeVisible();
});

test('provisioned dashboard renders metrics, logs, and span tables', async ({ page }) => {
  const variables = page.waitForResponse((r) => r.url().includes('/resources/fields/values'));
  await page.goto('/d/signoz-overview/signoz-overview');
  expect((await variables).status()).toBe(200);
  await expect(page.getByText('Log volume by service', { exact: true })).toBeVisible();
  await expect(page.getByText('Order completed', { exact: false }).first()).toBeVisible();
  await expect(page.getByText('Inventory lookup failed', { exact: false }).first()).toBeVisible();
  await page.getByText('Recent spans — select a trace ID to explore', { exact: true }).scrollIntoViewIfNeeded();
  await expect(page.getByText('GET /orders', { exact: true }).first()).toBeVisible();
});

test('Explore renders a trace waterfall from its ID', async ({ page }) => {
  const panes = JSON.stringify({
    left: {
      datasource: 'signoz-demo',
      queries: [
        {
          refId: 'A',
          datasource: { type: 'daniel100097-signoz-datasource', uid: 'signoz-demo' },
          mode: 'trace',
          traceId: '0123456789abcdef0123456789abcdef',
          format: 'trace',
          signal: 'traces',
        },
      ],
      range: { from: 'now-5m', to: 'now' },
    },
  });
  await page.goto(`/explore?schemaVersion=1&panes=${encodeURIComponent(panes)}&orgId=1`);
  await expect(page.getByLabel('Trace ID', { exact: true })).toHaveValue('0123456789abcdef0123456789abcdef');
  await expect(page.getByText('GET /orders', { exact: false }).first()).toBeVisible();
  await expect(page.getByText('GET /stock', { exact: false }).first()).toBeVisible();
});

test('metric builder discovers and queries a metric', async ({ page }) => {
  const panes = JSON.stringify({
    left: {
      datasource: 'signoz-demo',
      queries: [
        {
          refId: 'A',
          datasource: { type: 'daniel100097-signoz-datasource', uid: 'signoz-demo' },
          mode: 'builder',
          signal: 'metrics',
          format: 'time_series',
        },
      ],
      range: { from: 'now-5m', to: 'now' },
    },
  });
  await page.goto(`/explore?schemaVersion=1&panes=${encodeURIComponent(panes)}&orgId=1`);
  await page.getByLabel('Metric name', { exact: true }).click();
  await page.getByText('system.cpu.utilization', { exact: true }).click();
  const response = page.waitForResponse(isQueryResponse);
  await page.getByRole('button', { name: 'Run SigNoz query', exact: true }).click();
  const result = await response;
  expect(result.status()).toBe(200);
  expect(result.request().postDataJSON()).toMatchObject({
    queries: [expect.objectContaining({ builder: expect.objectContaining({ metric: 'system.cpu.utilization' }) })],
  });
});

test('Explore query editor runs PromQL and supports SQL and raw JSON', async ({ page }) => {
  const panes = JSON.stringify({
    left: {
      datasource: 'signoz-demo',
      queries: [
        {
          refId: 'A',
          datasource: {
            type: 'daniel100097-signoz-datasource',
            uid: 'signoz-demo',
          },
          mode: 'promql',
          expression: 'vector(1)',
          format: 'time_series',
        },
      ],
      range: { from: 'now-5m', to: 'now' },
    },
  });
  await page.goto(`/explore?schemaVersion=1&panes=${encodeURIComponent(panes)}&orgId=1`);
  await expect(page.getByLabel('PromQL expression')).toHaveValue('vector(1)');
  await page.getByLabel('Query type', { exact: true }).click();
  await page.getByText('ClickHouse SQL', { exact: true }).click();
  await page.getByLabel('SQL query', { exact: true }).fill('SELECT 1 AS value');
  const response = page.waitForResponse(isQueryResponse);
  await page.getByRole('button', { name: 'Run SigNoz query', exact: true }).click();
  expect((await response).status()).toBe(200);
  await page.getByLabel('Query type', { exact: true }).click();
  await page.getByText('Raw SigNoz JSON', { exact: true }).click();
  await page.getByLabel('SigNoz v5 request').fill('{bad json');
  await expect(page.getByText(/Enter valid JSON/u)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Run SigNoz query', exact: true })).toBeDisabled();
});
