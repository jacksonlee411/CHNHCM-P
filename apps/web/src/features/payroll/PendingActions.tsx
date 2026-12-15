import { Alert, Button, Stack } from '@mui/material';
import type { useRegularCommand } from './useRegularCommand';

type Controls = Pick<ReturnType<typeof useRegularCommand>, 'pending' | 'check' | 'busy' | 'error' | 'retry' | 'resend'>;

export function PendingActions({ command, allowed, label }: { command: Controls; allowed?: boolean; label: string }) {
  return <>
    {command.error && <Alert severity="error">{command.error}</Alert>}
    {command.pending.map(ref => <Alert severity="warning" key={ref.submissionId}
      action={<Button data-prior-request={ref.submissionId} disabled={command.busy} onClick={() => void command.check(ref)}>查看保存结果</Button>}>
      {label}结果待查，原请求 {ref.submissionId}
    </Alert>)}
    {allowed && command.retry && <Stack><Button disabled={command.busy}
      onClick={() => void command.resend()}>按原请求重试{label}</Button></Stack>}
  </>;
}
