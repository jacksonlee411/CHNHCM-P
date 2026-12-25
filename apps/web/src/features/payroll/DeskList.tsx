import { useCallback, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { flushSync } from 'react-dom';
import {
  Alert,
  Button,
  IconButton,
  Menu,
  MenuItem,
  Stack,
  TextField,
  Typography,
  useMediaQuery,
} from '@mui/material';
import { MoreVert } from '@mui/icons-material';
import {
  GridPreferencePanelsValue,
  useGridApiRef,
  type GridColDef,
  type GridSortModel,
} from '@mui/x-data-grid';
import { Link, useLocation, useNavigationType } from 'react-router-dom';
import { DataGridPage, ListControl, ListPager, SearchControl } from '@chnhcm/ui';
import { sessionGuard, type Models } from '@chnhcm/api-client';
import { rememberDetailOpener, useListReturn } from '../../shared/navigation';
import { queryRef } from '../personnel/api';
import {
  ColumnFilterEditor,
  ColumnFilterDialog,
  columnFilterSlots,
  type FilterRequest,
} from '../../shared/dated/ColumnFilter';
import { money } from '../compensation/rates';
import { trialStatus } from './TrialFacts';

const primaryOptions = [
  { value: 'primary', label: '主岗' },
  { value: 'secondary', label: '兼岗' },
];
const primaryColumn = [
  { field: 'primary', label: '主兼岗', operators: [{ value: 'is', label: '等于' }], values: primaryOptions },
];
const payrollListKeys = new Set(['period', 'ref', 'primary', 'sort', 'page', 'pageSize', 'selected']);
export const payrollListParams = (params: URLSearchParams) =>
  new URLSearchParams([...params].filter(([key]) => payrollListKeys.has(key)));
type Row = Models['PayrollTerm'] & { id: string };
type Props = {
  session: Models['Principal'];
  desk?: Models['PayrollDesk'];
  params: URLSearchParams;
  update: (changes: Record<string, string>) => void;
  recheck: () => void;
  create: (trigger: HTMLElement) => void;
  run: (id: string) => void;
  busy: boolean;
  messages: ReactNode;
  error?: string;
  denied: boolean;
};
export function DeskList({
  session,
  desk,
  params,
  update,
  recheck,
  create,
  run,
  busy,
  messages,
  error,
  denied,
}: Props) {
  const grid = useGridApiRef(),
    compact = useMediaQuery('(max-width:899px)'),
    location = useLocation();
  const nav = useNavigationType(),
    primary = params.get('primary') || '';
  const [filter, setFilter] = useState<FilterRequest>();
  const filterModel = useMemo(
    () => ({ items: primary ? [{ field: 'primary', operator: 'is', value: primary }] : [] }),
    [primary],
  );
  const more = useRef<HTMLButtonElement>(null);
  const [menu, setMenu] = useState<HTMLElement | null>(null),
    [draft, setDraft] = useState(''),
    [failure, setFailure] = useState<{ keyword: string; text: string }>();
  const [searching, setSearching] = useState(false),
    request = useRef<{ key: string; href: string } | undefined>(undefined),
    waitingFor = useRef<string | undefined>(undefined),
    edited = useRef(false);
  const ref = params.get('ref') || '',
    sort = params.get('sort') || 'number',
    requestedSize = Number(params.get('pageSize') || 20),
    size = [20, 50, 100].includes(requestedSize) ? requestedSize : 20;
  const appliedPeriod = params.get('period');
  const [switchingPeriod, setSwitchingPeriod] = useState(false);
  const cancelLookup = useCallback(() => {
    request.current = undefined;
    waitingFor.current = undefined;
    setSearching(false);
    setFailure(undefined);
  }, []);
  useLayoutEffect(() => setSwitchingPeriod(false), [appliedPeriod, location.key]);
  useLayoutEffect(() => {
    if (!switchingPeriod) return;
    // A quick Back can cancel the route before React sees the other period.
    // Recheck the returned list before leaving the empty switching state.
    const back = () => {
      cancelLookup();
      edited.current = false;
      recheck();
      setSwitchingPeriod(false);
    };
    window.addEventListener('popstate', back, true);
    return () => window.removeEventListener('popstate', back, true);
  }, [cancelLookup, recheck, switchingPeriod]);
  const countKey = JSON.stringify([appliedPeriod, ref, primary]);
  const lastPage = useRef<{ key: string; total: number; searchable: boolean } | undefined>(undefined);
  useLayoutEffect(() => {
    if (error) lastPage.current = undefined;
    else if (desk) lastPage.current = { key: countKey, total: desk.total, searchable: desk.searchable };
  }, [desk, error, countKey]);
  const searchable = desk?.searchable ?? (!error && (lastPage.current?.searchable ?? true));
  const rowCount =
    desk?.total ??
    (!error && !searching && lastPage.current?.key === countKey ? lastPage.current.total : undefined);
  const sortModel = useMemo<GridSortModel>(
    () => (searchable ? [{ field: sort.replace('-', ''), sort: sort.startsWith('-') ? 'desc' : 'asc' }] : []),
    [sort, searchable],
  );
  const rows = useMemo(
    () => (searching || switchingPeriod ? [] : desk?.terms ?? []).map((row) => ({ ...row, id: row.assignmentId })),
    [desk?.terms, searching, switchingPeriod],
  );
  const ready = !!desk && !searching && !switchingPeriod;
  const loading = switchingPeriod || searching || (!desk && !error);
  const visible = useRef(new Set<string>());
  useLayoutEffect(() => {
    visible.current = new Set(rows.map((row) => row.id));
    // The grid applies its rows prop in a passive effect. Clear or replace its
    // virtual rows before paint so a new URL cannot present the previous period.
    grid.current?.setRows(rows);
  }, [grid, rows]);
  const currentRow = (id: string) =>
    new URLSearchParams(window.location.search).toString() === params.toString() && visible.current.has(id);
  const requestedPage = Number(params.get('page') || 1);
  const page =
    desk?.page ||
    (Number.isSafeInteger(requestedPage) && requestedPage >= 1 && requestedPage <= 1000000
      ? requestedPage
      : 1);
  const returned = useListReturn({
    key: 'payroll-list/' + session.instanceId + '/' + session.subjectId,
    entryKey: location.state?.payrollListEntry,
    ready,
    apiRef: grid,
    selected: params.get('selected'),
    rows,
    pageOffset: (page - 1) * size,
  });
  const editVersion = useRef(0),
    ownRef = useRef<string | undefined>(undefined),
    lastRef = useRef(ref),
    lastLocationKey = useRef(location.key);
  useLayoutEffect(() => {
    if (lastRef.current !== ref) {
      lastRef.current = ref;
      if (ownRef.current !== ref) edited.current = false;
      ownRef.current = undefined;
    }
    if (denied || (desk && !desk.searchable)) {
      request.current = undefined;
      waitingFor.current = undefined;
      setSearching(false);
      edited.current = false;
      setDraft('');
      setFailure(undefined);
    } else if (desk && !edited.current) setDraft(desk.keyword);
  }, [desk, ref, denied]);
  useLayoutEffect(() => {
    const newEntry = lastLocationKey.current !== location.key;
    lastLocationKey.current = location.key;
    if (request.current?.key === location.key) return;
    request.current = undefined;
    if (waitingFor.current !== ref || nav === 'POP') {
      waitingFor.current = undefined;
      setSearching(false);
    }
    setFailure(undefined);
    // A same-entry Back during a pending period selection was handled in
    // the native event. Do not erase draft edits made after that event.
    if (nav === 'POP' && newEntry) edited.current = false;
  }, [location.key, nav, ref]);
  useLayoutEffect(() => () => { request.current = undefined; }, []);
  useLayoutEffect(() => {
    if (waitingFor.current === ref && (desk || error)) {
      waitingFor.current = undefined;
      setSearching(false);
    }
  }, [desk, error, ref]);
  const change = (changes: Record<string, string>) => {
    returned.clearReturn();
    update({ selected: '', ...changes });
  };
  const changePeriod = (next: string) => {
    // Invalidate the old row window before changing the browser URL. The
    // router and the virtual grid need not commit during the select event.
    if (next !== appliedPeriod) {
      flushSync(() => {
        cancelLookup();
        setSwitchingPeriod(true);
      });
    }
    change({ period: next, page: '1' });
  };
  async function search(keyword: string) {
    const revision = editVersion.current,
      token = { key: window.history.state?.key ?? 'default', href: window.location.href },
      same = sessionGuard(),
      text = keyword.trim();
    request.current = token;
    const active = () => request.current === token && token.href === window.location.href &&
      token.key === (window.history.state?.key ?? 'default') && same();
    setFailure(undefined);
    setSearching(true);
    waitingFor.current = undefined;
    try {
      const next = text === desk?.keyword ? ref : text ? (await queryRef(session, text)).ref : '';
      if (!active()) return;
      ownRef.current = next;
      if (next !== ref) waitingFor.current = next;
      if (revision === editVersion.current) {
        edited.current = false;
        setDraft(text);
      }
      change({ ref: next, page: '1' });
    } catch (e) {
      if (active())
        setFailure({ keyword, text: e instanceof Error ? e.message : '查询暂不可用' });
    } finally {
      if (active()) {
        request.current = undefined;
        if (waitingFor.current === undefined) setSearching(false);
      }
    }
  }
  const link = (row: Row) => {
    const query = payrollListParams(params);
    query.set('period', desk!.period);
    query.set('assignment', row.id);
    query.delete('selected');
    return (
      <Link
        data-object-link
        className="object-name-link"
        to={'?' + query}
        onClick={(event) => {
          if (!currentRow(row.id)) event.preventDefault();
          else returned.rememberRow(row.id);
        }}
      >
        {row.name || '获权人员'}
      </Link>
    );
  };
  const status = (row: Row) => (row.latest ? trialStatus[row.latest.status] : row.history ? '尚未试算' : '—');
  const action = (row: Row) =>
    row.canRun && (
      <Button
        size="small"
        disabled={busy}
        onClick={() => {
          if (!currentRow(row.id)) return;
          returned.rememberRow(row.id);
          run(row.id);
        }}
      >
        执行试算
      </Button>
    );
  let columns: GridColDef<Row>[] = [
    {
      field: 'name',
      headerName: desk && !desk.searchable ? '任职' : '姓名',
      minWidth: 120,
      flex: 1,
      renderCell: ({ row }) => link(row),
    },
    { field: 'number', headerName: '人员编号', minWidth: 110, flex: 1 },
    { field: 'recordNumber', headerName: '雇用记录编号', width: 116 },
    {
      field: 'primary',
      type: 'singleSelect',
      valueOptions: primaryOptions,
      headerName: '主兼岗',
      width: 84,
      valueGetter: (_, row) => (row.primary ? 'primary' : 'secondary'),
    },
    { field: 'issue', headerName: '待补资料', minWidth: 150, flex: 1.6, valueGetter: (v) => v || '—' },
    { field: 'status', headerName: '最近试算状态', width: 124, valueGetter: (_, row) => status(row) },
    {
      field: 'gross',
      headerName: '试算毛薪（元）',
      width: 140,
      align: 'right',
      valueGetter: (_, row) => (row.latest ? money(row.latest.gross) : '—'),
    },
  ];
  if (!desk?.showHistory) columns = columns.filter((c) => c.field !== 'status' && c.field !== 'gross');
  if (!searchable) columns = columns.filter((c) => c.field !== 'number');
  if (desk?.run)
    columns.push({ field: 'action', headerName: '操作', width: 100, renderCell: ({ row }) => action(row) });
  for (const col of columns) {
    col.sortable = !!desk?.searchable && ['number', 'name'].includes(col.field);
    col.filterable = col.field === 'primary';
  }
  return (
    <ColumnFilterEditor.Provider value={setFilter}>
      <div className="standard-page" aria-busy={loading}>
        <DataGridPage
          apiRef={grid}
          scrollerRef={returned.scroller}
          selected={returned.selected}
          label="工资工作台"
          rows={rows}
          columns={columns}
          filterModel={filterModel}
          slots={columnFilterSlots}
          summaryColumn={{
            field: 'summary',
            headerName: '工资工作台',
            renderCell: ({ row }) => (
              <Stack>
                {link(row)}
                <span>
                  {row.number} · {row.recordNumber} 号{row.primary ? '主岗' : '兼岗'}
                </span>
                {row.history && (
                  <span>
                    {status(row)}
                    {row.latest && ' · ' + money(row.latest.gross) + ' 元'}
                  </span>
                )}
                {row.issue && <span>{row.issue}</span>}
                {action(row)}
              </Stack>
            ),
          }}
          ready={ready}
          loading={loading}
          rowCount={rowCount}
          paginationModel={{ page: page - 1, pageSize: size }}
          onPaginationModelChange={(m) => {
            if (m.page + 1 !== page || m.pageSize !== size)
              change({ page: String(m.pageSize === size ? m.page + 1 : 1), pageSize: String(m.pageSize) });
          }}
          sortModel={sortModel}
          onSortModelChange={(m) => {
            const next = (m[0]?.sort === 'desc' ? '-' : '') + (m[0]?.field || 'number');
            if (desk?.searchable && next !== sort) change({ sort: next, page: '1' });
          }}
          empty={desk?.calendars.length ? '本工资期没有匹配的任职' : '尚未建立工资期'}
          messages={
            <>
              {messages}
              {failure && (
                <Alert
                  severity="error"
                  action={<Button onClick={() => void search(failure.keyword)}>重试查询</Button>}
                >
                  {failure.text}
                </Alert>
              )}
            </>
          }
          toolbar={
            <ListControl
              title="工资工作台"
              more={
                <>
                  <IconButton
                    id="payroll-more"
                    ref={more}
                    size="small"
                    aria-label="更多操作"
                    aria-haspopup="menu"
                    aria-expanded={!!menu}
                    onClick={(e) => setMenu(e.currentTarget)}
                  >
                    <MoreVert />
                  </IconButton>
                  <Menu anchorEl={menu} open={!!menu} onClose={() => setMenu(null)}>
                    {desk && (
                      <MenuItem
                        onClick={() => {
                          setMenu(null);
                          setFilter({ source: more.current! });
                        }}
                      >
                        列筛选…
                      </MenuItem>
                    )}
                    {desk?.configure && (
                      <MenuItem
                        onClick={() => {
                          setMenu(null);
                          create(more.current!);
                        }}
                      >
                        建立工资期
                      </MenuItem>
                    )}
                    {!compact && (
                      <MenuItem
                        onClick={() => {
                          setMenu(null);
                          grid.current?.showPreferences(GridPreferencePanelsValue.columns);
                        }}
                      >
                        列设置…
                      </MenuItem>
                    )}
                    {compact &&
                      desk?.searchable &&
                      ['number', '-number', 'name', '-name'].map((v) => (
                        <MenuItem
                          key={v}
                          selected={v === sort}
                          onClick={() => {
                            setMenu(null);
                            change({ sort: v, page: '1' });
                          }}
                        >
                          {v.includes('number') ? '人员编号' : '姓名'}
                          {v.startsWith('-') ? '降序' : '升序'}
                        </MenuItem>
                      ))}
                  </Menu>
                </>
              }
              search={
                <Stack direction="row" useFlexGap flexWrap="wrap" gap={1} alignItems="center">
                  <TextField
                    select
                    id="payroll-period"
                    size="small"
                    label="工资期"
                    slotProps={{
                      select: { SelectDisplayProps: { 'aria-labelledby': 'payroll-period-label' } },
                    }}
                    value={desk?.period || ''}
                    sx={{ minWidth: 135 }}
                    onChange={(e) => changePeriod(e.target.value)}
                  >
                    {(desk?.calendars || []).map((c) => (
                      <MenuItem key={c.id} value={c.id}>
                        {c.month}
                      </MenuItem>
                    ))}
                  </TextField>
                  {(desk?.searchable || ref || (!desk && !denied)) && (
                    <SearchControl
                      label="姓名或人员编号"
                      value={draft}
                      onChange={(v) => {
                        editVersion.current++;
                        edited.current = true;
                        setDraft(v);
                      }}
                      onSearch={() => void search(draft)}
                    />
                  )}
                </Stack>
              }
              pager={<ListPager />}
            >
              {desk?.read && (
                <Button component={Link} id="group-run-entry" onClick={rememberDetailOpener}
                  to={'/payroll/workbench?' + new URLSearchParams({ ...Object.fromEntries(payrollListParams(params)), groupRun: '1', groupPeriod: desk.period })}>
                  整组工资核算
                </Button>
              )}
              {primary && (
                <Button onClick={(e) => setFilter({ field: 'primary', source: e.currentTarget })}>
                  主兼岗：{primary === 'primary' ? '主岗' : '兼岗'}
                </Button>
              )}
              {filter && desk && (
                <ColumnFilterDialog
                  columns={primaryColumn}
                  request={filter}
                  applied={filterModel}
                  onApply={(values) => change({ primary: values.filterValue, page: '1' })}
                  onClose={() => {
                    const trigger = filter.source;
                    setFilter(undefined);
                    requestAnimationFrame(() => (trigger.isConnected ? trigger : more.current)?.focus());
                  }}
                />
              )}
              {searching && <Typography role="status">正在查询…</Typography>}
              {desk && draft !== desk.keyword && (
                <Typography variant="body2">
                  输入已修改，点击查询后生效{desk.keyword && '。已应用：' + desk.keyword}
                </Typography>
              )}
              {ref && (
                <Button
                  onClick={() => {
                    edited.current = false;
                    setDraft('');
                    change({ ref: '', page: '1' });
                  }}
                >
                  清除查询条件
                </Button>
              )}
              {error && !denied && (params.has('period') || params.has('primary')) && (
                <Button
                  onClick={() => {
                    edited.current = false;
                    setDraft('');
                    change({ period: '', ref: '', primary: '', sort: '', page: '', pageSize: '' });
                  }}
                >
                  重置查询
                </Button>
              )}
              {desk?.configure && !desk.calendars.length && (
                <Button id="payroll-first-period" onClick={(e) => create(e.currentTarget)}>
                  建立工资期
                </Button>
              )}
            </ListControl>
          }
        />
      </div>
    </ColumnFilterEditor.Provider>
  );
}
