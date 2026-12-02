import { MenuItem, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { useRead } from '../personnel/api';
import { TransferTarget, type JobDraft } from './AssignmentRecordForm';

export function lastDutyDay(until?:string) {
  if (!until) return '';
  const date=new Date(until+'T00:00:00Z');
  date.setUTCDate(date.getUTCDate()-1);
  return date.toISOString().slice(0,10);
}

export type DutySource = {
  label: string;
  dispatch?: Models['DecisionRef'];
  observation?: Models['DutyRef'];
};

export function originalDutySource(duty?: Models['RecordedDuty']): DutySource | undefined {
  if (duty?.id && duty.version) {
    return {label: [duty.issuer, duty.number].join(' · '), observation: {id: duty.id, version: duty.version}};
  }
  if (duty?.dispatch) return {label: duty.dispatchNumber ?? '', dispatch: duty.dispatch};
}

export function DutyOriginal({evidence}: {evidence: Models['RecordedDuty']}) {
  return <>
    <ObjectDetailField label="实际履职期间">{evidence.from} 至 {lastDutyDay(evidence.until) || '持续履职'}</ObjectDetailField>
    {evidence.dispatchNumber && <ObjectDetailField label="派岗决定">{evidence.dispatchNumber}</ObjectDetailField>}
    {evidence.number && <ObjectDetailField label="出勤原件">{evidence.issuer} · {evidence.number}</ObjectDetailField>}
    {evidence.version && <ObjectDetailField label="出勤原件修订">{evidence.version}</ObjectDetailField>}
    <ObjectDetailField label="履职核实至">{evidence.observedThrough}</ObjectDetailField>
  </>;
}

export function DutyUsage({position,day,version}:{position:string;day:string;version:string}) {
  const read=useRead(JSON.stringify([position,day,version]),async()=>unwrap(await api.GET('/api/v1/positions/{id}/replenishment',{params:{path:{id:position},query:{businessAt:day}}})));
  const v=read.data;
  if (!v && !read.error) return <ObjectDetailField label="岗位用量">正在读取…</ObjectDetailField>;
  if(v?.quota==null||v.occupied==null||v.excess==null)return null;
  return <ObjectDetailField label="岗位用量">核定 {v.quota} · 实占 {v.totalOccupied??v.occupied} · 超编 {v.excess}</ObjectDetailField>;
}

function sourceKey(source?: DutySource) {
  if (!source) return '';
  return JSON.stringify(source.observation ?? source.dispatch);
}

export function ActualDutyFields({draft, update, view, csrf}: {
  draft: JobDraft;
  update: (draft: JobDraft) => void;
  view: Models['AssignmentView'];
  csrf: string;
}) {
  const read = useRead(view.assignment, async () => unwrap(await api.GET('/api/v1/assignments/{id}/duty-sources',
    {params: {path: {id: view.assignment}}})));
  const sources: DutySource[] = [];
  for (const decision of read.data?.decisions ?? []) {
    if (decision.position?.id === draft.position?.id && decision.position) {
      sources.push({label: decision.number, dispatch: decision.ref});
    }
  }
  for (const observation of read.data?.observations ?? []) {
    if (observation.position === draft.position?.id) {
      sources.push({label: [observation.issuer, observation.number].join(' · '),
        observation: {id: observation.id, version: observation.version}});
    }
  }
  const selected = sourceKey(draft.dutySource);
  if (draft.dutySource && !sources.some(option => sourceKey(option) === selected)) sources.push(draft.dutySource);
  const observation = read.data?.observations.find(item =>
    item.id === draft.dutySource?.observation?.id && item.version === draft.dutySource.observation.version
  );
  return <>
    <ObjectTextField type="date" required label="实际履职开始日" value={draft.day}
      onChange={e => update({...draft, day: e.target.value})}/>
    <TransferTarget kind="position" draft={draft} assignment={view.assignment} csrf={csrf}
      change={position => update({...draft, position, dutySource: position?.id === draft.position?.id ? draft.dutySource : undefined})}/>
    <ObjectTextField type="date" label="最后履职日" value={draft.dutyLastDay ?? ''}
      onChange={e => update({...draft, dutyLastDay: e.target.value || undefined})}/>
    {sources.length > 0 && <ObjectTextField select label="引用已有资料" value={selected}
      onChange={e => update({...draft, dutySource: sources.find(option => sourceKey(option) === e.target.value)})}>
      <MenuItem value="">不引用</MenuItem>
      {sources.map(option => <MenuItem key={sourceKey(option)} value={sourceKey(option)}>{option.label}</MenuItem>)}
    </ObjectTextField>}
    {observation && <>
      <ObjectDetailField label="原件出勤期间">{observation.from} 至 {lastDutyDay(observation.until) || '持续出勤'}</ObjectDetailField>
      <ObjectDetailField label="出勤原件修订">{observation.version}</ObjectDetailField>
    </>}
    {read.error && <Typography role="alert" color="error">履职资料读取失败：{read.error}</Typography>}
  </>;
}
