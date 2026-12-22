import { randomUUID } from 'node:crypto';
import type { Request, Response, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { entry, december, january, postAwardFixture } from './compensation214-support';
import { payrollMenu, seedAward } from './payroll225-support';
import { button, checkLockedMenus, checkRecordReturn, day, focusTab, month, nativeTab, ruleClerk, sample, trialCount, write } from './payroll043-support';
import { database } from './community-list-support.mjs';

const rules = '/api/v1/payroll/rules';
const splitDates = { first: entry, mid: '2026-11-16', second: december, insert: january };
async function select(page: Page, label: string, name: RegExp | string) {
  await page.getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name }).press('Enter');
}

function component(name: string, id = randomUUID()) {
  return { id, code: 'ALW', name, nature: 'ALLOWANCE', method: 'FIXED', currency: 'CNY', unit: 'PER_MONTH',
    frequency: 'MONTH', precision: 2, entitlement: 'ASSIGNMENT', amount: '200' };
}

async function plan(admin: Page, code: string, name: string, effectiveDate = entry) {
  const original = component(name);
  const opened = await postAwardFixture(admin, 'compensation/plans', {
    action: 'CREATE', code, effectiveDate,
    changes: { name: '制度' + code, scope: { mode: 'ENTERPRISE' }, components: [original] },
  });
  return {
    id: original.id, label: new RegExp(code + ' · ALW · ' + name, 'i'),
    replace: (from: string) => postAwardFixture(admin, 'compensation/plans/' + opened.objectId, {
      action: 'ADD', effectiveDate: from, recordId: opened.recordId, expectedVersion: opened.sourceVersion,
      expectedRevision: opened.revision, changes: { components: [component('后继' + name)] },
    }),
  };
}

async function createFromMenu(page: Page, x: { login: string; code: string }, queryDay = day) {
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(queryDay);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  const from = page.getByLabel('拟生效日');
  await expect(from).toHaveValue('1900-01-01');
  await from.fill(queryDay);
  await button(page, '新建').press('Enter');
  await page.getByLabel('项目编号').fill('ADOPT');
  await page.getByLabel('项目名称').fill('按已核金额');
  await select(page, '期间分摊', '按工资日历');
  await select(page, '计价方式', '采用已核金额');
  await expect(page.getByRole('textbox', { name: /来源组成项/ })).toHaveCount(0);
  await expect(button(page, '保存')).toBeDisabled();
}

// Run first in a fresh profile to prove the empty case on both displays.
// Other shards can already have plans. In that case add a known option
// without changing anyone else's data and assert the populated control.
export async function sourceDirectory(page: Page, admin: Page) {
  await signIn(admin);
  const tag = randomUUID().slice(0, 7);
  const countries = await request(admin, 'GET', '/api/v1/country-regions?q=CN');
  const country = countries.body.items.find((item: { code: string }) => item.code === 'CN');
  const entity = await request(admin, 'POST', '/api/v1/legal-entities', {
    code: 'L' + tag, name: '计薪单位' + tag, countryRegionId: country.id, subjectType: 'legal_person',
    registrationType: '登记证', registrationNumber: 'T' + tag, establishingOrganization: '合成设立单位',
    operationType: 'CREATE', operationReason: 'NEW_LEGAL_ENTITY',
  }, randomUUID());
  expect(entity.status).toBe(201);
  const x = await ruleClerk(admin, { employerId: entity.body.legalEntityId }, tag);
  await x.read();
  await x.maintain();
  const plans = await request(admin, 'GET', '/api/v1/compensation/plans');
  expect(plans.status).toBe(200);
  expect(plans.body.total).toBeGreaterThanOrEqual(0);
  const known = plans.body.total === 0 ? undefined : await plan(admin, 'K' + tag, '目录津贴' + tag);
  const preview = (from: string | null) => page.waitForResponse(r => {
    const url = new URL(r.url());
    return url.pathname === rules + '/maintenance-context' && url.searchParams.get('definitionId') === x.definition.id
      && url.searchParams.get('businessAt') === day && url.searchParams.get('action') === 'create'
      && url.searchParams.get('from') === from;
  }, { timeout: 30000 });
  const [permission, defaults] = await Promise.all([preview(day), preview(null), createFromMenu(page, x)]);
  expect([defaults.status(), permission.status()]).toEqual([200, 200]);
  const initial = await defaults.json(), ready = await permission.json();
  expect(initial.allowed).toBe(false);
  expect(initial.defaultEffectiveDate).toBe('1900-01-01');
  expect(initial).not.toHaveProperty('sourceComponents');
  expect(ready.allowed).toBe(true);
  const source = page.getByRole('combobox', { name: '来源组成项' });
  const empty = page.getByText('本次没有可选的来源组成项', { exact: true });
  if (known) {
    expect(ready.sourceComponents).toContainEqual(expect.objectContaining({ id: known.id }));
    await expect(empty).toHaveCount(0);
    await source.click();
    await expect(page.getByRole('option', { name: known.label })).toHaveCount(1);
    await page.keyboard.press('Escape');
  } else {
    expect(ready.sourceComponents).toEqual([]);
    await expect(empty).toBeVisible();
    await expect(source).toHaveAttribute('aria-disabled', 'true');
  }
  await expect(button(page, '保存')).toBeDisabled();
  await select(page, '计价方式', '固定金额');
  await page.getByLabel('固定金额（元）').fill('200');
  await expect(empty).toHaveCount(0);
  const saved = await write(page, '保存', 'rules');
  expect(saved.command.elements[0]).not.toHaveProperty('sourceComponentId');
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  console.info('043 计划数与候选数', plans.body.total, ready.sourceComponents.length, saved.result.revision);
}

export function ruleSources(page: Page, admin: Page) {
  return timeline(page, admin, false);
}

export function splitSourceRights(page: Page, admin: Page) {
  return timeline(page, admin, true);
}

export async function sourceGap(page: Page, admin: Page) {
  const x = await sample(admin);
  const may = '2027-05-01', june = '2027-06-01';
  const late = await plan(admin, 'Y' + x.tag, '五月新增' + x.tag, may);
  const element = { id: randomUUID(), code: 'LATE', name: '五月原额', method: 'ADOPTED_AMOUNT',
    sourceComponentId: late.id, proration: 'CALENDAR', unit: 'DAY' };
  const definitionId = x.definition.id;
  const first = await x.register({ definitionId, action: 'create', from: may, elements: [element] });
  await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(may);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  await expect(page.getByText(late.id, { exact: true })).toBeVisible();
  const context = (r: Request) => {
    const url = new URL(r.url());
    return url.pathname === rules + '/maintenance-context' && url.searchParams.get('definitionId') === definitionId
      && url.searchParams.get('action') === 'insert' && url.searchParams.get('businessAt') === may
      && url.searchParams.get('from') === day;
  };
  const [preview] = await Promise.all([
    page.waitForResponse(r => context(r.request())), page.getByLabel('拟生效日').fill(day),
  ]);
  expect(preview.status()).toBe(200);
  const permit = await preview.json();
  expect(permit).toMatchObject({ allowed: true, programId: first.id, expectedRevision: first.revision });
  expect(permit.sourceComponents).toContainEqual(expect.objectContaining({ id: x.term.componentId, purpose: 'BASE_PAY' }));
  expect(permit.sourceComponents).not.toContainEqual(expect.objectContaining({ id: late.id }));
  const [gap] = await Promise.all([
    page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname === rules && url.searchParams.get('definitionId') === definitionId
        && url.searchParams.get('businessAt') === day;
    }),
    button(page, '新增记录').press('Enter'),
  ]);
  expect(gap.status()).toBe(200);
  expect(await gap.json()).toEqual([]);
  const unit = page.getByLabel('一次输入单位');
  await expect(unit).toHaveValue('DAY');
  await unit.fill('HOUR');
  await expect(page.getByText(/请重新选择本次适用的来源组成项/)).toBeVisible();
  await expect(button(page, '保存')).toBeDisabled();
  await page.getByRole('combobox', { name: '来源组成项' }).click();
  await expect(page.getByRole('option', { name: /沿用拟生效日原来源/ })).toHaveCount(0);
  await expect(page.getByRole('option', { name: late.label })).toHaveCount(0);
  await page.getByRole('option', { name: new RegExp(x.term.monthlyCode + ' · BASIC · ', 'i') }).press('Enter');
  const field = page.getByLabel('项目名称');
  await field.fill('拟补四月');
  const before = x.counts('calculation_program');
  // Advance the registration head without changing the query-day row.
  let head = '', rejected = false;
  const watch = (r: Response) => {
    if (new URL(r.url()).pathname === rules && r.request().method() === 'POST' && r.status() === 409) rejected = true;
  };
  await page.route('**' + rules, async route => {
    const after = await x.register({ definitionId, action: 'insert', id: first.id,
      expectedRevision: first.revision, from: june, elements: [element] });
    expect(after).toMatchObject({ id: first.id, from: june, previousRevision: first.revision });
    head = after.revision;
    await route.continue();
  }, { times: 1 });
  page.on('response', watch);
  try {
    const [refused, fresh] = await Promise.all([
      write(page, '保存', 'rules', 409), page.waitForRequest(r => rejected && context(r)),
    ]);
    expect(refused.command).toMatchObject({ action: 'insert', from: day, expectedRevision: first.revision });
    expect(refused.command).not.toHaveProperty('sourceRevision');
    expect(refused.command.elements[0].sourceComponentId).toBe(x.term.componentId);
    expect(refused.command.elements[0].unit).toBe('HOUR');
    const answer = await fresh.response();
    expect(answer?.status()).toBe(200);
    expect(head).not.toBe(first.revision);
    expect(await answer!.json()).toMatchObject({ allowed: true, expectedRevision: head });
    await expect(page.getByText(/规则已更新/)).toBeVisible();
    await expect(page.getByText(first.revision, { exact: false })).toBeVisible();
    await expect(field).toHaveValue('拟补四月');
    await expect(field).toBeDisabled();
    await expect(unit).toHaveValue('HOUR');
    await expect(unit).toBeDisabled();
    await expect(button(page, '保存')).toHaveCount(0);
    const after = x.counts('calculation_program');
    expect(after).toEqual([before[0], before[1] + 1, before[2] + 1]);
    console.info('043 拟日空档与后继冲突', first.revision, head, before.join('/'), after.join('/'));
  } finally { page.off('response', watch); }
}

