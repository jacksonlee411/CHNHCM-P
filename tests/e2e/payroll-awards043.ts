import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { entry, postAwardFixture } from './compensation214-support';
import { signIn } from './hire-fixture';
import { bodyScroll, button, day, focusForReturn, month, sample } from './payroll043-support';
import { deskRow } from './payroll225-support';

// Use one recurring assignment allowance alongside the existing 8000 base award.
// Both sources must retain their own identities across the change to a rule.
export async function monthlyAllowance(admin: Page, assignment: string, amount = '1000') {
  const component = {
    id: randomUUID(), code: 'ALLOWANCE', name: '每月岗位津贴', nature: 'ALLOWANCE',
    method: 'FIXED', currency: 'CNY', unit: 'PER_MONTH', frequency: 'MONTH',
    precision: 2, entitlement: 'ASSIGNMENT', amount,
  };
  const plan = await postAwardFixture(admin, 'compensation/plans', {
    action: 'CREATE', code: 'B' + randomUUID().slice(0, 7), effectiveDate: entry,
    changes: { name: component.name, scope: { mode: 'ENTERPRISE' }, components: [component] },
  });
  const path = 'compensation/assignments/' + assignment + '/allowances';
  const options = await request(admin, 'GET', '/api/v1/' + path + '?businessAt=' + day);
  const choice = options.body.choices.find((v: { componentId: string }) => v.componentId === component.id);
  const original = { planId: plan.objectId, componentId: component.id, planRevision: choice.planRevision,
    payAssignment: assignment, from: day, mode: 'FIXED', amount };
  const decision = await postAwardFixture(admin, path, original);
  await postAwardFixture(admin, 'payroll/mappings', {
    componentId: component.id, purpose: 'RECURRING_ALLOWANCE', item: 'ALLOWANCE', from: entry,
    frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  return {
    component: component.id, decision,
    withdrawFrom: (from: string) => postAwardFixture(admin, path, {
      ...original, amount: undefined, from, withdraw: true,
      allowanceId: decision.allowanceId, expectedVersion: decision.revision,
    }),
    changePrice: () => postAwardFixture(admin, path, { ...original, amount: '1100',
      allowanceId: decision.allowanceId, expectedVersion: decision.revision }),
  };
}

type SourceLine = {
  originalLine: number; awardId: string; revision: string; adoptionId: string; deliveryId: string; displayAmount: string;
  allowance?: object; calculation?: { programRevision: string };
};
type Snapshot = { id: string; lines: SourceLine[] };

// Each half of April contributes 1.235. The same element shares a single
// rounded total. A different second element has its own rounding boundary.
export async function centComparison(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  await x.read();
  const from = '2027-04-16', definitionId = x.definition.id;
  const first = { id: randomUUID(), code: 'CENTS', name: '半月分位', method: 'FIXED', proration: 'CALENDAR', amount: '2.47' };
  const renamed = { ...first, code: 'APRIL', name: '后半月更名' };
  const other = { ...first, id: randomUUID() };
  const opened = await x.register({ definitionId, action: 'create', from: day, elements: [first] });
  const middle = await x.register({ definitionId, id: opened.id, action: 'insert', from,
    expectedRevision: opened.revision, elements: [renamed] });
  const root = '/api/v1/payroll/trials/';
  await signIn(page, x.login);
  const calculate = async (item: typeof first, revision: string, gross: string, last: string) => {
    const trial = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
      { periodId: x.calendar.periodId });
    const read = await request(page, 'GET', root + trial.id);
    expect(read.status).toBe(200);
    expect(read.body).toMatchObject({ id: trial.id, gross });
    const selected = read.body.lines.filter((r: { componentId: string }) =>
      r.componentId === first.id || r.componentId === item.id);
    expect(selected).toHaveLength(2);
    const early = selected.find((r: { from: string }) => r.from === day);
    const late = selected.find((r: { from: string }) => r.from === from);
    expect(early).toMatchObject({ componentId: first.id, resultItem: first.code, displayAmount: '1.24',
      exact: '247/200', calculation: { programRevision: opened.revision, unrounded: '247/200' } });
    expect(late).toMatchObject({ componentId: item.id, resultItem: item.code, displayAmount: last,
      exact: '247/200', calculation: { programRevision: revision, unrounded: '247/200' } });
    expect(late.originalLine).toBeGreaterThan(0);
    return { trialId: trial.id, originalLine: late.originalLine, resultItem: item.code, displayAmount: last };
  };
  const prior = await calculate(renamed, middle.revision, '8002.47', '1.23');
  const replacement = await x.register({ definitionId, id: opened.id, action: 'correct', from,
    expectedRevision: middle.revision, sourceRevision: middle.revision, elements: [other] });
  const now = await calculate(other, replacement.revision, '8002.48', '1.24');
  await deskRow(page, x.name, x.term.assignment, month);
  await page.locator('.payroll-trials a[href*="trial=' + now.trialId + '"]').press('Enter');
  const [comparison] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === root + now.trialId + '/comparison' &&
      new URL(r.url()).searchParams.get('previousTrialId') === prior.trialId),
    page.locator('#compare-' + prior.trialId).press('Enter'),
  ]);
  expect(comparison.status()).toBe(200);
  const pair = await comparison.json();
  expect(pair).toMatchObject({ previousTrialId: prior.trialId, currentTrialId: now.trialId, difference: '0.01' });
  expect(pair.rows.filter((r: { change: string; difference: string }) =>
    r.change !== 'PAIRED' || r.difference !== '0.00')).toHaveLength(2);
  const amount = (label: string) => page.locator('.object-detail-field').filter({ has: page.getByText(label, { exact: true }) });
  await expect(amount('合计差额').getByText('0.01 元', { exact: true })).toBeVisible();
  for (const [change, side, line, delta] of [['REMOVED', 'before', prior, '-1.23'], ['ADDED', 'current', now, '1.24']] as const) {
    const row = pair.rows.find((r: { change: string }) => r.change === change);
    expect(row).toMatchObject({ difference: delta, [side]: line });
    const link = page.getByRole('link', { name: '工资原行 ' + line.trialId + '/' + line.originalLine, exact: true });
    await expect(link.locator('..')).toContainText('（' + line.resultItem + '） · ' + line.displayAmount + ' 元');
    const section = page.locator('section.object-detail-section').filter({ has: link });
    await expect(section.getByRole('heading', { name: change === 'REMOVED' ? '移除' : '新增', exact: true })).toBeVisible();
    await expect(section.locator(amount('差额')).getByText(delta + ' 元', { exact: true })).toBeVisible();
    const top = await focusForReturn(page, link);
    await link.press('Enter');
    const heading = page.locator('#payroll-line-' + line.trialId + '-' + line.originalLine);
    await expect(heading).toBeFocused();
    await expect(heading).toBeInViewport();
    const detail = page.locator('[data-result-item]').filter({ has: heading });
    await expect(detail).toHaveAttribute('data-result-item', line.resultItem);
    await expect(detail.locator('.object-detail-field').filter({ has: page.getByText('本段金额（显示到分）', { exact: true }) })
      .getByText(line.displayAmount + ' 元', { exact: true })).toBeVisible();
    await expect(detail.locator(amount('本段精确额（元）')).getByText('247/200', { exact: true })).toBeVisible();
    const calculation = detail.getByText('查看本次计算', { exact: true });
    await calculation.press('Enter');
    await expect(detail.locator(amount('本段规则计算值（元）')).getByText('247/200', { exact: true })).toBeVisible();
    await calculation.press('Enter');
    await button(page, '返回').press('Enter');
    await expect(link).toBeFocused();
    await expect(link).toBeInViewport();
    await expect.poll(() => bodyScroll(page)).toBe(top);
  }
  console.info('043 半月分位差异', prior.trialId, prior.originalLine, now.trialId, now.originalLine, pair.difference);
}

