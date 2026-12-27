// Normal menu in the same disposable database as the Go integration test.
// Live API. Fault cases may drop a response or submit a stale version. No stored credentials or simulated payroll results.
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
  const path = join(folder, (config.changes ? (zoom ? 'zoom-' : 'normal-') : '') + name + '.png');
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
  await choose('#group-period', config.months ? '2025-08' : '2025-07');
  await choose('#group-payer');
  await choose('#group-choice', 'G1薪资组');
  await page.keyboard.press('Tab');
  await expect(button('清点应算人员')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(
    page.getByRole('heading', { name: '可见 ' + count + ' 人 · ' + (count + 1) + ' 岗' }),
  ).toBeVisible({ timeout: 15000 });
  if (config.months) {
    stage = '相邻两期实发差额';
    const input = page.getByLabel(/实发差额至少/);
    await input.fill('97');
    await button('与上期对照').press('Enter');
    const compare = page.getByRole('table').locator('tbody tr');
    await expect(page.getByRole('heading', { name: /2025-07 至 2025-08/ })).toBeVisible({ timeout: 15000 });
    await expect(compare).toHaveCount(4);
    for (const key of ['本期新增', '本期移出', '应算未成', '实发差额'])
      await expect(compare.filter({ hasText: key })).toHaveCount(1);
    const diff = compare.filter({ hasText: '实发差额' });
    await expect(diff).toContainText('97.00 元');
    await expect(diff).toContainText('18,143.50 元');
    await expect(diff).toContainText('18,046.50 元');
    await capture(zoom ? 'compare-months-zoom' : 'compare-months');
    await diff.getByRole('link').first().press('Enter');
    await expect(page.getByText('主岗实发 18,143.50 元', { exact: true })).toBeVisible({ timeout: 15000 });
    const memberships = page.getByRole('link', { name: '查看归组原件', exact: true });
    const first = new URL(await memberships.first().getAttribute('href'), page.url());
    const last = new URL(await memberships.last().getAttribute('href'), page.url());
    expect(first.searchParams.get('trial')).not.toBe(last.searchParams.get('trial'));
    expect(first.searchParams.get('period')).not.toBe(last.searchParams.get('period'));
    expect(first.searchParams.get('membershipRevision')).toBe(last.searchParams.get('membershipRevision'));
    await memberships.last().press('Enter');
    await expect(page.getByRole('heading', { name: '计薪归属原件' })).toHaveCount(1, { timeout: 15000 });
    await expect(
      page.getByText(
        last.searchParams.get('trial') + '/' + (Number(last.searchParams.get('memberLine')) + 1),
        { exact: true },
      ),
    ).toBeVisible();
    await capture(zoom ? 'month-source-zoom' : 'month-source');
    await page.getByText('返回工资试算', { exact: true }).press('Enter');
    await expect(memberships.last()).toBeVisible({ timeout: 15000 });
    await link('返回名单').press('Enter');
    await expect(input).toHaveValue('97');
    await input.fill('97.01');
    await button('与上期对照').press('Enter');
    await expect(compare).toHaveCount(3, { timeout: 15000 });
    await expect(diff).toHaveCount(0);
    await link('返回本期名单').press('Enter');
    await expect(button('核对变动')).toBeVisible({ timeout: 15000 });
    console.log('两期差异、门槛及原件返回通过', zoom ? 200 : 100);
  } else if (config.seal) {
    stage = '办理整组封存';
    await expect(button('正式封存本组工资')).toHaveCount(0);
    await button('核对变动').press('Enter');
    await expect(page.getByText('需重算 0 人', { exact: true })).toBeVisible();
    await capture(zoom ? 'seal-before-zoom' : 'seal-before');
    async function revokeSide() {
      const result = await page.request.post(new URL(config.cutoff, page.url()).href);
      expect(result.status()).toBe(204);
    }
    if (config.cutoff && zoom) {
      await page.route(
        '**/payroll/group-runs/seal',
        async (route) => {
          const response = await route.fetch({ timeout: 45000 });
          expect(response.status()).toBe(200);
          await revokeSide();
          await route.fulfill({ response });
        },
        { times: 1 },
      );
    }
    async function changeTabs() {
      const path = page.url();
      const allowBlur = async (target) => {
        const cdp = await page.context().newCDPSession(target);
        await cdp.send('Emulation.setFocusEmulationEnabled', { enabled: true });
        await cdp.send('Emulation.setFocusEmulationEnabled', { enabled: false });
      };
      await allowBlur(page);
      const other = await page.context().newPage();
      await allowBlur(other);
      try {
        await other.bringToFront();
        await expect.poll(() => other.evaluate(() => document.hasFocus())).toBe(true);
        await expect.poll(() => page.evaluate(() => document.hasFocus())).toBe(false);
        const reload = page.waitForResponse(
          (r) => new URL(r.url()).pathname === '/api/v1/payroll/workspace' && r.ok(),
        );
        await page.bringToFront();
        await reload;
        await expect.poll(() => page.evaluate(() => document.hasFocus())).toBe(true);
        await expect(page).toHaveURL(path);
      } finally {
        await other.close();
      }
    }
    const loseReply = count === 3 && !config.cutoff && zoom;
    let lostKey;
    if (loseReply) {
      await page.route(
        '**/payroll/group-runs/seal',
        async (route) => {
          lostKey = await route.request().headerValue('idempotency-key');
          expect(lostKey).toBeTruthy();
          const response = await route.fetch({ timeout: 45000 });
          expect(response.status()).toBe(200);
          await changeTabs();
          console.log('封存已提交，答复到达前切换标签回原页');
          await route.abort('failed');
        },
        { times: 1 },
      );
    }
    const submittedAt = performance.now();
    await button('正式封存本组工资').press('Enter');
    if (count === 100) {
      await expect(page.getByText('正在封存本组工资，请稍候。', { exact: true })).toBeVisible();
      await expect(button('正式封存本组工资')).toHaveCount(0);
      await capture('seal-pending');
    }
    if (config.cutoff) {
      if (!zoom) {
        await expect(page.getByText('已正式封存 3 人的工资', { exact: true })).toBeVisible({
          timeout: 45000,
        });
        await revokeSide();
      }
      await expect(page.getByText('可见 2 人 · 2 岗', { exact: true })).toBeVisible({ timeout: 45000 });
      await expect(page.getByText(/已正式封存|整组正式号|个人正式号/)).toHaveCount(0);
      await expect(button('取消本批')).toHaveCount(0);
      await expect(button('正式封存本组工资')).toHaveCount(0);
      await capture(zoom ? 'withheld-before-reply' : 'withheld-after-poll');
      console.log(
        '兼岗撤权后仅显示两名可见人员，无整组回执和总人数',
        zoom ? '撤权后收到旧回执' : '回执后轮询',
      );
    } else {
      await expect(page.getByText('已正式封存 ' + count + ' 人的工资', { exact: true })).toBeVisible({
        timeout: Math.max(45000, (10 + count) * 1000),
      });
      console.log('从封存到显示正式回执', count, Math.round(performance.now() - submittedAt), '毫秒');
      await expect(button('取消本批')).toHaveCount(0);
      await expect(button('正式封存本组工资')).toHaveCount(0);
      const official = page.getByText(/^整组正式号 /);
      await expect(official).toBeVisible();
      const seal = (await official.innerText()).split(' ').at(-1);
      expect(seal).toMatch(/^[a-f0-9-]{36}$/);
      if (loseReply) {
        await expect(button('查回本人封存回执')).toBeVisible();
        await changeTabs();
        console.log('丢答后再次切换标签，回到原页');
        const observed = page.waitForResponse(
          (r) =>
            r.url().endsWith('/payroll/group-runs/seal') && r.request().postDataJSON().receiptOnly === true,
        );
        await button('查回本人封存回执').press('Enter');
        const recovered = await observed;
        expect(await recovered.request().headerValue('idempotency-key')).toBe(lostKey);
        expect(recovered.status()).toBe(200);
        expect((await recovered.json()).sealId).toBe(seal);
        await expect(page.getByText('已查回本人本次封存回执', { exact: true })).toBeVisible();
        await expect(official).toContainText(seal);
        console.log('完成封存后丢弃回执，仅按本人原请求号查回同一正式件');
      }
      await capture(zoom ? 'seal-after-zoom' : 'seal-after');
      if (count === 100) {
        await link('下一页').press('Enter');
        await expect(page.getByText('第 2 页', { exact: true })).toBeVisible();
      }
      const worker =
        count === 100
          ? page.getByRole('link', { name: /合成人员/ }).nth(2)
          : page.getByRole('link', { name: /合成人员0001/ });
      const workerId = await worker.getAttribute('id');
      await worker.press('Enter');
      await page.getByText('查看脱敏核算过程', { exact: true }).press('Enter');
      await expect(page.getByText(/计算实发工资（按人）/)).toBeVisible();
      await page.getByText('本次采用的原件', { exact: true }).press('Enter');
      const individual = page.getByRole('link', { name: /个人正式号/ });
      await expect(individual).toBeVisible();
      stage = '整组与个人正式原件互查';
      await capture(zoom ? 'seal-first-zoom' : 'seal-first');
      await individual.press('Enter');
      const origin = page.getByRole('link', { name: seal, exact: true });
      const opened = Date.now();
      await expect(origin).toBeVisible({ timeout: 25000 });
      console.log('从个人结果核对整组原号，等候毫秒', Date.now() - opened);
      const chosen = await origin.getAttribute('href');
      const detail = new URL(chosen, page.url()).searchParams;
      expect('roster-' + detail.get('rosterPerson')).toBe(workerId);
      if (count === 100) expect(detail.get('rosterPage')).toBe('2');
      await button('返回整组工资核算').press('Enter');
      await expect(individual).toBeFocused();
      await individual.press('Enter');
      await expect(origin).toBeVisible();
      await page.goBack();
      await expect(individual).toBeFocused();
      await individual.press('Enter');
      await origin.press('Enter');
      await expect(individual).toBeFocused();
      await link('返回名单').press('Enter');
      await expect(page.locator('#' + workerId)).toBeFocused();
      if (count === 100) await expect(page.getByText('第 2 页', { exact: true })).toBeVisible();
      console.log('个人正式原件、页面返回、浏览器后退和整组正式号均回原人原页');
      await expect(link('返回本次清点')).toBeVisible();
      await expect(official).toContainText(seal);
      await link('返回本次清点').press('Enter');
      stage = '归档和恢复';
      await expect(link('返回工资工作台')).toBeVisible();
      await expect(page.locator('details[open] > summary').filter({ hasText: '冻结记录' })).toBeVisible();
      if (count === 3) {
        // Simulate an outdated form. The live server must refuse the
        // submitted previous version and the page must retain the error.
        await page.route(
          '**/payroll/group-runs/archive',
          (route) =>
            route.continue({
              postData: JSON.stringify({ ...route.request().postDataJSON(), expected: crypto.randomUUID() }),
            }),
          { times: 1 },
        );
        const denied = page.waitForResponse((r) => r.url().endsWith('/payroll/group-runs/archive'));
        await page.getByRole('button', { name: /归档 .*的已封存批次/ }).press('Enter');
        expect((await denied).status()).toBe(409);
        expect(failures).toEqual([409]);
        failures.pop();
        await expect(page.getByRole('button', { name: /归档 .*的已封存批次/ })).toBeEnabled({
          timeout: 25000,
        });
        await expect(page.getByText('归档状态已变化，请重新核对')).toBeVisible();
      }
      await page.getByRole('button', { name: /归档 .*的已封存批次/ }).press('Enter');
      await expect(page.getByRole('button', { name: /归档 .*的已封存批次/ })).toHaveCount(0, {
        timeout: 25000,
      });
      await button('查看归档记录').press('Enter');
      await expect(button('恢复原批查阅')).toBeVisible();
      await capture(zoom ? 'archives-zoom' : 'archives');
      await button('恢复原批查阅').press('Enter');
      await expect(button('恢复原批查阅')).toHaveCount(0, { timeout: 25000 });
      const archiveAgain = page.getByRole('button', { name: /归档 .*的已封存批次/ });
      await expect(archiveAgain).toBeVisible({ timeout: 25000 });
      await button('查看归档记录').press('Enter');
      await expect(page.getByText('没有可查的归档批次', { exact: true })).toBeVisible();
      await expect(official).toContainText(seal);
      await expect(button('取消本批')).toHaveCount(0);
      console.log('整组封存、个人原件、诊断和归档恢复通过', zoom ? 200 : 100);
    }
  } else if (config.changes) {
    stage = '核对变动';
    const employee = page.getByRole('link', { name: /合成人员0002/ });
    const rows = page.getByRole('table', { name: '应算人员' }).locator('tbody tr');
    await button('核对变动').press('Enter');
    await expect(page.getByText('需重算 1 人', { exact: true })).toBeVisible({ timeout: 15000 });
    await expect(rows.nth(1)).toContainText('工资待遇');
    await expect(rows.first()).not.toContainText('需重算');
    await capture('impact');
    const started = performance.now();
    await button('重算受影响人员').press('Enter');
    await expect(rows.nth(1)).toContainText(zoom ? '实发 18,046.50 元' : '实发 18,628.50 元', {
      timeout: 25000,
    });
    console.log('从重算到列表实发刷新', Math.round(performance.now() - started), '毫秒');
    await expect(button('重算受影响人员')).toHaveCount(0);
    stage = '核对实发差额';
    await employee.press('Enter');
    const delta = page.getByRole('table', { name: '重算前后金额（元）' });
    await expect(delta).toBeVisible();
    const net = delta.getByRole('row').filter({ hasText: '实发' });
    await expect(net.getByRole('cell').last()).toHaveText(zoom ? '-582.00' : '582.00');
    const tax = delta.getByRole('row').filter({ hasText: '个税' });
    await expect(tax.getByRole('cell').last()).toHaveText(zoom ? '-18.00' : '18.00');
    await expect(page.getByRole('link', { name: /比较工资项目和采用依据/ })).toBeVisible();
    await capture('difference');
    await link('返回名单').press('Enter');
    await expect(employee).toBeFocused();
    stage = '全量试算对照';
    await button('核对变动').press('Enter');
    await expect(page.getByText('需重算 0 人', { exact: true })).toBeVisible({ timeout: 15000 });
    await button('全量试算对照').press('Enter');
    await expect(page.getByText('增量与全量结果一致，已核 ' + count + ' 人')).toBeVisible({
      timeout: Math.max(45000, count * 3000),
    });
    await capture('equal');
    if (count === 3) {
      stage = '从冻结记录查此前核算';
      const summary = page.locator('summary').filter({ hasText: '冻结记录' });
      await expect(summary).toBeVisible({ timeout: 15000 });
      if (!(await summary.evaluate((node) => node.parentElement.open))) await summary.press('Enter');
      await page.getByRole('link', { name: /当前版/ }).press('Enter');
      await expect(link('返回本次清点')).toBeVisible({ timeout: 15000 });
      await employee.press('Enter');
      stage = '此前核算原件和键盘返回';
      const historic = page.locator('summary').filter({ hasText: '此前核算' }).first();
      await historic.press('Enter');
      const groupOrigin = historic
        .locator('..')
        .getByRole('link', { name: '查看归组原件', exact: true })
        .first();
      const originId = await groupOrigin.getAttribute('id');
      await groupOrigin.press('Enter');
      const title = page.getByRole('heading', { name: '计薪归属原件', exact: true });
      await expect(title).toHaveCount(1, { timeout: 15000 });
      await expect(title).toBeFocused();
      await capture('previous-source');
      await page.getByText('返回工资试算', { exact: true }).press('Enter');
      await expect(page.locator('#' + originId)).toBeFocused({ timeout: 15000 });
      await page.locator('#' + originId).press('Enter');
      await expect(title).toBeVisible({ timeout: 15000 });
      await page.goBack();
      await expect(page.locator('#' + originId)).toBeFocused({ timeout: 15000 });
      console.log('此前核算 · 原件定位及两种键盘返回通过');
      await link('返回名单').press('Enter');
      await expect(employee).toBeFocused({ timeout: 15000 });
      await link('返回本次清点').press('Enter');
      await expect(page.getByRole('link', { name: /当前版/ })).toBeFocused({ timeout: 15000 });
    }
    console.log('核对变动、仅重算一人、原件差异和全量对照通过', zoom ? 200 : 100);
  } else {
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
      for (let i = 20; i < count; i += 20) {
        await link('下一页').press('Enter');
        await expect(page.getByText('第 ' + (i / 20 + 1) + ' 页', { exact: true })).toBeVisible();
        await expect(rows.first()).toContainText('合成人员' + String(i + 1).padStart(4, '0'));
      }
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
    if (lost) {
      stage = '查回取消回执';
      await button('清点应算人员').press('Enter');
      await expect(button('取消本批')).toBeVisible({ timeout: 20000 });
      await button('取消本批').press('Enter');
      await expect(button('查回原答')).toBeVisible({ timeout: 20000 });
      await button('查回原答').press('Enter');
      await expect(page.getByText(/已查回取消回执/)).toBeVisible({ timeout: 20000 });
      await expect(button('取消本批')).toHaveCount(0);
      await expect(button('开始核算')).toHaveCount(0);
      await capture('cancel-reply');
      console.log('取消提交后失答，按原号查回通过');
    }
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
