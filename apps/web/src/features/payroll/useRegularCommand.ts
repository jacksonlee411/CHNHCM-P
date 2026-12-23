import { useContext, useLayoutEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { type Pending, ownedReference } from '../../shared/dated/submission';
import { useSessionRecovery } from '../../shared/sessionRecovery';
import { message } from '../../shared/useRead';
import { readRegularReceipt, RegularWorkspaces, rememberReceiptVisit } from './regularReads';
import { type PayDomain, type ReceiptTarget } from './regularReceipt';
import { regularSubmission } from './regularSubmission';

type Receipt = Models['CommandReceipt'];
type CommandProps<C> = {
  session: Models['Principal'];
  domain: PayDomain;
  target: ReceiptTarget;
  // A fixed operation whose complete wire parameters are bound to its
  // storage scope can be reselected after an unsuccessful receipt lookup.
  retryMissing?: (error: unknown) => C | undefined;
  lookupReceipt?: (id: string, current: () => boolean) => Promise<Receipt>;
  readDenied?: boolean;
  matchesAttempt?: (receipt: Receipt) => boolean;
  inspect?: (id: string) => { current: () => boolean; done: () => void };
  inspectOther?: CommandProps<C>['inspect'];
  restored?: (receipt: Receipt) => void;
  completedRequest?: string;
  permitted: boolean | undefined;
  send: (body: C, id: string) => Promise<Receipt>;
  saved: (receipt: Receipt) => void;
  invalidate: () => void;
  rejected?: () => void;
};

const pendingText = '保存结果尚未确认，请按原请求查看。';
const storageError = '暂时无法保留原请求，请检查浏览器存储后重试。';
const definitive = (e: unknown) => e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status);
const denied = (e: unknown) => e instanceof ApiError && [401, 403, 404].includes(e.status);

