import { useGroupOrigin } from './GroupSourceLinks';
import { PayrollRecordPage } from './PayrollRecordPage';
import { useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useNavigationType, useSearchParams } from 'react-router-dom';
import { Alert, Button, Stack, Typography } from '@mui/material';
import {
  ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, recordedTime,
} from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { usePageTitle } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { belongsToEnrollment, enrollmentParty, enrollmentVisit, rememberEnrollment, clearEnrollments } from './enrollmentVisit';
import { ledgerReturnIndex } from './EvidenceReturn';
import { regularMenu } from './regularMenu';
import { usePayrollRead, useRegularWorkspace } from './regularReads';
import { sourceDraft } from './sourceFields';
import { sourceLocation, waitForFocus } from './sourceLocation';
import { type Source, type SourcePage, type SourceRef, listSources, readSource, sources } from './sourceRequests';
import { SourceRecovery } from './SourceRecovery';
import { SourceEditor, type Edit } from './SourceEditor';
import { SourceValues } from './SourceValues';

const heading = (page: SourcePage) => page === 'proofs' ? '参缴证明' : page === 'openings' ? '个税期初' : regularMenu[page].label;
const actionLabel = { create: '新建', correct: '更正', delete: '删除' };
const rowKey = (source: SourceRef) => source.id + '/' + source.revision;

function recordName(page: SourcePage, source: Source) {
  const { values: v } = sourceDraft(page, source);
  const name = [v.code, v.name, v.registrationNo, v.reference, v.item, v.origin, v.eventId, v.lineId, v.personId]
    .filter(Boolean).join(' · ');
  return [name || source.id, source.from, actionLabel[source.action], recordedTime(source.recordedAt)].filter(Boolean).join(' · ');
}

