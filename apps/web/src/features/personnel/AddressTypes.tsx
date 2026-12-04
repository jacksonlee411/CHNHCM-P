import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent } from 'react';
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Tabs, Tab, Typography } from '@mui/material';
import HomeWorkOutlined from '@mui/icons-material/HomeWorkOutlined';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { useGridApiRef, type GridColDef } from '@mui/x-data-grid';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import {
  DataGridPage,
  EffectiveDates,
  ListControl,
  ListPager,
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSection,
  ObjectDetailSheet,
  ObjectViewPanels,
  RecordBackButton,
  RecordPage,
  RecordPager,
  StatusChip,
  HistoryNotice,
  recordedTime,
} from '@chnhcm/ui';
import { rememberDetailOpener, useDetailOpener, useListReturn } from '../../shared/navigation';
import { AddressTypeEditor } from './AddressTypeEditor';
import * as person from './api';
import './profile.css';

type Item = Models['PersonAddressTypeView'];
const labels: Record<Models['PersonAddressTypeState'], string> = {
  active: '启用',
  inactive: '停用',
  not_effective: '未生效',
  unknown: '当时状态未留存',
};
const path = person.addressTypePath;
export function AddressTypes({ session }: { session: person.Principal }) {
  const { typeId } = useParams(),
    route = useLocation(),
    navigate = useNavigate();
  const owner = session.instanceId + ':' + session.subjectId,
    creating = typeId === 'new';
  const fromList = !!route.state?.fromList;
  const search = new URLSearchParams(route.search);
  const revision = search.get('revision');
  const history = revision !== null || search.get('tab') === 'history';
  const selectRevision = (value?: string, trigger?: string) => {
    search.set('tab', 'history');
    if (value) search.set('revision', value); else search.delete('revision');
    navigate({ pathname: route.pathname, search: search.toString() }, { state: { ...route.state, ...(trigger ? { addressTypeHistoryReturn: trigger } : {}) } });
  };
  const pageSize = [20, 50, 100].includes(Number(search.get('pageSize'))) ? Number(search.get('pageSize')) : 20;
  const pageNumber = Number(search.get('page')) || 1;
  const pager = { page: Number.isSafeInteger(pageNumber) && pageNumber > 0 ? pageNumber - 1 : 0, pageSize };
  function listQuery(page = pager.page, size = pager.pageSize) {
    const q = new URLSearchParams();
    if (page) q.set('page', String(page + 1));
    if (size !== 20) q.set('pageSize', String(size));
    return q;
  }
  const listParams = listQuery();
  if (typeId && !creating) listParams.set('selected', typeId);
  const back = path + (listParams.size ? '?' + listParams : '');
  const openItem = (id: string, page = pager.page) => {
    const q = listQuery(page);
    return path + '/' + id + (q.size ? '?' + q : '');
  };
  const data = person.useRead(!typeId || creating || fromList ? owner : undefined, person.addressTypes);
  const detail = person.useRead(typeId && !creating ? owner + typeId : undefined, () =>
    person.addressTypeDetail(typeId!),
  );
  const denied = [401, 403].includes(data.status ?? 0) || [401, 403].includes(detail.status ?? 0);
  const info = denied ? undefined : detail.data,
    item = info?.item;
  const selectedRevision = revision ?? item?.revision;
  const source = person.useRead(history && item && selectedRevision !== undefined ? JSON.stringify([owner, typeId, selectedRevision]) : undefined,
    () => person.addressTypeSource(typeId!, selectedRevision!));
  useEffect(() => {
    if (source.status === 401 || source.status === 403) detail.refresh();
  }, [source.status, detail.refresh]);
  const identityName = revision !== null ? source.data?.name : item?.name;
  const day = search.get('day') ?? info?.selectedDay;
  const point = info?.timeline.find((p) => p.day === day);
  const missingDay = !!info && search.has('day') && !point;
  const [edit, setEdit] = useState<{ id: string; stop: boolean }>();
  const [notice, setNotice] = useState('');
  const [deleteError, setDeleteError] = useState('');
  const [deleteInFlight, setDeleteInFlight] = useState(false);
  const deleting = useRef(false);
  const activeRoute = useRef<string | null>(route.key);
  useLayoutEffect(() => {
    activeRoute.current = route.key;
    return () => { activeRoute.current = null; };
  }, [route.key]);
  const [deleteTarget, setDeleteTarget] = useState<Item>();
  const apiRef = useGridApiRef();
  const storageKey = 'chnhcm-address-type-submission:' + owner;
  const [pending, setPending] = useState(() => sessionStorage.getItem(storageKey) || '');
  const [recovering, setRecovering] = useState(false),
    [recoveryError, setRecoveryError] = useState('');
  useEffect(() => {
    document.title = (identityName || '地址类型') + ' · CHNHCM';
  }, [identityName]);
  useEffect(() => {
    setEdit(undefined);
    setDeleteError('');
    setDeleteTarget(undefined);
    setNotice('');
  }, [typeId]);
  useEffect(() => {
    if (
      detail.status === 403 ||
      detail.status === 401 ||
      data.status === 403 ||
      data.status === 401 ||
      (info && !info.canMaintain)
    ) {
      setEdit(undefined);
      setDeleteTarget(undefined);
      setNotice('');
    }
  }, [detail.status, data.status, info?.canMaintain]);
  const refresh = () => {
    data.refresh();
    detail.refresh();
  };
  function showSaved(value: Models['PersonAddressType']) {
    data.refresh();
    detail.invalidate();
    if (creating) {
      const query = listQuery();
      query.set('day', value.firstDay);
      navigate({ pathname: path + '/' + value.id, search: query.toString() }, { replace: true, state: { fromList } });
      return;
    }
    if (typeId !== value.id) return;
    const selected = search.get('day');
    let nextDay: string | undefined;
    if (value.stopDay && value.stopDay !== item?.stopDay) {
      nextDay = value.stopDay;
    } else if (!value.stopDay && selected && selected === item?.stopDay && selected !== value.firstDay) {
      // The deleted stop has no current node. Use the Go detail's remaining selection.
      nextDay = undefined;
    } else {
      return;
    }
    if (nextDay === selected) return;
    if (nextDay) search.set('day', nextDay); else search.delete('day');
    navigate({ pathname: route.pathname, search: search.toString() }, { replace: true, state: route.state });
  }
  function remember(id: string) {
    if (id) sessionStorage.setItem(storageKey, id);
    else sessionStorage.removeItem(storageKey);
    setPending(id);
    setRecoveryError('');
  }
  async function removeStop() {
    if (!deleteTarget || pending || deleting.current) return;
    const current = sessionGuard(), submissionId = crypto.randomUUID();
    deleting.current = true;
    setDeleteInFlight(true);
    setDeleteTarget(undefined);
    setDeleteError('');
    setNotice('');
    remember(submissionId);
    try {
      const saved = await person.deleteAddressTypeStop(session, deleteTarget.id, { submissionId, expectedRevision: deleteTarget.revision });
      if (current() && activeRoute.current === route.key) {
        remember('');
        setNotice('已删除“' + saved.name + '”的停用记录');
        actionFocus.current = 'edit';
        showSaved(saved);
      }
    } catch (e) {
      if (current() && activeRoute.current === route.key && e instanceof ApiError && e.status < 500) {
        remember('');
        setDeleteError(e.message);
        refresh();
      }
    } finally {
      deleting.current = false;
      if (current()) setDeleteInFlight(false);
    }
  }
  async function recover() {
    const current = sessionGuard();
    if (deleting.current) return;
    setRecovering(true);
    try {
      const result = await person.addressTypeReceipt(session, pending);
      if (current() && activeRoute.current === route.key) {
        remember('');
        setEdit(undefined);
        setNotice(result.deletedStop && result.item ? '已删除“' + result.item.name + '”的停用记录' : result.item ? '已确认保存“' + result.item.name + '”' : '已确认上次提交未执行');
        if (result.item) {
          const saved = result.item;
          const position = data.data?.items.findIndex(row => row.id === saved.id) ?? -1;
          const query = listQuery(position < 0 ? pager.page : Math.floor(position / pager.pageSize));
          query.set('tab', 'history');
          query.set('revision', saved.revision);
          refresh();
          navigate({ pathname: path + '/' + saved.id, search: query.toString() }, {
            replace: creating, state: { fromList: fromList || !typeId },
          });
        } else {
          if (creating) navigate(back, { replace: true, state: { fromList: true } });
          refresh();
        }
      }
    } catch (e) {
      if (current() && activeRoute.current === route.key) setRecoveryError(person.message(e));
    } finally {
      if (current()) setRecovering(false);
    }
  }
  const errors = data.error || detail.error;
  const authorized = typeId && !creating ? !!info : !!data.data;
  const messages = (
    <>
      {errors && (
        <Alert severity="error" action={<Button onClick={refresh}>重试</Button>}>
          {errors}
        </Alert>
      )}
      {authorized && deleteError && <Alert severity="error">{deleteError}</Alert>}
      {authorized && notice && (
        <Alert severity="success" onClose={() => setNotice('')}>
          {notice}
        </Alert>
      )}
      {authorized && pending && (
        <Alert
          severity="info"
          action={
            <Button disabled={recovering || deleteInFlight} onClick={recover}>
              查回结果
            </Button>
          }
        >
          {recoveryError || '上次保存结果待确认'}
        </Alert>
      )}
    </>
  );
  const rows = data.data?.items ?? [];
  const position = rows.findIndex((x) => x.id === typeId);
  const pageRows = rows.slice(pager.page * pageSize, (pager.page + 1) * pageSize);
  const selectedId = search.get('selected') || route.state?.selected || null;
  const listReturn = useListReturn({
    key: 'address-type-return:' + owner, ready: !typeId && !!data.data, apiRef,
    selected: selectedId, rows: pageRows, pageOffset: pager.page * pageSize,
  });
  const actionFocus = useRef<'edit' | 'stop' | undefined>(undefined);
  const editTrigger = useRef<HTMLButtonElement>(null);
  const stopTrigger = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!edit && !history && info && actionFocus.current) {
      (actionFocus.current === 'stop' ? stopTrigger.current ?? editTrigger.current : editTrigger.current)?.focus();
      actionFocus.current = undefined;
    }
  }, [edit, history, info]);
  const link = (x: Item) => (
    <Button
      size="small"
      component={Link}
      onClick={() => listReturn.rememberRow(x.id)}
      data-object-link
      to={openItem(x.id)}
      state={{ fromList: true }}
    >
      {x.name}
    </Button>
  );
  const columns: GridColDef<Item>[] = [
    { field: 'name', headerName: '名称', flex: 1, minWidth: 140, renderCell: ({ row }) => link(row) },
    { field: 'code', headerName: '编码', flex: 1, minWidth: 120 },
    { field: 'sortOrder', headerName: '排序', width: 75 },
    { field: 'firstDay', headerName: '首次生效日', width: 128 },
    {
      field: 'stopDay',
      headerName: '停用生效日',
      width: 128,
      renderCell: ({ row }) => row.stopDay || (row.undatedStop ? '原日期未留存' : '—'),
    },
    { field: 'state', headerName: '今日状态', width: 100, renderCell: ({ row }) => labels[row.state] },
  ];
  if (!typeId)
    return (
      <div className="standard-page">
        <DataGridPage<Item>
          apiRef={apiRef}
          scrollerRef={listReturn.scroller}
          label="地址类型列表"
          rows={pageRows}
          selected={listReturn.selected}
          rowCount={rows.length}
          columns={columns.map((c) => ({ ...c, sortable: false }))}
          summaryColumn={{
            field: 'summary',
            headerName: '地址类型',
            renderCell: ({ row }) => (
              <Stack>
                {link(row)}
                <small>
                  {row.code} · {labels[row.state]}
                </small>
              </Stack>
            ),
          }}
          ready={!!data.data}
          loading={!data.data && !data.error}
          empty="没有地址类型"
          sortModel={[]}
          onSortModelChange={() => {}}
          paginationModel={pager}
          onPaginationModelChange={({ page, pageSize }) => {
            const q = listQuery(page, pageSize);
            navigate({ pathname: path, search: q.toString() });
          }}
          toolbar={
            <ListControl
              title="地址类型"
              pager={<ListPager />}
              action={
                data.data?.canMaintain && (
                  <Button
                    variant="contained"
                    component={Link}
                    to={openItem('new')}
                    state={{ fromList: true }}
                    disabled={!!pending}
                  >
                    新建
                  </Button>
                )
              }
            />
          }
          messages={messages}
        />
      </div>
    );
  const editing = !!(!history && !missingDay && item && edit?.id === item.id && info?.canMaintain);
  const onList = () => navigate(back);
  if (
    (creating && data.data?.canMaintain && !pending) ||
    editing ||
    (creating && data.data?.canMaintain && edit?.id === 'new')
  ) {
    return (
      <AddressTypeEditor
        key={typeId + (edit?.stop ? 'stop' : 'edit')}
        session={session}
        item={item}
        firstDay={data.data?.defaultFirstDay ?? item?.firstDay ?? ''}
        defaultStopDay={info?.defaultStopDay}
        stopping={!!edit?.stop}
        back={back}
        cancel={creating ? onList : () => setEdit(undefined)}
        refresh={refresh}
        lostAccess={() => {
          setEdit(undefined);
          setNotice('');
          data.invalidate();
          detail.invalidate();
        }}
        remember={(id) => {
          if (creating && id) setEdit({ id: 'new', stop: false });
          remember(id);
        }}
        saved={(x) => {
          setEdit(undefined);
          setNotice('已保存“' + x.name + '”');
          showSaved(x);
        }}
      />
    );
  }
  const move = (direction: 'previous' | 'next') => {
    const index = position + (direction === 'previous' ? -1 : 1),
      target = rows[index];
    if (target) {
      navigate(openItem(target.id, Math.floor(index / pager.pageSize)), { state: { fromList: true } });
    }
  };
  return (
    <RecordPage
      identity={<RecordBackButton component={Link} to={back} state={{ restoreChildLink: true }} />}
      actions={
        item &&
        info?.canMaintain && !history && !missingDay && (
          <>
            <Button
              size="small"
              variant="contained"
              disabled={!!pending}
              ref={editTrigger}
              onClick={() => {
                actionFocus.current = 'edit';
                setEdit({ id: item.id, stop: false });
              }}
            >
              更正
            </Button>
            {point?.canDeleteStop && (
              <Button size="small" color="error" disabled={!!pending} onClick={() => setDeleteTarget(item)}>删除记录</Button>
            )}
            {!item.stopDay && !item.undatedStop && (
              <Button
                size="small"
                disabled={!!pending}
                ref={stopTrigger}
                onClick={() => {
                  actionFocus.current = 'stop';
                  setEdit({ id: item.id, stop: true });
                }}
              >
                停用
              </Button>
            )}
          </>
        )
      }
      navigation={
        fromList &&
        position >= 0 && (
          <RecordPager
            previous={position > 0}
            next={position < rows.length - 1}
            counter={{ position: position + 1, count: rows.length }}
            onChange={move}
          />
        )
      }
      bodyLabel="地址类型详情"
      ready={!!info}
    >
      {messages}
      <Dialog open={!!deleteTarget && !history && !!info?.canMaintain} onClose={() => setDeleteTarget(undefined)} aria-labelledby="delete-stop-title">
        <DialogTitle id="delete-stop-title">删除停用记录</DialogTitle>
        <DialogContent>{deleteTarget?.name} · {deleteTarget?.stopDay ?? '已停用，原日期未留存'}</DialogContent>
        <DialogActions>
          <Button autoFocus onClick={() => setDeleteTarget(undefined)}>取消</Button>
          <Button color="error" onClick={removeStop}>确认删除</Button>
        </DialogActions>
      </Dialog>
      {creating && data.data && !data.data.canMaintain && (
        <Alert severity="warning">没有本次办理权限</Alert>
      )}
      {item && info && (
        <ObjectDetailSheet
          identity={
            <ObjectDetailIdentity
              icon={<HomeWorkOutlined />}
              title={identityName || '地址类型'}
              summary={revision !== null ? source.data?.code :
                <>
                  {item.code} · 今日状态{' '}
                  <StatusChip
                    label={labels[item.state]}
                    color={item.state === 'active' ? 'success' : 'default'}
                  />
                </>
              }
            />
          }
          tabs={
            <Tabs
              value={history ? 'history' : 'basic'}
              aria-label="地址类型资料"
              onChange={(_, value) => {
                search.delete('revision');
                if (value === 'history') search.set('tab', 'history');
                else search.delete('tab');
                navigate(
                  { pathname: route.pathname, search: search.toString() },
                  { replace: true, state: route.state },
                );
              }}
            >
              <Tab id="address-type-basic-tab" aria-controls="address-type-basic-panel" value="basic" label="基本资料" />
              <Tab id="address-type-history-tab" aria-controls="address-type-history-panel" value="history" label="变更日志" />
            </Tabs>
          }
          timeline={
            !history && (
              <EffectiveDates
                dates={info.timeline.map((p) => p.day)}
                selected={point?.day}
                onSelect={(day) => {
                  search.set('day', day);
                  navigate({ pathname: route.pathname, search: search.toString() }, { replace: true, state: route.state });
                }}
              />
            )
          }
        >
          <ObjectViewPanels prefix="address-type" values={['basic', 'history']} selected={history ? 'history' : 'basic'}>
          {history ? (
            <AddressTypeHistory read={source} historical={revision !== null} selectRevision={selectRevision} />
          ) : missingDay ? (
            <Alert severity="warning" action={<Button onClick={() => {
              search.delete('day');
              navigate({ pathname: route.pathname, search: search.toString() }, { replace: true, state: route.state });
            }}>返回当前记录</Button>}>所选日期已不在当前时间轴，请重新选择。</Alert>
          ) : (
            <div className="profile-grid">
              <ObjectDetailSection title="基本资料">
                <ObjectDetailField label="名称">{item.name}</ObjectDetailField>
                <ObjectDetailField label="编码">{item.code}</ObjectDetailField>
                <ObjectDetailField label="排序">{item.sortOrder}</ObjectDetailField>
              </ObjectDetailSection>
              <ObjectDetailSection title="生效期间">
                {point && (
                  <ObjectDetailField label="所选日期状态">
                    {point.day} · {labels[point.state]}
                  </ObjectDetailField>
                )}
                <ObjectDetailField label="首次生效日">{item.firstDay}</ObjectDetailField>
                <ObjectDetailField label="停用生效日">
                  {item.stopDay || (item.undatedStop ? '已停用，原日期未留存' : '未安排')}
                </ObjectDetailField>
                {item.confirmedFrom && (
                  <ObjectDetailField label="状态可核实自">{item.confirmedFrom}</ObjectDetailField>
                )}
              </ObjectDetailSection>
            </div>
          )}
          </ObjectViewPanels>
        </ObjectDetailSheet>
      )}
    </RecordPage>
  );
}

