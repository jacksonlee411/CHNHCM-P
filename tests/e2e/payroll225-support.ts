import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { entry, postAwardFixture, grantPay, preparePay } from './compensation214-support';
import { request } from './dated-object-support';

export async function declarePayer(page: Page, employer: string) {
  const path = 'legal-entities/' + employer + '/purposes';
  const prev = await request(page, 'GET', '/api/v1/' + path);
  await postAwardFixture(page, path, {
    expectedVersion: prev.body.version,
    row: { id: randomUUID(), role: 'payroll', kind: 'declaration', from: entry, basis: '薪资责任声明' },
  });
}
export async function readySingleCalendar(
  page: Page,
  sample: { employerId: string; assignment: string },
  month: string,
  annual: boolean,
) {
  await declarePayer(page, sample.employerId);
  const group = await postAwardFixture(page, 'payroll/groups', {
    code: 'T' + randomUUID().slice(0, 8),
    name: '单组月薪',
    employerId: sample.employerId,
    from: entry,
    basis: annual ? 'CALENDAR' : 'WEEKDAYS',
    payDay: 10,
  });
  await postAwardFixture(page, 'payroll/assignments/' + sample.assignment + '/membership', {
    from: entry,
    basis: '聘任通知',
    shares: [{ groupId: group.id, percent: '100' }],
  });
  await postAwardFixture(page, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
}

export async function twoPosts(page: Page) {
  const name = '许澄',
    main = await preparePay(page, { name, deferRateChange: true, minimum: '2000', guidance: '8000' });
  await declarePayer(page, main.employerId);
  const day = '2027-04-21',
    root = 'assignments/' + main.assignment;
  const policy = await request(page, 'GET', '/api/v1/assignment-policies');
  if (
    !policy.body.rows.some(
      (v: { purpose: string; from: string }) => v.purpose === 'secondary' && v.from <= day,
    )
  )
    await postAwardFixture(page, 'assignment-policies', {
      expectedVersion: policy.body.version,
      row: { id: randomUUID(), category: 'Employee', purpose: 'secondary', mode: 'JobOnly', from: entry },
    });
  const head = await request(page, 'GET', '/api/v1/' + root + '?businessAt=' + day);
  const side = (
    await postAwardFixture(page, root + '/additional-assignments', {
      expectedSourceVersion: head.body.sourceVersion,
      from: day,
      parallel: false,
      job: main.jobId,
      department: main.departmentId,
      notice: 'JS-47',
    })
  ).assignment as string;
  const sideHead = await request(page, 'GET', '/api/v1/assignments/' + side + '?businessAt=' + day);
  await postAwardFixture(page, 'assignments/' + side + '/grade-records', {
    expectedSourceVersion: sideHead.body.sourceVersion,
    grade: main.gradeId,
    businessDate: day,
    notice: 'JS-47 职级',
  });
  const actor = (await request(page, 'GET', '/api/v1/session')).body;
  grantPay(actor.instanceId, actor.subjectId, side, ['read', 'history', 'first', 'use']);
  for (const [assignment, from, amount] of [
    [main.assignment, '2027-04-01', '8000'],
    [side, day, '2200'],
  ]) {
    const pay = 'compensation/assignments/' + assignment + '/base-pay';
    const ctx = await request(
      page,
      'GET',
      '/api/v1/' + pay + '/context?businessAt=' + from + '&planId=' + main.planId,
      undefined,
      undefined,
      { 'X-Base-Pay-Format': '4' },
    );
    expect(ctx.status, ctx.body.message).toBe(200);
    await postAwardFixture(page, pay, {
      action: 'FIRST',
      effectiveDate: from,
      expectedVersion: ctx.body.version,
      planId: main.planId,
      componentId: ctx.body.selectedBasis.componentId,
      basisToken: ctx.body.selectedBasis.token,
      amount,
      reason: '个人工资决定',
    });
  }
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: main.componentId,
    purpose: 'BASE_PAY',
    item: 'BASIC',
    from: entry,
    frequency: 'MONTH',
    factor: 1,
    expectedRevision: '',
  });
  return { ...main, side };
}

export async function seedAward(
  page: Page,
  assignment: string,
  planId: string,
  day: string,
  amount: string,
  action = 'FIRST',
) {
  const root = 'compensation/assignments/' + assignment + '/base-pay';
  const q = await request(
    page,
    'GET',
    '/api/v1/' + root + '/context?businessAt=' + day + '&planId=' + planId,
    undefined,
    undefined,
    { 'X-Base-Pay-Format': '4' },
  );
  expect(q.status, q.body.message).toBe(200);
  return postAwardFixture(page, root, {
    action,
    effectiveDate: day,
    expectedVersion: q.body.version,
    planId,
    componentId: q.body.selectedBasis.componentId,
    basisToken: q.body.selectedBasis.token,
    amount,
    reason: '个人工资决定',
  });
}
