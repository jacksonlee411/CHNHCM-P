import { Link, useLocation, useNavigate } from 'react-router-dom';
import { waitForFocus } from './sourceLocation';
import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import type { PriorCallbacks, PriorReturn } from './PriorRequest';
import { useRegularCommand } from './useRegularCommand';
import { PendingActions } from './PendingActions';
import { BalanceResults } from './BalanceResults';
import { RegularChoice, choiceLabel } from './RegularChoice';
import { useVerifiedPicks } from './regularReads';
import { OpeningEditor } from './OpeningEditor';
import { sameParty, type Opening, type Party } from './openingModel';
import { original, OpeningDetails, VerifiedBatch } from './OpeningDetails';

type Props = {
  returning: PriorReturn; visit: string; opening: boolean; id: string; session: Models['Principal']; day: string; party: Party; capabilities?: Models['RegularCapabilities'];
  selectionError?: string; edit: (active: boolean) => void; retry: () => void;
};

export function OpeningLookup({ paused, session, action, invalidate, recovery }: {
  recovery: PriorCallbacks;
  paused: boolean; session: Models['Principal']; action: 'opening' | 'correct'; invalidate: () => void;
}) {
  const command = useRegularCommand<never>({
    ...recovery, domain: 'payroll', target: { kind: 'openingBalance', action }, session, permitted: undefined, invalidate,
    send: async () => { throw Error('只可查看原请求。'); }, saved: () => {},
  });
  if (paused) return null;
  return <PendingActions command={command} label={action === 'opening' ? '工资期初' : '期初更正'} />;
}

