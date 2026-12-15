import { api, unwrap, type Models } from '@chnhcm/api-client';
import { type ForecastSource, type ForecastScope, type Ticket, candidateSource, forecastChoices, validSource } from './forecastModel';
import { readChoices } from './regularReads';

export async function listed(scope: ForecastScope, day: string, page: number) {
  const { periodId, assignmentId } = scope;
  const result = await readChoices('payroll', {
    purpose: 'forecastProposal', periodId, assignmentId, businessAt: day, page,
  });
  return forecastChoices(result, scope, day, page);
}

export function proposalTicket(scope: ForecastScope, row: Models['RegularChoice'], page: number): Ticket {
  return {
    source: { assignmentId: scope.assignmentId, periodId: scope.periodId, month: scope.month,
      proposalId: row.id, proposalRevision: row.revision!, personId: row.personId! },
    day: row.plannedPaymentDate, page, order: row.plannedOrder, recordedAt: row.recordedAt,
  };
}

export function sameSource(a: ForecastSource, b?: ForecastSource) {
  return !!b && a.assignmentId === b.assignmentId && a.periodId === b.periodId && a.month === b.month &&
    a.personId === b.personId && a.candidateId === b.candidateId &&
    a.proposalId === b.proposalId && a.proposalRevision === b.proposalRevision;
}

export async function currentSource({ source, page, day, order, recordedAt }: Ticket) {
  if (!validSource(source)) return false;
  const { assignmentId, periodId, month } = source;
  const desk = unwrap(await api.GET('/api/v1/payroll/assignments/{assignmentId}/settlement', {
    params: { path: { assignmentId }, query: { periodId } },
  }));
  if (desk.month !== month) return false;
  if (source.candidateId) {
    const candidates = desk.candidates?.filter(row => row.id === source.candidateId);
    return candidates?.length === 1 && sameSource(source, candidateSource(candidates[0], { assignmentId, month, periodId }));
  }
  if (!page || !day) return false;
  const choices = await listed(source, day, page);
  return choices.items.some(row => row.plannedOrder === order && (!recordedAt || row.recordedAt === recordedAt) &&
    sameSource(source, proposalTicket(source, row, page).source));
}
