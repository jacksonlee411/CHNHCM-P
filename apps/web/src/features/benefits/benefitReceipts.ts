import { api, unwrap } from '@chnhcm/api-client';

export type Scope = { owner: string; csrf: string; personId: string; enrollmentId?: string };
type Action =
  | { operation: 'enroll' | 'correct_enrollment' | 'delete_enrollment' }
  | { operation: 'confirm_cost' | 'correct_cost' | 'withdraw_cost'; assignmentId: string; month: string };
export type Reference = Action & { requestId: string };
export type Result = { id: string; revision: string };
export type Send = (requestId: string) => Promise<Result>;

export function slot({ owner, personId, enrollmentId }: Scope) {
  return ['benefits', owner, personId, enrollmentId ?? 'participation'].join('/');
}

const id = (s: unknown) => typeof s === 'string' && /^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/.test(s);
export function pendingFor(scope: Scope): Reference | undefined {
  const stored = localStorage.getItem(slot(scope));
  if (stored === null) return;
  const ref = JSON.parse(stored);
  if (id(ref?.requestId)) {
    if (
      scope.enrollmentId &&
      id(ref.assignmentId) &&
      /^\d{4}-(0[1-9]|1[0-2])$/.test(ref.month) &&
      ['confirm_cost', 'correct_cost', 'withdraw_cost'].includes(ref.operation)
    )
      return ref;
    if (
      !scope.enrollmentId &&
      !('assignmentId' in ref) &&
      ['enroll', 'correct_enrollment', 'delete_enrollment'].includes(ref.operation)
    )
      return ref;
  }
  throw new Error('申请引用异常，请先恢复原申请。');
}

// Only the key and the route to the receipt survive navigation. Never persist
// a credential, amount, search term or other part of the replayable request.
export async function changePending(scope: Scope, ref: Reference, take: boolean, current: () => boolean) {
  const key = slot(scope);
  return navigator.locks.request(key, () => {
    if (!current()) return false;
    const old = pendingFor(scope);
    if (take && !old) localStorage.setItem(key, JSON.stringify(ref));
    else if (!take && old?.requestId === ref.requestId && old.operation === ref.operation)
      localStorage.removeItem(key);
    else return false;
    return true;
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

// A malformed success cannot retire the pending reference.
export function checked(
  scope: Scope,
  ref: Reference,
  value: unknown,
  resolving = false,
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
            id(row.optionId);
      if (matches) return { id: row.id as string, revision: row.revision as string };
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
