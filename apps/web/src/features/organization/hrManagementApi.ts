import { api, unwrap, type Models } from '@chnhcm/api-client';

export const hrCatalogItems = [
  { kind: 'areas', label: 'HR管理范围', path: '/settings/organization/hr-management-areas' },
  { kind: 'subareas', label: 'HR管理子范围', path: '/settings/organization/hr-management-subareas' },
] as const;
export type CatalogMenu = typeof hrCatalogItems[number];
export type CatalogRow = Models['HRManagementItem'];
export type CatalogCommand = Models['HRManagementCommand'];
export type CatalogAction = CatalogCommand['action'];
export const actionNames: Record<CatalogAction,string> = {
  create:'新建', add:'变更名称', correct:'更正记录', deactivate:'停用', reactivate:'启用', delete:'删除此记录',
};
export const hrCatalogContext = () => api.GET('/api/v1/hr-management-catalog/context').then(unwrap);
export const listCatalog = (kind: CatalogMenu['kind'], query: {page:number; pageSize:number; search?:string; businessAt?:string}) =>
  api.GET('/api/v1/hr-management-catalog/{kind}', { params: { path: {kind}, query } }).then(unwrap);
export const catalogDetail = (id:string, sourceVersion?:string, businessAt?:string) =>
  api.GET('/api/v1/hr-management-catalog/items/{id}',{params:{path:{id},query:{sourceVersion,businessAt}}}).then(unwrap);
export const catalogSave = (kind:CatalogMenu['kind'],body:CatalogCommand,csrf:string) =>
  api.POST('/api/v1/hr-management-catalog/{kind}',{params:{path:{kind},header:{'X-CSRF-Token':csrf}},body}).then(unwrap);
export const catalogReceipt = (requestId:string) =>
  api.GET('/api/v1/hr-management-catalog/submissions/{requestId}',{params:{path:{requestId}}}).then(unwrap);

export const confirmCatalogRequest = (requestId:string,csrf:string) =>
  api.POST('/api/v1/hr-management-catalog/submissions/{requestId}/confirm',{params:{path:{requestId},header:{'X-CSRF-Token':csrf}},body:{}}).then(unwrap);
