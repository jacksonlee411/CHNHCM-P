import { api, unwrap } from '@chnhcm/api-client';

export type Scope = { owner: string; csrf: string; personId: string; enrollmentId?: string };
type Action =
  | { operation: 'enroll' | 'correct_enrollment' | 'delete_enrollment' }
  | { operation: 'confirm_cost' | 'correct_cost' | 'withdraw_cost'; assignmentId: string; month: string };
export type Reference = Action & { requestId: string };
export type Result = { id: string; revision: string };
// Kept only by the page sending the command. Never part of a stored reference.
export type Expected = { id?: string; previous?: string; optionId?: string } | { original: Result };
export type Send = (requestId: string) => Promise<Result>;

export function slot({ owner, personId, enrollmentId }: Scope) {
  return ['benefits', owner, personId, enrollmentId ?? 'participation'].join('/');
}

const id = (s: unknown) => typeof s === 'string' && /^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/.test(s);
function reference(cost: boolean, value: unknown): Reference {
  const ref = value as Reference;
  if (id(ref?.requestId)) {
    const { requestId, operation } = ref;
    if (
      !cost &&
      !('assignmentId' in ref) &&
      (operation === 'enroll' || operation === 'correct_enrollment' || operation === 'delete_enrollment')
    )
      return { requestId, operation };
    if (
      cost &&
      'assignmentId' in ref &&
      id(ref.assignmentId) &&
      /^\d{4}-(0[1-9]|1[0-2])$/.test(ref.month) &&
      (operation === 'confirm_cost' || operation === 'correct_cost' || operation === 'withdraw_cost')
    )
      return { requestId, operation, assignmentId: ref.assignmentId, month: ref.month };
  }
  throw new Error('申请引用异常，请先恢复原申请。');
}

export function matches(active: Reference | undefined, ref: Reference) {
  return (
    active?.requestId === ref.requestId &&
    active.operation === ref.operation &&
    (!('assignmentId' in ref) ||
      ('assignmentId' in active && active.assignmentId === ref.assignmentId && active.month === ref.month))
  );
}

const store = 'pending';
function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('chnhcm-benefits', 1);
    let blocked = false;
    const imported = new Map<string, string>();
    request.onblocked = () => {
      blocked = true;
      reject(new Error('待确认申请存储不可用'));
    };
    request.onerror = () => reject(request.error);
    request.onupgradeneeded = () => {
      // Import the old isolated build's references once. Never decide a new
      // claim from a tab's localStorage cache, or copy a replayable payload.
      const entries = request.result.createObjectStore(store);
      for (const key of Object.keys(localStorage)) {
        const parts = key.split('/');
        if (parts.length !== 5 || parts[0] !== 'benefits') continue;
        const raw = localStorage.getItem(key);
        if (raw === null) continue;
        let ref: Reference;
        try {
          ref = reference(parts[4] !== 'participation', JSON.parse(raw));
        } catch {
          // A corrupt legacy entry must not look like an empty slot.
          entries.add(null, key);
          continue;
        }
        entries.add(ref, key);
        imported.set(key, raw);
      }
    };
    request.onsuccess = () => {
      const db = request.result;
      if (blocked) return db.close();
      for (const [key, raw] of imported) {
        try {
          if (localStorage.getItem(key) === raw) localStorage.removeItem(key);
        } catch {
          // Upgrade committed. Only the transactional store is read from now on.
        }
      }
      resolve(db);
    };
  });
}

type Change = { ref: Reference; take: boolean; current: () => boolean };
async function transaction(scope: Scope, change?: Change) {
  const key = slot(scope);
  const db = await open();
  try {
    return await new Promise<{ prior?: Reference; changed: boolean }>((resolve, reject) => {
      const tx = db.transaction(store, change ? 'readwrite' : 'readonly');
      const entries = tx.objectStore(store);
      const read = entries.getAll(key, 1);
      let prior: Reference | undefined;
      let changed = false;
      tx.onabort = () => reject(tx.error ?? new Error('待确认申请存储失败'));
      // A successful add request does not mean its transaction committed.
      tx.oncomplete = () => resolve({ prior, changed });
      read.onsuccess = () => {
        try {
          if (read.result.length) prior = reference(!!scope.enrollmentId, read.result[0]);
          if (!change?.current()) return;
          if (change.take && !prior) {
            entries.add(reference(!!scope.enrollmentId, change.ref), key);
            changed = true;
          } else if (!change.take && matches(prior, change.ref)) {
            entries.delete(key);
            changed = true;
          }
        } catch {
          tx.abort();
        }
      };
    });
  } finally {
    db.close();
  }
}

