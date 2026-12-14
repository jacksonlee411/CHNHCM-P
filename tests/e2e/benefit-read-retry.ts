import { randomUUID } from 'node:crypto';
import type { Locator, Request, Response, Route } from '@playwright/test';
import { expect, test, type Page } from './fixtures';
import { reach308 } from './staffing308-support';

// A read may be reissued on mount or focus. Fail every GET of this exact
// resource until the user activates its retry button, including after goto.
export async function interruptBenefitRead(page: Page, path: string | ((url: URL) => boolean), message?: string) {
  const url = typeof path === 'string' ? new URL(path, page.url()).href : path;
  const error = message ?? '网络连接失败，请重试';
  const statuses: number[] = [];
  const record = (request: Request, status: number) => {
    if (request.method() !== 'GET') return;
    if (typeof url === 'string' ? request.url() !== url : !url(new URL(request.url()))) return;
    statuses.push(status);
    console.log('321 福利读取', error, statuses.length, status || 'aborted');
  };
  const received = (response: Response) => record(response.request(), response.status());
  const failed = (request: Request) => record(request, 0);
  page.on('response', received);
  page.on('requestfailed', failed);
  let activated = false;
  const retries: Route[] = [];
  const intercept = async (route: Route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    if (!activated) {
      if (!message) return route.abort();
      return route.fulfill({ status: 503, json: { code: 'TEMPORARY', message } });
    }
    // Do not let a parallel success overtake a deliberately delayed reply.
    retries.push(route);
  };
  await page.route(url, intercept);

  return async (button: Locator, beforeDelivery?: () => Promise<void>) => {
    try {
      await expect(page.getByText(error, { exact: true })).toBeVisible();
      await reach308(page, button);
      expect(statuses.length).toBeGreaterThan(0);
      expect(statuses.every(status => status === (message ? 503 : 0))).toBe(true);
      const signal = 'retry_' + randomUUID();
      await page.exposeFunction(signal, () => { activated = true; });
      // A focus refresh may replace the button between locating it and Enter.
      await button.evaluate((node, name) => {
        const label = node.textContent;
        function observe(event: MouseEvent) {
          if (!event.isTrusted || !(event.target instanceof Element) ||
              event.target.closest('button')?.textContent !== label) return;
          document.removeEventListener('click', observe, true);
          void (window as any)[name]();
        }
        document.addEventListener('click', observe, true);
      }, signal);
      await button.press('Enter');
      await expect.poll(() => retries.length).toBe(1);
      const [route] = retries;
      console.log('321 福利重试', error, beforeDelivery ? '延迟送达' : '立即送达');
      const send = async () => {
        if (!beforeDelivery) return route.continue();
        const response = await route.fetch();
        await beforeDelivery();
        await route.fulfill({ response });
      };
      const [response] = await Promise.all([
        page.waitForResponse(r => r.request() === route.request()), send(),
      ]);
      expect(response.status()).toBe(200);
      expect(retries.length).toBe(1);
      retries.shift();
      return response;
    } finally {
      page.off('response', received);
      page.off('requestfailed', failed);
      await page.unroute(url, intercept);
      for (const route of retries) await route.abort().catch(() => {});
    }
  };
}

export async function captureBenefitFailure(page: Page) {
  const info = test.info();
  const path = info.outputPath('benefit-native-masked.png');
  await page.screenshot({
    path,
    mask: [page.locator('.app-account-name'), page.getByLabel('登录名'), page.getByLabel('密码')],
  });
  await info.attach('福利独立页', { path, contentType: 'image/png' });
}
