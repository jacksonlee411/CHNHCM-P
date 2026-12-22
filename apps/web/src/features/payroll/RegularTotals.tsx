import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { yuan } from './settlementAmount';

function Totals({ values, title, proposed }: {
  values: Models['RegularAmounts']; title: string; proposed: boolean;
}) {
  return <ObjectDetailSection title={title}>
    <ObjectDetailField label="应发">{yuan(values.grossCents)}</ObjectDetailField>
    <ObjectDetailField label={proposed ? '个人拟扣' : '个人实扣'}>{yuan(values.personalCents)}</ObjectDetailField>
    <ObjectDetailField label="个人所得税">{yuan(values.taxCents)}</ObjectDetailField>
    <ObjectDetailField label="净薪">{yuan(values.netCents)}</ObjectDetailField>
  </ObjectDetailSection>;
}

export function RegularTotals({ data, proposed }: { data: Models['RegularSettlement']; proposed: boolean }) {
  return <>
    <ObjectDetailField label="拟发日">{data.plannedPaymentDate}</ObjectDetailField>
    {data.reverses && <ObjectDetailField label="被反向处理的结果">{data.reverses}</ObjectDetailField>}
    <Totals values={data.current} title="本次变动" proposed={proposed} />
    <Totals values={data.month} title="全月合计" proposed={proposed} />
    <details>
      <summary>拟发与扣缴依据</summary>
      <ObjectDetailSection>
        <ObjectDetailField label="拟发清单">{data.proposalId}</ObjectDetailField>
        <ObjectDetailField label="拟发修订">{data.proposalRevision}</ObjectDetailField>
        {data.assessmentRevision && <ObjectDetailField label="评估修订">{data.assessmentRevision}</ObjectDetailField>}
        {data.memberId && <ObjectDetailField label="所得成员">{data.memberId}</ObjectDetailField>}
        {data.commitmentId && <ObjectDetailField label="所得确认控制记录">{data.commitmentId}</ObjectDetailField>}
      </ObjectDetailSection>
    </details>
  </>;
}
