import { BonusStatementButton } from './BonusStatementButton';
import { candidateSource } from './forecastModel';
import { sameSource } from './forecastVisit';
import { ForecastLink } from './ForecastLink';
import { useOriginalVisit } from './EvidenceReturn';
import { PrepareDesk } from './PrepareDesk';
import { useRegularWorkspace } from './regularReads';
import { usePriorRequest } from './PriorRequest';
import { SavedWage } from './SavedWage';
import { useBonusAction } from './useBonusAction';
import { useSealAction } from './useSealAction';
import { ProposalDesk } from './ProposalDesk';
import { RegularTotals } from './RegularTotals';
import { yuan } from './settlementAmount';
import { originalNumber, resultName } from './trialLine';
import { basePayOriginalPath } from '../compensation/basePay';
import { bonusRosterPath } from '../compensation/BonusCycles';
import { type MouseEvent, useLayoutEffect, useRef } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, recordedTime } from '@chnhcm/ui';
import { rememberDetailOpener, useDetailOpener, usePageTitle } from '../../shared/navigation';
import { usePayrollRead } from './regularReads';
import {
  SettlementPageFrame,
  useSettlementCommand,
  useSettlementLocation,
  settlementLink,
  type Operator,
} from './SettlementForm';
import { selectDeskRow, selectSettlement } from './settlementTarget';
import { readableBasis } from './statutoryOriginal';
import { TimeRecord } from './TimeRecord';
import { Assessment } from './Assessment';
import { Fulfillment } from './Fulfillment';

function InvalidSettlement({ worktime }: { worktime: boolean }) {
  usePageTitle(worktime ? '无法定位假勤记录' : '无法定位工资记录');
  return (
    <Alert severity="error" role="alert">
      {worktime ? '无法定位假勤记录，请从原页面重新选择任职、月份和事项。'
        : '无法定位所选工资记录，请核对任职、工资期和原件。'}
      <Link to="/payroll/workbench">返回工资工作台</Link>
    </Alert>
  );
}

