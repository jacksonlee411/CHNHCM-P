import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { signIn } from './hire-fixture';
import { button, day, focusTab, interruptReturn, month, nativeTab, ruleClerk } from './payroll043-support';
import { select } from './payroll043-cases';
import type { Locator, Route } from '@playwright/test';
import { declarePayer, payrollMenu } from './payroll225-support';
import { entry, postAwardFixture } from './compensation214-support';
import { visiblePageFocus } from './payroll-paging043';

// Isolated browser regression only. The initial empty installation has its
// own acceptance run with customer permissions and the country importer.
async function setup(admin: Page) {
  await signIn(admin);
  const tag = randomUUID().slice(0, 7);
  const countries = await request(admin, 'GET', '/api/v1/country-regions?q=CN');
  const cn = countries.body.items.find((v: { code: string }) => v.code === 'CN');
  const saved = await request(admin, 'POST', '/api/v1/legal-entities', {
    code: 'A44' + tag, name: '春禾' + tag, effectiveDate: '2026-10-01',
    countryRegionId: cn.id, subjectType: 'legal_person', operationType: 'CREATE', operationReason: 'NEW_LEGAL_ENTITY',
  }, randomUUID());
  expect(saved.status, saved.body.message).toBe(201);
  const payer = saved.body.legalEntityId;
  const x = await ruleClerk(admin, { employerId: payer }, tag);
  const revokeRead = await x.read();
  await x.maintain();
  return { ...x, payer, revokeRead, tag, country: cn.id };
}

const section = (page: Page, name: string) =>
  page.locator('section.object-detail-section').filter({ has: page.getByRole('heading', { name, exact: true }) });

type Target = { code: string; payer: string };
export async function eligibilityMenu(page: Page, { code, payer }: Target) {
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await page.getByLabel('定义编号或名称').fill(code);
  await button(page, '查询').press('Enter');
  await select(page, '选择工资定义', new RegExp(code, 'i'));
  await expect(page.getByRole('combobox', { name: '选择工资定义' })).toContainText(code);
  const rules = page.url();
  const entry = page.getByRole('link', { name: '主体资格覆盖', exact: true });
  await entry.press('Enter');
  await select(page, '选择薪资责任主体', new RegExp(payer));
  const path = '/api/v1/payroll/payers/' + payer + '/eligibility-override';
  const write = async (action: string) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST'),
      button(page, action).press('Enter'),
    ]);
    expect(response.status()).toBe(200);
    const key = await response.request().headerValue('Idempotency-Key');
    expect(key).toBeTruthy();
    const result = await response.json();
    await expect(page.getByText(key!, { exact: true })).toBeVisible();
    const accepted = section(page, '登记原件').getByText(result.revision, { exact: true });
    const effective = section(page, '有效设置');
    if (result.deleted) await expect(effective).toContainText('默认关闭');
    else await expect(effective.getByText(result.revision, { exact: true })).toBeVisible();
    await expect(accepted).toBeFocused();
    await expect(accepted).toBeInViewport();
    const received = await request(page, 'GET', path + '/receipts/' + key);
    expect(received.body).toMatchObject({ requestId: key, result: { revision: result.revision } });
    await button(page, '返回主体资格覆盖').press('Enter');
    await expect(page.locator('#payer-change-' + result.revision)).toBeVisible();
    return { payload: response.request().postDataJSON(), result, key };
  };
  const begin = async (date: string, choice: boolean, firstCreation = false) => {
    await button(page, '维护设置').press('Enter');
    const field = page.getByLabel('拟生效日');
    if (firstCreation) await expect(field).toHaveValue('1900-01-01');
    await field.fill(date);
    await select(page, '允许一次输入覆盖资格', choice ? /^允许$/ : /^不允许$/);
  };
  await begin('2027-04-20', true, true);
  await button(page, '取消编辑').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await expect(button(page, '维护设置')).toBeFocused();
  await begin(day, true, true);
  const first = await write('保存');
  expect(first.payload).toEqual({ from: day, eligibilityOverride: true });
  await begin('2027-05-01', false);
  const later = await write('保存');
  expect(later.payload.expectedRevision).toBe(first.result.revision);
  await button(page, '删除记录').press('Enter');
  const deletion = await write('确认删除');
  expect(deletion.payload).toEqual({ from: day, delete: true, expectedRevision: later.result.revision });
  expect(deletion.result).toMatchObject({ sourceRevision: first.result.revision, previousRevision: later.result.revision });
  const record = page.locator('#payer-change-' + deletion.result.revision);
  await record.press('Enter');
  for (const [id, revision] of [['payer-source', first.result.revision], ['payer-previous', later.result.revision]]) {
    const link = page.locator('#' + id);
    await link.press('Enter');
    await expect(page.getByText(revision, { exact: true })).toBeVisible();
    await button(page, '返回主体资格覆盖').press('Enter');
    await expect(link).toBeFocused();
  }
  await button(page, '返回主体资格覆盖').press('Enter');
  await expect(record).toBeFocused();
  await button(page, '返回计薪规则').press('Enter');
  await expect(page).toHaveURL(rules);
  await expect(entry).toBeFocused();
  await expect(page.getByLabel('定义编号或名称')).toHaveValue(code);
  return { first, later, deletion };
}

