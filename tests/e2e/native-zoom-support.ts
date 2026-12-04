import { chromium, expect, type Page } from '@playwright/test';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { spawn, type ChildProcess } from 'node:child_process';
import { once } from 'node:events';
import { createInterface } from 'node:readline';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from './fixtures';
import { localConnection } from '../../scripts/local-runtime.mjs';

// At native browser zoom Playwright may crop to CSS pixels. Capture the visible window.
export async function captureDesktopWindow(page: Page, path: string, width: number, height: number) {
  const cdp = await page.context().newCDPSession(page);
  try {
    const capture = await cdp.send('Page.captureScreenshot', {
      format: 'png', fromSurface: false, captureBeyondViewport: false,
    });
    const pixels = Buffer.from(capture.data, 'base64');
    expect([pixels.readUInt32BE(16), pixels.readUInt32BE(20)]).toEqual([width, height]);
    writeFileSync(path, pixels);
  } finally {
    await cdp.detach();
  }
}

export async function calibrateDesktopWindow(page: Page, width = 1280) {
  const cdp = await page.context().newCDPSession(page);
  try {
    const { windowId, bounds } = await cdp.send('Browser.getWindowForTarget');
    const size = await page.evaluate(() => ({ width: innerWidth, height: innerHeight }));
    await cdp.send('Browser.setWindowBounds', { windowId, bounds: {
      width: bounds.width! + width - size.width,
      height: bounds.height! + 900 - size.height,
    } });
    await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual([width, 900, 1]);
  } finally {
    await cdp.detach();
  }
}

// Set the browser's native tab zoom. A private extension avoids dependence on
// X11 keystroke injection; CSS zoom and device scale are never substituted.
export async function nativeZoomBrowser(headed = false, width = 1280) {
  const directory=mkdtempSync(join(tmpdir(),'chnhcm-native-zoom-'));
  const extension=join(directory,'extension');mkdirSync(extension);
  writeFileSync(join(extension,'manifest.json'),JSON.stringify({manifest_version:3,name:'CHNHCM native zoom verification',version:'1.0',permissions:['tabs'],background:{service_worker:'worker.js'}}));
  writeFileSync(join(extension,'worker.js'),'chrome.runtime.onInstalled.addListener(()=>{});');
  let context:Awaited<ReturnType<typeof chromium.launchPersistentContext>>|undefined;
  let display: ChildProcess | undefined;
  const clean = async () => {
    try { await context?.close(); } finally {
      if (display && display.exitCode === null && display.signalCode === null) {
        const stopped = once(display, 'exit'); display.kill(); await stopped;
      }
      rmSync(directory,{recursive:true,force:true});
    }
  };
  try {
    const env = { ...process.env };
    if (headed && !env.DISPLAY) {
      display = spawn('Xvfb', ['-displayfd','1','-screen','0','1920x1200x24','-nolisten','tcp'], {stdio:['ignore','pipe','ignore']});
      const lines = createInterface({input: display.stdout!});
      const [number] = await Promise.race([
        once(lines, 'line'),
        once(display, 'exit').then(() => { throw new Error('Xvfb 未能启动'); }),
      ]);
      lines.close();
      env.DISPLAY = ':' + number;
    }
    context=await chromium.launchPersistentContext(join(directory,'profile'),{channel:'chromium',headless:!headed,...(headed ? {deviceScaleFactor:undefined,isMobile:undefined} : {}),env,baseURL:localConnection().webOrigin,viewport:headed ? null : {width,height:900},args:[...(headed ? [`--window-size=${width},1039`,'--window-position=0,0','--ozone-platform=x11'] : []),`--disable-extensions-except=${extension}`,`--load-extension=${extension}`]});
    const worker=context.serviceWorkers()[0]??await context.waitForEvent('serviceworker');
    const page=await context.newPage();
    return {page,context,
      async setZoom(factor:number) {
        await worker.evaluate(async({factor,url})=>{const chrome=(globalThis as any).chrome;const tabs=await chrome.tabs.query({});const tab=tabs.find((t:any)=>t.url===url);if(!tab)throw Error('missing isolated zoom tab');await chrome.tabs.setZoom(tab.id,factor)}, {factor,url:page.url()});
        await expect.poll(()=>page.evaluate(()=>({dpr:devicePixelRatio,width:innerWidth,height:innerHeight}))).toEqual({dpr:factor,width:width/factor,height:900/factor});
      },
      close:clean
    };
  } catch(error){await clean();throw error;}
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
