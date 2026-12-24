import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField } from '@chnhcm/ui';
import { usePayrollRead } from './regularReads';
import { useRegularWorkspace, useVerifiedPicks } from './regularReads';
import { usePriorRequest } from './PriorRequest';
import { useRegularCommand } from './useRegularCommand';
import { useSettlementLocation, SettlementPageFrame, type Operator } from './SettlementForm';
import { PendingActions } from './PendingActions';
import { proposalMember } from './proposalModel';
import { readProposal, settle, type Operation } from './proposalRequests';
import { RegularChoice, choiceLabel } from './RegularChoice';
import { ProposalSummary, SavedWage } from './SavedWage';

type Choice = Models['RegularChoice'];
export function PrepareDesk({ session }: { session: Operator }) {
  const { assignmentId, periodId, month } = useSettlementLocation();
  const scope = { assignmentId, periodId };
  const requested = useRef<'proposal' | 'assessment' | undefined>(undefined);
  function automatic(purpose: 'proposal' | 'assessment') {
    if (requested.current !== purpose) return true;
    requested.current = undefined;
    return false;
  }
  const [day, date] = useState('');
  const [proposal, select] = useState<Choice>();
  const [assessment, pick] = useState<Choice>();
  const [saved, show] = useState<Models['CommandReceipt']>();
  const workspace = useRegularWorkspace(session, 'payroll', true);
  const caps = workspace.data?.capabilities;
  const read = caps?.['payroll.read']?.allowed === true;
  const view = usePayrollRead(read && JSON.stringify(scope) || undefined, async passive => {
    const v = unwrap(await api.GET('/api/v1/payroll/assignments/{assignmentId}/settlement', {
      params: { path: { assignmentId }, query: { periodId, passive: passive || undefined } },
    }));
    if (v.month !== month) throw Error('工资期与所属月不一致。');
    return v;
  });
  const permitted = view.data?.canSeal === true && caps?.['payroll.seal']?.allowed === true;
  const check = useVerifiedPicks('payroll', { proposal, assessment }, permitted);
  const p = check.data?.proposal;
  const a = check.data?.assessment;
  const source = usePayrollRead(p ? JSON.stringify([scope, p.id, p.revision, p.personId, p.assignmentId, p.periodId]) : undefined, async passive => {
    if (!p?.revision || p.periodId !== periodId || (p.assignmentId && p.assignmentId !== assignmentId))
      throw Error('无法定位所选拟发修订。');
    return readProposal({ ...scope, personId: p.personId }, { id: p.id, revision: p.revision }, passive);
  });
  const original = source.data;
  const body = a && original && proposalMember(a, original);
  const ready = !!body && p?.capabilities?.prepare?.allowed === true && a?.capabilities?.prepare?.allowed === true;
  function reset() { select(undefined); pick(undefined); }
  function invalidate() { workspace.invalidate(); view.invalidate(); check.invalidate(); source.invalidate(); }
  function reread() { workspace.invalidate(); view.reread(); check.invalidate(); source.invalidate(); }
  const denied = (!!caps && !read) || [view, workspace].some(v => !!v.status && v.status < 500);
  const revoked = denied || check.unavailable || (!!view.data && !permitted) || (!!source.status && source.status < 500);
  useLayoutEffect(() => {
    if (revoked) reset();
    if (denied) show(undefined);
  }, [revoked, denied]);
  const lookup = usePriorRequest(workspace.key, invalidate, !!view.data || denied || !!view.error || !!workspace.error);
  const command = useRegularCommand<Operation>({
    ...lookup.callbacks, session, domain: 'payroll', completedRequest: saved?.requestId, target: { kind: 'candidate', action: 'prepare', ...scope,
      proposalId: proposal?.id, proposalRevision: proposal?.revision },
    permitted: revoked ? false : original && a ? ready : undefined, invalidate,
    send: (op, key) => settle({ ...scope, personId: original?.personId }, session.csrf, op, key),
    saved: receipt => { reset(); show(receipt); view.invalidate(); },
  });
  const locked = command.busy || !!command.pending.length;
  const error = workspace.error || view.error || check.error || source.error ||
    (denied ? '当前无法读取工资期。' : view.data && !permitted ? '当前无法准备常规工资。' : '') ||
    (a && original && !body ? '无法核对拟发修订与所得成员。' : '');
  if (lookup.active) return <SettlementPageFrame title="准备正式封存" ready dirty={!!proposal || !!assessment}
    discard={reset} pending={locked} feedback={{ busy: false, notice: '', error: '' }} actions={null}>
    {lookup.panel(receipt => <SavedWage receipt={receipt} />)}
  </SettlementPageFrame>;
  return <SettlementPageFrame title="准备正式封存" ready={!!view.data || !!error}
    readError={error} feedback={{ error: '', notice: '', busy: command.busy }} pending={locked}
    dirty={!!proposal || !!assessment} discard={reset} actions={<>
      {error && <Button onClick={reread}>重新读取</Button>}
      {ready && body && permitted && !locked && <Button variant="contained"
        onClick={() => void command.submit({ action: 'prepare', body })}>生成待确认工资</Button>}
    </>}>
    {view.data && <>
      <PendingActions command={command} allowed={ready && permitted} label="准备正式封存" />
      {saved && <SavedWage receipt={saved} scope={scope} />}
    </>}
    {permitted && !locked && <ObjectForm>
      <ObjectDetailSection title={month + ' 所属工资'}>
        <ObjectTextField label="业务日期" required type="date" value={day}
          onChange={e => { requested.current = 'proposal'; date(e.target.value); reset(); }} />
        {!proposal && day && <RegularChoice domain="payroll" label="拟发清单" automatic={() => automatic('proposal')} criteria={{
          ...scope, businessAt: day, purpose: 'proposal',
        }} select={row => { requested.current = 'assessment'; select(row); pick(undefined); }} />}
        {proposal && <Button onClick={() => { requested.current = 'proposal'; reset(); }}>更换拟发清单</Button>}
      </ObjectDetailSection>
      {original && <ProposalSummary value={original} />}
      {original && <ObjectDetailSection title="税务评估">
        {!assessment && <RegularChoice domain="payroll" label="评估修订" automatic={() => automatic('assessment')} criteria={{
          ...scope, businessAt: day, purpose: 'assessment', proposalId: original.id, proposalRevision: original.revision,
        }} select={pick} />}
        {a && body && <>
          <ObjectDetailField label="评估修订">{choiceLabel(a)}</ObjectDetailField>
          <ObjectDetailField label="所得成员">{a.memberId}</ObjectDetailField>
        </>}
        {assessment && <Button onClick={() => { requested.current = 'assessment'; pick(undefined); }}>更换评估修订</Button>}
      </ObjectDetailSection>}
    </ObjectForm>}
  </SettlementPageFrame>;
}
