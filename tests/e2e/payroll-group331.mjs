// Normal menu in the same disposable database as the Go integration test.
// No API interception, saved credentials, or precomputed browser results.
import { chromium, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { openZoomBrowser, calibrateDesktopWindow, captureDesktopWindow } from './native-zoom-browser.ts';
const config = JSON.parse(readFileSync(0, 'utf8'));
const origin = process.argv[2];
const { count, missing, zoom, lost } = config;
const folder = process.env.CHNHCM_GROUP_CAPTURES;
const native = zoom ? await openZoomBrowser(origin, true) : null;
const browser = native ? null : await chromium.launch();
const page = native?.page ?? (await browser.newPage({ viewport: { width: 1440, height: 900 } }));
page.setDefaultTimeout(25000);
const button = (name) => page.getByRole('button', { name, exact: true });
const link = (name) => page.getByRole('link', { name, exact: true });
const choose = async (selector, name) => {
  await page.locator(selector).click();
  const option = name ? page.getByRole('option', { name, exact: true }) : page.getByRole('option');
  await expect(option).toHaveCount(1);
  await option.press('Enter');
};
const capture = async (name) => {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  expect(extra).toBeLessThanOrEqual(1);
  if (!folder) return;
  const path = join(folder, name + '.png');
  if (native) await captureDesktopWindow(page, path, 1280, 900);
  else await page.screenshot({ path });
};
const failures = [];
page.on('response', (response) => {
  if (response.url().includes('/api/v1/payroll/group-runs') && !response.ok())
    failures.push(response.status());
});
let stage = '登录';
try {
  await page.goto(origin);
  await page.getByLabel('登录名').fill(config.login);
  await page.getByLabel('密码').fill(config.password);
  await button('登录').click();
  await expect(button('切换应用')).toBeVisible({ timeout: 20000 });
  if (native) {
    await calibrateDesktopWindow(page);
    await native.setZoom(2);
  }
  console.log(
    '331 Chromium',
    page.context().browser()?.version(),
    await page.evaluate(() => [outerWidth, outerHeight, innerWidth, innerHeight, devicePixelRatio]),
  );
  stage = '工资工作台';
  const drawer = button('打开导航');
  if (await drawer.isVisible()) {
    await drawer.click();
    const nav = page.locator('#navigation-drawer');
    for (const name of ['工资', '工资核算']) {
      const group = nav.getByRole('button', { name, exact: true });
      if ((await group.getAttribute('aria-expanded')) !== 'true') await group.click();
    }
    await nav.getByRole('button', { name: '工资工作台', exact: true }).click();
  } else {
    await button('切换应用').click();
    await page.getByRole('menuitem', { name: '工资', exact: true }).click();
  }
  await expect(page.getByRole('heading', { name: '工资工作台', exact: true })).toBeVisible();
  await capture('desk');
  await link('整组工资核算').press('Enter');
  stage = '应算人员';
  await choose('#group-period', '2025-07');
  await choose('#group-payer');
  await choose('#group-choice', 'G1薪资组');
  await page.keyboard.press('Tab');
  await expect(button('清点应算人员')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(
    page.getByRole('heading', { name: '可见 ' + count + ' 人 · ' + (count + 1) + ' 岗' }),
  ).toBeVisible({ timeout: 15000 });
  await button('冻结名单').press('Enter');
  if (lost) {
    await expect(button('查回原答')).toBeVisible({ timeout: 20000 });
    await button('查回原答').press('Enter');
    await expect(page.getByText(/已查回冻结回执/)).toBeVisible({ timeout: 20000 });
    await capture('reply');
  } else await expect(page.getByText('已冻结应算人员名单')).toBeVisible({ timeout: 20000 });
  stage = '批量核算';
  const start = Date.now();
  await button('开始核算').press('Enter');
  if (lost) {
    await expect(button('按原请求续办')).toBeVisible({ timeout: 20000 });
    await button('按原请求续办').press('Enter');
    console.log('实测冻结、任务受理丢答后原号查回和续办');
  }
  if (count >= 100) {
    await button('本段完成后暂停').click();
    await expect(button('恢复核算')).toBeVisible({ timeout: 45000 });
    await capture('paused');
    await button('恢复核算').press('Enter');
  }
  const progress = page.getByRole('region', { name: '核算进度' });
  await expect(progress).toContainText('核算结束', { timeout: Math.max(75000, count * 4000) });
  await expect(progress).toContainText(
    '已算 ' + (count - missing) + ' 人 待补 ' + missing + ' 人 待处理 0 人 处理中 0 人',
    { timeout: 20000 },
  );
  const rows = page.getByRole('table', { name: '应算人员' }).locator('tbody tr');
  await expect(rows).toHaveCount(Math.min(count, 20), { timeout: 25000 });
  await expect(rows.first()).toContainText('实发 18,046.50 元');
  console.log(
    '整组已算',
    count - missing,
    '待补',
    missing,
    '核算至显示明细',
    Date.now() - start,
    '毫秒',
    '含暂停与恢复',
    count >= 100,
  );
  await capture('calculated');
  stage = '双岗原件';
  const employee = page.getByRole('link', { name: /合成人员0001/ });
  await employee.press('Enter');
  const proof = page.getByText('本次采用的原件', { exact: true });
  await expect(proof).toBeVisible({ timeout: 20000 });
  await proof.press('Enter');
  await expect(
    page.getByText(/应发 20,000.00 元.*个人扣款 1,550.00 元.*个税 403.50 元.*实发 18,046.50 元/),
  ).toBeVisible();
  await expect(page.getByText('主岗实发 10,046.50 元', { exact: true })).toBeVisible();
  await expect(page.getByText('兼岗 1 的实发 8,000.00 元', { exact: true })).toBeVisible();
  for (const title of ['拟发收入', '扣缴评估', '参缴义务']) {
    await expect(page.getByText(new RegExp('^' + title + ' [a-f0-9-]{36}$')).first()).toBeVisible();
  }
  await expect(page.getByRole('heading', { name: '主岗工资', exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: /^兼岗 1 的工资/ })).toBeVisible();
  await capture('original');
  await link('返回名单').press('Enter');
  await expect(employee).toBeFocused({ timeout: 20000 });
  if (missing) {
    stage = '待补项';
    for (let i = 20; i < count; i += 20) await link('下一页').press('Enter');
    await expect(rows.last()).toContainText('请从参缴业务核对本期义务和缴付', { timeout: 20000 });
    await expect(rows.last()).not.toContainText('实发');
    await capture('pending');
    const pendingEntry = rows.last().getByRole('link', { name: /合成人员/ });
    await pendingEntry.press('Enter');
    const enrollment = link('办理参保与缴存登记');
    await expect(enrollment).toBeVisible({ timeout: 20000 });
    await enrollment.press('Enter');
    await expect(button('返回整组核算')).toBeVisible({ timeout: 20000 });
    await capture('enrollment');
    await button('返回整组核算').press('Enter');
    await expect(enrollment).toBeVisible({ timeout: 20000 });
    await link('返回名单').press('Enter');
    await expect(pendingEntry).toBeFocused({ timeout: 20000 });
  }
  expect(failures).toEqual([]);
  console.log('正常菜单、原件与返回通过');
} catch (error) {
  console.error('停止于', stage, '核算接口错误码', failures);
  await capture('failure').catch(() => {});
  throw error;
} finally {
  if (native) await native.close();
  else await browser.close();
}
