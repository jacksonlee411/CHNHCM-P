import { useGroupOrigin } from './GroupSourceLinks';
import { PayrollRecordPage } from './PayrollRecordPage';
import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, Typography } from '@mui/material';
import { ObjectDetailSection, ObjectForm, ObjectTextField } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { Link, useLocation } from 'react-router-dom';
import { usePageTitle } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { ObligationOriginal } from './ObligationOriginal';
import { Assessment } from './Assessment';
import { settlementTarget } from './settlementTarget';
import { usePriorRequest } from './PriorRequest';
import { LinkedOpening, VerifiedBatch } from './OpeningDetails';
import { BalanceDesk, OpeningLookup } from './BalanceDesk';
import { ContributionItems } from './ContributionItems';
import { checkAccount } from './contributionTarget';
import { waitForFocus } from './sourceLocation';
import { regularMenu } from './regularMenu';
import { useRegularWorkspace, useVerifiedPicks } from './regularReads';
import { RegularSelection } from './RegularSelection';
import type { Picks, Stage } from './sourceSelection';
import { TaxLedger, type LedgerPosition } from './TaxLedger';
import { EvidenceContext, useEvidenceReturn, useEvidenceFallback, useOriginalVisit, payrollScroller } from './EvidenceReturn';
import { SourceDesk } from './SourceDesk';
import { PaymentProof } from './PaymentProof';
import { IncomeControl } from './IncomeControl';

type Page = 'assessments' | 'balances' | 'obligations' | 'ledgers' | 'commitments';
type Props = { session: Models['Principal']; page: Page; ledgerAccess?: ReturnType<typeof useRegularWorkspace> };

const order: Record<Page, Stage[]> = {
  assessments: [['withholding', '扣缴范围'], ['person', '人员'], ['assignment', '任职']],
  balances: [['payer', '薪资责任主体'], ['person', '人员']],
  obligations: [['account', '经办账户'], ['person', '人员'], ['assignment', '任职']],
  ledgers: [['withholding', '扣缴范围'], ['person', '人员'], ['ledger', '税务累计账']],
  commitments: [['withholding', '扣缴范围'], ['person', '人员'], ['commitment', '所得确认控制记录']],
};

