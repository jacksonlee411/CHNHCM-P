import { useLayoutEffect, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { useRegularCommand } from './useRegularCommand';
import { PendingActions } from './PendingActions';
import { BalanceResults } from './BalanceResults';
import { RegularChoice, choiceLabel } from './RegularChoice';
import { useVerifiedPicks } from './regularReads';
import { OpeningEditor } from './OpeningEditor';
import { sameParty, type Opening, type Party } from './openingModel';
import { yuan } from './settlementAmount';

type Props = {
  session: Models['Principal']; day: string; party: Party; capabilities?: Models['RegularCapabilities'];
  selectionError?: string; edit: (active: boolean) => void; retry: () => void;
};

const original = async (id: string, party?: Party) => {
  const saved = unwrap(await api.GET('/api/v1/payroll/opening-balances/{id}', { params: { path: { id } } }));
  if (id !== saved.id || (party && !sameParty(party, saved))) throw Error('无法核对期初批次。');
  return saved;
};

function OpeningDetails({ batch }: { batch: Opening }) {
  return <ObjectDetailSection title={batch.month + ' 工资期初'}>
    <ObjectDetailField label="批次号">{batch.id}</ObjectDetailField>
    <ObjectDetailField label="外部业务批号">{batch.sourceId}</ObjectDetailField>
    {batch.previous && <ObjectDetailField label="被更正批次">{batch.previous}</ObjectDetailField>}
    <ObjectDetailField label="入账账序">{batch.throughSequence}</ObjectDetailField>
    <ObjectDetailField label="记录时刻">{recordedTime(batch.recordedAt)}</ObjectDetailField>
    {batch.lines.map(line => (
      <ObjectDetailField key={JSON.stringify([line.definitionRevision, line.assignmentId, line.sourceLine, line.member])}
        label={line.sourceLine + ' · ' + line.member}>
        {yuan(line.amountCents)} · 指标修订 {line.definitionRevision}
        {line.assignmentId && ' · 任职 ' + line.assignmentId}
      </ObjectDetailField>
    ))}
  </ObjectDetailSection>;
}

export function OpeningLookup({ session, action, invalidate }: {
  session: Models['Principal']; action: 'opening' | 'correct'; invalidate: () => void;
}) {
  const command = useRegularCommand<never>({
    domain: 'payroll', target: { kind: 'openingBalance', action }, session, permitted: undefined, invalidate,
    send: async () => { throw Error('只可查看原请求。'); }, saved: () => {},
  });
  const receipt = command.recovered;
  const read = useRead(receipt && JSON.stringify(receipt), async () => {
    if (!receipt || receipt.original.id !== receipt.original.revision) throw Error('批次无法核对。');
    const saved = await original(receipt.original.id);
    if (saved.action !== action || (receipt.payerId && receipt.payerId !== saved.payerId) ||
        (receipt.personId && receipt.personId !== saved.personId) || (receipt.month && receipt.month !== saved.month))
      throw Error('原请求归属无法核对。');
    return saved;
  }, 'fresh');
  return <>
    <PendingActions command={command} label={action === 'opening' ? '工资期初' : '期初更正'} />
    {read.error && <Alert severity="warning" action={<Button onClick={read.invalidate}>重读原件</Button>}>已保存，当前无法读取期初。</Alert>}
    {read.data && <><Alert severity="success">已保存，以下是原请求对应的工资期初。</Alert><OpeningDetails batch={read.data} /></>}
  </>;
}

export function BalanceDesk({ session, day, party, capabilities, edit, retry, selectionError }: Props) {
  const [assignment, choose] = useState<Models['RegularChoice']>();
  const filter = useVerifiedPicks('payroll', { assignment }, !!capabilities);
  const [history, showHistory] = useState(false);
  const [page, switchPage] = useState(1);
  const [id, select] = useState('');
  const [editor, setEditor] = useState<{ prior?: Opening }>();
  const [saved, mark] = useState(false);
  const query = { ...party, history, page };
  const pending = !capabilities;
  const rows = useRead(!pending && !id ? JSON.stringify(query) : undefined, async () => {
    const v = unwrap(await api.GET('/api/v1/payroll/opening-balances', { params: { query } }));
    if (v.page !== page || v.items.some(row => !row.id || !sameParty(row, party)))
      throw Error('当前页的期初归属无法核对。');
    return v;
  }, 'fresh');
  const record = useRead(!pending && id ? id : undefined, () => original(id, party), 'fresh');
  const canOpen = capabilities?.['payroll.accumulator.opening']?.allowed === true;
  const canCorrect = capabilities?.['payroll.accumulator.correct']?.allowed === true &&
    record.data?.capabilities?.correct?.allowed === true;
  const allowed = editor?.prior ? canCorrect && editor.prior.id === record.data?.id : canOpen;
  const checking = pending || (!!id && !record.data && !record.error);
  const invalid = !checking && !allowed;
  useLayoutEffect(() => {
    if (editor && invalid) { setEditor(undefined); edit(false); }
  }, [editor, invalid, edit]);
  function start(prior?: Opening) {
    mark(false);
    edit(true);
    setEditor({ prior });
  }
  function finish(next?: string) {
    setEditor(undefined);
    edit(false);
    if (next) {
      mark(true);
      select(next);
      rows.invalidate();
      record.invalidate();
    }
  }
  if (editor) return <>
    {selectionError && <Alert severity="warning" action={<Button onClick={retry}>重新核对</Button>}>暂时无法核对办理对象。</Alert>}
    <OpeningEditor session={session} party={party} day={day} prior={editor.prior}
      permitted={checking ? undefined : allowed} finish={finish} invalidate={retry} />
  </>;
  return <>
    {!pending && <ObjectDetailSection title="任职筛选">
      {assignment ? <>
        {filter.data?.assignment && <ObjectDetailField label="任职">{choiceLabel(filter.data.assignment)}</ObjectDetailField>}
        {filter.error && <Alert severity="warning">请重新选择获权任职。</Alert>}
        <Button onClick={() => choose(undefined)}>清除任职筛选</Button>
      </> : <RegularChoice domain="payroll" criteria={{ purpose: 'assignment', personId: party.personId, payerId: party.payerId, businessAt: day }}
        label="任职" select={choose} />}
    </ObjectDetailSection>}
    <BalanceResults key={JSON.stringify([party, assignment])} personId={party.personId} payerId={party.payerId} month={party.month}
      paused={pending || (!!assignment && !filter.data?.assignment)} assignmentId={assignment?.id} />
    {!pending && <>
    <ObjectDetailSection title={party.month + ' 期初批次'}>
      {saved && <Alert severity="success">期初已保存。</Alert>}
      {id ? <>
        <Button onClick={() => { mark(false); select(''); }}>返回期初批次</Button>
        {canCorrect && <Button onClick={() => start(record.data)}>更正工资期初</Button>}
        {record.error && <Alert severity="warning" action={<Button onClick={record.invalidate}>重新读取</Button>}>当前无法读取原批次。</Alert>}
        {record.data && <OpeningDetails batch={record.data} />}
      </> : <>
        <Stack direction="row" gap={1} flexWrap="wrap">
          {canOpen && rows.data && !history && <Button onClick={() => start()}>登记工资期初</Button>}
          <Button onClick={() => { showHistory(!history); switchPage(1); }}>{history ? '只看当前期初' : '查看期初历史'}</Button>
        </Stack>
        {rows.error && <Alert severity="error" action={<Button onClick={rows.invalidate}>重新读取</Button>}>{rows.error}</Alert>}
        {rows.data?.items.map(row => <Button key={row.id} onClick={() => select(row.id)}>
          {recordedTime(row.recordedAt)} · {row.previous ? '更正' : '登记'} · {row.sourceId} · {row.id}
        </Button>)}
        {rows.data && !rows.data.items.length && <Typography role="status">没有可查看的期初批次。</Typography>}
        {rows.data && (page > 1 || rows.data.hasMore) && <>
          <Button disabled={page === 1} onClick={() => switchPage(page - 1)}>期初上一页</Button>
          <Button disabled={!rows.data.hasMore} onClick={() => switchPage(page + 1)}>期初下一页</Button>
        </>}
      </>}
    </ObjectDetailSection>
    </>}
  </>;
}
