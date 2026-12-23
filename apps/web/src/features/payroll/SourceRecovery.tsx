import { Alert, Button } from '@mui/material';
import { Link, useLocation } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { useReceiptOriginal } from './regularReads';
import { useRegularCommand } from './useRegularCommand';
import { sources, readSource, type SourcePage, type SourceRef, type Source } from './sourceRequests';

type Props = {
  listState?: object;
  paused?: boolean;
  page: SourcePage;
  session: Models['Principal'];
  original: (source: SourceRef) => string;
  invalidate: () => void;
};

// Keep the recovery entry independent of a mutable row or current write access.
// Only an explicit click fetches a receipt, never a render or storage event.
export function SourceRecovery(props: Props) {
  return (['create', 'correct', 'delete'] as const).map(action =>
    <Lookup key={action} {...props} action={action} />);
}

function Lookup({ paused, listState, page, session, original, invalidate, action }: Props & { action: Source['action'] }) {
  const { domain, kind } = sources[page];
  const command = useRegularCommand<never>({
    domain, target: { kind, action }, session, permitted: undefined, invalidate,
    send: async () => { throw Error('只可查看原请求'); }, saved: () => {},
  });
  const result = command.recovered;
  if (paused) return null;

  return <>
    {command.pending.map(ref => <Alert severity="warning" key={ref.submissionId}
      action={<Button disabled={command.busy} onClick={() => void command.check(ref)}>查看保存结果</Button>}>
      {{ create: '新建', correct: '更正', delete: '删除' }[action]}结果待查
    </Alert>)}
    {command.error && <Alert severity="warning">{command.error}</Alert>}
    {result && <RecoveredSource listState={listState} page={page} result={result} original={original} />}
  </>;
}

export function RecoveredSource({ page, result, original, listState }: {
  listState?: object;
  page: SourcePage; result: Models['CommandReceipt']; original?: (source: SourceRef) => string;
}) {
  const location = useLocation();
  const view = useReceiptOriginal(sources[page].domain, result, page, () => readSource(page, result.original, true));
  return <>
    {view.error && <Alert severity="warning" action={<Button onClick={view.invalidate}>重新读取</Button>}>当前无法核对原请求和对应原件。</Alert>}
    {view.data && <Alert severity="success" action={<Button component={Link} state={listState ?? (page === 'openings' ? { ledgerKey: location.state?.ledgerKey } : undefined)} to={original ? original(view.data) : '?' + new URLSearchParams({ id: view.data.id, revision: view.data.revision })}>查看保存原件</Button>}>
      已保存，原记录 {view.data.id}，修订 {view.data.revision}
    </Alert>}
  </>;
}
