import type { Request } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { bootstrap, loginName } from './access-manager-support';
import { database } from './community-list-support.mjs';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { deskRow, payrollMenu } from './payroll225-support';
import { button, checkRecordReturn, day, month, sample, trialCount, write } from './payroll043-support';

export type Subject = Awaited<ReturnType<typeof sample>>;
export type Rule = { id: string; revision: string };
const units = (page: Page) => page.getByLabel('一次输入单位');
export const press = (page: Page, name: string) => button(page, name).press('Enter');
export async function select(page: Page, field: string, text: string | RegExp, index = 0) {
  await page.getByRole('combobox', { name: field }).nth(index).click();
  await page.getByRole('option', { name: text }).press('Enter');
}
const basic = (x: Subject) => new RegExp(x.term.monthlyCode + ' · BASIC · 基本工资', 'i');

async function startRule(page: Page, x: Subject, login = x.login) {
  await signIn(page, login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  const from = page.getByLabel('拟生效日');
  await expect(from).toHaveValue('1900-01-01');
  await from.fill(day);
  await press(page, '新建');
  await page.getByLabel('项目编号').fill('BASIC');
  await page.getByLabel('项目名称').fill('月薪原额');
  await select(page, '期间分摊', '按工资日历');
  await select(page, '计价方式', '采用已核金额');
  await select(page, '来源组成项', basic(x));
  await expect(units(page)).toHaveValue('');
}

async function saveRule(page: Page, x: Subject, expected: string[], prior?: Rule) {
  const before = x.counts('calculation_program');
  const saved = await write(page, '保存', 'rules');
  const { command, result } = saved;
  expect(command).toMatchObject({ definitionId: x.definition.id, from: day,
    ...(prior ? { action: 'correct', id: prior.id, sourceRevision: prior.revision, expectedRevision: prior.revision }
      : { action: 'create' }) });
  for (const row of [command, result]) {
    expect(row.elements).toHaveLength(expected.length);
    expect(row.elements[0]).toMatchObject({ method: 'ADOPTED_AMOUNT', proration: 'CALENDAR', sourceComponentId: x.term.componentId });
    expected.forEach((unit, i) => {
      if (unit) expect(row.elements[i].unit).toBe(unit);
      else expect(row.elements[i]).not.toHaveProperty('unit');
      expect(row.elements[i]).not.toHaveProperty('quantityKind');
    });
  }
  if (prior) {
    expect(result).toMatchObject({ id: prior.id, previousRevision: prior.revision });
    expect(result.revision).not.toBe(prior.revision);
  }
  const after = x.counts('calculation_program');
  expect(after).toEqual([before[0] + (prior ? 0 : 1), before[1] + 1, before[2] + 1]);
  await expect(page.locator('#payroll-result')).toHaveText(result.revision);
  console.info('043 规则单位', result.id, result.revision, JSON.stringify(expected), before.join('/'), after.join('/'));
  return saved;
}

async function correctRule(page: Page, values: string[]) {
  await press(page, '返回计薪规则');
  await press(page, '更正记录');
  await expect(units(page)).toHaveCount(values.length);
  for (const [i, value] of values.entries()) await expect(units(page).nth(i)).toHaveValue(value);
}

export async function manualUnits(page: Page, admin: Page) {
  const x = await sample(admin);
  await x.read();
  await x.maintain();
  const writes: Request[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/payroll/rules')) writes.push(r);
  });
  await startRule(page, x);
  await press(page, '添加项目');
  await page.getByLabel('项目编号').last().fill('MEAL');
  await page.getByLabel('项目名称').last().fill('餐补');
  await page.getByLabel('固定金额（元）').fill('120');
  await press(page, '添加项目');
  await page.getByLabel('项目编号').last().fill('EXTRA');
  await page.getByLabel('项目名称').last().fill('餐补增发');
  await select(page, '计价方式', '按比例', 2);
  await page.getByLabel('比例（%）').fill('10');
  await press(page, '添加基准');
  await select(page, '基准项目', /MEAL · 餐补/);
  const empty = ['', '', ''], first = ['DAY', '天', '班  次'], next = ['HOUR', 'DAY', '班 次'];
  const created = await saveRule(page, x, empty);
  const [award, fixed, ratio] = created.result.elements;
  expect(fixed).toMatchObject({ method: 'FIXED', amount: '120' });
  expect(ratio).toMatchObject({ method: 'PERCENTAGE', percent: '10', bases: [{ elementId: fixed.id, scope: 'FULL_PERIOD' }] });
  await expect(page.getByText('未设置', { exact: true })).toHaveCount(3);
  const fields = units(page);
  await correctRule(page, empty);
  for (const [i, value] of first.entries()) await fields.nth(i).fill(value);
  const assigned = await saveRule(page, x, first, created.result);
  for (const text of ['天（DAY）', '「天」', '「班  次」']) {
    const item = page.getByText(text, { exact: true });
    await expect(item).toBeVisible();
    expect(await item.textContent()).toBe(text);
  }
  await correctRule(page, first);
  const before = x.counts('calculation_program');
  await select(page, '计价方式', '固定金额');
  await expect(fields.first()).toHaveValue('DAY');
  await select(page, '计价方式', '采用已核金额');
  await select(page, '来源组成项', basic(x));
  await select(page, '计价方式', '按确认数量');
  await select(page, '确认数量', '出勤天数');
  await expect(fields).toHaveCount(2);
  await select(page, '计价方式', '分档单价');
  await expect(page.getByRole('combobox', { name: '确认数量' })).toHaveText('出勤天数');
  await press(page, '添加分档');
  await page.getByLabel('起始数量').fill('0');
  await page.getByRole('textbox', { name: /分档单价/ }).fill('30');
  await button(page, '下移').first().press('Enter');
  await expect(fields.first()).toHaveValue('天');
  await select(page, '计价方式', '采用已核金额', 1);
  await select(page, '期间分摊', '按工资日历', 1);
  await select(page, '来源组成项', basic(x));
  await expect(fields.nth(1)).toHaveValue('DAY');
  await button(page, '上移').nth(1).press('Enter');
  await expect(fields.first()).toHaveValue('DAY');
  await select(page, '计价方式', '按确认数量', 1);
  await select(page, '确认数量', '无薪缺勤天数');
  await select(page, '计价方式', '固定金额', 1);
  await page.getByLabel('固定金额（元）').fill('120');
  await expect(fields.nth(1)).toHaveValue('天');
  await expect(page.getByLabel('起始数量')).toHaveCount(0);
  await press(page, '保存');
  await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  await press(page, '取消编辑');
  await expect(button(page, '更正记录')).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(writes).toHaveLength(2);
  expect(x.counts('calculation_program')).toEqual(before);
  await press(page, '更正记录');
  await page.getByLabel('项目名称').first().fill('核定月薪');
  const named = await saveRule(page, x, first, assigned.result);
  const unchanged = [{ ...award, name: '核定月薪' }, fixed, ratio];
  const withUnits = (values: string[]) => unchanged.map((element, index) => ({ ...element, unit: values[index] }));
  for (const row of [named.command, named.result]) expect(row.elements).toEqual(withUnits(first));
  await correctRule(page, first);
  for (const [i, value] of next.entries()) await fields.nth(i).fill(value);
  await select(page, '计价方式', '按确认数量', 1);
  await select(page, '确认数量', '无薪缺勤天数');
  await select(page, '计价方式', '固定金额', 1);
  await page.getByLabel('固定金额（元）').fill('120');
  await expect(fields.nth(1)).toHaveValue('DAY');
  const updated = await saveRule(page, x, next, named.result);
  for (const row of [updated.command, updated.result]) expect(row.elements).toEqual(withUnits(next));
  await correctRule(page, next);
  for (let i = 0; i < 3; i++) await fields.nth(i).fill('');
  await select(page, '计价方式', '按确认数量', 1);
  await select(page, '确认数量', '出勤天数');
  await select(page, '计价方式', '固定金额', 1);
  await page.getByLabel('固定金额（元）').fill('120');
  await expect(fields.nth(1)).toHaveValue('');
  const cleared = await saveRule(page, x, empty, updated.result);
  for (const row of [cleared.command, cleared.result]) expect(row.elements).toEqual(unchanged);
  await correctRule(page, empty);
  await fields.last().fill('HOUR');
  await select(page, '计价方式', '按确认数量', 2);
  await button(page, '移除项目').last().press('Enter');
  await press(page, '添加项目');
  await expect(fields.last()).toHaveValue('');
  await page.getByLabel('项目编号').last().fill('EXTRA');
  await page.getByLabel('项目名称').last().fill('新补发');
  await page.getByLabel('固定金额（元）').last().fill('20');
  const replaced = await saveRule(page, x, empty, cleared.result);
  expect(replaced.result.elements[2].id).not.toBe(ratio.id);
  expect(writes).toHaveLength(6);
}

