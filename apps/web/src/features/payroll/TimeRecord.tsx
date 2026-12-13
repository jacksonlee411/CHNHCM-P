import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from '@mui/material';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, unwrap } from '@chnhcm/api-client';
import {
  ObjectForm,
  ObjectTextField,
  ObjectDetailField,
  ObjectDetailSection,
  recordedTime,
} from '@chnhcm/ui';
import { useTimeWithdrawal } from './useTimeWithdrawal';
import { useRead } from '../../shared/useRead';
import { rememberDetailOpener, useDetailOpener } from '../../shared/navigation';
import {
  SettlementPageFrame,
  useSettlementCommand,
  useSettlementLocation,
  type Operator,
} from './SettlementForm';

const attendance = '/api/v1/worktime/assignments/{assignmentId}/attendance';
const absence = '/api/v1/worktime/assignments/{assignmentId}/absence';

export function TimeRecord({ session }: { session: Operator }) {
  const selection = useSettlementLocation();
  const route = useLocation();
  const [anchor, setAnchor] = useState<{ entry: string; task: string; receipt?: string; recovered?: string }>();
  const owns = anchor?.entry === route.key && anchor.task === selection.task;
  // The history entry retains its opener independently of a result that
  // another tab left for recovery. Both links require fresh reads on return.
  return <TimeRecordContent
    key={route.key}
    session={session}
    selection={selection}
    receipt={owns ? anchor.receipt : undefined}
    recovered={owns ? anchor.recovered : undefined}
    setReceipt={(revision, denied) => setAnchor(previous => {
      const local = previous?.task === selection.task && previous.entry === route.key;
      if (revision) {
        if (!local || (!previous.receipt && !previous.recovered)) {
          return { entry: route.key, task: selection.task, receipt: revision };
        }
        if (previous.receipt === revision || previous.recovered === revision) return previous;
        return window.history.state?.detailOpener === 'withdrawal-recovered'
          ? { ...previous, receipt: revision }
          : { ...previous, recovered: revision };
      }
      if (previous?.task !== selection.task) return previous;
      const remove = denied ?? selection.revision;
      if (!remove) return local ? undefined : previous;
      if (previous.receipt === remove) return { ...previous, receipt: undefined };
      if (previous.recovered === remove) return { ...previous, recovered: undefined };
      return previous;
    })}
  />;
}

