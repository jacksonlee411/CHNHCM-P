import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { RecordPage, UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';
import { SettlementKeys } from './settlementKeys';
import { settlementTarget } from './settlementTarget';
import { message } from '../../shared/useRead';

export const settlementPath = '/payroll/settlement';
export { cents } from './settlementAmount';
export type Operator = Models['Principal'];

export function useSettlementLocation() {
  const [params] = useSearchParams();
  return settlementTarget(params);
}
export function settlementLink(values: Record<string, string>, task: string) {
  return settlementPath + '?' + new URLSearchParams({ ...values, task });
}

// A lost response is retried with the original request number and body.
export function useSettlementCommand(
  session: Operator,
  refresh: () => void,
  read?: { key?: string; error?: string },
) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState('');
  const route = useLocation();
  const [keys] = useState(() => new SettlementKeys());
  const running = useRef(false),
    alive = useRef(true),
    visit = useRef(0);
  useLayoutEffect(() => {
    visit.current++;
    if (read?.error) clearFeedback();
  }, [route.key, read?.key, read?.error]);
  useLayoutEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  function clearFeedback() {
    setError('');
    setNotice('');
  }
  async function run<T>(
    signature: string,
    submit: (header: { 'X-CSRF-Token': string; 'Idempotency-Key': string }) => Promise<T>,
    success: string,
    onAccepted?: (result: T) => void,
  ) {
    if (running.current) return false;
    running.current = true;
    setBusy(true);
    clearFeedback();
    const submittedVisit = visit.current;
    const current = sessionGuard();
    const same = () => current() && submittedVisit === visit.current;
    let attempt: Awaited<ReturnType<SettlementKeys['identify']>> | undefined;
    try {
      attempt = await keys.identify(signature);
      if (!same() || !alive.current) {
        if (!attempt.retry) attempt.settle();
        return false;
      }
      const result = await submit({ 'X-CSRF-Token': session.csrf, 'Idempotency-Key': attempt.key });
      if (!same() || !alive.current) return false;
      attempt.settle();
      refresh();
      setNotice(success);
      onAccepted?.(result);
      return true;
    } catch (e) {
      if (same() && alive.current) {
        setError(message(e));
        if (e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status)) {
          if (attempt && !attempt.retry) attempt.settle();
          if (![400, 422].includes(e.status)) refresh();
        }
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
  return { busy, error, notice, run, clearFeedback, setNotice };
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
  feedback: Pick<ReturnType<typeof useSettlementCommand>, 'error' | 'busy' | 'notice'>;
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
  const domainHome = route.pathname === '/tax/assessments' ? '税务评估' :
    route.pathname === '/contribution/obligations' ? '参缴义务' : undefined;
  usePageTitle(title);
  const exit = useDraftExit(
    dirty || pending,
    () => false,
    () => discard?.(),
  );
  const errorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (feedback.error && document.activeElement === document.body) errorRef.current?.focus();
  }, [feedback.error]);
  return (
    <RecordPage
      identity={
        <Typography component="h1" id="settlement-title" tabIndex={-1} className="record-control-name">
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
            if (domainHome) { navigate(route.pathname); return; }
            navigate(
              '/payroll/workbench?' + new URLSearchParams({ period: periodId, assignment: assignmentId }),
            );
          }}
        >
          {route.state?.returnLabel || (domainHome ? '返回' + domainHome : '返回工资工作台')}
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
                  setParams(current, { replace: true, state: route.state });
                }}>返回当前办理</Button>
              )}
            </Alert>
          )}
          {feedback.notice && <Alert severity="success">{feedback.notice}</Alert>}
        </>
      }
    >
      <Stack
        spacing={2}
        sx={{ p: 2, mx: 'auto', maxWidth: 1260, overflowWrap: 'anywhere' }}
        onReset={event => {
          if (!discard) return;
          event.preventDefault();
          // A confirmed exit calls discard through the shared dialog.
          if (dirty || pending) exit.request(() => {});
          else discard();
        }}
      >
        {children}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} pending={pending} />
    </RecordPage>
  );
}
