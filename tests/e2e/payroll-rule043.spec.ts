import { randomUUID } from 'node:crypto';
import type { Request, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { postAwardFixture } from './compensation214-support';
import { payrollMenu } from './payroll225-support';
import { database } from './community-list-support.mjs';
import { checkRecordReturn, button, day, nativeTab, focusTab, sample, saveBeforeOriginal, returnFromSaved, write } from './payroll043-support';
import { deniedCorrection, earlyReceipt, sameName } from './payroll-rule-rights043';
import { payrollCases, select } from './payroll043-cases';
import { calendarHistory, payerHistory } from './payroll-eligibility044';
import { definitionPages } from './payroll-paging043';
import { lookupReturn, parallelReceipts } from './payroll-pending043';

function savedFrom(revision: string) {
  expect(revision).toMatch(/^[a-f0-9-]{36}$/);
  return database()("select lower(effective)::text from payroll.calculation_program_revision where revision='" + revision + "'");
}

async function ruleConflict(page: Page, admin: Page) {
  const x = await sample(admin);
  const other = await x.define('B' + x.tag);
  const revoke = await x.read();
  await x.read(undefined, other.group);
  await x.maintain();
  const element = { id: randomUUID(), code: 'MEAL', name: '原餐补', method: 'FIXED', proration: 'NONE' };
  async function register(amount: string, before?: { id: string; revision: string }) {
    return x.register({ definitionId: x.definition.id, from: day,
      ...(before ? { action: 'correct', id: before.id, sourceRevision: before.revision, expectedRevision: before.revision }
        : { action: 'create' }), elements: [{ ...element, amount }] });
  }
  const initial = await register('120');
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  await button(page, '更正记录').press('Enter');
  const amount = page.getByLabel('固定金额');
  await amount.fill('123');
  const before = x.counts('calculation_program');
  let next!: { id: string; revision: string };
  await page.route('**/api/v1/payroll/rules', async route => {
    next = await register('125', initial);
    return route.continue();
  }, { times: 1 });
  await write(page, '保存', 'rules', 409);
  await expect(page.locator('[role=alert]:focus')).toBeVisible();
  await expect(page.getByText('规则已更新。请核对当前记录，取消编辑后重新办理。', { exact: true })).toBeVisible();
  await expect(page.getByText(/正在等待保存结果|本次维护暂不可办/)).toHaveCount(0);
  await expect(button(page, '取消编辑')).toBeEnabled();
  await expect(amount).toHaveValue('123');
  await expect(amount).toBeDisabled();
  await expect(button(page, '保存')).toHaveCount(0);
  await expect(page.getByText(initial.revision, { exact: false })).toBeVisible();
  await expect(page.getByText(next.revision, { exact: false })).toBeVisible();
  expect(x.counts('calculation_program')).toEqual([before[0], before[1] + 1, before[2] + 1]);
  await button(page, '取消编辑').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await expect(page.locator('#rules-title')).toBeFocused();
  await expect(button(page, '更正记录')).toBeEnabled();
  await expect(page.locator('#rules-title')).toBeFocused();
  await button(page, '更正记录').press('Enter');
  await expect(amount).toHaveValue('125');
  await amount.fill('127');
  const tab = await nativeTab(page);
  await focusTab(tab, page);
  const final = await register('128', next);
  const [latest] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/payroll/rules') && r.status() === 200),
    focusTab(page, tab),
  ]);
  expect((await latest.json())[0].revision).toBe(final.revision);
  await tab.close();
  await expect(page.getByText(final.revision, { exact: false })).toBeVisible();
  await expect(page.getByText(next.revision, { exact: false })).toBeVisible();
  await expect(amount).toHaveValue('127');
  await expect(amount).toBeDisabled();
  await expect(button(page, '保存')).toHaveCount(0);
  await button(page, '取消编辑').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await expect(page.locator('#rules-title')).toBeFocused();
  await expect(button(page, '更正记录')).toBeVisible();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('#rules-title')).toBeFocused();

  // Fetch the candidate list with the old rights. Deny the selected definition
  // before the list reaches the browser, then require a new authorized list.
  let unhold!: () => void, open!: () => void;
  const late = new Promise<void>(resolve => { unhold = resolve; });
  const submitRead = new Promise<void>(resolve => { open = resolve; });
  const heldLists: Request[] = [];
  async function releaseList(release: () => void) {
    // A second restricted list can arrive while the exact read is failing.
    // Match the actual held requests even when their URLs are identical.
    expect(heldLists.length).toBeGreaterThan(0);
    const delivered = heldLists.splice(0).map(request => page.waitForResponse(r => r.request() === request));
    release();
    for (const response of await Promise.all(delivered)) {
      expect((await response.json()).items).toContainEqual(expect.objectContaining({ definitionId: x.definition.id }));
    }
  }
  // Keep every read from this reload behind the same boundary, including
  // reads from a development remount. Later rechecks go straight to Go.
  const heldReads: Request[] = [];
  let fetching = 0;
  await page.route('**/payroll/rules**', route => route.continue());
  const holdList = async (route: Route) => {
    fetching++;
    const original = await route.fetch();
    expect(original.status()).toBe(200);
    expect((await original.json()).items).toContainEqual(expect.objectContaining({ definitionId: x.definition.id }));
    heldLists.push(route.request());
    fetching--;
    await late;
    await route.fulfill({ response: original });
  };
  const holdRead = async (route: Route) => {
    const query = new URL(route.request().url()).searchParams;
    expect(query.get('definitionId')).toBe(x.definition.id);
    expect(query.get('businessAt')).toBe(day);
    heldReads.push(route.request());
    await submitRead;
    await route.continue();
  };
  await page.route('**/rules/definitions?**', holdList);
  await page.route('**/payroll/rules?**', holdRead);
  try {
    await page.reload();
    await expect.poll(() => heldReads.length > 0 && heldLists.length > 0 && !fetching, { timeout: 12000 }).toBe(true);
    await revoke();
    await page.unroute('**/rules/definitions?**', holdList);
    await page.unroute('**/payroll/rules?**', holdRead);
    const denied = heldReads.map(request => page.waitForResponse(r => r.request() === request));
    const fresh = page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/rules/definitions'));
    open();
    for (const response of await Promise.all(denied)) expect(response.status()).toBe(404);
    const refreshed = await fresh;
    expect(refreshed.status()).toBe(200);
    const candidates = (await refreshed.json()).items;
    console.info('043 当前拒读', x.definition.id, 404, heldReads.length, '重取获权定义后放旧包', heldLists.length);
    expect(candidates).not.toContainEqual(expect.objectContaining({ definitionId: x.definition.id }));
    expect(candidates).toContainEqual(expect.objectContaining({ definitionId: other.definition.id }));
    await releaseList(unhold);
  } finally { open(); unhold(); }
  await page.waitForLoadState('networkidle');
  await expect(page.getByText('原餐补')).toHaveCount(0);
  await page.getByRole('combobox', { name: '选择工资定义' }).click();
  await expect(page.getByRole('option', { name: new RegExp(x.code, 'i') })).toHaveCount(0);
  await expect(page.getByRole('option', { name: new RegExp('B' + x.tag, 'i') })).toBeVisible();
  await page.keyboard.press('Escape');
  const removeOriginal = await x.read();
  await page.getByLabel('查询业务日').fill('2027-05-01');
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  await button(page, '更正记录').press('Enter');
  await expect(amount).toHaveValue('128');
  await amount.fill('131');
  // A later group extends the May rule's scope only. The April original
  // is still readable by the first group until its own read grant is removed.
  const background = await nativeTab(page);
  try {
    await focusTab(background, page);
    const later = await x.register({ definitionId: x.definition.id, action: 'insert',
      id: final.id, from: '2027-05-01', expectedRevision: final.revision, elements: [{ ...element, amount: '135' }] });
    await postAwardFixture(admin, 'payroll/groups', {
      code: 'GC' + x.tag, name: '后期薪资组' + x.tag, employerId: x.term.employerId, definitionId: x.definition.id,
      from: '2027-07-01', basis: 'CALENDAR', payDay: 10,
    });
    const counts = x.counts('calculation_program');
    const current = page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/payroll/rules') && r.status() === 404);
    const exact = () => page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/revisions/' + final.revision));
    const original = exact();
    await focusTab(page, background);
    await current;
    expect((await original).status()).toBe(200);
    await expect(page.getByText(/当前记录不可读/)).toBeVisible();
    await expect(amount).toHaveValue('131');
    await expect(amount).toBeDisabled();
    await expect(button(page, '保存')).toHaveCount(0);
    await expect(page.getByText(later.revision, { exact: false })).toHaveCount(0);
    await page.waitForLoadState('networkidle');
    await focusTab(background, page);
    // The definition is readable for May even though the current program
    // also covers a later group. Interrupt the exact read and retry it after
    // revocation, without another focus event to refresh the candidate list.
    let delayedList!: () => void, retry = false, oldList = false;
    const delayed = new Promise<void>(resolve => { delayedList = resolve; });
    await page.route('**/rules/definitions?**', async route => {
      const response = await route.fetch();
      const candidates = (await response.json()).items;
      if (candidates.some((d: { definitionId: string }) => d.definitionId === x.definition.id)) {
        heldLists.push(route.request());
        oldList = true;
        await delayed;
      }
      await route.fulfill({ response });
    });
    await page.route('**/rules/*/revisions/' + final.revision, async route => {
      if (retry) return route.continue();
      expect((await route.fetch()).status()).toBe(200);
      await route.abort('failed');
    });
    try {
      await focusTab(page, background);
      await expect.poll(() => oldList, { timeout: 12000 }).toBe(true);
      await expect(button(page, '重试')).toBeVisible();
      await removeOriginal();
      retry = true;
      const lost = exact();
      const updated = page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/rules/definitions'));
      await button(page, '重试').press('Enter');
      expect((await lost).status()).toBe(404);
      const fresh = (await (await updated).json()).items;
      console.info('043 精确拒读', final.revision, 404, '原页重试，待放旧候选');
      expect(fresh).not.toContainEqual(expect.objectContaining({ definitionId: x.definition.id }));
      expect(fresh).toContainEqual(expect.objectContaining({ definitionId: other.definition.id }));
      await releaseList(delayedList);
    } finally { delayedList(); }
    await page.waitForLoadState('networkidle');
    await expect(amount).toHaveCount(0);
    await expect(page.getByText(final.revision, { exact: false })).toHaveCount(0);
    await page.getByRole('combobox', { name: '选择工资定义' }).click();
    await expect(page.getByRole('option', { name: new RegExp(x.code, 'i') })).toHaveCount(0);
    await expect(page.getByRole('option', { name: new RegExp('B' + x.tag, 'i') })).toBeVisible();
    expect(x.counts('calculation_program')).toEqual(counts);
    const selected: string[] = [], reused: string[] = [];
    page.on('request', r => {
      const url = new URL(r.url());
      if (!url.pathname.includes('/payroll/rules')) return;
      if (url.searchParams.has('definitionId')) selected.push(url.searchParams.get('definitionId')!);
      if (url.pathname.includes('/revisions/') || url.searchParams.has('sourceRevision') ||
          r.method() === 'POST') reused.push(url.pathname);
    });
    await page.getByRole('option', { name: new RegExp('B' + x.tag, 'i') }).press('Enter');
    await expect(page.getByText('所选日没有生效的处理列表。')).toBeVisible();
    const [changedDay] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname.endsWith('/rules/definitions') && url.searchParams.get('businessAt') === '2027-05-02';
      }),
      page.getByLabel('查询业务日').fill('2027-05-02'),
    ]);
    expect(changedDay.status()).toBe(200);
    expect((await changedDay.json()).items).not.toContainEqual(expect.objectContaining({ definitionId: x.definition.id }));
    await expect(page).toHaveURL(url => url.searchParams.get('businessAt') === '2027-05-02' &&
      !['definition', 'program', 'revision', 'receipt'].some(key => url.searchParams.has(key)));
    await page.waitForLoadState('networkidle');
    expect(selected.length).toBeGreaterThan(0);
    for (const definition of selected) expect(definition).toBe(other.definition.id);
    expect(reused).toEqual([]);
    console.info('043 规则竞争', initial.revision, next.revision, final.revision, later.revision, selected.length);
  } finally { await background.close(); }
}

