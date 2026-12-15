import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import type { Page } from './fixtures';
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
export function importPayrollHistory(sample: { assignment: string; employerId: string }, kind: 'tax' | 'contribution' | 'publication', candidate = '') {
  const raw = execFileSync('go', ['run', '-tags=integration', './tests/e2e/history-fixture'], {
    encoding: 'utf8',
    input: JSON.stringify({ Payroll: kind, Assignment: sample.assignment, Employer: sample.employerId, Candidate: candidate }),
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
