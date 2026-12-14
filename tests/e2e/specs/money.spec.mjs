import { test, expect } from '@playwright/test';
import { t, watchConsole, demoLogin, uniq } from './helpers.mjs';

const chf = (s) => Number(s.replace(/[^0-9.-]/g, ''));

async function wealth(page) {
  return chf(await page.locator('.balance-card .balance-total, .balance-card [data-total]').first().textContent());
}

test('child records a cash expense and sees the wallet decrease', async ({ page }) => {
  const check = watchConsole(page);
  await demoLogin(page, 'Lina');
  const before = await wealth(page);
  await page.getByRole('link', { name: t['action.cash_expense'] }).click();
  await page.getByLabel(t['common.amount']).fill('1.50');
  await page.getByLabel(t['common.description']).fill(uniq('Kaugummi'));
  await page.getByRole('button', { name: t['common.save'] }).click();
  await expect(page.locator('.flash').first()).toBeVisible();
  await page.goto('/');
  expect(await wealth(page)).toBeCloseTo(before - 1.5, 2);
  check();
});

test('overspending the wallet is refused with a clear message', async ({ page }) => {
  await demoLogin(page, 'Lina');
  await page.getByRole('link', { name: t['action.cash_expense'] }).click();
  await page.getByLabel(t['common.amount']).fill('5000');
  await page.getByLabel(t['common.description']).fill('Zu teuer');
  await page.getByRole('button', { name: t['common.save'] }).click();
  await expect(page.getByRole('alert').first()).toBeVisible();
});

test('request, approval and execution across child and parent', async ({ browser }) => {
  const kidCtx = await browser.newContext();
  const kid = await kidCtx.newPage();
  await demoLogin(kid, 'Lina');
  const desc = uniq('Kino');
  await kid.getByRole('link', { name: t['nav.requests'] }).first().click();
  await kid.getByRole('link', { name: new RegExp(t['requests.new'] || 'Neue') }).first().click();
  await kid.getByLabel(t['requestkind.cash_payout']).check();
  await kid.getByLabel(t['common.amount']).fill('2');
  await kid.getByLabel(t['requests.what']).fill(desc);
  await kid.getByRole('button', { name: t['requests.send'] }).click();
  await expect(kid.getByText(desc)).toBeVisible();

  const parCtx = await browser.newContext();
  const par = await parCtx.newPage();
  await demoLogin(par, 'Anna');
  await par.goto('/requests');
  await par.getByText(desc).click();
  await par.getByRole('button', { name: t['requests.approve'] }).click();
  await par.getByRole('button', { name: t['requests.execute'] }).click();
  await expect(par.getByText(t['status.executed'] || 'Erledigt').first()).toBeVisible();

  await kid.reload();
  await expect(kid.getByText(desc)).toBeVisible();
  await kidCtx.close();
  await parCtx.close();
});

test('every main page renders without console errors', async ({ page }) => {
  for (const who of ['Lina', 'Anna']) {
    const check = watchConsole(page);
    await demoLogin(page, who);
    const links = await page.locator('nav a[href^="/"]').evaluateAll((as) => [...new Set(as.map((a) => a.getAttribute('href')))]);
    expect(links.length).toBeGreaterThan(3);
    for (const href of links) {
      const res = await page.goto(href);
      expect(res.status(), href).toBe(200);
      await expect(page.locator('main h1').first()).toBeVisible();
      // Nothing overflows horizontally (mobile layout check).
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow, `horizontal overflow on ${href}`).toBeLessThanOrEqual(1);
    }
    check();
    await page.context().clearCookies();
  }
});
