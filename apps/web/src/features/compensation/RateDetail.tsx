import { ConfigurationSelection } from './ConfigurationSelection';
import { PolicyDateQuery } from './PolicyDateQuery';
import { ConfigurationReceipt } from './Recovery';
import { payReturn } from './basePay';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import PaymentsOutlinedIcon from '@mui/icons-material/PaymentsOutlined';
import MoreVertIcon from '@mui/icons-material/MoreVert';
import { Alert, Box, Button, IconButton, Menu, MenuItem, Tab, Tabs, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { EffectiveDates, HistoryNotice, ObjectDetailField, ObjectDetailIdentity, ObjectDetailSection, ObjectDetailSheet, ObjectViewPanels,
  RecordBackButton, RecordPage, SourceExplanation, recordedTime } from '@chnhcm/ui';
import { useMaintenanceSearchParams, usePageTitle } from '../../shared/navigation';
import { useLogReturn } from '../../shared/dated/OperationLog';
import { useRead } from '../../shared/useRead';
import { paths as staffingPaths } from '../staffing/api';
import { RateEditor, type RateDraftBackup } from './RateEditor';
import { useDraftRecovery } from './useDraftRecovery';
import { RateLog } from './RateLog';
import { actionLabel, amountKeys, amountLabels, createContext, formLabels, frequencies, gradeLabel, money, moneyUnit, rateDetail, rateOnDate, rateHistory, ratePath,
  rateTitle, statusLabels, type Action, type Principal, type RateRecord, type Receipt } from './rates';

function RateFacts({ record, currency, frequency, precision }: { record: RateRecord; currency?: string; frequency?: string; precision?: number }) {
  const here = useLocation();
  const grade = record.grade, origin = record.adopted, f = frequencies[frequency ?? ''];
  return <><ObjectDetailSection title="职级与计量口径"><div className="object-detail-columns">
    {grade && <ObjectDetailField label="职级">{gradeLabel(record)}</ObjectDetailField>}
    {currency && <ObjectDetailField label="币种">{currency === 'CNY' ? '人民币（CNY）' : currency}</ObjectDetailField>}
    {f && <ObjectDetailField label="约定频率">{f.name}</ObjectDetailField>}
    {f && currency && <ObjectDetailField label="计量口径">{moneyUnit(currency,frequency)}</ObjectDetailField>}
    {precision !== undefined && <ObjectDetailField label="金额小数位数">{precision}</ObjectDetailField>}
  </div></ObjectDetailSection>
    <ObjectDetailSection title="标准金额"><div className="object-detail-columns">
      {record.form && <ObjectDetailField label="标准形式">{formLabels[record.form]}</ObjectDetailField>}
      {amountKeys.map(k => record[k] !== undefined && <ObjectDetailField key={k} label={amountLabels[k]}>{money(record[k])}</ObjectDetailField>)}
    </div></ObjectDetailSection>
    <ObjectDetailSection title="生效记录"><div className="object-detail-columns">
      {record.effectiveDate && <ObjectDetailField label="生效日期">{record.effectiveDate}</ObjectDetailField>}
      {record.endInclusive && <ObjectDetailField label="适用至">{record.endInclusive}</ObjectDetailField>}
      {record.status && <ObjectDetailField label="记录状态">{statusLabels[record.status]}</ObjectDetailField>}
      {record.operation && <ObjectDetailField label="操作类型">{actionLabel[record.operation as Action]}</ObjectDetailField>}
      {record.reason && <ObjectDetailField label="办理原因">{record.reason}</ObjectDetailField>}
    </div></ObjectDetailSection>
    {origin && grade && <SourceExplanation><Typography>保存时采用的职级为 {gradeLabel(record)}{origin.businessAt && `，业务日为 ${origin.businessAt}`}。</Typography>
      {origin.open && <Link to={staffingPaths.grade + '/' + grade.id + '?' + new URLSearchParams({ sourceVersion: origin.sourceVersion, selectedRecordId: origin.recordId, back: here.pathname + here.search })}>查看当时的职级记录</Link>}</SourceExplanation>}</>;
}

export function RateDetailPage({ session, creating = false }: { session: Principal; creating?: boolean }) {
  const route = useLocation();
  const [leaving, setLeaving] = useState<string>();
  useLayoutEffect(() => setLeaving(undefined), [route.key]);
  const { id = '' } = useParams(), navigate = useNavigate();
  const [params, setParams] = useMaintenanceSearchParams(ratePath);
  const candidate = params.get('back') ?? ratePath;
  const fromPlan = /^\/settings\/compensation\/plans\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(candidate.split('?')[0]);
  const fromPay = payReturn(candidate);
  const back = fromPay || candidate.split('?')[0] === ratePath || fromPlan ? candidate : ratePath;
  const selected = params.get('selectedRecordId') || undefined, source = params.get('sourceVersion') || undefined;
  const day = params.get('referenceDate') ?? undefined;
  const [editor, setEdit] = useState<{ action: Action; id: string; recordId: string }>(), [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [host, setHost] = useState<HTMLDivElement | null>(null), [notice, setNotice] = useState('');
  const moreButton = useRef<HTMLButtonElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const edit = editor?.action;
  const target = selected ?? (editor?.id === id ? editor.recordId : undefined);
  const editing = creating ? 'CREATE' : edit;
  const choosing = params.get('chooseRecord') === '1';
  const context = useRead(creating ? 'create' : undefined, createContext);
  const read = useRead(!creating && !choosing && !source && day === undefined && id && leaving !== route.key ? JSON.stringify([id, target]) : undefined, () => rateDetail(id, target), 'fresh');
  const onDate = useRead(!creating && !source && day !== undefined && id ? JSON.stringify([id,day]) : undefined, () => rateOnDate(id,day!), 'fresh');
  const restoreDateFocus = useRef(false);
  useEffect(() => {
    if (restoreDateFocus.current && read.data && day === undefined) {
      document.getElementById('rate-check-date')?.focus();
      restoreDateFocus.current = false;
    }
  }, [read.data,day]);
  const data = read.data;
  const inLog = params.get('tab') === 'history';
  const missing = !creating && !source && day === undefined && (choosing || read.status === 404);
  const log = useRead(!creating && id && !editing && (source || day === undefined && (inLog || missing)) ?
    JSON.stringify([id,selected,source,inLog]) : undefined, () => rateHistory(id, source), 'fresh');
  const hasHistory = !!(data?.history || log.data && !source);
  const historyTab = !editing && inLog && hasHistory;
  const logFocus = useLogReturn(source, params.get('side'), inLog, !!log.data || (!!data && !data.history));
  const snapshot = source ? log.data?.items[0] : undefined;
  const current = source ? params.get('side') === 'before' ? snapshot?.before : snapshot?.after ?? snapshot?.before : onDate.data?.record ?? data?.record;
  const title = creating ? '新建' + rateTitle : current && gradeLabel(current) || rateTitle;
  usePageTitle(title);
  const update = (values: Record<string,string | undefined>, replace = false) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(values)) { if (v) next.set(k, v); else next.delete(k); }
    if (next.get('selectedRecordId') !== params.get('selectedRecordId')) {
      flushSync(() => setLeaving(route.key));
    }
    setParams(next, { replace, flushSync: true });
  };
  const returnToLog = () => update({ sourceVersion: undefined, side: undefined, tab: 'history' });
  const canEdit = !source && !!data && Object.keys(data.actions).length > 0;
  const start = (action: Action) => {
    if (!data) return;
    setAnchor(null); setEdit({ action, id, recordId: data.record.recordId }); setNotice('');
  };
  const cancel = () => {
    if (creating) { navigate(back); return; }
    setEdit(undefined);
    requestAnimationFrame(() => (edit === 'ADD' ? addButton : moreButton).current?.focus());
  };
  const reload = () => { setEdit(undefined); read.invalidate(); context.invalidate(); setNotice('权限或资料已变更，已重新读取。'); };
  const save = (r: Receipt) => {
    if (!r.objectId) { reload(); return; }
    setEdit(undefined);
    const target = r.deleted ? r.applicable?.recordId : r.recordId;
    const next = new URLSearchParams({ back, receipt: r.submissionId });
    if (target) next.set('selectedRecordId', target);
    if (r.deleted && !target && r.originalSource && r.openOriginal) {
      next.set('sourceVersion', r.originalSource); next.set('side', 'before');
    }
    setNotice(r.deleted ? (r.businessAt && r.openOriginal && !r.applicable ? '已删除所选记录，该日没有适用版本' : '已删除所选记录') : r.outcome === 'no_change' ? '资料没有变化' : '已保存');
    navigate(ratePath + '/' + r.objectId + '?' + next, { replace: creating });
    read.invalidate();
  };
  const fields = (creating ? context.data?.writable : editing && data?.actions[editing]) || [];
  const readyToEdit = editing && (creating ? !!context.data : !!data?.actions[editing] && !source);
  const defaultDate = creating ? context.data?.defaultEffectiveDate : editing === 'DELETE' ? data?.record.effectiveDate : data?.windows[editing ?? '']?.default;
  const window = data?.windows.ADD, at = data?.dates.findIndex(n => n.recordId === data.record.recordId) ?? -1;
  const addLabel = data && at >= 0 && at < data.dates.length - 1 ? '插入记录' : '新增记录';
  const errors = context.error || onDate.error || (!missing && read.error) || ((source || inLog) && log.error) || (source && log.data && !current ? '所选资料不可用' : undefined);
  const valid = creating ? !!context.data : !!current || !!log.data || missing;
  const recovery = useDraftRecovery<RateDraftBackup>(JSON.stringify([id, target, editing]), !!readyToEdit,
    [401, 403, 404].includes((creating ? context : read).status ?? 0));
  const refreshEditor = (input: RateDraftBackup, denied = false) => {
    recovery.remember(input);
    read.invalidate(); context.invalidate(); log.invalidate();
    if (denied) setNotice('办理权限已变更，已重新读取当前可维护的资料。');
  };
  useEffect(() => { setEdit(undefined); setAnchor(null); }, [id, selected, source]);
  useEffect(() => {
    if (edit && data && !data.actions[edit]) {
      setEdit(undefined); setNotice('办理权限已变更，已重新读取。');
    }
  }, [data, edit]);
  const dateQuery = <PolicyDateQuery key={JSON.stringify([day, current?.recordId, current?.effectiveDate])} buttonId="rate-check-date" referenceDate={day} selectedDate={current?.effectiveDate}
    onSelect={referenceDate => {
      if (referenceDate) update({ referenceDate, selectedRecordId: selected ?? data?.record.recordId });
      else if (day !== undefined) {
        restoreDateFocus.current=!!selected;
        update({referenceDate:undefined,chooseRecord:selected ? undefined : '1'});
      }
    }} />;
  const time = snapshot?.recordedAt;
  return <RecordPage identity={<><RecordBackButton component={Link} to={back} state={fromPay && route.state?.logVisit ? {logVisit:route.state.logVisit} : undefined} label={fromPay ? '返回员工薪酬' : fromPlan ? '返回薪酬计划' : undefined} />{current?.grade?.code && <Typography>{current.grade.code}</Typography>}
    {canEdit && !editing && <IconButton size="small" ref={moreButton} aria-label="更多操作" aria-haspopup="menu" aria-expanded={!!anchor} onClick={e => { setAnchor(e.currentTarget); }}><MoreVertIcon /></IconButton>}</>}
    actions={editing ? <Box ref={setHost} sx={{ display:'flex', gap:1, flexWrap:'wrap' }} /> :
      canEdit && data.actions.ADD && <Button size="small" variant="contained" disabled={window?.available === false} ref={addButton} onClick={() => start('ADD')}>{addLabel}</Button>}
    navigation={null}
    bodyLabel="职级薪酬标准资料"
    ready={valid}
    busy={!valid && !errors}
    notices={
      <>
        <Menu open={!!anchor} anchorEl={anchor} onClose={() => setAnchor(null)}>{data && Object.keys(data.actions).filter(a => a !== 'ADD').map(a =>
          <MenuItem key={a} disabled={data.windows[a]?.available === false} onClick={() => start(a as Action)}>{actionLabel[a as Action]}</MenuItem>)}</Menu>
      </>
    }
  >
    {notice && <Alert severity="info" onClose={() => setNotice('')}>{notice}</Alert>}
    {params.get('receipt') && !editing && !source && <ConfigurationReceipt kind="rate" submission={params.get('receipt')!} objectId={id} back={back} />}
    {errors && <Alert severity="error" action={<Button onClick={() => { read.refresh(); log.refresh(); onDate.refresh(); context.refresh(); }}>重试</Button>}>{errors}</Alert>}
    {day !== undefined && !source && <Typography>制度业务日 {day}（只读）</Typography>}
    {onDate.code === 'M09_NO_APPLICABLE_VERSION' && dateQuery}
    {missing && !historyTab && <ConfigurationSelection identity={JSON.stringify([id,selected])} read={() => rateDetail(id)} select={recordId => update({selectedRecordId:recordId,chooseRecord:undefined})}/>}
    {source && errors && <Button onClick={returnToLog}>返回变更日志</Button>}
    {!errors && !valid && <Typography role="status">正在读取…</Typography>}
    {valid && <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<PaymentsOutlinedIcon />} title={title}
      summary={creating ? rateTitle : [rateTitle, (snapshot ?? onDate.data ?? data)?.currency, frequencies[(snapshot ?? onDate.data ?? data)?.frequency ?? '']?.unitName,
        current?.effectiveDate && data && current.effectiveDate > data.today ? '尚未生效' : undefined].filter(Boolean).join(' · ')} />}
      tabs={!editing && !source && hasHistory && <Tabs aria-label="职级薪酬标准详情" value={historyTab ? 'history' : 'basic'} onChange={(_, value) => update({ tab: value === 'history' ? value : undefined })}>
        <Tab id="rate-basic-tab" aria-controls="rate-basic-panel" label="基本资料" value="basic" />{hasHistory && <Tab id="rate-history-tab" aria-controls="rate-history-panel" label="变更日志" value="history" />}</Tabs>}
      timeline={!editing && !source && !historyTab && data && data.dates.length > 0 && <EffectiveDates dates={data.dates.map(d => d.effectiveDate)} selected={current?.effectiveDate}
        onSelect={day => update({ referenceDate: undefined, selectedRecordId: data.dates.find(d => d.effectiveDate === day)?.recordId })}/>}
    >
      <ObjectViewPanels prefix="rate" values={!editing && !source && hasHistory ? ['basic', 'history'] : []} selected={historyTab ? 'history' : 'basic'}>
      {readyToEdit ? <RateEditor key={JSON.stringify([id, editing, data?.record.recordId])} recovered={recovery.input}
        session={session} returnTo={back} detail={data} defaultDate={defaultDate ?? ''} fields={fields} action={editing} units={context.data?.units}
        host={host} onCancel={cancel} onReload={reload} onRefresh={refreshEditor} onSaved={save}/> :
        source ? <><HistoryNotice label="返回变更日志" onReturn={returnToLog} />
          {time && <Typography component="p"><time dateTime={time}>{recordedTime(time)}</time></Typography>}
          {current && <RateFacts record={current} currency={snapshot?.currency} frequency={snapshot?.frequency} precision={snapshot?.precision}/>}</> :
        historyTab ? <RateLog focus={logFocus} items={log.data?.items ?? []} link={(version, side) => {
          const next = new URLSearchParams(params);
          next.set('sourceVersion',version);
          if (side) next.set('side',side); else next.delete('side');
          return ratePath + '/' + id + '?' + next;
        }}/> : current && <>{current.effectiveDate && dateQuery}<RateFacts record={current} currency={(onDate.data ?? data)?.currency} frequency={(onDate.data ?? data)?.frequency} precision={(onDate.data ?? data)?.precision}/></>}
    </ObjectViewPanels>
    </ObjectDetailSheet>}
  </RecordPage>;
}
