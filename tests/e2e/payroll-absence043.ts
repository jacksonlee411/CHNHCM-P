import { randomUUID } from 'node:crypto';
import type { components } from '../../packages/api-client/src/schema';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { signIn } from './hire-fixture';
import { database } from './community-list-support.mjs';
import { entry, grantPay, postAwardFixture } from './compensation214-support';
import { addSecondaryPost, deskRow } from './payroll225-support';
import { button, day, month, sample, trialCount, write } from './payroll043-support';
import { checkReturn, openRow } from './catalog-return';
import { monthlyAllowance } from './payroll-awards043';

type Trial = components['schemas']['PayrollTrial'];
type Desk = components['schemas']['PayrollDesk'];
type Sample = Awaited<ReturnType<typeof sample>>;
const api = '/api/v1/payroll/';
const periodEnd = '2027-05-01';
const identifier = /^[0-9a-f-]{36}$/;
const rowLink = (page: Page, id: string) => page.locator('a[data-object-link][href*="assignment=' + id + '"]');
const listRow = (page: Page, id: string) => page.getByRole('row').filter({ has: rowLink(page, id) });
const historyLink = (page: Page, id: string) => page.locator('.payroll-trials a[href*="trial=' + id + '"]');
const back = (page: Page) => button(page, '返回工资工作台');
const total = (page: Page) => page.getByText('本期各岗应计合计', { exact: true });

function timeAdoptions(revision: string) {
  expect(revision).toMatch(identifier);
  return Number(database()("select count(*) from payroll.time_adoption where source_revision='" + revision + "'"));
}

async function readDesk(page: Page, period: string, id: string | null, act: () => Promise<unknown>) {
  const [r] = await Promise.all([page.waitForResponse(response => {
    const url = new URL(response.url());
    return url.pathname === api + 'workbench' && url.searchParams.get('assignment') === id &&
      url.searchParams.get('period') === period && url.searchParams.get('passive') !== 'true';
  }), act()]);
  expect(r.status()).toBe(200);
  const desk: Desk = await r.json();
  expect(desk.period).toBe(period);
  return desk.terms;
}

function trialResponse(page: Page, id?: string) {
  return page.waitForResponse(response => {
    const url = new URL(response.url());
    return response.request().method() === 'GET' && url.searchParams.get('passive') !== 'true' &&
      (id ? url.pathname === api + 'trials/' + id : /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(url.pathname));
  });
}

// Separate the payer-wide setting from the scope of the clerk entering a
// single amount. The maintenance authority must include both payroll groups.
async function permitAddition(admin: Page, x: Sample, group: Sample['group']) {
  const login = 'config-' + x.tag;
  const { target: actor } = await x.command('account.create', {
    login, displayName: '附加设置' + x.tag, owner: x.instanceId, password: 'admin1234567',
  });
  for (const scope of [x.group, group]) {
    await x.read(actor, scope);
    await x.grant('payroll.rule.maintain', [], ['payrollRule'], actor, scope);
  }
  for (const key of [actor, x.subjectId]) expect(key).toMatch(identifier);
  database()(`INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${actor}',scope_kind,scope_id,action,read_fields,write_fields
    FROM access.subject_grant WHERE principal_id='${x.subjectId}' AND action IN ('legalentity.read','legalpurpose.check')`);
  const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  try {
    const manager = await context.newPage();
    await signIn(manager, login);
    const path = 'payroll/payers/' + x.term.employerId + '/eligibility-override';
    const setting = await postAwardFixture(manager, path, { from: day, eligibilityOverride: true });
    expect(setting.revision).toMatch(identifier);
    const exact = await request(manager, 'GET', '/api/v1/' + path + '/revisions/' + setting.revision);
    expect(exact.status).toBe(200);
    expect(exact.body).toMatchObject({ payerId: x.term.employerId, from: day, eligibilityOverride: true, revision: setting.revision });
    return setting.revision;
  } finally { await context.close(); }
}

