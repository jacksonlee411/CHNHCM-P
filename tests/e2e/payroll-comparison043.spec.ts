import { randomUUID } from 'node:crypto';
import type { components } from '../../packages/api-client/src/schema';
import type { Request } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { grantPay, postAwardFixture } from './compensation214-support';
import { addSecondaryPost, deskRow, openDesk, payrollMenu, seedAward } from './payroll225-support';
import { database } from './community-list-support.mjs';
import { assertCheckingReplay, bodyScroll, focusForReturn, button, day, heldReplay, interruptReturn, month, sample, saveBeforeOriginal, returnFromSaved, trialCount, write } from './payroll043-support';
import { adoptedComparison, centComparison, outsideGross } from './payroll-awards043';
import { allowanceHistory } from './payroll-allowance-history043';
import { payrollCases, select } from './payroll043-cases';

async function inputOriginals(page: Page, admin: Page, interrupted = false) {
  const x = await sample(admin);
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  await x.read();
  const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
  const revoke = await x.grant('payroll.input.read', fields, []);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await x.grant('payroll.input.correct', [], fields);
  await x.grant('payroll.input.withdraw', [], []);
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: randomUUID(), code: 'SAME', name: '同日两笔', method: 'FIXED', amount: '100', proration: 'NONE', months: [5] }] });
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  async function add(value: string) {
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', /同日两笔/);
    await page.getByLabel('金额（元）').fill(value);
    const list = page.url();
    const moveFocus = !interrupted && value === '120';
    const saved = moveFocus ? await saveBeforeOriginal(page, 'inputs') : await write(page, '送交', 'inputs');
    if (moveFocus) await returnFromSaved(page, list);
    else {
      await expect(page.locator('#payroll-result')).toHaveText(saved.result.revision);
      await expect(page.locator('#payroll-result')).toBeFocused();
      await button(page, '返回').press('Enter');
    }
    await expect(page).toHaveURL(list);
    return saved.result;
  }
  async function run(gross: string) {
    const trial = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
      { periodId: x.calendar.periodId });
    expect(trial.gross).toBe(gross);
    console.info('043 两笔试算', trial.id, gross);
    return trial.id as string;
  }
  const first = await add('120'), second = await add('180');
  const before = await run('8300.00');
  await page.locator('#correct-' + first.id).press('Enter');
  await page.getByLabel('金额（元）').fill('130');
  const { result: changed } = await write(page, '送交更正', 'revisions');
  const after = await run('8310.00');
  const response = () => page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/comparison'));
  async function compare(previous: string, current: string) {
    await deskRow(page, x.name, x.term.assignment, month);
    await page.locator('.payroll-trials a[href*="trial=' + current + '"]').press('Enter');
    const [read] = await Promise.all([response(), page.locator('#compare-' + previous).press('Enter')]);
    const data = await read.json();
    expect(data).toMatchObject({ previousTrialId: previous, currentTrialId: current });
    return data;
  }
  const pair = await compare(before, after);
  expect(pair.difference).toBe('10.00');
  if (interrupted) {
    const original = pair.rows.find((r: { before?: { inputId?: string } }) => r.before?.inputId === first.id);
    const originalLink = page.getByRole('link', { name: '工资原行 ' + before + '/' + original.before.originalLine, exact: true });
    const prefix = 'payroll-line-' + before + '-';
    const inputLink = page.locator('#' + prefix + original.before.originalLine + '-input');
    const salary = (u: URL) => u.pathname === '/api/v1/payroll/workbench' &&
      u.searchParams.get('assignment') === x.term.assignment && u.searchParams.get('period') === x.calendar.periodId;
    await page.route(salary, route => route.abort('internetdisconnected'));
    const [blockedHistory] = await Promise.all([
      page.waitForRequest(r => salary(new URL(r.url()))),
      originalLink.press('Enter'),
    ]);
    await expect(page.locator('#payroll-read-error')).toContainText('无法读取历次工资核定的查看权限');
    await expect(inputLink).toBeVisible();
    await page.unroute(salary);
    const trials = '/api/v1/payroll/trials/';
    const attempts: string[] = [];
    const watch = (r: Request) => {
      if (r.url() === blockedHistory.url() || new URL(r.url()).pathname === trials + before) attempts.push(r.url());
    };
    page.on('request', watch);
    const [retry] = await Promise.all([
      page.waitForResponse(r => r.url() === blockedHistory.url()),
      button(page, '重新读取').press('Enter'),
    ]);
    expect(retry.status()).toBe(200);
    await expect(page.locator('a[id^="' + prefix + '"][id$="-source"][href*="awardRevision="]')).toBeVisible();
    page.off('request', watch);
    expect(attempts).toEqual([blockedHistory.url()]);
    await expect(inputLink).toBeVisible();
    console.info('043 原行权限局部恢复', before, original.before.originalLine, retry.status(), attempts.length);
    await inputLink.press('Enter');
    await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
    const fail = await interruptReturn(page, u => u.pathname === trials + before,
      () => button(page, '返回工资试算').press('Enter'));
    expect(await (await fail.recover()).json()).toMatchObject({ id: before });
    await expect(inputLink).toBeFocused();
    await expect(inputLink).toBeInViewport();
    const award = page.locator('a[id^="' + prefix + '"][id$="-source"][href*="awardRevision="]');
    await award.press('Enter');
    await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
    const history = await interruptReturn(page, u => u.pathname === '/api/v1/payroll/workbench' &&
      u.searchParams.get('assignment') === x.term.assignment && u.searchParams.get('period') === x.calendar.periodId,
    () => page.goBack());
    await expect(award).toHaveCount(0);
    await history.recover();
    await expect(award).toBeFocused();
    await expect(award).toBeInViewport();
    const back = () => button(page, '返回').press('Enter');
    const difference = await interruptReturn(page, u => u.pathname === trials + after + '/comparison' &&
      u.searchParams.get('previousTrialId') === before, back);
    expect(await (await difference.recover()).json()).toMatchObject({ previousTrialId: before, currentTrialId: after });
    await expect(originalLink).toBeFocused();
    await expect(originalLink).toBeInViewport();
    const workbench = await interruptReturn(page, u => u.pathname === trials + after, back);
    expect(await (await workbench.recover()).json()).toMatchObject({ id: after });
    await expect(page.locator('#compare-' + before)).toBeFocused();
    await expect(page.locator('#compare-' + before)).toBeInViewport();
    return;
  }
  const line = (row: { id: string; revision: string }, displayAmount: string) =>
    expect.objectContaining({ inputId: row.id, inputRevision: row.revision, displayAmount });
  expect(pair.rows).toContainEqual(expect.objectContaining({ change: 'PAIRED', difference: '10.00',
    before: line(first, '120.00'), current: line(changed, '130.00') }));
  expect(pair.rows).toContainEqual(expect.objectContaining({ change: 'PAIRED', difference: '0.00',
    before: line(second, '180.00'), current: line(second, '180.00') }));
  const adoptions = new Map<string, string>();
  for (const [side, trial, input] of [
    ['before', before, first], ['current', after, changed], ['before', before, second], ['current', after, second],
  ] as const) {
    const matched = pair.rows.find((r: Record<string, { inputRevision?: string }>) =>
      r[side]?.inputRevision === input.revision)[side];
    const ref = matched.adoptionId;
    expect(ref).toMatch(/^[a-f0-9-]{36}$/);
    expect(ref).not.toBe(input.revision);
    if (adoptions.has(input.revision)) expect(ref).toBe(adoptions.get(input.revision));
    adoptions.set(input.revision, ref);
    const anchor = page.getByRole('link', { name: '工资原行 ' + trial + '/' + matched.originalLine, exact: true });
    await expect(anchor.locator('..').getByText(ref, { exact: true })).toBeVisible();
    const scroll = await focusForReturn(page, anchor);
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/trials/' + trial)),
      anchor.press('Enter'),
    ]);
    expect(response.status()).toBe(200);
    const actual = await response.json();
    expect(actual.id).toBe(trial);
    const destination = page.locator('#payroll-line-' + trial + '-' + matched.originalLine);
    await expect(destination).toBeFocused();
    await expect(destination).toBeInViewport();
    expect(actual.lines[matched.originalLine - 1]).toMatchObject({
      originalLine: matched.originalLine, adoptionId: ref, calculation: { inputRevision: input.revision },
    });
    const row = page.locator('[data-result-item="SAME"]').filter({
      has: page.locator('#payroll-line-' + trial + '-' + matched.originalLine + '-input'),
    });
    await row.getByText('查看采用依据', { exact: true }).press('Enter');
    await expect(row.getByText(ref, { exact: true })).toBeVisible();
    console.info('043 工资采用号', trial, matched.originalLine, input.revision, ref);
    await button(page, '返回').press('Enter');
    await expect(anchor).toBeFocused();
    await expect(anchor).toBeInViewport();
    await expect.poll(() => bodyScroll(page)).toBe(scroll);
    console.info('043 返回差异', trial, matched.originalLine, scroll);
  }
  expect(new Set(adoptions.values()).size).toBe(3);
  const opener = page.getByRole('link', { name: '输入原件 ' + first.id + ' · ' + first.revision });
  for (let turn = 0; turn < 2; turn++) {
    await opener.focus();
    await opener.press('Enter');
    await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
    await button(page, '返回工资差异').press('Enter');
    await expect(opener).toBeFocused();
    await expect(opener).toBeInViewport();
  }
  const original = pair.rows.find((r: { before?: {inputId?: string} }) => r.before?.inputId === first.id);
  const originalLink = page.getByRole('link', { name: '工资原行 ' + before + '/' + original.before.originalLine, exact: true });
  await originalLink.press('Enter');
  const inputLink = page.locator('#payroll-line-' + before + '-' + original.before.originalLine + '-input');
  await expect(inputLink).toBeVisible();
  const once = page.locator('[data-result-item="SAME"]').filter({ has: inputLink });
  await expect(once).toHaveCount(1);
  await expect(once.getByText('原报价折算期数')).toHaveCount(0);
  await expect(once.getByText('覆盖量 / 完整期分母')).toHaveCount(0);
  await inputLink.press('Enter');
  await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
  await button(page, '返回工资试算').press('Enter');
  await expect(inputLink).toBeFocused();
  await button(page, '返回').press('Enter');
  await expect(originalLink).toBeFocused();
  await payrollMenu(page, '一次计薪输入');
  await page.locator('#withdraw-' + first.id).press('Enter');
  await write(page, '撤行', 'withdrawals');
  await button(page, '返回').press('Enter');
  const third = await add('130');
  const latest = await run('8310.00');
  const next = await compare(after, latest);
  expect(next.difference).toBe('0.00');
  expect(next.rows).toContainEqual(expect.objectContaining({ change: 'REMOVED', before: line(changed, '130.00') }));
  expect(next.rows).toContainEqual(expect.objectContaining({ change: 'ADDED', current: line(third, '130.00') }));
  await expect(page.getByText('新增', { exact: true })).toBeVisible();
  await expect(page.getByText('移除', { exact: true })).toBeVisible();
  await revoke();
  const [limited] = await Promise.all([response(), page.reload()]);
  const restricted = await limited.json();
  expect(restricted).toMatchObject({ previousTrialId: after, currentTrialId: latest, difference: '0.00' });
  for (const row of [first, second, changed, third]) {
    expect(JSON.stringify(restricted)).not.toContain(row.revision);
    expect(JSON.stringify(restricted)).not.toContain(row.id);
  }
  await expect(page.getByRole('link', { name: /^输入原件/ })).toHaveCount(0);
  await expect(page.getByRole('link', { name: new RegExp('工资原行 ' + latest) }).first()).toBeVisible();
  for (const ref of adoptions.values()) {
    expect(JSON.stringify(restricted)).not.toContain(ref);
    await expect(page.getByText(ref, { exact: true })).toHaveCount(0);
  }
  for (const trial of [before, after]) {
    const original = await request(page, 'GET', '/api/v1/payroll/trials/' + trial);
    expect(original.status).toBe(200);
    for (const ref of adoptions.values()) expect(JSON.stringify(original.body)).not.toContain(ref);
  }
}