export const measure = ['inputTarget', 'inputOperation', 'inputRate', 'quantity', 'inputUnit'];
const target = '任职、工资日历与项目';
export const queryPath = '/api/v1/payroll/inputs/target-query';
export async function newMeasured(page: Page, name: string | RegExp, override?: string) {
  await press(page, '新建');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  if (override) await select(page, '计薪指令', '覆盖');
  await select(page, target, name);
  if (override) await select(page, '覆盖对象', override);
  await page.getByLabel('单价').fill('25.50');
  await page.getByLabel('数量').fill('8');
  await select(page, '单位', /^天$/);
}

export async function loseSelectedTarget(page: Page, admin: Page) {
  const x = await sample(admin);
  const code = 'B' + x.tag, other = await x.define(code);
  const calendar = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: other.group.id, month, payDate: '' });
  await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/membership', {
    from: day, expectedVersion: x.membership.revision, basis: '两组调配',
    shares: [{ groupId: x.group.id, percent: '50' }, { groupId: other.group.id, percent: '50' }],
  });
  x.allowAssignment();
  const grantTarget = () => x.grant('payroll.input.read', ['inputTarget'], [], undefined, other.group);
  const remove = await grantTarget();
  await x.grant('payroll.input.read', measure, []);
  await x.grant('payroll.input.read', measure.slice(1), [], undefined, other.group);
  await x.grant('payroll.input.submit', [], measure.slice(1));
  for (const group of [x.group, other.group]) {
    await x.read(undefined, group);
    await x.grant('payroll.rule.maintain', [], ['payrollRule'], undefined, group);
    await x.grant('payroll.input.correct', [], measure, undefined, group);
  }
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  const items: string[] = [];
  for (const [definition, name] of [[x.code, '原组餐补'], [code, '调入餐补']]) {
    await select(page, '选择工资定义', new RegExp(definition, 'i'));
    await page.getByLabel('拟生效日').fill(day);
    await press(page, '新建');
    await page.getByLabel('项目编号').fill('MEAL');
    await page.getByLabel('项目名称').fill(name);
    await page.getByLabel('固定金额（元）').fill('120');
    await units(page).fill('DAY');
    const { result } = await write(page, '保存', 'rules');
    items.push(result.elements[0].id);
    await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    await press(page, '返回计薪规则');
  }
  await payrollMenu(page, '一次计薪输入');
  await newMeasured(page, '原组餐补');
  const { result } = await write(page, '送交', 'inputs');
  expect(result.target.elementId).toBe(items[0]);
  await press(page, '返回');
  const before = x.counts('once_input');
  await page.locator('#correct-' + result.id).press('Enter');
  const save = button(page, '送交更正');
  const original = page.getByText(result.revision, { exact: true });
  await expect(original).toBeVisible();
  await select(page, target, '调入餐补');
  await expect(save).toBeEnabled();
  // Keep the original authorized response intact while a newer draft
  // observes the revocation. Only its delivery is delayed.
  let deliver!: () => void, received!: () => void, release!: () => void;
  const later = new Promise<void>(resolve => { deliver = resolve; });
  const ready = new Promise<void>(resolve => { received = resolve; });
  const held = new Promise<void>(resolve => { release = resolve; });
  let oldBody = '';
  // Keep a single handler installed through both deliveries. Expiring the
  // last route while a different request is paused resumes that request.
  await page.route('**' + queryPath, async route => {
    const query = route.request().postDataJSON();
    if (query.draft?.value?.units === '10' && !oldBody) {
      const response = await route.fetch();
      oldBody = await response.text();
      received();
      await later;
      return route.fulfill({ response });
    }
    if (!query.draft) await held;
    await route.continue();
  });
  await page.getByLabel('数量').fill('10');
  await ready;
  expect(JSON.parse(oldBody).items).toContainEqual(expect.objectContaining({
    elementId: items[1], calendarId: calendar.id, directives: ['ADD'],
    valueForms: expect.arrayContaining(['RATE_UNITS']),
    changedFields: expect.arrayContaining(['inputTarget', 'quantity']),
  }));
  const late = page.waitForResponse(r => new URL(r.url()).pathname === queryPath &&
    r.request().postDataJSON().draft?.value?.units === '10');
  await remove();
  const requests: Request[] = [];
  page.on('request', r => {
    const path = new URL(r.url()).pathname;
    if (r.method() === 'POST' && (path === queryPath || path.endsWith('/revisions'))) requests.push(r);
  });
  const [preview, pending] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === queryPath && r.request().postDataJSON().draft?.value?.units === '9'),
    page.waitForRequest(r => new URL(r.url()).pathname === queryPath && !r.postDataJSON().draft),
    page.getByLabel('数量').fill('9'),
  ]).catch(error => { deliver(); release(); throw error; });
  try {
    await expect(save).toBeDisabled();
    await expect(original).toBeVisible();
    await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
    await expect(page.getByLabel('数量')).toHaveCount(0);
    for (const text of ['调入餐补', items[1], calendar.id]) await expect(page.locator('body')).not.toContainText(text);
    const rechecked = page.waitForResponse(r => new URL(r.url()).pathname ===
      '/api/v1/payroll/inputs/' + result.id + '/revisions/' + result.revision);
    deliver();
    const prior = await late;
    expect(prior.status()).toBe(200);
    expect(prior.request().postDataJSON()).toMatchObject({ directive: 'ADD', inputId: result.id,
      expectedRevision: result.revision, draft: { value: { units: '10', unit: 'DAY' } } });
    expect(await prior.text()).toBe(oldBody);
    expect(await (await rechecked).json()).toMatchObject({ id: result.id, revision: result.revision });
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await expect(save).toBeDisabled();
    await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
    await expect(page.locator('body')).not.toContainText(items[1]);
  } finally { deliver(); release(); }
  const reload = await pending.response();
  expect(reload).toBeTruthy();
  for (const response of [preview, reload!]) {
    expect(response.status()).toBe(200);
    const body = await response.json();
    expect(body).toMatchObject({ total: 1, items: [{ elementId: items[0] }] });
    expect(JSON.stringify(body)).not.toContain(items[1]);
    expect(JSON.stringify(body)).not.toContain(calendar.id);
  }
  await expect(original).toBeVisible();
  await expect(save).toBeDisabled();
  await expect(page.getByLabel('数量')).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
  await page.getByRole('combobox', { name: target }).click();
  await expect(page.getByRole('option')).toHaveCount(1);
  await expect(page.getByRole('option')).toContainText('原组餐补');
  for (const text of ['调入餐补', items[1], calendar.id]) await expect(page.locator('body')).not.toContainText(text);
  await page.keyboard.press('Escape');
  expect(requests.map(r => r.postDataJSON().draft != null)).toEqual([true, false]);
  expect(x.counts('once_input')).toEqual(before);
  await grantTarget();
  await page.getByLabel('查找任职、日历或项目').fill('调入餐补');
  await select(page, target, '调入餐补');
  await expect(page.getByLabel('数量')).toHaveValue('');
  await expect(save).toBeDisabled();
  await expect(original).toBeVisible();
  expect(x.counts('once_input')).toEqual(before);
  console.info('043 跨组撤目标', result.id, result.revision, items.join('/'), before.join('/'));
}

