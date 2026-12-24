import type { Models } from '@chnhcm/api-client';

export type PayDomain = 'payroll' | 'tax' | 'contribution';
type Receipt = Models['CommandReceipt'];
type Original = Models['RegularOriginal'];
type Attribution = Pick<Receipt, 'accountId' | 'assignmentId' | 'personId' | 'month' |
  'periodId' | 'payerId' | 'proposalId' | 'proposalRevision' | 'resultId'>;

// These pairs describe the wire contract only. Every lookup, including a
// replay, must be authorized by the owning service.
const maintenance = ['create', 'correct', 'delete'];
const actions: Record<PayDomain, Record<string, string[]>> = {
  payroll: {
    balanceDefinition: maintenance,
    openingBalance: ['opening', 'correct'],
    proposal: ['create'],
    candidate: ['prepare', 'cancel'],
    result: ['confirm', 'reverse'],
  },
  tax: {
    registration: maintenance,
    policy: maintenance,
    identity: maintenance,
    deduction: maintenance,
    opening: maintenance,
    assessment: ['evaluate'],
    recognition: ['recognize'],
  },
  contribution: {
    account: maintenance,
    policy: maintenance,
    enrollment: maintenance,
    proof: maintenance,
    assessment: ['determine', 'reassess'],
  },
};

export type ReceiptTarget = Attribution & {
  separateScope?: string;
  action: string;
  kind: string;
  id?: string;
  revision?: string;
};

const nonEmpty = (v: unknown): v is string => typeof v === 'string' && !!v.trim() && v === v.trim();
export function receiptMatches(
  domain: PayDomain,
  requestId: string,
  receipt: Receipt,
  expected?: ReceiptTarget,
): boolean {
  const source = receipt?.original;
  if (!nonEmpty(requestId) || receipt?.requestId !== requestId || !nonEmpty(source?.id) ||
      !nonEmpty(source?.revision) || !nonEmpty(source?.kind) || !Object.hasOwn(actions[domain], source.kind) ||
      !actions[domain][source.kind].includes(receipt.action)) return false;
  if (domain === 'payroll' && ['openingBalance', 'candidate', 'result'].includes(source.kind)
    && source.id !== source.revision) return false;
  if (source.kind === 'assessment' && (domain === 'tax' ? source.id !== source.revision :
      receipt.assignmentId != null && receipt.assignmentId !== source.id)) return false;
  if (!expected) return true;
  if (source.kind !== expected.kind || receipt.action !== expected.action) return false;
  for (const key of ['id', 'revision'] as const) {
    if (expected[key] != null && source[key] !== expected[key]) return false;
  }
  // Optional attribution is field-projected. An omitted field cannot be
  // inferred or copied to the response. The original is read independently.
  for (const key of ['accountId', 'assignmentId', 'personId', 'month',
    'periodId', 'payerId', 'proposalId', 'proposalRevision', 'resultId'] as const) {
    if (receipt[key] !== undefined && (!nonEmpty(receipt[key]) ||
        (expected[key] !== undefined && receipt[key] !== expected[key]))) return false;
  }
  return true;
}

export function matchesOriginal(reference: Original, original: Original) {
  return ['kind', 'id', 'revision'].every(key => {
    const field = key as keyof Original;
    return nonEmpty(reference[field]) && reference[field] === original[field];
  });
}

export type RecognitionTarget = { id: string; revision: string; resultId?: string; memberId?: string; commitmentId?: string };
export function matchesRecognition(row: Models['TaxCommitment'], expected: RecognitionTarget) {
  return !!row.memberId && !!row.commitmentId && !!row.resultId && !!expected.id && !!expected.revision &&
    row.recognitionId === expected.id && row.revision === expected.revision &&
    (!expected.memberId || row.memberId === expected.memberId) &&
    (!expected.commitmentId || row.commitmentId === expected.commitmentId) &&
    (!expected.resultId || row.resultId === expected.resultId) &&
    (!row.recognitionPreview || row.recognitionPreview.memberId === row.memberId);
}
