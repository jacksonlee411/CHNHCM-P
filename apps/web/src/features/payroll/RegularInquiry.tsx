import { useLayoutEffect, useState } from 'react';
import { Alert, Button, Typography } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, RecordPage } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { Link, useLocation } from 'react-router-dom';
import { usePageTitle } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { ObligationOriginal } from './ObligationOriginal';
import { Assessment } from './Assessment';
import { settlementTarget } from './settlementTarget';
import { LinkedOpening } from './OpeningDetails';
import { BalanceDesk, OpeningLookup } from './BalanceDesk';
import { ContributionItems } from './ContributionItems';
import { checkAccount } from './contributionTarget';
import { regularMenu } from './regularMenu';
import { useRegularWorkspace, useVerifiedPicks } from './regularReads';
import { RegularSelection } from './RegularSelection';
import type { Picks, Stage } from './sourceSelection';
import { yuan } from './settlementAmount';
import { EvidenceContext, useEvidenceReturn, useEvidenceFallback } from './EvidenceReturn';
import { SourceDesk } from './SourceDesk';
import { PaymentProof } from './PaymentProof';
import { IncomeControl } from './IncomeControl';

type Page = 'assessments' | 'balances' | 'obligations' | 'ledgers' | 'commitments';
type Props = { session: Models['Principal']; page: Page };

const order: Record<Page, Stage[]> = {
  assessments: [['withholding', '扣缴范围'], ['person', '人员'], ['assignment', '任职']],
  balances: [['payer', '薪资责任主体'], ['person', '人员']],
  obligations: [['account', '经办账户'], ['person', '人员'], ['assignment', '任职']],
  ledgers: [['withholding', '扣缴范围'], ['person', '人员'], ['ledger', '税务累计账']],
  commitments: [['withholding', '扣缴范围'], ['person', '人员'], ['commitment', '所得确认控制记录']],
};

