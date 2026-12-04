import { useLayoutEffect, useRef, useState } from 'react';
import { useLocation, useNavigationType } from 'react-router-dom';

// A history visit adopts its own authorized response until the operator edits the field.
// Only navigation started by this list may carry an edit across entries.
export function useListKeyword(keyword: string | undefined, unavailable: boolean) {
  const route = useLocation(),
    navigation = useNavigationType();
  const [draft, setDraft] = useState<string>();
  const lastApplied = useRef<{ entry: string; value: string } | undefined>(undefined);
  useLayoutEffect(() => {
    if (unavailable || lastApplied.current?.entry !== route.key) lastApplied.current = undefined;
    if (!unavailable && keyword !== undefined) lastApplied.current = { entry: route.key, value: keyword };
  }, [route.key, keyword, unavailable]);
  const latest = useRef<string | undefined>(undefined);
  const next = useRef<{ search: string; draft?: string } | undefined>(undefined);
  function edit(value?: string) {
    latest.current = value;
    setDraft(value);
  }
  useLayoutEffect(() => {
    const transfer = next.current;
    next.current = undefined;
    edit(navigation !== 'POP' && transfer?.search === route.search ? transfer.draft : undefined);
  }, [route.key, route.search, navigation]);
  useLayoutEffect(() => {
    if (unavailable) edit(undefined);
  }, [unavailable]);
  function carry(params: URLSearchParams, submitted?: string) {
    const query = params.toString();
    const value = latest.current;
    next.current = {
      search: query ? '?' + query : '',
      draft: value?.trim() === submitted ? undefined : value,
    };
  }
  const applied =
    keyword ?? (!unavailable && lastApplied.current?.entry === route.key ? lastApplied.current.value : '');
  return { text: draft ?? applied, edited: draft !== undefined, edit, carry };
}
