import { useLayoutEffect, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import type { Completion } from './AssessmentForm';
import { RegularChoice } from './RegularChoice';
import { Button } from '@mui/material';
import { ObjectForm } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { SettlementPageFrame, useSettlementLocation, type Operator } from './SettlementForm';
import { readAssessment, AssessmentDisplay, AssessmentReceipt, AssessmentRecovery } from './AssessmentDisplay';
import { useRegularWorkspace } from './regularReads';
import { TaxEvaluation, ContributionDetermination } from './AssessmentEditor';

export function Assessment({ session }: { session: Operator }) {
  const { task, assignmentId, month, revision, invalidOriginal } = useSettlementLocation();
  const [params] = useSearchParams();
  const route = useLocation();
  const navigate = useNavigate();
  const taxes = task === 'tax';
  const title = (taxes ? '税务评估' : '参缴义务') + (revision ? '原件' : '');
  const scope = { assignmentId, month, revision };
  const view = useRead(invalidOriginal ? undefined : JSON.stringify([task, scope]),
    async () => {
      const data = await readAssessment(taxes, scope);
      const pick = route.state?.assessmentSelection;
      if (pick && revision && (pick.revision !== revision || data.evaluated?.proposalRevision !== pick.sourceVersion))
        throw Error('无法核对所选拟发修订，请重新选择评估原版。');
      return data;
    }, 'fresh');
  const workspace = useRegularWorkspace(session, taxes ? 'tax' : 'contribution', !invalidOriginal && !revision);
  const [completion, remember] = useState<Completion>();
  const [editing, edit] = useState(false);
  const denied = [workspace.status, view.status].some(status => status && [401, 403, 404].includes(status));
  const rights = workspace.data?.capabilities;
  const current = view.data?.determined;
  const access = taxes ? rights?.['tax.evaluate']?.allowed : current?.revision
    ? current.capabilities.reassess?.allowed : rights?.['contribution.read']?.allowed;
  const browse = taxes && !invalidOriginal && !revision && !denied && rights?.['tax.read']?.allowed === true;
  const allowed = !!rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed && !!view.data && !!access;
  const loading = !denied && (!workspace.data || !view.data);
  const error = invalidOriginal ? '无法定位所选原件，请核对修订' :
    view.error || (workspace.error && !denied ? workspace.error : undefined);
  useLayoutEffect(() => {
    if (denied || (!loading && !allowed)) edit(false);
  }, [denied, loading, allowed]);
  function retry() { view.invalidate(); workspace.invalidate(); }
  function finish() { edit(false); remember(undefined); retry(); }
  function saved(value: Completion) { edit(false); remember(value); }
  if (completion) return <SettlementPageFrame title={title} ready={true}
    feedback={{ busy: false, notice: '', error: '' }} actions={<Button onClick={finish}>返回当前办理</Button>}>
    <AssessmentReceipt {...completion} target={scope} />
  </SettlementPageFrame>;
  if (editing && !revision && !denied && (loading || allowed)) {
    const props = { session, scope, title, ready: allowed, error: error || workspace.error, retry, finish, saved };
    return taxes ? <TaxEvaluation {...props} /> : <ContributionDetermination {...props} current={current} />;
  }
  return <SettlementPageFrame title={title} ready={!!view.data || !!error} readError={error}
    feedback={{ busy: false, notice: '', error: '' }}
    actions={<>
      {error && !invalidOriginal && <Button onClick={retry}>重新读取</Button>}
      {!revision && allowed && <Button id="assessment-editor" variant="contained" onClick={() => edit(true)}>
        {taxes ? '按拟发清单评估' : current?.revision ? '重核参缴义务' : '选择参缴登记'}
      </Button>}
    </>}>
    {!revision && !denied && !invalidOriginal && (taxes ? ['evaluate'] as const : ['determine', 'reassess'] as const).map(action =>
      <AssessmentRecovery key={action} action={action} session={session} invalidate={retry}
        active={!!rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed} />)}
    {browse && <ObjectForm>
      <RegularChoice domain="tax" label="评估原版" criteria={{
        purpose: 'assessment', assignmentId, businessAt: month + '-01',
      }} select={choice => {
        if (!choice.revision || choice.revision !== choice.id || !choice.sourceVersion) return;
        const next = new URLSearchParams(params);
        next.set('revision', choice.revision);
        navigate('?' + next, { state: { fromPayroll: true, returnLabel: '返回税务评估',
          assessmentSelection: { revision: choice.revision, sourceVersion: choice.sourceVersion, origin: route.key } } });
      }} />
    </ObjectForm>}
    {view.data && (revision || view.data.record || rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed) && <ObjectForm><AssessmentDisplay data={view.data} month={month} /></ObjectForm>}
  </SettlementPageFrame>;
}
