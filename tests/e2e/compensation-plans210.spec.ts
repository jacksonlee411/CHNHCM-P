import { desktopViewports } from './desktop-viewports.mjs';
import { randomUUID } from 'node:crypto';
import type { APIRequestContext, Frame } from '@playwright/test';
import { expect, test, type Page } from './fixtures';
import { open } from './bu-support';
import { bootstrap, login, loginName } from './access-manager-support';
import { lazyCredentials } from './credentials.mjs';
import { withPolicy } from './grants';
import { enter308, namedMenu308, seed308 } from './staffing308-support';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

const base = '/api/v1/compensation/plans',
  route = '/settings/compensation/plans';
const menu = (page: Page) => namedMenu308(page, '薪酬计划', '薪酬配置', route);
const text = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true });
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const dialog = (page: Page) => page.getByRole('dialog', { name: '维护组成项' });
const code210 = (prefix: string) => prefix + randomUUID().slice(0, 8).toUpperCase();
async function select(page: Page, name: string, label: string) {
  await page.getByRole('combobox', { name, exact: true }).click();
  await page.getByRole('option', { name: label, exact: true }).click();
}
async function post(page: Page, path: string, data: unknown, expected = 200) {
  const { csrf } = await (await page.request.get('/api/v1/session')).json();
  const response = await page.request.post(path, {
    headers: { Origin: new URL(page.url()).origin, 'X-CSRF-Token': csrf, 'Idempotency-Key': randomUUID() },
    data,
  });
  const result = await response.json();
  expect(response.status(), JSON.stringify(result)).toBe(expected);
  return result;
}
async function start(page: Page, code: string, name: string, effectiveDate = '2027-01-01') {
  await menu(page);
  await page.getByRole('link', { name: '新建', exact: true }).click();
  await expect(text(page, '生效日期')).toHaveValue('1900-01-01');
  await text(page, '生效日期').fill(effectiveDate);
  await expect(page.getByLabel('办理原因')).toHaveCount(0);
  await text(page, '计划编码').fill(code);
  await text(page, '计划名称').fill(name);
  await select(page, '适用方式', '企业通用');
}
async function fixed(page: Page, amount: string) {
  await button(page, '添加组成项').click();
  await text(page, '项编码').fill('ALLOW');
  await text(page, '项名称').fill('岗位津贴');
  await select(page, '性质', '津贴补贴');
  await text(page, '固定金额').fill(amount);
  await dialog(page).getByRole('button', { name: '应用' }).click();
}
async function save(page: Page, label = '保存') {
  const result = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname.startsWith(base),
  );
  await button(page, label).click();
  const r = await result;
  expect(r.status(), await r.text()).toBe(200);
  await expect(page.locator('#compensation-plan-form')).toHaveCount(0);
  return r;
}
async function more(page: Page, action: string) {
  await button(page, '更多操作').click();
  await page.getByRole('menuitem', { name: action, exact: true }).click();
}
for (const [, height] of desktopViewports) {
  test('210 薪酬计划企业通用、十月津贴、取消与原件 ' + height, async ({ page }) => {
    await page.setViewportSize({ width: 1440, height });
    await open(page);
    const code = code210('PF'),
      name = '单项津贴 ' + code;
    await start(page, code, name);
    await fixed(page, '300');
    await save(page);
    const table = page.getByRole('table', { name: '薪酬组成', exact: true });
    await expect(table).toContainText('300.00 人民币元/月');
    await button(page, '新增记录').click();
    await text(page, '生效日期').fill('2027-10-01');
    await expect(page.getByLabel('办理原因')).toHaveCount(0);
    await button(page, '编辑 岗位津贴').click();
    await expect(text(page, '固定金额')).toHaveValue('300.00');
    await text(page, '固定金额').fill('999');
    await dialog(page).getByRole('button', { name: '取消' }).click();
    await button(page, '放弃修改').click();
    await button(page, '编辑 岗位津贴').click();
    await expect(text(page, '固定金额')).toHaveValue('300.00');
    await text(page, '固定金额').fill('350');
    await dialog(page).getByRole('button', { name: '应用' }).click();
    await save(page);
    await expect(table).toContainText('350.00 人民币元/月');
    await button(page, '2027-01-01').click();
    await expect(table).toContainText('300.00 人民币元/月');
    await button(page, '2027-10-01').click();
    await page.getByRole('tab', { name: '变更日志' }).click();
    await expect(page.getByRole('tabpanel', { name: '变更日志' })).toBeVisible();
    await page.getByRole('link', { name: '查看当次资料' }).first().click();
    const original = page.url();
    expect(new URL(original).searchParams.get('selectedRecordId')).toBeTruthy();
    await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
    await expect(table).toContainText('350.00 人民币元/月');
    await expect(button(page, '更多操作')).toHaveCount(0);
    await button(page, '返回变更日志').click();
    const source = new URL(original).searchParams.get('sourceVersion')!;
    const sourceLink = page.locator('tbody[data-source-version="' + source + '"]').getByRole('link', { name: '查看当次资料' });
    await expect(sourceLink).toBeFocused();
    await page.getByRole('tab', { name: '基本资料' }).click();
    await more(page, '删除记录');
    await button(page, '确认删除').click();
    await expect(table).toContainText('300.00 人民币元/月');
    await page.goto(original);
    await expect(table).toContainText('350.00 人民币元/月');
    await expect(button(page, '更多操作')).toHaveCount(0);
    await button(page, '返回变更日志').press('Enter');
    await expect(sourceLink).toBeFocused();
    await page.getByRole('link', { name: '返回列表' }).click();
    await text(page, '搜索计划编码或名称').fill(code);
    await text(page, '搜索计划编码或名称').press('Enter');
    await expect(page.getByRole('link', { name, exact: true })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  });
}
test('210 计划引用年标准、百分比年目标及保存时的薪标原件', async ({ page }) => {
  await open(page);
  const code = code210('PY');
  const grade = await post(
    page,
    '/api/v1/grades',
    { code, name: '年薪职级', effectiveDate: '2027-01-01', operationType: 'CREATE', operationReason: 'NEW_GRADE' },
    201,
  );
  await post(page, '/api/v1/compensation/grade-rates', {
    action: 'CREATE',
    gradeId: grade.objectId,
    currency: 'CNY',
    frequency: 'YEAR',
    unit: 'PER_YEAR',
    effectiveDate: '2027-01-01',
    changes: { form: 'FIXED', amount: '180000.04' },
  });
  await start(page, code, '年薪制度 ' + code);
  await button(page, '添加组成项').click();
  await text(page, '项编码').fill('BASIC');
  await text(page, '项名称').fill('基本工资');
  await select(page, '约定频率', '年');
  await select(page, '取值方式', '职级标准');
  await page.getByRole('combobox', { name: '职级及引用标准' }).fill(code);
  await page.getByRole('option', { name: new RegExp(code) }).click();
  await expect(page.getByRole('listbox')).toHaveCount(0);
  await dialog(page).getByRole('button', { name: '应用' }).click();
  await button(page, '添加组成项').click();
  await text(page, '项编码').fill('BONUS');
  await text(page, '项名称').fill('目标奖金');
  await select(page, '性质', '奖金');
  await select(page, '约定频率', '年');
  await select(page, '取值方式', '目标比例');
  await select(page, '基准项', 'BASIC 基本工资');
  await text(page, '目标比例（%）').fill('12.50');
  await dialog(page).getByRole('button', { name: '应用' }).click();
  await save(page);
  const table = page.getByRole('table', { name: '薪酬组成', exact: true });
  await expect(table).toContainText('参考额 22,500.01');
  await expect(table).toContainText('180,000.04');
  await expect(text(page, '适用日期')).toHaveCount(0);
  const bookmark = new URL(page.url());
  bookmark.searchParams.delete('selectedRecordId');
  bookmark.searchParams.set('referenceDate', '2027-06-30');
  await page.goto(bookmark.toString());
  await expect(page.getByText('制度业务日 2027-06-30（只读）')).toBeVisible();
  await expect(button(page, '更多操作')).toHaveCount(0);
  await expect(button(page, '新增记录')).toHaveCount(0);
  await table.getByRole('link', { name: new RegExp(code) }).click();
  await expect(
    page
      .locator('.object-detail-field')
      .filter({ has: page.getByText('定额', { exact: true }) })
      .last(),
  ).toContainText('180,000.04');
  const returnToPlan = page.getByRole('link', { name: '返回薪酬计划' });
  await expect(returnToPlan).toHaveAttribute('href', /referenceDate=2027-06-30/);
  await returnToPlan.click();
  await expect(page.getByText('制度业务日 2027-06-30（只读）')).toBeVisible();
  await table.getByRole('button', { name: '来源说明' }).click();
  await table.getByRole('link', { name: /查看保存时依据/ }).click();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await page.getByRole('link', { name: '返回薪酬计划' }).click();
  await expect(table.getByRole('link', { name: /查看保存时依据/ })).toBeFocused();
});
test('210 计划并发重读和丢失响应查回', async ({ page }) => {
  await open(page);
  const code = code210('PC');
  await start(page, code, code);
  await fixed(page, '0');
  await save(page);
  await more(page, '更正记录');
  await button(page, '编辑 岗位津贴').click();
  await text(page, '固定金额').fill('999');
  await page.evaluate(() => window.history.back());
  const guard = page.getByRole('dialog', { name: '尚有未保存修改' });
  await expect(guard).toBeVisible();
  await guard.getByRole('button', { name: '继续编辑' }).click();
  await expect(text(page, '固定金额')).toHaveValue('999');
  await dialog(page).getByRole('button', { name: '取消' }).click();
  await button(page, '放弃修改').click();
  await button(page, '取消编辑').click();
  await expect(button(page, '更多操作')).toBeFocused();
  await expect(page.getByRole('table', { name: '薪酬组成', exact: true })).toContainText('0.00');
  const path = base + '/' + new URL(page.url()).pathname.split('/').at(-1);
  await more(page, '更正记录');
  await text(page, '说明').fill('经办人填写的说明');
  const old = await (await page.request.get(path)).json();
  await post(page, path, {
    action: 'CORRECT',
    recordId: old.record.recordId,
    expectedRevision: old.record.revision,
    expectedVersion: old.sourceVersion,
    changes: { name: '另一位管理员更名' },
  });
  await button(page, '保存').click();
  await button(page, '重新读取').click();
  await expect(text(page, '说明')).toHaveValue('经办人填写的说明');
  await expect(text(page, '计划名称')).toHaveValue('另一位管理员更名');
  await save(page);
  await expect(page.getByText('经办人填写的说明', {exact:true})).toBeVisible();
  await more(page, '更正记录');
  await text(page, '说明').fill('查回原提交');
  await page.route(
    (url) => url.pathname === path,
    async (r) => {
      if (r.request().method() !== 'POST') return r.continue();
      expect((await r.fetch()).status()).toBe(200);
      await r.abort('failed');
    },
  );
  await button(page, '保存').click();
  await expect(page.getByText('查回原提交', { exact: true })).toBeVisible();
  expect((await (await page.request.get(path + '/history')).json()).items).toHaveLength(4);
});
test('210 计划原生 200% 通过键盘提交组成与保存', async () => {
  const zoom = await nativeZoomBrowser(true);
  try {
    const { page } = zoom;
    await open(page);
    await calibrateDesktopWindow(page);
    await zoom.setZoom(2);
    const code = code210('PZ');
    await start(page, code, code);
    await fixed(page, '200');
    await button(page, '保存').focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('table', { name: '薪酬组成', exact: true })).toContainText('200.00 人民币元/月');
    expect(await page.evaluate(() => devicePixelRatio)).toBe(2);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  } finally {
    await zoom.close();
  }
});
test.describe.configure({ timeout: 150000 });

