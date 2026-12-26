import { useGroupOrigin } from './GroupSourceLinks';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { Alert, Box, Button, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import {
  recordedTime,
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  RecordControl,
  UnsavedChangesDialog,
} from '@chnhcm/ui';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { message, useRead } from '../../shared/useRead';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { interruptedRead, usePayrollReturn } from './usePayrollRequests';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRuleSubmission } from '../readiness/useRuleSubmission';
import { awardLabels } from '../compensation/basePay';
import { bonusRosterPath } from '../compensation/BonusCycles';
import { money } from '../compensation/rates';
import './workbench.css';
import { GroupRun } from './GroupRun';
import { useRegularWorkspace } from './regularReads';
import { settlementLink } from './SettlementForm';
import { DeskList, payrollListParams } from './DeskList';
import { inputAccess, inputMenu } from './OnceInputs';
import { comparisonPath } from './TrialComparison';
import { ElementDecisions, TrialFacts, trialStatus } from './TrialFacts';

export const payrollPath = '/payroll/workbench';
export const payrollTitle = '工资工作台';
export const payrollAccess = () => api.GET('/api/v1/payroll/access').then(unwrap);
const base = '/api/v1/payroll/assignments/{assignmentId}';
type Session = Models['Principal'];
type Source = Models['PayrollDelivery'];
type Trial = Models['PayrollTrial'];
type ReceiptLink = Pick<Trial, 'id' | 'assignmentId' | 'periodId'> & { focusKey: string };
type Draft = { month: string };
function readReceiptLinks(key: string): ReceiptLink[] {
  try {
    const links: unknown = JSON.parse(sessionStorage.getItem(key) ?? '[]');
    return Array.isArray(links) ? links.flatMap(v =>
      v && typeof v.id === 'string' && typeof v.assignmentId === 'string' && typeof v.periodId === 'string' && typeof v.focusKey === 'string'
        ? [{ id: v.id, assignmentId: v.assignmentId, periodId: v.periodId, focusKey: v.focusKey }] : [],
    ) : [];
  } catch { return []; }
}
const clearMembership = (params: URLSearchParams) => {
  params.delete('membershipRevision');
  params.delete('memberLine');
  return params;
};

export function Workbench({ session }: { session: Session }) {
  const route = useLocation();
  return new URLSearchParams(route.search).has('groupRun')
    ? <GroupRun key={JSON.stringify([session.instanceId, session.subjectId])} session={session} /> : <IndividualWorkbench session={session} />;
}

