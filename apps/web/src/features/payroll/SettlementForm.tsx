import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { RecordPage, UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';
import { message } from '../../shared/useRead';

export const settlementPath = '/payroll/settlement';
export const cents = (value: number) =>
  (value / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export type Operator = Models['Principal'];

export function useSettlementLocation() {
  const [params] = useSearchParams();
  const revisions = params.getAll('revision');
  const tasks = params.getAll('task');
  const worktime = tasks.some(task => task === 'attendance' || task === 'absence');
  const invalidWorktimeTarget = worktime && (
    tasks.length !== 1 || params.getAll('period').length > 1 ||
    ['assignment', 'month'].some(name => params.getAll(name).length !== 1 || !params.get(name))
  );
  return {
    invalidWorktimeTarget,
    invalidOriginal: revisions.length > 1 || revisions[0] === '',
    assignmentId: params.get('assignment') || '',
    periodId: params.get('period') || '',
    month: params.get('month') || '',
    revision: params.get('revision') || undefined,
    task: params.get('task') || 'results',
    resultId: params.get('result') || '',
  };
}
export function settlementLink(values: Record<string, string>, task: string) {
  return settlementPath + '?' + new URLSearchParams({ ...values, task });
}

// A lost response is retried with the original request number and body.
export function useSettlementCommand(session: Operator, refresh: () => void) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState('');
  const pending = useRef({ signature: '', key: '' }),
    running = useRef(false),
    alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  function clearFeedback() {
    setError('');
    setNotice('');
  }
  async function run(
    signature: string,
    submit: (header: { 'X-CSRF-Token': string; 'Idempotency-Key': string }) => Promise<unknown>,
    success: string,
  ) {
    if (running.current) return false;
    running.current = true;
    setBusy(true);
    clearFeedback();
    if (pending.current.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
    const same = sessionGuard();
    try {
      await submit({ 'X-CSRF-Token': session.csrf, 'Idempotency-Key': pending.current.key });
      if (!same() || !alive.current) return false;
      pending.current = { signature: '', key: '' };
      refresh();
      setNotice(success);
      return true;
    } catch (e) {
      if (same() && alive.current) {
        setError(message(e));
        if (e instanceof ApiError && [401, 403, 404].includes(e.status)) refresh();
      }
      return false;
    } finally {
      // No second run can start while this one owns the gate. Invalidation
      // discards the response, but a mounted form must remain usable.
      if (alive.current) {
        running.current = false;
        setBusy(false);
      }
    }
  }
  return { busy, error, notice, run, clearFeedback };
}

export function SettlementPageFrame({
  title,
  children,
  feedback,
  readError,
  ready,
  dirty = false,
  pending = false,
  discard,
  actions,
}: {
  title: string;
  children: ReactNode;
  feedback: ReturnType<typeof useSettlementCommand>;
  readError?: string;
  ready: boolean;
  dirty?: boolean;
  pending?: boolean;
  discard?: () => void;
  actions?: ReactNode;
}) {
  const route = useLocation(),
    navigate = useNavigate(),
    { assignmentId, periodId } = useSettlementLocation(),
    [params, setParams] = useSearchParams();
  usePageTitle(title);
  const exit = useDraftExit(
    dirty || pending,
    () => false,
    () => discard?.(),
  );
  const errorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (feedback.error) errorRef.current?.focus();
  }, [feedback.error]);
  return (
    <RecordPage
      identity={
        <Typography component="h1" className="record-control-name">
          {title}
        </Typography>
      }
      bodyLabel={title + '正文'}
      ready={ready}
      busy={feedback.busy}
      actions={actions}
      navigation={
        <Button
          onClick={() => {
            if (route.state?.fromPayroll) {
              navigate(-1);
              return;
            }
            navigate(
              '/payroll/workbench?' + new URLSearchParams({ period: periodId, assignment: assignmentId }),
            );
          }}
        >
          {route.state?.returnLabel || '返回工资工作台'}
        </Button>
      }
      notices={
        <>
          {(readError || feedback.error) && (
            <Alert id="settlement-read-error" severity="error" ref={errorRef} tabIndex={-1}>
              {feedback.error || readError}
              {readError && params.has('revision') && (
                <Button onClick={() => {
                  const current = new URLSearchParams(params);
                  current.delete('revision');
                  setParams(current);
                }}>返回当前办理</Button>
              )}
            </Alert>
          )}
          {feedback.notice && <Alert severity="success">{feedback.notice}</Alert>}
        </>
      }
    >
      <Stack spacing={2} sx={{ p: 2, mx: 'auto', maxWidth: 1260, overflowWrap: 'anywhere' }}>{children}</Stack>
      <UnsavedChangesDialog {...exit.dialog} pending={pending} />
    </RecordPage>
  );
}