// Create the prerequisite policies through the same authenticated API as the forms.
// Exercise the switches of date, shared and original references, and withdrawal from the menus.
async function createSharedPlans(page: Page) {
  await open(page);
  const grade = await seed308(page, 'grade', undefined, { date: '2027-01-01' });
  const rateAPI = '/api/v1/compensation/grade-rates';
  const makeRate = (frequency: string, changes: object) =>
    post(page, rateAPI, {
      action: 'CREATE',
      gradeId: grade.id,
      currency: 'CNY',
      frequency,
      unit: 'PER_' + frequency,
      effectiveDate: '2027-01-01',
      changes,
    });
  const shared = await makeRate('MONTH', { form: 'RANGE', minimum: '10000', guidance: '12500', maximum: '15000' });
  const annual = await makeRate('YEAR', { form: 'FIXED', amount: '180000' });
  async function policy(label: string, amount?: string) {
    const frequency = amount ? 'MONTH' : 'YEAR';
    const units = { currency: 'CNY', frequency, unit: 'PER_' + frequency, precision: 2 };
    const row = {
      ...units,
      id: randomUUID(),
      code: 'BASIC',
      name: '基本工资',
      nature: 'BASIC',
      method: 'GRADE_RATE',
      rates: [{ gradeId: grade.id, rateId: (amount ? shared : annual).objectId }],
    };
    const second = amount
      ? { ...units, id: randomUUID(), code: 'ALLOW', name: '岗位津贴', nature: 'ALLOWANCE', method: 'FIXED', amount }
      : {
          ...units,
          id: randomUUID(),
          code: 'BONUS',
          name: '目标奖金',
          nature: 'BONUS',
          method: 'PERCENT',
          baseId: row.id,
          percent: '12.50',
          rounding: 'HALF_UP',
        };
    const code = code210(label);
    const receipt = await post(page, base, {
      action: 'CREATE',
      code,
      effectiveDate: '2027-01-01',
      changes: { name: code, scope: { mode: 'ENTERPRISE' }, components: [row, second] },
    });
    return { code, receipt };
  }
  const pro = await policy('PRO', '300'),
    ops = await policy('OPS', '200'),
    mgt = await policy('MGT');
  return { grade, rateAPI, shared, annual, pro, ops, mgt };
}

const sharedPlanTest = test.extend<{ plans: Awaited<ReturnType<typeof createSharedPlans>> }>({
  plans: [async ({ page }, use) => { await use(await createSharedPlans(page)); }, { timeout: 120_000 }],
});

