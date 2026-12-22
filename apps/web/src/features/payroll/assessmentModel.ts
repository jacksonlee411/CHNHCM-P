import type { Models } from '@chnhcm/api-client';

type Choice = Models['RegularChoice'];
export type AssessmentScope = { assignmentId: string; month: string; revision?: string };

export function taxInputs(assignmentId: string, proposal: Choice, ledger: Choice, account: Choice,
  person: Choice, balance: Models['TaxLedger']): Models['TaxEvaluateRequest'] {
  if (proposal.kind !== 'proposal' || !proposal.id || !proposal.revision || !assignmentId ||
      (proposal.assignmentId && proposal.assignmentId !== assignmentId) ||
      (proposal.personId && proposal.personId !== person.id) ||
      (proposal.accountId && proposal.accountId !== account.id) ||
      ledger.kind !== 'ledger' || !ledger.id || ledger.id !== balance.id ||
      !ledger.revision || ledger.revision !== balance.openingRevision ||
      !/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(ledger.revision) ||
      account.kind !== 'withholding' || !account.id || balance.scopeId !== account.id ||
      person.kind !== 'person' || !person.id || balance.personId !== person.id ||
      !Number.isSafeInteger(balance.throughSequence) || balance.throughSequence < 1) throw Error('请核对拟发清单、扣缴范围和税务累计账。');
  return { proposalId: proposal.id, proposalRevision: proposal.revision, ledgerId: balance.id,
    expectedVersion: balance.throughSequence, openingRevision: ledger.revision };
}

export function checkedTax(value: Models['TaxAssessmentRef'], scope: AssessmentScope, body?: Models['TaxEvaluateRequest']) {
  if (!value.revision || !value.memberId || !value.proposalId || !value.proposalRevision ||
      !Number.isSafeInteger(value.ledgerVersion) || value.assignmentId !== scope.assignmentId ||
      (scope.revision && value.revision !== scope.revision) ||
      (body && (body.proposalId !== value.proposalId || body.proposalRevision !== value.proposalRevision ||
        body.expectedVersion !== value.ledgerVersion))) throw Error('未能核对税务评估、账序及拟发修订。');
  return value;
}

export function determineInputs(scope: AssessmentScope, personId: string, rows: Choice[]): Models['DetermineRequest'] {
  const enrollmentRevisions: string[] = [];
  for (const row of rows) {
    if (row.kind !== 'enrollment' || !row.id || !row.revision || !row.accountId ||
        row.personId !== personId || row.assignmentId !== scope.assignmentId ||
        enrollmentRevisions.includes(row.revision)) throw Error('请核对参缴登记、人员和承担任职。');
    enrollmentRevisions.push(row.revision);
  }
  if (!enrollmentRevisions.length) throw Error('请选择参缴登记。');
  return { assignmentId: scope.assignmentId, month: scope.month, expectedRevision: scope.revision, enrollmentRevisions };
}

export function matchesAssessmentAttempt(receipt: Models['CommandReceipt'], personId?: string,
  request?: Models['DetermineRequest'] | Models['TaxEvaluateRequest']) {
  if (!request || (receipt.personId != null && receipt.personId !== personId)) return false;
  if ('ledgerId' in request) return receipt.action === 'evaluate' &&
    (receipt.proposalId == null || receipt.proposalId === request.proposalId) &&
    (receipt.proposalRevision == null || receipt.proposalRevision === request.proposalRevision);
  return receipt.original.id === request.assignmentId && receipt.original.revision !== request.expectedRevision &&
    (receipt.month == null || receipt.month === request.month);
}

export function checkedObligation(value: Models['ContributionView'], scope: AssessmentScope, personId?: string,
  request?: Models['DetermineRequest']) {
  if (request && (request.month !== scope.month || request.assignmentId !== scope.assignmentId ||
      request.expectedRevision === value.revision || !value.items?.length ||
      value.items.some(item => item.enrollmentVersion && !request.enrollmentRevisions.includes(item.enrollmentVersion))))
    throw Error('无法核对本次参缴登记及核定修订。');
  if ('payrollCollections' in value || !value.revision || !value.personId || value.month !== scope.month || (personId && value.personId !== personId) ||
      (scope.revision && value.revision !== scope.revision) || !Array.isArray(value.items) ||
      value.items.some(item => !item.assignmentId || !item.revision || !item.id || !item.accountId ||
        (value.accountId && value.accountId !== item.accountId))) throw Error('未能核对原月、人员与参缴义务修订。');
  return value;
}
