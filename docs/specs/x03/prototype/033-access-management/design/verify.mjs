// Run from any directory with the repository's installed browser dependencies.
import assert from 'node:assert/strict';
import { mkdir, readFile, readdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { chromium, expect } from '@playwright/test';
import { calibrateDesktopWindow, nativeZoomBrowser } from '../../../../../../tests/e2e/native-zoom-support.ts';

const folder = fileURLToPath(new URL('../', import.meta.url));
const index = pathToFileURL(resolve(folder, 'index.html')).href;
const plan = await readFile(resolve(folder, '../../../../archive/plans/033-access-management-prototype-design.md'), 'utf8');
const files = new Map();
for (const prefix of ['', 'pages/']) {
  for (const name of await readdir(resolve(folder, prefix))) {
    if (name.endsWith('.png')) files.set(name.slice(0, -4), prefix + name);
  }
}
const directory = process.argv[2];
if (directory) await mkdir(directory, {recursive: true});
const problems = [];
const results = {};
const journeys = {
  onboarding: ['02b-account-create', '08a-grant-account-directory', '09-grant-form', '11a-allow-detail'],
  'revoke-proxy': ['08b-account-grants', '11a-allow-detail', '12b-revoke-grant', '12b-revoke-effects'],
  'version-impact': ['14a-version-references', '14b-disable-confirm', '14b-disable-changed',
    '14a-restricted-references', '14b-disable-restricted'],
  'adopt-then-revoke': ['12a-adopt-version', '15-adopt-history', '15-change-log'],
};
const zoomSize = page => page.evaluate(() => ({
  viewport: [innerWidth, innerHeight], window: [outerWidth, outerHeight], zoom: devicePixelRatio,
}));

function observe(page) {
  page.setDefaultTimeout(6500);
  page.on('pageerror', e => problems.push(e.message));
  page.on('request', r => { if (/^https?:/.test(r.url())) problems.push(r.url()); });
  page.on('requestfailed', r => {
    if (r.failure()?.errorText !== 'net::ERR_ABORTED') problems.push(r.url() + ' ' + r.failure()?.errorText);
  });
}

async function start(page) {
  await page.goto(index);
  await page.reload();
  await expect(page.locator('#report')).toContainText('显示 133 / 133');
}

async function tabTo(page, target, reverse = false) {
  for (let i = 0; i < 45; i++) {
    if (await target.evaluate(el => el === document.activeElement)) return;
    await page.keyboard.press(reverse ? 'Shift+Tab' : 'Tab');
  }
  assert.fail('键盘未到达 ' + target);
}

async function assertLayout(page) {
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), '正文横向溢出');
  const dialog = page.locator('#viewer[open]');
  if (await dialog.count()) assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth + 1), '看图窗口横向溢出');
}

async function wheelAndOpen(page) {
  await start(page);
  const {viewport, zoom} = await zoomSize(page);
  await page.mouse.move(viewport[0] * zoom / 2, viewport[1] * zoom / 2);
  await page.mouse.wheel(0, 420);
  await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(0);
  await tabTo(page, page.locator('#query'));
  await page.keyboard.insertText('09b');
  const first = page.locator('.plate').first();
  await tabTo(page, first);
  const point = await first.evaluate(el => {
    const r = el.getBoundingClientRect();
    return {x: (r.left + r.right) / 2, y: (Math.max(0, r.top) + Math.min(innerHeight, r.bottom)) / 2};
  });
  // Chromium's native zoom maps the CSS viewport to physical input coordinates.
  await page.mouse.click(point.x * zoom, point.y * zoom);
  await expect(page.locator('#viewer-title')).toContainText('唯一用途');
  await page.keyboard.press('Escape');
  await expect(first).toBeFocused();
}

async function walk(page, path, expected) {
  await start(page);
  await tabTo(page, page.locator('#journey'));
  const optionIndex = await page.locator('#journey option').evaluateAll((opts, key) => opts.findIndex(o => o.value === key), path);
  await page.keyboard.press('Home');
  for (let i = 0; i < optionIndex; i++) await page.keyboard.press('ArrowDown');
  await expect(page.locator('#journey')).toHaveValue(path);
  assert.deepEqual(await page.locator('.plate').evaluateAll(links => links.map(a => a.dataset.image)), expected);
  const opener = page.locator('.plate').first();
  await tabTo(page, opener);
  const scroll = await page.evaluate(() => scrollY);
  await page.keyboard.press('Enter');
  await expect(page.locator('#close')).toBeFocused();
  await expect(page.locator('#prev')).toBeDisabled();
  for (const [i, id] of expected.entries()) {
    await expect(page.locator('#full-image')).toHaveAttribute('src', files.get(id));
    await expect(page.locator('#viewer-route')).toBeVisible();
    await assertLayout(page);
    if (i < expected.length - 1) await page.keyboard.press('ArrowRight');
  }
  await expect(page.locator('#next')).toBeDisabled();
  await page.keyboard.press('ArrowLeft');
  await expect(page.locator('#full-image')).toHaveAttribute('src', files.get(expected.at(-2)));
  await page.keyboard.press('Escape');
  await expect(opener).toBeFocused();
  await expect(page.locator('#journey')).toHaveValue(path);
  assert(Math.abs(await page.evaluate(() => scrollY) - scroll) <= 2, path + ' 原卡片滚动位置');
}

