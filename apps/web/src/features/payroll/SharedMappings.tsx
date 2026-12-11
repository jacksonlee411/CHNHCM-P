import { useEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  EffectiveDates,
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  RecordPage,
  recordedTime,
  UnsavedChangesDialog,
} from '@chnhcm/ui';
import { message, useRead } from '../../shared/useRead';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';

export const mappingItem = { path: '/payroll/config/mappings', label: '工资项目对应' };
type Input = Models['PayrollMappingRequest'];
type Mapping = Models['PayrollMapping'];
const purposeName = (purpose: string) =>
  purpose === 'BASE_PAY' ? '基本工资' : purpose === 'ONE_TIME_BONUS' ? '一次性奖金' : '持续津贴';
const componentChoice = (item: { id: string; purpose: string }) => item.id + '/' + item.purpose;

export function SharedMappings({ session }: { session: Models['Principal'] }) {
  usePageTitle(mappingItem.label);
  const [params, setParams] = useSearchParams(),
    location = useLocation(),
    navigate = useNavigate();
  const component = params.get('componentId') || '',
    purpose = params.get('purpose') || '';
  const [at, setAt] = useState(''),
    [day, setDay] = useState(''),
    [draft, setDraft] = useState<Input>();
  const [error, setError] = useState(''),
    [dirty, setDirty] = useState(false),
    [busy, setBusy] = useState(false),
    [notice, setNotice] = useState('');
  const [conflict, setConflict] = useState(false);
  const initial = useRef(true),
    committed = useRef(false),
    key = useRef(''),
    reread = useRef(0),
    alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const days = [...new Set<string>([...(location.state?.dates || []), at].filter(Boolean))];
  const query = useRead(JSON.stringify([component, purpose, days]), () =>
    api
      .GET('/api/v1/payroll/mappings', {
        params: {
          query: { componentId: component || undefined, purpose: purpose || undefined, businessAt: days },
        },
      })
      .then(unwrap),
  );
  const data = query.data,
    item = data?.components.find((c) => c.id === component && c.purpose === purpose);
  const seenComponents = new Set<string>(), multiplePurposes = new Set<string>();
  for (const c of data?.components || []) {
    if (seenComponents.has(c.id)) multiplePurposes.add(c.id);
    seenComponents.add(c.id);
  }
  const record = data?.records.find((r) => r.from === day) || data?.records.at(-1);
  const reset = () => {
    reread.current++;
    setDraft(undefined);
    setDirty(false);
    setError('');
    setConflict(false);
  };
  const exit = useDraftExit(!!draft && dirty, () => committed.current, reset);
  const back = () => {
    committed.current = true;
    reset();
    if (location.state?.payrollReturn) navigate(-1);
  };
  const open = (row?: Mapping) => {
    if (!data || !item) return;
    reread.current++;
    setError('');
    setDirty(false);
    setConflict(false);
    setNotice('');
    committed.current = false;
    key.current = crypto.randomUUID();
    const newRecordDate = data.history.length ? location.state?.editAt || at : data.defaultEffectiveDate;
    const from = row?.from ?? newRecordDate;
    setDraft({
      componentId: component,
      purpose,
      from,
      item: row?.item || (purpose === 'BASE_PAY' ? 'BASIC' : purpose === 'ONE_TIME_BONUS' ? 'BONUS' : item.frequency === 'DAY' ? 'MEAL' : 'ALLOWANCE'),
      frequency: row?.frequency || item.frequency,
      factor: row?.factor || (item.frequency === 'YEAR' ? 12 : 1),
      expectedRevision: row?.revision || data.records.filter((r) => r.from <= from).at(-1)?.revision || '',
    });
  };
  useEffect(() => {
    if (initial.current && data && location.state?.openEditor && item) {
      initial.current = false;
      open(data.coverage.find((v) => v.businessAt === location.state.editAt)?.mapping);
    }
  }, [data, item, location.state]);
  useEffect(() => {
    if ([401, 403, 404].includes(query.status || 0)) {
      reset();
      setNotice('');
    }
  }, [query.status]);
  const edit = (v: Partial<Input>) => {
    if (draft) {
      setDraft({ ...draft, ...v });
      setDirty(true);
      key.current = crypto.randomUUID();
    }
  };
  const rereadDraft = async () => {
    const generation = ++reread.current;
    const sessionIsCurrent = sessionGuard();
    const isCurrent = () => alive.current && sessionIsCurrent() && generation === reread.current;
    try {
      const latest = unwrap(
        await api.GET('/api/v1/payroll/mappings', { params: { query: { componentId: component, purpose } } }),
      );
      if (!isCurrent()) return;
      setDraft(value => value && ({
        ...value,
        expectedRevision: latest.records.filter(row => row.from <= value.from).at(-1)?.revision || '',
      }));
      key.current = crypto.randomUUID();
      setConflict(false);
      setError('');
      query.refresh();
    } catch (e) {
      if (!isCurrent()) return;
      if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        reset();
        query.invalidate();
      } else {
        setError(message(e));
      }
    }
  };
  const expected = (from: string) => data?.records.filter((r) => r.from <= from).at(-1)?.revision || '';
  const save = async (input: Input, request: string) => {
    if (busy || !data) return;
    const current = sessionGuard();
    setBusy(true);
    setError('');
    try {
      const result = unwrap(
        await api.POST('/api/v1/payroll/mappings', {
          params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': request } },
          body: input,
        }),
      );
      if (!alive.current || !current()) return;
      setDay(result.from);
      setNotice(input.delete ? '已删除记录' : '已保存');
      query.invalidate();
      back();
    } catch (e) {
      if (!alive.current || !current()) return;
      setError(message(e));
      if (e instanceof ApiError) {
        if ([403, 404].includes(e.status)) {
          reset();
          query.invalidate();
        }
        if (e.status === 409) setConflict(true);
        if (e.field) requestAnimationFrame(() => document.getElementById('mapping-' + e.field)?.focus());
      }
    } finally {
      if (alive.current && current()) setBusy(false);
    }
  };
  return (
    <RecordPage
      identity={
        <Typography component="h1" className="record-control-name">
          {mappingItem.label}
        </Typography>
      }
      bodyLabel="工资项目对应正文"
      busy={busy}
      ready={!!data}
      navigation={!draft && location.state?.payrollReturn && <Button onClick={back}>返回原任职</Button>}
      actions={
        data &&
        (draft ? (
          <>
            <Button
              variant="contained"
              key="save"
              type="submit"
              form="mapping-editor"
              disabled={busy || conflict}
            >
              保存
            </Button>
            <Button disabled={busy} onClick={() => exit.request(back)}>
              取消编辑
            </Button>
          </>
        ) : (
          <>
            {item && (
              <Button onClick={() => open()} variant="contained">
                新增生效记录
              </Button>
            )}
            {record && (
              <>
                <Button onClick={() => open(record)}>更正</Button>
                <Button
                  onClick={() =>
                    void save(
                      {
                        componentId: component,
                        purpose,
                        from: record.from,
                        item: record.item!,
                        factor: record.factor,
                        frequency: record.frequency,
                        expectedRevision: record.revision,
                        delete: true,
                      },
                      crypto.randomUUID(),
                    )
                  }
                >
                  删除记录
                </Button>
              </>
            )}
          </>
        ))
      }
    >
      <Stack spacing={2} sx={{ p: 2, maxWidth: 1260, mx: 'auto' }}>
        {(query.error || error) && (
          <Alert
            severity="error"
            action={
              conflict && (
                <Button onClick={rereadDraft}>
                  重读并保留草稿
                </Button>
              )
            }
          >
            {query.error || error}
          </Alert>
        )}
        {notice && <Typography role="status">{notice}</Typography>}
        {data && (
          <ObjectForm>
            <ObjectDetailSection title="来源组成">
              <ObjectTextField
                select
                label="薪酬组成项"
                value={item ? componentChoice(item) : ''}
                disabled={!!draft || !!location.state?.payrollReturn}
                onChange={(e) => {
                  const v = data.components.find((c) => componentChoice(c) === e.target.value);
                  if (v) {
                    setParams({ componentId: v.id, purpose: v.purpose });
                    setDay('');
                    setNotice('');
                  }
                }}
              >
                {data.components.map((c) => (
                  <MenuItem key={componentChoice(c)} value={componentChoice(c)}>
                    {c.planCode} · {c.code} · {c.name}{multiplePurposes.has(c.id) && ' · ' + purposeName(c.purpose)}
                  </MenuItem>
                ))}
              </ObjectTextField>
              {item && <ObjectDetailField label="工资用途">{purposeName(purpose)}</ObjectDetailField>}
            </ObjectDetailSection>
            {draft ? (
              <form
                id="mapping-editor"
                onSubmit={(e) => {
                  e.preventDefault();
                  void save(draft, key.current);
                }}
              >
                <ObjectDetailSection title="对应规则">
                  <ObjectTextField
                    id="mapping-from"
                    required
                    type="date"
                    label="映射生效日期"
                    value={draft.from}
                    onChange={(e) =>
                      edit({ from: e.target.value, expectedRevision: expected(e.target.value) })
                    }
                  />
                  <ObjectTextField
                    id="mapping-item"
                    select
                    label="目标工资项目"
                    value={draft.item}
                    onChange={(e) => edit({ item: e.target.value })}
                  >
                    {(purpose === 'BASE_PAY' ? ['BASIC', 'REG-BASE'] : purpose === 'ONE_TIME_BONUS' ? ['BONUS'] : ['ALLOWANCE', 'MEAL']).map((i) => (
                      <MenuItem key={i} value={i}>
                        {i}
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                  <ObjectTextField
                    select
                    label="约定频率" disabled={purpose === 'ONE_TIME_BONUS'}
                    value={draft.frequency}
                    onChange={(e) => edit({ frequency: e.target.value })}
                  >
                    {purpose === 'ONE_TIME_BONUS' && <MenuItem value="ONCE">一次性</MenuItem>}
                    <MenuItem value="MONTH">月薪</MenuItem>
                    <MenuItem value="YEAR">年薪</MenuItem>
                    {purpose !== 'BASE_PAY' && <MenuItem value="DAY">按日单价</MenuItem>}
                  </ObjectTextField>
                  <ObjectTextField
                    id="mapping-factor" disabled={purpose === 'ONE_TIME_BONUS'}
                    required
                    type="number"
                    label="原报价折算期数"
                    value={draft.factor || ''}
                    onChange={(e) => edit({ factor: Number(e.target.value) })}
                  />
                </ObjectDetailSection>
              </form>
            ) : (
              item && (
                <ObjectDetailSection title="生效记录">
                  {record ? (
                    <>
                      <EffectiveDates
                        dates={data.records.map((r) => r.from)}
                        selected={record.from}
                        onSelect={setDay}
                      />
                      <ObjectDetailField label="目标工资项目">{record.item}</ObjectDetailField>
                      <ObjectDetailField label="原报价折算期数">{record.factor}</ObjectDetailField>
                    </>
                  ) : (
                    <Typography>尚无适用规则</Typography>
                  )}
                </ObjectDetailSection>
              )
            )}
            {item && (
              <ObjectDetailSection title="按日核对覆盖">
                <ObjectTextField
                  type="date"
                  label="预查日期"
                  value={at}
                  onChange={(e) => setAt(e.target.value)}
                />
                {data.coverage.map((v) => (
                  <ObjectDetailField key={v.businessAt} label={v.businessAt}>
                    {v.mapping ? v.mapping.item + ' · 自 ' + v.mapping.from + ' 起' : '待补对应规则'}
                  </ObjectDetailField>
                ))}
              </ObjectDetailSection>
            )}
            {!!data.history.length && (
              <details>
                <summary>变更日志</summary>
                {data.history.map((r) => {
                  const event = data.changes.find((c) => c.revision === r.revision);
                  return (
                    <p key={r.revision}>
                      {r.from} · {r.item} · {r.factor} 期{r.deleted && ' · 删除记录'} · {r.revision}
                      {event && ' · ' + event.operator + ' · ' + recordedTime(event.recordedAt)}
                    </p>
                  );
                })}
              </details>
            )}
          </ObjectForm>
        )}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} />
    </RecordPage>
  );
}
