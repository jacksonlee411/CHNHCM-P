import { ConfigurationSelection } from './ConfigurationSelection';
import { ConfigurationReceipt } from './Recovery';
import { payReturn } from './basePay';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import PaymentsOutlinedIcon from '@mui/icons-material/PaymentsOutlined';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import { Alert, Box, Button, IconButton, Menu, MenuItem, Tab, Tabs, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import {
  EffectiveDates,
  HistoryNotice,
  ObjectDetailIdentity,
  ObjectDetailSheet,
  ObjectViewPanels,
  RecordBackButton,
  RecordPage,
  RecordPager,
  recordedTime,
} from '@chnhcm/ui';
import { useMaintenanceSearchParams, usePageTitle } from '../../shared/navigation';
import { useLogReturn } from '../../shared/dated/OperationLog';
import { useRead } from '../../shared/useRead';
import { PlanEditor, type PlanDraftBackup } from './PlanEditor';
import { useDraftRecovery } from './useDraftRecovery';
import { PlanFacts, PlanLog } from './PlanFacts';
import { useObjectNavigation } from '../organization/dated/useObjectNavigation';
import { navigatePlan, planContext, planHistory, planOnDate, planPath, planTitle, readPlan } from './plans';
import { actionLabel, type Action, type Receipt, type Principal } from './rates';

export function PlanDetailPage({ session, creating = false }: { session: Principal; creating?: boolean }) {
  const { id = '' } = useParams(),
    navigate = useNavigate();
  const location = useLocation();
  const [leaving, setLeaving] = useState<string>();
  useLayoutEffect(() => setLeaving(undefined), [location.key]);
  const [params, setParams] = useMaintenanceSearchParams(planPath);
  const candidate = params.get('back') ?? planPath;
  const fromPay = payReturn(candidate);
  const back = fromPay || candidate.split('?')[0] === planPath ? candidate : planPath;
  const selected = params.get('selectedRecordId') || undefined,
    source = params.get('sourceVersion') || undefined;
  const referenceDate = params.get('referenceDate') ?? undefined;
  const [editor, setEdit] = useState<{ action: Action; id: string; recordId: string }>(),
    [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [host, setHost] = useState<HTMLDivElement | null>(null),
    [notice, setNotice] = useState('');
  const moreButton = useRef<HTMLButtonElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const edit = editor?.action;
  const target = selected ?? (editor?.id === id ? editor.recordId : undefined);
  const editing = creating ? 'CREATE' : edit;
  const choosing = params.get('chooseRecord') === '1';
  const context = useRead(creating ? 'create' : undefined, planContext);
  const read = useRead(!creating && !choosing && !source && referenceDate === undefined && id && leaving !== location.key ? JSON.stringify([id, target]) : undefined, () =>
    readPlan(id, target), 'fresh',
  );
  const onDate = useRead(!creating && !source && referenceDate !== undefined && id ? JSON.stringify([id, referenceDate]) : undefined,
    () => planOnDate(id, referenceDate!), 'fresh');
  const data = read.data;
  const inLog = params.get('tab') === 'history';
  const missing = !creating && !source && referenceDate === undefined && (choosing || read.status === 404);
  const log = useRead(!creating && id && !editing && (source || referenceDate === undefined && (inLog || missing)) ?
    JSON.stringify([id,selected,source,inLog]) : undefined, () => planHistory(id, source), 'fresh');
  const hasHistory = !!(data?.history || log.data && !source);
  const historyTab = !editing && inLog && hasHistory;
  const logFocus = useLogReturn(source, params.get('side'), inLog, !!log.data || (!!data && !data.history));
  const snapshot = source ? log.data?.items[0] : undefined;
  const current = source
    ? params.get('side') === 'before'
      ? snapshot?.before
      : (snapshot?.after ?? snapshot?.before)
    : onDate.data?.record ?? data?.record;
  const visibleCode = source ? snapshot?.code : onDate.data?.code ?? data?.code;
  const title = creating ? '新建' + planTitle : current?.name || planTitle;
  usePageTitle(title);
  const update = (values: Record<string, string | undefined>, replace = false) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(values)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    // Clear the previous record and its source links before navigation.
    if (next.get('selectedRecordId') !== params.get('selectedRecordId')) {
      flushSync(() => setLeaving(location.key));
    }
    setParams(next, { replace, flushSync: true });
  };
  const returnToLog = () => update({ sourceVersion: undefined, referenceDate: undefined, side: undefined, tab: 'history' });
  const canEdit = !source && !!data && Object.keys(data.actions).length > 0;
  const start = (action: Action) => {
    if (!data) return;
    setAnchor(null);
    setEdit({ action, id, recordId: data.record.recordId });
    setNotice('');
  };
  const cancel = () => {
    if (creating) {
      navigate(back);
      return;
    }
    setEdit(undefined);
    requestAnimationFrame(() => (edit === 'ADD' ? addButton : moreButton).current?.focus());
  };
  const reload = () => {
    setEdit(undefined);
    read.invalidate();
    context.invalidate();
    setNotice('权限或资料已变更，已重新读取。');
  };
  const save = (r: Receipt) => {
    if (!r.objectId) {
      reload();
      return;
    }
    setEdit(undefined);
    const target = r.deleted ? r.applicable?.recordId : r.recordId;
    const next = new URLSearchParams({ back, receipt: r.submissionId });
    if (target) next.set('selectedRecordId', target);
    if (r.deleted && !target && r.originalSource && r.openOriginal) {
      next.set('sourceVersion', r.originalSource); next.set('side', 'before');
    }
    setNotice(r.deleted ? (r.businessAt && r.openOriginal && !r.applicable ? '已删除所选记录，该日没有适用版本' : '已删除所选记录') : r.outcome === 'no_change' ? '资料没有变化' : '已保存');
    navigate(planPath + '/' + r.objectId + '?' + next, { replace: creating });
    read.invalidate();
  };
  const fields = (creating ? context.data?.writable : editing && data?.actions[editing]) || [];
  const readyToEdit = editing && (creating ? !!context.data : !!data?.actions[editing] && !source);
  const defaultDate = creating
    ? context.data?.defaultEffectiveDate
    : editing === 'DELETE'
      ? data?.record.effectiveDate
      : data?.windows[editing ?? '']?.default;
  const window = data?.windows.ADD,
    at = data?.dates.findIndex((n) => n.recordId === data.record.recordId) ?? -1;
  const addLabel = data && at >= 0 && at < data.dates.length - 1 ? '插入记录' : '新增记录';
  const errors =
    context.error || (!missing && read.error) || onDate.error || ((source || inLog) && log.error) || (source && log.data && !current ? '所选资料不可用' : undefined);
  const valid = creating ? !!context.data : !!current || !!log.data || missing;
  const recovery = useDraftRecovery<PlanDraftBackup>(
    JSON.stringify([id, target, referenceDate, editing]),
    !!readyToEdit,
    [401, 403, 404].includes((creating ? context : read).status ?? 0),
  );
  const refreshEditor = (input: PlanDraftBackup, denied = false) => {
    recovery.remember(input);
    read.invalidate();
    context.invalidate();
    log.invalidate();
    if (denied) setNotice('办理权限已变更，已重新读取当前可维护的资料。');
  };
  useEffect(() => {
    setEdit(undefined);
    setAnchor(null);
  }, [id, selected, source, referenceDate]);
  useEffect(() => {
    if (edit && data && !data.actions[edit]) {
      setEdit(undefined);
      setNotice('办理权限已变更，已重新读取。');
    }
  }, [data, edit]);
  const browse = useObjectNavigation(navigatePlan, planPath, id, fromPay ? planPath : back,
    !!data && !creating && !source && referenceDate === undefined && !choosing && !fromPay, undefined, !!read.error);
  const time = snapshot?.recordedAt;
  return (
    <RecordPage
      identity={
        <>
          <RecordBackButton component={Link} to={back} state={fromPay && location.state?.logVisit ? {logVisit:location.state.logVisit} : undefined} label={fromPay ? '返回员工薪酬' : undefined} />
          {visibleCode && <Typography>{visibleCode}</Typography>}
          {canEdit && !editing && (
            <IconButton size="small"
              ref={moreButton} aria-label="更多操作"
              aria-haspopup="menu"
              aria-expanded={!!anchor}
              onClick={(e) => {
                setAnchor(e.currentTarget);
              }}
            >
              <MoreVertIcon />
            </IconButton>
          )}
        </>
      }
      actions={
        editing ? (
          <Box ref={setHost} sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }} />
        ) : (
          canEdit &&
          data.actions.ADD && (
            <Button size="small"
              variant="contained"
              disabled={window?.available === false}
              ref={addButton} onClick={() => start('ADD')}
            >
              {addLabel}
            </Button>
          )
        )
      }
      navigation={!!data && browse.available && !source && !fromPay && referenceDate === undefined && !creating && !choosing && (
        <RecordPager counter={browse.counter} previous={browse.previous} next={browse.next}
          focusOnMount={location.state?.recordPagerFocus} disabled={!!editing || browse.busy}
          onChange={direction => void browse.move(direction)} />
      )}
      bodyLabel="薪酬计划资料"
      ready={valid}
      busy={!valid && !errors}
      notices={
        <>
          <Menu open={!!anchor} anchorEl={anchor} onClose={() => setAnchor(null)}>
            {data &&
              Object.keys(data.actions)
                .filter((a) => a !== 'ADD')
                .map((a) => (
                  <MenuItem key={a} disabled={data.windows[a]?.available === false} onClick={() => start(a as Action)}>
                    {actionLabel[a as Action]}
                  </MenuItem>
                ))}
          </Menu>
        </>
      }
    >
      {browse.error && !source && !fromPay && <Alert severity="info" action={<Button onClick={browse.retry}>重试</Button>}>{browse.error}</Alert>}
      {data?.selectedRecordIsFuture && !source && referenceDate === undefined && !editing && <Alert severity="info">所选记录尚未生效。</Alert>}
      {notice && (
        <Alert severity="info" onClose={() => setNotice('')}>
          {notice}
        </Alert>
      )}
      {referenceDate !== undefined && !source && !creating && <Typography>制度业务日 {referenceDate}（只读）</Typography>}
      {params.get('receipt') && referenceDate === undefined && !editing && !source && <ConfigurationReceipt kind="plan" submission={params.get('receipt')!} objectId={id} back={back} />}
      {errors && (
        <Alert
          severity="error"
          action={
            <Button
              onClick={() => {
                read.refresh();
                onDate.refresh();
                log.refresh();
                context.refresh();
              }}
            >
              重试
            </Button>
          }
        >
          {errors}
        </Alert>
      )}
      {missing && !historyTab && <ConfigurationSelection identity={JSON.stringify([id,selected])} read={() => readPlan(id)} select={recordId => update({selectedRecordId:recordId,chooseRecord:undefined})}/>}
    {source && errors && <Button onClick={returnToLog}>返回变更日志</Button>}
      {!errors && !valid && <Typography role="status">正在读取…</Typography>}
      {valid && (
        <ObjectDetailSheet
          identity={
            <ObjectDetailIdentity
              icon={<PaymentsOutlinedIcon />}
              title={title}
              summary={creating ? planTitle : [planTitle, visibleCode].filter(Boolean).join(' · ')}
            />
          }
          tabs={
            !editing &&
            !source && hasHistory && (
              <Tabs
                aria-label="薪酬计划详情"
                value={historyTab ? 'history' : 'basic'}
                onChange={(_, value) => update({ tab: value === 'history' ? value : undefined })}
              >
                <Tab id="plan-basic-tab" aria-controls="plan-basic-panel" label="基本资料" value="basic" />
                {hasHistory && <Tab id="plan-history-tab" aria-controls="plan-history-panel" label="变更日志" value="history" />}
              </Tabs>
            )
          }
          timeline={
            !editing &&
            !source &&
            !historyTab &&
            data &&
            data.dates.length > 0 && (
              <EffectiveDates
                dates={data.dates.map((d) => d.effectiveDate)}
                selected={current?.effectiveDate}
                onSelect={(day) =>
                  update({
                    selectedRecordId: data.dates.find((d) => d.effectiveDate === day)?.recordId,
                    focus: undefined,
                  })
                }
              />
            )
          }
        >
          <ObjectViewPanels prefix="plan" values={!editing && !source && hasHistory ? ['basic', 'history'] : []} selected={historyTab ? 'history' : 'basic'}>
          {readyToEdit ? (
            <PlanEditor
              recovered={recovery.input}
              key={JSON.stringify([id, editing, data?.record.recordId])}
              session={session}
              detail={data}
              defaultDate={defaultDate ?? ''}
              fields={fields}
              action={editing}
              units={context.data?.units ?? data?.units ?? {}}
              scopeDimensions={context.data?.scopeDimensions ?? data?.scopeDimensions ?? []}
              host={host}
              onCancel={cancel}
              onReload={reload}
              onRefresh={refreshEditor}
              onSaved={save}
            />
          ) : source ? (
            <>
              <HistoryNotice
                label="返回变更日志"
                onReturn={returnToLog}
              />
              {time && (
                <Typography component="p">
                  <time dateTime={time}>{recordedTime(time)}</time>
                </Typography>
              )}
              {current && <PlanFacts record={current} code={visibleCode} historical />}
            </>
          ) : historyTab ? (
            <PlanLog focus={logFocus}
              items={log.data?.items ?? []}
              link={(version, side) => {
                const next = new URLSearchParams(params);
                next.set('sourceVersion', version);
                if (side) next.set('side', side);
                else next.delete('side');
                return planPath + '/' + id + '?' + next;
              }}
            />
          ) : (
            current && <PlanFacts record={current} code={visibleCode} planId={data ? id : undefined} />
          )}
        </ObjectViewPanels>
        </ObjectDetailSheet>
      )}
    </RecordPage>
  );
}
