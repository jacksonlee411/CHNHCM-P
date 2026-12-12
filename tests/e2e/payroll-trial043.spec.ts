import { randomUUID } from 'node:crypto';
import { bootstrap, loginName } from './access-manager-support';
import { expect, test, type Page } from './fixtures';
import { native200Test } from './native-zoom-support';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { entry, postAwardFixture } from './compensation214-support';
import { deskRow } from './payroll225-support';
import { assertCheckingReplay, button, day, heldReplay, month, sample, trialCount, write } from './payroll043-support';

test.describe.configure({ timeout: 300_000 });

async function checkGross(page: Page, displayed: string) {
  const field = page.locator('.object-detail-field').filter({ has: page.getByText('试算毛薪', { exact: true }) });
  await expect(field.getByText(displayed + ' 元', { exact: true })).toBeVisible();
}

async function dailyAllowance(page: Page, id: string, from: string) {
  const item = 'MEAL',
    frequency = 'DAY',
    amount = '25.50';
  const component = {
    id: randomUUID(),
    code: item,
    name: '出勤餐补',
    nature: 'ALLOWANCE',
    method: 'FIXED',
    currency: 'CNY',
    unit: 'PER_' + frequency,
    frequency,
    precision: 2,
    entitlement: 'ASSIGNMENT',
    amount,
  };
  const plan = await postAwardFixture(page, 'compensation/plans', {
    action: 'CREATE',
    code: 'B' + randomUUID().slice(0, 7),
    effectiveDate: entry,
    changes: { name: component.name, scope: { mode: 'ENTERPRISE' }, components: [component] },
  });
  const path = 'compensation/assignments/' + id + '/allowances';
  const choice = (await request(page, 'GET', '/api/v1/' + path + '?businessAt=' + from)).body.choices.find(
    (v: { componentId: string }) => v.componentId === component.id,
  );
  const cmd = {
    planId: plan.objectId,
    componentId: component.id,
    planRevision: choice.planRevision,
    payAssignment: id,
    from,
    mode: 'FIXED',
    amount,
  };
  const decision = await postAwardFixture(page, path, cmd);
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: component.id,
    purpose: 'RECURRING_ALLOWANCE',
    item,
    from: entry,
    frequency,
    factor: 1,
    expectedRevision: '',
  });
  return { decision, cmd, path };
}
async function dailyProof(page: Page, admin: Page) {
  bootstrap();
  const x = await sample(admin);
  const daily = await dailyAllowance(admin, x.term.assignment, day);
  const element = randomUUID();
  const rule = await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: element, code: 'ADOPTDAILY', name: '按日餐补采用', method: 'ADOPTED_AMOUNT',
      unit: 'DAY', proration: 'CALENDAR', sourceComponentId: daily.cmd.componentId }] });
  const confirmation = await postAwardFixture(admin, 'worktime/assignments/' + x.term.assignment + '/attendance?month=' + month,
    { days: 1, dates: ['2027-04-20'] });
  const ctx = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  try {
    const manager = await ctx.newPage();
    await signIn(manager, loginName);
    const revoke = await x.grant('payroll.rule.read', ['payrollRule'], [], x.subjectId, x.group, manager);
    try {
      await signIn(page);
      async function verifyDays(source: { revision: string; days: number }) {
        await deskRow(page, x.name, x.term.assignment, month);
        const [read, posted] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'GET' &&
            /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(new URL(r.url()).pathname)),
          write(page, '执行试算', 'trials'),
        ]);
        expect(read.status()).toBe(200);
        const value = await read.json();
        expect(value.id).toBe(posted.result.id);
        for(const result of [posted.result, value]) {
          expect(result.gross).toBe('8025.50');
          const items = result.lines.filter((l: { frequency?: string }) => l.frequency === 'DAY');
          expect(items).toHaveLength(1);
          expect(items[0]).toMatchObject({displayAmount:'25.50', revision:daily.decision.revision, covered:1,
            calculation:{programRevision:rule.revision}, time:{revision:source.revision,days:source.days}});
          expect(items[0].calculation).not.toHaveProperty('quantity');
          if (source.days === 2) expect(items[0].from).toBe('2027-04-16');
        }
        await checkGross(page, '8,025.50');
        const code = value.lines.find((l: { frequency?: string }) => l.frequency === 'DAY').resultItem;
        const row = page.locator('[data-result-item="' + code + '"]');
        if (source.days === 2) await expect(row.getByRole('heading')).toContainText('2027-04-16 起');
        await expect(row.locator('.object-detail-field').filter({ hasText: '原约定' })
          .getByText('25.50 元/天', { exact: true })).toBeVisible();
        await expect(row.getByText('已采用出勤天数')).toBeVisible();
        await expect(row.getByText('1 天', {exact:true})).toBeVisible();
        await expect(row.getByText('25.50 元', {exact:true})).toBeVisible();
        console.info('043 日额来源', x.tag, rule.revision, daily.decision.revision, source.revision, value.id, code, source.days);
      }
      await verifyDays({revision:confirmation.revision,days:1});
      x.allowAssignment();
      await x.grant('payroll.input.read', ['inputTarget','inputOperation','inputAmount'], []);
      await x.grant('payroll.input.submit', [], ['inputOperation','inputAmount']);
      const clerk = await admin.context().browser()!.newContext({baseURL:new URL(admin.url()).origin});
      try {
        const actor = await clerk.newPage();
        await signIn(actor,x.login);
        await postAwardFixture(actor,'payroll/inputs',{entryKey:randomUUID(),directive:'STOP',stopUntil:'2027-04-16',
          target:{assignmentId:x.term.assignment,periodId:x.calendar.periodId,calendarId:x.calendar.id,elementId:element,businessAt:day}});
      } finally { await clerk.close(); }
      const next = await postAwardFixture(admin,'worktime/assignments/'+x.term.assignment+'/attendance?month='+month,
        {days:2,dates:['2027-04-08','2027-04-20'],expectedRevision:confirmation.revision});
      await verifyDays({revision:next.revision,days:2});
    } finally { await revoke(); }
  } finally { await ctx.close(); }
}

