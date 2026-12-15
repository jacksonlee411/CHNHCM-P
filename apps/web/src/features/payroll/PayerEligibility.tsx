import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useNavigationType, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField as Field,
  RecordPage, UnsavedChangesDialog,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { usePayrollPager } from './OnceInputFields';
import { interruptedRead, PayrollReturnFocus, rememberPayrollOpener, usePayrollFeedback, usePayrollRequests } from './usePayrollRequests';
import { optionText, PayerChanges, payerLink, PayerOriginal } from './PayerHistory';

const endpoint = '/api/v1/payroll/payers/{payer}/eligibility-override';
const title = '主体资格覆盖';
type Action = 'save' | 'delete';
type Submission = { key: string; body: Models['PayrollPayerCalculationCommand'] };
type Draft = {
  action: Action;
  from: string;
  initialDate: string;
  value?: boolean;
  source?: string;
  // Pin both the target and the registration head across focus refreshes.
  basis?: { target?: string; head?: string };
};

function usePermission(payer: string, from: string, action: Action) {
  return useRead(payer && from ? JSON.stringify([payer, from, action]) : undefined, () =>
    api.GET('/api/v1/payroll/payers/{payer}/eligibility-override/maintenance-context', {
      params: { path: { payer }, query: { from, action } },
    }).then(unwrap), 'fresh');
}

