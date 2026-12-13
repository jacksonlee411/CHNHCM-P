import type { Request, Response, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { deskRow } from './payroll225-support';
import { button, checkRecordReturn, day, focusTab, month, nativeTab, sample, trialCount, write } from './payroll043-support';
import {
  calculate, changeUnit, inputOperator, measure, newMeasured, payrollReader, press, queryPath, select, verifyAdoption, withRuleClerk, type Rule, type Subject,
} from './payroll-units043';

const inputs = '/api/v1/payroll/inputs';
const rulePath = (rule: Rule) => '/api/v1/payroll/rules/' + rule.id + '/revisions/' + rule.revision;
const exactPath = (input: Rule) => inputs + '/' + input.id + '/revisions/' + input.revision;
const pair = (rule: Rule) => ({ unitProgramId: rule.id, unitProgramRevision: rule.revision });
const opener = (page: Page) => page.getByRole('link', { name: '查看受理规则原件', exact: true });

type Measured = Rule & { target: object; value: { units: string }; overrideTarget?: string; withdrawn?: boolean };
function verifyQuantity(x: Subject, row: Measured, units: string, withdrawn = false) {
  expect(row).toMatchObject({ target: { assignmentId: x.term.assignment, calendarId: x.calendar.id,
    periodId: x.calendar.periodId, businessAt: day }, directive: 'OVERRIDE', overrideTarget: 'award/' + x.award.awardId,
    value: { rate: '25.5', units, unit: 'DAY' } });
  expect(!!row.withdrawn).toBe(withdrawn);
}
function sameInput(row: Measured, input: Measured, expected: Rule) {
  expect(row).toMatchObject({ id: input.id, revision: input.revision, ...pair(expected) });
  expect(row.target).toEqual(input.target);
  expect(row.value).toEqual(input.value);
  expect(row.overrideTarget).toBe(input.overrideTarget);
  expect(!!row.withdrawn).toBe(!!input.withdrawn);
}
async function openWithdrawal(page: Page, row: Measured, rule: Rule) {
  await page.locator('#withdraw-' + row.id).press('Enter');
  await expect(button(page, '撤行')).toBeEnabled();
  for (const id of [row.id, row.revision, rule.id, rule.revision]) {
    await expect(page.getByText(id, { exact: true })).toBeVisible();
  }
  await expect(page.getByText('单价 25.5 · ' + row.value.units + ' 天', { exact: false })).toBeVisible();
  await expect(opener(page)).toHaveCount(0);
}
async function checkRule(page: Page, input: Measured, expected: Rule, browserBack = false) {
  const result = page.locator('#payroll-result');
  await expect(result).toHaveText(input.revision);
  await expect(page.getByText(expected.id, { exact: true })).toBeVisible();
  await expect(page.getByText(expected.revision, { exact: true })).toBeVisible();
  await expect(opener(page)).toHaveAttribute('id', 'input-rule');
  const [rule, original] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === rulePath(expected)),
    page.waitForResponse(r => new URL(r.url()).pathname === exactPath(input)),
    checkRecordReturn(page, 'input-rule', expected.revision, browserBack ? undefined : '返回一次计薪输入'),
  ]);
  expect(rule.status()).toBe(200);
  expect(await rule.json()).toMatchObject({ id: expected.id, revision: expected.revision, elements: [{ unit: 'DAY' }] });
  expect(original.status()).toBe(200);
  sameInput(await original.json(), input, expected);
  await expect(result).toHaveText(input.revision);
  await expect(page.getByText('单价 25.5 · ' + input.value.units + ' 天', { exact: false })).toBeVisible();
}

async function byKey(page: Page, operation: 'submit' | 'withdraw', key: string, input: Measured, expected: Rule) {
  await page.getByText('凭请求号查回', { exact: true }).press('Enter');
  if (operation === 'withdraw') await select(page, '办理动作', '撤行');
  await page.getByRole('textbox', { name: '请求号' }).fill(key);
  const [response] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === inputs + '/receipts/' + operation + '/' + key),
    press(page, '查回'),
  ]);
  expect(response.status()).toBe(200);
  sameInput(await response.json(), input, expected);
  await checkRule(page, input, expected, true);
}

export async function noTrialReceipt(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, v1) => {
    await inputOperator(page, x, v1);
    await x.read();
    await x.grant('payroll.input.correct', [], ['quantity']);
    await page.reload();
    await select(page, '所属期', month);
    await expect(page).toHaveURL(url => url.searchParams.get('periodId') === x.calendar.periodId);
    const list = page.url();
    await newMeasured(page, '月薪原额', 'award/' + x.award.awardId);
    const sent = await write(page, '送交', 'inputs');
    const initial = sent.result;
    expect(initial).toMatchObject({ ...pair(v1), value: { unit: 'DAY', rate: '25.5', units: '8' } });
    verifyQuantity(x, initial, '8');
    expect(JSON.stringify(sent.command)).not.toContain('unitProgram');
    await expect(page.locator('#payroll-result')).toHaveText(initial.revision);
    const before = x.counts('once_input');
    const v2 = await changeUnit(rules, x, v1, 'DAY', 'HOUR');
    const v3 = await changeUnit(rules, x, v2, 'HOUR', 'DAY');
    expect(new Set([v1.revision, v2.revision, v3.revision]).size).toBe(3);
    await press(page, '返回');
    await expect(page).toHaveURL(list);
    const entry = page.locator('#original-' + initial.id);
    await entry.press('Enter');
    await checkRule(page, initial, v1);
    await press(page, '返回');
    await expect(page).toHaveURL(list);
    await expect(entry).toBeFocused();
    await expect(entry).toBeInViewport();
    await byKey(page, 'submit', sent.key, initial, v1);
    const repeat = await request(page, 'POST', inputs, sent.command, sent.key);
    expect(repeat.status).toBe(200);
    sameInput(repeat.body, initial, v1);
    expect(x.counts('once_input')).toEqual(before);
    await press(page, '返回');
    await page.locator('#correct-' + initial.id).press('Enter');
    await expect(page.getByText(v1.revision, { exact: true })).toBeVisible();
    await expect(opener(page)).toHaveCount(0);
    await page.getByLabel('数量').fill('9');
    const corrected = await write(page, '送交更正', 'revisions');
    expect(corrected.command).toMatchObject({ expectedRevision: initial.revision, value: { units: '9' } });
    expect(JSON.stringify(corrected.command)).not.toContain('unitProgram');
    expect(corrected.result).toMatchObject({ id: initial.id, previousRevision: initial.revision, ...pair(v3) });
    verifyQuantity(x, corrected.result, '9');
    expect(corrected.result.target).toEqual(initial.target);
    await checkRule(page, corrected.result, v3);
    expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
    await press(page, '返回');
    await openWithdrawal(page, corrected.result, v3);
    const withdrawn = await write(page, '撤行', 'withdrawals');
    expect(withdrawn.command).toEqual({ expectedRevision: corrected.result.revision });
    expect(withdrawn.result).toMatchObject({ id: initial.id, previousRevision: corrected.result.revision,
      withdrawn: true, ...pair(v3) });
    verifyQuantity(x, withdrawn.result, '9', true);
    expect(withdrawn.result.target).toEqual(initial.target);
    await checkRule(page, withdrawn.result, v3);
    await page.locator('#previous-input').press('Enter');
    await expect(page.locator('#payroll-result')).toHaveText(corrected.result.revision);
    await page.locator('#previous-input').press('Enter');
    await checkRule(page, initial, v1);
    await checkRecordReturn(page, 'current-input', withdrawn.result.revision, '返回');
    expect(trialCount(x.term.assignment)).toBe(0);
    expect(x.counts('once_input')).toEqual([before[0], before[1] + 2, before[2] + 2]);
    console.info('043 未试算受理版本', v1.revision, v2.revision, v3.revision, initial.id, initial.revision,
      corrected.result.revision, withdrawn.result.revision);
  });
}

