import { useEffect, useRef } from 'react';
import type { Models } from '@chnhcm/api-client';
import type { Filter } from './hrServiceApi';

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

// Keep opaque IDs across an interrupted response. Browser storage holds no filter, name or export purpose.
export async function submitReportRequest<T>(
  actor: string,
  operation: 'publish' | 'export',
  input: string[],
  submit: (key: string) => Promise<T>,
) {
  const hash = await crypto.subtle.digest(
    'SHA-256',
    new TextEncoder().encode(JSON.stringify(input)),
  );
  const digest = Array.from(new Uint8Array(hash), (byte) =>
    byte.toString(16).padStart(2, '0'),
  ).join('');
  const slot = actor + '/' + operation + '/' + digest;
  const key = sessionStorage.getItem(slot) || crypto.randomUUID();
  sessionStorage.setItem(slot, key);
  sessionStorage.setItem(
    actor + (operation === 'publish' ? '/last-publication' : '/last-export'),
    key,
  );
  const value = await submit(key);
  return {
    value,
    acknowledge() {
      // A response discarded by an obsolete page must stay recoverable.
      if (sessionStorage.getItem(slot) === key) sessionStorage.removeItem(slot);
    },
  };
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
