import type { RecognitionTarget } from './regularReceipt';
import { createContext, useContext, useLayoutEffect, useRef, useState, type MouseEvent } from 'react';
import { useLocation } from 'react-router-dom';
import { waitForFocus } from './sourceLocation';

type Point = { reference: string; recognition?: RecognitionTarget };
type EvidenceReturn = {
  point?: Point;
  leaving: (e: MouseEvent, point: Point) => void;
  restore: (target: HTMLElement | null) => void;
  clear: () => void;
  restrict: () => void;
};

export const EvidenceContext = createContext<EvidenceReturn | undefined>(undefined);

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
export function useEvidenceFallback(ready: boolean, failed: boolean) {
  const context = useContext(EvidenceContext);
  useLayoutEffect(() => {
    if (!ready || !context?.point) return;
    const node = document.querySelector<HTMLElement>(failed ? '.object-page [role="alert"]' : '.object-page h1');
    if (node) {
      node.tabIndex = -1;
      context.restore(node);
    }
  }, [ready, failed, context]);
}
