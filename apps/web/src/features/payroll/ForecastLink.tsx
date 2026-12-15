import { Link } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { sameSource } from './forecastVisit';
import { forecastLocation, type Ticket } from './forecastModel';
import type { useOriginalVisit } from './EvidenceReturn';

export type ForecastOrigin = { session: Models['Principal']; visit: ReturnType<typeof useOriginalVisit> };

export function ForecastLink({ visit, ticket, receipt }: ForecastOrigin & {
  ticket: Ticket; receipt?: Models['CommandReceipt'];
}) {
  const point = visit.point;
  return <Link data-forecast="" to={forecastLocation(ticket)} state={{ fromForecastSource: true }}
    ref={node => {
      const old = point?.ticket;
      if (node && old && sameSource(ticket.source, old.source) && old.order === ticket.order &&
        old.day === ticket.day && (!old.recordedAt || old.recordedAt === ticket.recordedAt) && old.page === ticket.page &&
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
      if (!receipt) {
        const url = new URL(window.location.href);
        if (ticket.source.candidateId) {
          // Pin the sole candidate too. A reload or a history cache eviction
          // must not make a later sole candidate actionable in its place.
          url.searchParams.set('candidate', ticket.source.candidateId);
          url.searchParams.set('month', ticket.source.month);
        }
        window.history.replaceState({ ...window.history.state, forecastReturn: link.search }, '', url);
      }
      visit.leaving(event, { ticket, reference: 'forecast', receipt, scrollTop, expanded });
    }}>{ticket.source.candidateId ? '按候选查累计预测' : '按清单查累计预测'}</Link>;
}
