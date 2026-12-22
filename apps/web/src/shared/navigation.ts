import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject, type MouseEvent } from 'react';
import type { GridApi } from '@mui/x-data-grid';
import { useLocation, useNavigationType, useSearchParams } from 'react-router-dom';

/** Remember the actual control on its own history entry, including browser Back. */
export function rememberDetailOpener(event: MouseEvent<HTMLElement>) {
  if (event.button || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
  window.history.replaceState({...window.history.state, detailOpener:event.currentTarget.id}, '');
}

export function useDetailOpener(ready: boolean, fallbackId?: string) {
  const route = useLocation(), navigation = useNavigationType(), restored = useRef('');
  useLayoutEffect(() => {
    const id = route.state?.detailReturn || (navigation === 'POP' && window.history.state?.detailOpener);
    if (!ready || !id || restored.current === route.key) return;
    if (document.activeElement && document.activeElement !== document.body) return;
    const restore = () => {
      const target = document.getElementById(id) ?? (fallbackId ? document.getElementById(fallbackId) : null);
      if (!target) return false;
      target.focus();
      restored.current = route.key;
      return true;
    };
    if (restore()) return;
    // A child may mount its link on the next frame. Keep any focus the user chose meanwhile.
    const active = document.activeElement;
    const frame = requestAnimationFrame(() => {
      if (document.activeElement === active) restore();
    });
    return () => cancelAnimationFrame(frame);
  }, [ready, route.key, route.state, navigation, fallbackId]);
}

/** Ordinary maintenance links locate a record. Only a return to a report keeps its as-of date. */
export function useMaintenanceSearchParams(listPath: string) {
  const [params, setParams] = useSearchParams();
  const clean = useMemo(() => {
    const next = new URLSearchParams(params);
    next.delete('businessAt');
    next.delete('at');
    const back = next.get('back');
    if (back?.startsWith(listPath + '?')) {
      const query = new URLSearchParams(back.slice(listPath.length + 1));
      if (query.has('businessAt') || query.has('at')) {
        query.delete('businessAt');
        query.delete('at');
        next.set('back', query.size ? listPath + '?' + query : listPath);
      }
    }
    return next.toString() === params.toString() ? params : next;
  }, [params, listPath]);
  useEffect(() => {
    if (clean !== params) setParams(clean, { replace: true });
  }, [clean, params, setParams]);
  return [clean, setParams] as const;
}

/** The responsive layout has either a bounded body or one document scroll path. */
function scrollContainer(node: HTMLElement) {
  return ['auto', 'scroll'].includes(getComputedStyle(node).overflowY)
    ? node : document.scrollingElement as HTMLElement;
}

export function usePageTitle(title: string) {
  useEffect(() => {
    document.title = `${title} · CHNHCM`;
    return () => { document.title = 'CHNHCM'; };
  }, [title]);
}

/** Only presentation positions are retained. No object facts or authorization are cached. */
export function useListReturn({ key, entryKey, ready, apiRef, selected, rows, pageOffset }: {
  key: string; ready: boolean; apiRef: RefObject<GridApi | null>;
  entryKey?: string; selected: string | null; rows: { id: string }[]; pageOffset: number;
}) {
  const location = useLocation(), navigation = useNavigationType();
  const positionKey = entryKey ?? location.key;
  const scroller = useRef<HTMLDivElement>(null);
  const previous = useRef(positionKey), restore = useRef(true), interrupted = useRef(false);
  const cancelRestore = useRef<() => void>(() => {});
  const focusing = useRef(false);
  const [clearedAt, setClearedAt] = useState<string>();
  const saved = useMemo(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as {
      gridTop?: number; documentTop?: number; rowId?: string; childLink?: boolean; locationKey?: string; selectedAtClick?: string | null;
    } | null; } catch { return null; }
  }, [key, positionKey]);
  const targetId = clearedAt === positionKey ? null
    : (saved?.locationKey === positionKey && saved.selectedAtClick === selected ? saved.rowId : undefined) ?? selected;
  const clearReturn = () => {
    cancelRestore.current();
    restore.current = false;
    setClearedAt(positionKey);
    try { sessionStorage.removeItem(key); } catch { /* Local state still ends return positioning. */ }
  };
  useLayoutEffect(() => {
    if (previous.current !== positionKey) {
      restore.current = navigation === 'POP' || location.state?.restoreChildLink === true;
      interrupted.current = false;
      previous.current = positionKey;
    }
    const interrupt = (event: Event) => {
      if (event.type === 'focusin' && focusing.current) return;
      interrupted.current = true; cancelRestore.current();
    };
    const events = ['pointerdown', 'keydown', 'wheel', 'touchstart', 'focusin'];
    events.forEach(name => document.addEventListener(name, interrupt, true));
    return () => events.forEach(name => document.removeEventListener(name, interrupt, true));
  }, [positionKey, navigation]);
  useLayoutEffect(() => {
    const node = scroller.current;
    if (!ready || !node || !restore.current || interrupted.current) return;
    restore.current = false;
    if ((!targetId && saved === null) || document.activeElement?.matches('input, textarea, [role=combobox]')) return;
    const page = node.closest('.standard-page');
    const fallback = () => {
      const target = page?.querySelector<HTMLElement>('[data-list-return-fallback]') ?? page?.querySelector<HTMLElement>('[data-list-heading]');
      target?.focus({ preventScroll: true });
      if (target?.hasAttribute('data-list-return-fallback')) target.scrollIntoView({ block: 'nearest' });
    };
    const api = apiRef.current;
    if (!api?.scroll) { fallback(); return; }
    const documentScroll = document.scrollingElement as HTMLElement;
    const natural = matchMedia('(max-width:640px)').matches;
    const gridScroll = node.querySelector<HTMLElement>('.MuiDataGrid-virtualScroller');
    const container = natural ? documentScroll : gridScroll;
    const originalTop = natural ? saved?.documentTop : saved?.gridTop;
    const restoreTop = () => {
      if (natural) documentScroll.scrollTop = Math.max(0, saved?.documentTop ?? 0);
      else api.scroll({ top: Math.max(0, saved?.gridTop ?? 0) });
    };
    restoreTop();
    const index = rows.findIndex(row => row.id === targetId);
    if (index < 0) {
      focusing.current = true;
      try { fallback(); } finally { focusing.current = false; }
      if (!natural || targetId || !rows.length || !saved?.documentTop) return;
      // Returning from Create has no row to focus. The auto-height grid can
      // still be one viewport tall when the authorized rows first arrive.
      const observer = new ResizeObserver(restoreTop);
      observer.observe(node);
      cancelRestore.current = () => observer.disconnect();
      return () => { observer.disconnect(); cancelRestore.current = () => {}; };
    }
    let frame = 0;
    let focused: HTMLElement | undefined;
    let unsubscribe: (() => void) | undefined;
    const stop = () => { observer.disconnect(); resize.disconnect(); unsubscribe?.(); cancelAnimationFrame(frame); };
    const focus = () => {
      if (interrupted.current || !node.isConnected) { stop(); return; }
      const row = api.getRowElement(targetId!);
      const childLink = location.state?.restoreChildLink || (saved?.locationKey === positionKey && saved.childLink);
      const link = (childLink ? row?.querySelector<HTMLElement>('a[data-child-link]') : undefined) ?? row?.querySelector<HTMLElement>('a[data-object-link]');
      if (link) {
        // A measured virtual row can replace the actual link after focus.
        // Restore the replacement only when removal left focus on the body.
        // Any user interaction already cancels this observer.
        if (!focused || (!focused.isConnected && document.activeElement === document.body)) {
          // Loading a virtual row can move the viewport after the first scroll.
          // Restore its original position once the target link actually exists.
          if (saved?.rowId === targetId) restoreTop();
          focused = link; focusing.current = true;
          try { link.focus({ preventScroll: true }); }
          finally { focusing.current = false; }
        }
        const rect = link.getBoundingClientRect();
        const bounds = natural ? null : gridScroll?.getBoundingClientRect();
        const header = natural ? null : gridScroll?.querySelector('.MuiDataGrid-topContainer');
        const top = Math.max(0, bounds?.top ?? 0, header?.getBoundingClientRect().bottom ?? 0);
        const bottom = Math.min(innerHeight, bounds?.bottom ?? innerHeight);
        // Measured rows can extend the scroll range after the link receives focus.
        if (container && saved?.rowId === targetId && originalTop != null) {
          const delta = originalTop - container.scrollTop;
          if (delta && rect.top - delta >= top && rect.bottom - delta <= bottom) {
            restoreTop();
            return;
          }
        }
        if (!natural && gridScroll && rect.top < top) {
          // Native nearest scrolling considers a link beneath the sticky header visible.
          api.scroll({ top: Math.floor(gridScroll.scrollTop + rect.top - top) });
        } else if (rect.top < top || rect.bottom > bottom) {
          link.scrollIntoView({ block: 'nearest' });
        }
        return;
      }
      if (row) { stop(); fallback(); return; }
      // MUI 8.29.3 subtracts page * pageSize internally, also in server mode.
      api.scrollToIndexes({ rowIndex: pageOffset + index });
    };
    const schedule = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(focus);
    };
    const observer = new MutationObserver(schedule);
    observer.observe(node, { childList: true, subtree: true });
    const resize = new ResizeObserver(schedule);
    if (natural) resize.observe(node);
    else {
      const content = gridScroll?.querySelector('.MuiDataGrid-virtualScrollerContent');
      if (content) resize.observe(content);
    }
    // Auto row measurements can shift the target after its link first receives focus.
    unsubscribe = api.subscribeEvent('stateChange', schedule);
    cancelRestore.current = stop;
    frame = requestAnimationFrame(focus);
    return () => { stop(); cancelRestore.current = () => {}; };
  }, [ready, key, positionKey, targetId, saved]);
  const rememberRow = useCallback((rowId?: string, childLink = false) => {
    try {
      if (scroller.current) sessionStorage.setItem(key, JSON.stringify({
        gridTop: apiRef.current?.getScrollPosition?.().top ?? 0,
        documentTop: document.scrollingElement?.scrollTop ?? 0,
        rowId, childLink, locationKey: positionKey, selectedAtClick: selected,
      }));
    } catch { /* Navigation remains available. */ }
  }, [key, positionKey, selected]);
  const remember = useCallback(() => rememberRow(), [rememberRow]);
  return { scroller, remember, rememberRow, clearReturn, selected: targetId };
}

