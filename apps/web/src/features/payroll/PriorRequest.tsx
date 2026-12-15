import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { useLocation } from 'react-router-dom';
import { Button, Typography } from '@mui/material';
import type { Models } from '@chnhcm/api-client';

type Receipt = Models['CommandReceipt'];
type Check = { id: string; receipt?: Receipt; finished?: boolean };

// A reference from a different visit has no draft or trusted local attribution.
// Keep one inspection across all actions on the page, apart from the editor.
export function usePriorRequest(cycle: string | undefined, invalidate: () => void) {
  const { key } = useLocation();
  const [check, show] = useState<Check>();
  const serial = useRef(0);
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
  function close() {
    serial.current++;
    show(undefined);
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
  return { callbacks: { inspectOther, restored }, active: !!check, panel };
}

export type PriorCallbacks = ReturnType<typeof usePriorRequest>['callbacks'];