export async function payerHistory(page: Page, admin: Page) {
  const x = await setup(admin);
  await signIn(page, x.login);
  const { deletion } = await eligibilityMenu(page, x);
  const path = '/api/v1/payroll/payers/' + x.payer + '/eligibility-override';
  await page.getByRole('link', { name: '主体资格覆盖', exact: true }).press('Enter');
  await select(page, '选择薪资责任主体', new RegExp(x.payer));
  await button(page, '维护设置').press('Enter');
  await expect(page.getByLabel('拟生效日')).toHaveValue(day);
  await select(page, '允许一次输入覆盖资格', /^允许$/);
  let key = '', rebuilt = '';
  await page.route('**' + path, async route => {
    const req = route.request();
    key = (await req.headerValue('Idempotency-Key'))!;
    expect(req.postDataJSON()).toEqual({ from: day, eligibilityOverride: true, expectedRevision: deletion.result.revision });
    const res = await route.fetch();
    expect(res.status()).toBe(200);
    const data = await res.json();
    expect(data.action).toBe('insert');
    rebuilt = data.revision;
    await route.abort('failed');
  }, { times: 1 });
  await button(page, '保存').press('Enter');
  await expect(button(page, '按原请求重试')).toBeVisible();
  expect(key).toBeTruthy();
  const successor = await request(page, 'POST', path,
    { from: day, eligibilityOverride: false, expectedRevision: rebuilt }, randomUUID());
  expect(successor.status).toBe(200);
  expect(successor.body.sourceRevision).toBe(rebuilt);
  // Stay on the original page. The missing receipt must trigger a fresh
  // authorization check even without a tab switch.
  await x.revokeRead();
  const [denied] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === path + '/receipts/' + key),
    button(page, '按原请求号查回 ' + key).press('Enter'),
  ]);
  expect(denied.status()).toBe(404);
  await expect(page.locator('#payer-editor')).toHaveCount(0);
  await expect(button(page, '按原请求重试')).toHaveCount(0);
  await x.read();
  await page.reload();
  await page.getByRole('link', { name: '按原请求号查回 ' + key, exact: true }).press('Enter');
  await expect(section(page, '登记原件')).toContainText(rebuilt);
  await expect(section(page, '有效设置')).toContainText(successor.body.revision);
  const source = page.locator('#effective-payer-source');
  const back = button(page, '返回主体资格覆盖');
  const receiptURL = page.url();
  async function openSource() {
    // Both pages show the same revision and Return button. Only the second
    // page reads the exact revision and has no receipt or effective section.
    const [exact] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path + '/revisions/' + rebuilt),
      source.press('Enter'),
    ]);
    expect(exact.status()).toBe(200);
    await expect(page).toHaveURL(url => url.searchParams.get('revision') === rebuilt && !url.searchParams.has('request'));
    await expect(section(page, '办理结果')).toHaveCount(0);
    await expect(section(page, '登记原件')).toContainText(rebuilt);
  }
  async function returnToReceipt() {
    const [receipt] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path + '/receipts/' + key),
      back.press('Enter'),
    ]);
    expect(receipt.status()).toBe(200);
    await expect(page).toHaveURL(receiptURL);
    expect(await page.evaluate(() => window.history.state?.detailOpener)).toBe('effective-payer-source');
    await expect(section(page, '办理结果')).toContainText(key);
  }
  async function checkReturnFocus(control: Locator) {
    await visiblePageFocus(control);
    // Intersection alone cannot exclude an overlapping toolbar.
    const hit = await control.evaluate(el => {
      const rect = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
    });
    expect(hit).toBe(true);
  }
  await openSource();
  await returnToReceipt();
  await expect(section(page, '有效设置')).toContainText(successor.body.revision);
  await checkReturnFocus(source);

  // A deliberate keyboard move during the second read takes precedence.
  await openSource();
  const effective = (url: URL) => url.pathname === path && url.searchParams.get('businessAt') === day;
  let resume!: () => void;
  const gate = new Promise<void>(resolve => { resume = resolve; });
  const hold = async (route: Route) => {
    const reply = await route.fetch();
    await gate;
    await route.fulfill({ response: reply });
  };
  await page.route(effective, hold);
  try {
    await Promise.all([page.waitForRequest(r => effective(new URL(r.url()))), returnToReceipt()]);
    await expect(source).toHaveCount(0);
    await page.getByRole('region', { name: '主体资格覆盖正文' }).press('Shift+Tab');
    await expect(back).toBeFocused();
    resume();
    await expect(section(page, '有效设置')).toContainText(successor.body.revision);
    await expect(source).toBeVisible();
    await checkReturnFocus(back);
    console.info('044 原件返回两次，来源链接归焦在屏，迟到有效设置保留 Shift+Tab 所选返回按钮及可见位置');
  } finally { resume(); await page.unroute(effective, hold); }
  // Add only to this smoke account's own definition and grants.
  for (let i = 1; i <= 20; i++) {
    const code = 'P' + x.tag + i;
    const created = await request(admin, 'POST', '/api/v1/legal-entities', {
      code, name: '春禾' + x.tag + i, effectiveDate: '2026-10-01', countryRegionId: x.country,
      subjectType: 'legal_person', operationType: 'CREATE', operationReason: 'NEW_LEGAL_ENTITY',
    }, randomUUID());
    expect(created.status).toBe(201);
    const employerId = created.body.legalEntityId;
    await declarePayer(admin, employerId);
    const group = await postAwardFixture(admin, 'payroll/groups', {
      code, name: '主体组' + code, employerId, definitionId: x.definition.id, from: entry, basis: 'CALENDAR', payDay: 10,
    });
    const { target: role } = await x.command('role.add', {
      version: { kind: 'role', name: '主体查阅' + code, effectiveOn: '1900-01-01', actions: ['payroll.rule.read'] },
      newScope: { kind: 'scope', name: '计薪归属', targetKind: 'payroll_attribution', targetId: x.instanceId },
      newFields: { kind: 'fields', name: '规则字段', readFields: ['payrollRule'], writeFields: [] },
    });
    await x.command('grant.issue', { subject: x.subject, role, source: 'duty', configId: role,
      attribution: { payer: { id: employerId }, definition: { id: x.definition.id }, groups: [{ id: group.id }] } });
  }
  await payerPages(page, '春禾' + x.tag, x.payer, rebuilt);
}

