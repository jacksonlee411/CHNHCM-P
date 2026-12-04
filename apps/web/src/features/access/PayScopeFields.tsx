import { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Tab,
  Tabs,
} from '@mui/material';
import { ObjectTextField } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';

type Scope = Models['AccessPayScope'];
type Value = Models['AccessScopeValue'];
type Query = Models['AccessScopeSearch'];
type Dimension = 'departments' | 'grades' | 'plans';
type Binding = Pick<
  Query,
  | 'subject'
  | 'configId'
  | 'rights'
  | 'maxProxyDays'
  | 'role'
  | 'scope'
  | 'fields'
  | 'owner'
  | 'source'
  | 'from'
  | 'until'
>;
const names = { departments: '部门', grades: '实际职级', plans: '准用计划' };
const dimensions = (scope: Scope): Dimension[] => scope.planMode === 'none' ? ['departments', 'grades'] : ['departments', 'grades', 'plans'];
export const emptyPayScope = (population = false): Scope => ({
  departments: [],
  grades: [],
  plans: [],
  planMode: population ? 'none' : 'list',
});
const matches = (v: Value, q: string) =>
  [v.name, v.code, v.path].some((s) =>
    s?.toLowerCase().includes(q.trim().toLowerCase()),
  );
const summary = (scope: Scope, d: Dimension) => {
  if (d === 'plans' && scope.planMode === 'all') return '本职责下全部合格计划';
  const values = scope[d];
  if (!values.length) return d === 'grades' ? '不限实际职级' : '尚未选择';
  return (
    values
      .slice(0, 2)
      .map(
        (v) =>
          v.name +
          (d === 'departments'
            ? v.children
              ? '（含下级）'
              : '（仅本部门）'
            : ''),
      )
      .join('、') + (values.length > 2 ? ' 等' : '')
  );
};
export const payScopeSummary = (s: Scope) =>
  dimensions(s).map((d) => names[d] + ' · ' + summary(s, d)).join(' / ');

