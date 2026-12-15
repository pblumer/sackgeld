import { test, expect } from '@playwright/test';
import { demoLogin } from './helpers.mjs';

// No page may be wider than the viewport (horizontal scrolling on phones).
for (const [persona, paths] of [['Anna', ['/parent', '/history', '/requests', '/settings']], ['Lina', ['/']]]) {
  test(`no horizontal overflow for ${persona}`, async ({ page }) => {
    await demoLogin(page, persona);
    for (const p of paths) {
      await page.goto(p);
      // Compare with the configured viewport: on mobile, innerWidth grows with overflowing content.
      const overflow = (await page.evaluate(() => document.documentElement.scrollWidth)) - page.viewportSize().width;
      expect(overflow, `${p} overflows by ${overflow}px`).toBeLessThanOrEqual(0);
    }
  });
}
