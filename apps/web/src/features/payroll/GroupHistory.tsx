import { useEffect, useRef, useState } from 'react';
import { Alert, Button, Stack, TextField, Typography } from '@mui/material';
import { api, sessionGuard, type Models, unwrap } from '@chnhcm/api-client';
import { recordedTime } from '@chnhcm/ui';
import { message, useRead } from '../../shared/useRead';
import { cents } from './settlementAmount';

type Roster = Models['PayrollGroupRoster'];
type Version = Models['PayrollRunVersion'];
type Member = Models['PayrollRosterPerson'];
const kinds = { ADDED: '本期新增', REMOVED: '本期移出', INCOMPLETE: '应算未成', DIFFERENCE: '实发差额' };
function money(v?: Models['PayrollGroupOutcome']) {
  if (!v) return '无记录';
  if (v.state === 'INCOMPLETE') return '待补';
  return v.amounts ? cents(v.amounts.netCents) + ' 元' : '无法核对';
}
export function NetChange({ member }: { member: Member }) {
  const v = member.variance;
  if (!v) return null;
  return (
    <>
      <Typography>
        {kinds[v.kind]}　{v.netCents != null ? cents(v.netCents) + ' 元' : ''}
      </Typography>
      <div>上期 {money(v.previous)}</div>
      <div>本期 {money(v.current)}</div>
    </>
  );
}
export function ComparePeriods({ threshold, start }: { threshold: string; start: (value: string) => void }) {
  const [draft, setDraft] = useState(threshold || '0');
  return (
    <Stack
      component="form"
      direction="row"
      flexWrap="wrap"
      gap={1}
      onSubmit={(event) => {
        event.preventDefault();
        if (draft.trim()) start(draft.trim());
      }}
    >
      <TextField
        label="实发差额至少（元）"
        size="small"
        required
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
      />
      <Button type="submit" disabled={!draft.trim()}>
        与上期对照
      </Button>
    </Stack>
  );
}

export function GroupHistory({
  roster,
  session,
  refresh,
  setProblem,
}: {
  roster: Roster;
  session: Models['Principal'];
  refresh: () => void;
  setProblem: (message: string) => void;
}) {
  const [show, setShow] = useState(false);
  const [pending, setPending] = useState(false);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const { periodId, groupId, payerId } = roster;
  const stored = useRead(show ? JSON.stringify([periodId, groupId, payerId]) : undefined, () =>
    api
      .GET('/api/v1/payroll/group-runs', {
        params: { query: { periodId, groupId, payerId, archives: true, passive: true } },
      })
      .then(unwrap),
  );
  useEffect(() => {
    if (!stored.data || !show || pending) return;
    const timer = window.setTimeout(stored.refresh, 10000);
    return () => clearTimeout(timer);
  }, [stored.refresh, stored.data, show, pending]);
  async function handle(v: Version, action: 'archive' | 'restore') {
    if (pending) return;
    const valid = sessionGuard();
    setPending(true);
    setProblem('');
    try {
      await api
        .POST('/api/v1/payroll/group-runs/archive', {
          params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': crypto.randomUUID() } },
          body: {
            periodId,
            groupId,
            payerId,
            runId: v.runId,
            revision: v.revision,
            expected: v.archiveVersion,
            action,
          },
        })
        .then(unwrap);
    } catch (e) {
      if (valid() && alive.current) setProblem(message(e));
    } finally {
      if (valid() && alive.current) {
        setPending(false);
        stored.invalidate();
        refresh();
      }
    }
  }
  return (
    <Stack gap={1}>
      {roster.versions
        ?.filter((v) => v.canArchive)
        .map((v) => (
          <Button
            key={v.revision}
            disabled={pending}
            onClick={() => void handle(v, 'archive')}
            sx={{ alignSelf: 'flex-start' }}
          >
            归档 {recordedTime(v.recordedAt)} 的{v.cancelled ? '已取消' : '已封存'}批次　{v.runId}
          </Button>
        ))}
      <Button
        disabled={pending}
        sx={{ alignSelf: 'flex-start' }}
        aria-expanded={show}
        onClick={() => setShow(!show)}
      >
        {show ? '收起归档记录' : '查看归档记录'}
      </Button>
      {show &&
        (stored.error ? (
          <Alert severity="error">{stored.error}</Alert>
        ) : (
          stored.data &&
          (stored.data.versions?.length ? (
            stored.data.versions.map((v) => (
              <Stack key={v.revision} gap={0.5}>
                <Typography>
                  {v.cancelled ? '已取消' : '已封存'}　冻结于{' '}
                  <time dateTime={v.recordedAt}>{recordedTime(v.recordedAt)}</time>
                </Typography>
                <Typography variant="body2">
                  批号 {v.runId}　版号 {v.revision}
                </Typography>
                {v.canRestore && (
                  <Button
                    disabled={pending}
                    sx={{ alignSelf: 'flex-start' }}
                    onClick={() => void handle(v, 'restore')}
                  >
                    恢复原批查阅
                  </Button>
                )}
              </Stack>
            ))
          ) : (
            <Typography>没有可查的归档批次</Typography>
          ))
        ))}
    </Stack>
  );
}
