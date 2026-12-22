import { bootstrap, loginName } from './access-manager-support';
import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { postAwardFixture } from './compensation214-support';
import { deskRow, payrollMenu } from './payroll225-support';
import { button, day, month, sample, trialCount, write } from './payroll043-support';
import { recheckWorktime } from './payroll-worktime043';
import { payrollCases, select } from './payroll043-cases';
import { fixedAddition, missingStandard } from './payroll-absence043';
import { stoppedDraft } from './payroll-draft043';

async function inputEffects(page: Page, admin: Page) {
  const x = await sample(admin);
  const elementId = randomUUID();
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.read();
  await x.maintain();
  await x.grant('payroll.read', ['amount'], []);
  const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
  await x.grant('payroll.input.read', fields, []);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  const operationOnly = await x.grant('payroll.input.correct', [], ['inputOperation']);
  await x.grant('payroll.input.withdraw', [], []);
  await signIn(page, x.login);
  await postAwardFixture(page, 'payroll/rules', {
    definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'MEAL', name: '固定餐补', method: 'FIXED', amount: '100', proration: 'NONE', months: [5] }],
  });
  async function check(gross: string, amounts: string[], outcome: string, text: string) {
    const result = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials', { periodId: x.calendar.periodId });
    expect(result.gross).toBe(gross);
    expect(result.lines.filter((l: { resultItem: string }) => l.resultItem === 'MEAL')
      .map((l: { displayAmount: string }) => l.displayAmount).sort()).toEqual(amounts);
    console.info('043 试算', outcome, result.id, result.gross);
    await deskRow(page, x.name, x.term.assignment, month);
    const [read] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/trials/' + result.id)),
      page.locator('.payroll-trials a[href*="trial=' + result.id + '"]').press('Enter'),
    ]);
    const original = await read.json();
    expect(original.calculationDecisions).toContainEqual(expect.objectContaining({ outcome, elementId }));
    await expect(page.getByText(new RegExp(' · ' + text + '$')).first()).toBeVisible();
  }
  async function submit(label: string, amount?: string) {
    await payrollMenu(page, '一次计薪输入');
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    if (label !== '附加') await select(page, '计薪指令', label);
    await select(page, '任职、工资日历与项目', /固定餐补/);
    if (label === '覆盖') {
      await page.getByLabel('金额（元）').fill(amount!);
      await expect(button(page, '送交')).toBeDisabled();
      await page.getByRole('combobox', { name: '覆盖对象' }).click();
      await expect(page.getByRole('option')).toHaveCount(1);
      await page.getByRole('option').press('Enter');
    }
    if (amount != null) await page.getByLabel('金额（元）').fill(amount);
    else await expect(page.getByLabel('金额（元）')).toHaveCount(0);
    const row = await write(page, '送交', 'inputs');
    await expect(page.getByText(row.result.revision, { exact: true })).toBeVisible();
    if (label === '覆盖') expect(row.command.overrideTarget).toBeTruthy();
    await button(page, '返回').press('Enter');
    return row.result;
  }
  await check('8000.00', [], 'GENERATION_EXCLUDED', '生成条件未满足');
  await submit('覆盖', '300');
  await check('8300.00', ['300.00'], 'OVERRIDDEN', '已覆盖');
  const zero = await submit('本实例按零计算');
  await check('8300.00', ['0.00', '300.00'], 'ZERO', '本实例按零计算');
  const input = '/api/v1/payroll/inputs';
  const beforeStops = x.counts('once_input');
  async function actions(canCorrect: boolean) {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === input),
      payrollMenu(page, '一次计薪输入'),
    ]);
    expect(response.status()).toBe(200);
    const row = (await response.json()).items.find((item: { id: string }) => item.id === zero.id);
    expect(row).toMatchObject({ revision: zero.revision, directive: 'ZERO', target: zero.target });
    expect(row.actions.slice().sort()).toEqual(canCorrect ? ['correct', 'withdraw'] : ['withdraw']);
    await expect(page.locator('#original-' + zero.id)).toBeVisible();
    await expect(page.locator('#withdraw-' + zero.id)).toBeEnabled();
    await expect(page.locator('#correct-' + zero.id)).toHaveCount(canCorrect ? 1 : 0);
    console.info('043 算零行上动作', zero.id, zero.revision, row.actions.slice().sort().join('/'));
  }
  await actions(false);
  const path = input + '/' + zero.id + '/revisions/' + zero.revision;
  const [originalZero] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === path),
    page.locator('#original-' + zero.id).press('Enter'),
  ]);
  expect(originalZero.status()).toBe(200);
  expect(await originalZero.json()).toMatchObject({ id: zero.id, revision: zero.revision, directive: 'ZERO', target: zero.target });
  await expect(page.locator('#payroll-result')).toHaveText(zero.revision);
  // No correction button exists here. Check the same clerk's API result separately.
  const limited = await request(page, 'POST', input + '/target-query', {
    inputId: zero.id, expectedRevision: zero.revision, periodId: x.calendar.periodId, businessAt: day,
    directive: 'STOP', stopUntil: '', draft: {},
  });
  expect(limited.status).toBe(200);
  const offered = limited.body.items.find((row: { elementId: string }) => row.elementId === elementId);
  expect(offered).toMatchObject({ assignmentId: x.term.assignment, calendarId: x.calendar.id, businessAt: day, directives: [] });
  expect(offered).not.toHaveProperty('changedFields');
  const refusedKey = randomUUID();
  const limitedStop = { expectedRevision: zero.revision, directive: 'STOP', target: zero.target };
  const refused = await request(page, 'POST', input + '/' + zero.id + '/revisions', limitedStop, refusedKey);
  expect(refused.status).toBe(403);
  expect(refused.body.code).toBe('M10_FORBIDDEN');
  expect(x.counts('once_input')).toEqual(beforeStops);
  console.info('043 仅指令改停止拒写', zero.id, zero.revision, refusedKey, refused.status, beforeStops.join('/'));
  await operationOnly();
  await x.grant('payroll.input.correct', [], ['inputOperation', 'inputTarget']);
  await page.goto('/');
  await actions(true);
  expect(x.counts('once_input')).toEqual(beforeStops);
  await page.locator('#correct-' + zero.id).press('Enter');
  await select(page, '计薪指令', '停止处理');
  await select(page, '任职、工资日历与项目', /固定餐补/);
  const counts = (n: number) => [beforeStops[0], beforeStops[1] + n, beforeStops[2] + n];
  expect(zero.target).toMatchObject({ assignmentId: x.term.assignment, elementId, businessAt: day,
    calendarId: x.calendar.id, periodId: x.calendar.periodId });
  const stop = await write(page, '送交更正', 'revisions');
  expect(stop.command).toMatchObject(limitedStop);
  expect(stop.key).not.toBe(refusedKey);
  expect(stop.command).not.toHaveProperty('value');
  expect(stop.command).not.toHaveProperty('stopUntil');
  await expect(page.getByText(stop.result.revision, { exact: true })).toBeVisible();
  const initialStop = await request(page, 'GET', input + '/receipts/correct/' + stop.key);
  expect(initialStop.status).toBe(200);
  for (const row of [stop.result, initialStop.body]) {
    expect(row).toMatchObject({ id: zero.id, previousRevision: zero.revision, revision: stop.result.revision,
      target: zero.target, directive: 'STOP' });
    expect(row).not.toHaveProperty('stopUntil');
  }
  expect(x.counts('once_input')).toEqual(counts(1));
  const end = '2027-05-01';
  const versions = [{ revision: stop.result.revision, until: '' }];
  // Both versions stop all of April. The exact entered end date still changes.
  for (const until of [end, '']) {
    const prior = versions[versions.length - 1];
    await button(page, '返回').press('Enter');
    const read = (cut: string, hasDraft: boolean) => page.waitForRequest(r => {
      if (new URL(r.url()).pathname !== input + '/target-query') return false;
      const q = r.postDataJSON();
      return q.inputId === zero.id && q.expectedRevision === prior.revision &&
        q.directive === 'STOP' && q.stopUntil === cut && ('draft' in q) === hasDraft;
    });
    const [initial, unchanged] = await Promise.all([
      read(prior.until, false), read(prior.until, true),
      page.locator('#correct-' + zero.id).press('Enter'),
    ]);
    expect(unchanged.postDataJSON().draft).toEqual({});
    for (const sent of [initial, unchanged]) {
      const reply = await sent.response();
      expect(reply?.status()).toBe(200);
      const row = (await reply!.json()).items.find((r: { elementId: string }) => r.elementId === elementId);
      expect(row).toMatchObject({ businessAt: day, directives: [] });
      expect(row).not.toHaveProperty('changedFields');
      expect(row).not.toHaveProperty('valueForms');
    }
    const date = page.getByLabel('停止至该日前');
    await expect(date).toHaveValue(prior.until);
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
    await expect(button(page, '送交更正')).toBeDisabled();
    const [listing] = await Promise.all([read(until, false), date.fill(until)]);
    const listed = await listing.response();
    expect(listed?.status()).toBe(200);
    const unselected = (await listed!.json()).items.find((r: { elementId: string }) => r.elementId === elementId);
    expect(unselected.directives).toEqual([]);
    expect(unselected).not.toHaveProperty('changedFields');
    expect(unselected).not.toHaveProperty('valueForms');
    const [sent] = await Promise.all([
      read(until, true),
      select(page, '任职、工资日历与项目', /固定餐补/),
    ]);
    const reply = await sent.response();
    expect(reply?.status()).toBe(200);
    expect(sent.postDataJSON().draft).toEqual({});
    const row = (await reply!.json()).items.find((r: { elementId: string }) => r.elementId === elementId);
    expect(row).toMatchObject({ businessAt: day, directives: ['STOP'], changedFields: ['inputTarget'] });
    expect(row).not.toHaveProperty('valueForms');
    console.info('043 停止截止预览', prior.revision, initial.postDataJSON().stopUntil || '空',
      sent.postDataJSON().stopUntil || '清空', row.changedFields.join('/'));
    const { command, result, key } = await write(page, '送交更正', 'revisions');
    expect(command).toMatchObject({ expectedRevision: prior.revision, directive: 'STOP', target: zero.target });
    expect(command).not.toHaveProperty('value');
    if (until) expect(command.stopUntil).toBe(until);
    else expect(command).not.toHaveProperty('stopUntil');
    expect(result).toMatchObject({ id: zero.id, directive: 'STOP', previousRevision: prior.revision, target: zero.target });
    expect(versions.map(v => v.revision)).not.toContain(result.revision);
    expect(result.stopUntil ?? '').toBe(until);
    await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    await expect(page.locator('#payroll-result')).toBeFocused();
    if (until) await expect(page.getByText(until, { exact: true })).toBeVisible();
    else await expect(page.getByText(end, { exact: true })).toHaveCount(0);
    const receipt = await request(page, 'GET', input + '/receipts/correct/' + key);
    expect(receipt.status).toBe(200);
    expect(receipt.body).toMatchObject({ id: zero.id, revision: result.revision });
    expect(receipt.body.stopUntil ?? '').toBe(until);
    expect(x.counts('once_input')).toEqual(counts(versions.length + 1));
    console.info('043 停止截止更正', zero.id, key, prior.revision, result.revision, until || '清空', beforeStops.join('/'));
    versions.push({ revision: result.revision, until });
  }
  for (const { revision, until } of versions) {
    const original = await request(page, 'GET', input + '/' + zero.id + '/revisions/' + revision);
    expect(original.status).toBe(200);
    expect(original.body).toMatchObject({ id: zero.id, revision, directive: 'STOP' });
    expect(original.body.stopUntil ?? '').toBe(until);
  }
  await check('8000.00', [], 'STOPPED', '停止处理');
  await payrollMenu(page, '一次计薪输入');
  await page.locator('#withdraw-' + zero.id).press('Enter');
  const withdraw = await write(page, '撤行', 'withdrawals');
  expect(withdraw.command.expectedRevision).toBe(versions[2].revision);
  expect(withdraw.command).not.toHaveProperty('stopUntil');
  await expect(page.getByText(withdraw.result.revision, { exact: true })).toBeVisible();
  const exact = await request(page, 'GET', input + '/' + zero.id + '/revisions/' + withdraw.result.revision);
  const receipt = await request(page, 'GET', input + '/receipts/withdraw/' + withdraw.key);
  expect([exact.status, receipt.status]).toEqual([200, 200]);
  for (const row of [withdraw.result, exact.body, receipt.body]) {
    expect(row).toMatchObject({ id: zero.id, revision: withdraw.result.revision, previousRevision: versions[2].revision,
      withdrawn: true, target: zero.target });
    expect(row).not.toHaveProperty('stopUntil');
  }
  expect(x.counts('once_input')).toEqual(counts(4));
  console.info('043 算零转停止至撤行', zero.id, zero.revision, stop.key, withdraw.key, counts(4).join('/'));
  await check('8300.00', ['300.00'], 'OVERRIDDEN', '已覆盖');
  await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/membership', {
    from: day, expectedVersion: x.membership.revision, basis: '合成资格排除',
    shares: [{ groupId: x.group.id, percent: '100', eligibility: 'BASE_ONLY' }],
  });
  await check('8000.00', [], 'INELIGIBLE', '资格排除');
  await postAwardFixture(page, 'payroll/payers/' + x.term.employerId + '/eligibility-override',
    { from: day, eligibilityOverride: true });
  await check('8300.00', ['300.00'], 'OVERRIDDEN', '已覆盖');
  x.allowCalendarSetup();
  await postAwardFixture(page, 'payroll/member-calendars', {
    groupId: x.group.id, month, payDate: '', expectedVersion: x.calendar.revision, excludedElements: [elementId],
  });
  await check('8000.00', [], 'CALENDAR_EXCLUDED', '工资日历排除');
}

