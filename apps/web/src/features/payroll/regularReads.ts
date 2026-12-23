import { createContext, useContext, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { receiptMatches, type PayDomain } from './regularReceipt';

// First presentation can rely on the very same authorized response only
// while the issuing visit is still current. The guard retains no payload.
type Receipt = Models['CommandReceipt'];
const firstRead = new WeakMap<Receipt, { stamp: object; current: () => boolean }>();
export function rememberReceiptVisit(receipt: Receipt, stamp: object, current: () => boolean) {
  firstRead.set(receipt, { stamp, current });
}
function consumeReceiptVisit(receipt: Receipt, stamp?: object) {
  const first = firstRead.get(receipt);
  firstRead.delete(receipt);
  return !!first && first.stamp === stamp && first.current();
}

export const readRegularReceipt = (domain: PayDomain, requestId: string) =>
  api.GET(`/api/v1/${domain}/command-receipts/{requestId}`, {
    params: { path: { requestId } },
  }).then(unwrap);

export function useNavigationWorkspace(session: Models['Principal'] | null, domain: PayDomain, visit?: string) {
  const identity = session ? JSON.stringify([domain, session.instanceId, session.subjectId, visit]) : undefined;
  const view = useRead(identity, () => api.GET(`/api/v1/${domain}/workspace`).then(unwrap), 'fresh');
  // The parent outlives the submitting editor. A new workspace response
  // or route is a new visit, even on browser Back to the same URL.
  const stamp = useMemo(() => view.key ? {} : undefined, [view.key]);
  return { ...view, stamp };
}

type Workspaces = Record<PayDomain, ReturnType<typeof useNavigationWorkspace>>;
export const RegularWorkspaces = createContext<Workspaces | null>(null);

// A navigation refresh withdraws the old read for the entire domain. A page
// cannot continue using its own earlier grant while the menu is rechecked.
export function useRegularWorkspace(_session: Models['Principal'], domain: PayDomain, enabled: boolean) {
  const workspaces = useContext(RegularWorkspaces);
  if (!workspaces) throw Error('缺少工资工作区');
  const active = workspaces[domain];
  return enabled ? active : { ...active, data: undefined, key: undefined, error: undefined, status: undefined };
}

// The menu determines when to re-read, never whether a particular original
// may be read. Even a failed workspace response has a new read identity.
export function useOriginalRead<T>(domain: PayDomain, key: string | undefined, read: () => Promise<T>) {
  const cycle = useContext(RegularWorkspaces)?.[domain].key;
  return useRead(key && cycle ? JSON.stringify([cycle, key]) : undefined, read, 'fresh');
}

function useReceiptVisit(domain: PayDomain) {
  const stamp = useContext(RegularWorkspaces)?.[domain].stamp;
  const epoch = useRef(0);
  const visible = () => document.visibilityState === 'visible' && document.hasFocus();
  const [visit, set] = useState(() => ({ visible: visible(), version: 0 }));
  useLayoutEffect(() => {
    const hide = () => set({ visible: false, version: ++epoch.current });
    const show = () => set({ visible: visible(), version: ++epoch.current });
    window.addEventListener('blur', hide);
    window.addEventListener('focus', show);
    window.addEventListener('pagehide', hide);
    window.addEventListener('pageshow', show);
    document.addEventListener('visibilitychange', show);
    return () => {
      window.removeEventListener('blur', hide);
      window.removeEventListener('focus', show);
      window.removeEventListener('pagehide', hide);
      window.removeEventListener('pageshow', show);
      document.removeEventListener('visibilitychange', show);
    };
  }, []);
  return { ...visit, stamp, current: () => visit.version === epoch.current && visible() };
}

export const receiptUnavailable = '当前无法核对原办理权限。';

// Keep command authorization separate from access to the business original.
// POST can supply more attribution than an intentionally minimal receipt.
// Check that attribution against the original inside read, never copy it
// into an answer from the command-receipt endpoint.
export function useReceiptOriginal<T>(domain: PayDomain, receipt: Receipt, context: unknown, read: (initial: boolean) => Promise<T>) {
  const visit = useReceiptVisit(domain);
  const key = visit.visible && visit.stamp ? JSON.stringify([visit.version, receipt, context]) : undefined;
  const pending = useRef(0);
  useLayoutEffect(() => () => { pending.current++; }, [key, visit.stamp]);
  return useOriginalRead(domain, key, async () => {
    const issued = ++pending.current;
    const same = sessionGuard();
    if (!visit.current()) throw Error(receiptUnavailable);
    const initial = !visit.version && consumeReceiptVisit(receipt, visit.stamp);
    if (!initial) {
      const current = await readRegularReceipt(domain, receipt.requestId).catch(() => undefined);
      if (!current || !same() || !visit.current() || issued !== pending.current ||
          !receiptMatches(domain, receipt.requestId, current, { ...receipt, ...receipt.original }) ||
          (domain === 'payroll' && ['proposal', 'candidate', 'result'].includes(receipt.original.kind) &&
            (['assignmentId', 'personId', 'periodId', 'month', 'proposalId', 'proposalRevision', 'resultId'] as const)
              .some(k => receipt[k] !== undefined && receipt[k] !== current[k])) ||
          (receipt.original.kind === 'assessment' &&
            (current.month !== receipt.month || (domain === 'tax' && current.assignmentId !== receipt.assignmentId))))
        throw Error(receiptUnavailable);
    }
    return read(initial);
  });
}

// Rechecking this visit after an uncertain response, a workspace refresh
// or a focus event must never count as another user action. Keep this key
// across temporary loss of the parent read. Explicit user queries can
// still start a new active read of the same selection.
export function usePayrollRead<T>(
  key: string | undefined,
  read: (passive: boolean) => Promise<T>,
  visit = key,
  automatic: boolean | (() => boolean) = false,
) {
  const last = useRef<string | undefined>(undefined);
  const active = useRef(false);
  const view = useRead(key, () => {
    const background = typeof automatic === 'function' ? automatic() : automatic;
    const passive = !active.current && (background || last.current === visit);
    active.current = false;
    last.current = visit;
    return read(passive);
  }, 'fresh');
  function reread() {
    active.current = true;
    view.invalidate();
  }
  return { ...view, reread };
}

type PickFrom = Parameters<typeof readChoices>[1];
export function readChoices(domain: PayDomain, query: {
  purpose: string;
  businessAt: string;
  accountId?: string;
  personId?: string;
  assignmentId?: string;
  periodId?: string;
  proposalId?: string;
  proposalRevision?: string;
  payerId?: string;
  q?: string;
  page: number;
}, passive = false) {
  if (passive && domain === 'payroll' && ['trial', 'additional', 'proposal', 'assessment'].includes(query.purpose))
    return api.GET('/api/v1/payroll/choices', { params: { query: { ...query, passive: true } } }).then(unwrap);
  return api.GET(`/api/v1/${domain}/choices`, { params: { query } }).then(unwrap);
}

export type ChoiceCriteria = Omit<PickFrom, 'q' | 'page'>;

export function useRegularChoices(
  domain: PayDomain,
  query: PickFrom | undefined,
  automatic?: () => boolean,
) {
  const key = query ? JSON.stringify([domain, query]) : undefined;
  const view = usePayrollRead(key, async passive => {
    if (!query) throw Error('请先选择办理条件');
    const result = await readChoices(domain, query, passive);
    if (result.page !== query.page || !Array.isArray(result.items) || result.items.some(row =>
      !row.id || row.kind !== query.purpose ||
      (query.accountId && row.accountId && query.accountId !== row.accountId) ||
      (query.personId && row.personId && query.personId !== row.personId) ||
      (query.periodId && row.periodId !== query.periodId) ||
      (query.proposalId && row.proposalId !== query.proposalId) ||
      (query.proposalRevision && row.proposalRevision !== query.proposalRevision) ||
      (query.payerId && row.payerId && row.payerId !== query.payerId) ||
      (query.purpose !== 'trial' && query.assignmentId && row.assignmentId && query.assignmentId !== row.assignmentId))) throw Error('无法核对本页记录，请重新查询');
    return result;
  }, key, automatic);
  return { ...view, invalidate: view.reread };
}

// These query inputs are held only while their selected rows are alive.
// A later check must use the same page, search and upstream selections.
type Choice = Models['RegularChoice'];
const origins = new WeakMap<Choice, PickFrom>();
export function selectedChoice(choice: Choice, query: PickFrom) {
  origins.set(choice, query);
  return choice;
}

export function useVerifiedPicks(
  domain: PayDomain,
  picks: Record<string, Choice | undefined>,
  permitted?: boolean,
  multiple = false,
) {
  const entries = Object.entries(picks).filter((pair): pair is [string, Choice] => !!pair[1]);
  const key = permitted && entries.length ? JSON.stringify([domain, entries.map(([key, choice]) =>
    [key, choice, origins.get(choice)])]) : undefined;
  const checked = useRead(key, async () => {
    const results = await Promise.all(entries.map(async ([name, selected]) => {
      const query = origins.get(selected);
      const purpose = multiple ? name.split('/')[0] : name;
      if (!query || query.purpose !== purpose) throw Error('请重新选择办理对象。');
      const result = await readChoices(domain, query, true).catch(error => {
        if (multiple && error instanceof ApiError && [403, 404].includes(error.status))
          throw new ApiError('SELECTION_UNAVAILABLE', '原选择不再可用，请重新选择。', error.status, name);
        throw error;
      });
      const matches = result.items.filter(row => row.id === selected.id && row.kind === purpose);
      const fields = ['sourceVersion', 'revision', 'authorityId', 'personId', 'accountId', 'assignmentId',
        'periodId', 'proposalId', 'proposalRevision', 'memberId', 'payerId'] as const;
      if (query.page !== result.page || matches.length !== 1 || fields.some(field => matches[0][field] !== selected[field]))
        throw new ApiError('SELECTION_UNAVAILABLE', '原选择已变化或不再可用，请重新选择。', 404, name);
      return [name, selectedChoice(matches[0], query)] as const;
    }));
    return Object.fromEntries(results);
  }, 'fresh');
  const data: Record<string, Choice | undefined> | undefined = entries.length ? checked.data : {};
  const unavailable = checked.status === 401 || checked.status === 403 || checked.status === 404;
  return { ...checked, data, unavailable };
}
