import { Link } from 'react-router-dom';
import { Alert, Button } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { useOriginalRead, useReceiptOriginal } from './regularReads';
import { checkedBatch, checkedOpening, type Opening, type Party } from './openingModel';
import { yuan } from './settlementAmount';

export const original = async (id: string, party?: Party, passive?: boolean) => {
  const saved = unwrap(await api.GET('/api/v1/payroll/opening-balances/{id}', { params: { path: { id }, query: { passive } } }));
  return checkedBatch(saved, id, party);
};

export function OpeningDetails({ batch }: { batch: Opening }) {
  return <ObjectDetailSection title={batch.month + ' 工资期初'}>
    <ObjectDetailField label="薪资责任主体">{batch.payerId}</ObjectDetailField>
    <ObjectDetailField label="人员">{batch.personId}</ObjectDetailField>
    <ObjectDetailField label="批次号">{batch.id}</ObjectDetailField>
    <ObjectDetailField label="外部业务批号">{batch.sourceId}</ObjectDetailField>
    {batch.previous && <ObjectDetailField label="被更正批次">{batch.previous}</ObjectDetailField>}
    <ObjectDetailField label="入账账序">{batch.throughSequence}</ObjectDetailField>
    <ObjectDetailField label="记录时刻"><time dateTime={batch.recordedAt}>{recordedTime(batch.recordedAt)}</time></ObjectDetailField>
    {batch.lines.map(line => (
      <ObjectDetailField key={JSON.stringify([line.definitionRevision, line.assignmentId, line.sourceLine, line.member])}
        label={line.sourceLine + ' · ' + line.member}>
        {yuan(line.amountCents)} · 指标修订 {line.definitionRevision}
        {line.assignmentId && ' · 任职 ' + line.assignmentId}
      </ObjectDetailField>
    ))}
  </ObjectDetailSection>;
}


export function VerifiedBatch({ receipt, expected }: {
  receipt: Models['CommandReceipt']; expected?: Models['OpeningBalanceCommand'];
}) {
  const read = useReceiptOriginal('payroll', receipt, expected, async () => {
    const row = await original(receipt.original.id, undefined, true);
    checkedBatch(row, receipt.original.id, expected, receipt);
    return expected ? checkedOpening(row, expected) : row;
  });
  return <>
    {read.error && <Alert severity="warning" action={<Button onClick={read.invalidate}>重读原件</Button>}>
      当前无法核对原请求和对应期初。请勿重复提交。
    </Alert>}
    {read.data && <><Alert severity="success">已核对原请求对应的工资期初。</Alert><OpeningDetails batch={read.data} /></>}
  </>;
}

export function LinkedOpening({ id }: { id: string }) {
  const record = useOriginalRead('payroll', id, () => original(id));
  return <>
    <Button component={Link} to="/payroll/balances">返回工资累计</Button>
    {record.error && <Alert severity="error" action={<Button onClick={record.invalidate}>重新读取</Button>}>无法核对期初批次。</Alert>}
    {record.data && <OpeningDetails batch={record.data} />}
  </>;
}
