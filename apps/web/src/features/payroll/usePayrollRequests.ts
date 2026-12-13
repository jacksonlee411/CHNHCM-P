import { useCallback, useLayoutEffect, useRef, useState } from 'react';
import { useLocation, useNavigationType } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { useDetailOpener } from '../../shared/navigation';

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
function legacyRequests(scope: string): string[] {
  const stored: unknown = JSON.parse(localStorage.getItem(scope) ?? '[]');
  return Array.isArray(stored) ? stored.filter((item): item is string => typeof item === 'string') : [];
}

function readRequests(scope: string) {
  const prefix = scope + '/';
  const requests = new Set(legacyRequests(scope));
  for (let index = 0; index < localStorage.length; index++) {
    const key = localStorage.key(index);
    if (!key?.startsWith(prefix)) continue;
    const request = key.slice(prefix.length);
    const value = localStorage.getItem(key);
    if (value === 'pending') requests.add(request);
    if (value === 'cleared') requests.delete(request);
  }
  return [...requests].sort();
}

function clearRequest(scope: string, request: string) {
  const key = scope + '/' + request;
  const legacy = legacyRequests(scope);
  if (!legacy.includes(request)) {
    localStorage.removeItem(key);
    return;
  }
  // Never migrate a snapshot by re-adding its old requests. Retire each old
  // locator separately, then discard the old list before its last markers.
  localStorage.setItem(key, 'cleared');
  if (legacy.every(id => localStorage.getItem(scope + '/' + id) === 'cleared')) {
    localStorage.removeItem(scope);
    for (const id of legacy) localStorage.removeItem(scope + '/' + id);
  }
}

// Only locators are stored. Reading a receipt always requires current rights.
export function usePayrollRequests(session: Models['Principal'], kind: 'input' | 'rule') {
  const scope = JSON.stringify(['payroll', session.instanceId, session.subjectId, kind]);
  const [requests, setRequests] = useState<string[]>([]);
  const [unavailable, setUnavailable] = useState(false);
  const [cleanup, setCleanup] = useState<string[]>([]);
  const refresh = useCallback(() => {
    try {
      const next = readRequests(scope);
      setRequests(next);
      setUnavailable(false);
    } catch {
      setUnavailable(true);
    }
  }, [scope]);
  useLayoutEffect(() => {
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
  function saveLocator(request: string) {
    try {
      localStorage.setItem(scope + '/' + request, 'pending');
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
  const storageWarning = cleanup.length ? '本地待查记录未能清理。' :
    unavailable ? '暂时无法读取本地待查记录。' : '';
  return { pending: requests.filter(item => !cleanup.includes(item)), saveLocator, clearLocator, storageWarning, retryStorage };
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
      record.focus();
      focused.current = location.key;
    }
  }, [location.key, location.state, navigation, hasResult]);
  return { error, setError, report, notice };
}
