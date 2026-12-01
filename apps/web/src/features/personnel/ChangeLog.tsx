import { useCallback, useEffect, useLayoutEffect, useRef, useState, type MouseEvent } from 'react';
import {
  Alert,
  Box,
  Button,
  IconButton,
  Menu,
  MenuItem,
  Stack,
  Table,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TextField,
  TableRow,
  Typography,
} from '@mui/material';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import { Link, useLocation } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { ColumnFilterDialog, type FilterColumn, type FilterRequest } from '../../shared/dated/ColumnFilter';
import { DifferenceCells, OperationCells, OperationRows } from '../../shared/dated/OperationLog';
import * as person from './api';
import type { LogPosition } from './historyVisits';

export const actionLabel: Record<string, string> = {
  register: '登记人员',
  correct: '更正资料',
  renumber: '改号',
};
const fields: Record<string, string> = {
  name: '姓名',
  number: '人员编号',
  document: '主要证件',
  phone: '电话',
  email: '电子邮箱', salary: '个人基本工资', reason: '业务原因', grade:'职级', department:'部门', job:'职务', location:'工作地点', effectiveDate:'生效日期',
};
type Query = Omit<Models['UnifiedHistoryQuery'],'mode'|'assignmentId'>;
const sourceNames = {profile:'个人资料',job:'职务信息',pay:'薪酬'};
type Page = Models['UnifiedHistoryPage'];
type Group = Models['UnifiedHistoryEntry'];
type Diff = Models['PersonDifference'];

function scroller() {
  const node = document.querySelector<HTMLElement>('[data-page-scroll]');
  return node && ['auto', 'scroll'].includes(getComputedStyle(node).overflowY)
    ? node
    : document.scrollingElement;
}

function GroupRows({
  group,
  id,
  href,
  visit,
  remember,
  recheck,
}: {
  group: Group;
  id: string;
  href: (original: Group['originals'][number]) => string;
  visit: string;
  remember: (e: MouseEvent<HTMLAnchorElement>) => void;
  recheck: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [full, setFull] = useState<Diff[]>();
  const [failure, setFailure] = useState('');
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    if (!open) return;
    const controller = new AbortController(),
      same = sessionGuard();
    const current = () => !controller.signal.aborted && same();
    person
      .differences(id, group.id, controller.signal)
      .then((diffs) => {
        if (!current()) return;
        // An explicit read can observe a field revocation before the page is refreshed.
        if (
          diffs.length !== group.diffs.length ||
          diffs.some(
            (diff, i) =>
              diff.fieldKey !== group.diffs[i].fieldKey ||
              diff.itemId !== group.diffs[i].itemId ||
              diff.canReveal !== group.diffs[i].canReveal,
          )
        ) {
          recheck();
        } else setFull(diffs);
      })
      .catch((e) => {
        if (!current()) return;
        if (e instanceof ApiError && [401, 403, 404].includes(e.status)) recheck();
        else setFailure(person.message(e));
      });
    return () => controller.abort();
  }, [open, id, group, recheck, retry]);
  const shown = open && full ? full : group.diffs;
  const rows: (Diff | undefined)[] = shown.length ? shown : [undefined];
  const source = group.id;
  const canReveal = group.diffs.some((diff) => diff.canReveal);
  return (
    <OperationRows
      source={source}
      previous={group.previousSourceVersion}
      recordedAt={group.recordedAt}
      columns={9}
    >
      {(sourceButton) => (
        <>
          {rows.map((diff, index) => (
            <TableRow key={diff ? diff.fieldKey + (diff.itemId ?? index) : 'empty'}>
              {index === 0 && (
                <OperationCells
                  span={rows.length}
                  actionLabel="办理动作"
                  recordedAt={group.recordedAt}
                  operator={group.operator}
                  action={actionLabel[group.action] ?? group.action}
                />
              )}
              {index===0 && <><TableCell data-label="来源" rowSpan={rows.length}>{sourceNames[group.source]}</TableCell><TableCell data-label="生效日期" rowSpan={rows.length}>{group.effectiveDate ?? '—'}</TableCell></>}
              <DifferenceCells
                difference={
                  diff && {
                    field: diff.field,
                    before: diff.before || (group.source==='profile' ? '未登记' : '—'),
                    after: diff.after || (group.source==='profile' ? '已移除' : '—'),
                  }
                }
              />
              {index === 0 && (
                <TableCell rowSpan={rows.length} data-label="查看">
                  <Stack alignItems="flex-start" spacing={1}>
                    {group.originals.map(original => <Link key={original.revision} id={'change-'+original.revision} to={href(original)} state={{logVisit:visit}} onClick={remember}>
                      {group.originals.length>1 ? '查看'+original.label+'当次资料' : '查看当次资料'}
                    </Link>)}
                    {sourceButton}
                    {canReveal && (
                      <Button
                        size="small"
                        aria-expanded={open}
                        onClick={() => {
                          setFull(undefined);
                          setFailure('');
                          setOpen((v) => !v);
                        }}
                      >
                        {open ? '收起敏感差异' : '查看敏感差异'}
                      </Button>
                    )}
                    {open &&
                      !full &&
                      (failure ? (
                        <Alert
                          severity="error"
                          action={
                            <Button
                              onClick={() => {
                                setFailure('');
                                setRetry((v) => v + 1);
                              }}
                            >
                              重试
                            </Button>
                          }
                        >
                          {failure}
                        </Alert>
                      ) : (
                        <Typography role="status">正在读取敏感差异…</Typography>
                      ))}
                  </Stack>
                </TableCell>
              )}
            </TableRow>
          ))}
        </>
      )}
    </OperationRows>
  );
}