function AddressTypeHistory({ read, historical, selectRevision }: {
  read: ReturnType<typeof person.useRead<Models['PersonAddressTypeSource']>>;
  historical: boolean;
  selectRevision: (revision?: string, trigger?: string) => void;
}) {
  const route = useLocation();
  const trigger = useRef<string>(route.state?.addressTypeHistoryReturn ?? 'address-type-previous');
  const inOriginal = useRef(historical);
  useDetailOpener(historical && !!read.data);
  const open = (event: MouseEvent<HTMLButtonElement>, revision: string) => {
    rememberDetailOpener(event);
    if (!historical) trigger.current = event.currentTarget.id;
    selectRevision(revision, trigger.current);
  };
  useLayoutEffect(() => {
    if (historical) inOriginal.current = true;
    else if (inOriginal.current && read.data) {
      (document.getElementById(trigger.current) ?? document.getElementById('address-type-history-tab'))?.focus();
      inOriginal.current = false;
    }
  }, [historical, read.data]);
  const value = read.data;
  return (
    <ObjectDetailSection title="配置修订">
      {historical && value && <HistoryNotice label="返回当前修订" onReturn={() => selectRevision()} />}
      {historical && read.error && <Button onClick={() => selectRevision()}>返回当前修订</Button>}
      {read.error && (
        <Alert severity="error" action={<Button onClick={read.refresh}>重试</Button>}>
          {read.error}
        </Alert>
      )}
      {value && (
        <>
          {value.deletedStopRevision && <>
            <ObjectDetailField label="操作">删除记录</ObjectDetailField>
            <ObjectDetailField label="操作者">{value.deletedBy}</ObjectDetailField>
            <Button id="address-type-deleted-stop" onClick={(e) => open(e, value.deletedStopRevision!)}>被删停用原件</Button>
          </>}
          {!value.deletedBy && value.actorId && <ObjectDetailField label="操作者标识">{value.actorId}</ObjectDetailField>}
          <ObjectDetailField label="记录时刻">
            <time dateTime={value.recordedAt}>{recordedTime(value.recordedAt)}</time>
            <details><summary>原始记录时刻</summary>{value.recordedAt}</details>
          </ObjectDetailField>
          <ObjectDetailField label="名称">{value.name}</ObjectDetailField>
          <ObjectDetailField label="排序">{value.sortOrder}</ObjectDetailField>
          {value.dated ? (
            <ObjectDetailField label="停用生效日">
              {value.stopDay || (value.undatedStop ? '已停用，原日期未留存' : '未安排')}
            </ObjectDetailField>
          ) : (
            <ObjectDetailField label="当时选用标志">
              {value.selectable ? '可选' : '已停选'}
            </ObjectDetailField>
          )}
          {value.previousRevision && (
            <Button id="address-type-previous" onClick={(e) => open(e, value.previousRevision!)}>上一条修订</Button>
          )}
          {(value.archiveBefore || value.archiveAfter) && (
            <Box>
              <Typography>以下旧原件按记录时刻排列，修订先后未留存。</Typography>
              {value.archiveBefore && <Button id="address-type-archive-before" onClick={(e) => open(e, value.archiveBefore!)}>前一份原件</Button>}
              {value.archiveAfter && <Button id="address-type-archive-after" onClick={(e) => open(e, value.archiveAfter!)}>后一份原件</Button>}
            </Box>
          )}
        </>
      )}
    </ObjectDetailSection>
  );
}
