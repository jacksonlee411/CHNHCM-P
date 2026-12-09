import { useLayoutEffect, useState } from 'react';
import { Alert, Button, Typography } from '@mui/material';
import { useGridApiRef, type GridColDef } from '@mui/x-data-grid';
import { Link, useLocation, useParams, useSearchParams } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { DataGridPage, ListControl, ListPager, SearchControl, RecordPage, ObjectDetailSheet, ObjectDetailIdentity,
  ObjectDetailSection, ObjectDetailField, EffectiveDates, businessPeriod, recordedTime } from '@chnhcm/ui';
import AccountTreeOutlinedIcon from '@mui/icons-material/AccountTreeOutlined';
import { useRead } from '../../shared/useRead';
import { useListKeyword } from '../../shared/useListKeyword';
import { useListReturn, usePageTitle } from '../../shared/navigation';
import { HRManagementEditor } from './HRManagementEditor';
import { actionNames, catalogDetail, hrCatalogContext, hrCatalogItems, listCatalog, type CatalogMenu, type CatalogRow, type CatalogAction } from './hrManagementApi';

type Props = { menu: CatalogMenu; session: Models['Principal'] };
const stateLabel = (row:CatalogRow) => row.effective ? (row.active ? '启用' : '停用') : '尚未生效';

export function HRManagementList({menu,session}:Props) {
  usePageTitle(menu.label);
  const [params,setParams]=useSearchParams();
  const entry=useLocation().key;
  const search=params.get('q') || '';
  const page=Math.max(0,parseInt(params.get('page') || '1')-1 || 0);
  const size=Number(params.get('size')) || 20;
  const grid=useGridApiRef();
  const read=useRead(JSON.stringify([session.instanceId,session.subjectId,menu.kind,search,page,size]),()=>listCatalog(menu.kind,{search,page:page+1,pageSize:size}),'fresh');
  const denied=read.status===401||read.status===403;
  const keyword=useListKeyword(denied?undefined:search,denied);
  const returned=useListReturn({key:'hr-management/'+session.instanceId+'/'+session.subjectId+'/'+menu.kind,ready:!!read.data,apiRef:grid,selected:denied?null:params.get('selected'),rows:read.data?.items||[],pageOffset:page*size});
  useLayoutEffect(() => {
    const clear = () => {
      keyword.edit(undefined);
      returned.clearReturn();
      const clean = new URLSearchParams(params);
      clean.delete('q');
      clean.delete('selected');
      clean.delete('page');
      if (clean.toString() !== params.toString()) setParams(clean, {replace: true});
    };
    if (denied) clear();
    // A current 401 invalidates the shell before this list can receive its response.
    window.addEventListener('chnhcm-session-invalidated', clear);
    return () => window.removeEventListener('chnhcm-session-invalidated', clear);
  }, [denied, entry, params, setParams, session.instanceId, session.subjectId, menu.kind]);
  if(denied)return <Alert severity="error" action={<Button onClick={read.refresh}>重试</Button>}>{read.error}</Alert>;
  const href=(id:string)=>{
    const back=new URLSearchParams(params);
    if(id!=='new')back.set('selected',id);
    return menu.path+'/'+id+(back.size?'?back='+encodeURIComponent(back.toString()):'');
  };
  const name=(row:CatalogRow)=><Link data-object-link className="object-name-link" to={href(row.id)} onClick={()=>returned.rememberRow(row.id)}>{row.name}</Link>;
  const columns:GridColDef<CatalogRow>[]=[
    {field:'name',headerName:'名称',flex:1,minWidth:160,renderCell:({row})=>name(row)},
    {field:'code',headerName:'编码',minWidth:140,flex:1},
    ...(menu.kind==='subareas'?[{field:'parentCode',headerName:'所属范围编码',minWidth:140,flex:1}]:[]),
    {field:'active',headerName:'状态',minWidth:110,valueGetter:(_,row)=>stateLabel(row)},
  ];
  return <DataGridPage rows={read.data?.items || []} columns={columns.map(c=>({...c,sortable:false,filterable:false}))}
    summaryColumn={{field:'summary',headerName:'目录项',renderCell:({row})=><div>{name(row)}<div>{row.code} · {stateLabel(row)}</div></div>}}
    apiRef={grid} selected={returned.selected} scrollerRef={returned.scroller} label={menu.label} empty="没有符合条件的目录项" loading={!read.data&&!read.error} ready={!!read.data}
    sortModel={[]} onSortModelChange={()=>{}} rowCount={read.data?.total || 0}
    paginationModel={{page,pageSize:size}} onPaginationModelChange={m=>{const q=new URLSearchParams(params);q.set('page',String(m.page+1));q.set('size',String(m.pageSize));q.delete('selected');keyword.carry(q);returned.clearReturn();setParams(q);}}
    toolbar={<ListControl title={menu.label} pager={<ListPager/>} action={read.data?.canMaintain&&<Button component={Link} to={href('new')} onClick={returned.remember} variant="contained">新建</Button>}
      search={<SearchControl value={keyword.text} onChange={keyword.edit} label="搜索编码或名称" onSearch={()=>{const q=new URLSearchParams(params);q.delete('selected');q.delete('page');const term=keyword.text.trim();if(term)q.set('q',term);else q.delete('q');keyword.carry(q,term);returned.clearReturn();setParams(q);}}/>}/>}
    messages={read.error&&<Alert severity="error" action={<Button onClick={read.refresh}>重试</Button>}>{read.error}</Alert>}/>;
}