// Use the same keyboard path against the isolated smoke sample and ordinary grants.
export async function payerPages(page: Page, term: string, payer: string, revision: string) {
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await page.getByRole('link', { name: '主体资格覆盖', exact: true }).press('Enter');
  const field = page.getByLabel('主体名称', { exact: true });
  const query = button(page, '查询');
  const status = (n: number) => page.getByText('第 ' + n + ' 页 · 共 21 条', { exact: true });
  const path = '/api/v1/payroll/payers/eligibility-override/candidates';
  const search = async (value: string) => {
    await field.fill(value);
    const [reply] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname === path && url.searchParams.get('search') === value;
      }),
      query.press('Enter'),
    ]);
    expect(reply.status()).toBe(200);
    return reply.json();
  };
  expect((await search(term)).total).toBe(21);
  await expect(status(1)).toBeVisible();
  const draft = term + '未应用';
  await field.fill(draft);
  const interrupted = await interruptReturn(page, u => u.pathname === path && u.searchParams.get('page') === '2',
    () => button(page, '下一页').press('Enter'));
  await expect(status(1)).toHaveCount(0);
  await expect(field).toHaveValue(draft);
  expect(new URL(interrupted.url).searchParams.get('search')).toBe(term);
  const last = await (await interrupted.recover()).json();
  expect(last.items).toHaveLength(1);
  await expect(status(2)).toBeVisible();
  await visiblePageFocus(page.locator('#payer-title'));
  await button(page, '上一页').press('Enter');
  await visiblePageFocus(status(1));
  await button(page, '下一页').press('Enter');
  await visiblePageFocus(status(2));
  await expect(field).toHaveValue(draft);
  const pattern = (u: URL) => u.pathname === path && u.searchParams.get('page') === '1';
  let resume!: () => void;
  const gate = new Promise<void>(resolve => { resume = resolve; });
  const hold = async (route: Route) => {
    const reply = await route.fetch();
    await gate;
    await route.fulfill({ response: reply });
  };
  await page.route(pattern, hold);
  try {
    await button(page, '上一页').press('Enter');
    await expect(page.getByText('正在读取第 1 页…', { exact: true })).toBeVisible();
    await field.fill(draft + '甲');
    resume();
    await expect(status(1)).toBeVisible();
    await visiblePageFocus(field);
    await expect(field).toHaveValue(draft + '甲');
  } finally { resume(); await page.unroute(pattern, hold); }
  await select(page, '选择薪资责任主体', new RegExp(payer));
  await expect(field).toHaveValue(draft + '甲');
  const opener = page.locator('#payer-change-' + revision);
  await opener.press('Enter');
  await expect(section(page, '登记原件')).toContainText(revision);
  await button(page, '返回主体资格覆盖').press('Enter');
  await visiblePageFocus(opener);
  await expect(field).toHaveValue(term);
  expect((await search(draft)).total).toBe(0);
  await expect(page.getByText(/当日没有可选主体/)).toBeVisible();
  await visiblePageFocus(query);
  expect((await search(draft)).total).toBe(0);
  await visiblePageFocus(query);
}

