import { useEffect, useRef, useState } from 'react';
import { api, ApiError, sessionGuard, unwrap } from '@chnhcm/api-client';
import type { Operator } from './SettlementForm';
import { withdrawalSlot, type Reference } from './timeWithdrawalSlot';

const path = '/api/v1/worktime/assignments/{assignmentId}/{kind}/withdraw';
const lookup = '/api/v1/worktime/assignments/{assignmentId}/{kind}/withdrawals/{requestId}';
type Context = { session: Operator; assignmentId: string; month: string; kind: 'attendance' | 'absence' };

async function digest(parts: string[]) {
  const bytes = new TextEncoder().encode(parts.join('/'));
  const value = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
  return Array.from(value, (b) => b.toString(16).padStart(2, '0')).join('');
}

// The storage key isolates the subject and source. Neither the original
// revision nor a replayable body is persisted. Only Go can authorize a retry.
export function useTimeWithdrawal(
  { session, assignmentId, month, kind }: Context,
  enabled: boolean,
  finish: (revision?: string) => void,
) {
  const [ready, setReady] = useState(false);
  const [pending, setPending] = useState<Reference>();
  const [retry, setRetry] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const slot = useRef('');
  const channel = useRef<BroadcastChannel | null>(null);
  const changes = useRef(0);
  const attempt = useRef<{ id: string; body: { expectedRevision: string } } | undefined>(undefined);
  function clearRetry() {
    attempt.current = undefined;
    setRetry(undefined);
  }
  const running = useRef(false);
  const generation = useRef(0);
  const owner = [session.instanceId, session.subjectId];
  const source = [assignmentId, month, kind];
  const bind = (id: string, revision: string) => digest(['withdraw', ...owner, id, ...source, revision]);

  async function complete(current: () => boolean, ref: Reference, outcome: 'accepted' | 'not_applied' | 'rejected', revision?: string) {
    const key = slot.current;
    try {
      await navigator.locks.request(key, async () => {
        if (!current()) return;
        const { changed } = await withdrawalSlot(key, { action: 'release', ref, current });
        if (changed && current()) channel.current?.postMessage(null);
      });
    } catch {
      // The retained identity can be checked again on re-entry.
    }
    if (!current()) return;
    clearRetry();
    setPending(undefined);
    if (outcome === 'rejected') return;
    setNotice(outcome === 'accepted' ? '撤回办理已完成' : '原确认已有后继，本次撤回未执行。');
    finish(revision);
  }

  async function resolve(ref: Reference, current: () => boolean) {
    setRetry(undefined);
    try {
      const status = await api.GET(lookup, {
        params: {
          path: { assignmentId, kind, requestId: ref.requestId }, query: { month },
          header: { 'X-Withdrawal-Target': ref.target },
        },
      }).then(unwrap);
      if (!current() || status.submissionId !== ref.requestId) return;
      if (status.outcome === 'accepted' && status.revision) await complete(current, ref, 'accepted', status.revision);
      else if (status.outcome === 'not_applied') await complete(current, ref, 'not_applied');
      else if (status.outcome === 'pending' && status.retryRevision &&
          await bind(ref.requestId, status.retryRevision) === ref.target && current()) {
        // Only the sole original field can be recovered after a refresh.
        // In this tab retain the actual original request until the result is known.
        const prior = attempt.current;
        if (prior && (prior.id !== ref.requestId || prior.body.expectedRevision !== status.retryRevision)) return;
        attempt.current = prior ?? { id: ref.requestId, body: { expectedRevision: status.retryRevision } };
        setRetry(status.retryRevision);
      }
    } catch (e) {
      if (current() && e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        clearRetry();
        setError('当前权限不能查看本次撤回结果。');
        finish();
      }
    }
  }

  async function perform(work: (current: () => boolean) => Promise<void>) {
    if (running.current) return;
    running.current = true;
    changes.current++;
    const same = sessionGuard(), version = generation.current;
    const current = () => same() && generation.current === version;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await work(current);
    } catch {
      if (current()) setError('暂时无法保留撤回进度，请重新加载。');
    } finally {
      // Do not lose a notification that arrived during the final read.
      while (current() && slot.current) {
        const before = changes.current;
        try {
          const { prior: saved } = await withdrawalSlot(slot.current);
          if (before !== changes.current) continue;
          if (current()) {
            if (!saved || attempt.current?.id !== saved.requestId) clearRetry();
            setPending(saved);
          }
        } catch {
          if (current()) {
            clearRetry();
            setReady(false);
            setError('暂时无法读取撤回进度，请重新加载。');
          }
        }
        break;
      }
      if (generation.current === version) {
        if (!same()) clearRetry();
        running.current = false;
        setBusy(false);
      }
    }
  }

  // TimeRecord remounts for each principal, source, month or original.
  useEffect(() => {
    if (!enabled) return;
    const version = ++generation.current;
    async function restore(recheck = false) {
      const same = sessionGuard();
      let initialized = false;
      await perform(async current => {
        if (recheck) {
          const active = await api.GET('/api/v1/session').then(unwrap);
          if (!current()) return;
          if (active.instanceId !== session.instanceId || active.subjectId !== session.subjectId ||
              active.csrf !== session.csrf) {
            setError('登录状态已变化，请重新加载。');
            return;
          }
          finish(); // The initial view request may have been invalidated too.
        }
        const key = 'chnhcm:withdrawal:' + await digest([...owner, ...source]);
        if (!current()) return;
        slot.current = key;
        channel.current = new BroadcastChannel(key);
        channel.current.onmessage = refresh;
        const { prior: ref } = await withdrawalSlot(key);
        if (!current()) return;
        initialized = true;
        setPending(ref);
        setReady(true);
        if (ref) await resolve(ref, current);
      });
      // A failed logout elsewhere invalidates reads without remounting this
      // page. Restart only an interrupted initial read, never a submission.
      if (!initialized && generation.current === version && !same()) {
        channel.current?.close();
        channel.current = null;
        slot.current = '';
        void restore(true);
      }
    }
    // Wait until the current mount owns the automatic read (also in StrictMode).
    void Promise.resolve().then(() => {
      if (generation.current === version) void restore();
    });
    async function refresh() {
      const observed = ++changes.current;
      if (running.current) return;
      const same = sessionGuard();
      const valid = () => generation.current === version && observed === changes.current && same();
      try {
        const { prior } = await withdrawalSlot(slot.current);
        if (!valid()) return;
        clearRetry();
        setPending(prior);
        finish();
      } catch {
        if (!valid()) return;
        clearRetry();
        setReady(false);
        setError('暂时无法读取撤回进度，请重新加载。');
      }
    }
    return () => {
      generation.current++;
      attempt.current = undefined;
      channel.current?.close();
      channel.current = null;
    };
  }, [enabled, assignmentId, month, kind, session.instanceId, session.subjectId]);

  async function confirm(send: () => Promise<boolean>) {
    if (!ready || pending || running.current) return false;
    const key = slot.current, same = sessionGuard(), version = generation.current;
    let sent: Promise<boolean> | undefined;
    try {
      // Check the committed slot even if a form missed every notification.
      await navigator.locks.request(key, async () => {
        if (!same() || version !== generation.current || running.current) return;
        const { prior: saved } = await withdrawalSlot(key);
        if (!same() || version !== generation.current || running.current) return;
        if (saved) {
          clearRetry();
          setPending(saved);
          return;
        }
        sent = send();
      });
    } catch {
      if (same() && version === generation.current) setError('暂时无法读取撤回进度，请重新加载。');
    }
    return sent ?? false;
  }

  function submit(expectedRevision: string) {
    if (!ready || !expectedRevision) return;
    return perform(async current => {
      const key = slot.current;
      const requestId = pending?.requestId ?? crypto.randomUUID();
      const target = await bind(requestId, expectedRevision);
      if (!current()) return;
      const ref = { requestId, target };
      // Two tabs may have started with an empty slot. Re-read and claim it
      // under the same origin lock used to remove a completed request.
      // Never hold the lock over a network operation.
      const action = await navigator.locks.request(key, async () => {
        if (!current()) return;
        const { prior: saved, changed } = await withdrawalSlot(key, pending ? undefined : {
          action: 'claim', ref, current,
        });
        if (!current()) return;
        if (saved) {
          if (pending?.requestId === saved.requestId && saved.target === target && retry === expectedRevision) return 'post';
          clearRetry();
          setPending(saved);
          return;
        }
        if (pending) return 'lookup';
        if (!changed) return;
        channel.current?.postMessage(null);
        attempt.current = { id: requestId, body: { expectedRevision } };
        return 'post';
      });
      if (!current()) return;
      if (action !== 'post') {
        if (action === 'lookup' && pending) await resolve(pending, current);
        return;
      }
      const prior = attempt.current;
      if (!prior || prior.id !== requestId || prior.body.expectedRevision !== expectedRevision) return;
      setPending(ref);
      setRetry(undefined);
      try {
        const saved = await api.POST(path, {
          params: {
            path: { assignmentId, kind }, query: { month },
            header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': requestId },
          },
          body: prior.body,
        }).then(unwrap);
        if (saved.status !== 'withdrawn' || !saved.revision) throw new Error('撤回结果不完整');
        if (current()) await complete(current, ref, 'accepted', saved.revision);
      } catch (e) {
        if (!current()) return;
        if (!pending && e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status)) {
          await complete(current, ref, 'rejected');
          if (!current()) return;
          setError(e.message);
          finish();
          return;
        }
        // The first unknown POST triggers one read. A failed explicit retry
        // remains unresolved until the operator asks to see the result.
        if (!pending) await resolve(ref, current);
        else if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
          clearRetry();
          finish();
        }
      }
    });
  }

  return {
    ready, pending: !!pending, busy, error, notice, submit, confirm,
    clear: () => { setError(''); setNotice(''); },
    check: () => pending && perform(current => resolve(pending, current)),
    retry, clearRetry,
  };
}