sharedPlanTest('210 两份月计划与年计划联验共享薪带、独立津贴及撤去后的原采用', async ({ page, plans }) => {
  const { grade, rateAPI, shared, annual, pro, ops, mgt } = plans;
  const table = page.getByRole('table', { name: '薪酬组成', exact: true });
  async function readPlan(code: string, date = '2027-01-01') {
    await menu(page);
    const query = text(page, '搜索计划编码或名称');
    await query.fill(code);
    await query.press('Enter');
    await page.getByRole('link', { name: code, exact: true }).click();
    await button(page, date).click();
    await expect(page.locator('nav [aria-current="date"]')).toHaveText(date);
    await expect(text(page, '适用日期')).toHaveCount(0);
    await expect(table.getByRole('row')).toHaveCount(3);
  }
  await readPlan(pro.code);
  await expect(table).toContainText('15,000.00');
  const link = table.getByRole('link', { name: new RegExp(grade.code) });
  await link.click();
  await expect(page).toHaveURL(url => url.pathname.endsWith('/' + shared.objectId));
  await expect(page.getByRole('heading', { level: 1, name: new RegExp(grade.code) })).toBeVisible();
  await button(page, '新增记录').click();
  await text(page, '生效日期').fill('2027-07-01');
  await expect(page.getByLabel('办理原因')).toHaveCount(0);
  for (const [label, value] of [
    ['下限', '11000'],
    ['指导值', '13500'],
    ['上限', '16000'],
  ])
    await text(page, label).fill(value);
  await button(page, '保存').click();
  await expect(page.getByText('16,000.00', { exact: true })).toBeVisible();
  for (const plan of [pro, ops]) {
    await readPlan(plan.code);
    await expect(table).toContainText('10,000.00 – 15,000.00，指导值 12,500.00');
    await expect(table).toContainText('2027-01-01 至 2027-06-30');
    await expect(table).toContainText('2027-07-01 起');
    await expect(table).toContainText('11,000.00 – 16,000.00，指导值 13,500.00');
    await expect(link).toHaveCount(2);
    const january = table.getByRole('link', { name: new RegExp(grade.code + '.*2027-01-01 至 2027-06-30') });
    const july = table.getByRole('link', { name: new RegExp(grade.code + '.*2027-07-01 起') });
    await expect(january).toHaveAttribute('href', new RegExp(shared.objectId));
    await expect(july).toHaveAttribute('href', new RegExp(shared.objectId));
    await january.focus();
    await page.keyboard.press('Tab');
    await expect(july).toBeFocused();
    await july.press('Enter');
    await expect(page.locator('nav [aria-current="date"]')).toHaveText('2027-07-01');
    await page.getByRole('link', { name: '返回薪酬计划' }).click();
    await expect(july).toBeFocused();
    await table.getByRole('button', { name: '来源说明' }).click();
    await table.getByRole('link', { name: /查看保存时依据/ }).click();
    await expect(page.getByText('15,000.00', { exact: true })).toBeVisible();
    await page.getByRole('link', { name: '返回薪酬计划' }).click();
    await expect(page.locator('nav [aria-current="date"]')).toHaveText('2027-01-01');
  }
  await readPlan(pro.code);
  await expect(table).toContainText('300.00 人民币元/月');
  await button(page, '新增记录').click();
  await text(page, '生效日期').fill('2027-10-01');
  await expect(page.getByLabel('办理原因')).toHaveCount(0);
  await button(page, '编辑 岗位津贴').click();
  await text(page, '固定金额').fill('350');
  await dialog(page).getByRole('button', { name: '应用' }).click();
  await save(page);
  await expect(table).toContainText('350.00 人民币元/月');
  await readPlan(ops.code);
  await expect(table).toContainText('200.00 人民币元/月');
  await link.last().click();
  await expect(page.getByText('16,000.00', { exact: true })).toBeVisible();
  await more(page, '删除记录');
  const ratePath = rateAPI + '/' + shared.objectId;
  const removed = page.waitForResponse(response =>
    response.request().method() === 'POST' && new URL(response.url()).pathname === ratePath);
  const applicable = page.waitForResponse(response => {
    const url = new URL(response.url());
    return response.request().method() === 'GET' && url.pathname === ratePath &&
      url.searchParams.get('recordId') === shared.recordId;
  });
  await button(page, '确认删除').click();
  const [saved, visible] = await Promise.all([removed, applicable]);
  expect(saved.status()).toBe(200);
  expect(visible.status()).toBe(200);
  const receipt = await saved.json();
  expect(receipt).toMatchObject({ deleted: true, applicable: { recordId: shared.recordId } });
  expect(await visible.json()).toMatchObject({
    id: shared.objectId,
    record: { recordId: shared.recordId, revision: receipt.applicable.revision, effectiveDate: '2027-01-01', maximum: '15000.00' },
  });
  await expect(page.getByText('15,000.00', { exact: true })).toBeVisible();
  await readPlan(pro.code, '2027-10-01');
  await expect(table).toContainText('15,000.00');
  await expect(table).toContainText('350.00 人民币元/月');
  await table.getByRole('button', { name: '来源说明' }).click();
  const originalBasis = table.getByRole('link', { name: /查看保存时依据/ });
  const sourceVersion = new URL((await originalBasis.getAttribute('href'))!, page.url()).searchParams.get('sourceVersion');
  expect(sourceVersion).toBeTruthy();
  const [originalRate] = await Promise.all([
    page.waitForResponse(response => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname === ratePath + '/history' &&
        url.searchParams.get('sourceVersion') === sourceVersion;
    }, { timeout: 30_000 }),
    originalBasis.click(),
  ]);
  expect(originalRate.status()).toBe(200);
  await expect(page.getByText('16,000.00', { exact: true })).toBeVisible();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await readPlan(mgt.code);
  await expect(table).toContainText('180,000.00');
  await expect(table).toContainText('参考额 22,500.00');
  await expect(link).toHaveAttribute('href', new RegExp(annual.objectId));
});

test('210 薪酬计划对照本构建的职级阶梯控制区、正文与键盘维护', async ({ page }) => {
  await open(page);
  const sample = await seed308(page, 'gradeladder');
  const code = code210('COMPARE');
  await start(page, code, code);
  await fixed(page, '300');
  await save(page);
  const own = page.url();
  for (const [, height] of desktopViewports) {
    await page.setViewportSize({ width: 1440, height });
    const tops: number[] = [];
    for (const ref of [true, false]) {
      if (ref) await enter308(page, sample);
      else await page.goto(own);
      const body = page.getByRole('region', { name: ref ? '职级阶梯资料' : '薪酬计划资料', exact: true });
      await expect(body.getByRole('heading', { name: ref ? sample.name : code, exact: true })).toBeVisible();
      const control = page.locator('.record-control');
      tops.push(Math.round((await body.boundingBox())!.y));
      expect(await control.boundingBox()).not.toBeNull();
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
      await body.focus();
      await page.keyboard.press('PageDown');
      await button(page, '更多操作').focus();
      await page.keyboard.press('Enter');
      await expect(page.getByRole('menuitem', { name: '更正记录', exact: true })).toBeVisible();
      await page.keyboard.press('Escape');
    }
    expect(Math.abs(tops[1] - tops[0])).toBeLessThanOrEqual(3);
    await test.info().attach('相同构建正文顶部-' + height, {
      body: JSON.stringify({ height, gradeLadder: tops[0], plan: tops[1] }),
      contentType: 'application/json',
    });
  }
});

test('210 计划撤去金额权后保留可维护的名称与原津贴', async ({ page }) => {
  await open(page);
  const code = code210('PRIGHTS');
  await start(page, code, code);
  await fixed(page, '300');
  await save(page);
  const id = new URL(page.url()).pathname.split('/').at(-1)!;
  const path = base + '/' + id;
  const before = await (await page.request.get(path)).json();
  await more(page, '更正记录');
  const name = code + ' 核对名称';
  await text(page, '计划名称').fill(name);
  await button(page, '编辑 岗位津贴').click();
  await text(page, '固定金额').fill('380');
  await dialog(page).getByRole('button', { name: '应用' }).click();
  await withPolicy(page, async (where, mutate) => {
    mutate(
      `UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'amount') WHERE ${where} AND action IN ('compplan.read','compplan.history.read'); UPDATE access.subject_grant SET write_fields=array_remove(write_fields,'amount') WHERE ${where} AND action='compplan.correct'`,
    );
    const denied = page.waitForResponse((r) => new URL(r.url()).pathname === path && r.request().method() === 'POST');
    await button(page, '保存').click();
    expect((await denied).status()).toBe(403);
    await expect(text(page, '计划名称')).toHaveValue(name);
    await button(page, '编辑 岗位津贴').click();
    await expect(text(page, '固定金额')).toHaveCount(0);
    await dialog(page).getByRole('button', { name: '取消' }).click();
    const limited = await (await page.request.get(path)).json();
    expect(limited.sourceVersion).toBe(before.sourceVersion);
    expect(limited.record.components[0].amount).toBeUndefined();
    await save(page);
    await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
  });
  const latest = await (await page.request.get(path)).json();
  expect(latest.record.name).toBe(name);
  expect(latest.record.components[0].amount).toBe('300.00');
});