// Mount within one editor, with its original's identity and version in target.
// A fresh visit must not reconstruct editable input from a saved reference.
export function useRegularCommand<C>(props: CommandProps<C>) {
  const { session, domain, target, permitted } = props;
  const blocked = useSessionRecovery();
  const route = useLocation();
  const workspace = useContext(RegularWorkspaces)?.[domain].stamp;
  const parent = useRef(workspace);
  useLayoutEffect(() => { parent.current = workspace; }, [workspace]);
  const generation = useRef(0);
  const payroll = domain === 'payroll' && ['candidate', 'result', 'proposal'].includes(target.kind);
  const [epoch, restart] = useState(0);
  const scope = JSON.stringify([epoch, session.instanceId, session.subjectId, domain, target, route.key, props.completedRequest, props.readDenied]);
  const active = useRef<ReturnType<typeof regularSubmission<C>> | undefined>(undefined);
  const latest = useRef(props);
  const [error, setError] = useState('');
  const [pending, setPending] = useState<Pending[]>([]);
  const [busy, setBusy] = useState(false);
  const [retry, setRetry] = useState(false);
  const [recovered, setRecovered] = useState<Receipt>();
  const running = useRef(false);
  const needsLookup = useRef<string | undefined>(undefined);

  useLayoutEffect(() => { latest.current = props; });

  // An outstanding response belongs only to the visit which requested
  // it. Keep its request number, never publish an obsolete result.
  // Other editors pause their draft (false to undefined) while an
  // unrelated request is inspected. That is the same authorized visit.
  useLayoutEffect(() => {
    const invalidate = () => {
      generation.current++;
      const flow = active.current?.flow;
      if (flow?.busy) {
        if (payroll) flow.clearPayload();
        else {
          needsLookup.current = flow.submittedId;
          flow.interrupt();
        }
      }
      if (payroll) setRecovered(undefined);
    };
    const hide = () => { if (document.visibilityState !== 'visible') invalidate(); };
    window.addEventListener('blur', invalidate);
    window.addEventListener('pagehide', invalidate);
    document.addEventListener('visibilitychange', hide);
    return () => {
      invalidate();
      window.removeEventListener('blur', invalidate);
      window.removeEventListener('pagehide', invalidate);
      document.removeEventListener('visibilitychange', hide);
    };
  }, [payroll, workspace, blocked, payroll && permitted === false]);
  useLayoutEffect(() => {
    let alive = true;
    // Separately issued bonuses allow a retry only after this request's
    // own receipt was absent. An inconclusive read never permits a POST.
    let absent: string | undefined;
    const current = () => {
      const same = sessionGuard();
      const visit = generation.current;
      return () => alive && same() && visit === generation.current;
    };
    const issued = async (operation: () => Promise<Receipt>) => {
      const same = sessionGuard();
      const visit = generation.current;
      const stamp = parent.current;
      const receipt = await operation();
      if (stamp && visit === generation.current && document.hasFocus() && document.visibilityState === 'visible')
        rememberReceiptVisit(receipt, stamp, same);
      return receipt;
    };
    function changed() {
      if (!alive) return;
      const { channel, flow } = request;
      try {
        const refs = channel.read().filter(ref => ownedReference(ref, session));
        setPending(refs);
        setRetry(!!flow.attempt && flow.unknown && needsLookup.current !== flow.attempt.id && (!target.separateScope || absent === flow.attempt.id) && refs.some(ref => ref.submissionId === flow.attempt?.id));
      } catch {
        setError(storageError);
        setRetry(false);
      }
    }
    const request = regularSubmission<C>({
      domain, owner: session, target, current, changed, definitive,
      matchesAttempt: receipt => latest.current.matchesAttempt?.(receipt) !== false,
      recovered: receipt => { if (alive) latest.current.saved(receipt); },
      send: (body, id) => {
        absent = undefined;
        setRetry(false);
        return issued(() => latest.current.send(body, id));
      },
      lookup: async (id, selected) => {
        const same = current();
        absent = undefined;
        if (target.separateScope) setRetry(false);
        try {
          const lookup = latest.current.lookupReceipt;
          return await issued(() => lookup ? lookup(id, () => same() && (!selected || selected())) : readRegularReceipt(domain, id));
        } catch (e) {
          // A hidden receipt and an uncommitted request may both yield 404.
          // Revalidate the editor without assuming the write failed.
          if (same() && (!selected || selected()) && denied(e)) {
            if (target.separateScope && latest.current.retryMissing?.(e) !== undefined) absent = id;
            if (e instanceof ApiError && e.status !== 404) request.flow.clearPayload();
            else if (selected && needsLookup.current === id && request.flow.attempt?.id === id) {
              // A hidden receipt proves nothing about the write. An
              // explicitly queried, still authorized editor can retry
              // only its original number and frozen content.
              needsLookup.current = undefined;
              changed();
            }
            latest.current.invalidate();
          }
          throw e;
        }
      },
    });
    active.current = request;
    const unwatch = request.channel.watch(changed);
    function external(event: StorageEvent) {
      const { channel, flow } = request;
      if (!flow.submittedId || (event.key !== channel.key && event.key !== null)) return;
      try {
        if (channel.has(flow.reference(flow.submittedId))) return;
      } catch { setError(storageError); return; }
      flow.clearPayload();
      restart(n => n + 1);
      latest.current.invalidate();
    }
    window.addEventListener('storage', external);
    const clear = () => {
      request.flow.clearPayload();
      setRecovered(undefined);
      setError('');
    };
    window.addEventListener('chnhcm-session-invalidated', clear);
    setError(epoch ? '其他页面已更新原请求，请核对最新记录。' : '');
    setRecovered(undefined);
    setBusy(false);
    running.current = false;
    changed();
    return () => {
      alive = false;
      active.current = undefined;
      unwatch();
      window.removeEventListener('storage', external);
      request.unsubscribe();
      request.flow.clearPayload();
      window.removeEventListener('chnhcm-session-invalidated', clear);
    };
  }, [scope]);

  useLayoutEffect(() => {
    if (permitted !== false && !blocked) return;
    active.current?.flow.clearPayload();
    setError('');
    setRecovered(undefined);
  }, [permitted, blocked]);

  async function run(work: (state: NonNullable<typeof active.current>) => Promise<void>) {
    const state = active.current;
    if (!state || running.current || blocked) return;
    const requested = generation.current;
    let same: () => boolean;
    try { same = sessionGuard(); }
    catch { setError(storageError); return; }
    running.current = true;
    setBusy(true);
    setError('');
    setRecovered(undefined);
    try {
      await navigator.locks.request(state.channel.key, { ifAvailable: true }, async lock => {
        if (state !== active.current || !same() || requested !== generation.current) return;
        if (!lock) {
          setError('另一个页面正在处理此请求，请稍后查看。');
          return;
        }
        await work(state);
      });
    } catch (e) {
      if (same() && state === active.current) setError(e instanceof ApiError ? pendingText : storageError);
    } finally {
      if (state === active.current) {
        setBusy(false);
        running.current = false;
      }
    }
  }

  function resend() {
    const flow = active.current?.flow;
    if (!retry || !flow?.unknown || !flow.attempt || needsLookup.current === flow.attempt.id) return;
    return submit(flow.attempt.command, true);
  }

  function submit(body: C, retryOriginal = false) {
    return run(async state => {
      const { flow, channel } = state;
      if (!latest.current.permitted || flow.saved || retryOriginal !== !!flow.attempt) return;
      if (flow.attempt && !channel.has(flow.reference(flow.attempt.id))) {
        flow.clearPayload();
        latest.current.invalidate();
        return;
      }
      const result = await flow.submit(body);
      if (state !== active.current) return;
      if (result.kind === 'saved') latest.current.saved(result.result.receipt);
      if (result.kind === 'failed') {
        if (result.definitive || !flow.unknown) setError(message(result.error));
        else setError(pendingText);
        if (result.definitive) latest.current.rejected?.();
        if (denied(result.error) || (result.error instanceof ApiError && result.error.status === 409)) {
          flow.clearPayload();
          latest.current.invalidate();
        }
      }
    });
  }

  function check(ref: Pending) {
    const other = active.current?.flow.submittedId !== ref.submissionId;
    const inspect = other ? latest.current.inspectOther ?? latest.current.inspect : latest.current.inspect;
    const inspection = inspect?.(ref.submissionId);
    const visit = generation.current;
    const selected = () => visit === generation.current && (!inspection || inspection.current());
    return run(async state => {
      const own = state.flow.submittedId === ref.submissionId;
      try {
        if (!selected()) return;
        const result = await state.check(ref, selected);
        if (!result || state !== active.current || !selected()) return;
        if (own) latest.current.saved(result);
        else if (latest.current.restored) latest.current.restored(result);
        else setRecovered(result);
      } catch (e) {
        if (state !== active.current || !selected()) return;
        setError(pendingText);
        if (!target.separateScope || !latest.current.permitted || state.flow.attempt ||
            !state.channel.has(ref) || !ownedReference(ref, session)) return;
        const body = latest.current.retryMissing?.(e);
        if (body !== undefined) {
          state.flow.attempt = { id: ref.submissionId, command: structuredClone(body) };
          state.flow.submittedId = ref.submissionId;
          state.flow.unknown = true;
          setRetry(true);
        }
      }
    }).finally(() => inspection?.done());
  }

  return { submit: (body: C) => submit(body), resend, check, retry, busy, pending, error, recovered };
}
