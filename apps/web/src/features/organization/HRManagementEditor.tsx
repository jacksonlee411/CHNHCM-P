import { useRef, useState } from 'react';
import { Alert, Autocomplete, Button, Stack, TextField, Typography } from '@mui/material';
import { useNavigate } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { RecordPage, UnsavedChangesDialog, DateField } from '@chnhcm/ui';
import { hrCatalogSubmissions } from './HRManagementRecovery';
import { ownedReference } from '../../shared/dated/submission';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { message, useRead } from '../../shared/useRead';
import { actionNames, confirmCatalogRequest, catalogSave, listCatalog, type CatalogMenu, type CatalogAction, type CatalogCommand, type CatalogRow } from './hrManagementApi';

type Props = {
  menu:CatalogMenu; session:Models['Principal']; action:CatalogAction; item?:Models['HRManagementDetail'];
  row?:Models['HRManagementRow']; context:Models['HRManagementContext']; back:string; refreshError?:string; onClose:()=>void; afterSave:()=>void;
};

function ParentField({day,selected,onSelect}:{day:string;selected:CatalogRow|null;onSelect:(v:CatalogRow|null)=>void}) {
  const [query,setQuery]=useState('');
  const [input,setInput]=useState(selected?selected.code+' · '+selected.name:'');
  const read=useRead(day&&day+'|'+query,async()=>{
    const choices:CatalogRow[]=[];
    for(let page=1;;page++){
      const list=await listCatalog('areas',{businessAt:day,search:query,page,pageSize:100});
      choices.push(...list.items.filter(v=>v.active));
      if(page*100>=list.total) return choices;
    }
  },'fresh');
  return <><Autocomplete options={read.data || []} value={selected} inputValue={input} filterOptions={v=>v}
    loading={!!day&&!read.data&&!read.error} noOptionsText="没有可选的所属范围"
    onChange={(_,value)=>{onSelect(value);setInput(value?value.code+' · '+value.name:'');setQuery('');}} isOptionEqualToValue={(a,b)=>a.id===b.id}
    onInputChange={(_,text,reason)=>{if(reason==='input'||reason==='clear'){setInput(text);setQuery(text);onSelect(null);}}}
    getOptionLabel={v=>v.code+' · '+v.name}
    renderInput={p=><TextField {...p} label="所属范围" required/>}/>
    {read.error&&<Alert severity="error">{read.error}</Alert>}</>;
}

