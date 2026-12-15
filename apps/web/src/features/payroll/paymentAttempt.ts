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
  if (Object.keys(parsed).some(k => !(Object.hasOwn(ref, k) || k === 'conflict')) ||
      (parsed.conflict !== undefined && parsed.conflict !== true)) throw Error('无法核对原付款命令。');
  if (parsed.conflict === true) ref.conflict = true;
  return ref;
}

// Only matched, original identifiers prove a recorded command. A receipt
// contains neither the submitted amount nor the bank's current observation.
export function matchesPaymentReceipt(ref: PaymentReference, receipt: Models['PaymentCommandReceipt']) {
  return !ref.conflict && receipt?.commandId === ref.commandId && receipt.resultId === ref.resultId &&
    id(receipt.requestId) && (!ref.requestId || receipt.requestId === ref.requestId) &&
    receipt.lineId === ref.lineId;
}

export function matchesPaymentTarget(ref: PaymentReference, desk: Models['BankHistory'], periodId: string, month: string) {
  return !ref.conflict && desk?.resultId === ref.resultId && desk.periodId === periodId && desk.month === month &&
    Array.isArray(desk.records) && (ref.action === 'prepare' ? !desk.records.length :
      desk.records.length === 1 && paymentRecorded(ref, desk.records[0]));
}

export function paymentDisposition(error: { status: number; code: string }, retry: boolean) {
  if (error.code === 'COMMAND_REUSE') return 'conflict';
  if (error.status === 409 && error.code === 'M14_PAYMENT') return retry ? 'unknown' : 'rejected';
  if (!retry && error.code !== 'SERVICE_ERROR' && [400, 401, 403, 404, 422].includes(error.status))
    return 'rejected';
  return 'unknown';
}
