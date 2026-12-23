import { useCallback, useLayoutEffect, useRef, useState } from 'react';
import { useLocation, useNavigationType } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { useDetailOpener } from '../../shared/navigation';

// A form submit has no detail link. Replace any previous row's opener on
// this history entry. Use a stable visible control, never the lookup value.
export function rememberPayrollOpener(id: string) {
  window.history.replaceState({ ...window.history.state, detailOpener: id }, '');
}

// Mount inside the keyed record page. Leaving a record ends its focus
// restoration without throwing away the editor or its pending requests.
export function PayrollReturnFocus({ ready, fallback, failed }: { ready: boolean; fallback: string; failed?: boolean }) {
  usePayrollReturn(ready, fallback, failed);
  return null;
}

export function interruptedRead(read: { error?: string; status?: number }) {
  return !!read.error && (!read.status || read.status === 408 || read.status === 429 || read.status >= 500);
}

// Only a completed read can prove that the opener has gone away. Keep
// the return pending while a failed read can be retried at the same URL.
export function usePayrollReturn(ready: boolean, fallback: string, failed = false) {
  const { key } = useLocation();
  const interrupted = useRef('');
  useDetailOpener(ready && !failed, fallback);
  useLayoutEffect(() => {
    if (failed) {
      interrupted.current = key;
      if (document.activeElement === document.body) document.getElementById('payroll-read-error')?.focus();
    } else if (ready && interrupted.current === key) {
      interrupted.current = '';
      if (document.activeElement === document.body) document.getElementById(fallback)?.focus();
    } else if (interrupted.current !== key) interrupted.current = '';
    // At native zoom the document can scroll as a whole. The shared
    // body restoration only checks openers inside the scroll region.
    const control = document.activeElement;
    if (failed || !ready || control?.id !== fallback || control.closest('[data-page-scroll]')) return;
    const frame = requestAnimationFrame(() => {
      if (document.activeElement === control) control.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    });
    return () => cancelAnimationFrame(frame);
  }, [key, ready, failed, fallback]);
}

// Each request owns one key. Two independent inputs at the same target must
// not share a slot, and completing one must never rewrite a sibling's key.
function legacyRequests(scope: string) {
  const raw = localStorage.getItem(scope);
  if (raw === null) return { ids: [], damaged: false };
  try {
    const stored: unknown = JSON.parse(raw);
    if (Array.isArray(stored)) {
      const ids = stored.filter((item): item is string => typeof item === 'string' && !!item);
      return { ids, damaged: ids.length !== stored.length };
    }
  } catch { /* Other locators are independent of this old list. */ }
  return { ids: [], damaged: true };
}

function readRequests(scope: string) {
  const prefix = scope + '/';
  const { ids, damaged } = legacyRequests(scope);
  const requests = new Set(ids);
  const deletions = new Map<string, string>();
  for (let index = 0; index < localStorage.length; index++) {
    const key = localStorage.key(index);
    if (!key?.startsWith(prefix)) continue;
    const request = key.slice(prefix.length);
    const value = localStorage.getItem(key);
    if (value === 'pending') requests.add(request);
    if (value?.startsWith('delete/')) {
      requests.add(request);
      deletions.set(request, value.slice('delete/'.length));
    }
    if (value === 'cleared') requests.delete(request);
  }
  return { requests: [...requests].sort(), damaged, deletions };
}

function clearRequest(scope: string, request: string) {
  const key = scope + '/' + request;
  // An older tab can still rewrite its entire list. Never replace or delete
  // that list, and never undo the retirement of an old locator on a retry.
  if (localStorage.getItem(key) === 'cleared') return;
  if (legacyRequests(scope).ids.includes(request)) localStorage.setItem(key, 'cleared');
  else localStorage.removeItem(key);
}

