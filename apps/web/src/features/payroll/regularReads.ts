import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import type { PayDomain } from './regularReceipt';

export const readRegularReceipt = (domain: PayDomain, requestId: string) =>
  api.GET(`/api/v1/${domain}/command-receipts/{requestId}`, {
    params: { path: { requestId } },
  }).then(unwrap);

export function useRegularWorkspace(session: Models['Principal'] | null, domain: PayDomain, enabled: boolean) {
  const identity = session && enabled ? JSON.stringify([domain, session.instanceId, session.subjectId]) : undefined;
  return useRead(identity, () => api.GET(`/api/v1/${domain}/workspace`).then(unwrap), 'fresh');
}

type PickFrom = Parameters<typeof readChoices>[1];
function readChoices(domain: PayDomain, query: {
  purpose: string;
  businessAt: string;
  accountId?: string;
  personId?: string;
  assignmentId?: string;
  q?: string;
  page: number;
}) {
  return api.GET(`/api/v1/${domain}/choices`, { params: { query } }).then(unwrap);
}

export type ChoiceCriteria = Omit<PickFrom, 'q' | 'page'>;

export function useRegularChoices(
  domain: PayDomain,
  query: PickFrom | undefined,
) {
  const key = query ? JSON.stringify([domain, query]) : undefined;
  return useRead(key, async () => {
    if (!query) throw Error('请先选择办理条件');
    const result = await readChoices(domain, query);
    if (result.page !== query.page || !Array.isArray(result.items) || result.items.some(row =>
      !row.id || row.kind !== query.purpose ||
      (query.accountId && row.accountId && query.accountId !== row.accountId) ||
      (query.personId && row.personId && query.personId !== row.personId) ||
      (query.assignmentId && row.assignmentId && query.assignmentId !== row.assignmentId))) throw Error('无法核对本页记录，请重新查询');
    return result;
  }, 'fresh');
}
