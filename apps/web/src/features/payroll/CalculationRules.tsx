import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField as Field,
  RecordPage, recordedTime, UnsavedChangesDialog,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { PayerEligibility } from './PayerEligibility';
import { usePayrollPager } from './OnceInputFields';
import { RuleFields, hasRemovedChoice, newElement, type RuleContents } from './RuleFields';
import { sourceChoices } from './RuleSources';
import { interruptedRead, PayrollReturnFocus, rememberPayrollOpener, usePayrollFeedback, usePayrollRequests } from './usePayrollRequests';

export const ruleMenu = { label: '计薪规则', path: '/payroll/config/rules' };
const endpoint = '/api/v1/payroll/rules';
type Program = Models['PayrollCalculationProgram'];
type Action = Models['PayrollCalculationProgramCommand']['action'];
type Selection = { definitionId: string; businessAt: string };
type Session = Models['Principal'];
const actionNames = { create: '新建', insert: '新增记录', correct: '更正记录', delete: '删除记录' };
const contents = (row: Program): RuleContents => ({ elements: row.elements ?? [], roundingRules: row.roundingRules ?? [] });
// Compare a copy of unordered form selections only. Never reorder the
// submitted command, the processing list or the pricing bands.
function draftKey(value: RuleContents) {
  const view = {
    elements: value.elements.map(element => ({
      ...element,
      months: element.months?.length ? [...element.months].sort((a, b) => a - b) : undefined,
      bands: element.bands?.length ? element.bands : undefined,
      bases: element.bases?.length ? [...element.bases].sort((a, b) =>
        a.elementId.localeCompare(b.elementId) || a.scope.localeCompare(b.scope)) : undefined,
    })),
    roundingRules: [...value.roundingRules].sort((a, b) => a.id.localeCompare(b.id)),
  };
  return JSON.stringify(view, (_, item: unknown) => {
    if (Array.isArray(item)) return item;
    if (item && typeof item === 'object') {
      return Object.fromEntries(Object.entries(item).sort(([a], [b]) => a.localeCompare(b)));
    }
    return item;
  });
}
const link = (params: URLSearchParams, values: Record<string, string>) => {
  const next = new URLSearchParams(params);
  for (const [key, value] of Object.entries(values)) {
    if (value) next.set(key, value); else next.delete(key);
  }
  return ruleMenu.path + '?' + next;
};

function RuleOriginal({ row, params }: { row: Program; params: URLSearchParams }) {
  return <>
    <ObjectDetailSection title={row.deleted ? '删除记录' : '规则记录'}>
      <ObjectDetailField label="生效期间">{row.from} 起{row.until && '，至 ' + row.until + ' 前'}</ObjectDetailField>
      <ObjectDetailField label="工资定义">{row.definitionId}</ObjectDetailField>
      <ObjectDetailField label="规则号">{row.id}</ObjectDetailField>
      <ObjectDetailField label="原修订"><span id="payroll-result" tabIndex={-1}>{row.revision}</span></ObjectDetailField>
      <ObjectDetailField label="记录时间"><time dateTime={row.recordedAt}>{recordedTime(row.recordedAt)}</time></ObjectDetailField>
      {row.operator && <ObjectDetailField label="删除人">{row.operator}</ObjectDetailField>}
      {row.sourceRevision && <Link id="deleted-rule" onClick={rememberDetailOpener} state={{ ruleBack: true }}
        to={link(params, { program: row.id, revision: row.sourceRevision, receipt: '' })}>查看被删记录</Link>}
      {row.previousRevision && <Link id="prior-rule" onClick={rememberDetailOpener} state={{ ruleBack: true }}
        to={link(params, { program: row.id, revision: row.previousRevision, receipt: '' })}>查看上一笔登记</Link>}
    </ObjectDetailSection>
    {!row.deleted && <RuleFields contents={contents(row)} />}
  </>;
}

function usePermission(selection: Selection, action: Action, from?: string, sourceRevision?: string, enabled = true) {
  const location = useLocation();
  const query = { ...selection, action, from, sourceRevision };
  return useRead(enabled ? JSON.stringify([location.key, query]) : undefined, () =>
    api.GET('/api/v1/payroll/rules/maintenance-context', { params: { query } }).then(unwrap), 'fresh');
}

