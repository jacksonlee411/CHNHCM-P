import { useLayoutEffect, useRef, useState } from 'react';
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

// Only keep a locator. Receipt contents must always be read with current rights.
export function usePayrollRequests(session: Models['Principal'], kind: string) {
  const key = JSON.stringify(['payroll', session.instanceId, session.subjectId, kind]);
  const [pending, setPending] = useState<string[]>(() => {
    try {
      const stored: unknown = JSON.parse(localStorage.getItem(key) ?? '[]');
      return Array.isArray(stored) ? stored.filter(item => typeof item === 'string') : [];
    } catch { return []; }
  });
  function mark(request: string, waiting: boolean) {
    let items = pending;
    try {
      const stored: unknown = JSON.parse(localStorage.getItem(key) ?? 'null');
      if (Array.isArray(stored)) items = stored.filter(item => typeof item === 'string');
    } catch { /* keep the in-memory locators */ }
    const next = items.filter(item => item !== request);
    if (waiting) next.push(request);
    setPending(next);
    try { localStorage.setItem(key, JSON.stringify(next)); } catch { /* also display the key */ }
  }
  return { pending, mark };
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