// The processing order puts the allowance after gross. The mid-month change
// keeps the same M09 decision and element and changes only its display code.
export async function outsideGross(page: Page, admin: Page) {
  const x = await sample(admin);
  const assignment = x.term.assignment, mid = '2027-04-16';
  const extra = await monthlyAllowance(admin, assignment, '2.47');
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  await x.read();
  const basic = { id: randomUUID(), code: 'BASIC', name: '基本工资', method: 'ADOPTED_AMOUNT',
    sourceComponentId: x.term.componentId, proration: 'CALENDAR' };
  const allowance = { ...basic, id: randomUUID(), code: 'SKILL', name: '技能津贴', sourceComponentId: extra.component };
  const renamed = { ...allowance, code: 'SKILL-NEW' };
  const definitionId = x.definition.id;
  const first = await x.register({ definitionId, action: 'create', from: day, elements: [basic, allowance] });
  const calculate = (gross: string) => postAwardFixture(admin, 'payroll/assignments/' + assignment + '/trials',
    { periodId: x.calendar.periodId }).then(value => {
      expect(value.gross).toBe(gross);
      return { id: value.id as string, gross };
    });
  const regular = await calculate('8002.47');
  const changed = await postAwardFixture(admin, 'payroll/definitions', { ...x.definition, from: day,
    expectedVersion: x.definition.revision, rule: 'BASIC-GROSS-ALLOWANCE/v1' });
  expect(changed).toMatchObject({ id: definitionId, rule: 'BASIC-GROSS-ALLOWANCE/v1' });
  const whole = await calculate('8000.00');
  const later = await x.register({ definitionId, id: first.id, action: 'insert', from: mid,
    expectedRevision: first.revision, elements: [basic, renamed] });
  const split = await calculate('8000.00');
  expect(new Set([regular.id, whole.id, split.id]).size).toBe(3);
  const root = '/api/v1/payroll/trials/';
  await signIn(page, x.login);
  await deskRow(page, x.name, assignment, month);
  type Line = SourceLine & { from: string; resultItem: string; exact: string };
  type Trial = { id: string; gross: string; lines: Line[] };
  const read = async (trial: typeof whole) => {
    const path = root + trial.id;
    const [original] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path),
      page.locator('.payroll-trials a[href*="trial=' + trial.id + '"]').press('Enter'),
    ]);
    const check = (snapshot: Trial) => {
      expect(snapshot).toMatchObject(trial);
      const lines = snapshot.lines.filter(row => row.allowance).sort((a, b) => a.from.localeCompare(b.from));
      const adopted = { awardId: extra.decision.allowanceId, revision: extra.decision.revision };
      const exact = trial.id === split.id ? '247/200' : '247/100';
      const april = { ...adopted, resultItem: allowance.code, from: day, exact,
        calculation: { elementId: allowance.id, programRevision: first.revision, unrounded: exact } };
      expect(lines).toMatchObject(trial.id === split.id ? [
        { ...april, until: mid, displayAmount: '1.24' },
        { ...adopted, resultItem: renamed.code, from: mid, until: '2027-05-01',
          calculation: { elementId: allowance.id, programRevision: later.revision, unrounded: exact },
          exact, displayAmount: '1.23' },
      ] : [{ ...april, until: '2027-05-01', displayAmount: '2.47' }]);
      for (const line of lines) {
        expect(line.originalLine).toBeGreaterThan(0);
        expect(line.adoptionId).toBeTruthy();
      }
      return lines.map(({ originalLine, resultItem, displayAmount, adoptionId }) =>
        ({ trialId: trial.id, originalLine, resultItem, displayAmount, adoptionId }));
    };
    expect(original.status()).toBe(200);
    const rows = check(await original.json());
    const [replayed] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path + '/replay'),
      button(page, '按原快照重演').press('Enter'),
    ]);
    expect(replayed.status()).toBe(200);
    expect(check(await replayed.json())).toEqual(rows);
    await expect(page.getByText('原快照重演毛薪 ' + (trial.id === regular.id ? '8,002.47' : '8,000.00') + ' 元',
      { exact: true })).toBeVisible();
    console.info('043 毛薪后津贴重演', trial.id, trial.gross,
      ...rows.map(row => [row.originalLine, row.resultItem, row.displayAmount, row.adoptionId].join('/')));
    return rows;
  };
  const initial = await read(regular);
  const old = await read(whole);
  const next = await read(split);
  expect(new Set([...initial, ...old, ...next].map(r => r.adoptionId)).size).toBe(1);
  const [comparison] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === root + split.id + '/comparison' &&
      new URL(r.url()).searchParams.get('previousTrialId') === whole.id),
    page.locator('#compare-' + whole.id).press('Enter'),
  ]);
  expect(comparison.status()).toBe(200);
  const pair = await comparison.json();
  expect(pair).toMatchObject({ previousTrialId: whole.id, currentTrialId: split.id, difference: '0.00' });
  const field = (label: string) => page.locator('.object-detail-field').filter({ has: page.getByText(label, { exact: true }) });
  await expect(field('合计差额').getByText('0.00 元', { exact: true })).toBeVisible();
  // The first allowance follows two base-pay rows. Hold the real history
  // response until the initial focus and page scroll have both settled.
  const salary = (u: URL) => u.pathname === '/api/v1/payroll/workbench' &&
    u.searchParams.get('assignment') === assignment && u.searchParams.get('period') === x.calendar.periodId;
  const painted = () => page.evaluate(() => new Promise<void>(done =>
    requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  const firstAllowance = next[0].originalLine;
  const opener = page.getByRole('link', { name: '工资原行 ' + split.id + '/' + firstAllowance, exact: true });
  const original = page.locator('#payroll-line-' + split.id + '-' + firstAllowance);
  const sources = page.locator('a[id^="payroll-line-' + split.id + '-"][href*="awardRevision="]');
  for (const action of ['等待', '滚开', '中断']) {
    const top = await focusForReturn(page, opener);
    let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    const hold = async (route: import('@playwright/test').Route) => {
      const response = await route.fetch();
      await gate;
      if (action === '中断') return route.abort('internetdisconnected');
      await route.fulfill({ response });
    };
    await page.route(salary, hold);
    try {
      const [request] = await Promise.all([
        page.waitForRequest(r => salary(new URL(r.url()))),
        opener.press('Enter'),
      ]);
      await expect(original).toBeFocused();
      await painted();
      await expect(original).toBeInViewport();
      await expect(sources).toHaveCount(0);
      const before = await bodyScroll(page);
      if (action === '滚开') {
        const point = await original.evaluate(() => [innerWidth / 2, innerHeight * 0.75]);
        await page.mouse.move(point[0], point[1]);
        await page.mouse.wheel(0, -6000);
        await expect.poll(() => bodyScroll(page)).toBe(0);
        await expect(original).not.toBeInViewport();
      }
      const arrived = action === '中断' ? undefined : page.waitForResponse(r => r.url() === request.url());
      release();
      if (arrived) {
        expect((await arrived).status()).toBe(200);
        await expect(sources).toHaveCount(2);
      } else {
        await expect(page.locator('#payroll-read-error')).toContainText('无法读取历次工资核定的查看权限');
        await expect(sources).toHaveCount(0);
      }
      await painted();
      await expect(original).toBeFocused();
      console.info('043 先定位后补核定原件', split.id, firstAllowance, action, before, await bodyScroll(page),
        await original.evaluate(node => [node.getBoundingClientRect().top, innerHeight]));
      if (action === '滚开') {
        await expect(original).not.toBeInViewport();
        expect(await bodyScroll(page)).toBe(0);
      } else await expect(original).toBeInViewport();
    } finally {
      release();
      await page.unroute(salary, hold);
    }
    if (action === '中断') {
      await button(page, '重新读取').press('Enter');
      await expect(sources).toHaveCount(2);
      await expect(page.locator('#payroll-read-error')).toHaveCount(0);
    }
    await button(page, '返回').press('Enter');
    await expect(opener).toBeFocused();
    await expect(opener).toBeInViewport();
    await expect.poll(() => bodyScroll(page)).toBe(top);
  }
  for (const [side, lines] of [['before', old], ['current', next]] as const) {
    const compared = pair.rows.filter((row: Record<string, typeof lines[number]>) =>
      row[side] && [allowance.code, renamed.code].includes(row[side].resultItem));
    expect(compared).toHaveLength(lines.length);
    for (const line of lines) {
      const match = compared.find((row: Record<string, typeof lines[number]>) =>
        row[side].originalLine === line.originalLine);
      expect(match).toMatchObject({ change: 'UNMATCHED', [side]: line });
      expect(match).not.toHaveProperty(side === 'current' ? 'before' : 'current');
      expect(match).not.toHaveProperty('difference');
      const link = page.getByRole('link', { name: '工资原行 ' + line.trialId + '/' + line.originalLine, exact: true });
      await expect(link.locator('..')).toContainText('（' + line.resultItem + '） · ' + line.displayAmount + ' 元');
      const section = page.locator('section.object-detail-section').filter({ has: link });
      await expect(section.getByRole('heading', { name: '无法对应', exact: true })).toBeVisible();
      await expect(section.locator(field('差额'))).toHaveCount(0);
      await expect(section.getByText(line.adoptionId, { exact: true })).toBeVisible();
      const top = await focusForReturn(page, link);
      await link.press('Enter');
      const heading = page.locator('#payroll-line-' + line.trialId + '-' + line.originalLine);
      await expect(heading).toBeFocused();
      await expect(heading).toBeInViewport();
      const row = page.locator('[data-result-item]').filter({ has: heading });
      await expect(row).toHaveAttribute('data-result-item', line.resultItem);
      await expect(row.locator(field('本段金额（显示到分）')).getByText(line.displayAmount + ' 元', { exact: true })).toBeVisible();
      const exact = side === 'current' ? '247/200' : '247/100';
      await expect(row.locator(field('本段精确额（元）')).getByText(exact, { exact: true })).toBeVisible();
      const calculation = row.getByText('查看本次计算', { exact: true });
      await calculation.press('Enter');
      await expect(calculation).toBeFocused();
      const adopted = row.locator(field('本段采用额（元）')).getByText(exact, { exact: true });
      await adopted.scrollIntoViewIfNeeded();
      await expect(adopted).toBeVisible();
      await expect(adopted).toBeInViewport();
      await expect(row.getByText(/本段规则计算值|一次输入金额/)).toHaveCount(0);
      await calculation.press('Enter');
      await expect(adopted).toBeHidden();
      await button(page, '返回').press('Enter');
      await expect(link).toBeFocused();
      await expect(link).toBeInViewport();
      await expect.poll(() => bodyScroll(page)).toBe(top);
    }
  }
  console.info('043 毛薪后分币', extra.decision.allowanceId, extra.decision.revision, allowance.id, first.revision, later.revision, whole.id, split.id, pair.difference);
}

export async function adoptedComparison(page: Page, admin: Page) {
  const x = await sample(admin);
  const assignment = x.term.assignment, period = x.calendar.periodId;
  const extra = await monthlyAllowance(admin, assignment);
  x.allowAssignment();
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  const revokeRule = await x.read();
  await signIn(page, x.login);
  const root = '/api/v1/payroll/trials/';
  async function calculate(gross: string, count: number): Promise<Snapshot> {
    const posted = await postAwardFixture(admin, 'payroll/assignments/' + assignment + '/trials', { periodId: period });
    expect(posted.gross).toBe(gross);
    const opened = await request(page, 'GET', root + posted.id);
    expect(opened.status).toBe(200);
    expect(opened.body).toMatchObject({ id: posted.id, gross, assignmentId: assignment, periodId: period });
    expect(opened.body.lines).toHaveLength(count);
    return opened.body;
  }
  async function compare(before: Snapshot, current: Snapshot) {
    await deskRow(page, x.name, assignment, month);
    await page.locator('.payroll-trials a[href*="trial=' + current.id + '"]').press('Enter');
    const [answer] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === root + current.id + '/comparison'),
      page.locator('#compare-' + before.id).press('Enter'),
    ]);
    expect(answer.status()).toBe(200);
    const value = await answer.json();
    expect(value).toMatchObject({ previousTrialId: before.id, currentTrialId: current.id });
    return value;
  }
  const plain = await calculate('9000.00', 2);
  const elements = [
    { id: randomUUID(), code: 'BASIC', name: '采用基本工资', method: 'ADOPTED_AMOUNT',
      proration: 'CALENDAR', sourceComponentId: x.term.componentId },
    { id: randomUUID(), code: 'TAKEN', name: '采用岗位津贴', method: 'ADOPTED_AMOUNT',
      proration: 'CALENDAR', sourceComponentId: extra.component },
  ];
  const definitionId = x.definition.id;
  const first = await x.register({ definitionId, action: 'create', from: day, elements });
  const taken = await calculate('9000.00', 2);
  const unchanged = await compare(plain, taken);
  expect(unchanged.difference).toBe('0.00');
  expect(unchanged.rows).toHaveLength(2);
  const references = new Set<string>();
  for (const item of plain.lines) {
    const allowance = item.awardId === extra.decision.allowanceId;
    const next = taken.lines.find(l => l.awardId === item.awardId)!;
    const amount = allowance ? '1000.00' : '8000.00';
    expect(item.displayAmount).toBe(amount);
    expect(item.adoptionId).toBeTruthy();
    expect(next).toMatchObject({ awardId: item.awardId, revision: item.revision, adoptionId: item.adoptionId,
      displayAmount: amount, calculation: { programRevision: first.revision } });
    references.add(item.adoptionId);
    expect(unchanged.rows).toContainEqual(expect.objectContaining({ change: 'PAIRED', difference: '0.00',
      before: expect.objectContaining({ trialId: plain.id, originalLine: item.originalLine, adoptionId: item.adoptionId }),
      current: expect.objectContaining({ trialId: taken.id, originalLine: next.originalLine, adoptionId: item.adoptionId }) }));
    for (const [trial, line] of [[plain, item], [taken, next]] as const) {
      const reference = trial.id + '/' + line.originalLine;
      const link = page.getByRole('link', { name: '工资原行 ' + reference, exact: true });
      await expect(link.locator('..').getByText(item.adoptionId, { exact: true })).toBeVisible();
      await link.press('Enter');
      const prefix = '#payroll-line-' + trial.id + '-' + line.originalLine;
      const row = page.locator('[data-result-item]').filter({ has: page.locator(prefix) });
      await expect(page.locator(prefix)).toBeFocused();
      await row.getByText('查看采用依据', { exact: true }).press('Enter');
      for (const id of [item.adoptionId, reference, item.revision, item.awardId, item.deliveryId]) {
        expect(id).toBeTruthy();
        await expect(row.getByText(id, { exact: true })).toBeVisible();
      }
      const source = page.locator(prefix + '-source');
      await expect(source).toHaveText(allowance ? '查看待遇原件' : '查看核定原件');
      const exact = '/api/v1/compensation/' + (allowance ? 'allowances' : 'awards') +
        '/' + item.awardId + '/revisions/' + item.revision;
      const [read] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === exact),
        source.press('Enter'),
      ]);
      expect(read.status()).toBe(200);
      expect(await read.json()).toMatchObject({ revision: item.revision });
      await button(page, '返回工资试算').press('Enter');
      await expect(source).toBeFocused();
      await expect(source).toBeInViewport();
      await button(page, '返回').press('Enter');
      await expect(link).toBeFocused();
      await expect(link).toBeInViewport();
      console.info('043 接管前后原行', reference, item.awardId, item.revision, item.adoptionId, amount);
    }
  }
  expect(references.size).toBe(2);
  const changed = await extra.changePrice();
  const repriced = await calculate('9100.00', 2);
  const difference = await compare(taken, repriced);
  expect(difference.difference).toBe('100.00');
  expect(difference.rows).toHaveLength(2);
  const amended = repriced.lines.find(line => line.awardId === extra.decision.allowanceId)!;
  const previous = taken.lines.find(line => line.awardId === amended.awardId)!;
  expect(amended.revision).toBe(changed.revision);
  expect(amended.adoptionId).toBeTruthy();
  expect(amended.adoptionId).not.toBe(previous.adoptionId);
  expect(difference.rows).toContainEqual(expect.objectContaining({ change: 'PAIRED', difference: '100.00',
    before: expect.objectContaining({ displayAmount: '1000.00', adoptionId: previous.adoptionId }),
    current: expect.objectContaining({ displayAmount: '1100.00', adoptionId: amended.adoptionId }) }));
  expect(difference.rows).toContainEqual(expect.objectContaining({ change: 'PAIRED', difference: '0.00' }));
  const later = await x.register({ definitionId, action: 'insert', id: first.id, expectedRevision: first.revision,
    from: '2027-04-16', elements: elements.map(e => ({ ...e, name: e.name + '后半月' })) });
  const split = await calculate('9100.00', 4);
  const ambiguous = await compare(repriced, split);
  expect(ambiguous.difference).toBe('0.00');
  expect(ambiguous.rows).toHaveLength(6);
  for (const row of ambiguous.rows) {
    expect(row.change).toBe('UNMATCHED');
    expect(row).not.toHaveProperty('difference');
  }
  await expect(page.getByRole('heading', { name: '无法对应', exact: true })).toHaveCount(6);
  for (const trial of [repriced, split]) for (const line of trial.lines) {
    await expect(page.getByRole('link', { name: '工资原行 ' + trial.id + '/' + line.originalLine, exact: true })).toBeVisible();
  }
  console.info('043 改价及切段', changed.revision, repriced.id, later.revision, split.id, ambiguous.rows.length);
  await revokeRule();
  const [redacted] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === root + split.id + '/comparison'),
    page.reload(),
  ]);
  expect(redacted.status()).toBe(200);
  const restricted = await redacted.json();
  for (const source of [...repriced.lines, ...split.lines]) {
    expect(JSON.stringify(restricted)).not.toContain(source.adoptionId);
    await expect(page.getByText(source.adoptionId, { exact: true })).toHaveCount(0);
  }
  await page.getByRole('link', { name: '工资原行 ' + split.id + '/1', exact: true }).press('Enter');
  await expect(page.locator('#payroll-line-' + split.id + '-1')).toBeFocused();
  await expect(page.getByRole('link', { name: /查看核定原件|查看待遇原件/ })).toHaveCount(0);
}