type Editing = {
  action: Action; start: RuleContents; draft: RuleContents; program?: string; revision?: string; from: string;
  expectedRevision?: string; initialDate: string; manualUnits?: ReadonlyMap<string, string>;
};

function dropSelections(editor: Editing, keep?: (source: string) => boolean): Editing {
  // An independently read template pair may be proposed again. Never
  // restore a selection belonging only to a superseded date or permission.
  let changed = false;
  const elements = editor.draft.elements.map(item => {
    if (!item.sourceComponentId || keep?.(item.sourceComponentId) || editor.start.elements.some(original =>
      original.id === item.id && original.sourceComponentId === item.sourceComponentId)) return item;
    changed = true;
    return { ...item, sourceComponentId: undefined };
  });
  return changed ? { ...editor, draft: { ...editor.draft, elements } } : editor;
}

type RulePageProps = { session: Session; navigateQuery: (url: string) => void };

export function CalculationRules(props: RulePageProps) {
  const [params] = useSearchParams();
  const location = useLocation();
  if (params.get('section') === 'payer') {
    const history = params.get('request') || params.get('revision');
    // Keep the search field and pending keyboard turn mounted across page changes.
    const key = history ? location.key : JSON.stringify([props.session.instanceId, props.session.subjectId]);
    return <PayerEligibility key={key} session={props.session} />;
  }
  return <ProcessingLists {...props} />;
}

