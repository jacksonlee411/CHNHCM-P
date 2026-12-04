import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
} from '@mui/material';
import { ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';

type Scope = Models['AccessPayrollScope'];
type Value = Models['AccessScopeValue'];
type Binding = Omit<
  Models['AccessScopeSearch'],
  'dimension' | 'draft' | 'payrollDraft' | 'page'
>;
type Dimension = 'payers' | 'definitions' | 'groups';
const labels = {
  payers: '薪资责任主体',
  definitions: '工资定义',
  groups: '工资组',
};
const dimensions: Dimension[] = ['payers', 'definitions', 'groups'];
export const emptyPayrollScope = (): Scope => ({
  payer: { id: '' },
  definition: { id: '' },
  groups: [],
});
const title = (v: Value) => [v.code, v.name].filter(Boolean).join(' · ');
export function payrollScopeSummary(scope: Scope) {
  const first = scope.groups[0];
  const groups = scope.groups.length > 1 ? scope.groups.length + ' 个工资组' : first?.code || first?.name;
  return [scope.payer.name, scope.definition.name, groups].filter(Boolean).join(' · ');
}
export function PayrollScopeDetail({ scope }: { scope: Scope }) {
  return (
    <>
      <ObjectDetailField label={labels.payers}>
        {title(scope.payer)}
      </ObjectDetailField>
      <ObjectDetailField label={labels.definitions}>
        {title(scope.definition)}
      </ObjectDetailField>
      <ObjectDetailField label={labels.groups}>
        {scope.groups.map(title).join('、')}
      </ObjectDetailField>
    </>
  );
}

function PayrollPicker({
  scope,
  dimension,
  binding,
  csrf,
  close,
  apply,
}: {
  scope: Scope;
  dimension: Dimension;
  binding: Binding;
  csrf: string;
  close: () => void;
  apply: (s: Scope) => void;
}) {
  const [draft, setDraft] = useState(scope);
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const body = { ...binding, dimension, payrollDraft: draft, page, search };
  const { data, error, refresh } = useRead(
    JSON.stringify(body),
    () =>
      api
        .POST('/api/v1/access/scope-candidates', {
          body,
          params: { header: { 'X-CSRF-Token': csrf } },
        })
        .then(unwrap),
    'fresh',
  );
  const chosen =
    dimension === 'groups'
      ? draft.groups
      : [dimension === 'payers' ? draft.payer : draft.definition];
  const list = useRef<HTMLUListElement>(null);
  const lastChoice = useRef('');
  useLayoutEffect(() => {
    if (data && lastChoice.current) {
      const input = Array.from(
        list.current?.querySelectorAll('input') ?? [],
      ).find((v) => v.value === lastChoice.current);
      input?.focus({ preventScroll: true });
      lastChoice.current = '';
    }
  }, [data]);
  useEffect(() => {
    const cancel = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.isComposing) {
        e.preventDefault();
        e.stopPropagation();
        close();
      }
    };
    document.addEventListener('keydown', cancel, true);
    return () => document.removeEventListener('keydown', cancel, true);
  }, [close]);
  function choose(v: Value, checked: boolean) {
    lastChoice.current = v.id;
    if (dimension === 'payers')
      setDraft(
        { ...(v.id === draft.payer.id ? draft : emptyPayrollScope()), payer: v },
      );
    else if (dimension === 'definitions')
      setDraft(
        { ...draft, definition: v, groups: v.id === draft.definition.id ? draft.groups : [] },
      );
    else
      setDraft({
        ...draft,
        groups: checked
          ? [...draft.groups.filter((g) => g.id !== v.id), v]
          : draft.groups.filter((g) => g.id !== v.id),
      });
  }
  return (
    <Dialog
      open
      fullWidth
      maxWidth="sm"
      onClose={close}
      aria-labelledby="payroll-scope-title"
    >
      <DialogTitle id="payroll-scope-title">
        选择{labels[dimension]}
      </DialogTitle>
      <DialogContent dividers>
        <ObjectTextField
          label="名称或编码"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value);
            setPage(1);
          }}
        />
        {error && (
          <Alert
            severity="error"
            action={<Button onClick={refresh}>重试</Button>}
          >
            {error}
          </Alert>
        )}
        <ul ref={list} className="scope-values">
          {data?.rows.map((v) => (
            <li key={v.id}>
              <label>
                <input
                  type={dimension === 'groups' ? 'checkbox' : 'radio'}
                  value={v.id}
                  name="payroll-scope-choice"
                  checked={chosen.some((item) => item.id === v.id && item.revision === v.revision)}
                  onChange={(e) => choose(v, e.target.checked)}
                />
                {title(v)}
              </label>
            </li>
          ))}
        </ul>
        {!error && !data?.rows.length && (
          <p role="status">{data ? '没有符合条件的记录' : '正在查询…'}</p>
        )}
        {data && (
          <div className="scope-controls">
            <Button
              disabled={data.page <= 1}
              onClick={() => setPage(data.page - 1)}
            >
              上一页
            </Button>
            <span>
              {data.page} / {Math.max(1, Math.ceil(data.total / 20))} 页 ·{' '}
              {data.total} 项
            </span>
            <Button
              disabled={data.page * 20 >= data.total}
              onClick={() => setPage(data.page + 1)}
            >
              下一页
            </Button>
          </div>
        )}
      </DialogContent>
      <DialogActions>
        {dimension === 'groups' && <span>已选 {draft.groups.length} 项</span>}
        <Button onClick={close}>取消</Button>
        <Button
          variant="contained"
          disabled={!data || !!error}
          onClick={() => apply(draft)}
        >
          应用选择
        </Button>
      </DialogActions>
    </Dialog>
  );
}

