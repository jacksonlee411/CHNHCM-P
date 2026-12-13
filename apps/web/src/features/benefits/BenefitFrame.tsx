import {
  changePending,
  checked,
  lookup,
  original,
  pendingFor,
  slot,
  type Action,
  type Reference,
  type Result,
  type Scope,
  type Send,
} from './benefitReceipts';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Typography } from '@mui/material';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { ApiError, sessionGuard } from '@chnhcm/api-client';
import { RecordPage, UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useDetailOpener, usePageTitle } from '../../shared/navigation';
import { message } from '../../shared/useRead';

export const benefitsPath = '/personnel/benefits';
export const benefitLink = (params: Record<string, string>) =>
  benefitsPath + '?' + new URLSearchParams(params);

export function BenefitFrame({
  title,
  parent,
  actions,
  error,
  retry,
  notices,
  ready,
  busy,
  children,
}: {
  title: string;
  parent?: string;
  actions?: ReactNode;
  error?: string;
  retry?: () => void;
  notices?: ReactNode;
  ready: boolean;
  busy?: boolean;
  children: ReactNode;
}) {
  const route = useLocation();
  const navigate = useNavigate();
  usePageTitle(title);
  useDetailOpener(ready, 'benefit-title');
  return (
    <RecordPage
      identity={
        <Typography component="h1" id="benefit-title" tabIndex={-1} className="record-control-name">
          {title}
        </Typography>
      }
      bodyLabel={title + '正文'}
      actions={actions}
      ready={ready}
      busy={busy || !ready}
      navigation={
        parent && (
          <Button onClick={() => (route.state?.fromBenefits ? navigate(-1) : navigate(parent))}>返回</Button>
        )
      }
      notices={
        <>
          {error && (
            <Alert severity="error" action={retry && <Button onClick={retry}>重试</Button>}>
              {error}
            </Alert>
          )}
          {notices}
        </>
      }
    >
      {children}
    </RecordPage>
  );
}

