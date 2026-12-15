import type { Models } from '@chnhcm/api-client';
import type { SourcePage } from './sourceRequests';
import type { Values } from './sourceFields';

export type Choice = Models['RegularChoice'];
export type Picks = Record<string, Choice | undefined>;
export type Stage = [string, string];
const principal: Stage = ['principal', '责任主体'];
const account: Stage = ['account', '经办账户'];
const withholding: Stage = ['withholding', '扣缴范围'];
const person: Stage = ['person', '人员'];
const assignment: Stage = ['assignment', '任职'];

export const stages: Record<SourcePage, Stage[]> = {
  definitions: [],
  accounts: [principal, ['employer', '用人单位']],
  contributionPolicies: [principal],
  enrollments: [account, person, assignment],
  proofs: [account, person, ['enrollment', '参缴登记']],
  registrations: [principal],
  taxPolicies: [principal],
  identities: [withholding, person, assignment, ['registration', '扣缴登记']],
  deductions: [withholding, person],
  openings: [withholding, person],
};

export function changePick(order: Stage[], picks: Picks, purpose: string, choice?: Choice) {
  const next: Picks = {};
  for (const [key] of order) {
    if (key === purpose) {
      if (choice?.id && choice.kind === purpose) next[key] = choice;
      break;
    }
    if (!picks[key]) break;
    next[key] = picks[key];
  }
  return next;
}

export function choiceValues(picks: Picks): Values {
  const { principal, employer, account, person, assignment, enrollment, withholding, registration } = picks;
  return {
    authorityId: principal?.id ?? account?.authorityId ?? withholding?.authorityId ?? '',
    purposeVersion: principal?.sourceVersion ?? '',
    scopeId: withholding?.id ?? '', employerId: employer?.id ?? '', employerPurposeVersion: employer?.sourceVersion ?? '',
    personId: person?.id ?? '', assignmentId: assignment?.id ?? '',
    assignmentSource: assignment?.sourceVersion ?? '',
    accountId: account?.id ?? '', accountVersion: account?.revision ?? '',
    enrollmentId: enrollment?.id ?? '', enrollmentVersion: enrollment?.revision ?? '',
    registrationRevision: registration?.revision ?? '',
  };
}

export function canCreateSource(page: SourcePage, picks: Picks) {
  if (page === 'definitions') return true;
  if (!stages[page].every(([purpose]) => picks[purpose]?.kind === purpose && picks[purpose]?.id)) return false;
  if ((picks.principal && !picks.principal.sourceVersion) || (picks.employer && !picks.employer.sourceVersion)) return false;
  if (picks.account && (!picks.account.authorityId || !picks.account.revision)) return false;
  if (picks.enrollment && (!picks.enrollment.revision || picks.enrollment.personId !== picks.person?.id ||
      picks.enrollment.accountId !== picks.account?.id)) return false;
  if (picks.assignment && (!picks.assignment.sourceVersion || picks.assignment.personId !== picks.person?.id)) return false;
  if (page === 'enrollments' && picks.assignment?.accountId !== picks.account?.id) return false;
  if (page === 'identities' && !picks.registration?.revision) return false;
  const owner = {
    accounts: 'principal', contributionPolicies: 'principal', enrollments: 'assignment', proofs: 'enrollment',
    registrations: 'principal', taxPolicies: 'principal', identities: 'assignment', deductions: 'person', openings: 'person',
  }[page];
  const capability = page === 'openings' ? 'opening' : 'create';
  return picks[owner]?.capabilities?.[capability]?.allowed === true;
}
