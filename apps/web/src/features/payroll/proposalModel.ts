import type { Models } from '@chnhcm/api-client';

type Choice = Models['RegularChoice'];
type Group = { periodId: string; assignmentId: string; personId?: string };
export function trialGroups(rows: Choice[], selected: Group) {
  const people = new Set(rows.map(row => row.personId));
  const ids = new Set(rows.map(row => row.id));
  if (!rows.length || people.size !== 1 || ids.size !== rows.length ||
      !rows.some(row => row.assignmentId === selected.assignmentId) ||
      rows.some(row => !row.id || !row.personId || !row.assignmentId || row.kind !== 'trial' ||
        row.periodId !== selected.periodId || (row.sourceVersion != null && row.sourceVersion !== selected.periodId) || (selected.personId && selected.personId !== row.personId)))
    return;
  const grouped = new Map<string, Choice[]>();
  for (const row of rows) {
    const key = row.assignmentId!;
    grouped.set(key, [...(grouped.get(key) ?? []), row]);
  }
  return grouped;
}

// A row's presence is not evidence that it may be submitted. The caller must
// also check the current create capability on the chosen originals.
export function chosenTrials(groups: Map<string, Choice[]> | undefined, selected: Record<string, string>) {
  if (!groups?.size || Object.keys(selected).length !== groups.size) return;
  const rows: Choice[] = [];
  for (const [assignment, candidates] of groups) {
    const choice = candidates.find(item => item.id === selected[assignment]);
    if (!choice) return;
    rows.push(choice);
  }
  return rows;
}

export function checkProposal(body: Models['IncomeProposalCommand'], result: Models['IncomeProposal'], group: Group) {
  const sameIds = (a: string[], b: string[]) => a.length === b.length &&
    new Set(a).size === a.length && new Set(b).size === b.length && b.every(id => a.includes(id));
  if (!result.id || !result.revision || !result.personId || result.assignmentId !== group.assignmentId ||
      result.periodId !== group.periodId || result.periodId !== body.periodId ||
      (group.personId && group.personId !== result.personId) ||
      result.plannedPaymentDate !== body.plannedPaymentDate || result.plannedOrder !== body.plannedOrder ||
      result.previousResultId !== body.previousResultId || !sameIds(body.trialIds, result.trialIds) ||
      !sameIds(body.additionalInputIds ?? [], result.additionalInputIds ?? [])) throw Error('无法核对拟发清单与原试算。');
  return result;
}
export function proposalMember(row: Choice, current: Models['IncomeProposal']) {
  if (!row.id || row.kind !== 'assessment' || !row.memberId ||
      row.periodId !== current.periodId || row.proposalId !== current.id ||
      row.proposalRevision !== current.revision ||
      (row.personId && row.personId !== current.personId) ||
      (row.assignmentId && row.assignmentId !== current.assignmentId)) return;
  return { periodId: current.periodId, proposalId: current.id, proposalRevision: current.revision,
    assessmentRevision: row.id, memberId: row.memberId };
}
