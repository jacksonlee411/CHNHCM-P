import { desktopViewports } from './desktop-viewports.mjs';
import { chromium } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { existsSync } from 'node:fs';
import { execFileSync, spawn } from 'node:child_process';
import { localConnection } from '../../scripts/local-runtime.mjs';
import { test, expect, type Page } from './fixtures';
import { open } from './bu-support';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { request } from './dated-object-support';
import { namedMenu308, reference308 } from './staffing308-support';
import { create, root } from './legal-entity206-support';

const policyPath = '/settings/staffing/assignment-policies';
const policyMenu = (page: Page) => namedMenu308(page, '任职与占编规则', '职务配置', policyPath);
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const field = (page: Page, name: string) => page.getByRole('textbox', { name: new RegExp('^' + name) });
const date = (page: Page, name: string) => page.getByRole('textbox', { name: new RegExp('^' + name) });
async function layout(page: Page) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1))
    .toBe(true);
}
async function purposeMenu(page: Page, code: string) {
  await namedMenu308(page, '法律实体', '组织配置', root);
  await page.getByRole('textbox', { name: '搜索编码或名称' }).fill(code);
  await button(page, '查询').click();
  await page.getByRole('link', { name: code + '主体', exact: true }).click();
  await page.getByRole('link', { name: '用途与绑定' }).click();
  await expect(page.getByRole('heading', { name: '用途与绑定' })).toBeVisible();
}

test('408 从用途返回时迟到的主体资料保留查询人员已选的焦点', async ({ page }) => {
  await open(page);
  const code = await create(page);
  await page.context().clearCookies();
  await open(page, 'reader');
  await purposeMenu(page, code);
  const detail = new URL(page.url()).pathname.replace(/\/purposes$/, '');
  const tab = page.getByRole('link', { name: '用途与绑定' });
  const returnToEntity = page.getByRole('link', { name: '返回法律实体' });
  await returnToEntity.press('Enter');
  await expect(tab).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(returnToEntity).toBeVisible();

  await page.goBack();
  await expect(tab).toBeFocused();
  await tab.press('Enter');
  await expect(returnToEntity).toBeVisible();

  let received!: () => void;
  let release!: () => void;
  const responseReady = new Promise<void>(resolve => { received = resolve; });
  const hold = new Promise<void>(resolve => { release = resolve; });
  await page.route(url => url.pathname === '/api/v1/legal-entities/' + detail.split('/').at(-1), async route => {
    const response = await route.fetch();
    received();
    await hold;
    await route.fulfill({ response });
  }, { times: 1 });
  const back = page.getByRole('link', { name: '返回列表' });
  try {
    await returnToEntity.press('Enter');
    await responseReady;
    await back.focus();
    await expect(back).toBeFocused();
  } finally {
    release();
  }
  await expect(tab).toBeVisible();
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(back).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByLabel('搜索编码或名称')).toHaveValue(code);
});

async function publish(page: Page, category: string) {
  await button(page, '新增').click();
  await field(page, '人员类别').fill(category);
  await field(page, '用途').fill('hire');
  await date(page, '生效日期').fill('2027-04-01');
  await date(page, '首个不适用日').fill('2027-06-01');
  await date(page, '首个不适用日').press('Tab');
  await page.keyboard.press('Tab');
  await expect(page.locator('.record-control-actions').getByRole('button', { name: '保存', exact: true })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByText('已保存。', { exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: category + ' · hire' })).toBeVisible();
  await layout(page);
}

test('400 用途草稿在另一窗口更正后保留原版本和输入', async ({ page }) => {
  await open(page);
  await purposeMenu(page, await create(page));
  await button(page, '新增').click();
  await date(page, '生效日期').fill('2027-04-01');
  await field(page, '资格或绑定依据').fill('原始依据');
  await button(page, '保存').click();
  await button(page, '更正记录').click();
  await field(page, '资格或绑定依据').fill('待核对依据');
  const other = await page.context().newPage();
  await other.goto(page.url());
  await button(other, '更正记录').click();
  await field(other, '资格或绑定依据').fill('另一窗口的依据');
  await button(other, '保存').click();
  await expect(other.getByText('另一窗口的依据', { exact: true })).toBeVisible();
  await other.close();
  const read = page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/purposes'));
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  expect((await read).status()).toBe(200);
  const save = page.waitForResponse(r => r.request().method() === 'POST' && r.url().endsWith('/purposes'));
  await button(page, '保存').click();
  expect((await save).status()).toBe(409);
  await expect(field(page, '资格或绑定依据')).toHaveValue('待核对依据');
  await expect(button(page, '重新读取当前资料')).toBeVisible();
});