export async function sourceIdentity(page: Page, admin: Page) {
  const x = await sample(admin);
  const id = x.term.componentId;
  const path = 'compensation/plans/' + x.term.planId;
  const plan = await request(admin, 'GET', '/api/v1/' + path + '/on-date?businessAt=' + day);
  expect(plan.status).toBe(200);
  await postAwardFixture(admin, path, {
    action: 'ADD', effectiveDate: '2027-04-16', recordId: plan.body.record.recordId,
    expectedRevision: plan.body.record.revision, expectedVersion: plan.body.sourceVersion,
    changes: { components: [component('后续个人待遇', id)] },
  });
  await x.read();
  await x.maintain();
  const source = page.getByRole('combobox', { name: '来源组成项' });
  const matches = page.getByRole('option', { name: new RegExp(x.term.monthlyCode + ' · (ALW|BASIC) · ', 'i') });
  const count = () => x.counts('calculation_program');
  const [response] = await Promise.all([
    page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname === rules + '/maintenance-context' && url.searchParams.get('action') === 'create'
        && url.searchParams.get('from') === day && url.searchParams.get('definitionId') === x.definition.id;
    }, { timeout: 30000 }),
    createFromMenu(page, x),
  ]);
  const items = (await response.json()).sourceComponents.filter((r: { id: string }) => r.id === id);
  const planCode = x.term.monthlyCode.toUpperCase();
  expect(items).toEqual([
    { id, planCode, code: 'ALW', name: '后续个人待遇', purpose: 'RECURRING_ALLOWANCE' },
    { id, planCode, code: 'BASIC', name: '基本工资', purpose: 'BASE_PAY' },
  ]);
  await source.click();
  await expect(matches).toHaveCount(1);
  await expect(matches).toContainText(/ALW · 后续个人待遇 · 周期津贴.*BASIC · 基本工资 · 基本工资/);
  await matches.press('Enter');
  await button(page, '添加项目').press('Enter');
  await page.getByLabel('项目编号').last().fill('MEAL');
  await page.getByLabel('项目名称').last().fill('另一项目');
  await page.getByLabel('固定金额（元）').fill('200');
  const first = await write(page, '保存', 'rules');
  const [original, other] = first.result.elements;
  expect(original.sourceComponentId).toBe(id);
  await expect(page.getByText(id, { exact: true })).toBeVisible();
  // A second plan now claims the same component. Only the original
  // element may keep it. A new element with the same code may not.
  await postAwardFixture(admin, 'compensation/plans', {
    action: 'CREATE', code: 'D' + x.tag, effectiveDate: day,
    changes: { name: '重号制度' + x.tag, scope: { mode: 'ENTERPRISE' }, components: [component('同号', id)] },
  });
  await button(page, '返回计薪规则').press('Enter');
  await button(page, '更正记录').press('Enter');
  await expect(source).toContainText('保留原来源 · ' + id);
  const before = count();
  await button(page, '下移').first().press('Enter');
  await expect(page.getByLabel('项目编号').last()).toHaveValue('ADOPT');
  await expect(source).toContainText('保留原来源 · ' + id);
  const saved = await write(page, '保存', 'rules');
  expect(saved.command.elements).toMatchObject([{ id: other.id }, { id: original.id, sourceComponentId: id }]);
  expect(saved.result.elements[1].sourceComponentId).toBe(id);
  const after = [before[0], before[1] + 1, before[2] + 1];
  expect(count()).toEqual(after);
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  await button(page, '返回计薪规则').press('Enter');
  await button(page, '更正记录').press('Enter');
  await expect(source).toContainText(id);
  await button(page, '移除项目').last().press('Enter');
  await button(page, '添加项目').press('Enter');
  await page.getByLabel('项目编号').last().fill('ADOPT');
  await page.getByLabel('项目名称').last().fill('按已核金额');
  await page.getByRole('combobox', { name: '计价方式' }).last().click();
  await page.getByRole('option', { name: '采用已核金额' }).press('Enter');
  await expect(source).not.toContainText(id);
  await expect(page.getByText(/原来源已不供新选/)).toHaveCount(0);
  await expect(button(page, '保存')).toBeDisabled();
  await source.click();
  await expect(page.getByRole('option', { name: new RegExp(planCode + ' · ALLOW · 岗位津贴') })).toBeVisible();
  await expect(matches).toHaveCount(0);
  await expect(page.getByRole('option', { name: new RegExp(id) })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await button(page, '取消编辑').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await expect(page.getByText(id, { exact: true })).toBeVisible();
  expect(count()).toEqual(after);
  console.info('043 同号双用途与重排', id, original.id, first.result.revision, saved.result.revision);
}

async function timeline(page: Page, admin: Page, split: boolean) {
  // Groups must already be effective on the real day the grants are issued.
  const { first: queryDay, mid, second: fromSecond, insert } = split ? splitDates
    : { first: day, mid: '2027-04-16', second: '2027-05-01', insert: '2027-06-01' };
  const x = await sample(admin);
  const name = '同名津贴' + x.tag;
  const early = await plan(admin, 'X' + x.tag, name), later = await plan(admin, 'Y' + x.tag, name);
  const future = split && await postAwardFixture(admin, 'payroll/groups', {
    code: 'F' + x.tag, name: '后段追加组' + x.tag, employerId: x.term.employerId, definitionId: x.definition.id,
    from: fromSecond, basis: 'CALENDAR', payDay: 10,
  });
  await x.read();
  await x.maintain();
  const revokeLater = future && await x.read(undefined, future);
  if (future) await x.grant('payroll.rule.maintain', [], ['payrollRule'], undefined, future);
  await createFromMenu(page, x, queryDay);
  const source = page.getByRole('combobox', { name: '来源组成项' });
  const from = page.getByLabel('拟生效日');
  await source.click();
  await expect(page.getByRole('option', { name: /同名津贴/ }).filter({ hasText: name })).toHaveCount(2);
  await page.getByRole('option', { name: early.label }).press('Enter');
  const unit = page.getByLabel('一次输入单位');
  await unit.fill('DAY');
  const first = await write(page, '保存', 'rules');
  expect(first.command.elements[0].sourceComponentId).toBe(early.id);
  expect(first.result.elements[0].unit).toBe('DAY');
  await expect(page.getByText(early.id, { exact: true })).toBeVisible();
  await button(page, '返回计薪规则').press('Enter');
  await from.fill(fromSecond);
  await button(page, '新增记录').press('Enter');
  await expect(source).toContainText(early.label);
  await select(page, '来源组成项', later.label);
  await expect(unit).toHaveValue('DAY');
  await unit.fill('HOUR');
  const second = await write(page, '保存', 'rules');
  expect(second.result.elements[0].unit).toBe('HOUR');
  expect(second.command.elements[0]).toMatchObject({ id: first.command.elements[0].id, sourceComponentId: later.id });
  await expect(page.getByText(later.id, { exact: true })).toBeVisible();
  await early.replace(insert);
  await later.replace(insert);
  await button(page, '返回计薪规则').press('Enter');
  await expect(page.getByText(early.id, { exact: true })).toBeVisible();

  // The template holds X, but Y covers the proposed date. Delay
  // the authorized earlier response until the later read has already succeeded.
  let release!: () => void, old: Request | undefined;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const path = '**' + rules + '?**';
  await page.route(path, async route => {
    const url = new URL(route.request().url());
    if (url.searchParams.get('businessAt') !== mid || old) return route.continue();
    const result = await route.fetch();
    expect((await result.json())[0].revision).toBe(first.result.revision);
    old = route.request();
    await gate;
    await route.fulfill({ response: result });
  });
  try {
    await from.fill(mid);
    await button(page, '新增记录').press('Enter');
    await expect.poll(() => !!old, { timeout: 12000 }).toBe(true);
    const [current] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname === rules && url.searchParams.get('businessAt') === insert
          && url.searchParams.get('definitionId') === x.definition.id;
      }),
      from.fill(insert),
    ]);
    const [row] = await current.json();
    expect(row.revision).toBe(second.result.revision);
    expect(row.elements[0].sourceComponentId).toBe(later.id);
    expect(row.elements[0].unit).toBe('HOUR');
    await expect(unit).toBeEnabled();
    await expect(unit).toHaveValue('DAY');
    await unit.fill('班  次');
    await expect(page.getByText(/原来源已不供新选/)).toBeVisible();
    await expect(button(page, '保存')).toBeDisabled();
    const delivered = page.waitForResponse(r => r.request() === old);
    release();
    const prior = await delivered;
    expect(prior.status()).toBe(200);
    expect(await prior.json()).toMatchObject([{ revision: first.result.revision, elements: [{ unit: 'DAY' }] }]);
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await expect(unit).toHaveValue('班  次');
    await source.click();
    await expect(page.getByRole('option', { name: early.label })).toHaveCount(0);
    await expect(page.getByRole('option', { name: new RegExp(early.id) })).toHaveCount(0);
    const retained = new RegExp('沿用拟生效日原来源.*' + later.id);
    await page.getByRole('option', { name: retained }).press('Enter');
    await expect(button(page, '保存')).toBeEnabled();
    await from.fill(mid);
    await expect(source).toBeVisible();
    await expect(button(page, '保存')).toBeDisabled();
    await select(page, '来源组成项', later.label);
    await from.fill(insert);
    await expect(page.getByText(/原来源已不供新选/)).toBeVisible();
    await expect(button(page, '保存')).toBeDisabled();
    await expect(source).not.toContainText(later.id);
    await select(page, '来源组成项', retained);
    if (future && revokeLater) {
      const count = x.counts('calculation_program');
      await checkLaterRead(page, x, first.result.revision, later.id, revokeLater, () => x.read(undefined, future));
      expect(x.counts('calculation_program')).toEqual(count);
      await expect(source).not.toContainText(later.id);
      await expect(button(page, '保存')).toBeDisabled();
      await select(page, '来源组成项', retained);
    }
    const actual = await write(page, '保存', 'rules');
    expect(actual.command).toMatchObject({ action: 'insert', from: insert, expectedRevision: second.result.revision });
    expect(actual.command).not.toHaveProperty('sourceRevision');
    for (const body of [actual.command, actual.result]) expect(body.elements[0].unit).toBe('班  次');
    expect(actual.command.elements[0]).toMatchObject({ id: first.command.elements[0].id, sourceComponentId: later.id });
    await expect(page.getByText(later.id, { exact: true })).toBeVisible();
    console.info('043 规则拟日保留', first.result.revision, second.result.revision, actual.result.revision, early.id, later.id);
  } finally {
    release();
    await page.unroute(path);
  }
}

