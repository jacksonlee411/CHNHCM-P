import type { components } from '../../packages/api-client/src/schema';
import { expect, type Page } from './fixtures';
import { database } from './community-list-support.mjs';
import { grantPay, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { signIn } from './hire-fixture';
import { deskRow } from './payroll225-support';
import { bodyScroll, button, day, focusForReturn, month, sample, trialCount } from './payroll043-support';
import { monthlyAllowance } from './payroll-awards043';

type Trial = components['schemas']['PayrollTrial'];
type Line = components['schemas']['PayrollLine'];
type Comparison = components['schemas']['PayrollTrialComparison'];
type Desk = components['schemas']['PayrollDesk'];
const root = '/api/v1/payroll/';
const trials = root + 'trials/';
const keys = ['awardId', 'revision', 'deliveryId', 'adoptionId', 'allowance'] as const;
const hidden = [...keys, 'version', 'componentId', 'amount', 'unit', 'frequency', 'mapping',
  'covered', 'exact', 'appliedSteps', 'calculation', 'time'];
const summary = ({ originalLine, resultItem, resultItemName, displayAmount }: Line) =>
  ({ originalLine, resultItem, resultItemName, displayAmount });

function original(wage: Trial, group: string, award: string, revision: string) {
  expect(wage.gross).toBe('8300.00');
  expect(wage.lines).toHaveLength(2);
  const paid = wage.lines.filter(line => line.allowance);
  expect(paid).toHaveLength(1);
  const line = paid[0];
  expect(line).toMatchObject({ awardId: award, revision, member: { group: { id: group } },
    resultItem: 'ALLOWANCE', displayAmount: '300.00' });
  expect(line.calculation).toBeUndefined();
  for (const key of keys) expect(line[key]).toBeTruthy();
  const basic = wage.lines.find(row => row !== line)!;
  expect(basic.displayAmount).toBe('8000.00');
  expect(basic.adoptionId).toBeTruthy();
  return { wage, line, basic };
}
type Original = ReturnType<typeof original>;

function checkWage(body: Trial, { wage, line, basic }: Original, history: boolean, restricted: boolean) {
  expect(body).toMatchObject({ id: wage.id, periodId: wage.periodId, assignmentId: wage.assignmentId, gross: '8300.00' });
  expect(body.lines.map(summary)).toEqual(wage.lines.map((row, i) => ({ ...summary(row), originalLine: i + 1 })));
  // The still-current base award rules out removing every origin in the trial.
  expect(body.lines[basic.originalLine - 1].adoptionId).toBe(basic.adoptionId);
  if (!history) {
    for (const k of ['eligibility', 'allowanceVersions', 'allowanceWindows']) expect(body).not.toHaveProperty(k);
  }
  const paid = body.lines[line.originalLine - 1];
  if (restricted) {
    for (const k of hidden) expect(paid).not.toHaveProperty(k);
  } else {
    for (const k of keys) expect(paid[k]).toEqual(line[k]);
  }
}

export async function allowanceHistory(page: Page, admin: Page) {
  const x = await sample(admin);
  const assignment = x.term.assignment, period = x.calendar.periodId;
  const extra = await monthlyAllowance(admin, assignment, '300');
  const { allowanceId, revision } = extra.decision;
  const other = await x.define('T' + x.tag);
  const path = 'payroll/assignments/' + assignment;
  const run = async (id: string) => original(await postAwardFixture(admin, path + '/trials',
    { periodId: period }), id, allowanceId, revision);
  const before = await run(x.group.id);
  await postAwardFixture(admin, 'payroll/member-calendars', { groupId: other.group.id, month, payDate: '' });
  await postAwardFixture(admin, path + '/membership', {
    from: day, expectedVersion: x.membership.revision, basis: '合成改归', shares: [{ groupId: other.group.id, percent: '100' }],
  });
  const current = await run(other.group.id);
  expect(before.wage.id).not.toBe(current.wage.id);
  const originals = [before, current];
  const count = () => expect(trialCount(assignment)).toBe(2);
  count();
  x.allowAssignment();
  x.allowSalaryHistory();
  const readBefore = () => x.grant('payroll.read', ['amount'], []);
  const revokeBefore = await readBefore();
  await x.grant('payroll.read', ['amount'], [], undefined, other.group);
  await signIn(page, x.login);
  const history = (granted: boolean) => {
    if (granted) return grantPay(x.instanceId, x.subject, assignment, ['history']);
    for (const id of [x.instanceId, x.subject, assignment]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
    database()(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${x.instanceId}'
      AND principal_id='${x.subject}' AND assignment_id='${assignment}' AND action='history'`);
  };
  const identifiers = new Set(originals.flatMap(({ line }) => [line.awardId, line.revision, line.deliveryId,
    line.adoptionId, line.allowance!.sourceId, line.allowance!.planRevision, line.allowance!.planSource,
    line.allowance!.scopeVersion, extra.component]));
  function noOriginals(text: string) {
    for (const key of identifiers) {
      expect(key).toBeTruthy();
      expect(text).not.toContain(key);
    }
  }
  for (const { basic, line } of originals) {
    expect(line.componentId).toBe(extra.component);
    noOriginals(JSON.stringify(basic));
  }
  const field = (tab: Page, name: string) => tab.locator('.object-detail-field').filter({
    has: tab.getByText(name, { exact: true }),
  });
  const deskPath = root + 'workbench?assignment=' + assignment + '&period=' + period;
  function currentOnly(body: Desk, restricted: boolean) {
    expect(body.period).toBe(period);
    expect(body.terms).toHaveLength(1);
    const term = body.terms[0];
    expect(term).toMatchObject({ assignmentId: assignment, history: false, combinedGross: '8300.00' });
    for (const key of ['latest', 'trials']) expect(term).not.toHaveProperty(key);
    if (restricted) noOriginals(JSON.stringify(body));
    else expect(term.sources).toContainEqual(expect.objectContaining({
      sourceId: allowanceId, revision, amount: extra.decision.quote.amount,
    }));
  }
  // No configured rule and no missing rule grant can mask the M09 check.
  history(false);
  try {
    const desk = await request(page, 'GET', deskPath);
    expect(desk.status).toBe(200);
    currentOnly(desk.body, false);
    for (const original of originals) {
      const got = await request(page, 'GET', trials + original.wage.id);
      expect(got.status).toBe(200);
      checkWage(got.body, original, false, false);
    }
    count();
  } finally { history(true); }
  const end = await extra.withdrawFrom('2027-05-01');
  expect(end).toMatchObject({ allowanceId, payAssignment: assignment, from: '2027-05-01', withdraw: true });
  expect(end.revision).toBeTruthy();
  expect(end.revision).not.toBe(revision);
  console.info('043 次月撤发', assignment, period, allowanceId, revision, end.revision,
    ...originals.map(({ wage, line }) => [wage.id, line.originalLine, line.adoptionId].join('/')));

  const trialResponse = (tab: Page, id: string) => tab.waitForResponse(r => {
    const url = new URL(r.url());
    return url.pathname === trials + id && url.searchParams.get('passive') !== 'true';
  });
  const pairResponse = () => page.waitForResponse(r => {
    const url = new URL(r.url());
    return url.pathname === trials + current.wage.id + '/comparison' &&
      url.searchParams.get('previousTrialId') === before.wage.id;
  });
  const link = ({ wage, line }: Original, selected = line) =>
    page.getByRole('link', { name: '工资原行 ' + wage.id + '/' + selected.originalLine, exact: true });
  async function pair(trigger: () => Promise<unknown>, restricted: boolean) {
    const [answer] = await Promise.all([pairResponse(), trigger()]);
    expect(answer.status()).toBe(200);
    const body: Comparison = await answer.json();
    expect(body).toMatchObject({ previousTrialId: before.wage.id, currentTrialId: current.wage.id, difference: '0.00' });
    await expect(page.getByRole('heading', { name: '工资差异', exact: true })).toBeVisible();
    await expect(field(page, '合计差额').getByText('0.00 元', { exact: true })).toBeVisible();
    for (const value of originals) {
      const { wage, line, basic } = value;
      const prior = value === before;
      const side = prior ? 'before' : 'current';
      const base = body.rows.filter(r => r[side]?.originalLine === basic.originalLine);
      expect(base).toHaveLength(1);
      expect(base[0][side]).toEqual({ ...summary(basic), trialId: wage.id, adoptionId: basic.adoptionId });
      const parent = link(value, basic).locator('..');
      await expect(parent).toContainText('（' + basic.resultItem + '） · 8000.00 元');
      await expect(parent.getByText(basic.adoptionId!, { exact: true })).toBeVisible();
      const rows = body.rows.filter(r => r[side]?.originalLine === line.originalLine);
      expect(rows).toHaveLength(1);
      expect(rows[0]).toMatchObject({ change: prior ? 'REMOVED' : 'ADDED', difference: prior ? '-300.00' : '300.00' });
      expect(rows[0][side]).toEqual({ ...summary(line), trialId: wage.id,
        ...(!restricted && { adoptionId: line.adoptionId }) });
      const item = link(value);
      await expect(item).toBeVisible();
      await expect(item.locator('..')).toContainText('（' + line.resultItem + '） · 300.00 元');
      const section = page.locator('section.object-detail-section').filter({ has: item });
      await expect(section.getByRole('heading', { name: prior ? '移除' : '新增', exact: true })).toBeVisible();
      await expect(section.locator(field(page, '差额')).getByText(prior ? '-300.00 元' : '300.00 元',
        { exact: true })).toBeVisible();
      const adoption = item.locator('..').getByText(line.adoptionId!, { exact: true });
      if (restricted) await expect(adoption).toHaveCount(0);
      else await expect(adoption).toBeVisible();
    }
    if (restricted) {
      noOriginals(JSON.stringify(body));
      noOriginals(await page.locator('body').innerHTML());
    }
  }
  const heading = (tab: Page, { wage, line }: Original) =>
    tab.locator('#payroll-line-' + wage.id + '-' + line.originalLine);
  async function details(tab: Page, value: Original, restricted: boolean) {
    const { wage, line } = value;
    const row = heading(tab, value);
    const section = tab.locator('[data-result-item]').filter({ has: row });
    await expect(section).toHaveAttribute('data-result-item', line.resultItem);
    await expect(field(tab, '试算毛薪').getByText('8,300.00 元', { exact: true })).toBeVisible();
    await expect(section.locator('.object-detail-field').filter({
      has: tab.getByText('本段金额（显示到分）', { exact: true }),
    }).getByText('300.00 元', { exact: true })).toBeVisible();
    const source = section.getByRole('link', { name: '查看待遇原件' });
    const toggle = section.getByText('查看采用依据', { exact: true });
    if (restricted) noOriginals(await tab.locator('body').innerHTML());
    await toggle.press('Enter');
    if (tab === page) await expect(section.getByText(wage.id + '/' + line.originalLine, { exact: true })).toBeVisible();
    if (restricted) {
      await expect(source).toHaveCount(0);
      await expect(section.getByText(/计划及资格原版|待遇修订|待遇分配号|待遇下发事件号|工资采用号/)).toHaveCount(0);
      noOriginals(await tab.locator('body').innerHTML());
    } else {
      await expect(source).toBeVisible();
      const location = new URL((await source.getAttribute('href'))!, tab.url());
      expect(location.searchParams.getAll('allowanceId')).toEqual([allowanceId]);
      expect(location.searchParams.getAll('allowanceRevision')).toEqual([revision]);
      for (const id of [line.awardId, line.revision, line.adoptionId, line.deliveryId]) {
        await expect(section.getByText(id!, { exact: true })).toBeVisible();
      }
      await expect(section.getByText(line.allowance!.planSource + ' · ' + line.allowance!.scopeVersion)).toBeVisible();
    }
    await toggle.press('Enter');
  }
  async function follow(value: Original, restricted: boolean) {
    const item = link(value);
    const top = await focusForReturn(page, item);
    const [reply] = await Promise.all([trialResponse(page, value.wage.id), item.press('Enter')]);
    expect(reply.status()).toBe(200);
    const body: Trial = await reply.json();
    checkWage(body, value, !restricted, restricted);
    if (restricted) noOriginals(JSON.stringify(body));
    await expect(heading(page, value)).toBeFocused();
    await expect(heading(page, value)).toBeInViewport();
    await details(page, value, restricted);
    await pair(() => button(page, '返回').press('Enter'), restricted);
    await expect(item).toBeFocused();
    await expect(item).toBeInViewport();
    await expect.poll(() => bodyScroll(page)).toBe(top);
    console.info('043 津贴逐侧返回', value.wage.id, value.line.originalLine, !restricted, top);
  }
  await deskRow(page, x.name, assignment, month);
  const open = (id: string) => page.locator('.payroll-trials a[href*="trial=' + id + '"]');
  const bookmarks = new Map<string, string>();
  for (const { wage } of originals) {
    const href = await open(wage.id).getAttribute('href');
    expect(href).toBeTruthy();
    bookmarks.set(wage.id, new URL(href!, page.url()).href);
  }
  await open(current.wage.id).press('Enter');
  await pair(() => page.locator('#compare-' + before.wage.id).press('Enter'), false);
  for (const value of originals) await follow(value, false);

  async function bookmark(value: Original, authorized: boolean) {
    const tab = await page.context().newPage();
    try {
      const [desk, exact] = await Promise.all([
        tab.waitForResponse(r => {
          const url = new URL(r.url());
          return url.pathname === root + 'workbench' && url.searchParams.get('assignment') === assignment &&
            url.searchParams.get('period') === period && url.searchParams.get('passive') !== 'true';
        }), trialResponse(tab, value.wage.id), tab.goto(bookmarks.get(value.wage.id)!),
      ]);
      expect(desk.status()).toBe(200);
      currentOnly(await desk.json(), true);
      await expect(field(tab, '本期各岗应计合计').getByText('8,300.00 元', { exact: true })).toBeVisible();
      const body = await exact.json();
      if (authorized) {
        expect(exact.status()).toBe(200);
        checkWage(body, value, false, true);
        noOriginals(JSON.stringify(body));
        await details(tab, value, true);
      } else {
        expect(exact.status()).toBe(404);
        expect(body).toEqual({ code: 'M10_UNAVAILABLE', message: '所选工资资料不可用' });
        await expect(tab.getByText(body.message, { exact: true })).toBeVisible();
        await expect(tab.getByRole('heading', { name: '试算结果', exact: true })).toHaveCount(0);
        await expect(tab.locator('[data-result-item], [id^="payroll-line-"]')).toHaveCount(0);
        await expect(tab.getByText(value.wage.id, { exact: true })).toHaveCount(0);
      }
      await expect(tab.locator('.payroll-trials')).toHaveCount(0);
      noOriginals(await tab.locator('body').innerHTML());
      console.info('043 旧津贴书签', value.wage.id, desk.status(), exact.status());
    } finally { await tab.close(); }
  }
  const reload = () => page.reload();
  history(false);
  try {
    await pair(reload, true);
    for (const value of originals) {
      await follow(value, true);
      await bookmark(value, true);
    }
    await revokeBefore();
    const [single] = await Promise.all([pairResponse(), reload()]);
    expect(single.status()).toBe(200);
    const only = await single.json();
    checkWage(only, current, false, true);
    noOriginals(JSON.stringify(only));
    expect(JSON.stringify(only)).not.toContain(before.wage.id);
    for (const name of ['previousTrialId', 'currentTrialId', 'rows', 'difference']) expect(only).not.toHaveProperty(name);
    await expect(page.getByRole('heading', { name: '工资试算', exact: true })).toBeVisible();
    await details(page, current, true);
    await expect(page.getByText(/工资差异|合计差额/)).toHaveCount(0);
    expect(await page.locator('body').innerHTML()).not.toContain(before.wage.id);
    await bookmark(before, false);
    count();
    await readBefore();
    await pair(reload, true);
  } finally { history(true); }
  await pair(reload, false);
  for (const value of originals) await follow(value, false);
  count();
  console.info('043 逐权恢复旧津贴', before.wage.id, current.wage.id, '8300.00', '300.00', '0.00', 2);
}
