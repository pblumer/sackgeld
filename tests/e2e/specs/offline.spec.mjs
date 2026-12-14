import { test, expect } from '@playwright/test';
import { t, demoLogin } from './helpers.mjs';

test('offline mode shows a banner, blocks saving and serves the offline page', async ({ page, context }) => {
  await demoLogin(page, 'Lina');
  await page.evaluate(() => navigator.serviceWorker && navigator.serviceWorker.ready);
  await page.reload(); // controlled by the service worker now
  await page.getByRole('link', { name: t['action.cash_expense'] }).click();
  await context.setOffline(true);
  await expect(page.getByText(t['offline.banner'])).toBeVisible();
  await expect(page.getByRole('button', { name: t['common.save'] })).toBeDisabled();
  await page.goto('/c/whatever').catch(() => {});
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(t['offline.title']);
  await context.setOffline(false);
});

test('API rejects unauthenticated and cross-origin requests', async ({ request }) => {
  const me = await request.get('/api/v1/me');
  expect(me.status()).toBe(401);
  const res = await request.post('/demo/x', { headers: { Origin: 'https://evil.example' } });
  expect(res.status()).toBe(403);
});
