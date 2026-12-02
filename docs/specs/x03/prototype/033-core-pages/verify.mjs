import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { writeFile, readFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL, fileURLToPath } from 'node:url';
import { chromium, expect } from '@playwright/test';
import { calibrateDesktopWindow, nativeZoomBrowser } from '../../../../../tests/e2e/native-zoom-support.ts';

const dir = fileURLToPath(new URL('./', import.meta.url));
const local = (name) => pathToFileURL(resolve(dir, name)).href;
const draw = process.argv.includes('--draw'),
  reportIndex = process.argv.indexOf('--report');
const problems = [],
  result = {};
const proxy = 'a38d0214-72b9-4c42-8907-71e21ccbf220';
const home = '097bb83d-a0ee-463e-a163-d5fd67c51001';
const work = local('workspace.html');
const expected = [
  '账号目录',
  '角色与策略目录',
  '基本工资调薪',
  '调整基本工资调薪权限',
  '小王的授权',
  '授予徐宁业务职责',
  '撤销小王的限时代理',
  '林岚的调薪授权管理职责',
  '基本工资调薪的变更影响',
];
function observe(p) {
  p.setDefaultTimeout(6000);
  p.on('pageerror', (e) => problems.push(e.message));
  p.on('request', (r) => {
    if (/^https?:/.test(r.url())) problems.push(r.url());
  });
}
async function noOverflow(p) {
  assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), '正文出现横向溢出');
}
async function restart(p, route) {
  await p.goto(work + '#' + route);
  await p.reload();
  await expect(p.locator('h1')).toBeVisible();
}
async function menu(p, name) {
  await p.locator('#navtoggle').click();
  await p.locator('#navlinks').getByRole('link', { name, exact: true }).click();
}
async function anchor(p, route, root = '#pagebody') {
  await p.locator(root).locator(`a[href="#${route}"]`).first().click();
}
async function tabTo(p, locator) {
  for (let i = 0; i < 80; i++) {
    if (await locator.evaluate((el) => el === document.activeElement)) return;
    await p.keyboard.press('Tab');
  }
  assert.fail('未能用键盘到达 ' + locator);
}
async function onboard(p) {
  await restart(p, 'directory');
  await menu(p, '账号');
  await anchor(p, 'new-account', '#controls');
  await p.locator('#login').fill('wang.hr');
  await p.locator('#display').fill('刘禾');
  await p.locator('#credential').fill(randomUUID());
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#login-error')).toContainText('已使用');
  await p.locator('#login').fill('liu.demo');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#notice')).toContainText('0 份');
  await anchor(p, 'grants/liu.demo', '#controls');
  await anchor(p, 'assign/liu.demo', '#controls');
  await p.getByRole('button', { name: '查看角色与策略' }).click();
  await expect(p.locator('#source-details')).toContainText('个人基本工资金额');
  await p.getByRole('button', { name: '返回表单' }).click();
  await p.locator('#role').selectOption('dept');
  await p.locator('#role').selectOption('org');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#purpose-error')).toBeVisible();
  await p.locator('#purpose').selectOption('选择管理业务单元');
  await p.locator('#controls').getByRole('link', { name: '取消' }).click();
  await p.getByRole('button', { name: '继续编辑' }).click();
  await expect(p.locator('#purpose')).toHaveValue('选择管理业务单元');
  await p.locator('#role').selectOption('salary');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('h1')).toContainText('刘禾的基本工资调薪 · 本职');
  await expect(p.locator('#pagebody')).toContainText('运营部及下级 · 计划 A');
  await p.locator('.ctrlback').click();
  await expect(p.locator('tbody tr')).toHaveCount(1);
}
async function revoke(p) {
  await restart(p, 'directory');
  await anchor(p, 'grants/wang.hr');
  await p.locator('#findform input').fill('限时代理');
  await p.getByRole('button', { name: '查询', exact: true }).click();
  await anchor(p, 'revoke/' + proxy);
  await expect(p.locator('.summary')).toContainText('仍可凭本职');
  await expect(p.locator('#pagebody')).toContainText(home);
  await p.locator('#controls').getByRole('link', { name: '取消' }).click();
  await expect(p.locator(`a[href="#revoke/${proxy}"]`)).toBeFocused();
  await expect(p.locator('tbody tr')).toHaveCount(1);
  await anchor(p, 'revoke/' + proxy);
  await p.locator('#reason').fill('代理工作已交还');
  await p.getByRole('button', { name: '确认撤销代理' }).click();
  await expect(p.locator('tbody tr')).toContainText('已撤销');
  await p.getByRole('button', { name: '清除', exact: true }).click();
  await expect(p.locator('tr').filter({ has: p.locator(`a[href="#grant/${home}"]`) })).toContainText(
    '生效中',
  );
  await anchor(p, 'grant/' + proxy);
  await expect(p.locator('#pagebody')).toContainText('代理工作已交还');
}
async function temporaryGrant(p) {
  await restart(p, 'assign/xu.hr');
  await p.getByRole('radio', { name: '限时代理', exact: true }).check();
  await p.locator('#endAt').fill('2026-12-01 18:00:00');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#endAt-error')).toContainText('晚于开始时刻');
  await p.locator('#endAt').fill('2026-12-07 18:00:00');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('h1')).toContainText('徐宁的基本工资调薪 · 限时代理');
  await expect(p.locator('#pagebody')).toContainText('2026-12-07 18:00:00');
}
async function createRole(p) {
  await restart(p, 'roles');
  await anchor(p, 'new-role', '#controls');
  await p.locator('#roleName').fill('调薪资料维护');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#action-error')).toContainText('至少一项业务动作');
  await p.getByRole('checkbox', { name: '调薪', exact: true }).check();
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('h1')).toHaveText('调薪资料维护');
  await expect(p.locator('#notice')).toContainText('生效记录已保存');
}
async function followRole(p) {
  await restart(p, 'roles');
  await expect(p.locator('tr').filter({ hasText: '基本工资调薪' })).toHaveCount(1);
  await anchor(p, 'role/salary');
  await anchor(p, 'edit-role/salary', '#controls');
  await p.locator('#roleDate').fill('2026-12-05');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#date-error')).toContainText('已有记录');
  await p.locator('#roleDate').fill('2026-12-08');
  await p.locator('#fieldPolicy').selectOption('limited');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await expect(p.locator('#notice')).toContainText('生效记录已保存');
  const ids = [home, 'cd71b4ae-ed43-49ca-b7b2-47e225400005'];
  for (const [clock, policy] of [
    ['2026-12-02 10:00:00', 'pay1'],
    ['2026-12-05 10:00:00', 'pay2'],
    ['2026-12-10 10:00:00', 'limited'],
  ]) {
    await p.locator('#demo-time').selectOption(clock);
    for (const id of ids) {
      await p.evaluate((route) => (location.hash = route), 'grant/' + id);
      await expect(p.locator('#pagebody a[href="#field/' + policy + '"]')).toBeVisible();
      await expect(p.locator('#pagebody')).toContainText(id);
    }
  }
  await p.evaluate(() => (location.hash = 'grants/wang.hr'));
  await expect(p.locator('tbody tr').filter({ hasText: '限时代理' })).toContainText('已到期');
  await p.evaluate(() => (location.hash = 'correct-role/salary/2026-12-10'));
  await p.locator('#roleState').selectOption('inactive');
  await p.getByRole('button', { name: '保存', exact: true }).click();
  await p.evaluate(() => (location.hash = 'grants/wang.hr'));
  await expect(p.locator('tbody tr').filter({ hasText: '本职' }).first()).toContainText('角色停用');
  await p.evaluate(() => (location.hash = 'delete-role/salary/2026-12-10'));
  await p.getByRole('button', { name: '确定删除' }).click();
  await expect(p.locator('.date-axis')).not.toContainText('2026-12-10');
  await p.evaluate(() => (location.hash = 'grants/wang.hr'));
  await expect(p.locator('tbody tr').filter({ hasText: '本职' }).first()).toContainText('生效中');
  await restart(p, 'restricted');
  await expect(p.getByRole('button', { name: '停用此策略' })).toBeDisabled();
  await expect(p.locator('tbody tr')).toHaveCount(1);
  for (const hidden of ['小王', '周原', '小陈']) await expect(p.locator('main')).not.toContainText(hidden);
}