async function ruleIntervals(page: Page, admin: Page) {
  const x = await sample(admin);
  const cut = '2027-05-01';
  const left = { id: randomUUID(), code: 'FIRST', name: '班次原额', method: 'FIXED', amount: '100', proration: 'NONE' };
  const right = { id: randomUUID(), code: 'LAST', name: '附加补贴', method: 'FIXED', amount: '20', proration: 'NONE' };
  const initial = await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements: [left, right] });
  const later = await x.register({ definitionId: x.definition.id, action: 'insert', from: cut, id: initial.id,
    expectedRevision: initial.revision, elements: [right, left] });
  const corrected = await x.register({ definitionId: x.definition.id, action: 'correct', from: day, id: initial.id,
    sourceRevision: initial.revision, expectedRevision: later.revision, elements: [{ ...left, amount: '125' }, right] });
  await x.read();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  async function check(row: { revision: string; from: string; until?: string; elements: { code: string }[] },
    revision: string, from: string, until: string | undefined, order: string[]) {
    expect(row.revision).toBe(revision);
    expect(row.from).toBe(from);
    expect(row.until).toBe(until);
    expect(row.elements.map(e => e.code)).toEqual(order);
    await expect(page.getByText(revision, { exact: true })).toBeVisible();
    await expect(page.getByText(from + ' 起' + (until ? '，至 ' + until + ' 前' : ''), { exact: true })).toBeVisible();
    for (const [i, code] of order.entries()) {
      const section = page.locator('.object-detail-section').filter({
        has: page.getByRole('heading', { name: '处理列表 · 第 ' + (i + 1) + ' 项', exact: true }),
      });
      await expect(section.getByText(code + ' · 固定金额', { exact: true })).toBeVisible();
    }
    console.info('043 生效区间', revision, from, until ?? '无止日', order);
  }
  async function query(at: string) {
    await page.getByLabel('查询业务日').fill(at);
    const [result] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname.endsWith('/payroll/rules') && url.searchParams.get('definitionId') === x.definition.id &&
          url.searchParams.get('businessAt') === at;
      }),
      select(page, '选择工资定义', new RegExp(x.code, 'i')),
    ]);
    expect(result.status()).toBe(200);
    const items = await result.json();
    expect(items).toHaveLength(1);
    return items[0];
  }
  await check(await query(cut), later.revision, cut, undefined, ['LAST', 'FIRST']);
  await check(await query('2027-04-30'), corrected.revision, day, cut, ['FIRST', 'LAST']);
  await expect(page.getByText('125', { exact: true })).toBeVisible();
  for (const prior of [later, initial]) {
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/rules/' + initial.id + '/revisions/' + prior.revision)),
      page.getByRole('link', { name: '查看上一笔登记' }).press('Enter'),
    ]);
    expect(response.status()).toBe(200);
    const row = await response.json();
    if (prior === later) await check(row, later.revision, cut, undefined, ['LAST', 'FIRST']);
    else await check(row, initial.revision, day, cut, ['FIRST', 'LAST']);
  }
  await expect(page.getByText('100', { exact: true })).toBeVisible();
  await expect(page.getByText('125', { exact: true })).toHaveCount(0);
  await expect(button(page, '更正记录')).toHaveCount(0);
}