export async function fixedAddition(page: Page, admin: Page) {
  const x = await sample(admin);
  const main = x.term.assignment, period = x.calendar.periodId;
  const elementId = randomUUID();
  await x.register({ action: 'create', definitionId: x.definition.id, from: day, elements: [{
    id: elementId, code: 'MANUAL', name: '兼岗固定附加', method: 'FIXED', proration: 'NONE', amount: '100', months: [5],
  }] });
  const side = await addSecondaryPost(admin, x.term, day, x.term.gradeId);
  const group = await postAwardFixture(admin, 'payroll/groups', {
    code: 'GS' + x.tag, name: '兼岗组' + x.tag, employerId: x.term.employerId,
    definitionId: x.definition.id, from: entry, basis: 'CALENDAR', payDay: 11,
  });
  const calendar = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  expect(calendar.periodId).toBe(period);
  await postAwardFixture(admin, 'payroll/assignments/' + side + '/membership', {
    from: day, basis: '兼岗聘用', shares: [{ groupId: group.id, percent: '100', eligibility: 'BASE_ONLY' }],
  });
  const allowance = await monthlyAllowance(admin, side, '180');
  const { allowanceId, revision } = allowance.decision;
  expect(allowanceId).toMatch(identifier);
  expect(revision).toMatch(identifier);
  expect(allowance.decision.quote.componentId).toBe(allowance.component);
  expect(allowance.decision.quote.amount).toMatch(/^180(\.0+)?$/);
  const setting = await permitAddition(admin, x, group);
  x.allowAssignment();
  x.allowSalaryHistory();
  grantPay(x.instanceId, x.subject, side, ['read', 'history']);
  await x.grant('payroll.read', ['amount'], []);
  const readSide = () => x.grant('payroll.read', ['amount'], [], x.subject, group);
  const revoke = await readSide();
  await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], [], x.subject, group);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount'], x.subject, group);
  await signIn(page, x.login);
  const target = { assignmentId: side, calendarId: calendar.id, elementId, periodId: period, businessAt: '2027-04-20' };
  const choices = await request(page, 'POST', api + 'inputs/target-query', {
    periodId: period, businessAt: target.businessAt, directive: 'ADD',
  });
  expect(choices.status).toBe(200);
  expect(choices.body.items).toMatchObject([{ ...target, calendarRevision: calendar.revision,
    directives: ['ADD'], valueForms: ['AMOUNT'] }]);
  const command = { entryKey: randomUUID(), target, directive: 'ADD', value: { amount: '30' } };
  const input = await postAwardFixture(page, 'payroll/inputs', command);
  expect(input.id).toMatch(identifier);
  expect(input.revision).toMatch(identifier);
  const exact = await request(page, 'GET', api + 'inputs/' + input.id + '/revisions/' + input.revision);
  expect(exact.status).toBe(200);
  for (const value of [input, exact.body]) expect(value).toMatchObject({
    target, directive: 'ADD', value: command.value, id: input.id, revision: input.revision,
  });
  const batch = await postAwardFixture(admin, 'payroll/trial-batches', { assignments: [main, side], periodId: period });
  const wages: Trial[] = batch.trials;
  expect(wages).toHaveLength(2);
  const primary = wages.find(t => t.assignmentId === main)!, extra = wages.find(t => t.assignmentId === side)!;
  expect(primary.gross).toBe('8000.00');
  expect(extra.gross).toBe('30.00');
  expect(primary.id).not.toBe(extra.id);
  expect(extra.lines).toMatchObject([{ displayAmount: '30.00', resultItem: 'MANUAL', originalLine: 1 }]);
  for (const id of [x.instanceId, extra.id]) expect(id).toMatch(identifier);
  expect(database()(`SELECT i.input_id, t.input_revision FROM payroll.trial_calculation t
    JOIN payroll.once_input_revision i ON i.instance_id=t.instance_id AND i.revision=t.input_revision
    WHERE t.instance_id='${x.instanceId}' AND t.trial_id='${extra.id}' AND t.position=1`).trim())
    .toBe(input.id + '|' + input.revision);
  console.info('043 兼岗原件', main, primary.id, side, extra.id, allowanceId, revision, setting, input.id, input.revision);

  const counts = () => expect([trialCount(main), trialCount(side)]).toEqual([1, 1]);
  counts();
  let zero = '';
  function unchanged(body: Trial) {
    expect(body).toMatchObject({ id: extra.id, assignmentId: side, periodId: period, gross: '30.00', status: 'READY' });
    expect(body.lines).toMatchObject([{ originalLine: 1, displayAmount: '30.00' }]);
    expect(body.lines[0]).not.toHaveProperty('time');
    expect(body).not.toHaveProperty('absenceRevision');
    if (zero) expect(JSON.stringify(body)).not.toContain(zero);
  }
  const reload = () => page.reload();
  const returnToList = () => back(page).press('Enter');
  const open = (id: string) => () => rowLink(page, id).press('Enter');
  async function check(id: string | null, act: () => Promise<unknown>, both = true) {
    const rows = await readDesk(page, period, id, act);
    expect(rows.map(r => r.assignmentId).sort()).toEqual((id ? [id] : both ? [main, side] : [main]).sort());
    if (zero) expect(JSON.stringify(rows)).not.toContain(zero);
    for (const row of rows) {
      const first = row.assignmentId === main;
      const trial = first ? primary : extra;
      expect(row.latest).toMatchObject({ id: trial.id, status: 'READY', gross: trial.gross });
      expect(row.issue).toBeFalsy();
      if (both) expect(row.combinedGross).toBe('8030.00');
      else expect(row).not.toHaveProperty('combinedGross');
      const display = id ? page.locator('.payroll-trials tbody tr') : listRow(page, row.assignmentId);
      await expect(display).toHaveCount(1);
      await expect(display).toContainText('已试算');
      await expect(display).toContainText(first ? '8,000.00' : '30.00');
      if (id) {
        expect(row.trials).toEqual([row.latest]);
        await expect(historyLink(page, trial.id)).toBeVisible();
        if (both) {
          await expect(total(page)).toBeVisible();
          await expect(page.getByText('8,030.00 元', { exact: true })).toBeVisible();
        } else await expect(total(page)).toHaveCount(0);
      }
      if (id === side) {
        const decision = row.eligibility!.filter(e => e.componentId === allowance.component);
        expect(decision).toMatchObject([{ selection: 'BASE_ONLY', outcome: 'EXCLUDED', awardId: allowanceId, revision }]);
        const toggle = page.getByText('查看本期项目资格', { exact: true });
        await toggle.press('Enter');
        await expect(page.getByText(decision[0].name + ' · 资格组排除', { exact: true })).toBeVisible();
        await toggle.press('Enter');
      }
    }
    if (zero) expect(await page.locator('body').innerHTML()).not.toContain(zero);
    if (!both) {
      expect(JSON.stringify(rows)).not.toContain(extra.id);
      await expect(rowLink(page, side)).toHaveCount(0);
      await expect(page.getByText(/8,?030\.00/)).toHaveCount(0);
      expect(await page.locator('body').innerHTML()).not.toContain(extra.id);
    }
    console.info('043 固定附加现权', id || '列表', zero || '确认前', both, rows.map(r => r.latest!.id).join('/'));
  }
  await deskRow(page, x.name, main, month);
  await check(main, reload);
  await check(null, returnToList);
  await expect(rowLink(page, main)).toBeFocused();
  await check(side, open(side));
  const bookmark = new URL((await historyLink(page, extra.id).getAttribute('href'))!, page.url()).href;
  const [before] = await Promise.all([trialResponse(page, extra.id), historyLink(page, extra.id).press('Enter')]);
  expect(before.status()).toBe(200);
  unchanged(await before.json());
  await expect(page.getByRole('heading', { name: '试算结果', exact: true })).toBeVisible();
  await expect(page.locator('[data-result-item="MANUAL"]')).toContainText('30.00 元');
  await check(null, returnToList);
  await check(side, open(side));
  const confirmed = await postAwardFixture(admin, 'worktime/assignments/' + side + '/absence?month=' + month,
    { days: 0, dates: [] });
  zero = confirmed.revision;
  expect(zero).toMatch(identifier);
  expect(confirmed.days).toBe(0);
  expect(confirmed.dates ?? []).toEqual([]);
  const confirmation = '/api/v1/worktime/assignments/' + side + '/absence?month=' + month + '&revision=' + zero;
  const actual = await request(admin, 'GET', confirmation);
  expect(actual.status).toBe(200);
  expect(actual.body.record).toMatchObject({ revision: zero, days: 0 });
  expect((await request(page, 'GET', confirmation)).status).toBe(403);
  const authorized = await request(admin, 'GET', api + 'trials/' + extra.id);
  expect(authorized.status).toBe(200);
  unchanged(authorized.body);
  expect(timeAdoptions(zero)).toBe(0);
  await check(side, reload);
  await check(null, returnToList);
  await expect(rowLink(page, side)).toBeFocused();
  const link = rowLink(page, main);
  await link.focus();
  await expect(link).toBeInViewport();
  let position!: Awaited<ReturnType<typeof openRow>>;
  await check(main, async () => { position = await openRow(link); });
  await check(null, returnToList);
  await checkReturn(page, link, position);
  await check(side, open(side));
  const reopen = async (allowed: boolean) => {
    const [response] = await Promise.all([trialResponse(page, extra.id), page.goto(bookmark)]);
    expect(response.status()).toBe(allowed ? 200 : 404);
    const result = page.getByRole('heading', { name: '试算结果', exact: true });
    if (allowed) {
      unchanged(await response.json());
      await expect(result).toBeVisible();
      const field = (name: string) => page.locator('.object-detail-field').filter({ has: page.getByText(name, { exact: true }) });
      await expect(field('试算毛薪').getByText('30.00 元', { exact: true })).toBeVisible();
      await expect(field('状态').getByText('已试算', { exact: true })).toBeVisible();
      await expect(page.getByRole('link', { name: '查看数量原件' })).toHaveCount(0);
    } else {
      expect(await response.json()).toMatchObject({ code: 'M10_UNAVAILABLE' });
      await expect(page.getByText('所选工资资料不可用', { exact: true }).first()).toBeVisible();
      await expect(result).toHaveCount(0);
      await expect(page.locator('[data-result-item],.payroll-trials')).toHaveCount(0);
      await expect(total(page)).toHaveCount(0);
    }
    expect(await page.locator('body').innerHTML()).not.toContain(zero);
    console.info('043 固定附加原号', extra.id, response.status(), zero);
  };
  await reopen(true);
  await revoke();
  await reopen(false);
  await deskRow(page, x.name, main, month);
  await check(main, reload, false);
  await check(null, returnToList, false);
  await readSide();
  await check(null, reload);
  await check(main, open(main));
  await reopen(true);
  counts();
  expect(timeAdoptions(zero)).toBe(0);
  console.info('043 固定附加恢复', primary.id, extra.id, zero, position.grid, position.document, '8030.00', 0);
}

