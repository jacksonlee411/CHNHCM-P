import type { Models } from '@chnhcm/api-client';

type Rights = Models['RegularWorkspace']['capabilities'];
type Result = { status?: number; code?: string; data?: unknown };

// The current GET can require a choice without supplying an assessment.
// Neither the history list nor a generic conflict grants permission to edit.
export function currentTaxAccess(current: boolean, rights: Rights | undefined, view: Result) {
  const readable = current && rights?.['tax.read']?.allowed === true;
  const selection = readable && view.status === 409 && view.code === 'M11_ASSESSMENT_SELECTION';
  const evaluate = readable && rights?.['tax.evaluate']?.allowed === true &&
    (selection || (view.status === undefined && !!view.data));
  return { selection, evaluate };
}

type Legacy = Models['TaxAssessment'] | Models['ContributionObligation'];
const id = (value: unknown) => typeof value === 'string' &&
  /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(value);

// The service checks both assignments and the record's person in one read.
// A specific original must still belong to the requested assignment.
export function matchesLegacyAssessment(taxes: boolean, record: Legacy, scope: {
  assignmentId: string; month: string; revision?: string;
}) {
  if (!record || typeof record !== 'object' || !id(record.personId) || !id(record.assignmentId) ||
      !id(record.revision) || !id(scope.assignmentId) || record.month !== scope.month ||
      !Number.isSafeInteger(record.amountCents)) return false;
  if (scope.revision !== undefined &&
      (scope.revision !== record.revision || scope.assignmentId !== record.assignmentId)) return false;
  return taxes ? 'grossCents' in record && !('employerCents' in record) && Number.isSafeInteger(record.grossCents)
    : 'employerCents' in record && !('grossCents' in record) && Number.isSafeInteger(record.employerCents);
}

// This exception only displays an independently authorized legacy record.
// It never enables a command or treats an unavailable response as an empty month.
export function legacyReadOnly(taxes: boolean, record: Legacy | null | undefined, workspace: {
  status?: number; code?: string; data?: Models['RegularWorkspace'];
}) {
  if (!record) return false;
  if (workspace.status !== undefined) return taxes
    ? workspace.status === 403 && workspace.code === 'M11_ACCESS'
    : workspace.status === 404 && workspace.code === 'CONTRIBUTION_UNAVAILABLE';
  const rights = workspace.data?.capabilities;
  const domain = taxes ? 'tax' : 'contribution';
  return rights?.[domain + '.setup.read']?.allowed === true && rights[domain + '.read']?.allowed === false;
}
