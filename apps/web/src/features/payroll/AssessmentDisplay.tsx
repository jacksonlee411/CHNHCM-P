import { useContext } from 'react';
import { EvidenceContext, useEvidenceFallback } from './EvidenceReturn';
import { Alert, Button } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { receiptUnavailable, useReceiptOriginal } from './regularReads';
import { PendingActions } from './PendingActions';
import { useRegularCommand } from './useRegularCommand';
import { ContributionItems } from './ContributionItems';
import { checkedObligation, checkedTax, type AssessmentScope } from './assessmentModel';
import { matchesLegacyAssessment } from './assessmentAccess';
import { yuan } from './settlementAmount';

export const taxPath = '/api/v1/tax/assignments/{assignmentId}/assessment';
export const contributionPath = '/api/v1/contribution/assignments/{assignmentId}/assessment';

export async function readAssessment(taxes: boolean, scope: AssessmentScope, passive?: boolean) {
  const { assignmentId, month, revision } = scope;
  const params = { path: { assignmentId }, query: { month, revision, passive } };
  const v = taxes ? unwrap(await api.GET(taxPath, { params })) : unwrap(await api.GET(contributionPath, { params }));
  const record = v.record;
  if ((record !== null && !matchesLegacyAssessment(taxes, record, scope)) ||
      (v.regular !== undefined && (!v.regular || record !== null)) ||
      (revision && !record && !v.regular)) throw Error('无法定位所选原件，请核对修订');
  if (v.regular) {
    if ('proposalId' in v.regular && taxes) return { evaluated: checkedTax(v.regular, scope) };
    if ('items' in v.regular && !taxes) return { determined: checkedObligation(v.regular, scope), snapshot: !!revision };
    throw Error('无法核对原件所属业务。');
  }
  return { record };
}

export type AssessmentData = Awaited<ReturnType<typeof readAssessment>>;
export function AssessmentDisplay({ data, month }: { data: AssessmentData; month: string }) {
  const { record: v, evaluated, determined } = data;
  if (evaluated) return <ObjectDetailSection title={month + ' 个税计算结果'}>
    <ObjectDetailField label="本次税额">{yuan(evaluated.taxCents)}</ObjectDetailField>
    <ObjectDetailField label="全月税额">{yuan(evaluated.monthTaxCents)}</ObjectDetailField>
    <ObjectDetailField label="评估修订">{evaluated.revision}</ObjectDetailField>
    <details><summary>拟发与累计依据</summary>
      <ObjectDetailField label="拟发清单">{evaluated.proposalId}</ObjectDetailField>
      <ObjectDetailField label="拟发修订">{evaluated.proposalRevision}</ObjectDetailField>
      <ObjectDetailField label="所得成员">{evaluated.memberId}</ObjectDetailField>
      <ObjectDetailField label="税务账序">{evaluated.ledgerVersion}</ObjectDetailField>
    </details>
  </ObjectDetailSection>;
  if (determined) return <>
    {determined.revision && <ObjectDetailField label="核定修订">{determined.revision}</ObjectDetailField>}
    <ContributionItems view={determined} snapshot={data.snapshot} />
  </>;
  if (!v) return <Alert severity="info">本期尚无确认依据。</Alert>;
  const tax = 'grossCents' in v;
  return <ObjectDetailSection title={month + ' 工资薪金'}>
    <ObjectDetailField label="实际承担任职">{v.assignmentId}</ObjectDetailField>
    <ObjectDetailField label="责任主体">{v.authorityId}</ObjectDetailField>
    <ObjectDetailField label={tax ? '税区' : '参缴地'}>{v.region}</ObjectDetailField>
    <ObjectDetailField label="核准依据">{v.evidence} · {v.basisKind === 'SYNTHETIC' ? '合成样本' : '业务核准原件'}</ObjectDetailField>
    <ObjectDetailField label={tax ? '适用税额' : '个人应缴'}>{yuan(v.amountCents)}</ObjectDetailField>
    {tax ? <ObjectDetailField label="评估毛薪">{yuan(v.grossCents)}</ObjectDetailField> :
      v.employerCents != null && <ObjectDetailField label="单位承担">{yuan(v.employerCents)}</ObjectDetailField>}
    <ObjectDetailField label="确认时刻"><time dateTime={v.recordedAt}>{recordedTime(v.recordedAt)}</time></ObjectDetailField>
    <ObjectDetailField label="确认人">{v.operator}</ObjectDetailField>
    <ObjectDetailField label="确认修订">{v.revision}</ObjectDetailField>
  </ObjectDetailSection>;
}

export function AssessmentReceipt({ receipt, target, body, personId }: {
  receipt: Models['CommandReceipt']; target?: AssessmentScope; personId?: string;
  body?: Models['TaxEvaluateRequest'] | Models['DetermineRequest'];
}) {
  const view = useReceiptOriginal(receipt.action === 'evaluate' ? 'tax' : 'contribution', receipt, [target, body, personId], async () => {
    const tax = receipt.action === 'evaluate';
    const { id, revision } = receipt.original;
    const assignmentId = receipt.assignmentId ?? target?.assignmentId ?? (tax ? '' : id);
    const month = receipt.month ?? target?.month;
    if (!assignmentId || !month || (tax ? id !== revision : id !== assignmentId))
      throw Error('未能核对原请求。');
    const scope = { assignmentId, month, revision };
    const data = await readAssessment(tax, scope, true);
    if (tax && data.evaluated) {
      if ((receipt.proposalId && receipt.proposalId !== data.evaluated.proposalId) ||
          (receipt.proposalRevision && receipt.proposalRevision !== data.evaluated.proposalRevision))
        throw Error('无法核对原拟发清单。');
      checkedTax(data.evaluated, scope, body && 'ledgerId' in body ? body : undefined);
    } else if (!tax && data.determined) {
      if (receipt.personId && personId && receipt.personId !== personId) throw Error('原请求人员不一致。');
      checkedObligation(data.determined, scope, personId ?? receipt.personId, body && 'enrollmentRevisions' in body ? body : undefined);
    } else throw Error('未能读取对应修订。');
    return { data, month };
  });
  const visit = useContext(EvidenceContext);
  useEvidenceFallback(!!view.error || !!view.data, !!view.error);
  if (view.error) return <Alert severity="warning" action={<Button onClick={view.invalidate}>重读原件</Button>}>
    {view.error === receiptUnavailable ? receiptUnavailable : '当前无法读取对应原件。'}
  </Alert>;
  return view.data && <><Alert severity="success">原请求已保存。</Alert>
    <EvidenceContext.Provider value={visit && { ...visit,
      leaving: (event, point) => visit.leaving(event, { ...point, receipt }) }}>
      <AssessmentDisplay data={view.data.data} month={view.data.month} />
    </EvidenceContext.Provider></>;
}
export function AssessmentRecovery({ session, action, active, invalidate, restored, inspect }: {
  inspect: (id: string) => { current: () => boolean; done: () => void };
  restored: (receipt: Models['CommandReceipt']) => void;
  session: Models['Principal']; action: 'evaluate' | 'determine' | 'reassess'; active: boolean; invalidate: () => void;
}) {
  const command = useRegularCommand<never>({
    session, domain: action === 'evaluate' ? 'tax' : 'contribution', target: { kind: 'assessment', action },
    permitted: undefined, invalidate, restored, inspect, saved: () => {}, send: async () => { throw Error('仅可查回原件。'); },
  });
  if (!active) return null;
  return <>
    <PendingActions command={command} label={action === 'evaluate' ? '税务评估' : action === 'determine' ? '参缴核定' : '参缴重核'} />
  </>;
}