function ScopePicker({
  scope,
  dimension,
  csrf,
  binding,
  apply,
  close,
}: {
  scope: Scope;
  dimension: Dimension;
  csrf: string;
  binding: Binding;
  apply: (s: Scope) => void;
  close: () => void;
}) {
  const selectedTab = useRef<HTMLButtonElement>(null);
  const [selected, setSelected] = useState(scope[dimension]);
  const [mode, setMode] = useState(scope.planMode);
  const [tab, setTab] = useState('available'),
    [query, setQuery] = useState(''),
    [unit, setUnit] = useState(''),
    [page, setPage] = useState(1);
  const [busy, setBusy] = useState(false),
    [issue, setIssue] = useState('');
  const controller = useRef<AbortController | undefined>(undefined);
  useEffect(() => () => controller.current?.abort(), []);
  const draft: Scope = {
    ...scope,
    [dimension]: selected,
    planMode: dimension === 'plans' ? mode : scope.planMode,
  };
  // Only stable choices and the per-node flag are sent. Go resolves every label.
  const lean = (rows: Value[]) =>
    rows.map(({ id, children }) => ({ id, children }));
  const body: Query = {
    ...binding,
    dimension,
    draft: {
      ...draft,
      departments: lean(draft.departments),
      grades: lean(draft.grades),
      plans: lean(draft.plans),
    },
    search: query,
    unit,
    page,
  };
  const request = (all: boolean, signal?: AbortSignal) =>
    api
      .POST('/api/v1/access/scope-candidates', {
        body: { ...body, all },
        params: { header: { 'X-CSRF-Token': csrf } },
        signal,
      })
      .then(unwrap);
  const result = useRead(JSON.stringify(body), () => request(false), 'fresh');
  // Preserve the focused checkbox while Go recalculates the same page for a
  // changed selection. A different filter or binding must never reuse it.
  const pageKey = JSON.stringify([binding, dimension, query, unit, page]);
  const lastPage = useRef<
    { key: string; data: Models['AccessScopePage'] } | undefined
  >(undefined);
  useEffect(() => {
    if (result.data) lastPage.current = { key: pageKey, data: result.data };
  }, [pageKey, result.data]);
  const available =
    result.data ??
    (!result.error && lastPage.current?.key === pageKey
      ? lastPage.current.data
      : undefined);
  const list = selected.filter((v) => matches(v, query));
  const total = tab === 'available' ? (available?.total ?? 0) : list.length;
  const current =
    tab === 'available'
      ? (available?.page ?? page)
      : Math.min(page, Math.max(1, Math.ceil(total / 20)));
  const rows =
    tab === 'available'
      ? (available?.rows ?? [])
      : list.slice((current - 1) * 20, current * 20);
  const add = (values: Value[]) =>
    setSelected((prev) => {
      const ids = new Set(prev.map((v) => v.id));
      return [...prev, ...values.filter((v) => !ids.has(v.id))];
    });
  const addAll = async () => {
    setBusy(true);
    setIssue('');
    const c = new AbortController();
    controller.current = c;
    try {
      const all = await request(true, c.signal);
      if (all.snapshot !== available?.snapshot) {
        result.refresh();
        setIssue('筛选结果已变化，请重新核对');
        return;
      }
      add(all.rows);
    } catch (e) {
      if (!c.signal.aborted)
        setIssue(e instanceof Error ? e.message : '读取候选失败');
    } finally {
      if (!c.signal.aborted) setBusy(false);
    }
  };
  const changeTab = (next: string) => {
    setTab(next);
    setQuery('');
    setPage(1);
  };
  const allMode = dimension === 'plans' && mode === 'all';
  return (
    <Dialog
      open
      fullWidth
      maxWidth="md"
      onClose={close}
      aria-labelledby="scope-picker-title"
    >
      <DialogTitle id="scope-picker-title">选择{names[dimension]}</DialogTitle>
      <DialogContent dividers className="pay-scope-picker">
        {dimension === 'plans' && (
          <label>
            计划范围{' '}
            <select
              aria-label="计划范围"
              value={mode}
              onChange={(e) => setMode(e.target.value as Scope['planMode'])}
            >
              <option value="list">指定清单</option>
              <option value="all" disabled={!available?.allPlans}>
                本职责下全部合格计划
              </option>
            </select>
          </label>
        )}
        {!allMode && (
          <>
            <Tabs
              value={tab}
              aria-label="候选与已选"
              onChange={(_, v: string) => changeTab(v)}
            >
              <Tab value="available" label={'可选' + names[dimension]} />
              <Tab
                component="button"
                ref={selectedTab}
                value="selected"
                label={
                  '已选' + names[dimension] + '（' + selected.length + '）'
                }
              />
            </Tabs>
            <div
              className={
                'scope-browser' +
                (dimension === 'departments' && tab === 'available'
                  ? ' with-units'
                  : '')
              }
            >
              {dimension === 'departments' && tab === 'available' && (
                <aside aria-label="管理业务单元">
                  <h3>管理业务单元</h3>
                  {[
                    { id: '', name: '全部业务单元' },
                    ...(available?.units ?? []),
                  ].map((b) => (
                    <Button
                      key={b.id}
                      aria-pressed={unit === b.id}
                      disabled={busy}
                      onClick={() => {
                        setUnit(b.id);
                        setPage(1);
                      }}
                    >
                      {b.name}
                    </Button>
                  ))}
                </aside>
              )}
              <section>
                <ObjectTextField
                  label={
                    dimension === 'departments'
                      ? '名称、编码或组织路径'
                      : '名称或编码'
                  }
                  value={query}
                  disabled={busy}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setPage(1);
                  }}
                />
                {tab === 'available' && (
                  <div className="scope-controls">
                    <Button
                      disabled={!rows.length || !result.data || busy}
                      onClick={() => add(rows)}
                    >
                      选中本页（{rows.length} 项）
                    </Button>
                    <Button
                      disabled={!total || !result.data || busy}
                      onClick={addAll}
                    >
                      选中本次筛选结果（{total} 项）
                    </Button>
                  </div>
                )}
                {result.error && (
                  <Alert
                    severity="error"
                    action={<Button onClick={result.refresh}>重试</Button>}
                  >
                    {result.error}
                  </Alert>
                )}
                {issue && <Alert severity="warning">{issue}</Alert>}
                <ul className="scope-values">
                  {rows.map((v) => {
                    const checked = selected.find((item) => item.id === v.id);
                    return (
                      <li key={v.id}>
                        <label>
                          <input
                            type="checkbox"
                            aria-label={v.name + ' ' + v.code}
                            checked={!!checked}
                            disabled={busy}
                            onChange={(e) => {
                              if (e.target.checked) {
                                add([v]);
                                return;
                              }
                              if (tab === 'selected')
                                selectedTab.current?.focus();
                              setSelected((prev) =>
                                prev.filter((item) => item.id !== v.id),
                              );
                            }}
                          />
                          <span>
                            <strong>{v.name}</strong>{' '}
                            <small>
                              {v.code}
                              {v.measure && ' · ' + v.measure}
                            </small>
                            {v.path && (
                              <span className="scope-path">{v.path}</span>
                            )}
                          </span>
                        </label>
                        {dimension === 'departments' && checked && (
                          <select
                            aria-label={v.code + ' 下级范围'}
                            value={checked.children ? 'tree' : 'self'}
                            onChange={(e) =>
                              setSelected((prev) =>
                                prev.map((item) =>
                                  item.id === v.id
                                    ? {
                                        ...item,
                                        children: e.target.value === 'tree',
                                      }
                                    : item,
                                ),
                              )
                            }
                          >
                            <option value="self">仅本部门</option>
                            <option
                              value="tree"
                              disabled={
                                !v.mayIncludeChildren && !checked.children
                              }
                            >
                              含下级
                            </option>
                          </select>
                        )}
                      </li>
                    );
                  })}
                </ul>
                {!rows.length && !result.error && (
                  <p role="status">
                    {tab === 'available' && !available
                      ? '正在查询…'
                      : '没有符合条件的记录'}
                  </p>
                )}
                <div className="scope-controls">
                  <Button
                    disabled={current <= 1 || busy}
                    onClick={() => setPage(current - 1)}
                  >
                    上一页
                  </Button>
                  <span>
                    {current} / {Math.max(1, Math.ceil(total / 20))} 页 ·{' '}
                    {total} 项
                  </span>
                  <Button
                    disabled={current * 20 >= total || busy}
                    onClick={() => setPage(current + 1)}
                  >
                    下一页
                  </Button>
                </div>
              </section>
            </div>
          </>
        )}
      </DialogContent>
      <DialogActions>
        <span>
          {allMode ? '全部合格计划' : '已选 ' + selected.length + ' 项'}
        </span>
        <Button onClick={close}>取消</Button>
        <Button
          variant="contained"
          disabled={busy || !!result.error || (allMode && !available?.allPlans)}
          onClick={() => apply({ ...draft, ...(allMode ? { plans: [] } : {}) })}
        >
          应用选择
        </Button>
      </DialogActions>
    </Dialog>
  );
}

