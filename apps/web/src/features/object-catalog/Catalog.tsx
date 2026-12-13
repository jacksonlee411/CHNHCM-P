import { useLayoutEffect, useRef, useState } from 'react';
import { Alert, Box, Button, Stack, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import { CategoryOutlined } from '@mui/icons-material';
import { useGridApiRef, type GridColDef, type GridFilterModel, type GridSortModel } from '@mui/x-data-grid';
import { Link, useLocation, useNavigate, useNavigationType, useParams, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  DataGridPage,
  ListControl,
  ListPager,
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSection,
  ObjectDetailSheet,
  ObjectFormSection,
  RecordPage,
  SearchControl,
} from '@chnhcm/ui';
import {
  ColumnFilterDialog,
  ColumnFilterEditor,
  ColumnFilterIcon,
  columnFilterSlots,
  type FilterRequest,
} from '../../shared/dated/ColumnFilter';
import { rememberDetailOpener, useDetailOpener, useListReturn, usePageTitle } from '../../shared/navigation';
import { columnView, fieldValues, groups, views } from './columns';
import { useRead } from '../../shared/useRead';

export const catalogPath = '/settings/business-objects';
export const catalogTitle = '业务对象目录';
const registeredOrder: GridSortModel = [];
const facets = [
  { field: 'module', label: '所属模块' },
  { field: 'model', label: '对象类别' },
] as const;
// The URL filters the full register before paging. Changing visible columns must not reset its page.
const gridFilter: GridFilterModel = { items: [] };
const payrollGroupType = 'payGroup';
const exactTerm = (value: string) => value.trim().normalize('NFKC').replace(/\s+/g, ' ').toLowerCase();
// The individual and calendar input labels use both spaced and unspaced
// parentheses. Preserve word boundaries in the other catalog terms.
const inputTerm = (value: string) => value.replace(/\s*([()])\s*/g, '$1');
function CatalogFilterIcon({ field }: { field: string }) {
  const [params] = useSearchParams();
  const active = facets.some((facet) => facet.field === field) && !!params.get(field);
  return <ColumnFilterIcon field={field} counter={active ? 1 : 0} />;
}
const catalogFilterSlots = { ...columnFilterSlots, columnHeaderFilterIconButton: CatalogFilterIcon };
type TypeRow = Models['BusinessObjectType'] & { id: string };
type Props = { session: Models['Principal'] };

function ObjectLink({ row, remember }: { row: TypeRow; remember: (key: string) => void }) {
  const { search } = useLocation();
  const navigate = useNavigate();
  const target = (query: string) => {
    const back = new URLSearchParams(query);
    back.set('selected', row.key);
    return catalogPath + '/' + row.key + '?' + back;
  };
  const href = target(search);
  return (
    <Link data-object-link className="object-name-link" to={href} onClick={(event) => {
      remember(row.key);
      // A keyboard user may open a rendered row before the grid finishes painting new filters.
      const current = target(window.location.search);
      if (current === href) return;
      event.currentTarget.href = current;
      if (!(event.ctrlKey || event.metaKey || event.shiftKey || event.altKey)) {
        event.preventDefault();
        void navigate(current);
      }
    }}>
      {row.name}
    </Link>
  );
}

function Values({ values }: { values: string[] }) {
  return <Box sx={{ minWidth: 0, overflowWrap: 'anywhere' }}>
    {values.map((value) => <div key={value}>{value}</div>)}
  </Box>;
}

function Feedback({ error, retry, id }: { error?: string; retry: () => void; id?: string }) {
  return error ? (
    <Alert id={id} tabIndex={id ? -1 : undefined} severity="error" action={<Button onClick={retry}>重试</Button>}>
      {error}
    </Alert>
  ) : null;
}

export function CatalogList({ session }: Props) {
  usePageTitle(catalogTitle);
  const [params, setParams] = useSearchParams();
  const view = columnView(params.get('view'));
  const keyword = params.get('q') || '';
  const [draft, setDraft] = useState(keyword);
  const location = useLocation(), navigation = useNavigationType();
  useLayoutEffect(() => {
    // Returning to a saved query restores its text. A local submission already set the draft
    // and its delayed navigation must leave the user's next keystroke intact.
    if (navigation === 'POP' || !location.state?.catalogListChange) setDraft(keyword);
  }, [location.key, location.state, navigation, keyword]);
  const read = useRead(
    JSON.stringify([session.instanceId, session.subjectId]),
    () => api.GET('/api/v1/object-catalog').then(unwrap),
    'fresh',
  );
  const [filter, setFilter] = useState<FilterRequest>();
  const filterButton = useRef<HTMLButtonElement>(null);
  const grid = useGridApiRef();
  const registered = read.data ?? [];
  const parentNames = new Map(registered.map((row) => [row.key, row.name]));
  const filterColumns = facets.map(({ field, label }) => ({
    field,
    label,
    operators: [{ value: 'is', label: '等于' }],
    values: [...new Set(registered.map((row) => row[field]))]
      .sort()
      .map((value) => ({ value, label: value })),
  }));
  const applied = {
    items: facets
      .filter(({ field }) => params.get(field))
      .map(({ field }) => ({
        id: field,
        field,
        operator: 'is',
        value: params.get(field)!,
      })),
  };
  const queryTerm = exactTerm(keyword);
  const payrollGroup = registered.find(row => row.key === payrollGroupType);
  const exactPayrollGroup = !!queryTerm && !!payrollGroup &&
    [payrollGroup.name, ...(payrollGroup.aliases ?? [])].some(name => exactTerm(name) === queryTerm);
  const matching = registered.filter(
    (row) =>
      (exactPayrollGroup
        ? row.key === payrollGroupType
        : [row.name, ...(row.aliases ?? [])].some(name => row.key === 'oncePayInput'
          ? inputTerm(exactTerm(name)).includes(inputTerm(queryTerm))
          : exactTerm(name).includes(queryTerm))) &&
      facets.every(({ field }) => !params.get(field) || params.get(field) === row[field]),
  );
  const requestedSize = Number(params.get('size'));
  const size = [20, 50, 100].includes(requestedSize) ? requestedSize : 20;
  const requestedPage = Number(params.get('page'));
  const requestedIndex = Number.isSafeInteger(requestedPage) && requestedPage > 0 ? requestedPage - 1 : 0;
  const page = read.data
    ? Math.min(requestedIndex, Math.max(0, Math.ceil(matching.length / size) - 1))
    : requestedIndex;
  const rows = matching.slice(page * size, (page + 1) * size).map((row) => ({ ...row, id: row.key }));
  const returned = useListReturn({
    key: 'object-catalog/' + session.instanceId + '/' + session.subjectId,
    ready: !!read.data,
    apiRef: grid,
    selected: params.get('selected'),
    rows,
    pageOffset: page * size,
  });
  const change = (edits: Record<string, string>, keepSelection = false) => {
    const current = new URLSearchParams(window.location.search);
    const next = new URLSearchParams(current);
    if (!keepSelection) next.delete('selected');
    for (const [k, v] of Object.entries(edits)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    if (next.toString() !== current.toString()) {
      if (!keepSelection) returned.clearReturn();
      setParams(next, { flushSync: true, state: { catalogListChange: true } });
    }
  };
  const applyQuery = (fields: Record<string, string> = {}) => {
    const q = draft.trim();
    setDraft(q);
    change({ ...fields, q, page: '1' });
  };
  const link = (row: TypeRow) => <ObjectLink row={row} remember={returned.rememberRow} />;
  const columns: GridColDef<TypeRow>[] = [
    { field: 'name', headerName: '对象名称', minWidth: 150, flex: 1.2, sortable: false, filterable: false, renderCell: ({ row }) => link(row) },
    ...view.fields.map(({ key, label, width }) => ({
      field: key,
      headerName: label,
      minWidth: width,
      flex: width / 150,
      sortable: false,
      filterable: facets.some((facet) => facet.field === key),
      renderCell: ({ row }: { row: TypeRow }) => {
        const values = fieldValues(row, key, parentNames.get(row.parent ?? ''));
        return values.length ? <Values values={values} /> : '—';
      },
    })),
  ];
  if (read.error) return <Feedback error={read.error} retry={read.refresh} />;
  return (
    <ColumnFilterEditor.Provider value={setFilter}>
      <div className="standard-page">
        <DataGridPage
          rows={rows}
          columns={columns}
          selected={returned.selected}
          apiRef={grid}
          scrollerRef={returned.scroller}
          label={catalogTitle}
          ready={!!read.data}
          loading={!read.data}
          empty="没有匹配的业务对象"
          paginationModel={{ page, pageSize: size }}
          rowCount={read.data ? matching.length : undefined}
          onPaginationModelChange={(m) => {
            if (m.page !== page || m.pageSize !== size) {
              change({ page: String(m.pageSize === size ? m.page + 1 : 1), size: String(m.pageSize) });
            }
          }}
          sortModel={registeredOrder}
          onSortModelChange={() => {}}
          filterModel={gridFilter}
          slots={catalogFilterSlots}
          summaryColumn={{
            field: 'summary',
            headerName: '对象',
            renderCell: ({ row }) => (
              <Stack>
                {link(row)}
                {view.fields.filter((field) => view.compact.includes(field.key)).map((field) => (
                  <span key={field.key}>
                    {field.label}　{fieldValues(row, field.key, parentNames.get(row.parent ?? '')).join('、')}
                  </span>
                ))}
              </Stack>
            ),
          }}
          toolbar={
            <ListControl
              title={catalogTitle}
              pager={<ListPager />}
              more={
                <Button
                  ref={filterButton}
                  disabled={!read.data}
                  onClick={(e) => setFilter({ source: e.currentTarget })}
                >
                  列筛选…
                </Button>
              }
              search={
                <SearchControl
                  label="查询对象名称"
                  value={draft}
                  onChange={setDraft}
                  onSearch={() => applyQuery()}
                />
              }
            >
              <ToggleButtonGroup
                exclusive size="small" value={view.key} aria-label="目录表格视图"
                sx={{ alignSelf: 'flex-start', flexWrap: 'wrap', my: 0.5 }}
                onChange={(_, value: string | null) => {
                  if (value) change({ view: value === 'overview' ? '' : value }, true);
                }}
              >
                {views.map((choice) => <ToggleButton key={choice.key} value={choice.key}>{choice.label}</ToggleButton>)}
              </ToggleButtonGroup>
              {draft !== keyword && (
                <Typography role="status" variant="body2">
                  输入已修改，查询或应用列筛选后生效{keyword && '。已应用：' + keyword}
                </Typography>
              )}
              <Stack direction="row" flexWrap="wrap">
                {keyword && (
                  <Button
                    onClick={() => {
                      setDraft('');
                      change({ q: '', page: '1' });
                    }}
                  >
                    清除查询「{keyword}」
                  </Button>
                )}
                {facets.map(
                  ({ field, label }) =>
                    params.get(field) && (
                      <Button key={field} onClick={(e) => setFilter({ field, source: e.currentTarget })}>
                        {label}：{params.get(field)}
                      </Button>
                    ),
                )}
              </Stack>
              {read.data && filter && (
                <ColumnFilterDialog
                  request={filter}
                  applied={applied}
                  columns={filterColumns}
                  onApply={(values, field) => applyQuery({ [field]: values.filterValue })}
                  onClose={() => {
                    const trigger = filter.source;
                    setFilter(undefined);
                    requestAnimationFrame(() =>
                      (trigger.isConnected ? trigger : filterButton.current)?.focus(),
                    );
                  }}
                />
              )}
            </ListControl>
          }
        />
      </div>
    </ColumnFilterEditor.Provider>
  );
}

export function CatalogDetail({ session }: Props) {
  const { key = '' } = useParams();
  const [params] = useSearchParams();
  const back = new URLSearchParams(params);
  back.set('selected', key);
  const read = useRead(
    JSON.stringify([session.instanceId, session.subjectId, key]),
    () => api.GET('/api/v1/object-catalog/{key}', { params: { path: { key } } }).then(unwrap),
    'fresh',
  );
  const detail = read.data,
    row = detail?.object;
  const overviewId = 'catalog-overview-heading';
  const errorId = 'catalog-detail-error';
  useDetailOpener(!!row || !!read.error, read.error ? errorId : overviewId);
  usePageTitle(row?.name || catalogTitle);
  const view = columnView(params.get('view'));
  return (
    <RecordPage
      ready={!!row}
      busy={!row && !read.error}
      bodyLabel="对象类型说明"
      identity={<Typography>{catalogTitle}</Typography>}
      actions={
        <Button component={Link} to={catalogPath + '?' + back}>
          返回目录
        </Button>
      }
      notices={<Feedback id={errorId} error={read.error} retry={read.refresh} />}
    >
      {row ? (
        <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<CategoryOutlined />} title={row.name} />}>
          {groups.map((group) => {
            const fields = group.fields.map(({ key, label }) => {
              // Keep the source file paired with its case when reading one object's evidence.
              if (key === 'caseFiles') return null;
              const values = key === 'caseNames'
                ? row.testCases.map((test) => test.file + '#' + test.name)
                : fieldValues(row, key, detail.parentName);
              return values.length ? (
                <ObjectDetailField key={key} label={key === 'caseNames' ? '可重跑隔离用例' : label}>
                  <Values values={values} />
                </ObjectDetailField>
              ) : null;
            });
            if (group.key === 'sources' || group.key === 'checks') {
              return <ObjectFormSection key={group.key} title={group.label}
                defaultOpen={view.key === group.key || view.key === 'all'}>{fields}</ObjectFormSection>;
            }
            return <ObjectDetailSection key={group.key} title={group.label} headingId={group.key === 'overview' ? overviewId : undefined}>
              {fields}
              {group.key === 'overview' && detail.entryPath && (
                <Button id="catalog-business-entry" component={Link} onClick={rememberDetailOpener} to={detail.entryPath}>前往办理入口</Button>
              )}
              {group.key === 'overview' && detail.entryUnavailable && (
                <Alert severity="warning" action={<Button onClick={read.refresh}>重试</Button>}>
                  暂时无法确认办理入口权限
                </Alert>
              )}
            </ObjectDetailSection>;
          })}
        </ObjectDetailSheet>
      ) : (
        !read.error && <Typography role="status">正在读取对象说明…</Typography>
      )}
    </RecordPage>
  );
}
