import type { Models } from '@chnhcm/api-client';

type Amounts = Models['TaxLedgerAmounts'];
type Entry = Models['TaxLedgerEntry'];
type Ledger = Models['TaxLedger'];
export type LedgerQuery = Pick<Ledger, 'id' | 'scopeId' | 'personId' | 'year'> & {
  opening: string | undefined; throughSequence?: number;
};

export const ledgerAmounts = [
  ['incomeCents', '收入'], ['exemptCents', '免税收入'], ['expensesCents', '减除费用'],
  ['specialCents', '专项扣除'], ['additionalCents', '专项附加扣除'], ['otherCents', '其他扣除'],
  ['reliefCents', '减免税额'], ['withheldCents', '已预扣税额'],
] as const satisfies ReadonlyArray<readonly [keyof Amounts, string]>;

function day(value: string) {
  if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const instant = new Date(value);
  return Number.isFinite(instant.getTime()) && instant.toISOString().slice(0, 10) === value;
}
function instant(value: string) {
  return typeof value === 'string' && day(value.slice(0, 10)) &&
    /^T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(value.slice(10)) &&
    Number.isFinite(Date.parse(value));
}
const validAmounts = (a: Amounts) => !!a && ledgerAmounts.every(([key]) => Number.isSafeInteger(a[key]));
const id = (s: unknown) => typeof s === 'string' && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(s);

// Check identity and completeness of the returned prefix. Each amount, including
// the current item, is supplied by M11. Never reconstruct a missing movement.
export function matchesLedger(ledger: Ledger, query: LedgerQuery) {
  if (!ledger || ![ledger.id, ledger.personId, ledger.scopeId, ledger.openingRevision].every(id) ||
    ledger.id !== query.id || ledger.personId !== query.personId || ledger.scopeId !== query.scopeId ||
    ledger.year !== query.year || ledger.openingRevision !== query.opening ||
    !Number.isSafeInteger(ledger.throughSequence) || !Array.isArray(ledger.entries) ||
    ledger.entries.length !== ledger.throughSequence - 1 ||
    typeof ledger.status !== 'string' || !['confirmed', 'pending', 'invalid'].includes(ledger.status) ||
    (query.throughSequence != null && (query.throughSequence !== ledger.throughSequence || ledger.status === 'pending')) ||
    !validAmounts(ledger.openingTotals) || !validAmounts(ledger)) return false;

  const unique = ['recognitionId', 'commitmentId', 'assessmentRevision'] as const;
  const seen = unique.map(() => new Set<string>());
  let last: Entry | undefined;
  for (const [i, row] of ledger.entries.entries()) {
    if (!row || row.sequence !== i + 2 || !day(row.incomeDate) || row.incomeDate.slice(0, 4) !== query.year ||
      !Number.isSafeInteger(row.incomeOrder) || row.incomeOrder < 1 || !instant(row.recordedAt) ||
      !validAmounts(row.current) || !validAmounts(row.cumulative) ||
      (last && (last.incomeDate > row.incomeDate ||
        (last.incomeDate === row.incomeDate && last.incomeOrder >= row.incomeOrder)))) return false;
    for (const [n, key] of unique.entries()) {
      if (!id(row[key]) || seen[n].has(row[key].toLowerCase())) return false;
      seen[n].add(row[key].toLowerCase());
    }
    last = row;
  }
  const end = last?.cumulative ?? ledger.openingTotals;
  return ledger.incomeDate === last?.incomeDate && ledgerAmounts.every(([key]) => ledger[key] === end[key]);
}
