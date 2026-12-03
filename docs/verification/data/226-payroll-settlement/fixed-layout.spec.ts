import { expect, test, type Page } from '@playwright/test';
import { localConnection, verifyLocalTarget } from '../../../../scripts/local-runtime.mjs';
import { signIn } from '../../../../tests/e2e/hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from '../../../../tests/e2e/native-zoom-support';

async function measure(page: Page) {
  return page.evaluate(() => {
    const header = document.querySelector('.app-header') as HTMLElement;
    const controls = document.querySelector('.record-control') as HTMLElement;
    const body = document.querySelector('[data-page-scroll]') as HTMLElement;
    const documentScroll = getComputedStyle(body).overflowY === 'visible';
    const scroller = documentScroll ? document.scrollingElement! : body;
    const rect = (el: HTMLElement) => {
      const r = el.getBoundingClientRect();
      return { top: r.top, height: r.height, bottom: r.bottom };
    };
    return {
      viewport: [innerWidth, innerHeight],
      zoom: devicePixelRatio,
      theme: getComputedStyle(header).backgroundColor,
      header: rect(header),
      controls: rect(controls),
      body: rect(body),
      documentScroll,
      contentHeight: scroller.scrollHeight,
      scroll: scroller.scrollTop,
      overflow: document.documentElement.scrollWidth - innerWidth,
    };
  });
}
for (const native of [false, true])
  test(
    '4380 原试算及正式结果的控制区、滚动和键盘 ' + (native ? '原生 200%' : '1440×900'),
    async ({ page: defaultPage }) => {
      const con = localConnection();
      expect([con.profile, con.project, con.webOrigin]).toEqual([
        'default',
        'chnhcm-bu-b788c5a1e515',
        'http://127.0.0.1:4380',
      ]);
      verifyLocalTarget();
      const zoom = native ? await nativeZoomBrowser(true) : null;
      const page = zoom?.page ?? defaultPage;
      try {
        await signIn(page, 'payroll226-c');
        if (zoom) {
          await calibrateDesktopWindow(page);
          await zoom.setZoom(2);
        }
        await page.goto(
          '/payroll/workbench?period=0de7c227-0f95-47f3-a70c-e907b741a950&assignment=c86b6201-3193-4964-b2cb-f395c7bc1092&trial=6039c791-b027-4469-af1f-9842577b4a0f',
        );
        await expect(page.getByRole('heading', { name: '试算结果' })).toBeVisible();
        await page.evaluate(() => window.scrollTo(0, 0));
        await expect.poll(async () => (await measure(page)).header.top).toBe(0);
        const reference = await measure(page);
        await page.goto(
          '/payroll/settlement?assignment=93013d32-e806-4a92-9f93-16b30306bb84&period=151f85e6-1826-49b5-82d3-5fd06fe62edb&month=2028-04&task=results&result=e8a4338e-1a1a-4907-a042-b6b20b29e31f',
        );
        const summary = page.locator('summary').filter({ hasText: '项目明细及采用原件' }).first();
        const region = page.getByRole('region', { name: '工资封存与更正正文' });
        await expect(summary).toBeVisible();
        await page.evaluate(() => document.fonts.ready.then(() => true));
        if (!native) await summary.press('Enter');
        await page.evaluate(() => {
          document.querySelector('[data-page-scroll]')?.scrollTo({ top: 0, behavior: 'instant' });
          window.scrollTo({ top: 0, behavior: 'instant' });
        });
        await expect.poll(async () => (await measure(page)).scroll).toBe(0);
        const before = await measure(page);
        expect(before.viewport).toEqual(native ? [640, 450] : [1440, 900]);
        expect(before.zoom).toBe(native ? 2 : 1);
        expect(before.overflow).toBeLessThanOrEqual(1);
        expect(before.theme).toBe(reference.theme);
        expect(before.header).toEqual(reference.header);
        expect(before.controls.top).toBe(reference.controls.top);
        expect(before.documentScroll).toBe(native);
        expect(before.documentScroll).toBe(reference.documentScroll);
        if (!native) expect(before.body.bottom).toBeLessThanOrEqual(before.viewport[1] + 1);
        expect(before.contentHeight).toBeGreaterThan(native ? before.viewport[1] : before.body.height);
        if (native) {
          await page.bringToFront();
          const original = page.getByRole('link', { name: '查看税务原件' }).first();
          await summary.scrollIntoViewIfNeeded();
          await expect(summary).toBeInViewport();
          await summary.press('Enter');
          const trial = summary.locator('..').getByRole('link', { name: /工资行原件/ }).first();
          await page.keyboard.press('Tab');
          await expect(trial).toBeFocused();
          await page.keyboard.press('Tab');
          await expect(original).toBeFocused();
          await expect(original).toBeInViewport();
        } else {
          await region.press('PageDown');
        }
        await expect.poll(async () => (await measure(page)).scroll).toBeGreaterThan(before.scroll + 12);
        const after = await measure(page);
        const offset = native ? after.scroll : 0;
        expect(after.controls.top + offset).toBeCloseTo(before.controls.top, 0);
        expect(after.header.top + offset).toBeCloseTo(before.header.top, 0);
        console.log(JSON.stringify({ fixedLayout: true, reference, before, after }));
      } finally {
        await zoom?.close();
      }
    },
  );
