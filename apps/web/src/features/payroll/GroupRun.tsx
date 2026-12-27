import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  MenuItem,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material';
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, type Models, unwrap } from '@chnhcm/api-client';
import { RecordPage, recordedTime } from '@chnhcm/ui';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { useRegularWorkspace } from './regularReads';
import { usePayrollReturn } from './usePayrollRequests';
import { OutcomeLabel, OutcomeDetail, TaskProgress, useTask } from './GroupTask';
import { matchesPayrollTrial } from './TrialFacts';
import { GroupHistory, ComparePeriods, NetChange } from './GroupHistory';
import { ChangeReason, Difference } from './GroupChanges';
import { GroupSourceLinks } from './GroupSourceLinks';
import { payrollListParams } from './DeskList';

type Person = Models['PayrollRosterPerson'];
type Roster = Models['PayrollGroupRoster'];
type Command = Models['PayrollRosterCommand'];
type SealRequest = { current: () => boolean; key: string; body: Models['PayrollGroupSealCommand'] };
type Session = Models['Principal'];
const endpoint = '/api/v1/payroll/group-runs';
const path = '/payroll/workbench';
const label = (p: Person) => [p.number, p.name].filter(Boolean).join(' ') || '获权人员';
const assignment = (s: Person['segments'][number]) =>
  s.recordNumber === 0 ? '主岗' : '兼岗 ' + s.recordNumber;

function Segments({ member, sources }: { member: Person; sources?: boolean }) {
  return (
    <Stack spacing={1}>
      {member.segments.map((s, i) => (
        <Box key={i}>
          <Typography variant="body2">
            {assignment(s)}　{s.from} 至 {s.lastDay}
          </Typography>
          <Typography variant="body2">
            {s.payerName}　{s.groupName || '待核归属'}　{s.percent && s.percent + '%'}
          </Typography>
          <Typography variant="body2" color="text.secondary">
            {s.calendarRevision ? '发薪日 ' + s.payDate + '　计薪分母 ' + s.days + ' 天' : '待核成员日历'}
          </Typography>
          {sources && (
            <details>
              <summary>查看原始依据</summary>
              <div>任职 {s.assignmentId}</div>
              <div>任职修订 {s.assignmentSource}</div>
              {s.purposeVersion && <div>薪资责任版本 {s.purposeVersion}</div>}
              {s.declaration && <div>薪资责任声明 {s.declaration}</div>}
              {s.membershipRevision && <div>归属修订 {s.membershipRevision}</div>}
              {s.groupRevision && <div>薪资组修订 {s.groupRevision}</div>}
              {s.definitionRevision && <div>工资定义修订 {s.definitionRevision}</div>}
              {s.calendarRevision && <div>日历修订 {s.calendarRevision}</div>}
            </details>
          )}
        </Box>
      ))}
      {member.issue && (
        <Typography variant="body2" color="warning.main">
          {member.issue}
        </Typography>
      )}
    </Stack>
  );
}

function Changes({ changes }: { changes: NonNullable<Roster['changes']> }) {
  return (
    <Box component="section">
      <Typography variant="h6" component="h2">
        与冻结名单的差异
      </Typography>
      {changes.map(({ before, after }) => (
        <Box component="details" key={(before || after)!.personId} sx={{ py: 1 }}>
          <summary>
            {before ? (after ? '归属或任职变动' : '移出') : '新增'}　{label((after || before)!)}
          </summary>
          <Stack direction={{ xs: 'column', md: 'row' }} spacing={3} sx={{ mt: 1 }}>
            {before && (
              <Box>
                <Typography variant="subtitle2">原名单</Typography>
                <Segments member={before} sources />
              </Box>
            )}
            {after && (
              <Box>
                <Typography variant="subtitle2">本次清点</Typography>
                <Segments member={after} sources />
              </Box>
            )}
          </Stack>
        </Box>
      ))}
    </Box>
  );
}

