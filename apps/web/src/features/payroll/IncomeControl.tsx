import { matchesRecognition, type RecognitionTarget } from './regularReceipt';
import { Link } from 'react-router-dom';
import { EvidenceContext, useEvidenceFocus, useEvidenceFallback } from './EvidenceReturn';
import { waitForFocus } from './sourceLocation';
import { useContext, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, UnsavedChangesDialog } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useReceiptOriginal, usePayrollRead } from './regularReads';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRegularCommand } from './useRegularCommand';
import { yuan } from './settlementAmount';

type Props = { session: Models['Principal']; id: string; paused?: boolean };
type Request = Models['TaxRecognitionRequest'];
type Control = Models['TaxCommitment'];

export function IncomeControl({ session, id, paused }: Props) {
  const evidence = useContext(EvidenceContext);
  const restore = useEvidenceFocus();
  const [recognition, select] = useState<RecognitionTarget | undefined>(evidence?.point?.recognition);
  const automatic = useRef<RecognitionTarget | undefined>(undefined);
  const visit = JSON.stringify([id, recognition]);
  const view = usePayrollRead(paused ? undefined : visit, async passive => {
    const data = recognition
      ? unwrap(await api.GET('/api/v1/tax/recognitions/{id}', { params: { path: { id: recognition.id }, query: { passive: passive || undefined } } }))
      : unwrap(await api.GET('/api/v1/tax/commitments/{id}', { params: { path: { id } } }));
    if (data.commitmentId !== id || !data.memberId || !data.revision ||
        (recognition && !matchesRecognition(data, recognition)) ||
        (data.recognitionPreview && data.recognitionPreview.memberId !== data.memberId)) {
      throw Error('未能核对所得成员与原确认记录，请重新选择。');
    }
    return data;
  }, visit, !!recognition && automatic.current === recognition);
  const data = view.data;
  const problem = useRef<HTMLDivElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const back = useRef<HTMLButtonElement>(null);
  const focus = useRef<{ intent: ReturnType<typeof waitForFocus>; previous?: RecognitionTarget } | undefined>(undefined);
  useEvidenceFallback(!!data || !!view.error, !!view.error, problem);
  useLayoutEffect(() => () => focus.current?.intent.release(), []);
  function change(target?: RecognitionTarget, intent = waitForFocus()) {
    evidence?.clear();
    focus.current?.intent.release();
    focus.current = { intent, previous: recognition };
    select(target);
  }
  useLayoutEffect(() => {
    const attempt = focus.current;
    if (!attempt || (!data && !view.error)) return;
    const same = data && attempt.previous && matchesRecognition(data, attempt.previous);
    const node = view.error ? problem.current : recognition ? back.current : same ? opener.current : null;
    const target = node ?? document.querySelector<HTMLElement>('.object-page h1');
    if (target && !node) target.tabIndex = -1;
    attempt.intent.focus(target);
    attempt.intent.release();
    focus.current = undefined;
  }, [data, recognition, view.error]);
  function reread() {
    change(recognition);
    view.reread();
  }
  const returnControl = <Button ref={back} onClick={() => change()}>返回控制记录</Button>;
  const [bound, bind] = useState<Pick<Control, 'memberId' | 'revision' | 'commitmentId' | 'resultId'>>();
  useLayoutEffect(() => {
    if (data && !recognition) bind({ resultId: data.resultId, memberId: data.memberId, revision: data.revision, commitmentId: data.commitmentId });
    else if (view.error || recognition) bind(undefined);
  }, [data, recognition, view.error]);
  const source = data ?? bound;
  if (view.error) return <Alert severity="error" ref={problem} tabIndex={-1} action={<>
    <Button onClick={reread}>重新读取</Button>
    {recognition && returnControl}
  </>}>{view.error}</Alert>;
  const preview = data?.recognitionPreview;
  return <>
    {data && <ObjectDetailSection title={recognition ? '所得确认原件' : '所得确认控制记录'}>
      <ObjectDetailField label="状态">{data.status === 'confirmed' ? '已确认所得' : data.status === 'pending' ? '已承诺，尚未确认所得' : '待核'}</ObjectDetailField>
      <ObjectDetailField label="拟发日">{data.plannedPaymentDate}</ObjectDetailField>
      <ObjectDetailField label="工资结果">{data.resultId}</ObjectDetailField>
      <ObjectDetailField label="所得成员">{data.memberId}</ObjectDetailField>
      {data.incomeDate && <ObjectDetailField label="所得日">{data.incomeDate}</ObjectDetailField>}
      {data.recognitionId && <ObjectDetailField label="所得确认号">{data.recognitionId}</ObjectDetailField>}
      {recognition ? returnControl :
        data.recognitionId && <Button ref={opener} onClick={() => change({ id: data.recognitionId!, revision: data.revision, memberId: data.memberId, resultId: data.resultId, commitmentId: data.commitmentId })}>查看所得确认原件</Button>}
    </ObjectDetailSection>}
    {data && preview && <ObjectDetailSection title="所得与到账依据">
      <ObjectDetailField label="到账依据">{({ ready: '已齐备', pending: '待核', confirmed: '已确认', invalid: '已失效', released: '已解除' })[preview.status]}</ObjectDetailField>
      <ObjectDetailField label="应发额">{yuan(preview.grossCents)}</ObjectDetailField>
      <ObjectDetailField label="个人扣减">{yuan(preview.personalCents)}</ObjectDetailField>
      {preview.incomeDate && <ObjectDetailField label="实际所得日">{preview.incomeDate}</ObjectDetailField>}
      <ObjectDetailField label="扣缴税款">{yuan(preview.taxCents)}</ObjectDetailField>
      <ObjectDetailField label="净薪">{yuan(preview.netCents)}</ObjectDetailField>
      {preview.paymentEventId && <ObjectDetailField label="支付事件">{preview.paymentEventId}</ObjectDetailField>}
      {preview.requestId && <ObjectDetailField label="原付款请求">{preview.requestId}</ObjectDetailField>}
      {preview.lines.map(line => <ObjectDetailSection key={line.id} title="所得成员明细">
        <ObjectDetailField label="成员行号">{line.id}</ObjectDetailField>
        <ObjectDetailField label="行净额">{yuan(line.amountCents)}</ObjectDetailField>
        <ObjectDetailField label="核对状态">{({ matched: '已匹配', pending: '待核', invalid: '已失效', released: '已解除' })[line.status]}</ObjectDetailField>
        {preview.requestId && line.paymentLineId && <Button component={Link}
          ref={node => restore(node, line.id)}
          onClick={event => evidence?.leaving(event, { reference: line.id, recognition })}
          to={'?' + new URLSearchParams({ control: data.commitmentId, memberLine: line.id, request: preview.requestId, paymentLine: line.paymentLineId })}>
          查看原付款行 {line.paymentLineId}
        </Button>}
      </ObjectDetailSection>)}
    </ObjectDetailSection>}
    {!recognition && source && <Recognition key={source.memberId + source.revision} data={source} current={data} session={session} invalidate={view.invalidate}
      saved={(target, intent) => {
        automatic.current = target;
        if (intent) change(target, intent);
        else select(target);
      }} />}
  </>;
}