async function replayRights(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  x.allowSalaryHistory();
  const removeSalary = await x.grant('payroll.read', ['amount'], []);
  const removeRule = await x.read();
  const inputRead = () => x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  const removeInput = await inputRead();
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  const elementId = randomUUID();
  const program = await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'REPLAY', name: '重演附加', method: 'FIXED', amount: '100', proration: 'NONE', months: [5] }] });
  await signIn(page, x.login);
  const input = await postAwardFixture(page, 'payroll/inputs', { entryKey: randomUUID(), directive: 'ADD',
    target: { assignmentId: x.term.assignment, periodId: x.calendar.periodId, calendarId: x.calendar.id,
      elementId, businessAt: day }, value: { amount: '120' } });
  const trial = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
    { periodId: x.calendar.periodId });
  expect(trial.gross).toBe('8120.00');
  const path = '/api/v1/payroll/trials/' + trial.id;
  const before = trialCount(x.term.assignment);
  expect(before).toBe(1);
  const replay = button(page, '按原快照重演');
  const row = page.locator('[data-result-item="REPLAY"]');
  const original = row.getByRole('link', { name: '查看输入原件' });
  await deskRow(page, x.name, x.term.assignment, month);
  const [initial] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === path),
    page.locator('.payroll-trials a[href*="trial=' + trial.id + '"]').press('Enter'),
  ]);
  const line = (await initial.json()).lines.find((l: {resultItem: string}) => l.resultItem === 'REPLAY');
  expect(line.calculation).toMatchObject({ programRevision: program.revision, inputRevision: input.revision });
  expect(line.adoptionId).toBeTruthy();
  async function inspectSource() {
    await expect(original).toBeVisible();
    for (const [heading, id] of [['查看本次计算', input.revision], ['查看采用依据', line.adoptionId]]) {
      await row.getByText(heading, { exact: true }).press('Enter');
      await expect(row.getByText(id, { exact: true })).toBeVisible();
    }
  }
  async function hidden() {
    await expect(original).toHaveCount(0);
    for (const id of [input.revision, line.adoptionId]) await expect(page.getByText(id, { exact: true })).toHaveCount(0);
  }
  await inspectSource();
  let release!: () => void, oldPoll: Request | undefined;
  const pause = new Promise<void>(resolve => { release = resolve; });
  await page.route('**' + path + '?**', async route => {
    const request = route.request();
    if (oldPoll || new URL(request.url()).searchParams.get('passive') !== 'true') return route.continue();
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    expect(JSON.stringify(await response.json())).toContain(input.revision);
    oldPoll = request;
    await pause;
    await route.fulfill({ response });
  });
  async function verify(kind: 'input' | 'rule' | 'full' | 'salary') {
    let unblock!: () => void, held = false, answered = false;
    const gate = new Promise<void>(resolve => { unblock = resolve; });
    const desk = '**/payroll/workbench?**';
    await page.route(desk, async route => {
      const url = new URL(route.request().url());
      if (answered && url.searchParams.get('assignment') === x.term.assignment && url.searchParams.get('passive') !== 'true') {
        held = true;
        await gate;
      }
      await route.continue();
    });
    try {
      const [answer, actual] = await Promise.all([
        page.waitForResponse(r => {
          if (new URL(r.url()).pathname !== path + '/replay') return false;
          answered = true;
          return true;
        }),
        heldReplay(page, trial.id),
      ]);
      expect(answer.request()).toBe(actual.request());
      if (kind === 'salary') expect([403, 404]).toContain(answer.status());
      else {
        expect(answer.status()).toBe(200);
        const data = await answer.json();
        expect(data).toMatchObject({ id: trial.id, gross: '8120.00' });
        for (const id of [input.revision, line.adoptionId]) {
          expect(JSON.stringify(data).includes(id)).toBe(kind === 'full');
        }
      }
      await expect.poll(() => held).toBe(true);
      await assertCheckingReplay(page);
      await hidden();
      await expect(row).toHaveCount(0);
      const fresh = kind === 'salary' ? undefined : page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname === path && url.searchParams.get('passive') !== 'true';
      });
      unblock();
      if (fresh) {
        const reopened = await fresh;
        expect(reopened.status()).toBe(200);
        const data = await reopened.json();
        expect(data.id).toBe(trial.id);
        expect(JSON.stringify(data).includes(input.revision)).toBe(kind === 'full');
        await expect(page.getByText('原快照重演毛薪 8,120.00 元', { exact: true })).toBeVisible();
        if (kind === 'full') await inspectSource();
        else {
          await hidden();
          await expect(row).toBeVisible();
          await expect(row.getByText('查看本次计算', { exact: true })).toHaveCount(0);
        }
      } else {
        await expect(page.getByRole('alert').or(page.getByText('本期未找到该任职的可读工资资料')).first()).toBeVisible();
        await expect(replay).toHaveCount(0);
        await expect(page.getByText(/8,120\.00|8120\.00/)).toHaveCount(0);
        await hidden();
      }
      console.info('043 重演现权', kind, trial.id, answer.status(), input.revision, line.adoptionId);
    } finally {
      unblock();
      await page.unroute(desk);
    }
  }
  try {
    await expect.poll(() => !!oldPoll, { timeout: 25000 }).toBe(true);
    await removeInput();
    await verify('input');
    const delivered = page.waitForResponse(r => r.request() === oldPoll);
    release();
    const old = await delivered;
    expect(old.status()).toBe(200);
    expect(JSON.stringify(await old.json())).toContain(input.revision);
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await hidden();
    await expect(row).toBeVisible();
    await expect(row.getByText('查看本次计算', { exact: true })).toHaveCount(0);
    console.info('043 重演后旧轮询实收', trial.id, old.status());
  } finally { release(); }
  await inputRead();
  await verify('full');
  await removeRule();
  await verify('rule');
  await x.read();
  await verify('full');
  await removeSalary();
  await verify('salary');
  expect(trialCount(x.term.assignment)).toBe(before);
}

