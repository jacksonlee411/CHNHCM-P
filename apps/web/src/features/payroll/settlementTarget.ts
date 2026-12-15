// An ambiguous bookmark must not silently turn into another operation.
// Revision-only errors can still return to the unambiguous current record.
export function settlementTarget(params: URLSearchParams) {
  const tasks = params.getAll('task');
  const worktime = tasks.some(task => task === 'attendance' || task === 'absence');
  const task = params.get('task') ?? 'results';
  const results = task === 'results';
  const fulfillment = task === 'payment' || task === 'cost';
  const assessment = task === 'tax' || task === 'contribution';
  const assignmentId = params.get('assignment') ?? '';
  const periodId = params.get('period') ?? '';
  const month = params.get('month') ?? '';
  const resultId = params.get('result') ?? '';
  const invalidTarget =
    (!results && !worktime && !fulfillment && !assessment) ||
    ['task', 'assignment', 'month', 'period', 'candidate', 'result'].some(name =>
      params.getAll(name).length > 1 || (params.has(name) && !params.get(name)?.trim())) ||
    !assignmentId || ((results || fulfillment) && !periodId) ||
    (!results && !month) || (!!month && !/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) ||
    (fulfillment && !resultId) || (!fulfillment && !results && !!resultId) ||
    (!results && params.has('candidate')) || ((results || fulfillment) && params.has('revision'));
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

// A deduction visible on the wage is not permission to fetch its source.
// Old projections with no explicit source flag also stay closed.
export function readableBasis(basis: import('@chnhcm/api-client').Models['StatutoryBasis']) {
  if (!basis || !('canReadOriginal' in basis) || basis.canReadOriginal !== true ||
    !basis.assignmentId?.trim() || !basis.revision?.trim()) return;
  return {
    assignment: basis.assignmentId,
    revision: basis.revision,
    region: basis.region,
    evidence: basis.evidence,
  };
}
