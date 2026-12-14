import { randomUUID } from 'node:crypto';
import type { Response } from '@playwright/test';
import { bootstrap, loginName } from './access-manager-support';
import { database } from './community-list-support.mjs';
import { postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { button, heldReplay, sample, trialCount, write } from './payroll043-support';
import { deskRow } from './payroll225-support';

type Kind = 'attendance' | 'absence';
type Sample = Awaited<ReturnType<typeof sample>>;
const uuid = /^[0-9a-f-]{36}$/;

async function withdraw(admin: Page, manager: Page, x: Sample, kind: Kind, period: string, expectedRevision: string) {
  const path = '/api/v1/worktime/assignments/' + x.term.assignment + '/' + kind;
  const suffix = '?month=' + period;
  const key = randomUUID();
  const send = () => request(admin, 'POST', path + '/withdraw' + suffix, { expectedRevision }, key);
  expect((await send()).status).toBe(403);
  const current = await request(admin, 'GET', path + suffix);
  expect(current.status).toBe(200);
  expect(current.body.record).toMatchObject({ revision: expectedRevision, status: 'confirmed' });
  const { target: role } = await x.command('role.add', {
    version: { kind: 'role', name: '撤回确认' + x.tag, effectiveOn: '1900-01-01', actions: ['worktime.' + kind + '.withdraw'] },
    newScope: { kind: 'scope', name: '所选任职', targetKind: 'payroll_source_assignment', targetId: x.term.assignment },
    newFields: { kind: 'fields', name: '撤回确认', readFields: [], writeFields: [] },
  }, manager);
  const { target: grant } = await x.command('grant.issue', {
    subject: x.subjectId, role, configId: role, source: 'duty',
  }, manager);
  try {
    const result = await send();
    expect(result.status).toBe(200);
    expect(result.body).toMatchObject({ status: 'withdrawn', previous: expectedRevision, revision: expect.stringMatching(uuid) });
    const revision = result.body.revision as string;
    expect(revision).not.toBe(expectedRevision);
    const repeat = await send();
    expect(repeat.status).toBe(200);
    expect(repeat.body).toEqual(result.body);
    const head = await request(admin, 'GET', path + suffix);
    expect(head.status).toBe(200);
    expect(head.body.record).toMatchObject({ revision, previous: expectedRevision, status: 'withdrawn' });
    expect(head.body.record.days).toBeUndefined();
    expect(head.body.record.dates).toBeUndefined();
    return revision;
  } finally {
    await x.command('grant.revoke', { subject: x.subjectId, id: grant, revision: 1 }, manager);
  }
}

function adopted(assignment: string) {
  expect(assignment).toMatch(uuid);
  const rows = database()("select kind || '/' || source_revision::text || '/' || id::text from payroll.time_adoption " +
    "where assignment_id='" + assignment + "' order by 1");
  return rows ? rows.split('\n') : [];
}

type Trial = { lines: { resultItem: string; time?: { adoptionId: string } }[] };
function source(trial: Trial, item: 'MEALDAY' | 'ABSENCE', revision: string, days: number, displayAmount: string) {
  const lines = trial.lines.filter(line => line.resultItem === item);
  expect(lines).toHaveLength(1);
  const kind = item === 'MEALDAY' ? 'attendance' : 'absence';
  expect(lines[0]).toMatchObject({ displayAmount, time: { kind, revision, days, adoptionId: expect.stringMatching(uuid) } });
  return kind + '/' + revision + '/' + lines[0].time!.adoptionId;
}

async function runTrial(page: Page) {
  const [opened, { result }] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' &&
      /^\/api\/v1\/payroll\/trials\/[^/]+$/.test(new URL(r.url()).pathname)),
    write(page, '执行试算', 'trials'),
  ]);
  expect(opened.status()).toBe(200);
  expect(new URL(opened.url()).pathname).toBe('/api/v1/payroll/trials/' + result.id);
  return { result, read: await opened.json() };
}

