import type { Models } from '@chnhcm/api-client';

export type PaymentReference = {
  commandId: string; resultId: string; action: string; requestId?: string; lineId?: string; conflict?: true;
};
const commands = ['prepare', 'unknown', 'query', 'accepted', 'credit'];
const id = (value?: string) => typeof value === 'string' &&
  /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(value);

export function paymentReference(resultId: string, commandId: string, command: Models['BankCommand']): PaymentReference {
  const { action, requestId, lineId } = command;
  if (!id(resultId) || !id(commandId) || !commands.includes(action) ||
      (action === 'prepare' ? requestId !== undefined : !id(requestId)) ||
      (action === 'credit' ? !id(lineId) : lineId !== undefined))
    throw Error('无法核对原付款请求与付款行。');
  return { resultId, commandId, action, requestId, lineId };
}

export function paymentRecorded(ref: PaymentReference, result: Models['PaymentAttempt']) {
  return result.resultId === ref.resultId && id(result.id) &&
    (!ref.requestId || ref.requestId === result.id) &&
    (!ref.lineId || (Array.isArray(result.lines) && result.lines.filter(row => row.id === ref.lineId).length === 1));
}

export function storedPayment(resultId: string, raw: string) {
  const parsed = JSON.parse(raw);
  if (parsed.resultId !== resultId) throw Error('原付款结果不一致。');
  const ref = paymentReference(resultId, parsed.commandId, parsed);
  if (parsed.conflict === true) ref.conflict = true;
  return ref;
}