export async function lockedSource(page: Page, admin: Page) {
  const x = await sample(admin);
  const active = await plan(admin, 'S' + x.tag, '规则原稿' + x.tag);
  await x.read();
  let revoke = await x.maintain();
  await createFromMenu(page, x);
  await select(page, '来源组成项', active.label);
  const first = await write(page, '保存', 'rules');
  expect(first.result.elements[0].sourceComponentId).toBe(active.id);
  await button(page, '返回计薪规则').press('Enter');
  await button(page, '更正记录').press('Enter');
  const name = page.getByLabel('项目名称');
  const method = page.getByRole('combobox', { name: '计价方式' });
  const source = page.getByRole('combobox', { name: '来源组成项' });
  const save = button(page, '保存');
  const list = page.getByRole('listbox');
  const before = x.counts('calculation_program');
  const writes: Request[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === rules) writes.push(r);
  });
  await name.fill('保持原稿');
  // Keep one real background tab for the entire scenario, including save.
  const background = await nativeTab(page);
  const updated = [before[0], before[1] + 1, before[2] + 1];
  let held: Route | undefined;
  const refocus = async (allowed: boolean) => {
    const [request] = await Promise.all([
      page.waitForRequest(r => {
        const url = new URL(r.url());
        return r.method() === 'GET' && url.pathname === rules + '/maintenance-context' &&
          url.searchParams.get('action') === 'correct' && url.searchParams.get('definitionId') === x.definition.id &&
          url.searchParams.get('sourceRevision') === first.result.revision;
      }),
      focusTab(page, background),
    ]);
    const permission = await request.response();
    expect(permission?.status()).toBe(200);
    expect(await permission!.json()).toMatchObject({ allowed });
  };
  try {
    await focusTab(background, page);
    await refocus(true);
    for (const field of [method, source]) {
      await expect(save).toBeEnabled();
      await field.press('Enter');
      await expect(list).toBeVisible();
      await focusTab(background, page);
      await revoke();
      await refocus(false);
      await expect(list).toHaveCount(0);
      await expect(source).toHaveCount(0);
      await expect(page.getByText('本次维护暂不可办，请核对日期及所选记录。', { exact: true })).toBeVisible();
      await expect(page.getByText(/正在等待保存结果|取消编辑后重新办理/)).toHaveCount(0);
      await expect(button(page, '取消编辑')).toBeEnabled();
      await expect(page.getByText(active.id, { exact: true })).toBeVisible();
      await checkLockedMenus(page, '#rule-command', '计价方式', '采用已核金额');
      await expect(name).toHaveValue('保持原稿');
      await expect(name).toBeDisabled();
      await expect(save).toHaveCount(0);
      await focusTab(background, page);
      revoke = await x.maintain();
      await refocus(true);
      await expect(name).toHaveValue('保持原稿');
      await expect(source).toContainText(active.label);
      await expect(save).toBeEnabled();
      expect(writes).toHaveLength(0);
      expect(x.counts('calculation_program')).toEqual(before);
    }
    // Pause the browser's own request before it reaches Go.
    await page.route('**' + rules, route => { held = route; }, { times: 1 });
    const [sent] = await Promise.all([
      page.waitForRequest(r => r.method() === 'POST' && new URL(r.url()).pathname === rules),
      save.press('Enter'),
    ]);
    await expect.poll(() => held?.request() === sent).toBe(true);
    const route = held!;
    await checkLockedMenus(page, '#rule-command', '计价方式', '采用已核金额');
    await checkLockedMenus(page, '#rule-command', '来源组成项', active.label);
    await expect(name).toHaveValue('保持原稿');
    await expect(name).toBeDisabled();
    await expect(save).toBeDisabled();
    expect(writes).toHaveLength(1);
    expect(x.counts('calculation_program')).toEqual(before);
    // Tab can leave the document when all controls are disabled. Establish
    // exclusive focus on this tab before checking the switch away from it.
    await focusTab(page, background);
    // Move away while the old revision is still current, and commit only
    // once the form has lost focus. On return its old permission has expired.
    await focusTab(background, page);
    console.info('043 待送已失焦', first.result.revision, before.join('/'));
    const actual = await route.fetch();
    expect(actual.status()).toBe(200);
    const committed = (await actual.json()).revision;
    expect(committed).toBeTruthy();
    expect(committed).not.toBe(first.result.revision);
    console.info('043 已写待回', first.result.revision, committed);
    // A late response to an earlier read cannot establish a new read on return.
    const [headRead, priorRead] = await Promise.all([
      page.waitForRequest(r => {
        const url = new URL(r.url());
        return r.method() === 'GET' && url.pathname === rules &&
          url.searchParams.get('definitionId') === x.definition.id && url.searchParams.get('businessAt') === day;
      }),
      page.waitForRequest(r => r.method() === 'GET' && new URL(r.url()).pathname ===
        rules + '/' + first.result.id + '/revisions/' + first.result.revision),
      focusTab(page, background),
    ]);
    const [head, prior] = await Promise.all([headRead.response(), priorRead.response()]);
    expect(head?.status()).toBe(200);
    expect(await head!.json()).toMatchObject([{ id: first.result.id, revision: committed }]);
    expect(prior?.status()).toBe(200);
    expect(await prior!.json()).toMatchObject({ id: first.result.id, revision: first.result.revision });
    await expect(page.getByText('正在等待保存结果，请勿重复办理。', { exact: true })).toBeVisible();
    await expect(page.getByText(/取消编辑后重新办理/)).toHaveCount(0);
    await expect(source).toHaveCount(0);
    await expect(page.getByText(active.id, { exact: true })).toBeVisible();
    await expect(name).toHaveValue('保持原稿');
    await expect(name).toBeDisabled();
    await expect(save).toHaveCount(0);
    await expect(button(page, '取消编辑')).toBeDisabled();
    await expect(page.locator('#rule-command :disabled:focus, #rule-command [aria-disabled=true]:focus')).toHaveCount(0);
    expect(writes).toHaveLength(1);
    expect(x.counts('calculation_program')).toEqual(updated);
    console.info('043 在途重读现头与原件', committed, first.result.revision, active.id, updated.join('/'));
    await route.fulfill({ response: actual });
    held = undefined;
    const response = await sent.response();
    expect(response?.status()).toBe(200);
    const saved = { result: await response!.json(), command: sent.postDataJSON() };
    expect(saved.result).toMatchObject({ id: first.result.id, revision: committed });
    // Keep the native tab pair stable until the foreground result has received focus.
    expect(saved.command).toMatchObject({ action: 'correct', sourceRevision: first.result.revision,
      expectedRevision: first.result.revision, elements: [{ name: '保持原稿', method: 'ADOPTED_AMOUNT', sourceComponentId: active.id }] });
    expect(saved.result.revision).not.toBe(first.result.revision);
    await expect(page.locator('#payroll-result')).toHaveText(saved.result.revision);
    await expect(page.locator('#payroll-result')).toBeFocused();
    await expect(page.getByText(/正在等待保存结果|取消编辑后重新办理/)).toHaveCount(0);
    await expect(page.getByText(active.id, { exact: true })).toBeVisible();
    expect(writes).toHaveLength(1);
    expect(x.counts('calculation_program')).toEqual(updated);
    console.info('043 已展开及保存中禁用', first.result.revision, saved.result.revision, active.id, writes.length);
  } finally {
    // Preserve the original failure even if the browser has already closed.
    await held?.abort().catch(() => {});
    await background.close();
  }
}

