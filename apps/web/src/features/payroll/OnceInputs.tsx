import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useSearchParams, type NavigateOptions } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailSection, ObjectForm, ObjectTextField as Field, RecordPage, UnsavedChangesDialog,
} from '@chnhcm/ui';
import { message, useRead } from '../../shared/useRead';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { directives, InputValues, inputSummary, measuredValue, OriginalInput, overrideForms, overrideLabel,
  usePayrollPager, sameTarget, valueSummary, type Directive, type Form } from './OnceInputFields';
import { ruleMenu } from './CalculationRules';
import { interruptedRead, PayrollReturnFocus, rememberPayrollOpener, usePayrollFeedback, usePayrollRequests } from './usePayrollRequests';

export const inputMenu = { path: '/payroll/inputs', label: '一次计薪输入' };
export const inputAccess = () => api.GET('/api/v1/payroll/inputs/access').then(unwrap);
const endpoint = '/api/v1/payroll/inputs';
type Input = Models['OnceInput'];
type Session = Models['Principal'];
type Operation = 'submit' | 'correct' | 'withdraw';
type Draft = {
  period: string; day: string; directive: Directive; stop: string; override: string;
  // A value typed before choosing the only visible award belongs to that award.
  // This locator never counts as the user's explicit selection.
  valueOwner?: string;
  // An edit of the readable original can outlive its form on a different
  // day. Never use this copy to preview or submit the new target.
  originalDayValue?: Models['OnceInputValue'];
  target?: Input['target']; value: Models['OnceInputValue']; form?: Form | '';
};
function DraftTarget({ draft, target }: { draft: Draft; target?: Models['OnceInputTargetOption'] }) {
  return <>
    {target && <Typography sx={{ overflowWrap: 'anywhere' }}>
      拟计薪目标 · {target.assignmentName}（任职号 {target.assignmentId}） · {target.calendarName}（日历号 {target.calendarId}） · {target.elementName}（项目号 {target.elementId}）
    </Typography>}
    {draft.directive === 'STOP' && <Typography>{draft.stop ? '停止至 ' + draft.stop + ' 前' : '截止日留空，按整期停止处理'}</Typography>}
  </>;
}
function initial(period: string, row?: Input): Draft {
  return {
    period: row?.target?.periodId ?? period, day: row?.target?.businessAt ?? '',
    directive: row?.directive ?? 'ADD', stop: row?.stopUntil ?? '', override: row?.overrideTarget ?? '',
    target: row?.target, value: row?.value ?? {},
    form: row?.value?.amount != null ? 'AMOUNT' : measuredValue(row?.value) ? 'RATE_UNITS' : undefined,
  };
}
function clearOverride(previous: Draft): Draft {
  return { ...previous, override: '', valueOwner: undefined, originalDayValue: undefined, form: undefined, value: {} };
}
// A reselected target and retyped values need not have the API's property order.
// Only compare what was entered here. The server decides which changes are allowed.
function sameDraft(a: Draft, b: Draft) {
  return a.period === b.period && a.day === b.day && a.directive === b.directive &&
    a.stop === b.stop && a.override === b.override && a.form === b.form &&
    (b.target ? sameTarget(a.target, b.target) : !a.target) &&
    (['amount', 'rate', 'units', 'unit'] as const).every(key => (a.value[key] ?? '') === (b.value[key] ?? ''));
}
type Editor = { operation: Operation; source?: Input; entryKey: string; start: Draft; opener: string };
function detail(row: Pick<Input, 'id' | 'revision'>, list: URLSearchParams) {
  const next = new URLSearchParams(list);
  next.set('id', row.id);
  next.set('revision', row.revision);
  return inputMenu.path + '?' + next;
}
const readOriginal = (id: string, revision: string) =>
  api.GET('/api/v1/payroll/inputs/{id}/revisions/{revision}', {
    params: { path: { id, revision } },
  }).then(unwrap);
const projection = (value: Input) => JSON.stringify({ ...value, actions: undefined });
const narrowed = (before: Input, next: Input) => !next.target?.assignmentId || !next.directive ||
  (Object.keys(before.value ?? {}) as (keyof Models['OnceInputValue'])[]).some(k => next.value?.[k] == null);
const deniedRead = (e: unknown) => e instanceof ApiError && [401, 403, 404].includes(e.status);

// Only the draft needs this history. Never render it or use it to grant an
// action. A later successful read can restore original values, not old edits.
function continuousSource(base: Input | undefined, reads: (Input | undefined)[]) {
  if (!base) return;
  let kept = base;
  for (const read of reads) {
    if (!read || read.id !== base.id || read.revision !== base.revision || !narrowed(kept, read)) continue;
    if (!read.target?.assignmentId || !read.directive) return null;
    const value = { ...kept.value };
    for (const key of Object.keys(value) as (keyof typeof value)[]) {
      if (read.value?.[key] == null) delete value[key];
    }
    kept = { ...kept, value };
  }
  return kept === base ? undefined : kept;
}

// Bind the exact revision and the current projection to one read generation.
// A current-row denial invalidates the whole visit. An absent or different
// current row does not decide whether this historical revision is readable.
function useInputRecord(key: string | undefined, id: string, revision: string, base?: Input) {
  const read = useRead(key, async () => {
    const sameSession = sessionGuard();
    const exact = () => readOriginal(id, revision);
    let failure: unknown;
    function interrupted(e: unknown) {
      if (deniedRead(e)) throw e;
      failure = e;
      return undefined;
    }
    const [row, head] = await Promise.all([
      exact().catch(interrupted), api.GET(endpoint, { params: { query: { inputId: id } } }).then(unwrap).catch(interrupted),
    ]);
    if (!sameSession()) throw new Error('登录状态已变化。');
    const current = head?.items.find(item => item.id === id);
    const kept = continuousSource(base, [row, current]);
    if (row && head) {
      if (current?.revision === revision && projection(row) === projection(current)) {
        return { record: { row, current }, kept };
      }
      // A different head cannot narrow this revision. Disagreement on the
      // same revision requires confirmation and retires the old actions.
      const confirmed = await exact().catch(interrupted);
      if (confirmed) return {
        record: { row: confirmed, current: current?.revision === revision ? { ...confirmed, actions: undefined } : current },
        kept,
      };
    }
    // A network failure proves no loss by itself. A successful sibling
    // read can still have withdrawn a field before the next manual retry.
    if (kept === undefined) throw failure;
    return { kept, error: message(failure) };
  }, 'fresh');
  return { ...read, data: read.data?.record, error: read.error ?? read.data?.error, kept: read.data?.kept };
}