function ProcessingLists({ session, navigateQuery: queryRules }: RulePageProps) {
  usePageTitle(ruleMenu.label);
  const [params] = useSearchParams();
  const location = useLocation(), navigate = useNavigate();
  const [today] = useState(() => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date()));
  const businessAt = params.get('businessAt') ?? today, definitionId = params.get('definition') ?? '';
  const id = params.get('program') ?? '', revision = params.get('revision') ?? '', requestId = params.get('receipt') ?? '';
  const history = !!(id || revision || requestId);
  const selection = { businessAt, definitionId };
  const [search, setSearch] = useState(params.get('search') ?? '');
  const query = { businessAt, search: params.get('search') ?? '', page: Number(params.get('page')) || 1, pageSize: 20 };
  const definitions = useRead(!history && !!businessAt ? JSON.stringify([query, location.key]) : undefined,
    () => api.GET('/api/v1/payroll/rules/definitions', { params: { query } }).then(unwrap), 'fresh');
  const selected = definitions.data?.items.find(d => d.definitionId === definitionId);
  const current = useRead(!history && definitionId && businessAt ? JSON.stringify([selection, location.key]) : undefined,
    () => api.GET(endpoint, { params: { query: selection } }).then(unwrap), 'fresh');
  const exact = useRead(!requestId && id && revision ? location.key : undefined,
    () => api.GET('/api/v1/payroll/rules/{id}/revisions/{revision}', { params: { path: { id, revision } } }).then(unwrap), 'fresh');
  const receipt = useRead(requestId ? location.key : undefined,
    () => api.GET('/api/v1/payroll/rules/receipts/{requestId}', { params: { path: { requestId } } }).then(unwrap), 'fresh');
  const row = current.data?.[0], original = receipt.data?.result ?? exact.data;
  const [intent, setIntent] = useState<'create' | 'insert'>('create');
  const [date, setDate] = useState<string>();
  const [editor, setEditor] = useState<Editing>();
  const [busy, setBusy] = useState(false);
  const { error, setError, report, notice } = usePayrollFeedback(!!original);
  const { pending, saveLocator, clearLocator, storageWarning, retryStorage } = usePayrollRequests(session, 'rule');
  const visit = useRef(0), committed = useRef(false);
  const action = editor?.action ?? (row ? 'insert' : intent);
  const [denied, setDenied] = useState('');
  const selectionKey = JSON.stringify([selection, location.key, action, editor?.from ?? date]);
  const blocked = denied === selectionKey;
  const inaccessible = current.status === 403 || current.status === 404;
  const replaced = !!editor && (inaccessible || !!current.data && editor.revision !== row?.revision);
  // A newer row cannot authorize disclosure of the draft's original.
  const source = replaced && editor.program && editor.revision
    ? { id: editor.program, revision: editor.revision } : undefined;
  const prior = useRead(source ? JSON.stringify([location.key, source]) : undefined, () =>
    api.GET('/api/v1/payroll/rules/{id}/revisions/{revision}', { params: { path: source! } }).then(unwrap), 'fresh');
  const readable = !source || !!prior.data && prior.data.id === source.id && prior.data.revision === source.revision;
  const preview = !blocked && !replaced && !!current.data;
  const requestDates = preview && (action === 'create' || action === 'insert');
  // Resolve the initial value before offering the field. After the first edit
  // (including clearing it), only the user's text may supply the effective date.
  const needsDefault = requestDates && action === 'create' && !editor && date === undefined;
  const suggested = usePermission(selection, 'create', undefined, undefined, needsDefault);
  const pendingDefault = needsDefault && !suggested.data && !suggested.error;
  const from = editor?.from ?? date ?? suggested.data?.defaultEffectiveDate ?? '';
  const adding = usePermission(selection, action, from, undefined, requestDates && !!from);
  const correcting = usePermission(selection, 'correct', row?.from, row?.revision, preview && !!row && (!editor || action === 'correct'));
  const deleting = usePermission(selection, 'delete', row?.from, row?.revision, preview && !!row && (!editor || action === 'delete'));
  const context = action === 'correct' ? correcting : action === 'delete' ? deleting : adding;
  const approval = context.data;
  const changed = replaced || !!editor && !!approval?.expectedRevision &&
    approval.expectedRevision !== editor.expectedRevision;
  const editable = editor && preview && !changed && approval?.allowed &&
    (action === 'create' || !!approval.programId && approval.programId === editor.program &&
      !!approval.expectedRevision && approval.expectedRevision === editor.expectedRevision);
  const locked = !editable || busy;
  const needsSource = editor && action !== 'delete' && editor.draft.elements.some(item => item.method === 'ADOPTED_AMOUNT');
  const components = editable && needsSource ? approval?.sourceComponents : undefined;
  // The query-day row is just a template. Only the independent read at the
  // proposed start may establish which existing pairs an insertion can keep.
  const coveringKey = components && action === 'insert' && from && approval?.programId
    ? JSON.stringify([session.instanceId, session.subjectId, selectionKey, approval.programId, approval.expectedRevision])
    : undefined;
  const covering = useRead(coveringKey, async () => {
    const records = unwrap(await api.GET(endpoint, { params: { query: { definitionId, businessAt: from } } }));
    if (!records.length) return null;
    const [record] = records;
    if (records.length !== 1 || record.definitionId !== definitionId || record.id !== approval?.programId ||
      record.deleted || record.from > from || record.until && record.until <= from) {
      throw new Error('无法核对拟生效日的原记录。');
    }
    return record;
  }, 'fresh');
  const basis = action === 'correct' ? row : action === 'insert' ? covering.data : undefined;
  const choices = sourceChoices(components, basis?.elements, action === 'insert');
  useLayoutEffect(() => {
    if (!editor || action !== 'insert') return;
    if (blocked || approval?.allowed === false || [401, 403, 404].includes(context.status ?? 0)) {
      setEditor(previous => previous === editor ? dropSelections(editor) : previous);
    } else if ([401, 403, 404].includes(covering.status ?? 0)) {
      setEditor(previous => previous === editor
        ? dropSelections(editor, source => !!components?.some(item => item.id === source)) : previous);
    }
  }, [action, editor, blocked, approval?.allowed, context.status, covering.status, components]);
  const sourcesReady = !needsSource || choices && editor.draft.elements.every(item =>
    item.method !== 'ADOPTED_AMOUNT' || !!choices.selected(item));
  const selectionsReady = sourcesReady && (!editor || action === 'delete' || !hasRemovedChoice(editor.draft));
  const dirty = !!editor && (editor.from !== editor.initialDate || draftKey(editor.draft) !== draftKey(editor.start));
  const exit = useDraftExit(dirty || busy, () => committed.current, () => setEditor(undefined));
  const focusAfterEdit = useRef('');
  const editing = !!editor;
  useLayoutEffect(() => {
    if (!editing || !focusAfterEdit.current) return;
    focusAfterEdit.current = '';
    document.getElementById('rules-title')?.focus();
  }, [editing]);
  // Let the confirmation dialog release its focus trap before returning.
  useEffect(() => {
    const id = focusAfterEdit.current;
    if (editing || !id) return;
    focusAfterEdit.current = '';
    const active = document.activeElement;
    if (active && active !== document.body && !active.closest('[role="dialog"]')) return;
    (document.getElementById(id) ?? document.getElementById('rules-title'))?.focus();
  }, [editing]);
  const interrupted = [exact, current, definitions, suggested, adding, correcting, deleting].filter(interruptedRead);
  const failedRead = interrupted[0];
  const failedStep = failedRead === definitions ? '工资定义'
    : failedRead === correcting ? '更正许可' : failedRead === deleting ? '删除许可'
    : failedRead === suggested || failedRead === adding ? '维护许可' : '计薪规则';
  const ready = history ? !!original || !!exact.error || !!receipt.error :
    (!!definitions.data || !!definitions.error) && (!definitionId || !!current.data || !!current.error);
  useLayoutEffect(() => {
    visit.current++;
    committed.current = false;
    setEditor(undefined);
    setDenied('');
    setDate(undefined);
    setSearch(query.search);
    setIntent('create');
    setError('');
    return () => { visit.current++; };
  }, [location.key]);
  useEffect(() => {
    if (requestId && receipt.data?.requestId === requestId) clearLocator(requestId);
  }, [receipt.data, requestId, clearLocator]);
  useLayoutEffect(() => {
    const lostOriginal = [401, 403, 404].includes(prior.status ?? 0);
    if (current.status === 401 || inaccessible || lostOriginal) definitions.invalidate();
    if (current.status === 401 || inaccessible && !source || lostOriginal) {
      setEditor(undefined);
      setDate(undefined);
    }
    // Drop the old editor in this render, before re-reading the selected
    // definition. Its original must not be requested again on this denial.
    if (lostOriginal) current.invalidate();
  }, [current.status, prior.status, inaccessible, source?.revision, definitions.invalidate, current.invalidate]);
  function begin(next: Action, permission?: Models['PayrollCalculationRuleActionPreview']) {
    if (!permission?.allowed) return;
    const start = row ? contents(row) : { elements: [newElement()], roundingRules: [] };
    const initialDate = next === 'correct' || next === 'delete' ? row!.from : from;
    setEditor({ action: next, start, draft: start, program: row?.id ?? permission.programId, revision: row?.revision, initialDate, from: initialDate,
      expectedRevision: permission.expectedRevision });
    setError('');
    focusAfterEdit.current = 'rules-title';
  }
  function invalidate() {
    current.invalidate();
    definitions.invalidate();
    for (const preview of [suggested, adding, correcting, deleting]) preview.invalidate();
  }
  function recheck() {
    // Re-enter through the selected record. Do not revive an old permission
    // or resubmit the command which was refused.
    document.getElementById('rules-title')?.focus();
    setError('');
    setDenied('');
    invalidate();
  }
  const refused = [suggested, adding, correcting, deleting].find(p => p.status === 401 || p.status === 403 || p.status === 404);
  useEffect(() => {
    if (blocked || !refused) return;
    setDenied(selectionKey);
    setError(refused.error ?? '请重新核对本次办理权限。');
    invalidate();
  }, [blocked, refused?.status, selectionKey]);
  const pastLink = (key: string) => link(params, { receipt: key, program: '', revision: '' });
  async function save() {
    if (!editor || !editable || !selectionsReady || busy) return;
    if (action === 'correct' && !dirty) { report('没有修改内容'); return; }
    const body: Models['PayrollCalculationProgramCommand'] = {
      definitionId, action, from,
      ...(action !== 'create' && { id: approval.programId, expectedRevision: approval.expectedRevision }),
      ...((action === 'correct' || action === 'delete') && { sourceRevision: editor.revision }),
      ...(action !== 'delete' && editor.draft),
    };
    const request = crypto.randomUUID(), same = sessionGuard(), issued = visit.current;
    if (!saveLocator(request)) {
      report('无法在本机记录请求号，本次未提交。请检查浏览器存储后重试。');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const result = unwrap(await api.POST(endpoint, {
        params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': request } }, body,
      }));
      if (!same() || visit.current !== issued) return;
      clearLocator(request);
      committed.current = true;
      rememberPayrollOpener('rules-title');
      setEditor(undefined);
      navigate(link(params, { program: result.id, revision: result.revision }), { state: { ruleBack: true, focusResult: true } });
    } catch (e) {
      if (!same() || visit.current !== issued) return;
      if (e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408) {
        clearLocator(request);
        report(message(e));
        if ([401, 403, 404].includes(e.status)) {
          setDenied(selectionKey);
          invalidate();
        } else if (e.status === 409 || e.status === 422 && needsSource) {
          // A conflict can also mean the submitted values were equivalent.
          // Only a fresh row and permission for this draft can enable retry.
          invalidate();
        }
      } else {
        setEditor(undefined);
        invalidate();
        report('保存结果待确认，请用原请求号查回。');
      }
    } finally { setBusy(false); }
  }
  const searchLink = (changes: Record<string, string>) => link(params, { definition: '', page: '', businessAt, ...changes });
  const pager = usePayrollPager(query.page, definitions.data, n => queryRules(searchLink({ page: String(n) })),
    'rules-title', !!definitions.error, !history && !editor && !!businessAt);
  const displayed = prior.data ?? row;
  const issue = error || (!failedRead && (exact.error || current.error || definitions.error || context.error || suggested.error));
  return <RecordPage key={history ? location.key : 'rules'} bodyLabel="计薪规则正文" ready={ready} busy={busy}
    identity={<Typography tabIndex={-1} id="rules-title" component="h1" className="record-control-name">{ruleMenu.label}</Typography>}
    navigation={history && <Button onClick={() => location.state?.ruleBack ? navigate(-1) : navigate(ruleMenu.path)}>
      {location.state?.fromInput ? '返回一次计薪输入' : '返回计薪规则'}
    </Button>}
    actions={editor ? <>
      {editable && <Button key="submit-rule" type="submit" variant="contained" form="rule-command" disabled={busy || !selectionsReady}>{action === 'delete' ? '删除记录' : '保存'}</Button>}
      <Button disabled={busy} onClick={() => exit.request(() => {
        setEditor(undefined);
        setDenied('');
        setError('');
        focusAfterEdit.current = 'rule-' + action;
      })}>取消编辑</Button>
    </> : current.data && <>
      {adding.data?.allowed && <Button id={'rule-' + action} onClick={() => begin(action, adding.data)}>{actionNames[action]}</Button>}
      {correcting.data?.allowed && <Button id="rule-correct" onClick={() => begin('correct', correcting.data)}>更正记录</Button>}
      {deleting.data?.allowed && <Button id="rule-delete" onClick={() => begin('delete', deleting.data)}>删除记录</Button>}
    </>}
    notices={issue && <Alert ref={notice} tabIndex={-1} severity="warning">{issue}</Alert>}>
    <PayrollReturnFocus ready={ready} fallback="rules-title" failed={!!interrupted.length || !!receipt.error} />
    <ObjectForm>
      {storageWarning && <Alert severity="warning" action={<Button onClick={retryStorage}>重试本地处理</Button>}>
        {storageWarning}
      </Alert>}
      {!!interrupted.length && <Alert id="payroll-read-error" tabIndex={-1} severity="error"
        action={<Button onClick={() => interrupted.forEach(read => read.invalidate())}>重新读取</Button>}>
        无法读取{failedStep}。{failedRead.error}
      </Alert>}
      {history ? <>
        {original && <RuleOriginal row={original} params={params} />}
        {receipt.error && <Alert id="payroll-read-error" tabIndex={-1} severity="info">该请求暂时无法查回，结果仍待确认。<Button onClick={receipt.invalidate}>重新查回</Button></Alert>}
      </> : <>
        {!editor && <Link id="rule-payer" state={{ payerBack: true }} onClick={rememberDetailOpener}
          to={link(params, { section: 'payer', businessAt, revision: '', request: '' })}>主体资格覆盖</Link>}
        {!editor && <form onSubmit={e => { e.preventDefault(); queryRules(searchLink({ search })); }}>
          <ObjectDetailSection title="工资定义">
            <Field type="date" required label="查询业务日" value={businessAt}
              onChange={e => queryRules(searchLink({ businessAt: e.target.value }))} />
            <Field label="定义编号或名称" value={search} onChange={e => setSearch(e.target.value)} />
            <Button type="submit">查询</Button>
            {definitions.data && <>
              {definitions.data.total ? <Field label="选择工资定义" select value={selected?.definitionId ?? ''}
                onChange={e => queryRules(link(params, { definition: e.target.value, businessAt }))}>
                {definitions.data.items.map(d => <MenuItem key={d.definitionId} value={d.definitionId}>{d.code} · {d.name}</MenuItem>)}
              </Field> : <Typography>当日没有可选的工资定义，可更换查询业务日。</Typography>}
            </>}
            {pager}
          </ObjectDetailSection>
        </form>}
        {source && prior.error && <Alert severity="warning">
          原记录暂时无法读取。<Button onClick={prior.invalidate}>重试</Button>
        </Alert>}
        {(current.data || inaccessible && prior.data) && readable && <form id="rule-command" onSubmit={e => { e.preventDefault(); void save(); }}>
          <ObjectDetailSection title={selected ? selected.code + ' · ' + selected.name : '处理列表'}>
            {current.data && !row && <Typography>所选日没有生效的处理列表。</Typography>}
            {editor && <ObjectDetailField label="查询业务日">{businessAt}</ObjectDetailField>}
            {!row && !editor && <Field select label="维护动作" value={intent} onChange={e => {
              setIntent(e.target.value as 'create' | 'insert'); setDate(undefined);
            }}>
              <MenuItem value="create">首次新建</MenuItem><MenuItem value="insert">新增记录</MenuItem>
            </Field>}
            {(action === 'create' || action === 'insert') && <Field type="date" label="拟生效日" value={from} disabled={busy || pendingDefault || changed}
              onChange={e => {
                setError('');
                if (editor && e.target.value !== editor.from) setEditor({ ...dropSelections(editor), from: e.target.value });
                else setDate(e.target.value);
              }} />}
            {changed && (busy && !inaccessible
              ? <Alert severity="info">正在等待保存结果，请勿重复办理。</Alert>
              : <Alert severity="warning">{inaccessible
                ? '当前记录不可读。下方保留原记录的未保存内容。'
                : '规则已更新。请核对当前记录，取消编辑后重新办理。'}</Alert>)}
            {editor && prior.data && <ObjectDetailField label="原选记录">{prior.data.from} · {prior.data.revision}</ObjectDetailField>}
            {editor && row && <ObjectDetailField label={changed ? '当前记录' : '所选记录'}>{row.from} · {row.revision}</ObjectDetailField>}
            {!changed && (blocked || editor && approval && !editable) && <Alert severity="warning">
              <span>本次维护暂不可办，请核对日期及所选记录。</span>
              {!busy && <Button type="button" onClick={recheck}>重新核对</Button>}
            </Alert>}
            {needsSource && editable && !components && <Alert severity="warning">暂时无法读取来源组成项。
              <Button onClick={context.invalidate}>重试</Button>
            </Alert>}
            {covering.error && <Alert severity="warning">暂时无法核对拟生效日的原来源。
              <Button onClick={covering.invalidate}>重试</Button>
            </Alert>}
          </ObjectDetailSection>
          {editor && action !== 'delete'
            ? <fieldset disabled={locked} style={{ border: 0, minWidth: 0, padding: 0 }}>
              {/* Remount an open select when a permission change locks the editor.
                  Its popup lives outside the native fieldset. */}
              <RuleFields key={locked ? 'locked' : 'editing'} disabled={locked} contents={editor.draft} choices={choices} manualUnits={editor.manualUnits}
                readable={displayed && displayed.revision === editor.revision ? displayed.elements : undefined}
                update={(draft, manualUnits = editor.manualUnits) => { if (!locked) setEditor({ ...editor, draft, manualUnits }); }} />
            </fieldset>
            : displayed && <RuleOriginal row={displayed} params={params} />}
        </form>}
        {!editor && pending.map(key => <Link key={key} to={pastLink(key)} id={'rule-' + key}
          onClick={rememberDetailOpener} state={{ ruleBack: true }}>查回待确认请求 {key}</Link>)}
        {!editor && <details><summary id="rule-request-lookup">凭请求号查回</summary>
          <form onSubmit={e => {
            e.preventDefault();
            rememberPayrollOpener('rule-request-lookup');
            navigate(pastLink(String(new FormData(e.currentTarget).get('request')).trim()), { state: { ruleBack: true } });
          }}>
            <Field name="request" required label="规则请求号" />
            <Button type="submit">查回</Button>
          </form>
        </details>}
      </>}
    </ObjectForm>
    <UnsavedChangesDialog {...exit.dialog} pending={busy} />
  </RecordPage>;
}
