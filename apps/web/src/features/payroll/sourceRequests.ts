import { api, unwrap, type Models } from '@chnhcm/api-client';

const contribution = '/api/v1/contribution';
const tax = '/api/v1/tax';

export const sources = {
  definitions: { path: '/api/v1/payroll/balance-definitions', domain: 'payroll', kind: 'balanceDefinition', action: 'payroll.accumulator.configure' },
  accounts: { path: `${contribution}/accounts`, domain: 'contribution', kind: 'account', action: 'contribution.setup' },
  contributionPolicies: { path: `${contribution}/policies`, domain: 'contribution', kind: 'policy', action: 'contribution.setup' },
  enrollments: { path: `${contribution}/enrollments`, domain: 'contribution', kind: 'enrollment', action: 'contribution.enroll' },
  proofs: { path: `${contribution}/proofs`, domain: 'contribution', kind: 'proof', action: 'contribution.enroll' },
  registrations: { path: `${tax}/registrations`, domain: 'tax', kind: 'registration', action: 'tax.setup' },
  taxPolicies: { path: `${tax}/policies`, domain: 'tax', kind: 'policy', action: 'tax.setup' },
  identities: { path: `${tax}/identities`, domain: 'tax', kind: 'identity', action: 'tax.identity' },
  deductions: { path: `${tax}/deductions`, domain: 'tax', kind: 'deduction', action: 'tax.identity' },
  openings: { path: `${tax}/opening-balances`, domain: 'tax', kind: 'opening', action: 'tax.opening' },
} as const;

export type SourcePage = keyof typeof sources;
export type Source = Models['TaxSource'] | Models['ContributionSource'] | Models['BalanceDefinition'];
export type SourceCommand = Models['TaxSourceCommand'] | Models['ContributionSourceCommand'] | Models['BalanceDefinitionCommand'];
export type SourceQuery = {
  businessAt: string;
  page: number;
  q?: string;
  accountId?: string;
  personId?: string;
  assignmentId?: string;
  history?: boolean;
};
export type SourceRef = Pick<Source, 'id' | 'revision'>;

export async function listSources(page: SourcePage, query: SourceQuery) {
  const result = page === 'definitions' ? unwrap(await api.GET(sources.definitions.path, {
    params: { query: { businessAt: query.businessAt, page: query.page, q: query.q, history: query.history } },
  })) : unwrap(await api.GET(sources[page].path, { params: { query } }));
  if (!Array.isArray(result.items) || result.page !== query.page) throw Error('未能核对当前页，请重新查询');
  return result;
}

export async function readSource(page: SourcePage, ref: SourceRef, passive?: boolean) {
  const source = unwrap(await api.GET(`${sources[page].path}/{id}`, {
    params: { path: { id: ref.id }, query: { revision: ref.revision, passive } },
  }));
  if (source.id !== ref.id || source.revision !== ref.revision ||
      ('kind' in source && source.kind !== sources[page].kind)) throw Error('未能核对原记录，请重新选择');
  return source;
}

export async function saveSource(
  page: SourcePage, csrf: string, body: SourceCommand, requestId: string,
): Promise<Models['CommandReceipt']> {
  const { domain, path, kind } = sources[page];
  const params = { header: { 'X-CSRF-Token': csrf, 'Idempotency-Key': requestId } };
  const source = domain === 'payroll'
    ? unwrap(await api.POST(path, { params, body: body as Models['BalanceDefinitionCommand'] }))
    : domain === 'tax'
    ? unwrap(await api.POST(path, { params, body: body as Models['TaxSourceCommand'] }))
    : unwrap(await api.POST(path, { params, body: body as Models['ContributionSourceCommand'] }));
  if (body.action !== source.action || (body.id && body.id !== source.id) ||
      (body.expectedRevision && (!('previous' in source) || body.expectedRevision !== source.previous)) ||
      ('kind' in source && source.kind !== kind)) throw Error('未能核对保存结果，请查看原请求');
  // Only the direct HTTP response is associated with the outbound key here.
  // Later recovery always uses the server's independent receipt endpoint.
  return { requestId, action: source.action, original: { id: source.id, revision: source.revision, kind } };
}