async function configuredProof(page: Page, admin: Page) {
  bootstrap();
  const x = await sample(admin);
  const extra = randomUUID();
  const program = await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements: [
    { id: randomUUID(), code: 'SHIFT', name: '出勤津贴', method: 'PER_UNIT', proration: 'NONE',
      unit: 'DAY', quantityKind: 'attendance', rate: '25.50' },
    { id: extra, code: 'SAME', name: '另计津贴', method: 'FIXED', amount: '100', proration: 'NONE', months: [5] },
  ] });
  await signIn(page);
  await deskRow(page, x.name, x.term.assignment, month);
  await expect(button(page, '执行试算')).toBeDisabled();
  const url = 'worktime/assignments/' + x.term.assignment + '/attendance?month=' + month;
  const shift = page.locator('[data-result-item="SHIFT"]');
  const basic = page.locator('[data-result-item="BASIC"]');
  const zero = shift.getByText('0.00 元', { exact: true }).first();
  const confirmation = await postAwardFixture(admin, url, { days: 0, dates: [] });
  async function run() {
    await page.reload();
    const [read, posted] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' &&
        /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(new URL(r.url()).pathname)),
      write(page, '执行试算', 'trials'),
    ]);
    expect(read.status()).toBe(200);
    const original = await read.json();
    expect(original.id).toBe(posted.result.id);
    for (const row of original.lines) {
      expect(posted.result.lines).toContainEqual(expect.objectContaining({
        resultItem: row.resultItem, displayAmount: row.displayAmount,
      }));
    }
    expect(original.gross).toBe(posted.result.gross);
    return [posted.result, original] as const;
  }
  function restricted(trial: { gross: string; lines: { resultItem: string }[] }) {
    expect(trial.gross).toBe('8000.00');
    const rows = trial.lines.filter(line => line.resultItem === 'SHIFT');
    expect(rows).toEqual([expect.objectContaining({ displayAmount: '0.00' })]);
    for (const field of ['time', 'calculation', 'covered', 'mapping']) expect(rows[0]).not.toHaveProperty(field);
  }
  const [first, original] = await run();
  restricted(first);
  restricted(original);
  await checkGross(page, '8,000.00');
  await expect(zero).toBeVisible();
  await expect(shift.getByText(/已采用出勤天数|覆盖量|覆盖比例|原报价折算期数|查看数量原件/)).toHaveCount(0);
  async function reread() {
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/trials/' + original.id)),
      page.reload(),
    ]);
    expect(response.status()).toBe(200);
    const trial = await response.json();
    expect(trial.id).toBe(original.id);
    expect(trial.gross).toBe('8000.00');
    await checkGross(page, '8,000.00');
    await expect(zero).toBeVisible();
    return trial;
  }
  const ctx = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  try {
    const manager = await ctx.newPage();
    await signIn(manager, loginName);
    const readRule = () => x.grant('payroll.rule.read', ['payrollRule'], [], x.subjectId, x.group, manager);
    async function check(trial: Awaited<ReturnType<typeof run>>[number], revision: string, days: number, amount: string) {
      const rows = trial.lines.filter((line: { resultItem: string }) => line.resultItem === 'SHIFT');
      expect(rows).toEqual([expect.objectContaining({ displayAmount: amount, covered: 30,
        time: expect.objectContaining({ revision, days }),
        calculation: expect.objectContaining({ programRevision: program.revision, quantity: String(days), coverage: '1' }) })]);
      expect(rows[0].mapping?.revision).toBeFalsy();
      await expect(shift.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
      for (const [field, value] of [['已采用出勤天数', days + ' 天'], ['覆盖量', '30'], ['覆盖比例', '1']]) {
        const group = shift.locator('.object-detail-field').filter({ has: page.getByText(field, { exact: true }) });
        await expect(group.getByText(value, { exact: true })).toBeVisible();
      }
      await expect(shift.getByText(/原报价折算期数|完整期分母|30 天/)).toHaveCount(0);
      console.info('043 本段计薪', trial.id, revision, '覆盖 30', days, amount, trial.gross);
    }
    const revoke = await readRule();
    try {
      const trial = await reread();
      expect(trial.lines.find((line: { resultItem: string }) => line.resultItem === 'BASIC').mapping)
        .toMatchObject({ revision: expect.stringMatching(/^[a-f0-9-]{36}$/), factor: 1 });
      await expect(basic.locator('.object-detail-field').filter({ hasText: '原报价折算期数' })
        .getByText('1', { exact: true })).toBeVisible();
      await check(trial, confirmation.revision, 0, '0.00');
    } finally { await revoke(); }
    restricted(await reread());
    await expect(shift.getByText(/已采用出勤天数|覆盖量|覆盖比例|原报价折算期数|查看数量原件/)).toHaveCount(0);
    const restored = await readRule();
    let inputs: (() => Promise<unknown>) | undefined;
    try {
      inputs = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], [],
        x.subjectId, x.group, manager);
      x.allowAssignment();
      await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
      await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
      const clerk = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
      const input = await (async () => {
        try {
          const actor = await clerk.newPage();
          await signIn(actor, x.login);
          return await postAwardFixture(actor, 'payroll/inputs', { entryKey: randomUUID(), directive: 'ADD',
            target: { assignmentId: x.term.assignment, periodId: x.calendar.periodId, calendarId: x.calendar.id,
              elementId: extra, businessAt: day }, value: { amount: '120' } });
        } finally { await clerk.close(); }
      })();
      let expectedRevision = confirmation.revision;
      for (const [days, amount, gross] of [[22, '561.00', '8681.00'], [20, '510.00', '8630.00']] as const) {
        await button(page, '返回工资工作台').press('Enter');
        await deskRow(page, x.name, x.term.assignment, month);
        const time = await postAwardFixture(admin, url, { days, dates: [], expectedRevision });
        expectedRevision = time.revision;
        const results = await run();
        for (const trial of results) {
          expect(trial.gross).toBe(gross);
          await check(trial, time.revision, days, amount);
          const once = trial.lines.find((line: { resultItem: string }) => line.resultItem === 'SAME');
          expect(once).toMatchObject({ displayAmount: '120.00', calculation: { programRevision: program.revision, inputRevision: input.revision } });
          expect(once.mapping?.revision).toBeFalsy();
        }
        await checkGross(page, days === 22 ? '8,681.00' : '8,630.00');
        const row = page.locator('[data-result-item="SAME"]');
        await expect(row.getByText('120.00 元', { exact: true }).first()).toBeVisible();
        await expect(row.getByText(/原报价折算期数|覆盖量|覆盖比例|完整期分母/)).toHaveCount(0);
        console.info('043 无映射一次输入', input.id, input.revision, results[1].id);
      }
    } finally {
      try { await inputs?.(); } finally { await restored(); }
    }
  } finally { await ctx.close(); }
}