type ListNavigation = Pick<NavigateOptions, 'replace' | 'state'>;
export function OnceInputs({ session, navigateQuery }: {
  session: Session; navigateQuery: (search: string, options?: ListNavigation) => void;
}) {
  usePageTitle(inputMenu.label);
  const [params] = useSearchParams();
  // App owns the data router. The nested Routes navigator does not
  // forward flushSync when publishing the next list or filter.
  function showList(values: URLSearchParams | Record<string, string>, options?: ListNavigation) {
    const search = new URLSearchParams(values).toString();
    navigateQuery(search, options);
  }
  const location = useLocation(), navigate = useNavigate();
  const period = params.get('periodId') ?? '', page = Number(params.get('page')) || 1;
  const id = params.get('id') ?? '', revision = params.get('revision') ?? '';
  const original = params.has('id') || params.has('revision');
  const identified = !!id && !!revision && params.getAll('id').length === 1 && params.getAll('revision').length === 1;
  const list = new URLSearchParams(params);
  list.delete('id');
  list.delete('revision');
  // On refocus settle entry access before a new options list can invalidate
  // a value that should still be available for read-only review.
  const access = useRead(location.key, inputAccess, 'fresh');
  const rights = access.data;
  const inputId = params.get('inputId') || undefined;
  const query = inputId ? { inputId } : { periodId: period || undefined, assignmentId: params.get('assignmentId') || undefined,
    calendarId: params.get('calendarId') || undefined, page, pageSize: 20 };
  const [editor, setEditor] = useState<Editor>();
  const rows = useRead(rights?.read && !original && !editor ? JSON.stringify([location.key, query]) : undefined,
    () => api.GET(endpoint, { params: { query } }).then(unwrap), 'fresh');
  const exact = useInputRecord(rights?.read && identified ? location.key : undefined, id, revision);
  const head = exact.data?.current;
  const successor = head && head.revision !== revision ? head : undefined;
  const [draft, setDraft] = useState<Draft>(() => initial(period));
  const [filter, setFilter] = useState(''), [targetPage, setTargetPage] = useState(1);
  const [busy, setBusy] = useState(false);
  const { error, setError, report, notice } = usePayrollFeedback(!!exact.data?.row);
  const [lookup, setLookup] = useState({ operation: 'submit' as Operation, request: '' });
  const { pending, saveLocator, clearLocator, storageWarning, retryStorage } = usePayrollRequests(session, 'input');
  const generation = useRef(0), committed = useRef(false);
  useEffect(() => {
    generation.current++;
    reset();
    setError('');
    return () => { generation.current++; };
  }, [location.key]);
  const [stale, setStale] = useState(false);
  const base = editor?.source;
  const editingKey = rights?.read && base ? editor.entryKey : undefined;
  const prior = useInputRecord(editingKey, base?.id ?? '', base?.revision ?? '', base);
  const current = prior.data?.current;
  const source = prior.data?.row;
  const needsReconciliation = prior.kept !== undefined && base !== (source ?? prior.kept);
  const lostFields = needsReconciliation || !!source && !!base && narrowed(base, source);
  const originalTarget = !!source?.target && sameTarget(draft.target, source.target);
  const restoredFields = editor?.operation === 'correct' && originalTarget && draft.form === 'RATE_UNITS' &&
    draft.directive === source?.directive && (['rate', 'units', 'unit'] as const)
      .some(key => source?.value?.[key] != null && base?.value?.[key] == null);
  const replaced = !!base && !!source && current?.revision !== base.revision;
  const allowed = editor?.operation === 'submit' ? !stale && rights?.submit :
    !stale && !lostFields && !restoredFields && !replaced && !!source && !!editor && current?.actions?.includes(editor.operation);
  const isWithdrawing = editor?.operation === 'withdraw';
  const overriding = draft.directive === 'OVERRIDE' && !isWithdrawing;
  const firstOverride = overriding && editor?.operation === 'submit';
  const bound = overriding ? draft.override || draft.valueOwner || '' : '';
  const expiredOverride = useRef(false);
  useLayoutEffect(() => {
    if (firstOverride && rights?.read && !rights.submit && draft.target) {
      expiredOverride.current = true;
      setStale(true);
    }
  }, [firstOverride, rights, draft.target]);
  const targetQuery = {
    ...(source && { inputId: source.id, expectedRevision: source.revision }),
    periodId: draft.period, businessAt: draft.day, directive: draft.directive, search: filter,
    stopUntil: draft.directive === 'STOP' ? draft.stop : undefined, page: targetPage, pageSize: 20,
  };
  // A target query can succeed even when the original has lost individual
  // fields. Its forms describe the target, not the readable original. Check
  // the revision before sending values and before accepting either response.
  const proposalGeneration = useRef(0);
  async function queryTargets(body: Models['OnceInputTargetQuery']) {
    const same = sessionGuard();
    const issued = proposalGeneration.current;
    const changed = async () => {
      if (!source) return;
      const row = await readOriginal(source.id, source.revision).catch(e => {
        if (deniedRead(e)) return null;
        throw e;
      });
      if (!row) return null;
      if (projection(row) !== projection(source)) return row;
    };
    if (body.draft) {
      const revision = await changed();
      if (!same() || issued !== proposalGeneration.current) return null;
      if (revision !== undefined) return { revision };
    }
    const result = unwrap(await api.POST('/api/v1/payroll/inputs/target-query', {
      params: { header: { 'X-CSRF-Token': session.csrf } }, body,
    }));
    if (!same()) return null;
    const revision = await changed();
    return revision !== undefined ? { revision } : { result };
  }
  const optionsKey = editor && !isWithdrawing && allowed && draft.period && draft.day
    ? JSON.stringify([editor.entryKey, targetQuery]) : undefined;
  const listed = useRead(optionsKey, () => queryTargets(targetQuery), 'fresh');
  const initialPage = listed.data?.result;
  type TargetPage = NonNullable<typeof initialPage>;
  // Keep the latest visible page until the next edit resolves. A response
  // can withdraw an entire neighbouring row as well as an individual award.
  const [updated, setUpdated] = useState<{ initialPage: TargetPage; id: string; page: TargetPage }>();
  const latest = initialPage && updated?.initialPage === initialPage ? updated : undefined;
  const options = { ...listed, data: latest?.page ?? initialPage };
  // An access flag may refer to another group. Re-read the chosen target,
  // independent of the write actions and of the page it was first found on.
  // A historical target may no longer accept new entries. Its exact version
  // remains the source for corrections until a different target is selected.
  const sourceReady = !base || !!source;
  // The original only proves visibility of its own fields, not another
  // entry form, directive, or award at the same location.
  // A different stop date can affect another payer, even when the
  // assignment, day, calendar and element are unchanged.
  const sameStop = draft.directive !== 'STOP' || draft.stop === (source?.stopUntil ?? '');
  const ownOriginal = originalTarget && sameStop && draft.directive === source?.directive &&
    draft.form === editor?.start.form && (!overriding || bound === source?.overrideTarget);
  // A different group can keep the editor open. Check the full readable
  // list before filtering by action. Losing submit alone is not a lost read.
  const listedTarget = options.data?.items.find(row => sameTarget(draft.target, row));
  const absent = allowed && !overriding && !ownOriginal && draft.target && options.data && !listedTarget;
  const fullSearch = !filter.trim() || filter.trim() === draft.target?.assignmentId;
  const complete = !!options.data && fullSearch && options.data.total === options.data.items.length;
  // A superseded revision cannot preview a correction. For a stop, the
  // read-only target lookup can still confirm visibility of the proposed
  // window without the stale revision or any command.
  const reviewStop = replaced && draft.directive === 'STOP';
  const verifyDraft = !!editor && !isWithdrawing && rights?.read && draft.target &&
    sourceReady && !ownOriginal && (!replaced || reviewStop) && (!allowed || absent && !complete);
  const draftKey = verifyDraft ? JSON.stringify([editor?.entryKey, draft.target, draft.directive, draft.stop, bound, optionsKey,
    reviewStop, current?.revision]) : undefined;
  const visibility = useRead(draftKey, async () => {
    const selected = draft.target!;
    const same = sessionGuard();
    for (let page = 1; same(); page++) {
      const answer = await queryTargets({
        // Even a stopped correction needs the target's read projection.
        // A submit preview describes other actions. For multiple awards
        // identify this one without sending any of the edited values.
        ...(source && !reviewStop && { inputId: source.id, expectedRevision: source.revision }),
        ...(source && overriding && bound && { draft: { overrideTarget: bound } }),
        periodId: selected.periodId, businessAt: selected.businessAt, directive: draft.directive,
        stopUntil: draft.directive === 'STOP' ? draft.stop : undefined, search: selected.assignmentId,
        page, pageSize: 100,
      });
      if (!answer?.result) return answer && { revision: answer.revision };
      const { result } = answer;
      const row = result.items.find(item => sameTarget(selected, item) && (!bound || item.overrideTargets?.includes(bound)));
      if (row) return { row };
      if (result.page !== page || page * 100 >= result.total) break;
    }
    return { row: false as const };
  }, 'fresh');
  const visibleDraft = { ...visibility, data: visibility.data?.row };
  // An unedited query prefers the original award. Its available forms
  // also describe a sole visible award, never an arbitrary new selection.
  const knownChoice = !overriding || !!bound && !!listedTarget?.overrideTargets?.includes(bound) &&
    (latest ? latest.id === bound : bound === source?.overrideTarget || listedTarget.overrideTargets.length === 1);
  const readOption = visibleDraft.data || (knownChoice && listedTarget);
  const lostProposal = !!source && !ownOriginal && !!draft.form && !!readOption &&
    !readOption.availableForms?.includes(draft.form);
  const readableDraft = ownOriginal || !lostProposal && visibleDraft.data;
  // A new target or date cancels the outstanding lookup. Never carry a
  // proposed value from an unverified target into that next selection.
  const retainValue = !draft.target || !!readableDraft ||
    !!listedTarget && (!bound || !!listedTarget.overrideTargets?.includes(bound));
  useLayoutEffect(() => {
    if (!firstOverride || !bound || !visibleDraft.data || !draft.form) return;
    const entry = overrideForms(visibleDraft.data, bound);
    if (!entry?.valueForms?.includes(draft.form)) expiredOverride.current = true;
  }, [firstOverride, bound, draft.form, visibleDraft.data]);
  useLayoutEffect(() => {
    if (!draft.target) return;
    if (lostProposal || absent && complete || (absent || source) && visibleDraft.data === false) {
      // A filtered or paginated result needs an independent lookup. Keep
      // the period, business date and any still-readable correction source.
      setDraft(previous => ({ ...clearOverride(previous), target: undefined }));
      setError(lostProposal ? '原录入方式已不可用，请重新选择。' : '所选计薪目标已不可用，请重新选择。');
      return;
    }
    if (visibleDraft.data !== false) return;
    reset();
    rows.invalidate();
    setError('当前无法读取所选计薪目标，请重新选择输入记录。');
  }, [absent, complete, visibleDraft.data, draft.target, lostProposal, source]);
  const targets = options.data?.items.filter(r => source || r.directives.includes(draft.directive));
  const option = targets?.find(row => sameTarget(draft.target, row));
  const sole = option?.overrideTargets?.length === 1 ? option.overrideTargets[0] : '';
  const chosen = option?.overrideTargets?.includes(draft.override) ? draft.override : '';
  const checkingChoice = !!source && overriding && !!chosen && (latest ? latest.id !== chosen : !ownOriginal);
  const entry = firstOverride ? overrideForms(option, bound || sole) : option;
  const showValues = !checkingChoice && (!overriding || !!chosen || firstOverride && !!sole && (!bound || bound === sole));
  const forms = source ? option?.availableForms : entry?.valueForms;
  const form = checkingChoice ? draft.form || undefined :
    draft.form === undefined ? forms?.[0] : forms?.find(f => f === draft.form);
  const lostForm = !!(!checkingChoice && option && draft.form && !form);
  const lostUnit = !!(!checkingChoice && option && draft.value.unit && !entry?.units?.includes(draft.value.unit));
  const needsUnit = !checkingChoice && form === 'RATE_UNITS' && (firstOverride || !!entry?.units?.length) && !draft.value.unit;
  const dayMismatch = !!option && !!draft.originalDayValue && draft.form === '';
  const needsSelection = dayMismatch || lostForm || lostUnit || needsUnit || (firstOverride && !form);
  const proposed = {
    ...(form && { value: form === 'AMOUNT' ? { amount: draft.value.amount } :
      { units: draft.value.units, unit: draft.value.unit, rate: draft.value.rate } }),
    ...(overriding && { overrideTarget: chosen }),
  };
  // After reloading the list Go may have described the original award.
  // Resolve the selected award without the old draft first. A live switch
  // from a checked choice still needs the user's actual proposed change.
  const recheckAward = checkingChoice && !latest && !knownChoice;
  const previewDraft = recheckAward ? { overrideTarget: chosen } : proposed;
  const previewKey = option && source && !lostProposal && !needsSelection && !isWithdrawing && (!overriding || chosen)
    ? JSON.stringify([targetQuery, draft.target, previewDraft, form, recheckAward]) : undefined;
  useLayoutEffect(() => () => { proposalGeneration.current++; }, [previewKey, source]);
  const checked = useRead(previewKey, () => queryTargets({ ...targetQuery, draft: previewDraft }), 'fresh');
  const preview = { ...checked, data: checked.data?.result };
  useLayoutEffect(() => {
    if (!source) return;
    const unavailable = [options, preview].some(read => read.error &&
      (!read.status || read.status >= 500 || read.status === 408));
    // Re-read the original independently. Hold the form for explicit retry
    // if the query could not confirm it, even if that next read succeeds.
    if (unavailable) setStale(true);
    // Apply a loss observed by this still-current query before another
    // exact read can restore permission. A late query cannot change a draft.
    // An explicit refusal from the exact read clears the source. A failed
    // target query alone can be a write denial and still permit review.
    const reads = [visibility.data?.revision, checked.data?.revision, listed.data?.revision];
    if (reads.includes(null)) {
      reconcileDraft();
      return;
    }
    const revision = reads.find(item => item && narrowed(source, item)) ?? reads.find(Boolean);
    if (revision && narrowed(source, revision)) reconcileDraft(revision);
    if (unavailable || revision || listed.data === null || checked.data === null || visibility.data === null) prior.invalidate();
  }, [source, listed.data, options.error, options.status, checked.data, preview.error, preview.status, visibility.data, prior.invalidate]);
  const applicable = preview.data?.items.find(r => sameTarget(draft.target, r));
  useLayoutEffect(() => setUpdated(undefined), [initialPage]);
  useLayoutEffect(() => {
    if (initialPage && overriding && preview.data && chosen && applicable?.overrideTargets?.includes(chosen)) {
      // A previous edit can supply controls, never permission to submit.
      const items = preview.data.items.map(row => ({
        ...row, directives: [], changedFields: undefined, valueForms: undefined,
      }));
      setUpdated({ initialPage, id: chosen, page: { ...preview.data, items } });
    }
  }, [initialPage, overriding, preview.data, applicable, chosen]);
  // The preview is a newer read of the same target. Its available forms
  // describe the controls, even when the proposed change itself was denied.
  const lostTarget = !!preview.data && !applicable;
  const changedForm = !!(applicable && form && !applicable.availableForms?.includes(form));
  const changedUnit = !!(applicable && draft.value.unit && !applicable.units?.includes(draft.value.unit));
  const previewChanged = lostTarget || changedForm || changedUnit;
  const unitPage = useRef<string>(undefined);
  useLayoutEffect(() => {
    if (changedForm && overriding && applicable?.overrideTargets?.includes(chosen) && applicable.availableForms?.length) {
      setDraft(previous => ({ ...previous, form: '', value: {} }));
      setError('原录入方式已不可用，请重新选择。');
      return;
    }
    if (lostTarget || changedForm) {
      // A repeat without the proposed override may prefer a different
      // award. Require a selection before issuing another proposal.
      options.invalidate();
      setDraft(previous => overriding ? { ...clearOverride(previous), target: undefined } :
        { ...previous, target: undefined, override: '',
          value: ownOriginal ? { ...previous.value, unit: undefined } : {} });
      setError('计薪目标或录入方式已变化，请重新选择。');
      return;
    }
    if (changedUnit) options.invalidate();
    if (!draft.value.unit) {
      unitPage.current = undefined;
      return;
    }
    if (option && !lostUnit && !changedUnit) {
      unitPage.current = optionsKey;
      return;
    }
    // Filtering and paging do not change the selection. A fresh list that
    // no longer offers the same target for this directive does.
    if (!option && (!optionsKey || !options.data || (unitPage.current !== optionsKey &&
        !options.data.items.some(row => sameTarget(draft.target, row))))) return;
    setDraft(previous => ({ ...previous, value: { ...previous.value, unit: undefined } }));
  }, [draft.target, draft.value.unit, option, optionsKey, options.data, options.invalidate,
    lostUnit, lostTarget, ownOriginal, changedForm, changedUnit, overriding, applicable, chosen]);
  const overrideRow = preview.data ? applicable : option;
  const overrideTargets = overrideRow?.overrideTargets;
  const selectedOverride = overrideTargets?.includes(chosen) ? chosen : '';
  const selectedPage = useRef<string>(undefined);
  useLayoutEffect(() => {
    if (lostTarget || changedForm || !bound) {
      selectedPage.current = undefined;
      return;
    }
    if (overrideTargets?.includes(bound)) {
      selectedPage.current = optionsKey;
      if (firstOverride && lostForm) {
        setDraft(previous => ({ ...previous, value: {}, form: '' }));
        setError('原录入方式已不可用，请重新选择。');
      }
      return;
    }
    // No row on a different search page says nothing about the selection.
    // A completed repeat of the same query can withdraw the entire row.
    if (!option && (!options.data || !optionsKey || (selectedPage.current !== optionsKey &&
        !options.data.items.some(row => sameTarget(draft.target, row))))) return;
    // Losing a proposed correction target also invalidates its edited value.
    // The exact readable original is independent and can be selected again.
    setDraft(clearOverride);
    // The later draft preview may have lost an option that was in the list.
    if (chosen) options.invalidate();
  }, [firstOverride, option, draft.target, bound, overrideTargets, chosen, optionsKey, options.data, options.invalidate, lostForm,
    lostTarget, changedForm]);
  const canSave = allowed && !checkingChoice && !needsSelection && !previewChanged && (!overriding || !!selectedOverride) && (isWithdrawing || option && (!source ||
    applicable?.directives.includes(draft.directive) && !!applicable.changedFields?.length &&
    (!form || applicable.valueForms?.includes(form))));
  const dirty = !!editor && !sameDraft(editor.start, draft);
  // A transfer can change the accepted target even if no control was edited.
  const targetChanged = editor?.operation === 'correct' && !dirty && canSave &&
    applicable?.changedFields?.includes('inputTarget');
  const reset = () => {
    setEditor(undefined);
    setStale(false);
    setDraft(initial(period));
    setFilter('');
    setTargetPage(1);
  };
  const writing = busy && !!editor;
  const exit = useDraftExit(dirty || writing, () => committed.current, reset);
  const ready = !!(access.error || rights && !rights.read ||
    (original ? !identified || exact.data || exact.error : rows.data || rows.error));
  function recheckInput() {
    if (editor) setStale(true);
    access.invalidate();
    rows.invalidate();
    prior.invalidate();
    visibleDraft.invalidate();
    options.invalidate();
    preview.invalidate();
  }
  useLayoutEffect(() => {
    // A scoped lookup can itself deny access to the correction source.
    // Do not leave the old original visible behind a network retry prompt.
    if (editor && visibility.status && [401, 403, 404].includes(visibility.status)) {
      reconcileDraft();
      return;
    }
    const refused = [options.status, preview.status, visibility.status].some(status => status && [401, 403, 404, 409].includes(status));
    if (!editor || !refused) return;
    setError(options.error || preview.error || visibility.error || '请重新选择输入记录。');
    recheckInput();
  }, [options.status, preview.status, visibility.status, editor]);
  function reconcileDraft(row?: Input, continuous = editor?.source) {
    if (!editor) return;
    // Keep edits only for continuously readable fields. Reinstated ones
    // come from this exact read, never from a prior private draft.
    if (row?.target?.assignmentId && row.directive && sameTarget(draft.target, row.target) &&
        editor.operation === 'correct' && draft.form === 'RATE_UNITS' && draft.directive === row.directive &&
        row.value && measuredValue(row.value)) {
      const value: Draft['value'] = {};
      for (const key of ['rate', 'units', 'unit'] as const) {
        if (row.value[key] != null) {
          value[key] = continuous?.value?.[key] != null ? draft.value[key] : row.value[key];
        }
      }
      setEditor({ ...editor, source: row, start: initial(period, row) });
      setDraft({ ...draft, value });
      return;
    }
    recheckInput();
    reset();
    setError('当前无法继续查看或办理所选输入。');
  }
  useLayoutEffect(() => {
    if (!editor) return;
    const denied = [access.status, prior.status].some(code => code === 401 || code === 403 || code === 404) ||
      rights && !rights.read;
    if (denied || lostFields || restoredFields) {
      if (denied || prior.kept === null) reconcileDraft();
      else reconcileDraft(source ?? prior.kept, prior.kept ?? base);
      if (!needsReconciliation) prior.invalidate();
    }
  }, [rights, access.status, prior.status, editor, source, base, prior.kept, needsReconciliation, lostFields, restoredFields, originalTarget, draft, period]);
  function start(operation: Operation, opener: string, row?: Input) {
    if (busy) return;
    committed.current = false;
    expiredOverride.current = false;
    const start = initial(period, row);
    setError('');
    setDraft(start);
    setFilter(row?.target?.assignmentId ?? params.get('assignmentId') ?? '');
    setEditor({ operation, source: row, entryKey: crypto.randomUUID(), start, opener });
  }
  useLayoutEffect(() => {
    if (editor?.entryKey) document.getElementById('input-title')?.focus();
  }, [editor?.entryKey]);
  function changeScope(change: Partial<Draft>) {
    setTargetPage(1);
    const originalDayValue = change.day !== undefined && draft.directive === 'ADD' && draft.form
      ? ownOriginal ? draft.value : !draft.target ? draft.originalDayValue : undefined
      : undefined;
    setDraft({ ...draft, ...change, override: '', valueOwner: undefined, target: undefined,
      originalDayValue,
      ...((change.directive || !base || !retainValue) && { value: {}, form: undefined }) });
  }
  function show(row: Input) {
    committed.current = true;
    rememberPayrollOpener(editor?.opener ?? 'input-request-lookup');
    reset();
    navigate(detail(row, list), { state: { inputBack: true, focusResult: true } });
  }
  async function recover(operation: Operation, request: string) {
    if (busy || editor) return;
    const same = sessionGuard(), visit = generation.current;
    setBusy(true);
    setError('');
    try {
      const row = unwrap(await api.GET('/api/v1/payroll/inputs/receipts/{operation}/{request}', {
        params: { path: { operation, request } },
      }));
      if (!same() || visit !== generation.current) return;
      clearLocator(operation + '/' + request);
      show(row);
    } catch {
      if (same() && visit === generation.current) {
        recheckInput();
        report('暂时无法查回，请保留请求号。');
      }
    } finally { setBusy(false); }
  }
  async function save() {
    if (!editor || !canSave || busy) return;
    const request = crypto.randomUUID(), operation = editor.operation;
    const key = operation + '/' + request;
    const header = { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': request };
    const same = sessionGuard(), visit = generation.current;
    const data = () => ({
      target: draft.target!, directive: draft.directive,
      ...proposed,
      ...(draft.directive === 'STOP' && draft.stop && { stopUntil: draft.stop }),
    });
    if (!saveLocator(key)) {
      report('无法在本机记录请求号，本次未提交。请检查浏览器存储后重试。');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const row = operation === 'submit'
        ? unwrap(await api.POST(endpoint, { params: { header }, body: { ...data(), entryKey: editor.entryKey } }))
        : operation === 'correct'
        ? unwrap(await api.POST('/api/v1/payroll/inputs/{id}/revisions', {
          params: { header, path: { id: source!.id } }, body: { ...data(), expectedRevision: source!.revision },
        }))
        : unwrap(await api.POST('/api/v1/payroll/inputs/{id}/withdrawals', {
          params: { header, path: { id: source!.id } }, body: { expectedRevision: source!.revision },
        }));
      if (!same() || visit !== generation.current) return;
      clearLocator(key);
      show(row);
    } catch (e) {
      if (!same() || visit !== generation.current) return;
      if (e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408) {
        clearLocator(key);
        report(message(e));
        if ([401, 403, 404, 409].includes(e.status)) {
          recheckInput();
        } else if (e.status === 422 && !isWithdrawing) {
          options.invalidate();
          preview.invalidate();
          prior.invalidate();
        }
      } else {
        reset();
        report('送交结果待确认，请按原请求号查回。');
      }
    } finally { setBusy(false); }
  }
  const periods = rights?.periods?.map(p => <MenuItem key={p.id} value={p.id}>{p.month}</MenuItem>);
  const changeList = (name: string, value: string) => {
    list.delete('page');
    if (value) list.set(name, value); else list.delete(name);
    // Commit the new period before the next keystroke can open a draft
    // against the previous list and lose it to the pending route reset.
    showList(list, { replace: true, state: location.state });
  };
  const interrupted = [access, rows, exact, ...(editor?.operation === 'submit' ? [options] : [])].find(interruptedRead);
  const rowPager = usePayrollPager(page, rows.data, n => changeList('page', String(n)), 'input-title',
    !!(access.error || rows.error), !original && !editor && !inputId && (!rights || !!rights.read));
  const targetPager = usePayrollPager(targetPage, options.data, setTargetPage, 'input-title',
    !!options.error, !!optionsKey);
  const returnTo = useRef<{ key: string; opener: string; id?: string; retry?: boolean } | undefined>(undefined);
  // Restore after the discard dialog has released its focus trap.
  useEffect(() => {
    const target = returnTo.current;
    if (!target) return;
    if (location.key !== target.key || editor) {
      returnTo.current = undefined;
      return;
    }
    // The editor unmounts the list. Wait for the authorized row to return.
    if (interrupted) {
      target.retry = true;
      return;
    }
    const waitingForList = !!target.id || target.retry;
    if (waitingForList && !ready) return;
    returnTo.current = undefined;
    const active = document.activeElement;
    if (active && active !== document.body && active.id !== 'input-title' && !active.closest('[role="dialog"]')) return;
    const opener = document.getElementById(target.opener);
    const fallback = target.id ? document.getElementById('original-' + target.id) : null;
    (opener ?? fallback ?? document.getElementById('input-title'))?.focus();
  }, [location.key, editor, ready, interrupted]);
  const cancel = () => exit.request(() => {
    if (editor) returnTo.current = { key: location.key, opener: editor.opener, id: editor.source?.id };
    reset();
    setError('');
  });
  const row = exact.data?.row;
  const retryTarget = absent && !!visibleDraft.error;
  function focusEditor() {
    document.getElementById('input-title')?.focus();
  }
  const failure = error || (!retryTarget && visibleDraft.error) || prior.error ||
    (!interrupted && (exact.error || rows.error || options.error)) || preview.error;
  return <RecordPage key={location.key}
    identity={<Typography id="input-title" tabIndex={-1} component="h1" className="record-control-name">
      {editor ? isWithdrawing ? '撤行' : base ? '更正一次计薪输入' : '新建一次计薪输入' : inputMenu.label}
    </Typography>}
    bodyLabel="一次计薪输入正文" ready={ready} busy={busy}
    actions={editor ? <>
      {allowed && <Button key="submit-input" form="input-command" type="submit" variant="contained" disabled={busy || !canSave}>
        {isWithdrawing ? '撤行' : source ? '送交更正' : '送交'}
      </Button>}
      <Button key="cancel-input" disabled={busy} onClick={cancel}>取消</Button>
    </> : !original && rights?.submit && <Button key="new-input" id="new-input" variant="contained" onClick={() => start('submit', 'new-input')}>新建</Button>}
    navigation={!original && location.state?.fromPayroll ? <Button onClick={() => navigate(-1)}>返回工资工作台</Button> : original && <Button onClick={() => location.state?.inputBack ? navigate(-1) : navigate(inputMenu.path + '?' + list)}>
      {location.state?.fromComparison ? '返回工资差异' : location.state?.fromTrial ? '返回工资试算' : '返回'}
    </Button>}
    notices={failure && <Alert ref={notice} tabIndex={-1} severity="error">{failure}</Alert>}>
    <PayrollReturnFocus ready={ready} fallback="input-title" failed={!!interrupted} />
    <ObjectForm>
      {!rights && rowPager}
      {storageWarning && <Alert severity="warning" action={<Button onClick={retryStorage}>重试本地处理</Button>}>
        {storageWarning}
      </Alert>}
      {interrupted && <Alert id="payroll-read-error" tabIndex={-1} severity="error"
        action={<Button onClick={() => {
          if (editor) focusEditor();
          interrupted.invalidate();
        }}>{interrupted === access ? '重试' : '重新读取'}</Button>}>
        {interrupted === access ? '无法核对输入权限。' : interrupted === options ? '无法读取计薪目标。'
          : original ? '无法读取输入原件。' : '无法读取输入记录。'}{interrupted.error}
      </Alert>}
      {access.error && !interrupted && <Alert severity="error" action={<Button onClick={access.invalidate}>重试</Button>}>
        无法核对输入权限。{access.error}
      </Alert>}
      {rights && !rights.read && (original || !rights.submit) && <Alert severity="info">当前无法查看一次计薪输入。</Alert>}
      {editor?.operation === 'submit' && rights?.read && !allowed && <ObjectDetailSection title="未送交的输入">
        {visibleDraft.data && <>
          <Typography>{draft.day} · {directives[draft.directive]}</Typography>
          {overriding && draft.override && <Typography>拟覆盖对象 · {draft.override}</Typography>}
          <Typography sx={{ whiteSpace: 'pre-wrap' }}>{valueSummary(draft.value)}</Typography>
          <DraftTarget draft={draft} target={visibleDraft.data} />
        </>}
        <Alert severity="warning">本次输入暂不能送交，请保留草稿并核对办理权限。</Alert>
        {visibleDraft.error
          ? <Button onClick={() => { focusEditor(); visibleDraft.invalidate(); }}>重试</Button>
          : <Button disabled={!!draft.target && !visibleDraft.data} onClick={() => {
              focusEditor();
              if (firstOverride && expiredOverride.current) setDraft(clearOverride);
              expiredOverride.current = false;
              setStale(false);
              visibleDraft.invalidate();
              access.invalidate();
            }}>重新核对</Button>}
      </ObjectDetailSection>}
      {editor && base && !source && prior.error && rights?.read &&
        <Button onClick={() => { focusEditor(); prior.invalidate(); }}>重新读取</Button>}
      {editor && !allowed && source && !lostFields && !restoredFields && <ObjectDetailSection title="已打开的输入">
        <OriginalInput row={source} />
        {editor.operation === 'correct' && readableDraft && <Typography sx={{ whiteSpace: 'pre-wrap' }}>未送交的更正 · {inputSummary({
          ...source, directive: draft.directive, target: draft.target, value: draft.originalDayValue ?? draft.value,
        })}</Typography>}
        {editor.operation === 'correct' && readableDraft &&
          <DraftTarget draft={draft} target={originalTarget ? undefined : visibleDraft.data || undefined} />}
        {editor.operation === 'correct' && readableDraft && overriding && draft.override &&
          <Typography>拟覆盖对象 · {draft.override}</Typography>}
        {replaced && <Alert severity="warning">当前修订已变化，请核对后再办理。</Alert>}
        {current && current.revision !== source.revision && <OriginalInput row={current} />}
        {visibleDraft.error && <Button onClick={() => { focusEditor(); visibleDraft.invalidate(); }}>重试</Button>}
        {!replaced && <Button disabled={!!draft.target && !isWithdrawing && !readableDraft} onClick={() => {
          focusEditor();
          setStale(false);
          prior.invalidate();
          access.invalidate();
        }}>重新读取</Button>}
      </ObjectDetailSection>}
      {editor && allowed && !lostFields ? <form id="input-command" onSubmit={event => { event.preventDefault(); void save(); }}>
        <fieldset disabled={busy} style={{ border: 0, minWidth: 0, padding: 0 }}>
          {source && <OriginalInput row={source} />}
          {!isWithdrawing && <ObjectDetailSection title="计薪目标">
            <Field select disabled={busy} required label="所属期" value={draft.period}
              onChange={e => changeScope({ period: e.target.value })}>{periods}</Field>
            <Field type="date" required label="业务日" value={draft.day}
              onChange={e => changeScope({ day: e.target.value })} />
            <Field select disabled={busy} label="计薪指令" required value={draft.directive}
              onChange={e => changeScope({ directive: e.target.value as Directive, stop: '' })}>
              {Object.entries(directives).map(([code, label]) => <MenuItem value={code} key={code}>{label}</MenuItem>)}
            </Field>
            {draft.directive === 'STOP' && <Field type="date" label="停止至该日前" helperText="留空按整期停止处理"
              value={draft.stop} onChange={e => changeScope({ stop: e.target.value })} />}
            <Field label="查找任职、日历或项目" value={filter} onChange={e => { setFilter(e.target.value); setTargetPage(1); }} />
            {retryTarget && <Alert severity="warning" action={<Button onClick={() => { focusEditor(); visibleDraft.invalidate(); }}>重新核对</Button>}>
              暂时无法核对原计薪目标。
            </Alert>}
            {options.data && <>
              {targets?.length ? <Field select disabled={busy} label="任职、工资日历与项目" required value={option ? targets.indexOf(option) : ''}
                onChange={e => {
                  const next = targets[Number(e.target.value)];
                  setError('');
                  const { assignmentId, periodId, calendarId, businessAt, elementId } = next;
                  const available = source ? next.availableForms : next.valueForms;
                  const same = sameTarget(draft.target, next);
                  if (firstOverride && same) return;
                  // A preview of another row may have withdrawn one or all
                  // awards here. Never open this picker from the older list.
                  if (source && overriding) options.invalidate();
                  const original = source?.target;
                  const keepSummary = draft.originalDayValue && original && original.businessAt !== businessAt &&
                    sameTarget(original, { assignmentId, periodId, calendarId, elementId, businessAt: original.businessAt }) &&
                    (draft.form === '' || draft.form && !available?.includes(draft.form));
                  const nextForm = (same || source) && draft.form ? draft.form : available?.find(f => f === draft.form) ?? available?.[0];
                  setDraft({ ...draft, target: { assignmentId, periodId, calendarId, businessAt, elementId },
                    originalDayValue: keepSummary ? draft.originalDayValue : undefined,
                    form: keepSummary ? '' : firstOverride ? undefined : nextForm,
                    value: !keepSummary && retainValue && nextForm === draft.form && (source || same) ? draft.value : {},
                    override: '', valueOwner: undefined });
                }}>
                {targets.map((o, index) => <MenuItem key={index} value={index}>
                  {o.assignmentName} · {o.calendarName}（日历号 {o.calendarId}） · {o.elementName}（{o.elementId}）
                </MenuItem>)}
              </Field> : <Alert severity="info">本页没有可办理该指令的目标。请核对业务日、已发布的成员日历和指令。</Alert>}
            </>}
            {targetPager}
            {option && overriding && <Field select disabled={busy} required label="覆盖对象" value={selectedOverride}
              onChange={e => {
                const override = e.target.value;
                setError('');
                if (!bound && source && originalTarget && source.overrideTarget === override) {
                  const original = initial(period, source);
                  setDraft({ ...draft, override, form: original.form, value: original.value });
                } else {
                  setDraft({ ...(firstOverride && bound !== override ? clearOverride(draft) : draft), override });
                }
              }}>
              {overrideRow?.overrideTargets?.map(key => <MenuItem value={key} key={key}>{overrideLabel(overrideRow, key)}</MenuItem>)}
            </Field>}
            {firstOverride && selectedOverride && !forms?.length &&
              <Alert severity="info">该覆盖对象暂不可送交，请选择其他对象。</Alert>}
            {(lostForm || dayMismatch) && !firstOverride && <Alert severity="warning">
              原录入方式已不可用。{forms?.length ? '请重新选择录入方式。' : '请核对所选目标。'}
              {valueSummary(draft.originalDayValue ?? draft.value) && <Typography sx={{ whiteSpace: 'pre-wrap' }}>未送交的输入 · {valueSummary(draft.originalDayValue ?? draft.value)}</Typography>}
            </Alert>}
            {option && showValues && <InputValues disabled={busy} original={source?.value}
              option={{ ...option, valueForms: forms, units: entry?.units }} value={draft.value} form={form}
              update={(form, value) => {
                setError('');
                setDraft({ ...draft, form, value, originalDayValue: undefined, valueOwner: firstOverride ? chosen || sole : undefined });
              }} />}
            {targetChanged && <Typography role="status">计薪目标已变化，可送交更正。</Typography>}
            {preview.data && !canSave && <Typography role="status">{dirty ? '本次更正暂不可办，请核对目标及输入值。' : '没有修改内容'}</Typography>}
          </ObjectDetailSection>}
        </fieldset>
      </form> : original ? <>
        {row && <OriginalInput row={row} result rulePath={ruleMenu.path} />}
        {exact.error && !interrupted && <Button onClick={exact.invalidate}>重新读取</Button>}
        {successor && <Button component={Link} id="current-input" onClick={rememberDetailOpener}
          state={{ inputBack: true }} to={detail(successor, list)}>查看当前修订</Button>}
        {row?.previousRevision && <Button component={Link} id="previous-input" onClick={rememberDetailOpener}
          state={{ inputBack: true }} to={detail({ id: row.id, revision: row.previousRevision }, list)}>查看上一修订</Button>}
        {!identified &&
          <Alert severity="info">请从列表选择确切记录。</Alert>}
      </> : rights?.read && !editor && <>
        <ObjectDetailSection title="输入记录">
          {inputId ? <Button onClick={() => location.state?.inputBack ? navigate(-1) : showList({})}>返回输入列表</Button>
            : <Field select label="所属期" value={period} onChange={e => changeList('periodId', e.target.value)}>
            <MenuItem value="">全部</MenuItem>{periods}
          </Field>}
          {(query.assignmentId || query.calendarId) && <Button onClick={() => showList(period ? { periodId: period } : {}, { replace: true, state: location.state })}>清除任职和日历筛选</Button>}
          {rows.data?.items.map(item => <Stack key={item.id} direction="row" flexWrap="wrap" alignItems="center">
            <Button component={Link} id={'original-' + item.id} to={detail(item, list)} state={{ inputBack: true }}
              onClick={rememberDetailOpener} sx={{ textTransform: 'none', overflowWrap: 'anywhere', textAlign: 'left', whiteSpace: 'pre-wrap' }}>
              {inputSummary(item)} · {item.id}
            </Button>
            {item.actions?.includes('correct') && <Button id={'correct-' + item.id}
              onClick={e => start('correct', e.currentTarget.id, item)}>更正</Button>}
            {item.actions?.includes('withdraw') && <Button id={'withdraw-' + item.id}
              onClick={e => start('withdraw', e.currentTarget.id, item)}>撤行</Button>}
          </Stack>)}
          {rows.data?.total === 0 && <Typography>暂无输入记录</Typography>}
          {rowPager}
        </ObjectDetailSection>
        <details><summary id="input-number-lookup">凭输入单号查当前修订</summary>
          <form onSubmit={e => {
            e.preventDefault();
            const inputId = String(new FormData(e.currentTarget).get('inputId')).trim();
            rememberPayrollOpener('input-number-lookup');
            showList({ inputId }, { state: { inputBack: true } });
          }}>
            <Field name="inputId" label="输入单号" required />
            <Button type="submit">查询</Button>
          </form>
        </details>
        {pending.map(key => {
          const [operation, request] = key.split('/');
          return <Button key={key} disabled={busy} onClick={() => void recover(operation as Operation, request)}>查回待确认请求 {request}</Button>;
        })}
        <details><summary id="input-request-lookup">凭请求号查回</summary>
          <form onSubmit={e => { e.preventDefault(); void recover(lookup.operation, lookup.request); }}>
            <Field select label="办理动作" value={lookup.operation}
              onChange={e => setLookup({ ...lookup, operation: e.target.value as Operation })}>
              <MenuItem value="submit">送交</MenuItem><MenuItem value="correct">更正</MenuItem><MenuItem value="withdraw">撤行</MenuItem>
            </Field>
            <Field required label="请求号" value={lookup.request} onChange={e => setLookup({ ...lookup, request: e.target.value.trim() })} />
            <Button type="submit" disabled={busy}>查回</Button>
          </form>
        </details>
      </>}
    </ObjectForm>
    <UnsavedChangesDialog {...exit.dialog} pending={writing} />
  </RecordPage>;
}
