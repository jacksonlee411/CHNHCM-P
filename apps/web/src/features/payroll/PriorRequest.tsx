import { useLayoutEffect, type RefObject, useRef, useState, type ReactNode } from 'react';
import { useLocation } from 'react-router-dom';
import { Button, Typography } from '@mui/material';
import { waitForFocus } from './sourceLocation';
import type { Models } from '@chnhcm/api-client';

type Receipt = Models['CommandReceipt'];
type Check = { id: string; receipt?: Receipt; finished?: boolean };

export type PriorReturn = RefObject<{ id: string; intent: ReturnType<typeof waitForFocus> } | undefined>;

// A reference from a different visit has no draft or trusted local attribution.
// Keep one inspection across all actions on the page, apart from the editor.
export function usePriorRequest(cycle: string | undefined, invalidate: () => void, ready: boolean, parent?: PriorReturn) {
  const { key } = useLocation();
  const [check, show] = useState<Check>();
  const serial = useRef(0);
  // The inquiry can outlive an editor when a new read revokes its selection.
  const local = useRef<PriorReturn['current']>(undefined);
  const returning = parent ?? local;
  function cancelReturn() {
    returning.current?.intent.release();
    returning.current = undefined;
  }
  useLayoutEffect(() => () => { if (!parent) cancelReturn(); }, [key, parent]);
  useLayoutEffect(() => {
    const ticket = returning.current;
    if (!ticket || check || !ready) return;
    // Pending requests can change in another tab while the inspection is open.
    // Never move to a different request just because it now occupies this row.
    const page = document.querySelector<HTMLElement>('.object-page');
    if (!page) return;
    const restore = () => {
      if (returning.current !== ticket) return true;
      const button = [...page.querySelectorAll<HTMLButtonElement>('[data-prior-request]')]
        .find(node => node.dataset.priorRequest === ticket.id);
      if (button?.disabled) return false;
      const target = page.querySelector<HTMLElement>('[data-prior-error]') ?? button ??
        page.querySelector<HTMLElement>('#settlement-read-error') ??
        page.querySelector<HTMLElement>('h1');
      if (target && target !== button) target.tabIndex = -1;
      ticket.intent.focus(target);
      cancelReturn();
      return true;
    };
    // A newly mounted inquiry loads pending references in its layout effect.
    // Wait for that render before concluding the original button is gone.
    const observer = new MutationObserver(() => { if (restore()) observer.disconnect(); });
    const frame = requestAnimationFrame(() => {
      // An early close can finish refreshing before the old GET releases
      // its lock. The button may be owned by a nested editor.
      if (!restore()) observer.observe(page, {
        childList: true, subtree: true, attributes: true, attributeFilter: ['disabled'],
      });
    });
    return () => { cancelAnimationFrame(frame); observer.disconnect(); };
  });
  useLayoutEffect(() => {
    serial.current++;
    show(undefined);
    return () => { serial.current++; };
  }, [key]);
  useLayoutEffect(() => {
    serial.current++;
    show(v => v && !v.receipt ? { ...v, finished: true } : v);
  }, [cycle]);

  function inspectOther(id: string) {
    cancelReturn();
    const token = ++serial.current;
    show({ id });
    const current = () => serial.current === token;
    return { current, done() {
      if (current()) show(v => v && { ...v, finished: true });
    } };
  }
  function restored(receipt: Receipt) {
    show(v => v?.id === receipt.requestId ? { ...v, receipt } : v);
  }
  function dismiss() {
    serial.current++;
    show(undefined);
  }
  function close() {
    if (!check) return;
    cancelReturn();
    returning.current = { id: check.id, intent: waitForFocus() };
    dismiss();
    invalidate();
  }
  function panel(render: (receipt: Receipt) => ReactNode) {
    return check && <>
      <Button autoFocus onClick={close}>关闭上次查回结果</Button>
      <Typography>原请求 {check.id}</Typography>
      {check.receipt ? render(check.receipt) : <Typography role="status">
        {check.finished ? '尚未取得原请求结果，请关闭后再查。' : '正在核对原请求。'}
      </Typography>}
    </>;
  }
  return { returning, dismiss, callbacks: { inspectOther, restored }, active: !!check, panel };
}

export type PriorCallbacks = ReturnType<typeof usePriorRequest>['callbacks'];
