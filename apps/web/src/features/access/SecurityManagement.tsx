import { EffectiveDates } from '@chnhcm/ui';
import { useDetailOpener } from '../../shared/navigation';
import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Stack,
  Tab,
  Tabs,
  Typography,
} from '@mui/material';
import SecurityOutlined from '@mui/icons-material/SecurityOutlined';
import PersonOutline from '@mui/icons-material/PersonOutline';
import BadgeOutlined from '@mui/icons-material/BadgeOutlined';
import {
  SecurityActionsMenu,
  type SecurityAction,
} from './SecurityActionsMenu';
import { SecurityHistory } from './SecurityHistory';
import { SecurityRecordPager } from './SecurityRecordPager';
import { useGridApiRef, type GridColDef } from '@mui/x-data-grid';
import {
  Link,
  useLocation,
  useNavigate,
  useParams,
  useSearchParams,
} from 'react-router-dom';
import { ApiError } from '@chnhcm/api-client';
import {
  DataGridPage,
  ListControl,
  ListPager,
  StatusChip,
  SearchControl,
  ObjectDetailSheet,
  ObjectDetailSection,
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectForm,
  ObjectTabPanel,
  ObjectViewPanels,
  RecordBackButton,
  RecordPage,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { useRead } from '../personnel/api';
import { usePageTitle, useListReturn } from '../../shared/navigation';
import {
  ColumnFilterEditor,
  ColumnFilterDialog,
  type FilterRequest,
  columnFilterSlots,
} from '../../shared/dated/ColumnFilter';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRuleSubmission } from '../readiness/useRuleSubmission';
import { ManagementFields, Pick } from './ManagementFields';
import {
  fieldName,
  read,
  send,
  previewManagement,
  resolve,
  label,
  version,
  versionName,
  targetName,
  areaNames,
  availableGrantBinding,
  isPinnedSource, isStatutory, scopeName,
  benefitEnrollmentScope,
  accessPath,
  type Area,
  type Session,
  type View,
  type Command,
  type Definition,
} from './management';
import {
  BusinessGrants,
  GrantFacts,
  revokeGrantLabel,
  GrantTabs,
  AccessInquiry,
  MandateFacts,
  Mandates,
  VersionReferences,
  WorkspacePager,
} from './GrantWorkspace';
import './security.css';

type Row = {
  id: string;
  name: string;
  description: string;
  state: string;
  enabled: boolean;
  display?: string;
  count?: number;
};
type Result = Awaited<ReturnType<typeof send>>;
const blank = (area: Area, kind: string): Command =>
  area === 'accounts'
    ? { operation: 'account.create' }
    : kind === 'role' ? {operation:'role.add', version:{kind,name:'',effectiveOn:'1900-01-01'}} : { operation: 'version.publish', version: { kind, name: '' } };
