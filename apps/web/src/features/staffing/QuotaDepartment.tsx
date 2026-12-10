import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation, useParams, useSearchParams } from 'react-router-dom';
import { Alert, Box, Button, Menu, MenuItem, Stack, Tab, Tabs, Typography } from '@mui/material';
import Business from '@mui/icons-material/Business';
import {
  EffectiveDates,
  HistoryNotice,
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSection,
  ObjectDetailSheet,
  ObjectForm,
  ObjectTextField,
  ObjectViewPanels,
  RecordPage,
  recordedTime,
} from '@chnhcm/ui';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { usePageTitle } from '../../shared/navigation';
import { StaffingChangeLog, logReturnHref, logKeys } from './ChangeLog';
import { QuotaEditor, permittedQuotaDraft, type QuotaDraft } from './QuotaEditor';
import { AllocationEditor } from './AllocationEditor';
import { rememberQuotaLink, useQuotaEditReturn, useQuotaLinkReturn } from './quotaReturn';
import {
  departmentRecordLabels,
  missingQuotaRecord,
  quotaTotals,
  quotaSavedNotice,
  type Action,
  type Result,
  period,
  positionQuotaPath,
  quotaLabel,
  quotaPath,
  readDepartment,
  type Department,
} from './quotaApi';

function DepartmentDates({
  day,
  dates = [],
  canChoose,
  choose,
}: {
  day: string;
  dates?: Department['allocationDates'];
  canChoose: () => boolean;
  choose: (day: string, fromAxis: boolean, recordId?: string) => boolean;
}) {
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState(day);
  const trigger = useRef<HTMLButtonElement>(null);
  const days = dates.map(node => node.date);
  const selected = days.includes(day) ? day : undefined;
  return (
    <Stack gap={0.5}>
      <Stack direction={{ xs: 'column', md: 'row' }} alignItems={{ md: 'center' }} gap={1}>
        {dates.length > 0 && (
          <Box sx={{ minWidth: 0, flex: 1 }}>
            <EffectiveDates dates={days} selected={selected} onSelect={(date) => choose(date, true, dates.find(node => node.date===date)?.departmentTotalRecordId)} />
          </Box>
        )}
        <Stack direction="row" alignItems="center" flexWrap="wrap" gap={1}>
          {day && !selected && <Typography variant="body2">统计日期 <time dateTime={day}>{day}</time></Typography>}
          <Button
            size="small"
            ref={trigger}
            aria-expanded={open}
            onClick={() => {
              if (!canChoose()) return;
              setInput(day);
              setOpen(!open);
            }}
          >
            查看指定日
          </Button>
        </Stack>
      </Stack>
      {open && (
        <Box
          component="form"
          onSubmit={(e) => {
            e.preventDefault();
            if (!choose(input, false)) return;
            // A same-day query can keep this form mounted, unlike a new route.
            if (trigger.current) {
              setOpen(false);
              trigger.current.focus();
            }
          }}
        >
          <ObjectForm>
            <Stack direction="row" alignItems="center" flexWrap="wrap" gap={1}>
              <ObjectTextField
                type="date"
                label="统计日期"
                autoFocus
                required
                value={input}
                onChange={(e) => setInput(e.target.value)}
              />
              <Button type="submit">查询统计</Button>
            </Stack>
          </ObjectForm>
        </Box>
      )}
    </Stack>
  );
}