export function PayScopeFields({
  scope,
  binding,
  csrf,
  change,
}: {
  scope: Scope;
  binding: Binding;
  csrf: string;
  change: (s: Scope) => void;
}) {
  const [editing, setEditing] = useState<Dimension>();
  const opener = useRef<HTMLButtonElement | null>(null);
  const close = () => {
    setEditing(undefined);
    requestAnimationFrame(() => opener.current?.focus());
  };
  return (
    <section aria-label="职责数据范围" className="pay-scope-fields">
      {dimensions(scope).map((d) => (
        <div className="pay-scope-line" key={d}>
          <strong>{names[d]}</strong>
          <span>
            {d === 'plans' && scope.planMode === 'all'
              ? '全部'
              : scope[d].length + ' 项'}{' '}
            · {summary(scope, d)}
          </span>
          <Button
            onClick={(e) => {
              opener.current = e.currentTarget;
              setEditing(d);
            }}
          >
            选择{names[d]}
          </Button>
        </div>
      ))}
      {editing && (
        <ScopePicker
          scope={scope}
          binding={binding}
          csrf={csrf}
          dimension={editing}
          close={close}
          apply={(s) => {
            change(s);
            close();
          }}
        />
      )}
    </section>
  );
}

export function PayScopeDetail({ scope }: { scope: Scope }) {
  const [q, setQuery] = useState('');
  return (
    <section className="pay-scope-detail" aria-label="实际数据范围">
      <ObjectTextField
        label="按名称或编码查找范围"
        value={q}
        onChange={(e) => setQuery(e.target.value)}
      />
      {dimensions(scope).map((d) => (
        <div key={d}>
          <h4>
            {names[d]} ·{' '}
            {d === 'plans' && scope.planMode === 'all'
              ? '全部'
              : scope[d].length + ' 项'}
          </h4>
          {scope[d].length === 0 ? (
            summary(scope, d)
          ) : (
            <ul className="scope-values">
              {scope[d]
                .filter((v) => matches(v, q))
                .map((v) => (
                  <li key={v.id}>
                    <span>
                      {v.name} · {v.code}
                      {v.measure && ' · ' + v.measure}
                      {v.path && <span className="scope-path">{v.path}</span>}
                    </span>
                    {d === 'departments' &&
                      (v.children ? '含下级' : '仅本部门')}
                  </li>
                ))}
            </ul>
          )}
        </div>
      ))}
    </section>
  );
}
