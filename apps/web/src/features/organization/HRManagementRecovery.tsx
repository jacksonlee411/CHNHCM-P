import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Alert, Button } from '@mui/material';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import { ownedReference, submissionChannel, type Pending } from '../../shared/dated/submission';
import { catalogDetail, catalogReceipt, hrCatalogItems } from './hrManagementApi';

export const hrCatalogSubmissions=submissionChannel('hr-management-catalog','chnhcm-hr-management-submissions');
export function HRManagementRecovery({session}:{session:Models['Principal']}) {
  const [entries,setEntries]=useState<Pending[]>([]),[error,setError]=useState(''),[original,setOriginal]=useState('');
  useEffect(()=>{
    const sync=()=>{
      try{setEntries(hrCatalogSubmissions.read().filter(p=>ownedReference(p,session)&&!hrCatalogSubmissions.busy(p)));}
      catch{setError('上次目录保存进度暂时无法读取');}
    };
    sync();return hrCatalogSubmissions.watch(sync);
  },[session.instanceId,session.subjectId]);
  const check=async(p:Pending)=>{
    if(!hrCatalogSubmissions.lock(p))return;
    const current=sessionGuard();setError('');
    try{
      const receipt=await catalogReceipt(p.submissionId);
      const item=await catalogDetail(receipt.id,receipt.sourceVersion);
      if(current()){
        const menu=hrCatalogItems[item.parentId?1:0];
        const event=item.history.find(e=>e.sourceVersion===receipt.sourceVersion&&e.recordId===receipt.recordId&&e.revision===receipt.revision);
        if(!event)throw new Error('尚未查回这笔办理的对应修订');
        const version=event.action==='delete'?event.previousVersion:event.sourceVersion;
        if(!version)throw new Error('尚未查回删除前的原版本');
        const query=new URLSearchParams({sourceVersion:version,selectedRecordId:event.recordId});
        setOriginal(menu.path+'/'+item.id+'?'+query);
        hrCatalogSubmissions.forget(p);
      }
    }catch(e){
      if(current())setError(e instanceof ApiError&&e.status===404?'尚未查到这笔目录请求的回执。':e instanceof Error?e.message:'核对失败，请重试');
    }finally{hrCatalogSubmissions.unlock(p);}
  };
  return <>{entries.map(p=><Alert key={p.submissionId} severity="warning" action={<Button onClick={()=>void check(p)}>核对原请求</Button>}>目录保存结果待核对　{p.submissionId}</Alert>)}
    {error&&<Alert severity="info" onClose={()=>setError('')}>{error}</Alert>}
    {original&&<Alert severity="success" onClose={()=>setOriginal('')}><Link to={original}>查看目录办理原件</Link></Alert>}</>;
}