async function display(page: Page, gross: string, meal: string, attendance: number, absence: number) {
  const field = page.locator('.object-detail-field').filter({ has: page.getByText('试算毛薪', { exact: true }) });
  await expect(field.getByText(gross + ' 元', { exact: true })).toBeVisible();
  const row = page.locator('[data-result-item="MEALDAY"]');
  await expect(row.getByText(meal + ' 元', { exact: true })).toBeVisible();
  await expect(row.getByText(attendance + ' 天', { exact: true })).toBeVisible();
  const deduction = page.locator('[data-result-item="ABSENCE"]');
  if (absence) {
    await expect(deduction.getByText('-347.83 元', { exact: true })).toBeVisible();
    await expect(deduction.getByText('1 天', { exact: true })).toBeVisible();
    await expect(deduction.getByText('1 / 23', { exact: true })).toBeVisible();
  } else await expect(deduction).toHaveCount(0);
}

export function recheckWorktime(kind: Kind, days: 0 | 1) {
  return async (page: Page, admin: Page) => {
    bootstrap();
    const x = await sample(admin, { basis: days ? 'WEEKDAYS' : 'CALENDAR' });
    const period = days ? '2027-12' : '2027-06', date = period + '-01', assignment = x.term.assignment;
    const calendar = await postAwardFixture(admin, 'payroll/member-calendars', {
      groupId: x.group.id, month: period, payDate: '',
    });
    await x.register({ definitionId: x.definition.id, action: 'create', from: date, elements: [{
      id: randomUUID(), code: 'MEALDAY', name: '出勤餐补', method: 'PER_UNIT', proration: 'NONE',
      unit: 'DAY', quantityKind: 'attendance', rate: '25.50',
    }] });
    const base = 'worktime/assignments/' + assignment;
    const suffix = '?month=' + period;
    const absence = await postAwardFixture(admin, base + '/absence' + suffix, { days, dates: days ? [date] : [] });
    const attendance = await postAwardFixture(admin, base + '/attendance' + suffix, { days: 22 });
    expect(attendance.absenceCoverage).toBe(absence.revision);
    const ctx = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
    try {
      const manager = await ctx.newPage();
      await signIn(manager, loginName);
      const revoke = await x.grant('payroll.rule.read', ['payrollRule'], [], x.subjectId, x.group, manager);
      try {
        await signIn(page);
        await deskRow(page, x.name, assignment, period);
        const { result: initial, read: firstRead } = await runTrial(page);
        const original = { id: initial.id, gross: days ? '8213.17' : '8561.00', periodId: calendar.periodId,
          attendanceRevision: attendance.revision, absenceRevision: absence.revision };
        const originals = (trial: Trial) => {
          expect(trial).toMatchObject(original);
          const ids = [source(trial, 'MEALDAY', attendance.revision, 22, '561.00')];
          if (days) {
            ids.push(source(trial, 'ABSENCE', absence.revision, 1, '-347.83'));
            expect(trial.lines.find(line => line.resultItem === 'ABSENCE')).toMatchObject({
              member: { calendar: { denominator: 23 } },
            });
          } else expect(trial.lines.some(line => line.resultItem === 'ABSENCE')).toBe(false);
          return ids.sort();
        };
        const before = originals(initial);
        expect(originals(firstRead)).toEqual(before);
        const gross = days ? '8,213.17' : '8,561.00';
        await display(page, gross, '561.00', 22, days);
        const writes = () => ({ trials: trialCount(assignment), adopted: adopted(assignment) });
        const first = { trials: 1, adopted: before };
        expect(writes()).toEqual(first);
        const target = kind === 'attendance' ? attendance : absence;
        const changed = await withdraw(admin, manager, x, kind, period, target.revision);
        await button(page, '返回工资工作台').press('Enter');
        await deskRow(page, x.name, assignment, period);
        const issue = kind === 'attendance' ? '出勤月结已经撤回，请重新确认' : '缺勤确认已变化，请核对并重新确认出勤月结';
        await expect(page.getByText(issue, { exact: false }).first()).toBeVisible();
        await expect(button(page, '执行试算')).toBeDisabled();
        expect(writes()).toEqual(first);
        const blocked = await request(admin, 'POST', '/api/v1/payroll/assignments/' + assignment + '/trials',
          { periodId: calendar.periodId }, randomUUID());
        expect(blocked.status).toBe(409);
        expect(blocked.body.message).toBe(issue);
        expect(writes()).toEqual(first);
        const previous = kind === 'attendance' ? changed : attendance.revision;
        const coverage = kind === 'absence' ? changed : absence.revision;
        const next = await postAwardFixture(admin, base + '/attendance' + suffix, { days: 23, expectedRevision: previous });
        expect(next).toMatchObject({ days: 23, previous, absenceCoverage: coverage });
        await page.reload();
        const { result: rerun, read: newRead } = await runTrial(page);
        expect(rerun.id).not.toBe(initial.id);
        const latest = source(rerun, 'MEALDAY', next.revision, 23, '586.50');
        for (const trial of [rerun, newRead]) {
          expect(trial).toMatchObject({ id: rerun.id, gross: '8586.50', periodId: calendar.periodId,
            attendanceRevision: next.revision, absenceRevision: coverage });
          expect(source(trial, 'MEALDAY', next.revision, 23, '586.50')).toBe(latest);
          expect(trial.lines).not.toContainEqual(expect.objectContaining({ resultItem: 'ABSENCE' }));
        }
        await display(page, '8,586.50', '586.50', 23, 0);
        const after = { trials: 2, adopted: [...before, latest].sort() };
        expect(writes()).toEqual(after);
        const [opened] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/trials/' + initial.id)),
          page.locator('.payroll-trials a[href*="trial=' + initial.id + '"]').press('Enter'),
        ]);
        expect(opened.status()).toBe(200);
        expect(originals(await opened.json())).toEqual(before);
        await display(page, gross, '561.00', 22, days);
        const replay = await heldReplay(page, initial.id);
        expect(replay.status()).toBe(200);
        expect(originals(await replay.json())).toEqual(before);
        await expect(page.getByText('原快照重演毛薪 ' + gross + ' 元', { exact: true })).toBeVisible();
        await display(page, gross, '561.00', 22, days);
        const links: [string, string, number][] = [['MEALDAY', attendance.revision, 22]];
        if (days) links.push(['ABSENCE', absence.revision, 1]);
        const originalRecord = async (response: Response, type: Kind, revision: string, quantity: number) => {
          const url = new URL(response.url());
          expect(url.pathname).toBe('/api/v1/' + base + '/' + type);
          expect(url.searchParams.get('month')).toBe(period);
          expect(url.searchParams.get('revision')).toBe(revision);
          expect(response.status()).toBe(200);
          const { record } = await response.json();
          expect(record).toMatchObject({ assignmentId: assignment, kind: type, month: period,
            revision, days: quantity, status: 'confirmed' });
          const section = page.locator('section.object-detail-section').filter({ has: page.locator('#time-record-heading') });
          for (const text of [assignment, period, revision, quantity + ' 天']) {
            await expect(section.getByText(text, { exact: true })).toBeVisible();
          }
          if (type === 'absence') {
            expect(record.dates ?? []).toEqual(days ? [date] : []);
            const field = section.locator('.object-detail-field').filter({ has: page.getByText('实际日期', { exact: true }) });
            if (days) await expect(field.getByText(date, { exact: true })).toBeVisible();
            else await expect(field).toHaveCount(0);
          }
        };
        for (const [item, revision, quantity] of links) {
          const link = page.locator('[data-result-item="' + item + '"]').getByRole('link', { name: '查看数量原件' });
          const [response] = await Promise.all([
            page.waitForResponse(r => new URL(r.url()).searchParams.get('revision') === revision &&
              new URL(r.url()).pathname.includes('/worktime/assignments/')),
            link.press('Enter'),
          ]);
          await originalRecord(response, item === 'MEALDAY' ? 'attendance' : 'absence', revision, quantity);
          if (item === 'MEALDAY') {
            const cover = page.getByRole('link', { name: '查看覆盖的缺勤原件', exact: true });
            const [covered] = await Promise.all([
              page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + base + '/absence' &&
                new URL(r.url()).searchParams.get('revision') === absence.revision),
              cover.press('Enter'),
            ]);
            await originalRecord(covered, 'absence', absence.revision, days);
            await button(page, '返回出勤月结').press('Enter');
            await expect(cover).toBeFocused();
            await expect(cover).toBeInViewport();
            await expect(page.getByText(attendance.revision, { exact: true })).toBeVisible();
          }
          await button(page, '返回工资试算').press('Enter');
          await expect(link).toBeFocused();
          await expect(link).toBeInViewport();
        }
        expect(writes()).toEqual(after);
        console.info('043 假勤实撤', kind, days, assignment, absence.revision, attendance.revision, changed,
          next.revision, initial.id, rerun.id, before.join(','), latest);
      } finally { await revoke(); }
    } finally { await ctx.close(); }
  };
}
