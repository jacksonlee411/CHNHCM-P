import { useState } from 'react';
import { Button, Stack } from '@mui/material';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { rememberDetailOpener } from '../../shared/navigation';
import { useRegularWorkspace } from './regularReads';
import { regularMenu } from './regularMenu';

type Principal = Models['Principal'];
type Person = Models['PayrollRosterPerson'];
// Only an in-memory history index is retained for the return. No names,
// amounts, employee keys, target URL or permission survives in this ticket.
const visits = new WeakMap<Principal, Map<string, number>>();
export function useGroupOrigin(session: Principal) {
  const route = useLocation();
  const navigate = useNavigate();
  const ticket = route.state?.groupOrigin;
  const index = visits.get(session)?.get(ticket);
  const distance = index === undefined ? 0 : window.history.state?.idx - index;
  if (!Number.isSafeInteger(distance) || distance < 1) return undefined;
  return { state: { groupOrigin: ticket }, back: () => navigate(-distance) };
}
export function GroupSourceLinks({
  session,
  member,
  period,
}: {
  session: Principal;
  member: Person;
  period: string;
}) {
  const [ticket] = useState(() => crypto.randomUUID());
  const tax = useRegularWorkspace(session, 'tax', true);
  const contribution = useRegularWorkspace(session, 'contribution', true);
  const links: { id: string; label: string; to: string }[] = [];
  const issue = member.outcome?.issueKind;
  const offer = (
    id: 'enrollments' | 'obligations' | 'identities' | 'deductions' | 'ledgers' | 'assessments',
  ) => {
    const entry = regularMenu[id];
    const view = entry.domain === 'tax' ? tax : contribution;
    if (view.data?.capabilities?.[entry.capability]?.allowed === true)
      links.push({ id, label: entry.label, to: entry.path });
  };
  if (issue === 'CONTRIBUTION') {
    offer('enrollments');
    offer('obligations');
  }
  if (issue === 'TAX') {
    offer('identities');
    offer('deductions');
    offer('ledgers');
    offer('assessments');
  }
  if (issue === 'ROSTER' || issue === 'WAGE' || issue === 'INCOME' || issue === 'PREVIOUS') {
    const seen = new Set<string>();
    for (const seg of member.segments) {
      if (seen.has(seg.assignmentId)) continue;
      seen.add(seg.assignmentId);
      const label = seg.recordNumber === 0 ? '主岗' : '兼岗 ' + seg.recordNumber + ' 的';
      links.push({
        id: 'term-' + seg.recordNumber,
        label: label + '工资',
        to: '/payroll/workbench?' + new URLSearchParams({ period, assignment: seg.assignmentId }),
      });
    }
  }
  if (!links.length) return null;
  return (
    <Stack direction="row" gap={1} flexWrap="wrap">
      {links.map(({ id, label, to }) => (
        <Button
          key={id}
          id={'roster-source-' + id}
          component={Link}
          to={to}
          state={{ groupOrigin: ticket }}
          onClick={(event) => {
            rememberDetailOpener(event);
            const index = window.history.state?.idx;
            if (!Number.isSafeInteger(index)) return;
            const map = visits.get(session) ?? new Map<string, number>();
            map.set(ticket, index);
            visits.set(session, map);
          }}
        >
          办理{label}
        </Button>
      ))}
    </Stack>
  );
}
