import { useLayoutEffect, useRef, useState } from 'react';
import { Button } from '@mui/material';
import type { Models } from '@chnhcm/api-client';
import { useLocation } from 'react-router-dom';
import { PendingActions } from './PendingActions';
import { SavedWage } from './SavedWage';
import { operationKind, settle, type Operation, type PeriodScope } from './proposalRequests';
import { useRegularCommand } from './useRegularCommand';

type Action = 'confirm' | 'cancel' | 'reverse';
type Props = {
  session: Models['Principal']; scope: PeriodScope; action: Action; row?: Models['WageSettlement'];
  message: string; allowed?: boolean; visible: boolean; canRecover: boolean; denied: boolean; refresh: () => void;
};

export function useSealAction({ session, scope, action, row, message, visible, canRecover, denied, allowed, refresh }: Props) {
  const { key } = useLocation();
  const expected = useRef<string | undefined>(undefined);
  const [saved, setSaved] = useState<{ receipt: Models['CommandReceipt']; key: string; previous?: string }>();
  const command = useRegularCommand<Operation>({
    session, domain: 'payroll', completedRequest: saved?.receipt.requestId, target: { kind: operationKind(action), action, ...scope },
    permitted: denied ? false : canRecover ? visible && allowed === true : undefined, invalidate: refresh,
    send: async (op, requestId) => settle({ ...scope, personId: row?.personId }, session.csrf, op, requestId),
    saved: receipt => { setSaved({ receipt, key, previous: expected.current }); refresh(); },
  });
  useLayoutEffect(() => {
    if (denied || (saved && key !== saved.key)) { expected.current = undefined; setSaved(undefined); }
  }, [key, denied, saved]);
  const pending = command.busy || command.pending.length > 0;
  function submit() {
    if (!visible || !allowed || pending || !row?.regular) return;
    expected.current = row.id;
    const op: Operation = action === 'reverse'
      ? { action, resultId: row.id, body: { ...scope } }
      : { action, body: { periodId: scope.periodId, candidateId: row.id } };
    void command.submit(op);
  }
  return {
    pending,
    button: (blocked: boolean) => visible && row?.regular && allowed && !pending &&
      <Button color={action === 'reverse' ? 'error' : 'primary'} disabled={blocked} onClick={submit}>{message}</Button>,
    notice: canRecover && <>
      <PendingActions command={command} allowed={visible && allowed && expected.current === row?.id} label={message} />
      {saved?.key === key && <SavedWage receipt={saved.receipt} scope={scope} previous={saved.previous} />}
      {command.recovered && <SavedWage receipt={command.recovered} />}
    </>,
  };
}
