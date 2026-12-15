import { api, unwrap, type Models } from '@chnhcm/api-client';
import { checkedObligation, checkedTax, type AssessmentScope } from './assessmentModel';
import { contributionPath, taxPath } from './AssessmentDisplay';

export type AssessmentCommand = Models['TaxEvaluateRequest'] | Models['DetermineRequest'];

export async function recordAssessment(scope: AssessmentScope, personId: string | undefined, csrf: string,
  body: AssessmentCommand, requestId: string): Promise<Models['CommandReceipt']> {
  const { assignmentId, month } = scope;
  const params = { path: { assignmentId }, query: { month },
    header: { 'X-CSRF-Token': csrf, 'Idempotency-Key': requestId } };
  if ('ledgerId' in body) {
    const value = checkedTax(unwrap(await api.POST(taxPath, { params, body })), scope, body);
    return { requestId, action: 'evaluate', original: { kind: 'assessment', id: value.revision, revision: value.revision },
      assignmentId: value.assignmentId, proposalId: value.proposalId, proposalRevision: value.proposalRevision };
  }
  if (body.assignmentId !== assignmentId || body.month !== month) throw Error('请核对参缴义务所属月和承担任职。');
  const value = checkedObligation(unwrap(await api.POST(contributionPath, { params, body })), scope, personId);
  if (!value.revision || value.revision === body.expectedRevision) throw Error('无法核对核定修订。');
  return { requestId, action: body.expectedRevision ? 'reassess' : 'determine',
    original: { kind: 'assessment', id: assignmentId, revision: value.revision },
    personId: value.personId, assignmentId, month: value.month };
}