export function RegularInquiry({ session, page }: Props) {
  const { label, domain, capability } = regularMenu[page];
  usePageTitle(label);
  const location = useLocation();
  const [day, date] = useState(() => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date()));
  const evidence = useEvidenceReturn();
  const [visit, replaceScope] = useState(() => crypto.randomUUID());
  const [editing, edit] = useState(false);
  const [restricted, restrict] = useState(false);
  const [selection, update] = useState<Picks>({});
  function pick(next: Picks) { restrict(false); evidence.clear(); replaceScope(crypto.randomUUID()); update(next); }
  const params = new URLSearchParams(location.search);
  const task = page === 'assessments' ? 'tax' : page === 'obligations' ? 'contribution' : '';
  const assessment = !!task && params.get('task') === task;
  const original = page === 'obligations' && params.has('item');
  const proof = page === 'obligations' && !!location.search && !params.has('task') && !original;
  const payment = page === 'commitments' && !!location.search;
  const batch = page === 'balances' && /^\?batch=[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(location.search)
    ? location.search.slice(7) : '';
  const access = useRegularWorkspace(session, domain, !!batch || payment || !location.search);
  const allowed = access.data?.capabilities[capability]?.allowed;
  const checked = useVerifiedPicks(domain, selection, allowed);
  const picks = checked.data ?? {};
  const transient = page === 'balances' && !!access.error && (!access.status || access.status >= 500);
  const denied = (!transient && !!access.error) || (!!access.data && !allowed);
  useLayoutEffect(() => { edit(false); }, [location.key]);
  useLayoutEffect(() => {
    if (!location.search && (denied || (checked.error && !checked.unavailable))) evidence.restore(document.querySelector<HTMLElement>('.object-page [role="alert"]'));
    if (checked.unavailable) restrict(true);
    if (denied || checked.unavailable) {
      edit(false);
      update({});
      if (location.search) evidence.restrict();
      else if (!checked.unavailable) evidence.clear();
    }
  }, [denied, checked.unavailable, checked.error, location.key]);
  if (original && !params.has('task')) return <ObligationOriginal key={location.key} session={session} />;
  if (assessment && !settlementTarget(params).invalidTarget &&
      [...params.keys()].every(k => ['task', 'assignment', 'revision', 'month'].includes(k)))
    return <Assessment key={location.key} session={session} />;
  if (proof) return <SourceDesk session={session} page="proofs" back="/contribution/obligations" />;
  const error = location.search && !payment && !proof && !batch ? '链接中的条件无法核对，请从菜单重新进入。'
    : access.status === 404 || (access.data && !allowed) ? '当前不可查看。' : access.error;
  return <RecordPage bodyLabel={label + '正文'} ready={!!access.data || !!error}
    identity={<Typography component="h1" className="record-control-name">{label}</Typography>}
    actions={page === 'ledgers' && allowed && <Button component={Link} to="/tax/opening-balances">个税期初</Button>}
    notices={error && <Alert severity="error" tabIndex={-1} action={!location.search && <Button onClick={access.invalidate}>重新读取</Button>}>{error}</Alert>}>
    {allowed && payment && <PaymentProof />}
    {!payment && !proof && (!location.search || batch) && <EvidenceContext.Provider value={evidence}><ObjectForm>
      {page === 'balances' && !denied && !editing && <>
        <OpeningLookup paused={!allowed} action="opening" session={session} invalidate={access.invalidate} />
        <OpeningLookup paused={!allowed} action="correct" session={session} invalidate={access.invalidate} />
      </>}
      {allowed && !editing && restricted && !checked.error &&
        <Alert severity="warning" tabIndex={-1} ref={node => evidence.restore(node)}>
          原选择已变化或不再可查看，请重新选择。
        </Alert>}
      {allowed && !editing && !checked.unavailable && checked.error && <Alert severity="warning" tabIndex={-1} action={<>
        <Button onClick={checked.invalidate}>重新读取</Button>
        <Button onClick={() => pick({})}>重新选择</Button>
      </>}>{checked.error}</Alert>}
      {allowed && checked.data && <>
      {!batch && !editing && <ObjectDetailSection title="查询条件">
        <ObjectTextField type="date" label="业务日期" value={day} required onChange={e => { date(e.target.value); pick({}); }} />
        <RegularSelection domain={domain} order={order[page]} day={(page === 'balances' || task) && day ? day.slice(0, 7) + '-01' : day} picks={picks} change={pick} />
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
        <TaxLedger key={JSON.stringify([day, selection])} id={selection.ledger.id}
          scopeId={selection.withholding.id} personId={selection.person.id}
          year={day.slice(0, 4)} opening={selection.ledger.revision} paused={!allowed || !picks.ledger} />}
      {batch && !selection.person && allowed && <LinkedOpening id={batch} />}
      {page === 'balances' && (!location.search || batch) && selection.payer && selection.person && !denied && !checked.unavailable &&
        <BalanceDesk key={JSON.stringify([day, selection])} session={session} edit={edit} id={batch}
          visit={visit} opening={picks.person?.capabilities?.opening?.allowed === true}
          day={day.slice(0, 7) + '-01'} party={{ payerId: selection.payer.id, personId: selection.person.id, month: day.slice(0, 7) }}
          capabilities={allowed && picks.person && picks.payer ? access.data?.capabilities : undefined}
          retry={() => { checked.invalidate(); access.invalidate(); }} selectionError={checked.error || access.error} />}
      {selection.commitment && !denied && !checked.unavailable && page === 'commitments' && <IncomeControl key={JSON.stringify([day, selection])}
        paused={!allowed || !picks.commitment} id={selection.commitment.id} session={session} />}
    </ObjectForm></EvidenceContext.Provider>}
  </RecordPage>;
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

function TaxLedger({ id, scopeId, personId, year, opening, paused }: {
  id: string; scopeId: string; personId: string; year: string; opening?: string; paused: boolean;
}) {
  const [sequence, edit] = useState('');
  const [throughSequence, select] = useState<number>();
  const [problem, warn] = useState(false);
  const view = useRead(paused ? undefined : JSON.stringify([id, scopeId, personId, year, opening, throughSequence]), async () => {
    const ledger = unwrap(await api.GET('/api/v1/tax/ledgers/{id}', {
      params: { path: { id }, query: { throughSequence } },
    }));
    if (!Number.isSafeInteger(ledger.throughSequence) || ledger.id !== id || ledger.personId !== personId ||
        ledger.scopeId !== scopeId || ledger.year !== year || !ledger.openingRevision ||
        (opening && ledger.openingRevision !== opening) ||
        (throughSequence != null && throughSequence !== ledger.throughSequence))
      throw Error('未能核对人员、扣缴范围、年度或账序，请重新查询。');
    return ledger;
  }, 'fresh');
  if (paused) return null;
  const data = view.data;
  function search(value: string) {
    const q = value.trim();
    if (q && (!/^[1-9]\d*$/.test(q) || !Number.isSafeInteger(Number(q)))) { warn(true); return; }
    warn(false);
    edit(q);
    select(q ? Number(q) : undefined);
    view.invalidate();
  }
  return <>
    <form onSubmit={event => { event.preventDefault(); search(sequence); }}>
      <ObjectTextField label="查询截至账序" value={sequence} onChange={event => {
        warn(false);
        edit(event.target.value);
      }} />
      <Button type="submit">查询税务累计账</Button>
      <Button onClick={() => search('')}>查看当前账</Button>
    </form>
    {problem && <Alert severity="error">请输入可准确表示的正整数账序。</Alert>}
    {view.error && <Alert severity="error" action={<Button onClick={view.invalidate}>重新读取</Button>}>{view.error}</Alert>}
    {data && <ObjectDetailSection title={year + (throughSequence ? ' 年税务累计账原版' : ' 年税务累计账')}>
      {String(throughSequence ?? '') !== sequence.trim() &&
        <Typography role="status">查询条件有改动，下方仍是上次查询结果。</Typography>}
      <ObjectDetailField label="状态">{data.status === 'confirmed' ? '已确认' : data.status === 'pending'
        ? '有待确认所得' : data.status === 'invalid' ? '已失效，请核对' : '待核'}</ObjectDetailField>
      <ObjectDetailField label="期初修订">{data.openingRevision}</ObjectDetailField>
      <ObjectDetailField label="截至账序">{data.throughSequence}</ObjectDetailField>
      {data.incomeDate && <ObjectDetailField label="所得确认日">{data.incomeDate}</ObjectDetailField>}
      <ObjectDetailField label="累计收入">{yuan(data.incomeCents)}</ObjectDetailField>
      <ObjectDetailField label="累计减除费用">{yuan(data.expensesCents)}</ObjectDetailField>
      <ObjectDetailField label="累计专项扣除">{yuan(data.specialCents)}</ObjectDetailField>
      <ObjectDetailField label="累计专项附加扣除">{yuan(data.additionalCents)}</ObjectDetailField>
      <ObjectDetailField label="累计已预扣税额">{yuan(data.withheldCents)}</ObjectDetailField>
    </ObjectDetailSection>}
  </>;
}
