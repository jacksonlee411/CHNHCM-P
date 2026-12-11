import { mkdir } from 'node:fs/promises';
import { resolve } from 'node:path';
import { chromium } from '@playwright/test';
import { stages, catalog, folder, screen } from './atlas.mjs';

const destination = resolve(folder, 'screens');
const stageId = process.argv[2];
if (stageId && !/^[A-G]$/.test(stageId)) throw Error('阶段应为 A 至 G');
await mkdir(destination, { recursive: true });
const browser = await chromium.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1, locale: 'zh-CN' });
  const seen = new Set();
  for (const stage of stages) {
    if (stageId && !stage.pages[0].id.startsWith(stageId)) continue;
    for (const p of stage.pages) {
      if (!p.id || seen.has(p.id) || !catalog.routes[p.route] || p.references.some(ref => !catalog.references[ref])) throw Error('原型引用或编号无效 ' + p.id);
      if (!p.sections.length || !p.task || p.tabs.filter(t => t.startsWith('*')).length !== 1) throw Error('页面信息不完整 ' + p.id);
      for (const block of p.sections) if (block.type === 'table' && (!block.rows.length || block.rows.some(row => row.length !== block.columns.length))) throw Error('列与行不匹配 ' + p.id);
      seen.add(p.id);
      await page.setContent(screen(p));
      await page.evaluate(() => document.fonts.ready);
      const geometry = await page.evaluate(() => {
        const rects = [...document.querySelectorAll('main .section,main .metrics,main .notice,.dialogbox,.heading button,.tabs button')].map(e => e.getBoundingClientRect());
        return { width: document.documentElement.scrollWidth, right: Math.max(...rects.map(r => r.right)), bottom: Math.max(...rects.map(r => r.bottom)) };
      });
      if (geometry.width > 1440 || geometry.right > 1441 || geometry.bottom > 900) throw Error(p.id + ' 超出画面 ' + JSON.stringify(geometry));
      await page.screenshot({path: resolve(destination, p.id + '.png'), animations:'disabled'});
    }
    console.log(stage.title + '　' + stage.pages.length + ' 张');
  }
  console.log('共 ' + seen.size + ' 张 1440 × 900 原型图');
} finally {
  await browser.close();
}