// Only locators are stored. Reading a receipt always requires current rights.
export function usePayrollRequests(session: Models['Principal'], kind: 'input' | 'rule' | 'calendar' | `membership/${string}` | `payer/${string}`) {
  const scope = JSON.stringify(['payroll', session.instanceId, session.subjectId, kind]);
  const [requests, setRequests] = useState<string[]>([]);
  const [deletions, setDeletions] = useState(new Map<string, string>());
  const [readWarning, setReadWarning] = useState('');
  const [cleanup, setCleanup] = useState<string[]>([]);
  const refresh = useCallback(() => {
    try {
      const next = readRequests(scope);
      setRequests(next.requests);
      setDeletions(next.deletions);
      setReadWarning(next.damaged ? '部分旧待查记录无法读取。' : '');
    } catch {
      setReadWarning('暂时无法读取本地待查记录。');
    }
  }, [scope]);
  useLayoutEffect(() => {
    // A new scope cannot inherit another payer's pending requests, even
    // when reading its own storage fails. Same-scope refreshes keep them.
    setRequests([]);
    setDeletions(new Map());
    setCleanup([]);
    function changed(event: StorageEvent) {
      if (event.key === null || event.key === scope || event.key.startsWith(scope + '/')) refresh();
    }
    function visible() {
      if (document.visibilityState === 'visible') refresh();
    }
    window.addEventListener('storage', changed);
    window.addEventListener('focus', refresh);
    window.addEventListener('pageshow', refresh);
    document.addEventListener('visibilitychange', visible);
    refresh();
    return () => {
      window.removeEventListener('storage', changed);
      window.removeEventListener('focus', refresh);
      window.removeEventListener('pageshow', refresh);
      document.removeEventListener('visibilitychange', visible);
    };
  }, [scope, refresh]);
  function saveLocator(request: string, deletedRevision?: string) {
    try {
      if (deletedRevision) {
        for (const [key, revision] of readRequests(scope).deletions) {
          if (revision === deletedRevision && key !== request) {
            refresh();
            return false;
          }
        }
      }
      localStorage.setItem(scope + '/' + request, deletedRevision ? 'delete/' + deletedRevision : 'pending');
    } catch {
      return false;
    }
    setRequests(previous => [...previous, request]);
    refresh();
    return true;
  }
  const clearLocator = useCallback((request: string) => {
    // Storage failure must not replace a real success or short-circuit
    // permission revalidation after a refusal.
    try {
      clearRequest(scope, request);
      setCleanup(previous => previous.filter(item => item !== request));
    } catch {
      setCleanup(previous => previous.includes(request) ? previous : [...previous, request]);
    }
    setRequests(previous => previous.filter(item => item !== request));
    refresh();
  }, [scope, refresh]);
  function retryStorage() {
    for (const request of cleanup) clearLocator(request);
    refresh();
  }
  const storageWarning = cleanup.length ? '本地待查记录未能清理。' : readWarning;
  return { deletions, pending: requests.filter(item => !cleanup.includes(item)), saveLocator, clearLocator, storageWarning, retryStorage };
}

// Only a submitted command or explicit lookup requests focus. Background
// revalidation and Back must not undo the user's current focus or scroll.
export function usePayrollFeedback(hasResult: boolean) {
  const location = useLocation(), navigation = useNavigationType();
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);
  const notice = useRef<HTMLDivElement>(null);
  const focused = useRef('');
  function report(reason: string) {
    setError(reason);
    setAttempt(n => n + 1);
  }
  useLayoutEffect(() => {
    if (attempt) notice.current?.focus();
  }, [attempt]);
  useLayoutEffect(() => {
    if (navigation !== 'PUSH' || !location.state?.focusResult || !hasResult || focused.current === location.key) return;
    const record = document.getElementById('payroll-result');
    if (record) {
      focused.current = location.key;
      // The user can focus Return while the exact revision is loading.
      // Consume this visit even then, so a refresh cannot take focus later.
      if (!document.activeElement || document.activeElement === document.body) record.focus();
    }
  }, [location.key, location.state, navigation, hasResult]);
  return { error, setError, report, notice };
}