export async function adoptedAfterReceipt(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, v1) => {
    await inputOperator(page, x, v1);
    await x.read();
    await page.reload();
    await newMeasured(page, '月薪原额', 'award/' + x.award.awardId);
    const { result: input } = await write(page, '送交', 'inputs');
    expect(input).toMatchObject(pair(v1));
    verifyQuantity(x, input, '8');
    const v2 = await changeUnit(rules, x, v1, 'DAY', 'HOUR');
    const v3 = await changeUnit(rules, x, v2, 'HOUR', 'DAY');
    expect(trialCount(x.term.assignment)).toBe(0);
    expect(v3.revision).not.toBe(v1.revision);
    await payrollReader(admin, x, async () => {
      const original = await calculate(admin, x, '204.00', input, v3, v1);
      const before = x.counts('once_input');
      await press(page, '返回');
      await openWithdrawal(page, input, v1);
      const removed = await write(page, '撤行', 'withdrawals');
      expect(removed.command).toEqual({ expectedRevision: input.revision });
      expect(removed.result).toMatchObject({ ...pair(v1), id: input.id, previousRevision: input.revision, withdrawn: true });
      verifyQuantity(x, removed.result, '8', true);
      expect(removed.result.target).toEqual(input.target);
      await checkRule(page, removed.result, v1);
      await press(page, '返回');
      await byKey(page, 'withdraw', removed.key, removed.result, v1);
      await deskRow(admin, x.name, x.term.assignment, month);
      await admin.locator('.payroll-trials a[href*="trial=' + original.id + '"]').press('Enter');
      const [response] = await Promise.all([
        admin.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/trials/' + original.id + '/replay'),
        press(admin, '按原快照重演'),
      ]);
      expect(response.status()).toBe(200);
      const replay = await response.json();
      expect(replay).toMatchObject({ id: original.id, gross: '204.00' });
      expect(verifyAdoption(replay, input, v3)).toEqual(original.reference);
      await expect(admin.getByText('原快照重演毛薪 204.00 元', { exact: true })).toBeVisible();
      expect(trialCount(x.term.assignment)).toBe(1);
      expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
      console.info('043 受理和实际采用', input.id, input.revision, v1.revision, v3.revision, original.id,
        original.reference?.adoptionId, removed.result.revision);
    });
  });
}

export async function receiptRights(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, v1) => {
    const removeCombined = await inputOperator(page, x, v1);
    const grant = (field: string) => x.grant('payroll.input.read', [field], []);
    const other = await x.grant('payroll.input.read', ['inputOperation', 'inputRate', 'quantity'], []);
    let revokeRule = await x.read();
    let revokeTarget = await grant('inputTarget');
    let revokeUnit = await grant('inputUnit');
    await removeCombined();
    await page.reload();
    await newMeasured(page, '月薪原额');
    const { result: input, key } = await write(page, '送交', 'inputs');
    expect(input).toMatchObject(pair(v1));
    const before = x.counts('once_input');
    const v2 = await changeUnit(rules, x, v1, 'DAY', 'HOUR');
    const v3 = await changeUnit(rules, x, v2, 'HOUR', 'DAY');
    await checkRule(page, input, v1);
    const title = page.locator('#input-title');
    const link = opener(page);
    const hidden = async () => {
      await expect(link).toHaveCount(0);
      for (const id of [v1.id, v1.revision, v3.revision]) await expect(page.locator('body')).not.toContainText(id);
    };
    const exact = () => page.waitForResponse(r => new URL(r.url()).pathname === exactPath(input));
    const restored = async () => {
      const [fresh] = await Promise.all([exact(), page.reload()]);
      expect(fresh.status()).toBe(200);
      expect(await fresh.json()).toMatchObject(pair(v1));
      await checkRule(page, input, v1);
    };
    const receipt = () => request(page, 'GET', inputs + '/receipts/submit/' + key);
    // Deliver a real, previously authorized exact read only after a
    // second focus change has read the narrower projection in this tab.
    const tab = await nativeTab(page);
    const path = '**' + exactPath(input);
    let pause = true, release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    const held: Request[] = [];
    const hold = async (route: Route) => {
      if (!pause) return route.continue();
      const old = await route.fetch();
      expect(old.status()).toBe(200);
      expect(await old.json()).toMatchObject(pair(v1));
      held.push(route.request());
      await gate;
      await route.fulfill({ response: old });
    };
    try {
      await focusTab(tab, page);
      await page.route(path, hold);
      await focusTab(page, tab);
      await expect.poll(() => held.length).toBeGreaterThan(0);
      await hidden();
      await focusTab(tab, page);
      pause = false;
      await revokeRule();
      const [narrowed] = await Promise.all([exact(), focusTab(page, tab)]);
      expect(narrowed.status()).toBe(200);
      expect(await narrowed.json()).not.toHaveProperty('unitProgramRevision');
      await expect(page.locator('#payroll-result')).toHaveText(input.revision);
      await hidden();
      const arrivals = held.map(old => page.waitForResponse(r => r.request() === old));
      release();
      for (const late of await Promise.all(arrivals)) expect(await late.json()).toMatchObject(pair(v1));
      await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
      await hidden();
      await expect(page.locator('#payroll-result')).toHaveText(input.revision);
      revokeRule = await x.read();
      await restored();
    } finally {
      release();
      await page.unroute(path, hold);
      await tab.close();
    }
    for (const field of ['target', 'unit', 'rule']) {
      await link.press('Enter');
      await expect(page.locator('#payroll-result')).toHaveText(v1.revision);
      if (field === 'target') await revokeTarget();
      if (field === 'unit') await revokeUnit();
      if (field === 'rule') await revokeRule();
      const [checked] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === rulePath(v1)), page.reload(),
      ]);
      if (field === 'rule') {
        expect([403, 404]).toContain(checked.status());
        await expect(page.locator('#payroll-result')).toHaveCount(0);
        await expect(page.locator('body')).not.toContainText(v1.revision);
      } else {
        expect(checked.status()).toBe(200);
        await expect(page.locator('#payroll-result')).toHaveText(v1.revision);
      }
      const [read] = await Promise.all([exact(), press(page, '返回一次计薪输入')]);
      const stored = await receipt();
      expect(read.status()).toBe(200);
      expect(stored.status).toBe(200);
      for (const row of [await read.json(), stored.body]) {
        expect(row).not.toHaveProperty('unitProgramId');
        expect(row).not.toHaveProperty('unitProgramRevision');
        expect(row).toMatchObject({ id: input.id, revision: input.revision, value: { rate: '25.5', units: '8' } });
        expect(row.value.unit).toBe(field === 'unit' ? undefined : 'DAY');
        if (field === 'target') {
          expect(row).not.toHaveProperty('target');
          expect(row).not.toHaveProperty('calendarRevision');
          expect(row).not.toHaveProperty('overrideTarget');
        } else {
          expect(row.target).toEqual(input.target);
          expect(row.calendarRevision).toBe(input.calendarRevision);
        }
      }
      await expect(page.locator('#payroll-result')).toHaveText(input.revision);
      await expect(title).toBeFocused();
      await expect(title).toBeInViewport();
      await hidden();
      const visible = (field === 'target' ? '' : day + ' · ') +
        '附加 · 单价 25.5 · 8' + (field === 'unit' ? '' : ' 天');
      await expect(page.getByText(visible, { exact: true })).toBeVisible();
      for (const id of [x.term.assignment, input.target.periodId, x.calendar.id, input.target.elementId]) {
        await expect(page.getByText(id, { exact: true })).toHaveCount(field === 'target' ? 0 : 1);
      }
      if (field === 'target') revokeTarget = await grant('inputTarget');
      if (field === 'unit') revokeUnit = await grant('inputUnit');
      if (field === 'rule') await x.read();
      await hidden();
      await restored();
      expect((await receipt()).body).toMatchObject(pair(v1));
      expect(x.counts('once_input')).toEqual(before);
      console.info('043 受理单撤', field, input.revision, checked.status(), read.status(), stored.status);
    }
    await link.press('Enter');
    await expect(page.locator('#payroll-result')).toHaveText(v1.revision);
    await revokeTarget();
    await revokeUnit();
    await other();
    const [access] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === inputs + '/access'),
      press(page, '返回一次计薪输入'),
    ]);
    expect((await access.json()).read).toBeFalsy();
    await expect(page.getByText('当前无法查看一次计薪输入。', { exact: true })).toBeVisible();
    await expect(title).toBeFocused();
    await hidden();
    await expect(page.locator('#payroll-result')).toHaveCount(0);
    await grant('inputTarget');
    await grant('inputUnit');
    await x.grant('payroll.input.read', ['inputOperation', 'inputRate', 'quantity'], []);
    await restored();
    expect(x.counts('once_input')).toEqual(before);
    expect(trialCount(x.term.assignment)).toBe(0);
  });
}

