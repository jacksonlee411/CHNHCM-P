// Legacy endpoints have no separate command-receipt reader. Retain the
// idempotency key for an unresolved command, never the submitted field values.
// A failed refresh (or an unrelated operation) cannot settle that command.
export class SettlementKeys {
  private active = new Map<string, string>();

  async identify(signature: string) {
    const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(signature));
    const fingerprint = Array.from(new Uint8Array(bytes)).join('.');
    const previous = this.active.get(fingerprint);
    const key = previous ?? crypto.randomUUID();
    this.active.set(fingerprint, key);
    return { key, retry: !!previous, settle: () => {
      if (this.active.get(fingerprint) === key) this.active.delete(fingerprint);
    } };
  }
}