function MemberList({
  roster,
  link,
  retry,
}: {
  retry?: (person: string) => void;
  roster: Roster;
  link: (params: Record<string, string>) => string;
}) {
  const page = roster.page;
  return (
    <>
      <Stack direction="row" flexWrap="wrap" alignItems="center" gap={1}>
        <Typography component="h2" variant="h6">
          可见 {roster.visible} 人 · {roster.assignments} 岗
        </Typography>
        {roster.visible > 20 && (
          <>
            <Button component={Link} disabled={page <= 1} to={link({ rosterPage: String(page - 1) })}>
              上一页
            </Button>
            <Typography>第 {page} 页</Typography>
            <Button
              component={Link}
              disabled={page * 20 >= roster.visible}
              to={link({ rosterPage: String(page + 1) })}
            >
              下一页
            </Button>
          </>
        )}
      </Stack>
      {roster.members.length === 0 ? (
        <Stack direction="row" alignItems="center">
          <Typography>本页暂无可查人员</Typography>
          {roster.visible > 0 && page > 1 && (
            <Button component={Link} to={link({ rosterPage: '' })}>
              返回第一页
            </Button>
          )}
        </Stack>
      ) : (
        <TableContainer>
          <Table size="small" aria-label="应算人员">
            <TableHead>
              <TableRow>
                <TableCell>人员</TableCell>
                <TableCell>任职及计薪归属</TableCell>
                <TableCell>
                  {roster.previousMonth ? '相邻两期实发' : roster.task ? '核算结果' : '名单核对'}
                </TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {roster.members.map((m) => (
                <TableRow key={m.personId}>
                  <TableCell sx={{ width: '27%', overflowWrap: 'anywhere' }}>
                    <Button
                      component={Link}
                      id={'roster-' + m.personId}
                      onClick={rememberDetailOpener}
                      to={link({ rosterPerson: m.personId })}
                      sx={{ textAlign: 'left' }}
                    >
                      {label(m)}
                    </Button>
                  </TableCell>
                  <TableCell>
                    {m.segments.map((s, i) => (
                      <div key={i}>
                        {assignment(s)}　{s.groupName || '待核归属'} {s.percent && s.percent + '%'}　{s.from}{' '}
                        至 {s.lastDay}
                      </div>
                    ))}
                  </TableCell>
                  <TableCell>
                    {m.variance ? (
                      <NetChange member={m} />
                    ) : m.outcome ? (
                      <>
                        <OutcomeLabel value={m.outcome} />
                        {retry && m.outcome.canRetryTax && (
                          <Button onClick={() => retry(m.personId)}>重新核对本人的扣缴评估</Button>
                        )}
                      </>
                    ) : (
                      m.issue || '已列入'
                    )}
                    <ChangeReason member={m} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
    </>
  );
}

// Keep only the version checked on this visit, never the members or their
// permissions. A query can survive paging and a trip to the original, but a
// bookmark, an older query or an automatic refresh cannot grant approval.
type Check =
  | { id: string; status: 'requested' }
  | { id: string; status: 'frozen'; current: string }
  | { id: string; status: 'reviewed'; preview?: string; current?: string };

type Review = { retryPerson?: string; id: string; task: string; step: string; proof?: string };
export function GroupRun({ session }: { session: Session }) {
  const route = useLocation();
  const [check, setCheck] = useState<Check>();
  const [review, setReview] = useState<Review>();
  return (
    <GroupVisit
      review={review}
      setReview={setReview}
      key={route.key}
      session={session}
      check={check}
      setCheck={setCheck}
    />
  );
}

function GroupVisit({
  session,
  check,
  setCheck,
  review,
  setReview,
}: {
  review?: Review;
  setReview: (review?: Review) => void;
  session: Session;
  check?: Check;
  setCheck: (check?: Check) => void;
}) {
  usePageTitle('整组工资核算');
  const [params, setParams] = useSearchParams();
  const route = useLocation();
  const periodId = params.get('groupPeriod') || params.get('period') || undefined;
  // Within a period the authorized directory is unchanged. Keep both
  // controls mounted until the user actually requests a new census.
  const [draft, setDraft] = useState<{ payer: string; group: string }>();
  const groupId = draft ? draft.group : params.get('groupId') || '';
  const payerId = draft ? draft.payer : params.get('payerId') || '';
  const census = params.get('census');
  const queried = !draft && !!census;
  const revision = params.get('rosterVersion') || undefined;
  const page = Number(params.get('rosterPage') || 1);
  const person = params.get('rosterPerson');
  const workspace = useRegularWorkspace(session, 'payroll', true);
  const visit = JSON.stringify([route.key, session.subjectId, session.instanceId, workspace.key]);
  const mounted = useRef(false);
  useLayoutEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const choices = useRead(workspace.key && visit, () =>
    api.GET(endpoint, { params: { query: { periodId, passive: true } } }).then(unwrap),
  );
  const requested = useRef(false);
  const [historyOpen, setHistoryOpen] = useState(
    !!revision ||
      route.state?.detailReturn?.startsWith('version-') ||
      window.history.state?.detailOpener?.startsWith('version-'),
  );
  const threshold = params.get('compareNet') || undefined;
  const verification = params.get('verification');
  const query = {
    threshold,
    checkChanges: !threshold && !revision && !!verification,
    retryPerson:
      !threshold && !revision && verification && review?.id === verification ? review.retryPerson : undefined,
    periodId,
    groupId,
    payerId,
    revision,
    page,
    history: !threshold && historyOpen,
    personId: person || undefined,
  };
  const list = useRead(queried && workspace.key ? visit + String(historyOpen) : undefined, () => {
    const passive = requested.current;
    requested.current = true;
    return api
      .GET(endpoint, { params: { query: { ...query, passive } } })
      .then(unwrap)
      .then((roster) => ({ roster, passive }));
  });
  const [pending, setBusy] = useState<boolean | 'seal' | 'lookup'>(false);
  const task = useTask(session, visit, () => {
    setNotice('');
    list.invalidate();
    choices.invalidate();
  });
  const busy = !!pending || task.running;
  const [failure, setFailure] = useState<string>();
  const [notice, setNotice] = useState('');
  const [archiveError, setArchiveError] = useState('');
  useLayoutEffect(() => setArchiveError(''), [visit]);
  const [retry, setRetry] = useState<{ key: string; body: Command }>();
  const [lostSeal, setLostSeal] = useState<SealRequest>();
  const [mySeal, setMySeal] = useState<string>();
  const active = useRef(visit);
  useLayoutEffect(() => {
    active.current = visit;
    // Refreshing current rights clears visible results, but it does not
    // cancel a seal in this route or discard its private lookup key.
    setMySeal(undefined);
    setRetry(undefined);
    setBusy((value) => (value === 'seal' || value === 'lookup' ? value : false));
    setFailure(undefined);
    setNotice('');
  }, [visit]);
  const denied = [401, 403, 404].includes(list.status || choices.status || 0);
  const result =
    !denied &&
    !busy &&
    choices.data &&
    (revision || choices.data.groups?.some((g) => g.groupId === groupId && g.payerId === payerId))
      ? list.data?.roster
      : undefined;
  const reviewed = !!(
    result &&
    check &&
    check.id === census &&
    check.status === 'reviewed' &&
    check.preview === result.preview &&
    check.current === result.current
  );
  useLayoutEffect(() => {
    if (!check || check.id !== census || busy || revision || threshold) return;
    if (denied || (list.data && choices.data && !result)) {
      setCheck();
      return;
    }
    if (!result || reviewed) return;
    // A freeze receipt identifies exactly the head we created. A cancellation
    // says nothing about the next live population, which needs a new census.
    const match =
      check.status === 'requested'
        ? !list.data?.passive
        : check.status === 'frozen' && result.current === check.current && !result.changed;
    setCheck(
      match
        ? { id: check.id, status: 'reviewed', preview: result.preview, current: result.current }
        : undefined,
    );
  }, [check, census, busy, revision, threshold, denied, list.data, choices.data, result, reviewed, setCheck]);
  const checkedTask = result?.task;
  const proof = result?.impact?.proof;
  const matches =
    !!review &&
    review.id === verification &&
    review.task === checkedTask?.taskId &&
    review.step === checkedTask.step;
  const verified = reviewed && matches && !!proof && review?.proof === proof;
  useLayoutEffect(() => {
    if (!review || review.id !== verification || busy || revision) return;
    if (
      denied ||
      list.error ||
      (result && (!matches || !proof || (review.proof && review.proof !== proof)))
    ) {
      setReview();
    } else if (reviewed && matches && proof && !review.proof && !list.data?.passive) {
      setReview({ ...review, proof });
    }
  }, [
    review,
    setReview,
    verification,
    busy,
    denied,
    revision,
    list.data,
    list.error,
    result,
    reviewed,
    matches,
    proof,
  ]);
  function verify(retryPerson?: string) {
    if (!reviewed || !checkedTask?.canCheck || !checkedTask.step) return;
    const id = crypto.randomUUID();
    setReview({ id, retryPerson, task: checkedTask.taskId, step: checkedTask.step });
    const next = new URLSearchParams(params);
    next.set('verification', id);
    setParams(next, { replace: true, state: { detailReturn: 'group-check-changes' } });
  }

  const navigation = useNavigationType();
  const opener: unknown =
    route.state?.detailReturn || (navigation === 'POP' && window.history.state?.detailOpener);
  const selected = result?.members.find((m) => m.personId === person);
  const ready = !!(choices.error || (choices.data && (!queried || list.error || list.data)));
  usePayrollReturn(ready, 'roster-back');
  useEffect(() => {
    if (!ready || busy) return;
    const timer = window.setTimeout(() => {
      if (document.visibilityState !== 'visible') return;
      choices.refresh();
      if (queried) list.refresh();
    }, 10000);
    return () => clearTimeout(timer);
  }, [ready, busy, choices.key, choices.data, choices.refresh, list.refresh, queried]);
  const back = payrollListParams(params);
  const base = new URLSearchParams(back);
  base.set('groupRun', '1');
  function link(updates: Record<string, string>) {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(updates)) v ? next.set(k, v) : next.delete(k);
    return path + '?' + next;
  }
  const target = choices.data?.periodId || periodId || '';
  const groups = choices.data?.groups ?? [];
  const payers = Array.from(new Map(groups.map((g) => [g.payerId, g.payerName])));
  const options = groups.filter((g) => g.payerId === payerId);
  function apply(period: string, payer = '', group = '', read = false) {
    if (!read && payer) {
      setDraft({ payer, group });
      setRetry(undefined);
      setFailure(undefined);
      setNotice('');
      setHistoryOpen(false);
      return;
    }
    const next = new URLSearchParams(base);
    if (period) next.set('groupPeriod', period);
    if (payer) next.set('payerId', payer);
    if (group) next.set('groupId', group);
    if (read) {
      const id = crypto.randomUUID();
      setCheck({ id, status: 'requested' });
      next.set('census', id);
    }
    const detailReturn = read ? 'group-query' : 'group-period';
    setParams(next, { replace: !read, state: { detailReturn } });
  }
  async function send(body: Command, key: string = crypto.randomUUID()) {
    if (busy || !census || (!reviewed && !body.receiptOnly)) return;
    const current = sessionGuard();
    const here = () => mounted.current && current() && active.current === visit;
    setBusy(true);
    setNotice('');
    setFailure(undefined);
    setRetry(undefined);
    try {
      const answer = await api
        .POST(endpoint, {
          params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': key } },
          body,
        })
        .then(unwrap);
      if (here()) {
        setCheck(answer.cancelled ? undefined : { id: census, status: 'frozen', current: answer.revision });
        setNotice(
          body.receiptOnly
            ? (answer.cancelled ? '已查回取消回执' : '已查回冻结回执') + '　名单版 ' + answer.revision
            : answer.cancelled
              ? '已取消本批，原名单仍可查阅'
              : '已冻结应算人员名单',
        );
      }
    } catch (e) {
      if (!here()) return;
      if (!(e instanceof ApiError) || !e.status || e.status === 408 || e.status >= 500)
        setRetry({ body, key });
      setFailure(message(e));
    } finally {
      if (here()) {
        list.invalidate();
        choices.invalidate();
        setBusy(false);
      }
    }
  }
  const sealed = result?.versions?.find((item) => item.revision === (revision || result.current))?.sealId;
  async function seal() {
    if (
      busy ||
      !verified ||
      !result?.canSeal ||
      !checkedTask?.step ||
      !proof ||
      !result.current ||
      !periodId ||
      !payerId ||
      !groupId
    )
      return;
    await submitSeal(
      {
        current: sessionGuard(),
        key: crypto.randomUUID(),
        body: {
          periodId,
          payerId,
          groupId,
          revision: result.current,
          taskId: checkedTask.taskId,
          step: checkedTask.step,
          proof,
        },
      },
      false,
    );
  }
  async function submitSeal(request: SealRequest, receiptOnly: boolean) {
    if (busy || !request.current()) return;
    // GroupVisit is remounted on a different route, account or instance.
    const here = () => mounted.current && request.current();
    setBusy(receiptOnly ? 'lookup' : 'seal');
    setFailure(undefined);
    setNotice('');
    setReview();
    setRetry(undefined);
    setMySeal(undefined);
    setLostSeal(undefined);
    try {
      const answer = await api
        .POST('/api/v1/payroll/group-runs/seal', {
          params: { header: { 'Idempotency-Key': request.key, 'X-CSRF-Token': session.csrf } },
          body: receiptOnly ? { ...request.body, receiptOnly: true } : request.body,
        })
        .then(unwrap);
      if (here() && receiptOnly) setMySeal(answer.sealId);
    } catch (e) {
      if (!here()) return;
      if (!(e instanceof ApiError) || !e.status || e.status === 408 || e.status >= 500) {
        setLostSeal(request);
        setFailure('未收到封存结果，请查回本人本次办理的回执。');
      } else if (receiptOnly && e.status === 404) {
        setFailure('未查到本人本次办理的回执，请核对本批结果。');
      } else setFailure(message(e));
    } finally {
      if (here()) {
        setBusy(false);
        setCheck(undefined);
        list.invalidate();
        choices.invalidate();
      }
    }
  }
  function act(action: Command['action']) {
    if (!result) return;
    void send({
      periodId: result.periodId,
      payerId,
      groupId,
      action,
      expectedVersion: result.current,
      preview: action === 'freeze' ? result.preview : undefined,
    });
  }
  const history = result?.versions || [];
  const archives = result && !revision && !threshold && (
    <GroupHistory roster={result} session={session} refresh={list.invalidate} setProblem={setArchiveError} />
  );
  const historySummary = useRef<HTMLElement>(null);
  const historyFocus = useRef<string | null>(null);
  useLayoutEffect(() => {
    if (!historyFocus.current) return;
    if (historyFocus.current !== visit || list.error || denied) {
      historyFocus.current = null;
      return;
    }
    // Changing the disclosure reloads the roster. Keep the keyboard
    // position unless the clerk moved on while the request was pending.
    if (!result) return;
    historyFocus.current = null;
    if (document.activeElement === document.body) historySummary.current?.focus();
  }, [visit, result, list.error, denied]);
  return (
    <RecordPage
      bodyLabel="整组工资核算正文"
      busy={!ready || busy}
      ready={ready}
      identity={
        <Typography className="record-control-name" variant="h6" component="h1">
          整组工资核算
        </Typography>
      }
      actions={
        !person &&
        !revision &&
        (reviewed || task.running) && (
          <>
            {task.actions(result, verified)}
            {verified && result?.canSeal && (
              <Button variant="contained" onClick={() => void seal()}>
                正式封存本组工资
              </Button>
            )}
            {result?.task?.canCheck && (
              <Button id="group-check-changes" onClick={() => verify()}>
                核对变动
              </Button>
            )}
            {result?.canFreeze && (
              <Button variant="contained" onClick={() => act('freeze')}>
                {result.current ? '重新冻结名单' : '冻结名单'}
              </Button>
            )}
            {result?.canCancel && <Button onClick={() => act('cancel')}>取消本批</Button>}
          </>
        )
      }
      navigation={
        <Button
          id="roster-back"
          component={Link}
          state={{
            detailReturn: person ? 'roster-' + person : revision ? 'version-' + revision : 'group-run-entry',
          }}
          to={
            person
              ? link({ rosterPerson: '' })
              : threshold
                ? link({ compareNet: '', rosterPage: params.get('compareFrom') || '', compareFrom: '' })
                : revision
                  ? link({ rosterVersion: '', rosterPage: params.get('rosterFrom') || '', rosterFrom: '' })
                  : path + '?' + back
          }
        >
          {person ? '返回名单' : threshold ? '返回本期名单' : revision ? '返回本次清点' : '返回工资工作台'}
        </Button>
      }
    >
      <Stack spacing={2} sx={{ p: 2, overflowWrap: 'anywhere' }}>
        {task.body}
        {(choices.error || list.error || failure) && (
          <Alert
            id="payroll-read-error"
            tabIndex={-1}
            severity="error"
            action={
              <Button
                onClick={() => {
                  setFailure(undefined);
                  list.invalidate();
                  choices.invalidate();
                }}
              >
                重新读取
              </Button>
            }
          >
            {choices.error || list.error || failure}
          </Alert>
        )}
        {retry && result && !denied && (
          <Button
            onClick={() => void send(reviewed ? retry.body : { ...retry.body, receiptOnly: true }, retry.key)}
          >
            {reviewed ? '同号重试' : '查回原答'}
          </Button>
        )}
        {lostSeal?.current() &&
          !denied &&
          result?.task?.calculated !== undefined &&
          lostSeal.body.revision === result.current && (
            <Button onClick={() => void submitSeal(lostSeal, true)}>查回本人封存回执</Button>
          )}
        {mySeal && mySeal === sealed && result?.task?.calculated !== undefined && (
          <Alert severity="success">已查回本人本次封存回执</Alert>
        )}
        {notice && result && !sealed && <Alert severity="success">{notice}</Alert>}
        {sealed && result?.task?.calculated !== undefined && (
          <Alert severity="success">已正式封存 {result.task.calculated} 人的工资</Alert>
        )}
        {archiveError && (
          <Alert severity="warning" onClose={() => setArchiveError('')}>
            {archiveError}
          </Alert>
        )}
        {result && !person && !revision && !reviewed && (result.canFreeze || result.canCancel) && (
          <Alert severity="info">请重新清点并核对当前名单和批次后再办理</Alert>
        )}
        {queried && !busy && choices.data && list.data && !result && (
          <Alert severity="info">请按当前权限重新选择薪资组</Alert>
        )}
        {(!ready || busy) && (
          <Typography role="status">
            {pending === 'seal' ? '正在封存本组工资，请稍候。' : busy ? '正在办理…' : '正在读取…'}
          </Typography>
        )}
        {!person && !revision && !threshold && choices.data && (
          <Stack direction="row" flexWrap="wrap" gap={1.5} alignItems="center">
            <TextField
              select
              id="group-period"
              label="工资期"
              size="small"
              disabled={busy}
              sx={{ width: 150 }}
              value={target}
              onChange={(e) => apply(e.target.value)}
            >
              {(choices.data.periods || []).map((p) => (
                <MenuItem key={p.id} value={p.id}>
                  {p.month}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              select
              id="group-payer"
              label="薪资责任主体"
              size="small"
              disabled={busy}
              sx={{ minWidth: 200, maxWidth: '100%' }}
              value={payers.some(([id]) => id === payerId) ? payerId : ''}
              onChange={(e) => apply(target, e.target.value)}
            >
              {payers.map(([id, name]) => (
                <MenuItem key={id} value={id}>
                  {name}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              select
              id="group-choice"
              label="薪资组"
              size="small"
              disabled={busy || !payerId}
              sx={{ minWidth: 180, maxWidth: '100%' }}
              value={options.some((g) => g.groupId === groupId) ? groupId : ''}
              onChange={(e) => apply(target, payerId, e.target.value)}
            >
              {options.map((g) => (
                <MenuItem key={g.groupId} value={g.groupId}>
                  {g.groupName}
                </MenuItem>
              ))}
            </TextField>
            <Button
              id="group-query"
              variant="outlined"
              disabled={busy || !options.some((g) => g.groupId === groupId)}
              onClick={() => apply(target, payerId, groupId, true)}
            >
              清点应算人员
            </Button>
            {!groups.length && <Typography>本期没有可选的薪资组</Typography>}
          </Stack>
        )}
        {result &&
          person &&
          (selected ? (
            <Box>
              <Typography variant="h6" component="h2">
                {threshold ? result.previousMonth + ' 至 ' : ''}
                {result.month}　{label(selected)}
              </Typography>
              {selected.variance ? (
                <>
                  <NetChange member={selected} />
                  {(
                    [
                      ['上期', selected.variance.previous],
                      ['本期', selected.variance.current],
                    ] as const
                  ).map(
                    ([name, value]) =>
                      value && (
                        <Box key={name}>
                          <Typography variant="h6" component="h3">
                            {name}
                          </Typography>
                          <OutcomeDetail
                            value={value}
                            title={(id) => {
                              const segments =
                                name === '上期' ? selected.variance?.previousSegments : selected.segments;
                              const post = segments?.find((v) => v.assignmentId === id);
                              return post
                                ? assignment(post) + (post.recordNumber === 0 ? '' : ' 的')
                                : '任职';
                            }}
                            denied={() => {
                              list.invalidate();
                              choices.invalidate();
                            }}
                            back={(opener) => {
                              const next = new URLSearchParams(params);
                              next.delete('membershipRevision');
                              next.delete('memberLine');
                              setParams(next, { state: { detailReturn: opener } });
                            }}
                          />
                        </Box>
                      ),
                  )}
                </>
              ) : (
                <Segments member={selected} sources />
              )}
              <ChangeReason member={selected} />
              <Difference member={selected} />
              {selected.outcome?.issue && result && !revision && (
                <GroupSourceLinks member={selected} session={session} period={result.periodId} />
              )}
              {selected.outcome && (
                <OutcomeDetail
                  value={selected.outcome}
                  title={(id) => {
                    const post = selected.segments.find((s) => s.assignmentId === id);
                    return post ? assignment(post) + (post.recordNumber === 0 ? '' : ' 的') : '任职';
                  }}
                  denied={() => {
                    list.invalidate();
                    choices.invalidate();
                  }}
                  back={(opener) => {
                    const next = new URLSearchParams(params);
                    next.delete('membershipRevision');
                    next.delete('memberLine');
                    setParams(next, { state: { detailReturn: opener } });
                  }}
                />
              )}
              {selected.history?.map(({ recordedAt, outcome }) => (
                <details
                  key={outcome.attempt}
                  open={outcome.trials?.some(
                    (trial) =>
                      matchesPayrollTrial(params, trial) ||
                      (typeof opener === 'string' && opener.startsWith('payroll-line-' + trial.id + '-')),
                  )}
                >
                  <summary>
                    此前核算　<time dateTime={recordedAt}>{recordedTime(recordedAt)}</time>
                  </summary>
                  <Typography>办理号 {outcome.attempt}</Typography>
                  <OutcomeDetail
                    value={outcome}
                    title={(id) => {
                      const post = selected.segments.find((s) => s.assignmentId === id);
                      return post ? assignment(post) + (post.recordNumber === 0 ? '' : ' 的') : '任职';
                    }}
                    denied={() => {
                      list.invalidate();
                      choices.invalidate();
                    }}
                    back={(opener) => {
                      const next = new URLSearchParams(params);
                      next.delete('membershipRevision');
                      next.delete('memberLine');
                      setParams(next, { state: { detailReturn: opener } });
                    }}
                  />
                </details>
              ))}
            </Box>
          ) : (
            <Alert severity="info">本页没有可查的该人员记录</Alert>
          ))}
        {(result || list.error) && !person && !revision && queried && (
          <ComparePeriods
            threshold={threshold || ''}
            start={(value) => {
              const next = new URLSearchParams(params);
              next.set('compareNet', value);
              if (!threshold) next.set('compareFrom', String(page));
              next.delete('rosterPage');
              setParams(next);
            }}
          />
        )}
        {result && !person && (
          <>
            {revision && (
              <Typography variant="h6" component="h2">
                {result.month} 冻结时的名单
              </Typography>
            )}
            {threshold && (
              <Typography component="h2" variant="h6">
                {result.previousMonth} 至 {result.month}　实发差额至少 {threshold} 元
              </Typography>
            )}
            {!history.length && archives}
            {!threshold && !!history.length && (
              <Box
                component="details"
                open={!!historyOpen}
                onToggle={(e) => {
                  const open = e.currentTarget.open;
                  if (open === historyOpen) return;
                  historyFocus.current = document.activeElement === historySummary.current ? visit : null;
                  setHistoryOpen(open);
                }}
              >
                <summary ref={historySummary}>冻结记录</summary>
                {historyOpen && archives}
                {historyOpen &&
                  history.map((v) => (
                    <Box key={v.revision}>
                      <Button
                        id={'version-' + v.revision}
                        component={Link}
                        onClick={rememberDetailOpener}
                        to={link({
                          rosterVersion: v.revision,
                          rosterPage: '',
                          rosterFrom: params.get('rosterFrom') || String(page),
                        })}
                      >
                        <time dateTime={v.recordedAt}>{recordedTime(v.recordedAt)}</time>
                        {v.cancelled ? ' 已取消' : result.current === v.revision ? ' 当前版' : ' 原版'}
                      </Button>
                      <Typography variant="body2">
                        批号 {v.runId}　版号 {v.revision}
                      </Typography>
                    </Box>
                  ))}
              </Box>
            )}
            {sealed && <Typography>整组正式号 {sealed}</Typography>}
            {result.task && <TaskProgress value={result.task} />}
            {result.impact && (
              <Alert severity={verified ? 'info' : 'warning'} role="status">
                {verified ? '需重算 ' + result.impact.count + ' 人' : '变动范围待确认，请重新核对变动'}
              </Alert>
            )}
            {verified && task.comparison(proof)}
            {result.changes && <Changes changes={result.changes} />}
            <MemberList
              roster={result}
              link={link}
              retry={reviewed && !revision && !busy && checkedTask?.canCheck ? verify : undefined}
            />
          </>
        )}
      </Stack>
    </RecordPage>
  );
}
