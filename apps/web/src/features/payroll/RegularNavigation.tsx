import { useLayoutEffect } from 'react';
import { clearEnrollments } from './enrollmentVisit';
import { clearLedgerVisits } from './EvidenceReturn';
import { Alert, Button } from '@mui/material';
import { Route, useLocation } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { regularEntries, regularMenu, type RegularArea, type RegularPage } from './regularMenu';
import { useNavigationWorkspace, type useRegularWorkspace } from './regularReads';
import { ForecastDesk } from './ForecastDesk';
import { RegularInquiry } from './RegularInquiry';
import { SourceDesk } from './SourceDesk';

const sourceRoutes = {
  definitions: regularMenu.definitions.path,
  registrations: regularMenu.registrations.path,
  taxPolicies: regularMenu.taxPolicies.path,
  identities: regularMenu.identities.path,
  deductions: regularMenu.deductions.path,
  openings: '/tax/opening-balances',
  accounts: regularMenu.accounts.path,
  contributionPolicies: regularMenu.contributionPolicies.path,
  enrollments: regularMenu.enrollments.path,
  proofs: '/contribution/proofs',
};
const inquiries = ['assessments', 'balances', 'obligations', 'ledgers', 'commitments'] as const;
const pages: RegularPage[] = [
  'balances', 'definitions', 'registrations', 'taxPolicies', 'identities', 'deductions', 'ledgers', 'assessments', 'commitments',
  'accounts', 'contributionPolicies', 'enrollments', 'obligations',
];

export function useRegularNavigation(session: Models['Principal'] | null, path: string, visit: string) {
  const payroll = useNavigationWorkspace(session, 'payroll', path.startsWith('/payroll/') ? visit : undefined);
  const tax = useNavigationWorkspace(session, 'tax', path.startsWith('/tax/') || path === '/payroll/settlement' ? visit : undefined);
  useLayoutEffect(() => {
    if (session && ((tax.data && tax.data.capabilities?.['tax.read']?.allowed !== true) ||
        [401, 403, 404].includes(tax.status ?? 0))) clearLedgerVisits(session);
  }, [session, tax.data, tax.status]);
  const contribution = useNavigationWorkspace(session, 'contribution',
    path.startsWith('/contribution/') || path === '/payroll/settlement' ? visit : undefined);
  useLayoutEffect(() => {
    if (session && ((contribution.data && contribution.data.capabilities?.['contribution.read']?.allowed !== true) ||
        [401, 403, 404].includes(contribution.status ?? 0))) clearEnrollments(session);
  }, [session, contribution.data, contribution.status]);
  const active = path === sourceRoutes.proofs ? regularMenu.enrollments :
    path === sourceRoutes.openings ? regularMenu.ledgers :
      pages.map(page => regularMenu[page]).find(item => item.path === path);
  const entries = (area: RegularArea) => regularEntries({
    payroll: payroll.data, tax: tax.data, contribution: contribution.data,
  }, pages, area);
  function section(area: RegularArea) {
    const items = entries(area);
    return items.length ? [{ label: area, items }] : [];
  }
  return {
    workspaces: { tax, payroll, contribution },
    sections: [...section('个税扣缴'), ...section('参缴')],
    active, entries,
    refresh() { payroll.refresh(); tax.refresh(); contribution.refresh(); },
    notices: [tax, contribution, payroll].map((view, i) => view.error && view.status !== 404 && view.status !== 403 &&
      <Alert key={i} severity="warning" action={<Button onClick={view.invalidate}>重新读取</Button>}>
        {['个税扣缴', '参缴', '工资累计'][i]}菜单暂时无法读取。
      </Alert>),
  };
}

type TaxWorkspace = ReturnType<typeof useRegularWorkspace>;

function LedgerRoute({ session, access }: { session: Models['Principal']; access: TaxWorkspace }) {
  const route = useLocation();
  return <RegularInquiry key={route.key} session={session} page="ledgers" ledgerAccess={access} />;
}

function BalanceRoute({ session }: { session: Models['Principal'] }) {
  const route = useLocation();
  return new URLSearchParams(route.search).has('forecast') ? <ForecastDesk key={route.key} session={session} /> :
    <RegularInquiry session={session} page="balances" />;
}

export function regularRoutes(session: Models['Principal'], tax: TaxWorkspace) {
  const prefix = JSON.stringify([session.instanceId, session.subjectId]);
  return [
    ...(Object.keys(sourceRoutes) as (keyof typeof sourceRoutes)[]).map(page =>
      <Route key={page} path={sourceRoutes[page]} element={<SourceDesk key={prefix + page} session={session} page={page}
        ledgerAccess={page === 'openings' ? tax : undefined} />} />),
    ...inquiries.map(page =>
      <Route key={page} path={regularMenu[page].path} element={page === 'balances' ?
        <BalanceRoute key={prefix + page} session={session} /> : page === 'ledgers' ?
        <LedgerRoute key={prefix + page} session={session} access={tax} /> :
        <RegularInquiry key={prefix + page} session={session} page={page} />} />),
  ];
}