// Assert the list projection before checking for an absent action. An empty
// or still-loading list must never satisfy the negative case.
async function measuredActions(page: Page, input: Rule, canEdit: boolean, visit: () => Promise<unknown>) {
  const [response] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === inputs),
    visit(),
  ]);
  expect(response.status()).toBe(200);
  const row = (await response.json()).items.find((item: Rule) => item.id === input.id);
  expect(row).toMatchObject({ id: input.id, revision: input.revision });
  expect(row.actions.slice().sort()).toEqual(canEdit ? ['correct', 'withdraw'] : ['withdraw']);
  await expect(page.locator('#original-' + input.id)).toBeVisible();
  await expect(page.locator('#withdraw-' + input.id)).toBeEnabled();
  const edit = page.locator('#correct-' + input.id);
  if (canEdit) await expect(edit).toBeEnabled();
  else await expect(edit).toHaveCount(0);
  console.info('043 量价行上动作', input.id, input.revision, row.actions.slice().sort().join('/'));
  return row;
}

async function delayQuantityOffer(page: Page, input: Rule, verify: (row: { value?: object }) => void, run: () => Promise<Rule>) {
  const url = '**' + queryPath;
  let release!: () => void, prior: Request | undefined;
  const held = new Promise<void>(resolve => { release = resolve; });
  const deliver = async (route: Route) => {
    const reply = await route.fetch();
    prior = route.request();
    await held;
    await route.fulfill({ response: reply });
  };
  let pending: Promise<void> | undefined;
  const delay = (route: Route) => {
    const q = route.request().postDataJSON();
    if (pending || q.inputId !== input.id || q.draft?.value?.units !== '10') return route.continue();
    pending = deliver(route);
    return pending;
  };
  await page.route(url, delay);
  try {
    await page.getByLabel('数量').fill('10');
    await expect.poll(() => !!prior).toBe(true);
    expect(prior!.postDataJSON()).toMatchObject({ expectedRevision: input.revision, directive: 'ADD' });
    expect(prior!.postDataJSON().draft.value).toEqual({ units: '10' });
    const rule = await run();
    // The delayed preview must finish the editor's follow-up source read.
    // Waiting only for the preview would miss a later stale state update.
    const fresh = page.waitForRequest(r => r.method() === 'GET' && new URL(r.url()).pathname === exactPath(input));
    release();
    const [late, revision] = await Promise.all([prior!.response(), fresh.then(r => r.response())]);
    expect(late?.status()).toBe(200);
    const [original] = (await late!.json()).items;
    expect(original).toMatchObject({ changedFields: ['quantity'], directives: ['ADD'], valueForms: ['RATE_UNITS'] });
    expect(original.units ?? []).toEqual([]);
    expect(original).not.toHaveProperty('unitProgramId');
    expect(original).not.toHaveProperty('unitProgramRevision');
    expect(revision?.status()).toBe(200);
    verify(await revision!.json());
    await Promise.all([late!.finished(), revision!.finished()]);
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    console.info('043 失配后旧数量预览', input.id, input.revision, '10', late!.status(), revision!.status());
    return rule;
  } finally {
    release();
    try { await pending; } finally { await page.unroute(url, delay); }
  }
}