export async function expiredSource(page: Page, admin: Page) {
  const x = await sample(admin);
  const original = await plan(admin, 'L' + x.tag, '退出津贴' + x.tag);
  const active = await plan(admin, 'N' + x.tag, '后备津贴' + x.tag);
  const removeRead = await x.read();
  const removeMaintain = await x.maintain();
  await createFromMenu(page, x);
  await select(page, '来源组成项', original.label);
  const unit = page.getByLabel('一次输入单位');
  await unit.fill('DAY');
  const count = () => x.counts('calculation_program');
  const before = count();
  await original.replace(day);
  const [failed, permission] = await Promise.all([
    write(page, '保存', 'rules', 422),
    page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname === rules + '/maintenance-context' && url.searchParams.get('action') === 'create'
        && url.searchParams.get('from') === day;
    }),
  ]);
  expect(failed.command.elements[0].sourceComponentId).toBe(original.id);
  const next = await permission.json();
  expect(next.allowed).toBe(true);
  expect(next.sourceComponents).not.toContainEqual(expect.objectContaining({ id: original.id }));
  expect(next.sourceComponents).toContainEqual(expect.objectContaining({ id: active.id }));
  await expect(button(page, '保存')).toBeDisabled();
  await expect(page.getByLabel('项目编号')).toHaveValue('ADOPT');
  expect(count()).toEqual(before);
  await select(page, '来源组成项', active.label);
  const saved = await write(page, '保存', 'rules');
  expect(saved.result.elements[0].unit).toBe('DAY');
  await expect(page.getByText(active.id, { exact: true })).toBeVisible();
  const after = count();
  expect(after).toEqual(before.map(n => n + 1));
  const source = page.getByRole('combobox', { name: '来源组成项' });
  const field = page.getByLabel('项目名称');
  await button(page, '返回计薪规则').press('Enter');
  await button(page, '更正记录').press('Enter');
  await expect(source).toContainText(active.label);
  await field.fill('草稿仍可读');
  await expect(unit).toHaveValue('DAY');
  await unit.fill('HOUR');
  await removeMaintain();
  const deniedWrite = await write(page, '保存', 'rules', 403);
  expect(deniedWrite.command.elements[0].unit).toBe('HOUR');
  await expect(field).toHaveValue('草稿仍可读');
  await expect(field).toBeDisabled();
  await expect(unit).toHaveValue('HOUR');
  await expect(unit).toBeDisabled();
  await expect(page.getByText(active.id, { exact: true })).toBeVisible();
  await expect(source).toHaveCount(0);
  await expect(button(page, '保存')).toHaveCount(0);
  expect(count()).toEqual(after);
  await x.maintain();
  await page.reload();
  await button(page, '更正记录').press('Enter');
  await expect(source).toContainText(active.label);
  await field.fill('失权清稿');
  await expect(unit).toHaveValue('DAY');
  await unit.fill('保密草稿单位');
  const cleared = async () => {
    await expect(button(page, '取消编辑')).toHaveCount(0);
    await expect(page.getByLabel('查询业务日')).toBeVisible();
    await expect(source).toHaveCount(0);
    await expect(field).toHaveCount(0);
    await expect(unit).toHaveCount(0);
    await expect(page.getByText(/保密草稿单位|天（DAY）|「HOUR」/)).toHaveCount(0);
    await expect(page.getByText(active.id, { exact: true })).toHaveCount(0);
    await expect(page.getByText(saved.result.revision)).toHaveCount(0);
    await expect(button(page, '保存')).toHaveCount(0);
    expect(count()).toEqual(after);
  };
  const tab = await nativeTab(page);
  const path = '**' + rules + '?**';
  const current = (r: Request) => {
    const url = new URL(r.url());
    return r.method() === 'GET' && url.pathname === rules && url.searchParams.get('businessAt') === day &&
      url.searchParams.get('definitionId') === x.definition.id;
  };
  let old: Request | undefined, ready = false, release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  let refused = false;
  const denied = (r: Response) => {
    if (new URL(r.url()).pathname === rules && r.request().method() === 'POST' && r.status() === 403) refused = true;
  };
  page.on('response', denied);
  try {
    await focusTab(tab, page);
    await page.route(path, async route => {
      if (old || !current(route.request())) return route.continue();
      old = route.request();
      const response = await route.fetch();
      ready = true;
      await gate;
      await route.fulfill({ response });
    });
    await focusTab(page, tab);
    await expect.poll(() => ready).toBe(true);
    // A separate authorized refresh must still see the edited draft.
    await focusTab(tab, page);
    const [renewed] = await Promise.all([
      page.waitForResponse(r => current(r.request()) && r.request() !== old), focusTab(page, tab),
    ]);
    expect(await renewed.json()).toMatchObject([{ revision: saved.result.revision, elements: [{ unit: 'DAY' }] }]);
    await expect(unit).toHaveValue('保密草稿单位');
    await expect(button(page, '保存')).toBeEnabled();
    await removeRead();
    const [refusedRead, definition, exact] = await Promise.all([
      write(page, '保存', 'rules', 403),
      page.waitForRequest(r => refused && r.method() === 'GET' && new URL(r.url()).pathname === rules
        && new URL(r.url()).searchParams.get('definitionId') === x.definition.id),
      page.waitForRequest(r => refused && new URL(r.url()).pathname === rules + '/' + saved.result.id
        + '/revisions/' + saved.result.revision),
    ]);
    expect((await definition.response())?.status()).toBe(404);
    expect((await exact.response())?.status()).toBe(404);
    expect(refusedRead.command.elements[0].unit).toBe('保密草稿单位');
    await cleared();
    const delayed = page.waitForResponse(r => r.request() === old);
    release();
    const delivered = await delayed;
    expect(delivered.status()).toBe(200);
    expect(await delivered.json()).toMatchObject([{ revision: saved.result.revision,
      elements: [{ unit: 'DAY', sourceComponentId: active.id }] }]);
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await cleared();
  } finally {
    release();
    page.off('response', denied);
    await page.unroute(path);
    await tab.close();
  }
  console.info('043 退出来源与撤权', original.id, active.id, saved.result.revision, after.join('/'));
}

// Revoke only the second group while the first period remains readable.
async function checkLaterRead(page: Page, x: Awaited<ReturnType<typeof sample>>, firstRevision: string, restricted: string,
  revoke: () => Promise<unknown>, restore: () => Promise<unknown>) {
  const tab = await nativeTab(page);
  const preview = '**' + rules + '/maintenance-context?**';
  const held: Request[] = [];
  const writes: Request[] = [];
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const record = (r: Request) => {
    if (new URL(r.url()).pathname === rules && r.method() === 'POST') writes.push(r);
  };
  const isDate = (r: Response, date: string) => {
    const url = new URL(r.url());
    return url.pathname === rules && url.searchParams.get('businessAt') === date
      && url.searchParams.get('definitionId') === x.definition.id;
  };
  const hidden = async () => {
    await expect(page.getByText(restricted, { exact: false })).toHaveCount(0);
    await expect(page.getByRole('combobox', { name: '来源组成项' })).toHaveCount(0);
    await expect(button(page, '保存')).toHaveCount(0);
  };
  page.on('request', record);
  try {
    await focusTab(tab, page);
    await revoke();
    await page.route(preview, async route => {
      const url = new URL(route.request().url());
      if (url.searchParams.get('action') !== 'insert' || url.searchParams.get('from') !== splitDates.insert) return route.continue();
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      expect(await response.json()).toEqual({ allowed: false });
      held.push(route.request());
      await gate;
      await route.fulfill({ response });
    });
    const [current] = await Promise.all([
      page.waitForResponse(r => isDate(r, splitDates.first)), focusTab(page, tab),
    ]);
    expect((await current.json())[0].revision).toBe(firstRevision);
    await expect.poll(() => held.length).toBeGreaterThan(0);
    await expect(page.getByLabel('项目编号')).toHaveValue('ADOPT');
    await hidden();
    const denied = page.waitForResponse(r => held.includes(r.request()));
    release();
    expect((await denied).status()).toBe(200);
    await expect(page.getByText(/本次维护暂不可办/)).toBeVisible();
    await hidden();
    await page.unroute(preview);
    await focusTab(tab, page);
    await restore();
    const [renewed] = await Promise.all([
      page.waitForResponse(r => isDate(r, splitDates.insert)), focusTab(page, tab),
    ]);
    expect((await renewed.json())[0].elements[0].sourceComponentId).toBe(restricted);
    await expect(page.getByText(/原来源已不供新选/)).toBeVisible();
    expect(writes).toHaveLength(0);
    console.info('043 查询期仍可读、拟日撤读及恢复', firstRevision, restricted, current.status(), renewed.status(), writes.length);
  } finally {
    release();
    page.off('request', record);
    await page.unroute(preview);
    await tab.close();
  }
}

