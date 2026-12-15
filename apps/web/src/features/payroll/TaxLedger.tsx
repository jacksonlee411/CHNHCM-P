import { useId, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, Typography } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { ledgerAmounts, matchesLedger, type LedgerQuery } from './ledgerModel';
import { waitForFocus } from './sourceLocation';
import { yuan } from './settlementAmount';

type Entry = Models['TaxLedgerEntry'];
export type LedgerPosition = { throughSequence?: number; expanded?: string };

function rowKey(row: Entry) {
  return JSON.stringify([row.sequence, row.recognitionId, row.commitmentId, row.assessmentRevision]);
}

function Amounts({ value, prefix = '' }: { value: Models['TaxLedgerAmounts']; prefix?: string }) {
  return <>{ledgerAmounts.map(([key, label]) =>
    <ObjectDetailField key={key} label={prefix + label}>{yuan(value[key])}</ObjectDetailField>)}</>;
}

function LedgerEntry({ row, expanded, toggle }: { row: Entry; expanded: boolean; toggle: () => void }) {
  const id = useId();
  return <ObjectDetailSection title={'账序 ' + row.sequence + ' · ' + row.incomeDate}>
    <ObjectDetailField label="所得日">{row.incomeDate}</ObjectDetailField>
    <ObjectDetailField label="同日顺序">{row.incomeOrder}</ObjectDetailField>
    <ObjectDetailField label="记账时刻"><time dateTime={row.recordedAt}>{recordedTime(row.recordedAt)}</time></ObjectDetailField>
    <ObjectDetailField label="本次已预扣税额">{yuan(row.current.withheldCents)}</ObjectDetailField>
    <Button aria-expanded={expanded} aria-controls={id} onClick={toggle}>
      {expanded ? '收起' : '展开'}账序 {row.sequence} 的所得依据
    </Button>
    <div id={id} hidden={!expanded}>
      {expanded && <>
        <ObjectDetailField label="所得确认号">{row.recognitionId}</ObjectDetailField>
        <ObjectDetailField label="承诺号">{row.commitmentId}</ObjectDetailField>
        <ObjectDetailField label="采用评估修订">{row.assessmentRevision}</ObjectDetailField>
        <Typography component="h3" variant="subtitle2">本次发生额</Typography>
        <Amounts value={row.current} />
        <Typography component="h3" variant="subtitle2">截至本笔累计</Typography>
        <Amounts value={row.cumulative} />
      </>}
    </div>
  </ObjectDetailSection>;
}

export function TaxLedger({ query, position, change, paused, denied, restore, verify, ready }: {
  query: LedgerQuery; position: LedgerPosition; change: (next: LedgerPosition) => void;
  verify: () => void; ready: (value: boolean) => void;
  paused: boolean; denied: (status?: number) => void; restore: (node: HTMLElement | null) => void;
}) {
  const { throughSequence, expanded } = position;
  const [sequence, edit] = useState(() => String(throughSequence ?? ''));
  const [problem, warn] = useState(false);
  const view = useRead(paused ? undefined : JSON.stringify([query, throughSequence]), async () => {
    const ledger = unwrap(await api.GET('/api/v1/tax/ledgers/{id}', {
      params: { path: { id: query.id }, query: { throughSequence } },
    }));
    if (!matchesLedger(ledger, { ...query, throughSequence }))
      throw Error('未能核对人员、扣缴范围、年度或账序，请重新查询。');
    return ledger;
  }, 'fresh');
  const data = view.data;
  const focus = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  useLayoutEffect(() => () => focus.current?.release(), []);
  useLayoutEffect(() => {
    ready(!paused && !!(view.error || data));
    if (paused) return;
    if ([401, 403].includes(view.status ?? 0)) { denied(view.status); return; }
    if ((view.error || data) && focus.current) {
      focus.current.focus(document.getElementById(view.error ? 'tax-ledger-error' : 'tax-ledger-query'));
      focus.current.release();
      focus.current = undefined;
    }
    if (view.error) {
      if (expanded) change({ throughSequence });
      restore(document.getElementById('tax-ledger-error'));
    } else if (data) {
      const missing = expanded && !data.entries.some(row => rowKey(row) === expanded);
      if (missing) change({ throughSequence });
      restore(document.getElementById(missing ? 'tax-ledger-query' : 'tax-opening-link'));
    }
  }, [data, view.error, view.status, paused, ready]);
  if (paused) return null;
  function search(value: string) {
    const q = value.trim();
    if (q && (!/^[1-9]\d*$/.test(q) || !Number.isSafeInteger(Number(q)))) { warn(true); return; }
    warn(false);
    edit(q);
    change({ throughSequence: q ? Number(q) : undefined });
    retry();
  }
  function retry() {
    // The selected current account must still be visible before each
    // explicit prefix read. Its older prefix can have different grants.
    focus.current?.release();
    focus.current = waitForFocus();
    verify();
    view.invalidate();
  }
  return <>
    <form onSubmit={event => { event.preventDefault(); search(sequence); }}>
      <ObjectTextField id="tax-ledger-query" label="查询截至账序" value={sequence} onChange={event => {
        warn(false);
        edit(event.target.value);
      }} />
      <Button type="submit">查询税务累计账</Button>
      <Button onClick={() => search('')}>查看当前账</Button>
    </form>
    {problem && <Alert severity="error">请输入可准确表示的正整数账序。</Alert>}
    {view.error && <Alert severity="error" id="tax-ledger-error" tabIndex={-1}
      action={<Button onClick={retry}>重新读取</Button>}>{view.error}</Alert>}
    {data && <>
      <ObjectDetailSection title={query.year + (throughSequence ? ' 年税务累计账原版' : ' 年税务累计账')}>
        {String(throughSequence ?? '') !== sequence.trim() &&
          <Typography role="status">查询条件有改动，下方仍是上次查询结果。</Typography>}
        {data.status === 'invalid' && <Alert severity="warning">本段已失效，以下金额和原件仅供历史核对。</Alert>}
        <ObjectDetailField label="状态">{data.status === 'confirmed' ? '已确认' : data.status === 'pending'
          ? '有待确认所得' : '已失效，请核对'}</ObjectDetailField>
        <ObjectDetailField label="截至账序">{data.throughSequence}</ObjectDetailField>
        {data.incomeDate && <ObjectDetailField label="末次所得日">{data.incomeDate}</ObjectDetailField>}
        {data.entries.length > 0 && <Amounts prefix="累计" value={data} />}
      </ObjectDetailSection>
      <ObjectDetailSection title="账序 1 · 期初">
        <ObjectDetailField label="期初修订">{data.openingRevision}</ObjectDetailField>
        <Amounts value={data.openingTotals} />
      </ObjectDetailSection>
      {!data.entries.length && <Typography role="status">截至本序只有期初，无已确认所得流水。</Typography>}
      {data.entries.map(row => <LedgerEntry key={rowKey(row)} row={row} expanded={expanded === rowKey(row)}
        toggle={() => change({ throughSequence, expanded: expanded === rowKey(row) ? undefined : rowKey(row) })} />)}
    </>}
  </>;
}
