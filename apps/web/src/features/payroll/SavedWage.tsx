import { useLayoutEffect, useState } from 'react';
import { SavedForecast } from './ListedProposals';
import type { ForecastOrigin } from './ForecastLink';
import type { ForecastScope } from './forecastModel';
import { Alert, Button } from '@mui/material';
import { Link } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, recordedTime } from '@chnhcm/ui';
import { consumeReceiptVisit, readRegularReceipt, useOriginalRead } from './regularReads';
import { receiptMatches } from './regularReceipt';
import { settlementLink } from './SettlementForm';
import { readProposal, type PeriodScope } from './proposalRequests';
import { yuan } from './settlementAmount';

type Receipt = Models['CommandReceipt'];
export function ProposalSummary({ value }: { value: Models['IncomeProposal'] }) {
  return <ObjectDetailSection title="拟发清单原件">
    <ObjectDetailField label="人员">{value.personId}</ObjectDetailField>
    <ObjectDetailField label="任职">{value.assignmentId}</ObjectDetailField>
    <ObjectDetailField label="工资期">{value.periodId}</ObjectDetailField>
    <ObjectDetailField label="清单号">{value.id}</ObjectDetailField>
    <ObjectDetailField label="修订">{value.revision}</ObjectDetailField>
    <ObjectDetailField label="拟发日">{value.plannedPaymentDate}</ObjectDetailField>
    <ObjectDetailField label="拟发顺序">{value.plannedOrder}</ObjectDetailField>
    <ObjectDetailField label="应发">{yuan(value.grossCents)}</ObjectDetailField>
    <ObjectDetailField label="个人拟扣">{yuan(value.personalCents)}</ObjectDetailField>
    <ObjectDetailField label="记录时刻"><time dateTime={value.recordedAt}>{recordedTime(value.recordedAt)}</time></ObjectDetailField>
    {value.previousResultId && <ObjectDetailField label="前一封存结果">{value.previousResultId}</ObjectDetailField>}
    <details><summary>试算与追加原件</summary>
      {value.trialIds.map(id => <ObjectDetailField key={id} label="试算号">{id}</ObjectDetailField>)}
      {value.additionalInputIds?.map(id => <ObjectDetailField key={id} label="追加输入">{id}</ObjectDetailField>)}
    </details>
  </ObjectDetailSection>;
}

// A separate wage has no regular income proposal. Only the authorized
// receipt can locate a prior visit. Re-read the exact result and its candidate.
export async function readSavedBonus(receipt: Receipt, previous?: string) {
  const {assignmentId, periodId, personId, month, original, action} = receipt;
  if (!assignmentId || !periodId || !personId || !month || receipt.proposalId || receipt.proposalRevision ||
      !['prepare', 'cancel', 'confirm'].includes(action) || original.id !== original.revision ||
      original.kind !== (action === 'confirm' ? 'result' : 'candidate')) throw Error('无法核对原单发请求。');
  const desk = unwrap(await api.GET('/api/v1/payroll/assignments/{assignmentId}/settlement', {
    params: { path: { assignmentId }, query: { periodId, passive: true } },
  }));
  const rows = (action === 'confirm' ? desk.results : desk.candidates)?.filter(row => row.id === original.id);
  const row = rows?.[0];
  if (!row || rows?.length !== 1 || !row.bonusOnly || row.regular || row.personId !== personId ||
      row.periodId !== periodId || row.month !== month || desk.month !== month ||
      (action === 'cancel' && (row.state !== 'CANCELLED' || (previous && row.id !== previous))) ||
      (action === 'confirm' && (row.state !== 'SEALED' || (previous && row.candidateId !== previous) ||
        receipt.resultId !== row.id))) throw Error('无法核对原单发工资。');
  const link = action === 'confirm' || row.state === 'PENDING'
    ? settlementLink({ assignment: assignmentId, period: periodId, month,
      [action === 'confirm' ? 'result' : 'candidate']: row.id }, 'results') : undefined;
  return { link, row, proposal: undefined };
}

function useReceiptVisit() {
  const [visit, set] = useState({ visible: document.visibilityState === 'visible' && document.hasFocus(), version: 0 });
  useLayoutEffect(() => {
    const hide = () => set(v => ({ visible: false, version: v.version + 1 }));
    const show = () => set(v => ({ visible: document.visibilityState === 'visible' && document.hasFocus(), version: v.version + 1 }));
    window.addEventListener('blur', hide);
    window.addEventListener('focus', show);
    window.addEventListener('pagehide', hide);
    window.addEventListener('pageshow', show);
    document.addEventListener('visibilitychange', show);
    return () => {
      window.removeEventListener('blur', hide);
      window.removeEventListener('focus', show);
      window.removeEventListener('pagehide', hide);
      window.removeEventListener('pageshow', show);
      document.removeEventListener('visibilitychange', show);
    };
  }, []);
  return visit;
}

