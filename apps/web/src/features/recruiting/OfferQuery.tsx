import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { Alert, Button } from '@mui/material';
import { useLocation, useNavigate } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { personnelReturn } from '../hire/jobLinks';

export const offerPath = '/recruiting/offers';
export const issueOfferQuery = (csrf: string, keyword: string, person?: string) =>
  api
    .POST('/api/v1/recruiting/offers/queries', {
      params: { header: { 'X-CSRF-Token': csrf } },
      body: { keyword, person },
    })
    .then(unwrap);

function legacyQuery(path: string, search: string) {
  if (path !== offerPath && !path.startsWith(offerPath + '/')) return;
  const params = new URLSearchParams(search);
  let keyword = params.get('q');
  let changed = keyword !== null;
  params.delete('q');
  for (const key of ['back', 'returnTo']) {
    const target = params.get(key);
    if (!target) continue;
    if (target === offerPath || target.startsWith(offerPath + '?')) {
      const list = new URL(target, location.origin).searchParams;
      keyword ??= list.get('q');
      for (const name of ['ref', 'person', 'page', 'size', 'selected']) {
        if (!params.has(name) && list.has(name)) params.set(name, list.get(name)!);
      }
      params.delete(key);
      changed = true;
    } else {
      const safe = key === 'returnTo' ? personnelReturn(target) : undefined;
      if (safe !== target) {
        if (safe) params.set(key, safe);
        else params.delete(key);
        changed = true;
      }
    }
  }
  if (changed) {
    if (path !== offerPath && !path.endsWith('/new') && !params.has('selected'))
      params.set('selected', path.slice(offerPath.length + 1));
    return { params, keyword: params.has('ref') ? '' : keyword?.trim() || '' };
  }
}

function removeOldPositions() {
  try {
    for (const key of Object.keys(sessionStorage)) {
      if (!key.startsWith('["offer-list",')) continue;
      const parts: unknown = JSON.parse(key);
      if (Array.isArray(parts) && parts.length === 4) sessionStorage.removeItem(key);
    }
  } catch {
    /* Navigation also works when browser storage is unavailable. */
  }
}

// Replace each visited legacy entry before rendering its links or issuing a search.
// The word stays in this mounted tab. Only a random pending marker enters history.
export function useLegacyOfferQuery(session: Models['Principal'] | null) {
  const route = useLocation(),
    navigate = useNavigate();
  const legacy = useMemo(() => legacyQuery(route.pathname, route.search), [route.pathname, route.search]);
  const pending = useRef<{ id: string; word: string; csrf?: string } | undefined>(undefined);
  const marker: string | undefined = route.state?.offerQueryPending;
  const [failure, setFailure] = useState('');
  const [attempt, setAttempt] = useState(0);
  useLayoutEffect(removeOldPositions, []);
  useEffect(() => {
    if (!legacy) {
      if (pending.current?.id !== marker) pending.current = undefined;
      return;
    }
    const id = legacy.keyword ? crypto.randomUUID() : undefined;
    pending.current = id ? { id, word: legacy.keyword } : undefined;
    setFailure('');
    navigate(
      { pathname: route.pathname, search: legacy.params.toString(), hash: route.hash },
      {
        replace: true,
        state: { ...route.state, offerQueryPending: id },
      },
    );
  }, [legacy, marker, navigate, route.key, route.pathname, route.hash, route.state]);
  const csrf = session?.csrf;
  useEffect(() => {
    const search = pending.current;
    if (!marker || !search || search.id !== marker) return;
    if (search.csrf && csrf !== search.csrf) {
      pending.current = undefined;
      setFailure('原查询会话已结束，请重新查询');
      return;
    }
    if (!csrf) return;
    search.csrf = csrf;
    let active = true;
    const current = sessionGuard(),
      params = new URLSearchParams(route.search);
    const restore = async () => {
      if (!active) return;
      try {
        const { ref } = await issueOfferQuery(csrf, search.word, params.get('person') || undefined);
        if (!active || !current()) return;
        params.set('ref', ref);
        navigate(
          { pathname: route.pathname, search: params.toString(), hash: route.hash },
          {
            replace: true,
            state: { ...route.state, offerQueryPending: undefined },
          },
        );
      } catch (e) {
        if (!active || !current()) return;
        if (e instanceof ApiError && [400, 401, 403].includes(e.status)) pending.current = undefined;
        setFailure(e instanceof Error ? e.message : '录用查询暂时不可用');
      }
    };
    queueMicrotask(restore);
    return () => {
      active = false;
    };
  }, [marker, csrf, attempt, navigate, route.key, route.pathname, route.search, route.hash, route.state]);
  if (!legacy && !marker) return null;
  if (!legacy && (failure || !pending.current)) {
    return (
      <Alert
        severity="error"
        action={
          <>
            {pending.current && (
              <Button
                onClick={() => {
                  setFailure('');
                  setAttempt((n) => n + 1);
                }}
              >
                重试
              </Button>
            )}
            <Button
              onClick={() => {
                const person = new URLSearchParams(route.search).get('person');
                navigate(
                  { pathname: offerPath, search: person ? new URLSearchParams({ person }).toString() : '' },
                  { replace: true },
                );
              }}
            >
              重新查询
            </Button>
          </>
        }
      >
        {failure || '原查询条件已失效，请重新查询'}
      </Alert>
    );
  }
  return <span role="status">正在恢复录用查询…</span>;
}
