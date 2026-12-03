import { useLayoutEffect, useRef, useState } from 'react';
import { Button, MenuItem, Stack, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailSection,
  ObjectDetailField,
  ObjectTextField,
  ObjectForm,
  recordedTime,
} from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import {
  cents,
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
};
const observation: Record<string, string> = {
  accepted: '银行受理',
  credit: '逐笔到账',
  unknown: '状态未知',
  query: '原号查询',
};

export function Fulfillment({ session }: { session: Operator }) {
  const { resultId, task, month } = useSettlementLocation(),
    path = { resultId },
    payment = task === 'payment';
  const payments = useRead(
    payment ? resultId : undefined,
    () => api.GET(bank, { params: { path } }).then(unwrap),
    'fresh',
  );
  const journals = useRead(
    payment ? undefined : resultId,
    () => api.GET(journal, { params: { path } }).then(unwrap),
    'fresh',
  );
  const cmd = useSettlementCommand(session, () => {
    payments.invalidate();
    journals.invalidate();
  });
  const [draft, setDraft] = useState<{
      action: string;
      id: string;
      label: string;
      ref: string;
      amount: string;
      line: string;
      month: string;
    }>(),
    [dirty, setDirty] = useState(false);
  const returnAction = useRef<string | undefined>(undefined);
  useLayoutEffect(() => {
    if (draft || !returnAction.current) return;
    if (document.activeElement === document.body) {
      document.getElementById('do-' + returnAction.current)?.focus();
    }
    returnAction.current = undefined;
  }, [draft]);
  const request = payments.data?.records?.find((v) => v.resultId === resultId),
    voucher = journals.data?.records?.find((v) => v.resultId === resultId);
  const edit = (action: string, label: string) => {
    setDirty(false);
    setDraft({
      action,
      id: request?.id || voucher?.id || '',
      label,
      ref: '',
      line: request?.lines[0]?.id || '',
      amount: '',
      month,
    });
  };
  function update(k: string, val: string) {
    setDraft((v) => v && { ...v, [k]: val });
    setDirty(true);
  }
  function close() {
    returnAction.current = draft?.action;
    setDraft(undefined);
    setDirty(false);
  }
  function button(action: string, label: string) {
    return (
      <Button id={'do-' + action} disabled={cmd.busy} onClick={() => edit(action, label)}>
        {label}
      </Button>
    );
  }
  async function submit() {
    if (!draft) return;
    const { action, id, ref, amount, line, month: postingMonth, label } = draft;
    const bankBody: Models['BankCommand'] = {
      action,
      ...(id ? { requestId: id } : {}),
      ...(ref ? { reference: ref } : {}),
      ...(action === 'credit' ? { lineId: line, amount } : {}),
    };
    const costBody: Models['CostCommand'] = {
      action,
      postingMonth,
      ...(action === 'post' ? { journalId: id, reference: ref } : {}),
    };
    if (
      await cmd.run(
        JSON.stringify(payment ? bankBody : costBody),
        (header) =>
          payment
            ? api.POST(bank, { params: { path, header }, body: bankBody }).then(unwrap)
            : api.POST(journal, { params: { path, header }, body: costBody }).then(unwrap),
        '已完成'+label,
      )
    )
      close();
  }
  return (
    <SettlementPageFrame
      title={payment ? '付款与到账' : '成本与过账'}
      ready={!!(payments.data || journals.data)}
      feedback={cmd}
      readError={payments.error || journals.error}
      dirty={dirty}
      discard={close}
    >
      <ObjectForm>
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
                  required
                  type="month"
                  label="会计期间"
                  value={draft.month}
                  onChange={(e) => update('month', e.target.value)}
                />
              )}
              {['credit', 'accepted', 'post'].includes(draft.action) && (
                <ObjectTextField
                  autoFocus
                  required
                  label="渠道回执号"
                  value={draft.ref}
                  onChange={(e) => update('ref', e.target.value)}
                />
              )}
              {draft.action === 'credit' && (
                <>
                  <ObjectTextField
                    select
                    required
                    label="付款行"
                    value={draft.line}
                    onChange={(e) => update('line', e.target.value)}
                  >
                    {request?.lines.map((l) => (
                      <MenuItem key={l.id} value={l.id}>
                        {cents(l.cents)} 元 · {l.payerName || l.payerId} · {l.id}
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                  <ObjectTextField
                    required
                    label="本次到账金额（元）"
                    value={draft.amount}
                    onChange={(e) => update('amount', e.target.value)}
                  />
                </>
              )}
              <Button type="submit" disabled={cmd.busy}>
                {draft.label}
              </Button>
              <Button onClick={close}>取消办理</Button>
            </form>
          )}
        </ObjectDetailSection>
        {payment && request && (
          <ObjectDetailSection title="付款原件">
            <ObjectDetailField label="原付款请求">{request.id}</ObjectDetailField>
            <ObjectDetailField label="银行状态">{bankState[request.status]}</ObjectDetailField>
            {request.lines.map((l) => (
              <ObjectDetailField key={l.id} label="逐行核销">
                {l.payerName || l.payerId} · {l.id} · 应付 {cents(l.cents)} 元 · 已到账 {cents(l.creditedCents)} 元
              </ObjectDetailField>
            ))}
            {request.history?.map((o) => (
              <ObjectDetailField key={o.id} label={observation[o.kind]}>
                {recordedTime(o.recordedAt)} · {o.reference || o.id}
                {o.cents ? ' · ' + cents(o.cents) + ' 元' : ''}
              </ObjectDetailField>
            ))}
          </ObjectDetailSection>
        )}
        {!payment && voucher && (
          <ObjectDetailSection title="会计凭证">
            <ObjectDetailField label="凭证号">{voucher.id}</ObjectDetailField>
            <ObjectDetailField label="会计期间">{voucher.postingMonth}</ObjectDetailField>
            {voucher.entries?.map((l) => (
              <ObjectDetailField key={l.id} label={l.item}>
                {cents(l.deltaCents)} 元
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
      </ObjectForm>
    </SettlementPageFrame>
  );
}
