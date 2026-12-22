import type { Models } from '@chnhcm/api-client';

// assignmentId locates the workbench entry. Only a forecastProposal row
// binds it to a proposal. Candidate ownership is checked by the service.
export type ForecastScope = { assignmentId: string; periodId: string; month: string };
export type ForecastSource = ForecastScope & {
  proposalId: string; proposalRevision: string; personId: string; candidateId?: string;
};
export type BalanceSearch = {
  personId: string; payerId: string; fromMonth: string; toMonth: string;
  assignmentId?: string; code?: string; throughSequence?: number;
};

const id = (s?: string) => typeof s === 'string' && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(s);
const month = (m: string) => typeof m === 'string' && /^\d{4}-(0[1-9]|1[0-2])$/.test(m);
const safe = Number.isSafeInteger;
export function validSource(source: ForecastSource) {
  return [source.personId, source.periodId, source.assignmentId, source.proposalId, source.proposalRevision].every(id) &&
    (source.candidateId === undefined || id(source.candidateId)) && month(source.month);
}

export function forecastQuery(source: ForecastSource) {
  if (!validSource(source)) throw Error('请重新选择预测依据。');
  return source.candidateId ? { candidateId: source.candidateId }
    : { proposalId: source.proposalId, proposalRevision: source.proposalRevision };
}

export function forecastChoices(page: Models['RegularChoices'], scope: ForecastScope, date: string, number: number) {
  const seen = new Set<string>();
  if (page.page !== number || !Array.isArray(page.items) || page.items.length > 20 ||
      typeof page.hasMore !== 'boolean' || page.items.some(row => {
        const key = JSON.stringify([row.id, row.revision]);
        if (seen.has(key)) return true;
        seen.add(key);
        return row.kind !== 'forecastProposal' || row.plannedPaymentDate !== date || !id(row.id) || !id(row.revision) ||
          !id(row.personId) || row.assignmentId !== scope.assignmentId || row.periodId !== scope.periodId ||
          !row.plannedOrder || !safe(row.plannedOrder) || row.plannedOrder < 1 ||
          !row.recordedAt || !Number.isFinite(Date.parse(row.recordedAt)) || row.capabilities?.forecast?.allowed !== true;
      })) throw Error('无法核对拟发清单，请重新查询。');
  return page;
}

function coverage(missing: string[] | undefined, q: BalanceSearch) {
  return Array.isArray(missing) && missing.every((m, i) =>
    month(m) && m >= q.fromMonth && m <= q.toMonth && (!i || m > missing[i - 1]));
}

const monthIndex = (m: string) => Number(m.slice(0, 4)) * 12 + Number(m.slice(5));
function validRow(row: Models['PayrollForecastRow'], q: BalanceSearch, candidate: boolean, windowMonths: number) {
  if (!id(row.definitionId) || !id(row.definitionRevision) || !row.code || (q.code && row.code !== q.code) ||
      !['gross', 'personal', 'tax', 'net'].includes(row.stage) ||
      (row.dimension === 'person' ? row.assignmentId !== undefined : row.dimension !== 'assignment' || !id(row.assignmentId)) ||
      (q.assignmentId && row.assignmentId !== q.assignmentId) ||
      !coverage(row.postedMissingMonths, q) || (row.postedCents !== undefined && !safe(row.postedCents))) return false;
  const allMissing = row.postedMissingMonths.length === windowMonths;
  if (allMissing !== (row.postedCents === undefined)) return false;
  const later = !candidate && row.stage !== 'gross';
  if (row.reached === true) return !later && row.unavailableReason === undefined &&
    safe(row.currentCents) && safe(row.projectedCents) && coverage(row.projectedMissingMonths, q) &&
    JSON.stringify(row.projectedMissingMonths) === JSON.stringify(row.postedMissingMonths.filter(m => m !== q.toMonth));
  return row.reached === false && row.unavailableReason === (later ? 'notReached' : 'noMember') &&
    row.currentCents === undefined && row.projectedCents === undefined && row.projectedMissingMonths === undefined;
}