async function rules(page: Page, admin: Page) {
  const x = await sample(admin);
  const other = await x.define('B' + x.tag);
  const hidden = await x.define('C' + x.tag);
  const revokeRead = await x.read();
  await x.read(undefined, other.group);
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill('2026-10-01');
  await expect(page.getByText(/当日没有可选的工资定义/)).toBeVisible();
  const [unfiltered] = await Promise.all([
    page.waitForResponse(response => {
      const url = new URL(response.url());
      return url.pathname.endsWith('/payroll/rules/definitions') &&
        url.searchParams.get('businessAt') === day && !url.searchParams.get('search');
    }),
    page.getByLabel('查询业务日').fill(day),
  ]);
  expect(unfiltered.status()).toBe(200);
  const choices = await unfiltered.json();
  expect(choices.total).toBe(2);
  expect(choices.items.map((item: { definitionId: string }) => item.definitionId).sort())
    .toEqual([x.definition.id, other.definition.id].sort());
  await sameName(page, x, other.definition.id, hidden.definition.id);
  await page.getByRole('combobox', { name: '选择工资定义' }).click();
  await expect(page.getByRole('option', { name: new RegExp('常规月薪' + x.tag) })).toHaveCount(2);
  await page.getByRole('option', { name: new RegExp(x.code, 'i') }).press('Enter');
  await expect(page.getByText('所选日没有生效的处理列表。')).toBeVisible();
  await expect(page.getByLabel('拟生效日')).toHaveValue('1900-01-01');
  await page.getByLabel('拟生效日').fill(day);
  await expect(button(page, '新建')).toHaveCount(0);
  const revokeMaintain = await x.maintain();
  const effective = page.getByLabel('拟生效日');
  let release!: () => void, answered = false;
  const held = new Promise<void>(resolve => { release = resolve; });
  const preview = '**/rules/maintenance-context?**';
  await page.route(preview, async route => {
    const params = new URL(route.request().url()).searchParams;
    if (params.get('action') !== 'create' || params.has('from')) return route.continue();
    const initial = await route.fetch();
    expect((await initial.json()).defaultEffectiveDate).toBe('1900-01-01');
    answered = true;
    await held;
    await route.fulfill({ response: initial });
  });
  try {
    await page.reload();
    await expect.poll(() => answered, { timeout: 12000 }).toBe(true);
    await expect(effective).toBeDisabled();
    await expect(button(page, '新建')).toHaveCount(0);
  } finally { release(); }
  await expect(effective).toHaveValue('1900-01-01');
  await expect(effective).toBeEnabled();
  await page.unroute(preview);
  const [permission] = await Promise.all([
    page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname.endsWith('/maintenance-context') && url.searchParams.get('action') === 'create'
        && url.searchParams.get('from') === day;
    }),
    effective.fill(day),
  ]);
  expect((await permission.json()).allowed).toBe(true);
  await expect(effective).toHaveValue(day);
  await button(page, '新建').press('Enter');
  await expect(effective).toHaveValue(day);
  await page.getByLabel('项目编号').fill('MEAL');
  await page.getByLabel('项目名称').fill('合成餐补');
  await page.getByLabel('固定金额').fill('abc');
  const beforeInvalid = x.counts('calculation_program');
  await write(page, '保存', 'rules', 422);
  await expect(page.locator('[role=alert]:focus')).toBeVisible();
  await expect(page.getByLabel('项目名称')).toHaveValue('合成餐补');
  expect(x.counts('calculation_program')).toEqual(beforeInvalid);
  await page.getByLabel('固定金额').fill('100');
  const first = await write(page, '保存', 'rules');
  await expect(page.getByText(first.result.revision, { exact: true })).toBeFocused();
  expect(first.command).toMatchObject({ action: 'create', from: day, definitionId: x.definition.id });
  expect(first.result.from).toBe(day);
  expect(first.result.until).toBeUndefined();
  await expect(page.getByText(day + ' 起', { exact: true })).toBeVisible();
  expect(savedFrom(first.result.revision)).toBe(day);
  await expect(page.getByText(first.result.revision, { exact: true })).toBeVisible();
  await button(page, '返回计薪规则').press('Enter');
  await page.getByLabel('拟生效日').fill('2027-05-01');
  const opening = x.counts('calculation_program');
  await button(page, '新增记录').press('Enter');
  await expect(button(page, '保存')).toBeEnabled();
  expect(x.counts('calculation_program')).toEqual(opening);
  await page.getByLabel('固定金额').fill('110');
  const second = await write(page, '保存', 'rules');
  expect(second.command).toMatchObject({ action: 'insert', expectedRevision: first.result.revision });
  await expect(page.locator('#payroll-result')).toHaveText(second.result.revision);
  await expect(page.locator('#payroll-result')).toBeFocused();
  await button(page, '返回计薪规则').press('Enter');
  const interval = day + ' 起，至 2027-05-01 前';
  await expect(page.getByText(interval, { exact: true })).toBeVisible();
  await button(page, '更正记录').press('Enter');
  await expect(page.getByLabel('固定金额')).toHaveValue('100');
  await page.getByLabel('固定金额').fill('105');
  const selected = page.url();
  const corrected = await saveBeforeOriginal(page, 'rules');
  expect(corrected.command).toMatchObject({ action: 'correct', from: day, sourceRevision: first.result.revision, expectedRevision: second.result.revision });
  expect(corrected.result.until).toBe('2027-05-01');
  await expect(page.getByText(interval, { exact: true })).toBeVisible();
  const refusedWrite = await deniedCorrection(page, x, corrected.result.revision, 'maintain',
    () => returnFromSaved(page, selected), revokeMaintain);
  const refusedRead = await deniedCorrection(page, x, corrected.result.revision, 'read', () => page.reload(), revokeRead);
  expect(refusedRead).not.toBe(refusedWrite);
  await x.read();
  await page.reload();
  await button(page, '删除记录').press('Enter');
  const deleted = await write(page, '删除记录', 'rules');
  expect(deleted.command).toMatchObject({ action: 'delete', sourceRevision: corrected.result.revision });
  for (const write of [first, second, corrected, deleted]) expect(write.command).not.toHaveProperty('until');
  await expect(page.getByText(deleted.result.revision, { exact: true })).toBeVisible();
  await expect(page.getByText(interval, { exact: true })).toBeVisible();
  await page.getByRole('link', { name: '查看被删记录' }).press('Enter');
  await expect(page.getByText(corrected.result.revision, { exact: true })).toBeVisible();
  await expect(page.getByText(interval, { exact: true })).toBeVisible();
  await checkRecordReturn(page, 'prior-rule', second.result.revision, '返回计薪规则');
  await checkRecordReturn(page, 'prior-rule', second.result.revision);
  await button(page, '返回计薪规则').press('Enter');
  await expect(page.locator('#deleted-rule')).toBeFocused();
  await checkRecordReturn(page, 'deleted-rule', corrected.result.revision, '返回计薪规则');
}

