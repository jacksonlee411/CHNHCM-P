import {
  changePending,
  checked,
  lookup,
  matches,
  original,
  pendingFor,
  slot,
  type Action,
  type Expected,
  type Reference,
  type Result,
  type Scope,
  type Send,
} from './benefitReceipts';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Typography } from '@mui/material';
import { flushSync } from 'react-dom';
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

const stageText = {
  idle: '',
  preparing: '正在准备保存…',
  saving: '正在保存…',
  confirming: '正在确认保存结果…',
  reading: '正在查询办理结果…',
  cleaning: '正在清理本地申请引用…',
  finishing: '',
};
type Receipt = { ref: Reference; result?: Result };
type Pending = { ref: Reference; retry?: Send; warning?: string; settled?: boolean };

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
  const [stage, setStage] = useState<keyof typeof stageText>('idle');
  const busy = stage !== 'idle';
  const progress = stageText[stage];
  const channel = useRef<BroadcastChannel | null>(null);
  const reads = useRef(0);
  const [error, setError] = useState('');
  const [field, setField] = useState('');
  const [receipt, setReceipt] = useState<Receipt>();
  const [pending, setPending] = useState<Pending>();
  const [ready, setReady] = useState(false);
  // A different tab can be waiting for a receipt in the same storage slot.
  // Only our own submission may consume this page's draft.
  const submitted = useRef<{ ref: Reference; expected: Expected } | undefined>(undefined);
  const feedback = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (busy || !feedback.current) return;
    const page = feedback.current.closest('.object-page');
    // Both the receipt and the refreshed enrollment's cost link are usable
    // before local cleanup finishes. Keep the user's next keystroke there.
    if (receipt?.result) {
      const active = document.activeElement;
      if (feedback.current.contains(active)) return;
      if (active instanceof HTMLAnchorElement && active.id === 'costs-' + receipt.result.id && page?.contains(active)) {
        return;
      }
    }
    const invalid = field && page?.querySelector<HTMLElement>('[aria-invalid="true"]:not(:disabled)');
    (invalid || feedback.current).focus();
  }, [busy, error, field, receipt?.result]);
  const unknown =
    stage === 'saving' || stage === 'confirming' || (stage !== 'finishing' && !!pending && !pending.settled);
  const exit = useDraftExit(
    dirty || unknown,
    () => false,
    () => {
      generation.current++;
      discard();
    },
  );
  const dialog = useRef(exit.dialog);
  dialog.current = exit.dialog;
  async function restore() {
    const token = ++reads.current;
    const session = sessionGuard();
    setReady(false);
    try {
      const ref = await pendingFor(scope);
      if (!live.current || token !== reads.current || !session()) return;
      setPending((old) => {
        if (!ref) return;
        if (old && matches(old.ref, ref)) return { ref, settled: old.settled, warning: old.warning };
        return { ref };
      });
      setReady(true);
    } catch {
      if (!live.current || token !== reads.current || !session()) return;
      setError('无法读取待确认申请，请检查浏览器存储后刷新。');
    }
  }
  useEffect(() => {
    live.current = true;
    void restore();
    const suspend = () => {
      generation.current++;
      setReceipt((old) => old && { ref: old.ref });
      void restore();
    };
    if (typeof BroadcastChannel !== 'undefined') {
      channel.current = new BroadcastChannel(slot(scope));
      channel.current.onmessage = () => {
        suspend();
        refresh();
      };
    }
    window.addEventListener('focus', suspend);
    window.addEventListener('pageshow', suspend);
    document.addEventListener('visibilitychange', suspend);
    return () => {
      live.current = false;
      reads.current++;
      channel.current?.close();
      channel.current = null;
      window.removeEventListener('focus', suspend);
      window.removeEventListener('pageshow', suspend);
      document.removeEventListener('visibilitychange', suspend);
    };
  }, []);
  function reset() {
    generation.current++;
    setField('');
    setPending((p) => (p?.retry ? { ...p, retry: undefined } : p));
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
  async function cleanup(ref: Reference) {
    if (running.current || !ready) return;
    const session = sessionGuard();
    const current = () => live.current && session();
    running.current = true;
    setStage('cleaning');
    try {
      if (await changePending(scope, ref, false, current)) channel.current?.postMessage(null);
      if (current()) await restore();
    } catch {
      if (current()) setPending({ ref, settled: true });
    } finally {
      running.current = false;
      if (live.current) setStage('idle');
    }
  }
  async function run(
    ref: Reference,
    mode: 'new' | 'retry' | 'resolve' | 'read',
    send?: Send,
    target?: Expected,
  ) {
    if (!ready || running.current) return;
    const session = sessionGuard(),
      issued = generation.current;
    const current = () => live.current && session();
    const fresh = () => current() && generation.current === issued;
    // A different tab may already have resolved this request, even before
    // its storage event arrives here. A late failure must never revive it.
    const stillPending = async () => {
      const active = await pendingFor(scope);
      return current() && matches(active, ref);
    };
    const change = async (take: boolean, valid: () => boolean) => {
      const changed = await changePending(scope, ref, take, valid);
      if (changed) channel.current?.postMessage(null);
      return changed;
    };
    const release = async () => {
      try {
        await change(false, current);
        // A focus read may have seen the old ID while we waited for the
        // lock. Read after commit even on success and preserve any newer ID.
        if (current()) await restore();
      } catch {
        // A local cleanup failure cannot undo the confirmed outcome.
        if (current()) {
          reads.current++;
          setPending({ ref, settled: true });
          setReady(true);
        }
      }
    };
    running.current = true;
    reads.current++;
    setStage(send ? 'preparing' : mode === 'read' ? 'reading' : 'confirming');
    clear();
    try {
      if (mode === 'new') {
        if (!(await change(true, fresh))) {
          if (current()) await restore();
          return;
        }
        if (target) submitted.current = { ref, expected: target };
      }
      if ((mode !== 'read' && !(await stillPending())) || !fresh()) {
        if (current()) await restore();
        return;
      }
      const local = matches(submitted.current?.ref, ref) ? submitted.current : undefined;
      const ownsDraft = local && !('original' in local.expected);
      let result: Result | { notApplied: true };
      try {
        if (send) setStage('saving');
        result = checked(
          scope,
          ref,
          send ? await send(ref.requestId) : await lookup(scope, ref, mode === 'resolve'),
          mode === 'resolve',
          local?.expected,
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
        if (send && e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408) {
          // Invalidate restricted data before any local I/O can fail or block.
          // A write denial alone still permits retaining readable input.
          if (denied(e) || e.status === 409) refresh();
          // Rejection of a retry cannot decide the original in-flight attempt.
          if (mode === 'retry' && e.code !== 'BENEFIT_REQUEST_CLOSED') {
            if (await stillPending()) setPending({ ref, warning: '重试未获受理，请先查回原申请。' });
            else if (current()) await restore();
            return;
          }
          setStage('finishing');
          setPending(undefined);
          if (local) submitted.current = undefined;
          if (dialog.current.open) dialog.current.onContinue();
          if (fresh()) {
            setField(e.field ?? '');
            setError(
              e.status === 409 && e.code === 'BENEFIT_CHANGE' ? '资料已变化，请重新核对。' : message(e),
            );
          }
          await release();
          return;
        }
        // Only one automatic read, strictly after the original transport
        // finished. Re-entry, focus and storage events never submit or resolve.
        try {
          if (mode !== 'new' || !(await stillPending())) throw e;
          setStage('confirming');
          result = checked(scope, ref, await lookup(scope, ref, false), false, local?.expected);
        } catch (check) {
          if (!current()) return;
          const restricted =
            denied(check) &&
            !(send && check instanceof ApiError && check.status === 404 && check.code === 'BENEFIT_ORIGINAL');
          if (restricted) refresh();
          if (!(await stillPending())) {
            if (current()) await restore();
            return;
          }
          if (restricted && ownsDraft) discard();
          setPending({
            ref,
            retry: !restricted && fresh() ? send : undefined,
            warning: restricted ? '当前无法读取申请结果，请在恢复权限后查回。' : '暂时无法确认保存结果。',
          });
          return;
        }
      }
      if (!fresh()) {
        if (current()) {
          if (mode === 'read') setReceipt({ ref });
          else await restore();
        }
        return;
      }
      // The original must be available on screen before retiring the only
      // durable way to look it up. A pending exit prompt is now out of date.
      flushSync(() => {
        if (mode !== 'read' && dialog.current.open) dialog.current.onContinue();
        setStage('finishing');
        if (mode !== 'read') setPending(undefined);
        if ('notApplied' in result) {
          if (local) submitted.current = undefined;
          setError('原申请未提交，已停止受理该申请号。请重新核对后办理。');
        } else {
          setReceipt({ ref, result: { id: result.id, revision: result.revision } });
          if (ownsDraft && mode !== 'read') discard();
          submitted.current = { ref, expected: { original: result } };
        }
      });
      if (!current()) return;
      refresh();
      if (mode !== 'read') await release();
    } catch {
      if (current()) {
        await restore();
        if (current()) setError('无法更新待确认申请，请检查浏览器存储后重试。');
      }
    } finally {
      running.current = false;
      if (live.current) setStage('idle');
    }
  }
  const execute = (action: Action, expected: Expected, send: Send) =>
    run({ ...action, requestId: crypto.randomUUID() }, 'new', send, expected);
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
      {progress && (
        <Alert severity="info" role="status">
          {progress}
        </Alert>
      )}
      {!busy && pending?.settled && (
        <Alert severity="warning">
          本地引用清理失败。
          <Button disabled={!ready} onClick={() => void cleanup(pending.ref)}>
            重试清理
          </Button>
        </Alert>
      )}
      {!busy && pending && !pending.settled && (
        <Alert severity="warning">
          {pending.warning} 申请号 {pending.ref.requestId} 待确认。查回时如未提交，将停止受理原申请号。
          <Button disabled={!ready} onClick={() => void run(pending.ref, 'resolve')}>
            查回结果
          </Button>
          {pending.retry && (
            <Button disabled={!ready} onClick={() => void run(pending.ref, 'retry', pending.retry)}>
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
      <UnsavedChangesDialog {...exit.dialog} pending={unknown} />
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
