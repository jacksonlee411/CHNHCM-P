import { Alert, Button, Stack } from '@mui/material';
import { ApiError } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';

type Node = { recordId: string; effectiveDate: string };

export function ConfigurationSelection({identity, read, select}: {
  identity: string;
  read: () => Promise<{dates: Node[]}>;
  select: (record: string) => void;
}) {
  const nodes = useRead(identity, async () => {
    try {
      return (await read()).dates;
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) return [];
      throw error;
    }
  }, 'fresh');
  return <Stack spacing={1}>
    <Alert severity="info">请重新选择需要办理的生效记录。</Alert>
    {nodes.error && <Alert severity="warning" action={<Button onClick={nodes.refresh}>重试</Button>}>{nodes.error}</Alert>}
    {nodes.data?.map(node => <Button key={node.recordId} onClick={() => select(node.recordId)}>{node.effectiveDate}</Button>)}
    {nodes.data?.length === 0 && <span>当前没有可选记录。</span>}
  </Stack>;
}
