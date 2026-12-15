import { useContext, useLayoutEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';
import type { Completion } from './AssessmentForm';
import { EvidenceContext, useOriginalVisit, useEvidenceFallback } from './EvidenceReturn';
import { AssessmentVersions } from './AssessmentVersions';
import { Button, Typography } from '@mui/material';
import { ObjectForm } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { SettlementPageFrame, useSettlementLocation, type Operator } from './SettlementForm';
import { readAssessment, AssessmentDisplay, AssessmentReceipt, AssessmentRecovery } from './AssessmentDisplay';
import { useRegularWorkspace } from './regularReads';
import { TaxEvaluation, ContributionDetermination } from './AssessmentEditor';

export function Assessment({ session }: { session: Operator }) {
  const visit = useOriginalVisit(session);
  return <EvidenceContext.Provider value={visit}><Visit session={session} /></EvidenceContext.Provider>;
}

function Visit({ session }: { session: Operator }) {
  const visit = useContext(EvidenceContext)!;
  const { task, assignmentId, month, revision, invalidOriginal } = useSettlementLocation();
  const route = useLocation();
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
  const [completion, remember] = useState<Completion | undefined>(() =>
    visit.point?.receipt && { receipt: visit.point.receipt, restored: true });
  const [other, restored] = useState<Completion['receipt']>();
  const [editing, edit] = useState(false);
  const denied = [workspace.status, view.status].some(status => status && [401, 403, 404].includes(status));
  const rights = workspace.data?.capabilities;
  const current = view.data?.determined;
  const access = taxes ? rights?.['tax.evaluate']?.allowed : current?.revision
    ? current.capabilities.reassess?.allowed : rights?.['contribution.read']?.allowed;
  // A hidden current assessment need not hide an independently readable
  // original. Only the scoped choices endpoint may supply that exact revision.
  const hiddenCurrent = view.status === 404 && !workspace.error;
  const browse = taxes && !invalidOriginal && !revision && (!denied || hiddenCurrent) &&
    (!workspace.data || rights?.['tax.read']?.allowed === true);
  const allowed = !!rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed && !!view.data && !!access;
  const loading = !denied && (!workspace.data || !view.data);
  const chooseVersion = browse && !!workspace.data && view.status === 409;
  const error = invalidOriginal ? '无法定位所选原件，请核对修订' :
    view.error || (!revision && !view.data?.record &&
      (denied || (!!rights && !rights[taxes ? 'tax.read' : 'contribution.read']?.allowed))
      ? '当前不可查看所选原件。' : !denied ? workspace.error : undefined);
  useLayoutEffect(() => {
    if (denied || (!loading && !allowed)) edit(false);
    if ((denied && !browse) || (!revision && rights && !rights[taxes ? 'tax.read' : 'contribution.read']?.allowed)) visit.restrict();
  }, [denied, loading, allowed, revision, rights, browse]);
  useEvidenceFallback(!completion && !browse && (!!view.error || !!view.data || invalidOriginal) &&
    (!!revision || !!workspace.data || !!workspace.error || invalidOriginal),
    !!error || denied);
  function retry() { view.invalidate(); workspace.invalidate(); }
  function finish() { visit.clear(); edit(false); remember(undefined); retry(); }
  function saved(value: Completion) { edit(false); remember(value); }
  const history = other && <ObjectForm>
    <Button onClick={() => restored(undefined)}>关闭上次查回结果</Button>
    <AssessmentReceipt key={other.requestId} receipt={other} />
  </ObjectForm>;
  if (completion) return <SettlementPageFrame title={title} ready={true}
    feedback={{ busy: false, notice: '', error: '' }} actions={<Button onClick={finish}>返回当前办理</Button>}>
    {history}
    <AssessmentReceipt {...completion} target={completion.restored ? undefined : scope} />
  </SettlementPageFrame>;
  if (editing && !revision && !denied && (loading || allowed)) {
    const props = { session, scope, title, ready: allowed, error: error || workspace.error, retry, finish, saved, restored, history };
    return taxes ? <TaxEvaluation {...props} /> : <ContributionDetermination {...props} current={current} />;
  }
  return <SettlementPageFrame title={title} ready={!!view.data || !!error} readError={chooseVersion ? undefined : error}
    feedback={{ busy: false, notice: '', error: '' }}
    actions={<>
      {error && !invalidOriginal && <Button onClick={retry}>重新读取</Button>}
      {!revision && allowed && <Button id="assessment-editor" variant="contained" onClick={() => edit(true)}>
        {taxes ? '按拟发清单评估' : current?.revision ? '重核参缴义务' : '选择参缴登记'}
      </Button>}
    </>}>
    {history}
    {!revision && (!denied || browse) && !invalidOriginal && (taxes ? ['evaluate'] as const : ['determine', 'reassess'] as const).map(action =>
      <AssessmentRecovery key={action} action={action} session={session} invalidate={retry} restored={restored}
        active={!!rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed} />)}
    {chooseVersion && <Typography role="status">请按拟发修订选择本月的评估原版。</Typography>}
    {browse && <ObjectForm><AssessmentVersions assignmentId={assignmentId} month={month} enabled={!!workspace.data && !!(view.data || view.error)} /></ObjectForm>}
    {view.data && (revision || view.data.record || rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed) && <ObjectForm><AssessmentDisplay data={view.data} month={month} /></ObjectForm>}
  </SettlementPageFrame>;
}