function checkCoverage(x: Awaited<ReturnType<typeof sample>>, revision: string, period: string, corrected: boolean) {
  const { instanceId, calendar, group, definition, term } = x;
  for (const id of [revision, instanceId, calendar.id, calendar.revision, group.id, definition.id, term.employerId]) {
    expect(id).toMatch(/^[0-9a-f-]{36}$/);
  }
  // Read both kinds of segments. Filtering out evidence for an earlier effect
  // would let a changed period or a duplicate accepted segment go unnoticed.
  const rows = database()(`select r.applies::text, r.calendar_id, r.calendar_revision,
      a.period::text, a.group_id, a.payer_id, a.definition_id, a.prior_effect_calendar_revision
    from payroll.once_input_revision r join payroll.once_input_attribution a
      on a.instance_id=r.instance_id and a.input_revision=r.revision
    where r.instance_id='${instanceId}' and r.revision='${revision}'
    order by a.position`).split('\n');
  const facts = [period, calendar.id, calendar.revision, period, group.id, term.employerId, definition.id, ''].join('|');
  expect(rows).toEqual(corrected ? [facts, facts + calendar.revision] : [facts]);
  console.info('043 覆盖受理与旧作用', revision, calendar.id, calendar.revision, group.id, period, corrected ? '1/1' : '1/0');
}

// The selected award spans 16–25 April. A transfer before that span must
// not prevent a quantity-only change. A transfer within it changes the target.
export async function overridePeriod(page: Page, admin: Page) {
  const x = await sample(admin, { initialAmount: '6000' });
  const { assignment, planId, componentId } = x.term;
  const from = '2027-04-16', until = '2027-04-26', businessAt = '2027-04-20';
  const { award } = await seedAward(admin, assignment, planId, from, '8000', 'ADJUST');
  await seedAward(admin, assignment, planId, until, '9000', 'ADJUST');
  const key = 'award/' + award.awardId;
  const element = { id: randomUUID(), code: 'WAGE', name: '月中覆盖基本工资', method: 'ADOPTED_AMOUNT',
    unit: 'DAY', proration: 'CALENDAR', sourceComponentId: componentId };
  await x.register({ action: 'create', definitionId: x.definition.id, from: day, elements: [element] });
  x.allowAssignment();
  const readAll = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputRate', 'quantity', 'inputUnit'], []);
  const submit = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputRate', 'quantity', 'inputUnit']);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(businessAt);
  await select(page, '计薪指令', '覆盖');
  await select(page, '任职、工资日历与项目', element.name);
  await select(page, '覆盖对象', key);
  await page.getByLabel('单价').fill('25.50');
  await page.getByLabel('数量').fill('8');
  await select(page, '单位', /^天$/);
  const before = x.counts('once_input');
  const { result: first, command } = await write(page, '送交', 'inputs');
  expect(command).toMatchObject({ overrideTarget: key, value: { rate: '25.50', units: '8', unit: 'DAY' } });
  expect(first).toMatchObject({ overrideTarget: key, value: { rate: '25.5', units: '8', unit: 'DAY' } });
  await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
  expect(x.counts('once_input')).toEqual(before.map(n => n + 1));

  const db = database();
  const scope = (revision: string) =>
    checkCoverage(x, revision, '[2027-04-16,2027-04-26)', revision !== first.revision);
  const trial = async (gross: string) => {
    const result = await postAwardFixture(admin, 'payroll/assignments/' + assignment + '/trials', { periodId: x.calendar.periodId });
    expect(result.gross).toBe(gross);
    return result.id;
  };
  scope(first.revision);
  const prior = await trial('4704.00');
  const other = await postAwardFixture(admin, 'payroll/groups', {
    code: 'H' + x.code, name: '调组对照' + x.tag, employerId: x.term.employerId, definitionId: x.definition.id,
    from: entry, basis: 'CALENDAR', payDay: 10,
  });
  await postAwardFixture(admin, 'payroll/member-calendars', { groupId: other.id, month, payDate: '' });
  let expectedVersion = x.membership.revision;
  async function transfer(date: string, groupId: string) {
    const next = await postAwardFixture(admin, 'payroll/assignments/' + assignment + '/membership', {
      from: date, correct: true, expectedVersion, shares: [{ groupId, percent: '100' }],
    });
    expectedVersion = next.revision;
  }
  await transfer('2027-04-03', other.id);
  await transfer('2027-04-10', x.group.id);
  await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'quantity'], []);
  await x.grant('payroll.input.correct', [], ['quantity']);
  await submit();
  await readAll();
  await button(page, '返回').press('Enter');
  const revisions = '/api/v1/payroll/inputs/' + first.id + '/revisions';
  const edit = async (revision: string, units: string) => {
    const [opened] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === revisions + '/' + revision),
      page.locator('#correct-' + first.id).press('Enter'),
    ]);
    expect(opened.status()).toBe(200);
    const original = await opened.json();
    expect(original.value).toEqual({ units });
    expect(original.overrideTarget).toBe(key);
    await expect(page.getByRole('combobox', { name: '覆盖对象' })).toHaveText(key);
    await expect(page.getByLabel('数量')).toHaveValue(units);
    await expect(page.getByLabel('单价')).toHaveCount(0);
    await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
    await expect(page.getByText(new RegExp(units + ' 天'))).toHaveCount(0);
    await expect(page.getByText(/25\.5/)).toHaveCount(0);
  };
  await edit(first.revision, '8');
  const [response] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/inputs/target-query') &&
      r.request().postDataJSON().draft?.value?.units === '9'),
    page.getByLabel('数量').fill('9'),
  ]);
  expect(response.status()).toBe(200);
  expect(response.request().postDataJSON().draft).toEqual({ overrideTarget: key, value: { units: '9' } });
  const eligible = (await response.json()).items.find((v: { elementId: string }) => v.elementId === element.id);
  expect(eligible.changedFields).toEqual(['quantity']);
  expect(eligible.units).toBeUndefined();
  const { result: saved, command: correction } = await write(page, '送交更正', revisions.slice(1));
  expect(correction.expectedRevision).toBe(first.revision);
  expect(correction.overrideTarget).toBe(key);
  expect(correction.value).toEqual({ units: '9' });
  expect(saved.value).toEqual({ units: '9' });
  await expect(page.getByText(saved.revision, { exact: true })).toBeVisible();
  scope(saved.revision);
  const after = before.map((n, index) => n + (index ? 2 : 1));
  expect(x.counts('once_input')).toEqual(after);
  const latest = await trial('4729.50');
  expect(latest).not.toBe(prior);

  await button(page, '返回').press('Enter');
  await edit(saved.revision, '9');
  const [ready] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/inputs/target-query') &&
      r.request().postDataJSON().expectedRevision === saved.revision &&
      r.request().postDataJSON().draft?.value?.units === '10'),
    page.getByLabel('数量').fill('10'),
  ]);
  expect(ready.status()).toBe(200);
  const selected = (await ready.json()).items.find((v: { elementId: string }) => v.elementId === element.id);
  expect(selected.changedFields).toEqual(['quantity']);
  await expect(button(page, '送交更正')).toBeEnabled();
  const savedCounts = () => [...x.counts('once_input'),
    Number(db("select count(*) from payroll.once_input_attribution where instance_id='" + x.instanceId + "'"))];
  const unchanged = savedCounts();
  await transfer('2027-04-17', other.id);
  await transfer('2027-04-19', x.group.id);
  const next = { ...correction, expectedRevision: saved.revision, value: { units: '10' } };
  const stale = await write(page, '送交更正', revisions.slice(1), 403);
  expect(stale.command).toEqual(next);
  expect(stale.result.code).toBe('M10_FORBIDDEN');
  expect(savedCounts()).toEqual(unchanged);
  await expect(button(page, '送交更正')).toHaveCount(0);
  await button(page, '取消').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await page.goto('/');
  const [reopened] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === '/api/v1/payroll/inputs'),
    payrollMenu(page, '一次计薪输入'),
  ]);
  expect(reopened.status()).toBe(200);
  const current = (await reopened.json()).items.find((r: { id: string }) => r.id === first.id);
  const quantityOnly = (row: { value: object }, revision: string, units: string) => {
    expect(row).toMatchObject({ id: first.id, revision, target: correction.target, directive: 'OVERRIDE', overrideTarget: key });
    expect(row.value).toEqual({ units });
    expect(row).not.toHaveProperty('unitProgramId');
    expect(row).not.toHaveProperty('unitProgramRevision');
  };
  quantityOnly(current, saved.revision, '9');
  expect(current.actions ?? []).not.toContain('correct');
  const opener = page.locator('#original-' + first.id);
  await expect(opener).toBeVisible();
  await expect(opener).toContainText(businessAt + ' · 覆盖 · 9 · ' + first.id);
  await expect(opener).not.toContainText(/单价|25\.5|单位|天|DAY/);
  await expect(page.locator('#correct-' + first.id)).toHaveCount(0);
  await expect(page.getByLabel('数量')).toHaveCount(0);
  const noDraft = await request(page, 'POST', '/api/v1/payroll/inputs/target-query', {
    periodId: x.calendar.periodId, businessAt, inputId: first.id, expectedRevision: saved.revision, directive: 'OVERRIDE',
  });
  expect(noDraft.status).toBe(200);
  const restricted = noDraft.body.items.find((v: { elementId: string }) => v.elementId === element.id);
  const unavailable = await request(page, 'POST', '/api/v1/payroll/inputs/target-query', {
    periodId: x.calendar.periodId, businessAt, inputId: first.id, expectedRevision: saved.revision,
    directive: 'OVERRIDE', draft: { overrideTarget: key, value: { units: '10' } },
  });
  expect(unavailable.status).toBe(200);
  const refused = unavailable.body.items.find((v: { elementId: string }) => v.elementId === element.id);
  for (const offer of [restricted, refused]) {
    expect(offer).toMatchObject({ assignmentId: assignment, calendarId: x.calendar.id, businessAt, directives: [] });
    for (const field of ['changedFields', 'availableForms', 'valueForms', 'units', 'unitProgramId', 'unitProgramRevision']) {
      expect(offer).not.toHaveProperty(field);
    }
  }
  expect(x.counts('once_input')).toEqual(after);
  const deniedKey = randomUUID();
  const denied = await request(page, 'POST', revisions, next, deniedKey);
  expect(denied.status).toBe(403);
  expect(denied.body.code).toBe('M10_FORBIDDEN');
  expect(savedCounts()).toEqual(unchanged);
  console.info('043 期内转出转回', first.id, saved.revision, stale.key, deniedKey, denied.status, unchanged.join('/'));
  expect(x.counts('once_input')).toEqual(after);
  for (const [revision, units] of [[first.revision, '8'], [saved.revision, '9']]) {
    const original = await request(page, 'GET', revisions + '/' + revision);
    expect(original.status).toBe(200);
    quantityOnly(original.body, revision, units);
    scope(revision);
  }
  console.info('043 月中核定覆盖', award.awardId, first.revision, saved.revision, prior, latest, after.join('/'));
}

