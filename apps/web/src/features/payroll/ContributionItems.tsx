import { EvidenceContext, useEvidenceFocus } from './EvidenceReturn';
import { useContext, useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { Alert, Button } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { insurance } from './sourceFields';
import { yuan } from './settlementAmount';

type Item = Models['ContributionItem'];
type View = Models['ContributionView'];
const states: Record<string, string> = {
  paid: '已缴', unpaid: '未缴', unknown: '缴费情况待核', not_due: '无应缴额',
  enrolled: '参缴', exempt: '免缴', active: '有效', determined: '已核定', reassessed: '已重核',
};

function SourceEvidence({ item }: { item: Item }) {
  const id = useId();
  const context = useContext(EvidenceContext);
  const restore = useEvidenceFocus();
  const proofKey = (revision: string) => [item.id, item.revision, revision].join('/');
  const [open, setOpen] = useState(() => item.proofs?.some(p => p.revision && context?.point?.reference === proofKey(p.revision)) ?? false);
  const hasEvidence = item.accountVersion || item.enrollmentVersion || item.policyVersion || item.baseVersion ||
    item.baseCents != null || item.proofs?.length;
  if (!hasEvidence) return null;
  return <>
    <Button aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>{open ? '收起' : '查看'}核定依据</Button>
    <div hidden={!open} id={id}>
      {open && <>
        {item.accountVersion && <ObjectDetailField label="账户修订">{item.accountVersion}</ObjectDetailField>}
        {item.enrollmentVersion && <ObjectDetailField label="参缴登记修订">{item.enrollmentVersion}</ObjectDetailField>}
        {item.policyVersion && <ObjectDetailField label="规则修订">{item.policyVersion}</ObjectDetailField>}
        {item.baseVersion && <ObjectDetailField label="缴费基数修订">{item.baseVersion}</ObjectDetailField>}
        {item.baseCents != null && <ObjectDetailField label="缴费基数">{yuan(item.baseCents)}</ObjectDetailField>}
        {item.proofs?.map((proof, i) => <ObjectDetailSection key={proof.revision ?? i} title="缴费证明">
          <ObjectDetailField label="缴费状态">{states[proof.status] ?? '待核'}</ObjectDetailField>
          {proof.paidOn && <ObjectDetailField label="缴费日">{proof.paidOn}</ObjectDetailField>}
          {proof.id && proof.revision && <>
            <ObjectDetailField label="证明金额">{yuan(proof.amountCents)}</ObjectDetailField>
            <Button component={Link} ref={node => restore(node, proofKey(proof.revision!))}
              onClick={e => context?.leaving(e, { reference: proofKey(proof.revision!) })}
              state={{ fromObligationProof: true }}
              to={'/contribution/obligations?' + new URLSearchParams({
              id: proof.id, revision: proof.revision, businessAt: item.from,
            })}>查看证明原件</Button>
          </>}
        </ObjectDetailSection>)}
      </>}
    </div>
  </>;
}

function ObligationLink({ item, revision, view, label }: { item: Item; revision: string; view: View; label: string }) {
  const context = useContext(EvidenceContext);
  const restore = useEvidenceFocus();
  const key = [item.accountId, item.id, item.revision, revision].join('/');
  return <Button component={Link} ref={node => restore(node, key)} state={{ fromObligations: true }}
    onClick={event => context?.leaving(event, { reference: key })}
    to={'/contribution/obligations?' + new URLSearchParams({
      item: item.id, revision, accountId: item.accountId, personId: view.personId, month: view.month,
    })}>{label}</Button>;
}

export function ContributionItems({ view, original, snapshot }: { view: View; original?: boolean; snapshot?: boolean }) {
  const when = snapshot ? '核定时' : '当前';
  return <>
    {view.items.map(item => (
      <ObjectDetailSection key={[item.accountId, item.id, item.revision].join('/')} title={Object.hasOwn(insurance, item.kind) ? insurance[item.kind] : '参缴项目'}>
        {item.reviewRequired && <Alert severity="warning">{when}义务与扣收情况需要核对。</Alert>}
        <ObjectDetailField label="经办账户">{item.accountId}</ObjectDetailField>
        <ObjectDetailField label="承担任职">{item.assignmentId}</ObjectDetailField>
        <ObjectDetailField label="原月">{view.month}</ObjectDetailField>
        <ObjectDetailField label="核定状态">{states[item.status] ?? '待核'}</ObjectDetailField>
        <ObjectDetailField label="生效日">{item.from}</ObjectDetailField>
        {item.until && <ObjectDetailField label="失效日（不含）">{item.until}</ObjectDetailField>}
        <ObjectDetailField label="个人义务">{yuan(item.employeeCents)}</ObjectDetailField>
        <ObjectDetailField label="义务变化">{yuan(item.deltaCents)}</ObjectDetailField>
        <ObjectDetailField label={when + '工资已扣'}>{yuan(item.payrollCents)}</ObjectDetailField>
        <ObjectDetailField label={when + '另行收取'}>{yuan(item.collectedCents)}</ObjectDetailField>
        <ObjectDetailField label={when + '已预留'}>{yuan(item.reservedCents)}</ObjectDetailField>
        <ObjectDetailField label={when + '可扣余额'}>{yuan(item.availableCents)}</ObjectDetailField>
        <ObjectDetailField label={when + '多收金额'}>{yuan(item.excessCents)}</ObjectDetailField>
        {item.employerCents != null && <ObjectDetailField label="单位义务">{yuan(item.employerCents)}</ObjectDetailField>}
        {item.employerDeltaCents != null && <ObjectDetailField label="单位义务变化">{yuan(item.employerDeltaCents)}</ObjectDetailField>}
        {original && <>
          <ObjectDetailField label="义务原号">{item.id}</ObjectDetailField>
          <ObjectDetailField label="义务修订">{item.revision}</ObjectDetailField>
        </>}
        {!original && <ObligationLink view={view} item={item} revision={item.revision} label="查看义务原件" />}
        {item.previous && item.previous !== item.revision &&
          <ObligationLink view={view} item={item} revision={item.previous} label="查看上版义务" />}
        <SourceEvidence item={item} />
      </ObjectDetailSection>
    ))}
  </>;
}