export function HRManagementRecord({menu,session}:Props) {
  const {id='new'}=useParams(), creating=id==='new';
  const [q,setQuery]=useSearchParams();
  const location=useLocation();
  const source=q.get('sourceVersion')||undefined;
  const day=q.get('businessAt')||undefined;
  const read=useRead(creating?undefined:JSON.stringify([session.subjectId,id,source,day]),()=>catalogDetail(id,source,day),'preserve-on-unavailable');
  const context=useRead(session.subjectId,hrCatalogContext,'preserve-on-unavailable');
  const item=read.data;
  const chosen=q.get('selectedRecordId')||'';
  const [draft,setDraft]=useState<{action:CatalogAction; item:Models['HRManagementDetail'];row:Models['HRManagementRow']}>();
  const selected=chosen ? item?.rows.find(r=>r.recordId===chosen) : item?.rows.find(r=>r.recordId===item.selectedRecordId)||(day?undefined:item?.rows[0]);
  const [history,setHistory]=useState(false);
  const back=q.get('back');
  const list=menu.path+(back?'?'+new URLSearchParams(back):'');
  const title=creating?'新建'+menu.label:(selected?.name || item?.code || menu.label);
  usePageTitle(title);
  const feedback=context.error||read.error;
  if((feedback&&!(context.data&&(creating||item)&&(draft||creating))) || context.data&&!context.data.canRead || ((creating||draft)&&context.data&&!context.data.canMaintain) || item&&(menu.kind==='subareas')!==!!item.parentId)
    return <Alert severity="error">{feedback || '当前无法办理此目录项'}</Alert>;
  if(!context.data || (!creating&&!item))return <div role="status">正在读取目录…</div>;
  if(!draft && item && chosen && !selected)return <Alert severity="warning" action={<Button onClick={()=>{const next=new URLSearchParams(q);next.delete('selectedRecordId');setQuery(next);}}>重新选择记录</Button>}>该版本没有所选生效记录。</Alert>;
  if(creating||draft) return <HRManagementEditor key={[id,draft?.action,draft?.row.revision].join('/')} menu={menu} session={session}
    action={draft?.action||'create'} item={draft?.item} row={draft?.row} context={context.data} refreshError={feedback} back={list}
    onClose={()=>setDraft(undefined)} afterSave={()=>{setDraft(undefined);read.refresh();}}/>;
  if(!item)return null;
  const versionLink=(version:string,record?:string)=>{
    const v=new URLSearchParams(q);v.set('sourceVersion',version);
    if(record)v.set('selectedRecordId',record);else v.delete('selectedRecordId');
    return location.pathname+'?'+v;
  };
  const currentQuery=new URLSearchParams(q);currentQuery.delete('sourceVersion');
  if(selected)currentQuery.set('selectedRecordId',selected.recordId);
  const currentHref=location.pathname+(currentQuery.size?'?'+currentQuery:'');
  const operations: CatalogAction[]=selected?['add','correct',selected.active?'deactivate':'reactivate','delete']:[];
  return <RecordPage identity={<Typography component="span">{menu.label}</Typography>} bodyLabel={menu.label+'详情'} ready
    navigation={<Button component={Link} state={{restoreChildLink:true}} to={list}>返回列表</Button>}
    actions={<>{item.canMaintain&&operations.map(a=><Button key={a} onClick={()=>{if(selected)setDraft({action:a,item,row:selected});}}>{actionNames[a]}</Button>)}
      {source&&<Button component={Link} to={currentHref}>查看当前记录</Button>}</>}>
    <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<AccountTreeOutlinedIcon/>} title={title} summary={item.code}/>}
      timeline={item.rows.length>0&&<EffectiveDates dates={item.rows.map(r=>r.from)} selected={selected?.from} onSelect={d=>{const row=item.rows.find(r=>r.from===d);if(row){const next=new URLSearchParams(q);next.set('selectedRecordId',row.recordId);setQuery(next);}}}/>}>
      <ObjectDetailSection title="基本信息">
        <ObjectDetailField label="编码">{item.code}</ObjectDetailField>
        {item.parentId&&<ObjectDetailField label="所属范围"><Link to={hrCatalogItems[0].path+'/'+item.parentId}>{item.parentCode}</Link></ObjectDetailField>}
        {selected?<><ObjectDetailField label="名称">{selected.name}</ObjectDetailField>
          <ObjectDetailField label="有效期间">{businessPeriod(selected.from,selected.until||null,selected.lastDay)}</ObjectDetailField>
          <ObjectDetailField label="状态">{selected.active?'启用':'停用'}</ObjectDetailField></>:<Typography>{item.rows.length&&day?day+' 当日没有适用记录':'该版本没有生效记录'}</Typography>}
      </ObjectDetailSection>
      <Button onClick={()=>setHistory(!history)} aria-expanded={history}>变更日志</Button>
      {history&&<ObjectDetailSection title="变更日志">{item.history.map(h=><div key={h.sourceVersion}>
        <Link to={versionLink(h.sourceVersion,h.action==='delete'?undefined:h.recordId)}>{actionNames[h.action]} · {recordedTime(h.recordedAt)}</Link>
        <details><summary>办理依据</summary>
          <ObjectDetailField label="操作者">{h.subjectId}</ObjectDetailField>
          <ObjectDetailField label="生效记录">{h.recordId}</ObjectDetailField>
          <ObjectDetailField label="原修订">{h.revision}</ObjectDetailField>
        </details>
        {h.action==='delete'&&h.previousVersion&&<Button component={Link} to={versionLink(h.previousVersion,h.recordId)}>查看删除前记录</Button>}
      </div>)}</ObjectDetailSection>}
    </ObjectDetailSheet>
  </RecordPage>;
}