async function comparePurposes(page, capture) {
  await start(page);
  await tabTo(page, page.locator('#query'));
  await page.keyboard.insertText('09b');
  const first = page.locator('.plate[data-image="09b-role-single-purpose"]');
  await expect(page.locator('.plate')).toHaveCount(2);
  await tabTo(page, first);
  await page.keyboard.press('Enter');
  await expect(page.locator('#viewer-note')).toContainText('服务端拒绝');
  await tabTo(page, page.locator('#compare'));
  await page.keyboard.press('ArrowDown');
  await expect(page.locator('#peer-note')).toContainText('直接保存成功');
  await expect(page.locator('#primary-note')).toContainText('成功回执均为零');
  await page.locator('#peer-image').evaluate(img => img.decode());
  const [left, right] = await Promise.all([page.locator('#images figure').first().boundingBox(), page.locator('#peer-figure').boundingBox()]);
  if (capture === 'comparison') assert(right.x >= left.x + left.width - 1, '桌面并排对照');
  else assert(right.y >= left.y + left.height - 1, '200% 双图纵向阅读');
  if (directory && capture === 'comparison') await page.screenshot({path: resolve(directory, 'comparison.png')});
  await tabTo(page, page.locator('#scale'));
  await page.keyboard.press('Enter');
  for (const img of await page.locator('#images img').all()) {
    assert(await img.evaluate(el => el.naturalWidth === 1440 && el.clientWidth === 1440 &&
      el.parentElement.scrollWidth > el.parentElement.clientWidth &&
      el.parentElement.clientWidth <= el.closest('dialog').clientWidth));
  }
  await assertLayout(page);
  results.originalSizePanels ??= {};
  results.originalSizePanels[capture] = await page.locator('#viewer').evaluate(dialog => ({
    windowWidth: dialog.clientWidth,
    contentWidth: dialog.scrollWidth,
    images: Array.from(dialog.querySelectorAll('.image-area'), box => ({visible: box.clientWidth, full: box.scrollWidth})),
  }));
  await page.keyboard.press('Enter');
  const summary = page.locator('#sources summary').first();
  await tabTo(page, summary);
  await page.keyboard.press('Enter');
  await expect(page.locator('#sources table')).toContainText('0 笔新授予');
  await expect(page.locator('#sources table')).toContainText('1 张成功回执');
  await page.keyboard.press('Escape');
  await expect(first).toBeFocused();
  await expect(page.locator('#query')).toHaveValue('09b');
}