async function comparisonRights(page: Page, admin: Page) {
  const x = await sample(admin);
  const other = await x.define('B' + x.tag);
  const run = () => postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
    { periodId: x.calendar.periodId });
  const before = await run();
  await postAwardFixture(admin, 'payroll/member-calendars', { groupId: other.group.id, month, payDate: '' });
  await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/membership', {
    from: day, expectedVersion: x.membership.revision, basis: '合成改归', shares: [{ groupId: other.group.id, percent: '100' }],
  });
  const current = await run();
  expect([before.lines[0].member.group.id, current.lines[0].member.group.id]).toEqual([x.group.id, other.group.id]);
  console.info('043 改归前后试算', before.id, current.id);
  x.allowAssignment();
  x.allowSalaryHistory();
  const revokeBefore = await x.grant('payroll.read', ['amount'], []);
  const revokeCurrent = await x.grant('payroll.read', ['amount'], [], undefined, other.group);
  await signIn(page, x.login);
  await deskRow(page, x.name, x.term.assignment, month);
  await page.locator('.payroll-trials a[href*="trial=' + current.id + '"]').press('Enter');
  const comparison = () => page.waitForResponse(r => {
    const url = new URL(r.url());
    return url.pathname === '/api/v1/payroll/trials/' + current.id + '/comparison'
      && url.searchParams.get('previousTrialId') === before.id;
  });
  const [both] = await Promise.all([comparison(), page.locator('#compare-' + before.id).press('Enter')]);
  expect(await both.json()).toMatchObject({ previousTrialId: before.id, currentTrialId: current.id });
  for (const id of [before.id, current.id]) {
    await expect(page.getByRole('link', { name: '工资原行 ' + id + '/1', exact: true })).toBeVisible();
  }
  await revokeBefore();
  const [one] = await Promise.all([comparison(), page.reload()]);
  const data = await one.json();
  expect(data.id).toBe(current.id);
  for (const key of ['previousTrialId', 'currentTrialId', 'rows', 'difference']) expect(data).not.toHaveProperty(key);
  expect(JSON.stringify(data)).not.toContain(before.id);
  await expect(page.getByRole('heading', { name: '工资试算', exact: true })).toBeVisible();
  await expect(page.getByText(current.id, { exact: true })).toBeVisible();
  await expect(page.getByText(/工资差异|合计差额|对应原行/)).toHaveCount(0);
  await expect(page.getByText(before.id)).toHaveCount(0);
  const { adoptionId, awardId, deliveryId } = data.lines[0];
  const source = page.locator('#payroll-line-' + current.id + '-1-source');
  async function evidence(history: boolean) {
    await expect(button(page, '按原快照重演')).toHaveCount(0);
    await page.getByText('查看采用依据', { exact: true }).first().press('Enter');
    for (const id of [current.id + '/1', adoptionId]) {
      expect(id).toBeTruthy();
      await expect(page.getByText(id, { exact: true })).toBeVisible();
    }
    for (const id of [awardId, deliveryId]) {
      expect(id).toBeTruthy();
      await expect(page.getByText(id, { exact: true })).toHaveCount(history ? 1 : 0);
    }
    if (history) await expect(source).toBeVisible();
    else await expect(source).toHaveCount(0);
  }
  await expect(source).toBeVisible();
  await evidence(true);
  async function reloadWithHistory(history: boolean) {
    const [answer, desk] = await Promise.all([comparison(), page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname === '/api/v1/payroll/workbench' && url.searchParams.get('assignment') === x.term.assignment
        && url.searchParams.get('period') === x.calendar.periodId && url.searchParams.get('passive') !== 'true';
    }), page.reload()]);
    expect(await answer.json()).toMatchObject({ id: current.id, lines: [expect.objectContaining({ adoptionId })] });
    expect(desk.status()).toBe(200);
    const body: Desk = await desk.json();
    expect(body).toMatchObject({ period: x.calendar.periodId, terms: [{ assignmentId: x.term.assignment }] });
    checkSummary(body.terms[0], current.id, '8000.00', history, true, '8000.00');
    expect(JSON.stringify(body)).not.toContain(before.id);
    await evidence(history);
    console.info('043 单侧核定历史', current.id, adoptionId, history);
  }
  for (const id of [x.instanceId, x.subject, x.term.assignment]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  database()(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${x.instanceId}' AND principal_id='${x.subject}'
    AND assignment_id='${x.term.assignment}' AND action='history'`);
  try { await reloadWithHistory(false); }
  finally { grantPay(x.instanceId, x.subject, x.term.assignment, ['history']); }
  await reloadWithHistory(true);
  await revokeCurrent();
  const [none] = await Promise.all([comparison(), page.reload()]);
  expect([403, 404]).toContain(none.status());
  await expect(page.getByText('所选试算暂时不可用')).toBeVisible();
  await expect(page.getByText(current.id)).toHaveCount(0);
  await expect(page.getByText(/8000|8,000|工资差异|合计差额/)).toHaveCount(0);
  await mixedHistory(page, admin, x, other.group, current.id, before.id);
}

type Desk = components['schemas']['PayrollDesk'];

function checkSummary(row: Desk['terms'][number], id: string, gross: string, history: boolean,
  detail: boolean, combined?: string) {
  expect(row.history).toBe(history);
  if (combined) expect(row.combinedGross).toBe(combined);
  else expect(row).not.toHaveProperty('combinedGross');
  if (history) {
    expect(row.latest).toMatchObject({ id, gross, status: 'READY' });
    if (detail) expect(row.trials).toEqual([row.latest]);
  } else {
    expect(row).not.toHaveProperty('latest');
    expect(JSON.stringify(row)).not.toContain(id);
  }
  if (!history || !detail) expect(row).not.toHaveProperty('trials');
}

// Keep the old group revoked. A different group on the same person's other
// post lets us remove just one current contributor without losing the reader.
async function mixedHistory(page: Page, admin: Page, x: Awaited<ReturnType<typeof sample>>,
  currentGroup: typeof x.group, current: string, previous: string) {
  const main = x.term.assignment, period = x.calendar.periodId;
  const side = await addSecondaryPost(admin, x.term, day, x.term.gradeId);
  const { group } = await x.define('S' + x.tag);
  await seedAward(admin, side, x.term.planId, day, '2200');
  await postAwardFixture(admin, 'payroll/assignments/' + side + '/membership', {
    from: day, basis: '兼岗聘用', shares: [{ groupId: group.id, percent: '100' }],
  });
  await postAwardFixture(admin, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  const second = await postAwardFixture(admin, 'payroll/assignments/' + side + '/trials', { periodId: period });
  expect(second).toMatchObject({ assignmentId: side, gross: '2200.00' });
  grantPay(x.instanceId, x.subject, side, ['read', 'history']);
  await x.grant('payroll.read', ['amount'], [], undefined, currentGroup);
  const readSide = () => x.grant('payroll.read', ['amount'], [], undefined, group);
  const revokeSide = await readSide();
  const counts = () => [trialCount(main), trialCount(side)];
  expect(counts()).toEqual([2, 1]);
  const link = (id: string) => page.locator('a[data-object-link][href*="assignment=' + id + '"]');
  const row = (id: string) => page.getByRole('row').filter({ has: link(id) });
  const total = page.getByText('本期各岗应计合计', { exact: true });
  const back = button(page, '返回工资工作台');
  const ready = page.getByRole('heading', { name: /本期(基本)?工资输入/ });
  const historyLink = page.locator('.payroll-trials a[href*="trial=' + current + '"]');
  const historySources = page.locator('a[id^="pay-source-"], a[href*="awardRevision="], a[href*="allowanceRevision="]');
  const original = (id: string) => page.waitForResponse(r => {
    const url = new URL(r.url());
    return url.pathname === '/api/v1/payroll/trials/' + id && url.searchParams.get('actions') === 'true'
      && url.searchParams.get('passive') !== 'true';
  });
  const result = page.getByRole('heading', { name: '试算结果', exact: true });
  async function project(id: string | null, action: () => Promise<unknown>, history: boolean, both: boolean) {
    const [reply] = await Promise.all([page.waitForResponse(r => {
      const u = new URL(r.url());
      return r.request().method() === 'GET' && u.pathname === '/api/v1/payroll/workbench'
        && u.searchParams.get('period') === period && u.searchParams.get('assignment') === id
        && u.searchParams.get('passive') !== 'true';
    }), action()]);
    expect(reply.status()).toBe(200);
    const desk: Desk = await reply.json();
    expect(desk.period).toBe(period);
    expect(JSON.stringify(desk)).not.toContain(previous);
    const ids = id ? [id] : both ? [main, side] : [main];
    expect(desk.terms.map(t => t.assignmentId).sort()).toEqual(ids.sort());
    if (!both) {
      for (const restricted of [side, second.id, '10200.00']) expect(JSON.stringify(desk)).not.toContain(restricted);
    }
    for (const item of desk.terms) {
      const primary = item.assignmentId === main;
      checkSummary(item, primary ? current : second.id, primary ? '8000.00' : '2200.00',
        !primary || history, !!id, both ? '10200.00' : undefined);
    }
    if (id) {
      await expect(ready).toBeVisible();
      if (both) {
        await expect(total).toBeVisible();
        await expect(page.getByText('10,200.00 元', { exact: true })).toBeVisible();
      } else {
        await expect(total).toHaveCount(0);
        await expect(page.getByText(/10,200|10200/)).toHaveCount(0);
      }
      if (id === main && !history) {
        await expect(page.locator('.payroll-trials, #workbench-results, a[href*="trial="]')).toHaveCount(0);
        await expect(page.getByText(/试算记录|已试算|本期工资来源|查看历次工资核定/)).toHaveCount(0);
        await expect(historySources).toHaveCount(0);
        await expect(page.getByText(current)).toHaveCount(0);
      } else {
        const trial = id === main ? current : second.id;
        await expect(page.locator('.payroll-trials a')).toHaveCount(1);
        await expect(page.locator('.payroll-trials a[href*="trial=' + trial + '"]')).toBeVisible();
        const record = page.locator('.payroll-trials tbody tr');
        await expect(record).toHaveCount(1);
        await expect(record).toContainText('已试算');
        await expect(record).toContainText(id === main ? '8,000.00' : '2,200.00');
      }
    } else {
      expect(desk.showHistory).toBe(history || both);
      await expect(link(main)).toBeVisible();
      if (history) {
        await expect(row(main)).toContainText('已试算');
        await expect(row(main)).toContainText('8,000.00');
      } else {
        await expect(row(main)).not.toContainText(/已试算|8,?000\.00|尚未试算/);
        await expect(row(main).locator('a[href*="trial="]')).toHaveCount(0);
        await expect(row(main)).not.toContainText(current);
      }
      if (both) {
        await expect(row(side)).toContainText('已试算');
        await expect(row(side)).toContainText('2,200.00');
      } else await expect(link(side)).toHaveCount(0);
    }
    console.info('043 工作台逐岗', id || '列表', history, both, desk.showHistory, desk.terms.length);
  }
  // Switching back to the payroll app after regrant opens its first page.
  // Finish that navigation before opening the desktop section menu again.
  if (await button(page, '切换应用').isVisible() && !await button(page, '工资核算').isVisible()) {
    const [list] = await Promise.all([page.waitForResponse(r => {
      const url = new URL(r.url());
      return r.request().method() === 'GET' && url.pathname === '/api/v1/payroll/workbench'
        && !url.searchParams.has('assignment') && url.searchParams.get('passive') !== 'true';
    }), openDesk(page)]);
    expect(list.status()).toBe(200);
    await expect(page).toHaveURL(url => url.pathname === '/payroll/workbench' && !!url.searchParams.get('period'));
  }
  await deskRow(page, x.name, main, month);
  await expect(historyLink).toBeVisible();
  const bookmark = async (id: string) => {
    const href = await page.locator('.payroll-trials a[href*="trial=' + id + '"]').getAttribute('href');
    expect(href).toBeTruthy();
    return new URL(href!, page.url()).href;
  };
  const mainURL = await bookmark(current);
  const reload = () => page.reload();
  const toList = () => back.press('Enter');
  const open = (id: string) => () => link(id).press('Enter');
  database()(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${x.instanceId}' AND principal_id='${x.subject}'
    AND assignment_id='${main}' AND action='history'`);
  try {
    await project(main, reload, false, true);
    await project(null, toList, false, true);
    await expect(link(main)).toBeFocused();
    await project(null, reload, false, true);
    await project(side, open(side), false, true);
    const sideURL = await bookmark(second.id);
    await project(null, toList, false, true);
    await expect(link(side)).toBeFocused();
    await project(main, open(main), false, true);
    const [exact] = await Promise.all([original(current), page.goto(mainURL)]);
    expect(exact.status()).toBe(200);
    expect(await exact.json()).toMatchObject({ id: current, assignmentId: main, periodId: period, gross: '8000.00' });
    await expect(result).toBeVisible();
    await expect(page.getByText('8,000.00 元', { exact: true }).first()).toBeVisible();
    await expect(page.locator('.payroll-trials')).toHaveCount(0);
    await expect(historySources).toHaveCount(0);
    await project(null, toList, false, true);
    await project(main, open(main), false, true);
    await revokeSide();
    await project(main, reload, false, false);
    await project(null, toList, false, false);
    await expect(link(main)).toBeFocused();
    const [hidden, denied] = await Promise.all([page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname === '/api/v1/payroll/workbench' && url.searchParams.get('assignment') === side
        && url.searchParams.get('period') === period && url.searchParams.get('passive') !== 'true';
    }), original(second.id), page.goto(sideURL)]);
    for (const response of [hidden, denied]) {
      expect(response.status()).toBe(404);
      expect(await response.json()).toEqual({ code: 'M10_UNAVAILABLE', message: '所选工资资料不可用' });
    }
    await expect(page.getByText('所选工资资料不可用', { exact: true })).toBeVisible();
    await expect(result).toHaveCount(0);
    await expect(page.locator('.payroll-trials, a[href*="trial="]')).toHaveCount(0);
    await expect(historySources).toHaveCount(0);
    await expect(page.getByText(second.id)).toHaveCount(0);
    await expect(page.getByText(/2,?200\.00|10,?200\.00/)).toHaveCount(0);
    await project(null, toList, false, false);
    console.info('043 逐岗原号', current, exact.status(), second.id, hidden.status(), denied.status());
    await readSide();
    await project(null, reload, false, true);
  } finally { grantPay(x.instanceId, x.subject, main, ['history']); }
  await project(null, reload, true, true);
  await project(main, open(main), true, true);
  await expect(historyLink).toBeVisible();
  expect(counts()).toEqual([2, 1]);
  console.info('043 同人两岗历史', main, current, side, second.id, '10200.00', counts().join('/'));
}

