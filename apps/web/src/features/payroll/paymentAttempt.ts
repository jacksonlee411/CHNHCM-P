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

type PaymentTarget = Pick<PaymentReference, 'resultId' | 'requestId' | 'lineId'>;

export function paymentRecorded(ref: PaymentTarget, result: Models['PaymentAttempt']) {
  return result.resultId === ref.resultId && id(result.id) &&
    (!ref.requestId || ref.requestId === result.id) &&
    (!ref.lineId || (Array.isArray(result.lines) && result.lines.filter(row => row.id === ref.lineId).length === 1));
}

export function storedPayment(resultId: string, raw: string) {
  const parsed = JSON.parse(raw);
  if (parsed.resultId !== resultId) throw Error('原付款结果不一致。');
  const ref = paymentReference(resultId, parsed.commandId, parsed);
  if (Object.keys(parsed).some(k => !(Object.hasOwn(ref, k) || k === 'conflict')) ||
      (parsed.conflict !== undefined && typeof parsed.conflict !== 'boolean')) throw Error('无法核对原付款命令。');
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

// Reserve the ability to match a receipt before any POST. Withdrawing it
// must still work at full storage quota. A missing marker on a new record
// always means conflict, including when another tab is reopening the page.
export class PaymentStore {
  readonly marker: string;
  readonly key: string;
  readonly resultId: string;
  constructor(key: string, resultId: string) {
    this.key = key;
    this.resultId = resultId;
    this.marker = key + ':matching';
  }
  private reservation(ref: PaymentReference) {
    return JSON.stringify({ pendingId: ref.commandId, lineId: ref.lineId });
  }
  resolved(value: string | null): PaymentTarget | undefined {
    if (!value) return;
    try {
      const { requestId, lineId } = JSON.parse(value);
      if (id(requestId) && (lineId === undefined || id(lineId))) return { resultId: this.resultId, requestId, lineId };
    } catch { /* Previous marker values contained only the command ID. */ }
  }
  read() {
    const raw = localStorage.getItem(this.key);
    if (raw === null) return;
    const ref = storedPayment(this.resultId, raw);
    // Older records only set conflict when known. Keep those explicit holds.
    if (JSON.parse(raw).conflict === false && localStorage.getItem(this.marker) !== this.reservation(ref))
      ref.conflict = true;
    return ref;
  }
  matches(ref?: PaymentReference) {
    return JSON.stringify(this.read()) === JSON.stringify(ref);
  }
  save(ref: PaymentReference) {
    if (this.read()) throw Error('请先核对上次付款。');
    localStorage.setItem(this.marker, this.reservation(ref));
    try {
      localStorage.setItem(this.key, JSON.stringify({ ...ref, conflict: false }));
      if (!this.matches(ref)) throw Error('无法保留原命令号。');
    } catch (error) {
      localStorage.removeItem(this.marker);
      throw error;
    }
  }
  conflict(ref: PaymentReference) {
    if (!this.matches(ref) || ref.conflict) return;
    localStorage.removeItem(this.marker);
    // A pre-upgrade record has no marker and cannot be resubmitted.
    if (!this.read()?.conflict) localStorage.setItem(this.key, JSON.stringify({ ...ref, conflict: true }));
  }
  remove(ref: PaymentReference, requestId?: string) {
    if (ref.conflict || !this.matches(ref)) throw Error('无法核对本次付款。');
    // Replace the reservation with an equally sized original locator. Other
    // tabs receive this event before the pending reference is removed.
    if (requestId) localStorage.setItem(this.marker, JSON.stringify({ requestId, lineId: ref.lineId }));
    localStorage.removeItem(this.key);
    localStorage.removeItem(this.marker);
  }
}
