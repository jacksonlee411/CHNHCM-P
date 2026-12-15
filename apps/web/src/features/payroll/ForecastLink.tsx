import { useState } from 'react';
import { Link } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { chooseForecast, sameSource, type Ticket } from './forecastVisit';
import type { useOriginalVisit } from './EvidenceReturn';

export type ForecastOrigin = { session: Models['Principal']; visit: ReturnType<typeof useOriginalVisit> };

export function ForecastLink({ session, visit, ticket, receipt }: ForecastOrigin & {
  ticket: Ticket; receipt?: Models['CommandReceipt'];
}) {
  const [key] = useState(() => crypto.randomUUID());
  const point = visit.point;
  return <Link data-forecast="" to="/payroll/balances?forecast" state={{ forecast: key }}
    ref={node => {
      const old = point?.ticket;
      if (node && old && sameSource(ticket.source, old.source) && old.order === ticket.order &&
        old.day === ticket.day && old.recordedAt === ticket.recordedAt && old.page === ticket.page &&
        point.receipt?.requestId === receipt?.requestId) visit.restore(node);
    }}
    onClick={event => {
      if (event.button || event.altKey || event.ctrlKey || event.shiftKey || event.metaKey) return;
      const link = event.currentTarget;
      const scrollTop = link.closest('[data-page-scroll]')?.scrollTop;
      const expanded: number[] = [];
      link.closest('[data-forecast-area]')?.querySelectorAll('details').forEach((row, i) => {
        if (row.open) expanded.push(i);
      });
      chooseForecast(session, key, ticket);
      visit.leaving(event, { ticket, reference: 'forecast', receipt, scrollTop, expanded });
    }}>{ticket.source.candidateId ? '按候选查累计预测' : '按清单查累计预测'}</Link>;
}
