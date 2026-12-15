import { useLayoutEffect, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  matchesPaymentReceipt, matchesPaymentTarget, paymentDisposition, paymentRecorded,
  paymentReference, storedPayment, type PaymentReference,
} from './paymentAttempt';

type Command = Models['BankCommand'];
type State = { ref?: PaymentReference; unavailable?: boolean };
type Packet = { ref: PaymentReference; body: Command };
const bank = '/api/v1/payment/results/{resultId}';
const unavailable = '无法保留原命令号，付款未提交。';

export function usePaymentAttempt(
  owner: Models['Principal'], resultId: string,
  query: { assignmentId: string; periodId: string; month: string },
  view: { key?: string; invalidate: () => void }, discard: () => void,
) {
  const key = JSON.stringify(['payment-attempt', owner.instanceId, owner.subjectId, resultId]);
  const { invalidate } = view;
  const route = useLocation();
  const cycle = useRef(0), running = useRef(false);
  const alive = useRef(false);
  const packet = useRef<Packet | undefined>(undefined);
  const [busy, activity] = useState(''), [retry, enableRetry] = useState(false);
  const [error, report] = useState(''), [notice, notify] = useState('');
  function read(): State {
    if (!resultId) return {};
    try {
      const raw = localStorage.getItem(key);
      return raw === null ? {} : { ref: storedPayment(resultId, raw) };
    } catch { return { unavailable: true }; }
  }
  const [state, set] = useState(read);

  function forget() {
    packet.current = undefined;
    enableRetry(false);
  }
  function clearFeedback() { report(''); notify(''); }
  useLayoutEffect(() => {
    cycle.current++;
    if (state.ref) discard();
    forget();
  }, [view.key, route.key]);
  useLayoutEffect(() => {
    alive.current = true;
    function changed(event: StorageEvent) {
      if (!resultId || (event.key !== key && event.key !== null)) return;
      cycle.current++;
      forget();
      clearFeedback();
      discard();
      invalidate();
      set(read());
    }
    window.addEventListener('storage', changed);
    return () => {
      alive.current = false;
      packet.current = undefined;
      window.removeEventListener('storage', changed);
    };
  }, [key, invalidate]);

  // Use a single local owner for both the write and its lookup. The cost
  // and cross-result return forms keep their own existing command contract.
  async function exclusive<T>(work: (current: () => boolean) => Promise<T>) {
    const same = sessionGuard(), origin = cycle.current;
    const current = () => alive.current && same() && cycle.current === origin;
    return navigator.locks.request(key, { ifAvailable: true }, async lock => {
      if (!lock || !current()) throw Error('请稍后重新核对本次付款。');
      const latest = read();
      if (latest.unavailable || JSON.stringify(latest.ref) !== JSON.stringify(state.ref)) {
        forget();
        discard();
        set(latest);
        invalidate();
        throw Error('本次付款已变更，请重新核对。');
      }
      return work(current);
    });
  }
  function sendReturn(post: () => Promise<Models['PaymentAttempt']>) {
    return exclusive(() => {
      if (state.ref || state.unavailable) throw Error('请先核对上次付款。');
      return post();
    });
  }

  async function run(action: 'submit' | 'check' | 'resend', body?: Command) {
    if (running.current || !view.key || !resultId || state.unavailable) return;
    running.current = true;
    activity(action);
    clearFeedback();
    enableRetry(false);
    try {
      await exclusive(async current => {
        let ref = state.ref;
        if (action === 'submit') {
          if (ref || !body) return;
          ref = paymentReference(resultId, crypto.randomUUID(), body);
          const raw = JSON.stringify(ref);
          localStorage.setItem(key, raw);
          if (localStorage.getItem(key) !== raw) throw Error(unavailable);
          packet.current = { body, ref };
          set({ ref });
        }
        if (!ref) return;
        const original = ref, raw = JSON.stringify(original);
        const unchanged = () => localStorage.getItem(key) === raw;
        const live = () => current() && unchanged();
        const path = { resultId }, { commandId } = original;

        function settle(message: string) {
          if (!live()) return;
          localStorage.removeItem(key);
          forget();
          set({});
          discard();
          invalidate();
          notify(message);
        }
        function conflict() {
          // Persist a known reuse even when a focus refresh has invalidated
          // the balance. A matching receipt cannot resolve that ambiguity.
          if (!unchanged()) return;
          localStorage.setItem(key, JSON.stringify({ ...original, conflict: true }));
          if (alive.current) {
            forget();
            discard();
            set(read());
          }
        }
        async function verifyTarget() {
          if (!live() || packet.current?.ref !== original || original.conflict) return false;
          try {
            const desk = await api.GET(bank, { params: { path, query } }).then(unwrap);
            if (!live()) return false;
            if (matchesPaymentTarget(original, desk, query.periodId, query.month)) return true;
          } catch { if (!live()) return false; }
          forget();
          discard();
          invalidate();
          return false;
        }
        async function check() {
          if (!live()) return;
          activity('check');
          try {
            const hit = await api.GET('/api/v1/payment/results/{resultId}/command-receipts/{commandId}', {
              params: { path: { resultId, commandId } },
            }).then(unwrap);
            if (!live()) return;
            if (!matchesPaymentReceipt(original, hit)) { conflict(); return; }
            settle('原付款命令已有记录，请核对付款原件。');
          } catch (e) {
            if (!live()) return;
            if (e instanceof ApiError && [401, 403].includes(e.status)) {
              forget();
              invalidate();
              return;
            }
            // A concealed 404 is not proof of rollback. Check the exact
            // authorized target separately before offering the original body.
            if (await verifyTarget() && live()) enableRetry(true);
          }
        }
        if (action === 'check') return check();
        const resend = action === 'resend';
        if (resend && (!retry || !await verifyTarget())) return;
        if (!live() || packet.current?.ref !== original || original.conflict) return;
        const header = { 'X-CSRF-Token': owner.csrf, 'Idempotency-Key': commandId };
        try {
          const result = await api.POST(bank, {
            params: { path, query, header }, body: packet.current.body,
          }).then(unwrap);
          if (!live()) return;
          if (!paymentRecorded(original, result)) { conflict(); return; }
          settle(resend ? '原付款命令已有记录，请核对付款原件。' : '已完成付款办理。');
        } catch (e) {
          const outcome = e instanceof ApiError ? paymentDisposition(e, resend) : 'unknown';
          if (outcome === 'conflict') { conflict(); return; }
          if (!live()) return;
          if (e instanceof ApiError && outcome === 'rejected') {
            localStorage.removeItem(key);
            forget();
            set({});
            report(e.message);
            if (![400, 422].includes(e.status)) invalidate();
            return;
          }
          discard();
          if (e instanceof ApiError && [401, 403].includes(e.status)) {
            forget();
            invalidate();
            return;
          }
          await check();
        }
      });
    } catch {
      if (alive.current) {
        forget();
        set(read());
        report('无法独占本次付款或核对原命令号，请重新读取。');
      }
    } finally {
      running.current = false;
      if (alive.current) activity('');
    }
  }
  return { ...state, busy, retry, run, sendReturn, error, notice, clearFeedback, locked: !!state.ref || !!state.unavailable };
}
