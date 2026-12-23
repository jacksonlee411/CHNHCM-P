import { api, unwrap, type Models } from '@chnhcm/api-client';
import { checkProposal } from './proposalModel';

export type PeriodScope = { assignmentId: string; periodId: string; personId?: string };
type Proposal = { id: string; revision: string };

export async function readProposal({ assignmentId, periodId, personId }: PeriodScope, { id, revision }: Proposal, passive = false) {
  const v = unwrap(await api.GET('/api/v1/payroll/assignments/{assignmentId}/income-proposals/{id}', {
    params: { path: { assignmentId, id }, query: { revision, passive: passive || undefined } },
  }));
  if (!id || !revision || v.id !== id || v.revision !== revision || v.assignmentId !== assignmentId ||
      !v.personId || (personId && v.personId !== personId) || v.periodId !== periodId) throw Error('无法核对原拟发清单。');
  return v;
}

export async function propose(scope: PeriodScope, csrf: string, body: Models['IncomeProposalCommand'], requestId: string) {
  const header = { 'X-CSRF-Token': csrf, 'Idempotency-Key': requestId };
  const response = await api.POST('/api/v1/payroll/assignments/{assignmentId}/income-proposals', {
    params: { path: { assignmentId: scope.assignmentId }, header }, body,
  });
  const original = checkProposal(body, unwrap(response), scope);
  return { requestId, action: 'create', original: { kind: 'proposal', id: original.id, revision: original.revision },
    personId: original.personId, assignmentId: original.assignmentId, periodId: original.periodId };
}

export type Operation =
  | { action: 'prepare'; body: Models['SettlementCommand'] }
  | { action: 'confirm' | 'cancel'; body: Models['SettlementCommand'] }
  | { action: 'reverse'; resultId: string; body: Models['ReverseWageCommand'] };

const routes = {
  prepare: '/api/v1/payroll/assignments/{assignmentId}/settlement/prepare',
  confirm: '/api/v1/payroll/assignments/{assignmentId}/settlement/confirm',
  cancel: '/api/v1/payroll/assignments/{assignmentId}/settlement/cancel',
} as const;

export function operationKind(action: Operation['action']) {
  return action === 'prepare' || action === 'cancel' ? 'candidate' : 'result';
}

export async function settle(scope: PeriodScope, csrf: string, op: Operation, requestId: string, bonus = false) {
  const header = { 'X-CSRF-Token': csrf, 'Idempotency-Key': requestId };
  const { assignmentId, periodId, personId } = scope;
  const result = op.action === 'reverse'
    ? unwrap(await api.POST('/api/v1/payroll/results/{resultId}/reverse', {
      params: { path: { resultId: op.resultId }, header }, body: op.body,
    }))
    : unwrap(await api.POST(routes[op.action], { params: { path: { assignmentId }, header }, body: op.body }));
  if (bonus) {
    if (op.action === 'reverse' || !result.bonusOnly || result.regular || !result.id ||
        !result.personId || (personId && result.personId !== personId) || result.periodId !== periodId ||
        (op.action === 'prepare' && (op.body.bonusOnly !== true || result.state !== 'PENDING')) ||
        (op.action === 'cancel' && (result.id !== op.body.candidateId || result.state !== 'CANCELLED')) ||
        (op.action === 'confirm' && (result.candidateId !== op.body.candidateId || result.state !== 'SEALED')))
      throw Error('无法核对原单发工资，请查原请求。');
    return { requestId, action: op.action, personId: result.personId, periodId, month: result.month, assignmentId,
      original: { kind: operationKind(op.action), id: result.id, revision: result.id } };
  }
  if (!result.id || !result.regular || result.periodId !== periodId || (personId && result.personId !== personId) ||
      (op.action === 'reverse' && result.regular.reverses !== op.resultId) ||
      (op.action === 'cancel' && result.id !== op.body.candidateId) ||
      (op.action === 'confirm' && result.candidateId !== op.body.candidateId) ||
      (op.action === 'prepare' && (result.regular.proposalId !== op.body.proposalId ||
        result.regular.proposalRevision !== op.body.proposalRevision ||
        (result.regular.memberId && result.regular.memberId !== op.body.memberId) ||
        (result.regular.assessmentRevision && result.regular.assessmentRevision !== op.body.assessmentRevision))))
    throw Error('无法核对办理结果，请查原请求。');
  return { requestId, action: op.action, personId: result.personId, periodId: result.periodId,
    original: { kind: operationKind(op.action), id: result.id, revision: result.id } };
}
