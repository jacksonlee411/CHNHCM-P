import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import { readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium, expect } from '@playwright/test';
import { nativeZoomBrowser } from '../../../../../tests/e2e/native-zoom-support.ts';
import { folder, pages, screen } from './atlas.mjs';

const index = resolve(folder,'index.html');
const ids = pages.map(p => p.id);
const coverage = JSON.parse(await readFile(resolve(folder,'design/coverage.json'),'utf8'));
const hashes = new Set();
for (const file of ['overview.png',...ids.map(id => 'screens/'+id+'.png')]) {
  const png = await readFile(resolve(folder,file));
  assert.equal(png.readUInt32BE(16),1440,file);
  assert.equal(png.readUInt32BE(20),900,file);
  hashes.add(createHash('sha256').update(png).digest('hex'));
}
assert.equal(hashes.size,ids.length+1,'每幅图均应独立');
const pdf = (await readFile(resolve(folder,'payroll-atlas.pdf'))).toString('latin1');
assert.equal((pdf.match(/\/Type\s*\/Page\b/g) || []).length,ids.length+2);
const browser = await chromium.launch();
try {
  const p = await browser.newPage({viewport:{width:1440,height:900}});
  const errors = [], requests = [];
  p.on('pageerror',e=>errors.push(e.message));
  p.on('request',r=>requests.push(r.url()));
  await p.goto(pathToFileURL(index).href);
  await expect(p.getByRole('link',{name:'薪酬设置与日常办理',exact:true})).toHaveAttribute('href','../../../specs/m09/224-compensation-payroll-prototypes.md#hr-configuration');
  await expect(p.locator('.card:not([hidden])')).toHaveCount(ids.length);
  await p.locator('#search').fill('GP_RATE_CODE');
  await expect(p.locator('.card[data-id="C06"]')).toBeVisible();
  await expect(p.locator('.card[data-id="G10"]')).toBeHidden();
  await p.locator('#search').fill('获权分配经理');
  await expect(p.locator('.card[data-id="E07"]')).toBeVisible();
  await expect(p.locator('.card[data-id="G04"]')).toBeHidden();
  await p.locator('#search').fill('找不到的业务XYZ');
  await expect(p.locator('#empty')).toBeVisible();
  await p.locator('#reset').click();
  await p.locator('#stage').selectOption('E');
  await expect(p.locator('.card:not([hidden])')).toHaveCount(ids.filter(id=>id.startsWith('E')).length);
  await p.locator('#reset').click();
  for (const journey of coverage.journeys) {
    await p.locator('#path').selectOption(journey.key);
    await expect(p.locator('#pathbox p')).toHaveText(journey.description);
    const stops = p.locator('#pathbox a[data-id]');
    assert.deepEqual(await stops.evaluateAll(links=>links.map(a=>a.dataset.id)),journey.pages,journey.key);
    await stops.first().click();
    await expect(p.locator('#prev')).toBeDisabled();
    for (const [i,id] of journey.pages.entries()) {
      await expect(p.locator('#vtitle')).toContainText(id);
      if(i < journey.pages.length-1) await p.keyboard.press('ArrowRight');
    }
    await expect(p.locator('#next')).toBeDisabled();
    await p.keyboard.press('Escape');
  }
  await p.locator('#path').selectOption('config');
  await p.locator('#pathbox a[data-id="C06"]').click();
  await expect(p.locator('#vtitle')).toContainText('C06');
  await expect(p.locator('#refs')).toContainText('GP_RATE_CODE');
  await p.keyboard.press('ArrowRight');
  await expect(p.locator('#vtitle')).toContainText('C07');
  await p.keyboard.press('ArrowLeft');
  await expect(p.locator('#vtitle')).toContainText('C06');
  await p.locator('#scale').click();
  await expect(p.locator('#scale')).toHaveAttribute('aria-pressed','true');
  await p.keyboard.press('Escape');
  await expect(p.locator('#viewer')).toBeHidden();
  await expect(p.locator('#pathbox a[data-id="C06"]')).toBeFocused();
  await p.locator('#reset').click();
  for (const id of ids) {
    await p.evaluate(key => {location.hash=key;},id);
    await expect(p.locator('#vtitle')).toContainText(id);
    await p.locator('#fullimage').evaluate(img=>img.decode());
    assert.equal(await p.locator('#fullimage').evaluate(img=>img.naturalWidth),1440,id);
    await expect(p.locator('#png')).toHaveAttribute('href','screens/'+id+'.png');
  }
  for (const id of ['D25','E05','E08','D22']) {
    await p.goto(pathToFileURL(index).href+'#'+id);
    await expect(p.locator('#viewer')).toBeVisible();
    await expect(p.locator('#vtitle')).toContainText(id);
  }
  assert.deepEqual(errors,[]);
  assert(requests.every(url=>url.startsWith('file:')),'离线图册出现外部请求');
  console.log('离线逐图打开、组件检索、分章与路径筛选、深链、键盘翻图、原图和返回焦点通过');
} finally { await browser.close(); }

