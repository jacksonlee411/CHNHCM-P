import { useEffect, useRef, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { CategoryOutlined } from '@mui/icons-material';
import { useGridApiRef, type GridColDef, type GridSortModel } from '@mui/x-data-grid';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  DataGridPage,
  ListControl,
  ListPager,
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSection,
  ObjectDetailSheet,
  RecordPage,
  SearchControl,
} from '@chnhcm/ui';
import {
  ColumnFilterDialog,
  ColumnFilterEditor,
  columnFilterSlots,
  type FilterRequest,
} from '../../shared/dated/ColumnFilter';
import { useListReturn, usePageTitle } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';

export const catalogPath = '/settings/business-objects';
export const catalogTitle = '业务对象目录';
const registeredOrder: GridSortModel = [];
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

function Feedback({ error, retry }: { error?: string; retry: () => void }) {
  return error ? (
    <Alert severity="error" action={<Button onClick={retry}>重试</Button>}>
      {error}
    </Alert>
  ) : null;
}

export function CatalogList({ session }: Props) {
  usePageTitle(catalogTitle);
  const [params, setParams] = useSearchParams();
  const keyword = params.get('q') || '';
  const [draft, setDraft] = useState(keyword);
  useEffect(() => setDraft(keyword), [keyword]);
  const read = useRead(
    JSON.stringify([session.instanceId, session.subjectId]),
    () => api.GET('/api/v1/object-catalog').then(unwrap),
    'fresh',
  );
  const [filter, setFilter] = useState<FilterRequest>();
  const filterButton = useRef<HTMLButtonElement>(null);
  const grid = useGridApiRef();
  const registered = read.data ?? [];
  const facets = [
    { field: 'module', label: '所属模块' },
    { field: 'model', label: '对象类别' },
  ] as const;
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
  const matching = registered.filter(
    (row) =>
      row.name.includes(keyword) &&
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
  const change = (edits: Record<string, string>) => {
    const current = new URLSearchParams(window.location.search);
    const next = new URLSearchParams(current);
    next.delete('selected');
    for (const [k, v] of Object.entries(edits)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    if (next.toString() !== current.toString()) {
      returned.clearReturn();
      setParams(next, { flushSync: true });
    }
  };
  const link = (row: TypeRow) => <ObjectLink row={row} remember={returned.rememberRow} />;
  const columns: GridColDef<TypeRow>[] = [
    { field: 'name', headerName: '对象名称', minWidth: 150, flex: 1.2, renderCell: ({ row }) => link(row) },
    { field: 'module', headerName: '所属模块', width: 94 },
    { field: 'model', headerName: '对象类别', minWidth: 140, flex: 0.8 },
    { field: 'menu', headerName: '正常办理入口', minWidth: 240, flex: 2 },
    { field: 'unit', headerName: '维护单位', minWidth: 160, flex: 1.2 },
  ];
  for (const col of columns) {
    col.sortable = false;
    col.filterable = facets.some((f) => f.field === col.field);
  }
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
          filterModel={applied}
          slots={columnFilterSlots}
          summaryColumn={{
            field: 'summary',
            headerName: '对象',
            renderCell: ({ row }) => (
              <Stack>
                {link(row)}
                <span>
                  {row.module} · {row.model}
                </span>
                <span>{row.menu}</span>
                <span>维护单位　{row.unit}</span>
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
                  onSearch={() => {
                    const q = draft.trim();
                    setDraft(q);
                    change({ q, page: '1' });
                  }}
                />
              }
            >
              {draft !== keyword && (
                <Typography variant="body2">
                  输入已修改，点击查询后生效{keyword && '。已应用：' + keyword}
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
                  onApply={(values, field) => change({ [field]: values.filterValue, page: '1' })}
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
  usePageTitle(row?.name || catalogTitle);
  const fields = row
    ? [
        ['所属模块', row.module],
        ['对象类别', row.model],
        ['类型键', row.key],
        ['业务身份', row.identity],
        ...(detail.parentName ? [['父对象', detail.parentName]] : []),
        ['维护单位', row.unit],
        ['日期口径', row.dates],
        ['正常办理入口', row.menu],
      ]
    : [];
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
      notices={<Feedback error={read.error} retry={read.refresh} />}
    >
      {row ? (
        <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<CategoryOutlined />} title={row.name} />}>
          <ObjectDetailSection>
            {fields.map(([label, value]) => (
              <ObjectDetailField label={label} key={label}>
                {value}
              </ObjectDetailField>
            ))}
            {detail.entryPath && (
              <Button component={Link} to={detail.entryPath}>
                前往办理入口
              </Button>
            )}
            {detail.entryUnavailable && (
              <Alert severity="warning" action={<Button onClick={read.refresh}>重试</Button>}>
                暂时无法确认办理入口权限
              </Alert>
            )}
          </ObjectDetailSection>
        </ObjectDetailSheet>
      ) : (
        !read.error && <Typography role="status">正在读取对象说明…</Typography>
      )}
    </RecordPage>
  );
}