function IndividualWorkbench({ session }: { session: Session }) {
  usePageTitle(payrollTitle);
  const route = useLocation(), navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const [seenVisit, setSeenVisit] = useState(() => ({ key: route.key, index: 0 }));
  const visit = route.key === seenVisit.key ? seenVisit.index : seenVisit.index + 1;
  if (route.key !== seenVisit.key) setSeenVisit({ key: route.key, index: visit });
  const appliedParams = useRef(params);
  useLayoutEffect(() => {
    appliedParams.current = params;
  }, [params]);
  const term = params.get('assignment') || '',
    trial = params.get('trial') || '';
  const ambiguousTrial = params.has('trial') && ['assignment', 'period', 'trial'].some(key => params.getAll(key).length > 1);
  const groupOrigin = useGroupOrigin(session);
  const fromAssignment = !ambiguousTrial && !!term && route.state?.payrollAssignment === term;
  const fromReceiptLink = !ambiguousTrial && !!term && route.state?.payrollReceiptReturn === trial;
  const membershipOpen = !ambiguousTrial && !!term && params.has('membershipRevision');
  const size = Number(params.get('pageSize') || 20);
  const page = Number(params.get('page') || 1);
  const sort = params.get('sort') || 'number';
  const query = {
    period: params.get('period') || undefined,
    assignment: term || undefined,
    ref: (!term && params.get('ref')) || undefined,
    primary: (!term && params.get('primary')) || undefined,
    page: !term && Number.isInteger(page) && page > 0 && page <= 1000000 ? page : 1,
    pageSize: ([20, 50, 100].includes(size) ? size : 20) as 20 | 50 | 100,
    sort: ['name', 'number', '-name', '-number'].includes(sort) ? sort : 'number',
  };
  const passive = useRef(false);
  // POP reuses the browser history key. The visit counter also changes on a
  // quick return, before any request from the previous view can finish.
  const [replayVisit, setReplayVisit] = useState<number>();
  const replaying = replayVisit === visit;
  const regular = useRegularWorkspace(session, 'payroll', true);
  const desk = useRead(!regular.key || ambiguousTrial || replaying ? undefined :
    JSON.stringify([session.instanceId, session.subjectId, query, visit, regular.key]), () => {
    const poll = passive.current;
    passive.current = false;
    return api
      .GET('/api/v1/payroll/workbench', { params: { query: { ...query, passive: poll } } })
      .then(unwrap);
  });
  const recheckList = useCallback(() => {
    // Back can settle on the same React location without committing the
    // intervening search. Discard that uncommitted navigation intent.
    appliedParams.current = new URLSearchParams(window.location.search);
    desk.invalidate();
  }, [desk.invalidate]);
  const access = desk.data,
    readPerson = term ? access?.terms.find(row => row.assignmentId === term) : undefined,
    period = access?.period || '';
  // An assignment link can leave the period to Go. Do not expose controls
  // from that first read while binding the period starts a new route read.
  const bindingPeriod = !!readPerson && !!period && !query.period;
  const person = bindingPeriod ? undefined : readPerson;
  const normalizedParams = useMemo(() => {
    const next = term ? new URLSearchParams(params) : payrollListParams(params);
    if (period) {
      if (!term || bindingPeriod) next.set('period', period);
      if (!term && access && query.page !== access.page) next.set('page', String(access.page));
    }
    return next;
  }, [params, term, period, bindingPeriod, access, query.page]);
  const normalizing = normalizedParams.toString() !== params.toString();
  useLayoutEffect(() => {
    // A menu or filter can navigate before React commits the new location.
    if (!normalizing || ambiguousTrial || window.location.pathname !== route.pathname || window.location.search !== route.search) return;
    appliedParams.current = normalizedParams;
    // The server may clamp an out-of-range page after an access change. Keep
    // the presentation entry, not the previous read, across that correction.
    const state = term ? route.state : { ...route.state, payrollListEntry: route.state?.payrollListEntry ?? route.key };
    setParams(normalizedParams, { replace: true, state });
  }, [normalizing, normalizedParams, ambiguousTrial, term, route.pathname, route.search, route.key, route.state, setParams]);
  const mayReadWages = regular.data?.capabilities?.['payroll.read']?.allowed === true;
  const mayPropose = person?.history === true && person.canRun === true && mayReadWages &&
    regular.data?.capabilities?.['payroll.run']?.allowed === true;
  const inputRights = useRead(person ? session.instanceId + session.subjectId : undefined, inputAccess);
  const path = { assignmentId: term };
  const [historyFor, setHistoryFor] = useState(() =>
    window.history.state?.detailOpener?.startsWith('pay-source-') ? term : '',
  );
  const readHistory = person?.history && historyFor === term;
  const past = useRead(
    readHistory ? JSON.stringify([session.subjectId, term, period, regular.key, person.periodOnly, person.trials, person.sources]) : undefined,
    () => api.GET(base, { params: { path, query: person?.periodOnly ? { period } : {} } }).then(unwrap),
    'fresh',
  );

  // The current attribution may be outside the reader's groups while the
  // exact original trial is still allowed. A list/detail denial is not that
  // original's authorization, and cannot make a partial bookmark exact.
  const isolatedOriginal = !ambiguousTrial && !person && !!term && !!query.period && !!trial;
  const originalOnly = isolatedOriginal && desk.status === 404;
  const deskDenied = desk.status === 401 || desk.status === 403;
  const hideReceipts = ambiguousTrial || membershipOpen || isolatedOriginal || deskDenied;
  const resultPeriod = originalOnly ? query.period : period;
  const passiveResult = useRef(false);
  const result = useRead(
    !ambiguousTrial && trial && (person || originalOnly)
      ? JSON.stringify([
          session.instanceId,
          session.subjectId,
          visit,
          regular.key,
          term,
          resultPeriod,
          trial,
          originalOnly,
          person?.runAllowed,
          person?.history,
          person?.history
            ? person.trials?.find((t) => t.id === trial)?.status
            : person?.sources?.map((s) => s.revision),
        ])
      : undefined,
    () => {
      const poll = passiveResult.current;
      passiveResult.current = false;
      return api.GET('/api/v1/payroll/trials/{id}', {
        params: { path: { id: trial }, query: { actions: true, passive: poll } },
      }).then(unwrap);
    },
  );
  const availableResult = result.data?.id === trial && result.data?.assignmentId === term &&
    result.data?.periodId === resultPeriod ? result.data : undefined;
  const [replayed, setReplayed] = useState<{ visit: number; id: string; text: string }>();
  const replayRequest = useRef(0);
  useLayoutEffect(() => () => { replayRequest.current++; }, [visit, trial]);
  async function replayTrial() {
    const same = sessionGuard(), issued = ++replayRequest.current;
    // Both the replay and the following read can return a narrower projection.
    // Stop rendering the previous visit's values and discard in-flight polls
    // before sending the replay. Only a fresh desk and trial may show its result.
    setReplayVisit(visit);
    setReplayed(undefined);
    passive.current = false;
    passiveResult.current = false;
    result.invalidate();
    past.invalidate();
    inputRights.invalidate();
    desk.invalidate();
    let text: string;
    try {
      const value = unwrap(await api.GET('/api/v1/payroll/trials/{id}/replay', { params: { path: { id: trial } } }));
      text = value.id === trial ? '原快照重演毛薪 ' + money(value.gross) + ' 元' : '无法核对重演结果。';
    } catch (e) {
      text = message(e);
    }
    if (issued !== replayRequest.current) return;
    setReplayVisit(undefined);
    if (!same()) return;
    setReplayed({ visit, id: trial, text });
  }
  const restoringInput = window.history.state?.detailOpener === 'workbench-inputs';
  const [draft, setDraft] = useState<Draft>(),
    [dirty, setDirty] = useState(false);
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false);
  const receiptKey = 'payroll-receipt-links/' + session.instanceId + '/' + session.subjectId;
  const [receiptLinks, setReceiptLinks] = useState(() => ({ key: receiptKey, links: readReceiptLinks(receiptKey) }));
  const [openingReceipt, setOpeningReceipt] = useState(false);
  const receiptRequest = useRef<AbortController>(undefined);
  const cancelReceiptRead = useCallback(() => {
    const previous = receiptRequest.current;
    if (!previous) return;
    receiptRequest.current = undefined;
    previous.abort();
    setOpeningReceipt(false);
  }, []);
  useLayoutEffect(() => {
    // A whole-workbench denial supersedes an earlier successful read. A
    // directed 404 is not a denial of an independently authorized old trial.
    if (deskDenied) cancelReceiptRead();
  }, [deskDenied, cancelReceiptRead]);
  if (receiptLinks.key !== receiptKey) setReceiptLinks({ key: receiptKey, links: readReceiptLinks(receiptKey) });
  useLayoutEffect(() => {
    if (receiptLinks.key !== receiptKey) return;
    // Allow the original tab to return through M09. Store links, not receipts,
    // amounts or access decisions, and scope them to the current subject.
    try {
      if (receiptLinks.links.length) sessionStorage.setItem(receiptKey, JSON.stringify(receiptLinks.links));
      else sessionStorage.removeItem(receiptKey);
    } catch { /* In-view links still work. */ }
  }, [receiptKey, receiptLinks]);
  useLayoutEffect(() => () => {
    receiptRequest.current?.abort();
    receiptRequest.current = undefined;
  }, [visit, receiptKey]);
  useEffect(() => setOpeningReceipt(false), [visit, receiptKey]);
  const alive = useRef(true),
    lastControl = useRef<string>('');
  const restoreControl = useRef(false);
  const errorBox = useRef<HTMLDivElement>(null);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  useEffect(() => {
    if (error) errorBox.current?.focus();
  }, [error]);
  const setSelection = (changes: Record<string, string>) => {
    const next = term && changes.assignment !== '' ? new URLSearchParams(appliedParams.current) : payrollListParams(appliedParams.current);
    if ('trial' in changes || 'assignment' in changes || 'period' in changes) clearMembership(next);
    for (const [key, value] of Object.entries(changes)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    if (next.toString() === appliedParams.current.toString()) return false;
    // A new selection supersedes an outstanding explicit receipt read,
    // even if a following Back restores the same URL before React commits.
    cancelReceiptRead();
    appliedParams.current = next;
    const keepAssignment = (fromAssignment || !!groupOrigin) && next.get('assignment') === term;
    setParams(next, { flushSync: true, replace: keepAssignment, state: keepAssignment ? route.state : undefined });
    return true;
  };
  const backFromMembership = (membershipOpener?: string) => {
    if (route.state?.payrollMembership) {
      navigate(-1);
      return;
    }
    setParams(clearMembership(new URLSearchParams(appliedParams.current)), {
      replace: true, state: { payrollMembershipReturn: true, membershipOpener },
    });
  };
  const close = () => {
    setDraft(undefined);
    setDirty(false);
    restoreControl.current = true;
  };
  const committed = useRef(false);
  const leave = useDraftExit(!!draft && dirty, () => committed.current, close);
  const failure = (e: unknown) => {
    setError(message(e));
    if (e instanceof ApiError && [403, 404].includes(e.status)) {
      close();
      desk.invalidate();
      result.invalidate();
      past.invalidate();
    }
  };
  const execute = async (work: () => Promise<void>) => {
    if (busy) return;
    const same = sessionGuard();
    setBusy(true);
    setError('');
    try {
      await work();
    } catch (e) {
      if (alive.current && same()) failure(e);
    } finally {
      if (alive.current && same()) setBusy(false);
    }
  };
  const header = { 'X-CSRF-Token': session.csrf };
  const showTrialReceipt = (v: Trial) => {
    if (hideReceipts || fromReceiptLink ||
      fromAssignment && (v.assignmentId !== term || v.periodId !== (params.get('period') || period))) {
      // Already confirmed by Go, but it must not replace the original page.
      // Retain only its navigation identity and re-read on explicit opening.
      const link = { id: v.id, assignmentId: v.assignmentId, periodId: v.periodId, focusKey: crypto.randomUUID() };
      setError('');
      setReceiptLinks(previous => ({ key: receiptKey, links: [
        ...(previous.key === receiptKey ? previous.links.filter(x => x.id !== link.id) : []),
        previous.key === receiptKey ? previous.links.find(x => x.id === link.id) ?? link : link,
      ] }));
      return;
    }
    setError('');
    setSelection({ assignment: v.assignmentId, period: v.periodId, trial: v.id });
    desk.invalidate();
  };
  const submission = useRuleSubmission<
    { assignment: string; calendar: string },
    Trial & { outcome: 'accepted' }
  >('base-pay-trial', session, {
    send: async (cmd, key) => ({
      ...unwrap(
        await api.POST('/api/v1/payroll/assignments/{assignmentId}/trials', {
          params: { path: { assignmentId: cmd.assignment }, header: { ...header, 'Idempotency-Key': key } },
          body: { periodId: cmd.calendar },
        }),
      ),
      outcome: 'accepted',
    }),
    resolve: async (submissionId) => ({
      ...unwrap(
        await api.GET('/api/v1/payroll/trial-receipts/{submissionId}', {
          params: { path: { submissionId } },
        }),
      ),
      outcome: 'accepted',
    }),
    finished: showTrialReceipt,
    failed: failure,
    definitive: (e) => e instanceof ApiError && e.status >= 400 && e.status < 500,
  });
  const batch = useRuleSubmission<
    { assignments: string[]; periodId: string },
    Models['PayrollBatchReceipt'] & { outcome: 'accepted' }
  >('payroll-trial-batch', session, {
    send: async (cmd, key) => ({
      ...unwrap(
        await api.POST('/api/v1/payroll/trial-batches', {
          params: { header: { ...header, 'Idempotency-Key': key } },
          body: cmd,
        }),
      ),
      outcome: 'accepted',
    }),
    resolve: async (submissionId) => ({
      ...unwrap(
        await api.GET('/api/v1/payroll/trial-batches/{submissionId}', { params: { path: { submissionId } } }),
      ),
      outcome: 'accepted',
    }),
    finished: (value) => {
      const t = value.trials.find((v) => v.assignmentId === term) || value.trials[0];
      showTrialReceipt(t);
    },
    failed: failure,
    definitive: (e) => e instanceof ApiError && e.status >= 400 && e.status < 500,
  });
  const edit = (d: Draft, element: HTMLElement) => {
    lastControl.current = element.id;
    committed.current = false;
    setDirty(false);
    setError('');
    setDraft(d);
  };
  const update = (d: Draft) => {
    setDirty(true);
    setDraft(d);
  };
  const save = async () => {
    if (!draft) return;
    const same = sessionGuard();
    const v = unwrap(
      await api.POST('/api/v1/payroll/periods', {
        params: { header },
        body: { month: draft.month },
      }),
    );
    if (!same() || !alive.current) return;
    committed.current = true;
    setSelection({ period: v.id, trial: '' });
    desk.invalidate();
    close();
  };
  const select = (changes: Record<string, string>) => {
    setError('');
    setSelection(changes);
  };
  async function openDeferredReceipt(ref: ReceiptLink) {
    if (deskDenied || receiptRequest.current) return;
    const request = new AbortController(), same = sessionGuard(), href = window.location.href;
    const current = () => receiptRequest.current === request && !request.signal.aborted && same() && window.location.href === href;
    receiptRequest.current = request;
    setOpeningReceipt(true);
    try {
      const confirmed = unwrap(await api.GET('/api/v1/payroll/trials/{id}', {
        params: { path: { id: ref.id } }, signal: request.signal,
      }));
      if (!current()) return;
      if (confirmed.id !== ref.id || confirmed.assignmentId !== ref.assignmentId || confirmed.periodId !== ref.periodId)
        throw new Error('所选试算与工资期或任职不符');
      const next = payrollListParams(appliedParams.current);
      next.set('assignment', ref.assignmentId);
      next.set('period', ref.periodId);
      next.set('trial', ref.id);
      next.delete('selected');
      setError('');
      setParams(next, { state: { payrollReceiptReturn: ref.id } });
    } catch (e) {
      if (!current()) return;
      const denied = e instanceof ApiError && [401, 403, 404].includes(e.status);
      if (denied) setReceiptLinks(previous => ({ ...previous, links: previous.links.filter(link => link.focusKey !== ref.focusKey) }));
      setError(denied ? '当前不可读取这次工资试算。' : '未能读取这次工资试算，请重试。');
    } finally {
      if (receiptRequest.current === request) {
        receiptRequest.current = undefined;
        setOpeningReceipt(false);
      }
    }
  }
  const { refresh } = desk;
  const refreshResult = result.refresh;
  useEffect(() => {
    if (!access && !availableResult) return;
    const timer = window.setTimeout(() => {
      if (document.visibilityState === 'visible') {
        passive.current = true;
        refresh();
        if (trial) {
          passiveResult.current = true;
          refreshResult();
        }
      }
    }, 10000);
    return () => clearTimeout(timer);
  }, [refresh, refreshResult, trial, access, availableResult]);
  const lostAccess = deskDenied || desk.status === 404;
  useEffect(() => {
    if ((access && !access.configure) || lostAccess) {
      setDraft(undefined);
      setDirty(false);
    }
  }, [access, lostAccess]);
  useLayoutEffect(() => {
    if (draft || !access || !restoreControl.current) return;
    const target = document.getElementById(lastControl.current) || document.getElementById('payroll-more');
    if (target) {
      target.focus();
      restoreControl.current = false;
    }
  }, [draft, access]);
  const resultError = result.error || (result.data && !availableResult ? '所选试算与工资期或任职不符' : undefined);
  const inputError = person && interruptedRead(inputRights) ? inputRights.error : undefined;
  const fetchError = ambiguousTrial ? '链接中的任职、工资期或试算不唯一，请返回工作台重新选择。' :
    originalOnly ? resultError : desk.error || past.error || resultError || inputError;
  // A denied desk can still lead to a separately authorized original.
  // Wait for that read before restoring the opener or the error notice.
  const trialReady = !trial || !!result.data || !!result.error;
  const deskFailed = !!desk.error && !originalOnly;
  usePayrollReturn(deskFailed || (originalOnly || !!access) && trialReady &&
    (!readHistory || !!past.data) &&
    (!restoringInput || !person || !!inputRights.data || !!inputRights.error), 'payroll-back', !!fetchError);
  const checkingReplay = replaying || (replayed?.visit === visit && replayed.id === trial &&
    (person || originalOnly) && !availableResult && !resultError);
  const blocked = busy || submission.busy || batch.busy;
  const run = (id: string) => {
    submission.start();
    void submission.submit({ assignment: id, calendar: period });
  };
  const feedback = (
    <>
      {' '}
      {checkingReplay && <Typography role="status">正在按原快照重演…</Typography>}
      {(error || fetchError) && (
        <Alert
          severity="error"
          id="payroll-read-error"
          ref={errorBox}
          tabIndex={-1}
          action={
            fetchError && !ambiguousTrial && (
              <Button
                onClick={() => {
                  if (desk.error) desk.invalidate();
                  if (past.error) past.invalidate();
                  if (resultError) result.invalidate();
                  if (inputError) inputRights.invalidate();
                }}
              >
                重新读取
              </Button>
            )
          }
        >
          {error || fetchError}
        </Alert>
      )}
      {!hideReceipts && batch.pending.map((ref) => (
        <Alert
          key={ref.submissionId}
          severity="info"
          action={<Button onClick={() => void batch.recover(ref)}>按原号查回</Button>}
        >
          多岗试算申请 {ref.submissionId}
        </Alert>
      ))}
      {!hideReceipts && submission.pending.map((ref) => (
        <Alert
          key={ref.submissionId}
          severity="info"
          action={<Button onClick={() => void submission.recover(ref)}>按原号查回</Button>}
        >
          试算申请 {ref.submissionId}
        </Alert>
      ))}
      {!hideReceipts && receiptLinks.key === receiptKey && receiptLinks.links.filter(ref => ref.id !== trial).map(ref => (
        <Alert key={ref.focusKey} severity="info" action={
          <Button id={'payroll-receipt-' + ref.focusKey} disabled={openingReceipt} onClick={event => {
            rememberDetailOpener(event);
            void openDeferredReceipt(ref);
          }}>查看已确认的试算</Button>
        }>已查回工资试算，当前页面未切换。</Alert>
      ))}
    </>
  );
  const sourceLine = (s: Source, editable: boolean) => (
    <Stack key={s.deliveryId + s.revision + s.from} spacing={0.5} alignItems="flex-start">
      <Typography>
        {s.name || awardLabels[s.action]}{s.bonus?.withdrawn && ' · 已撤回'} · {s.from}
        {s.until && ' 至 ' + s.until + ' 前'}
        {s.amount && <> · {money(s.amount)} 元/
          {s.frequency === 'ONCE' ? '次' : s.frequency === 'YEAR' ? '年' : s.frequency === 'DAY' ? '日' : '月'}</>}
      </Typography>
      {!editable && person?.history && s.awardId && s.revision && (
        <Link
          id={'pay-source-' + s.deliveryId + '-' + s.from + (s.bonus?.revisionId ? '-' + s.revision : '')}
          onClick={rememberDetailOpener}
          state={{ payrollSource: true, returnLabel: '返回工资工作台' }}
          to={s.bonus ? bonusRosterPath(s.bonus) : '/personnel/employees/' + person.personId + '/assignments/' + term + '?' +
            new URLSearchParams(s.sourceId
              ? { tab: 'pay', allowanceId: s.awardId, allowanceRevision: s.revision }
              : { tab: 'pay', award: s.awardId, awardRevision: s.revision })}
        >
          {s.bonus ? '查看奖金授予原件' : s.sourceId ? '查看待遇原件' : '查看核定原件'}
        </Link>
      )}
      {s.issue && (
        <Alert severity="warning">
          {s.issue}
          {editable && !s.mapping && !access?.configure && ' · 请由工资配置管理员补齐'}
        </Alert>
      )}
      {editable && access?.configure && (
        <Button
          component={Link}
          id={'mapping-' + s.deliveryId + '-' + s.from}
          disabled={blocked}
          onClick={rememberDetailOpener}
          to={
            '/payroll/config/mappings?' +
            new URLSearchParams({ componentId: s.componentId, purpose: s.purpose })
          }
          state={{
            payrollReturn: true,
            openEditor: true,
            editAt: s.from,
            dates: [
              ...new Set([
                ...(person?.blocker && person.blocker.componentId === s.componentId
                  ? [person.blocker.from]
                  : []),
                ...(person?.sources || [])
                  .filter((v) => v.componentId === s.componentId)
                  .flatMap((v) => [v.originalFrom, v.from]),
                s.from,
              ]),
            ],
          }}
        >
          {s.mapping ? '维护项目映射' : '建立项目映射'}
        </Button>
      )}
    </Stack>
  );
  const trialFacts = availableResult && (
    <TrialFacts
      value={availableResult}
      deferFocus={!!fetchError}
      onSourceDenied={result.invalidate}
      history={!!person?.history}
      replay={{
        run: replayTrial,
        notice: replayed?.visit === visit && replayed.id === trial ? replayed.text : undefined,
      }}
      backFromMembership={backFromMembership}
      canCancel={!!person && !!availableResult.canCancel && !blocked}
      cancel={() =>
        void execute(async () => {
          unwrap(
            await api.POST('/api/v1/payroll/trials/{id}/cancel', {
              params: { path: { id: trial }, header },
              body: {},
            }),
          );
          desk.invalidate();
          result.invalidate();
        })
      }
    />
  );
  if (!term && !draft && !ambiguousTrial)
    return (
      <DeskList
        session={session}
        // A URL correction starts a new authorized read. Only mount interactive
        // rows for the settled list so a focused link survives its first Enter.
        desk={normalizing ? undefined : access}
        params={params}
        update={(changes) => {
          setError('');
          if (!setSelection(changes)) desk.refresh();
        }}
        recheck={recheckList}
        run={run}
        busy={blocked}
        messages={feedback}
        error={desk.error}
        denied={deskDenied}
        create={(el) => edit({ month: '' }, el)}
      />
    );
  return (
    <Box className="standard-page object-page">
      <RecordControl
        identity={
          <Typography component="h1" className="record-control-name">
            {draft ? '建立工资期' : person?.name || '任职工资试算'}
          </Typography>
        }
        navigation={
          !draft && (!membershipOpen || !availableResult) && (
            <Button
              id="payroll-back"
              key={fromReceiptLink ? 'receipt-return-' + trial : 'workbench-return'}
              onClick={() => {
                if (membershipOpen) {
                  backFromMembership();
                  return;
                }
                if (groupOrigin) {
                  groupOrigin.back();
                  return;
                }
                if (fromAssignment || fromReceiptLink || route.state?.fromSettlement) {
                  navigate(-1);
                  return;
                }
                select({
                  assignment: '',
                  trial: '',
                  period: params.getAll('period').length > 1 ? '' : period || params.get('period') || '',
                  selected: ambiguousTrial ? '' : term,
                });
              }}
            >
              {membershipOpen ? '返回工资试算' : groupOrigin ? '返回整组核算' : fromReceiptLink ? '返回查回前页面' : fromAssignment ? '返回职务信息' :
                route.state?.fromSettlement ? '返回工资封存与更正' : '返回工资工作台'}
            </Button>
          )
        }
        actions={
          draft && access?.configure ? (
            <>
              <Button variant="contained" disabled={busy} form="payroll-configuration" type="submit">
                保存
              </Button>
              <Button disabled={busy} onClick={() => leave.request(close)}>
                取消编辑
              </Button>
            </>
          ) : (
            !checkingReplay && person && (
              <>
                <Typography>
                  {access?.calendars.find((c) => c.id === period)?.month} · {person.number} ·{' '}
                  {person.recordNumber} 号{person.primary ? '主岗' : '兼岗'}
                </Typography>
                {!membershipOpen && person.canAssign && (
                  <Button
                    component={Link}
                    onClick={rememberDetailOpener}
                    id="open-membership"
                    to={
                      '/payroll/config/memberships?' +
                      new URLSearchParams({ assignment: term, businessAt: person.sources?.[0]?.from || '' })
                    }
                    state={{ payrollReturn: true }}
                  >
                    计薪归属
                  </Button>
                )}
                {!membershipOpen && person.runMembers && (
                  <Button
                    disabled={blocked || !person.canRun}
                    onClick={() => {
                      batch.start();
                      void batch.submit({ assignments: person.runMembers!, periodId: period });
                    }}
                  >
                    试算本期各岗
                  </Button>
                )}
                {!membershipOpen && person.runAllowed && (
                  <Button variant="contained" disabled={!person.canRun || blocked} onClick={() => run(term)}>
                    执行试算
                  </Button>
                )}
              </>
            )
          )
        }
      />
      <Box className="page-scroll" data-page-scroll data-page-scroll-ready={trialReady || deskFailed} tabIndex={0} role="region" aria-label="工资工作台正文">
        <Stack spacing={2} sx={{ p: 2, overflowWrap: 'anywhere' }}>
          {feedback}
          {term && access && !person && !bindingPeriod && !fetchError && <Alert severity="info">本期未找到该任职的可读工资资料</Alert>}
          {access && draft && access.configure ? (
            <ObjectForm>
              <form
                id="payroll-configuration"
                onSubmit={(e) => {
                  e.preventDefault();
                  void execute(save);
                }}
              >
                <ObjectDetailSection title="建立工资期">
                  <ObjectTextField
                    required
                    label="工资月份"
                    type="month"
                    value={draft.month}
                    onChange={(e) => update({ ...draft, month: e.target.value })}
                    slotProps={{ inputLabel: { shrink: true } }}
                  />
                </ObjectDetailSection>
              </form>
            </ObjectForm>
          ) : membershipOpen || originalOnly ? (
            trialFacts && <ObjectForm>{trialFacts}</ObjectForm>
          ) : (
            !checkingReplay && person &&
            access && (
              <ObjectForm>
                <Stack direction="row" spacing={2} flexWrap="wrap" useFlexGap>
                  {inputRights.data?.read && <Link id="workbench-inputs" onClick={rememberDetailOpener}
                    state={{ fromPayroll: true }} to={inputMenu.path + '?' + new URLSearchParams({ periodId: period, assignmentId: term })}>
                    {inputMenu.label}</Link>}
                  {['attendance','absence',...(person.history === true && (mayReadWages || regular.status === 404) ? ['results']:[]),...(mayPropose?['proposal']:[])].map((task)=><Link key={task}
                    id={'workbench-'+task} onClick={rememberDetailOpener} state={{fromPayroll:true}}
                    to={settlementLink({assignment:term,period,month:access.calendars.find(c=>c.id===period)?.month||''},task)}>
                    {{attendance:'出勤月结',absence:'无薪缺勤',results:'工资封存与更正',proposal:'拟发清单'}[task]}</Link>)}
                </Stack>
                {person.combinedGross && (
                  <ObjectDetailField label="本期各岗应计合计">
                    {money(person.combinedGross)} 元
                  </ObjectDetailField>
                )}
                <ObjectDetailSection
                  title={person.sources?.some((v) => v.sourceId || v.bonus) ? '本期工资输入' : '本期基本工资输入'}
                >
                  {person.sources?.map((s) => sourceLine(s, true))}
                  {!person.sources?.length && <Typography>本期没有适用的基本工资输入。</Typography>}
                  {person.blocker && (
                    <ObjectDetailSection title="待补依据">
                      {sourceLine(person.blocker, true)}
                    </ObjectDetailSection>
                  )}
                  {person.issue &&
                    !person.blocker &&
                    !person.sources?.some((s) => s.issue === person.issue) && (
                      <Alert severity="warning">{person.issue}</Alert>
                    )}
                </ObjectDetailSection>
                {person.history && (
                  <ObjectDetailSection title="试算记录">
                    {person.trials?.length ? (
                      <table className="payroll-trials">
                        <thead>
                          <tr>
                            <th>试算时间</th>
                            <th>状态</th>
                            <th>试算毛薪（元）</th>
                          </tr>
                        </thead>
                        <tbody>
                          {person.trials.map((t) => {
                            const next = clearMembership(new URLSearchParams(params));
                            if (period) next.set('period', period);
                            next.set('trial', t.id);
                            return (
                              <tr key={t.id}>
                                <td>
                                  <Link to={'?' + next} replace={fromAssignment} state={fromAssignment ? route.state : undefined}>
                                    <time dateTime={t.recordedAt}>{recordedTime(t.recordedAt)}</time>
                                  </Link>
                                </td>
                                <td>{trialStatus[t.status]}</td>
                                <td>{money(t.gross)}
                                  {availableResult && t.id !== availableResult.id && <Link
                                    id={'compare-' + t.id} onClick={rememberDetailOpener} to={comparisonPath}
                                    state={{ current: availableResult.id, before: t.id }}> 对比此版</Link>}
                                </td>
                              </tr>
                            );
                          })}
                        </tbody>
                      </table>
                    ) : (
                      <Typography>本期尚无试算。</Typography>
                    )}
                  </ObjectDetailSection>
                )}
                {!availableResult && person.history && <ElementDecisions rows={person.eligibility}
                  person={person.personId} assignment={person.assignmentId} title="查看本期项目资格" />}
                {trialFacts}
                {person.history && (
                  <details open={historyFor === term} onToggle={(e) => setHistoryFor(e.currentTarget.open ? term : '')}>
                    <summary>{person.periodOnly ? '本期工资来源' : '查看历次工资核定'}</summary>
                    {past.data?.sources.map((s) => sourceLine(s, false))}
                  </details>
                )}
              </ObjectForm>
            )
          )}
        </Stack>
      </Box>
      <UnsavedChangesDialog {...leave.dialog} />
    </Box>
  );
}
