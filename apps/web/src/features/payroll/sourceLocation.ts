import type { SourceRef } from './sourceRequests';

export function sourceLocation(query: URLSearchParams, proof = false) {
  const keys = ['id', 'revision', 'businessAt', 'history', 'page'];
  if (proof) keys.push('enrollment', 'enrollmentVersion');
  const registration = query.get('enrollment'), version = query.get('enrollmentVersion');
  const id = query.get('id'), revision = query.get('revision'), businessAt = query.get('businessAt');
  const page = query.get('page') ?? '1';
  const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i;
  const invalid = Array.from(query.keys()).some(key => !keys.includes(key) || query.getAll(key).length !== 1)
    || ((registration !== null || version !== null) && (!registration || !version || !uuid.test(registration) || !uuid.test(version)))
    || !/^[1-9]\d*$/.test(page) || !Number.isSafeInteger(Number(page))
    || (businessAt !== null && !/^\d{4}-\d{2}-\d{2}$/.test(businessAt))
    || (query.has('history') && query.get('history') !== '1')
    || ((id !== null || revision !== null) && (!id || !revision || !uuid.test(id) || !uuid.test(revision)));
  const ref: SourceRef | undefined = !invalid && id && revision ? { id, revision } : undefined;
  const list = new URLSearchParams(query);
  list.delete('id');
  list.delete('revision');
  return {
    enrollment: !invalid && registration && version ? { id: registration, revision: version } : undefined,
    invalid, ref, page: Number(page), history: query.has('history'), businessAt,
    list: invalid ? new URLSearchParams() : list,
    original(row: SourceRef) {
      const next = new URLSearchParams(list);
      next.set('id', row.id);
      next.set('revision', row.revision);
      return '?' + next;
    },
  };
}

// Never restore a delayed request's focus after the operator moved elsewhere.
export function waitForFocus() {
  let waiting = true;
  const stop = () => { waiting = false; };
  const events = ['keydown', 'pointerdown', 'wheel', 'focusin', 'input'];
  for (const event of events) window.addEventListener(event, stop, true);
  return {
    focus(target: HTMLElement | null, before?: () => void) {
      if (!waiting || !target) return;
      waiting = false;
      before?.();
      target.focus({ preventScroll: true });
      target.scrollIntoView({ block: 'nearest' });
    },
    release() { for (const event of events) window.removeEventListener(event, stop, true); },
  };
}
