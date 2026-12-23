import { useEffect, useLayoutEffect, useState } from 'react';
import { Alert, Button } from '@mui/material';
import { ApiError, type Models } from '@chnhcm/api-client';
import { useLocation } from 'react-router-dom';
import { PendingActions } from './PendingActions';
import { verifyBonusOriginal } from './SavedWage';
import { readRegularReceipt } from './regularReads';
import { regularChannel } from './regularSubmission';
import { operationKind, settle, type Operation, type PeriodScope } from './proposalRequests';
import type { PriorCallbacks } from './PriorRequest';
import { useRegularCommand } from './useRegularCommand';

type Action = 'prepare' | 'confirm' | 'cancel';
type Props = {
  acceptedBonus: (action: Action, id: string) => void;
  recovery: PriorCallbacks; session: Models['Principal']; scope: PeriodScope; action: Action;
  row?: Models['WageSettlement']; selected?: string; message: string; allowed?: boolean; visible: boolean;
  canRecover: boolean; denied: boolean; refresh: () => void;
};

async function digest(value: string) {
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value));
  return Array.from(new Uint8Array(bytes), b => b.toString(16).padStart(2, '0')).join('');
}

// Keep the same three reference fields. The storage key partitions fixed
// operations by assignment, period and exact candidate without saving the form.
function useBonusScope({session, scope, selected, action}: Props) {
  const input = JSON.stringify([session.instanceId, session.subjectId, scope.assignmentId, scope.periodId, action]);
  const key = JSON.stringify([input, selected]);
  const [value, set] = useState<{key: string; current?: string; others: string[]; error?: boolean}>();
  useLayoutEffect(() => {
    let alive = true;
    const discover = async () => {
      try {
        const [group, item] = await Promise.all([digest(input), digest(key)]);
        if (!alive) return;
        const current = group + '/' + item;
        const kind = operationKind(action);
        const prefix = regularChannel('payroll', session, {kind, action, separateScope: group}).key + '/';
        const others: string[] = [];
        for (const name of Object.keys(localStorage)) {
          if (!name.startsWith(prefix)) continue;
          const suffix = name.slice(prefix.length);
          if (suffix === item || !/^[0-9a-f]{64}$/.test(suffix)) continue;
          const separateScope = group + '/' + suffix;
          if (regularChannel('payroll', session, {kind, action, separateScope}).read().length) others.push(separateScope);
        }
        set({key, current, others});
      } catch {
        if (alive) set({key, others: [], error: true});
      }
    };
    void discover();
    window.addEventListener('storage', discover);
    return () => { alive = false; window.removeEventListener('storage', discover); };
  }, [key]);
  return value?.key === key ? value : undefined;
}

// Preserve the original ApiError so a hidden receipt always invalidates the desk.
const missingReceipts = new WeakSet<ApiError>();
async function receiptFor(id: string, current: () => boolean, action: Action, period: string, previous?: string) {
  const receipt = await readRegularReceipt('payroll', id).catch(error => {
    if (error instanceof ApiError && error.status === 404) missingReceipts.add(error);
    throw error;
  });
  if (!current() || receipt.requestId !== id || receipt.action !== action || receipt.periodId !== period)
    throw Error('无法核对原申请号。');
  await verifyBonusOriginal(receipt, previous);
  return receipt;
}

// A closed or unselected candidate can be inspected but never resubmitted.
function EarlierBonus({props, separateScope}: {props: Props; separateScope: string}) {
  const {session, action, scope, denied, recovery, refresh, message} = props;
  const command = useRegularCommand<never>({
    ...recovery, session, domain: 'payroll', readDenied: denied, permitted: false, invalidate: refresh,
    target: {kind: operationKind(action), action, periodId: scope.periodId, separateScope},
    lookupReceipt: (id, current) => receiptFor(id, current, action, scope.periodId),
    send: async () => { throw Error('请先选择原候选。'); }, saved: refresh,
  });
  return <PendingActions command={command} label={message} />;
}

export function useBonusAction(props: Props) {
  const {acceptedBonus, recovery, session, scope, action, row, selected, message, visible, canRecover, denied, allowed, refresh} = props;
  const {key} = useLocation();
  const partition = useBonusScope(props);
  const separateScope = partition?.current;
  const [saved, setSaved] = useState<{id: string; key: string}>();
  const permitted = !!separateScope && visible && allowed === true && !denied &&
    (action === 'prepare' || !!row && row.id === selected);
  const body = (): Operation => action === 'prepare'
    ? { action, body: { periodId: scope.periodId, bonusOnly: true } }
    : { action, body: { periodId: scope.periodId, candidateId: selected! } };
  const command = useRegularCommand<Operation>({
    ...recovery, session, domain: 'payroll', readDenied: denied,
    target: {kind: operationKind(action), action, periodId: scope.periodId, separateScope: separateScope ?? 'loading'},
    permitted: denied ? false : canRecover ? permitted : undefined,
    invalidate: refresh,
    lookupReceipt: (id, current) => receiptFor(id, current, action, scope.periodId, selected),
    matchesAttempt: receipt => !!receipt.personId && (!row || row.personId === receipt.personId && row.month === receipt.month)
      && receipt.periodId === scope.periodId && !receipt.proposalId && !receipt.proposalRevision
      && (action !== 'cancel' || receipt.original.id === selected),
    retryMissing: error => error instanceof ApiError && missingReceipts.has(error) && permitted ? body() : undefined,
    send: (op, id) => settle({...scope, personId: row?.personId}, session.csrf, op, id, true),
    saved: receipt => setSaved({id: receipt.original.id, key}),
  });
  const pending = command.pending.length > 0;
  // The page guards navigation while a request is outstanding. Wait until
  // its reference has actually been cleared before changing the selection.
  useEffect(() => {
    if (!saved || pending || command.busy) return;
    setSaved(undefined);
    if (key === saved.key && !denied) acceptedBonus(action, saved.id);
  }, [saved, key, denied, pending, command.busy, acceptedBonus, action]);
  return {
    busy: command.busy,
    pending,
    button: (blocked: boolean) => permitted && !pending &&
      <Button disabled={blocked || !!saved} onClick={() => void command.submit(body())}>{message}</Button>,
    notice: canRecover && <>
      {partition?.error && <Alert severity="error">无法核对本期原请求，请检查浏览器存储。</Alert>}
      {separateScope && <PendingActions command={command} allowed={permitted} label={message} />}
      {partition?.others.map(other => <EarlierBonus key={other} props={props} separateScope={other} />)}
    </>,
  };
}