type Props = { session: Models['Principal']; page: SourcePage; back?: string; ledgerAccess?: ReturnType<typeof useRegularWorkspace> };
export function SourceDesk({ session, page, back, ledgerAccess }: Props) {
  const history = useNavigate();
  const title = heading(page);
  usePageTitle(title);
  const [query, navigate] = useSearchParams();
  const groupOrigin = useGroupOrigin(session);
  const { key, state } = useLocation();
  const target = sourceLocation(query, page === 'proofs' && !back);
  const { domain, action } = sources[page];
  const entry = regularMenu[page === 'proofs' ? 'enrollments' : page === 'openings' ? 'ledgers' : page];
  const [today] = useState(() => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date()));
  const day = target.businessAt ?? today;
  const [date, setDate] = useState(day);
  const [queryText, search] = useState('');
  // Only an opaque lookup key travels with the navigation. A search may contain a name.
  const restore = page === 'enrollments' ? enrollmentVisit(session, key) : undefined;
  const parentKey = page === 'proofs' && !back ? state?.enrollmentKey : undefined;
  const origin = enrollmentVisit(session, parentKey);
  const enrollment = target.enrollment;
  // A corrected proof can adopt a newer registration. The previous
  // registration stays a return destination, never a read predicate.
  const previousKey = page === 'proofs' && !back && !enrollment ? state?.previousEnrollmentKey : undefined;
  const returnVisit = origin ?? enrollmentVisit(session, previousKey);
  const steps = returnVisit ? window.history.state?.idx - returnVisit.index : 0;
  // Earlier pages have their own opaque query keys. Keep the in-memory
  // lookup across the trip to a proof, including Back through older pages.
  const queries = useRef(restore?.queries ?? new Map<string, string>());
  const paging = useRef<{ id: string; queryText: string; date: string } | undefined>(undefined);
  const searchKey = state?.sourceQuery as string | undefined;
  const term = searchKey ? queries.current.get(searchKey) ?? '' : '';
  const ledgerKey = page === 'openings' ? state?.ledgerKey : undefined;
  const index = ledgerReturnIndex(session, ledgerKey);
  const distance = index == null ? 0 : window.history.state?.idx - index;
  const ledgerReturn = Number.isSafeInteger(distance) && distance > 0;
  const returnState = parentKey ? { enrollmentKey: parentKey, sourceQuery: searchKey }
    : previousKey ? { previousEnrollmentKey: previousKey, sourceQuery: searchKey }
    : ledgerReturn ? { ledgerKey, sourceQuery: searchKey } : searchKey ? { sourceQuery: searchKey } : undefined;
  const listState = groupOrigin ? { ...returnState, ...groupOrigin.state } : returnState;
  const [editor, setEditor] = useState<{ visit: string; edit: Edit }>();
  const edit = editor?.visit === key ? editor.edit : undefined;
  function setEdit(edit?: Edit) { setEditor(edit ? { visit: key, edit } : undefined); }
  useLayoutEffect(() => { if (editor && editor.visit !== key) setEditor(undefined); }, [key, editor]);
  const local = useRegularWorkspace(session, domain, !target.invalid && !ledgerAccess);
  const access = ledgerAccess ?? local;
  const caps = access.data?.capabilities;
  const readable = !target.invalid && caps?.[entry.capability]?.allowed === true;
  const automatic = useNavigationType() === 'PUSH' && state?.savedSource === true;
  const parentVisit = JSON.stringify([key, enrollment]);
  const party = usePayrollRead(readable && enrollment ? parentVisit : undefined,
    passive => enrollmentParty(enrollment!, passive), parentVisit, automatic);
  const missingOrigin = !!origin && (origin.enrollment?.id !== enrollment?.id || origin.enrollment?.revision !== enrollment?.revision);
  const allowed = readable && !missingOrigin && (!enrollment || !!party.data);
  const browse = { ...party.data, businessAt: day, page: target.page, history: target.history, q: term || undefined };
  const rows = useRead(allowed && !target.ref ? JSON.stringify([key, page, browse]) : undefined,
    async () => {
      const result = await listSources(page, browse);
      return enrollment ? { ...result, items: result.items.filter(row => belongsToEnrollment(row, enrollment)) } : result;
    }, 'fresh');
  const visit = JSON.stringify([key, page, target.ref]);
  const detail = usePayrollRead(allowed && target.ref ? visit : undefined,
    async passive => {
      const row = await readSource(page, target.ref!, passive || undefined);
      if (enrollment && !belongsToEnrollment(row, enrollment)) throw Error('当前证明与原登记不符。');
      return row;
    }, visit, automatic);
  const record = detail.data;
  const denied = [401, 403, 404].includes(access.status ?? 0) || (!!access.data && !readable);
  const refused = denied || [party, rows, detail].some(v => v.status === 401 || v.status === 403 || v.status === 404);
  const error = target.invalid ? '链接中的记录号、修订或查询条件不完整，请返回列表。'
    : missingOrigin ? '请从参保与缴存登记重新进入。'
    : denied ? '当前不可查看此记录。' : access.error || party.error || rows.error || detail.error;
  function refresh(active: boolean) {
    access.invalidate();
    if (active && enrollment) party.reread();
    else party.invalidate();
    if (active && target.ref) detail.reread();
    else detail.invalidate();
    rows.invalidate();
  }
  const retry = () => refresh(false);
  const ready = !!(error || rows.data || record);
  const head = useRef<HTMLHeadingElement>(null);
  const problem = useRef<HTMLDivElement>(null);
  const skipFocus = useRef(false);
  const opener = useRef<string | undefined>(restore?.row);
  const proofLink = useRef<HTMLAnchorElement>(null);
  const returnToProof = useRef(restore && key);
  const returnRow = useRef<HTMLAnchorElement>(null);
  const focus = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  const updating = edit?.action === 'create' ? caps?.[action]?.allowed === true :
    !!(edit && record && edit.original?.revision === record.revision && record.capabilities[edit.action]?.allowed === true);
  const unavailable = [access, party, rows, detail].some(v => v.error && (!v.status || v.status >= 500));
  const permit = unavailable ? undefined : error || ready ? !!(allowed && updating && !error) : undefined;

  useLayoutEffect(() => {
    if (skipFocus.current) {
      skipFocus.current = false;
      focus.current = undefined;
      return;
    }
    focus.current = waitForFocus();
    return () => focus.current?.release();
  }, [key, !!edit]);
  useLayoutEffect(() => {
    if (!ready || edit) return;
    const returning = returnToProof.current === key ? proofLink.current : null;
    returnToProof.current = undefined;
    focus.current?.focus(error ? problem.current : returning ?? returnRow.current ?? head.current);
    focus.current?.release();
  }, [key, edit, ready, error]);
  useLayoutEffect(() => {
    // A page button carries unapplied typing once. History and detail
    // returns always reconstruct the query that produced the visible rows.
    const draft = paging.current?.id === searchKey ? paging.current : undefined;
    paging.current = undefined;
    setDate(draft?.date ?? day);
    search(draft?.queryText ?? term);
  }, [key, day, searchKey, term]);
  useLayoutEffect(() => {
    if (!refused) return;
    if (page === 'enrollments' || page === 'proofs') clearEnrollments(session);
    queries.current.clear();
    paging.current = undefined;
    search('');
    setDate(day);
    opener.current = undefined;
  }, [refused, day]);
  useLayoutEffect(() => {
    if (edit && permit === false) setEdit(undefined);
  }, [edit, permit]);
  useLayoutEffect(() => {
    const clear = () => { clearEnrollments(session); setEdit(undefined); queries.current.clear(); paging.current = undefined; search(''); };
    window.addEventListener('chnhcm-session-invalidated', clear);
    return () => window.removeEventListener('chnhcm-session-invalidated', clear);
  }, []);

  function open(ref: SourceRef, replacedParent: boolean) {
    opener.current = rowKey(ref);
    setEdit(undefined);
    const next = new URLSearchParams(target.original(ref));
    if (replacedParent) {
      // Load the actual saved proof by its own receipt. The old registration
      // revision in the parent filter belongs only to the previous history entry.
      next.delete('enrollment');
      next.delete('enrollmentVersion');
    }
    const route = replacedParent ? { previousEnrollmentKey: parentKey, sourceQuery: searchKey } : listState;
    navigate(next, { state: { ...route, savedSource: true } });
  }
  function changePage(num: number, history = target.history, at = day, q = term) {
    const next = new URLSearchParams({ businessAt: at, page: String(num) });
    if (history) next.set('history', '1');
    if (enrollment) {
      next.set('enrollment', enrollment.id);
      next.set('enrollmentVersion', enrollment.revision);
    }
    skipFocus.current = true;
    opener.current = undefined;
    const id = crypto.randomUUID();
    if (q) queries.current.set(id, q);
    paging.current = { id, queryText, date };
    navigate(next, { state: { ...listState, sourceQuery: id } });
  }

  if (edit) return <SourceEditor session={session} page={page} title={title} edit={edit}
    enrollment={enrollment} paused={unavailable} permitted={permit} cancel={() => setEdit(undefined)} saved={open} invalidate={retry} />;

  return <PayrollRecordPage bodyLabel={title + '正文'} ready={ready}
    identity={<Typography component="h1" className="record-control-name" ref={head} tabIndex={-1}>{title}</Typography>}
    actions={<>
      {groupOrigin && <Button onClick={groupOrigin.back}>返回整组核算</Button>}
      {ledgerReturn && allowed && !target.ref && !target.invalid &&
        <Button onClick={() => history(-distance)}>返回税务累计账</Button>}
      {(target.ref || target.invalid) && (back && state?.fromObligationProof ?
        <Button onClick={() => history(-1)}>返回参缴义务</Button> :
        <Button component={Link} state={back ? undefined : listState} to={back ?? ('?' + target.list)}>{back ? '返回参缴义务' : '返回列表'}</Button>)}
      {rows.data && !target.history && caps?.[action]?.allowed === true && <Button variant="contained"
        onClick={() => setEdit({ action: 'create' })}>新建{title}</Button>}
      {record && !target.history && (['correct', 'delete'] as const).map(op =>
        record.capabilities[op]?.allowed === true && <Button key={op} color={op === 'delete' ? 'error' : 'primary'}
          onClick={() => setEdit({ action: op, original: record })}>{actionLabel[op]}记录</Button>)}
      {(parentKey || previousKey) && (Number.isSafeInteger(steps) && steps > 0 ?
        <Button onClick={() => history(-steps)}>返回参保与缴存登记</Button> :
        <Button component={Link} to={regularMenu.enrollments.path}>返回参保与缴存登记</Button>)}
      {page === 'enrollments' && (rows.data || record) && <Button component={Link} ref={proofLink}
        to={'/contribution/proofs?' + new URLSearchParams({
          businessAt: day, ...(target.history && { history: '1' }),
          ...(target.ref && { enrollment: target.ref.id, enrollmentVersion: target.ref.revision }),
        })} state={{ enrollmentKey: key }} onClick={e => {
          if (!e.button && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey)
            rememberEnrollment(session, key, {
              index: window.history.state?.idx, queries: queries.current, row: opener.current, enrollment: target.ref,
            });
        }}>参缴证明</Button>}
    </>}
    notices={error && <Alert severity="error" ref={problem} tabIndex={-1}
      action={!target.invalid && <Button onClick={() => refresh(true)}>重新读取</Button>}>{error}</Alert>}>
    {!refused && !target.invalid && <SourceRecovery listState={enrollment ? undefined : listState} paused={!allowed} page={page} session={session}
      original={enrollment ? sourceLocation(new URLSearchParams()).original : target.original} invalidate={retry} />}
    {allowed && !target.ref && <Stack spacing={2}>
      {enrollment && <Typography>参缴登记 {enrollment.id} · 修订 {enrollment.revision}</Typography>}
      <form onSubmit={event => { event.preventDefault(); changePage(1, target.history, date, queryText.trim()); }}>
        <Stack direction="row" alignItems="center" flexWrap="wrap" gap={1}>
          <ObjectTextField type="date" label="查询日期" value={date} required onChange={e => setDate(e.target.value)} />
          <ObjectTextField label="查找记录" value={queryText} onChange={e => search(e.target.value)} />
          <Button type="submit">查询</Button>
          <Button onClick={() => changePage(1, !target.history)}>{target.history ? '返回当前资料' : '查看历史'}</Button>
        </Stack>
      </form>
      {term && <Typography role="status">当前查询条件为「{term}」</Typography>}
      {rows.data?.items.length === 0 && <Typography role="status">{enrollment ? '本页没有对应登记的证明。' : '没有符合条件的记录。'}</Typography>}
      {rows.data?.items.map(source => <Button key={rowKey(source)} component={Link} state={listState} to={target.original(source)}
        ref={opener.current === rowKey(source) ? returnRow : undefined}
        sx={{ justifyContent: 'flex-start', overflowWrap: 'anywhere' }}
        onClick={e => { if (!e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) opener.current = rowKey(source); }}>
        {recordName(page, source)}
      </Button>)}
      {rows.data && (target.page > 1 || rows.data.hasMore) && <Stack direction="row" alignItems="center">
        <Button disabled={target.page <= 1} onClick={() => changePage(target.page - 1)}>上一页</Button>
        第 {target.page} 页
        <Button disabled={!rows.data.hasMore} onClick={() => changePage(target.page + 1)}>下一页</Button>
      </Stack>}
    </Stack>}
    {record && <ObjectForm>
      <ObjectDetailSection title={target.history ? '历史记录' : '记录信息'}>
        <ObjectDetailField label="操作">{actionLabel[record.action]}</ObjectDetailField>
        <ObjectDetailField label="记录时间"><time dateTime={record.recordedAt}>{recordedTime(record.recordedAt)}</time></ObjectDetailField>
        {record.from && <ObjectDetailField label="生效日">{record.from}</ObjectDetailField>}
        {record.until && <ObjectDetailField label="失效日（不含）">{record.until}</ObjectDetailField>}
        {'authorityId' in record && record.authorityId && <ObjectDetailField label="责任主体">{record.authorityId}</ObjectDetailField>}
        {'scopeId' in record && record.scopeId && <ObjectDetailField label="扣缴范围">{record.scopeId}</ObjectDetailField>}
        {'personId' in record && record.personId && <ObjectDetailField label="人员">{record.personId}</ObjectDetailField>}
      </ObjectDetailSection>
      <SourceValues page={page} draft={sourceDraft(page, record)} />
      <details>
        <summary>来源与修订</summary>
        <ObjectDetailSection>
          <ObjectDetailField label="记录号">{record.id}</ObjectDetailField>
          <ObjectDetailField label="修订">{record.revision}</ObjectDetailField>
          {'purposeVersion' in record && record.purposeVersion && <ObjectDetailField label="用途版本">{record.purposeVersion}</ObjectDetailField>}
          {'previous' in record && record.previous && <Button component={Link} state={listState} to={target.original({ id: record.id, revision: record.previous })}>
            查看上一修订
          </Button>}
        </ObjectDetailSection>
      </details>
    </ObjectForm>}
  </PayrollRecordPage>;
}