// Validate the projection as one response. Posted totals may span definitions
// with the same code. They are never an input to the forecast.
export function matchesForecast(result: Models['PayrollBalance'], q: BalanceSearch, source: ForecastSource) {
  const f = result.forecast;
  const candidate = !!source.candidateId;
  if (!f || !validSource(source) || !month(q.fromMonth) || q.fromMonth > q.toMonth || q.throughSequence !== undefined ||
      source.month !== q.toMonth || source.personId !== q.personId || result.personId !== q.personId ||
      result.payerId !== q.payerId || result.fromMonth !== q.fromMonth || result.toMonth !== q.toMonth ||
      !safe(result.throughSequence) || result.throughSequence < 0 ||
      typeof result.posted !== 'boolean' || typeof result.complete !== 'boolean' ||
      !Array.isArray(result.lines) || result.posted !== (result.lines.length > 0) || result.lines.some(l => !safe(l.amountCents) || !safe(l.throughSequence) ||
        l.throughSequence < 1 || l.throughSequence > result.throughSequence || !id(l.definitionRevision) ||
        !month(l.month) || l.month < q.fromMonth || l.month > q.toMonth ||
        (q.assignmentId && l.assignmentId !== q.assignmentId) || (q.code && l.code !== q.code)) ||
      result.totals?.some(t => !safe(t.amountCents) || (q.assignmentId && t.assignmentId !== q.assignmentId) ||
        (q.code && t.code !== q.code)) ||
      f.proposalId !== source.proposalId || f.proposalRevision !== source.proposalRevision ||
      f.candidateId !== source.candidateId || f.mode !== (candidate ? 'candidate' : 'proposal') ||
      f.condition !== (candidate ? 'awaitingSeal' : 'awaitingAssessment') || !Array.isArray(f.rows)) return false;
  const seen = new Set<string>();
  const windowMonths = monthIndex(q.toMonth) - monthIndex(q.fromMonth) + 1;
  const periods = new Map<string, Set<string>>();
  const revisions = new Map<string, Set<string>>();
  function mark(index: Map<string, Set<string>>, key: string, period: string) {
    if (!index.has(key)) index.set(key, new Set());
    index.get(key)!.add(period);
  }
  for (const line of result.lines) {
    if (line.assignmentId !== undefined && !id(line.assignmentId)) return false;
    mark(periods, line.assignmentId ?? '', line.month);
    mark(revisions, JSON.stringify([line.assignmentId, line.definitionRevision]), line.month);
  }
  return f.rows.every(row => {
    const key = JSON.stringify([row.definitionId, row.assignmentId]);
    if (seen.has(key)) return false;
    seen.add(key);
    if (!validRow(row, q, candidate, windowMonths)) return false;
    // Earlier revisions can carry another code. Each covered month needs
    // an original of this dimension, and this exact revision cannot be missing.
    const covered = periods.get(row.assignmentId ?? '');
    const exact = revisions.get(JSON.stringify([row.assignmentId, row.definitionRevision]));
    let witnessed = covered?.size ?? 0;
    for (const missing of row.postedMissingMonths) {
      if (exact?.has(missing)) return false;
      if (covered?.has(missing)) witnessed--;
    }
    return witnessed === windowMonths - row.postedMissingMonths.length;
  });
}

export function candidateSource(row: Models['WageSettlement'], scope: ForecastScope): ForecastSource | undefined {
  const regular = row.regular;
  if (row.state !== 'PENDING' || row.bonusOnly || row.month !== scope.month || row.periodId !== scope.periodId ||
      regular?.capabilities?.forecast?.allowed !== true || !id(row.id)) return;
  const source = { ...scope, candidateId: row.id, personId: row.personId, proposalId: regular.proposalId,
    proposalRevision: regular.proposalRevision };
  if (validSource(source)) return source;
}

export type Ticket = { source: ForecastSource; day?: string; page?: number; order?: number; recordedAt?: string };
// Links contain original identifiers and the applied lookup conditions only.
// A copied URL follows the same authorized read as an in-tab navigation.
export function forecastLocation({ source, day, order, page }: Ticket) {
  const { assignmentId, personId, periodId, month, proposalId, proposalRevision, candidateId } = source;
  const q = new URLSearchParams({ forecast: candidateId ? 'candidate' : 'proposal', assignment: assignmentId,
    person: personId, period: periodId, month, proposal: proposalId, revision: proposalRevision });
  if (candidateId) q.set('candidate', candidateId);
  else {
    q.set('day', day!);
    q.set('order', String(order));
    q.set('page', String(page));
  }
  return '/payroll/balances?' + q;
}

export function forecastTarget(search: string): Ticket | undefined {
  const q = new URLSearchParams(search);
  const mode = q.get('forecast');
  const required = ['forecast', 'assignment', 'person', 'period', 'month', 'proposal', 'revision',
    ...(mode === 'candidate' ? ['candidate'] : ['day', 'order', 'page'])];
  if (required.length !== q.size || required.some(k => q.getAll(k).length !== 1 || !q.get(k))) return;
  const source = { assignmentId: q.get('assignment')!, periodId: q.get('period')!, month: q.get('month')!,
    personId: q.get('person')!, proposalId: q.get('proposal')!, proposalRevision: q.get('revision')!,
    candidateId: q.get('candidate') ?? undefined };
  if (!validSource(source)) return;
  if (mode === 'candidate') return { source };
  const day = q.get('day')!;
  if (mode !== 'proposal' || !/^\d{4}-\d{2}-\d{2}$/.test(day) || ['order', 'page'].some(k =>
    !/^[1-9]\d*$/.test(q.get(k)!) || !Number.isSafeInteger(Number(q.get(k))))) return;
  return { source, day, order: Number(q.get('order')), page: Number(q.get('page')) };
}