// Correct the span on the accepted input. A later change to the price
// schedule must not turn that correction into a new, month-long override.
export async function joinedPeriod(page: Page, admin: Page) {
  const from = '2027-04-16', businessAt = '2027-04-20';
  const x = await sample(admin, { membershipFrom: from });
  const definitionId = x.definition.id;
  const item = { id: randomUUID(), code: 'HALF', name: '原后半月固定额', method: 'FIXED',
    amount: '100', unit: 'DAY', proration: 'CALENDAR' };
  const earlier = await x.register({ definitionId, action: 'create', from: day, elements: [item] });
  const later = await x.register({ definitionId, action: 'insert', from, id: earlier.id,
    expectedRevision: earlier.revision, elements: [{ ...item, unit: 'HOUR', amount: '120' }] });
  const base = earlier.id + '/' + item.id + '/', half = base + from, whole = base + day;
  const target = { businessAt, periodId: x.calendar.periodId, calendarId: x.calendar.id,
    assignmentId: x.term.assignment, elementId: item.id };
  const path = '/api/v1/payroll/inputs';
  x.allowAssignment();
  await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await x.grant('payroll.input.correct', [], ['inputAmount']);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(businessAt);
  await select(page, '计薪指令', '覆盖');
  await select(page, '任职、工资日历与项目', item.name);
  await select(page, '覆盖对象', half);
  const amount = page.getByLabel('金额（元）');
  await amount.fill('80');
  const { result: old, key } = await write(page, '送交', 'inputs');
  const original = { id: old.id, revision: old.revision, target, overrideTarget: half,
    directive: 'OVERRIDE', value: { amount: '80' } };
  expect(old).toMatchObject(original);
  const result = page.locator('#payroll-result');
  await expect(result).toHaveText(old.revision);
  const joined = await x.register({ definitionId, action: 'correct', id: earlier.id, from,
    sourceRevision: later.revision, expectedRevision: later.revision, elements: [{ ...item, unit: 'HOUR' }] });
  expect(joined).toMatchObject({ previousRevision: later.revision, elements: [{ id: item.id, amount: '100', unit: 'HOUR' }] });
  const before = x.counts('once_input');
  await button(page, '返回').press('Enter');
  const options = (price?: string) => page.waitForResponse(r => {
    if (new URL(r.url()).pathname !== path + '/target-query') return false;
    const q = r.request().postDataJSON();
    return q.inputId === old.id && q.expectedRevision === old.revision && q.businessAt === businessAt &&
      q.directive === 'OVERRIDE' && (price ? q.draft?.value?.amount === price : !q.draft);
  });
  const [listing] = await Promise.all([options(), page.locator('#correct-' + old.id).press('Enter')]);
  expect(listing.status()).toBe(200);
  expect(await listing.json()).toMatchObject({ total: 1, items: [{ ...target, overrideTargets: [half] }] });
  await expect(amount).toHaveValue('80');
  const coverage = page.getByRole('combobox', { name: '覆盖对象' });
  await expect(coverage).toHaveText(half);
  await coverage.click();
  await expect(page.getByRole('option')).toHaveCount(1);
  await expect(page.getByRole('option')).toHaveText(half);
  await page.keyboard.press('Escape');
  const [preview] = await Promise.all([options('70'), amount.fill('70')]);
  expect(preview.request().postDataJSON().draft).toEqual({ overrideTarget: half, value: { amount: '70' } });
  expect(preview.status()).toBe(200);
  expect(await preview.json()).toMatchObject({ total: 1, items: [{ ...target, overrideTargets: [half],
    changedFields: ['inputAmount'], directives: ['OVERRIDE'], valueForms: ['AMOUNT'] }] });
  const data = { target, directive: 'OVERRIDE', expectedRevision: old.revision, value: { amount: '70' } };
  const expanded = await request(page, 'POST', path + '/' + old.id + '/revisions',
    { ...data, overrideTarget: whole }, randomUUID());
  expect(expanded.status).toBe(409);
  expect(x.counts('once_input')).toEqual(before);
  const saved = await write(page, '送交更正', path.slice(1) + '/' + old.id + '/revisions');
  expect(saved.command).toEqual({ ...data, overrideTarget: half });
  const next = saved.result;
  expect(next).toMatchObject({ ...original, previousRevision: old.revision, revision: next.revision, value: { amount: '70' } });
  expect(next.revision).not.toBe(old.revision);
  await expect(result).toHaveText(next.revision);
  await expect(page.getByText(half, { exact: true })).toBeVisible();
  for (const row of [old, next]) {
    const exact = await request(page, 'GET', path + '/' + row.id + '/revisions/' + row.revision);
    expect(exact.status).toBe(200);
    expect(exact.body).toMatchObject({ ...original, revision: row.revision, value: row.value });
    checkCoverage(x, row.revision, '[2027-04-16,2027-05-01)', row === next);
  }
  await button(page, '返回').press('Enter');
  await page.getByText('凭请求号查回', { exact: true }).press('Enter');
  await page.getByRole('textbox', { name: '请求号' }).fill(key);
  const [receipt] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === path + '/receipts/submit/' + key),
    button(page, '查回').press('Enter'),
  ]);
  expect(receipt.status()).toBe(200);
  expect(await receipt.json()).toMatchObject(original);
  await expect(result).toHaveText(old.revision);
  await expect(page.getByText(half, { exact: true })).toBeVisible();
  await expect(page.getByText(/覆盖 · 80 元/)).toBeVisible();
  await checkRecordReturn(page, 'current-input', next.revision, '返回', async () => {
    await expect(page.getByText(half, { exact: true })).toBeVisible();
    await expect(page.getByText(/覆盖 · 70 元/)).toBeVisible();
  });
  await expect(result).toHaveText(old.revision);
  const after = x.counts('once_input');
  expect(after).toEqual([before[0], before[1] + 1, before[2] + 1]);
  console.info('043 合段原位改额', later.revision, joined.revision, half, old.id, old.revision, next.revision,
    expanded.status, before.join('/'), after.join('/'));
}