const browser = await chromium.launch();
try {
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    locale: 'zh-CN',
    offline: true,
  });
  const atlas = await ctx.newPage();
  observe(atlas);
  await atlas.goto(local('index.html'));
  const cards = await atlas
    .locator('.plate')
    .evaluateAll((els) => els.map((el) => ({ file: el.dataset.file, url: el.querySelector('a').href })));
  assert.equal(cards.length, expected.length);
  assert.equal(new Set(cards.map((c) => c.url)).size, expected.length);
  for (const [i, card] of cards.entries()) {
    const p = await ctx.newPage();
    observe(p);
    await p.goto(card.url);
    await expect(p.locator('h1')).toHaveText(expected[i]);
    await p.evaluate(() => document.fonts.ready);
    await noOverflow(p);
    assert(
      await p.locator('.paper').evaluate((el) => el.getBoundingClientRect().bottom <= innerHeight),
      '主稿截断 ' + card.file,
    );
    if (draw) {
      await p.addStyleTag({ content: '.atlas-return {visibility:hidden}' }); // reviewer navigation sits outside the business canvas
      await p.screenshot({ path: resolve(dir, 'screens', card.file + '.png') });
    }
    const data = await readFile(resolve(dir, 'screens', card.file + '.png'));
    assert.deepEqual([data.readUInt32BE(16), data.readUInt32BE(20)], [1440, 900]);
    await p.close();
  }
  await atlas.reload();
  await atlas.locator('.plate img').evaluateAll((imgs) => Promise.all(imgs.map((img) => img.decode())));
  if (draw) await atlas.screenshot({ path: resolve(dir, 'overview.png'), fullPage: true });
  const p = await ctx.newPage();
  observe(p);
  await onboard(p);
  await temporaryGrant(p);
  await revoke(p);
  await createRole(p);
  await followRole(p);
  await restart(p, 'role/salary');
  await anchor(p, 'scope/pay', '#pagebody');
  await p.locator('.ctrlback').click();
  await expect(p.locator('h1')).toHaveText('基本工资调薪');
  await restart(p, 'directory');
  await anchor(p, 'grants/lin.sec');
  await anchor(p, 'management/lin.sec', '#record');
  await anchor(p, 'mandate/lin.sec');
  await expect(p.locator('#pagebody')).toContainText('最长代理期限');
  result.browser = browser.version();
  result.desktop = [1440, 900];
  result.drawings = cards.map((c, i) => ({ file: c.file, title: expected[i] }));
  result.walks = [
    '账号重名纠正、开户后分配本职、切换角色和用途、草稿离开保护',
    '限时代理到期时刻就地纠正、精确时间回读',
    '按份撤销和取消、原行和原筛选、保留本职',
    '新建角色、勾选业务动作、保存首条记录',
    '同日重复拒绝、既有两份授权自动跟随角色增权与收权、代理准时到期',
    '受限查看、管理委派和范围定义',
  ];
} finally {
  await browser.close();
}
const native = await nativeZoomBrowser(true);
try {
  const p = native.page;
  observe(p);
  await native.context.setOffline(true);
  await restart(p, 'grants/wang.hr');
  await calibrateDesktopWindow(p);
  await native.setZoom(2);
  result.native200 = await p.evaluate(() => ({
    viewport: [innerWidth, innerHeight],
    window: [outerWidth, outerHeight],
    ratio: devicePixelRatio,
  }));
  await noOverflow(p);
  await tabTo(p, p.locator(`a[href="#revoke/${proxy}"]`));
  await p.keyboard.press('Enter');
  await expect(p.locator('h1')).toHaveText('撤销小王的限时代理');
  await noOverflow(p);
  await p.mouse.move(420, 530);
  await p.mouse.wheel(0, 420);
  await expect.poll(() => p.evaluate(() => scrollY)).toBeGreaterThan(0);
  await tabTo(p, p.locator('#reason'));
  await p.keyboard.insertText('代理交还');
  await tabTo(p, p.locator('#controls a.btn'));
  await p.keyboard.press('Enter');
  await expect(p.locator('#discard')).toBeVisible();
  await tabTo(p, p.getByRole('button', { name: '放弃修改' }));
  await p.keyboard.press('Enter');
  await expect(p.locator(`a[href="#revoke/${proxy}"]`)).toBeFocused();
  const assign = p.locator('a[href="#assign/wang.hr"]');
  await tabTo(p, assign);
  await p.keyboard.press('Enter');
  await noOverflow(p);
  await tabTo(p, p.locator('[data-action="source"]'));
  await p.keyboard.press('Enter');
  await expect(p.locator('#source-view')).toBeVisible();
  await p.keyboard.press('Escape');
  await tabTo(p, p.getByRole('button', { name: '保存', exact: true }));
  await p.keyboard.press('Enter');
  await expect(p.locator('#notice')).toContainText('已保存此份');
  await native.setZoom(1);
  result.native200Paths = ['键盘定位和取消代理、原行焦点', '查看角色定义、保存授予', '滚轮和返回'];
} finally {
  await native.close();
}
assert.deepEqual(problems, []);
result.externalRequestsAndErrors = problems;
const report = JSON.stringify(result, null, 2) + '\n';
if (reportIndex !== -1) await writeFile(resolve(process.argv[reportIndex + 1]), report);
console.log(report);
