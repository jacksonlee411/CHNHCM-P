import { api, unwrap, type Models } from '@chnhcm/api-client';

export const reportPath = '/reports/hr-service';
export const reportTitle = 'HR 服务归属';
export type Filter = Models['HRReportFilter'];
export type Member = Models['HRReportMember'];
export type Rights = Models['HRReportActions'];
export const reportEntry = (reportDay?: string) =>
  api
    .GET('/api/v1/reports/hr-service/context', {
      params: { query: { reportDay } },
    })
    .then(unwrap);
export const queryReport = (body: Filter, csrf: string) =>
  api
    .POST('/api/v1/reports/hr-service/query', {
      params: { header: { 'X-CSRF-Token': csrf } },
      body,
    })
    .then(unwrap);
export const queryMembers = (body: Filter, csrf: string) =>
  api
    .POST('/api/v1/reports/hr-service/members', {
      params: { header: { 'X-CSRF-Token': csrf } },
      body,
    })
    .then(unwrap);
export const publishReport = (body: Filter, csrf: string, key: string) =>
  api
    .POST('/api/v1/reports/hr-service/snapshots', {
      params: { header: { 'X-CSRF-Token': csrf, 'Idempotency-Key': key } },
      body,
    })
    .then(unwrap);
export const readRequest = (requestId: string) =>
  api
    .GET('/api/v1/reports/hr-service/requests/{requestId}', {
      params: { path: { requestId } },
    })
    .then(unwrap);
export const confirmRequest = (
  requestId: string,
  kind: 'publish' | 'export',
  csrf: string,
) =>
  api
    .POST('/api/v1/reports/hr-service/requests/{requestId}/confirm', {
      params: { path: { requestId }, header: { 'X-CSRF-Token': csrf } },
      body: { kind },
    })
    .then(unwrap);
export const readExportRequest = (requestId: string) =>
  api
    .GET('/api/v1/reports/hr-service/export-requests/{requestId}', {
      params: { path: { requestId } },
    })
    .then(unwrap);
export const readSnapshot = (id: string) =>
  api
    .GET('/api/v1/reports/hr-service/snapshots/{id}', {
      params: { path: { id } },
    })
    .then(unwrap);
export const readMembers = (id: string) =>
  api
    .GET('/api/v1/reports/hr-service/snapshots/{id}/members', {
      params: { path: { id } },
    })
    .then(unwrap);
export const readMember = (id: string, assignmentId: string) =>
  api
    .GET('/api/v1/reports/hr-service/snapshots/{id}/members/{assignmentId}', {
      params: { path: { id, assignmentId } },
    })
    .then(unwrap);
export const exportReport = (
  id: string,
  purpose: string,
  csrf: string,
  key: string,
) =>
  api
    .POST('/api/v1/reports/hr-service/snapshots/{id}/exports', {
      params: {
        path: { id },
        header: { 'X-CSRF-Token': csrf, 'Idempotency-Key': key },
      },
      body: { purpose },
    })
    .then(unwrap);
export async function downloadReport(id: string) {
  const result = await api.GET('/api/v1/reports/hr-service/exports/{id}/file', {
    params: { path: { id } },
    parseAs: 'blob',
  });
  if (!result.response.ok && result.error instanceof Blob) {
    const fault = await result.error
      .text()
      .then((t) => JSON.parse(t))
      .catch(() => undefined);
    unwrap({ ...result, error: fault });
  }
  return unwrap(result);
}
