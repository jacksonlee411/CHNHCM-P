import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Box, Button, LinearProgress, Stack, Typography } from '@mui/material';
import { api, ApiError, sessionGuard, type Models, unwrap } from '@chnhcm/api-client';
import { message } from '../../shared/useRead';
import { cents } from './settlementAmount';
import { EvaluationPicker } from './EvaluationPicker';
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
  return (
    <Stack spacing={1} sx={{ mt: 2 }}>
      <Typography variant="h6" component="h3">
        {outcome[value.state]}
      </Typography>
      {value.issue && <Alert severity="warning">{value.issue}</Alert>}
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
          <details>
            <summary>本次采用的原件</summary>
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
  const [running, setRunning] = useState(false);
  const [pick, setPick] = useState<string>();
  const [snapshot, setSnapshot] = useState<Task>();
  const [failed, setFailed] = useState<{ reason: string; retry?: Send }>();
  useLayoutEffect(() => {
    setPick(undefined);
    setRunning(false);
    setSnapshot(undefined);
    setFailed(undefined);
    return () => {
      active.current = undefined;
    };
  }, [visit]);
  async function process(request: Send) {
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
      taskId: roster.task?.taskId,
      step: roster.task?.step,
    };
    void process({ key: crypto.randomUUID(), body });
  }
  const actions = (roster?: Roster) => {
    if (running)
      return (
        <Button
          onClick={() => {
            interrupt.current = true;
          }}
        >
          本段完成后暂停
        </Button>
      );
    if (!roster) return null;
    if (failed?.retry) return <Button onClick={() => void process(failed.retry!)}>按原请求续办</Button>;
    return (
      <>
        {roster.canStart && <Button onClick={() => setPick(roster.current)}>选用已有评估</Button>}
        {roster.canStart && pick && pick === roster.current && (
          <EvaluationPicker
            key={pick}
            roster={roster}
            close={() => setPick(undefined)}
            start={(items) => {
              setPick(undefined);
              command(roster, 'start', items);
            }}
          />
        )}
        {roster.canStart && (
          <Button variant="contained" onClick={() => command(roster, 'start')}>
            开始核算
          </Button>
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
    body: (
      <>
        {failed && <Alert severity="error">{failed.reason}</Alert>}
        {running && <LinearProgress aria-label="正在核算" />}
        {snapshot && <TaskProgress value={snapshot} />}
      </>
    ),
  };
}