export function PayrollScopeFields({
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
  const opener = useRef<HTMLButtonElement>(null);
  function closePicker() {
    setDimension(undefined);
    requestAnimationFrame(() => opener.current?.focus({ preventScroll: true }));
  }
  const [dimension, setDimension] = useState<Dimension>();
  const body = {
    ...binding,
    dimension: 'selection' as const,
    payrollDraft: scope,
    page: 1,
  };
  const validation = useRead(
    scope.groups.length ? JSON.stringify(body) : undefined,
    () =>
      api
        .POST('/api/v1/access/scope-candidates', {
          body,
          params: { header: { 'X-CSRF-Token': csrf } },
        })
        .then(unwrap),
    'fresh',
  );
  return (
    <>
      {dimensions.map((d) => (
        <ObjectDetailField key={d} label={labels[d]}>
          <span>
            {(d === 'payers'
              ? title(scope.payer)
              : d === 'definitions'
                ? title(scope.definition)
                : scope.groups.map(title).join('、')) || '尚未选择'}
          </span>
          <Button
            disabled={
              (d === 'definitions' && !scope.payer.id) ||
              (d === 'groups' && !scope.definition.id)
            }
            onClick={(event) => {
              opener.current = event.currentTarget;
              setDimension(d);
            }}
          >
            选择{labels[d]}
          </Button>
        </ObjectDetailField>
      ))}
      {validation.error && <Alert severity="error">{validation.error}</Alert>}
      {validation.data?.selectionIssue && (
        <Alert severity="warning">{validation.data.selectionIssue}</Alert>
      )}
      {validation.data?.invalidSelections?.map((id) => (
        <Alert
          key={id}
          severity="warning"
          action={
            <Button
              onClick={() =>
                change({
                  ...scope,
                  groups: scope.groups.filter((g) => g.id !== id),
                })
              }
            >
              移除
            </Button>
          }
        >
          {title(scope.groups.find((g) => g.id === id) ?? { id })}{' '}
          在所选起授日或当前委派内已不可用，请重新选择
        </Alert>
      ))}
      {dimension && (
        <PayrollPicker
          key={JSON.stringify([dimension, binding])}
          dimension={dimension}
          scope={scope}
          binding={binding}
          csrf={csrf}
          apply={(s) => {
            change(s);
            closePicker();
          }}
          close={closePicker}
        />
      )}
    </>
  );
}