export function RegularInquiry({ session, page, ledgerAccess }: Props) {
  const { label, domain, capability } = regularMenu[page];
  usePageTitle(label);
  const location = useLocation();
  const groupOrigin = useGroupOrigin(session);
  const origin = useOriginalVisit(session, page === 'ledgers');
  const prior = page === 'ledgers' ? origin.point?.ledger : undefined;
  const [position, locate] = useState<LedgerPosition>(() => prior?.position ?? {});
  const [ledgerRefused, refuseLedger] = useState(false);
  const [ledgerReady, setLedgerReady] = useState(false);
  const pending = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  useLayoutEffect(() => () => pending.current?.release(), []);
  function beginQuery() {
    if (page !== 'ledgers') return;
    pending.current?.release();
    pending.current = waitForFocus();
  }
  function finishQuery(target: HTMLElement | null) {
    if (!target || !pending.current) return;
    pending.current.focus(target);
    pending.current.release();
    pending.current = undefined;
  }
  function moveLedger(next: LedgerPosition) {
    locate(next);
    origin.updateLedger?.(next);
  }
  const [day, date] = useState(() => prior?.day ?? new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date()));
  const evidence = useEvidenceReturn();
  const [visit, replaceScope] = useState(() => crypto.randomUUID());
  const [editing, edit] = useState(false);
  const [restricted, restrict] = useState(false);
  useLayoutEffect(() => {
    if (page === 'commitments' && !location.search && restricted && evidence.point)
      evidence.restore(document.getElementById('income-reselect'));
  }, [page, location.key, restricted, evidence]);
  const [selection, update] = useState<Picks>(() => prior?.selection ?? {});
  function pick(next: Picks) {
    if (page === 'ledgers') { locate({}); setLedgerReady(false); origin.clear(); }
    restrict(false); evidence.clear(); replaceScope(crypto.randomUUID()); update(next);
  }
  function forgetLedger(status?: number) {
    if (status === 401 || status === 403) {
      refuseLedger(true);
      ledgerAccess?.invalidate();
    }
    origin.restrict();
    locate({});
    update({});
    restrict(true);
  }
  const params = new URLSearchParams(location.search);
  const task = page === 'assessments' ? 'tax' : page === 'obligations' ? 'contribution' : '';
  const assessment = !!task && params.get('task') === task;
  const original = page === 'obligations' && params.has('item');
  const proof = page === 'obligations' && !!location.search && !params.has('task') && !original;
  const payment = page === 'commitments' && !!location.search;
  const batch = page === 'balances' && /^\?batch=[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(location.search)
    ? location.search.slice(7) : '';
  const local = useRegularWorkspace(session, domain, !ledgerAccess && (!!batch || payment || !location.search));
  const access = ledgerAccess ?? local;
  const allowed = !ledgerRefused && access.data?.capabilities?.[capability]?.allowed === true && (!ledgerAccess || !location.search);
  const checked = useVerifiedPicks(domain, selection, allowed);
  const picks = checked.data ?? {};
  const priorCheck = usePriorRequest(access.key, () => { access.invalidate(); checked.invalidate(); }, !!access.key && !editing);
  const current = allowed && !priorCheck.active;
  const transient = (page === 'balances' || page === 'ledgers') && !!access.error &&
    (!access.status || access.status === 409 || access.status >= 500);
  const denied = ledgerRefused || (!transient && !!access.error) || (!!access.data && !allowed);
  useLayoutEffect(() => { edit(false); }, [location.key]);
  useLayoutEffect(() => {
    if (!location.search && (denied || (checked.error && !checked.unavailable))) evidence.restore(document.querySelector<HTMLElement>('.object-page [role="alert"]'));
    if (checked.unavailable || (payment && denied && evidence.point)) restrict(true);
    if (denied || checked.unavailable) {
      edit(false);
      update({});
      if (location.search) evidence.restrict();
      else if (!checked.unavailable) evidence.clear();
    }
  }, [denied, checked.unavailable, checked.error, location.key]);
  useLayoutEffect(() => {
    if (page !== 'ledgers') return;
    if (checked.status === 401 || checked.status === 403) {
      forgetLedger(checked.status);
      return;
    }
    if (access.error || denied || (checked.error && !checked.unavailable)) {
      const alert = document.querySelector<HTMLElement>('.object-page [role="alert"]');
      finishQuery(alert);
      origin.restore(alert);
    } else if (restricted && allowed) {
      const alert = document.getElementById('ledger-unavailable');
      finishQuery(alert);
      origin.restore(alert);
    } else if (allowed && checked.data && !selection.ledger && !checked.unavailable) {
      const link = document.getElementById('tax-opening-link');
      finishQuery(link);
      origin.restore(link);
    }
    if (denied || checked.unavailable) { origin.restrict(); locate({}); }
  }, [access.error, denied, checked.status, checked.error, checked.unavailable, allowed, restricted, !!checked.data]);
  if (original && !params.has('task')) return <ObligationOriginal key={location.key} session={session} />;
  if (assessment && !settlementTarget(params).invalidTarget &&
      [...params.keys()].every(k => ['task', 'assignment', 'revision', 'month'].includes(k)))
    return <Assessment key={location.key} session={session} />;
  if (proof) return <SourceDesk session={session} page="proofs" back="/contribution/obligations" />;
  const error = location.search && !payment && !proof && !batch ? '链接中的条件无法核对，请从菜单重新进入。'
    : ledgerRefused || access.status === 404 || (access.data && !allowed) ? '当前不可查看。' : access.error;
  return <PayrollRecordPage bodyLabel={label + '正文'} ready={!!error || (!!access.data && (!ledgerAccess || !!checked.error || (!!checked.data && (!selection.ledger || ledgerReady))))}
    identity={<Typography component="h1" className="record-control-name">{label}</Typography>}
    actions={<>
      {groupOrigin && <Button onClick={groupOrigin.back}>返回整组核算</Button>}
      {page === 'ledgers' && allowed && <Button id="tax-opening-link" component={Link} to="/tax/opening-balances"
      state={{ ledgerKey: location.key }} onClick={event => origin.leaving(event, {
        reference: 'tax-opening-link', ledger: { index: window.history.state?.idx, day, selection, position },
        scrollTop: payrollScroller()?.scrollTop,
      })}>个税期初</Button>}
    </>}
    notices={!payment && error && <Alert data-prior-error severity="error" tabIndex={-1} action={!location.search && <Button onClick={() => { beginQuery(); refuseLedger(false); access.invalidate(); }}>重新读取</Button>}>{error}</Alert>}>
    {payment && <PaymentProof allowed={allowed} failure={error || undefined} retry={access.invalidate} />}
    {!payment && !proof && (!location.search || batch) && <EvidenceContext.Provider value={evidence}><ObjectForm>
      {priorCheck.panel(receipt => <VerifiedBatch receipt={receipt} />)}
      {page === 'balances' && !denied && !editing && <>
        <OpeningLookup recovery={priorCheck.callbacks} paused={!current} action="opening" session={session} invalidate={access.invalidate} />
        <OpeningLookup recovery={priorCheck.callbacks} paused={!current} action="correct" session={session} invalidate={access.invalidate} />
      </>}
      {current && !editing && restricted && !checked.error &&
        <Alert data-prior-error severity="warning" tabIndex={-1} id={page === 'ledgers' ? 'ledger-unavailable' : page === 'commitments' ? 'income-reselect' : undefined}
          ref={node => evidence.restore(node)}>
          原选择已变化或不再可查看，请重新选择。
        </Alert>}
      {current && !editing && !checked.unavailable && checked.error && <Alert severity="warning" tabIndex={-1} action={<>
        <Button onClick={() => { beginQuery(); checked.invalidate(); }}>重新读取</Button>
        <Button onClick={() => { beginQuery(); pick({}); }}>重新选择</Button>
      </>}>{checked.error}</Alert>}
      {current && checked.data && <>
      {!batch && !editing && <ObjectDetailSection title="查询条件">
        <ObjectTextField type="date" label="业务日期" value={day} required onChange={e => { date(e.target.value); pick({}); }} />
        <RegularSelection domain={domain} order={order[page]} day={(page === 'balances' || task) && day ? day.slice(0, 7) + '-01' : day} picks={picks} change={pick}
          onDenied={page === 'ledgers' ? status => {
            if (status !== 404 || Object.keys(selection).length) forgetLedger(status);
          } : undefined} />
      </ObjectDetailSection>}
      {task && picks.assignment && picks.person && picks.person.id === picks.assignment.personId &&
        picks.assignment.id === picks.assignment.assignmentId &&
        <Link to={'?' + new URLSearchParams({ task, assignment: picks.assignment.id, month: day.slice(0, 7) })}
          ref={node => { if (evidence.point?.reference === 'assignment') evidence.restore(node); }}
          onClick={event => evidence.leaving(event, { reference: 'assignment' })}
          state={{ fromPayroll: true, returnLabel: '返回' + label }}>{page === 'assessments' ? '查看任职税务评估' : '查看任职参缴义务'}</Link>}
      {picks.person && picks.account && page === 'obligations' && <AccountObligations
        key={JSON.stringify([day, picks])} accountId={picks.account.id} personId={picks.person.id} month={day.slice(0, 7)} />}
      </>}
      {page === 'ledgers' && !location.search && !denied && !checked.unavailable &&
        selection.ledger && selection.withholding && selection.person &&
        <TaxLedger key={JSON.stringify([day, selection])} position={position} change={moveLedger}
          ready={setLedgerReady} verify={() => { beginQuery(); checked.invalidate(); }} finish={finishQuery}
          query={{ id: selection.ledger.id, scopeId: selection.withholding.id, personId: selection.person.id,
            year: day.slice(0, 4), opening: selection.ledger.revision }}
          paused={!allowed || !picks.ledger} denied={forgetLedger} restore={origin.restore} />}
      {batch && !selection.person && current && <LinkedOpening id={batch} />}
      {page === 'balances' && (!location.search || batch) && selection.payer && selection.person && !denied && !checked.unavailable &&
        <BalanceDesk returning={priorCheck.returning} key={JSON.stringify([day, selection])} session={session} edit={edit} id={batch}
          visit={visit} opening={picks.person?.capabilities?.opening?.allowed === true}
          day={day.slice(0, 7) + '-01'} party={{ payerId: selection.payer.id, personId: selection.person.id, month: day.slice(0, 7) }}
          capabilities={current && picks.person && picks.payer ? access.data?.capabilities : undefined}
          retry={() => { checked.invalidate(); access.invalidate(); }} selectionError={checked.error || access.error} />}
      {selection.commitment && !denied && !checked.unavailable && page === 'commitments' && <IncomeControl key={JSON.stringify([day, selection])}
        paused={!allowed || !picks.commitment} id={selection.commitment.id} session={session} />}
    </ObjectForm></EvidenceContext.Provider>}
  </PayrollRecordPage>;
}

export function AccountObligations(selected: { accountId: string; personId: string; month: string }) {
  const { accountId, personId, month } = selected;
  const view = useRead(JSON.stringify(selected), async () => checkAccount(unwrap(await api.GET(
    '/api/v1/contribution/accounts/{accountId}/obligations',
    { params: { path: { accountId }, query: { personId, month } } },
  )), selected), 'fresh');
  useEvidenceFallback(!!view.data || !!view.error, !!view.error);
  if (view.error) return <Alert severity="error" action={<Button onClick={view.invalidate}>重新读取</Button>}>
    {view.status === 404 ? '没有可查看的参缴义务。' : view.error}
  </Alert>;
  if (!view.data) return null;
  return <ContributionItems view={view.data} />;
}