// An independent rule clerk uses the normal menu. The input operator
// receives neither a rule grant nor access to salary history here.
export async function withRuleClerk(admin: Page, x: Subject, run: (rules: Page, initial: Rule) => Promise<void>) {
  const login = 'u043-' + x.tag;
  const { target: actor } = await x.command('account.create', {
    login, displayName: '单位维护' + x.tag, owner: x.instanceId, password: 'admin1234567',
  });
  await x.read(actor);
  await x.maintain(actor);
  const context = await admin.context().browser()!.newContext({
    baseURL: new URL(admin.url()).origin, viewport: { width: 1440, height: 900 },
  });
  try {
    const rules = await context.newPage();
    await startRule(rules, x, login);
    await units(rules).fill('DAY');
    const first = await saveRule(rules, x, ['DAY']);
    await run(rules, first.result);
  } finally { await context.close(); }
}

export async function changeUnit(rules: Page, x: Subject, previous: Rule, old: string, unit: string) {
  await correctRule(rules, [old]);
  await units(rules).fill(unit);
  return (await saveRule(rules, x, [unit], previous)).result as Rule;
}

export async function inputOperator(page: Page, x: Subject, rule: Rule) {
  x.allowAssignment();
  const revoke = await x.grant('payroll.input.read', measure, []);
  await x.grant('payroll.input.submit', [], measure.slice(1));
  await x.grant('payroll.input.withdraw', [], []);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  const access = await request(page, 'GET', '/api/v1/payroll/access');
  expect(access.status).toBe(200);
  expect(access.body.read).toBeFalsy();
  const denied = await request(page, 'GET', '/api/v1/payroll/rules/' + rule.id + '/revisions/' + rule.revision);
  expect([403, 404]).toContain(denied.status);
  expect(JSON.stringify(denied.body)).not.toContain(rule.revision);
  return revoke;
}