// A single rule edit adds a new fixed item on the first membership day.
// The existing item still spans the previous day without membership.
export async function ordinaryPeriod(page: Page, admin: Page) {
  const from = '2027-04-16', earlier = '2027-04-15', businessAt = '2027-04-20';
  const x = await sample(admin, { membershipFrom: from });
  const prior = { id: randomUUID(), code: 'PRIOR', name: '前日固定额', method: 'FIXED', amount: '100', proration: 'NONE' };
  const added = { ...prior, id: randomUUID(), code: 'NEW', name: '月中固定额' };
  const definitionId = x.definition.id;
  const rule = await x.register({ action: 'create', definitionId, from: earlier, elements: [prior] });
  const current = await x.register({ action: 'insert', id: rule.id, definitionId, from,
    expectedRevision: rule.revision, elements: [prior, added] });
  expect(current).toMatchObject({ id: rule.id, previousRevision: rule.revision, from });
  x.allowAssignment();
  await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  const path = '/api/v1/payroll/inputs';
  const common = { periodId: x.calendar.periodId, businessAt, assignmentId: x.term.assignment, calendarId: x.calendar.id };
  const target = { ...common, elementId: added.id };
  const before = x.counts('once_input');
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(businessAt);
  const [choices] = await Promise.all([
    page.waitForResponse(r => {
      if (new URL(r.url()).pathname !== path + '/target-query') return false;
      const q = r.request().postDataJSON();
      return q.periodId === common.periodId && q.businessAt === businessAt && q.directive === 'OVERRIDE';
    }),
    select(page, '计薪指令', '覆盖'),
  ]);
  expect(choices.status()).toBe(200);
  const key = rule.id + '/' + added.id + '/' + from;
  expect(await choices.json()).toMatchObject({ total: 1, items: [{ ...target, overrideTargets: [key] }] });
  await page.getByRole('combobox', { name: '任职、工资日历与项目' }).click();
  await expect(page.getByRole('option')).toHaveCount(1);
  await page.getByRole('option', { name: new RegExp(added.name) }).press('Enter');
  await page.getByLabel('金额（元）').fill('120');
  await expect(button(page, '送交')).toBeDisabled();
  await select(page, '覆盖对象', key);
  const attempt = randomUUID();
  const db = database();
  expect(x.instanceId).toMatch(/^[0-9a-f-]{36}$/);
  const scopeRows = () => Number(db(
    "select count(*) from payroll.once_input_attribution where instance_id='" + x.instanceId + "'"));
  const accepted = scopeRows();
  const rejected = await request(page, 'POST', path, {
    entryKey: randomUUID(), target: { ...common, elementId: prior.id }, directive: 'OVERRIDE',
    overrideTarget: rule.id + '/' + prior.id + '/' + earlier, value: { amount: '120' },
  }, attempt);
  expect(rejected.status).toBe(409);
  // This clerk has no authority to see the missing membership date.
  expect(rejected.body).toEqual({ code: 'M10_CONFLICT', message: '计薪归属待核，请核对后重试' });
  const absent = await request(page, 'GET', path + '/receipts/submit/' + attempt);
  expect(absent.status).toBe(404);
  expect(scopeRows()).toBe(accepted);
  expect(x.counts('once_input')).toEqual(before);
  console.info('043 普通覆盖归属待核', attempt, rejected.status, rejected.body.code, absent.status,
    [...before, accepted].join('/'));
  const { command, result } = await write(page, '送交', 'inputs');
  const sent = { target, directive: 'OVERRIDE', overrideTarget: key, value: { amount: '120' } };
  expect(command).toMatchObject(sent);
  expect(result).toMatchObject(sent);
  await expect(page.getByText(result.revision, { exact: true })).toBeVisible();
  await expect(page.getByText(key, { exact: true })).toBeVisible();
  const original = await request(page, 'GET', path + '/' + result.id + '/revisions/' + result.revision);
  expect(original.status).toBe(200);
  expect(original.body).toMatchObject({ ...sent, id: result.id, revision: result.revision });
  checkCoverage(x, result.revision, '[2027-04-16,2027-05-01)', false);
  expect(scopeRows()).toBe(accepted + 1);
  expect(trialCount(common.assignmentId)).toBe(0);
  const trial = await request(admin, 'POST', '/api/v1/payroll/assignments/' + common.assignmentId + '/trials',
    { periodId: common.periodId }, randomUUID());
  expect(trial.status).toBe(409);
  // A separate, authorized administrator is calculating the entire period.
  expect(trial.body.message).toBe(day + ' 起缺少任职计薪归属');
  expect(trialCount(common.assignmentId)).toBe(0);
  const after = x.counts('once_input');
  expect(after).toEqual(before.map(n => n + 1));
  console.info('043 月中普通覆盖', rule.revision, current.revision, key, result.id, result.revision,
    rejected.status, rejected.body.message, original.status, trial.status, trial.body.message, before.join('/'), after.join('/'));
}

