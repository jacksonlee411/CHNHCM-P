import { Alert, Typography } from '@mui/material';
import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import { yuan } from './settlementAmount';

const stage = { gross: '应发', personal: '个人实扣', tax: '个人所得税', net: '净薪' };

function Coverage({ missing }: { missing: string[] }) {
  return <Typography variant="body2">{missing.length ? '资料不完整，缺月 ' + missing.join('、') : '期间完整'}</Typography>;
}

export function ForecastResults({ value }: { value: Models['PayrollBalanceForecast'] }) {
  return <>
    <Alert severity="info">{value.condition === 'awaitingAssessment'
      ? '清单只预测应发，尚未入账。继续办理前请核对前笔所得、税费和封存条件。'
      : '候选尚待封存，本次预测尚未入账。'}</Alert>
    {!value.rows.length && <Typography role="status">没有符合条件的预测指标。</Typography>}
    {value.rows.map(row => <ObjectDetailSection key={JSON.stringify([row.definitionId, row.assignmentId])}
      title={row.code + ' · ' + stage[row.stage]}>
      <ObjectDetailField label="累计维度">{row.assignmentId ? '任职 ' + row.assignmentId : '人员'}</ObjectDetailField>
      <ObjectDetailField label="已入账">
        {row.postedCents === undefined ? '无入账记录' : yuan(row.postedCents)}
        <Coverage missing={row.postedMissingMonths} />
      </ObjectDetailField>
      <ObjectDetailField label="本次预测">
        {row.reached ? yuan(row.currentCents!) : row.unavailableReason === 'notReached' ? '未到节点' : '本次没有对应分录'}
      </ObjectDetailField>
      {row.reached && <ObjectDetailField label="含本次的区间合计">
        {yuan(row.projectedCents!)}
        <Coverage missing={row.projectedMissingMonths!} />
      </ObjectDetailField>}
      <details>
        <summary>查看指标依据</summary>
        <ObjectDetailField label="指标号">{row.definitionId}</ObjectDetailField>
        <ObjectDetailField label="指标修订">{row.definitionRevision}</ObjectDetailField>
        <ObjectDetailField label="计算节点">{stage[row.stage]}</ObjectDetailField>
      </details>
    </ObjectDetailSection>)}
  </>;
}