test('210 计划列表按状态查询、失败重试与保留搜索草稿', async ({ page }) => {
  await open(page);
  const code = code210('LP'), name = '列表计划 ' + code;
  await start(page, code, name, `${new Date().getUTCFullYear() + 2}-01-01`);
  await fixed(page, '200');
  await save(page);
  await menu(page);
  const q = text(page, '搜索计划编码或名称');
  await q.fill(code);
  await more(page, '列筛选…');
  const panel = page.getByRole('dialog', { name: '列筛选' });
  await select(page, '值', '未生效');
  const dbURL = (url: URL) => url.pathname === base && url.searchParams.get('q') === code && url.searchParams.get('status') === 'FUTURE';
  const applied = page.waitForResponse(r => dbURL(new URL(r.url())));
  await panel.getByRole('button', { name: '应用' }).click();
  expect((await applied).status()).toBe(200);
  await expect(page.getByRole('link', { name })).toBeVisible();
  await expect(button(page, '状态：未生效')).toBeVisible();
  let failed = false;
  await page.route(dbURL, async route => {
    if (failed) return route.continue();
    failed = true;
    await route.fulfill({ status: 503, json: { code: 'test_transient', message: '查询暂时失败' } });
  });
  const failure = page.waitForResponse(r => dbURL(new URL(r.url())) && r.status() === 503);
  await button(page, '查询').click();
  await failure;
  await expect(page.getByRole('alert')).toBeVisible();
  await expect(page.getByText('没有符合条件的薪酬计划')).toHaveCount(0);
  await q.fill('下一次输入');
  await button(page, '重试').click();
  await expect(page.getByRole('link', { name })).toBeVisible();
  await expect(q).toHaveValue('下一次输入');
  expect(new URL(page.url()).searchParams.get('q')).toBe(code);
  await button(page, '状态：未生效').click();
  await panel.getByRole('button', { name: '取消' }).click();
  await expect(button(page, '状态：未生效')).toBeFocused();
  await expect(q).toHaveValue('下一次输入');
  const nameColumn = page.locator('[role="columnheader"][data-field="name"]');
  const originalWidth = await nameColumn.evaluate(el => el.getBoundingClientRect().width);
  await more(page, '列设置…');
  await page.getByRole('checkbox', { name: '显示/隐藏全部', exact: true }).uncheck();
  await page.keyboard.press('Escape');
  await button(page, '管理列').click();
  await page.getByRole('checkbox', { name: '计划名称', exact: true }).check();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('link', { name })).toBeVisible();
  await expect(q).toHaveValue('下一次输入');
  expect(new URL(page.url()).searchParams.get('q')).toBe(code);
  await more(page, '列设置…');
  await page.getByRole('checkbox', { name: '显示/隐藏全部', exact: true }).check();
  await page.keyboard.press('Escape');
  await expect.poll(() => nameColumn.evaluate(el => el.getBoundingClientRect().width)).toBeCloseTo(originalWidth, 0);
});

for (const zoomed of [false, true]) {
  test('408 制度期限、跨三月拒绝、范围及删除后空档 ' + (zoomed ? '原生200%' : '桌面'), async ({ page: standard }) => {
    test.setTimeout(180000);
    const browser = zoomed ? await nativeZoomBrowser(true) : undefined;
    const page = browser?.page ?? standard;
    try {
      if (!browser) await page.setViewportSize({width:1440,height:900});
      await open(page);
      if (browser) { await calibrateDesktopWindow(page); await browser.setZoom(2); }
      const code = code210('G408');
      await seed308(page, 'grade', undefined, {code});
      await namedMenu308(page, '职级薪酬标准', '薪酬配置', '/settings/compensation/grade-rates');
      await page.getByRole('link', {name:'新建',exact:true}).click();
      await text(page,'生效日期').fill('2027-01-01');
      await text(page,'制度适用末日').fill('2027-02-28');
      await page.getByRole('combobox',{name:'职级',exact:true}).fill(code);
      await page.getByRole('option',{name:new RegExp(code)}).click();
      await text(page,'定额').fill('10000');
      await button(page,'保存').press('Enter');
      await expect(page.getByText('2027-02-28',{exact:true})).toBeVisible();
      await button(page,'新增记录').click();
      await text(page,'生效日期').fill('2027-04-01');
      await text(page,'定额').fill('11000');
      const rateId = new URL(page.url()).pathname.split('/').at(-1);
      const ratePath = '/api/v1/compensation/grade-rates/' + rateId;
      const saved = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === ratePath);
      const added = page.waitForResponse(async r => {
        const url = new URL(r.url());
        if (r.request().method() !== 'GET' || url.pathname !== ratePath || !url.searchParams.has('recordId')) return false;
        return url.searchParams.get('recordId') === (await (await saved).json()).recordId;
      });
      await button(page,'保存').press('Enter');
      const [receipt, visible] = await Promise.all([saved, added]);
      expect(receipt.status()).toBe(200);
      expect(visible.status()).toBe(200);
      expect(await visible.json()).toMatchObject({
        id: rateId, record: { recordId: (await receipt.json()).recordId, effectiveDate: '2027-04-01', amount: '11000.00' },
      });
      await expect(page.getByText('11,000.00',{exact:true})).toBeVisible();
      const readDay = (day: string) => page.waitForResponse(r => {
        const url = new URL(r.url());
        return r.request().method() === 'GET' && url.pathname === ratePath + '/on-date' && url.searchParams.get('businessAt') === day;
      });
      await text(page, '适用日期').fill('2027-03-01');
      const [marchGap] = await Promise.all([readDay('2027-03-01'), button(page, '查看该日').press('Enter')]);
      expect(marchGap.status()).toBe(404);
      await expect(page.getByText('所查业务日没有适用版本', {exact: true})).toBeVisible();
      const [reopened] = await Promise.all([readDay('2027-03-01'), page.reload()]);
      expect(reopened.status()).toBe(404);
      await expect(text(page, '适用日期')).toHaveValue('2027-03-01');
      await text(page, '适用日期').fill('2027-04-01');
      const [applicable] = await Promise.all([readDay('2027-04-01'), button(page, '查看该日').press('Enter')]);
      expect(applicable.status()).toBe(200);
      expect(await applicable.json()).toMatchObject({id: rateId, record: {effectiveDate: '2027-04-01', amount: '11000.00'}});
      await expect(page.getByText('11,000.00', {exact: true})).toBeVisible();

      await start(page, code210('P408'), '四期空档验证');
      await text(page,'制度适用末日').fill('2027-06-30');
      await select(page,'适用方式','指定范围');
      await page.getByRole('combobox',{name:'适用职级',exact:true}).fill(code);
      await page.getByRole('option',{name:new RegExp(code)}).click();
      await page.keyboard.press('Escape');
      await button(page,'添加组成项').click();
      await text(page,'项编码').fill('BASIC');
      await text(page,'项名称').fill('基本工资');
      await select(page,'取值方式','职级标准');
      await page.getByRole('combobox',{name:'职级及引用标准'}).fill(code);
      await page.getByRole('option',{name:new RegExp(code)}).click();
      await dialog(page).getByRole('button',{name:'应用'}).click();
      const [reject] = await Promise.all([
        page.waitForResponse(r=>r.request().method()==='POST' && new URL(r.url()).pathname===base),
        button(page,'保存').press('Enter'),
      ]);
      expect(reject.status()).toBe(422);
      expect(await reject.json()).toMatchObject({field:'components.0.rates',message:expect.stringContaining('2027-03-01')});
      await expect(button(page,'编辑 基本工资')).toBeFocused();
      await text(page,'制度适用末日').fill('2027-02-28');
      await save(page);
      await button(page,'新增记录').click();
      await text(page,'生效日期').fill('2027-04-01');
      await text(page,'计划名称').fill('四月后继');
      const aprilPlan = await (await save(page)).json();
      await expect(page).toHaveURL(url => url.searchParams.get('selectedRecordId') === aprilPlan.recordId);
      await expect(text(page,'适用日期')).toHaveCount(0);
      const selectedApril = page.url();
      const gap = new URL(selectedApril);
      gap.search = '?referenceDate=2027-03-01';
      await page.goto(gap.toString());
      await expect(page.getByText('所查业务日没有适用版本', {exact:true})).toBeVisible();
      await expect(button(page, '更多操作')).toHaveCount(0);
      const [selected] = await Promise.all([
        page.waitForResponse(response => {
          const url = new URL(response.url());
          return response.request().method() === 'GET' && url.pathname === base + '/' + aprilPlan.objectId &&
            url.searchParams.get('recordId') === aprilPlan.recordId;
        }, { timeout: 30_000 }),
        page.goBack(),
      ]);
      expect(selected.status()).toBe(200);
      await expect(page.getByRole('heading', {name:'四月后继',exact:true})).toBeVisible();
      await more(page,'更正记录');
      await expect(text(page,'生效日期')).toHaveValue('2027-04-01');
      await text(page,'计划名称').fill('四月独立更名');
      await save(page);
      await more(page,'删除记录');
      await expect(page.getByText(/该日将没有适用计划/)).toBeVisible();
      const confirm = button(page,'确认删除');
      await confirm.scrollIntoViewIfNeeded(); await confirm.focus();
      const measured = await confirm.evaluate(el => {
        const r=el.getBoundingClientRect();
        const body=document.querySelector<HTMLElement>('.record-page-body') ?? document.scrollingElement!;
        return {viewport:[innerWidth,innerHeight],dpr:devicePixelRatio,button:[r.top,r.bottom],focused:el===document.activeElement,
          scroll:{element:body.tagName,class:body.className,height:body.clientHeight,content:body.scrollHeight}};
      });
      expect(measured.focused).toBe(true);
      expect(measured.button[0]).toBeGreaterThanOrEqual(0);
      expect(measured.button[1]).toBeLessThanOrEqual(measured.viewport[1]);
      console.log('408 计划删除',JSON.stringify(measured));
      await confirm.press('Enter');
      await expect(page.getByText('正在查看只读历史资料',{exact:true})).toBeVisible();
      await expect(page.getByText('四月独立更名',{exact:true}).first()).toBeVisible();
      await button(page,'返回变更日志').click();
      await expect(page.getByRole('tabpanel',{name:'变更日志'})).toBeVisible();
      await page.getByRole('link',{name:'返回列表',exact:true}).press('Enter');
      await expect(text(page,'搜索计划编码或名称')).toBeVisible();
    } finally { await browser?.close(); }
  });
}