export async function quantityMismatch(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, first) => {
    const full = await inputOperator(page, x, first);
    await newMeasured(page, '月薪原额');
    const { result: input, key } = await write(page, '送交', 'inputs');
    expect(input.value).toEqual({ units: '8', rate: '25.5', unit: 'DAY' });
    await expect(page.locator('#payroll-result')).toHaveText(input.revision);
    await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'quantity'], []);
    await x.grant('payroll.input.correct', [], ['quantity']);
    await full();
    const aligned = await measuredActions(page, input, true, () => press(page, '返回'));
    const quantityOnly = (row: { value?: object }) => {
      expect(row).toMatchObject({ id: input.id, revision: input.revision, target: input.target, directive: 'ADD' });
      expect(row.value).toEqual({ units: '8' });
      expect(row).not.toHaveProperty('unitProgramId');
      expect(row).not.toHaveProperty('unitProgramRevision');
    };
    quantityOnly(aligned);
    const before = x.counts('once_input');
    const count = page.getByLabel('数量'), save = button(page, '送交更正');
    const checkHidden = async () => {
      await expect(page.getByLabel('单价')).toHaveCount(0);
      await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
      await expect(page.getByText(/25\.5|[89] 天|HOUR|DAY/)).toHaveCount(0);
      await expect(opener(page)).toHaveCount(0);
      for (const value of [first.id, first.revision]) await expect(page.locator('body')).not.toContainText(value);
    };
    const correct = page.locator('#correct-' + input.id);
    const [source] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === exactPath(input)), correct.press('Enter'),
    ]);
    expect(source.status()).toBe(200);
    quantityOnly(await source.json());
    await expect(count).toHaveValue('8');
    await checkHidden();
    const readOnly = async () => {
      await expect(page.getByText(day + ' · 附加 · 8', { exact: true })).toBeVisible();
      await expect(page.getByText('未送交的更正 · ' + day + ' · 附加 · 9', { exact: true })).toBeVisible();
      await expect(save).toHaveCount(0);
      await expect(count).toHaveCount(0);
      await expect(button(page, '重新读取')).toBeEnabled();
      await checkHidden();
    };
    const updated = await delayQuantityOffer(page, input, quantityOnly, async () => {
      const [offer] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === queryPath && r.request().postDataJSON().draft?.value?.units === '9'),
        count.fill('9'),
      ]);
      expect(offer.request().postDataJSON().draft.value).toEqual({ units: '9' });
      const [choice] = (await offer.json()).items;
      expect(choice).toMatchObject({ elementId: input.target.elementId, changedFields: ['quantity'],
        availableForms: ['RATE_UNITS'], valueForms: ['RATE_UNITS'], directives: ['ADD'] });
      expect(choice.units ?? []).toEqual([]);
      await expect(save).toBeEnabled();
      const updated = await changeUnit(rules, x, first, 'DAY', 'HOUR');
      let refused = false, release!: () => void;
      const gate = new Promise<void>(resolve => { release = resolve; });
      const watched = (r: Response) => {
        if (r.request().method() === 'POST' && r.status() === 422 &&
          new URL(r.url()).pathname === inputs + '/' + input.id + '/revisions') refused = true;
      };
      const held: Request[] = [];
      const deliveries: Promise<void>[] = [];
      const deliver = async (route: Route) => {
        const response = await route.fetch();
        held.push(route.request());
        await gate;
        await route.fulfill({ response });
      };
      const hold = (route: Route) => {
        if (!refused) return route.continue();
        const pending = deliver(route);
        deliveries.push(pending);
        return pending;
      };
      page.on('response', watched);
      await page.route('**' + exactPath(input), hold);
      try {
        const [rejected, head] = await Promise.all([
          write(page, '送交更正', 'revisions', 422),
          page.waitForResponse(r => refused && new URL(r.url()).pathname === inputs &&
            new URL(r.url()).searchParams.get('inputId') === input.id),
        ]);
        expect(rejected.command).toMatchObject({ target: input.target, expectedRevision: input.revision, directive: 'ADD' });
        expect(rejected.command.value).toEqual({ units: '9' });
        expect(head.status()).toBe(200);
        const prior = (await head.json()).items[0];
        quantityOnly(prior);
        expect(prior.actions).toEqual(['withdraw']);
        await expect.poll(() => held.length).toBeGreaterThan(0);
        await expect(page.getByRole('button', { name: '送交更正', disabled: false })).toHaveCount(0);
        expect(x.counts('once_input')).toEqual(before);
        const exact = page.waitForResponse(r => held.includes(r.request()));
        release();
        const read = await exact;
        expect(read.status()).toBe(200);
        quantityOnly(await read.json());
        console.info('043 仅数量失配拒写', input.id, input.revision, rejected.key, 422, before.join('/'));
      } finally {
        page.off('response', watched);
        refused = false;
        release();
        // The page may request the original more than once. Removing the
        // route while any delivery is pending would resume it a second time.
        await Promise.all(deliveries);
        await page.unroute('**' + exactPath(input), hold);
      }
      await readOnly();
      return updated;
    });
    await readOnly();
    // A read-only visit issues no editor query. Keep the target projection
    // check as a separate request from the same signed-in clerk.
    const rechecked = await request(page, 'POST', queryPath, {
      inputId: input.id, expectedRevision: input.revision, periodId: x.calendar.periodId,
      businessAt: day, directive: 'ADD',
    });
    expect(rechecked.status).toBe(200);
    const next = rechecked.body.items.find((item: { elementId: string }) => item.elementId === input.target.elementId);
    expect(next).toMatchObject({ assignmentId: x.term.assignment, calendarId: x.calendar.id, businessAt: day, directives: [] });
    for (const name of ['changedFields', 'valueForms', 'unitProgramId', 'unitProgramRevision']) {
      expect(next).not.toHaveProperty(name);
    }
    expect(next.units ?? []).toEqual([]);
    expect(next.availableForms ?? []).toEqual([]);
    expect(x.counts('once_input')).toEqual(before);
    await press(page, '取消');
    const current = await measuredActions(page, input, false, () => press(page, '放弃修改'));
    quantityOnly(current);
    await checkHidden();

    // Changing the directive drops the acceptance reference with the value.
    // The first submission must still resolve to its own authorized revision.
    await x.grant('payroll.input.read', measure, []);
    await x.grant('payroll.input.correct', [], measure);
    await x.read();
    await page.reload();
    await correct.press('Enter');
    await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
    await select(page, '计薪指令', '本实例按零计算');
    await select(page, '任职、工资日历与项目', '月薪原额');
    const zero = await write(page, '送交更正', 'revisions');
    expect(zero.command).toMatchObject({ expectedRevision: input.revision, directive: 'ZERO', target: input.target });
    expect(zero.command).not.toHaveProperty('value');
    expect(JSON.stringify(zero.command)).not.toContain('unitProgram');
    await expect(page.locator('#payroll-result')).toHaveText(zero.result.revision);
    await expect(opener(page)).toHaveCount(0);
    const original = await request(page, 'GET', exactPath(zero.result));
    expect(original.status).toBe(200);
    for (const row of [original.body, zero.result]) {
      expect(row).toMatchObject({ id: input.id, previousRevision: input.revision, revision: zero.result.revision,
        directive: 'ZERO', target: input.target });
      expect(row).not.toHaveProperty('value');
      expect(row).not.toHaveProperty('unitProgramId');
      expect(row).not.toHaveProperty('unitProgramRevision');
    }
    await press(page, '返回');
    await byKey(page, 'submit', key, input, first);
    expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
    console.info('043 仅数量失配与无值更正', first.revision, updated.revision, input.id, input.revision, zero.result.revision);
  });
}