export async function staleUnit(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, initial) => {
    await inputOperator(page, x, initial);
    let prior = initial;
    const unit = page.getByRole('combobox', { name: '单位' });
    const submit = button(page, '送交');
    const before = x.counts('once_input');
    for (const directive of ['ADD', 'OVERRIDE']) {
      const key = directive === 'OVERRIDE' ? 'award/' + x.award.awardId : undefined;
      await newMeasured(page, '月薪原额', key);
      await expect(submit).toBeEnabled();
      const newer = await changeUnit(rules, x, prior, 'DAY', 'HOUR');
      const [rejected, options] = await Promise.all([
        write(page, '送交', 'inputs', 422),
        page.waitForResponse(r => new URL(r.url()).pathname === queryPath &&
          r.request().postDataJSON().directive === directive),
      ]);
      expect(rejected.command).toMatchObject({ directive, value: { rate: '25.50', units: '8', unit: 'DAY' } });
      expect(rejected.command.overrideTarget).toBe(key);
      expect(options.status()).toBe(200);
      const applicable = (await options.json()).items.find((r: { elementId: string }) =>
        r.elementId === rejected.command.target.elementId);
      expect(applicable.units).toEqual(['HOUR']);
      await expect(submit).toBeDisabled();
      await expect(page.getByLabel('单价')).toHaveValue('25.50');
      await expect(page.getByLabel('数量')).toHaveValue('8');
      await expect(unit).not.toHaveText(/天|HOUR/);
      await unit.click();
      await expect(page.getByRole('option')).toHaveCount(1);
      await page.getByRole('option', { name: '「HOUR」', exact: true }).press('Enter');
      await expect(submit).toBeEnabled();
      expect(x.counts('once_input')).toEqual(before);
      await press(page, '取消');
      await press(page, '放弃修改');
      await expect(button(page, '新建')).toBeVisible();
      prior = await changeUnit(rules, x, newer, 'HOUR', 'DAY');
      console.info('043 旧单位拒写', directive, newer.revision, options.status(), before.join('/'));
    }
    // A disappeared target is different from a temporarily filtered-out row.
    await newMeasured(page, '月薪原额');
    const search = page.getByLabel('查找任职、日历或项目');
    await search.fill('月薪原额');
    await expect(unit).toHaveText('天');
    const query = (text: string) => page.waitForResponse(r => new URL(r.url()).pathname === queryPath &&
      r.request().postDataJSON().search === text);
    const [absent] = await Promise.all([query('无关项目'), search.fill('无关项目')]);
    expect(absent.status()).toBe(200);
    expect(await absent.json()).toMatchObject({ items: [], total: 0 });
    await expect(page.getByText(/本页没有可办理该指令的目标/)).toBeVisible();
    await expect(unit).toHaveCount(0);
    const [found] = await Promise.all([query('月薪原额'), search.fill('月薪原额')]);
    expect(found.status()).toBe(200);
    const known = (await found.json()).items[0];
    await expect(unit).toHaveText('天');
    const cleared = await changeUnit(rules, x, prior, 'DAY', '');
    const [rechecked, refused] = await Promise.all([query('月薪原额'), write(page, '送交', 'inputs', 422)]);
    const expected = { assignmentId: x.term.assignment, calendarId: x.calendar.id, periodId: x.calendar.periodId,
      businessAt: day, elementId: known.elementId };
    expect(known).toMatchObject({ ...expected, directives: ['ADD'], units: ['DAY'] });
    expect(refused.command.target).toEqual(expected);
    expect(rechecked.status()).toBe(200);
    const body = await rechecked.json();
    expect(body).toMatchObject({ total: 1, items: [{ ...expected, directives: [] }] });
    expect(body.items[0].units ?? []).toEqual([]);
    await expect(page.getByText(/本页没有可办理该指令的目标/)).toBeVisible();
    await expect(unit).toHaveCount(0);
    await expect(submit).toBeDisabled();
    await changeUnit(rules, x, cleared, '', 'DAY');
    const [restored] = await Promise.all([query(''), search.fill('')]);
    expect(restored.status()).toBe(200);
    expect((await restored.json()).items).toContainEqual(expect.objectContaining({ ...expected, units: ['DAY'] }));
    await expect(unit).toBeVisible();
    await expect(unit).not.toHaveText('天');
    await expect(submit).toBeDisabled();
    await select(page, '单位', /^天$/);
    await expect(submit).toBeEnabled();
    expect(x.counts('once_input')).toEqual(before);
    await press(page, '取消');
    await press(page, '放弃修改');
  });
}