export function PayerEligibility({ session }: { session: Models['Principal'] }) {
  usePageTitle(title);
  const [params] = useSearchParams();
  const location = useLocation(), navigate = useNavigate();
  const [today] = useState(() => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date()));
  const businessAt = params.get('businessAt') ?? today;
  const payer = params.get('payer') ?? '';
  const requestId = params.get('request') ?? '';
  const revision = params.get('revision') ?? '';
  const history = !!(requestId || revision);
  const page = Math.max(1, Number.parseInt(params.get('payerPage') ?? '1', 10) || 1);
  const search = params.get('payerSearch') ?? '';
  const [filter, setFilter] = useState(search);
  const navigation = useNavigationType();
  const picking = useRef('');
  const query = { businessAt, search, page, pageSize: 20 };
  const choices = useRead(!history && businessAt ? JSON.stringify([query, location.key]) : undefined,
    () => api.GET('/api/v1/payroll/payers/eligibility-override/candidates', { params: { query } }).then(unwrap), 'fresh');
  const identity = useRead(!history && payer && businessAt ? JSON.stringify([businessAt, payer]) : undefined,
    () => api.GET('/api/v1/payroll/payers/eligibility-override/candidates', {
      params: { query: { businessAt, payerId: payer } },
    }).then(unwrap), 'fresh');
  const selected = identity.data?.items.find(item => item.payerId === payer);
  const current = useRead(!history && payer && businessAt ? JSON.stringify([payer, businessAt]) : undefined,
    () => api.GET(endpoint, { params: { path: { payer }, query: { businessAt } } }).then(unwrap), 'fresh');
  const changes = useRead(!history && payer ? payer : undefined,
    () => api.GET('/api/v1/payroll/payers/{payer}/eligibility-override/changes', { params: { path: { payer } } }).then(unwrap), 'fresh');
  const receipt = useRead(requestId && payer ? JSON.stringify([payer, requestId]) : undefined,
    () => api.GET('/api/v1/payroll/payers/{payer}/eligibility-override/receipts/{requestId}', {
      params: { path: { payer, requestId } },
    }).then(unwrap), 'fresh');
  const exact = useRead(!requestId && revision && payer ? JSON.stringify([payer, revision]) : undefined,
    () => api.GET('/api/v1/payroll/payers/{payer}/eligibility-override/revisions/{revision}', {
      params: { path: { payer, revision } },
    }).then(unwrap), 'fresh');
  const original = receipt.data?.result ?? exact.data;
  const effective = useRead(receipt.data ? JSON.stringify([payer, receipt.data.result.from]) : undefined,
    () => api.GET(endpoint, { params: { path: { payer }, query: { businessAt: receipt.data!.result.from } } }).then(unwrap), 'fresh');
  const { pending, saveLocator, clearLocator, storageWarning, retryStorage } = usePayrollRequests(session, `payer/${payer}`);
  const [draft, setDraft] = useState<Draft>();
  const { error, setError } = usePayrollFeedback(!!original);
  const [busy, setBusy] = useState(false);
  const [unknown, setUnknown] = useState<Submission>();
  const attempt = useRef(0);
  const mounted = useRef(false);
  const committed = useRef(false);
  const openingControl = useRef('');
  const focus = useRef('');
  const row = selected && current.data;
  const visible = !!row && !history;
  const saving = usePermission(visible && draft?.action !== 'delete' ? payer : '', draft?.from ?? businessAt, 'save');
  const deleting = usePermission(visible && row.revision && draft?.action !== 'save' ? payer : '', row?.from ?? '', 'delete');
  const approval = draft?.action === 'delete' ? deleting : saving;
  const permit = approval.data;
  const target = permit?.target;
  const basis = draft?.basis;
  const changed = !!(draft && permit?.allowed && (
    (basis && (basis.target !== target?.revision || basis.head !== permit.expectedRevision)) ||
    (draft.action === 'delete' && (draft.source !== target?.revision || draft.from !== target?.from))));
  const value = draft?.value ?? target?.eligibilityOverride;
  const allowed = !!(visible && draft && basis && permit?.allowed && target && !changed &&
    (draft.action === 'delete' || (value !== undefined && permit.allowedValues?.includes(value))));
  const dirty = !!draft && (draft.from !== draft.initialDate || draft.value !== undefined || draft.action === 'delete');
  const exit = useDraftExit(dirty || busy, () => committed.current, () => setDraft(undefined));

  useLayoutEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  // List navigation keeps the filter draft, never another payer's edit or receipt.
  useLayoutEffect(() => {
    attempt.current++;
    setDraft(undefined);
    setUnknown(undefined);
    setBusy(false);
    setError('');
    focus.current = '';
    committed.current = false;
  }, [payer, businessAt, setError]);
  useLayoutEffect(() => {
    if (navigation !== 'REPLACE') setFilter(search);
  }, [location.key, navigation, search]);
  useLayoutEffect(() => {
    if (choices.status === 403 || choices.status === 404) setFilter('');
  }, [choices.status]);
  useEffect(() => {
    if (receipt.data && requestId) clearLocator(requestId);
  }, [receipt.data, requestId, clearLocator]);
  useLayoutEffect(() => {
    if (current.status === 403 || current.status === 404 || identity.status === 403 ||
        identity.status === 404 || (identity.data && !selected)) {
      attempt.current++;
      setDraft(undefined);
      setError('');
      setUnknown(undefined);
      return;
    }
    if (draft && (approval.status === 403 || approval.status === 404)) {
      // Keep only the editable date when the new date has no readable target.
      attempt.current++;
      setUnknown(undefined);
      if (draft.action === 'delete') setDraft(undefined);
      else if (basis || draft.value !== undefined) setDraft({ ...draft, value: undefined, basis: undefined });
      return;
    }
    if (!draft || !permit?.allowed || !target || basis) return;
    setDraft({ ...draft, basis: { target: target.revision, head: permit.expectedRevision } });
  }, [current.status, identity.status, identity.data, approval.status, selected, draft, permit, target, basis]);
  // Return after the discard dialog releases its focus trap. A withdrawn
  // permission may have removed the original action while we were editing.
  useEffect(() => {
    const id = focus.current;
    if (!id) return;
    const control = document.getElementById(id);
    // Cancelling a different effective date reloads the business day's
    // permission. A pending read does not mean the action is unavailable.
    const permission = id === 'payer-delete' ? deleting : saving;
    if (!control && (draft || (visible && !permission.data && !permission.error))) return;
    focus.current = '';
    const active = document.activeElement;
    if (!draft && active && active !== document.body && !active.closest('[role="dialog"]')) return;
    (control ?? document.getElementById('payer-title'))?.focus();
  });
  const past = (request: string) => payerLink(params, { request, revision: '' });
  const next = (patch: Record<string, string>) => payerLink(params, {
    payer: '', request: '', revision: '', payerPage: '', ...patch,
  });
  const replace = (to: string) => navigate(to, { state: location.state, replace: true });
  const pager = usePayrollPager(page, choices.data, n => replace(next({ payerPage: String(n) })),
    'payer-title', !!choices.error, !history && !draft && !!businessAt);
  useLayoutEffect(() => {
    if (!picking.current || (!choices.data && !choices.error)) return;
    const picked = picking.current;
    picking.current = '';
    if (draft || picked !== payer || document.activeElement !== document.body) return;
    const control = document.getElementById(choices.error ? 'payroll-read-error' : 'payer-choice')
      ?? document.getElementById('payer-title');
    control?.focus();
    requestAnimationFrame(() => {
      if (control && document.activeElement === control) control.scrollIntoView({ block: 'nearest' });
    });
  }, [payer, choices.data, choices.error, draft]);
  function begin(action: Action) {
    if (!row) return;
    const from = action === 'delete' ? row.from : saving.data?.defaultEffectiveDate ?? businessAt;
    setFilter(search);
    setError('');
    committed.current = false;
    openingControl.current = 'payer-' + action;
    focus.current = action === 'delete' ? 'payer-confirm' : 'payer-date';
    const context = action === 'delete' ? deleting.data : saving.data;
    setDraft({ action, from, initialDate: from, source: row.revision,
      basis: context && from === (action === 'delete' ? row.from : businessAt)
        ? { target: context.target.revision, head: context.expectedRevision } : undefined,
    });
  }
  async function submit(lookup = false) {
    if (!draft || busy || (lookup ? !unknown : !allowed)) return;
    const body: Submission['body'] = unknown?.body ?? {
      from: draft.from,
      expectedRevision: basis?.head,
      ...(draft.action === 'delete' ? { delete: true } : { eligibilityOverride: value }),
    };
    const key = unknown?.key ?? crypto.randomUUID(), same = sessionGuard();
    const generation = ++attempt.current;
    if (!lookup && !saveLocator(key)) {
      setError('无法保留请求号，本次未提交。请检查浏览器存储后重试。');
      return;
    }
    setError('');
    setBusy(true);
    try {
      if (lookup) unwrap(await api.GET('/api/v1/payroll/payers/{payer}/eligibility-override/receipts/{requestId}', {
        params: { path: { payer, requestId: key } },
      }));
      else unwrap(await api.POST(endpoint, {
        params: { path: { payer }, header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': key } }, body,
      }));
      if (!same() || !mounted.current || generation !== attempt.current) return;
      committed.current = true;
      rememberPayrollOpener('payer-title');
      setDraft(undefined);
      navigate(past(key), { state: { payerBack: true, focusResult: true } });
    } catch (e) {
      if (!same() || !mounted.current || generation !== attempt.current) return;
      // A missing receipt can be a revoked read. Refresh the actual scope
      // before offering a retry, while retaining the original request key.
      if (e instanceof ApiError && [403, 404, 409].includes(e.status)) {
        choices.invalidate();
        identity.invalidate();
        current.invalidate();
        changes.invalidate();
        approval.invalidate();
      }
      if (lookup) {
        setError('暂未查回该请求。请核对权限后再次查回或按原请求重试。');
      } else if (e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408) {
        if (!unknown) clearLocator(key);
        setError(message(e));
      } else {
        setUnknown({ key, body });
        setError('办理结果尚未确认，请按原请求号查回。');
      }
    } finally {
      if (mounted.current && same()) setBusy(false);
    }
  }

  const reads = history ? [exact, receipt, effective] : [choices, identity, current, changes, saving, deleting];
  const interrupted = reads.filter(interruptedRead);
  const ready = history ? !!(exact.data || exact.error || receipt.error || !payer ||
    receipt.data && (effective.data || effective.error))
    : !!(!businessAt || choices.error || (choices.data && (!payer || (identity.error || identity.data) && (current.error || current.data) && (changes.error || changes.data))));
  // Restoring the receipt's old scroll offset after the effective read
  // can hide the user's chosen Return button at native zoom. Keep the
  // active control visible without changing focus.
  const back = useRef<HTMLButtonElement>(null);
  const revealed = useRef('');
  useEffect(() => {
    if (!ready || !requestId || revealed.current === location.key) return;
    const frame = requestAnimationFrame(() => {
      revealed.current = location.key;
      const active = document.activeElement;
      if (active && (active === back.current || active.id === 'payroll-result')) {
        active.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [ready, requestId, location.key]);
  return <RecordPage bodyLabel={title + '正文'} busy={busy} ready={ready}
    identity={<Typography tabIndex={-1} id="payer-title" component="h1" className="record-control-name">{title}</Typography>}
    navigation={<Button ref={back} disabled={busy} onClick={() => location.state?.payerBack ? navigate(-1) :
      navigate(history ? payerLink(params, { request: '', revision: '' }) : '?businessAt=' + businessAt)}>
      {history ? '返回主体资格覆盖' : '返回计薪规则'}
    </Button>}
    actions={draft ? <>
      {allowed && <Button key="commit" id="payer-confirm" variant="contained" type="submit" form="payer-editor" disabled={busy}>
        {unknown ? '按原请求重试' : draft.action === 'delete' ? '确认删除' : '保存'}
      </Button>}
      <Button disabled={busy} onClick={() => exit.request(() => {
        focus.current = openingControl.current;
        setUnknown(undefined);
        setError('');
        setDraft(undefined);
      })}>取消编辑</Button>
    </> : visible && !unknown && <>
      {saving.data?.allowed && <Button id="payer-save" onClick={() => begin('save')}>维护设置</Button>}
      {deleting.data?.allowed && deleting.data.target.revision === row.revision &&
        <Button id="payer-delete" onClick={() => begin('delete')}>删除记录</Button>}
    </>}>
    <PayrollReturnFocus ready={ready} fallback="payer-title" failed={!!interrupted.length} />
    <ObjectForm>
      {storageWarning && <Alert severity="warning" action={<Button onClick={retryStorage}>重试</Button>}>{storageWarning}</Alert>}
      {error && <Alert severity="error">{error}</Alert>}
      {interrupted.length > 0 && <Alert tabIndex={-1} id="payroll-read-error" severity="warning">
        读取失败。<Button onClick={() => interrupted.forEach(item => item.invalidate())}>重新读取</Button>
      </Alert>}
      {history ? <>
        {receipt.data && <ObjectDetailSection title="办理结果">
          <ObjectDetailField label="主体设置请求号">{receipt.data.requestId}</ObjectDetailField>
          <ObjectDetailField label="核对生效日">{receipt.data.result.from}</ObjectDetailField>
        </ObjectDetailSection>}
        {original && <PayerOriginal row={original} params={params} />}
        {effective.data && <PayerOriginal row={effective.data} params={params} current />}
        {effective.error && !interruptedRead(effective) && <Alert severity="info">当前无法读取当日有效设置。</Alert>}
        {ready && !original && <Alert severity="warning">该原件暂时无法查回。
          <Button onClick={requestId ? receipt.invalidate : exact.invalidate}>重新查回</Button>
        </Alert>}
      </> : <>
        {!draft && <form onSubmit={e => {
          e.preventDefault();
          replace(next({ payerSearch: filter.trim() }));
        }}>
          <ObjectDetailSection title="薪资责任主体">
            <Field type="date" required label="查询业务日" value={businessAt}
              onChange={e => replace(next({ businessAt: e.target.value }))} />
            <Field label="主体名称" value={filter} onChange={e => setFilter(e.target.value)} />
            <Button type="submit">查询</Button>
            {filter.trim() !== search && <Typography role="status">
              名称尚未应用。{search ? '当前查询名称为“' + search + '”。' : '当前查询不限名称。'}
            </Typography>}
            {choices.data && (choices.data.total > 0 ? <Field select id="payer-choice" label="选择薪资责任主体" value={choices.data.items.find(item => item.payerId === payer)?.payerId ?? ''}
              onChange={e => {
                picking.current = e.target.value;
                replace(payerLink(params, { payer: e.target.value, businessAt }));
              }}>
              {choices.data.items.map(c => <MenuItem key={c.payerId} value={c.payerId}>{c.name} · {c.payerId}</MenuItem>)}
            </Field> : <Typography>当日没有可选主体，可更换查询业务日。</Typography>)}
            {pager}
          </ObjectDetailSection>
        </form>}
        {row && !draft && <PayerOriginal row={row} params={params} current />}
        {current.error && !interruptedRead(current) && <Alert severity="info">当前无法读取该主体的设置。</Alert>}
        {row && draft && <form id="payer-editor" onSubmit={e => { e.preventDefault(); void submit(); }}>
          <ObjectDetailSection title={draft.action === 'delete' ? '删除记录' : '维护设置'}>
            <ObjectDetailField label="薪资责任主体">{selected.name} · {payer}</ObjectDetailField>
            {draft.action === 'save' ? <Field type="date" id="payer-date" label="拟生效日" required
              value={draft.from} disabled={busy || !!unknown} onChange={e => {
                setError('');
                setDraft({ ...draft, from: e.target.value, basis: undefined, value: undefined });
              }} /> : <ObjectDetailField label="生效日">{draft.from}</ObjectDetailField>}
            {target && <ObjectDetailField label="原设置">{optionText(target)}</ObjectDetailField>}
            {draft.action === 'save' && target && <Field select label="允许一次输入覆盖资格" value={String(value)}
              disabled={busy || !permit?.allowed || !!unknown || changed} onChange={e => {
                const choice = e.target.value === 'true';
                setDraft({ ...draft, value: choice === target.eligibilityOverride ? undefined : choice });
              }}>
              {[false, true].map(v => <MenuItem key={String(v)} value={String(v)}
                disabled={!permit?.allowedValues?.includes(v)}>{v ? '允许' : '不允许'}</MenuItem>)}
            </Field>}
            {changed && <Alert severity="warning">设置已更新。请核对原值，取消编辑后重新办理。</Alert>}
            {(permit?.allowed === false || approval.error && !interruptedRead(approval)) &&
              <Alert severity="info">当前日期或操作不可办理。</Alert>}
          </ObjectDetailSection>
        </form>}
        {payer && !draft && changes.data && <PayerChanges items={changes.data.items} params={params} />}
        {payer && !draft && changes.error && !interruptedRead(changes) && <Alert severity="info">暂无可读的变更日志。</Alert>}
        {unknown && <Button disabled={busy} onClick={() => void submit(true)}>按原请求号查回 {unknown.key}</Button>}
        {payer && !draft && <Stack key={payer} spacing={1}>
          {pending.map(key => <Link key={key} to={past(key)} id={'payer-request-' + key} state={{ payerBack: true, focusResult: true }}
            onClick={rememberDetailOpener}>按原请求号查回 {key}</Link>)}
          {!draft && <details><summary>凭请求号查回</summary>
            <form onSubmit={e => {
              e.preventDefault();
              const key = String(new FormData(e.currentTarget).get('request')).trim();
              if (key) navigate(past(key), { state: { payerBack: true, focusResult: true } });
            }}>
              <Field required name="request" label="主体设置请求号" />
              <Button type="submit">查回设置原件</Button>
            </form>
          </details>}
        </Stack>}
      </>}
    </ObjectForm>
    <UnsavedChangesDialog {...exit.dialog} pending={busy} />
  </RecordPage>;
}