export function QuotaDepartment({ session, navigateDateSearch }: {
  session: Models['Principal'];
  navigateDateSearch: (search: string) => void;
}) {
  const { id = '' } = useParams(),
    location = useLocation(),
    [params, setParams] = useSearchParams();
  const day = params.get('at') ?? params.get('businessAt') ?? '',
    version = params.get('sourceVersion') ?? '',
    record = params.get('selectedRecordId') ?? '';
  const [read, setRead] = useState<{ key: string; value: Department } | { key: string; message: string }>(),
    [edit, setEdit] = useState<Action | 'group'>(),
    [menu, setMenu] = useState<HTMLElement | null>(null),
    [reload, setReload] = useState(0);
  const key = JSON.stringify([id, day, record, version, reload, session.csrf]);
  const dateControls = useRef<HTMLDivElement>(null);
  const dateRecovery = useRef<HTMLButtonElement>(null);
  const focusDate = useRef<{
    fromRoute: string;
    fromRead: string;
    target: string;
    kind: 'axis' | 'specified';
    arrived?: { route: string; read: string };
  } | undefined>(undefined);
  const [draft, setDraft] = useState<QuotaDraft>();
  const pending = useRef<
    | { id: string; day: string; selection: string; record?: string; action: Action; draft: QuotaDraft }
    | undefined
  >(undefined);
  const [notice, setNotice] = useState('');
  const current = read?.key === key ? read : undefined;
  const error = current && 'message' in current ? current.message : '';
  const view = current && 'value' in current ? current.value : undefined;
  const canChooseDate = () => Boolean(view || error) &&
    window.location.pathname === location.pathname && window.location.search === location.search;
  const editor = useQuotaEditReturn(!!view, edit, setEdit);
  useQuotaLinkReturn(!!view && !edit);
  usePageTitle(view?.name ?? '部门编制');
  const patchedParams = (values: Record<string, string>) => {
    const next = new URLSearchParams(window.location.search);
    for (const [k, v] of Object.entries(values)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    return next;
  };
  const patch = (values: Record<string, string>) => setParams(patchedParams(values));
  useLayoutEffect(() => {
    const abort = new AbortController(),
      same = sessionGuard();
    // Returning to an earlier address still requires a fresh read of that record.
    setRead(undefined);
    setEdit(undefined);
    setDraft(undefined);
    setMenu(null);
    readDepartment(id, day, version, abort.signal, record || undefined)
      .then((value) => {
        if (!abort.signal.aborted && same()) {
          const attempt = pending.current;
          pending.current = undefined;
          if (
            attempt &&
            attempt.id === id &&
            attempt.day === day &&
            attempt.selection === record &&
            value.actions?.includes(attempt.action) &&
            value.recordId === attempt.record
          ) {
            setDraft(permittedQuotaDraft(attempt.draft, attempt.action, value));
            setEdit(attempt.action);
          }
          setRead({ key, value });
        }
      })
      .catch((e) => {
        if (!abort.signal.aborted && same()) {
          if (e instanceof ApiError && [401, 403, 404].includes(e.status)) pending.current = undefined;
          setRead({ key, message: e.message });
        }
      });
    return () => abort.abort();
  }, [key]);
  useLayoutEffect(() => {
    const focus = focusDate.current;
    if (!focus || (!focus.arrived && focus.fromRoute === location.key && focus.fromRead === key)) return;
    const address = location.pathname + location.search;
    if (focus.target !== address || address !== window.location.pathname + window.location.search ||
        (focus.arrived && (focus.arrived.route !== location.key || focus.arrived.read !== key))) {
      focusDate.current = undefined;
      return;
    }
    focus.arrived ??= { route: location.key, read: key };
    if (!view && !error) return;
    focusDate.current = undefined;
    const active = document.activeElement;
    if (active && active !== document.body && !active.matches('[data-page-scroll]')) return;
    const controls = dateControls.current;
    const axis = focus.kind === 'axis' ? controls?.querySelector<HTMLElement>('[aria-current="date"]') : undefined;
    const trigger = controls?.querySelector<HTMLElement>('button[aria-expanded]:not([aria-haspopup])');
    (axis ?? trigger ?? dateRecovery.current)?.focus({ preventScroll: true });
  }, [key, location.key, location.pathname, location.search, view, error]);
  useEffect(() => {
    const clear = () => {
      pending.current = undefined;
      focusDate.current = undefined;
      setDraft(undefined);
      setEdit(undefined);
      setRead(undefined);
    };
    window.addEventListener('chnhcm-session-invalidated', clear);
    return () => window.removeEventListener('chnhcm-session-invalidated', clear);
  }, []);
  const back = new URLSearchParams(params);
  for (const k of ['at', 'sourceVersion', 'selectedRecordId', 'tab', ...logKeys]) back.delete(k);
  const selected = view?.selectionMissing ? undefined : view;
  const snapshot = !version && !!selected;
  function chooseDay(date: string, fromAxis: boolean, selectedRecordId = '') {
    if (!canChooseDate()) return false;
    if (date === view?.businessAt && selectedRecordId === record) return true;
    if (date === day && selectedRecordId === record) {
      retryDateRead();
      return true;
    }
    changeDateParams({ at: date, selectedRecordId, tab: '', logReturn: '' }, fromAxis ? 'axis' : 'specified');
    return true;
  }
  function changeDateParams(values: Record<string, string>, kind: 'axis' | 'specified') {
    const next = patchedParams(values);
    const search = next.size ? '?' + next : '';
    focusDate.current = { fromRoute: location.key, fromRead: key, target: location.pathname + search, kind };
    // The data route above the nested Routes can commit this navigation synchronously.
    navigateDateSearch(search);
  }
  function retryDateRead() {
    if (!canChooseDate()) return;
    focusDate.current = {
      fromRoute: location.key, fromRead: key, target: location.pathname + location.search, kind: 'specified',
    };
    setReload((n) => n + 1);
  }
  const finish = (result: Result, date: string) => {
    setNotice(quotaSavedNotice(result));
    setEdit(undefined);
    setReload((n) => n + 1);
    patch({ at: date, tab: '', sourceVersion: '', selectedRecordId: '' });
  };
  if (edit && edit !== 'group' && view && selected)
    return (
      <QuotaEditor
        view={{ ...view, targetKind: 'department' }}
        record={selected}
        session={session}
        action={edit}
        close={editor.cancel}
        draft={draft}
        reread={(input, denied) => {
          pending.current = {
            id,
            day,
            selection: record,
            record: selected.recordId,
            action: edit,
            draft: input,
          };
          setRead(undefined);
          setDraft(undefined);
          setEdit(undefined);
          setReload((n) => n + 1);
          setNotice(denied ? '权限已变化，已重新读取可见资料。' : '已重读记录，请核对输入。');
        }}
        done={(r: Result, date: string) => {
          setEdit(undefined);
          setReload((n) => n + 1);
          setDraft(undefined);
          setNotice(quotaSavedNotice(r));
          patch({
            at: date,
            tab: '',
            sourceVersion: r.originalSourceVersion ?? (r.replayed ? (r.sourceVersion ?? '') : ''),
            selectedRecordId: r.selectedRecordId ?? '',
          });
        }}
      />
    );
  if (edit === 'group' && view)
    return <AllocationEditor view={view} session={session} close={editor.cancel} done={finish} />;
  const log = params.get('tab') === 'history' && view?.historyReadFields;
  const returnLog = logReturnHref(params.get('logReturn'), quotaPath + '/departments/' + id);
  type Operation = keyof typeof departmentRecordLabels | 'group';
  const operations: Operation[] = [];
  if (snapshot && (view?.canSetTotal || view?.members.some((m) => m.canAllocate))) operations.push('group');
  if (snapshot && record && selected?.recordId === record) {
    for (const op of view?.actions ?? [])
      if (op === 'redate' || op === 'correct' || op === 'delete') operations.push(op);
  }
  const label = (op: Operation) => (op === 'group' ? '调整编制' : departmentRecordLabels[op]);
  return (
    <RecordPage
      identity={view?.name ?? '部门编制'}
      navigation={
        <Button size="small" component={Link} data-quota-fallback state={{ quotaReturnLink: id }} to={quotaPath + '?' + back}>
          返回列表
        </Button>
      }
      actions={
        !log &&
        !version &&
        operations.length > 0 && (
          <>
            <Button size="small" data-quota-action="primary" variant="contained" onClick={() => editor.open(operations[0])}>
              {label(operations[0])}
            </Button>
            {operations.length > 1 && (
              <Button size="small" data-quota-action="menu" aria-haspopup="menu" onClick={(e) => setMenu(e.currentTarget)}>
                更多操作
              </Button>
            )}
            <Menu anchorEl={menu} open={!!menu} onClose={() => setMenu(null)}>
              {operations.slice(1).map((op) => (
                <MenuItem
                  key={op}
                  onClick={() => {
                    setMenu(null);
                    editor.open(op, true);
                  }}
                >
                  {label(op)}
                </MenuItem>
              ))}
            </Menu>
          </>
        )
      }
      bodyLabel="部门编制资料"
      ready={!!view || !!error}
      notices={
        <>
          {version && (
            <HistoryNotice
              onReturn={() => patch({ sourceVersion: '', selectedRecordId: record, tab: 'basic', logReturn: '' })}
            />
          )}
          {returnLog && (
            <Box>
              <Button component={Link} to={returnLog}>
                返回变更日志
              </Button>
            </Box>
          )}
        </>
      }
    >
      {notice && <Alert onClose={() => setNotice('')}>{notice}</Alert>}
      {view && record && !selected && (
        <Alert
          severity="warning"
          action={<Button ref={dateRecovery} onClick={() => {
            if (canChooseDate()) changeDateParams({ selectedRecordId: '' }, 'specified');
          }}>返回按日统计</Button>}
        >
          {missingQuotaRecord}
        </Alert>
      )}
      {error && (
        <>
          <Alert severity="error" action={<Button ref={dateRecovery} onClick={retryDateRead}>重试</Button>}>{error}</Alert>
          {!version && <DepartmentDates day={day} canChoose={canChooseDate} choose={chooseDay} />}
        </>
      )}
      {!error && !view && <Typography role="status">正在读取…</Typography>}
      {view && selected && (
        <ObjectDetailSheet
          identity={<ObjectDetailIdentity icon={<Business />} title={view.name} summary="部门编制" />}
          tabs={
            view.historyReadFields && (
              <Tabs
                aria-label="部门编制详情页签"
                value={log ? 'history' : 'basic'}
                variant="scrollable"
                allowScrollButtonsMobile
                onChange={(_, v) => patch({ tab: v })}
              >
                <Tab id="allocation-basic-tab" aria-controls="allocation-basic-panel" value="basic" label="部门分配" />
                <Tab id="allocation-history-tab" aria-controls="allocation-history-panel" value="history" label="变更日志" />
              </Tabs>
            )
          }
          timeline={!version && !log && (
            <Box ref={dateControls}>
              <DepartmentDates day={view.businessAt} dates={view.allocationDates} canChoose={canChooseDate} choose={chooseDay} />
            </Box>
          )}
        >
          <ObjectViewPanels prefix="allocation" values={view.historyReadFields ? ['basic', 'history'] : ['basic']} selected={log ? 'history' : 'basic'}>
            {log ? (
              <StaffingChangeLog
                kind="staffingquota"
                quotaTarget="department"
                id={view.quotaId!}
                onReadFields={(fields) => {
                  if (
                    fields.length !== view.historyReadFields?.length ||
                    fields.some((f) => !view.historyReadFields?.includes(f))
                  ) {
                    setRead(undefined);
                    setReload((n) => n + 1);
                  }
                }}
                onDenied={() => {
                  setRead(undefined);
                  setReload((n) => n + 1);
                }}
              />
            ) : (
              <>
                <ObjectDetailSection title="部门额度">
                  {view.scope === 'complete' && (
                    <ObjectDetailField label="部门总额">
                      {quotaLabel(selected, 'department')}
                    </ObjectDetailField>
                  )}
                  {snapshot && (
                    <ObjectDetailField
                      label={quotaTotals[view.scope]}
                    >
                      {view.total ?? '受限'}
                    </ObjectDetailField>
                  )}
                  {snapshot && view.unsetCount !== undefined && (
                    <ObjectDetailField label="未核编岗位数">{view.unsetCount}</ObjectDetailField>
                  )}
                  {snapshot && view.remaining !== undefined && (
                    <ObjectDetailField label="待分配">{view.remaining}</ObjectDetailField>
                  )}
                  {selected.effectiveDate && (
                    <ObjectDetailField label="总额适用期间">{period(selected)}</ObjectDetailField>
                  )}
                  {selected.reason && (
                    <ObjectDetailField label="调整原因">{selected.reason}</ObjectDetailField>
                  )}
                  {selected.operator && (
                    <ObjectDetailField label="操作者">{selected.operator}</ObjectDetailField>
                  )}
                  {selected.recordedAt && (
                    <ObjectDetailField label="操作时间">
                      <time dateTime={selected.recordedAt}>{recordedTime(selected.recordedAt)}</time>
                    </ObjectDetailField>
                  )}
                </ObjectDetailSection>
                {snapshot && (
                  <ObjectDetailSection title="直属启用岗位">
                    {view.members.length === 0 ? (
                      <Typography>当日没有可见的启用岗位</Typography>
                    ) : (
                      view.members.map((m) => {
                        const parent = new URLSearchParams(params);
                        parent.set('at', view.businessAt);
                        const dest = new URLSearchParams({ back: location.pathname + '?' + parent });
                        if (m.recordId) dest.set('selectedRecordId', m.recordId);
                        const name = m.name ?? m.code ?? '岗位';
                        return (
                          <ObjectDetailField key={m.positionId} label={
                            <Link data-quota-return={m.positionId} onClick={rememberQuotaLink} to={positionQuotaPath(m.positionId, dest)}>{name}</Link>
                          }>
                            {quotaLabel(m)}
                          </ObjectDetailField>
                        );
                      })
                    )}
                  </ObjectDetailSection>
                )}
              </>
            )}
          </ObjectViewPanels>
        </ObjectDetailSheet>
      )}
    </RecordPage>
  );
}
