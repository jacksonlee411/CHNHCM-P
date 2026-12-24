import type { Page } from '@playwright/test';

// main.tsx uses StrictMode. The development server runs a new panel's
// effects twice. The second mount must verify its own receipt. Decide from
// the serving mode, never from the number of requests observed by the test.
export async function developmentRemount(page: Page): Promise<0 | 1> {
  return await page.locator('script[src="/@vite/client"]').count() === 1 ? 1 : 0;
}
