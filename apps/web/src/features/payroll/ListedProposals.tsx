import { useLayoutEffect, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, recordedTime } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { ForecastLink, type ForecastOrigin } from './ForecastLink';
import { listed, proposalTicket } from './forecastVisit';
import type { ForecastScope } from './forecastModel';

type Props = ForecastOrigin & { scope: ForecastScope };

export function ListedProposals({ session, visit, scope, ready, failure, denied }: Props & {
  ready: boolean; failure?: string; denied: boolean;
}) {
  const [day, date] = useState(visit.point?.ticket?.day ?? '');
  const [page, turn] = useState(visit.point?.ticket?.page ?? 1);
  const rows = useRead(ready && day ? JSON.stringify([scope, day, page]) : undefined,
    () => listed(scope, day, page), 'fresh');
  const failed = failure || rows.error;
  useLayoutEffect(() => {
    if (failed || rows.data) visit.restore(document.getElementById(
      failure ? 'settlement-read-error' : rows.error ? 'proposals-unavailable' : 'proposals-title'));
    if (denied || [401, 403, 404].includes(rows.status ?? 0)) {
      visit.restrict();
      if (denied) { date(''); turn(1); }
    }
  }, [failed, rows.data, denied, rows.status]);
  if (!ready) return null;
  return <ObjectForm>
    <ObjectDetailSection title="已存清单" headingId="proposals-title">
      <ObjectTextField label="拟发日" type="date" required value={day} onChange={e => {
        visit.clear(); date(e.target.value); turn(1);
      }} />
      {rows.error && <Alert id="proposals-unavailable" tabIndex={-1} severity="error"
        action={<Button onClick={rows.invalidate}>重新查询</Button>}>{rows.error}</Alert>}
      {rows.data?.items.length === 0 && <Typography role="status">没有可选记录。</Typography>}
      {rows.data && (rows.data.hasMore || page > 1) &&
        <Stack direction="row" spacing={1} alignItems="center">
          <Button disabled={page === 1} onClick={() => { visit.clear(); turn(page - 1); }}>上一页</Button>
          <Typography role="status">第 {page} 页</Typography>
          <Button disabled={!rows.data.hasMore} onClick={() => { visit.clear(); turn(page + 1); }}>下一页</Button>
        </Stack>}
    </ObjectDetailSection>
    {rows.data?.items.map(row => (
      <ObjectDetailSection key={row.id + row.revision} title={day + ' · 顺序 ' + row.plannedOrder}>
        <ObjectDetailField label="清单号">{row.id}</ObjectDetailField>
        <ObjectDetailField label="拟发修订">{row.revision}</ObjectDetailField>
        <ObjectDetailField label="记录时刻"><time dateTime={row.recordedAt}>{recordedTime(row.recordedAt!)}</time></ObjectDetailField>
        <ForecastLink session={session} visit={visit} ticket={proposalTicket(scope, row, page)} />
      </ObjectDetailSection>
    ))}
  </ObjectForm>;
}

// The just-saved original still needs its own choice grant. Later pages
// remain accessible through the ordinary date and page selector.
export function SavedForecast({ session, visit, scope, value, receipt }: Props & {
  value: Models['IncomeProposal']; receipt: Models['CommandReceipt'];
}) {
  const [requested, request] = useState(false);
  const old = visit.point?.ticket;
  const day = value.plannedPaymentDate;
  const page = old && old.source.proposalId === value.id && old.day === day ? old.page ?? 1 : 1;
  const rows = useRead(requested && scope.assignmentId === value.assignmentId && value.periodId === scope.periodId ?
    JSON.stringify([scope, day, page, value.id, value.revision]) : undefined, () => listed(scope, day, page), 'fresh');
  const row = rows.data?.items.find(r => r.id === value.id && r.revision === value.revision &&
    r.personId === value.personId && r.plannedOrder === value.plannedOrder);
  useLayoutEffect(() => {
    if (visit.point?.receipt?.requestId !== receipt.requestId) return;
    if (!requested || rows.error || rows.data) visit.restore(document.getElementById(rows.error ? 'saved-query-error' : 'settlement-title'));
  }, [rows.data, rows.error]);
  if (!requested) return <Button data-forecast="" ref={node => {
    if (node && old?.source.proposalId === value.id && old.day === day &&
      visit.point?.receipt?.requestId === receipt.requestId) visit.restore(node);
  }} onClick={() => request(true)}>查找本清单的累计预测</Button>;
  if (rows.data && !row) return <Typography role="status">当前页没有可用的预测，请从已存清单中查找。</Typography>;
  if (rows.error && (visit.point?.receipt?.requestId === receipt.requestId || ![401, 403, 404].includes(rows.status ?? 0))) return <Alert id="saved-query-error" tabIndex={-1}
    severity="warning" action={<Button onClick={rows.invalidate}>重新查询</Button>}>暂时无法核对已存清单。</Alert>;
  return row ? <ForecastLink session={session} visit={visit} ticket={proposalTicket(scope, row, page)} receipt={receipt} /> : null;
}