export function ConfirmAction({
  title,
  text,
  cancel,
  confirm,
}: {
  title: string;
  text: string;
  cancel: () => void;
  confirm: () => void;
}) {
  const cancelButton = useRef<HTMLButtonElement>(null);
  return (
    <Dialog
      open
      onClose={cancel}
      aria-labelledby="benefit-dialog-title"
      slotProps={{
        transition: {
          onEntering: (container) => {
            if (container.ownerDocument.activeElement === container) cancelButton.current?.focus();
          },
        },
      }}
    >
      <DialogTitle id="benefit-dialog-title">{title}</DialogTitle>
      <DialogContent>{text}</DialogContent>
      <DialogActions>
        <Button ref={cancelButton} autoFocus onClick={cancel}>
          取消
        </Button>
        <Button color="error" onClick={confirm}>
          确定{title}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

type Receipt = { ref: Reference; result?: Result };
type Pending = { ref: Reference; retry?: Send };

export function useBenefitCommand(
  scope: Scope,
  dirty: boolean,
  discard: () => void,
  refresh: () => void,
  snapshot: unknown,
  currentRevision: (result: Result, ref: Reference) => string | undefined,
) {
  const running = useRef(false),
    live = useRef(true),
    generation = useRef(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [field, setField] = useState('');
  const [receipt, setReceipt] = useState<Receipt>();
  const [pending, setPending] = useState<Pending>();
  const [ready, setReady] = useState(false);
  // A different tab can be waiting for a receipt in the same storage slot.
  // Only our own submission may consume this page's draft.
  const submitted = useRef('');
  const feedback = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (busy || !feedback.current) return;
    const invalid =
      field &&
      feedback.current
        .closest('.object-page')
        ?.querySelector<HTMLElement>('[aria-invalid="true"]:not(:disabled)');
    (invalid || feedback.current).focus();
  }, [busy, error, field, receipt?.result]);
  const exit = useDraftExit(dirty || busy || !!pending, () => false, discard);
  function restore() {
    try {
      const ref = pendingFor(scope);
      setPending(ref ? { ref } : undefined);
      setReady(true);
    } catch {
      setReady(false);
      setError('无法读取待确认申请，请检查浏览器存储后刷新。');
    }
  }
  useEffect(() => {
    live.current = true;
    restore();
    const suspend = () => {
      generation.current++;
      setReceipt((old) => old && { ref: old.ref });
      restore();
    };
    const storage = (e: StorageEvent) => {
      if (e.key === slot(scope) || e.key === null) {
        suspend();
        refresh();
      }
    };
    window.addEventListener('focus', suspend);
    window.addEventListener('pageshow', suspend);
    window.addEventListener('storage', storage);
    document.addEventListener('visibilitychange', suspend);
    return () => {
      live.current = false;
      window.removeEventListener('focus', suspend);
      window.removeEventListener('pageshow', suspend);
      window.removeEventListener('storage', storage);
      document.removeEventListener('visibilitychange', suspend);
    };
  }, []);
  function reset() {
    generation.current++;
    setField('');
    setPending((p) => p && { ref: p.ref });
  }
  useEffect(() => {
    if (running.current || pending) reset();
  }, [snapshot]);

  function clear() {
    setError('');
    setField('');
    setReceipt(undefined);
  }
  function denied(e: unknown) {
    return e instanceof ApiError && [401, 403, 404].includes(e.status);
  }
  async function run(ref: Reference, mode: 'new' | 'retry' | 'resolve' | 'read', send?: Send) {
    if (!ready || running.current) return;
    const session = sessionGuard(),
      issued = generation.current;
    const current = () => live.current && session();
    const fresh = () => current() && generation.current === issued;
    // A different tab may already have resolved this request, even before
    // its storage event arrives here. A late failure must never revive it.
    const stillPending = () => {
      const active = pendingFor(scope);
      return active?.requestId === ref.requestId && active.operation === ref.operation;
    };
    running.current = true;
    setBusy(true);
    clear();
    try {
      if (mode === 'new') {
        if (!(await changePending(scope, ref, true, fresh))) {
          if (current()) restore();
          return;
        }
        submitted.current = ref.requestId;
      }
      if (!fresh()) {
        if (current()) restore();
        return;
      }
      if (mode !== 'read' && !stillPending()) {
        restore();
        return;
      }
      let result: Result | { notApplied: true };
      try {
        result = checked(
          scope,
          ref,
          send ? await send(ref.requestId) : await lookup(scope, ref, mode === 'resolve'),
          mode === 'resolve',
        );
      } catch (e) {
        if (!current()) return;
        if (mode === 'read') {
          setReceipt({ ref });
          // A receipt may belong to a different assignment. Recheck this
          // editor's own rights before deciding which input must be cleared.
          if (denied(e)) refresh();
          setError(message(e));
          return;
        }
        if (!stillPending()) {
          restore();
          return;
        }
        if (send && e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408) {
          // Rejection of a retry cannot decide the original in-flight attempt.
          if (mode === 'retry' && e.code !== 'BENEFIT_REQUEST_CLOSED') {
            setPending({ ref });
            if (denied(e)) refresh();
            setError('重试未获受理，请先查回原申请。');
            return;
          }
          if (!(await changePending(scope, ref, false, current)) || !current()) {
            if (current()) restore();
            return;
          }
          setPending(undefined);
          // Re-read under current rights before showing the remaining input.
          // Read denial clears it in the owner. A write denial alone need not.
          if (denied(e) || e.status === 409) refresh();
          if (fresh()) {
            setField(e.field ?? '');
            setError(
              e.status === 409 && e.code === 'BENEFIT_CHANGE' ? '资料已变化，请重新核对。' : message(e),
            );
          }
          return;
        }
        // Only one automatic read, strictly after the original transport
        // finished. Re-entry, focus and storage events never submit or resolve.
        try {
          if (mode !== 'new' || !current()) throw e;
          result = checked(scope, ref, await lookup(scope, ref, false));
        } catch (check) {
          if (!current()) return;
          if (!stillPending()) {
            restore();
            return;
          }
          const restricted =
            denied(check) &&
            !(send && check instanceof ApiError && check.status === 404 && check.code === 'BENEFIT_ORIGINAL');
          if (restricted) {
            if (submitted.current === ref.requestId) discard();
            refresh();
          }
          setPending({ ref, retry: !restricted && fresh() ? send : undefined });
          setError(restricted ? '当前无法读取申请结果，请在恢复权限后查回。' : '暂时无法确认保存结果。');
          return;
        }
      }
      if (!fresh()) {
        if (current()) {
          if (mode === 'read') setReceipt({ ref });
          else restore();
        }
        return;
      }
      if (mode !== 'read' && !(await changePending(scope, ref, false, fresh))) {
        if (current()) restore();
        return;
      }
      if (!current()) return;
      setPending(undefined);
      if ('notApplied' in result) {
        setError('原申请未提交，已停止受理该申请号。请重新核对后办理。');
      } else {
        setReceipt({ ref, result: fresh() ? { id: result.id, revision: result.revision } : undefined });
        if (submitted.current === ref.requestId) discard();
      }
      if (submitted.current === ref.requestId) submitted.current = '';
      refresh();
    } catch {
      if (current()) {
        restore();
        setError('无法更新待确认申请，已暂停办理。请检查浏览器存储。');
      }
    } finally {
      running.current = false;
      if (live.current) setBusy(false);
    }
  }
  const execute = (action: Action, send: Send) =>
    run({ ...action, requestId: crypto.randomUUID() }, 'new', send);
  const cancel = () =>
    exit.request(() => {
      clear();
      discard();
    });
  const latest = receipt?.result && currentRevision(receipt.result, receipt.ref);
  const notices = (
    <>
      {error && (
        <Alert ref={feedback} tabIndex={-1} severity="error">
          {error}
        </Alert>
      )}
      {pending && (
        <Alert severity="warning">
          申请号 {pending.ref.requestId} 待确认。查回时如未提交，将停止受理原申请号。
          <Button disabled={busy} onClick={() => void run(pending.ref, 'resolve')}>
            查回结果
          </Button>
          {pending.retry && (
            <Button disabled={busy} onClick={() => void run(pending.ref, 'retry', pending.retry)}>
              原申请重试
            </Button>
          )}
        </Alert>
      )}
      {receipt?.result ? (
        <Alert ref={feedback} tabIndex={-1} severity="success">
          已办理，申请号 {receipt.ref.requestId}，修订 {receipt.result.revision}{' '}
          {latest && latest !== receipt.result.revision && '当前记录已变化。'}
          <Link
            id="benefit-receipt"
            state={{ fromBenefits: true }}
            onClick={(event) => {
              if (event.button || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
              // The transient receipt is gone on return. Restore its record instead.
              const detailOpener =
                'assignmentId' in receipt.ref
                  ? 'benefit-cost-' + receipt.result!.id
                  : 'log-' + receipt.result!.id;
              window.history.replaceState({ ...window.history.state, detailOpener }, '');
            }}
            to={benefitLink(original(scope, receipt.ref, receipt.result))}
          >
            查看本次原件
          </Link>
        </Alert>
      ) : (
        !pending &&
        receipt && (
          <Alert severity="info">
            申请号 {receipt.ref.requestId}
            <Button disabled={busy} onClick={() => void run(receipt.ref, 'read')}>
              查回结果
            </Button>
          </Alert>
        )
      )}
      <UnsavedChangesDialog {...exit.dialog} pending={busy || !!pending} />
    </>
  );
  return {
    execute,
    clear,
    cancel,
    notices,
    busy,
    locked: !ready || busy || !!pending,
    reset,
    issue: (name: string) => (field === name ? error : undefined),
  };
}
