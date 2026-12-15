import { useLayoutEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { paymentRecorded, paymentReference, storedPayment, type PaymentReference } from './paymentAttempt';

type Command = Models['BankCommand'];
type Attempt = Models['PaymentAttempt'];
type State = { ref?: PaymentReference; unavailable?: boolean };
const unknown = '付款办理结果尚未确认，请保留原命令号，暂勿再次办理。';

// Scope the local exclusion to this principal and wage result. All business
// decisions, including authorization and idempotency, remain on the server.
export function usePaymentAttempt(owner: Models['Principal'], resultId: string, view: { key?: string; invalidate: () => void }) {
  const key = JSON.stringify(['payment-attempt', owner.instanceId, owner.subjectId, resultId]);
  const { invalidate } = view;
  const route = useLocation();
  const cycle = useRef(0);
  useLayoutEffect(() => { cycle.current++; }, [view.key, route.key]);
  const alive = useRef(false);
  function read(): State {
    if (!resultId) return {};
    try {
      const raw = localStorage.getItem(key);
      return raw === null ? {} : { ref: storedPayment(resultId, raw) };
    } catch { return { unavailable: true }; }
  }
  const [state, set] = useState(read);
  useLayoutEffect(() => {
    alive.current = true;
    function changed(event: StorageEvent) {
      if (!resultId || (event.key !== key && event.key !== null)) return;
      invalidate();
      set(read());
    }
    window.addEventListener('storage', changed);
    return () => {
      alive.current = false;
      window.removeEventListener('storage', changed);
    };
  }, [key, invalidate]);

  async function send(body: Command, commandId: string, post: () => Promise<Attempt>) {
    const same = sessionGuard();
    const origin = cycle.current;
    return navigator.locks.request(key, { ifAvailable: true }, async lock => {
      if (!lock || !alive.current || !same() || cycle.current !== origin) throw Error('请稍后重新核对本次付款。');
      const prior = read();
      if (prior.ref || prior.unavailable) {
        set(prior);
        throw Error(unknown);
      }
      // Cross-result returns have a distinct contract. Do not equate a
      // returned attempt's owning result with the target of this command.
      if (body.action === 'return') return post();
      const ref = paymentReference(resultId, commandId, body);
      const raw = JSON.stringify(ref);
      try {
        localStorage.setItem(key, raw);
        if (localStorage.getItem(key) !== raw) throw Error();
      } catch {
        set(read());
        throw Error('无法保留原命令号，付款未提交。');
      }
      set({ ref });
      let terminal = false;
      try {
        const result = await post();
        if (!paymentRecorded(ref, result)) throw Error(unknown);
        terminal = true;
        return result;
      } catch (error) {
        // Only a direct rejection of the initial write is definitive.
        terminal = error instanceof ApiError && error.code !== 'SERVICE_ERROR' &&
          [400, 401, 403, 404, 422].includes(error.status);
        if (error instanceof ApiError && error.status === 409 && localStorage.getItem(key) === raw) {
          // Four matching identifiers cannot disprove same-line reuse with a
          // different amount or channel receipt. Keep the conflict on reload.
          localStorage.setItem(key, JSON.stringify({ ...ref, conflict: true }));
          if (alive.current && same()) set(read());
        }
        if (!terminal) throw Error(unknown);
        throw error;
      } finally {
        // A focus/menu refresh may already have read a pre-commit balance.
        // Only this original read may consume the write response. A later
        // visit has to check the retained command independently.
        if (alive.current && same() && cycle.current === origin) {
          if (terminal && localStorage.getItem(key) === raw) {
            localStorage.removeItem(key);
            set(read());
          }
          if (!terminal) invalidate();
        }
      }
    });
  }
  return { ...state, send, locked: !!state.ref || !!state.unavailable };
}
