import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Box, Button, LinearProgress, Stack, Typography } from '@mui/material';
import { api, ApiError, sessionGuard, type Models, unwrap } from '@chnhcm/api-client';
import { message } from '../../shared/useRead';
import { cents } from './settlementAmount';
import { EvaluationPicker } from './EvaluationPicker';
import { Link, useLocation, useNavigationType } from 'react-router-dom';
import { rememberDetailOpener } from '../../shared/navigation';
import { settlementLink } from './SettlementForm';
import { TrialFacts } from './TrialFacts';

type Task = Models['PayrollGroupTask'];
type Entry = Models['PayrollGroupOutcome'];
type Command = Models['PayrollGroupTaskCommand'];
type Roster = Models['PayrollGroupRoster'];
type Send = { key: string; body: Command };
const status = { RUNNING: '核算中', DONE: '核算结束', PAUSED: '已暂停', STOPPED: '已终止' };
const outcome = { WAITING: '待处理', PROCESSING: '处理中', CALCULATED: '已算', INCOMPLETE: '待补' };

export function OutcomeLabel({ value }: { value: Entry }) {
  return (
    <>
      {outcome[value.state]}
      {value.issue && <div>{value.issue}</div>}
      {value.amounts && <div>实发 {cents(value.amounts.netCents)} 元</div>}
    </>
  );
}
export function OutcomeDetail({
  value,
  title,
  denied,
  back,
}: {
  value: Entry;
  title: (id: string) => string;
  denied: () => void;
  back: (opener?: string) => void;
}) {
  const amount = value.amounts;
  const route = useLocation(),
    navigation = useNavigationType();
  const official = useRef<HTMLDetailsElement>(null);
  const originalId = 'payroll-group-result-' + value.resultId;
  useLayoutEffect(() => {
    const opener = route.state?.detailReturn || (navigation === 'POP' && window.history.state?.detailOpener);
    if (value.resultId && opener === originalId && official.current) official.current.open = true;
  }, [route.key, route.state, navigation, originalId, value.resultId]);
  return (
    <Stack spacing={1} sx={{ mt: 2 }}>
      <Typography variant="h6" component="h3">
        {outcome[value.state]}
      </Typography>
      {value.issue && <Alert severity="warning">{value.issue}</Alert>}
      {!!value.diagnostics?.length && (
        <details>
          <summary>查看脱敏核算过程</summary>
          <ol>
            {value.diagnostics.map((d) => (
              <li key={d.step}>
                {d.step}（按{d.unit}）　{d.reason}　{d.state}
              </li>
            ))}
          </ol>
        </details>
      )}
      {amount && (
        <>
          <Typography>
            应发 {cents(amount.grossCents)} 元　个人扣款 {cents(amount.personalCents)} 元　个税{' '}
            {cents(amount.taxCents)} 元　实发 {cents(amount.netCents)} 元
          </Typography>
          {value.net?.map((line) => (
            <Typography key={line.assignmentId + line.payerId}>
              {title(line.assignmentId)}实发 {cents(line.cents)} 元
            </Typography>
          ))}
          <details ref={official}>
            <summary>本次采用的原件</summary>
            {value.resultId && value.trials?.[0] && (
              <div>
                <Link
                  id={originalId}
                  onClick={rememberDetailOpener}
                  state={{
                    fromPayroll: true,
                    returnLabel: '返回整组工资核算',
                    groupSource: { search: route.search, result: value.resultId },
                  }}
                  to={settlementLink(
                    {
                      assignment: value.trials[0].assignmentId,
                      period: value.trials[0].periodId,
                      result: value.resultId,
                    },
                    'results',
                  )}
                >
                  个人正式号 {value.resultId}
                </Link>
              </div>
            )}
            <div>拟发收入 {value.proposalId}</div>
            <div>拟发修订 {value.proposalRevision}</div>
            <div>扣缴评估 {value.assessmentRevision}</div>
            <div>参缴义务 {value.contributionRevision}</div>
          </details>
          {value.trials?.map((t) => (
            <Box key={t.id}>
              <Typography variant="subtitle1" component="h4">
                {title(t.assignmentId)}工资
              </Typography>
              <TrialFacts
                matchTrial
                value={t}
                history
                salaryHistory
                deferFocus
                backFromMembership={back}
                canCancel={false}
                cancel={() => {}}
                onSourceDenied={denied}
              />
            </Box>
          ))}
        </>
      )}
    </Stack>
  );
}