const editVersion = (d: Definition): Command => ({
  operation: d.kind === 'role' ? 'role.add':'version.publish',
  revision:d.number,
  version: {
    kind: d.kind,
    name: d.name,
    definitionId: d.definitionId,
    number: d.number,
    actions: d.actions,
    readFields: d.readFields,
    writeFields: d.writeFields,
    targetKind: d.targetKind,
    targetId: d.targetKind === 'direct_hire' || d.targetKind === 'additional_job' ? undefined : d.targetId,
    statutoryPersonId: d.statutoryPersonId, statutoryAt: d.statutoryAt,
    hirePersonId: d.hirePersonId,
    hireEmployerId: d.hireEmployerId,
    hireDepartmentId: d.hireDepartmentId,
    scope: d.scope,
    fields: d.fields,
  },
});
function RoleChangeImpact({ view, base, draft, change }: {
  view: View; base: Definition; draft: Command; change: (params: Record<string, string>) => void;
}) {
  const impact = view.impact;
  if (!impact) return null;
  const next = draft.version;
  const oldFields = version(view, 'fields', base.fields);
  const newFields = draft.newFields ?? version(view, 'fields', next?.fields);
  const beforeScope = version(view, 'scope', base.scope);
  const afterScope = draft.newScope ?? version(view, 'scope', next?.scope);
  const groups: [string, string[], string[]][] = [
    ['业务动作', base.actions ?? [], next?.actions ?? []],
    ['可读字段', oldFields?.readFields ?? [], newFields?.readFields ?? []],
    ['可写字段', oldFields?.writeFields ?? [], newFields?.writeFields ?? []],
  ];
  const name = (key: string) => view.actions?.find((action) => action.key === key)?.name ?? label(key);
  const changes = groups.flatMap(([group, before, after]) => [
    ...after.filter((key) => !before.includes(key)).map((key) => '增加' + group + ' · ' + name(key)),
    ...before.filter((key) => !after.includes(key)).map((key) => '收回' + group + ' · ' + name(key)),
  ]);
  if (afterScope?.targetId && (beforeScope?.targetId !== afterScope.targetId || beforeScope?.targetKind !== afterScope.targetKind || beforeScope?.statutoryPersonId !== afterScope.statutoryPersonId || beforeScope?.statutoryAt !== afterScope.statutoryAt)) {
    changes.push('业务范围从' + scopeName(view, beforeScope) + '变更为' + scopeName(view, afterScope));
  }
  const page = view.page ?? 0;
  return <ObjectDetailSection title="变更影响">
    {draft.operation === 'role.delete' ? <p>删除该日记录后，前一条配置延续至下一条生效记录。</p> :
      <p>{next?.inactive ? '生效日起停止通过此角色办理。' : changes.join('，') || '动作、字段与范围沿用带入的配置。'}</p>}
    <p>当前可见的已有授权　{impact.accounts} 人，{impact.grants} 份业务授予，{impact.mandates} 份管理职责</p>
    <ul>{impact.references?.map((ref) => <li key={ref.kind + ref.id}>{ref.account} · {ref.summary}</li>)}</ul>
    {(view.total ?? 0) > (impact.references?.length ?? 0) && <div>
      <Button disabled={page === 0} onClick={() => change({gp: String(page - 1)})}>上一页</Button>
      <Button disabled={(page + 1) * 20 >= (view.total ?? 0)} onClick={() => change({gp: String(page + 1)})}>下一页</Button>
    </div>}
  </ObjectDetailSection>;
}
function ManagementList({ area, session }: { area: Area; session: Session }) {
  const [params, set] = useSearchParams(),
    navigate = useNavigate(),
    apiRef = useGridApiRef();
  const base = accessPath + '/' + area,
    title = areaNames[area];
  const [input, setInput] = useState(params.get('q') ?? '');
  const applied = params.get('q') ?? '';
  useEffect(() => setInput(applied), [applied]);
  const [filterRequest, setFilterRequest] = useState<FilterRequest>();
  const versionKind = params.get('versionKind') ?? 'role';
  const page = Math.max(0, Number(params.get('page')) || 0),
    pageSize = Number(params.get('size')) || 20;
  const query = {
    q: params.get('q') ?? '',
    owner: params.get('owner') ?? '',
    state: params.get('state') ?? '',
    ...(area === 'roles' && versionKind ? { versionKind } : {}),
    page,
    pageSize,
  };
  const data = useRead(
      session.subjectId + area + JSON.stringify(query),
      () => read(area, query),
      'fresh',
    ),
    v = data.data;
  const rows: Row[] = useMemo(
    () =>
      area === 'roles'
        ? (v?.versions ?? []).map((d) => ({
            id: d.id!,
            name: versionName(d),
            description: label(d.kind),
            state: d.kind==='role' && d.effectiveOn && d.effectiveOn > (v?.today ?? '') ? '未生效' : d.disabled ? '已停用' : '可用',
            enabled: !d.disabled,
          }))
        : (v?.accounts ?? []).map((a) => ({
            id: a.id,
            name: a.login,
            display: a.displayName,
            enabled: a.state === 'active',
            count: a.activeGrants,
            description: targetName(v!, a.owner),
            state: label(a.state),
          })),
    [v, area],
  );
  const selected = params.get('selected');
  const restore = useListReturn({
    key: 'x03-list-' + area + '-' + session.subjectId,
    ready: !!v,
    apiRef,
    selected,
    rows,
    pageOffset: page * pageSize,
  });
  const update = (changes: Record<string, string>) => {
    // A query or pager event can follow a tab change before the list renders.
    const current = new URLSearchParams(window.location.search);
    const next = new URLSearchParams(current);
    next.delete('selected');
    for (const [k, value] of Object.entries(changes)) {
      if (value) next.set(k, value);
      else next.delete(k);
    }
    if (next.toString() === current.toString()) data.refresh();
    else set(next, { flushSync: true });
  };
  const details = (id: string) => {
    const next = new URLSearchParams(params);
    if (area === 'roles') next.set('versionKind', id.startsWith('new-') ? id.slice(4) : versionKind);
    if (!id.startsWith('new-')) next.set('fromList', '1');
    return base + '/' + id + '?' + next;
  };
  const cols: GridColDef<Row>[] = [
    {
      field: 'name',
      filterable: false,
      headerName: area === 'roles' ? '名称' : '登录名',
      flex: 1.25,
      minWidth: 165,
      sortable: false,
      renderCell: (p) => (
        <Link
          className="object-name-link"
          tabIndex={p.tabIndex}
          data-object-link
          to={details(p.row.id)}
          onClick={() => restore.rememberRow(p.row.id)}
        >
          {p.row.name}
        </Link>
      ),
    },
    ...(area === 'roles'
      ? []
      : [
          {
            field: 'display',
            headerName: '显示名',
            flex: 1,
            minWidth: 125,
            sortable: false,
            filterable: false,
            renderCell: ({ row }: { row: Row }) => row.display || '—',
          },
        ]),
    {
      field: 'description',
      headerName: area === 'roles' ? '类型' : '管理归属',
      flex: 1,
      minWidth: 145,
      sortable: false,
    },
    {
      field: 'state',
      headerName: area === 'roles' ? '状态' : '账号状态',
      width: 118,
      sortable: false,
      filterable: area !== 'roles',
      renderCell: ({ row }) => (
        <StatusChip
          label={row.state}
          color={row.enabled ? 'success' : 'default'}
        />
      ),
    },
    ...(area === 'grants' && v?.rights?.includes('assign')
      ? [
          {
            field: 'count',
            filterable: false,
            headerName: '生效授予（可见）',
            width: 160,
            sortable: false,
            renderCell: ({ row }: { row: Row }) => row.count ?? '—',
          },
        ]
      : []),
  ];
  usePageTitle(title);
  const create = (kind: string) => navigate(details('new-' + kind));
  const createKinds =
    area === 'roles'
      ? [
          ...(v?.rights?.includes('role') ? ['role'] : []),
          ...(v?.rights?.includes('policy') ? ['scope', 'fields'] : []),
        ]
      : [];
  const primaryKind = createKinds.includes(versionKind)
    ? versionKind
    : createKinds[0];
  const more: SecurityAction[] = createKinds
    .filter((k) => k !== primaryKind)
    .map((k) => ({ label: '新建' + label(k), run: () => create(k) }));
  const directoryFilters =
    area === 'roles'
      ? [
          {
            field: 'description',
            param: 'versionKind',
            label: '类型',
            values: ['role', 'scope', 'fields'].map((value) => ({
              value,
              label: label(value),
            })),
          },
        ]
      : [
          {
            field: 'state',
            param: 'state',
            label: '账号状态',
            values: ['active', 'disabled'].map((value) => ({
              value,
              label: label(value),
            })),
          },
          {
            field: 'description',
            param: 'owner',
            label: '管理归属',
            values: (v?.owners ?? []).map((o) => ({
              value: o.id,
              label: targetName(v!, o.id),
            })),
          },
        ];
  const filterItems = directoryFilters.flatMap((c) => {
    const value = params.get(c.param);
    return value ? [{ field: c.field, operator: 'equals', value }] : [];
  });
  const openFilter = (source: HTMLElement, field?: string) =>
    setFilterRequest({
      source,
      field: field ?? filterItems[0]?.field ?? directoryFilters[0].field,
    });
  more.push({ label: '列筛选…', run: (source) => openFilter(source) });
  const actions =
    area === 'accounts' && v?.rights?.includes('account') ? (
      <Button
        size="small"
        variant="contained"
        onClick={() => create('account')}
      >
        开户
      </Button>
    ) : (
      primaryKind && (
        <Button
          size="small"
          variant="contained"
          onClick={() => create(primaryKind)}
        >
          新建{label(primaryKind)}
        </Button>
      )
    );
  return (
    <div className="standard-page">
      <ColumnFilterEditor.Provider
        value={({ field, source }) => openFilter(source, field)}
      >
        <DataGridPage
          slots={columnFilterSlots}
          filterModel={{ items: filterItems.slice(0, 1) }}
          rows={rows}
          columns={cols}
          summaryColumn={{
            field: 'summary',
            headerName: title,
            flex: 1,
            sortable: false,
            renderCell: (p) => (
              <div>
                <Link
                  className="object-name-link"
                  tabIndex={p.tabIndex}
                  data-object-link
                  to={details(p.row.id)}
                  onClick={() => restore.rememberRow(p.row.id)}
                >
                  {p.row.name}
                </Link>
                <div>
                  {p.row.display && p.row.display + ' · '}
                  {p.row.description} · {p.row.state}
                  {p.row.count !== undefined &&
                    ' · 生效授予 ' + p.row.count + ' 份'}
                </div>
              </div>
            ),
          }}
          label={title}
          selected={selected}
          apiRef={apiRef}
          scrollerRef={restore.scroller}
          ready={!!v}
          loading={!v && !data.error}
          empty="没有符合条件的记录"
          sortModel={[]}
          onSortModelChange={() => {}}
          paginationModel={{ page, pageSize }}
          rowCount={v?.total ?? 0}
          onPaginationModelChange={(m) =>
            update({ page: String(m.page), size: String(m.pageSize) })
          }
          messages={
            data.error && (
              <Alert
                severity="error"
                action={<Button onClick={data.refresh}>重试</Button>}
              >
                {data.error}
              </Alert>
            )
          }
          toolbar={
            <ListControl
              title={title}
              action={actions}
              more={<SecurityActionsMenu actions={more} />}
              pager={<ListPager />}
              search={
                <SearchControl
                  label={
                    area === 'roles' ? '搜索名称' : '搜索登录名或显示名'
                  }
                  value={input}
                  onChange={setInput}
                  onSearch={() => update({ q: input, page: '0' })}
                />
              }
            >
              {area === 'roles' && (
                <Tabs value={versionKind} aria-label="角色与策略目录"
                  onChange={(_, kind: string) => update({ versionKind: kind, page: '0' })}>
                  {['role', 'scope', 'fields'].map((kind) =>
                    <Tab key={kind} value={kind} label={label(kind)} />)}
                </Tabs>
              )}
              {input !== applied && (
                <Typography className="list-query-summary" role="status">
                  输入已修改，点击查询后生效。已应用关键词：{applied || '无'}
                </Typography>
              )}
              {filterItems.filter((item) => area !== 'roles' || item.field !== 'description').map((item) => {
                const c = directoryFilters.find((c) => c.field === item.field)!;
                return (
                  <Button
                    size="small"
                    key={c.field}
                    onClick={(e) => openFilter(e.currentTarget, c.field)}
                  >
                    {c.label} ·{' '}
                    {c.values.find((option) => option.value === item.value)
                      ?.label ?? item.value}
                  </Button>
                );
              })}
              {filterRequest && (
                <ColumnFilterDialog
                  request={filterRequest}
                  columns={directoryFilters.map((c) => ({
                    ...c,
                    operators: [{ value: 'equals', label: '等于' }],
                  }))}
                  applied={{ items: filterItems }}
                  onClose={() => {
                    const source = filterRequest.source;
                    setFilterRequest(undefined);
                    requestAnimationFrame(
                      () => source.isConnected && source.focus(),
                    );
                  }}
                  onApply={(f, field) => {
                    const c = directoryFilters.find((c) => c.field === field)!;
                    update({ [c.param]: f.filterValue, page: '0', q: input });
                  }}
                />
              )}
            </ListControl>
          }
        />
      </ColumnFilterEditor.Provider>
    </div>
  );
}

