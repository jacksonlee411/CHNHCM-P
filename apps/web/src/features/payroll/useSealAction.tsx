import { useLayoutEffect, useRef, useState } from 'react';
import { Button } from '@mui/material';
import type { Models } from '@chnhcm/api-client';
import { useLocation } from 'react-router-dom';
import { PendingActions } from './PendingActions';
import { SavedWage } from './SavedWage';
import { readRegularReceipt } from './regularReads';
import { operationKind, readProposal, settle, type Operation, type PeriodScope } from './proposalRequests';
import type { PriorCallbacks } from './PriorRequest';
import { useRegularCommand } from './useRegularCommand';

type Action = 'confirm' | 'cancel' | 'reverse';
type Props = {
  recovery: PriorCallbacks; session: Models['Principal']; scope: PeriodScope; action: Action; row?: Models['WageSettlement'];
  message: string; allowed?: boolean; visible: boolean; canRecover: boolean; denied: boolean; refresh: () => void;
};

export function useSealAction({ recovery, session, scope, action, row, message, visible, canRecover, denied, allowed, refresh }: Props) {
  const { key } = useLocation();
  const expected = useRef<{
    id: string; person: string; month: string; proposal: string; revision: string;
  } | undefined>(undefined);
  const [saved, setSaved] = useState<{ receipt: Models['CommandReceipt']; key: string; previous?: string }>();
  const command = useRegularCommand<Operation>({
    ...recovery, session, domain: 'payroll', readDenied: denied, completedRequest: saved?.receipt.requestId, target: { kind: operationKind(action), action, periodId: scope.periodId },
    // The desk is per person and period. A receipt names the assignment of
    // the original proposal, which can differ from the desk entry assignment.
    lookupReceipt: async (id, current) => {
      const receipt = await readRegularReceipt('payroll', id);
      const { assignmentId, personId, periodId, proposalId, proposalRevision } = receipt;
      if (!current() || !assignmentId || !periodId || !personId || !proposalId || !proposalRevision ||
          receipt.requestId !== id || receipt.action !== action) throw Error('无法核对本次拟发任职。');
      await readProposal({ assignmentId, personId, periodId }, { id: proposalId, revision: proposalRevision }, true);
      return receipt;
    },
    matchesAttempt: receipt => {
      const prior = expected.current;
      return !!prior && (action !== 'cancel' || receipt.original.id === prior.id) &&
        (!receipt.personId || receipt.personId === prior.person) && (!receipt.month || receipt.month === prior.month) &&
        (!receipt.proposalId || receipt.proposalId === prior.proposal) &&
        (!receipt.proposalRevision || receipt.proposalRevision === prior.revision);
    },
    permitted: denied ? false : canRecover ? visible && allowed === true : undefined, invalidate: refresh,
    send: async (op, requestId) => settle({ ...scope, personId: row?.personId }, session.csrf, op, requestId),
    saved: receipt => { setSaved({ receipt, key, previous: expected.current?.id }); refresh(); },
  });
  useLayoutEffect(() => {
    if (denied || (saved && key !== saved.key)) { expected.current = undefined; setSaved(undefined); }
  }, [key, denied, saved]);
  const pending = command.busy || command.pending.length > 0;
  function submit() {
    if (!visible || !allowed || pending || !row?.regular) return;
    expected.current = { id: row.id, person: row.personId, month: row.month,
      proposal: row.regular.proposalId, revision: row.regular.proposalRevision };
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
      <PendingActions command={command} allowed={visible && allowed && expected.current?.id === row?.id} label={message} />
      {saved?.key === key && <SavedWage receipt={saved.receipt} scope={scope} previous={saved.previous} />}
    </>,
  };
}