for (const kind of ['rate','plan'] as const) {
  test('408 未来记录仅更正业务字段，离页回包后查第一笔原件 ' + kind, async ({page}) => {
    await open(page);
    const key = code210('H408');
    await seed308(page,'grade',undefined,{code:key});
    const isRate = kind === 'rate';
    const title = isRate ? '职级薪酬标准' : '薪酬计划';
    const routePath = isRate ? '/settings/compensation/grade-rates' : route;
    const apiPath = isRate ? '/api/v1/compensation/grade-rates' : base;
    if (isRate) {
      await namedMenu308(page, title, '薪酬配置', routePath);
      await page.getByRole('link',{name:'新建',exact:true}).click();
      await page.getByRole('combobox',{name:'职级',exact:true}).fill(key);
      await page.getByRole('option',{name:new RegExp(key)}).click();
      await text(page,'生效日期').fill('2027-01-01'); await text(page,'定额').fill('10000');
      await button(page,'保存').press('Enter');
    } else {
      await start(page,key,'年初计划'); await fixed(page,'300'); await save(page);
    }
    const field = text(page,isRate ? '定额' : '计划名称');
    await button(page,'新增记录').click();
    await text(page,'生效日期').fill('2027-10-01'); await field.fill(isRate ? '11000' : '十月计划');
    await button(page,'保存').press('Enter');
    await more(page,'更正记录'); await expect(text(page,'生效日期')).toHaveValue('2027-10-01');
    await field.fill(isRate ? '11100' : '第一笔十月更正');
    const path = apiPath + '/' + new URL(page.url()).pathname.split('/').at(-1);
    let release!:()=>void;
    const delay = new Promise<void>(resolve=>{release=resolve;});
    let accept!:(r:{submissionId:string;sourceVersion:string;revision:string;recordId:string})=>void;
    const receipt = new Promise<Parameters<typeof accept>[0]>(resolve=>{accept=resolve;});
    await page.route('**'+path,async intercepted=>{
      if (intercepted.request().method()!=='POST') return intercepted.continue();
      expect(intercepted.request().postDataJSON()).not.toHaveProperty('effectiveDate');
      const result=await intercepted.fetch(); expect(result.status()).toBe(200);
      accept(await result.json()); await delay; await intercepted.fulfill({response:result});
    },{times:1});
    try {
      await button(page,'保存').click();
      const r=await receipt;
      const late=page.waitForResponse(resp=>resp.request().method()==='POST' && new URL(resp.url()).pathname===path);
      await page.getByRole('link',{name:'返回列表',exact:true}).click();
      await page.getByRole('button',{name:/^(离开此页|放弃修改)$/}).click();
      await expect(text(page,isRate ? '搜索职级编码或名称' : '搜索计划编码或名称')).toBeVisible();
      release(); await (await late).finished();
      expect(new URL(page.url()).pathname).toBe(routePath);
      await post(page,path,{action:'CORRECT',recordId:r.recordId,expectedRevision:r.revision,expectedVersion:r.sourceVersion,
        changes:isRate ? {amount:'11200'} : {name:'第二笔十月更正'}});
      await button(page,'查看保存结果').click();
      await page.getByRole('link',{name:'打开当次保存结果'}).click();
      await expect(page.getByText('正在查看只读历史资料',{exact:true})).toBeVisible();
      expect(new URL(page.url()).searchParams.get('sourceVersion')).toBe(r.sourceVersion);
      await expect(page.getByText(isRate ? '11,100.00' : '第一笔十月更正',{exact:true}).first()).toBeVisible();
      expect(await page.getByRole('button',{name:'更多操作'}).count()).toBe(0);
    } finally {release();}
  });
}

test('408 整版组成改名改序、基准依赖与指定范围取消', async ({ page }) => {
  await open(page);
  const {create: createEntity} = await import('./legal-entity206-support');
  const entity = await createEntity(page);
  const family = await seed308(page, 'jobfamily');
  const excluded = await seed308(page, 'jobfamily');
  const grade = await seed308(page, 'grade');
  await start(page, code210('S408'), '合成范围与组成');
  await select(page, '适用方式', '指定范围');
  async function chooseMember(label: string, code: string) {
    await page.getByRole('combobox', {name: label, exact: true}).fill(code);
    await page.getByRole('option', {name: new RegExp(code)}).click();
    await page.keyboard.press('Escape');
  }
  await chooseMember('适用法律实体', entity);
  await chooseMember('适用职务系列', family.code);
  await chooseMember('适用职级', grade.code);
  await chooseMember('排除职务系列', excluded.code);
  await fixed(page, '300');
  async function addTarget(code: string, name: string, baseName: string) {
    await button(page, '添加组成项').click();
    await text(page, '项编码').fill(code);
    await text(page, '项名称').fill(name);
    await select(page, '性质', '奖金');
    await select(page, '取值方式', '目标比例');
    await select(page, '基准项', baseName);
    await text(page, '目标比例（%）').fill('12.50');
    await dialog(page).getByRole('button', {name: '应用'}).click();
  }
  await addTarget('ONE', '一次奖金', 'ALLOW 岗位津贴');
  await addTarget('TWO', '二次奖金', 'ONE 一次奖金');
  await save(page);
  const path = base + '/' + new URL(page.url()).pathname.split('/').at(-1);
  const read = async () => (await page.request.get(path)).json();
  const saved = await read();
  expect(saved.record.scope.members).toHaveLength(4);
  const history = await (await page.request.get(path + '/history?sourceVersion=' + saved.sourceVersion)).json();
  const sources = history.items[0].after.scope.members;
  expect(sources).toHaveLength(4);
  expect(sources.every((m: {revision?: string; sourceVersion?: string}) => m.revision && m.sourceVersion)).toBe(true);
  const components = saved.record.components;
  await more(page, '更正记录');
  await button(page, '编辑 一次奖金').click();
  await text(page, '项名称').fill('改名奖金');
  await select(page, '基准项', 'TWO 二次奖金');
  await dialog(page).getByRole('button', {name: '应用'}).click();
  async function reject(message: RegExp) {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === path),
      button(page, '保存').press('Enter'),
    ]);
    expect(response.status()).toBe(422);
    const issue = await response.json();
    expect(issue.message).toMatch(message);
    const row = /^components\.(\d+)\.baseId$/.exec(issue.field);
    expect(row).toBeTruthy();
    await expect(page.locator('#plan-components-' + row![1])).toBeFocused();
    expect((await read()).sourceVersion).toBe(saved.sourceVersion);
  }
  await reject(/循环/);
  await button(page, '编辑 改名奖金').click();
  await select(page, '基准项', 'ALLOW 岗位津贴');
  await dialog(page).getByRole('button', {name: '应用'}).click();
  await button(page, '上移 二次奖金').click();
  await button(page, '移除 岗位津贴').click();
  await reject(/仍存在的基准项/);
  await select(page, '适用方式', '企业通用');
  await button(page, '取消编辑').click();
  await page.getByRole('button', {name: /^(放弃修改|离开此页)$/}).click();
  expect((await read()).record).toEqual(saved.record);
  await more(page, '更正记录');
  await button(page, '编辑 一次奖金').click();
  await text(page, '项名称').fill('改名奖金');
  await dialog(page).getByRole('button', {name: '应用'}).click();
  await button(page, '上移 二次奖金').click();
  await button(page, '添加组成项').click();
  await text(page, '项编码').fill('EXTRA');
  await text(page, '项名称').fill('误加项');
  await text(page, '固定金额').fill('0');
  await dialog(page).getByRole('button', {name: '应用'}).click();
  await button(page, '移除 误加项').click();
  await save(page);
  const after = (await read()).record;
  expect(after.components.map((r: {id: string}) => r.id)).toEqual([components[0].id, components[2].id, components[1].id]);
  expect(after.components[1].baseId).toBe(components[1].id);
  expect(after.components[2].name).toBe('改名奖金');
  expect(after.scope.version).toBe(saved.record.scope.version);
  await more(page, '更正记录');
  await button(page, '移除 二次奖金').click();
  const exclusion = page.getByRole('combobox', {name:'排除职务系列', exact:true});
  await exclusion.focus();
  await exclusion.press('Backspace');
  await save(page);
  const remaining = (await read()).record;
  expect(remaining.components).toEqual([after.components[0], after.components[2]]);
  expect(remaining.scope.members).toEqual(after.scope.members.filter((m: {id:string}) => m.id !== excluded.id));
  expect(remaining.scope.version).not.toBe(after.scope.version);
  const archived = await (await page.request.get(path + '/history?sourceVersion=' + saved.sourceVersion)).json();
  expect(archived.items[0].after.scope.members).toEqual(sources);

});