for (const [width, height] of desktopViewports) {
  test(`400 用途与任职政策 ${width}×${height}`, async ({ page }) => {
    test.setTimeout(150000);
    await open(page);
    const code = await create(page);
    const category = '员工' + randomUUID().slice(0, 8);
    await page.setViewportSize({ width, height });
    await purposeMenu(page, code);
    await button(page, '新增').click();
    await expect(date(page, '生效日期')).toHaveValue('1900-01-01');
    await date(page, '生效日期').fill('2027-04-01');
    await date(page, '首个不适用日').fill('2027-05-01');
    await field(page, '资格或绑定依据').fill('组织授权决定');
    await layout(page);
    await button(page, '保存').click();
    await expect(page.getByText('组织授权决定', { exact: true })).toBeVisible();
    await button(page, '更正记录').click();
    await expect(field(page, '资格或绑定依据')).toHaveValue('组织授权决定');
    await date(page, '首个不适用日').fill('');
    await button(page, '保存').click();
    await expect(page.getByText('2027-04-01 起', { exact: true })).toBeVisible();
    await policyMenu(page);
    await publish(page, category);
    if (width === 1440 && height === 900) {
      await field(page, '筛选规则').fill(category);
      await expect(page.locator('.object-detail-section')).toHaveCount(1);
      const policy = page.locator('.object-detail-section').filter({ has: page.getByRole('heading', { name: category + ' · hire', exact: true }) });
      await policy.getByRole('button', { name: '插入后续期间' }).click();
      await date(page, '生效日期').fill('2027-05-01');
      await page.getByRole('combobox', { name: '任职模式' }).click();
      await page.getByRole('option', { name: '按岗位免占编' }).click();
      await button(page, '保存').click();
      await expect(page.getByText('2027-04-01 起，2027-05-01 起不再适用')).toBeVisible();
      await expect(page.getByText('按岗位免占编', { exact: true })).toBeVisible();
    }
    await page.context().clearCookies();
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, 'reader');
    await page.setViewportSize({ width, height });
    await purposeMenu(page, code);
    await expect(button(page, '新增')).toHaveCount(0);
    await expect(button(page, '更正记录')).toHaveCount(0);
    await field(page, '筛选规则').fill('用人单位');
    await page.getByRole('combobox', { name: '资料版本' }).click();
    await page.getByRole('option', { name: /第 1 版/ }).click();
    await expect(page.getByText('2027-04-01 起，2027-05-01 起不再适用')).toBeVisible();
    expect(new URL(page.url()).searchParams.get('ruleVersion')).toBeTruthy();
    await page.reload();
    await expect(field(page, '筛选规则')).toHaveValue('用人单位');
    await expect(page.getByText('2027-04-01 起，2027-05-01 起不再适用')).toBeVisible();
    await button(page, '返回当前资料').press('Enter');
    await expect(page.getByRole('combobox', { name: '资料版本' })).toBeFocused();
    await layout(page);
    await policyMenu(page);
    await field(page, '筛选规则').fill(category);
    await expect(page.getByText('仅按职务', { exact: true })).toBeVisible();
    await expect(button(page, '新增')).toHaveCount(0);
    await layout(page);
  });
}
test('400 原生 200% 规则维护、保存及返回', async () => {
  test.setTimeout(140000);
  let display = 5800 + (process.pid % 1000);
  while (existsSync('/tmp/.X11-unix/X' + display) || existsSync('/tmp/.X' + display + '-lock')) display++;
  const env = { ...process.env, DISPLAY: ':' + display };
  const xvfb = spawn(
    'Xvfb',
    [env.DISPLAY, '-screen', '0', '1920x1200x24', '-nolisten', 'tcp', '-nolisten', 'unix'],
    { env, stdio: ['ignore', 'ignore', 'pipe'] },
  );
  xvfb.stderr?.on('data', (data) => process.stderr.write(data));
  let browser: Awaited<ReturnType<typeof chromium.launch>> | undefined;
  try {
    await expect
      .poll(
        () => {
          try {
            execFileSync('xdpyinfo', [], { env, stdio: 'ignore', timeout: 1000 });
            return true;
          } catch {
            return false;
          }
        },
        { timeout: 15000 },
      )
      .toBe(true);
    browser = await chromium.launch({
      headless: false,
      env,
      args: ['--window-size=1280,1039', '--ozone-platform=x11'],
    });
    const ctx = await browser.newContext({
      viewport: null,
      deviceScaleFactor: undefined,
      baseURL: localConnection().webOrigin,
    });
    const page = await ctx.newPage();
    await open(page);
    const code = await create(page);
    const cdp = await ctx.newCDPSession(page),
      win = await cdp.send('Browser.getWindowForTarget');
    const size = await page.evaluate(() => ({ w: innerWidth, h: innerHeight }));
    await cdp.send('Browser.setWindowBounds', {
      windowId: win.windowId,
      bounds: { width: win.bounds.width! + 1280 - size.w, height: win.bounds.height! + 900 - size.h },
    });
    const dims = () => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]);
    await expect.poll(dims).toEqual([1280, 900, 1]);
    const zoom = (n: number) =>
      execFileSync('python3', ['docs/verification/data/100-ui-baseline/native-zoom.py', String(n)], {
        env,
        stdio: 'pipe',
      });
    zoom(5);
    await expect.poll(dims).toEqual([640, 450, 2]);
    await purposeMenu(page, code);
    await button(page, '新增').click();
    await field(page, '资格或绑定依据').fill('原生缩放授权');
    await date(page, '生效日期').fill('2027-04-01');
    await button(page, '保存').click();
    await expect(page.getByText('原生缩放授权')).toBeVisible();
    await button(page, '更正记录').click();
    await date(page, '首个不适用日').fill('2027-03-31');
    await button(page, '保存').click();
    await expect(page.getByRole('alert').filter({ hasText: '有效期间' })).toBeFocused();
    await button(page, '取消编辑').click();
    await button(page, '继续编辑').click();
    await expect(date(page, '首个不适用日')).toHaveValue('2027-03-31');
    await button(page, '取消编辑').click();
    await button(page, '放弃修改').click();
    await expect(button(page, '更正记录')).toBeFocused();
    await page.getByRole('link', { name: /返回/ }).click();
    await expect(page.getByRole('link', { name: '用途与绑定' })).toBeFocused();
    await policyMenu(page);
    await publish(page, '原生' + randomUUID().slice(0, 8));
    console.log(
      JSON.stringify(
        await page.evaluate(() => ({
          viewport: [innerWidth, innerHeight],
          outer: [outerWidth, outerHeight],
          zoom: devicePixelRatio,
          navigator: navigator.userAgent,
        })),
      ),
    );
    zoom(0);
    await expect.poll(dims).toEqual([1280, 900, 1]);
  } finally {
    await browser?.close();
    xvfb.kill();
  }
});