// Direct responses are scoped to the submitting editor. For a request left by
// an earlier visit, select only what the receipt itself identifies.
export function SavedWage({ receipt, scope, previous, forecast }: {
  receipt: Receipt; scope?: PeriodScope; previous?: string; forecast?: ForecastOrigin & { scope: ForecastScope };
}) {
  const visit = useReceiptVisit();
  const view = useOriginalRead('payroll', visit.visible ? JSON.stringify([visit.version, receipt, scope, previous]) : undefined, async () => {
    const original = receipt.original;
    if (visit.version || !consumeReceiptVisit(receipt)) {
      const current = await readRegularReceipt('payroll', receipt.requestId);
      if (!receiptMatches('payroll', receipt.requestId, current, { ...original, action: receipt.action }) ||
          current.original.id !== original.id || current.original.revision !== original.revision ||
          (['assignmentId', 'personId', 'periodId', 'month', 'proposalId', 'proposalRevision', 'resultId'] as const).some(
            k => receipt[k] !== undefined && receipt[k] !== current[k]))
        throw Error('当前无法核对原办理权限。');
    }
    if (!scope && !receipt.proposalId && ['candidate', 'result'].includes(original.kind))
      return readSavedBonus(receipt, previous);
    const assignmentId = receipt.assignmentId ?? scope?.assignmentId;
    const periodId = receipt.periodId ?? scope?.periodId;
    const personId = receipt.personId ?? scope?.personId;
    if (!assignmentId || !periodId) throw Error('当前无法定位原工资期与任职。');
    if (original.kind === 'proposal') return { proposal: await readProposal({ assignmentId, periodId, personId }, original, true) };
    const desk = unwrap(await api.GET('/api/v1/payroll/assignments/{assignmentId}/settlement', {
      params: { path: { assignmentId }, query: { periodId, passive: true } },
    }));
    const candidate = original.kind === 'candidate';
    const rows = (candidate ? desk.candidates : desk.results)?.filter(row => row.id === original.id);
    if (original.revision !== original.id || rows?.length !== 1 || !rows[0].regular || rows[0].month !== desk.month ||
        rows[0].periodId !== periodId || (personId && rows[0].personId !== personId) ||
        (previous && receipt.action === 'cancel' && original.id !== previous) ||
        (previous && receipt.action === 'confirm' && rows[0].candidateId !== previous) ||
        (previous && receipt.action === 'reverse' && rows[0].regular.reverses !== previous) ||
        (receipt.proposalId && receipt.proposalId !== rows[0].regular.proposalId) ||
        (receipt.proposalRevision && receipt.proposalRevision !== rows[0].regular.proposalRevision))
      throw Error('当前无法核对原工资结果。');
    const locator = { assignment: assignmentId, period: periodId, month: desk.month };
    const link = candidate && rows[0].state !== 'PENDING' ? undefined :
      settlementLink({ ...locator, [candidate ? 'candidate' : 'result']: original.id }, 'results');
    return { link, row: rows[0] };
  });
  if (!visit.visible) return null;
  if (view.error) return <Alert severity="warning" tabIndex={-1}
    ref={node => { if (forecast?.visit.point?.receipt?.requestId === receipt.requestId) forecast?.visit.restore(node); }}
    action={<Button onClick={view.invalidate}>重读原件</Button>}>
    当前无法核对原请求及对应原件。
  </Alert>;
  if (!view.data) return null;
  if (view.data.proposal) return <div data-forecast-area="" style={{ display: 'contents' }}>
    <ProposalSummary value={view.data.proposal} />
    {forecast && <SavedForecast {...forecast} receipt={receipt} value={view.data.proposal} />}
  </div>;
  return <Alert severity="success" action={view.data.link && <Button component={Link}
    state={{ fromPayroll: true, returnLabel: '返回上一页' }} to={view.data.link}>查看工资原件</Button>}>
    {receipt.action === 'cancel' ? '已取消候选' : receipt.action === 'confirm' ? '已确认封存' :
      receipt.action === 'reverse' ? '已反向处理' : '已保存候选'} · {view.data.row.id}
  </Alert>;
}
