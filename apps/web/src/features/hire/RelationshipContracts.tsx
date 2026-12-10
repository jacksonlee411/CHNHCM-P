import { useLocation, useSearchParams } from 'react-router-dom';
import {createPortal} from 'react-dom';
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Box, Button, Stack, Typography } from '@mui/material';
import { api, ApiError, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { useRead, message } from '../personnel/api';
import { useRuleSubmission } from '../readiness/useRuleSubmission';
import { lastDutyDay } from './ActualDutyFields';

type Command=Models['EmploymentContractCommand'];
type Contract=Models['EmploymentContract'];
const labels={sign:'订立合同',renew:'续订合同',end:'终结合同'};

export function RelationshipContracts({view,session,draft,update,begin,cancel,finish,actionSlot}:{
  actionSlot: HTMLElement | null;
  view:{employment:string;assignment?:string;sourceVersion?:string;businessAt?:string;employerName?:string};session:Models['Principal'];draft?:Command;update:(v:Command)=>void;
  begin:(cmd:Command,button:HTMLButtonElement)=>void;cancel:()=>void;finish:()=>void;
}) {
  const formId=useId();
  const { state } = useLocation();
  const [params, setParams] = useSearchParams();
  const chosen = params.get('contract') || '';
  const lastFocused = useRef('');
  const waitingForRow = useRef('');
  const select = (id: string, alreadyFocused = false) => {
    if (alreadyFocused) lastFocused.current = id;
    const next = new URLSearchParams(params);
    if (id) next.set('contract', id);
    else next.delete('contract');
    if (next.toString() !== params.toString()) setParams(next, { state });
  };
  const [error,setError]=useState('');
  const [notice,setNotice]=useState('');
  const alert=useRef<HTMLDivElement>(null);
  const list=useRead(JSON.stringify([view.employment,view.assignment,view.businessAt,view.sourceVersion]),async()=>{
    const params={path:{id:view.assignment || view.employment},query:{businessAt:view.businessAt || undefined}};
    return view.assignment
      ? unwrap(await api.GET('/api/v1/assignments/{id}/contracts',{params}))
      : unwrap(await api.GET('/api/v1/employments/{id}/contracts',{params}));
  });
  const items=list.data?.items??[];
  const current=items.find(c=>c.id===chosen);
  // 快速后退可能发生在下一帧之前，选中合同和归焦须在同一次提交完成。
  useLayoutEffect(() => {
    if (!chosen) lastFocused.current = '';
    if (draft || !current) {
      waitingForRow.current = draft ? '' : chosen;
      return;
    }
    const wasWaiting = waitingForRow.current === current.id;
    waitingForRow.current = '';
    if (lastFocused.current === current.id) return;
    const button = document.getElementById('contract-' + current.id);
    if (button) {
      const active = document.activeElement;
      // 读回期间，经办人可能已用键盘移到别处。
      if (!wasWaiting || !active || active === document.body) button.focus();
      lastFocused.current = current.id;
    }
  }, [current, chosen, draft]);
  const header={'X-CSRF-Token':session.csrf};
  const submission=useRuleSubmission<Command,Models['ContractReceipt']>('employment-contract',session,{
    send:async(body,key)=>{
      const params={path:{id:view.assignment || view.employment},header:{...header,'Idempotency-Key':key}};
      return view.assignment
        ? unwrap(await api.POST('/api/v1/assignments/{id}/contracts',{params,body}))
        : unwrap(await api.POST('/api/v1/employments/{id}/contracts',{params,body}));
    },
    resolve:async(sub)=>unwrap(await api.POST('/api/v1/employment-contracts/submissions/{sub}/resolve',{params:{path:{sub},header}})),
    finished:(r,recovery)=>{
      if(r.outcome!=='accepted'){setError('原号已确认未执行。');return}
      setError('');
      list.invalidate();
      if (recovery === 'other' && (draft || !items.some(c => c.id === r.id))) return;
      finish();
      lastFocused.current = '';
      select(r.id ?? '');
      setNotice(recovery ? '已查回原合同办理。' : '合同办理已保存。');
    },
    failed: e => {
      setError(message(e));
      if (e instanceof ApiError && [403, 404, 409].includes(e.status)) list.refresh();
    },
  });
  useEffect(()=>{submission.start()},[submission.start]);
  useEffect(()=>{if(error)alert.current?.focus()},[error]);
  useEffect(() => {
    if (draft && (list.data?.canManage === false || list.status === 403 || list.status === 404)) finish();
  }, [draft, list.data?.canManage, list.status, finish]);
  const edit=(op:Command['operation'],b:HTMLButtonElement,c?:Contract)=>{
    const expected=list.data?.sourceVersion || view.sourceVersion;
    const day=view.businessAt || list.data?.businessAt;
    if (!expected || !day) return;
    setError('');setNotice('');submission.start();
    begin({operation:op,expectedSourceVersion:expected,expectedServiceVersion:list.data?.serviceVersion || undefined,ref:c?{id:c.id,version:c.version}:undefined,
      ...(op==='end'?{firstInactive:day}:{signed:day,from:op==='renew'?c?.firstInactive||c?.until||day:day})},b);
  };
  const available=!!draft && (draft.operation==='end'?!!draft.firstInactive&&!!draft.basis?.trim():!!draft.number?.trim()&&!!draft.signed&&!!draft.from);
  return <Stack spacing={1.5}>
    <Typography component="h3">工作关系合同</Typography>
    {view.employerName && <ObjectDetailField label="用人单位">{view.employerName}</ObjectDetailField>}
    {list.error && <Alert severity="error" action={<Button onClick={list.refresh}>重试</Button>}>{list.error}</Alert>}
    {draft && list.data?.canManage ? <Box id={formId} component="form" onSubmit={e=>{e.preventDefault();if(available&&!submission.busy)void submission.submit(draft)}}>
      <Stack spacing={1.5}>
        <Typography component="h4">{labels[draft.operation]}</Typography>
        {draft.ref && <ObjectDetailField label="原合同">{items.find(c=>c.id===draft.ref?.id)?.number}</ObjectDetailField>}
        {draft.operation==='end'?<>
          <ObjectTextField label="合同首个无效日" type="date" required value={draft.firstInactive??''} onChange={e=>update({...draft,firstInactive:e.target.value})}/>
          <ObjectTextField label="合同终结依据" required value={draft.basis??''} onChange={e=>update({...draft,basis:e.target.value})}/>
        </>:<>
          <div className="object-detail-columns"><ObjectDetailSection title="签约信息"><ObjectTextField label="合同编号" required value={draft.number??''} onChange={e=>update({...draft,number:e.target.value})}/>
          <ObjectTextField label="签订日" type="date" required value={draft.signed??''} onChange={e=>update({...draft,signed:e.target.value})}/>
          </ObjectDetailSection><ObjectDetailSection title="合同期间"><ObjectTextField label="合同起日" type="date" required value={draft.from??''} onChange={e=>update({...draft,from:e.target.value})}/>
          <ObjectTextField label="合同至（含当日）" type="date" value={draft.lastDay??''} onChange={e=>update({...draft,lastDay:e.target.value||undefined})}/></ObjectDetailSection></div>
        </>}
        {actionSlot && createPortal(<Stack direction="row" gap={1}><Button variant="contained" type="submit" form={formId} disabled={!available||submission.busy}>保存合同</Button><Button onClick={cancel}>取消</Button></Stack>,actionSlot)}
      </Stack>
    </Box>:<>
      <Stack direction="row" flexWrap="wrap" gap={1}>
        {items.map(c=><Button key={c.id} id={'contract-'+c.id} aria-pressed={c.id===chosen} onClick={(event)=>select(c.id,event.currentTarget===document.activeElement)}>{c.number}</Button>)}
        {list.data?.canManage && <Button id={formId+'-sign'} onClick={e=>edit('sign',e.currentTarget)}>订立合同</Button>}
      </Stack>
      {list.data && !items.length && <Typography>本关系尚无合同。</Typography>}
      {chosen && list.data && !current && <Alert severity="info">所选合同当前不可用。</Alert>}
      {current && <>
        <ObjectDetailField label="合同编号">{current.number}</ObjectDetailField>
        <ObjectDetailField label="签订日">{current.signed}</ObjectDetailField>
        <ObjectDetailField label="约定期限">{current.from} 至 {lastDutyDay(current.until)||'无固定期限'}</ObjectDetailField>
        {current.firstInactive && <ObjectDetailField label="合同首个无效日">{current.firstInactive}</ObjectDetailField>}
        {([['前任合同',current.previous],['后继合同',current.next]] as const).map(([label,id])=>id&&<ObjectDetailField key={label} label={label}><Button onClick={()=>select(id)}>{items.find(c=>c.id===id)?.number}</Button></ObjectDetailField>)}
        {current.processes.map(p=><ObjectDetailField key={p.version} label={labels[p.operation]}>{p.businessDate} · {p.basis} · {p.operator} · <time dateTime={p.recordedAt}>{recordedTime(p.recordedAt)}</time>
          {p.hrService && <Box>办理时的 HR 服务归属：{p.hrService.subareaName || p.hrService.areaName || p.hrService.subareaId || p.hrService.areaId}</Box>}
        </ObjectDetailField>)}
        {list.data?.canManage && <Stack direction="row" gap={1} flexWrap="wrap">
          {current.canRenew && <Button id={formId+'-renew'} onClick={e=>edit('renew',e.currentTarget,current)}>续订合同</Button>}
          {current.canEnd && <Button id={formId+'-end'} onClick={e=>edit('end',e.currentTarget,current)}>终结合同</Button>}
        </Stack>}
      </>}
    </>}
    {(error||notice) && <Alert ref={alert} tabIndex={-1} severity={error?'error':'success'}>{error||notice}</Alert>}
    {submission.storageError && <Alert severity="error">无法保存提交号，请恢复浏览器存储后办理。</Alert>}
    {submission.pending.map(p=><Button key={p.submissionId} onClick={()=>void submission.recover(p)}>查回合同办理</Button>)}
  </Stack>;
}
