import { useEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  EffectiveDates,
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  RecordPage,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { message, useRead } from '../../shared/useRead';
import { usePageTitle } from '../../shared/navigation';

const rules: Record<string, string> = {
  'BASIC-CNY-MONTH/HALF_UP-2/v1': '基本工资及缺勤 → 津贴 → 汇总毛薪',
  'BASIC-GROSS-ALLOWANCE/v1': '基本工资及缺勤 → 汇总毛薪 → 津贴',
};
type Definition = Models['PayrollDefinition'];
export function Definitions({ session }: { session: Models['Principal'] }) {
  usePageTitle('工资定义');
  const view = useRead(session.subjectId, () => api.GET('/api/v1/payroll/setup').then(unwrap));
  const [id, setId] = useState(''),
    [day, setDay] = useState(''),
    [draft, setDraft] = useState<Definition>();
  const baseline = useRef<Definition | undefined>(undefined);
  const [error, setError] = useState(''),
    [notice, setNotice] = useState(''),
    [busy, setBusy] = useState(false);
  const key = useRef(''),
    committed = useRef(false),
    opener = useRef(''),
    alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const reset = () => {
    setDraft(undefined);
    baseline.current = undefined;
  };
  const original = baseline.current;
  const dirty = !!draft && !!original && (draft.code !== original.code || draft.name !== original.name ||
    draft.from !== original.from || (draft.rule || Object.keys(rules)[0]) !== (original.rule || Object.keys(rules)[0]));
  const exit = useDraftExit(dirty, () => committed.current, reset);
  const data = view.data?.manageDefinitions ? view.data : undefined;
  const all = data?.definitions || [];
  const rows = all.filter(
    (r, i) => all.findIndex((v) => v.id === r.id && v.from === r.from) === i && !r.delete,
  );
  const dates = rows.filter((r) => r.id === id).sort((a, b) => a.from.localeCompare(b.from)),
    current = dates.find((r) => r.from === day) || dates.at(-1);
  const head = all.find((r) => r.id === id);
  const start = (action: string) => {
    if (!data) return;
    key.current = crypto.randomUUID();
    committed.current = false;
    opener.current = action;
    setError('');
    setNotice('');
    const initial: Definition = action === 'new' || !current
        ? {
            from: data.defaultEffectiveDate,
            code: '',
            name: '',
            currency: 'CNY',
            frequency: 'MONTH',
            runType: 'REGULAR',
          }
        : { ...current, expectedVersion: head?.revision };
    baseline.current = initial;
    setDraft(initial);
  };
  const save = async (input: Definition, request: string) => {
    if (busy) return;
    const same = sessionGuard();
    setBusy(true);
    setError('');
    try {
      const result = unwrap(
        await api.POST('/api/v1/payroll/definitions', {
          params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': request } },
          body: input,
        }),
      );
      if (!same() || !alive.current) return;
      committed.current = true;
      reset();
      setId(result.id!);
      setDay(result.from);
      setNotice('已保存');
      view.invalidate();
    } catch (e) {
      if (!same() || !alive.current) return;
      setError(message(e));
      if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        reset();
        view.invalidate();
      }
      if (e instanceof ApiError && e.field) {
        const field = e.field;
        requestAnimationFrame(() => document.getElementById(field)?.focus());
      }
    } finally {
      if (same() && alive.current) setBusy(false);
    }
  };
  const change = (v: Partial<Definition>) => {
    if (draft) {
      setDraft({ ...draft, ...v });
      key.current = crypto.randomUUID();
    }
  };
  return (
    <RecordPage
      identity={
        <Typography component="h1" className="record-control-name">
          工资定义
        </Typography>
      }
      bodyLabel="工资定义正文"
      ready={!!data}
      busy={busy}
      navigation={
        !draft && (
          <Button component={Link} to="/payroll/config/groups">
            返回核算基础
          </Button>
        )
      }
      actions={
        data &&
        (draft ? (
          <>
            <Button key="save" variant="contained" type="submit" form="pay-definition" disabled={busy}>
              保存
            </Button>
            <Button
              onClick={() =>
                exit.request(() => {
                  reset();
                  requestAnimationFrame(() => document.getElementById(opener.current)?.focus());
                })
              }
            >
              取消编辑
            </Button>
          </>
        ) : (
          <>
            <Button key="new" id="new" onClick={() => start('new')}>
              新建定义
            </Button>
            {current && (
              <>
                <Button id="add" onClick={() => start('add')}>
                  新增生效记录
                </Button>
                <Button id="edit" onClick={() => start('edit')}>
                  更正
                </Button>
                <Button
                  onClick={() =>
                    void save(
                      { ...current, expectedVersion: head?.revision, delete: true },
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
        {(view.error || error) && <Alert severity="error">{view.error || error}</Alert>}
        {notice && <Typography role="status">{notice}</Typography>}
        {data && (
          <ObjectForm>
            {draft ? (
              <form
                id="pay-definition"
                onSubmit={(e) => {
                  e.preventDefault();
                  void save(draft, key.current);
                }}
              >
                <ObjectDetailSection title="工资定义资料">
                  <ObjectTextField
                    id="from"
                    label="生效日期"
                    type="date"
                    required
                    value={draft.from}
                    onChange={(e) => change({ from: e.target.value })}
                  />
                  <ObjectTextField
                    id="code"
                    label="定义编号"
                    required
                    disabled={!!draft.id}
                    value={draft.code}
                    onChange={(e) => change({ code: e.target.value })}
                  />
                  <ObjectTextField
                    id="name"
                    label="定义名称"
                    required
                    value={draft.name}
                    onChange={(e) => change({ name: e.target.value })}
                  />
                  <ObjectTextField
                    select
                    id="rule"
                    label="工资处理步骤"
                    value={draft.rule || Object.keys(rules)[0]}
                    onChange={(e) => change({ rule: e.target.value })}
                  >
                    {Object.entries(rules).map(([id, name]) => (
                      <MenuItem key={id} value={id}>
                        {name}
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                  <ObjectDetailField label="币种、频率及运行类型">人民币 · 每月 · 常规工资</ObjectDetailField>
                </ObjectDetailSection>
              </form>
            ) : (
              <ObjectDetailSection title="工资定义记录">
                {rows
                  .filter((r, i) => rows.findIndex((v) => v.id === r.id) === i)
                  .map((r) => (
                    <Button
                      key={r.id}
                      onClick={() => {
                        setId(r.id!);
                        setDay('');
                      }}
                    >
                      {r.code} · {r.name}
                    </Button>
                  ))}
                {current && (
                  <>
                    <EffectiveDates
                      dates={dates.map((r) => r.from)}
                      selected={current.from}
                      onSelect={setDay}
                    />
                    <ObjectDetailField label="定义名称">{current.name}</ObjectDetailField>
                    <ObjectDetailField label="工资处理步骤">
                      {rules[current.rule || Object.keys(rules)[0]]}
                    </ObjectDetailField>
                    <ObjectDetailField label="币种、频率及运行类型">
                      人民币 · 每月 · 常规工资
                    </ObjectDetailField>
                  </>
                )}
                <details>
                  <summary>变更日志</summary>
                  {all
                    .filter((v) => !id || v.id === id)
                    .map((v) => {
                      const a = data.changes.find((c) => c.revision === v.revision);
                      return (
                        <p key={v.revision}>
                          {v.from} · {v.name} · {v.delete ? '删除记录' : '保存'}
                          {a && ' · ' + a.operator + ' · ' + recordedTime(a.recordedAt)}
                        </p>
                      );
                    })}
                </details>
              </ObjectDetailSection>
            )}
          </ObjectForm>
        )}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} />
    </RecordPage>
  );
}
