import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Box, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useSearchParams } from 'react-router-dom';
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
import { usePageTitle } from '../../shared/navigation';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRuleSubmission } from '../readiness/useRuleSubmission';
import { awardLabels } from '../compensation/basePay';
import { money } from '../compensation/rates';
import './workbench.css';
import { DeskList } from './DeskList';
import { TrialFacts, trialStatus } from './TrialFacts';

export const payrollPath = '/payroll/workbench';
export const payrollTitle = '工资工作台';
export const payrollAccess = () => api.GET('/api/v1/payroll/access').then(unwrap);
const base = '/api/v1/payroll/assignments/{assignmentId}';
type Session = Models['Principal'];
type Source = Models['PayrollDelivery'];
type Trial = Models['PayrollTrial'];
type Draft =
  | { kind: 'period'; month: string; basis: string }
  | { kind: 'mapping'; source: Source; from: string; frequency: string; factor: string };

export function Workbench({ session }: { session: Session }) {
  usePageTitle(payrollTitle);
  const [params, setParams] = useSearchParams();
  const appliedParams = useRef(params);
  useLayoutEffect(() => {
    appliedParams.current = params;
  }, [params]);
  const term = params.get('assignment') || '',
    trial = params.get('trial') || '';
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
  const desk = useRead(JSON.stringify([session.instanceId, session.subjectId, query]), () => {
    const poll = passive.current;
    passive.current = false;
    return api
      .GET('/api/v1/payroll/workbench', { params: { query: { ...query, passive: poll } } })
      .then(unwrap);
  });
  const access = desk.data,
    person = term ? access?.terms[0] : undefined,
    period = access?.period || '';
  useLayoutEffect(() => {
    if (!access || !period || term || (params.get('period') === period && query.page === access.page)) return;
    const next = new URLSearchParams(params);
    next.set('period', period);
    if (query.page !== access.page) next.set('page', String(access.page));
    appliedParams.current = next;
    setParams(next, { replace: true });
  }, [access, period, term, params, query.page, setParams]);
  const path = { assignmentId: term };
  const [historyFor, setHistoryFor] = useState('');
  const past = useRead(
    person?.history && historyFor === term ? term : undefined,
    () => api.GET(base, { params: { path } }).then(unwrap),
    'fresh',
  );
  const result = useRead(
    person && trial
      ? JSON.stringify([
          term,
          period,
          trial,
          person.history,
          person.history
            ? person.trials?.find((t) => t.id === trial)?.status
            : person.sources?.map((s) => s.revision),
        ])
      : undefined,
    () => api.GET('/api/v1/payroll/trials/{id}', { params: { path: { id: trial } } }).then(unwrap),
    'fresh',
  );
  const [draft, setDraft] = useState<Draft>(),
    [dirty, setDirty] = useState(false);
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false);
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
    const next = new URLSearchParams(appliedParams.current);
    for (const [key, value] of Object.entries(changes)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    if (next.toString() === appliedParams.current.toString()) return false;
    appliedParams.current = next;
    setParams(next, { flushSync: true });
    return true;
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
  const submission = useRuleSubmission<
    { assignment: string; calendar: string },
    Trial & { outcome: 'accepted' }
  >('base-pay-trial', session, {
    send: async (cmd, key) => ({
      ...unwrap(
        await api.POST('/api/v1/payroll/assignments/{assignmentId}/trials', {
          params: { path: { assignmentId: cmd.assignment }, header: { ...header, 'Idempotency-Key': key } },
          body: { calendarId: cmd.calendar },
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
    finished: (v) => {
      setError('');
      setSelection({ assignment: v.assignmentId, period: v.calendar.id, trial: v.id });
      desk.invalidate();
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
    if (draft.kind === 'period') {
      const v = unwrap(
        await api.POST('/api/v1/payroll/periods', {
          params: { header },
          body: { month: draft.month, basis: draft.basis },
        }),
      );
      if (!same() || !alive.current) return;
      committed.current = true;
      setSelection({ period: v.id, trial: '' });
      desk.invalidate();
    } else {
      unwrap(
        await api.POST('/api/v1/payroll/assignments/{assignmentId}/mapping', {
          params: { path, header },
          body: {
            version: draft.source.version,
            from: draft.from,
            frequency: draft.frequency,
            factor: Number(draft.factor),
            expectedRevision:
              [...draft.source.mappings].reverse().find((m) => m.from <= draft.from)?.revision ?? '',
          },
        }),
      );
      if (!same() || !alive.current) return;
      desk.invalidate();
      result.invalidate();
    }
    close();
  };
  const select = (changes: Record<string, string>) => {
    setError('');
    setSelection(changes);
  };
  const { refresh } = desk;
  useEffect(() => {
    if (!access) return;
    const timer = window.setTimeout(() => {
      if (document.visibilityState === 'visible') {
        passive.current = true;
        refresh();
      }
    }, 10000);
    return () => clearTimeout(timer);
  }, [refresh, access]);
  const lostAccess = desk.status === 401 || desk.status === 403 || desk.status === 404;
  const sourceUnavailable =
    draft?.kind === 'mapping' &&
    !!person &&
    ![...(person.sources || []), person.blocker].some((s) => s?.deliveryId === draft.source.deliveryId);
  useEffect(() => {
    if ((access && !access.configure) || lostAccess || sourceUnavailable) {
      setDraft(undefined);
      setDirty(false);
    }
  }, [access, lostAccess, sourceUnavailable]);
  useLayoutEffect(() => {
    if (draft || !access || !restoreControl.current) return;
    const target = document.getElementById(lastControl.current) || document.getElementById('payroll-more');
    if (target) {
      target.focus();
      restoreControl.current = false;
    }
  }, [draft, access]);
  const availableResult =
    result.data?.assignmentId === term && result.data?.calendar.id === period ? result.data : undefined;
  const fetchError =
    desk.error ||
    past.error ||
    result.error ||
    (result.data && !availableResult ? '所选试算与工资期或任职不符' : undefined);
  const blocked = busy || submission.busy;
  const run = (id: string) => {
    submission.start();
    void submission.submit({ assignment: id, calendar: period });
  };
  const feedback = (
    <>
      {' '}
      {(error || fetchError) && (
        <Alert
          severity="error"
          ref={errorBox}
          tabIndex={-1}
          action={
            fetchError && (
              <Button
                onClick={() => {
                  desk.invalidate();
                  past.invalidate();
                  result.invalidate();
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
      {submission.pending.map((ref) => (
        <Alert
          key={ref.submissionId}
          severity="info"
          action={<Button onClick={() => void submission.recover(ref)}>按原号查回</Button>}
        >
          试算申请 {ref.submissionId}
        </Alert>
      ))}
    </>
  );
  const sourceLine = (s: Source, editable: boolean) => (
    <Stack key={s.deliveryId + s.from} spacing={0.5} alignItems="flex-start">
      <Typography>
        {awardLabels[s.action]} · {s.from}
        {s.until && ' 至 ' + s.until + ' 前'} · {money(s.amount)} 元/{s.frequency === 'YEAR' ? '年' : '月'}
      </Typography>
      {s.issue && <Alert severity="warning">{s.issue}</Alert>}
      {editable && access?.configure && (
        <Button
          id={'mapping-' + s.deliveryId + '-' + s.from}
          disabled={blocked}
          onClick={(e) =>
            edit(
              {
                kind: 'mapping',
                source: s,
                from: s.mapping?.from || access.defaultEffectiveDate,
                frequency: s.mapping?.frequency || s.frequency,
                factor: s.mapping ? String(s.mapping.factor) : '',
              },
              e.currentTarget,
            )
          }
        >
          {s.mapping ? '维护项目映射' : '建立项目映射'}
        </Button>
      )}
    </Stack>
  );
  if (!term && !draft)
    return (
      <DeskList
        session={session}
        desk={
          access && (!access.period || (params.get('period') === access.period && query.page === access.page))
            ? access
            : undefined
        }
        params={params}
        update={(changes) => {
          setError('');
          if (!setSelection(changes)) desk.refresh();
        }}
        run={run}
        busy={blocked}
        messages={feedback}
        error={desk.error}
        denied={desk.status === 403 || desk.status === 401}
        create={(el) => edit({ kind: 'period', month: '', basis: 'WEEKDAYS' }, el)}
      />
    );
  return (
    <Box className="standard-page object-page">
      <RecordControl
        identity={
          <Typography component="h1" className="record-control-name">
            {draft
              ? draft.kind === 'period'
                ? '建立工资期'
                : '基本工资项目映射'
              : person?.name || '任职工资试算'}
          </Typography>
        }
        navigation={
          !draft && (
            <Button
              onClick={() =>
                select({
                  assignment: '',
                  trial: '',
                  period: period || params.get('period') || '',
                  selected: term,
                })
              }
            >
              返回工资工作台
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
            person && (
              <>
                <Typography>
                  {access?.calendars.find((c) => c.id === period)?.month} · {person.number} ·{' '}
                  {person.recordNumber} 号{person.primary ? '主岗' : '兼岗'}
                </Typography>
                {access?.run && (
                  <Button variant="contained" disabled={!person.canRun || blocked} onClick={() => run(term)}>
                    执行试算
                  </Button>
                )}
              </>
            )
          )
        }
      />
      <Box className="page-scroll" data-page-scroll tabIndex={0} role="region" aria-label="工资工作台正文">
        <Stack spacing={2} sx={{ p: 2, overflowWrap: 'anywhere' }}>
          {feedback}
          {access && draft && access.configure && !sourceUnavailable ? (
            <ObjectForm>
              <form
                id="payroll-configuration"
                onSubmit={(e) => {
                  e.preventDefault();
                  void execute(save);
                }}
              >
                {draft.kind === 'period' ? (
                  <ObjectDetailSection title="建立工资期">
                    <ObjectTextField
                      required
                      label="工资月份"
                      type="month"
                      value={draft.month}
                      onChange={(e) => update({ ...draft, month: e.target.value })}
                      slotProps={{ inputLabel: { shrink: true } }}
                    />
                    <ObjectTextField
                      select
                      label="计薪日"
                      value={draft.basis}
                      onChange={(e) => update({ ...draft, basis: e.target.value })}
                    >
                      <MenuItem value="WEEKDAYS">周一至周五</MenuItem>
                      <MenuItem value="CALENDAR">自然日</MenuItem>
                    </ObjectTextField>
                  </ObjectDetailSection>
                ) : (
                  <ObjectDetailSection title="基本工资项目映射">
                    <ObjectDetailField label="工资项目">基本工资</ObjectDetailField>
                    <ObjectTextField
                      required
                      type="date"
                      label="映射生效日期"
                      value={draft.from}
                      onChange={(e) => update({ ...draft, from: e.target.value })}
                    />
                    <ObjectTextField
                      select
                      label="约定频率"
                      value={draft.frequency}
                      onChange={(e) => update({ ...draft, frequency: e.target.value })}
                    >
                      <MenuItem value="MONTH">月薪</MenuItem>
                      <MenuItem value="YEAR">年薪</MenuItem>
                    </ObjectTextField>
                    <ObjectTextField
                      required
                      label="原报价折算期数"
                      type="number"
                      value={draft.factor}
                      onChange={(e) => update({ ...draft, factor: e.target.value })}
                    />
                  </ObjectDetailSection>
                )}
              </form>
            </ObjectForm>
          ) : (
            person &&
            access && (
              <ObjectForm>
                <ObjectDetailSection title="本期基本工资输入">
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
                            const next = new URLSearchParams(params);
                            next.set('trial', t.id);
                            return (
                              <tr key={t.id}>
                                <td>
                                  <Link to={'?' + next}>
                                    <time dateTime={t.recordedAt}>{recordedTime(t.recordedAt)}</time>
                                  </Link>
                                </td>
                                <td>{trialStatus[t.status]}</td>
                                <td>{money(t.gross)}</td>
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
                {availableResult && person && (
                  <TrialFacts
                    value={availableResult}
                    history={person.history}
                    canCancel={access.run && !blocked}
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
                )}
                {person.history && (
                  <details onToggle={(e) => setHistoryFor(e.currentTarget.open ? term : '')}>
                    <summary>查看历次工资核定</summary>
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
