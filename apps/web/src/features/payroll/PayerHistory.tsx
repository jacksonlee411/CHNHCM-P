import { Button, Stack, Typography } from '@mui/material';
import { Link } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { rememberDetailOpener } from '../../shared/navigation';

type Option = Models['PayrollPayerCalculationOption'];
const actionLabel = { create: '新建', insert: '新增记录', correct: '更正记录', delete: '删除记录' };
export function optionText(row: Option) {
  if (row.deleted) return '已删除';
  if (!row.revision) return '默认关闭';
  return row.eligibilityOverride ? '允许' : '不允许';
}

export function payerLink(params: URLSearchParams, values: Record<string, string>) {
  const result = new URLSearchParams(params);
  result.set('section', 'payer');
  for (const [key, value] of Object.entries(values)) {
    if (value) result.set(key, value);
    else result.delete(key);
  }
  return '?' + result;
}

export function PayerOriginal({ row, params, current = false }: {
  row: Option; params: URLSearchParams; current?: boolean;
}) {
  const ref = (revision: string) => payerLink(params, { payer: row.payerId, revision, request: '' });
  return <ObjectDetailSection title={current ? '有效设置' : '登记原件'}>
    <ObjectDetailField label="薪资责任主体编号">{row.payerId}</ObjectDetailField>
    {row.revision && <ObjectDetailField label="生效日">{row.from}</ObjectDetailField>}
    <ObjectDetailField label="允许一次输入覆盖资格">{optionText(row)}</ObjectDetailField>
    {row.revision && <>
      {row.action && <ObjectDetailField label="操作">{actionLabel[row.action]}</ObjectDetailField>}
      {row.operator && <ObjectDetailField label="办理人">{row.operator}</ObjectDetailField>}
      {row.recordedAt && <ObjectDetailField label="办理时间"><time dateTime={row.recordedAt}>
        {recordedTime(row.recordedAt)}
      </time></ObjectDetailField>}
      <ObjectDetailField label="修订">{current ? row.revision :
        <span id="payroll-result" tabIndex={-1}>{row.revision}</span>}</ObjectDetailField>
      {row.sourceRevision && <Link id={current ? 'effective-payer-source' : 'payer-source'} state={{ payerBack: true }} onClick={rememberDetailOpener}
        to={ref(row.sourceRevision)}>{row.deleted ? '查看被删原件' : '查看更正前原件'}</Link>}
      {row.previousRevision && <Link id={current ? 'effective-payer-previous' : 'payer-previous'} state={{ payerBack: true }} onClick={rememberDetailOpener}
        to={ref(row.previousRevision)}>上次登记</Link>}
    </>}
  </ObjectDetailSection>;
}

export function PayerChanges({ items, params }: { items: Option[]; params: URLSearchParams }) {
  return <ObjectDetailSection title="变更日志">
    {!items.length && <Typography>暂无可读的变更记录。</Typography>}
    {items.map(row => <Stack key={row.revision} spacing={0.5}>
      <Typography>{row.action && actionLabel[row.action]} · {row.from} · {optionText(row)}</Typography>
      <Typography>{row.operator} {row.recordedAt && <time dateTime={row.recordedAt}>{recordedTime(row.recordedAt)}</time>}</Typography>
      {row.revision && <Button component={Link} id={'payer-change-' + row.revision} onClick={rememberDetailOpener}
        state={{ payerBack: true }} to={payerLink(params, { payer: row.payerId, revision: row.revision, request: '' })}
        sx={{ justifyContent: 'start', overflowWrap: 'anywhere' }}>查看原件 {row.revision}</Button>}
    </Stack>)}
  </ObjectDetailSection>;
}