type LogProps = {
  id:string; assignment?:string; session:person.Principal; params:URLSearchParams;
  positions: Map<string, LogPosition>; returning:boolean; recheckProfile:()=>void;
};
export function PersonChangeLog({id,assignment,session,params,positions,returning,recheckProfile}:LogProps) {
  const route = useLocation();
  const visit = route.key;
  const origin = {href:route.pathname + route.search, enteredFrom:route.state?.enteredFrom};
  const initialPosition = useRef(positions.get(visit) ?? positions.get(route.state?.logVisit));
  const [query, setQuery] = useState<Query>(() => initialPosition.current?.query ?? {});
  const through = useRef(query.snapshotRef);
  const [attempt, setAttempt] = useState(0);
  const [page, setPage] = useState<Page>();
  const [error, setError] = useState('');
  const [menu, setMenu] = useState<HTMLElement | null>(null);
  const [filter, setFilter] = useState<FilterRequest>();
  const table = useRef<HTMLDivElement>(null);
  const title = useRef<HTMLHeadingElement>(null);
  const restore = useRef(returning || !!initialPosition.current);
  const change = (next: Query) => {
    positions.delete(visit);
    setPage(undefined);
    setError('');
    setQuery(next);
  };
  const refresh = useCallback(() => {
    setPage(undefined);
    setMenu(null);
    setFilter(undefined);
    setError('');
    setAttempt((n) => n + 1);
  }, []);
  useEffect(() => {
    function visible() {
      if (document.visibilityState === 'visible') refresh();
    }
    window.addEventListener('focus', refresh);
    window.addEventListener('pageshow', refresh);
    document.addEventListener('visibilitychange', visible);
    return () => {
      window.removeEventListener('focus', refresh);
      window.removeEventListener('pageshow', refresh);
      document.removeEventListener('visibilitychange', visible);
    };
  }, [refresh]);
  useEffect(() => {
    const controller = new AbortController(),
      same = sessionGuard();
    const current = () => !controller.signal.aborted && same();
    const read = (next: Query) => person.unifiedChanges(
      session, id, { ...next, mode: 'unified', assignmentId: assignment, snapshotRef: through.current }, controller.signal,
    );
    async function readWithFilters(): Promise<Page | undefined> {
      try {
        return await read(query);
      } catch (e) {
        if (!current()) return;
        if (!(e instanceof ApiError)) throw e;
        let next: Query;
        if (e.field === 'source' && query.source) {
          next = { ...query, page: 1, source: undefined };
        } else if (e.field === 'filterValue' && (query.filterField === 'changedField' || query.filterField === 'action')) {
          next = { page: 1, pageSize: query.pageSize, source: query.source, snapshotRef: through.current };
          if (query.filterOperator === 'isAnyOf') {
            const options = await read(next);
            if (!current()) return;
            const allowed = query.filterField === 'action' ? options.actions : options.readFields;
            const retained = query.filterValue?.split(',').filter(value => allowed.includes(value));
            if (retained?.length) next = { ...query, page: 1, filterValue: retained.join(',') };
          }
        } else {
          throw e;
        }
        positions.delete(visit);
        initialPosition.current = undefined;
        restore.current = true;
        setQuery(next);
      }
    }
    async function load() {
      if (!current()) return;
      try {
        const value = await readWithFilters();
        if (!value || !current()) return;
        through.current = value.snapshotRef;
        setPage(value);
      } catch (e) {
        if (!current()) return;
        setPage(undefined);
        if(e instanceof ApiError && e.status===410 && through.current){through.current=undefined;setQuery({...query,page:1,snapshotRef:undefined});return}
        if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
          positions.clear();
          initialPosition.current = undefined;
          recheckProfile();
        }
        setError(person.message(e));
      }
    }
    // A StrictMode mount can be cleaned up before its first read should reach the API.
    queueMicrotask(load);
    return () => controller.abort();
  }, [session.csrf, id, assignment, query, attempt, positions, recheckProfile]);
  // The original may finish loading after the operator has started another
  // navigation. Restore the saved position only while that return is pending.
  useLayoutEffect(() => {
    if (!restore.current) return;
    const cancel = () => { restore.current = false; };
    const events = ['pointerdown', 'keydown', 'wheel', 'touchstart', 'focusin'];
    if (document.activeElement?.closest('a, button, input, select, textarea')) cancel();
    events.forEach(event => document.addEventListener(event, cancel, true));
    return () => events.forEach(event => document.removeEventListener(event, cancel, true));
  }, []);
  useLayoutEffect(() => {
    if (!page || !restore.current) return;
    const saved = initialPosition.current;
    initialPosition.current = undefined;
    const target = saved && document.getElementById(saved.focus);
    restore.current = false;
    if (target && saved) {
      target.focus({ preventScroll: true });
      const body = scroller();
      if (body) body.scrollTop = saved.top;
      if (table.current) table.current.scrollLeft = saved.left;
    } else title.current?.focus();
  }, [page]);
  const applied: Query = {
    ...query,
    page: page?.page ?? query.page,
    pageSize: page?.pageSize ?? query.pageSize,
    snapshotRef: page?.snapshotRef ?? query.snapshotRef,
  };
  useLayoutEffect(() => {
    if (!page) return;
    // Browser history can jump between two visits without opening an original
    // in the current visit. Retain its authorized query independently.
    const previous = positions.get(visit);
    positions.set(visit, {
      ...origin,
      query: {
        ...query,
        page: page.page,
        pageSize: page.pageSize,
        snapshotRef: page.snapshotRef,
      },
      focus: previous?.focus ?? '',
      top: previous?.top ?? 0,
      left: previous?.left ?? 0,
    });
  }, [page, positions, query, visit]);
  const remember = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    positions.set(visit, {
      ...origin,
      query: applied,
      focus: event.currentTarget.id,
      top: scroller()?.scrollTop ?? 0,
      left: table.current?.scrollLeft ?? 0,
    });
  };
  const close = () => {
    const trigger = filter?.source;
    setFilter(undefined);
    requestAnimationFrame(() => trigger?.focus());
  };
  const columns: FilterColumn[] = [
    { field: 'recordedAt', label: '记录时间（按日期）' },
    { field: 'actor', label: '操作者' },
    {
      field: 'action',
      label: '办理动作',
      values: (page?.actions ?? []).map(value=>({value,label:actionLabel[value] ?? value})),
    },
    {
      field: 'changedField',
      label: '变更字段',
      values: (page?.readFields ?? []).map((value) => ({ value, label: fields[value] ?? value })),
    },
  ];
  const filterColumn = columns.find((c) => c.field === query.filterField);
  const filterSummary = query.filterValue
    ?.split(',')
    .map((value) => filterColumn?.values?.find((o) => o.value === value)?.label ?? value)
    .join('、');
  return (
    <Box className="change-log">
      <Stack direction="row" alignItems="center" useFlexGap flexWrap="wrap" gap={1}>
        <Typography ref={title} component="h2" tabIndex={-1} variant="subtitle2">
          变更日志
        </Typography>
        {page && page.sources.length > 0 && <TextField select size="small" variant="standard" label="来源" value={query.source ?? ''} onChange={e=>change({...applied,page:1,source:e.target.value as Query['source'] || undefined})}>
          <MenuItem value="">全部来源</MenuItem>{page.sources.map(value=><MenuItem key={value} value={value}>{sourceNames[value]}</MenuItem>)}
        </TextField>}
        <IconButton aria-label="日志更多操作" onClick={(e) => setMenu(e.currentTarget)}>
          <MoreVertIcon />
        </IconButton>
        {page && filterColumn && (
          <Typography variant="body2">
            {filterColumn.label}：{filterSummary}
          </Typography>
        )}
      </Stack>
      <Menu anchorEl={menu} open={!!menu} onClose={() => setMenu(null)}>
        <MenuItem
          disabled={!page}
          onClick={() => {
            if (menu) setFilter({ source: menu });
            setMenu(null);
          }}
        >
          列筛选…
        </MenuItem>
        <MenuItem
          onClick={() => {
            setMenu(null);
            through.current = undefined;
            change({ ...applied, page: 1, snapshotRef: undefined });
          }}
        >
          刷新日志
        </MenuItem>
      </Menu>
      {!page &&
        (error ? (
          <Alert
            severity="error"
            action={
              <>
                {query.filterField && (
                  <Button
                    onClick={() =>
                      change({ page: 1, pageSize: query.pageSize, snapshotRef: through.current, source: query.source })
                    }
                  >
                    清除条件
                  </Button>
                )}
                <Button onClick={refresh}>重试</Button>
              </>
            }
          >
            {error}
          </Alert>
        ) : (
          <Typography role="status">正在读取日志…</Typography>
        ))}
      {page && (
        <>
          <TableContainer ref={table} tabIndex={0} className="change-log-table" aria-label="变更日志表格">
            <Table size="small" aria-label="变更日志">
              <TableHead>
                <TableRow>
                  {['记录时间', '操作者', '办理动作', '来源', '生效日期', '变更字段', '原值', '新值', '查看'].map((label) => (
                    <TableCell key={label}>{label}</TableCell>
                  ))}
                </TableRow>
              </TableHead>
              {page.items.map((group) => {
                const href=(original:Group['originals'][number])=>{
                  const next=new URLSearchParams(params);
                  const personPath=person.path+'/'+id;
                  if(group.source==='profile'){
                    next.set('source',original.revision);next.set('tab','history');if(assignment)next.set('assignment',assignment);
                    return personPath+'?'+next;
                  }
                  if(group.source==='pay'){
                    next.set('tab','pay');next.set('award',original.id);next.set('awardRevision',original.revision);next.set('returnLog','1');
                    return personPath+'/assignments/'+assignment+'?'+next;
                  }
                  next.set('logAction',original.id);next.set('logRevision',original.revision);
                  if(assignment && route.pathname===personPath) next.set('assignment',assignment);
                  return route.pathname+'?'+next;
                };
                return (
                  <GroupRows
                    key={group.id}
                    id={id}
                    group={group}
                    visit={visit}
                    href={href}
                    remember={remember}
                    recheck={refresh}
                  />
                );
              })}
            </Table>
          </TableContainer>
          {!page.items.length && (
            <Typography>{query.filterField ? '没有符合条件的办理记录。' : '暂无办理记录。'}</Typography>
          )}
          <TablePagination
            component="div"
            count={page.total}
            page={page.page - 1}
            rowsPerPage={page.pageSize}
            rowsPerPageOptions={[20, 50, 100]}
            labelRowsPerPage="每页操作"
            labelDisplayedRows={({ from, to, count }) => `${from}–${to} / ${count}`}
            getItemAriaLabel={(direction) => (direction === 'next' ? '下一页日志' : '上一页日志')}
            onPageChange={(_, index) => change({ ...applied, page: index + 1 })}
            onRowsPerPageChange={(e) =>
              change({ ...applied, page: 1, pageSize: Number(e.target.value) as Query['pageSize'] })
            }
          />
        </>
      )}
      {page && filter && (
        <ColumnFilterDialog
          request={filter}
          columns={columns}
          onClose={close}
          applied={{
            items: query.filterField
              ? [
                  {
                    field: query.filterField,
                    operator: query.filterOperator!,
                    value:
                      query.filterOperator === 'isAnyOf' ? query.filterValue?.split(',') : query.filterValue,
                  },
                ]
              : [],
          }}
          onApply={(v) =>
            change({
              page: 1,
              pageSize: applied.pageSize,
              source: applied.source,
              snapshotRef: applied.snapshotRef,
              ...(v.filterField && {
                filterField: v.filterField as Query['filterField'],
                filterOperator: v.filterOperator,
                filterValue: v.filterValue,
              }),
            })
          }
        />
      )}
    </Box>
  );
}