for (const [title, verify] of [['覆盖量及本段数量', configuredProof], ['日额实际采用天数', dailyProof], ['单撤出勤数量读', timeAccess]] as const) {
  for (const zoom of [false, true]) {
    const suite = zoom ? native200Test : test;
    suite('043 原行' + title + (zoom ? '（原生 200%）' : '（桌面）'), async ({ page, browser, baseURL }) => {
      page.setDefaultTimeout(12000);
      if (!zoom) await page.setViewportSize({ width: 1440, height: 900 });
      const other = await browser.newContext({ baseURL, viewport: { width: 1440, height: 900 } });
      try { await verify(page, await other.newPage()); } finally { await other.close(); }
    });
  }
}

// Keep payroll and rule reads throughout. Only change the assignment's
// attendance-quantity grant, then reread the very same zero-valued trial.
async function timeAccess(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  x.allowSalaryHistory();
  const removeSalary = await x.grant('payroll.read', ['amount'], []);
  await x.grant('payroll.rule.read', ['payrollRule'], []);
  const program = await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements: [
    { id: randomUUID(), code: 'SHIFT', name: '出勤津贴', method: 'PER_UNIT', proration: 'NONE',
      unit: 'DAY', quantityKind: 'attendance', rate: '25.50' },
  ] });
  const attendance = 'worktime/assignments/' + x.term.assignment + '/attendance?month=' + month;
  const oneDay = await postAwardFixture(admin, attendance, { days: 1, dates: ['2027-04-20'] });
  const prior = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
    { periodId: x.calendar.periodId });
  expect(prior.gross).toBe('8025.50');
  const time = await postAwardFixture(admin, attendance, { days: 0, dates: [], expectedRevision: oneDay.revision });
  const trial = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
    { periodId: x.calendar.periodId });
  const name = '本岗出勤数量' + x.tag;
  const { target: role } = await x.command('role.add', {
    version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['worktime.attendance.read'] },
    newScope: { kind: 'scope', name: name + '范围', targetKind: 'payroll_source_assignment', targetId: x.term.assignment },
    newFields: { kind: 'fields', name: name + '字段', readFields: ['quantity'] },
  });
  const { target: grant } = await x.command('grant.issue', { subject: x.subject, role, configId: role, source: 'duty' });
  const shift = page.locator('[data-result-item="SHIFT"]');
  async function read(open: () => Promise<unknown>, ready = () => true) {
    const [response] = await Promise.all([
      page.waitForResponse(r => ready() && new URL(r.url()).pathname.endsWith('/trials/' + trial.id)
        && new URL(r.url()).searchParams.get('passive') !== 'true'),
      open(),
    ]);
    expect(response.status()).toBe(200);
    const body = await response.json();
    expect(body).toMatchObject({ id: trial.id, gross: '8000.00' });
    await checkGross(page, '8,000.00');
    const rows = body.lines.filter((r: { resultItem: string }) => r.resultItem === 'SHIFT');
    expect(rows).toEqual([expect.objectContaining({ displayAmount: '0.00' })]);
    await expect(shift.getByText('0.00 元', { exact: true }).first()).toBeVisible();
    return rows[0];
  }
  const replay = button(page, '按原快照重演');
  const before = trialCount(x.term.assignment);
  expect(before).toBe(2);
  async function replayAndRead(withTime: boolean) {
    let resume!: () => void, pending: import('@playwright/test').Request | undefined;
    const gate = new Promise<void>(resolve => { resume = resolve; });
    const path = '**/trials/' + trial.id + '?**';
    let answered = false;
    await page.route(path, async route => {
      const request = route.request();
      if (answered && new URL(request.url()).searchParams.get('passive') !== 'true') {
        pending = request;
        await gate;
      }
      await route.continue();
    });
    const received = (r: import('@playwright/test').Response) => {
      if (!new URL(r.url()).pathname.endsWith('/trials/' + trial.id + '/replay')) return;
      answered = true;
    };
    page.on('response', received);
    try {
      const answer = await heldReplay(page, trial.id);
      expect(answer.status()).toBe(200);
      const body = await answer.json();
      expect(body).toMatchObject({ id: trial.id, gross: '8000.00' });
      expect(JSON.stringify(body).includes(time.revision)).toBe(withTime);
      await expect.poll(() => !!pending, { timeout: 18000 }).toBe(true);
      await assertCheckingReplay(page);
      const row = await read(async () => resume(), () => !!pending);
      expect((await pending!.response())!.status()).toBe(200);
      await expect(page.getByText('原快照重演毛薪 8,000.00 元', { exact: true })).toBeVisible();
      console.info('043 两段原行重演', trial.id, withTime, time.revision);
      return row;
    } finally {
      resume();
      page.off('response', received);
      await page.unroute(path);
    }
  }
  try {
    await signIn(page, x.login);
    await deskRow(page, x.name, x.term.assignment, month);
    await page.locator('.payroll-trials a[href*="trial=' + prior.id + '"]').press('Enter');
    await checkGross(page, '8,025.50');
    const delayed = await heldReplay(page, prior.id, async () => {
      await button(page, '返回工资工作台').press('Enter');
      await deskRow(page, x.name, x.term.assignment, month);
      await read(() => page.locator('.payroll-trials a[href*="trial=' + trial.id + '"]').press('Enter'));
    });
    expect(delayed.status()).toBe(200);
    expect(await delayed.json()).toMatchObject({ id: prior.id, gross: '8025.50' });
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await expect(page.getByText(/原快照重演毛薪/)).toHaveCount(0);
    await checkGross(page, '8,000.00');
    console.info('043 换号后实收旧重演', prior.id, trial.id, delayed.status());
    const row = await read(() => page.reload());
    expect(row).toMatchObject({ covered: 30, time: { revision: time.revision, days: 0 },
      calculation: { programRevision: program.revision, quantity: '0' } });
    expect((await replayAndRead(true)).time.revision).toBe(time.revision);
    await expect(shift.getByText('0 天', { exact: true })).toBeVisible();
  } finally {
    await x.command('grant.revoke', { subject: x.subject, id: grant, revision: 1 });
  }
  const hidden = await replayAndRead(false);
  for (const field of ['time', 'calculation', 'covered', 'mapping']) expect(hidden).not.toHaveProperty(field);
  await expect(shift.getByText(/已采用出勤天数|覆盖量|覆盖比例|原报价折算期数|查看数量原件/)).toHaveCount(0);
  await expect(shift.getByText('0 天', { exact: true })).toHaveCount(0);
  const rule = await request(page, 'GET', '/api/v1/payroll/rules/' + program.id + '/revisions/' + program.revision);
  expect(rule.status).toBe(200);
  expect(rule.body.revision).toBe(program.revision);
  const refreshed = await read(() => page.reload());
  expect(refreshed).not.toHaveProperty('time');
  await removeSalary();
  const denied = await heldReplay(page, trial.id);
  expect([403, 404]).toContain(denied.status());
  await expect(page.getByRole('alert').or(page.getByText('本期未找到该任职的可读工资资料')).first()).toBeVisible();
  await expect(shift).toHaveCount(0);
  await expect(replay).toHaveCount(0);
  await expect(page.getByText(/8,000\.00|8000\.00/)).toHaveCount(0);
  expect(trialCount(x.term.assignment)).toBe(before);
  console.info('043 撤工资后重演', trial.id, denied.status());
  console.info('043 单撤出勤', trial.id, time.revision, program.revision, '工资仍为 8000.00，原行为 0.00');
}
