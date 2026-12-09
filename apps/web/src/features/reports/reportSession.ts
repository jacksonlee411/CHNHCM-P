import { useEffect, useRef } from 'react';
import { ApiError, type Models } from '@chnhcm/api-client';
import { confirmRequest, type Filter } from './hrServiceApi';

export function reportActor(session: Models['Principal']) {
  return 'hr-report/' + session.instanceId + '/' + session.subjectId;
}

const navigationSlot = 'hr-report/navigation-session';
export function reportNavigationSession() {
  let tag = sessionStorage.getItem(navigationSlot);
  if (!tag) {
    tag = crypto.randomUUID();
    sessionStorage.setItem(navigationSlot, tag);
  }
  return tag;
}

// A later login can still resolve its own durable request IDs. Query conditions
// and return positions, including older browser history entries, belong to one login.
export function useReportSessionBoundary() {
  useEffect(() => {
    const reset = () => {
      sessionStorage.setItem(navigationSlot, crypto.randomUUID());
      const current = window.history.state;
      if (current?.usr?.reportFilter) {
        const { usr, detailOpener, ...router } = current;
        window.history.replaceState(router, '');
      }
    };
    window.addEventListener('chnhcm-session-invalidated', reset);
    return () =>
      window.removeEventListener('chnhcm-session-invalidated', reset);
  }, []);
}

type Operation = 'publish' | 'export';
type PendingReport = { key: string; digest: string };

function pendingSlot(actor: string, operation: Operation) {
  return actor + '/pending/' + operation;
}

// A single outstanding operation per actor survives navigation and a new tab.
// Only its opaque request identity and a digest of the input leave the form.
export function pendingReport(
  actor: string,
  operation: Operation,
): PendingReport | undefined {
  const stored = localStorage.getItem(pendingSlot(actor, operation));
  if (stored) return JSON.parse(stored) as PendingReport;
  // Recover requests sent by the earlier content-keyed client in this tab.
  const prefix = actor + '/' + operation + '/';
  for (let i = 0; i < sessionStorage.length; i++) {
    const slot = sessionStorage.key(i);
    if (slot?.startsWith(prefix)) {
      const key = sessionStorage.getItem(slot);
      if (key) return { key, digest: slot.slice(prefix.length) };
    }
  }
}

export function acknowledgeReport(
  actor: string,
  operation: Operation,
  key: string,
) {
  const prior = pendingReport(actor, operation);
  if (prior?.key !== key) return;
  sessionStorage.removeItem(actor + '/' + operation + '/' + prior.digest);
  localStorage.removeItem(pendingSlot(actor, operation));
}

const unknownResult = '暂时无法确认保存结果，请查看上次保存结果。';

async function resolvePending<T extends { requestId: string }>(
  actor: string,
  operation: Operation,
  key: string,
  csrf: string,
  lookup: (key: string) => Promise<T>,
) {
  try {
    return await lookup(key);
  } catch (e) {
    if (
      !(e instanceof ApiError) ||
      e.status !== 404 ||
      pendingReport(actor, operation)?.key !== key
    )
      throw e;
    const terminal = await confirmRequest(key, operation, csrf);
    if (terminal.requestId !== key) throw new Error(unknownResult);
    if (!terminal.applied) {
      acknowledgeReport(actor, operation, key);
      throw new ApiError(
        'REPORT_REQUEST_CLOSED',
        '上次请求已确认为未提交，可以重新办理。',
        409,
      );
    }
    return lookup(key);
  }
}

export async function confirmReport<T extends { requestId: string }>(
  actor: string,
  operation: Operation,
  key: string,
  csrf: string,
  lookup: (key: string) => Promise<T>,
) {
  return navigator.locks.request(pendingSlot(actor, operation), async () => {
    const value = await resolvePending(actor, operation, key, csrf, lookup);
    if (value.requestId !== key) throw new Error(unknownResult);
    return value;
  });
}

export async function submitReportRequest<T extends { requestId: string }>(
  actor: string,
  operation: Operation,
  input: string[],
  csrf: string,
  submit: (key: string) => Promise<T>,
  lookup: (key: string) => Promise<T>,
) {
  const hash = await crypto.subtle.digest(
    'SHA-256',
    new TextEncoder().encode(JSON.stringify(input)),
  );
  const digest = Array.from(new Uint8Array(hash), (byte) =>
    byte.toString(16).padStart(2, '0'),
  ).join('');
  const slot = pendingSlot(actor, operation);
  return navigator.locks.request(slot, async () => {
    const pending = pendingReport(actor, operation);
    if (pending && digest !== pending.digest)
      throw new Error('请先查看上次保存结果，再按新条件办理。');
    const key = pending?.key ?? crypto.randomUUID();
    localStorage.setItem(slot, JSON.stringify({ key, digest }));
    sessionStorage.setItem(
      actor + (operation === 'publish' ? '/last-publication' : '/last-export'),
      key,
    );
    let value: T;
    try {
      value = await submit(key);
    } catch (error) {
      if (
        !pending &&
        error instanceof ApiError &&
        [400, 403, 404, 409, 422].includes(error.status)
      ) {
        acknowledgeReport(actor, operation, key);
        throw error;
      }
      try {
        value = await resolvePending(actor, operation, key, csrf, lookup);
      } catch (e) {
        if (e instanceof ApiError && e.code === 'REPORT_REQUEST_CLOSED')
          throw e;
        throw new Error(unknownResult);
      }
    }
    if (value.requestId !== key) throw new Error(unknownResult);
    return {
      value,
      acknowledge: () => acknowledgeReport(actor, operation, key),
    };
  });
}

export type LiveReportView = 'summary' | 'detail' | 'receipt';
export type ReportReturn = {
  actor: string;
  reportFilter: Filter;
  navigationSession?: string;
  filterAccess?: Models['HRReportFilterAccess'];
  policyDay?: string;
  view?: LiveReportView;
  request?: string;
  parent?: string;
  member?: string;
  membersOpen?: boolean;
  exportRequest?: string;
  sourceSnapshot?: string;
  detailReturn?: string;
};

export function useReportVisibility(clear: () => void, refresh: () => void) {
  const callbacks = useRef({ clear, refresh });
  callbacks.current = { clear, refresh };
  useEffect(() => {
    let frame = 0;
    const hide = () => {
      cancelAnimationFrame(frame);
      callbacks.current.clear();
    };
    const resume = () => {
      hide();
      if (document.visibilityState === 'visible') {
        frame = requestAnimationFrame(() => callbacks.current.refresh());
      }
    };
    const visibility = () =>
      document.visibilityState === 'visible' ? resume() : hide();
    window.addEventListener('blur', hide);
    window.addEventListener('pagehide', hide);
    window.addEventListener('pageshow', resume);
    window.addEventListener('focus', resume);
    document.addEventListener('visibilitychange', visibility);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('blur', hide);
      window.removeEventListener('pagehide', hide);
      window.removeEventListener('pageshow', resume);
      window.removeEventListener('focus', resume);
      document.removeEventListener('visibilitychange', visibility);
    };
  }, []);
}
