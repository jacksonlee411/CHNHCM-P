import { randomUUID } from 'node:crypto';
import type { Browser, TestInfo } from '@playwright/test';
import { expect, test, type Page } from './fixtures';
import { request, apiBU, apiDepartment } from './dated-object-support';
import { seed308 } from './staffing308-support';

export async function signIn(page: Page, login = 'admin') {
  await page.goto('/');
  await page.getByLabel('登录名').fill(login);
  await page.getByLabel('密码').fill('admin1234567');
  const [signedIn] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' && new URL(response.url()).pathname === '/api/v1/session/login'),
    page.getByRole('button', { name: '登录', exact: true }).click(),
  ]);
  expect(signedIn.status()).toBe(200);
  await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible();
}
export async function ensureEmployeePolicy(page: Page, purpose: 'hire' | 'secondary' | 'recruit', day: string) {
  const path = '/api/v1/assignment-policies';
  const policy = await request(page, 'GET', path);
  expect(policy.status, policy.body.message).toBe(200);
  const rows: { category: string; purpose: string; from: string; until?: string }[] = policy.body.rows;
  const rules = rows.filter(row => row.category === 'Employee' && row.purpose === purpose);
  if (rules.some(row => row.from <= day && (!row.until || day < row.until))) return;
  const nextStart = rules.map(row => row.from).filter(from => from > day).sort()[0];
  const saved = await request(page, 'POST', path, {
    expectedVersion: policy.body.version,
    row: { id: randomUUID(), category: 'Employee', purpose, mode: 'JobOnly', from: day, until: nextStart },
  }, randomUUID());
  expect(saved.status, saved.body.message).toBe(200);
}

const recruitPolicyPath = '/api/v1/assignment-policies';
type RecruitMode = 'JobOnly' | 'PositionCounted';
type RecruitRule = { id: string; revision: string; from: string; until?: string; mode: RecruitMode };
type OwnedRecruitRule = Omit<RecruitRule, 'revision' | 'until'> & { revision?: string };
const testRecruitRules = new WeakMap<TestInfo, OwnedRecruitRule>();

async function readRecruitRules(page: Page) {
  const result = await request(page, 'GET', recruitPolicyPath);
  expect(result.status, result.body.message).toBe(200);
  const rows = result.body.rows as (RecruitRule & { category: string; purpose: string })[];
  return {
    version: result.body.version as string,
    rows: rows.filter(row => row.category === 'Employee' && row.purpose === 'recruit'),
  };
}

// M05 and 105 both need open-ended offers, but use different recruitment modes.
// Keep the business period intact and retire only this test's synthetic rule.
export async function ensureTestRecruitRule(page: Page, from: string, mode: RecruitMode) {
  const info = test.info();
  const old = testRecruitRules.get(info);
  const policy = await readRecruitRules(page);
  const overlapping = policy.rows.filter(row => !row.until || from < row.until);
  if (old) {
    expect(old).toMatchObject({ from, mode });
    expect(overlapping).toEqual([expect.objectContaining({ id: old.id, revision: old.revision, from, mode })]);
    return;
  }
  expect(overlapping, '另一用例的招聘政策仍与本次开放期间重叠').toEqual([]);
  const rule: OwnedRecruitRule = { id: randomUUID(), from, mode };
  testRecruitRules.set(info, rule);
  const saved = await request(page, 'POST', recruitPolicyPath, {
    expectedVersion: policy.version,
    row: { id: rule.id, category: 'Employee', purpose: 'recruit', from, mode },
  }, randomUUID());
  expect(saved.status, saved.body.message).toBe(200);
  const installed = (await readRecruitRules(page)).rows.find(row => row.id === rule.id);
  expect(installed?.revision).toBeTruthy();
  rule.revision = installed!.revision;
}

export async function clearTestRecruitRule(browser: Browser, baseURL: string | undefined, info: TestInfo) {
  const rule = testRecruitRules.get(info);
  if (!rule) return;
  // Native zoom tests and restricted-user journeys close or switch their page.
  const context = await browser.newContext({ baseURL });
  try {
    const page = await context.newPage();
    await signIn(page);
    const latest = await readRecruitRules(page);
    const current = latest.rows.find(row => row.id === rule.id);
    if (!current) return;
    expect(current).toMatchObject({ from: rule.from, mode: rule.mode, ...(rule.revision ? { revision: rule.revision } : {}) });
    expect(current.until).toBeFalsy();
    const deleted = await request(page, 'POST', recruitPolicyPath + '/delete', {
      expectedVersion: latest.version, recordId: current.id, revision: current.revision,
    }, randomUUID());
    expect(deleted.status, deleted.body.message).toBe(200);
    expect((await readRecruitRules(page)).rows.some(row => row.id === rule.id)).toBe(false);
  } finally {
    testRecruitRules.delete(info);
    await context.close();
  }
}