export function WageOperations({ session }: { session: Operator }) {
  const { key: visit, state } = useLocation();
  const { task, assignmentId, periodId, month, revision, resultId, invalidOriginal, invalidTarget, invalidWorktimeTarget } = useSettlementLocation();
  if (invalidTarget) return <InvalidSettlement worktime={invalidWorktimeTarget} />;
  // Correcting a stale hint on this desk should not remount its selectors.
  // New visits still take their own month; reads use the actual URL below.
  const monthKey = task === 'results' ? state?.settlementMonthKey ?? month : month;
  const key = JSON.stringify([session.instanceId, session.subjectId, task, assignmentId, periodId, monthKey, revision,
    task === 'results' ? '' : resultId, invalidOriginal]);
  if (task === 'attendance' || task === 'absence') {
    // Keep only the return locator across a month’s linked attendance and absence originals.
    const source = [session.instanceId, session.subjectId, assignmentId, periodId, month, resultId, invalidOriginal];
    return <TimeRecord key={JSON.stringify(source)} session={session} />;
  }
  if (task === 'proposal') return <ProposalDesk key={key + visit} session={session} />;
  if (task === 'prepare') return <PrepareDesk key={key + visit} session={session} />;
  if (task === 'tax' || task === 'contribution') return <Assessment key={key + visit} session={session} />;
  if (task === 'payment' || task === 'cost') return <Fulfillment key={key} session={session} />;
  return <Settlements key={key} session={session} />;
}
const desk = '/api/v1/payroll/assignments/{assignmentId}/settlement';
const operations = {
  confirm: '/api/v1/payroll/assignments/{assignmentId}/settlement/confirm',
  cancel: '/api/v1/payroll/assignments/{assignmentId}/settlement/cancel',
} as const;
const names: Record<string, string> = {
  PENDING: '待确认',
  CONFIRMED: '已确认',
  CANCELLED: '已取消',
  SEALED: '正式封存',
  BASIC: '基本工资',
  BONUS: '一次性奖金',
  ALLOWANCE: '津贴',
  ABSENCE: '无薪缺勤',
  MEAL: '出勤餐补',
};
function rememberSelection(event: MouseEvent<HTMLElement>, slot: 'result' | 'candidate', id: string, month: string) {
  rememberDetailOpener(event);
  if (event.button || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
  const url = new URL(window.location.href);
  url.searchParams.set(slot, id);
  url.searchParams.set('month', month);
  window.history.replaceState(window.history.state, '', url);
}

function SettlementAmounts({ v, selection }: { v: Models['WageSettlement']; selection: 'candidate' | 'result' }) {
  const details = useRef<HTMLDetailsElement>(null);
  const route = useLocation(), navigation = useNavigationType();
  useLayoutEffect(() => {
    const opener = route.state?.detailReturn || (navigation === 'POP' && window.history.state?.detailOpener);
    if (opener && details.current?.contains(document.getElementById(opener))) details.current.open = true;
  }, [navigation, route.key, route.state, v.id]);
  const rememberSource = (event: MouseEvent<HTMLElement>) => rememberSelection(event, selection, v.id, v.month);
  // Reopen the original employee only for this result and its exact
  // payroll group. The destination always rechecks current access.
  function groupTarget(group: Models['PayrollGroupSealLink']) {
    const source = route.state?.groupSource;
    const prior = new URLSearchParams(source?.result === v.id ? source.search : '');
    const same = prior.get('groupId') === group.groupId && prior.get('payerId') === group.payerId &&
      (prior.get('groupPeriod') || prior.get('period')) === group.periodId &&
      prior.get('rosterPerson') === v.personId &&
      (!prior.has('rosterVersion') || prior.get('rosterVersion') === group.revision);
    const query = same ? prior : new URLSearchParams();
    query.set('groupRun', '1');
    query.set('groupPeriod', group.periodId);
    query.set('payerId', group.payerId);
    query.set('groupId', group.groupId);
    query.set('rosterVersion', group.revision);
    query.set('census', group.revision);
    return {
      to: '/payroll/workbench?' + query,
      state: same ? { detailReturn: 'payroll-group-result-' + v.id } : undefined,
    };
  }
  return (
    <>
      {v.regular?.seals?.map(group=>(
        <ObjectDetailField key={group.sealId} label="整组正式号">
          <Button component={Link} id={'payroll-group-seal-' + group.sealId} onClick={rememberSource}
            {...groupTarget(group)}>{group.sealId}</Button>
        </ObjectDetailField>
      ))}
      {v.regular ? <RegularTotals data={v.regular} proposed={selection === 'candidate'} /> : <>
      <ObjectDetailField label="应计毛薪">{yuan(v.grossCents)}</ObjectDetailField>
      <ObjectDetailField label={selection === 'candidate' ? '个人拟扣' : '个人实扣'}>{yuan(v.contribution.amountCents)}</ObjectDetailField>
      <ObjectDetailField label="适用税额">{yuan(v.tax.amountCents)}</ObjectDetailField>
      <ObjectDetailField label="净薪合计">{yuan(v.netCents)}</ObjectDetailField>
      <ObjectDetailField label="本次净薪变动">{yuan(v.netDeltaCents)}</ObjectDetailField>
      </>}
      {v.trials.map((t) => (
        <ObjectDetailField key={t.id} label={t.calendarName}>
          {t.month} · 工资 {t.gross} 元 · {t.lines[0]?.member?.group.employerName} ·{' '}
          {t.lines[0]?.member?.calendar.payDate}
          {t.lines.map((line, index) => {
            if (line.bonus || line.allowance) return null;
            const number = originalNumber(line, index);
            return (
              <Typography key={number}>
                {resultName(line)} · {line.from} 起
                {line.displayAmount && <> · 本行 {line.displayAmount} 元</>}
                {line.amount && line.frequency && <> · 核定 {line.amount} 元/{line.frequency === 'DAY' ? '天' : line.frequency === 'YEAR' ? '年' : '月'}</>}
                {line.awardId && line.revision && (
                  <>
                    {' · '}
                    <Link
                      id={['wage-base', v.id, t.id, number].join('-')}
                      to={basePayOriginalPath(t.personId, t.assignmentId, line.awardId, line.revision)}
                      state={{ payrollSource: true, returnLabel: '返回工资封存与更正' }}
                      onClick={rememberSource}
                    >
                      查看基本工资核定原件
                    </Link>
                  </>
                )}
              </Typography>
            );
          })}
          {t.lines.filter((line) => line.bonus).map((line) => (
            <Typography key={line.adoptionId + '/' + line.member?.group.id}>
              {line.bonus!.name} · 本行 {line.displayAmount} 元 ·{' '}
              <Link
                id={'wage-bonus-' + v.id + '-' + line.adoptionId + '-' + line.member?.group.id}
                to={bonusRosterPath(line.bonus!)}
                state={{ payrollSource: true, returnLabel: '返回工资封存与更正' }}
                onClick={rememberSource}
              >
                查看奖金授予原件
              </Link>
            </Typography>
          ))}
        </ObjectDetailField>
      ))}
      {v.net.map((n) => (
        <ObjectDetailField
          key={n.assignmentId + n.payerId}
          label={
            (v.trials
              .find((t) => t.assignmentId === n.assignmentId)
              ?.lines.find((l) => l.member?.group.employerId === n.payerId)?.member?.group.employerName ||
              n.payerId) + ' 应付'
          }
        >
          {v.regular && <>任职 {n.assignmentId} · </>}
          {yuan(n.cents)} · 本次变动 {yuan(n.deltaCents)}
        </ObjectDetailField>
      ))}
      <details ref={details}>
        <summary>项目明细及采用原件</summary>
        {v.earnings.map((e) => (
          <ObjectDetailField key={e.assignmentId + e.payerId + e.item} label={names[e.item] || e.item}>
            {v.regular && <>任职 {e.assignmentId} · </>}
            {yuan(e.cents)}，本次变动 {yuan(e.deltaCents)}
          </ObjectDetailField>
        ))}
        <Stack direction="row" spacing={2} useFlexGap flexWrap="wrap">
          {v.trials.map((t) => (
            <Link
              key={t.id}
              id={'wage-trial-' + v.id + '-' + t.id}
              onClick={rememberSource}
              state={{ fromSettlement: true }}
              to={
                '/payroll/workbench?' +
                new URLSearchParams({ period: t.periodId, assignment: t.assignmentId, trial: t.id })
              }
            >
              查看{t.calendarName}工资行原件
            </Link>
          ))}
        </Stack>
        {(['tax', 'contribution'] as const).map(task => {
          const source = readableBasis(v[task]);
          if (!source) return null;
          const tax = task === 'tax';
          return (
            <ObjectDetailField key={task} label={tax ? '税务依据' : '参缴依据'}>
              {source.region && <>{tax ? '税区' : '参缴地'} {source.region} · </>}
              {source.evidence && <>{source.evidence} · </>}
              {source.revision}{' '}
              <Link
                id={task + '-' + v.id}
                onClick={rememberSource}
                to={settlementLink({
                  assignment: source.assignment,
                  month: v.month,
                  period: v.periodId,
                  revision: source.revision,
                }, task)}
                state={{ fromPayroll: true, returnLabel: '返回工资封存与更正' }}
              >
                {tax ? '查看税务原件' : '查看参缴原件'}
              </Link>
            </ObjectDetailField>
          );
        })}
      </details>
    </>
  );
}
function CandidateChoice({ rows, selected, busy, onSelect }: {
  rows: Models['WageSettlement'][];
  selected?: string;
  busy: boolean;
  onSelect: (id: string) => void;
}) {
  return (
    <label>
      选择候选{' '}
      <select id="candidate-choice" style={{maxWidth: '100%'}} disabled={busy} value={selected ?? ''} onChange={event => onSelect(event.target.value)}>
        {!selected && <option value="" disabled>请选择待确认的工资</option>}
        {rows.map(row => (
          <option key={row.id} value={row.id}>
            {row.bonusOnly ? '奖金单发' : '常规工资'} · {recordedTime(row.recordedAt)} · {yuan(row.grossCents)} · {row.id}
          </option>
        ))}
      </select>
    </label>
  );
}

function Settlements({ session }: { session: Operator }) {
  const { assignmentId, periodId, month, resultId } = useSettlementLocation(),
    [params, setParams] = useSearchParams();
  const location = useLocation();
  const workspace = useRegularWorkspace(session, 'payroll', true);
  const navigation = useNavigationType();
  const view = usePayrollRead(
    workspace.key ? JSON.stringify([assignmentId, periodId, month, location.key, workspace.key]) : undefined,
    passive => api.GET(desk, { params: { path: { assignmentId }, query: { periodId, passive: passive || undefined } } }).then(unwrap),
    location.key,
    navigation === 'REPLACE' && location.state?.passiveSettlement === true,
  );
  const cmd = useSettlementCommand(session, view.invalidate, view);
  const visit = useOriginalVisit(session);
  const origin = visit.point?.ticket?.source;
  const returning = !!origin?.candidateId;
  // Only the local selector replaces this history entry within the same
  // visit. Carry the other selection in memory, never in history state.
  const shown = useRef<{ key: string; candidate?: string | null; result?: string | null }>({ key: location.key });
  const replacing = navigation === 'REPLACE' && location.state?.settlementFrom === shown.current.key;
  const sameVisit = shown.current.key === location.key;
  const previous = sameVisit || replacing ? shown.current : undefined;
  const requested = origin?.candidateId ?? params.get('candidate') ?? undefined;
  const priorCandidate = sameVisit || (replacing && location.state.changedSettlement === 'result') ? previous?.candidate : undefined;
  const selected = requested ?? priorCandidate;
  const deskMonth = view.data?.month ?? '';
  const pending = (view.data?.candidates || []).filter(c => c.state === 'PENDING');
  const exact = selectDeskRow(pending, requested, priorCandidate, periodId, deskMonth);
  const forecast = exact && candidateSource(exact, { assignmentId, periodId, month: deskMonth });
  const candidate = returning && (!exact || !exact.regular || exact.personId !== origin.personId ||
    exact.regular.proposalId !== origin.proposalId || exact.regular.proposalRevision !== origin.proposalRevision ||
    origin.month !== deskMonth) ? undefined : exact;
  const result = selectDeskRow(view.data?.results, resultId, previous?.result, periodId, deskMonth);
  // Payment and costing validate the assignment on the sealed original.
  // The desk entry assignment may no longer carry the award after correction.
  const issuedAssignment = result?.trials.find(t => t.assignmentId === assignmentId)?.assignmentId
    ?? result?.trials.find(t => t.assignmentId)?.assignmentId;
  const monthMismatch = !!(view.data && month && deskMonth !== month);
  const wrongOriginalMonth = monthMismatch && !!(requested || resultId);
  const missing = !!view.data && ((!returning && !!selected && !candidate) || (!!resultId && !result));
  const closed = !returning && selected && !candidate && !wrongOriginalMonth && (!resultId || result)
    ? selectSettlement(view.data?.candidates, selected, periodId, deskMonth) : undefined;
  const rights = workspace.data?.capabilities;
  const regular = rights?.['payroll.read']?.allowed === true;
  const seal = rights?.['payroll.seal']?.allowed === true;
  const readable = regular;
  const entryError = workspace.error || (workspace.data && !regular ? '当前无法查看工资记录。' : '');
  const error = entryError || view.error || (closed?.state === 'CONFIRMED' ? '所选候选已确认。'
    : closed?.state === 'CANCELLED' ? '所选候选已取消。'
    : missing ? '无法核对所选工资记录，请重新选择。'
    : wrongOriginalMonth ? '工资期与链接中的所属月不一致，请重新选择。' : undefined);
  const v = !readable || error ? undefined : view.data;
  const visible = !!v && regular;
  const canForecast = visible && !monthMismatch && candidate && forecast &&
    (!returning || sameSource(origin, forecast));
  const denied = (!!workspace.data && !regular) || [workspace.status, view.status].some(
    status => status != null && [401, 403, 404].includes(status));
  // A successful confirm or cancel removes the selected row from pending.
  // Re-read its receipt independently. Never make another row actionable.
  const canRecover = !!view.data && regular && !wrongOriginalMonth;
  const lookup = usePriorRequest(workspace.key, () => { view.invalidate(); workspace.invalidate(); }, !!v || !!error);
  const revoked = rights?.['payroll.read']?.allowed === false ||
    workspace.status === 401 || workspace.status === 403 ||
    workspace.status === 404 ||
    view.status === 401 || view.status === 403 || view.status === 404;
  const presented = !!v && !lookup.active;
  useLayoutEffect(() => {
    shown.current = {
      key: location.key,
      candidate: revoked ? null : presented && candidate ? candidate.id : priorCandidate,
      result: revoked ? null : presented && result ? result.id : previous?.result,
    };
  }, [location.key, revoked, presented, candidate, result, priorCandidate, previous?.result]);
  function acceptedBonus(action: string, id: string) {
    cmd.clearFeedback();
    if (action === 'prepare') { selectCandidate(id, undefined, true); cmd.setNotice('已形成待确认的工资候选'); }
    if (action === 'confirm') { selectCandidate('', id, true); cmd.setNotice('工资已正式封存'); }
    if (action === 'cancel') { selectCandidate('', undefined, true); cmd.setNotice('候选已取消'); }
  }
  const controls = { acceptedBonus, recovery: lookup.callbacks, session, scope: { assignmentId, periodId }, denied, visible: visible && !monthMismatch, canRecover, refresh: view.invalidate };
  const bonus = { ...controls, row: candidate?.bonusOnly ? candidate : undefined, selected: candidate?.id ?? selected ?? '' };
  const confirmBonus = useBonusAction({ ...bonus, action: 'confirm', message: '确认封存',
    allowed: seal && candidate?.canConfirm === true });
  const cancelBonus = useBonusAction({ ...bonus, action: 'cancel', message: '取消候选',
    allowed: seal && candidate?.canCancel === true });
  const prepareBonus = useBonusAction({ ...controls, action: 'prepare', message: '准备奖金单发',
    allowed: v?.canPrepareBonus === true });
  const confirm = useSealAction({ ...controls, action: 'confirm', message: '确认封存', row: candidate,
    allowed: seal && candidate?.canConfirm === true });
  const cancel = useSealAction({ ...controls, action: 'cancel', message: '取消候选', row: candidate,
    allowed: seal && candidate?.canCancel === true });
  const reverse = useSealAction({ ...controls, action: 'reverse', message: '反向处理', row: result,
    allowed: rights?.['payroll.reverse']?.allowed === true && result?.regular?.capabilities?.reverse?.allowed === true });
  const pendingCommand = confirm.pending || cancel.pending || reverse.pending ||
    prepareBonus.busy || confirmBonus.busy || cancelBonus.busy ||
    (!!candidate?.bonusOnly && (confirmBonus.pending || cancelBonus.pending));
  const blocked = cmd.busy || pendingCommand;
  function selectionState(changedSettlement: 'candidate' | 'result', passiveSettlement = false) {
    return { ...location.state, settlementFrom: location.key, changedSettlement, passiveSettlement,
      settlementMonthKey: location.state?.settlementMonthKey ?? month };
  }
  function selectCandidate(id: string, confirmedResult?: string, passive = false) {
    visit.clear();
    setParams(current => {
      const next = new URLSearchParams(current);
      next.set('month', deskMonth);
      if (id) next.set('candidate', id);
      else next.delete('candidate');
      if (confirmedResult) next.set('result', confirmedResult);
      return next;
    }, { replace: true, state: selectionState('candidate', passive) });
  }
  // Any deliberate move during a slow read ends automatic return for this visit,
  // including when the chosen element has subsequently lost focus.
  const moved = useRef(false);
  const refocus = useRef('');
  useLayoutEffect(() => {
    moved.current = false;
    const stop = () => { moved.current = true; };
    const events = ['pointerdown', 'focusin', 'keydown', 'wheel'];
    for (const event of events) document.addEventListener(event, stop, true);
    return () => {
      for (const event of events) document.removeEventListener(event, stop, true);
    };
  }, [location.key]);
  useLayoutEffect(() => {
    if (!refocus.current || (!v && !error)) return;
    const control = document.getElementById(refocus.current);
    refocus.current = '';
    if (!moved.current && document.activeElement === document.body) {
      (control ?? document.getElementById(error ? 'settlement-read-error' : 'settlement-title'))?.focus();
    }
  }, [v, error]);
  function chooseCandidate(id: string) {
    refocus.current = 'candidate-choice';
    selectCandidate(id);
  }
  useLayoutEffect(() => {
    if (!returning || !workspace.key) return;
    const failed = !!error;
    if (!failed && !visible) return;
    visit.restore(document.getElementById(failed ? 'settlement-read-error' : 'pending-title') ??
      document.getElementById('settlement-title'));
  }, [returning, visible, error, workspace.key]);
  useDetailOpener(!returning && !moved.current && (!!v || !!error), v ? 'settlement-title' : 'settlement-read-error');
  function change(action: 'confirm' | 'cancel', candidateId: string) {
    const body = { periodId, candidateId };
    void cmd.run(
      action + JSON.stringify(body),
      header => api.POST(operations[action], { params: { path: { assignmentId }, header }, body }).then(unwrap),
      { prepare: '已形成待确认的工资候选', confirm: '工资已正式封存', cancel: '候选已取消' }[action],
      result => {
        if (action === 'confirm') selectCandidate('', result.id);
        else if (selected === candidateId) selectCandidate('');
      },
    );
  }
  // A receipt lookup keeps its controller mounted while the original
  // replaces the desk, even after a cancelled candidate leaves the list.
  const bonusRequests = <div hidden={lookup.active} style={lookup.active ? undefined : {display: 'contents'}}>
    {prepareBonus.notice}
    {confirmBonus.notice}
    {cancelBonus.notice}
  </div>;
  if (lookup.active) return <SettlementPageFrame title="工资封存与更正" ready
    feedback={{ busy: false, notice: '', error: '' }} pending={pendingCommand} actions={null}>
    {bonusRequests}
    {lookup.panel(receipt => <SavedWage receipt={receipt} />)}
  </SettlementPageFrame>;
  const base = { assignment: assignmentId, period: periodId, month: v?.month ?? '' };
  const link = (task: string, label: string, extra: Record<string, string> = {}) => (
    <Link
      id={'to-' + task}
      state={{ fromPayroll: true, returnLabel: '返回工资封存与更正' }}
      onClick={extra.result ? event => rememberSelection(event, 'result', extra.result, deskMonth) : rememberDetailOpener}
      to={settlementLink({ ...base, ...extra }, task)}
    >
      {label}
    </Link>
  );
  return (
    <SettlementPageFrame
      title="工资封存与更正"
      ready={!!v || !!error}
      readError={error}
      feedback={cmd} pending={pendingCommand}
      actions={
        <>
          {(entryError || view.error) &&
            <Button onClick={() => {
              moved.current = false;
              refocus.current = 'result-choice';
              view.reread();
              workspace.invalidate();
            }}>重新读取</Button>}
          {readable && closed && !pendingCommand && <Button onClick={() => selectCandidate('')}>返回本期工资</Button>}
          {visible && monthMismatch && (candidate?.regular || result?.regular) &&
            (!previous?.result || result) && (
              <Button disabled={blocked} onClick={() => {
                refocus.current = result ? 'result-choice' : 'candidate-choice';
                selectCandidate(candidate?.id ?? '', result?.id);
              }}>
                按本期重新核对
              </Button>
            )}
          {v?.canSeal === true && visible && seal && link('prepare', '准备正式封存')}
          {v?.canCheckBonus === true && (
            <BonusStatementButton
              disabled={blocked}
              read={async () => unwrap(await api.POST('/api/v1/payroll/assignments/{assignmentId}/settlement/bonus-statement', {
                params: { path: { assignmentId }, header: { 'X-CSRF-Token': session.csrf } },
                body: { periodId },
              }))}
            />
          )}
          {prepareBonus.button(blocked)}
        </>
      }
    >
      {bonusRequests}
      {confirm.notice}
      {cancel.notice}
      {reverse.notice}
      {readable && missing && selected && !candidate && !wrongOriginalMonth && (!resultId || result) && pending.length > 0 && (
        <CandidateChoice rows={pending} busy={blocked} onSelect={chooseCandidate} />
      )}
      {v && (
        <ObjectForm>
          {monthMismatch && <Typography role="status">链接月份已过期，已按工资期显示 {v.month}。</Typography>}
          <ObjectDetailSection title={v.month + ' 办理依据'}>
            <Stack spacing={1} direction="row" flexWrap="wrap" useFlexGap>
              {link('attendance', '出勤月结')}
              {link('absence', '无薪缺勤')}
              {v.canTax === true && link('tax', '税务评估')}
              {v.canContribute === true && link('contribution', '参缴义务')}
            </Stack>
          </ObjectDetailSection>
          {v.needsReview && <Typography role="status">已确认来源发生变化，请核对封存后影响。</Typography>}
          {(pending.length > 0 || returning) && (
            <ObjectDetailSection title="待确认工资" headingId="pending-title">
              {pending.length > 0 && (pending.length > 1 || !candidate) && (
                <CandidateChoice rows={pending} selected={candidate?.id} busy={blocked} onSelect={chooseCandidate} />
              )}
              {candidate?.needsRecalculation && <Typography role="status">此候选需重新计算。</Typography>}
              {candidate && <div data-forecast-area="" style={{ display: 'contents' }}>
                <SettlementAmounts key={candidate.id} v={candidate} selection="candidate" />
                {canForecast && forecast && !blocked && <ForecastLink session={session} visit={visit} ticket={{ source: forecast }} />}
              </div>}
              {(candidate?.regular || candidate?.bonusOnly) && <Stack direction="row" flexWrap="wrap">
                {confirmBonus.button(blocked)}
                {cancelBonus.button(blocked)}
                {confirm.button(blocked)}
                {cancel.button(blocked)}
              </Stack>}
              {candidate && !candidate.regular && !candidate.bonusOnly && (candidate.canConfirm === true || candidate.canCancel === true) && (
                <Stack direction="row" flexWrap="wrap">
                  {candidate.canConfirm === true && (
                    <Button disabled={blocked} onClick={() => change('confirm', candidate.id)}>
                      确认封存
                    </Button>
                  )}
                  {candidate.canCancel === true && (
                    <Button disabled={blocked} onClick={() => change('cancel', candidate.id)}>
                      取消候选
                    </Button>
                  )}
                </Stack>
              )}
            </ObjectDetailSection>
          )}
          <ObjectDetailSection title="已确认工资">
            {!result && previous?.result && <Typography role="status">暂时无法核对原确认记录。</Typography>}
            {v.results?.length ? (
              <label>
                选择确认记录{' '}
                <select
                  id="result-choice"
                  style={{maxWidth: '100%'}}
                  disabled={blocked}
                  value={result?.id || ''}
                  onChange={(e) => {
                    refocus.current = 'result-choice';
                    const next = new URLSearchParams(params);
                    next.set('month', v.month);
                    next.set('result', e.target.value);
                    if (candidate) next.set('candidate', candidate.id);
                    setParams(next, { replace: true, state: selectionState('result') });
                  }}
                >
                  {!result && <option value="" disabled>请选择可查看的确认记录</option>}
                  {v.results.map((r) => (
                    <option value={r.id} key={r.id}>
                      {recordedTime(r.recordedAt)} · {yuan(r.grossCents)} · {r.id}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              !previous?.result && <Typography>本期尚无可查看的正式工资记录。</Typography>
            )}
            {result && (
              <>
                <SettlementAmounts key={result.id} v={result} selection="result" />
                <ObjectDetailField label="封存原号">{result.id}</ObjectDetailField>
                {result.previous && <ObjectDetailField label="上一确认">{result.previous}</ObjectDetailField>}
                {reverse.button(blocked)}
                {result.canPublish === true && (
                  <Button
                    disabled={blocked}
                    onClick={() =>
                      void cmd.run(
                        'publish' + result.id,
                        (header) =>
                          api
                            .POST('/api/v1/payroll/results/{resultId}/publish', {
                              params: { path: { resultId: result.id }, header },
                              body: {},
                            })
                            .then(unwrap),
                        '工资单已发布',
                      )
                    }
                  >
                    发布{v.slips?.length ? '替代' : ''}工资单
                  </Button>
                )}
                {v.slips
                  ?.filter((s) => s.resultId === result.id)
                  .map((s) => (
                    <ObjectDetailField key={s.id} label={s.replaces ? '替代工资单' : '已发布工资单'}>
                      {recordedTime(s.recordedAt)} · 系统内发布 · {s.id}
                      {s.replaces && ' · 原工资单 ' + s.replaces}
                    </ObjectDetailField>
                  ))}
                <Stack direction="row" spacing={2}>
                  {v.canPay === true && issuedAssignment && link('payment', '付款与到账', { result: result.id, assignment: issuedAssignment })}
                  {v.canPost === true && issuedAssignment && link('cost', '成本与过账', { result: result.id, assignment: issuedAssignment })}
                </Stack>
              </>
            )}
          </ObjectDetailSection>
          {!!v.candidates?.some((c) => ['CANCELLED', 'SUPERSEDED'].includes(c.state)) && (
            <details>
              <summary>已取消或已有后继的候选</summary>
              {v.candidates
                .filter((c) => ['CANCELLED', 'SUPERSEDED'].includes(c.state))
                .map((c) => (
                  <p key={c.id}>
                    {c.bonusOnly ? '奖金单发' : '常规工资'} · {recordedTime(c.recordedAt)} · {yuan(c.grossCents)} ·{' '}
                    {c.state === 'CANCELLED' ? '已取消' : '已有后继'} · {c.id}
                  </p>
                ))}
            </details>
          )}
        </ObjectForm>
      )}
    </SettlementPageFrame>
  );
}
