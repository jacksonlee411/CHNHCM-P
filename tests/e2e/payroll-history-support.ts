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

export function statutorySource(employer: string, tax: boolean, gross = '8000') {
  return {
    authorityId: employer, region: '合成地区', basisKind: 'SYNTHETIC', evidence: '四月首版',
    amount: '0', ...(tax ? { gross } : { employerAmount: '0' }),
  };
}

// The existing baseline still issues two real revisions. Keep all fixture
// writes here so only this adapter changes at the historical cutover.
export async function legacyAssessmentPair(page: Page, sample: { assignment: string; employerId: string }, kind: 'tax' | 'contribution') {
  const path = kind + '/assignments/' + sample.assignment + '/assessment?month=' + month;
  const inputs = statutorySource(sample.employerId, kind === 'tax');
  const first = await postAwardFixture(page, path, inputs);
  const current = await postAwardFixture(page, path, { ...inputs, expectedRevision: first.revision, evidence: '四月更正版' });
  return { first, current };
}

export async function prepareLegacyAssessments(page: Page, name: string) {
  const sample = await basicPay(page, name);
  await readySingleCalendar(page, sample, month, true);
  await declareAuthorities(page, sample.employerId);
  const tax = await legacyAssessmentPair(page, sample, 'tax');
  const contribution = await legacyAssessmentPair(page, sample, 'contribution');
  return { sample, month, tax, contribution };
}