export async function payrollReader(admin: Page, x: Subject, run: () => Promise<void>) {
  bootstrap();
  const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  const undo: (() => Promise<unknown>)[] = [];
  try {
    const manager = await context.newPage();
    await signIn(manager, loginName);
    undo.push(await x.grant('payroll.rule.read', ['payrollRule'], [], x.subjectId, x.group, manager));
    undo.push(await x.grant('payroll.input.read', measure, [], x.subjectId, x.group, manager));
    await run();
  } finally {
    try { for (const remove of undo.reverse()) await remove(); }
    finally { await context.close(); }
  }
}

function payrollCounts(x: Subject) {
  const assignment = x.term.assignment;
  const trials = trialCount(assignment);
  const query = database();
  const lines = Number(query("select count(*) from payroll.trial_calculation c join payroll.trial t " +
    "on (c.instance_id,c.trial_id)=(t.instance_id,t.id) where t.assignment_id='" + assignment + "'"));
  // This isolated test has one worker. Count all source kinds so a
  // misplaced adoption cannot be hidden by filtering to the assignment.
  const adopted = Number(query('select count(*) from payroll.adoption'));
  expect(adopted).toBeGreaterThan(0);
  return [trials, lines, adopted];
}

type SalaryLine = { displayAmount: string; originalLine: number; adoptionId: string; calculation?: { inputRevision?: string } };
export function verifyAdoption(trial: { lines: SalaryLine[] }, input: Rule, rule: Rule) {
  const adopted = trial.lines.filter(line => line.calculation?.inputRevision);
  expect(adopted).toHaveLength(1);
  expect(adopted[0]).toMatchObject({ displayAmount: '204.00',
    calculation: { programRevision: rule.revision, inputRevision: input.revision, instanceId: input.id } });
  expect(adopted[0].adoptionId).toBeTruthy();
  expect(adopted[0].originalLine).toBeGreaterThan(0);
  return { adoptionId: adopted[0].adoptionId, originalLine: adopted[0].originalLine };
}

export async function calculate(admin: Page, x: Subject, gross: string, input?: Rule, rule?: Rule, accepted?: Rule) {
  await deskRow(admin, x.name, x.term.assignment, month);
  const before = trialCount(x.term.assignment);
  const [opened, saved] = await Promise.all([
    admin.waitForResponse(r => r.request().method() === 'GET' &&
      /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(new URL(r.url()).pathname)),
    write(admin, '执行试算', 'trials'),
  ]);
  expect(opened.status()).toBe(200);
  const trial = await opened.json();
  expect(trial).toMatchObject({ id: saved.result.id, gross });
  const display = gross === '8000.00' ? '8,000.00' : gross === '8204.00' ? '8,204.00' : '204.00';
  const total = admin.getByText(/^(基本工资)?试算毛薪$/).locator('..');
  await expect(total.locator('.object-field-value')).toHaveText(display + ' 元');
  expect(trialCount(x.term.assignment)).toBe(before + 1);
  let reference;
  if (input && rule) {
    reference = verifyAdoption(trial, input, rule);
    const row = admin.locator('[data-result-item]').filter({ has: admin.locator('#payroll-line-' + trial.id + '-' + reference.originalLine) });
    await expect(row.getByText('204.00 元', { exact: true }).first()).toBeVisible();
    await row.getByText('查看本次计算', { exact: true }).press('Enter');
    await expect(row.getByText(input.revision, { exact: true })).toBeVisible();
    await expect(row.getByText(rule.revision, { exact: true })).toBeVisible();
    await row.getByText('查看采用依据', { exact: true }).press('Enter');
    await expect(row.getByText(reference.adoptionId, { exact: true })).toBeVisible();
    const original = row.getByRole('link', { name: '查看输入原件', exact: true });
    await expect(original).toHaveCount(1);
    await original.press('Enter');
    await expect(admin.locator('#payroll-result')).toHaveText(input.revision);
    await expect(admin.getByText(input.id, { exact: true })).toBeVisible();
    if (accepted) {
      await expect(admin.getByText(accepted.id, { exact: true })).toBeVisible();
      await expect(admin.getByText(accepted.revision, { exact: true })).toBeVisible();
      await checkRecordReturn(admin, 'input-rule', accepted.revision, '返回一次计薪输入');
      await expect(admin.locator('#payroll-result')).toHaveText(input.revision);
    }
    await press(admin, '返回工资试算');
    await expect(original).toBeFocused();
    await expect(original).toBeInViewport();
  } else expect(trial.lines.some((l: SalaryLine) => l.calculation?.inputRevision)).toBe(false);
  console.info('043 单位采用', trial.id, gross, rule?.revision, input?.revision, before + 1);
  return { id: trial.id as string, reference };
}

