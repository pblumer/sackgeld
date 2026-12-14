import fs from 'node:fs';
import { expect } from '@playwright/test';

const dir = new URL('.', import.meta.url).pathname;
export const t = JSON.parse(fs.readFileSync(`${dir}../../../web/locales/de-CH.json`, 'utf8'));

// Fails the test on any console error or CSP violation.
export function watchConsole(page) {
  const errors = [];
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', (e) => errors.push(String(e)));
  return () => expect(errors, 'browser console errors').toEqual([]);
}

// Adds a CTAP2 virtual authenticator with user verification (platform passkey).
export async function virtualAuthenticator(context, page) {
  const cdp = await context.newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  const { authenticatorId } = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true,
      isUserVerified: true, automaticPresenceSimulation: true },
  });
  return { cdp, authenticatorId };
}

export async function demoLogin(page, name) {
  await page.goto('/demo');
  await page.getByRole('button', { name: new RegExp(name) }).click();
  await page.waitForURL((u) => !u.pathname.startsWith('/demo'));
}

// Uniquely-named description so repeated runs and projects do not collide.
export const uniq = (s) => `${s} ${Math.random().toString(36).slice(2, 7)}`;