test('225 具名资格组、交叉排除、缺资料及整版原件', async ({ page }) => {
  test.setTimeout(180000);
  await open(page);
  const { create } = await import('./legal-entity206-support');
  const entityA = await create(page);
  const entityB = await create(page);
  const research = await seed308(page, 'jobfamily');
  const sales = await seed308(page, 'jobfamily');
  await start(page, code210('G225'), '法人和职务系列组合');
  await select(page, '适用方式', '指定范围');
  async function member(id: string, code: string) {
    const control = page.locator('#' + id);
    await control.fill(code);
    await page.getByRole('option', { name: new RegExp(code) }).click();
    await page.keyboard.press('Escape');
  }
  await page.getByLabel('允许组名称').fill('甲研发');
  await member('plan-scope-legalEntity', entityA);
  await member('plan-scope-jobFamily', research.code);
  await button(page, '添加允许组').click();
  await page.getByLabel('允许组名称').nth(1).fill('乙销售');
  await member('plan-scope-legalEntity-group-1', entityB);
  await member('plan-scope-jobFamily-group-1', sales.code);
  await fixed(page, '300');
  await save(page);
  await button(page, '核对资格').click();
  const preview = page.locator('section[aria-label="核对资格"]');
  await expect(preview.getByRole('status')).toContainText('资料待补');
  await member('check-plan-legalEntity', entityA);
  await member('check-plan-jobFamily', research.code);
  await expect(preview.getByRole('status')).toContainText('命中 甲研发');
  await member('check-plan-jobFamily', sales.code);
  await expect(preview.getByRole('status')).toContainText('不符合资格');
  await member('check-plan-legalEntity', entityB);
  await expect(preview.getByRole('status')).toContainText('命中 乙销售');
  await more(page, '更正记录');
  await member('plan-scope-jobFamily-exclude', sales.code);
  await button(page, '取消编辑').click();
  await page.getByRole('button', { name: /^(放弃修改|离开此页)$/ }).click();
  const path = base + '/' + new URL(page.url()).pathname.split('/').at(-1);
  const before = await (await page.request.get(path)).json();
  expect(before.record.scope.members.filter((v: {exclude: boolean}) => v.exclude)).toHaveLength(0);
  const originalHistory = await (await page.request.get(path + '/history?sourceVersion=' + before.sourceVersion)).json();
  const originalMembers = originalHistory.items[0].after.scope.members;
  expect(originalMembers.map((v: {group: string}) => v.group).sort()).toEqual(['乙销售','乙销售','甲研发','甲研发']);
  await more(page, '更正记录');
  await member('plan-scope-jobFamily-exclude', sales.code);
  await save(page);
  const current = await (await page.request.get(path)).json();
  expect(current.record.scope.members.filter((v: {exclude: boolean}) => v.exclude)).toHaveLength(1);
  const history = await (await page.request.get(path + '/history?sourceVersion=' + before.sourceVersion)).json();
  expect(history.items[0].after.scope.members).toEqual(originalMembers);
});

async function componentExitJourney(page: Page) {
  const name = code210('退出515');
  await start(page, code210('Q'), name);
  await fixed(page, '300');
  await save(page);
  const original = await page.request.get(base + '/' + new URL(page.url()).pathname.split('/').at(-1));
  const before = await original.json();
  const writes: string[] = [];
  page.on('request', (r) => {
    if (r.method() === 'POST' && new URL(r.url()).pathname.startsWith(base)) writes.push(r.url());
  });
  const edit = button(page, '编辑 岗位津贴'),
    amount = text(page, '固定金额');
  const guard = page.getByRole('dialog', { name: '尚有未保存修改' });
  await more(page, '更正记录');
  await text(page, '说明').fill('父表另改');
  await edit.click();
  await amount.fill('451');
  await amount.press('Escape');
  await expect(guard).toBeVisible();
  await guard.getByRole('button', { name: '继续编辑' }).press('Enter');
  await expect(amount).toBeFocused();
  await expect(amount).toHaveValue('451');
  await dialog(page).getByRole('button', { name: '取消' }).click();
  await guard.getByRole('button', { name: '放弃修改' }).press('Enter');
  await expect(edit).toBeFocused();
  await expect(text(page, '说明')).toHaveValue('父表另改');
  await edit.click();
  await expect(amount).toHaveValue('300.00');
  await amount.fill('452.00');
  await select(page, '取值方式', '目标比例');
  await button(page, '保留当前方式').click();
  await expect(amount).toHaveValue('452.00');
  await dialog(page).getByRole('button', { name: '应用' }).click();
  await edit.click();
  await expect(amount).toHaveValue('452.00');
  await amount.fill('700');
  await amount.fill('452.00');
  await amount.press('Escape');
  await expect(edit).toBeFocused();
  const add = button(page, '添加组成项');
  await add.click();
  await text(page, '项名称').fill('新行草稿');
  await page.keyboard.press('Escape');
  await expect(guard).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(text(page, '项名称')).toHaveValue('新行草稿');
  await page.keyboard.press('Escape');
  await guard.getByRole('button', { name: '放弃修改' }).click();
  await expect(add).toBeFocused();
  await button(page, '取消编辑').click();
  await guard.getByRole('button', { name: '放弃修改' }).click();
  await expect(page.getByRole('table', { name: '薪酬组成', exact: true })).toContainText('300.00');
  expect(writes).toHaveLength(0);
  await more(page, '更正记录');
  await edit.click();
  await amount.fill('452.00');
  await dialog(page).getByRole('button', { name: '应用' }).click();
  await save(page);
  const path = base + '/' + before.id;
  const current = await (await page.request.get(path)).json();
  expect(current.record.components[0].amount).toBe('452.00');
  expect(current.record.revision).not.toBe(before.record.revision);
  const old = await (await page.request.get(path + '/history?sourceVersion=' + before.sourceVersion)).json();
  expect(old.items[0].after.components[0].amount).toBe('300.00');
}