async function noQuantity(page: Page, admin: Page) {
  bootstrap();
  const x = await sample(admin);
  const item = { id: randomUUID(), code: 'SHIFT', name: '出勤津贴', method: 'PER_UNIT', proration: 'NONE',
    unit: 'DAY', quantityKind: 'attendance', rate: '25.50' };
  const first = await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [item],
  });
  await signIn(page);
  await deskRow(page, x.name, x.term.assignment, month);
  const trial = button(page, '执行试算');
  await expect(page.getByText(/待补.*出勤数量|待补.*来源|来源.*待补|工资来源.*待|计薪依据待核/).first()).toBeVisible();
  await expect(trial).toBeDisabled();
  const url = 'worktime/assignments/' + x.term.assignment + '/attendance?month=' + month;
  const confirmation = await postAwardFixture(admin, url, { days: 0, dates: [] });
  await page.reload();
  const pressed = Date.now();
  const [read, posted] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' &&
      /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(new URL(r.url()).pathname)),
    write(page, '执行试算', 'trials'),
  ]);
  const received = Date.now();
  expect(read.status()).toBe(200);
  const original = await read.json();
  expect(original.id).toBe(posted.result.id);
  const row = page.locator('[data-result-item="SHIFT"]');
  const zero = row.getByText('0.00 元', { exact: true }).first();
  function restricted(trial: { gross: string; lines: { resultItem: string }[] }) {
    expect(trial.gross).toBe('8000.00');
    const shift = trial.lines.filter(line => line.resultItem === 'SHIFT');
    expect(shift).toEqual([expect.objectContaining({ displayAmount: '0.00' })]);
    expect(shift[0]).not.toHaveProperty('time');
    expect(shift[0]).not.toHaveProperty('calculation');
  }
  restricted(posted.result);
  restricted(original);
  await expect(zero).toBeVisible();
  await expect(row.getByText('已采用出勤天数')).toHaveCount(0);
  console.info('043 出勤明确零', confirmation.revision, posted.result.id, '执行至同号读取及后续可见毫秒', received - pressed, Date.now() - received);

  async function reread() {
    // Only the new document's active read can establish the changed field
    // projection. A poll from the old document can finish during a reload.
    await page.reload({ waitUntil: 'commit' });
    const [trial] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return r.request().method() === 'GET' && url.pathname === '/api/v1/payroll/trials/' + posted.result.id &&
          url.searchParams.get('passive') !== 'true';
      }).then(response => {
        expect(response.status()).toBe(200);
        return response.json();
      }),
      page.waitForLoadState('load'),
    ]);
    expect(trial.id).toBe(posted.result.id);
    await expect(zero).toBeVisible();
    return trial;
  }
  const ctx = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  try {
    const manager = await ctx.newPage();
    await signIn(manager, loginName);
    const revoke = await x.grant('payroll.rule.read', ['payrollRule'], [], x.subjectId, x.group, manager);
    try {
      const granted = await reread();
      expect(granted.lines).toContainEqual(expect.objectContaining({ resultItem: 'SHIFT', displayAmount: '0.00',
        time: expect.objectContaining({ revision: confirmation.revision, days: 0 }),
        calculation: expect.objectContaining({ quantity: '0' }) }));
      const shift = granted.lines.find((line: { resultItem: string }) => line.resultItem === 'SHIFT');
      const basic = granted.lines.find((line: { resultItem: string }) => line.resultItem === 'BASIC');
      expect(basic.mapping).toMatchObject({ revision: expect.stringMatching(/^[a-f0-9-]{36}$/), factor: 1 });
      const baseRow = page.locator('[data-result-item="BASIC"]');
      await expect(baseRow.getByText('原报价折算期数', { exact: true })).toBeVisible();
      await expect(baseRow.locator('.object-detail-field').filter({ hasText: '原报价折算期数' })
        .getByText('1', { exact: true })).toBeVisible();
      expect(shift.mapping?.revision).toBeFalsy();
      await expect(row.getByText('原报价折算期数')).toHaveCount(0);
      expect(shift.covered).toBe(30);
      expect(shift.calculation.coverage).toBe('1');
      await expect(row.getByText('覆盖量 / 完整期分母')).toHaveCount(0);
      await row.getByText('查看本次计算', { exact: true }).press('Enter');
      await expect(row.getByText('覆盖比例', { exact: true })).toBeVisible();
      console.info('043 出勤采用', granted.id, '覆盖', shift.covered, '实际', shift.calculation.quantity);
      await expect(row.getByText('已采用出勤天数')).toBeVisible();
      await expect(row.getByText('0 天', { exact: true })).toBeVisible();
    } finally { await revoke(); }
    restricted(await reread());
    await expect(row.getByText('已采用出勤天数')).toHaveCount(0);
  } finally { await ctx.close(); }
  await splitAttendance(page, admin, x, first, item, confirmation.revision);
}