// Native tab zoom requires a tab origin. This ephemeral local server only serves the drawings.
const server = createServer(async (req,res) => {
  try {
    const path = new URL(req.url,'http://localhost').pathname;
    const page = pages.find(p => '/view/'+p.id === path);
    if (page) { res.setHeader('Content-Type','text/html; charset=utf-8');res.end(screen(page));return; }
    if (path==='/' || path==='/index.html') {res.setHeader('Content-Type','text/html; charset=utf-8');res.end(await readFile(index));return;}
    if (path==='/overview.png' || ids.some(id=>path==='/screens/'+id+'.png')) {res.setHeader('Content-Type','image/png');res.end(await readFile(resolve(folder,'.'+path)));return;}
    res.writeHead(404).end();
  } catch {res.writeHead(500).end();}
});
await new Promise(resolveListener=>server.listen(0,'127.0.0.1',resolveListener));
const origin='http://127.0.0.1:'+server.address().port;
const criticalViews = ['B02','C06','C21','D02','D25','D06','E07','E08','D22','G05','A08','A18','A19','A27','C07','A23','C25','C26','C27','D16','D29','D39','E23','F14','F29','G06','G24','G25','A11','A13','A14','A22','A24','A25','B08','B12','B22','B25','B26','B27','B28','C28','A15','A26','B29','D40','E04','E05','E13','E16','E26','E27','E28','E29','E30'];
let native;
try {
  native=await nativeZoomBrowser();
  const p=native.page;
  await p.goto(origin+'/');
  await native.setZoom(2);
  await p.locator('#search').fill('C06');
  await p.locator('.card:not([hidden])').click();
  await expect(p.locator('#vtitle')).toContainText('C06');
  await p.locator('#scale').click();
  assert(await p.locator('.imagearea').evaluate(e=>e.scrollWidth>e.clientWidth));
  await p.keyboard.press('Escape');
  for (const id of criticalViews) {
    await p.goto(origin+'/view/'+id);
    assert.equal(await p.evaluate(()=>devicePixelRatio),2);
    assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),id+' 页面横向溢出');
    const content=p.locator('main');
    assert(await content.evaluate(e=>e.clientHeight>45),id+' 正文可视空间不足');
    await content.focus();
    await p.keyboard.press('Control+End');
    await content.evaluate(e=>{e.scrollTop=e.scrollHeight;});
    const rect=await p.locator('main .blocks > :last-child').boundingBox();
    assert(rect && rect.y+rect.height<=451,id+' 正文末项不可达');
  }
  console.log('原生 200% 通过，1280 × 900 的浏览器报告 640 × 450、DPR 2；'+criticalViews.length+' 个关键原型视图正文可达');
} finally {
  try { if(native) await native.close(); }
  finally { await new Promise(done=>server.close(done)); }
}

if (process.argv[2]) {
  await writeFile(process.argv[2], JSON.stringify({
    recordedUTC: new Date().toISOString(), pagesOpened: ids.length,
    stages: new Set(ids.map(id=>id[0])).size, journeyOrders: coverage.journeys.map(j=>({key:j.key,stops:j.pages})),
    journeyDescriptionsChecked: coverage.journeys.length,
    search: ['组件','角色','无结果'], keyboard: ['路径首末页','前后翻图','关闭及返回焦点'],
    network: '全册离线，无外部请求', nativeZoom: 2, nativeSampleViews: criticalViews.length,
    gallerySHA256: createHash('sha256').update(await readFile(index)).digest('hex'),
    overviewSHA256: createHash('sha256').update(await readFile(resolve(folder,'overview.png'))).digest('hex')
  },null,2)+'\n');
}