test('515 组成项本行与整份的退出、归焦和原修订', async ({ page }) => {
  await open(page);
  await componentExitJourney(page);
});
test('515 组成项原生 200% 连续退出', async () => {
  const zoom = await nativeZoomBrowser(true);
  try {
    await open(zoom.page);
    await calibrateDesktopWindow(zoom.page);
    await zoom.setZoom(2);
    await componentExitJourney(zoom.page);
    await zoom.setZoom(1);
  } finally {
    await zoom.close();
  }
});

type PaginationSamples = { prefix: string; rows: { code: string; name: string; id: string }[] };

async function createPaginationPlans(page: Page): Promise<PaginationSamples> {
  const prefix = code210('L');
  const rows: PaginationSamples['rows'] = [];
  for (let i = 1; i <= 22; i++) {
    const code = prefix + String(i).padStart(2, '0');
    const name = '分页' + code;
    const receipt = await post(page, base, {
      action: 'CREATE',
      code,
      effectiveDate: '1900-01-01',
      changes: {
        name,
        scope: { mode: 'ENTERPRISE' },
        components: [
          {
            id: randomUUID(),
            code: 'BASE',
            name: '基本工资',
            nature: 'BASIC',
            currency: 'CNY',
            frequency: 'MONTH',
            unit: 'PER_MONTH',
            precision: 2,
            method: 'FIXED',
            amount: '300',
          },
        ],
      },
    });
    rows.push({ code, name, id: receipt.objectId });
  }
  return { prefix, rows };
}

const paginationTest = test.extend<{
  paginationPlans: PaginationSamples;
  paginationPlansAndGrades: PaginationSamples;
}>({
  paginationPlans: [async ({ page }, use) => {
    await open(page);
    await use(await createPaginationPlans(page));
  }, { timeout: 180_000 }],
  paginationPlansAndGrades: [async ({ page, paginationPlans }, use) => {
    for (const { code, name } of paginationPlans.rows) {
      await seed308(page, 'grade', undefined, { code, name });
    }
    await use(paginationPlans);
  }, { timeout: 180_000 }],
});

async function paginationJourney(page: Page, samples: PaginationSamples, operator?: APIRequestContext) {
  const { prefix, rows } = samples;
  const names = rows.map(row => row.name);
  const ids = rows.map(row => row.id);
  async function verifyPages(queryLabel: string, refPage: boolean) {
    const search = text(page, queryLabel);
    await search.fill('分页' + prefix);
    await search.press('Enter');
    const pager = page.locator('.list-pager');
    await expect(pager).toContainText('1–20 / 22');
    const pages: string[] = [];
    const track = (req: import('@playwright/test').Request) => {
      const url = new URL(req.url());
      if (url.pathname === base && req.method() === 'GET') pages.push(url.searchParams.get('page') ?? '1');
    };
    page.on('request', track);
    const row = page.getByRole('link', { name: names[20], exact: true });
    try {
      for (const keyboard of [false, true]) {
        const next = button(page, '下一页');
        if (keyboard) await next.press('Enter');
        else await next.click();
        await expect(pager).toContainText('21–22 / 22');
        await expect(row).toBeVisible();
        await expect(page.getByRole('link', { name: names[21], exact: true })).toBeVisible();
        await row.press('Enter');
        await expect(page).toHaveURL((url) => !url.pathname.endsWith(refPage ? '/grades' : '/plans'));
        if (keyboard) await page.goBack();
        else await page.getByRole('link', { name: '返回列表', exact: true }).click();
        await expect(row).toBeFocused();
        await expect(pager).toContainText('21–22 / 22');
        await expect(search).toHaveValue('分页' + prefix);
        expect(new URL(page.url()).searchParams.get('page')).toBe('2');
        if (!keyboard) {
          expect(pages).not.toContain('1');
          await button(page, '上一页').click();
          await expect(pager).toContainText('1–20 / 22');
          pages.length = 0;
        }
      }
    } finally {
      page.off('request', track);
    }
    const size = page.getByRole('combobox', { name: '每页条数' });
    await size.click();
    await page.getByRole('option', { name: '50', exact: true }).click();
    await expect(pager).toContainText('1–22 / 22');
    await size.click();
    await page.getByRole('option', { name: '20', exact: true }).click();
    await expect(pager).toContainText('1–20 / 22');
    return pager;
  }
  if (operator) {
    await namedMenu308(page, '职级', '职务配置', '/settings/staffing/grades');
    await verifyPages('搜索编码或名称', true);
  }
  await menu(page);
  const pager = await verifyPages('搜索计划编码或名称', false);
  await button(page, '下一页').click();
  await page.getByRole('link', { name: names[20], exact: true }).press('Enter');
  await expect(page.getByRole('navigation', { name: '对象导航' })).toContainText('21 / 22');
  await button(page, '上一个对象').press('Enter');
  await expect(page.getByRole('navigation', { name: '对象导航' })).toContainText('20 / 22');
  await page.getByRole('link', { name: '返回列表' }).press('Enter');
  await expect(page.getByRole('link', { name: names[19], exact: true })).toBeFocused();
  await expect(pager).toContainText('1–20 / 22');
  if (operator) {
    const secondPage = (u: URL) => u.pathname === base && u.searchParams.get('page') === '2';
    await page.route(
      secondPage,
      (route) => route.fulfill({ status: 503, json: { code: 'TEMPORARY', message: '第二页读取失败' } }),
      { times: 1 },
    );
    await button(page, '下一页').click();
    await expect(page.getByRole('alert')).toHaveText(/第二页读取失败/);
    await expect(page).toHaveURL((u) => u.searchParams.get('page') === '2');
    let received!: () => void, release!: () => void;
    const arrived = new Promise<void>((resolve) => {
      received = resolve;
    });
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(
      secondPage,
      async (route) => {
        const response = await route.fetch();
        received();
        await held;
        await route.fulfill({ response });
      },
      { times: 1 },
    );
    try {
      await button(page, '重试').click();
      await arrived;
      await expect(pager).toContainText('正在查询');
      await expect(page.locator('a[data-object-link]')).toHaveCount(0);
      expect(new URL(page.url()).searchParams.get('page')).toBe('2');
    } finally {
      release();
    }
    await expect(pager).toContainText('21–22 / 22');
    // A separate login changes the data without bringing a second browser window to the foreground.
    const origin = new URL(page.url()).origin;
    const credentials = lazyCredentials();
    const login = await operator.post('/api/v1/session/login', {
      headers: { Origin: origin },
      data: { login: credentials.login, password: credentials.password },
    });
    expect(login.status()).toBe(200);
    const { csrf } = await login.json();
    for (const id of ids.slice(-2)) {
      const path = base + '/' + id;
      const detail = await operator.get(path);
      expect(detail.status()).toBe(200);
      const record = await detail.json();
      const change = await operator.post(path, {
        headers: { Origin: origin, 'X-CSRF-Token': csrf, 'Idempotency-Key': randomUUID() },
        data: {
          action: 'CORRECT',
          recordId: record.record.recordId,
          expectedRevision: record.record.revision,
          expectedVersion: record.sourceVersion,
          changes: { name: '已调出' + id },
        },
      });
      expect(change.status()).toBe(200);
    }
    const listResponse = (number: string) => page.waitForResponse((response) => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname === base
        && url.searchParams.get('q') === '分页' + prefix && url.searchParams.get('page') === number;
    });
    const pages: string[] = [];
    const navigated = (frame: Frame) => {
      if (frame !== page.mainFrame()) return;
      const url = new URL(frame.url());
      if (url.pathname === route) pages.push(url.searchParams.get('page') || '1');
    };
    page.on('framenavigated', navigated);
    try {
      const [pastEnd, firstPage] = await Promise.all([listResponse('2'), listResponse('1'), page.reload()]);
      expect(pastEnd.status()).toBe(200);
      expect(await pastEnd.json()).toMatchObject({ total: 20, items: [] });
      expect(firstPage.status()).toBe(200);
      const result = await firstPage.json();
      expect(result.total).toBe(20);
      expect(result.items.map((item: { id: string }) => item.id)).toEqual(ids.slice(0, 20));
      await expect(page.getByRole('link', { name: names[0], exact: true })).toBeVisible();
      await expect(pager).toContainText('1–20 / 20');
      await expect(page).toHaveURL((u) => u.searchParams.get('page') === '1');
      expect(pages).toEqual(['2', '1']);
    } finally {
      page.off('framenavigated', navigated);
    }
    await withPolicy(page, async (where, mutate) => {
      mutate(`DELETE FROM access.subject_grant WHERE ${where} AND action='compplan.read'`);
      await page.evaluate(() => window.dispatchEvent(new Event('focus')));
      await expect(page.getByRole('alert')).toBeVisible();
      await expect(page.locator('a[data-object-link]')).toHaveCount(0);
      await expect(pager).not.toContainText('/ 20');
    });
    await page.reload();
    const box = text(page, '搜索计划编码或名称');
    await box.fill('无匹配' + prefix);
    await box.press('Enter');
    await expect(page.getByText('没有符合条件的薪酬计划', { exact: true })).toBeVisible();
    await expect(pager).toContainText('0–0 / 0');
  }
}
paginationTest('515 薪酬计划与职级第二页往返、页长和真实缩页', async ({ page, request, paginationPlansAndGrades }) => {
  await paginationJourney(page, paginationPlansAndGrades, request);
});
paginationTest('515 薪酬计划原生 200% 第二页键盘返回', async ({ paginationPlans }) => {
  const zoom = await nativeZoomBrowser(true);
  try {
    await open(zoom.page);
    await calibrateDesktopWindow(zoom.page);
    await zoom.setZoom(2);
    await paginationJourney(zoom.page, paginationPlans);
    await zoom.setZoom(1);
  } finally {
    await zoom.close();
  }
});