// Keep payroll and rule rights fixed while withdrawing only the source read.
async function splitAttendance(page: Page, admin: Page, x: Awaited<ReturnType<typeof sample>>,
  first: { id: string; revision: string }, item: { id: string; rate: string }, zero: string) {
  const assignment = x.term.assignment, middle = '2027-04-16';
  const path = 'worktime/assignments/' + assignment + '/attendance?month=' + month;
  const total = await postAwardFixture(admin, path, { days: 22, dates: [], expectedRevision: zero });
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.read();
  await x.grant('payroll.read', ['amount'], []);
  await x.grant('payroll.run', [], []);
  const name = '按段出勤' + x.tag;
  const { target: role } = await x.command('role.add', {
    version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['worktime.attendance.read'] },
    newScope: { kind: 'scope', name: name + '范围', targetKind: 'payroll_source_assignment', targetId: assignment },
    newFields: { kind: 'fields', name: name + '字段', readFields: ['quantity'] },
  });
  const grant = () => x.command('grant.issue', { subject: x.subject, role, configId: role, source: 'duty' });
  const granted = await grant();
  await button(page, '退出').press('Enter');
  await expect(page.getByLabel('登录名')).toBeVisible();
  await signIn(page, x.login);
  const run = button(page, '执行试算');
  const back = button(page, '返回工资工作台');
  const link = page.locator('a[data-object-link][href*="' + assignment + '"]');
  const missing = '期间内待遇或计薪归属分段，请在出勤月结补齐实际日期';
  const generic = '计薪依据待核';
  const before = trialCount(assignment);
  type Shift = { resultItem: string; originalLine: number; from: string; displayAmount: string;
    calculation: { programRevision: string; quantity: string; fullQuantity: string };
    time: { revision: string; adoptionId: string; days: number } };
  const readTrial = (id?: string) => page.waitForResponse(r => {
    const url = new URL(r.url());
    return r.request().method() === 'GET' && url.searchParams.get('passive') !== 'true' &&
      (id ? url.pathname === '/api/v1/payroll/trials/' + id : /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(url.pathname));
  });
  function rows(body: { lines: Shift[] }, id: string, gross: string) {
    expect(body).toMatchObject({ id, gross, assignmentId: assignment, periodId: x.calendar.periodId });
    return body.lines.filter(l => l.resultItem === 'SHIFT').map(line => {
      expect(line.originalLine).toBe(body.lines.indexOf(line) + 1);
      expect(line.time.adoptionId).toMatch(/^[0-9a-f-]{36}$/);
      const { originalLine, from, displayAmount, calculation, time } = line;
      return { originalLine, from, displayAmount, calculation, time };
    });
  }
  async function calculate(gross: string) {
    const [opened, { result }] = await Promise.all([readTrial(), write(page, '执行试算', 'trials')]);
    expect(opened.status()).toBe(200);
    const lines = rows(result, result.id, gross);
    expect(rows(await opened.json(), result.id, gross)).toEqual(lines);
    return { id: result.id as string, lines };
  }
  await deskRow(page, x.name, assignment, month);
  const prior = await calculate('8561.00');
  expect(prior.lines).toMatchObject([{ from: day, displayAmount: '561.00',
    time: { days: 22, revision: total.revision },
    calculation: { programRevision: first.revision, quantity: '22', fullQuantity: '22' } }]);
  const shift = page.locator('[data-result-item="SHIFT"]');
  await expect(shift.getByText('561.00 元', { exact: true })).toBeVisible();
  await back.press('Enter');
  const next = await x.register({ definitionId: x.definition.id, action: 'insert', id: first.id,
    expectedRevision: first.revision, from: middle, elements: [{ ...item, rate: '27.00' }] });
  async function pending(visible: boolean) {
    const issue = visible ? missing : generic;
    const source = await request(page, 'GET', '/api/v1/' + path + '&revision=' + total.revision);
    expect(source.status).toBe(visible ? 200 : 403);
    if (visible) expect(source.body.record).toMatchObject({ revision: total.revision, days: 22 });
    await deskRow(page, x.name, assignment, month, async () => {
      const response = await page.waitForResponse(r => {
        const url = new URL(r.url());
        return r.request().method() === 'GET' && url.pathname === '/api/v1/payroll/workbench' &&
          url.searchParams.get('assignment') === assignment && url.searchParams.get('period') === x.calendar.periodId &&
          url.searchParams.get('passive') !== 'true';
      });
      expect(response.status()).toBe(200);
      const desk = await response.json();
      expect(desk.terms.find((t: { assignmentId: string }) => t.assignmentId === assignment))
        .toMatchObject({ runAllowed: true, canRun: false, issue });
      if (!visible) expect(JSON.stringify(desk)).not.toContain('补齐实际日期');
    });
    await expect(page.getByText(issue, { exact: true })).toBeVisible();
    await expect(page.getByText(visible ? generic : missing, { exact: true })).toHaveCount(0);
    await expect(run).toBeDisabled();
    const denied = await request(page, 'POST', '/api/v1/payroll/assignments/' + assignment + '/trials',
      { periodId: x.calendar.periodId }, randomUUID());
    expect(denied.status).toBe(409);
    expect(denied.body).toEqual({ code: 'M10_CONFLICT', message: issue });
    expect(trialCount(assignment)).toBe(before + 1);
    await back.press('Enter');
    const row = page.getByRole('row').filter({ has: link });
    await expect(row.getByText(issue, { exact: true })).toBeVisible();
    await expect(row.getByText(visible ? generic : missing, { exact: true })).toHaveCount(0);
    await expect(row.getByRole('button', { name: '执行试算', exact: true })).toHaveCount(0);
    console.info('043 分段缺日', prior.id, total.revision, source.status, denied.status, issue);
  }
  await pending(true);
  await x.command('grant.revoke', { subject: x.subject, id: granted.target, revision: 1 });
  await pending(false);
  await grant();
  const dates = [1, 2, 5, 6, 7, 8, 9, 12, 13, 14, 15, 16, 19, 20, 21, 22, 23, 26, 27, 28, 29, 30]
    .map(n => month + '-' + String(n).padStart(2, '0'));
  const dated = await postAwardFixture(admin, path, { days: 22, dates, expectedRevision: total.revision });
  await deskRow(page, x.name, assignment, month);
  await expect(run).toBeEnabled();
  await expect(page.getByText(/补齐实际日期|计薪依据待核/)).toHaveCount(0);
  const result = await calculate('8577.50');
  expect(result.id).not.toBe(prior.id);
  expect(dated.revision).not.toBe(total.revision);
  expect(result.lines).toHaveLength(2);
  const adoption = result.lines[0].time.adoptionId;
  expect(adoption).not.toBe(prior.lines[0].time.adoptionId);
  await expect(shift).toHaveCount(2);
  for (const [start, rule, amount] of [[day, first.revision, '280.50'], [middle, next.revision, '297.00']]) {
    const line = result.lines.find(l => l.from === start)!;
    expect(line).toMatchObject({ displayAmount: amount, time: { days: 22, revision: dated.revision, adoptionId: adoption },
      calculation: { quantity: '11', fullQuantity: '22', programRevision: rule } });
    const row = shift.filter({ has: page.getByRole('heading', { name: new RegExp(start + ' 起') }) });
    await expect(row.getByText(amount + ' 元', { exact: true })).toBeVisible();
    await expect(row.getByText('11 天', { exact: true })).toBeVisible();
    await expect(row.getByText('22 天', { exact: true })).toHaveCount(0);
    console.info('043 分段补日', result.id, line.originalLine, start, rule, dated.revision, adoption, amount);
  }
  const [reopened] = await Promise.all([
    readTrial(prior.id),
    page.locator('.payroll-trials a[href*="trial=' + prior.id + '"]').press('Enter'),
  ]);
  expect(reopened.status()).toBe(200);
  expect(rows(await reopened.json(), prior.id, '8561.00')).toEqual(prior.lines);
  await expect(shift).toHaveCount(1);
  await expect(shift.getByText('561.00 元', { exact: true })).toBeVisible();
  await expect(shift.getByText('22 天', { exact: true })).toBeVisible();
  expect(trialCount(assignment)).toBe(before + 2);
  console.info('043 分段旧号', prior.id, prior.lines[0].originalLine, first.revision, total.revision,
    prior.lines[0].time.adoptionId, before, before + 2);
}