export function TaskProgress({ value }: { value: Task }) {
  return (
    <Box component="section" aria-label="核算进度">
      <Typography variant="subtitle1" component="h2">
        {status[value.state]}
      </Typography>
      <Typography role="status">
        已算 {value.calculated} 人　待补 {value.incomplete} 人　待处理 {value.waiting} 人　处理中{' '}
        {value.processing} 人
      </Typography>
      <Typography variant="body2" color="text.secondary">
        任务号 {value.taskId}
      </Typography>
    </Box>
  );
}
export function useTask(session: Models['Principal'], visit: string, refresh: () => void) {
  const active = useRef<symbol | undefined>(undefined);
  const interrupt = useRef(false);
  type Verification = Models['PayrollGroupComparison'];
  const [comparison, setComparison] = useState<Verification>();
  const [checking, setChecking] = useState(false);
  const [running, setRunning] = useState(false);
  const [pick, setPick] = useState<string>();
  const [snapshot, setSnapshot] = useState<Task>();
  const [failed, setFailed] = useState<{ reason: string; retry?: Send }>();
  useLayoutEffect(() => {
    setPick(undefined);
    setComparison(undefined);
    setChecking(false);
    setRunning(false);
    setSnapshot(undefined);
    setFailed(undefined);
    return () => {
      active.current = undefined;
    };
  }, [visit]);
  async function compare(roster: Roster) {
    const { periodId, payerId, groupId, current: revision, task, impact } = roster;
    if (active.current || !revision || !task?.step || !impact) return;
    const stamp = Symbol();
    active.current = stamp;
    const valid = sessionGuard();
    const here = () => active.current === stamp && valid();
    interrupt.current = false;
    setFailed(undefined);
    setComparison(undefined);
    setChecking(true);
    setRunning(true);
    let previous: string | undefined;
    try {
      while (here() && !interrupt.current) {
        const ack: Verification = await api
          .POST('/api/v1/payroll/group-runs/comparisons', {
            params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': crypto.randomUUID() } },
            body: {
              periodId,
              payerId,
              groupId,
              revision,
              taskId: task.taskId,
              step: task.step,
              proof: impact.proof,
              previous,
            },
          })
          .then(unwrap);
        if (!here()) return;
        setComparison(ack);
        if (ack.complete) break;
        previous = ack.requestId;
      }
    } catch (e) {
      if (!here()) return;
      setComparison(undefined);
      setFailed({ reason: message(e) });
    } finally {
      if (here()) {
        active.current = undefined;
        setRunning(false);
        setChecking(false);
        refresh();
      }
    }
  }
  async function process(request: Send) {
    setComparison(undefined);
    if (active.current) return;
    const stamp = Symbol();
    active.current = stamp;
    interrupt.current = false;
    const valid = sessionGuard();
    const here = () => active.current === stamp && valid();
    setFailed(undefined);
    setRunning(true);
    try {
      while (here()) {
        const ack = await api
          .POST('/api/v1/payroll/group-runs/tasks', {
            params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': request.key } },
            body: request.body,
          })
          .then(unwrap);
        if (!here()) return;
        setSnapshot(ack);
        if (ack.state !== 'RUNNING' || request.body.action === 'pause' || !ack.step) break;
        const { periodId, payerId, groupId, revision } = request.body;
        request = {
          key: crypto.randomUUID(),
          body: {
            periodId,
            payerId,
            groupId,
            revision,
            taskId: ack.taskId,
            step: ack.step,
            action: interrupt.current ? 'pause' : 'advance',
          },
        };
      }
    } catch (e) {
      if (!here()) return;
      const retry = !(e instanceof ApiError) || !e.status || e.status === 408 || e.status >= 500;
      setFailed({ reason: message(e), retry: retry ? request : undefined });
    } finally {
      if (here()) {
        active.current = undefined;
        setSnapshot(undefined);
        setRunning(false);
        refresh();
      }
    }
  }
  function command(roster: Roster, action: Command['action'], selections?: Command['selections']) {
    if (!roster.current) return;
    const body: Command = {
      periodId: roster.periodId,
      payerId: roster.payerId,
      groupId: roster.groupId,
      revision: roster.current,
      action,
      selections,
      proof: action === 'changes' ? roster.impact?.proof : undefined,
      retryPerson: action === 'changes' ? roster.impact?.retryPerson : undefined,
      taskId: roster.task?.taskId,
      step: roster.task?.step,
    };
    void process({ key: crypto.randomUUID(), body });
  }
  const actions = (roster?: Roster, verified = false) => {
    if (running)
      return (
        <Button
          onClick={() => {
            interrupt.current = true;
          }}
        >
          {checking ? '停止对照' : '本段完成后暂停'}
        </Button>
      );
    if (!roster) return null;
    const affected = verified && !!roster.impact?.count;
    const scope = affected ? roster.impact?.proof : roster.current;
    if (failed?.retry) return <Button onClick={() => void process(failed.retry!)}>按原请求续办</Button>;
    return (
      <>
        {(roster.canStart || affected) && <Button onClick={() => setPick(scope)}>选用已有评估</Button>}
        {(roster.canStart || affected) && pick && pick === scope && (
          <EvaluationPicker
            key={pick}
            roster={roster}
            close={() => setPick(undefined)}
            start={(items) => {
              setPick(undefined);
              command(roster, affected ? 'changes' : 'start', items);
            }}
          />
        )}
        {roster.canStart && (
          <Button variant="contained" onClick={() => command(roster, 'start')}>
            开始核算
          </Button>
        )}
        {verified && (affected || roster.task?.state === 'PAUSED') && (
          <Button variant="contained" onClick={() => command(roster, 'changes')}>
            {affected ? '重算受影响人员' : '保留已算结果并结束重算'}
          </Button>
        )}
        {verified && !affected && roster.task?.state === 'DONE' && !roster.task.incomplete && (
          <Button onClick={() => void compare(roster)}>全量试算对照</Button>
        )}
        {roster.task?.canAdvance && (
          <Button variant="contained" onClick={() => command(roster, 'advance')}>
            继续核算
          </Button>
        )}
        {roster.task?.canPause && <Button onClick={() => command(roster, 'pause')}>暂停核算</Button>}
        {roster.task?.canResume && <Button onClick={() => command(roster, 'resume')}>恢复核算</Button>}
      </>
    );
  };
  return {
    running,
    actions,
    comparison: (proof?: string) =>
      comparison &&
      comparison.proof === proof &&
      comparison.complete && (
        <Alert severity={comparison.matched ? 'success' : 'error'}>
          {comparison.matched
            ? '增量与全量结果一致，已核 ' + comparison.checked + ' 人'
            : '增量与全量结果不一致，请复核计薪依据'}
        </Alert>
      ),
    body: (
      <>
        {failed && <Alert severity="error">{failed.reason}</Alert>}
        {running && <LinearProgress aria-label={checking ? '正在全量对照' : '正在核算'} />}
        {checking && comparison && (
          <Typography role="status">
            已对照 {comparison.checked} 人，共 {comparison.total} 人
          </Typography>
        )}
        {snapshot && <TaskProgress value={snapshot} />}
      </>
    ),
  };
}