async function firstDeskRead(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  const revoke = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  await signIn(page, x.login);
  const path = '/api/v1/payroll/inputs/access';
  const access = (url: URL) => url.pathname === path;
  await page.route(access, route => route.abort('internetdisconnected'));
  await deskRow(page, x.name, x.term.assignment, month);
  const retry = button(page, '重新读取'), opener = page.locator('#workbench-inputs');
  await expect(retry).toBeVisible();
  await expect(opener).toHaveCount(0);
  await page.unroute(access);
  const calls: string[] = [];
  const count = (r: Request) => {
    const pathname = new URL(r.url()).pathname;
    if (pathname === path || pathname === '/api/v1/payroll/workbench') calls.push(pathname);
  };
  page.on('request', count);
  const [recovered] = await Promise.all([page.waitForResponse(r => access(new URL(r.url()))), retry.press('Enter')]);
  expect(recovered.status()).toBe(200);
  expect((await recovered.json()).read).toBe(true);
  await expect(opener).toBeVisible();
  await expect(page.locator('#payroll-back')).toBeFocused();
  page.off('request', count);
  expect(calls).toEqual([path]);
  await revoke();
  const [current] = await Promise.all([page.waitForResponse(r => access(new URL(r.url()))), page.reload()]);
  expect(current.status()).toBe(200);
  expect((await current.json()).read).toBeFalsy();
  await expect(page.getByRole('heading', { name: /本期(基本)?工资输入/ })).toBeVisible();
  await expect(opener).toHaveCount(0);
  await expect(retry).toHaveCount(0);
  console.info('043 工作台首次输入权限重试', x.term.assignment, calls.length, '撤读不重试');
}

