import { useLayoutEffect, useRef } from 'react';
import { Alert, Button } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, unwrap } from '@chnhcm/api-client';
import { useOriginalRead } from './regularReads';
import { originalPayment } from './settlementTarget';
import { yuan } from './settlementAmount';
import { waitForFocus } from './sourceLocation';

export function PaymentProof({ allowed, failure, retry }: {
  allowed: boolean; failure?: string; retry: () => void;
}) {
  const [params] = useSearchParams();
  const { key } = useLocation();
  const keys = ['control', 'memberLine', 'request', 'paymentLine'];
  const ids = keys.map(k => params.get(k) ?? '');
  const [control, memberLine, requestId, lineId] = ids;
  const valid = params.size === keys.length && ids.every(id => /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(id));
  const view = useOriginalRead('tax', allowed && valid ? JSON.stringify([key, ids]) : undefined, async () => {
    const data = unwrap(await api.GET('/api/v1/tax/commitments/{id}', { params: { path: { id: control } } }));
    const preview = data.recognitionPreview;
    if (data.commitmentId !== control || !preview || preview.memberId !== data.memberId ||
        preview.requestId !== requestId || preview.lines.filter(l => l.id === memberLine && l.paymentLineId === lineId).length !== 1)
      throw Error('原付款依据不可查看。');
    const bank = unwrap(await api.GET('/api/v1/payment/results/{resultId}', { params: { path: { resultId: data.resultId } } }));
    const target = originalPayment(bank, data.resultId, requestId, lineId);
    if (!target) throw Error('未能核对付款请求和原行。');
    const history = target.request.history?.filter(r => r.lineId === lineId && (!r.resultId || r.resultId === data.resultId));
    return { line: target.line, history, channel: target.request.channel };
  });
  const original = allowed ? view.data : undefined;
  const error = failure || (valid ? view.error : '原付款链接不能唯一定位。');
  const title = useRef<HTMLHeadingElement>(null);
  const focus = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  useLayoutEffect(() => {
    focus.current = waitForFocus();
    return () => focus.current?.release();
  }, [key]);
  useLayoutEffect(() => {
    if (original || error) {
      focus.current?.focus(title.current);
      focus.current?.release();
    }
  }, [original, error]);
  function reread() {
    focus.current?.release();
    focus.current = waitForFocus();
    if (failure) retry();
    else view.invalidate();
  }
  return <>
    <h2 ref={title} tabIndex={-1}>{error ? '付款依据不可用' : '原付款行'}</h2>
    {error && <Alert severity="error" action={valid && <Button onClick={reread}>重新读取</Button>}>{error}</Alert>}
    {original && <ObjectDetailSection title={original.channel === 'LOCAL_TEST' ? '模拟渠道' : '付款记录'}>
      <ObjectDetailField label="原付款请求">{requestId}</ObjectDetailField>
      <ObjectDetailField label="原行号">{original.line.id}</ObjectDetailField>
      <ObjectDetailField label="付款方">{original.line.payerName || original.line.payerId}</ObjectDetailField>
      <ObjectDetailField label="任职">{original.line.assignmentId}</ObjectDetailField>
      <ObjectDetailField label="应付">{yuan(original.line.cents)}</ObjectDetailField>
      <ObjectDetailField label="到账">{yuan(original.line.creditedCents)}</ObjectDetailField>
      {original.line.returnedCents != null && <ObjectDetailField label="退回">{yuan(original.line.returnedCents)}</ObjectDetailField>}
      {original.history?.map(r => <ObjectDetailSection key={r.id} title={r.reversalEventId ? '撤回记录' : '渠道记录'}>
        {r.reference && <ObjectDetailField label="渠道回执号">{r.reference}</ObjectDetailField>}
        {r.kind === 'credit' && !r.paidOn && <Alert severity="warning">到账日待核。</Alert>}
        {r.paymentEventId && <ObjectDetailField label="支付事件">{r.paymentEventId}</ObjectDetailField>}
        {r.paidOn && <ObjectDetailField label="到账日">{r.paidOn}</ObjectDetailField>}
        {r.reversalEventId && <ObjectDetailField label="撤回事件">{r.reversalEventId}</ObjectDetailField>}
        {r.reversedOn && <ObjectDetailField label="撤回日">{r.reversedOn}</ObjectDetailField>}
        <ObjectDetailField label="金额">{yuan(r.cents)}</ObjectDetailField>
        <ObjectDetailField label="记录时间"><time dateTime={r.recordedAt}>{recordedTime(r.recordedAt)}</time></ObjectDetailField>
      </ObjectDetailSection>)}
    </ObjectDetailSection>}
    <Button component={Link} to="/tax/commitments" replace>返回所得确认</Button>
  </>;
}