// Rendering probes only. Generate a legitimate DAY fixture, then replace
// only read responses. No whitespace record is created or submitted.
export async function simulatedUnits(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (_rules, first) => {
    await inputOperator(page, x, first);
    await x.read();
    await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
    await page.reload();
    const form = page.getByRole('combobox', { name: '录入方式' });
    const unit = page.getByRole('combobox', { name: '单位' });
    const price = page.getByLabel('单价'), count = page.getByLabel('数量');
    await press(page, '新建');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', '月薪原额');
    await select(page, '录入方式', '单价和数量');
    await expect(form).toHaveText('单价和数量');
    await price.fill('25.50');
    await count.fill('8');
    await select(page, '单位', /^天$/);
    await expect(unit).toHaveText('天');
    const { result: input } = await write(page, '送交', 'inputs');
    expect(input).toMatchObject({ ...pair(first), value: { rate: '25.5', units: '8', unit: 'DAY' } });
    const result = page.locator('#payroll-result');
    await expect(result).toHaveText(input.revision);
    const before = x.counts('once_input'), rules = x.counts('calculation_program');
    const blank = '「 」' + '（空白字符）';
    const rawText = async (expected: string) => {
      const span = page.getByText(expected, { exact: true });
      await expect(span).toBeVisible();
      expect(await span.textContent()).toBe(expected);
      await expect(span).toHaveCSS('white-space', 'pre-wrap');
    };
    let unset = false;
    const showRule = async (route: Route) => {
      const response = await route.fetch();
      const row = await response.json();
      if (unset) delete row.elements[0].unit;
      else row.elements[0].unit = ' ';
      await route.fulfill({ response, json: row });
    };
    const rule = '**' + rulePath(first);
    await page.route(rule, showRule);
    for (const missing of [false, true]) {
      unset = missing;
      await checkRecordReturn(page, 'input-rule', first.revision, '返回一次计薪输入', async () => {
        if (!missing) await rawText(blank);
        else {
          await expect(page.getByText('未设置', { exact: true })).toBeVisible();
          await expect(page.getByText(/空白字符/)).toHaveCount(0);
        }
      });
      await expect(result).toHaveText(input.revision);
    }
    await page.unroute(rule, showRule);
    await checkRule(page, input, first);
    const exact = '**' + exactPath(input), current = '**' + inputs + '?**';
    let projection = '';
    const showInput = async (route: Route) => {
      const response = await route.fetch();
      const body = await response.json();
      const row = body.items ? body.items[0] : body;
      if (projection !== 'id') delete row.unitProgramId;
      if (projection !== 'revision') delete row.unitProgramRevision;
      if (projection === 'hidden') delete row.value.unit;
      else row.value.unit = ' ';
      await route.fulfill({ response, json: body });
    };
    await page.route(exact, showInput);
    await page.route(current, showInput);
    for (const view of ['absent', 'id', 'revision', 'hidden']) {
      projection = view;
      const [read] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === exactPath(input)),
        page.reload(),
      ]);
      const row = await read.json();
      expect(row.unitProgramId).toBe(view === 'id' ? first.id : undefined);
      expect(row.unitProgramRevision).toBe(view === 'revision' ? first.revision : undefined);
      await expect(result).toHaveText(input.revision);
      await expect(opener(page)).toHaveCount(0);
      for (const label of ['受理规则号', '受理规则修订', first.id, first.revision]) {
        await expect(page.getByText(label, { exact: true })).toHaveCount(0);
      }
      const prefix = day + ' · 附加 · 单价 25.5 · 8';
      await rawText(view === 'hidden' ? prefix : prefix + ' ' + blank);
      if (view === 'hidden') await expect(page.getByText(/空白字符/)).toHaveCount(0);
    }
    await page.unroute(current, showInput);
    await page.unroute(exact, showInput);
    await page.reload();
    await expect(opener(page)).toBeVisible();
    await rawText(day + ' · 附加 · 单价 25.5 · 8 天');
    await press(page, '返回');
    await page.route('**' + queryPath, async route => {
      const response = await route.fetch();
      const body = await response.json();
      for (const item of body.items) {
        delete item.units;
        item.valueForms = ['AMOUNT'];
        item.availableForms = ['AMOUNT'];
      }
      await route.fulfill({ response, json: body });
    });
    await press(page, '新建');
    await select(page, '所属期', month);
    const [menu] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === queryPath && r.request().postDataJSON().businessAt === day),
      page.getByLabel('业务日').fill(day),
    ]);
    const choices = await menu.json();
    expect(choices.items).toMatchObject([{ elementId: input.target.elementId, valueForms: ['AMOUNT'] }]);
    expect(choices.items[0]).not.toHaveProperty('units');
    await select(page, '任职、工资日历与项目', '月薪原额');
    await expect(page.getByLabel('金额（元）')).toBeVisible();
    for (const field of [unit, form, price, count]) await expect(field).toHaveCount(0);
    await expect(page.getByText(/空白字符/)).toHaveCount(0);
    expect(x.counts('once_input')).toEqual(before);
    expect(x.counts('calculation_program')).toEqual(rules);
    console.info('043 合成展示，仅替换读取', '规则空白/未设置', '输入无确证/号对不全/受限', '候选无量价');
  });
}

export async function revokeOverrideAmount(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (_rules, first) => {
    await inputOperator(page, x, first);
    const key = 'award/' + x.award.awardId;
    await newMeasured(page, '月薪原额', key);
    const { result: input } = await write(page, '送交', 'inputs');
    verifyQuantity(x, input, '8');
    await expect(page.locator('#payroll-result')).toHaveText(input.revision);
    const before = x.counts('once_input');
    const readAmount = () => x.grant('payroll.input.read', ['inputAmount'], []);
    const revoke = await readAmount();
    await x.grant('payroll.input.correct', [], [...measure, 'inputAmount']);
    await press(page, '返回');
    await page.locator('#correct-' + input.id).press('Enter');
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
    await select(page, '录入方式', /^金额$/);
    const amount = page.getByLabel('金额（元）');
    await amount.fill('173');
    await expect(button(page, '送交更正')).toBeEnabled();
    const tab = await nativeTab(page);
    const proposals: unknown[] = [], writes: string[] = [];
    const observe = (request: Request) => {
      if (request.method() !== 'POST') return;
      const path = new URL(request.url()).pathname;
      if (path === queryPath) {
        const { draft } = request.postDataJSON();
        if (draft?.value) proposals.push(draft.value);
      } else if (path.startsWith(inputs)) writes.push(path);
    };
    try {
      await focusTab(tab, page);
      await revoke();
      page.on('request', observe);
      const [res] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === queryPath &&
          r.request().postDataJSON().inputId === input.id && !r.request().postDataJSON().draft),
        focusTab(page, tab),
      ]);
      expect(res.status()).toBe(200);
      expect(res.request().postDataJSON()).toMatchObject({ expectedRevision: input.revision, directive: 'OVERRIDE' });
      const row = (await res.json()).items.find((r: { elementId: string }) => r.elementId === input.target.elementId);
      expect(row).toMatchObject({ overrideTargets: [key], availableForms: ['RATE_UNITS'] });
      await expect(page.getByText('原录入方式已不可用，请重新选择。', { exact: true })).toBeVisible();
      await expect(page.getByText(input.revision, { exact: true })).toBeVisible();
      await expect(amount).toHaveCount(0);
      console.info('043 覆盖原号单撤拟填金额', input.id, input.revision, key, row.availableForms, proposals.length);
      expect(proposals).toEqual([]);
      await focusTab(tab, page);
      await readAmount();
      await focusTab(page, tab);
      await select(page, '任职、工资日历与项目', '月薪原额');
      await select(page, '覆盖对象', key);
      await expect(page.getByLabel('单价')).toHaveValue('25.5');
      await select(page, '录入方式', /^金额$/);
      await expect(amount).toHaveValue('');
      expect(proposals).not.toContainEqual(expect.objectContaining({ amount: '173' }));
      expect(writes).toEqual([]);
      expect(x.counts('once_input')).toEqual(before);
      console.info('043 覆盖原号复权重选', input.id, before.join('/'));
    } finally {
      page.off('request', observe);
      await tab.close();
    }
  });
}