const middle = '2027-04-16';
const reason = '缺少本段适用的待遇资格或计划标准';
async function followPlan(admin: Page, x: Sample) {
  const fixed = { id: randomUUID(), code: 'ZERO', name: '按标准月津贴', nature: 'ALLOWANCE',
    method: 'FIXED', currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH', precision: 2,
    entitlement: 'ASSIGNMENT', amount: '0' };
  const other = { ...fixed, id: randomUUID(), code: 'OTHER', name: '另一种津贴', amount: '100' };
  const plan = await postAwardFixture(admin, 'compensation/plans', {
    action: 'CREATE', code: 'Z' + x.tag, effectiveDate: '2027-01-01',
    changes: { name: '随计划' + x.tag, scope: { mode: 'ENTERPRISE' }, components: [fixed] },
  });
  await postAwardFixture(admin, 'payroll/mappings', {
    componentId: fixed.id, purpose: 'RECURRING_ALLOWANCE', item: 'MEAL', from: entry,
    frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  const assignment = x.term.assignment;
  const decision = await postAwardFixture(admin, 'compensation/assignments/' + assignment + '/allowances', {
    planId: plan.objectId, planRevision: plan.revision, componentId: fixed.id,
    payAssignment: assignment, from: day, mode: 'FOLLOW',
  });
  await x.register({ action: 'create', definitionId: x.definition.id, from: day, elements: [{
    id: randomUUID(), code: 'ORIGINAL', name: '原额', method: 'ADOPTED_AMOUNT',
    proration: 'CALENDAR', sourceComponentId: fixed.id,
  }] });
  const path = 'compensation/plans/' + plan.objectId;
  const head = (v: { recordId: string; revision: string; sourceVersion: string }) => ({
    recordId: v.recordId, expectedVersion: v.sourceVersion, expectedRevision: v.revision,
  });
  return {
    fixed, decision,
    change: (tab: Page) => postAwardFixture(tab, path, {
      action: 'ADD', ...head(plan), effectiveDate: middle, changes: { components: [other] },
    }),
    restore: (prior: Parameters<typeof head>[0]) => postAwardFixture(admin, path, {
      action: 'CORRECT', ...head(prior), changes: { components: [fixed] },
    }),
  };
}

export async function missingStandard(page: Page, admin: Page) {
  const x = await sample(admin);
  const assignment = x.term.assignment, period = x.calendar.periodId;
  const plan = await followPlan(admin, x);
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  await signIn(page, x.login);
  const worktime = await postAwardFixture(admin, 'worktime/assignments/' + assignment + '/absence?month=' + month,
    { days: 1, dates: ['2027-04-09'] });
  const source = worktime.revision;
  expect(source).toMatch(identifier);
  const confirmation = '/api/v1/worktime/assignments/' + assignment + '/absence?month=' + month + '&revision=' + source;
  const actual = await request(admin, 'GET', confirmation);
  expect(actual.status).toBe(200);
  expect(actual.body.record).toMatchObject({ revision: source, days: 1, dates: ['2027-04-09'] });
  expect((await request(page, 'GET', confirmation)).status).toBe(403);
  const noTrial = () => {
    expect(trialCount(assignment)).toBe(0);
    expect(timeAdoptions(source)).toBe(0);
  };
  const run = (tab: Page) => button(tab, '执行试算');
  await deskRow(admin, x.name, assignment, month);
  await expect(run(admin)).toBeEnabled();
  noTrial();

  // Change the real plan after the operator has submitted, before Go receives
  // the POST. Neither the command, its idempotency key nor the reply is mocked.
  const path = api + 'assignments/' + assignment + '/trials';
  const setup = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  const match = (u: URL) => u.pathname === path;
  const rejected = async () => {
    const control = await setup.newPage();
    await signIn(control);
    await admin.bringToFront();
    let resume!: () => void;
    const wait = new Promise<void>(resolve => { resume = resolve; });
    await admin.route(match, async route => { await wait; await route.continue(); }, { times: 1 });
    const sent = admin.waitForRequest(r => r.method() === 'POST' && match(new URL(r.url())));
    const press = run(admin).press('Enter');
    const current = await sent;
    let change;
    try {
      expect(current.postDataJSON()).toMatchObject({ periodId: period });
      change = await plan.change(control);
    } finally { resume(); }
    await press;
    const response = await current.response();
    expect(response?.status()).toBe(409);
    expect(await response!.json()).toEqual({ code: 'M10_CONFLICT', message: reason });
    await expect(admin.locator('[role=alert][tabindex="-1"]')).toContainText(reason);
    const key = current.headers()['idempotency-key'];
    expect(key).toMatch(identifier);
    expect((await request(admin, 'GET', api + 'trial-receipts/' + key)).status).toBe(404);
    noTrial();
    console.info('043 缺标准拒算', assignment, plan.fixed.id, change.revision, source, key, 409, 0);
    return { change, key };
  };
  const { change: missing, key: rejectedKey } = await rejected().finally(() => setup.close());
  const sourceText = (tab: Page, from: string) => tab.locator('section.object-detail-section')
    .filter({ has: tab.getByRole('heading', { name: '本期工资输入', exact: true }) })
    .locator('p').filter({ hasText: plan.fixed.name + ' · ' + from });
  async function inspect(tab: Page, mayRun: boolean, restored: boolean) {
    const [term] = await readDesk(tab, period, assignment, () => tab.reload());
    expect(term).toMatchObject({ assignmentId: assignment, history: true, runAllowed: mayRun, canRun: mayRun && restored });
    expect(term).not.toHaveProperty('combinedGross');
    expect(term.latest).toBeUndefined();
    const sources = term.sources!.filter(s => s.componentId === plan.fixed.id);
    const amount = /^0(\.0+)?$/;
    expect(sources).toHaveLength(2);
    for (const [from, until] of [[day, middle], [middle, periodEnd]]) {
      const part = sources.find(s => s.from === from)!;
      expect(part).toMatchObject({ from, until, sourceId: plan.decision.allowanceId, frequency: 'MONTH' });
      const line = sourceText(tab, from);
      await expect(line).toBeVisible();
      if (from === middle && !restored) {
        expect(part).toMatchObject({ amount: '', issue: reason });
        await expect(line).toHaveText(plan.fixed.name + ' · ' + middle + ' 至 ' + periodEnd + ' 前');
        await expect(line.locator('..').getByRole('alert')).toContainText(reason);
      } else {
        expect(part.amount).toMatch(amount);
        expect(part.issue).toBeFalsy();
        await expect(line).toContainText(' · ' + part.amount + ' 元/月');
      }
    }
    if (mayRun) {
      if (restored) await expect(run(tab)).toBeEnabled();
      else await expect(run(tab)).toBeDisabled();
    } else await expect(run(tab)).toHaveCount(0);
    if (!restored) expect(term.issue).toBe(reason);
    else expect(term.issue).toBeFalsy();
    await expect(total(tab)).toHaveCount(0);
    if (tab === page) {
      expect(JSON.stringify(term)).not.toContain(source);
      expect(await tab.locator('body').innerHTML()).not.toContain(source);
      await expect(tab.getByRole('link', { name: '查看数量原件' })).toHaveCount(0);
    }
    if (restored) return;
    const [row] = await readDesk(tab, period, null, () => back(tab).press('Enter'));
    expect(row).toMatchObject({ assignmentId: assignment, canRun: false, issue: reason });
    expect(row).not.toHaveProperty('combinedGross');
    expect(JSON.stringify(row)).not.toContain(source);
    await expect(rowLink(tab, assignment)).toBeFocused();
    await expect(listRow(tab, assignment)).toContainText(reason);
    await expect(run(tab)).toHaveCount(0);
    console.info('043 缺标准重开', mayRun, term.canRun, row.issue);
  }
  await inspect(admin, true, false);
  await deskRow(page, x.name, assignment, month);
  await inspect(page, false, false);
  const denied = await request(page, 'POST', path, { periodId: period }, randomUUID());
  expect(denied.status).toBe(403);
  expect(JSON.stringify(denied.body)).not.toContain(source);
  noTrial();
  // Add only the ability to run, keeping the clerk without M08 quantity.
  const removeRun = await x.grant('payroll.run', [], []);
  await rowLink(page, assignment).press('Enter');
  await expect(run(page)).toBeDisabled();
  await inspect(page, true, false);
  const deniedKey = randomUUID();
  const conflict = await request(page, 'POST', path, { periodId: period }, deniedKey);
  expect(conflict.status).toBe(409);
  expect(conflict.body).toEqual({ code: 'M10_CONFLICT', message: reason });
  expect((await request(page, 'GET', api + 'trial-receipts/' + deniedKey)).status).toBe(404);
  noTrial();
  await removeRun();
  console.info('043 只增试算权', denied.status, deniedKey, conflict.status, 0);

  const corrected = await plan.restore(missing);
  await rowLink(admin, assignment).press('Enter');
  await expect(run(admin)).toBeEnabled();
  await inspect(admin, true, true);
  noTrial();
  const [read, sent] = await Promise.all([trialResponse(admin), write(admin, '执行试算', 'trials')]);
  expect(sent.key).toMatch(identifier);
  expect(sent.key).not.toBe(rejectedKey);
  expect(sent.result.submissionId).toBe(sent.key);
  expect(read.status()).toBe(200);
  const wage: Trial = await read.json();
  expect(wage.id).toBe(sent.result.id);
  const receipt = await request(admin, 'GET', api + 'trial-receipts/' + sent.key);
  expect(receipt.status).toBe(200);
  expect(receipt.body).toMatchObject({ id: wage.id, submissionId: sent.key, assignmentId: assignment, periodId: period });
  expect((await request(admin, 'GET', api + 'trial-receipts/' + rejectedKey)).status).toBe(404);
  const basis = wage.lines.find(line => line.resultItem === 'ABSENCE')!;
  const base = wage.lines.find(line => line.resultItem === 'BASIC')!;
  expect(base.adoptionId).toBeTruthy();
  expect(basis.time!.adoptionId).toMatch(identifier);
  const adopted = basis.time!.adoptionId;
  async function inspectWage(tab: Page, body: Trial, quantity: boolean) {
    expect(body).toMatchObject({ id: wage.id, assignmentId: assignment, periodId: period, gross: '7733.33', status: 'READY' });
    expect(body.lines[base.originalLine - 1]).toMatchObject({
      resultItem: 'BASIC', adoptionId: base.adoptionId, displayAmount: '8000.00',
    });
    const line = body.lines[basis.originalLine - 1];
    expect(line).toMatchObject({ originalLine: basis.originalLine, resultItem: 'ABSENCE', displayAmount: '-266.67' });
    const field = tab.locator('.object-detail-field').filter({ has: tab.getByText('试算毛薪', { exact: true }) });
    await expect(field.getByText('7,733.33 元', { exact: true })).toBeVisible();
    const section = tab.locator('[data-result-item="ABSENCE"]');
    await expect(section).toHaveCount(1);
    await expect(section.getByText('-266.67 元', { exact: true }).first()).toBeVisible();
    const opener = section.getByText('查看采用依据', { exact: true });
    await opener.press('Enter');
    await expect(section.getByText(wage.id + '/' + basis.originalLine, { exact: true })).toBeVisible();
    const sourceLink = section.getByRole('link', { name: '查看数量原件', exact: true });
    if (quantity) {
      expect(body.absenceRevision).toBe(source);
      expect(line.covered).toBe(1);
      expect(line.time).toMatchObject({ revision: source, adoptionId: adopted, days: 1, kind: 'absence' });
      await expect(sourceLink).toBeVisible();
      await expect(sourceLink).toHaveAttribute('href', new RegExp(source));
      await expect(section.getByText('1 天', { exact: true }).first()).toBeVisible();
      for (const key of [source, adopted]) await expect(section.getByText(key, { exact: true })).toBeVisible();
    } else {
      expect(body).not.toHaveProperty('absenceRevision');
      for (const key of ['time', 'covered', 'exact', 'mapping', 'calculation', 'amount', 'appliedSteps', 'adoptionId']) {
        expect(line).not.toHaveProperty(key);
      }
      await expect(sourceLink).toHaveCount(0);
      await expect(section.getByText(/已采用缺勤天数|数量采用号|数量来源修订|本段精确额|覆盖量|^1 天$/)).toHaveCount(0);
      for (const key of [source, adopted]) {
        expect(JSON.stringify(body)).not.toContain(key);
        expect(await tab.locator('body').innerHTML()).not.toContain(key);
      }
    }
    await opener.press('Enter');
  }
  await inspectWage(admin, wage, true);
  await rowLink(page, assignment).press('Enter');
  const link = historyLink(page, wage.id);
  await expect(link).toBeVisible();
  const [limited] = await Promise.all([trialResponse(page, wage.id), link.press('Enter')]);
  expect(limited.status()).toBe(200);
  await inspectWage(page, await limited.json(), false);
  expect(trialCount(assignment)).toBe(1);
  expect(timeAdoptions(source)).toBe(1);
  for (const id of [x.instanceId, assignment]) expect(id).toMatch(identifier);
  expect(database()(`SELECT id FROM payroll.time_adoption WHERE instance_id='${x.instanceId}'
    AND source_revision='${source}' AND assignment_id='${assignment}' AND month='${day}' AND kind='absence'`).trim())
    .toBe(adopted);
  console.info('043 缺标准补办', corrected.revision, sent.key, wage.id, basis.originalLine, source, adopted, wage.gross);
}