async function attendanceOriginals(page: Page, admin: Page) {
  bootstrap();
  const x = await sample(admin);
  const june = '2027-06', start = june + '-01';
  await postAwardFixture(admin, 'payroll/member-calendars', { groupId: x.group.id, month: june, payDate: '' });
  await x.register({ definitionId: x.definition.id, action: 'create', from: start, elements: [{
    id: randomUUID(), code: 'MEALDAY', name: '出勤餐补', method: 'PER_UNIT', proration: 'NONE',
    unit: 'DAY', quantityKind: 'attendance', rate: '25.50',
  }] });
  const ctx = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  try {
    const manager = await ctx.newPage();
    await signIn(manager, loginName);
    const revoke = await x.grant('payroll.rule.read', ['payrollRule'], [], x.subjectId, x.group, manager);
    try {
      await signIn(page);
      await deskRow(page, x.name, x.term.assignment, june);
      await expect(button(page, '执行试算')).toBeDisabled();
      const path = 'worktime/assignments/' + x.term.assignment + '/attendance';
      let expectedRevision = '';
      async function check(days: number, amount: string, gross: string) {
        const time = await postAwardFixture(admin, path + '?month=' + june, { days, dates: [], expectedRevision });
        expectedRevision = time.revision;
        await page.reload();
        const [opened, { result }] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'GET' &&
            /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(new URL(r.url()).pathname)),
          write(page, '执行试算', 'trials'),
        ]);
        expect(opened.status()).toBe(200);
        expect((await opened.json()).id).toBe(result.id);
        expect(result.gross).toBe(gross);
        expect(result.lines).toContainEqual(expect.objectContaining({ resultItem: 'MEALDAY', displayAmount: amount,
          time: expect.objectContaining({ revision: expectedRevision, days }) }));
        const meal = page.locator('[data-result-item="MEALDAY"]');
        await expect(meal.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
        await expect(meal.getByText('已采用出勤天数')).toBeVisible();
        await expect(meal.getByText(days + ' 天', { exact: true })).toBeVisible();
        console.info('043 六月餐补', days, time.revision, result.id, gross);
        return { id: result.id, revision: expectedRevision };
      }
      await check(0, '0.00', '8000.00');
      await button(page, '返回工资工作台').press('Enter');
      await deskRow(page, x.name, x.term.assignment, june);
      const prior = await check(22, '561.00', '8561.00');
      await button(page, '返回工资工作台').press('Enter');
      await deskRow(page, x.name, x.term.assignment, june);
      const latest = await check(20, '510.00', '8510.00');
      const [compare] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/comparison')),
        page.locator('#compare-' + prior.id).press('Enter'),
      ]);
      const pair = await compare.json();
      expect(pair).toMatchObject({ previousTrialId: prior.id, currentTrialId: latest.id, difference: '-51.00' });
      const meal = pair.rows.find((r: { before?: {resultItem: string} }) => r.before?.resultItem === 'MEALDAY');
      expect(meal).toMatchObject({ change: 'PAIRED', difference: '-51.00' });
      for (const [side, original, days] of [[meal.before, prior, 22], [meal.current, latest, 20]] as const) {
        const line = page.getByRole('link', { name: '工资原行 ' + original.id + '/' + side.originalLine, exact: true });
        await line.press('Enter');
        const link = page.locator('[data-result-item="MEALDAY"]').getByRole('link', { name: '查看数量原件' });
        const [source] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/attendance') &&
            new URL(r.url()).searchParams.get('revision') === original.revision),
          link.press('Enter'),
        ]);
        expect((await source.json()).record).toMatchObject({ revision: original.revision, days });
        await expect(page.getByText(days + ' 天', { exact: true })).toBeVisible();
        await button(page, '返回工资试算').press('Enter');
        await expect(link).toBeFocused();
        await expect(link).toBeInViewport();
        await button(page, '返回').press('Enter');
        await expect(line).toBeFocused();
      }
    } finally { await revoke(); }
  } finally { await ctx.close(); }
}

payrollCases([
  ['停止草稿整期和显式截止冲突及跨付款主体撤读', stoppedDraft, 'focus'],
  ['六月餐补与数量原件', attendanceOriginals],
  ['出勤实撤后重新确认与原工资', recheckWorktime('attendance', 0)],
  ['零天缺勤实撤后重新确认与原工资', recheckWorktime('absence', 0)],
  ['一天缺勤实撤后重新确认与原工资', recheckWorktime('absence', 1)],
  ['覆盖算零停止及资格', inputEffects],
  ['出勤缺量与明确零', noQuantity],
  ['固定附加未用缺勤', fixedAddition],
  ['待遇标准缺口与缺勤扣减', missingStandard, 'zoom-admin'],
]);