for (const type of ['政策', '用途'] as const) {
  test(`400 ${type}已保存但响应中断，刷新后由原号查回`, async ({ page }) => {
    test.setTimeout(120000);
    await open(page);
    const policy = type === '政策';
    const label = '恢复' + randomUUID().slice(0, 8);
    const entity = policy ? '' : await create(page);
    const other = policy ? '' : await create(page);
    if (policy) await policyMenu(page);
    else await purposeMenu(page, entity);
    await button(page, '新增').click();
    if (policy) {
      await field(page, '人员类别').fill(label);
      await field(page, '用途').fill('hire');
    } else await field(page, '资格或绑定依据').fill(label);
    await date(page, '生效日期').fill('2027-04-01');
    // Keep another entity's unsent draft open while the first tab loses its response.
    const recoveryPage = policy ? page : await page.context().newPage();
    if (!policy) {
      await recoveryPage.goto('/');
      await purposeMenu(recoveryPage, other);
      await button(recoveryPage, '新增').click();
      await field(recoveryPage, '资格或绑定依据').fill('独立的未保存草稿');
    }
    let saved = '',
      writes = 0;
    const endpoint = policy ? '**/api/v1/assignment-policies' : '**/api/v1/legal-entities/*/purposes';
    await page.route(endpoint, async (route) => {
      if (route.request().method() !== 'POST') return route.continue();
      writes++;
      const res = await route.fetch();
      expect(res.status()).toBe(200);
      saved = (await res.json()).submissionId;
      await route.abort();
    });
    const recovery = policy
      ? '**/api/v1/assignment-policies/submissions/*/resolve'
      : '**/api/v1/legal-entities/purpose-submissions/*/resolve';
    await page.route(recovery, (route) => route.abort());
    await button(page, '保存').click();
    await expect(page.getByText('有一笔保存结果待确认。')).toBeVisible();
    await expect.poll(() => saved).not.toBe('');
    const key = 'chnhcm-pending-' + (policy ? 'assignment-policy' : 'legal-purpose');
    const refs = await page.evaluate((key) => JSON.parse(localStorage.getItem(key) ?? '[]'), key);
    expect(refs).toHaveLength(1);
    expect(Object.keys(refs[0]).sort()).toEqual(['instanceRef', 'subjectRef', 'submissionId']);
    expect(refs[0].submissionId).toBe(saved);
    await page.reload();
    await expect(button(page, '新增')).toBeDisabled();
    await page.unroute(recovery);
    const acknowledged = recoveryPage.waitForResponse(
      (r) => r.url().endsWith('/' + saved + '/resolve') && r.status() === 200,
    );
    await button(recoveryPage, '查看保存结果').click();
    await acknowledged;
    await expect(recoveryPage.getByText('原提交已保存。', { exact: true })).toBeVisible();
    if (policy) {
      await field(page, '筛选规则').fill(label);
      await expect(page.getByRole('heading', { name: label + ' · hire' })).toHaveCount(1);
    } else {
      await expect(field(recoveryPage, '资格或绑定依据')).toHaveValue('独立的未保存草稿');
      await button(recoveryPage, '取消编辑').click();
      await button(recoveryPage, '放弃修改').click();
      await expect(recoveryPage.getByText(label, { exact: true })).toHaveCount(0);
      await purposeMenu(recoveryPage, entity);
      await expect(recoveryPage.getByText(label, { exact: true })).toHaveCount(1);
      await recoveryPage.close();
    }
    expect(writes).toBe(1);
  });
}