// Hold the browser requests themselves. Both projections, any refusal,
// and the confirmation after restoring access must come from Go.
export function splitRead(lost: 'exact' | 'list' | 'denied') {
  return async (page: Page, admin: Page) => {
    const x = await sample(admin);
    await withRuleClerk(admin, x, async (_rules, first) => {
      const revoke = await inputOperator(page, x, first);
      await x.grant('payroll.input.correct', [], ['quantity', 'inputRate', 'inputUnit']);
      await page.reload();
      await newMeasured(page, '月薪原额');
      const { result: input } = await write(page, '送交', 'inputs');
      const original = { rate: '25.5', units: '8', unit: 'DAY' };
      expect(input.value).toEqual(original);
      await expect(page.locator('#payroll-result')).toHaveText(input.revision);
      await press(page, '返回');
      const before = x.counts('once_input');
      const correct = page.locator('#correct-' + input.id);
      const price = page.getByLabel('单价'), count = page.getByLabel('数量');
      const save = button(page, '送交更正');
      await correct.press('Enter');
      await expect(price).toHaveValue('25.5');
      await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
      await count.fill('9');
      await expect(save).toBeEnabled();
      const [proposal] = await Promise.all([
        page.waitForRequest(r => new URL(r.url()).pathname === queryPath &&
          r.postDataJSON().draft?.value?.rate === '37.50'),
        price.fill('37.50'),
      ]);
      expect((await proposal.response())?.status()).toBe(200);
      await expect(save).toBeEnabled();
      const exact = exactPath(input);
      const match = (url: URL) => url.pathname === exact ||
        lost !== 'denied' && url.pathname === inputs && url.searchParams.get('inputId') === input.id;
      const routes = new Map<string, Route>();
      let hold = true;
      const intercept = async (route: Route) => {
        if (!hold) return route.continue();
        const key = new URL(route.request().url()).pathname === exact ? 'exact' : 'list';
        if (routes.has(key)) throw new Error('同一次回焦重复发起原件或现头读取');
        routes.set(key, route);
      };
      const proposals: Request[] = [], writes: Request[] = [];
      const watch = (r: Request) => {
        if (r.method() !== 'POST') return;
        const path = new URL(r.url()).pathname;
        if (path === queryPath) {
          if (r.postDataJSON().draft) proposals.push(r);
        } else if (path.startsWith(inputs)) writes.push(r);
      };
      const background = lost === 'denied' ? undefined : await nativeTab(page);
      try {
        if (background) {
          await focusTab(background, page);
          await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputUnit', 'quantity'], []);
        }
        await revoke();
        await page.route(match, intercept);
        page.on('request', watch);
        if (background) await focusTab(page, background);
        else await count.fill('10');
        await expect.poll(() => routes.size).toBe(background ? 2 : 1);
        hold = false;
        const narrow = routes.get(lost === 'list' ? 'list' : 'exact')!;
        const reply = await narrow.fetch();
        const read = (data: any, key: string) => key === 'list' ? data.items.find((i: Rule) => i.id === input.id) : data;
        const full = () => x.grant('payroll.input.read', measure, []);
        if (lost === 'denied') {
          expect(reply.status()).toBe(404);
          expect(await reply.text()).not.toContain(input.revision);
          await full();
          const seen = page.waitForResponse(r => r.request() === narrow.request());
          await narrow.fulfill({ response: reply });
          routes.delete('exact');
          expect((await seen).status()).toBe(404);
          console.info('043 带稿前原件拒读已复权', input.id, input.revision, before.join('/'));
          await expect(page.getByText('当前无法继续查看或办理所选输入。', { exact: true })).toBeVisible();
          await expect(price).toHaveCount(0);
          await expect(page.getByText(/37\.50/)).toHaveCount(0);
          expect(proposals).toHaveLength(0);
          await correct.press('Enter');
          await expect(price).toHaveValue('25.5');
          await expect(count).toHaveValue('8');
          await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
        } else {
          expect(reply.status()).toBe(200);
          const firstRead = read(await reply.json(), lost);
          expect(firstRead).toMatchObject({ id: input.id, revision: input.revision });
          expect(firstRead.value).toEqual({ units: '8', unit: 'DAY' });
          await full();
          const other = lost === 'list' ? 'exact' : 'list';
          const complete = routes.get(other)!;
          const intact = await complete.fetch();
          expect(intact.status()).toBe(200);
          expect(read(await intact.json(), other)).toMatchObject({ id: input.id, revision: input.revision, value: original });
          const confirmation = page.waitForRequest(r => r.method() === 'GET' && new URL(r.url()).pathname === exact);
          for (const [route, response] of [[complete, intact], [narrow, reply]] as const) {
            const seen = page.waitForResponse(r => r.request() === route.request());
            await route.fulfill({ response });
            routes.delete(route === complete ? other : lost);
            expect((await seen).status()).toBe(200);
          }
          const confirmed = await (await confirmation).response();
          expect(confirmed?.status()).toBe(200);
          expect(await confirmed!.json()).toMatchObject({ id: input.id, revision: input.revision, value: original });
          const summary = page.getByText(/^未送交的更正 · /);
          await expect(summary).toBeVisible();
          console.info('043 价量同版错位', lost, input.id, input.revision, input.target.elementId, await summary.textContent());
          await expect(summary).toContainText('单价 25.5');
          await expect(summary).toContainText('9 天');
          await expect(summary).not.toContainText('37.5');
          await expect(save).toHaveCount(0);
          await press(page, '重新读取');
          await expect(price).toHaveValue('25.5');
          await expect(count).toHaveValue('9');
          await expect(save).toBeEnabled();
        }
        expect(proposals.length).toBeGreaterThan(0);
        for (const request of proposals) {
          const body = request.postDataJSON();
          expect(body).toMatchObject({ inputId: input.id, expectedRevision: input.revision });
          expect(body.draft.value).toEqual({ ...original, units: lost === 'denied' ? '8' : '9' });
        }
        expect(writes).toHaveLength(0);
        expect(x.counts('once_input')).toEqual(before);
        console.info('043 同版重读废私稿', lost, input.id, input.revision, proposals.length, before.join('/'));
      } finally {
        hold = false;
        for (const route of routes.values()) await route.abort().catch(() => {});
        await page.unroute(match, intercept);
        page.off('request', watch);
        await background?.close();
      }
    });
  };
}