export function HRManagementEditor({menu,session,action,item,row,context,back,refreshError,onClose,afterSave}:Props) {
  const creating=action==='create',correcting=action==='correct',deleting=action==='delete';
  const showName=creating||correcting||action==='add';
  const navigate=useNavigate();
  const originalDay=creating?context.defaultFirstDay:correcting?row?.from||'':context.businessAt;
  const originalName=creating?'':row?.name||'';
  const [day,setDay]=useState(originalDay),[code,setCode]=useState(''),[name,setName]=useState(originalName);
  const [parent,setParent]=useState<CatalogRow|null>(null);
  const [error,setError]=useState(''),[busy,setBusy]=useState(false);
  const [unknown,setUnknown]=useState(false);
  const [errorField,setErrorField]=useState<string>();
  const request=useRef<CatalogCommand|null>(null),sending=useRef(false),saved=useRef(false);
  const cancel=()=>{if(creating)void navigate(back);else onClose();};
  const dirty=code!==''||name!==originalName||day!==originalDay||!!parent||busy||unknown;
  const exit=useDraftExit(dirty,()=>saved.current,()=>{saved.current=true;});
  const success=(receipt:Models['HRManagementReceipt'])=>{
    saved.current=true;
    afterSave();
    const backQuery=back.split('?')[1];
    const query=new URLSearchParams({sourceVersion:receipt.sourceVersion});
    if(backQuery)query.set('back',backQuery);
    if(deleting&&row)query.set('businessAt',row.from);
    else query.set('selectedRecordId',receipt.recordId);
    void navigate(menu.path+'/'+receipt.id+(query.size?'?'+query:''),{replace:creating});
  };
  const makeCommand=():CatalogCommand=>({
    requestId:crypto.randomUUID(),action,
    ...(creating?{code,parentId:parent?.id}:{id:item?.id,expectedVersion:item?.sourceVersion}),
    ...((correcting||deleting)&&{recordId:row?.recordId,revision:row?.revision}),
    ...(!deleting&&{effectiveDate:day}),...(showName&&{name}),
  });
  const save=async()=>{
    if(sending.current)return;
    if(creating&&menu.kind==='subareas'&&!parent){setError('请从候选中选定所属范围');return;}
    sending.current=true;setBusy(true);setError('');setErrorField(undefined);
    const current=sessionGuard(),body=request.current||makeCommand();
    request.current=body;
    const reference={instanceRef:session.instanceId,subjectRef:session.subjectId,submissionId:body.requestId};
    let dispatched=false;
    try{
      if(hrCatalogSubmissions.read().some(p=>ownedReference(p,session)&&p.submissionId!==body.requestId)){
        setError('请先核对上次目录办理的原请求。');request.current=null;return;
      }
      if(!hrCatalogSubmissions.lock(reference,'saving'))return;
      hrCatalogSubmissions.remember(reference);
      dispatched=true;
      let receipt:Models['HRManagementReceipt']|undefined;
      if(unknown){
        const result=await confirmCatalogRequest(body.requestId,session.csrf);
        if(!current())return;
        if(result.outcome==='not_applied'){
          hrCatalogSubmissions.forget(reference);setUnknown(false);request.current=null;setError('原请求已确认为未提交，可以重新保存。');return;
        }
        receipt=result.receipt;
        if(!receipt)throw new Error('暂未取得原请求的办理回执');
      }else{receipt=await catalogSave(menu.kind,body,session.csrf);}
      if(current()&&receipt){hrCatalogSubmissions.forget(reference);success(receipt);}
    }catch(e){
      if(current()){
        const uncertain=dispatched&&(unknown||!(e instanceof ApiError)||e.status>=500);
        setUnknown(uncertain);
        setErrorField(e instanceof ApiError?e.field:undefined);
        if(!uncertain){request.current=null;hrCatalogSubmissions.forget(reference);}
        setError(uncertain?'保存结果尚未确认，请核对原请求。':message(e));
      }
    }finally{hrCatalogSubmissions.unlock(reference);sending.current=false;if(current())setBusy(false);}
  };
  const title=actionNames[action]+(creating?menu.label:'');
  return <RecordPage identity={<Typography component="h1" variant="h6">{title}</Typography>}
    bodyLabel={title} ready busy={busy} formActionsAfterBody
    actions={<><Button variant="contained" type="submit" form="hr-catalog-form" disabled={busy||(creating&&menu.kind==='subareas'&&!parent&&!unknown)}>
      {unknown?'核对原请求':deleting?'删除此记录':'保存'}</Button><Button disabled={busy} onClick={()=>exit.request(cancel)}>取消</Button></>}
    notices={<>{refreshError&&<Alert severity="warning">暂时无法刷新目录，已保留本页输入。{refreshError}</Alert>}{error&&<Alert severity="error">{error}</Alert>}</>}>
    <Stack component="form" id="hr-catalog-form" spacing={2} sx={{maxWidth:640,p:3}}
      onSubmit={e=>{e.preventDefault();void save();}}>
      <TextField label="编码" value={creating?code:item?.code||''} required disabled={!creating||unknown||busy} onChange={e=>setCode(e.target.value)}/>
      {showName?<TextField label="名称" error={errorField==='name'} helperText={errorField==='name'?error:undefined} value={name} required disabled={unknown||busy} onChange={e=>setName(e.target.value)}/>:<Typography>{row?.name}</Typography>}
      {!deleting&&<DateField label="生效日期" value={day} required disabled={unknown||busy}
        onChange={e=>{setDay(e.target.value);setParent(null);}}/>}
      {menu.kind==='subareas'&&(creating&&!busy&&!unknown?<ParentField key={day} day={day} selected={parent} onSelect={setParent}/>:<Typography>所属范围　{item?.parentCode||parent?.code}</Typography>)}
      {deleting&&<Typography>删除 {row?.from} 生效的「{row?.name}」记录</Typography>}
    </Stack>
    <UnsavedChangesDialog {...exit.dialog} pending={busy||unknown}/>
  </RecordPage>;
}
