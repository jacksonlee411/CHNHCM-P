import { PayServiceFact } from './BasePayFacts';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import {
  EffectiveDates,
  HistoryNotice,
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { message, useRead } from '../../shared/useRead';
import { money } from './rates';

type Command = Models['AllowanceCommand'];
type Decision = Models['AllowanceDecision'];
const path = '/api/v1/compensation/assignments/{assignmentId}/allowances';
const originalPath = '/api/v1/compensation/allowances/{allowanceId}/revisions/{revision}';
const unitLabel = (value: string) => (value === 'DAY' ? '日' : value === 'YEAR' ? '年' : '月');
const dayBefore = (until?: string) =>
  until ? new Date(Date.parse(until + 'T00:00:00Z') - 86400000).toISOString().slice(0, 10) : '';

function DecisionFacts({ record, payer }: { record: Decision; payer?: number }) {
  const quote = record.quote;
  return (
    <ObjectDetailSection title={quote.componentName || '个人待遇'}>
      <ObjectDetailField label="享受口径">
        {record.entitlement === 'PERSON' ? '按人' : '按任职'}
      </ObjectDetailField>
      <ObjectDetailField label="金额取法">
        {record.mode === 'FOLLOW' ? '随计划标准' : '个人固定额'}
      </ObjectDetailField>
      <ObjectDetailField label="核给时金额">
        {money(quote.amount)} 元/{unitLabel(quote.frequency)}
      </ObjectDetailField>
      <ObjectDetailField label="生效日期">
        {record.from}
        {record.until && ' 至 ' + dayBefore(record.until)}
      </ObjectDetailField>
      <ObjectDetailField label="发薪任职">
        {payer === undefined ? record.payAssignment : payer + ' 号' + (payer === 0 ? '主岗' : '兼岗')}
      </ObjectDetailField>
      {record.withdraw && <Typography>已撤回</Typography>}
      <details>
        <summary>查看核给依据</summary>
        {record.planSource && <ObjectDetailField label="计划原版">{record.planSource}</ObjectDetailField>}
        {record.scopeVersion && <ObjectDetailField label="资格原版">{record.scopeVersion}</ObjectDetailField>}
        {record.hrService && <PayServiceFact service={record.hrService} original />}
        <ObjectDetailField label="任职来源">{record.assignmentSource}</ObjectDetailField>
        <ObjectDetailField label="记录人及时刻">
          {record.operator} · <time dateTime={record.recordedAt}>{recordedTime(record.recordedAt)}</time>
        </ObjectDetailField>
      </details>
    </ObjectDetailSection>
  );
}

export function AllowancePanel({
  assignment,
  session,
}: {
  assignment: string;
  session: Models['Principal'];
}) {
  const [params, setParams] = useSearchParams(),
    location = useLocation(),
    navigate = useNavigate();
  const today = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date());
  const [day, setDay] = useState(params.get('businessAt') || today);
  const [source, setSource] = useState(''),
    [revision, setRevision] = useState('');
  const [draft, setDraft] = useState<Command>(),
    [dirty, setDirty] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState('');
  const key = useRef(''),
    done = useRef(false),
    opener = useRef(''),
    focus = useRef(false),
    alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const originalId = params.get('allowanceId') || '',
    originalRevision = params.get('allowanceRevision') || '';
  const at = draft?.from || day;
  const view = useRead(
    !originalId && /^\d{4}-\d{2}-\d{2}$/.test(at)
      ? JSON.stringify([session.subjectId, assignment, at])
      : undefined,
    () =>
      api
        .GET(path, { params: { path: { assignmentId: assignment }, query: { businessAt: at } } })
        .then(unwrap),
  );
  const original = useRead(
    originalId && originalRevision
      ? JSON.stringify([session.subjectId, originalId, originalRevision])
      : undefined,
    () =>
      api
        .GET(originalPath, { params: { path: { allowanceId: originalId, revision: originalRevision } } })
        .then(unwrap),
    'fresh',
  );
  const data = view.data;
  const head = data?.records.find((v) => v.allowanceId === source);
  const record = data?.records.find((v) => v.allowanceId === source && v.revision === revision) || head;
  const effective = data?.records.find((v) => v.allowanceId === source && v.effectiveOnDate);
  const form = draft?.withdraw
    ? {
        ...draft,
        payAssignment: effective?.payAssignment || '',
        amount: effective?.quote.amount || '',
        mode: effective?.mode ?? draft.mode,
      }
    : draft;
  const choice = data?.choices.find(
    (v) => v.planId === draft?.planId && v.componentId === draft?.componentId,
  );
  const reset = () => {
    setDraft(undefined);
    setDirty(false);
    setError('');
    focus.current = true;
  };
  const exit = useDraftExit(!!draft && dirty, () => done.current, reset);
  useEffect(() => {
    if (view.status === 403 || view.status === 404 || (data && !data.canWrite)) {
      reset();
    }
  }, [view.status, data?.canWrite]);
  useLayoutEffect(() => {
    if (!draft && focus.current) {
      document.getElementById(opener.current)?.focus();
      focus.current = false;
    }
  }, [draft, data]);
  const update = (input: Partial<Command>) => {
    setDraft((v) => (v ? { ...v, ...input } : v));
    key.current = crypto.randomUUID();
    setDirty(true);
    setNotice('');
  };
  const start = (action: 'new' | 'correct' | 'add' | 'withdraw') => {
    const prior = action === 'new' ? undefined : record;
    opener.current = 'benefit-' + action;
    done.current = false;
    key.current = crypto.randomUUID();
    setError('');
    setNotice('');
    setDirty(false);
    setDraft({
      planId: prior?.quote.planId || '',
      componentId: prior?.quote.componentId || '',
      planRevision: prior?.quote.planRevision || '',
      allowanceId: prior?.allowanceId,
      expectedVersion: prior?.editVersion ?? (prior ? head?.revision : undefined),
      from: action === 'correct' ? prior!.from : day,
      validThrough: action !== 'withdraw' && prior?.until ? dayBefore(prior.until) : undefined,
      mode: prior?.mode || 'FIXED',
      payAssignment: prior?.payAssignment || assignment,
      amount: prior?.mode === 'FIXED' ? prior.quote.amount : '',
      withdraw: action === 'withdraw',
    });
  };
  const save = async () => {
    if (!form || busy || (form.withdraw && !effective)) return;
    const same = sessionGuard();
    setBusy(true);
    setError('');
    try {
      const saved = unwrap(
        await api.POST(path, {
          params: {
            path: { assignmentId: assignment },
            header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': key.current },
          },
          body: {
            ...form,
            planRevision: choice?.planRevision || form.planRevision,
            amount: form.mode === 'FIXED' ? form.amount : undefined,
            validThrough: form.validThrough || undefined,
          },
        }),
      );
      if (!same() || !alive.current) return;
      done.current = true;
      setDay(saved.from);
      setSource(saved.allowanceId);
      setRevision(saved.revision);
      reset();
      setNotice('已保存');
      view.invalidate();
    } catch (e) {
      if (!same() || !alive.current) return;
      setError(message(e));
      if (e instanceof ApiError) {
        const field = e.field;
        if (field) requestAnimationFrame(() => document.getElementById('benefit-' + field)?.focus());
        if ([403, 404].includes(e.status)) {
          reset();
          view.invalidate();
        }
      }
    } finally {
      if (same() && alive.current) setBusy(false);
    }
  };
  const back = () => {
    if (location.state?.payrollSource || location.state?.benefitFrom) {
      navigate(-1);
      return;
    }
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      for (const field of ['allowances', 'allowanceId', 'allowanceRevision']) next.delete(field);
      return next;
    });
  };
  if (originalId)
    return (
      <ObjectForm>
        <HistoryNotice
          label={location.state?.payrollSource ? (location.state.returnLabel || '返回工资试算') : '返回个人待遇'}
          onReturn={back}
        />
        {original.error && <Alert severity="error">{original.error}</Alert>}
        {original.data && original.data.payAssignment === assignment && (
          <>
            <Typography component="h2">个人待遇原件</Typography>
            <DecisionFacts record={original.data} />
          </>
        )}
      </ObjectForm>
    );
  return (
    <ObjectForm>
      <ObjectDetailSection title="个人待遇">
        {!draft && (
          <Stack direction="row" spacing={1} flexWrap="wrap">
            <Button onClick={back}>返回工资核定</Button>
            {data?.canWrite && (
              <Button id="benefit-new" onClick={() => start('new')}>
                核给待遇
              </Button>
            )}
            {record && data?.canWrite && (
              <>
                <Button id="benefit-add" onClick={() => start('add')}>
                  新增生效记录
                </Button>
                <Button id="benefit-correct" onClick={() => start('correct')}>
                  更正待遇
                </Button>
                <Button id="benefit-withdraw" onClick={() => start('withdraw')}>
                  撤回待遇
                </Button>
              </>
            )}
          </Stack>
        )}
        {notice && <Typography role="status">{notice}</Typography>}
        {(error || view.error) && <Alert severity="error">{error || view.error}</Alert>}
        {!draft && (
          <>
            <ObjectTextField
              id="benefit-day"
              label="业务日期"
              type="date"
              value={day}
              onChange={(e) => setDay(e.target.value)}
            />
            {data && !data.records.length && <Typography>尚无个人待遇核给</Typography>}
            {data?.records
              .filter((v, i, all) => all.findIndex((a) => a.allowanceId === v.allowanceId) === i)
              .map((v) => (
                <Button
                  key={v.allowanceId}
                  onClick={() => {
                    setSource(v.allowanceId);
                    setRevision(v.revision);
                  }}
                >
                  {v.quote.componentName || '个人待遇'} · {v.entitlement === 'PERSON' ? '按人' : '按任职'}
                </Button>
              ))}
            {record && (
              <>
                <EffectiveDates
                  dates={[
                    ...new Set(data!.records.filter((v) => v.allowanceId === source).map((v) => v.from)),
                  ].sort()}
                  selected={record.from}
                  onSelect={(v) =>
                    setRevision(data!.records.find((r) => r.allowanceId === source && r.from === v)!.revision)
                  }
                />
                <DecisionFacts
                  record={record}
                  payer={data?.payers.find((p) => p.id === record.payAssignment)?.recordNumber}
                />
                <details>
                  <summary>变更日志</summary>
                  {data?.records
                    .filter((v) => v.allowanceId === source)
                    .map((v) => (
                      <Button
                        key={v.revision}
                        onClick={() => {
                          const next = new URLSearchParams(params);
                          next.set('allowanceId', v.allowanceId);
                          next.set('allowanceRevision', v.revision);
                          navigate(
                            location.pathname.replace(
                              /\/assignments\/[^/]+$/,
                              '/assignments/' + v.payAssignment,
                            ) +
                              '?' +
                              next,
                            { state: { benefitFrom: true } },
                          );
                        }}
                      >
                        {v.from} · {v.withdraw ? '撤回' : money(v.quote.amount) + ' 元'} ·{' '}
                        {recordedTime(v.recordedAt)}
                      </Button>
                    ))}
                </details>
              </>
            )}
          </>
        )}
        {form && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void save();
            }}
          >
            <ObjectTextField
              id="benefit-from"
              label="待遇生效日期"
              required
              type="date"
              value={form.from}
              onChange={(e) => update({ from: e.target.value })}
            />
            {!form.withdraw && (
              <ObjectTextField
                id="benefit-validThrough"
                label="有效至"
                type="date"
                value={form.validThrough || ''}
                onChange={(e) => update({ validThrough: e.target.value })}
              />
            )}
            <ObjectTextField
              id="benefit-componentId"
              label="计划及待遇"
              required
              select
              disabled={!!form.allowanceId}
              value={form.componentId}
              onChange={(e) => {
                const v = data?.choices.find((c) => c.componentId === e.target.value);
                if (v)
                  update({
                    componentId: v.componentId,
                    planId: v.planId,
                    planRevision: v.planRevision,
                    amount: v.standard,
                    payAssignment: v.payers.length === 1 ? v.payers[0].id : '',
                  });
              }}
            >
              {data?.choices.map((v) => (
                <MenuItem key={v.planId + v.componentId} value={v.componentId}>
                  {v.planName} · {v.name}
                  {v.recommendationRank && ' · 推荐顺序 ' + v.recommendationRank}
                </MenuItem>
              ))}
            </ObjectTextField>
            {choice && (
              <ObjectDetailField label="计划标准">
                {money(choice.standard)} 元/{unitLabel(choice.frequency)} ·{' '}
                {choice.entitlement === 'PERSON' ? '按人享受' : '按任职享受'}
              </ObjectDetailField>
            )}
            <ObjectTextField
              id="benefit-mode"
              label="金额取法"
              select
              value={form.mode}
              onChange={(e) => update({ mode: e.target.value })}
              disabled={form.withdraw}
            >
              <MenuItem value="FIXED">个人固定额</MenuItem>
              <MenuItem value="FOLLOW">随计划标准</MenuItem>
            </ObjectTextField>
            {form.mode === 'FIXED' && (
              <ObjectTextField
                id="benefit-amount"
                label="个人固定额（元）"
                required
                value={form.amount || ''}
                disabled={form.withdraw}
                onChange={(e) => update({ amount: e.target.value })}
              />
            )}
            <ObjectTextField
              id="benefit-payAssignment"
              label="发薪任职"
              select
              required
              value={form.payAssignment}
              disabled={form.withdraw}
              onChange={(e) => update({ payAssignment: e.target.value })}
            >
              {(form.withdraw && effective
                ? [
                    {
                      id: effective.payAssignment,
                      recordNumber: data?.payers.find((p) => p.id === effective.payAssignment)?.recordNumber,
                    },
                  ]
                : choice?.payers || []
              ).map((p) => (
                <MenuItem key={p.id} value={p.id}>
                  {p.recordNumber === undefined
                    ? '原发薪任职'
                    : p.recordNumber + ' 号' + (p.recordNumber === 0 ? '主岗' : '兼岗')}
                </MenuItem>
              ))}
            </ObjectTextField>
            {form.withdraw && data && !effective && (
              <Typography role="status">所选日期没有可撤回的获权待遇。</Typography>
            )}
            <Stack direction="row" spacing={1}>
              <Button
                type="submit"
                variant="contained"
                disabled={busy || !data || (form.withdraw ? !effective : !choice)}
              >
                {form.withdraw ? '保存撤回' : '保存'}
              </Button>
              <Button disabled={busy} onClick={() => exit.request(reset)}>
                取消编辑
              </Button>
            </Stack>
          </form>
        )}
      </ObjectDetailSection>
      <UnsavedChangesDialog {...exit.dialog} />
    </ObjectForm>
  );
}
