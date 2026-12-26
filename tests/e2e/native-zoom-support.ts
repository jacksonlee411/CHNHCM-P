import { expect } from '@playwright/test';
import { test } from './fixtures';
import { localConnection } from '../../scripts/local-runtime.mjs';
import { calibrateDesktopWindow, openZoomBrowser } from './native-zoom-browser';
export { calibrateDesktopWindow, captureDesktopWindow } from './native-zoom-browser';

export function nativeZoomBrowser(headed = false, width = 1280) {
  return openZoomBrowser(localConnection().webOrigin, headed, width);
}

export const native200Test = test.extend<{ verifiedZoom: void }>({
  context: async ({}, use) => {
    const native = await nativeZoomBrowser(true);
    try {
      await native.page.goto('/');
      await calibrateDesktopWindow(native.page);
      await native.setZoom(2);
      await use(native.context);
    } finally {
      await native.close();
    }
  },
  verifiedZoom: [async ({ page }, use) => {
    await page.goto('/');
    await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual([640, 450, 2]);
    await use();
  }, { auto: true }],
});