for (const zoomed of [false, true]) {
  test('516 职级与计划的未来首条、详情位置和相邻返回 ' + (zoomed ? '原生200%' : '桌面'), async ({ page: desktop }) => {
    test.setTimeout(150000);
    const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
    const page = zoom?.page ?? desktop;
    try {
      await open(page);
      if (zoom) { await calibrateDesktopWindow(page); await zoom.setZoom(2); }
      const prefix = code210('N516');
      for (const n of [1, 2]) {
        const code = prefix + n;
        await seed308(page, 'grade', undefined, { code, name: code, date: '2099-01-01' });
        await post(page, base, { action: 'CREATE', code, effectiveDate: '2099-01-01', changes: {
          name: code, scope: { mode: 'ENTERPRISE' }, components: [{
            id: randomUUID(), code: 'FIX', name: '合成津贴', nature: 'ALLOWANCE', method: 'FIXED',
            currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH', precision: 2, amount: '300',
          }],
        } });
      }
      for (const grade of [true, false]) {
        if (grade) await namedMenu308(page, '职级', '职务配置', '/settings/staffing/grades');
        else await menu(page);
        const search = text(page, grade ? '搜索编码或名称' : '搜索计划编码或名称');
        await search.fill(prefix);
        await search.press('Enter');
        if (!grade) {
          await button(page, '更多操作').click();
          await page.getByRole('menuitem', { name: '列筛选…' }).click();
          await select(page, '值', '未生效');
          await button(page, '应用').click();
        }
        const row = (n: number) => page.getByRole('link', { name: prefix + n, exact: true });
        await expect(row(1).locator('xpath=ancestor::*[@role="row"][1]')).toContainText('未生效');
        const href = await row(1).getAttribute('href');
        expect(href).toBeTruthy();
        const objectId = new URL(href!, page.url()).pathname.split('/').at(-1);
        const detailPath = (grade ? '/api/v1/grades' : base) + '/' + objectId;
        const [first] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === detailPath),
          row(1).press('Enter'),
        ]);
        expect(first.status()).toBe(200);
        expect(await first.json()).toMatchObject({ selectedRecordIsFuture: true });
        await expect(page.getByText('所选记录尚未生效。', { exact: true })).toBeVisible();
        const nav = page.getByRole('navigation', { name: '对象导航' });
        await expect(nav).toContainText('1 / 2');
        await expect(button(page, '上一个对象')).toBeDisabled();
        await button(page, '下一个对象').press('Enter');
        await expect(nav).toContainText('2 / 2');
        await expect(button(page, '下一个对象')).toBeDisabled();
        if (!grade) await expect(button(page, '上一个对象')).toBeFocused();
        await page.getByRole('link', { name: '返回列表' }).press('Enter');
        await expect(row(2)).toBeFocused();
        await expect(search).toHaveValue(prefix);
      }
    } finally { await zoom?.close(); }
  });
}

for (const scale of [1, 2]) {
  test(`319 五月计划按生效日选择直接范围和子范围 ${scale * 100}%`, async ({ page: manager }) => {
    test.setTimeout(150_000);
    const browser = await nativeZoomBrowser(true, 1440);
    const page = browser.page;
    try {
      await open(page);
      await calibrateDesktopWindow(page, 1440);
      await browser.setZoom(scale);
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual([1440 / scale, 900 / scale, scale]);
      bootstrap();
      await login(manager, loginName);
      const session = await (await page.request.get('/api/v1/session')).json();
      const roles = await (await manager.request.get('/api/v1/access/roles')).json();
      const enterprise = roles.targets.find((v: {kind: string}) => v.kind === 'enterprise');
      const tag = randomUUID().slice(0, 8).toUpperCase();
      async function command(operation: string, input: object) {
        return post(manager, '/api/v1/access/commands', { instanceId: session.instanceId, requestId: randomUUID(), operation, ...input });
      }
      for (const [action, write] of [['read', false], ['maintain', true]] as const) {
        const name = '目录 ' + action + tag;
        const role = (await command('role.add', {
          version: {kind: 'role', effectiveOn: '1900-01-01', name, actions: ['hrservicecatalog.' + action]},
          newScope: {kind: 'scope', name, targetKind: 'enterprise', targetId: enterprise.id},
          newFields: {kind: 'fields', name, readFields: ['serviceCatalog'], writeFields: write ? ['serviceCatalog'] : []},
        })).target;
        await command('grant.issue', {subject: session.subjectId, role, configId: role, source: 'duty'});
      }
      const day = '2028-05-01';
      const eastCode = 'E-' + tag, childCode = 'S-' + tag;
      const catalog = '/api/v1/hr-management-catalog/';
      const parent = await post(page, catalog + 'areas', {requestId: randomUUID(), action: 'create', code: eastCode, name: '华东' + tag, effectiveDate: day});
      await post(page, catalog + 'subareas', {requestId: randomUUID(), action: 'create', code: childCode, name: '上海' + tag, parentId: parent.id, effectiveDate: day});

      await start(page, code210('MAY'), '五月服务计划');
      await select(page, '适用方式', '指定范围');
      const allow = page.getByRole('combobox', {name: '适用HR管理范围', exact: true});
      await allow.fill(eastCode);
      await expect(page.getByText('没有符合条件的对象', {exact: true})).toBeVisible();
      await page.keyboard.press('Escape');
      await text(page, '生效日期').fill(day);
      async function choose(label: string, code: string) {
        const field = page.getByRole('combobox', {name: label, exact: true});
        await field.fill(code);
        await expect(page.getByRole('option', {name: new RegExp(code)})).toBeVisible();
        await field.press('ArrowDown');
        await field.press('Enter');
        await field.press('Escape');
      }
      await choose('适用HR管理范围', eastCode);
      await choose('适用HR管理子范围', childCode);
      await choose('排除HR管理子范围', childCode);
      await fixed(page, '300');
      const receipt = await (await save(page)).json();
      const details = await (await page.request.get(base+'/'+receipt.objectId+'/history?sourceVersion='+receipt.sourceVersion)).json();
      expect(JSON.stringify(details)).toContain(parent.revision);
      await button(page,'核对资格').click();
      await page.getByLabel('资格核对日期').fill(day);
      await choose('HR管理子范围',childCode);
      await expect(page.locator('section[aria-label="核对资格"]').getByRole('status')).toContainText('不符合资格');
      await expect(page.locator('section[aria-label="核对资格"]').getByRole('status')).toContainText('上海'+tag);
    } finally {
      await browser.close();
    }
  });
}
