import { forecastTarget, type Ticket } from './forecastModel';
import type { RecognitionTarget } from './regularReceipt';
import { createContext, useContext, useLayoutEffect, useRef, useState, type MouseEvent, type RefObject } from 'react';
import type { Models } from '@chnhcm/api-client';
import { useLocation, useNavigationType } from 'react-router-dom';
import { waitForFocus } from './sourceLocation';

import type { LedgerPosition } from './TaxLedger';
import type { Picks } from './sourceSelection';

type Point = {
  ledger?: { index: number; day: string; selection: Picks; position: LedgerPosition };
  ticket?: Ticket; scrollTop?: number; expanded?: number[];
  reference: string; recognition?: RecognitionTarget; search?: string; page?: number; receipt?: Models['CommandReceipt'];
};
type EvidenceReturn = {
  point?: Point;
  leaving: (e: MouseEvent, point: Point) => void;
  restore: (target: HTMLElement | null) => void;
  updateLedger?: (position: LedgerPosition) => void;
  clear: () => void;
  restrict: () => void;
};

export const EvidenceContext = createContext<EvidenceReturn | undefined>(undefined);

// Drafts, receipts and expanded evidence stay in memory. A forecast origin
// can also restore its applied link locator after a full-page reload.
function forecastReturn(path: string, search: string): Point | undefined {
  const encoded = window.history.state?.forecastReturn;
  if (path !== '/payroll/settlement' || typeof encoded !== 'string') return;
  const ticket = forecastTarget(encoded);
  const params = new URLSearchParams(search);
  if (!ticket || ticket.source.assignmentId !== params.get('assignment') ||
      ticket.source.periodId !== params.get('period') || ticket.source.month !== params.get('month')) return;
  if (ticket.source.candidateId ? ticket.source.candidateId !== params.get('candidate') :
    params.get('task') !== 'proposal' || params.get('list') !== '1') return;
  return { ticket, reference: 'forecast' };
}
const visits = new WeakMap<Models['Principal'], Map<string, Point>>();
export function clearLedgerVisits(session: Models['Principal']) {
  const entries = visits.get(session);
  entries?.forEach((point, key) => { if (point.ledger) entries.delete(key); });
}

export function ledgerReturnIndex(session: Models['Principal'], key?: string) {
  return key ? visits.get(session)?.get(key)?.ledger?.index : undefined;
}

export function payrollScroller() {
  const body = document.querySelector<HTMLElement>('.object-page [data-page-scroll]');
  return body && ['auto', 'scroll'].includes(getComputedStyle(body).overflowY) ? body : document.scrollingElement;
}

function clearForecastOrigin() {
  if (window.history.state?.forecastReturn) {
    const { forecastReturn, ...rest } = window.history.state;
    window.history.replaceState(rest, '');
  }
}

export function useOriginalVisit(session: Models['Principal'], enabled = true): EvidenceReturn {
  const route = useLocation();
  const navigation = useNavigationType();
  const [point, remember] = useState(() => enabled && navigation === 'POP' ?
    visits.get(session)?.get(route.key) ?? forecastReturn(route.pathname, route.search) : undefined);
  const intent = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  useLayoutEffect(() => {
    // The same entry can be revisited via Back, Forward, Back.
    if (!enabled) return;
    if (!point?.ticket && !point?.ledger) visits.get(session)?.delete(route.key);
    if (!point?.reference) return;
    const attempt = waitForFocus();
    intent.current = attempt;
    return () => { attempt.release(); intent.current = undefined; };
  }, [route.key, session, enabled]);
  return {
    point,
    updateLedger(position) {
      const entries = visits.get(session);
      const previous = entries?.get(route.key);
      if (!entries || !previous?.ledger) return;
      const next = { ...previous, ledger: { ...previous.ledger, position }, scrollTop: payrollScroller()?.scrollTop };
      entries.set(route.key, next);
      remember(next);
    },
    leaving(event, next) {
      if (event.button || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      const entries = visits.get(session) ?? new Map<string, Point>();
      entries.set(route.key, next);
      if (entries.size > 16) entries.delete(entries.keys().next().value!);
      visits.set(session, entries);
    },
    restore(target) {
      if (!target || !intent.current) return;
      intent.current.focus(target, () => {
        if (point?.ledger && target.id === 'tax-opening-link' && point.scrollTop != null) {
          const body = payrollScroller();
          if (body) body.scrollTop = point.scrollTop;
          return;
        }
        if (!point?.ticket || !target.hasAttribute('data-forecast')) return;
        const area = target.closest('[data-forecast-area]');
        area?.querySelectorAll('details').forEach((item, index) => { item.open = !!point.expanded?.includes(index); });
        const page = target.closest<HTMLElement>('[data-page-scroll]');
        if (page && point.scrollTop != null) page.scrollTop = point.scrollTop;
      });
      intent.current.release();
      intent.current = undefined;
    },
    clear() {
      if (point?.ticket) clearForecastOrigin();
      visits.get(session)?.delete(route.key);
      intent.current?.release(); intent.current = undefined; remember(undefined);
    },
    restrict() {
      if (point?.ticket) clearForecastOrigin();
      visits.get(session)?.delete(route.key);
      remember(previous => previous ? { reference: '' } : previous);
    },
  };
}

export function useEvidenceReturn(): EvidenceReturn {
  const route = useLocation();
  const [point, remember] = useState<Point>();
  const intent = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  useLayoutEffect(() => {
    if (!point || route.search) return;
    const attempt = waitForFocus();
    intent.current = attempt;
    return () => { attempt.release(); intent.current = undefined; };
  }, [route.key, point]);
  return {
    point,
    leaving(e, next) {
      if (!e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && e.button === 0) remember(next);
    },
    restore(target) {
      if (target && intent.current) {
        intent.current.focus(target);
        intent.current.release();
        intent.current = undefined;
      }
    },
    clear() { remember(undefined); },
    restrict() { remember(previous => previous?.reference ? { reference: '' } : previous); },
  };
}

export function useEvidenceFocus() {
  const context = useContext(EvidenceContext);
  return (node: HTMLAnchorElement | null, key: string) => {
    if (node && context?.point?.reference === key) context.restore(node);
  };
}

// The requested row may have disappeared or become unreadable. Child link
// refs run first. Fall back only once the fresh response is complete.
export function useEvidenceFallback(ready: boolean, failed: boolean, errorTarget?: RefObject<HTMLElement | null>) {
  const context = useContext(EvidenceContext);
  useLayoutEffect(() => {
    if (!ready || !context?.point) return;
    const node = failed && errorTarget ? errorTarget.current :
      document.querySelector<HTMLElement>(failed ? '.object-page [role="alert"]' : '.object-page h1');
    if (node) {
      node.tabIndex = -1;
      context.restore(node);
    }
  }, [ready, failed, context, errorTarget]);
}