function Recognition({ data, current, session, invalidate, saved }: {
  data: Pick<Control, 'memberId' | 'revision' | 'commitmentId' | 'resultId'>; current?: Control; session: Props['session']; invalidate: () => void; saved: (original: RecognitionTarget, intent?: ReturnType<typeof waitForFocus>) => void;
}) {
  const permitted = current && current.recognitionPreview?.status === 'ready' && current.capabilities?.recognize?.allowed === true;
  const body = { memberId: data.memberId, expectedRevision: data.revision };
  const waiting = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  useLayoutEffect(() => () => waiting.current?.release(), []);
  async function run(send: () => Promise<void> | undefined) {
    const intent = waitForFocus();
    waiting.current = intent;
    try { await send(); }
    finally {
      if (waiting.current === intent) {
        intent.release();
        waiting.current = undefined;
      }
    }
  }
  const command = useRegularCommand<Request>({
    session, domain: 'tax', target: { kind: 'recognition', action: 'recognize', revision: data.revision, resultId: data.resultId },
    permitted, invalidate, saved: receipt => {
      const intent = waiting.current;
      waiting.current = undefined;
      saved({ id: receipt.original.id, revision: receipt.original.revision,
        resultId: data.resultId, memberId: data.memberId, commitmentId: data.commitmentId }, intent);
    },
    send: async (body, requestId) => {
      const result = unwrap(await api.POST('/api/v1/tax/commitments/{id}/recognitions', { params: {
        path: { id: data.commitmentId }, header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': requestId },
      }, body }));
      if (result.commitmentId !== data.commitmentId || result.memberId !== data.memberId ||
          result.revision !== data.revision || result.resultId !== data.resultId || !result.recognitionId) throw Error('请查看原请求');
      return { action: 'recognize', requestId, resultId: result.resultId, original: { kind: 'recognition', id: result.recognitionId, revision: result.revision } };
    },
  });
  const pending = command.busy || !!command.pending.length;
  const exit = useDraftExit(pending, () => false, () => {});
  if (!current) return <UnsavedChangesDialog {...exit.dialog} pending />;
  return <>
    {command.error && <Alert severity="error">{command.error}</Alert>}
    {permitted && !pending && <Button variant="contained" onClick={() => void run(() => command.submit(body))}>确认所得</Button>}
    {command.pending.map(ref => <Alert key={ref.submissionId} severity="warning"
      action={<Button disabled={command.busy} onClick={() => void run(() => command.check(ref))}>查看保存结果</Button>}>
      所得确认结果待查。
    </Alert>)}
    {command.recovered && <RecoveredRecognition receipt={command.recovered} />}
    {permitted && command.retry && <Button disabled={command.busy} onClick={() => void run(command.resend)}>按原请求重送</Button>}
    <UnsavedChangesDialog {...exit.dialog} pending />
  </>;
}

function RecoveredRecognition({ receipt }: { receipt: Models['CommandReceipt'] }) {
  const { id, revision } = receipt.original;
  const view = useReceiptOriginal('tax', receipt, undefined, async () => {
    const row = unwrap(await api.GET('/api/v1/tax/recognitions/{id}', { params: { path: { id }, query: { passive: true } } }));
    if (!matchesRecognition(row, { id, revision, resultId: receipt.resultId }))
      throw Error('无法核对原所得确认。');
    return row;
  });
  if (view.error) return <Alert severity="warning" action={<Button onClick={view.invalidate}>重读原件</Button>}>
    当前无法核对原请求和所得确认。
  </Alert>;
  return view.data && <ObjectDetailSection title="原请求对应的所得确认">
    <ObjectDetailField label="所得确认号">{view.data.recognitionId}</ObjectDetailField>
    <ObjectDetailField label="原控制记录">{view.data.commitmentId}</ObjectDetailField>
    {view.data.incomeDate && <ObjectDetailField label="所得确认日">{view.data.incomeDate}</ObjectDetailField>}
  </ObjectDetailSection>;
}