const browser = await chromium.launch();
try {
  const page = await browser.newPage({viewport: {width: 1440, height: 900}, offline: true});
  observe(page);
  const reference = pathToFileURL(resolve(folder, '../../../../assets/experience/224-payroll/index.html')).href;
  await page.goto(reference);
  await page.locator('#path').selectOption({index: 1});
  await page.locator('#pathbox a').first().click();
  await expect(page.locator('#vtitle')).toContainText('C01');
  await page.keyboard.press('ArrowRight');
  await expect(page.locator('#vtitle')).toContainText('C04');
  await page.keyboard.press('Escape');
  await expect(page.locator('#pathbox a').first()).toBeFocused();
  await start(page);
  results.chromium = browser.version();
  results.desktop = await zoomSize(page);
  await assertLayout(page);
  if (directory) await page.screenshot({path: resolve(directory, 'catalog.png')});
  const listed = await page.locator('.plate').evaluateAll(links => links.map(a => [a.dataset.image, a.querySelector('img').getAttribute('src')]));
  assert.equal(listed.length, 133);
  assert.deepEqual(new Map(listed), files);
  for (const id of files.keys()) {
    await page.locator('#query').fill(id);
    await expect(page.locator('.plate[data-image="' + id + '"]')).toBeVisible();
  }
  await page.locator('#reset').click();
  results.searchable = files.size;

  const managePlan = plan.split('### 5.3 业务权限生效')[0];
  const codes = text => [...text.matchAll(/<a id="review-(\d+[a-z]?)"><\/a>/g)].map(m => m[1]);
  const recordOptions = label => page.locator('#record optgroup[label="' + label + '"] option').evaluateAll(opts => opts.map(o => o.value));
  const management = codes(managePlan);
  assert.equal(management.length, 47);
  assert.deepEqual(new Set(await recordOptions('权限管理与受控运维')), new Set(management));
  assert.deepEqual(new Set(await recordOptions('业务用权示例')), new Set(codes(plan).filter(c => !management.includes(c))));
  for (const code of codes(plan)) {
    assert(plan.includes('index.html#review=' + code + ')'), code + ' 原文返回入口');
    await page.locator('#record').selectOption(code);
    const actual = await page.locator('.plate').evaluateAll(links => links.map(a => a.dataset.image));
    const expected = [...files.keys()].filter(key => key.split('-')[0] === code || (code === '21a' && key === '20-saved-award'));
    assert.deepEqual(new Set(actual), new Set(expected), code);
    await page.locator('#context summary').click();
    const body = page.locator('#context .record-text');
    await expect(body).toBeVisible();
    assert((await body.textContent()).length > 180, '复核正文 ' + code);
    await expect(page.locator('#context .record-links a')).toHaveAttribute('href', new RegExp('#review-' + code + '$'));
  }
  results.records = {management: management.length, business: codes(plan).length - management.length};
  for (const [id, filename] of files) {
    await page.goto(index + '#image=' + id);
    const img = page.locator('#full-image');
    await expect(img).toHaveAttribute('src', filename);
    await img.evaluate(im => im.decode());
    assert.deepEqual(await img.evaluate(im => [im.naturalWidth, im.naturalHeight]), [1440, 900], id);
    await expect(page.locator('#primary-caption a')).toHaveAttribute('href', filename);
    assert((await page.locator('#viewer-menu').textContent()).length > 4);
    assert((await page.locator('#viewer-task').textContent()).length > 8);
    assert((await page.locator('#sources a').count()) > 0);
  }
  results.fullSize = files.size;
  await page.goto(index + '#image=17c-not-applied');
  await page.reload();
  await expect(page.locator('#viewer-title')).toContainText('未办理');
  await page.keyboard.press('Escape');
  await expect(page.locator('.plate[data-image="17c-not-applied"]')).toBeFocused();
  await start(page);
  const area = name => page.locator('#areas').getByRole('button', {name, exact: true});
  await area('授权').click();
  await expect(page.locator('.plate[data-image^="23a-"]')).toHaveCount(4);
  await expect(page.locator('.plate[data-image^="23b-"]')).toHaveCount(0);
  await expect(page.locator('.plate[data-image^="24g-"]')).toHaveCount(1);
  await area('受控运维').click();
  await expect(page.locator('.plate[data-image^="23a-"]')).toHaveCount(0);
  await expect(page.locator('.plate[data-image^="23b-"]')).toHaveCount(4);
  await area('角色').click();
  await expect(page.locator('.plate[data-image^="24f-"]')).toHaveCount(2);
  await area('业务用权示例').click();
  await expect(page.locator('.plate')).toHaveCount(21);
  await page.locator('.map').click();
  await expect(page.locator('#full-image')).toHaveAttribute('src', '01-responsibility-map.png');
  await page.keyboard.press('Escape');
  await expect(page.locator('.map')).toBeFocused();
  await expect(area('业务用权示例')).toHaveAttribute('aria-pressed', 'true');
  await page.locator('#reset').click();
  await page.locator('#query').fill('撤销代理');
  await expect(page.locator('.plate[data-image="12b-revoke-grant"]')).toBeVisible();
  await page.locator('#query').fill('用途');
  await expect(page.locator('.plate[data-image="09b-role-select-purpose"]')).toBeVisible();
  await page.locator('#query').fill('没有这个图号XYZ');
  await expect(page.locator('.empty')).toBeVisible();
  await expect(page.locator('.plate')).toHaveCount(0);
  await page.locator('#reset').click();
  await expect(page.locator('.plate')).toHaveCount(files.size);
  await comparePurposes(page, 'comparison');
  await page.locator('.plate').last().click();
  await page.goBack();
  await expect(page.locator('.plate').last()).toBeFocused();
  await page.goForward();
  await expect(page.locator('#viewer-title')).toContainText('重新选择');
  for (const [key, ids] of Object.entries(journeys)) await walk(page, key, ids);
  await wheelAndOpen(page);
  results.desktopPaths = Object.keys(journeys);
} finally {
  await browser.close();
}

const native = await nativeZoomBrowser(true);
try {
  const page = native.page;
  observe(page);
  await page.context().setOffline(true);
  await start(page);
  await calibrateDesktopWindow(page);
  results.beforeZoom = await zoomSize(page);
  await native.setZoom(2);
  results.native200 = await zoomSize(page);
  for (const [key, ids] of Object.entries(journeys)) await walk(page, key, ids);
  await comparePurposes(page, 'comparison-200');
  await wheelAndOpen(page);
  await native.setZoom(1);
  results.restored = await zoomSize(page);
  results.nativePaths = Object.keys(journeys);
} finally {
  await native.close();
}
assert.deepEqual(problems, [], '离线请求或浏览器错误');
results.wheelAndPointer = ['100%', '200%'];
results.externalRequestsAndErrors = problems;
const report = JSON.stringify(results, null, 2);
if (directory) await writeFile(resolve(directory, 'browser.json'), report + '\n');
console.log(report);
