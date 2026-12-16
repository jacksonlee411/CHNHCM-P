import type { Models } from '@chnhcm/api-client';

import { insurance } from './sourceFields.ts';

// Verify the wire identities and the order supplied with the original.
// The authority decides amounts, validity, rights and which adoptions belong.
function readableEvents(item: Item, events: NonNullable<Models['ContributionDetail']['payrollCollections']>) {
  const id = (value: string) => typeof value === 'string' &&
    /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(value);
  const seen = new Set<string>();
  return Array.isArray(events) && events.every((event, i) => {
    if (!event || !id(event.eventId) || seen.has(event.eventId) || !id(event.assessmentRevision) ||
        event.previousEventId !== events[i - 1]?.eventId ||
        !['valid', 'invalid'].includes(event.status) || typeof event.reversal !== 'boolean' ||
        !Number.isSafeInteger(event.deltaCents) || !Number.isSafeInteger(event.monthCents) ||
        !Array.isArray(event.lines) || event.lines.length !== 5) return false;
    seen.add(event.eventId);
    const rows = new Set<string>();
    const kinds = new Set<string>();
    return event.lines.every(line => {
      if (!line || !id(line.obligationId) || rows.has(line.obligationId) || !id(line.revision) || !id(line.assignmentId) ||
          kinds.has(line.kind) || !Object.hasOwn(insurance, line.kind) || typeof line.carried !== 'boolean' ||
          !Number.isSafeInteger(line.deltaCents) || !Number.isSafeInteger(line.monthCents) ||
          (line.allocationId !== undefined && !id(line.allocationId)) ||
          (line.originalAllocationId !== undefined && !id(line.originalAllocationId))) return false;
      kinds.add(line.kind);
      rows.add(line.obligationId);
      return true;
    }) && event.lines.some(line => line.kind === item.kind && line.obligationId === item.id);
  });
}

type Item = Models['ContributionItem'];
type View = Models['ContributionView'];
type Account = { accountId: string; personId: string; month: string };
export function checkAccount<T extends View | Models['ContributionDetail']>(view: T, selected: Account, original?: Pick<Item, 'id' | 'revision'>) {
  if (view.accountId !== selected.accountId || view.personId !== selected.personId || view.month !== selected.month ||
      (original && view.items?.length !== 1) ||
      ('payrollCollections' in view && (!original || !view.payrollCollections || !readableEvents(view.items[0], view.payrollCollections))) ||
      !Array.isArray(view.items) || view.items.some(item => !item.id || !item.assignmentId || !item.revision || item.accountId !== selected.accountId) ||
      (original && !view.items.some(item => item.id === original.id && item.revision === original.revision))) {
    throw Error('未能核对人员、账户、原月和参缴义务，请重新选择。');
  }
  return view;
}
