// An ambiguous bookmark must not silently turn into another operation.
// Revision-only errors can still return to the unambiguous current record.
export function settlementTarget(params: URLSearchParams) {
  const tasks = params.getAll('task');
  const worktime = tasks.some(task => task === 'attendance' || task === 'absence');
  const task = params.get('task') ?? 'results';
  const results = task === 'results';
  const proposal = task === 'proposal' || task === 'prepare';
  const fulfillment = task === 'payment' || task === 'cost';
  const assessment = task === 'tax' || task === 'contribution';
  const assignmentId = params.get('assignment') ?? '';
  const periodId = params.get('period') ?? '';
  const month = params.get('month') ?? '';
  const resultId = params.get('result') ?? '';
  const invalidTarget =
    (!results && !worktime && !fulfillment && !assessment && !proposal) ||
    ['task', 'assignment', 'month', 'period', 'candidate', 'result'].some(name =>
      params.getAll(name).length > 1 || (params.has(name) && !params.get(name)?.trim())) ||
    !assignmentId || ((results || fulfillment || proposal) && !periodId) ||
    (!results && !month) || (!!month && !/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) ||
    (params.has('list') && (task !== 'proposal' || params.getAll('list').length !== 1 || params.get('list') !== '1')) ||
    (proposal && [...params.keys()].some(k => !['assignment', 'period', 'month', 'task', 'list'].includes(k))) ||
    (fulfillment && !resultId) || (!fulfillment && !results && !!resultId) ||
    (!results && params.has('candidate')) || ((results || fulfillment || proposal) && params.has('revision'));
  const revisions = params.getAll('revision');
  return {
    invalidTarget,
    invalidWorktimeTarget: worktime && invalidTarget,
    invalidOriginal: revisions.length > 1 || (revisions.length === 1 && !revisions[0].trim()),
    assignmentId, periodId, month, resultId, task,
    revision: revisions[0] || undefined,
  };
}

// Only the original request owns a bank observation. Equal amounts, payers
// and presentation order are not row identifiers.
export function paymentLineFor<T extends { id: string }>(
  request: { resultId: string; lines: readonly T[] },
  observation: { resultId?: string; lineId?: string },
) {
  if (!observation.lineId || (observation.resultId && observation.resultId !== request.resultId)) return;
  const lines = request.lines.filter(line => line.id === observation.lineId);
  return lines.length === 1 ? lines[0] : undefined;
}

// Without a saved number only a single row is unambiguous. The month on an
// old desk link is a display hint. A numbered original must match it exactly.
export function selectSettlement<T extends { id: string; periodId: string; month: string }>(
  rows: readonly T[] | null | undefined,
  id: string | null,
  periodId: string,
  month: string,
) {
  const matches = id ? rows?.filter(row => row.id === id) : rows;
  if (matches?.length !== 1) return;
  const [row] = matches;
  return row.periodId === periodId && row.month === month ? row : undefined;
}

// Undefined starts a new visit. Null requires a deliberate choice after a
// withdrawal. Otherwise re-read only the number actually shown on this desk.
export function selectDeskRow<T extends { id: string; periodId: string; month: string }>(
  rows: readonly T[] | null | undefined, explicit: string | undefined,
  shown: string | null | undefined, periodId: string, month: string,
) {
  if (!explicit && shown === null) return;
  return selectSettlement(rows, explicit || shown || null, periodId, month);
}

export function originalPayment<R extends { id: string; resultId: string; lines: { id: string }[] }>(
  bank: { resultId: string; records: R[] }, resultId: string, requestId: string, lineId: string,
) {
  if (!resultId || !requestId || !lineId || bank.resultId !== resultId) return;
  const matches = bank.records.filter(r => r.id === requestId);
  if (matches.length !== 1 || matches[0].resultId !== resultId) return;
  const line = paymentLineFor<R["lines"][number]>(matches[0], { lineId, resultId });
  if (line) return { request: matches[0], line };
}
