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

  function complete(ref: Reference, outcome: 'accepted' | 'not_applied' | 'rejected', revision?: string) {
    try {
      if (read(slot.current)?.requestId === ref.requestId) localStorage.removeItem(slot.current);
    } catch {
      // The retained identity can be checked again on re-entry.
    }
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
      if (status.outcome === 'accepted' && status.revision) complete(ref, 'accepted', status.revision);
      else if (status.outcome === 'not_applied') complete(ref, 'not_applied');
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

  function submit(expectedRevision: string) {
    if (!ready || !expectedRevision) return;
    return perform(async current => {
      const existing = read(slot.current);
      if (existing && (!pending || existing.requestId !== pending.requestId || retry !== expectedRevision)) {
        setPending(existing);
        await resolve(existing, current);
        return;
      }
      if (pending && !existing) {
        await resolve(pending, current);
        return;
      }
      const requestId = existing?.requestId ?? crypto.randomUUID();
      const target = await bind(requestId, expectedRevision);
      if (!current() || (existing && existing.target !== target)) return;
      const ref = { requestId, target };
      if (!existing) {
        localStorage.setItem(slot.current, JSON.stringify(ref));
        attempt.current = { id: requestId, body: { expectedRevision } };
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
        if (current()) complete(ref, 'accepted', saved.revision);
      } catch (e) {
        if (!current()) return;
        if (!existing && e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status)) {
          complete(ref, 'rejected');
          setError(e.message);
          finish();
          return;
        }
        // The first unknown POST triggers one read. A failed explicit retry
        // remains unresolved until the operator asks to see the result.
        if (!existing) await resolve(ref, current);
        else if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
          clearRetry();
          finish();
        }
      }
    });
  }

  return {
    ready, pending: !!pending, busy, error, notice, submit,
    clear: () => { setError(''); setNotice(''); },
    check: () => pending && perform(current => resolve(pending, current)),
    retry, clearRetry,
  };
}