export async function refreshedMeasure(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, first) => {
    const revokeAll = await inputOperator(page, x, first);
    const read = (...fields: string[]) => x.grant('payroll.input.read', fields, []);
    await read('inputTarget', 'inputOperation', 'inputUnit');
    const rateRead = () => read('inputRate'), countRead = () => read('quantity');
    let revokeRate = await rateRead();
    const revokeCount = await countRead();
    await revokeAll();
    await x.grant('payroll.input.correct', [], ['inputUnit', 'inputRate', 'quantity']);
    await page.reload();
    await newMeasured(page, '月薪原额');
    const { result: input } = await write(page, '送交', 'inputs');
    expect(input.value).toEqual({ rate: '25.5', units: '8', unit: 'DAY' });
    await expect(page.locator('#payroll-result')).toHaveText(input.revision);
    await press(page, '返回');
    const before = x.counts('once_input');
    const save = button(page, '送交更正');
    const unit = page.getByRole('combobox', { name: '单位' });
    const price = page.getByLabel('单价'), count = page.getByLabel('数量');
    const preview = (key: string, value: string) => page.waitForResponse(r =>
      new URL(r.url()).pathname === queryPath && r.request().postDataJSON().draft?.value?.[key] === value);
    await page.locator('#correct-' + input.id).press('Enter');
    await expect(unit).toHaveText('天');
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
    const next = await changeUnit(rules, x, first, 'DAY', 'HOUR');
    const [old, fresh] = await Promise.all([
      preview('units', '9'),
      page.waitForResponse(r => new URL(r.url()).pathname === queryPath && !r.request().postDataJSON().draft),
      count.fill('9'),
    ]);
    expect(old.request().postDataJSON().draft.value).toEqual({ rate: '25.5', units: '9', unit: 'DAY' });
    for (const r of [old, fresh]) {
      expect(r.status()).toBe(200);
      expect(await r.json()).toMatchObject({ items: [{ elementId: input.target.elementId, units: ['HOUR'] }] });
    }
    await expect(unit).not.toHaveText(/天|HOUR/);
    await expect(save).toBeDisabled();
    await expect(price).toHaveValue('25.5');
    await expect(count).toHaveValue('9');
    await count.fill('8');
    const [selected] = await Promise.all([preview('unit', 'HOUR'), select(page, '单位', /^「HOUR」$/)]);
    expect(await selected.json()).toMatchObject({ items: [{ changedFields: ['inputUnit'] }] });
    await expect(save).toBeEnabled();
    const [draft] = await Promise.all([preview('rate', '37.50'), price.fill('37.50')]);
    expect(draft.status()).toBe(200);
    await expect(save).toBeEnabled();

    // Only defer the actual narrow read. Rights are already back by the
    // time the browser observes it, so only the next read can restore rate.
    await revokeRate();
    const path = '**' + exactPath(input);
    let resume!: () => void;
    const gate = new Promise<void>(resolve => { resume = resolve; });
    let delayed: { request: Request; code: number; body: Measured } | undefined;
    const hold = async (route: Route) => {
      const response = await route.fetch();
      delayed = { request: route.request(), code: response.status(), body: await response.json() };
      await gate;
      await route.fulfill({ response });
    };
    const proposals: unknown[] = [];
    const summary = async (value: { units?: string; rate?: string }) => {
      const text = day + ' · 附加 · ' + (value.rate ? '单价 25.5 · ' : '') + (value.units ? '8 天' : '单位 天');
      await expect(page.locator('#input-command').getByText(text, { exact: true })).toBeVisible();
    };
    const capture = (r: Request) => {
      if (new URL(r.url()).pathname !== queryPath) return;
      const value = r.postDataJSON().draft?.value;
      if (value) proposals.push(value);
    };
    page.on('request', capture);
    try {
      await page.route(path, hold, { times: 1 });
      await count.fill('10');
      await expect.poll(() => !!delayed).toBe(true);
      expect(delayed!.code).toBe(200);
      expect(delayed!.body).toMatchObject({ revision: input.revision, id: input.id });
      expect(delayed!.body.value).toEqual({ units: '8', unit: 'DAY' });
      revokeRate = await rateRead();
      const reread = page.waitForResponse(r => new URL(r.url()).pathname === exactPath(input) &&
        r.request() !== delayed!.request);
      const visible = preview('rate', '25.5');
      resume();
      const readAgain = await reread;
      expect(readAgain.status()).toBe(200);
      expect((await readAgain.json()).value).toEqual(input.value);
      expect((await visible).request().postDataJSON().draft.value).toEqual({ rate: '25.5', unit: 'HOUR', units: '10' });
      await expect(price).toHaveValue('25.5');
      await expect(count).toHaveValue('10');
      await expect(unit).toHaveText('「HOUR」');
      await expect(save).toBeEnabled();
      await summary(input.value);
      expect(JSON.stringify(proposals)).not.toContain('37.5');
    } finally {
      resume();
      await page.unroute(path, hold);
      page.off('request', capture);
    }
    const tab = await nativeTab(page);
    page.on('request', capture);
    const refresh = async (change: () => Promise<unknown>, expected: { unit: string; rate?: string; units?: string }) => {
      await focusTab(tab, page);
      await change();
      proposals.length = 0;
      const [response] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === exactPath(input)),
        focusTab(page, tab),
      ]);
      expect(response.status()).toBe(200);
      const row = await response.json();
      expect(row.revision).toBe(input.revision);
      expect(row.value).toEqual(expected);
      await expect(unit).toHaveText('「HOUR」');
      await summary(expected);
      await expect(save).toBeEnabled();
      expect(proposals.length).toBeGreaterThan(0);
      for (const value of proposals) expect(value).toEqual({ ...expected, unit: 'HOUR' });
    };
    try {
      await refresh(revokeCount, { rate: '25.5', unit: 'DAY' });
      await expect(count).toHaveCount(0);
      await expect(price).toHaveValue('25.5');
      await refresh(revokeRate, { unit: 'DAY' });
      await expect(count).toHaveCount(0);
      await expect(price).toHaveCount(0);
      await refresh(countRead, { units: '8', unit: 'DAY' });
      await expect(count).toHaveValue('8');
      await expect(price).toHaveCount(0);
      await refresh(rateRead, input.value);
      await expect(count).toHaveValue('8');
      await expect(price).toHaveValue('25.5');
    } finally {
      page.off('request', capture);
      await tab.close();
    }
    expect(x.counts('once_input')).toEqual(before);
    const saved = await write(page, '送交更正', 'revisions');
    expect(saved.command.expectedRevision).toBe(input.revision);
    expect(saved.command.value).toEqual({ units: '8', unit: 'HOUR', rate: '25.5' });
    expect(saved.result.value).toEqual(saved.command.value);
    await expect(page.locator('#payroll-result')).toHaveText(saved.result.revision);
    expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
    console.info('043 预览换单位及恢复', first.revision, next.revision, input.id, input.revision, saved.result.revision);
  });
}

