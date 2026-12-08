import { api, ApiError, unwrap, type Models } from '@chnhcm/api-client';
import { money } from './rates';
import { submissionChannel, type Pending } from '../../shared/dated/submission';

const base = '/api/v1/compensation/assignments/{assignmentId}/base-pay';
export type Award = Models['PayAward'];
export type Basis = Models['PayBasis'];
export type Command = Models['ConfirmAward'];
export type AwardResult = Models['AwardResolution'];
export type SavedAward = Models['AwardReceipt'];
const writeFormat = { 'X-Base-Pay-Format': '4' } as const;
const formatHeader = { 'X-Base-Pay-Format': '2' } as const;
type Measure = Pick<Award, 'currency' | 'frequency' | 'unit'>;
function measured(value: Partial<Measure>) {
  return (
    value.currency === 'CNY' &&
    ((value.frequency === 'MONTH' && value.unit === 'PER_MONTH') ||
      (value.frequency === 'YEAR' && value.unit === 'PER_YEAR'))
  );
}
export function payMoney(value: { amount?: string } & Partial<Measure>) {
  return measured(value) ? money(value.amount) + (value.unit === 'PER_YEAR' ? ' 元/年' : ' 元/月') : '';
}
function validAward(award: Award) {
  return (
    typeof award.amount === 'string' &&
    measured(award) &&
    (!award.basis || measured(award.basis)) &&
    (!award.restoration?.amount || measured(award.restoration))
  );
}
function validDetail(detail: Models['PayDetail']) {
  return (
    (!detail.target || validAward(detail.target)) &&
    Array.isArray(detail.candidates) &&
    detail.candidates.every(measured) &&
    (!detail.current || validAward(detail.current)) &&
    (!detail.policy || measured(detail.policy)) &&
    (!detail.selectedBasis || measured(detail.selectedBasis))
  );
}
function validTimeline(v: Models['PayTimeline']) {
  return (
    Array.isArray(v.dates) &&
    (!v.current || Boolean(v.from && validAward(v.current))) &&
    Array.isArray(v.policyPeriods) && v.policyPeriods.every((part) => !part.basis || measured(part.basis))
  );
}
function unwrapPay<T>(
  response: Parameters<typeof unwrap<T>>[0],
  valid: (value: T) => boolean,
  format = '2',
): T {
  const result = unwrap(response);
  if (response.response.headers.get('X-Base-Pay-Format') !== format || !valid(result)) {
    throw new ApiError('M09_AWARD_FORMAT', '薪酬页面已更新，请刷新后继续。', 503);
  }
  return result;
}
function validReceipt(receipt: SavedAward) {
  return Boolean(receipt.award && validAward(receipt.award));
}
export const awardChannel = submissionChannel<string, AwardResult>(
  'compensation.award',
  'chnhcm-compensation-award-pending',
);
export const awardLabels: Record<string, string> = {
  FIRST: '首次定薪',
  ADJUST: '调薪',
  CORRECT: '更正',
  WITHDRAW: '撤去',
};
export const payAccess = (assignmentId: string, businessAt?: string) =>
  api
    .GET('/api/v1/compensation/assignments/{assignmentId}/base-pay/access', {
      params: { path: { assignmentId }, query: { businessAt } },
    })
    .then(unwrap);
export const payDetail = (assignmentId: string, selectedAwardId?: string) =>
  api
    .GET(base, {
      params: { header: writeFormat, path: { assignmentId }, query: { selectedAwardId } },
    })
    .then((result) => unwrapPay(result, validTimeline, '4'));
export const paySelection = (assignmentId: string, legacyDay?: string) =>
  api.GET('/api/v1/compensation/assignments/{assignmentId}/base-pay/selection', {params:{path:{assignmentId},header:writeFormat,query:{legacyDay}}})
    .then(result => unwrapPay(result, value => Array.isArray(value.dates), '4'));
