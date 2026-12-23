import type { Models } from '@chnhcm/api-client';
import { readChoices, usePayrollRead } from './regularReads';
import { trialGroups } from './proposalModel';
import type { PeriodScope } from './proposalRequests';

type Choice = Models['RegularChoice'];
async function collect(scope: PeriodScope, purpose: 'trial' | 'additional', businessAt: string, passive: boolean) {
  const rows: Choice[] = [];
  const seen = new Set<string>();
  const { assignmentId, periodId } = scope;
  for (let page = 1; ; page++) {
    const v = await readChoices('payroll', { purpose, businessAt, periodId, assignmentId, page }, passive);
    if (v.page !== page || (v.hasMore && !v.items.length)) throw Error('无法核对所选期间的完整清单。');
    for (const row of v.items) {
      if (!row.id || seen.has(row.id) || row.kind !== purpose || row.periodId !== periodId ||
          (row.personId && scope.personId && row.personId !== scope.personId) ||
          (purpose === 'additional' && (!row.revision || row.assignmentId !== assignmentId)))
        throw Error('无法核对原工资期、任职与清单，请重新查询。');
      seen.add(row.id);
      rows.push(row);
    }
    if (!v.hasMore) return rows;
  }
}

export function useTrials(scope: PeriodScope, businessAt: string, previous: string, enabled: boolean) {
  const key = enabled && businessAt ? JSON.stringify([scope, businessAt, previous]) : undefined;
  return usePayrollRead(key, async passive => {
    const rows = await collect(scope, 'trial', businessAt, passive);
    if (!rows.length) return { groups: undefined, additions: [] };
    const groups = trialGroups(rows, scope);
    if (!groups) throw Error('无法核对整组任职和原工资期。');
    const additions = previous ? (await Promise.all([...groups.keys()].map(assignmentId =>
      collect({ ...scope, assignmentId, personId: rows[0].personId }, 'additional', businessAt, passive)))).flat() : [];
    if (new Set(additions.map(v => v.id)).size !== additions.length) throw Error('追加输入重复，请重新核对。');
    return { groups, additions };
  });
}