async function rejectAndReplay(admin: Page, x: Subject, first: Awaited<ReturnType<typeof calculate>>, input: Rule, original: Rule) {
  const { id, reference } = first;
  const before = payrollCounts(x);
  await deskRow(admin, x.name, x.term.assignment, month);
  await expect(admin.getByText(/计薪依据待核/).first()).toBeVisible();
  await expect(button(admin, '执行试算')).toBeDisabled();
  const rejected = await request(admin, 'POST', '/api/v1/payroll/assignments/' + x.term.assignment + '/trials',
    { periodId: x.calendar.periodId }, randomUUID());
  expect(rejected.status).toBe(422);
  expect(payrollCounts(x)).toEqual(before);
  const path = '/api/v1/payroll/trials/' + id;
  const [read] = await Promise.all([
    admin.waitForResponse(r => new URL(r.url()).pathname === path),
    admin.locator('.payroll-trials a[href*="trial=' + id + '"]').press('Enter'),
  ]);
  const [replay] = await Promise.all([
    admin.waitForResponse(r => new URL(r.url()).pathname === path + '/replay'),
    press(admin, '按原快照重演'),
  ]);
  for (const response of [read, replay]) {
    expect(response.status()).toBe(200);
    const trial = await response.json();
    expect(trial).toMatchObject({ id, gross: '204.00' });
    expect(verifyAdoption(trial, input, original)).toEqual(reference);
  }
  await expect(admin.getByText('原快照重演毛薪 204.00 元', { exact: true })).toBeVisible();
  expect(payrollCounts(x)).toEqual(before);
  console.info('043 单位失配', id, rejected.status, replay.status(), before.join('/'));
}

export async function measuredPay(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, first) => {
    await inputOperator(page, x, first);
    const key = 'award/' + x.award.awardId;
    await newMeasured(page, '月薪原额', key);
    const { result: input, command } = await write(page, '送交', 'inputs');
    expect(command).toMatchObject({ directive: 'OVERRIDE', overrideTarget: key, value: { rate: '25.50', units: '8', unit: 'DAY' } });
    expect(input).toMatchObject({ directive: 'OVERRIDE', overrideTarget: key, value: { rate: '25.5', units: '8', unit: 'DAY' } });
    await expect(page.locator('#payroll-result')).toHaveText(input.revision);
    await payrollReader(admin, x, async () => {
      const original = await calculate(admin, x, '204.00', input, first);
      const denied = await request(page, 'GET', '/api/v1/payroll/trials/' + original.id);
      expect([403, 404]).toContain(denied.status);
      for (const text of ['204.00', original.id, input.revision]) expect(JSON.stringify(denied.body)).not.toContain(text);
      await correctRule(rules, ['DAY']);
      await rules.getByLabel('项目名称').fill('更名月薪');
      const { result: renamed } = await saveRule(rules, x, ['DAY'], first);
      await calculate(admin, x, '204.00', input, renamed);
      const changed = await changeUnit(rules, x, renamed, 'DAY', 'HOUR');
      await rejectAndReplay(admin, x, original, input, first);
      const cleared = await changeUnit(rules, x, changed, 'HOUR', '');
      await rejectAndReplay(admin, x, original, input, first);
      await press(page, '返回');
      await page.locator('#withdraw-' + input.id).press('Enter');
      const withdrawn = await write(page, '撤行', 'withdrawals');
      expect(withdrawn.command.expectedRevision).toBe(input.revision);
      expect(withdrawn.result).toMatchObject({ id: input.id, withdrawn: true });
      await calculate(admin, x, '8000.00');
      const restored = await changeUnit(rules, x, cleared, '', 'DAY');
      await press(page, '返回');
      await newMeasured(page, '更名月薪');
      const { result: extra } = await write(page, '送交', 'inputs');
      expect(extra.directive).toBe('ADD');
      expect(extra.id).not.toBe(input.id);
      await calculate(admin, x, '8204.00', extra, restored);
    });
  });
}

function registeredRule(x: Subject) {
  expect(x.definition.id).toMatch(/^[0-9a-f-]{36}$/);
  const rows = database()(`select p.id, r.revision, e.element_id, e.code, e.name, e.unit
    from payroll.calculation_program p join payroll.calculation_program_revision r
      on (p.instance_id,p.id)=(r.instance_id,r.program_id)
    join payroll.calculation_rule e on (r.instance_id,r.revision)=(e.instance_id,e.program_revision)
    where p.definition_id='${x.definition.id}' order by r.ordinal desc, e.position`);
  return { counts: x.counts('calculation_program'), rows };
}

