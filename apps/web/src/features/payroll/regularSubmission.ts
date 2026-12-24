import type { Models } from '@chnhcm/api-client';
import {
  SubmissionError, SubmissionFlow, ownedReference, submissionChannel,
  type Outcome, type Owner, type Pending,
} from '../../shared/dated/submission.ts';
import { receiptMatches, type PayDomain, type ReceiptTarget } from './regularReceipt.ts';

type Receipt = Models['CommandReceipt'];
type Accepted = Outcome & { outcome: 'accepted'; receipt: Receipt };

type Ports<C> = {
  domain: PayDomain;
  owner: Owner;
  target: ReceiptTarget;
  current: () => () => boolean;
  changed: () => void;
  send: (command: C, id: string) => Promise<Receipt>;
  lookup: (id: string, selected?: () => boolean) => Promise<Receipt>;
  definitive: (reason: unknown) => boolean;
  matchesAttempt?: (receipt: Receipt) => boolean;
  recovered?: (receipt: Receipt) => void;
};

// Only identities are persisted. Isolate unrelated domains, operations and
// users without including a person's business identifiers or the draft.
export function regularChannel(
  domain: PayDomain,
  owner: Owner,
  { kind, action, separateScope }: ReceiptTarget,
  platform?: Parameters<typeof submissionChannel>[2],
) {
  const identity = JSON.stringify(['regular-pay', domain, kind, action, owner.instanceId, owner.subjectId]);
  const scope = separateScope ? identity + '/bonus/' + separateScope : identity;
  return submissionChannel<string, Accepted>(scope, scope, platform);
}

export function regularSubmission<C>(
  ports: Ports<C>,
  channel = regularChannel(ports.domain, ports.owner, ports.target),
) {
  const { domain, owner, target, current, changed } = ports;
  const checked = (id: string, receipt: Receipt, expected: ReceiptTarget): Accepted => {
    if (!receiptMatches(domain, id, receipt, expected) || (expected === target && ports.matchesAttempt?.(receipt) === false)) throw new SubmissionError('无法核对原请求和保存结果');
    return { submissionId: id, outcome: 'accepted', receipt };
  };
  const lookup = async (reference: Pending, expected: ReceiptTarget, selected?: () => boolean) => {
    if (!ownedReference(reference, owner)) throw new SubmissionError('请按原身份查看保存结果');
    return checked(reference.submissionId, await ports.lookup(reference.submissionId, selected), expected);
  };
  const flow = new SubmissionFlow<C, Accepted, Accepted>({
    owner, channel, current, changed, uuid: () => crypto.randomUUID(),
    send: async (command, id) => checked(id, await ports.send(command, id), target),
    unwrap: accepted => accepted,
    definitive: ports.definitive,
    resolve: reference => lookup(reference, target),
  });

  // On a fresh visit the previous payload and target are deliberately gone.
  // Do not use a recovered receipt to change the user's current selection.
  async function check(reference: Pending, selected = () => true) {
    if (!ownedReference(reference, owner) || !channel.has(reference) || !channel.lock(reference)) return;
    try {
      const same = current();
      const own = reference.submissionId === flow.submittedId;
      const result = await lookup(reference, own ? target : { action: target.action, kind: target.kind }, selected);
      if (!same() || !selected() || !channel.has(reference)) return;
      channel.forget(reference);
      if (own) flow.resolved(reference, result);
      return result.receipt;
    } finally {
      channel.unlock(reference);
    }
  }

  const unsubscribe = channel.subscribe(({ reference, result }) => {
    if (receiptMatches(domain, reference.submissionId, result.receipt, target) &&
        ports.matchesAttempt?.(result.receipt) !== false && flow.resolved(reference, result)) {
      ports.recovered?.(result.receipt);
      return true;
    }
  }, reference => {
    if (ownedReference(reference, owner) && flow.submittedId === reference.submissionId) flow.clearPayload();
  });
  return { flow, channel, check, unsubscribe };
}
