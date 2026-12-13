import { test, type Page } from './fixtures';
import { calibrateDesktopWindow, native200Test, nativeZoomBrowser } from './native-zoom-support';

export async function select(page: Page, label: string, choice: string | RegExp) {
  await page.getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name: choice }).press('Enter');
}

// The tab-switch checks need real foreground changes on both desktops.
const focusDesktop = test.extend({
  context: async ({}, use) => {
    const desktop = await nativeZoomBrowser(true, 1440);
    try {
      await desktop.page.goto('/');
      await calibrateDesktopWindow(desktop.page, 1440);
      await desktop.setZoom(1);
      await use(desktop.context);
    } finally { await desktop.close(); }
  },
});

type Scenario = [title: string, run: (page: Page, admin: Page) => Promise<unknown>, mode?: 'focus' | 'zoom-admin' | 'focus-zoom-admin'];

// Each spec owns a group of scenarios. Keep both zoom levels on the same shard.
export function payrollCases(cases: Scenario[]) {
  test.describe.configure({ timeout: 300_000 });
  for (const [title, run, mode] of cases) {
    for (const zoom of [false, true]) {
      const needsFocus = mode === 'focus' || mode === 'focus-zoom-admin';
      const suite = zoom ? native200Test : needsFocus ? focusDesktop : test;
      suite('043 ' + title + (zoom ? '（原生 200%）' : '（桌面）'), async ({ page, browser, baseURL }) => {
        page.setDefaultTimeout(12000);
        if (!zoom && !needsFocus) await page.setViewportSize({ width: 1440, height: 900 });
        if (zoom && (mode === 'zoom-admin' || mode === 'focus-zoom-admin')) {
          const admin = await nativeZoomBrowser(true);
          try {
            await admin.page.goto('/');
            await calibrateDesktopWindow(admin.page);
            await admin.setZoom(2);
            await run(page, admin.page);
          } finally { await admin.close(); }
          return;
        }
        const other = await browser.newContext({ baseURL, viewport: { width: 1440, height: 900 } });
        try { await run(page, await other.newPage()); } finally { await other.close(); }
      });
    }
  }
}
