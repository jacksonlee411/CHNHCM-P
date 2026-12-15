import { useContext, useLayoutEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import type { Completion } from './AssessmentForm';
import { EvidenceContext, useOriginalVisit, useEvidenceFallback } from './EvidenceReturn';
import { AssessmentVersions } from './AssessmentVersions';
import { Button, Typography } from '@mui/material';
import { ObjectForm } from '@chnhcm/ui';
import { useOriginalRead } from './regularReads';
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
  const workspace = useRegularWorkspace(session, taxes ? 'tax' : 'contribution', !invalidOriginal && !revision);
  const view = useOriginalRead(taxes ? 'tax' : 'contribution', invalidOriginal ? undefined : JSON.stringify([task, scope]),
    async () => {
      const data = await readAssessment(taxes, scope);
      const pick = route.state?.assessmentSelection;
      if (pick && revision && (pick.revision !== revision || data.evaluated?.proposalRevision !== pick.sourceVersion))
        throw Error('无法核对所选拟发修订，请重新选择评估原版。');
      return data;
    });
  const [completion, remember] = useState<Completion | undefined>(() =>
    visit.point?.receipt && { receipt: visit.point.receipt, restored: true });
  const [other, restored] = useState<Completion['receipt']>();
  const generation = useRef(0);
  const [checking, setChecking] = useState<string>();
  const [lookupFailed, failedLookup] = useState(false);
  useLayoutEffect(() => {
    // A held receipt belongs to the previous check. Do not consume the
    // command reference on its arrival, even if the new grant looks equal.
    generation.current++;
    if (checking && !other) failedLookup(true);
  }, [workspace.key]);
  function inspect(id: string) {
    failedLookup(false);
    const token = ++generation.current;
    setChecking(id);
    restored(undefined);
    return {
      current: () => token === generation.current,
      done: () => { if (token === generation.current) failedLookup(true); },
    };
  }
  function leaveLookup() {
    generation.current++;
    restored(undefined);
    setChecking(undefined);
  }
  const [editing, edit] = useState(false);
  const denied = [workspace.status, view.status].some(status => status && [401, 403, 404].includes(status));
  const rights = workspace.data?.capabilities;
  const current = view.data?.determined;
  const access = taxes ? rights?.['tax.evaluate']?.allowed : current?.revision
    ? current.capabilities.reassess?.allowed : rights?.['contribution.read']?.allowed;
  // A hidden current assessment need not hide an independently readable
  // original. Only the scoped choices endpoint may supply that exact revision.
  const hiddenCurrent = view.status === 404 && !workspace.error;
  const browse = taxes && !invalidOriginal && !revision && !workspace.error && (!denied || hiddenCurrent) &&
    (!workspace.data || rights?.['tax.read']?.allowed === true);
  const readable = rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed === true;
  const legacy = !revision && workspace.status === 404 && !!view.data?.record;
  const allowed = readable && !!view.data && access === true;
  const loading = !denied && (!workspace.data || !view.data);
  const chooseVersion = browse && readable && view.status === 409;
  const error = invalidOriginal ? '无法定位所选原件，请核对修订' :
    view.error || (!revision && !legacy && (workspace.status !== 404 || !!view.key)
      ? workspace.error || (workspace.data && !readable ? '当前不可查看所选原件。' : undefined) : undefined);
  useLayoutEffect(() => {
    if (denied || (!loading && !allowed)) edit(false);
    if ((denied && !browse) || (!revision && rights && !readable)) visit.restrict();
  }, [denied, loading, allowed, revision, rights, browse, readable]);
  useEvidenceFallback(!completion && !browse && (!!view.error || !!view.data || invalidOriginal) &&
    (!!revision || !!workspace.data || !!workspace.error || invalidOriginal),
    !!error || denied);
  function retry() { view.invalidate(); workspace.invalidate(); }
  function finish() { visit.clear(); edit(false); remember(undefined); retry(); }
  function saved(value: Completion) { leaveLookup(); edit(false); remember(value); }
  const history = !!checking && <ObjectForm>
    <Button onClick={() => { leaveLookup(); retry(); }}>关闭上次查回结果</Button>
    {other ? <AssessmentReceipt key={other.requestId} receipt={other} /> :
      <Typography role="status">{lookupFailed ? '尚未取得原请求结果，请关闭后再查。' : '正在核对原请求。'}</Typography>}
  </ObjectForm>;
  // The exact original is read independently. Never present it alongside
  // another result, including a previous success whose refresh has failed.
  if (other && !editing) return <SettlementPageFrame title={title} ready={true}
    feedback={{ busy: false, notice: '', error: '' }} actions={null}>{history}</SettlementPageFrame>;
  if (completion) return <SettlementPageFrame title={title} ready={true}
    feedback={{ busy: false, notice: '', error: '' }} actions={<Button onClick={finish}>返回当前办理</Button>}>
    <AssessmentReceipt {...completion} target={completion.restored ? undefined : scope} />
  </SettlementPageFrame>;
  if (editing && !revision && !denied && (loading || allowed)) {
    const props = { session, scope, title, ready: allowed && !checking, error: checking ? undefined : error || workspace.error, retry, finish, saved, restored, history, inspect };
    return taxes ? <TaxEvaluation {...props} /> : <ContributionDetermination {...props} current={current} />;
  }
  return <SettlementPageFrame title={title} ready={!!checking || !!view.data || !!error} readError={checking ? undefined : error}
    feedback={{ busy: false, notice: '', error: '' }}
    actions={<>
      {!checking && error && !invalidOriginal && <Button onClick={retry}>重新读取</Button>}
      {!checking && !revision && allowed && <Button id="assessment-editor" variant="contained" onClick={() => edit(true)}>
        {taxes ? '按拟发清单评估' : current?.revision ? '重核参缴义务' : '选择参缴登记'}
      </Button>}
    </>}>
    {history}
    {!revision && (!denied || browse) && !invalidOriginal && (taxes ? ['evaluate'] as const : ['determine', 'reassess'] as const).map(action =>
      <AssessmentRecovery key={action} action={action} session={session} invalidate={retry} restored={restored} inspect={inspect}
        active={readable} />)}
    {!checking && browse && <ObjectForm><AssessmentVersions conflict={chooseVersion} assignmentId={assignmentId} month={month} enabled={!!workspace.data && !!(view.data || view.error)} /></ObjectForm>}
    {!checking && view.data && (revision || legacy || readable) && <ObjectForm><AssessmentDisplay data={view.data} month={month} /></ObjectForm>}
  </SettlementPageFrame>;
}
