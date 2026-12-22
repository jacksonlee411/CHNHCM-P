import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { entry, postAwardFixture, preparePay } from './compensation214-support';
import { readySingleCalendar, seedAward } from './payroll225-support';

export const month = '2027-04';

export async function basicPay(page: Page, name: string) {
  await signIn(page);
  const sample = await preparePay(page, { name, minimum: '2000', guidance: '8000', deferRateChange: true });
  await seedAward(page, sample.assignment, sample.planId, month + '-01', '8000');
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: sample.componentId, purpose: 'BASE_PAY', item: 'BASIC',
    from: entry, frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  return sample;
}

export async function declareAuthorities(page: Page, employer: string) {
  const path = 'legal-entities/' + employer + '/purposes';
  for (const role of ['withholding', 'contribution']) {
    const existing = await request(page, 'GET', '/api/v1/' + path);
    await postAwardFixture(page, path, {
      expectedVersion: existing.body.version,
      row: { id: randomUUID(), role, kind: 'declaration', from: entry, basis: '核查用合成登记' },
    });
  }
}

// Only the disposable browser profile may receive pre-cutover originals.
// The helper verifies the profile owner and never calls a live write route.
export function importPayrollHistory(sample: { assignment: string; employerId: string }, kind: 'tax' | 'contribution' | 'publication', candidate = '', record: Record<string, string> = {}) {
  const raw = execFileSync('go', ['run', '-tags=integration', './tests/e2e/history-fixture'], {
    encoding: 'utf8',
    input: JSON.stringify({ Payroll: kind, Assignment: sample.assignment, Employer: sample.employerId, Candidate: candidate, ...record }),
  });
  return JSON.parse(raw);
}

export async function legacyAssessmentPair(page: Page, sample: { assignment: string; employerId: string }, kind: 'tax' | 'contribution') {
  const pair = importPayrollHistory(sample, kind);
  const path = '/api/v1/' + kind + '/assignments/' + sample.assignment + '/assessment?month=' + month;
  for (const row of [pair.first, pair.current]) {
    const original = await request(page, 'GET', path + '&revision=' + row.revision);
    if (original.status !== 200 || original.body.record?.revision !== row.revision) throw new Error('历史原件不可读取');
  }
  return pair;
}

export async function prepareLegacyAssessments(page: Page, name: string) {
  const sample = await basicPay(page, name);
  await readySingleCalendar(page, sample, month, true);
  await declareAuthorities(page, sample.employerId);
  const tax = await legacyAssessmentPair(page, sample, 'tax');
  const contribution = await legacyAssessmentPair(page, sample, 'contribution');
  return { sample, month, tax, contribution };
}


// Restore only cutover history. Current tax, contribution and payroll commands
// are exercised with their real inputs and separate duties in payroll045.
type OriginalPost = { assignment: string; employerId: string };
export async function restoreAssessment(page: Page, sample: OriginalPost, month: string,
  kind: 'tax' | 'contribution', gross: string, personal = '0', actor = 'admin') {
  const path = '/api/v1/' + kind + '/assignments/' + sample.assignment + '/assessment?month=' + month;
  const before = await request(page, 'GET', path);
  expect(before.status, before.body.message).toBe(200);
  if (kind === 'contribution' && before.body.record?.assignmentId === sample.assignment) return before.body.record;
  const record = importPayrollHistory(sample, kind, '', {
    Month: month, Gross: gross, Personal: personal, Previous: before.body.record?.revision ?? '', Actor: actor,
  });
  const old = await request(page, 'GET', path + '&revision=' + record.revision);
  expect(old.status, old.body.message).toBe(200);
  expect(old.body.record.revision).toBe(record.revision);
  return old.body.record;
}

export async function prepareHistoricalCandidate(page: Page, sample: OriginalPost) {
  const periodId = new URL(page.url()).searchParams.get('period');
  expect(periodId).toBeTruthy();
  const r = await request(page, 'POST', '/api/v1/payroll/assignments/' + sample.assignment + '/settlement/prepare', { periodId }, randomUUID());
  expect(r.status, r.body.message).toBe(200);
  expect(r.body.periodId).toBe(periodId);
  const url = new URL(page.url());
  url.searchParams.set('candidate', r.body.id);
  await page.goto(url.href);
  return r.body;
}

export async function restorePublication(page: Page, sample: OriginalPost, candidate: { id: string; periodId: string; month: string }, actor = 'admin') {
  const path = '/api/v1/payroll/assignments/' + sample.assignment + '/settlement/confirm';
  const key = randomUUID();
  const body = { periodId: candidate.periodId, candidateId: candidate.id };
  // New submissions against a legacy candidate are prohibited. The original
  // receipt of a pre-cutover submission can still be checked with current rights.
  const blocked = await request(page, 'POST', path, body, key);
  expect(blocked.status, blocked.body.message).toBe(409);
  const original = importPayrollHistory(sample, 'publication', candidate.id, {
    Month: candidate.month, Period: candidate.periodId, Key: key, Actor: actor,
  });
  const replay = await request(page, 'POST', path, body, key);
  expect(replay.status, replay.body.message).toBe(200);
  expect(replay.body.id).toBe(original.id);
  const url = new URL(page.url());
  url.searchParams.delete('candidate');
  url.searchParams.set('result', original.id);
  await page.goto(url.href);
  await expect(page.getByText(original.id, { exact: true }).first()).toBeVisible({ timeout: 30000 });
  return replay.body;
}
