import { useEffect, useRef, useState } from 'react';
import { Alert, Box, Button, MenuItem, Stack, Typography } from '@mui/material';
import { useSearchParams } from 'react-router-dom';
import {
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
  const desk = useRead(
    session.instanceId + session.subjectId,
    () => api.GET('/api/v1/payroll/workbench').then(unwrap),
    'fresh',
  );
  const term = params.get('assignment') || '',
    period = params.get('period') || '',
    trial = params.get('trial') || '';
  const person = desk.data?.terms.find((t) => t.assignmentId === term);
  const path = { assignmentId: term };
  const detail = useRead(
    person ? term : undefined,
    () => api.GET(base, { params: { path } }).then(unwrap),
    'fresh',
  );
  const result = useRead(
    person && detail.data && trial ? term + trial : undefined,
    () => api.GET('/api/v1/payroll/trials/{id}', { params: { path: { id: trial } } }).then(unwrap),
    'fresh',
  );
  const [draft, setDraft] = useState<Draft>(),
    [dirty, setDirty] = useState(false);
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false);
  const alive = useRef(true),
    lastControl = useRef<HTMLElement | null>(null);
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
  const setSelection = (changes: Record<string, string>) =>
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      for (const [key, value] of Object.entries(changes)) {
        if (value) next.set(key, value);
        else next.delete(key);
      }
      return next;
    });
  const close = () => {
    setDraft(undefined);
    setDirty(false);
    requestAnimationFrame(() => lastControl.current?.focus());
  };
  const committed = useRef(false);
  const leave = useDraftExit(!!draft && dirty, () => committed.current, close);
  const failure = (e: unknown) => {
    setError(message(e));
    if (e instanceof ApiError && [403, 404].includes(e.status)) {
      close();
      desk.invalidate();
      detail.invalidate();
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
        await api.GET('/api/v1/payroll/trial-receipts/{submissionId}', { params: { path: { submissionId } } }),
      ),
      outcome: 'accepted',
    }),
    finished: (v) => {
      setError('');
      setSelection({ assignment: v.assignmentId, period: v.calendar.id, trial: v.id });
      detail.invalidate();
    },
    failed: failure,
    definitive: (e) => e instanceof ApiError && e.status >= 400 && e.status < 500,
  });
  const edit = (d: Draft, element: HTMLElement) => {
    lastControl.current = element;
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
      detail.invalidate();
      result.invalidate();
    }
    close();
  };
  const select = (changes: Record<string, string>) => {
    setError('');
    setSelection(changes);
  };
  const access = desk.data,
    state = detail.data;
  const { invalidate: invalidateDesk } = desk;
  const history = state?.history;
  useEffect(() => {
    if (!access || history === undefined) return;
    let active = true;
    let checking = false;
    const recheck = async () => {
      if (checking || document.visibilityState !== 'visible') return;
      checking = true;
      try {
        const current = unwrap(await api.GET('/api/v1/payroll/access', {
          params: { query: { assignmentId: term } },
        }));
        if (current.read && current.run === access.run && current.configure === access.configure &&
            !!current.history === history) return;
      } catch {
        // Reload through the normal protected view on a failed permission check.
      } finally {
        checking = false;
      }
      if (active) {
        setDraft(undefined);
        setDirty(false);
        invalidateDesk();
      }
    };
    const timer = window.setInterval(() => void recheck(), 10000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [access, history, term, invalidateDesk]);
  const availableResult = result.data?.assignmentId === term ? result.data : undefined;
  const fetchError = desk.error || detail.error || result.error;
  const blocked = busy || submission.busy;
  return (
    <Box className="standard-page object-page">
      <RecordControl
        identity={
          <Typography component="h1" className="record-control-name">
            {payrollTitle}
          </Typography>
        }
        navigation={null}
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
            access?.configure && (
              <Button
                disabled={blocked}
                onClick={(e) => edit({ kind: 'period', month: '', basis: 'WEEKDAYS' }, e.currentTarget)}
              >
                建立工资期
              </Button>
            )
          )
        }
      />
      <Box className="page-scroll" data-page-scroll tabIndex={0} role="region" aria-label="工资工作台正文">
        <Stack spacing={2} sx={{ p: 2, overflowWrap: 'anywhere' }}>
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
                      detail.invalidate();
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
          {access && draft && access.configure ? (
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
            access && (
              <ObjectForm>
                <ObjectDetailSection title="工资试算">
                  <ObjectTextField
                    select
                    label="工资期"
                    disabled={blocked}
                    value={access.calendars.some((c) => c.id === period) ? period : ''}
                    onChange={(e) => select({ period: e.target.value, trial: '' })}
                  >
                    {access.calendars.map((c) => (
                      <MenuItem key={c.id} value={c.id}>
                        {c.month} · {c.denominator} 个计薪日
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                  <ObjectTextField
                    select
                    label="人员与任职"
                    disabled={blocked}
                    value={person ? term : ''}
                    onChange={(e) => select({ assignment: e.target.value, trial: '' })}
                  >
                    {access.terms.map((t) => (
                      <MenuItem key={t.assignmentId} value={t.assignmentId}>
                        {t.name || '获权人员'} {t.number} · 任职 {t.assignmentId.slice(0, 8)}
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                  {access.terms.length === 0 && <Typography>尚无可核算的个人基本工资。</Typography>}
                  {state && access.run && (
                    <Stack direction="row" gap={1} flexWrap="wrap">
                      <Button
                        variant="contained"
                        disabled={blocked || !period || !state.head}
                        onClick={() => {
                          submission.start();
                          void submission.submit({ assignment: term, calendar: period });
                        }}
                      >
                        执行试算
                      </Button>
                    </Stack>
                  )}
                </ObjectDetailSection>
                {state && (
                  <ObjectDetailSection title="基本工资输入">
                    {state.sources.map((s) => (
                      <Stack key={s.deliveryId} spacing={0.5} alignItems="flex-start">
                        <Typography>
                          {awardLabels[s.action]} · {s.from} · {money(s.amount)} 元/
                          {s.frequency === 'YEAR' ? '年' : '月'}
                        </Typography>
                        {s.issue && <Alert severity="warning">{s.issue}</Alert>}
                        {access.configure && (
                          <Button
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
                    ))}
                  </ObjectDetailSection>
                )}
                {state && state.trials.length > 0 && (
                  <ObjectDetailSection title="试算记录">
                    {state.trials
                      .filter(
                        (t) => !period || access.calendars.find((c) => c.id === period)?.month === t.month,
                      )
                      .map((t) => (
                        <Button key={t.id} disabled={blocked} onClick={() => select({ trial: t.id })}>
                          {t.month} ·{' '}
                          {trialStatus[t.id === availableResult?.id ? availableResult.status : t.status]} ·{' '}
                          {t.id.slice(0, 8)}
                        </Button>
                      ))}
                  </ObjectDetailSection>
                )}
                {availableResult && state && (
                  <TrialFacts
                    value={availableResult}
                    history={state.history}
                    canCancel={access.run && !blocked}
                    cancel={() =>
                      void execute(async () => {
                        unwrap(
                          await api.POST('/api/v1/payroll/trials/{id}/cancel', {
                            params: { path: { id: trial }, header },
                            body: {},
                          }),
                        );
                        detail.invalidate();
                        result.invalidate();
                      })
                    }
                  />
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
