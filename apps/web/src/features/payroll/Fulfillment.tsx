import { yuan } from './settlementAmount';
import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailSection,
  ObjectDetailField,
  ObjectTextField,
  ObjectForm,
  recordedTime,
} from '@chnhcm/ui';
import { paymentLineFor } from './settlementTarget';
import { paymentRecorded } from './paymentAttempt';
import { usePaymentAttempt } from './usePaymentAttempt';
import { useOriginalRead } from './regularReads';
import { useRead } from '../../shared/useRead';
import {
  SettlementPageFrame,
  useSettlementCommand,
  useSettlementLocation,
  type Operator,
} from './SettlementForm';
const bank = '/api/v1/payment/results/{resultId}',
  journal = '/api/v1/cost/results/{resultId}';
const bankState: Record<string, string> = {
  PREPARED: '原请求已登记',
  ACCEPTED: '银行已受理',
  UNKNOWN: '结果未知',
  PARTIAL: '部分到账',
  CREDITED: '已全部到账',
  REVIEW: '渠道已撤回，待核对',
};
const observation: Record<string, string> = {
  accepted: '银行受理',
  credit: '逐笔到账',
  unknown: '状态未知',
  query: '原号查询',
  return: '实际归还',
  reversal: '渠道撤回',
};

export function Fulfillment({ session }: { session: Operator }) {
  const { resultId, task, assignmentId, periodId, month } = useSettlementLocation(),
    path = { resultId },
    query = { assignmentId, periodId, month },
    payment = task === 'payment';
  const payments = useOriginalRead('payroll',
    payment ? JSON.stringify([path, query]) : undefined,
    () => api.GET(bank, { params: { path, query } }).then(unwrap),
  );

  const journals = useRead(
    payment ? undefined : resultId,
    () => api.GET(journal, { params: { path, query } }).then(unwrap),
    'fresh',
  );
  const cmd = useSettlementCommand(session, () => {
    payments.invalidate();
    journals.invalidate();
  }, payment ? payments : journals);
  const [draft, setDraft] = useState<{
      action: string;
      id: string;
      label: string;
      ref: string;
      amount: string;
      line: string;
      month: string;
    }>();
  const initial = useRef<typeof draft>(undefined);
  const attempt = usePaymentAttempt(session, payment ? resultId : '', query, payments, () => {
    setDraft(undefined);
    initial.current = undefined;
  });
  const busy = cmd.busy || !!attempt.busy;
  const dirty = !!draft && (draft.ref !== initial.current?.ref || draft.amount !== initial.current?.amount ||
    draft.line !== initial.current?.line || draft.month !== initial.current?.month);
  const attempts = payments.data?.records ?? [];
  const request = attempts.length === 1 && attempts[0].resultId === resultId ? attempts[0] : undefined;
  const vouchers = journals.data?.records?.filter(v => v.resultId === resultId) ?? [];
  const voucher = vouchers.length === 1 ? vouchers[0] : undefined;
  const record = payments.data;
  const wrongTarget = record && (record.resultId !== resultId || record.periodId !== periodId || record.month !== month);
  const wrongOriginal = !!(record && attempt.expected && (!request || !paymentRecorded(attempt.expected, request)));
  const ambiguous = wrongTarget || wrongOriginal || (attempts.length > 0 && !request) || vouchers.length > 1 ||
    (!!voucher && voucher.businessMonth !== month);
  const ready = !!(payments.data || journals.data) && !ambiguous;
  const denied = [payments.status, journals.status].some(status => status && [401, 403, 404].includes(status));
  useLayoutEffect(() => {
    if (!denied && !ambiguous) return;
    setDraft(undefined);
    initial.current = undefined;
  }, [denied, ambiguous]);
  const opening = useRef(false);
  useLayoutEffect(() => { opening.current = false; }, [draft]);
  const returnAction = useRef<string | undefined>(undefined);
  useLayoutEffect(() => {
    if (!ready || draft || !returnAction.current) return;
    if (document.activeElement === document.body) {
      document.getElementById('do-' + returnAction.current)?.focus();
    }
    returnAction.current = undefined;
  }, [draft, ready]);
  const returns = payments.data?.recoverable ?? [];
  const credits = request?.lines ?? [];
  const sameTarget = !payment || !draft || draft.action === 'return' ||
    (draft.action === 'prepare' ? !request : !!request && draft.id === request.id);
  const selectedLine = draft?.action === 'return'
    ? !!draft.line && returns.filter(r => r.lineId === draft.line).length === 1
    : draft?.action !== 'credit' || (!!draft.line && draft.id === request?.id &&
      credits.filter(l => l.id === draft.line).length === 1);
  const edit = (action: string, label: string) => {
    opening.current = true;
    cmd.clearFeedback();
    attempt.clearFeedback();
    initial.current = {
      action,
      id: request?.id || voucher?.id || '',
      label,
      ref: '',
      line: action === 'return' ? (returns.length === 1 ? returns[0].lineId : '')
        : action === 'credit' && credits.length === 1 ? credits[0].id : '',
      amount: '',
      month,
    };
    setDraft(initial.current);
  };
  function update(k: string, val: string) {
    setDraft((v) => v && { ...v, [k]: val });
  }
  function close() {
    returnAction.current = draft?.action;
    setDraft(undefined);
    initial.current = undefined;
  }
  function button(action: string, label: string) {
    return (
      <Button id={'do-' + action} disabled={busy} onClick={() => edit(action, label)}>
        {label}
      </Button>
    );
  }
  async function submit() {
    if (!draft || !sameTarget || !selectedLine || attempt.locked || busy) return;
    const { action, id, ref, amount, line, month: postingMonth, label } = draft;
    const bankBody: Models['BankCommand'] = {
      action,
      ...(action !== 'prepare' && id ? { requestId: id } : {}),
      ...(['credit', 'accepted', 'return'].includes(action) ? { reference: ref } : {}),
      ...(action === 'credit' ? { lineId: line, amount } : {}),
      ...(action === 'return'
        ? {
            lineId: line,
            amount,
            requestId: payments.data?.recoverable?.find((r) => r.lineId === line)?.requestId,
          }
        : {}),
    };
    if (payment && action !== 'return') {
      await attempt.run('submit', bankBody);
      return;
    }
    const costBody: Models['CostCommand'] = {
      action,
      postingMonth,
      ...(action === 'post' ? { journalId: id, reference: ref } : {}),
    };
    if (
      await cmd.run<unknown>(
        JSON.stringify(payment ? bankBody : costBody),
        (header) =>
          payment
            ? attempt.sendReturn(() =>
              api.POST(bank, { params: { path, query, header }, body: bankBody }).then(unwrap))
            : api.POST(journal, { params: { path, query, header }, body: costBody }).then(unwrap),
        '已完成' + label,
      )
    )
      close();
  }
  return (
    <SettlementPageFrame
      title={payment ? '付款与到账' : '成本与过账'}
      ready={ready || !!payments.error || !!journals.error || attempt.locked}
      feedback={attempt.locked ? { busy, notice: '', error: '' } : {
        busy, notice: ready ? attempt.notice || cmd.notice : '',
        error: denied || ambiguous ? '' : attempt.error || cmd.error,
      }}
      pending={attempt.locked}
      readError={ambiguous ? '无法定位所选工资结果的原件，请重新选择。' : payments.error || journals.error}
      dirty={dirty}
      discard={close}
    >
      {ready && !sameTarget && <Alert severity="warning">付款请求已变更，请取消本次编辑并核对原件。</Alert>}
      {attempt.unavailable && <Alert severity="warning">无法核对上次付款进度，已暂停办理。</Alert>}
      {payment && (payments.error || ambiguous) && <Button disabled={busy} onClick={payments.invalidate}>重新读取</Button>}
      {attempt.ref && (ready || !!payments.error) && <Alert severity="warning">
        {attempt.busy === 'check' ? '正在核对原付款命令。' : attempt.busy ? '正在提交付款。' :
          attempt.ref.conflict ? '原付款命令发生冲突，请保留原号，暂勿再次办理。' :
          '付款办理结果尚未确认，请保留原命令号，暂勿再次办理。'}
        {ready && !busy && <>原命令号 {attempt.ref.commandId}</>}
        <Button disabled={busy} onClick={() => attempt.run('check')}>查看保存结果</Button>
        {attempt.retry && ready && <>
          <Typography>原命令尚未查明，重送可能首次办理。</Typography>
          <Button disabled={busy} onClick={() => attempt.run('resend')}>按原号重送</Button>
        </>}
      </Alert>}
      {ready && !attempt.locked && <ObjectForm>
        <ObjectDetailSection title={month + ' 工资履行'}>
          <ObjectDetailField label="渠道">本地测试渠道</ObjectDetailField>
          <ObjectDetailField label="原工资结果">{resultId}</ObjectDetailField>
          {!draft && (
            <Stack direction="row" flexWrap="wrap" useFlexGap>
              {payment ? (
                request ? (
                  <>
                    {button('accepted', '登记银行受理')}
                    {button('unknown', '登记状态未知')}
                    {button('query', '查询原付款请求')}
                    {button('credit', '登记逐笔到账')}
                  </>
                ) : (
                  button('prepare', '建立付款请求')
                )
              ) : (
                <>
                  {button('open', '开放会计期')}
                  {button('close', '关闭会计期')}
                  {!voucher && button('prepare', '生成成本凭证')}
                  {voucher && !voucher.receipt && button('post', '登记过账回执')}
                </>
              )}
              {payment && !!payments.data?.recoverable?.length && button('return', '登记实际归还')}
            </Stack>
          )}
          {draft && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void submit();
              }}
            >
              <Typography component="h2">{draft.label}</Typography>
              {!payment && draft.action !== 'post' && (
                <ObjectTextField
                  disabled={busy}
                  required
                  type="month"
                  label="会计期间"
                  value={draft.month}
                  onChange={(e) => update('month', e.target.value)}
                />
              )}
              {['credit', 'accepted', 'post', 'return'].includes(draft.action) && (
                <ObjectTextField
                  disabled={busy}
                  autoFocus={opening.current}
                  required
                  label={draft.action === 'return' ? '收款回执号' : '渠道回执号'}
                  value={draft.ref}
                  onChange={(e) => update('ref', e.target.value)}
                />
              )}
              {(draft.action === 'credit' || draft.action === 'return') && (
                <>
                  <ObjectTextField
                    disabled={busy}
                    select
                    required
                    label="付款行"
                    value={draft.line}
                    onChange={(e) => update('line', e.target.value)}
                  >
                    {draft.action === 'return'
                      ? payments.data?.recoverable?.map((r) => (
                          <MenuItem key={r.lineId} value={r.lineId}>
                            任职 {r.assignmentId} · 付款方 {r.payerId} · 原付款行 {r.lineId} · 可追收 {yuan(r.cents)}
                          </MenuItem>
                        ))
                      : request?.lines.map((l) => (
                          <MenuItem key={l.id} value={l.id}>
                            任职 {l.assignmentId} · {yuan(l.cents)} · {l.payerName || l.payerId} · 付款行 {l.id}
                          </MenuItem>
                        ))}
                  </ObjectTextField>
                  <ObjectTextField
                    disabled={busy}
                    required
                    label={draft.action === 'return' ? '实际归还（元）' : '本次到账金额（元）'}
                    value={draft.amount}
                    onChange={(e) => update('amount', e.target.value)}
                  />
                </>
              )}
              <Button type="submit" disabled={busy || !sameTarget || !selectedLine}>
                {draft.label}
              </Button>
              <Button disabled={busy} type={payment ? 'reset' : 'button'} onClick={payment ? undefined : close}>
                取消办理
              </Button>
            </form>
          )}
        </ObjectDetailSection>
        {payment && !!payments.data?.recoverable?.length && (
          <ObjectDetailSection title="待追收">
            {payments.data.recoverable.map((r) => (
              <ObjectDetailField key={r.lineId} label="超付余额">
                {yuan(r.cents)} · 任职 {r.assignmentId} · 原付款行 {r.lineId}
              </ObjectDetailField>
            ))}
          </ObjectDetailSection>
        )}
        {payment && !!payments.data?.returns?.length && (
          <ObjectDetailSection title="实际归还">
            {payments.data.returns.map((r) => (
              <ObjectDetailField key={r.id} label="收款回执">
                {r.reference} · {yuan(r.cents)} · {recordedTime(r.recordedAt)} · 原付款行 {r.lineId}
              </ObjectDetailField>
            ))}
          </ObjectDetailSection>
        )}
        {payment && request && (
          <ObjectDetailSection title="付款原件">
            <ObjectDetailField label="原付款请求">{request.id}</ObjectDetailField>
            <ObjectDetailField label="银行状态">{bankState[request.status]}</ObjectDetailField>
            {request.lines.map((l) => (
              <ObjectDetailField key={l.id} label="逐行核销">
                {l.payerName || l.payerId} · 任职 {l.assignmentId} · 付款行 {l.id} · 应付 {yuan(l.cents)}
                {' '}· 已到账 {yuan(l.creditedCents)}
                {l.returnedCents != null && <> · 已归还 {yuan(l.returnedCents)}</>}
              </ObjectDetailField>
            ))}
            {request.history?.map((o) => {
              const line = paymentLineFor(request, o);
              return (
                <ObjectDetailField key={o.id} label={observation[o.kind] || '付款记录'}>
                  {o.reference ? '回执 ' + o.reference : '记录号 ' + o.id} · 记录于 <time dateTime={o.recordedAt}>{recordedTime(o.recordedAt)}</time>
                  {line ? (
                    <>
                      {' '}· 付款行 {line.id} · 任职 {line.assignmentId} · {line.payerName || line.payerId}
                      {o.paymentEventId && <> · 支付事件 {o.paymentEventId}</>}
                      {o.paidOn ? <> · 实际支付日 {o.paidOn}</> : o.kind === 'credit' && ' · 实际支付日待核'}
                      {o.reversalEventId && <> · 撤回事件 {o.reversalEventId}</>}
                      {o.reversedOn && <> · 撤回日 {o.reversedOn}</>}
                    </>
                  ) : (o.lineId || o.kind === 'credit' || o.reversalEventId) ? ' · 原付款行待核' : null}
                  {o.cents != null && (o.lineId || o.kind === 'credit' || o.cents !== 0) && <> · {yuan(o.cents)}</>}
                </ObjectDetailField>
              );
            })}
          </ObjectDetailSection>
        )}
        {!payment && voucher && (
          <ObjectDetailSection title="会计凭证">
            <ObjectDetailField label="凭证号">{voucher.id}</ObjectDetailField>
            <ObjectDetailField label="工资所属月">{voucher.businessMonth}</ObjectDetailField>
            <ObjectDetailField label="会计期间">{voucher.postingMonth}</ObjectDetailField>
            {voucher.entries?.map((l) => (
              <ObjectDetailField key={l.id} label={l.item}>
                {yuan(l.deltaCents)} · 任职 {l.assignmentId} · 凭证行 {l.id}
                {l.previousLine && ' · 原凭证 ' + l.previousJournal + ' · 原行 ' + l.previousLine}
              </ObjectDetailField>
            ))}
            {voucher.receipt && (
              <ObjectDetailField label="总账过账">
                {voucher.receipt} · {recordedTime(voucher.postedAt!)}
              </ObjectDetailField>
            )}
          </ObjectDetailSection>
        )}
      </ObjectForm>}
    </SettlementPageFrame>
  );
}
