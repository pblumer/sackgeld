import fs from 'node:fs';
import { test, expect } from '@playwright/test';
import { t, watchConsole, virtualAuthenticator } from './helpers.mjs';

// The full first-run journey: family setup with a passkey, recovery codes,
// adding a child, connecting the child's device, first money, sign-out and
// passkey sign-in. Runs once (desktop project) because the setup link is single-use.
test('family setup with passkey, child device and passkey sign-in', async ({ page, context, browser }, info) => {
  test.skip(info.project.name !== 'desktop', 'setup link is single-use');
  const check = watchConsole(page);
  await virtualAuthenticator(context, page);
  const link = fs.readFileSync(new URL('../.setup-link', import.meta.url), 'utf8').trim();
  await page.goto(link.replace(/^https?:\/\/[^/]+/, ''));

  await page.getByLabel(t['setup.family_name']).fill('Familie Test');
  await page.getByLabel(t['setup.your_name']).fill('Sam');
  await page.getByRole('button', { name: t['setup.create'] }).click();

  const codes = page.locator('[data-codes] li');
  await expect(codes).toHaveCount(10);
  await expect(codes.first()).toHaveText(/^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$/);
  const recoveryCode = await codes.nth(3).textContent();
  await page.getByRole('link', { name: t['recovery.saved_continue'] }).click();
  await expect(page).toHaveURL(/\/parent$/);

  // The setup link cannot be reused.
  const again = await browser.newPage();
  await again.goto(link.replace(/^https?:\/\/[^/]+/, 'http://localhost:8095'));
  await expect(again.getByRole('heading', { name: t['setup.invalid_title'] })).toBeVisible();
  await again.close();

  // Add a child and create the device link.
  await page.goto('/settings');
  await page.getByLabel(t['settings.child_name']).fill('Mila');
  await page.getByRole('button', { name: t['settings.add_child'] }).click();
  await page.getByRole('button', { name: t['connect.create'] }).click();
  const deviceLink = await page.locator('#invite-link').inputValue();
  expect(deviceLink).toContain('/join?token=');
  await expect(page.locator('.qr-box svg')).toBeVisible();

  // Parent gives the child CHF 30 opening money.
  const childBase = new URL(page.url()).pathname.replace(/\/devices\/connect.*$/, '');
  await page.goto(`${childBase}/credit`);
  await page.getByLabel(t['common.amount']).fill('30');
  await page.getByRole('button', { name: t['common.save'] }).click();
  await expect(page.locator('.balance-card')).toContainText('30.00');

  // Child connects a second device (mobile, no passkey) with the device key fallback.
  const kidCtx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, locale: 'de-CH', baseURL: 'http://localhost:8095' });
  const kid = await kidCtx.newPage();
  const kidCheck = watchConsole(kid);
  await kid.goto(deviceLink.replace(/^https?:\/\/[^/]+/, ''));
  await kid.getByText(t['join.no_passkey']).click();
  await kid.getByRole('button', { name: t['join.device_key_button'] }).click();
  await expect(kid.getByRole('heading', { level: 1 })).toHaveText(t['install.title']);
  await kid.getByRole('link', { name: t['install.continue'] }).click();
  await expect(kid.getByRole('heading', { level: 1 })).toContainText('Mila');
  await expect(kid.locator('.balance-card')).toContainText('30.00');
  kidCheck();
  await kidCtx.close();

  // Sign out, then sign in again with the passkey stored in the authenticator.
  await page.goto('/profile');
  await page.getByRole('button', { name: t['profile.logout'] }).click();
  await page.goto('/login');
  await page.getByRole('button', { name: t['login.button'] }).click();
  await expect(page).toHaveURL(/\/parent$/);

  // Recovery code sign-in works once.
  const rec = await browser.newContext({ locale: 'de-CH', baseURL: 'http://localhost:8095' });
  const rp = await rec.newPage();
  await rp.goto('/recover');
  await rp.getByRole('textbox').first().fill(recoveryCode);
  await rp.getByRole('button').filter({ hasText: /./ }).last().click();
  await expect(rp).toHaveURL(/\/(parent|security)/);
  await rec.close();
  check();
});