export function BalanceDesk({ returning, visit, opening, id, session, day, party, capabilities, edit, retry, selectionError }: Props) {
  const [assignment, choose] = useState<Models['RegularChoice']>();
  const filter = useVerifiedPicks('payroll', { assignment }, !!capabilities);
  const { key, state } = useLocation();
  const history = state?.visit === visit && state.openingHistory === true;
  const page: number = state?.visit === visit && Number.isSafeInteger(state?.openingPage) && state.openingPage > 0 ? state.openingPage : 1;
  const listState = { visit, openingPage: page, openingHistory: history };
  const [outcome, remember] = useState<{
    key: string; receipt: Models['CommandReceipt']; body?: Models['OpeningBalanceCommand'];
  }>();
  const navigate = useNavigate();
  const [entry, setEditor] = useState<{ visit: string; prior?: Opening }>();
  const editor = entry?.visit === key ? entry : undefined;
  const opener = useRef('');
  const header = useRef<HTMLSpanElement>(null);
  const rowRef = useRef<HTMLAnchorElement>(null);
  const failure = useRef<HTMLDivElement>(null);
  const focus = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  const query = { ...party, history, page };
  const pending = !capabilities;
  // A verified result replaces both the list and the editor's original.
  // Reopen the list on return, never in the background of a receipt.
  const showingResult = outcome?.key === key;
  const rows = useRead(!showingResult && !pending && !id ? JSON.stringify(query) : undefined, async () => {
    const v = unwrap(await api.GET('/api/v1/payroll/opening-balances', { params: { query } }));
    if (v.page !== page || v.items.some(row => !row.id || !Number.isSafeInteger(row.throughSequence) || !sameParty(row, party)))
      throw Error('当前页的期初归属无法核对。');
    return v;
  }, 'fresh');
  const record = useRead(!showingResult && !pending && id ? id : undefined, () => original(id, party), 'fresh');
  const canOpen = opening && capabilities?.['payroll.accumulator.opening']?.allowed === true;
  const canCorrect = record.data?.capabilities?.correct?.allowed === true;
  const allowed = editor?.prior ? canCorrect && editor.prior.id === record.data?.id : canOpen;
  const unavailable = !!record.error && (!record.status || record.status >= 500);
  const checking = pending || unavailable || (!!id && !record.data && !record.error);
  const invalid = !checking && !allowed;
  useLayoutEffect(() => {
    if (editor && invalid) { setEditor(undefined); edit(false); }
  }, [editor, invalid, edit]);
  useLayoutEffect(() => {
    if (entry && entry.visit !== key) setEditor(undefined);
    if (id) opener.current = id;
    if (!opener.current || editor) return;
    focus.current = waitForFocus();
    return () => { focus.current?.release(); focus.current = undefined; };
  }, [key, !!editor]);
  useLayoutEffect(() => {
    if (editor || pending || (id ? !record.data && !record.error : !rows.data && !rows.error)) return;
    focus.current?.focus(failure.current ?? rowRef.current ?? header.current);
    focus.current?.release();
  }, [editor, pending, id, record.data, record.error, rows.data, rows.error]);
  function start(prior?: Opening) {
    edit(true);
    setEditor({ visit: key, prior });
  }
  function finish() {
    setEditor(undefined);
    edit(false);
  }
  function switchPage(next: number, show = history) {
    navigate('/payroll/balances', { state: { visit, openingPage: next, openingHistory: show } });
  }
  function verified(receipt: Models['CommandReceipt'], body?: Models['OpeningBalanceCommand']) {
    finish();
    remember({ key, receipt, body });
  }
  if (showingResult) return <>
    {selectionError && <Alert severity="warning" action={<Button onClick={retry}>重新核对</Button>}>暂时无法核对办理对象。</Alert>}
    {!pending && <Button onClick={() => { remember(undefined); if (id) switchPage(page); }}>返回期初批次</Button>}
    {!pending && <VerifiedBatch receipt={outcome.receipt} expected={outcome.body} />}
  </>;
  if (editor) return <>
    {unavailable && <Alert data-prior-error severity="warning" action={<Button onClick={record.invalidate}>重新读取</Button>}>暂时无法核对原批次。</Alert>}
    {selectionError && <Alert data-prior-error severity="warning" action={<Button onClick={retry}>重新核对</Button>}>暂时无法核对办理对象。</Alert>}
    <OpeningEditor returning={returning} readFailed={unavailable || !!selectionError} session={session} party={party} day={day} prior={editor.prior}
      permitted={checking ? undefined : allowed} finish={finish} verified={verified} invalidate={retry} />
  </>;
  return <>
    {!pending && !id && <ObjectDetailSection title="任职筛选">
      {assignment ? <>
        {filter.data?.assignment && <ObjectDetailField label="任职">{choiceLabel(filter.data.assignment)}</ObjectDetailField>}
        {filter.error && <Alert severity="warning">请重新选择获权任职。</Alert>}
        <Button onClick={() => choose(undefined)}>清除任职筛选</Button>
      </> : <RegularChoice domain="payroll" criteria={{ purpose: 'assignment', personId: party.personId, payerId: party.payerId, businessAt: day }}
        label="任职" select={choose} />}
    </ObjectDetailSection>}
    <BalanceResults key={JSON.stringify([party, assignment])} personId={party.personId} payerId={party.payerId} month={party.month}
      paused={pending || !!id || (!!assignment && !filter.data?.assignment)} assignmentId={assignment?.id} />
    {!pending && <>
    <ObjectDetailSection title={party.month + ' 期初批次'}>
      <span ref={header} tabIndex={-1}>{id ? '期初批次原件' : history ? '期初历史' : '当前期初'}</span>
      {id ? <>
        <Button component={Link} state={listState} to="/payroll/balances">返回期初批次</Button>
        {canCorrect && <Button onClick={() => start(record.data)}>更正工资期初</Button>}
        {record.error && <Alert tabIndex={-1} ref={failure} severity="warning" action={<Button onClick={record.invalidate}>重新读取</Button>}>当前无法读取原批次。</Alert>}
        {record.data && <OpeningDetails batch={record.data} />}
      </> : <>
        <Stack direction="row" gap={1} flexWrap="wrap">
          {canOpen && rows.data && !history && <Button onClick={() => start()}>登记工资期初</Button>}
          <Button onClick={() => { switchPage(1, !history); }}>{history ? '只看当前期初' : '查看期初历史'}</Button>
        </Stack>
        {rows.error && <Alert tabIndex={-1} ref={failure} severity="error" action={<Button onClick={rows.invalidate}>重新读取</Button>}>{rows.error}</Alert>}
        {rows.data?.items.map(row => <Button key={row.id} component={Link} state={listState} to={'?batch=' + row.id}
          ref={row.id === opener.current ? rowRef : undefined}>
          <time dateTime={row.recordedAt}>{recordedTime(row.recordedAt)}</time> · {row.previous ? '更正' : '登记'} · {row.sourceId} · {row.id}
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
