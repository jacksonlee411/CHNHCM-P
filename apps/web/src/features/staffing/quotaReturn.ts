import { useEffect, useRef, type MouseEvent } from 'react';
import { useLocation, useNavigationType } from 'react-router-dom';

export function rememberQuotaLink(event: MouseEvent<HTMLAnchorElement>) {
  if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  // Keep the originating link on this history entry for the browser Back action.
  const history = window.history;
  history.replaceState({ ...history.state, quotaReturnLink: event.currentTarget.dataset.quotaReturn }, '');
}

export function useQuotaLinkReturn(ready: boolean) {
  const location = useLocation(), navigation = useNavigationType();
  const restored = useRef('');
  useEffect(() => {
    if (!ready || restored.current === location.key) return;
    const id = (navigation === 'POP' && window.history.state?.quotaReturnLink)
      || location.state?.quotaReturnLink || location.state?.restoreDepartment;
    if (typeof id !== 'string') return;
    restored.current = location.key;
    if (document.activeElement !== document.body && !document.activeElement?.matches('[data-page-scroll]')) return;
    const link = document.querySelector<HTMLAnchorElement>(`[data-quota-return="${CSS.escape(id)}"]`);
    (link ?? document.querySelector<HTMLElement>('[data-quota-fallback], [data-list-heading]'))?.focus();
  }, [ready, location.key, location.state, navigation]);
}

export function useQuotaEditReturn<T>(ready: boolean, edit: T | undefined, setEdit: (action: T | undefined) => void) {
  const trigger = useRef('primary'), pending = useRef(false);
  useEffect(() => {
    if (!ready || edit !== undefined || !pending.current) return;
    pending.current = false;
    const button = document.querySelector<HTMLElement>(`[data-quota-action="${trigger.current}"]`);
    (button ?? document.querySelector<HTMLElement>('[data-quota-action="primary"], [data-quota-fallback]'))?.focus();
  }, [ready, edit]);
  return {
    open(action: T, fromMenu = false) { trigger.current = fromMenu ? 'menu' : 'primary'; setEdit(action); },
    cancel() { pending.current = true; setEdit(undefined); },
  };
}