export async function seed(
  page: Page,
  withDocument = true,
  employerFrom = '2027-04-01',
  options: { name?: string; familyId?: string; gradeId?: string; arrival?: string; setupFrom?: string } = {},
) {
  const arrival = options.arrival ?? '2027-04-01';
  const suffix = randomUUID().slice(0, 8),
    name = options.name ?? '入职试办' + suffix,
    department = '研发' + suffix,
    employer = '用人单位' + suffix,
    job = '专员' + suffix;
  const bu = await apiBU(page, '管理单元' + suffix, options.setupFrom);
  const dep = await apiDepartment(page, bu.id, { name: department, date: options.setupFrom });
  const family = options.familyId ? { id: options.familyId } : await seed308(page, 'jobfamily', undefined, { date: options.setupFrom });
  const positionJob = await seed308(page, 'job', family.id, {
    name: job,
    date: options.setupFrom,
    gradeIds: options.gradeId ? [options.gradeId] : undefined,
  });
  const send = async (path: string, input: object, status: number) => {
    const r = await request(page, 'POST', '/api/v1/' + path, input, randomUUID());
    expect(r.status, r.body.message).toBe(status);
    return r.body;
  };
  const countries = await request(page, 'GET', '/api/v1/country-regions?q=CN');
  const cn = countries.body.items.find((r: { code: string }) => r.code === 'CN');
  const entity = await send(
    'legal-entities',
    {
      code: 'H' + suffix,
      name: employer,
      countryRegionId: cn.id,
      subjectType: 'legal_person',
      registrationType: '登记证',
      registrationNumber: 'T' + suffix,
      establishingOrganization: '合成设立单位',
      operationType: 'CREATE',
      operationReason: 'NEW_LEGAL_ENTITY',
    },
    201,
  );
  await send(
    'legal-entities/' + entity.legalEntityId + '/purposes',
    {
      expectedVersion: '',
      row: {
        id: randomUUID(),
        role: 'employer',
        kind: 'declaration',
        basis: '设立及用工资格',
        from: employerFrom,
      },
    },
    200,
  );
  await ensureEmployeePolicy(page, 'hire', arrival);
  const saved = await send(
    'persons',
    {
      submissionId: randomUUID(),
      name,
      ...(withDocument ? { primaryDocument: { kind: 'passport', number: 'SYN-' + suffix } } : {}),
    },
    200,
  );
  return {
    name,
    department,
    employer,
    job,
    id: saved.id,
    buId: bu.id,
    departmentId: dep.id,
    employerId: entity.legalEntityId,
    jobId: positionJob.id,
  };
}

export async function issueAppointment(page: Page, sample: Awaited<ReturnType<typeof seed>>, roster: boolean, arrival = '2027-04-01') {
  const number = '合成人事任字-' + randomUUID().slice(0, 8);
  const ref = { source: randomUUID(), version: randomUUID(), line: roster ? randomUUID() : undefined };
  const rows = [
    {
      person: sample.id,
      line: ref.line,
      employer: { id: sample.employerId, name: sample.employer },
      arrival,
      department: { id: sample.departmentId, name: sample.department },
      job: { id: sample.jobId, name: sample.job },
    },
  ];
  const otherName = '同份名单乙' + randomUUID().slice(0, 8);
  if (roster) {
    const other = await request(page, 'POST', '/api/v1/persons', {
      submissionId: randomUUID(),
      name: otherName,
      primaryDocument: {kind: 'passport', number: 'SYN-' + randomUUID()},
    });
    expect(other.status).toBe(200);
    rows.push({ ...rows[0], person: other.body.id, line: randomUUID() });
  }
  const issued = await request(
    page,
    'POST',
    '/api/v1/appointment-decisions',
    {
      source: ref.source,
      number,
      roster,
      withdrawn: false,
      rows,
    },
    ref.version,
  );
  expect(issued.status, issued.body.message).toBe(200);
  return { ...ref, number, rows, otherName };
}
