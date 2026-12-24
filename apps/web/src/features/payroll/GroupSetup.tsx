import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import {
  recordedTime,
  EffectiveDates,
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  RecordPage,
  UnsavedChangesDialog,
} from '@chnhcm/ui';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { OriginalExclusions, useCalendarExclusions } from './CalendarExclusions';
import { CalendarReceipts } from './CalendarReceipts';
import { MembershipVisit, membershipNames, validMembershipID, type MembershipFlow } from './MembershipReceipts';
import { interruptedRead, usePayrollRequests } from './usePayrollRequests';
import { usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import {
  AssignmentPicker,
  CalendarFields,
  GroupFields,
  MembershipFields,
  eligibilityName,
  type GroupInput,
  type CalendarInput,
  type MembershipInput,
} from './GroupFields';

export const setupItems = [
  { path: '/payroll/config/groups', label: '核算基础' },
  { path: '/payroll/config/calendars', label: '工资日历' },
  { path: '/payroll/config/memberships', label: '计薪归属' },
];
type Draft =
  | { kind: 'group'; input: GroupInput }
  | { kind: 'calendar'; input: CalendarInput }
  | { kind: 'member'; input: MembershipInput };
// Optional empty fields and the displayed default eligibility have the same form value.
function draftValues(draft?: Draft) {
  return JSON.stringify(draft, (key, value) =>
    value === '' || (key === 'eligibility' && value === (draft?.kind === 'group' ? 'REGULAR' : 'INHERIT'))
      ? undefined : value);
}
type Group = Models['PayrollGroup'];
type Membership = Models['PayrollSetup']['memberships'][number];

function membershipShares(member?: Membership): MembershipInput['shares'] {
  return member?.shares.map(({ groupId, percent, eligibility }) => ({
    groupId, percent, eligibility: eligibility || 'INHERIT',
  })) || [{ groupId: '', percent: '100', eligibility: 'INHERIT' }];
}

// Compare the form's effective values with the supplied same-day row.
// A blank basis in this form carries its displayed original. Changes to
// another date or to eligibility are independent submissions.
function matchesMember(input: MembershipInput, member?: Membership) {
  if (!member || input.from !== member.from || (input.basis && input.basis !== member.basis)) return false;
  const rows = membershipShares(member);
  if (new Set(input.shares.map(s => s.groupId)).size !== input.shares.length ||
      new Set(rows.map(s => s.groupId)).size !== rows.length) return false;
  return input.shares.length === rows.length && rows.every(old => input.shares.some(next =>
    next.groupId === old.groupId && Number(next.percent) === Number(old.percent) &&
    (next.eligibility || 'INHERIT') === old.eligibility));
}

function firstPer<T>(rows: T[], key: (v: T) => string | undefined) {
  const seen = new Set<string | undefined>();
  return rows.filter((row) => {
    const id = key(row);
    if (seen.has(id)) return false;
    seen.add(id);
    return true;
  });
}

export function GroupSetup({ session }: { session: Models['Principal'] }) {
  const location = useLocation();
  const assignment = new URLSearchParams(location.search).get('assignment');
  if (location.pathname === setupItems[2].path && assignment) {
    return <MembershipVisit session={session} assignment={assignment}
      key={JSON.stringify([session.instanceId, session.subjectId, location.key, assignment])}>
      {flow => <SetupEditor session={session} flow={flow} />}
    </MembershipVisit>;
  }
  return <SetupEditor session={session} />;
}

function SetupEditor({ session, flow }: { session: Models['Principal']; flow?: MembershipFlow }) {
  const location = useLocation(),
    navigate = useNavigate(),
    [params, setParams] = useSearchParams();
  const index = setupItems.findIndex((item) => item.path === location.pathname),
    title = setupItems[index].label;
  usePageTitle(title);
  const assignment = params.get('assignment') || '';
  const setup = useRead(
    JSON.stringify([location.pathname, assignment]),
    () =>
      api
        .GET('/api/v1/payroll/setup', { params: { query: { assignmentId: assignment || undefined } } })
        .then(unwrap),
    'fresh',
  );
  const data = setup.data;
  const setupError = useRef<HTMLDivElement>(null);
  const recovering = useRef(false);
  const saveError = useRef<HTMLDivElement>(null);
  const validationTarget = useRef<string | undefined>(undefined);
  const [selected, setSelected] = useState(''),
    [day, setDay] = useState('');
  const [draft, setDraft] = useState<Draft>(),
    [busy, setBusy] = useState(false);
  const baseline = useRef<Draft | undefined>(undefined);
  const membershipSource = useRef<Membership | undefined>(undefined);
  const [error, setError] = useState(''),
    [notice, setNotice] = useState('');
  const [searchDay, setSearchDay] = useState(
    params.get('businessAt') ||
      new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date()),
  );
  const head = useRef<HTMLHeadingElement>(null),
    submitted = useRef(false),
    requestKey = useRef(''),
    trigger = useRef(''),
    returnFocus = useRef(false);
  const receipts = usePayrollRequests(session, 'calendar');
  const [uncertain, setUncertain] = useState<{ key: string; input: CalendarInput }>();
  const [original, setOriginal] = useState('');
  const [checkedDeletion, setCheckedDeletion] = useState('');
  const writeGeneration = useRef(0);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  // A late membership result belongs to the original visit. Retain its
  // number only and let the operator check current rights explicitly.
  const sending = useRef(false);
  useLayoutEffect(() => {
    const expired = () => {
      if (!flow || !sending.current) return;
      writeGeneration.current++;
      sending.current = false;
      flow.review();
    };
    const hidden = () => { if (document.visibilityState !== 'visible') expired(); };
    const restored = (event: PageTransitionEvent) => { if (event.persisted) expired(); };
    window.addEventListener('pageshow', restored);
    window.addEventListener('blur', expired);
    window.addEventListener('pagehide', expired);
    document.addEventListener('visibilitychange', hidden);
    return () => {
      writeGeneration.current++;
      window.removeEventListener('pageshow', restored);
      window.removeEventListener('blur', expired);
      window.removeEventListener('pagehide', expired);
      document.removeEventListener('visibilitychange', hidden);
    };
  }, [assignment, location.key]);
  const reset = () => {
    validationTarget.current = undefined;
    setDraft(undefined);
    baseline.current = undefined;
    setError('');
  };
  const back = () => {
    returnFocus.current = !location.state?.payrollReturn;
    reset();
    submitted.current = true;
    if (location.state?.payrollReturn) navigate(-1);
  };
  const exit = useDraftExit(busy || !!draft && draftValues(draft) !== draftValues(baseline.current),
    () => submitted.current, reset);
  const begin = (v: Draft, id: string) => {
    baseline.current = v;
    setDraft(v);
    setError('');
    setNotice('');
    submitted.current = false;
    requestKey.current = crypto.randomUUID();
    trigger.current = id;
  };
  const edit = (v: Draft) => {
    setDraft(v);
    requestKey.current = crypto.randomUUID();
  };
  useEffect(() => {
    if (draft) return;
    if (returnFocus.current) {
      returnFocus.current = false;
      const active = document.activeElement;
      if (active && active !== document.body && !active.closest('[role="dialog"]')) return;
      (document.getElementById(trigger.current) || head.current)?.focus();
    } else if (notice) head.current?.focus();
  }, [draft, notice]);
  useEffect(() => {
    if (setup.error) {
      recovering.current = true;
      setupError.current?.focus();
    } else if (data && error && validationTarget.current !== undefined) {
      // The form remounts only after the current scope has been read again.
      const field = document.getElementById(validationTarget.current);
      validationTarget.current = undefined;
      recovering.current = false;
      field?.focus();
      if (!field || document.activeElement !== field) saveError.current?.focus();
    } else if (data && recovering.current) {
      recovering.current = false;
      // A located receipt has its own destination in the change log.
      if (!original) head.current?.focus();
    }
  }, [setup.error, data, original, error]);
  useEffect(() => {
    if (setup.status === 403 || setup.status === 404) {
      writeGeneration.current++;
      reset();
      setSelected('');
      setNotice('');
      setUncertain(undefined);
      setOriginal('');
    }
  }, [setup.status]);
  useLayoutEffect(() => {
    if (!data || index !== 1) return;
    const groupId = uncertain?.input.groupId || (draft?.kind === 'calendar' && draft.input.groupId);
    if (groupId && !data.calendarGroups.includes(groupId)) {
      writeGeneration.current++;
      reset();
      setUncertain(undefined);
      setSelected('');
      setNotice('');
      setError('当前不能办理这份日历，请重新选择。');
    }
  }, [data, index, uncertain, draft]);
  const groupRecords = firstPer(data?.groups || [], (g) => g.id + '/' + g.from).filter((g) => !g.delete);
  const groups = firstPer(groupRecords, (g) => g.id);
  const groupDates = groupRecords
    .filter((g) => g.id === selected)
    .sort((a, b) => a.from.localeCompare(b.from));
  const group = groupDates.find((g) => g.from === day) || groupDates.at(-1);
  const calendarHeads = firstPer(data?.calendars || [], (v) => v.id);
  const calendars = calendarHeads.filter((c) => !c.deleted);
  const cal = calendars.find((c) => c.id === selected);
  const pendingDelete = cal && receipts.pending.find(key => receipts.deletions.get(key) === cal.revision);
  const calendarDraft = draft?.kind === 'calendar' ? draft.input : undefined;
  const exclusions = useCalendarExclusions(calendarDraft);
  useLayoutEffect(() => {
    if (exclusions.read.status === 403) setup.invalidate();
  }, [exclusions.read.status, setup.invalidate]);
  useLayoutEffect(() => {
    if (!calendarDraft || !exclusions.hidden) return;
    // Invalidate a write even while it is in flight. Its request locator
    // survives, but a late failure must never reattach the hidden payload.
    writeGeneration.current++;
    setUncertain(undefined);
    edit({ kind: 'calendar', input: { ...calendarDraft, excludedElements: exclusions.restored } });
    setNotice('已恢复不可见项目的原排除选择，其他修改仍保留。' +
      (busy || uncertain ? '请退出编辑后按原请求号查回办理结果。' : ''));
  }, [calendarDraft, exclusions.hidden, exclusions.restored, busy, uncertain]);
  const calendarSource = calendarDraft && calendarHeads.find(c =>
    c.groupId === calendarDraft.groupId && c.month === calendarDraft.month);
  const staleCalendar = !!(calendarDraft && data && calendarSource?.revision !== calendarDraft.expectedVersion);
  const unchangedMember = draft?.kind === 'member' && (
    matchesMember(draft.input, data?.memberships.find(m => m.from === draft.input.from)) ||
    !!flow?.requests.pending.length && draftValues(draft) === draftValues(baseline.current));
  const blocked = !!uncertain || staleCalendar || exclusions.blocked || unchangedMember;
  const reloadCalendar = () => exit.request(() => {
    reset();
    setSelected(calendarSource?.id ?? '');
    setNotice('请核对最新日历后重新办理。');
    setup.invalidate();
  });
  useLayoutEffect(() => {
    if (!original || !data || draft) return;
    const row = document.getElementById('calendar-' + original) as HTMLDetailsElement | null;
    if (row) {
      const log = row.parentElement?.closest('details');
      if (log) log.open = true;
      row.open = true;
      row.querySelector('summary')?.focus();
    } else setError('原日历修订暂不可读。');
    setOriginal('');
  }, [original, data, draft]);
  const members = firstPer(data?.memberships || [], (m) => m.from).sort((a, b) =>
    a.from.localeCompare(b.from),
  );
  const member = members.find((m) => m.from === day) || members.at(-1);
  const memberAt = (date: string) => members.filter((m) => m.from <= date).at(-1);
  const groupInput = (g: Group): GroupInput => ({
    id: g.id,
    from: g.from,
    name: g.name,
    code: g.code,
    employerId: g.employerId,
    definitionId: g.definitionId,
    eligibility: g.eligibility,
    basis: g.basis,
    payDay: g.payDay,
    bu: g.bu,
    location: g.location,
    expectedVersion: data?.groups.find((r) => r.id === g.id)?.revision,
  });
  const calendarInput = (): CalendarInput => ({
    groupId: cal?.groupId || '',
    month: cal?.month || '',
    payDate: cal?.payDate || '',
    adjustment: cal?.adjustment,
    expectedVersion: cal?.revision,
  });
  const open = (type: 'new' | 'edit' | 'add') => {
    if (!data || busy || uncertain) return;
    if (index === 0)
      begin(
        {
          kind: 'group',
          input:
            type !== 'new' && group
              ? groupInput(group)
              : {
                  from: data.defaultEffectiveDate,
                  code: '',
                  name: '',
                  employerId: '',
                  basis: 'CALENDAR',
                  payDay: 10,
                },
        },
        type,
      );
    if (index === 1)
      begin(
        {
          kind: 'calendar',
          input: type === 'new' ? { groupId: '', month: '', payDate: '' } : calendarInput(),
        },
        type,
      );
    if (index === 2) {
      const from = type === 'edit' && member ? member.from : searchDay || data.assignmentFrom || '';
      membershipSource.current = memberAt(from);
      begin(
        {
          kind: 'member',
          input: {
            expectedVersion: data.memberships[0]?.revision,
            correct: type === 'edit' || undefined,
            from,
            basis: type === 'edit' && member ? member.basis : '',
            shares: membershipShares(membershipSource.current),
          },
        },
        type,
      );
    }
  };
  const updateMembership = (input: MembershipInput) => {
    if (draft?.kind !== 'member') return;
    const old = draft.input;
    if (input.from !== old.from && input.from) {
      const previous = membershipSource.current, effective = memberAt(input.from);
      if (previous?.revision !== effective?.revision) {
        if (JSON.stringify(old.shares) === JSON.stringify(membershipShares(previous))) {
          input = { ...input, shares: membershipShares(effective) };
        }
        if (trigger.current === 'edit' && old.basis === previous?.basis) {
          input = { ...input, basis: effective?.basis || '' };
        }
        membershipSource.current = effective;
      }
    }
    edit({ kind: 'member', input });
  };
  const save = async (v: Draft, key: string) => {
    if (busy || sending.current) return;
    let guard: ReturnType<typeof sessionGuard>;
    try {
      guard = sessionGuard();
    } catch {
      setError('未提交。请检查浏览器存储。');
      return;
    }
    const same = () => {
      try { return guard(); } catch { return false; }
    };
    if (v.kind === 'member') {
      if (unchangedMember) return;
      if (!flow || !flow.requests.saveLocator(key)) {
        setError('未提交。无法保存归组申请号，请检查浏览器存储。');
        return;
      }
      sending.current = true;
    }
    if (v.kind === 'calendar' && !receipts.saveLocator(key, v.input.delete ? v.input.expectedVersion : undefined)) {
      setError('未提交。请先查回待确认的请求，或检查浏览器存储。');
      return;
    }
    const params = { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': key } };
    submitted.current = false;
    const attempt = ++writeGeneration.current;
    const retry = uncertain?.key === key || receipts.pending.includes(key);
    setBusy(true);
    setError('');
    try {
      let id = '',
        from = '';
      if (v.kind === 'group') {
        const r = unwrap(await api.POST('/api/v1/payroll/groups', { params, body: v.input }));
        id = r.id || '';
        from = r.from;
      }
      if (v.kind === 'calendar') {
        const r = unwrap(await api.POST('/api/v1/payroll/member-calendars', { params, body: v.input }));
        if (!alive.current || !same() || attempt !== writeGeneration.current) return;
        receipts.clearLocator(key);
        setUncertain(undefined);
        if (r.unchanged) {
          baseline.current = v;
          setNotice('未检测到变更');
          return;
        }
        id = r.id;
      }
      if (v.kind === 'member') {
        const r = unwrap(
          await api.POST('/api/v1/payroll/assignments/{assignmentId}/membership', {
            params: { ...params, path: { assignmentId: assignment } },
            body: v.input,
          }),
        );
        if (!alive.current || attempt !== writeGeneration.current || !flow) return;
        if (!same() || !data || r.assignmentId !== assignment || !validMembershipID(r.revision) ||
            data.memberships.some(row => row.revision === r.revision) || !matchesMember(v.input, r)) {
          flow.review();
          return;
        }
        flow.requests.clearLocator(key);
        submitted.current = true;
        reset();
        if (location.state?.payrollReturn) navigate(-1);
        else flow.review({ request: key, member: r, names: membershipNames(data, r) });
        return;
      }
      if (!alive.current || !same()) return;
      submitted.current = true;
      reset();
      setSelected(id);
      setDay(from);
      setNotice(v.kind === 'calendar' ? '已保存，日历请求号 ' + key : '已保存');
      setup.invalidate();
      if (location.state?.payrollReturn) navigate(-1);
    } catch (e) {
      if (!alive.current || attempt !== writeGeneration.current) return;
      if (!same()) {
        if (v.kind === 'member') flow?.review();
        return;
      }
      if (v.kind === 'calendar') {
        if (!(e instanceof ApiError) || e.status < 400 || e.status >= 500 || e.status === 408) {
          setUncertain({ key, input: v.input });
          setError('日历办理结果待确认，请先按原请求号查回。');
          return;
        }
        // A refusal on a retry cannot disprove a prior commit whose response was lost.
        if (!retry) receipts.clearLocator(key);
        setUncertain(undefined);
        setCheckedDeletion('');
        if (e.status === 422) validationTarget.current = e.field ?? '';
        setError(message(e));
        setup.invalidate();
        exclusions.read.invalidate();
        return;
      }
      if (v.kind === 'member' && flow) {
        if (!(e instanceof ApiError) || ![400, 401, 403, 404, 409, 422].includes(e.status)) {
          flow.review();
          return;
        }
        flow.requests.clearLocator(key);
        requestKey.current = crypto.randomUUID();
      }
      setError(message(e));
      if (e instanceof ApiError) {
        if (e.status === 403 || e.status === 404) {
          reset();
          setup.invalidate();
        }
        if (e.field) requestAnimationFrame(() => document.getElementById(e.field!)?.focus());
      }
    } finally {
      sending.current = false;
      if (alive.current && same()) setBusy(false);
    }
  };
  const audit = (revision: string) => {
    const change = data?.changes.find((c) => c.revision === revision);
    return change ? ' · ' + change.operator + ' · ' + recordedTime(change.recordedAt) : '';
  };
  const existing =
    index === 0
      ? !!group && data?.editableGroups.includes(group.id!)
      : index === 1
        ? !!cal && data?.calendarGroups.includes(cal.groupId)
        : !!member;
  const canCreate =
    index === 0 ? data?.canCreateGroup : index === 1 ? !!data?.calendarGroups.length : !!assignment;
  return (
    <RecordPage
      identity={
        <Typography ref={head} tabIndex={-1} component="h1" className="record-control-name">
          {title}
        </Typography>
      }
      bodyLabel={title + '正文'}
      ready={!!data}
      busy={busy}
      actions={
        data &&
        (draft ? (
          <>
            <Button key="save" variant="contained" type="submit" form="payroll-setup-editor" disabled={busy || blocked}>
              保存
            </Button>
            <Button disabled={busy} onClick={() => exit.request(() => { setUncertain(undefined); back(); })}>
              取消编辑
            </Button>
          </>
        ) : (
          <>
            {index === 0 && data.manageDefinitions && (
              <Button component={Link} to="/payroll/config/groups/definitions">
                工资定义
              </Button>
            )}
            {canCreate && !uncertain && (
              <Button disabled={busy} key="new" id="new" variant="contained" onClick={() => open('new')}>
                {index === 0 ? '新建薪资组' : index === 1 ? '新建日历' : member ? '新增归组' : '登记归组'}
              </Button>
            )}
            {existing && !uncertain && (
              <Button disabled={busy} id="edit" onClick={() => open('edit')}>
                更正
              </Button>
            )}
            {existing && group && index === 0 && (
              <Button disabled={busy} id="add" onClick={() => open('add')}>
                新增生效记录
              </Button>
            )}
            {existing && index !== 2 && !uncertain && !(index === 1 && pendingDelete) && (
              <Button disabled={busy}
                onClick={() => {
                  if (index === 0 && group)
                    void save(
                      { kind: 'group', input: { ...groupInput(group), delete: true } },
                      crypto.randomUUID(),
                    );
                  if (index === 1 && cal)
                    void save(
                      { kind: 'calendar', input: { ...calendarInput(), delete: true } },
                      crypto.randomUUID(),
                    );
                }}
              >
                删除记录
              </Button>
            )}
          </>
        ))
      }
      navigation={!draft && location.state?.payrollReturn && <Button onClick={back}>返回原任职</Button>}
    >
      <Stack spacing={2} sx={{ p: 2, maxWidth: 1260, mx: 'auto' }}>
        {setup.error && <Alert ref={setupError} tabIndex={-1} severity="error">
          {title}读取失败。{setup.error}
          {interruptedRead(setup) && <Button onClick={setup.invalidate}>重新读取</Button>}
        </Alert>}
        {data && error && <Alert ref={saveError} tabIndex={-1} severity="error">{error}</Alert>}
        {data && notice && <Typography role="status">{notice}</Typography>}
        {flow && !draft && <Button onClick={() => flow.review()}>按申请号查回归组</Button>}
        {index === 1 && data && (!draft || !!uncertain) && <>
          <CalendarReceipts requests={receipts} busy={busy} active={uncertain?.key}
            missed={key => {
              setError('该请求暂时无法查回。请核对日历权限和请求号。');
              setCheckedDeletion(key);
              setup.invalidate();
              exclusions.read.invalidate();
            }} received={(key, change) => {
            if (busy || uncertain && key !== uncertain.key) return;
            receipts.clearLocator(key);
            setCheckedDeletion('');
            setUncertain(undefined);
            submitted.current = true;
            reset();
            setNotice('已查回日历请求 ' + key);
            setSelected(change.target);
            setOriginal(change.revision);
            setup.invalidate();
          }} />
          {uncertain && <>
            <Button disabled={busy || exclusions.blocked || staleCalendar || !!uncertain.input.delete && checkedDeletion !== uncertain.key}
              onClick={() => void save({ kind: 'calendar', input: uncertain.input }, uncertain.key)}>按原请求重试</Button>
            {uncertain.input.delete && <Button disabled={busy} onClick={() => {
              setUncertain(undefined);
              setError('');
              setup.invalidate();
            }}>保留请求号并重新核对</Button>}
          </>}
          {!uncertain && existing && pendingDelete && checkedDeletion === pendingDelete &&
            <Button disabled={busy} onClick={() => void save(
              { kind: 'calendar', input: { ...calendarInput(), delete: true } }, pendingDelete,
            )}>按原请求重试删除</Button>}
        </>}
        {data && (
          <ObjectForm>
            {draft ? (
              <form
                id="payroll-setup-editor"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!blocked) void save(draft, requestKey.current);
                }}
              >
                {draft.kind === 'group' && (
                  <GroupFields
                    definitions={data.definitions}
                    choices={data.eligibilityChoices}
                    value={draft.input}
                    csrf={session.csrf}
                    update={(input) => edit({ kind: 'group', input })}
                  />
                )}
                {draft.kind === 'calendar' && (
                  <fieldset disabled={busy || !!uncertain} style={{ border: 0, margin: 0, padding: 0, minWidth: 0 }}>
                  {(staleCalendar || exclusions.stale) && <Alert severity="warning">
                    日历已变化，不能保存旧版。<Button onClick={reloadCalendar}>重新读取整份日历</Button>
                  </Alert>}
                  <CalendarFields
                    exclusions={exclusions}
                    editing={trigger.current === 'edit'}
                    value={draft.input}
                    groups={groups.filter((g) => data.calendarGroups.includes(g.id!))}
                    update={(input) => {
                      const switched = input.groupId !== draft.input.groupId || input.month !== draft.input.month;
                      const previous = calendarHeads.find(
                        (c) => c.groupId === input.groupId && c.month === input.month,
                      );
                      if (!switched) {
                        edit({ kind: 'calendar', input: { ...input, expectedVersion: draft.input.expectedVersion } });
                        return;
                      }
                      const changeTarget = () => edit({
                        kind: 'calendar',
                        input: {
                          groupId: input.groupId, month: input.month, payDate: '',
                          expectedVersion: previous?.deleted ? previous.revision : undefined,
                        },
                      });
                      if (input.payDate || input.adjustment || input.excludedElements) exit.request(changeTarget);
                      else changeTarget();
                    }}
                  />
                  </fieldset>
                )}
                {draft.kind === 'member' && (
                  <fieldset disabled={busy} style={{ border: 0, margin: 0, padding: 0, minWidth: 0 }}>
                  <MembershipFields
                    choices={data.eligibilityChoices}
                    prior={memberAt(draft.input.from)}
                    value={draft.input}
                    groups={groups}
                    update={updateMembership}
                  />
                  </fieldset>
                )}
              </form>
            ) : (
              <>
                {index === 0 && (
                  <ObjectDetailSection title="薪资组">
                    {groups.map((g) => (
                      <Button
                        key={g.id}
                        onClick={() => {
                          setSelected(g.id!);
                          setDay('');
                        }}
                      >
                        {g.code} · {g.name}
                      </Button>
                    ))}
                    {!groups.length && <Typography>尚无薪资组</Typography>}
                    {group && (
                      <>
                        <EffectiveDates
                          dates={groupDates.map((g) => g.from)}
                          selected={group.from}
                          onSelect={setDay}
                        />
                        <ObjectDetailField label="薪资责任主体">{group.employerName}</ObjectDetailField>
                        <ObjectDetailField label="部分期间折算">
                          {group.basis === 'CALENDAR' ? '自然日' : '工作日'}
                        </ObjectDetailField>
                        <ObjectDetailField label="工资定义">{group.definitionName}</ObjectDetailField>
                        <ObjectDetailField label="默认项目资格组">
                          {eligibilityName(data.eligibilityChoices, group.eligibility || 'REGULAR', group.from) || group.eligibility}
                        </ObjectDetailField>
                        <ObjectDetailField label="发薪安排">次月 {group.payDay} 日</ObjectDetailField>
                      </>
                    )}
                  </ObjectDetailSection>
                )}
                {index === 1 && (
                  <ObjectDetailSection title="已发布日历">
                    {calendars.map((c) => (
                      <Button key={c.id} disabled={busy || !!uncertain} onClick={() => setSelected(c.id)}>
                        {groups.find((g) => g.id === c.groupId)?.name} · {c.month}
                      </Button>
                    ))}
                    {!calendars.length && <Typography>尚无已发布的日历</Typography>}
                    {cal && (
                      <>
                        <ObjectDetailField label="计划支付日">{cal.payDate}</ObjectDetailField>
                        <ObjectDetailField label="完整期分母">{cal.denominator}</ObjectDetailField>
                        <OriginalExclusions ids={cal.excludedElements} />
                        <details>
                          <summary>查看计薪日期</summary>
                          {cal.days.join('、')}
                        </details>
                      </>
                    )}
                  </ObjectDetailSection>
                )}
                {index === 2 && !location.state?.payrollReturn && (
                  <AssignmentPicker
                    csrf={session.csrf}
                    day={searchDay}
                    setDay={setSearchDay}
                    select={(r) => {
                      setParams({ assignment: r.id, businessAt: searchDay });
                      setDay('');
                      setNotice('');
                    }}
                  />
                )}
                {index === 2 && assignment && (
                  <ObjectDetailSection title="本任职计薪归属">
                    {!member ? (
                      <Typography>待登记归组</Typography>
                    ) : (
                      <>
                        <EffectiveDates
                          dates={members.map((m) => m.from)}
                          selected={member.from}
                          onSelect={setDay}
                        />
                        {member.shares.map((s) => (
                          <ObjectDetailField key={s.groupId} label="薪资组与分配">
                            {data.groups.find((g) => g.revision === s.groupRevision)?.name} · {s.percent}% · {s.eligibility ? eligibilityName(data.eligibilityChoices, s.eligibility, member.from) || s.eligibility : '沿用薪资组默认'}
                          </ObjectDetailField>
                        ))}
                        <ObjectDetailField label="归组依据">{member.basis}</ObjectDetailField>
                      </>
                    )}
                  </ObjectDetailSection>
                )}
                <details>
                  <summary>变更日志</summary>
                  {index === 0
                    ? data.groups
                        .filter((g) => !selected || g.id === selected)
                        .map((g) => (
                          <p key={g.revision}>
                            {g.from} · {g.name} · {g.basis === 'CALENDAR' ? '自然日' : '工作日'} · 次月{' '}
                            {g.payDay} 日{g.delete && ' · 删除记录'} · {g.revision}
                            {audit(g.revision)}
                          </p>
                        ))
                    : index === 1
                      ? data.calendars
                          .filter((c) => !selected || c.id === selected)
                          .map((c) => (
                            <details key={c.revision} id={'calendar-' + c.revision}>
                              <summary>
                                {c.month} · {c.payDate}
                                {c.deleted && ' · 删除记录'} · 查看原件
                              </summary>
                              {c.deleted && (
                                <Button
                                  onClick={() => {
                                    const index = data.calendars.findIndex((v) => v.revision === c.revision);
                                    const original = data.calendars
                                      .slice(index + 1)
                                      .find((v) => v.id === c.id && !v.deleted);
                                    const panel =
                                      original &&
                                      (document.getElementById(
                                        'calendar-' + original.revision,
                                      ) as HTMLDetailsElement | null);
                                    if (panel) {
                                      panel.open = true;
                                      panel.querySelector('summary')?.focus();
                                    }
                                  }}
                                >
                                  查看被删原件
                                </Button>
                              )}
                              <ObjectDetailField label="薪资组">
                                {data.groups.find((g) => g.revision === c.groupRevision)?.name}
                              </ObjectDetailField>
                              <ObjectDetailField label="计划支付日">{c.payDate}</ObjectDetailField>
                              <ObjectDetailField label="完整期分母">{c.denominator}</ObjectDetailField>
                              <OriginalExclusions ids={c.excludedElements} />
                              <ObjectDetailField label="折算方式">
                                {c.basis === 'MIXED'
                                  ? '按期间折算'
                                  : c.basis === 'WEEKDAYS'
                                    ? '工作日'
                                    : '自然日'}
                              </ObjectDetailField>
                              <ObjectDetailField label="薪资组修订">{c.groupRevision}</ObjectDetailField>
                              <ObjectDetailField label="计薪日期">{c.days.join('、')}</ObjectDetailField>
                              {c.adjustment && (
                                <ObjectDetailField label="调整依据">{c.adjustment}</ObjectDetailField>
                              )}
                              <ObjectDetailField label="修订">
                                {c.revision}
                                {audit(c.revision)}
                              </ObjectDetailField>
                            </details>
                          ))
                      : data.memberships.map((m) => (
                          <p key={m.revision}>
                            {m.from} · {m.basis} · {m.revision}
                            {audit(m.revision)}
                          </p>
                        ))}
                </details>
              </>
            )}
          </ObjectForm>
        )}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} pending={busy} />
    </RecordPage>
  );
}