export async function calendarMenu(page: Page, code: string, id: string) {
  const path = '/api/v1/payroll/member-calendars';
  await payrollMenu(page, '工资日历');
  await button(page, '新建日历').press('Enter');
  await select(page, '薪资组', new RegExp(code, 'i'));
  await page.getByLabel('工资月份').fill(month);
  const meal = page.getByRole('checkbox', { name: 'MEAL · 餐补', exact: true });
  await meal.press('Space');
  await expect(meal).toBeChecked();
  const [saved] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === path),
    button(page, '保存').press('Enter'),
  ]);
  expect(saved.status()).toBe(200);
  expect(saved.request().postDataJSON().excludedElements).toEqual([id]);
  const initial = await saved.json();
  await button(page, '更正').press('Enter');
  await expect(meal).toBeChecked();
  await page.getByLabel('计划支付日').fill('2027-05-12');
  const [invalid] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === path),
    button(page, '保存').press('Enter'),
  ]);
  expect(invalid.status()).toBe(422);
  await expect(page.locator('#adjustment')).toBeFocused();
  await expect(page.getByLabel('计划支付日')).toHaveValue('2027-05-12');
  await page.getByLabel('本期支付日调整依据').fill('春禾五月发薪安排');
  const [corrected] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === path),
    button(page, '保存').press('Enter'),
  ]);
  expect(corrected.status()).toBe(200);
  expect(corrected.request().postDataJSON()).not.toHaveProperty('excludedElements');
  const latest = await corrected.json();
  expect(latest.excludedElements).toEqual([id]);
  let key = '', deletion = '';
  await page.route('**' + path, async route => {
    key = (await route.request().headerValue('Idempotency-Key'))!;
    const res = await route.fetch();
    expect(res.status()).toBe(200);
    const payload = route.request().postDataJSON();
    expect(payload).toMatchObject({ delete: true, month, groupId: latest.groupId, payDate: latest.payDate, expectedVersion: latest.revision });
    expect(payload).not.toHaveProperty('excludedElements');
    const result = await res.json();
    expect(result).toMatchObject({ deleted: true, id: latest.id });
    deletion = result.revision;
    expect(deletion).not.toBe(latest.revision);
    await route.abort('failed');
  }, { times: 1 });
  await button(page, '删除记录').press('Enter');
  await expect(page.getByText(/请先按原请求号查回/)).toBeVisible();
  expect(key).toBeTruthy();
  await page.reload();
  await expect(button(page, '查回 ' + key)).toBeVisible();
  const locating = await interruptReturn(page, u => u.pathname === '/api/v1/payroll/setup',
    () => button(page, '查回 ' + key).press('Enter'));
  await locating.recover();
  const record = page.locator('#calendar-' + deletion);
  await expect(record.locator('summary').first()).toBeFocused();
  await expect(record).toContainText(id);
  await record.getByRole('button', { name: '查看被删原件' }).press('Enter');
  const previous = page.locator('#calendar-' + latest.revision);
  await expect(previous.locator('summary')).toBeFocused();
  await expect(previous.locator('summary')).toBeInViewport();
  await expect(previous).toContainText(id);
  return { initial, latest, key, deletion };
}

