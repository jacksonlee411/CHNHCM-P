import { useContext, useLayoutEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { currentTaxAccess, legacyReadOnly } from './assessmentAccess';
import type { Completion } from './AssessmentForm';
import { EvidenceContext, useOriginalVisit, useEvidenceFallback } from './EvidenceReturn';
import { AssessmentVersions } from './AssessmentVersions';
import { usePriorRequest } from './PriorRequest';
import { Button } from '@mui/material';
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
  const [editing, edit] = useState(false);
  const denied = [workspace.status, view.status].some(status => status && [401, 403, 404].includes(status));
  const rights = workspace.data?.capabilities;
  const current = view.data?.determined;
  const access = current?.revision
    ? current.capabilities.reassess?.allowed : rights?.['contribution.read']?.allowed;
  // A hidden current assessment need not hide an independently readable
  // original. Only the scoped choices endpoint may supply that exact revision.
  const hiddenCurrent = view.status === 404 && !workspace.error;
  const browse = taxes && !invalidOriginal && !revision && !workspace.error && (!denied || hiddenCurrent) &&
    (!workspace.data || rights?.['tax.read']?.allowed === true);
  const readable = rights?.[taxes ? 'tax.read' : 'contribution.read']?.allowed === true;
  const legacy = !revision && legacyReadOnly(taxes, view.data?.record, workspace);
  const tax = currentTaxAccess(taxes && !invalidOriginal && !revision, rights, view);
  const allowed = taxes ? tax.evaluate : readable && !!view.data && access === true;
  // A completed workspace read can withdraw editing before the original
  // arrives. Discard that draft even if the original still needs selection.
  const unverifiedTax = taxes && (!!workspace.error || (!!view.error && !tax.selection));
  const canKeepDraft = !denied && !unverifiedTax && (!workspace.data ||
    (readable && (!taxes || rights?.['tax.evaluate']?.allowed === true) && !view.data && !tax.selection));
  const error = invalidOriginal ? '无法定位所选原件，请核对修订' :
    view.error || (!revision && !legacy && !!view.key
      ? workspace.error || (workspace.data && !readable ? '当前不可查看所选原件。' : undefined) : undefined);
  useLayoutEffect(() => {
    if (!canKeepDraft && !allowed) edit(false);
    if ((denied && !browse) || (!revision && rights && !readable)) visit.restrict();
  }, [denied, canKeepDraft, allowed, revision, rights, browse, readable]);
  useEvidenceFallback(!completion && !browse && (!!view.error || !!view.data || invalidOriginal) &&
    (!!revision || !!workspace.data || !!workspace.error || invalidOriginal),
    !!error || denied);
  function retry() { view.invalidate(); workspace.invalidate(); }
  function finish() { visit.clear(); edit(false); remember(undefined); retry(); }
  const lookup = usePriorRequest(workspace.key, retry, !!error || (!!workspace.key && !!view.key));
  const { inspectOther: inspect, restored } = lookup.callbacks;
  const checking = lookup.active;
  function saved(value: Completion) { lookup.dismiss(); edit(false); remember(value); }
  const history = checking && <ObjectForm>
    {lookup.panel(receipt => <AssessmentReceipt key={receipt.requestId} receipt={receipt} />)}
  </ObjectForm>;
  if (completion) return <SettlementPageFrame title={title} ready={true}
    feedback={{ busy: false, notice: '', error: '' }} actions={<Button onClick={finish}>返回当前办理</Button>}>
    <AssessmentReceipt {...completion} target={completion.restored ? undefined : scope} />
  </SettlementPageFrame>;
  if (editing && !revision && !denied && (canKeepDraft || allowed)) {
    const props = { session, scope, title, ready: allowed && !checking, error: checking || tax.selection ? undefined : error || workspace.error, retry, finish, saved, restored, history, inspect };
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
        active={readable && !checking} />)}
    {!checking && browse && <ObjectForm><AssessmentVersions conflict={tax.selection} assignmentId={assignmentId} month={month} enabled={!!workspace.data && !!(view.data || view.error)} /></ObjectForm>}
    {!checking && view.data && (revision || legacy || readable) && <ObjectForm><AssessmentDisplay data={view.data} month={month} /></ObjectForm>}
  </SettlementPageFrame>;
}
