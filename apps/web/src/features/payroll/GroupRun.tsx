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
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, type Models, unwrap } from '@chnhcm/api-client';
import { RecordPage, recordedTime } from '@chnhcm/ui';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { useRegularWorkspace } from './regularReads';
import { usePayrollReturn } from './usePayrollRequests';
import { OutcomeLabel, OutcomeDetail, TaskProgress, useTask } from './GroupTask';
import { GroupSourceLinks } from './GroupSourceLinks';
import { payrollListParams } from './DeskList';

type Person = Models['PayrollRosterPerson'];
type Roster = Models['PayrollGroupRoster'];
type Command = Models['PayrollRosterCommand'];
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

function MemberList({ roster, link }: { roster: Roster; link: (params: Record<string, string>) => string }) {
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
                <TableCell>{roster.task ? '核算结果' : '名单核对'}</TableCell>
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
                    {m.outcome ? <OutcomeLabel value={m.outcome} /> : m.issue || '已列入'}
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

export function GroupRun({ session }: { session: Session }) {
  const route = useLocation();
  const [check, setCheck] = useState<Check>();
  return <GroupVisit key={route.key} session={session} check={check} setCheck={setCheck} />;
}

function GroupVisit({
  session,
  check,
  setCheck,
}: {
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
  const query = {
    periodId,
    groupId,
    payerId,
    revision,
    page,
    history: historyOpen,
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
  const [pending, setBusy] = useState(false);
  const task = useTask(session, visit, () => {
    setNotice('');
    list.invalidate();
    choices.invalidate();
  });
  const busy = pending || task.running;
  const [failure, setFailure] = useState<string>();
  const [notice, setNotice] = useState('');
  const [retry, setRetry] = useState<{ key: string; body: Command }>();
  const active = useRef(visit);
  useLayoutEffect(() => {
    active.current = visit;
    setRetry(undefined);
    setBusy(false);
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
    if (!check || check.id !== census || busy || revision) return;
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
  }, [check, census, busy, revision, denied, list.data, choices.data, result, reviewed, setCheck]);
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
            {task.actions(result)}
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
              : revision
                ? link({ rosterVersion: '', rosterPage: params.get('rosterFrom') || '', rosterFrom: '' })
                : path + '?' + back
          }
        >
          {person ? '返回名单' : revision ? '返回本次清点' : '返回工资工作台'}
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
        {notice && result && <Alert severity="success">{notice}</Alert>}
        {result && !person && !revision && !reviewed && (result.canFreeze || result.canCancel) && (
          <Alert severity="info">请重新清点并核对当前名单和批次后再办理</Alert>
        )}
        {queried && !busy && choices.data && list.data && !result && (
          <Alert severity="info">请按当前权限重新选择薪资组</Alert>
        )}
        {!ready && <Typography role="status">{busy ? '正在办理…' : '正在读取…'}</Typography>}
        {!person && !revision && choices.data && (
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
                {result.month}　{label(selected)}
              </Typography>
              <Segments member={selected} sources />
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
            </Box>
          ) : (
            <Alert severity="info">本页没有可查的该人员记录</Alert>
          ))}
        {result && !person && (
          <>
            {revision && (
              <Typography variant="h6" component="h2">
                {result.month} 冻结时的名单
              </Typography>
            )}
            {!!history.length && (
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
            {result.task && <TaskProgress value={result.task} />}
            {result.changes && <Changes changes={result.changes} />}
            <MemberList roster={result} link={link} />
          </>
        )}
      </Stack>
    </RecordPage>
  );
}