export async function pendingFor(scope: Scope) {
  return (await transaction(scope)).prior;
}

export function changePending(scope: Scope, ref: Reference, take: boolean, current: () => boolean) {
  return navigator.locks.request(slot(scope), async () => {
    if (!current()) return false;
    return (await transaction(scope, { ref, take, current })).changed;
  });
}

export function original(scope: Scope, ref: Reference, result: Result): Record<string, string> {
  const { id, revision } = result;
  if ('assignmentId' in ref) {
    return {
      view: 'cost',
      assignmentId: ref.assignmentId,
      enrollmentId: scope.enrollmentId!,
      month: ref.month,
      costId: id,
      revision,
    };
  }
  return { view: 'enrollment', personId: scope.personId, enrollmentId: id, revision };
}

function sameTarget(row: Record<string, unknown>, cost: boolean, expected?: Expected) {
  if (row.previous !== undefined && (!id(row.previous) || row.previous === row.revision)) return false;
  if (!expected) return true;
  if ('original' in expected)
    return row.id === expected.original.id && row.revision === expected.original.revision;
  if (!cost && row.optionId !== expected.optionId) return false;
  if (!expected.id) return row.previous === undefined;
  // A cost original may omit the preceding version under current permissions.
  return (
    row.id === expected.id &&
    row.revision !== expected.previous &&
    (row.previous === expected.previous || (cost && row.previous === undefined))
  );
}

// A malformed success cannot retire the pending reference.
export function checked(
  scope: Scope,
  ref: Reference,
  value: unknown,
  resolving = false,
  expected?: Expected,
): Result | { notApplied: true } {
  if (value && typeof value === 'object') {
    const row = value as Record<string, unknown>;
    if (resolving && row.notApplied === true && Object.keys(row).length === 1) return { notApplied: true };
    if (!('notApplied' in row) && id(row.id) && id(row.revision)) {
      const matches =
        'assignmentId' in ref
          ? row.assignmentId === ref.assignmentId &&
            row.month === ref.month &&
            row.enrollmentId === scope.enrollmentId &&
            row.status === (ref.operation === 'withdraw_cost' ? 'withdrawn' : 'confirmed')
          : row.personId === scope.personId &&
            row.deleted === (ref.operation === 'delete_enrollment') &&
            (ref.operation === 'enroll' ? row.previous === undefined : id(row.previous)) &&
            id(row.optionId);
      if (matches && sameTarget(row, 'assignmentId' in ref, expected))
        return { id: row.id as string, revision: row.revision as string };
    }
  }
  throw new Error('申请结果不完整，请查回。');
}

export async function lookup(
  scope: Scope,
  ref: Reference,
  resolve: boolean,
): Promise<Result | { notApplied: true }> {
  const header = { 'X-CSRF-Token': scope.csrf };
  if ('assignmentId' in ref) {
    const { assignmentId, operation, month, requestId } = ref;
    const path = { assignmentId, enrollmentId: scope.enrollmentId!, operation, requestId };
    const query = { month };
    return resolve
      ? unwrap(
          await api.POST(
            '/api/v1/benefits/assignments/{assignmentId}/enrollments/{enrollmentId}/cost/receipts/{operation}/{requestId}/resolve',
            { params: { path, query, header } },
          ),
        )
      : unwrap(
          await api.GET(
            '/api/v1/benefits/assignments/{assignmentId}/enrollments/{enrollmentId}/cost/receipts/{operation}/{requestId}',
            { params: { path, query } },
          ),
        );
  }
  const path = { personId: scope.personId, operation: ref.operation, requestId: ref.requestId };
  return resolve
    ? unwrap(
        await api.POST(
          '/api/v1/benefits/people/{personId}/enrollments/receipts/{operation}/{requestId}/resolve',
          { params: { path, header } },
        ),
      )
    : unwrap(
        await api.GET('/api/v1/benefits/people/{personId}/enrollments/receipts/{operation}/{requestId}', {
          params: { path },
        }),
      );
}
export type { Action };
