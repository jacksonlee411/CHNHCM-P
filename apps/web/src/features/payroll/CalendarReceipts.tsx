import { useEffect, useRef, useState } from 'react';
import { Alert, Button, Stack } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import type { usePayrollRequests } from './usePayrollRequests';

type Change = Models['PayrollSetupChange'];

export function CalendarReceipts({ requests, received, busy }: {
  requests: ReturnType<typeof usePayrollRequests>;
  received: (request: string, change: Change) => void;
  busy: boolean;
}) {
  const [key, setKey] = useState('');
  const receipt = useRead(key || undefined, async () => {
    const result = unwrap(await api.GET('/api/v1/payroll/setup-receipts/{id}', {
      params: { path: { id: key } },
    }));
    if (result.operation !== 'calendar') throw new Error('该申请不是工资日历办理。');
    return result;
  }, 'fresh');
  const { pending, storageWarning, retryStorage } = requests;
  const delivered = useRef('');
  useEffect(() => {
    if (!receipt.data || busy || delivered.current === key) return;
    delivered.current = key;
    received(key, receipt.data);
  }, [key, receipt.data, received, busy]);
  const lookup = (id: string) => {
    delivered.current = '';
    if (id === key) receipt.invalidate();
    else setKey(id);
  };
  return <Stack spacing={1}>
    {storageWarning && <Alert severity="warning">{storageWarning}<Button onClick={retryStorage}>重试</Button></Alert>}
    {pending.map(id => <Alert key={id} severity="warning">
      日历办理结果待确认。<Button disabled={busy} onClick={() => lookup(id)}>查回 {id}</Button>
    </Alert>)}
    <details>
      <summary>按请求号查回工资日历</summary>
      <form onSubmit={e => {
        e.preventDefault();
        const id = String(new FormData(e.currentTarget).get('request') ?? '').trim();
        if (id) lookup(id);
      }}>
        <ObjectTextField name="request" required label="日历请求号" />
        <Button type="submit" disabled={busy}>查回日历原件</Button>
      </form>
    </details>
    {receipt.error && <Alert severity="warning">该请求暂时无法查回。
      <Button onClick={receipt.invalidate}>重新查回</Button>
    </Alert>}
    {receipt.data && <div role="status">
      <ObjectDetailField label="日历修订">{receipt.data.revision}</ObjectDetailField>
      <ObjectDetailField label="办理人">{receipt.data.operator}</ObjectDetailField>
      <ObjectDetailField label="办理时间">{recordedTime(receipt.data.recordedAt)}</ObjectDetailField>
    </div>}
  </Stack>;
}