export async function blankUnit(page: Page, admin: Page) {
  const x = await sample(admin);
  await x.read();
  await x.maintain();
  const contexts: Request[] = [];
  page.on('request', r => {
    if (new URL(r.url()).pathname.endsWith('/rules/maintenance-context')) contexts.push(r);
  });
  await startRule(page, x);
  const check = async (prior?: Rule) => {
    const before = registeredRule(x);
    if (prior) expect(before.rows).toContain(prior.revision);
    else expect(before.rows).toBe('');
    await units(page).fill(' ');
    const rejected = await write(page, '保存', 'rules', 422);
    expect(rejected.key).toMatch(/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/);
    expect(rejected.result).toMatchObject({ code: 'M10_INPUT', field: 'unit' });
    expect(rejected.command.elements[0].unit).toBe(' ');
    expect(rejected.command.action).toBe(prior ? 'correct' : 'create');
    expect(registeredRule(x)).toEqual(before);
    await expect(units(page)).toBeEnabled();
    await expect(units(page)).toHaveValue(' ');
    await units(page).fill('DAY');
    const accepted = await saveRule(page, x, ['DAY'], prior);
    expect(accepted.command).toEqual({ ...rejected.command, elements: [{ ...rejected.command.elements[0], unit: 'DAY' }] });
    expect(accepted.key).toBeTruthy();
    expect(accepted.key).not.toBe(rejected.key);
    expect(registeredRule(x).rows.split('\n')[0]).toContain(accepted.result.revision);
    console.info('043 纯空白拒写', rejected.command.action, before.counts.join('/'), accepted.result.revision);
    return accepted.result as Rule;
  };
  const created = await check();
  const hour = await changeUnit(page, x, created, 'DAY', 'HOUR');
  await correctRule(page, ['HOUR']);
  await check(hour);
  expect(contexts.some(r => new URL(r.url()).searchParams.get('action') === 'create')).toBe(true);
  expect(contexts.some(r => new URL(r.url()).searchParams.get('action') === 'correct')).toBe(true);
  for (const r of contexts) {
    expect(r.method()).toBe('GET');
    expect(r.postData()).toBeNull();
    for (const key of new URL(r.url()).searchParams.keys()) {
      expect(['businessAt', 'definitionId', 'action', 'from', 'sourceRevision']).toContain(key);
    }
  }
}

