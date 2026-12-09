import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError, sessionGuard } from '@chnhcm/api-client';

export function message(e: unknown) {
  return e instanceof Error ? e.message : '读取失败，请重试';
}
export function useRead<T>(
  key: string | undefined,
  read: () => Promise<T>,
  mode: 'retain' | 'fresh' | 'preserve-on-unavailable' = 'retain',
) {
  const [epoch, setEpoch] = useState(0);
  const refresh = useCallback(() => setEpoch((i) => i + 1), []);
  const identity = JSON.stringify([key, epoch]);
  const resultKey = mode === 'fresh' ? identity : key;
  const [result, set] = useState<{ key: string; data?: T; error?: string; status?: number; code?: string; field?: string }>();
  const [previousKey, setPreviousKey] = useState(key);
  if (mode === 'fresh' && previousKey !== key) {
    // Forget the completed visit even when the next request is still pending
    // and the user navigates back to the same URL before it resolves.
    setPreviousKey(key);
    set(undefined);
  }
  const generation = useRef(0);
  const invalidate = useCallback(() => {
    generation.current++;
    set(undefined);
    refresh();
  }, [refresh]);
  useEffect(() => {
    if (key === undefined || resultKey === undefined) {
      set(undefined);
      return;
    }
    let active = true;
    const current = sessionGuard(),
      issued = generation.current;
    read()
      .then((data) => {
        if (active && issued === generation.current && current()) set({ key: resultKey, data });
      })
      .catch((e) => {
        if (active && issued === generation.current && current())
          set(previous => ({
            key: resultKey,
            ...(mode === 'preserve-on-unavailable' && previous?.key === resultKey && e instanceof ApiError && e.status >= 500 && {data:previous.data}),
            error: message(e),
            ...(e instanceof ApiError && { status: e.status, code: e.code, field: e.field }),
          }));
      });
    return () => {
      active = false;
    };
  }, [identity, resultKey]);
  useEffect(() => {
    const visible = () => {
      if (document.visibilityState === 'visible') refresh();
    };
    window.addEventListener('focus', refresh);
    window.addEventListener('pageshow', refresh);
    document.addEventListener('visibilitychange', visible);
    return () => {
      window.removeEventListener('focus', refresh);
      window.removeEventListener('pageshow', refresh);
      document.removeEventListener('visibilitychange', visible);
    };
  }, [refresh]);
  return { ...(key !== undefined && result?.key === resultKey ? result : {}), refresh, invalidate };
}