async function recoverRule(page: Page, admin: Page) {
  const x = await sample(admin);
  const revokeRead = await x.read(), revokeMaintain = await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  await expect(page.getByLabel('拟生效日')).toHaveValue('1900-01-01');
  await button(page, '新建').press('Enter');
  await page.getByLabel('项目编号').fill('LOST');
  await page.getByLabel('项目名称').fill('回执核查');
  await page.getByLabel('固定金额').fill('120');
  const before = x.counts('calculation_program');
  let saved: { id: string; revision: string; elements: object[] } | undefined;
  let key = '';
  // Only the response is dropped. The request and the resulting revision are real.
  await page.route('**/api/v1/payroll/rules', async route => {
    const received = await route.fetch();
    expect(received.status()).toBe(200);
    expect(route.request().postDataJSON().from).toBe('1900-01-01');
    saved = await received.json();
    expect(savedFrom(saved!.revision)).toBe('1900-01-01');
    console.info('043 未改首建日期', saved!.id, saved!.revision);
    key = route.request().headers()['idempotency-key'];
    await route.abort('failed');
  }, { times: 1 });
  await button(page, '保存').press('Enter');
  const lookup = page.getByRole('link', { name: /查回待确认请求/ });
  await expect(lookup).toBeVisible();
  expect(saved).toBeDefined();
  await expect(lookup).toContainText(key);
  expect(x.counts('calculation_program')).toEqual(before.map(n => n + 1));
  await revokeRead();
  await revokeMaintain();
  await lookup.press('Enter');
  await expect(page.getByText(/该请求暂时无法查回/)).toBeVisible();
  await expect(page.getByText(saved!.revision)).toHaveCount(0);
  const next = await x.register({
    definitionId: x.definition.id, action: 'insert', from: '2027-05-01', id: saved!.id, expectedRevision: saved!.revision,
    elements: saved!.elements.map(element => ({ ...element, amount: '180' })),
  });
  const after = x.counts('calculation_program');
  await x.read();
  await button(page, '重新查回').press('Enter');
  await expect(page.getByText(saved!.revision, { exact: true })).toBeVisible();
  await expect(page.getByText('1900-01-01 起，至 2027-05-01 前', { exact: true })).toBeVisible();
  await expect(page.getByText(next.revision)).toHaveCount(0);
  expect(x.counts('calculation_program')).toEqual(after);
}

payrollCases([
  ['主体资格覆盖追溯删除与原件返回', payerHistory, 'focus'],
  ['日历排除保留与删除丢包查回', calendarHistory, 'focus'],
  ['规则定义分页中断恢复与键盘焦点', definitionPages],
  ['规则手录查回和保存返回本次入口', lookupReturn('rule')],
  ['计薪规则双页待查号', parallelReceipts('rule'), 'focus'],
  ['规则并发与迟到定义', ruleConflict, 'focus'],
  ['规则定义、登记头和撤权', rules],
  ['规则止日及原处理次序', ruleIntervals],
  ['规则丢包与首份回执', recoverRule],
  ['规则先查后到与异人同键', earlyReceipt],
]);