async function inputDeskReturn(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  x.allowSalaryHistory();
  const elementId = randomUUID();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'DESK', name: '工作台补贴', method: 'FIXED', amount: '80', proration: 'NONE' }] });
  await x.grant('payroll.read', ['amount'], []);
  const revoke = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  await signIn(page, x.login);
  await deskRow(page, x.name, x.term.assignment, month);
  const opener = page.locator('#workbench-inputs');
  async function open() {
    await opener.press('Enter');
    await expect(page.getByText('暂无输入记录')).toBeVisible();
  }
  const back = () => button(page, '返回工资工作台').press('Enter');
  for (const path of ['workbench', 'inputs/access']) {
    await open();
    const fail = await interruptReturn(page, u => u.pathname === '/api/v1/payroll/' + path, back);
    await fail.recover();
    await expect(opener).toBeFocused();
    await expect(opener).toBeInViewport();
  }
  const before = x.counts('once_input');
  const stopSubmit = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await open();
  await button(page, '清除任职和日历筛选').press('Enter');
  await button(page, '新建').press('Enter');
  const date = page.getByLabel('业务日');
  const [choices] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/inputs/target-query')
      && r.request().postDataJSON().businessAt === day),
    date.fill(day),
  ]);
  expect(choices.status()).toBe(200);
  expect(choices.request().postDataJSON()).toMatchObject({ periodId: x.calendar.periodId, search: '' });
  await expect(page).toHaveURL(url => url.searchParams.get('periodId') === x.calendar.periodId &&
    !url.searchParams.has('assignmentId') && !url.searchParams.has('calendarId'));
  await expect(page.getByLabel('查找任职、日历或项目')).toHaveValue('');
  expect((await choices.json()).items).toContainEqual(expect.objectContaining({
    assignmentId: x.term.assignment, periodId: x.calendar.periodId, calendarId: x.calendar.id, elementId,
  }));
  await expect(date).toHaveValue(day);
  await expect(page.getByRole('combobox', { name: '所属期' })).toContainText(month);
  await button(page, '取消').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await expect(button(page, '新建')).toBeFocused();
  await expect(button(page, '新建')).toBeInViewport();
  await expect(button(page, '清除任职和日历筛选')).toHaveCount(0);
  await back();
  await expect(opener).toBeFocused();
  await stopSubmit();
  expect(x.counts('once_input')).toEqual(before);
  await open();
  await revoke();
  const [access] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/inputs/access'), back(),
  ]);
  expect(await access.json()).toMatchObject({ read: false });
  await expect(opener).toHaveCount(0);
  await expect(page.locator('#payroll-back')).toBeFocused();
  await expect(page.locator('#payroll-back')).toBeInViewport();
}