export async function onlyUnit(page: Page, admin: Page) {
  const x = await sample(admin);
  await withRuleClerk(admin, x, async (rules, first) => {
    const removeCombined = await inputOperator(page, x, first);
    await x.read();
    const edit = () => x.grant('payroll.input.correct', [], ['inputUnit']);
    const removeEdit = await edit();
    await page.reload();
    await newMeasured(page, '月薪原额');
    const posted = await write(page, '送交', 'inputs');
    const input = posted.result;
    expect(input).toMatchObject(pair(first));
    const same = await measuredActions(page, input, false, () => press(page, '返回'));
    expect(same.value).toEqual({ unit: 'DAY', rate: '25.5', units: '8' });
    const second = await changeUnit(rules, x, first, 'DAY', 'HOUR');
    await measuredActions(page, input, true, () => page.reload());
    const before = x.counts('once_input');
    const open = page.locator('#correct-' + input.id);
    const save = button(page, '送交更正');
    const unit = page.getByRole('combobox', { name: '单位' });
    const rate = page.getByLabel('单价'), count = page.getByLabel('数量');
    const pick = async (value: { unit: string }) => {
      await expect(unit).toBeVisible();
      await expect(unit).not.toHaveText(/天|HOUR|班|次/);
      await expect(save).toBeDisabled();
      const [response] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === queryPath &&
          r.request().postDataJSON().draft?.value?.unit === value.unit),
        select(page, '单位', '「' + value.unit + '」'),
      ]);
      expect(response.request().postDataJSON().draft.value).toEqual(value);
      expect(response.status()).toBe(200);
      expect((await response.json()).items).toContainEqual(expect.objectContaining({
        elementId: input.target.elementId, units: [value.unit], changedFields: ['inputUnit'],
        availableForms: ['RATE_UNITS'], valueForms: ['RATE_UNITS'], directives: ['ADD'],
      }));
      await expect(save).toBeEnabled();
    };
    await open.press('Enter');
    await expect(rate).toHaveValue('25.5');
    await expect(count).toHaveValue('8');
    const full = { unit: 'HOUR', rate: '25.5', units: '8' };
    await pick(full);
    await removeEdit();
    const refused = await write(page, '送交更正', 'revisions', 403);
    expect(refused.command.value).toEqual(full);
    await expect(page.getByText(input.revision, { exact: true })).toBeVisible();
    await expect(save).toHaveCount(0);
    await press(page, '取消');
    await press(page, '放弃修改');
    await expect(page.locator('#original-' + input.id)).toBeVisible();
    await expect(open).toHaveCount(0);
    expect(x.counts('once_input')).toEqual(before);
    await edit();
    const grantRate = () => x.grant('payroll.input.read', ['inputRate'], []);
    const grantCount = () => x.grant('payroll.input.read', ['quantity'], []);
    await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputUnit'], []);
    const history: { record: Rule; rule: Rule; code: string }[] = [{ record: input, rule: first, code: 'DAY' }];
    let active = second;
    for (const [field, code] of [['full', 'HOUR'], ['rate', '班  次'], ['count', '天'], ['none', 'HOUR']]) {
      const prior = history[history.length - 1];
      if (field !== 'full') active = await changeUnit(rules, x, prior.rule, prior.code, code);
      const discard = field === 'rate' ? await grantRate() : field === 'count' ? await grantCount() : undefined;
      const showRate = field === 'rate' || field === 'full';
      const showCount = field === 'count' || field === 'full';
      const value = (unit: string) => ({ unit, ...(showRate && { rate: '25.5' }), ...(showCount && { units: '8' }) });
      const visible = async (record: Rule, rule: Rule, raw: string) => {
        const exact = await request(page, 'GET', exactPath(record));
        expect(exact.status).toBe(200);
        expect(exact.body).toMatchObject({ id: input.id, revision: record.revision, ...pair(rule) });
        expect(exact.body.value).toEqual(value(raw));
        const shown = raw === 'DAY' ? '天' : '「' + raw + '」';
        const label = day + ' · 附加 · ' + (showRate ? '单价 25.5 · ' : '') + (showCount ? '8 ' : '单位 ') + shown;
        const summary = page.getByText(label, { exact: true });
        await expect(summary).toBeVisible();
        expect(await summary.textContent()).toBe(label);
        await expect(page.getByText(rule.revision, { exact: true })).toBeVisible();
      };
      await page.reload();
      await open.press('Enter');
      await expect(unit).toBeVisible();
      await visible(prior.record, prior.rule, prior.code);
      await expect(rate).toHaveCount(showRate ? 1 : 0);
      await expect(count).toHaveCount(showCount ? 1 : 0);
      if (showRate) await expect(rate).toHaveValue('25.5');
      if (showCount) await expect(count).toHaveValue('8');
      await pick(value(code));
      const changed = await write(page, '送交更正', 'revisions');
      expect(changed.command.expectedRevision).toBe(prior.record.revision);
      expect(changed.command.value).toEqual(value(code));
      expect(changed.command.target).toEqual(input.target);
      expect(changed.result.value).toEqual(value(code));
      expect(changed.result).toMatchObject({ id: input.id, previousRevision: prior.record.revision, ...pair(active) });
      await expect(page.locator('#payroll-result')).toHaveText(changed.result.revision);
      await visible(changed.result, active, code);
      const after = x.counts('once_input');
      expect(after).toEqual([before[0], before[1] + history.length, before[2] + history.length]);
      history.push({ record: changed.result, rule: active, code });
      console.info('043 仅改单位', field, input.id, prior.record.revision, changed.result.revision,
        active.revision, after.join('/'));
      const aligned = await measuredActions(page, changed.result, false, () => press(page, '返回'));
      expect(aligned.value).toEqual(value(code));
      if (discard) await discard();
      if (field === 'full') await removeCombined();
    }
    await grantRate();
    await grantCount();
    for (const {record, rule, code} of history) {
      const read = await request(page, 'GET', exactPath(record));
      expect(read.status).toBe(200);
      expect(read.body).toMatchObject({ ...pair(rule), id: input.id, revision: record.revision, target: input.target,
        value: { rate: '25.5', units: '8', unit: code } });
    }
    expect(x.counts('once_input')).toEqual([before[0], before[1] + 4, before[2] + 4]);
  });
}