for (const zoomed of [false, true]) {
  test('408 删除选中占编规则并在原日核对整版 ' + (zoomed ? '原生200%' : '桌面'), async ({ page: standard }) => {
    test.setTimeout(120000);
    const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
    const page = zoom?.page ?? standard;
    try {
      await open(page);
      if (zoom) {
        await calibrateDesktopWindow(page);
        await zoom.setZoom(2);
      }
      await reference308(page, 'admin');
      const path = '/api/v1/assignment-policies';
      const category = '首行删除' + randomUUID().slice(0, 8);
      const first = randomUUID();
      const second = randomUUID();
      const read = async () => (await request(page, 'GET', path)).body;
      const add = async (id: string, from: string, purpose: string) => {
        const result = await request(page, 'POST', path, {
          expectedVersion: (await read()).version,
          row: { id, category, purpose, from, mode: 'JobOnly' },
        }, randomUUID());
        expect(result.status).toBe(200);
      };
      await add(first, '2027-04-01', '入职试办');
      await add(second, '2027-04-02', '调动试办');
      const before = await read();
      const original = before.rows.find((r: { id: string }) => r.id === first);
      await policyMenu(page);
      await field(page, '筛选规则').fill(category);
      const row = page.locator('.object-detail-section').filter({ has: page.getByRole('heading', {name: category + ' · 入职试办'}) });
      const remove = row.getByRole('button', { name:'删除记录', exact:true });
      await expect(remove).toBeVisible();
      await remove.press('Enter');
      await button(page, '取消编辑').press('Enter');
      await expect(remove).toBeFocused();
      expect((await read()).version).toBe(before.version);

      await remove.press('Enter');
      const response = page.waitForResponse(r => new URL(r.url()).pathname === path + '/delete');
      await button(page, '确认删除').press('Enter');
      const receipt = await (await response).json();
      expect(receipt.deleted).toMatchObject({ previousVersion:before.version, recordId:first, revision:original.revision });
      await expect(page.getByText('2027-04-01 适用资料')).toBeVisible();
      await expect(button(page, '查看整份来源')).toBeFocused();
      expect((await read()).rows).toEqual(before.rows.filter((r: { id: string }) => r.id !== first));
      await button(page, '查看删除后当日资料').press('Enter');
      await expect(page).toHaveURL(u => u.searchParams.get('ruleVersion') === receipt.version);
      await button(page, '查看被删原件').press('Enter');
      await expect(page).toHaveURL(u => u.searchParams.get('ruleRecord') === first);
      await expect(row).toContainText('仅按职务');
      await expect(remove).toHaveCount(0);
      await button(page, '返回当前资料').press('Enter');
      await expect(page.getByRole('combobox', { name:'资料版本' })).toBeFocused();
      await layout(page);
    } finally {
      await zoom?.close();
    }
  });
}