function TimeRecordContent({ session, selection, receipt, recovered, setReceipt }: {
  session: Operator;
  selection: ReturnType<typeof useSettlementLocation>;
  receipt?: string;
  recovered?: string;
  setReceipt: (revision?: string, denied?: string) => void;
}) {
  const { assignmentId, month, revision, task, invalidOriginal } = selection;
  const [params] = useSearchParams();
  const path = task === 'absence' ? absence : attendance,
    title = task === 'absence' ? '已确认无薪缺勤' : '出勤月结';
  const view = useRead(
    invalidOriginal ? undefined : session.subjectId + path + assignmentId + month + (revision || ''),
    () => api.GET(path, { params: { path: { assignmentId }, query: { month, revision } } }).then(unwrap),
    'fresh',
  );
  const cmd = useSettlementCommand(session, view.invalidate),
    record = view.data?.record;
  const [draft, setDraft] = useState<{ days: string; dates: string; expected: string } | null>(null),
    [dirty, setDirty] = useState(false),
    [withdrawalRevision, setWithdrawalRevision] = useState<string>();
  const superseded = !!receipt && !!record && record.revision !== receipt;
  const original = useRead(
    superseded ? JSON.stringify([session.instanceId, session.subjectId, path, assignmentId, month, receipt]) : undefined,
    () => api.GET(path, { params: { path: { assignmentId }, query: { month, revision: receipt } } }).then(unwrap),
    'fresh',
  );
  const hasRecovered = !!recovered && !!record && record.revision !== recovered;
  const other = useRead(
    hasRecovered ? JSON.stringify([session.instanceId, session.subjectId, path, assignmentId, month, recovered]) : undefined,
    () => api.GET(path, { params: { path: { assignmentId }, query: { month, revision: recovered } } }).then(unwrap),
    'fresh',
  );
  const opener = useRef<HTMLButtonElement>(null);
  const cancelWithdrawal = useRef<HTMLButtonElement>(null);
  const withdrawalState = useRef<HTMLParagraphElement>(null);
  const receiptLink = useRef<HTMLAnchorElement>(null);
  const focusWithdrawalState = useRef(false);
  const refocus = useRef('');
  const canConfirm = view.data?.canConfirm === true;
  const canWithdraw = view.data?.canWithdraw === true && record?.status === 'confirmed';
  const withdrawal = useTimeWithdrawal(
    { session, assignmentId, month, kind: task === 'absence' ? 'absence' : 'attendance' },
    !revision && !invalidOriginal,
    (result) => {
      focusWithdrawalState.current = !!result && !receipt && !recovered;
      if (result) setReceipt(result);
      setWithdrawalRevision(undefined);
      // Recovery can refresh the page after the opener has already
      // regained focus. Preserve that control across this second read.
      const active = document.activeElement?.id;
      if (active === 'withdrawal-receipt' || active === 'withdrawal-recovered') refocus.current = active;
      view.invalidate();
    },
  );
  const canRestore = (id: string) => !!view.error || (!!view.data && (
    id === 'withdrawal-receipt' ? !superseded || !!original.data || !!original.error :
    id === 'withdrawal-recovered' ? !hasRecovered || !!other.data || !!other.error : true
  ));
  const fallback = view.error ? 'settlement-read-error' : 'time-record-heading';
  useDetailOpener(canRestore(window.history.state?.detailOpener), fallback);
  useLayoutEffect(() => {
    const id = refocus.current;
    if (!id || !canRestore(id)) return;
    refocus.current = '';
    if (document.activeElement === document.body) {
      (document.getElementById(id) ?? document.getElementById(fallback))?.focus();
    }
  });
  const blocked = !withdrawal.ready || withdrawal.pending || withdrawal.busy;
  const withdrawalOpen = !withdrawal.pending && !revision && !draft && canWithdraw && record?.revision === withdrawalRevision;
  const activeDraft = canConfirm && !blocked ? draft : null;
  const [checkingDraft, setCheckingDraft] = useState(false);
  const draftVersion = useRef(0);
  useLayoutEffect(() => {
    // Invalidate saves waiting for a lock or storage when editing ends or changes.
    return () => { draftVersion.current++; };
  }, [activeDraft]);
  useEffect(() => {
    if (withdrawal.pending || withdrawal.error) setWithdrawalRevision(undefined);
    if ([401, 403, 404].includes(view.status ?? 0) || (view.data && !canWithdraw)) withdrawal.clearRetry();
  }, [withdrawal.pending, withdrawal.error, view.status, view.data, canWithdraw, withdrawal.retry]);
  useEffect(() => {
    if ((view.data && !view.data.canConfirm) || [401, 403, 404].includes(view.status ?? 0)) {
      setDraft(null);
      setDirty(false);
    }
  }, [view.data, view.status]);
  useEffect(() => {
    if ((view.data && (!canWithdraw || record?.revision !== withdrawalRevision)) || [401, 403, 404].includes(view.status ?? 0)) {
      setWithdrawalRevision(undefined);
    }
  }, [view.data, view.status, canWithdraw, record?.revision, withdrawalRevision]);
  useEffect(() => {
    if ([401, 403, 404].includes(view.status ?? 0)) {
      focusWithdrawalState.current = false;
      setReceipt(undefined);
      return;
    }
    if (recovered && [401, 403, 404].includes(other.status ?? 0)) setReceipt(undefined, recovered);
    if (receipt && [401, 403, 404].includes(original.status ?? 0)) {
      focusWithdrawalState.current = false;
      setReceipt(undefined, receipt);
      return;
    }
    if (!focusWithdrawalState.current || !record || !receipt) return;
    const target = superseded ? receiptLink.current : withdrawalState.current;
    if (target) {
      focusWithdrawalState.current = false;
      target.focus();
    }
  }, [receipt, recovered, record, superseded, original.data, original.status, other.status, view.status]);
  function cancel() {
    setDraft(null);
    setDirty(false);
    requestAnimationFrame(() => opener.current?.focus());
  }
  function update(field: 'days' | 'dates', value: string) {
    if (draft) {
      setDraft({ ...draft, [field]: value });
      setDirty(true);
    }
  }
  const setOriginal = (rev: string, kind: string) => {
    const next = new URLSearchParams(params);
    next.set('revision', rev);
    next.set('task', kind);
    return '?' + next;
  };
  return (
    <SettlementPageFrame
      title={title + (revision ? '原件' : '')}
      ready={!!view.data}
      readError={invalidOriginal ? '无法定位所选原件，请核对修订' : view.error}
      feedback={{ ...cmd, busy: cmd.busy || withdrawal.busy,
        error: withdrawal.error || cmd.error, notice: withdrawal.notice || cmd.notice }}
      pending={withdrawal.pending}
      dirty={dirty}
      discard={() => {
        setDraft(null);
        setDirty(false);
      }}
      actions={
        !revision && !blocked && !draft && (
          <>
            {canConfirm && (
              <Button
                ref={opener}
                variant="contained"
                disabled={cmd.busy}
                onClick={() => {
                  setReceipt(undefined);
                  withdrawal.clear();
                  cmd.clearFeedback();
                  setDraft({
                    days: record?.days === undefined ? '' : String(record.days),
                    dates: (record?.dates || []).join('\n'),
                    expected: record?.revision || '',
                  });
                }}
              >
                {record?.status === 'withdrawn' ? '重新确认' : record ? '更正确认' : '登记并确认'}
              </Button>
            )}
            {canWithdraw && (
              <Button
                color="error"
                disabled={cmd.busy}
                onClick={() => {
                  setReceipt(undefined);
                  withdrawal.clear();
                  cmd.clearFeedback();
                  setWithdrawalRevision(record?.revision);
                }}
              >
                撤回确认
              </Button>
            )}
          </>
        )
      }
    >
      <ObjectForm>
        {withdrawal.pending && (
          <Alert severity="warning" action={
            <Stack direction="row">
              <Button disabled={withdrawal.busy} onClick={withdrawal.check}>查看保存结果</Button>
              {canWithdraw && withdrawal.retry && withdrawal.retry === record?.revision && (
                <Button disabled={withdrawal.busy} onClick={() => withdrawal.submit(withdrawal.retry!)}>重试保存</Button>
              )}
            </Stack>
          }>
            {withdrawal.busy ? '正在确认撤回结果…' : '暂时无法确认保存结果。'}
          </Alert>
        )}
        {((receipt && (view.error || original.error)) || (recovered && (view.error || other.error))) && (
          <Alert severity="warning" action={
            <Button onClick={() => (view.error ? view : original.error ? original : other).invalidate()}>重读撤回结果</Button>
          }>
            撤回已办妥，暂时无法读取结果。
          </Alert>
        )}
        <ObjectDetailSection headingId="time-record-heading" title={revision ? '确认原件' : '本期确认'}>
          <ObjectDetailField label="任职原号">{assignmentId}</ObjectDetailField>
          <ObjectDetailField label="所属月">{month}</ObjectDetailField>
          {activeDraft ? (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                if (checkingDraft || cmd.busy) return;
                const version = draftVersion.current;
                const body = {
                  days: Number(activeDraft.days),
                  dates: activeDraft.dates.trim() ? activeDraft.dates.trim().split(/[\s,，]+/) : [],
                  expectedRevision: activeDraft.expected,
                };
                setCheckingDraft(true);
                try {
                  const saved = await withdrawal.confirm(async () => {
                    if (version !== draftVersion.current) return false;
                    return cmd.run(
                      JSON.stringify([path, assignmentId, month, body]),
                      (header) =>
                        api
                          .POST(path, { params: { path: { assignmentId }, query: { month }, header }, body })
                          .then(unwrap),
                      '已保存确认修订',
                    );
                  });
                  if (saved) cancel();
                } finally {
                  setCheckingDraft(false);
                }
              }}
            >
              <ObjectTextField
                autoFocus
                type="number"
                label={task === 'absence' ? '无薪缺勤天数' : '实际出勤天数'}
                required
                value={activeDraft.days}
                onChange={(e) => update('days', e.target.value)}
                slotProps={{ input: { readOnly: cmd.busy }, htmlInput: { min: 0, max: 31, step: 1 } }}
              />
              <ObjectTextField
                label="实际日期"
                multiline
                slotProps={{ input: { readOnly: cmd.busy } }}
                value={activeDraft.dates}
                helperText={
                  task === 'absence'
                    ? '逐日填写 YYYY-MM-DD。'
                    : '月中变价或计薪归属发生变化时逐日填写 YYYY-MM-DD。'
                }
                onChange={(e) => update('dates', e.target.value)}
              />
              <Stack direction="row">
                <Button type="submit" disabled={cmd.busy || checkingDraft}>
                  确认保存
                </Button>
                <Button disabled={cmd.busy} onClick={cancel}>
                  取消编辑
                </Button>
              </Stack>
            </form>
          ) : record ? (
            <>
              {superseded && original.data?.record?.revision === receipt && receipt && (
                <Typography>
                  本次撤回后已有新修订，以下为当前记录。{' '}
                  <Link
                    ref={receiptLink}
                    id="withdrawal-receipt"
                    onClick={rememberDetailOpener}
                    to={setOriginal(receipt, task)}
                    state={{ fromPayroll: true, returnLabel: '返回本次确认' }}
                  >
                    查看本次撤回原件
                  </Link>
                </Typography>
              )}
              {hasRecovered && recovered && other.data?.record?.revision === recovered && (
                <Typography>
                  <Link id="withdrawal-recovered" onClick={rememberDetailOpener} to={setOriginal(recovered, task)}
                    state={{ fromPayroll: true, returnLabel: '返回本次确认' }}>
                    查看另一次撤回原件
                  </Link>
                </Typography>
              )}
              {record.status === 'withdrawn' && (
                <Typography ref={withdrawalState} tabIndex={-1}>{revision ? '此修订为撤回记录。' : '本期确认已撤回。'}</Typography>
              )}
              {record.days !== undefined && (
                <ObjectDetailField label={task === 'absence' ? '无薪缺勤天数' : '实际出勤天数'}>
                  {record.days} 天
                </ObjectDetailField>
              )}
              {!!record.dates?.length && (
                <ObjectDetailField label="实际日期">{record.dates.join('、')}</ObjectDetailField>
              )}
              {record.operator && <ObjectDetailField label="办理人">{record.operator}</ObjectDetailField>}
              {record.recordedAt && <ObjectDetailField label="办理时间">{recordedTime(record.recordedAt)}</ObjectDetailField>}
              <ObjectDetailField label="修订号">{record.revision}</ObjectDetailField>
              {record.previous && (
                <Link
                  id="prior-time"
                  onClick={rememberDetailOpener}
                  to={setOriginal(record.previous, task)}
                  state={{ fromPayroll: true, returnLabel: '返回本次确认' }}
                >
                  查看前一修订
                </Link>
              )}
              {record.absenceCoverage && (
                <Link
                  id="absence-cover"
                  onClick={rememberDetailOpener}
                  to={setOriginal(record.absenceCoverage, 'absence')}
                  state={{ fromPayroll: true, returnLabel: '返回出勤月结' }}
                >
                  查看覆盖的缺勤原件
                </Link>
              )}
            </>
          ) : (
            view.data && <Typography>本期尚无确认记录。</Typography>
          )}
        </ObjectDetailSection>
      </ObjectForm>
      <Dialog
        open={withdrawalOpen}
        onClose={() => {
          if (!withdrawal.busy) setWithdrawalRevision(undefined);
        }}
        aria-labelledby="withdraw-time-title"
        slotProps={{
          transition: {
            // StrictMode can replay the focus trap after autoFocus. Keep any choice made inside.
            onEntering: container => {
              if (container.ownerDocument.activeElement === container) cancelWithdrawal.current?.focus();
            },
          },
        }}
      >
        <DialogTitle id="withdraw-time-title">撤回 {month} {task === 'absence' ? '无薪缺勤' : '出勤月结'}确认</DialogTitle>
        <DialogContent>
          <Typography>本期将显示已撤回，后续计薪按当前来源重新核对。</Typography>

        </DialogContent>
        <DialogActions>
          <Button ref={cancelWithdrawal} autoFocus disabled={withdrawal.busy} onClick={() => setWithdrawalRevision(undefined)}>取消</Button>
          <Button color="error" disabled={withdrawal.busy} onClick={() => withdrawalRevision && withdrawal.submit(withdrawalRevision)}>确认撤回</Button>
        </DialogActions>
      </Dialog>
    </SettlementPageFrame>
  );
}
