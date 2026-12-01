import { payReturn } from './basePay';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import PaymentsOutlinedIcon from '@mui/icons-material/PaymentsOutlined';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import { Alert, Box, Button, IconButton, Menu, MenuItem, Stack, Tab, Tabs, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import {
  DateField,
  EffectiveDates,
  HistoryNotice,
  ObjectDetailIdentity,
  ObjectDetailSheet,
  ObjectViewPanels,
  RecordBackButton,
  RecordPage,
  recordedTime,
} from '@chnhcm/ui';
import { useMaintenanceSearchParams, usePageTitle } from '../../shared/navigation';
import { useLogReturn } from '../../shared/dated/OperationLog';
import { useRead } from '../../shared/useRead';
import { PlanEditor, type PlanDraftBackup } from './PlanEditor';
import { useDraftRecovery } from './useDraftRecovery';
import { PlanFacts, PlanLog } from './PlanFacts';
import { planContext, planHistory, planPath, planTitle, readPlan } from './plans';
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
  const referenceDate = params.get('referenceDate') || undefined;
  const [dateDraft, setDateDraft] = useState('');
  const [edit, setEdit] = useState<Action>(),
    [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [host, setHost] = useState<HTMLDivElement | null>(null),
    [notice, setNotice] = useState('');
  const moreButton = useRef<HTMLButtonElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const editing = creating ? 'CREATE' : edit;
  const context = useRead(creating ? 'create' : undefined, planContext);
  const read = useRead(!creating && !source && id && leaving !== location.key ? JSON.stringify([id, selected, referenceDate]) : undefined, () =>
    readPlan(id, selected, selected ? undefined : referenceDate),
  );
  const data = read.data;
  const historyTab = !editing && params.get('tab') === 'history' && data?.history;
  const inLog = params.get('tab') === 'history';
  const log = useRead(
    !creating && id && !editing && (source || historyTab) ? JSON.stringify([id, source, data?.sourceVersion]) : undefined,
    () => planHistory(id, source),
    'fresh',
  );
  const logFocus = useLogReturn(source, params.get('side'), inLog, !!log.data || (!!data && !data.history));
  const snapshot = source ? log.data?.items[0] : undefined;
  const current = source
    ? params.get('side') === 'before'
      ? snapshot?.before
      : (snapshot?.after ?? snapshot?.before)
    : data?.record;
  const visibleCode = source ? snapshot?.code : data?.code;
  const title = creating ? '新建' + planTitle : current?.name || planTitle;
  usePageTitle(title);
  const update = (values: Record<string, string | undefined>, replace = false) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(values)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    // Withdraw the previous day's source links before Router changes the address.
    if (next.get('referenceDate') !== params.get('referenceDate') ||
        next.get('selectedRecordId') !== params.get('selectedRecordId')) {
      flushSync(() => setLeaving(location.key));
    }
    setParams(next, { replace, flushSync: true });
  };
  useEffect(() => {
    if (!source && inLog && (selected || referenceDate) && read.status === 404) {
      update({ selectedRecordId: undefined, referenceDate: undefined }, true);
    }
  }, [source, inLog, selected, referenceDate, read.status]);
  const returnToLog = () => update({ sourceVersion: undefined, side: undefined, tab: 'history' });
  const canEdit = !source && !!data && Object.keys(data.actions).length > 0;
  const start = (action: Action) => {
    setAnchor(null);
    setEdit(action);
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
    const previous =
      data?.dates[
        data.dates.findIndex((node) => node.recordId === selected || node.recordId === data.record.recordId) - 1
      ]?.recordId;
    const target = editing === 'DELETE' ? previous : r.recordId;
    const next = new URLSearchParams({ back });
    if (target) next.set('selectedRecordId', target);
    setNotice(editing === 'DELETE' ? '已删除所选记录' : r.outcome === 'no_change' ? '资料没有变化' : '已保存');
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
    context.error || read.error || log.error || (source && log.data && !current ? '所选资料不可用' : undefined);
  const valid = creating ? !!context.data : source ? !!current : !!data;
  const recovery = useDraftRecovery<PlanDraftBackup>(
    JSON.stringify([id, selected, referenceDate, editing]),
    !!readyToEdit,
    !!errors,
  );
  const recoverDenied = (input: PlanDraftBackup) => {
    recovery.remember(input);
    read.invalidate();
    context.invalidate();
    log.invalidate();
    setNotice('办理权限已变更，已重新读取当前可维护的资料。');
  };
  useEffect(() => {
    setEdit(undefined);
    setAnchor(null);
  }, [id, selected, source]);
  useEffect(() => {
    if (edit && data && !data.actions[edit]) {
      setEdit(undefined);
      setNotice('办理权限已变更，已重新读取。');
    }
  }, [data, edit]);
  useEffect(() => {
    setDateDraft(referenceDate ?? data?.businessAt ?? '');
  }, [referenceDate, data?.businessAt]);
  const time = snapshot?.recordedAt;
  const dateQuery = (
    <Stack
      component="form"
      direction="row"
      alignItems="center"
      flexWrap="wrap"
      gap={1}
      sx={{ my: 1 }}
      onSubmit={(e) => {
        e.preventDefault();
        update({ referenceDate: dateDraft || undefined, selectedRecordId: undefined, focus: undefined });
      }}
    >
      <DateField label="适用日期" size="small" value={dateDraft} onChange={(e) => setDateDraft(e.target.value)} />
      <Button type="submit">查看该日</Button>
      {referenceDate && (
        <Button onClick={() => update({ referenceDate: undefined, selectedRecordId: undefined, focus: undefined })}>
          返回当前记录
        </Button>
      )}
    </Stack>
  );
  return (
    <RecordPage
      identity={
        <>
          <RecordBackButton component={Link} to={back} label={fromPay ? '返回员工薪酬' : undefined} />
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
      navigation={null}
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
      {notice && (
        <Alert severity="info" onClose={() => setNotice('')}>
          {notice}
        </Alert>
      )}
      {errors && (
        <Alert
          severity="error"
          action={
            <Button
              onClick={() => {
                read.refresh();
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
      {source && errors && <Button onClick={returnToLog}>返回变更日志</Button>}
      {read.error && referenceDate && dateQuery}
      {!errors && !valid && <Typography role="status">正在读取…</Typography>}
      {valid && (
        <ObjectDetailSheet
          identity={
            <ObjectDetailIdentity
              icon={<PaymentsOutlinedIcon />}
              title={title}
              summary={
                creating
                  ? planTitle
                  : [
                      planTitle,
                      visibleCode,
                      current?.effectiveDate && data && current.effectiveDate > data.today ? '尚未生效' : undefined,
                    ]
                      .filter(Boolean)
                      .join(' · ')
              }
            />
          }
          tabs={
            !editing &&
            !source && data?.history && (
              <Tabs
                aria-label="薪酬计划详情"
                value={historyTab ? 'history' : 'basic'}
                onChange={(_, value) => update({ tab: value === 'history' ? value : undefined })}
              >
                <Tab id="plan-basic-tab" aria-controls="plan-basic-panel" label="基本资料" value="basic" />
                {data?.history && <Tab id="plan-history-tab" aria-controls="plan-history-panel" label="变更日志" value="history" />}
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
                    referenceDate: undefined,
                    focus: undefined,
                  })
                }
              />
            )
          }
        >
          <ObjectViewPanels prefix="plan" values={!editing && !source && data?.history ? ['basic', 'history'] : []} selected={historyTab ? 'history' : 'basic'}>
          {readyToEdit ? (
            <PlanEditor
              recovered={recovery.input}
              onDenied={recoverDenied}
              key={JSON.stringify([id, editing, data?.record.recordId])}
              session={session}
              detail={data}
              defaultDate={defaultDate ?? ''}
              fields={fields}
              action={editing}
              units={context.data?.units ?? data?.units ?? {}}
              scopeDimensions={context.data?.scopeDimensions ?? data?.scopeDimensions ?? []}
              reasons={creating ? (context.data?.reasons ?? []) : (data?.reasons[editing] ?? [])}
              host={host}
              onCancel={cancel}
              onReload={reload}
              onRefresh={read.refresh}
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
            current && (
              <>
                {data?.readable.includes('effectiveDate') &&
                  current.components?.some((row) => row.method === 'GRADE_RATE') &&
                  dateQuery}
                <PlanFacts record={current} code={visibleCode} />
              </>
            )
          )}
        </ObjectViewPanels>
        </ObjectDetailSheet>
      )}
    </RecordPage>
  );
}