export const payContext = (
  assignmentId: string,
  businessAt: string,
  candidatePage: number,
  planId?: string,
  compare?: boolean,
  target?: Award,
  action?: string,
) =>
  api
    .GET('/api/v1/compensation/assignments/{assignmentId}/base-pay/context', {
      params: {
        header: writeFormat,
        path: { assignmentId },
        query: {
          businessAt, action,
          selectedAwardId: target?.awardId, expectedRevision: target?.revision,
          candidatePage: candidatePage === 1 ? undefined : candidatePage,
          planId,
          comparisonMonths: compare ? 12 : undefined,
        },
      },
    })
    .then((result) => unwrapPay(result, validDetail, '4'));
export const awardOriginal = (awardId: string, revision: string) =>
  api
    .GET('/api/v1/compensation/awards/{awardId}/revisions/{revision}', {
      params: { path: { awardId, revision }, header: formatHeader },
    })
    .then((result) => unwrapPay(result, validAward));
export const previewAwardOffer = (session: Models['Principal'], assignmentId: string, body: Command) =>
  api.POST('/api/v1/compensation/assignments/{assignmentId}/base-pay/offer-comparison', {
    params: { path: { assignmentId }, header: { ...writeFormat, 'X-CSRF-Token': session.csrf } },
    body,
  }).then((result) => unwrapPay(result, measured, '4'));
const accepted = (r: Models['AwardReceipt']): AwardResult => ({ ...r, outcome: 'accepted' });
// Only the mounted form keeps the original payload. Persistent recovery stores identities only.
const payloads = new WeakMap<Command, string>();
const pendingBodies = new Map<string, { assignmentId: string; command: Command }>();
const ownerKey = (session: Models['Principal'], id: string) =>
  [session.instanceId, session.subjectId, id].join('/');
export function releaseAward(body: Command) {
  const key = payloads.get(body);
  if (key) {
    pendingBodies.delete(key);
    payloads.delete(body);
  }
}
export async function recoverAward(session: Models['Principal'], ref: Pending): Promise<AwardResult> {
  const params = { path: { submissionId: ref.submissionId }, header: formatHeader };
  const receipt = await api.GET('/api/v1/compensation/award-receipts/{submissionId}', { params });
  if (receipt.response.status !== 404) return accepted(unwrapPay(receipt, validReceipt));
  if (receipt.response.headers.get('X-Base-Pay-Format') !== '2') {
    throw new ApiError('M09_AWARD_FORMAT', '薪酬页面已更新，请刷新后继续。', 503);
  }
  return api
    .POST('/api/v1/compensation/award-receipts/{submissionId}/resolve', {
      params: { ...params, header: { ...formatHeader, 'X-CSRF-Token': session.csrf } },
      body: pendingBodies.get(ownerKey(session, ref.submissionId)) ?? {},
    })
    .then((result) =>
      unwrapPay(result, (r) =>
        r.outcome === 'accepted' ? Boolean(r.award && validAward(r.award)) : !r.award,
      ),
    );
}
export function submitAward(
  session: Models['Principal'],
  assignmentId: string,
  body: Command,
  key: string,
  confirmation?: string,
) {
  const owned = ownerKey(session, key);
  payloads.set(body, owned);
  pendingBodies.set(owned, { assignmentId, command: body });
  return api
    .POST(base, {
      params: {
        path: { assignmentId },
        header: {
          ...writeFormat,
          'X-CSRF-Token': session.csrf,
          'Idempotency-Key': key,
          'X-Award-Confirmation': confirmation,
        },
      },
      body,
    })
    .then((result) => unwrapPay(result, validReceipt, '4'))
    .then(accepted);
}
export function payReturn(path: string) {
  const [route, query] = path.split('?');
  const uuid = '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}';
  return (
    new RegExp('^/personnel/employees/' + uuid + '/assignments/' + uuid + '$', 'i').test(route) &&
    new URLSearchParams(query).get('tab') === 'pay'
  );
}

export function basePayOriginalPath(person: string, assignment: string, award: string, revision: string) {
  return (
    '/personnel/employees/' +
    person +
    '/assignments/' +
    assignment +
    '?' +
    new URLSearchParams({ tab: 'pay', award, awardRevision: revision })
  );
}