export async function unitDates(page: Page, admin: Page) {
  const x = await sample(admin);
  const early = '2027-04-15', mid = '2027-04-16', last = '2027-04-26';
  await x.read();
  await x.maintain();
  x.allowAssignment();
  const fields = [...measure, 'inputAmount'];
  await x.grant('payroll.input.read', fields, []);
  await x.grant('payroll.input.submit', [], fields.slice(1));
  await x.grant('payroll.input.correct', [], fields);
  await startRule(page, x);
  await units(page).fill('DAY');
  const { result: initial } = await saveRule(page, x, ['DAY']);
  const from = page.getByLabel('拟生效日');
  const insert = async (date: string, unit: string, prior: Rule) => {
    await press(page, '返回计薪规则');
    await expect(page.getByLabel('查询业务日')).toHaveValue(day);
    const move = async (next: string, open = false) => {
      const permission = page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname.endsWith('/rules/maintenance-context') && url.searchParams.get('from') === next &&
          url.searchParams.get('definitionId') === x.definition.id &&
          url.searchParams.get('businessAt') === day && url.searchParams.get('action') === 'insert';
      });
      const covering = page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname === '/api/v1/payroll/rules' && url.searchParams.get('businessAt') === next &&
          url.searchParams.get('definitionId') === x.definition.id && r.request().method() === 'GET';
      });
      await from.fill(next);
      const permit = await permission;
      expect(permit.status()).toBe(200);
      expect(await permit.json()).toMatchObject({ allowed: true, programId: initial.id, expectedRevision: prior.revision });
      if (open) await press(page, '新增记录');
      const current = await covering;
      expect(current.status()).toBe(200);
      expect(await current.json()).toMatchObject([{ id: initial.id, revision: prior.revision,
        elements: [{ unit: date === last ? 'HOUR' : 'DAY' }] }]);
      await expect(units(page)).toBeEnabled();
    };
    await move(date, true);
    await expect(units(page)).toHaveValue('DAY');
    await units(page).fill(unit);
    if (date === last) {
      // The later date is covered by HOUR. Neither this change of date nor
      // returning to the intended date replaces the explicitly cleared draft.
      for (const next of ['2027-05-01', last]) {
        await move(next);
        await expect(units(page)).toHaveValue('');
      }
      await select(page, '来源组成项', basic(x));
    }
    const { result, command } = await write(page, '保存', 'rules');
    expect(command).toMatchObject({ id: initial.id, action: 'insert', from: date, expectedRevision: prior.revision });
    expect(command).not.toHaveProperty('sourceRevision');
    expect(result.previousRevision).toBe(prior.revision);
    for (const row of [result, command]) {
      expect(row.elements[0]).toMatchObject({ id: initial.elements[0].id, sourceComponentId: x.term.componentId });
      expect(row.elements[0].unit).toBe(unit || undefined);
    }
    await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    return result as Rule;
  };
  const middle = await insert(mid, 'HOUR', initial);
  const latest = await insert(last, '', middle);
  await payrollMenu(page, '一次计薪输入');
  const before = x.counts('once_input');
  for (const [date, unit, rule] of [[early, 'DAY', initial], [mid, 'HOUR', middle]] as const) {
    await press(page, '新建');
    await select(page, '所属期', month);
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === queryPath && r.request().postDataJSON().businessAt === date),
      page.getByLabel('业务日').fill(date),
    ]);
    expect(response.status()).toBe(200);
    expect(await response.json()).toMatchObject({ items: [{ elementId: initial.elements[0].id, units: [unit] }] });
    await select(page, target, '月薪原额');
    await select(page, '录入方式', '单价和数量');
    await page.getByLabel('单价').fill('25.50');
    await page.getByLabel('数量').fill('8');
    await select(page, '单位', unit === 'DAY' ? /^天$/ : /^「HOUR」$/);
    const saved = await write(page, '送交', 'inputs');
    expect(saved.command).toMatchObject({ target: { businessAt: date }, value: { rate: '25.50', units: '8', unit } });
    expect(saved.result).toMatchObject({ unitProgramId: initial.id, unitProgramRevision: rule.revision,
      target: { businessAt: date }, value: { rate: '25.5', units: '8', unit } });
    await expect(page.locator('#payroll-result')).toHaveText(saved.result.revision);
    const readRule = page.waitForResponse(r => new URL(r.url()).pathname ===
      '/api/v1/payroll/rules/' + rule.id + '/revisions/' + rule.revision);
    await checkRecordReturn(page, 'input-rule', rule.revision, '返回一次计薪输入', async () => {
      const record = await readRule;
      expect(record.status()).toBe(200);
      expect(await record.json()).toMatchObject({ id: rule.id, revision: rule.revision, elements: [{ unit }] });
      await expect(page.getByText(unit === 'DAY' ? '天（DAY）' : '「HOUR」', { exact: true })).toBeVisible();
    });
    await press(page, '返回');
    if (date === early) {
      await page.locator('#correct-' + saved.result.id).press('Enter');
      await expect(page.getByLabel('单价')).toHaveValue('25.5');
      await page.getByLabel('数量').fill('9');
      await expect(button(page, '送交更正')).toBeEnabled();
      const previews: Request[] = [];
      const record = (r: Request) => {
        if (new URL(r.url()).pathname !== queryPath || r.method() !== 'POST') return;
        const query = r.postDataJSON();
        if (query.businessAt === last && query.draft) previews.push(r);
      };
      page.on('request', record);
      const [offer] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === queryPath && r.request().postDataJSON().businessAt === last),
        page.getByLabel('业务日').fill(last),
      ]);
      expect(offer.status()).toBe(200);
      const { items } = await offer.json();
      expect(items).toMatchObject([{ elementId: initial.elements[0].id, availableForms: ['AMOUNT'] }]);
      expect(items[0].units ?? []).toEqual([]);
      await select(page, target, '月薪原额');
      await expect(page.getByText(/未送交的输入.*25\.5.*9/)).toBeVisible();
      await expect(page.getByLabel('金额（元）')).toHaveCount(0);
      await expect(button(page, '送交更正')).toBeDisabled();
      expect(previews).toHaveLength(0);
      await select(page, '录入方式', '金额');
      await expect(page.getByLabel('金额（元）')).toHaveValue('');
      await expect(page.getByText(/未送交的输入.*25\.5.*9/)).toHaveCount(0);
      await page.getByLabel('金额（元）').fill('120');
      const fixed = await write(page, '送交更正', 'revisions');
      page.off('request', record);
      expect(previews.length).toBeGreaterThan(0);
      for (const preview of previews) {
        const value = preview.postDataJSON().draft.value;
        expect(Object.keys(value).filter(key => key !== 'amount')).toEqual([]);
      }
      expect(previews.at(-1)!.postDataJSON().draft.value).toEqual({ amount: '120' });
      expect(fixed.command).toMatchObject({ expectedRevision: saved.result.revision, target: { businessAt: last } });
      expect(fixed.command.value).toEqual({ amount: '120' });
      expect(JSON.stringify(fixed.command)).not.toContain('unitProgram');
      await expect(page.locator('#payroll-result')).toHaveText(fixed.result.revision);
      await expect(page.locator('#input-rule')).toHaveCount(0);
      const path = '/api/v1/payroll/inputs/' + saved.result.id + '/revisions/';
      const corrected = await request(page, 'GET', path + fixed.result.revision);
      expect(corrected.status).toBe(200);
      for (const row of [fixed.result, corrected.body]) {
        expect(row).toMatchObject({ id: saved.result.id, revision: fixed.result.revision, target: { businessAt: last } });
        expect(row.value).toEqual({ amount: '120' });
        expect(row).not.toHaveProperty('unitProgramId');
        expect(row).not.toHaveProperty('unitProgramRevision');
      }
      const old = await request(page, 'GET', path + saved.result.revision);
      expect(old.status).toBe(200);
      expect(old.body).toMatchObject({ id: saved.result.id, revision: saved.result.revision, target: { businessAt: early },
        unitProgramId: initial.id, unitProgramRevision: initial.revision, value: { rate: '25.5', units: '8', unit: 'DAY' } });
      console.info('043 改金额与原单位', saved.result.revision, fixed.result.revision, initial.revision);
      await press(page, '返回');
    }
    console.info('043 按日单位', date, rule.revision, unit, saved.result.id, saved.result.revision, latest.revision);
  }
  expect(x.counts('once_input')).toEqual([before[0] + 2, before[1] + 3, before[2] + 3]);
}