// A filter and a page turn may hide a valid target. A repeat of the exact
// query that no longer returns that target must invalidate the choice.
export async function overrideOptions(page: Page, admin: Page) {
  const x = await sample(admin);
  const adopted = { id: randomUUID(), code: 'ORIG', name: '按已核原额', method: 'ADOPTED_AMOUNT',
    proration: 'CALENDAR', sourceComponentId: x.term.componentId };
  const others = Array.from({ length: 20 }, (_, index) => ({
    id: randomUUID(), code: 'MORE' + index, name: '其他项目' + index, method: 'FIXED', amount: '1', proration: 'NONE',
  }));
  const base = { definitionId: x.definition.id, from: day };
  const first = await x.register({ ...base, action: 'create', elements: [adopted, ...others] });
  const correct = (revision: string, keep: boolean) => x.register({ ...base, id: first.id, action: 'correct',
    sourceRevision: revision, expectedRevision: revision, elements: keep ? [adopted, ...others] : others });
  await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await x.grant('payroll.input.correct', [], ['inputAmount']);
  await x.grant('payroll.input.withdraw', [], []);
  await signIn(page, x.login);
  const before = x.counts('once_input');
  // Holding the input actions alone does not make the assignment discoverable.
  const periods = async (open: () => Promise<unknown>) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/inputs/access'),
      open(),
    ]);
    expect(response.status()).toBe(200);
    const access = await response.json();
    expect(access).toMatchObject({ read: true, submit: true });
    return access.periods as { id: string; month: string }[];
  };
  const targets = async () => {
    const response = await request(page, 'POST', '/api/v1/payroll/inputs/target-query', {
      periodId: x.calendar.periodId, businessAt: day, directive: 'OVERRIDE', search: adopted.name,
    });
    expect(response.status).toBe(200);
    return response.body;
  };
  const initialQueries: Request[] = [];
  const watchInitial = (r: Request) => {
    if (new URL(r.url()).pathname === '/api/v1/payroll/inputs/target-query') initialQueries.push(r);
  };
  page.on('request', watchInitial);
  const hidden = await periods(() => payrollMenu(page, '一次计薪输入'));
  expect(hidden).toEqual([]);
  await button(page, '新建').press('Enter');
  const period = page.getByRole('combobox', { name: '所属期' });
  await period.click();
  const list = page.getByRole('listbox');
  await expect(list).toBeAttached();
  await expect(page.locator('[role="combobox"][aria-expanded="true"]')).toHaveCount(1);
  await expect(list.getByRole('option')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(list).toHaveCount(0);
  await button(page, '取消').press('Enter');
  await expect(button(page, '新建')).toBeVisible();
  page.off('request', watchInitial);
  expect(initialQueries).toHaveLength(0);
  const missing = await targets();
  expect(missing).toMatchObject({ total: 0, items: [] });
  x.allowAssignment();
  const visible = await periods(() => page.reload()), found = await targets();
  expect(visible).toEqual([expect.objectContaining({ id: x.calendar.periodId, month: day.slice(0, 7) })]);
  expect(found).toMatchObject({ total: 1, items: [{ assignmentId: x.term.assignment, calendarId: x.calendar.id,
    elementId: adopted.id, overrideTargets: ['award/' + x.award.awardId] }] });
  expect(x.counts('once_input')).toEqual(before);
  console.info('043 任职可读前后', x.calendar.periodId, hidden.length, missing.total, visible.length, found.total, before.join('/'));
  const writes: Request[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/payroll/inputs') writes.push(r);
  });
  await button(page, '新建').press('Enter');
  await select(page, '所属期', day.slice(0, 7));
  await page.getByLabel('业务日').fill(day);
  await select(page, '计薪指令', '覆盖');
  await select(page, '任职、工资日历与项目', adopted.name);
  const submit = button(page, '送交');
  const target = page.getByRole('combobox', { name: '覆盖对象' });
  const search = page.getByLabel('查找任职、日历或项目');
  await page.getByLabel('金额（元）').fill('120');
  await expect(submit).toBeDisabled();
  await target.click();
  const option = page.getByRole('option');
  await expect(option).toHaveCount(1);
  const key = await option.innerText();
  expect(key).toBe('award/' + x.award.awardId);
  await option.press('Enter');
  await expect(submit).toBeEnabled();
  await button(page, '下一页').press('Enter');
  await expect(button(page, '上一页')).toBeEnabled();
  await expect(target).toHaveCount(0);
  await button(page, '上一页').press('Enter');
  await expect(target).toHaveText(key);
  await expect(page.getByLabel('金额（元）')).toHaveValue('120');
  await search.fill('其他项目');
  await expect(page.getByRole('combobox', { name: '任职、工资日历与项目' })).toBeVisible();
  await expect(target).toHaveCount(0);
  await search.fill('');
  await expect(target).toHaveText(key);
  await expect(page.getByLabel('金额（元）')).toHaveValue('120');
  await search.fill(adopted.name);
  await expect(target).toHaveText(key);
  const tab = await nativeTab(page);
  const exact = (r: Response) => {
    if (!new URL(r.url()).pathname.endsWith('/inputs/target-query')) return false;
    const query = r.request().postDataJSON();
    return query.businessAt === day && query.search === adopted.name && query.directive === 'OVERRIDE';
  };
  try {
    await focusTab(tab, page);
    const absent = await correct(first.revision, false);
    const [gone] = await Promise.all([page.waitForResponse(exact), focusTab(page, tab)]);
    expect(await gone.json()).toMatchObject({ total: 0, items: [] });
    await expect(page.getByText(/本页没有可办理该指令的目标/)).toBeVisible();
    await expect(submit).toBeDisabled();
    await focusTab(tab, page);
    const restored = await correct(absent.revision, true);
    const [back] = await Promise.all([page.waitForResponse(exact), focusTab(page, tab)]);
    expect((await back.json()).items[0]).toMatchObject({ elementId: adopted.id, overrideTargets: [key] });
    await expect(target).toBeVisible();
    await expect(target).not.toHaveText(key);
    await expect(submit).toBeDisabled();
    expect(writes).toHaveLength(0);
    expect(x.counts('once_input')).toEqual(before);
    console.info('043 覆盖对象消失及恢复', first.revision, absent.revision, restored.revision, key);
    await expect(page.getByLabel('金额（元）')).toHaveValue('');
    await select(page, '覆盖对象', key);
    await page.getByLabel('金额（元）').fill('120');
    await expect(submit).toBeEnabled();
    await focusTab(tab, page);
    // Retain the exact row. Only the kind of calculation and its sole
    // override candidate change, then the original award returns.
    const ordinary = { id: adopted.id, code: adopted.code, name: adopted.name,
      method: 'FIXED', amount: '200', proration: 'NONE' };
    const replaced = await x.register({ ...base, id: first.id, action: 'correct',
      sourceRevision: restored.revision, expectedRevision: restored.revision, elements: [ordinary, ...others] });
    const plainKey = [first.id, adopted.id, day].join('/');
    async function verifyOnly(expected: string) {
      const [reply] = await Promise.all([page.waitForResponse(exact), focusTab(page, tab)]);
      expect(reply.status()).toBe(200);
      const list = await reply.json();
      expect(list.total).toBe(1);
      expect(list.items[0]).toMatchObject({ elementId: adopted.id, overrideTargets: [expected] });
      await expect(target).toBeVisible();
      await expect(target).not.toHaveText(key);
      await expect(target).not.toHaveText(plainKey);
      await expect(page.getByLabel('金额（元）')).toHaveValue('');
      await expect(submit).toBeDisabled();
      await target.click();
      await expect(option).toHaveText([expected]);
      await page.keyboard.press('Escape');
      await expect(submit).toBeDisabled();
      expect(writes).toHaveLength(0);
      expect(x.counts('once_input')).toEqual(before);
    }
    await verifyOnly(plainKey);
    await focusTab(tab, page);
    const reinstated = await correct(replaced.revision, true);
    await verifyOnly(key);
    console.info('043 同项目只换覆盖号及恢复', replaced.revision, plainKey, reinstated.revision, key);
  } finally { await tab.close(); }
  await select(page, '覆盖对象', key);
  await expect(page.getByLabel('金额（元）')).toHaveValue('');
  await page.getByLabel('金额（元）').fill('120');
  const saved = await write(page, '送交', 'inputs');
  expect(saved.command.overrideTarget).toBe(key);
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  expect(writes).toHaveLength(1);
  const after = before.map(n => n + 1);
  expect(x.counts('once_input')).toEqual(after);

  // Only the original plan supplies this assignment's pay. A second plan
  // now reuses the component identity without assigning its own allowance.
  // The reverse assignment is a separate M10 service-level case.
  await button(page, '返回').press('Enter');
  await page.locator('#correct-' + saved.result.id).press('Enter');
  await expect(target).toHaveText(key);
  await page.getByLabel('金额（元）').fill('125');
  await expect(button(page, '送交更正')).toBeEnabled();
  await postAwardFixture(admin, 'compensation/plans', {
    action: 'CREATE', code: 'D' + x.tag, effectiveDate: day,
    changes: { name: '跨制度同号' + x.tag, scope: { mode: 'ENTERPRISE' },
      components: [component('另一制度津贴', x.term.componentId)] },
  });
  const corrections = '/api/v1/payroll/inputs/' + saved.result.id + '/revisions';
  let rejected = false;
  const watch = (r: Response) => {
    if (new URL(r.url()).pathname === corrections && r.status() === 422) rejected = true;
  };
  page.on('response', watch);
  try {
    const current = () => page.waitForResponse(r => {
      const u = new URL(r.url());
      return rejected && r.request().method() === 'GET' && u.pathname === '/api/v1/payroll/inputs' &&
        u.searchParams.get('inputId') === saved.result.id;
    });
    const [failed, reread, head] = await Promise.all([
      write(page, '送交更正', 'revisions', 422),
      page.waitForRequest(r => rejected && new URL(r.url()).pathname === corrections + '/' + saved.result.revision),
      current(),
    ]);
    expect(failed.command).toMatchObject({ target: saved.command.target, directive: 'OVERRIDE',
      overrideTarget: key, value: { amount: '125' }, expectedRevision: saved.result.revision });
    const invalidAward = { code: 'M10_INPUT', field: 'overrideTarget' };
    expect(failed.result).toMatchObject(invalidAward);
    const exactRead = await reread.response();
    expect(exactRead?.status()).toBe(200);
    expect(await exactRead!.json()).toMatchObject({ revision: saved.result.revision, overrideTarget: key, value: { amount: '120' } });
    expect(head.status()).toBe(200);
    expect(await head.json()).toMatchObject({ items: [{ id: saved.result.id, revision: saved.result.revision, actions: ['withdraw'] }] });
    await expect(page.getByText(/未送交的更正.*125 元/)).toBeVisible();
    await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
    await expect(button(page, '送交更正')).toHaveCount(0);
    await expect(target).toHaveCount(0);
    expect(x.counts('once_input')).toEqual(after);

    // Reading the remaining targets does not grant permission to move the input.
    const query = { inputId: saved.result.id, expectedRevision: saved.result.revision, periodId: x.calendar.periodId,
      businessAt: day, directive: 'OVERRIDE', search: x.term.assignment, page: 1, pageSize: 20 };
    const readable = await request(page, 'POST', '/api/v1/payroll/inputs/target-query', query);
    expect(readable.status).toBe(200);
    expect(readable.body.total).toBe(others.length);
    expect(readable.body.items).not.toContainEqual(expect.objectContaining({ elementId: adopted.id }));
    await x.grant('payroll.input.correct', [], ['inputTarget', 'inputAmount']);
    // Moving is now permitted. The old ambiguous award is still unavailable.
    const retryKey = randomUUID();
    expect(retryKey).not.toBe(failed.key);
    const again = await request(page, 'POST', corrections, failed.command, retryKey);
    expect(again.status).toBe(422);
    expect(again.body).toMatchObject(invalidAward);
    expect(x.counts('once_input')).toEqual(after);
    await expect(button(page, '重新读取')).toBeEnabled();
    const [allowed, targets] = await Promise.all([
      current(),
      page.waitForRequest(r => {
        if (!new URL(r.url()).pathname.endsWith('/inputs/target-query')) return false;
        const query = r.postDataJSON();
        return !query.draft && query.inputId === saved.result.id && query.expectedRevision === saved.result.revision
          && query.businessAt === day && query.directive === 'OVERRIDE';
      }),
      button(page, '重新读取').press('Enter'),
    ]);
    expect(allowed.status()).toBe(200);
    expect(await allowed.json()).toMatchObject({ items: [{ revision: saved.result.revision,
      actions: expect.arrayContaining(['correct', 'withdraw']) }] });
    const updated = await targets.response();
    expect(updated?.status()).toBe(200);
    const menu = await updated!.json();
    expect(menu.total).toBe(others.length);
    expect(menu.items).not.toContainEqual(expect.objectContaining({ elementId: adopted.id }));
    console.info('043 覆盖原号退回与改目标', saved.result.id, saved.result.revision, key, '仅撤行', readable.body.total, again.status, '可更正', menu.total);
    await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
    await expect(page.getByRole('combobox', { name: '任职、工资日历与项目' })).toBeVisible();
    await expect(target).toHaveCount(0);
    await expect(button(page, '送交更正')).toBeDisabled();
  } finally { page.off('response', watch); }
  expect(x.counts('once_input')).toEqual(after);
  await button(page, '取消').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', day.slice(0, 7));
  await page.getByLabel('业务日').fill(day);
  await select(page, '计薪指令', '覆盖');
  const [excluded] = await Promise.all([page.waitForResponse(exact), search.fill(adopted.name)]);
  expect(await excluded.json()).toMatchObject({ total: 0, items: [] });
  await expect(target).toHaveCount(0);
  await expect(submit).toBeDisabled();
  await search.fill('其他项目');
  await select(page, '任职、工资日历与项目', /其他项目0（/);
  await expect(target).toBeVisible();
  await expect(target).not.toHaveText(key);
  await page.getByLabel('金额（元）').fill('130');
  await expect(submit).toBeDisabled();
  await target.click();
  await expect(option).toHaveCount(1);
  expect((await option.innerText()).trim()).not.toBe('');
  await expect(option).not.toHaveText(key);
  await option.press('Enter');
  await expect(submit).toBeEnabled();
  await button(page, '取消').press('Enter');
  await button(page, '放弃修改').press('Enter');
  expect(writes).toHaveLength(1);
  expect(x.counts('once_input')).toEqual(after);
  await page.locator('#original-' + saved.result.id).press('Enter');
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  await button(page, '返回').press('Enter');
  await page.locator('#withdraw-' + saved.result.id).press('Enter');
  const withdrawn = await write(page, '撤行', 'withdrawals');
  expect(withdrawn.result.previousRevision).toBe(saved.result.revision);
  expect(x.counts('once_input')).toEqual([after[0], after[1] + 1, after[2] + 1]);
  console.info('043 跨制度同号拒绝和原单撤行', saved.result.revision, withdrawn.result.revision);
}