export async function calendarHistory(page: Page, admin: Page) {
  const x = await setup(admin);
  const id = randomUUID();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [
      { id, code: 'MEAL', name: '餐补', method: 'FIXED', proration: 'NONE', amount: '300' },
      { id: randomUUID(), code: 'ALSO', name: '餐补', method: 'FIXED', proration: 'NONE', amount: '60' },
    ] });
  const { target: role } = await x.command('role.add', {
    version: { kind: 'role', name: '工资日历' + x.code, effectiveOn: '1900-01-01', actions: ['payroll.calendar'] },
    newScope: { kind: 'scope', name: '本薪资组', targetKind: 'payroll_group', targetId: x.group.id },
    newFields: { kind: 'fields', name: '日历', readFields: ['amount'], writeFields: [] },
  });
  await x.command('grant.issue', { subject: x.subject, role, source: 'duty', configId: role });
  await signIn(page, x.login);
  const { deletion } = await calendarMenu(page, x.code, id);
  await button(page, '新建日历').press('Enter');
  await select(page, '薪资组', new RegExp(x.code, 'i'));
  await page.getByLabel('工资月份').fill(month);
  await expect(page.getByRole('checkbox', { name: 'MEAL · 餐补', exact: true })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: 'ALSO · 餐补', exact: true })).not.toBeChecked();
  const [rebuilt] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/payroll/member-calendars'),
    button(page, '保存').press('Enter'),
  ]);
  expect(rebuilt.status()).toBe(200);
  const payload = rebuilt.request().postDataJSON();
  expect(payload.expectedVersion).toBe(deletion);
  expect(payload).not.toHaveProperty('excludedElements');
  const result = await rebuilt.json();
  expect(result.revision).not.toBe(deletion);
  expect(result.deleted).not.toBe(true);
  expect(result.excludedElements).toEqual([id]);

  await button(page, '更正').press('Enter');
  const extra = page.getByRole('checkbox', { name: 'ALSO · 餐补', exact: true });
  await extra.press('Space');
  await expect(extra).toBeChecked();
  await page.getByLabel('计划支付日').fill('2027-05-14');
  await page.getByLabel('本期支付日调整依据').fill('合成支付日调整');
  const sibling = await nativeTab(page);
  try {
    await focusTab(sibling, page);
    await x.revokeRead();
    await focusTab(page, sibling);
    await expect(page.getByText(/已恢复不可见项目的原排除选择/)).toBeVisible();
    await expect(extra).toHaveCount(0);
    await focusTab(sibling, page);
    await x.read();
    await focusTab(page, sibling);
    await expect(extra).toBeVisible();
    await expect(extra).not.toBeChecked();
    await expect(page.getByRole('checkbox', { name: 'MEAL · 餐补', exact: true })).toBeChecked();
    await expect(page.getByLabel('计划支付日')).toHaveValue('2027-05-14');
    const [dateOnly] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/payroll/member-calendars'),
      button(page, '保存').press('Enter'),
    ]);
    expect(dateOnly.status()).toBe(200);
    expect(dateOnly.request().postDataJSON()).not.toHaveProperty('excludedElements');
    expect((await dateOnly.json()).excludedElements).toEqual([id]);
  } finally { await sibling.close(); }
}