function ManagementDetail({
  id,
  area,
  session,
}: {
  id: string;
  area: Area;
  session: Session;
}) {
  const base = accessPath + '/' + area,
    creating = id.startsWith('new-'),
    kind = id.slice(4);
  const navigate = useNavigate(),
    [params, setParams] = useSearchParams(),
    location = useLocation();
  const [preview, setPreview] = useState<{
    draft: Command; view: View; pending?: boolean; lines?: string[]; error?: string;
  }>();
  const [draft, setDraft] = useState<Command>(),
    [dirty, setDirty] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState<string>(location.state?.notice ?? '');
  const [resultTarget, setResultTarget] = useState('');
  const choicesNeeded =
    !!draft &&
    ['grant.issue', 'mandate.issue'].includes(draft.operation);
  const panel = params.get('tab') ?? '';
  const detailQuery: Record<string, string | number> =
    creating || area === 'roles' ? { object: id } : { subject: id };
  if (
    area === 'grants' ||
    (area === 'roles' &&
      (panel === 'references' || draft?.operation === 'version.disable' || (!creating && draft?.operation.startsWith('role.'))))
  ) {
    Object.assign(detailQuery, {
      panel: area === 'roles' ? 'references' : panel,
      q:
        area === 'grants' && (!panel || panel === 'grants')
          ? (params.get('gq') ?? '')
          : '',
      state:
        (draft?.operation === 'version.disable' || draft?.operation.startsWith('role.'))
          ? 'impact'
          : (params.get('gstate') ?? ''),
      source: params.get('gsource') ?? '',
      version: params.get('gversion') ?? '',
      record:
        panel === 'events'
          ? (params.get('eventFor') ?? '')
          : (draft?.id ?? params.get('grant') ?? params.get('ref') ?? ''),
      page: Number(params.get('gp')) || 0,
      pageSize: Number(params.get('gs')) || 20,
      choices: choicesNeeded ? '1' : '',
    });
  }
  if (area === 'grants' && panel === 'diagnosis') {
    Object.assign(detailQuery, {
      source: params.get('inquiryKind') || 'employment',
      record: params.get('checkTarget') ?? '',
      q: params.get('personQuery') ?? '',
      state: '', version: '', pageSize: 20,
    });
  }
  if (
    panel === 'events' &&
    !creating &&
    draft?.operation !== 'version.disable'
  ) {
    Object.assign(detailQuery, {
      panel: 'events',
      q: params.get('logValue') ?? '',
      logField: params.get('logField') ?? '',
      page: Number(params.get('gp')) || 0,
      pageSize: Number(params.get('gs')) || 20,
    });
  }
  const key =
    session.instanceId + session.subjectId + area + JSON.stringify(detailQuery);
  const data = useRead(key, () => read(area, detailQuery), 'fresh'),
    v = data.data;
  useDetailOpener(!!v && !draft);
  const selectedGrant = v?.grants?.find((g) => g.id === draft?.id);
  const removingDeny = draft?.operation === 'grant.revoke' && selectedGrant?.denied;
  const account = v?.accounts?.find((a) => a.id === id),
    def = v?.versions?.find((d) => d.id === id);
  const origin = useRef(''),
    focusAfter = useRef('');
  const change = (values: Record<string, string>, focusId?: string) => {
    if (focusId) focusAfter.current = focusId;
    const next = new URLSearchParams(params);
    for (const [k, value] of Object.entries(values)) {
      if (value) next.set(k, value);
      else next.delete(k);
    }
    if (next.toString() === params.toString()) data.refresh();
    // Remove the previous inquiry form before another Enter can submit
    // its old subject type under the new URL.
    else setParams(next, { flushSync: 'inquiryKind' in values });
  };
  useEffect(() => {
    if (!v) return;
    if (draft) {
      // Returning from the browser chrome refreshes the grant choices. Keep the user's Tab position.
      if (draft.operation !== 'grant.issue' || document.activeElement === document.body) {
        formStart.current?.focus({ preventScroll: true });
      }
      return;
    }
    const requested =
      focusAfter.current ||
      (params.get('via') === 'grants'
        ? 'account-grants'
        : panel === 'events' && params.get('originEvent')
          ? 'event-' + params.get('originEvent')
          : params.get('inspect') === '1'
            ? 'grant-detail-heading'
            : params.get('grant') && !params.get('inspect')
              ? 'row-' + params.get('grant')
              : params.get('ref')
                ? 'ref-' + params.get('ref')
                : '');
    if (requested) {
      const target = document.getElementById(requested);
      const fallback = requested.startsWith('security-page-')
        ? 'security-page-count'
        : 'grant-panel-heading';
      (target && !target.matches(':disabled')
        ? target
        : document.getElementById(fallback)
      )?.focus();
      focusAfter.current = '';
    }
  }, [v, draft?.operation, params]);
  const conflict = useRef(false),
    saved = useRef(false),
    formStart = useRef<HTMLElement>(null);
  const close = () => {
    saved.current = true;
    setDraft(undefined);
    setDirty(false);
  };
  const back = new URLSearchParams(params);
  for (const k of [
    'grant',
    'tab',
    'gq',
    'inquiryKind',
    'personQuery',
    'checkTarget',
    'gstate',
    'gsource',
    'gversion',
    'gp',
    'gs',
    'ref',
    'inspect',
    'eventFor',
    'eventOrigin',
    'fromList',
    'fromAccount',
    'fromVersion',
    'returnQuery',
    'via',
    'eventPage',
    'originEvent',
    'logField',
    'logValue',
  ])
    back.delete(k);
  if (!creating) back.set('selected', id);
  const fromAccount = area === 'grants' && params.get('fromAccount') === '1';
  const fromVersion =
    area === 'grants' &&
    /^[0-9a-f-]{36}$/i.test(params.get('fromVersion') ?? '')
      ? params.get('fromVersion')
      : null;
  const returnParams = new URLSearchParams(params.get('returnQuery') ?? '');
  if (fromAccount) returnParams.set('via', 'grants');
  if (fromVersion) {
    returnParams.set('tab', 'references');
    if (params.get('grant')) returnParams.set('ref', params.get('grant')!);
  }
  const backTo = fromAccount
    ? accessPath + '/accounts/' + id + '?' + returnParams
    : fromVersion
      ? accessPath + '/roles/' + fromVersion + '?' + returnParams
      : base + '?' + back;
  const leave = useDraftExit(dirty, () => saved.current, close);
  function handleCommandFailure(e: unknown) {
    setError(e instanceof Error ? e.message : '暂时无法确认办理结果');
    const bound = draft?.limit ?? draft;
    if (e instanceof ApiError && (e.status === 403 || e.status === 409) && draft && v && bound &&
        ['grant.issue', 'mandate.issue'].includes(draft.operation) && isPinnedSource(version(v,'scope',bound.scope)?.targetKind, version(v,'role',bound.role))) {
      const cleared = {role:'', scope:'', fields:'', configId:undefined};
      setDraft(draft.limit ? {...draft,limit:{...draft.limit,...cleared}} : {...draft,...cleared,purpose:undefined});
      setError('角色配置或授权已变化，请重新选择角色并核对业务动作');
      data.invalidate();
      return;
    }
    if (e instanceof ApiError && e.status === 403 && e.code === 'ACCESS_DENIED' &&
        draft && (draft.operation === 'mandate.issue' && draft.limit?.hrService ||
                  draft.operation === 'grant.issue' && draft.hrService)) {
      setDraft(draft.limit ? {...draft, limit: {...draft.limit, hrService: undefined}} : {...draft, hrService: undefined});
      data.invalidate();
      return;
    }
    if (e instanceof ApiError && draft?.operation === 'grant.issue' &&
        (e.status === 403 || e.code === 'ACCESS_QUERY_TARGET_CHANGED')) {
      setDraft({ ...draft, queryTarget: undefined, targetVersion: undefined });
      data.invalidate();
      return;
    }
    if (
      e instanceof ApiError &&
      e.status === 403 &&
      e.code !== 'AUTH_REQUEST_VALIDATION_FAILED'
    ) {
      close();
      data.invalidate();
    }
    if (e instanceof ApiError && e.status === 409) {
      conflict.current = true;
      data.refresh();
    }
  }
  const flow = useRuleSubmission<Command, Result>('access-' + area, session, {
    send: (c, k) => send(session, c, k),
    resolve: (k) => resolve(session, k),
    finished: (r) => {
      saved.current = true;
      close();
      setError('');
      if (r.outcome === 'not_applied') {
        setNotice('原提交未办理。');
        return;
      }
      const message =
        (r.operation === 'version.publish'
          ? '版本已保存'
          : r.operation === 'grant.revoke' && removingDeny ? '已移除显式拒绝' : label(r.operation) + '完成') +
        ' · ' +
        recordedTime(r.at) +
        (r.operation === 'account.create' ? '。开户时业务授予为空。' : '');
      setNotice(message);
      data.refresh();
      const target = r.subject ?? r.target,
        next = new URLSearchParams(params);
      if (r.operation === 'version.publish' || r.operation.startsWith('role.')) {
        for (const k of ['tab', 'ref', 'gp', 'logField', 'logValue'])
          next.delete(k);
      }
      if (r.operation.startsWith('role.')) {
        const day = draft?.version?.effectiveOn;
        if (day && r.operation !== 'role.delete') next.set('roleDay', day);
        else next.delete('roleDay');
      }
      if (area === 'grants') {
        next.set('grant', r.target);
        next.set(
          'tab',
          r.operation.startsWith('mandate.') ? 'mandates' : 'grants',
        );
        next.delete('inspect');
        setResultTarget(r.target);
        focusAfter.current = 'row-' + r.target;
      }
      if (target !== id || area === 'grants' || r.operation.startsWith('role.'))
        navigate(base + '/' + target + '?' + next, {
          replace: creating,
          state: { notice: message },
        });
    },
    failed: handleCommandFailure,
  });
  const open = (cmd: Command, triggerId?: string) => {
    origin.current =
      triggerId ?? (document.activeElement as HTMLElement)?.id ?? '';
    flow.start();
    saved.current = false;
    setDraft(cmd);
    setDirty(false);
    setError('');
    setNotice('');
    requestAnimationFrame(() =>
      formStart.current?.focus({ preventScroll: true }),
    );
  };
  const initial = useRef(false);
  useEffect(() => {
    if (creating && v && !initial.current) {
      initial.current = true;
      if (
        v.rights?.includes(
          kind === 'account' ? 'account' : kind === 'role' ? 'role' : 'policy',
        )
      )
        open(blank(area, kind));
    }
  }, [creating, v]);
  const right =
    draft?.operation === 'account.reset'
      ? 'credential'
      : draft?.operation.startsWith('account.')
        ? 'account'
        : draft?.operation.startsWith('grant.')
          ? 'assign'
          : draft?.operation.startsWith('mandate.')
            ? 'delegate'
            : draft?.version?.kind === 'role'
              ? 'role'
              : 'policy';
  const candidateLost = (d: Command, current: View) => {
    if (
      d.owner &&
      !current.owners?.some(
        (t) => t.id === d.owner && t.options?.includes(right),
      )
    )
      return true;
    if (
      d.limit?.owner &&
      !current.owners?.some(
        (t) => t.id === d.limit?.owner && t.options?.includes('delegate'),
      )
    )
      return true;
    const binding = d.limit ?? d;
    const boundKind = version(current, 'scope', binding.scope)?.targetKind;
    const pinnedRoleMissing = binding.configId && !binding.payScope && !binding.attribution && !boundKind;
    const serviceMandate = d.operation === 'mandate.issue' && (isPinnedSource(boundKind, version(current, 'role', binding.role)) || pinnedRoleMissing || binding.hrService ||
      version(current, 'scope', binding.scope)?.targetKind === 'hr_service' ||
      version(current, 'scope', version(current, 'role', binding.role)?.scope)?.targetKind === 'hr_service');
    if (
      d.operation !== 'grant.issue' && !serviceMandate && (['role', 'scope', 'fields'] as const).some(
        (k) =>
          binding[k] &&
          !version(current, k, binding[k])?.options?.includes(right),
      )
    )
      return true;
    if (
      d.version?.definitionId &&
      !current.versions?.some(
        (p) =>
          p.definitionId === d.version?.definitionId &&
          p.options?.includes(right),
      )
    )
      return true;
    const policies = [d.version, d.newScope, d.newFields].filter(
      (p): p is Definition => !!p,
    );
    return policies.some(
      (p) =>
        (isStatutory(p.targetKind) && !current.targets?.some(t => t.kind === 'instance')) ||
        (p.targetId && !isStatutory(p.targetKind) && !['person', 'payroll_source_assignment', benefitEnrollmentScope].includes(p.targetKind ?? '') &&
          !current.targets?.some((t) => t.kind === p.targetKind && t.id === p.targetId)) ||
        p.actions?.some(
          (a) => !current.actions?.some((allowed) => allowed.key === a),
        ) ||
        p.readFields?.some((f) => !current.readFields?.includes(f)) ||
        p.writeFields?.some((f) => !current.writeFields?.includes(f)),
    );
  };
  const lost =
    !!draft &&
    !!v &&
    (candidateLost(draft, v) ||
      !v.rights?.includes(right) ||
      (!creating && area !== 'roles' && !account?.options?.includes(right)) ||
      (draft.operation === 'grant.revoke' &&
        !v.grants?.some((g) => g.id === draft.id && g.canRevoke)) ||
      (draft.operation === 'mandate.revoke' &&
        !v.mandates?.some((m) => m.id === draft.id && m.canRevoke)));
  const shownPreview = !lost && preview?.draft === draft && preview?.view === v ? preview : undefined;
  const previewGeneration = useRef(0);
  useEffect(() => {
    setPreview(undefined);
    return () => { previewGeneration.current++; };
  }, [draft, v, lost]);
  async function showPreview() {
    if (!v || !draft || lost) return;
    const generation = ++previewGeneration.current;
    const request = { draft, view: v, pending: true };
    setPreview(request);
    try {
      const result = await previewManagement(session, draft);
      setPreview(old => old === request ? { draft, view: v, lines: [...result.changes, ...(result.notes ?? [])] } : old);
    } catch (error) {
      // An obsolete preview must not dismiss a newer draft or re-open a
      // grant. A current denial must clear the same data as a failed save.
      if (generation !== previewGeneration.current) return;
      if (error instanceof ApiError && (error.status === 403 || error.status === 409)) {
        setPreview(undefined);
        handleCommandFailure(error);
        return;
      }
      setPreview(old => old === request ? { draft, view: v, error: error instanceof ApiError ? error.message : '未能取得影响预览，请刷新后再试。' } : old);
    }
  }
  useEffect(() => {
    if (lost || data.status === 403) {
      close();
      setError('当前管理权限不足');
    }
  }, [lost, data.status]);
  useEffect(() => {
    if (!v || lost || !draft || !['grant.issue', 'mandate.issue'].includes(draft.operation)) return;
    const bound = draft.limit ?? draft;
    const role = version(v, 'role', bound.role);
    const currentKind = version(v, 'scope', role?.scope)?.targetKind;
    const boundKind = version(v, 'scope', bound.scope)?.targetKind;
    const pinnedSource = bound.configId && !bound.payScope && !bound.attribution && !bound.hrService &&
      (boundKind === 'enterprise' || (!boundKind && !currentKind));
    if (bound.role && (isPinnedSource(currentKind, role) || isPinnedSource(boundKind, role) || pinnedSource)) {
      if (!role || !isPinnedSource(currentKind, role) || !availableGrantBinding(v, role, draft.limit ? 'delegate' : 'assign') ||
          role.configId !== bound.configId || role.scope !== bound.scope || role.fields !== bound.fields) {
        const cleared = {role:'', scope:'', fields:'', configId:undefined};
        setDraft(draft.limit ? {...draft,limit:{...draft.limit,...cleared}} : {...draft,...cleared,purpose:undefined});
        setError('角色配置或授权已变化，请重新选择角色并核对业务动作');
      }
      return;
    }
    const currentService = version(v, 'scope', role?.scope)?.targetKind === 'hr_service';
    if (bound.role && (bound.hrService || currentService || version(v, 'scope', bound.scope)?.targetKind === 'hr_service')) {
      const right = draft.limit ? 'delegate' : 'assign';
      const current = role && currentService && availableGrantBinding(v, role, right) ? role : undefined;
      if (!current || bound.configId !== current.configId || bound.scope !== current.scope || bound.fields !== current.fields) {
        const binding = { role: current?.id ?? '', scope: current?.scope ?? '', fields: current?.fields ?? '',
          configId: current?.configId, hrService: undefined };
        setDraft(draft.limit ? {...draft, limit: {...draft.limit, ...binding}} : {...draft, ...binding});
        setError(current ? '角色配置已更新，请重新选择服务范围' : '该角色已不可用，请重新选择角色');
      }
      return;
    }
    if (draft.operation !== 'grant.issue') return;
    const unavailable = (['role', 'scope', 'fields'] as const).filter((kind) => {
      if (!draft[kind]) return false;
      const versionChoice = version(v, kind, draft[kind]);
      return !versionChoice?.options?.includes('assign') || versionChoice.disabled;
    });
    const previous = version(v, 'role', draft.role);
    if (draft.attribution && previous?.definitionId) {
      const scopeKind = 'payroll_attribution';
      const current = v.versions?.find(row => row.kind === 'role' && row.definitionId === previous.definitionId &&
        !row.disabled && row.options?.includes('assign') && version(v, 'scope', row.scope)?.targetKind === scopeKind);
      if (current && (draft.configId !== current.configId || draft.role !== current.id || draft.scope !== current.scope || draft.fields !== current.fields)) {
        setDraft({...draft, role:current.id, scope:current.scope, fields:current.fields, configId:current.configId});
        setError('角色配置已更新，请核对起授日及已选薪资组');
        return;
      }
    }
    if (!unavailable.length) return;
    const next = { ...draft, hrService:undefined, attribution:undefined, payScope: undefined, queryTarget: undefined, targetVersion: undefined };
    for (const kind of unavailable) delete next[kind];
    setDraft(next);
    setError('所选版本已不可用，请重新选择');
  }, [v, draft, lost]);
  useEffect(() => {
    if (!v || !draft || lost || !conflict.current) return;
    conflict.current = false;
    if (draft.operation === 'version.disable')
      setDraft({ ...draft, impactToken: v.impact?.token });
    if (area === 'accounts' && account)
      setDraft({ ...draft, revision: account.revision });
    if (area === 'grants') {
      const g = v.grants?.find((g) => g.id === draft.id);
      if (draft.id && !g && draft.operation.startsWith('grant.')) close();
      else if (g && ['expired', 'revoked'].includes(g.state)) close();
      else if (g) setDraft({ ...draft, revision: g.revision });
    }
    if (draft.operation === 'version.publish' && draft.version?.definitionId) {
      const related =
        v.versions?.filter(
          (p) =>
            p.definitionId === draft.version?.definitionId &&
            p.kind === draft.version?.kind,
        ) ?? [];
      setDraft({
        ...draft,
        version: {
          ...draft.version,
          number: Math.max(...related.map((p) => p.number ?? 0)),
        },
      });
    }
  }, [v]);
  useEffect(() => {
    if (
      draft?.operation === 'version.disable' &&
      !draft.impactToken &&
      v?.impact?.token
    )
      setDraft({ ...draft, impactToken: v.impact.token });
  }, [draft?.operation, draft?.impactToken, v?.impact?.token]);
  const title = creating
    ? kind === 'account'
      ? '开户'
      : '新建' + label(kind)
    : account?.displayName
      ? account.displayName + '（' + account.login + '）'
      : (account?.login ?? def?.name ?? areaNames[area]);
  usePageTitle(title);
  const button = (text: string, cmd: Command, primary = false) => (
    <Button
      key={text}
      size="small"
      variant={primary ? 'contained' : 'text'}
      id={cmd.operation + '-' + (cmd.id ?? id)}
      onClick={() => open(cmd)}
    >
      {text}
    </Button>
  );
  const accountCmd = (op: string) => ({
    operation: 'account.' + op,
    subject: id,
    revision: account?.revision,
  });
  const choices = account?.options ?? [];
  const datedRecord = v?.roleRecords?.find((r) => r.effectiveOn === params.get('roleDay')) ??
    v?.roleRecords?.find((r)=>r.effectiveOn===def?.effectiveOn) ?? v?.roleRecords?.[0];
  const roleScope = v && datedRecord && version(v, 'scope', datedRecord.scope);
  const roleFields = v && datedRecord && version(v, 'fields', datedRecord.fields);
  const canEditVersion = def?.options?.includes(
    def.kind === 'role' ? 'role' : 'policy',
  );
  const showReferences =
    area === 'roles' &&
    v?.rights?.some((r) => r === 'assign' || r === 'delegate');
  const detailTab =
    panel === 'events'
      ? 'events'
      : panel === 'references' && showReferences
        ? 'references'
        : 'basic';
  const more: SecurityAction[] = [];
  const secondary = (text: string, cmd: Command) =>
    more.push({ label: text, run: (source) => open(cmd, source.id) });
  if (area === 'accounts' && choices.includes('account')) {
    secondary('变更管理归属', accountCmd('move'));
    secondary(
      account?.state === 'active' ? '停用账号' : '启用账号',
      accountCmd(account?.state === 'active' ? 'disable' : 'enable'),
    );
  }
  if (area === 'roles' && def && def.kind!=='role' && canEditVersion && !def.disabled) {
    secondary('停用版本', {
      operation: 'version.disable',
      version: { kind: def.kind, name: def.name },
      id,
      revision: def.number,
    });
  }
  if (area==='roles' && def?.kind==='role' && canEditVersion && datedRecord) {
    const recordCommand={...editVersion(datedRecord),id:datedRecord.id,revision:def.number,version:{...datedRecord,definitionId:def.definitionId}};
    secondary('更正记录',{...recordCommand,operation:'role.correct'});
    if(v?.roleRecords?.[0]?.recordId!==datedRecord.recordId) secondary('删除记录',{...recordCommand,operation:'role.delete'});
  }
  const actions = !draft && v && (
    <>
      {area === 'accounts' &&
        choices.includes('credential') &&
        button('重置凭据', accountCmd('reset'), true)}
      {area === 'roles' &&
        def &&
        canEditVersion &&
        button(def.kind==='role'?'新增生效记录':'新增版本', {...editVersion(def.kind==='role' && datedRecord ? datedRecord : def),revision:def.number}, true)}
      {area === 'grants' &&
        v.panel === 'grants' &&
        choices.includes('assign') &&
        button(
          '授予权限',
          {
            operation: 'grant.issue',
            subject: id,
            source: 'duty',
          },
          true,
        )}
      {area === 'grants' &&
        v.panel === 'mandates' &&
        choices.includes('delegate') &&
        button(
          '委派管理职责',
          {
            operation: 'mandate.issue',
            subject: id,
            limit: {
              rights: [],
              owner: '',
              role: '',
              scope: '',
              fields: '',
              maxProxyDays: v?.suggestedProxyDays ?? 0,
            },
          },
          true,
        )}
    </>
  );
  return (
    <RecordPage
      bodyLabel={areaNames[area] + '详情'}
      formActionsAfterBody={draft?.operation === 'grant.issue'}
      identity={
          <>
            <RecordBackButton
              component={Link}
              to={backTo}
              label={
                fromAccount
                  ? '返回账号资料'
                  : fromVersion
                    ? '返回授权引用'
                    : '返回列表'
              }
            />
            {!creating && (
              <Typography className="record-control-name">
                {account?.login ?? (def && versionName(def))}
              </Typography>
            )}
            {!draft && (
              <SecurityActionsMenu
                actions={more}
                triggerId="security-record-more"
              />
            )}
          </>
        }
      actions={
          draft && v && !lost ? (
            <Stack direction="row" spacing={1}>
              {['grant.issue', 'grant.revoke', 'mandate.issue', 'mandate.revoke', 'role.add', 'role.correct', 'role.delete', 'version.disable'].includes(draft.operation) &&
                <Button type="button" disabled={flow.busy || shownPreview?.pending} onClick={showPreview}>预览影响</Button>}
              <Button
                type="submit"
                form="security-command-form"
                variant="contained"
                disabled={
                  flow.busy ||
                  (draft.operation === 'version.disable' &&
                    (!draft.impactToken || !v.impact?.token))
                }
              >
                {(
                  {
                    'grant.revoke': revokeGrantLabel(selectedGrant),
                    'grant.issue': version(v, 'role', draft.role)?.payDuty ? '保存' : '授予权限',
                    'mandate.issue': '委派管理职责',
                    'mandate.revoke': '撤销此份职责',
                    'version.disable': '停用此版本',
                  } as Record<string, string>
                )[draft.operation] ?? '保存'}
              </Button>
              <Button
                onClick={() =>
                  leave.request(() => {
                    focusAfter.current = origin.current;
                    close();
                    if (creating) navigate(backTo);
                  })
                }
              >
                取消
              </Button>
            </Stack>
          ) : (
            actions
          )
        }
      navigation={
          !creating &&
          !!v &&
          !fromAccount &&
          !fromVersion &&
          params.get('fromList') === '1' && (
            <SecurityRecordPager
              area={area}
              id={id}
              params={back}
              session={session}
              disabled={!!draft}
            />
          )
        }
    >
        {!v && !data.error && <p role="status">正在读取资料…</p>}
        {data.error && (
          <Alert
            severity="error"
            action={
              <>
                <Button onClick={data.refresh}>重试</Button>
                {panel === 'events' && params.has('logField') && (
                  <Button
                    onClick={() =>
                      change({ logField: '', logValue: '', gp: '' })
                    }
                  >
                    清除日志筛选
                  </Button>
                )}
              </>
            }
          >
            {data.error}
          </Alert>
        )}
        {error && <Alert severity="error">{error}</Alert>}
        {notice && (
          <Alert severity="success">
            {notice}
            {area === 'grants' && resultTarget && (
              <Button
                size="small"
                onClick={() =>
                  change({
                    tab: 'events',
                    eventFor: resultTarget,
                    logField: '',
                    logValue: '',
                    originEvent: '',
                    grant: '',
                    gp: '',
                    inspect: '',
                  })
                }
              >
                查看该份变更
              </Button>
            )}
          </Alert>
        )}
        {flow.pending.map((p) => (
          <Button key={p.submissionId} onClick={() => void flow.recover(p)}>
            查回本次提交
          </Button>
        ))}
        {v && (
          <ObjectDetailSheet
            identity={
              <ObjectDetailIdentity
                icon={
                  area === 'accounts' ? (
                    <PersonOutline />
                  ) : area === 'roles' ? (
                    <BadgeOutlined />
                  ) : (
                    <SecurityOutlined />
                  )
                }
                related={
                  area === 'accounts' && account?.grantReadable && !draft ? (
                    <Button
                      component={Link}
                      id="account-grants"
                      to={
                        accessPath +
                        '/grants/' +
                        id +
                        '?' +
                        new URLSearchParams({
                          fromAccount: '1',
                          returnQuery: params.toString(),
                        })
                      }
                    >
                      查看账号授权
                    </Button>
                  ) : undefined
                }
                title={title}
                summary={
                  account ? (
                    <>
                      {area === 'grants' && (
                        <>管理归属 {targetName(v, account.owner)}</>
                      )}
                      <StatusChip
                        label={label(account.state)}
                        color={
                          account.state === 'active' ? 'success' : 'default'
                        }
                      />
                      {area === 'grants' &&
                        'builtinSecurityAdmin' in account &&
                        account.builtinSecurityAdmin === true && (
                          <div>
                            内置管理员 ·{' '}
                            <strong>全部安全管理权限 · 长期</strong>
                          </div>
                        )}
                    </>
                  ) : def ? (
                    <>
                      {def.kind === 'role' ? '角色' : label(def.kind) + ' · V' + def.number}{' '}
                      <StatusChip
                        label={def.disabled ? '已停用' : def.kind === 'role' && def.effectiveOn && v?.today && def.effectiveOn > v.today ? '待生效' : '可用'}
                        color={def.disabled ? 'default' : 'success'}
                      />
                    </>
                  ) : undefined
                }
              />
            }
            tabs={
              !draft &&
              !creating &&
              (area === 'grants' ? (
                <GrantTabs v={v} change={change} />
              ) : (
                <Tabs
                  aria-label={areaNames[area] + '栏目'}
                  value={detailTab}
                  variant="scrollable"
                  scrollButtons="auto"
                  onChange={(_, tab: string) =>
                    change(
                      {
                        tab: tab === 'basic' ? '' : tab,
                        gp: '',
                        ref: '',
                        logField: '',
                        logValue: '',
                      },
                      'security-' + tab + '-tab',
                    )
                  }
                >
                  {[
                    ['basic', '基本资料'],
                    ...(showReferences ? [['references', def?.kind==='role'?'角色授权':'策略引用']] : []),
                    ['events', '变更日志'],
                  ].map(([tab, name]) => (
                    <Tab
                      key={tab}
                      id={'security-' + tab + '-tab'}
                      aria-controls={'security-' + tab + '-panel'}
                      value={tab}
                      label={name}
                    />
                  ))}
                </Tabs>
              ))
            }
          >
            {draft && !lost ? (
              <ObjectForm>
                <form
                  id="security-command-form"
                  ref={(n) => {
                    formStart.current = n;
                  }}
                  tabIndex={-1}
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (
                      !flow.busy &&
                      (draft.operation !== 'version.disable' || v.impact?.token)
                    )
                      void flow.submit(draft);
                  }}
                >
                  <ObjectDetailSection
                    title={creating ? undefined : removingDeny ? revokeGrantLabel(selectedGrant) : label(draft.operation)}
                  >
                    {shownPreview && !flow.busy && (
                      <Alert severity={shownPreview.error ? 'warning' : 'info'} role="status"
                        onClose={() => setPreview(undefined)} sx={{ overflowWrap: 'anywhere' }}>
                        {shownPreview.pending ? '正在核对拟议变更…' : shownPreview.error || '变更影响'}
                        {shownPreview.lines?.map((line, i) => <p key={i}>{line}</p>)}
                      </Alert>
                    )}
                    {draft.operation === 'version.disable' && (
                      <VersionReferences
                        v={v}
                        params={params}
                        change={change}
                        returnTo={id}
                        confirm
                      />
                    )}
                    {draft.operation === 'grant.revoke' && selectedGrant && (
                      <>
                        {removingDeny && <Alert severity="warning">移除拒绝后，经办人可能凭其他有效授予读取原受限资料。</Alert>}
                        <GrantFacts v={v} g={selectedGrant} compact />
                      </>
                    )}
                    {draft.operation === 'mandate.revoke' &&
                      v.mandates
                        ?.filter((m) => m.id === draft.id)
                        .map((m) => <MandateFacts key={m.id} v={v} m={m} />)}
                    {draft.operation.startsWith('role.') && def && v.impact &&
                      <RoleChangeImpact view={v} base={datedRecord ?? def} draft={draft} change={change}/>}
                    {draft.operation === 'version.publish' && draft.version?.kind!=='role' && !creating && (
                      <Typography variant="body2" color="text.secondary">
                        策略可在维护角色配置时选用。
                      </Typography>
                    )}
                    <ManagementFields csrf={session.csrf} refreshRole={data.refresh}
                      d={draft}
                      v={v}
                      set={(d) => {
                        setDraft(d);
                        setDirty(true);
                      }}
                    />
                  </ObjectDetailSection>
                </form>
              </ObjectForm>
            ) : (
              <>
                {area !== 'grants' && (
                  <ObjectViewPanels
                    prefix="security"
                    values={showReferences ? ['basic', 'references', 'events'] : ['basic', 'events']}
                    selected={detailTab}
                  >
                    {detailTab === 'basic' &&
                      area === 'accounts' &&
                      account && (
                        <ObjectDetailSection title="账号资料">
                          <div className="object-detail-columns">
                            <div>
                              <ObjectDetailField label="登录名">
                                {account.login}
                              </ObjectDetailField>
                              <ObjectDetailField label="显示名">
                                {account.displayName || '未填写'}
                              </ObjectDetailField>
                            </div>
                            <div>
                              <ObjectDetailField label="管理归属">
                                {targetName(v, account.owner)}
                              </ObjectDetailField>
                            </div>
                          </div>
                        </ObjectDetailSection>
                      )}
                    {detailTab === 'basic' && area === 'roles' && def && (
                      <ObjectDetailSection title={label(def.kind) + '资料'}>
                        {def.kind === 'role' && (
                          <>
                            <EffectiveDates dates={(v.roleRecords ?? []).map(r=>r.effectiveOn!)} selected={datedRecord?.effectiveOn}
                              onSelect={(day)=>change({roleDay:day})}/>
                            <div className="object-detail-columns">
                              <div>
                                <ObjectDetailField label="生效日期">{datedRecord?.effectiveOn ?? '无有效配置'}</ObjectDetailField>
                                <ObjectDetailField label="该记录的状态">{datedRecord?.inactive ? '停用' : datedRecord ? '启用' : '无有效配置'}</ObjectDetailField>
                                <ObjectDetailField label="业务动作">{datedRecord?.actionNames?.join('、') || '无'}</ObjectDetailField>
                                <ObjectDetailField label="业务范围">{roleScope && (roleScope.targetId || isStatutory(roleScope.targetKind) || roleScope.targetKind === 'person' || roleScope.targetKind === 'direct_hire' || roleScope.targetKind === 'additional_job')
                                  ? scopeName(v, roleScope) : '无'}</ObjectDetailField>
                              </div>
                              <div>
                                <ObjectDetailField label="可读字段">{roleFields?.readFields?.map(fieldName).join('、') || '无'}</ObjectDetailField>
                                <ObjectDetailField label="可写字段">{roleFields?.writeFields?.map(fieldName).join('、') || '无'}</ObjectDetailField>
                                <ObjectDetailField label="范围策略">{roleScope?.name ?? '无'}</ObjectDetailField>
                                <ObjectDetailField label="字段策略">{roleFields?.name ?? '无'}</ObjectDetailField>
                              </div>
                            </div>
                          </>
                        )}
                        {def.kind === 'scope' && (
                          <ObjectDetailField label="目标">
                            {scopeName(v, def)}
                          </ObjectDetailField>
                        )}
                        {def.kind === 'fields' && (
                          <>
                            <ObjectDetailField label="可读字段">
                              {def.readFields?.map(fieldName).join('、') || '无'}
                            </ObjectDetailField>
                            <ObjectDetailField label="可写字段">
                              {def.writeFields?.map(fieldName).join('、') || '无'}
                            </ObjectDetailField>
                          </>
                        )}
                      </ObjectDetailSection>
                    )}
                    {showReferences && detailTab === 'references' && (
                      <VersionReferences
                        v={v}
                        params={params}
                        change={change}
                        returnTo={id}
                      />
                    )}
                    {detailTab === 'events' && (
                      <SecurityHistory
                        area={area}
                        v={v}
                        def={def}
                        params={params}
                        change={change}
                      />
                    )}
                  </ObjectViewPanels>
                )}
                {area === 'grants' && v.panel && (
                  <ObjectTabPanel
                    prefix="grant"
                    value={v.panel}
                    selected={v.panel}
                  >
                    <h2
                      className="object-section-title grant-panel-heading"
                      id="grant-panel-heading"
                      tabIndex={-1}
                    >
                      {
                        (
                          {
                            grants: '业务授予',
                            diagnosis: '实际查阅权限',
                            mandates: '管理职责',
                            events: '变更日志',
                          } as Record<string, string>
                        )[v.panel]
                      }
                    </h2>
                    {v.panel === 'diagnosis' && (
                      <AccessInquiry v={v} params={params} change={change} />
                    )}
                    {v.panel === 'grants' && (
                      <BusinessGrants
                        v={v}
                        params={params}
                        change={change}
                        open={open}
                      />
                    )}
                    {v.panel === 'mandates' && (
                      <>
                        {params.get('eventOrigin') === '1' && (
                          <Button
                            onClick={() =>
                              change({
                                tab: 'events',
                                grant: '',
                                eventOrigin: '',
                                gp: params.get('eventPage') ?? '',
                              })
                            }
                          >
                            返回变更日志
                          </Button>
                        )}
                        <WorkspacePager v={v} params={params} change={change} />
                        <Mandates
                          v={v}
                          selected={params.get('grant')}
                          change={change}
                          open={open}
                        />
                      </>
                    )}
                    {v.panel === 'events' && (
                      <SecurityHistory
                        area={area}
                        params={params}
                        change={change}
                        v={v}
                        follow={(target, mandate, event) =>
                          change({
                            eventPage: String(v.page ?? 0),
                            originEvent: event,
                            tab: mandate ? 'mandates' : 'grants',
                            grant: target,
                            inspect: mandate ? '' : '1',
                            eventOrigin: '1',
                            gstate: '',
                            gq: '',
                            gsource: '',
                            gversion: '',
                            gp: '',
                          })
                        }
                      />
                    )}
                  </ObjectTabPanel>
                )}
              </>
            )}
          </ObjectDetailSheet>
        )}
      <UnsavedChangesDialog {...leave.dialog} />
    </RecordPage>
  );
}
export function SecurityManagement({
  area,
  session,
}: {
  area: Area;
  session: Session;
}) {
  const { id } = useParams();
  return id ? (
    <ManagementDetail key={area + id} id={id} area={area} session={session} />
  ) : (
    <ManagementList key={area} area={area} session={session} />
  );
}
