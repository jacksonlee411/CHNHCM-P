import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { openPersonnel } from './app-navigation';
import { seed } from './hire-fixture';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { seed308 } from './staffing308-support';

export const entry = '2026-11-01',
  first = '2026-11-30',
  december = '2026-12-01',
  january = '2027-01-01';
export async function postAwardFixture(page: Page, path: string, input: object) {
  const headers = path.endsWith('/base-pay') ? { 'X-Base-Pay-Format': '4' } : undefined;
  const v = await request(page, 'POST', '/api/v1/' + path, input, randomUUID(), headers);
  expect(v.status, v.body.message + ' ' + path).toBe(200);
  return v.body;
}
export async function prepareTerm(page: Page, gradeId: string, name?: string, familyId?: string, arrival = entry) {
  const sample = await seed(page, true, entry, { gradeId, familyId, name, arrival });
  const hire = await postAwardFixture(page, 'hires', {
    person: sample.id,
    employer: sample.employerId,
    department: sample.departmentId,
    job: sample.jobId,
    arrival,
    notice: '个人月薪样本任用决定',
  });
  const root = 'assignments/' + hire.assignment;
  const term = await request(page, 'GET', '/api/v1/' + root + '?businessAt=' + arrival);
  await postAwardFixture(page, root + '/grade-records', {
    expectedSourceVersion: term.body.sourceVersion,
    businessDate: arrival,
    grade: gradeId,
    notice: '专业职级原任用决定',
  });
  return { ...sample, assignment: hire.assignment as string };
}
export function grantPay(instance: string, actor: string, term: string, actions: string[]) {
  for (const id of [instance, actor, term]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  for (const a of actions)
    expect(['read', 'history', 'first', 'adjust', 'correct', 'withdraw', 'use']).toContain(a);
  database()(
    `INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) SELECT '${instance}','${actor}','${term}',unnest(ARRAY[${actions.map((a) => "'" + a + "'").join(',')}]) ON CONFLICT DO NOTHING`,
  );
}
export async function preparePay(page: Page, options: {deferRateChange?: boolean; guidance?: string; familyId?: string; gradeName?: string; name?: string; minimum?: string; arrival?: string} = {}) {
  const code = 'P' + randomUUID().slice(0, 7);
  const grade = await seed308(page, 'grade', undefined, { code, name: options.gradeName });
  const term = await prepareTerm(page, grade.id, options.name, options.familyId, options.arrival);
  const rate = await postAwardFixture(page, 'compensation/grade-rates', {
    action: 'CREATE',
    gradeId: grade.id,
    currency: 'CNY',
    frequency: 'MONTH',
    unit: 'PER_MONTH',
    effectiveDate: entry,
    changes: { form: 'RANGE', minimum: options.minimum ?? '10000', maximum: '15000', guidance: options.guidance ?? '12500' },
  });
  const publishRateChange = (operator = page) => postAwardFixture(operator, 'compensation/grade-rates/' + rate.objectId, {
    action: 'ADD',
    recordId: rate.recordId,
    expectedRevision: rate.revision,
    expectedVersion: rate.sourceVersion,
    effectiveDate: december,
    changes: { minimum: '11000', maximum: '16000' },
  });
  if (!options.deferRateChange) await publishRateChange();
  const basic = {
    id: randomUUID(),
    code: 'BASIC',
    name: '基本工资',
    nature: 'BASIC',
    method: 'GRADE_RATE',
    currency: 'CNY',
    frequency: 'MONTH',
    unit: 'PER_MONTH',
    precision: 2,
    rates: [{ gradeId: grade.id, rateId: rate.objectId }],
  };
  const extra = {
    id: randomUUID(),
    code: 'ALLOW',
    name: '岗位津贴',
    nature: 'ALLOWANCE',
    method: 'FIXED',
    currency: 'CNY',
    frequency: 'MONTH',
    unit: 'PER_MONTH',
    precision: 2,
    amount: '300',
  };
  const plan = await postAwardFixture(page, 'compensation/plans', {
    action: 'CREATE',
    code,
    effectiveDate: entry,
    changes: { name: '专业月薪' + code, scope: { mode: 'ENTERPRISE' }, components: [basic, extra] },
  });
  await postAwardFixture(page, 'compensation/plans/' + plan.objectId, {
    action: 'ADD',
    recordId: plan.recordId,
    expectedRevision: plan.revision,
    expectedVersion: plan.sourceVersion,
    effectiveDate: january,
    changes: { components: [basic, { ...extra, amount: '350' }] },
  });
  const who = (await request(page, 'GET', '/api/v1/session')).body;
  grantPay(who.instanceId, who.subjectId, term.assignment, [
    'read',
    'history',
    'first',
    'adjust',
    'correct',
    'withdraw',
    'use',
  ]);
  return { ...term, componentId:basic.id,gradeId: grade.id, monthlyCode: code, publishRateChange, planId: plan.objectId };
}
export async function openPay(page: Page, sample: { name: string; assignment: string }, expectedSalary = '尚未定薪') {
  await openPersonnel(page);
  const search = page.getByRole('textbox', { name: '姓名或人员编号' });
  await search.fill(sample.name);
  await search.press('Enter');
  const row = page
    .locator('a[data-object-link][href*="/assignments/' + sample.assignment + '"]')
    .filter({ hasText: sample.name });
  const [access] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname ===
      '/api/v1/compensation/assignments/' + sample.assignment + '/base-pay/access'),
    row.click(),
  ]);
  const capability = await access.json();
  expect(access.status(), capability.code ?? capability.message).toBe(200);
  expect(capability.available).toBe(true);
  const job = page.getByRole('tab', { name: '职务信息', exact: true }),
    pay = page.getByRole('tab', { name: '薪酬', exact: true });
  await expect(job).toHaveAttribute('aria-selected', 'true');
  await expect(pay).toBeVisible();
  const timelineRead = page.waitForResponse(response => {
    const url = new URL(response.url());
    return response.request().method() === 'GET' &&
      url.pathname === '/api/v1/compensation/assignments/' + sample.assignment + '/base-pay' &&
      !url.searchParams.has('selectedAwardId');
  }, { timeout: 30_000 });
  await job.focus();
  await job.press('ArrowRight');
  await pay.press('Enter');
  const timeline = await timelineRead;
  expect(timeline.status()).toBe(200);
  expect(await timeline.json()).toMatchObject({ assignmentId: sample.assignment });
  await expect(pay).toHaveAttribute('aria-selected', 'true');
  await expect(pay).toBeFocused();
  await expect(page.getByText(expectedSalary, { exact: true }).first()).toBeVisible();
  await expect(page.getByLabel('工资查询日')).toHaveCount(0);
}

export async function returnToLog(page: Page, person: string, assignment: string) {
  const path = '/api/v1/persons/' + person + '/changes';
  const [log] = await Promise.all([
    page.waitForResponse(response => {
      const request = response.request();
      if (request.method() !== 'POST' || new URL(response.url()).pathname !== path) return false;
      const query = request.postDataJSON();
      return query.mode === 'unified' && query.assignmentId === assignment;
    }),
    page.getByRole('button', { name: '返回变更日志', exact: true }).click(),
  ]);
  expect(log.status()).toBe(200);
}

export async function selectPayDate(page: Page, day: string) {
  const rail = page.getByRole('navigation', { name: '生效日期' });
  await expect(rail).toBeVisible();
  const button = rail.locator('[data-day="' + day + '"]');
  if (await rail.locator('[data-date-menu="all"]').isVisible()) {
    await rail.locator('[data-date-menu="all"]').click();
    await page.getByRole('menuitem', { name: day, exact: true }).click();
  } else {
    await button.focus();
    await button.press('Enter');
  }
  await expect(rail.locator('[aria-current="date"]')).toContainText(day);
}
