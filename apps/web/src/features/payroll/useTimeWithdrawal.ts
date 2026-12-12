import { useEffect, useRef, useState } from 'react';
import { api, ApiError, sessionGuard, unwrap } from '@chnhcm/api-client';
import type { Operator } from './SettlementForm';

const path = '/api/v1/worktime/assignments/{assignmentId}/{kind}/withdraw';
const lookup = '/api/v1/worktime/assignments/{assignmentId}/{kind}/withdrawals/{requestId}';
type Reference = { requestId: string; target: string };
type Context = { session: Operator; assignmentId: string; month: string; kind: 'attendance' | 'absence' };

async function digest(parts: string[]) {
  const bytes = new TextEncoder().encode(parts.join('/'));
  const value = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
  return Array.from(value, (b) => b.toString(16).padStart(2, '0')).join('');
}

function read(key: string): Reference | undefined {
  const raw = localStorage.getItem(key);
  if (raw === null) return;
  const value = JSON.parse(raw);
  if (typeof value?.requestId !== 'string' || !/^[a-f0-9-]{36}$/.test(value.requestId) ||
      typeof value.target !== 'string' || !/^[a-f0-9]{64}$/.test(value.target)) throw new Error('撤回进度无法识别');
  return { requestId: value.requestId, target: value.target };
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
      await navigator.locks.request(key, () => {
        if (current() && read(key)?.requestId === ref.requestId) localStorage.removeItem(key);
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
      if (generation.current === version) {
        if (!same()) clearRetry();
        // A storage change while busy can represent a later withdrawal.
        // Never let completion of an older request hide that pending ID.
        if (same() && slot.current) {
          try {
            const saved = read(slot.current);
            // Another tab can also have received a definitive refusal
            // and released the slot while this lookup was in flight.
            if (!saved || attempt.current?.id !== saved.requestId) clearRetry();
            setPending(saved);
          } catch {
            setReady(false);
            setError('暂时无法读取撤回进度，请重新加载。');
          }
        }
        running.current = false;
        setBusy(false);
      }
    }
  }

  // TimeRecord remounts for each principal, source, month or original.
  useEffect(() => {
    if (!enabled) return;
    const version = ++generation.current;
    const restore = () => perform(async current => {
      const key = 'chnhcm:withdrawal:' + await digest([...owner, ...source]);
      if (generation.current !== version) return;
      slot.current = key;
      const ref = read(key);
      setPending(ref);
      setReady(true);
      if (ref && current()) await resolve(ref, current);
    });
    // Wait until the current mount owns the automatic read (also in StrictMode).
    void Promise.resolve().then(() => {
      if (generation.current === version) void restore();
    });
    function storage(e: StorageEvent) {
      if (e.key !== slot.current || running.current) return;
      clearRetry();
      try {
        setPending(read(slot.current));
        finish();
      } catch {
        setReady(false);
        setError('暂时无法读取撤回进度，请重新加载。');
      }
    }
    window.addEventListener('storage', storage);
    return () => {
      generation.current++;
      attempt.current = undefined;
      window.removeEventListener('storage', storage);
    };
  }, [enabled, assignmentId, month, kind, session.instanceId, session.subjectId]);

  async function confirm(send: () => Promise<boolean>) {
    if (!ready || pending || running.current) return false;
    const key = slot.current, same = sessionGuard(), version = generation.current;
    let sent: Promise<boolean> | undefined;
    try {
      // A form may still be visible before another tab's storage event.
      await navigator.locks.request(key, () => {
        if (!same() || version !== generation.current || running.current) return;
        const saved = read(key);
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
      const action = await navigator.locks.request(key, () => {
        if (!current()) return;
        const saved = read(key);
        if (saved) {
          if (pending?.requestId === saved.requestId && saved.target === target && retry === expectedRevision) return 'post';
          clearRetry();
          setPending(saved);
          return;
        }
        if (pending) return 'lookup';
        localStorage.setItem(key, JSON.stringify(ref));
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
