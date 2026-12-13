import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Typography } from '@mui/material';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { ApiError, sessionGuard } from '@chnhcm/api-client';
import { RecordPage, UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { rememberDetailOpener, useDetailOpener, usePageTitle } from '../../shared/navigation';
import { message } from '../../shared/useRead';

export const benefitsPath = '/personnel/benefits';
export const benefitLink = (params: Record<string, string>) => benefitsPath + '?' + new URLSearchParams(params);

export function BenefitFrame({
  title,
  parent,
  actions,
  error,
  notices,
  ready,
  busy,
  children,
}: {
  title: string;
  parent?: string;
  actions?: ReactNode;
  error?: string;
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
          {error && <Alert severity="error">{error}</Alert>}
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
    <Dialog open onClose={cancel} aria-labelledby="benefit-dialog-title"
      slotProps={{
        transition: {
          onEntering: container => {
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

type Result = { id: string; revision: string };
type Send = (id: string) => Promise<Result>;

// Only retry the captured operation, target, body and request ID. A receipt
// lookup is always an independent read. Never re-submit as a different duty.
export function useBenefitCommand(
  dirty: boolean,
  discard: () => void,
  refresh: () => void,
  snapshot: unknown,
  original: (result: Result) => string,
) {
  const running = useRef(false);
  const live = useRef(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [receipt, setReceipt] = useState<{ request: string; result?: Result; read: Send }>();
  const generation = useRef(0);
  const [pending, setPending] = useState<{ id: string; send?: Send; read: Send }>();
  const exit = useDraftExit(
    dirty || busy || !!pending,
    () => false,
    () => {
      setPending(undefined);
      discard();
    },
  );
  useEffect(() => {
    live.current = true;
    // The list and the selected original can have different read rights.
    // Hide the previous result on focus, independently of the list request.
    const suspend = () => setReceipt((old) => old && { request: old.request, read: old.read });
    window.addEventListener('focus', suspend);
    window.addEventListener('pageshow', suspend);
    document.addEventListener('visibilitychange', suspend);
    return () => {
      live.current = false;
      window.removeEventListener('focus', suspend);
      window.removeEventListener('pageshow', suspend);
      document.removeEventListener('visibilitychange', suspend);
    };
  }, []);
  // A fresh snapshot invalidates an outstanding write's replay material.
  // Only the actor-scoped receipt query survives a change of rights or head.
  useEffect(() => {
    if (running.current || pending) reset();
  }, [snapshot]);
  async function execute(send: Send | undefined, read: Send, retry?: string, lookup = false) {
    const operation = lookup ? read : send;
    if (running.current || !operation) return;
    const id = retry ?? crypto.randomUUID(),
      issued = generation.current;
    const current = sessionGuard();
    running.current = true;
    setBusy(true);
    setError('');
    setReceipt(undefined);
    try {
      const result = await operation(id);
      if (!live.current || !current()) return;
      if (issued !== generation.current) {
        setPending({ id, read });
        return;
      }
      setPending(undefined);
      setReceipt({ request: id, read, result: { id: result.id, revision: result.revision } });
      discard();
      refresh();
    } catch (e) {
      if (!live.current || !current()) return;
      if (issued !== generation.current) {
        setPending({ id, read });
        return;
      }
      if (e instanceof ApiError && e.status < 500) {
        if (lookup && e.status === 404) {
          setPending({ id, send, read });
          setError(message(e));
          return;
        }
        setPending(retry ? { id, read } : undefined);
        if ([403, 404, 409].includes(e.status)) {
          discard();
          refresh();
        }
        setError(message(e));
      } else {
        setPending({ id, send, read });
        setError('办理结果尚未确认，请按原申请查回。');
      }
    } finally {
      running.current = false;
      if (live.current) setBusy(false);
    }
  }
  const clear = () => {
    setError('');
    setReceipt(undefined);
  };
  const cancel = () =>
    exit.request(() => {
      clear();
      discard();
    });
  const notices = (
    <>
      {error && <Alert severity="error">{error}</Alert>}
      {pending && (
        <Alert severity="warning">
          申请号 {pending.id}
          <Button disabled={busy} onClick={() => void execute(pending.send, pending.read, pending.id, true)}>
            查回结果
          </Button>
          {pending.send && (
            <Button disabled={busy} onClick={() => void execute(pending.send, pending.read, pending.id)}>
              原申请重试
            </Button>
          )}
          <Button disabled={busy} onClick={cancel}>
            放弃查回
          </Button>
        </Alert>
      )}
      {receipt?.result ? (
        <Alert severity="success">
          已办理，申请号 {receipt.request}，修订 {receipt.result.revision}{' '}
          <Link
            id="benefit-receipt"
            state={{ fromBenefits: true }}
            onClick={rememberDetailOpener}
            to={original(receipt.result)}
          >
            查看本次原件
          </Link>
        </Alert>
      ) : (
        receipt && (
          <Alert severity="info">
            申请号 {receipt.request}
            <Button disabled={busy} onClick={() => void execute(undefined, receipt.read, receipt.request, true)}>
              查回结果
            </Button>
          </Alert>
        )
      )}
      <UnsavedChangesDialog {...exit.dialog} pending={busy} />
    </>
  );
  function reset() {
    generation.current++;
    setError('');
    setPending((p) => p && { id: p.id, read: p.read });
  }
  return { execute, clear, cancel, notices, busy, locked: busy || !!pending, receipt, reset };
}