async function historyReturn(page: Page, admin: Page, selected = false) {
  const x = await sample(admin);
  const assignment = x.term.assignment;
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  const trial = selected && await postAwardFixture(admin, 'payroll/assignments/' + assignment + '/trials',
    { periodId: x.calendar.periodId });
  await signIn(page, x.login);
  await deskRow(page, x.name, assignment, month);
  if (trial) {
    await page.locator('.payroll-trials a[href*="trial=' + trial.id + '"]').press('Enter');
    await expect(page).toHaveURL(u => u.searchParams.get('trial') === trial.id);
    await expect(page.locator('#payroll-line-' + trial.id + '-1')).toBeVisible();
  }
  const location = new URL(page.url());
  expect(location.searchParams.has('trial')).toBe(selected);
  const heading = page.locator('summary').filter({ hasText: /查看历次工资核定|本期工资来源/ });
  await heading.press('Enter');
  const link = page.locator('details a[id^="pay-source-"][href*="awardRevision="]');
  await expect(link).toHaveCount(1);
  const opener = await link.getAttribute('id');
  const href = new URL((await link.getAttribute('href'))!, page.url());
  const revision = href.searchParams.get('awardRevision');
  expect(revision).toBeTruthy();
  expect(href.searchParams.get('award')).toBe(x.award.awardId);
  expect(revision).toBe(x.award.revision);
  const open = async () => {
    await link.press('Enter');
    await expect(page).toHaveURL(url => url.searchParams.get('awardRevision') === revision);
    await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
  };
  const back = button(page, '返回工资工作台');
  await open();
  await back.press('Enter');
  await expect(link).toBeFocused();
  await expect(link).toHaveAttribute('id', opener!);
  await expect(link).toBeInViewport();
  await open();
  const past = (url: URL) => url.pathname === '/api/v1/payroll/assignments/' + assignment;
  let interrupted = 0;
  await page.route(past, async r => { interrupted++; await r.abort('internetdisconnected'); }, { times: 1 });
  await page.goBack();
  const retry = button(page, '重新读取');
  await expect(page.getByRole('alert').filter({ has: retry })).toBeFocused();
  expect(interrupted).toBe(1);
  await retry.press('Enter');
  await expect(link).toBeFocused();
  await expect(link).toBeInViewport();
  await open();
  for (const id of [x.instanceId, x.subject, assignment]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  database()(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${x.instanceId}' AND principal_id='${x.subject}'
    AND assignment_id='${assignment}' AND action='history'`);
  const reads: Request[] = [];
  const capture = (r: Request) => { if (past(new URL(r.url()))) reads.push(r); };
  page.on('request', capture);
  try {
    const [desk] = await Promise.all([
      page.waitForRequest(r => {
        const url = new URL(r.url());
        return r.method() === 'GET' && url.pathname === '/api/v1/payroll/workbench' &&
          url.searchParams.get('assignment') === assignment;
      }),
      back.press('Enter'),
    ]);
    const answer = await desk.response();
    expect(answer?.status()).toBe(200);
    expect(await answer!.json()).toMatchObject({ terms: [{ assignmentId: assignment, history: false }] });
    await expect(page).toHaveURL(location.href);
    await expect(heading).toHaveCount(0);
    await expect(link).toHaveCount(0);
    if (!selected) await expect(page.getByText(revision!, { exact: false })).toHaveCount(0);
    else await expect(page.locator('a[href*="awardRevision="]')).toHaveCount(0);
    const fallback = page.locator('#payroll-back');
    await expect(fallback).toBeVisible();
    console.info('043 历史入口收回', assignment, revision, opener, interrupted, reads.length);
    await expect(fallback).toBeFocused();
    const position = await fallback.evaluate(async button => {
      await new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done())));
      const { top, bottom } = button.getBoundingClientRect();
      return { top, bottom, height: innerHeight, scroll: document.scrollingElement!.scrollTop };
    });
    console.info('043 回退按钮位置', selected, position);
    await expect(fallback).toBeFocused();
    await expect(fallback).toBeInViewport();
    expect(position.top).toBeGreaterThanOrEqual(0);
    expect(position.bottom).toBeLessThanOrEqual(position.height);
    expect(reads).toHaveLength(0);
    console.info('043 现期返回获焦', assignment, revision, reads.length);
  } finally {
    page.off('request', capture);
    grantPay(x.instanceId, x.subject, assignment, ['history']);
  }
}

payrollCases([
  ['工资差异与原行中断后回原号', (page, admin) => inputOriginals(page, admin, true)],
  ['工作台首开输入权限中断原位恢复', firstDeskRead],
  ['工作台输入入口回程中断与撤读', inputDeskReturn],
  ['已选试算返回核定入口及迟到历史', (page, admin) => historyReturn(page, admin, true)],
  ['工资原件返回时仅撤历史读', historyReturn],
  ['半月分位差异按两侧工资原行返回', centComparison],
  ['差异追至两笔输入原件', inputOriginals],
  ['原额接管前后工资与待遇及切段', adoptedComparison],
  ['差异两侧权限与收回', comparisonRights],
  ['次月撤发后工资原行与差异逐侧收回旧津贴依据', allowanceHistory],
  ['重演后来源收窄及工资撤读', replayRights],
  ['毛薪后月津贴改编号及分币原行', outsideGross],
]);
