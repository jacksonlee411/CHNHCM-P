import type { Models } from '@chnhcm/api-client';
import type { Source, SourceRef } from './sourceRequests';
import { readSource } from './sourceRequests';

type Principal = Models['Principal'];
type Visit = { index: number; queries: Map<string, string>; row?: string; enrollment?: SourceRef };
const trips = new WeakMap<Principal, Map<string, Visit>>();

export function enrollmentVisit(session: Principal, key?: string) {
  return key ? trips.get(session)?.get(key) : undefined;
}

export function rememberEnrollment(session: Principal, key: string, visit: Visit) {
  const entries = trips.get(session) ?? new Map<string, Visit>();
  entries.set(key, visit);
  if (entries.size > 16) entries.delete(entries.keys().next().value!);
  trips.set(session, entries);
}

export function clearEnrollments(session: Principal) {
  trips.get(session)?.forEach(point => point.queries.clear());
  trips.delete(session);
}

export async function enrollmentParty(ref: SourceRef, passive: boolean) {
  const record = await readSource('enrollments', ref, passive || undefined);
  const data = 'enrollment' in record && record.enrollment;
  if (!data || !data.accountId || !data.personId) throw Error('无法核对原参缴登记。');
  return { accountId: data.accountId, personId: data.personId };
}

export function belongsToEnrollment(row: Source, ref: SourceRef) {
  return 'proof' in row && row.proof?.enrollmentId === ref.id && row.proof.enrollmentVersion === ref.revision;
}