export function usePageScrollRestoration() {
  const location = useLocation(), navigation = useNavigationType();
  const positions = useRef(new Map<string, number>());
  useLayoutEffect(() => {
    const target = navigation === 'POP' ? positions.current.get(location.key) ?? 0 : 0;
    let node: HTMLElement | null = null, restored = false;
    // Wait for the authorized content; a loading placeholder would clamp the offset.
    const restore = () => {
      node = document.querySelector<HTMLElement>('[data-page-scroll]');
      if (restored || !node || node.dataset.pageScrollReady === 'false') return;
      restored = true;
      scrollContainer(node).scrollTop = target;
      // A returned detail can be shorter after an authorization change.
      // Keep its restored opener or fallback visible at the new offset.
      const detailReturn = location.state?.detailReturn || (navigation === 'POP' && window.history.state?.detailOpener);
      const focused = document.activeElement;
      if (detailReturn && focused instanceof HTMLElement && focused !== node && node.contains(focused)) {
        focused.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      }
      observer.disconnect();
    };
    const observer = new MutationObserver(restore);
    observer.observe(document.getElementById('root')!, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-page-scroll-ready'] });
    const frame = requestAnimationFrame(restore);
    const remember = (event: Event) => {
      if (!restored || !node) return;
      const container = scrollContainer(node);
      if (event.target === container || (container === document.scrollingElement && event.target === document)) positions.current.set(location.key, container.scrollTop);
    };
    document.addEventListener('scroll', remember, true);
    return () => { cancelAnimationFrame(frame); observer.disconnect(); document.removeEventListener('scroll', remember, true); };
  }, [location.key, location.state, navigation]);
}
