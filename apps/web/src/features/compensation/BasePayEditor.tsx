import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Pagination, Alert, Button, MenuItem, Typography } from '@mui/material';
import { ApiError, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectFormError,
  ObjectTextField,
  UnsavedChangesDialog,
  focusObjectField,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useObjectSubmission } from '../../shared/dated/useObjectSubmission';
import { useRead, message } from '../../shared/useRead';
import {
  awardChannel,
  awardLabels,
  payContext,
  payMoney,
  previewAwardOffer,
  recoverAward,
  releaseAward,
  submitAward,
  type Award,
  type Command,
  type AwardResult,
  type SavedAward,
} from './basePay';
import { PayBasisFacts } from './BasePayFacts';
import { AwardOfferFacts, quoteMoney } from './AwardOfferFacts';
import { money } from './rates';

type Props = {
  session: Models['Principal'];
  detail: Models['PayTimeline'];
  checking: boolean;
  action: string;
  award?: Award;
  initialDay: string;
  host: HTMLElement | null;
  onCancel: () => void;
  onSaved: (r: SavedAward) => void;
  onDenied: () => void;
  onReload: () => void;
};
export function BasePayEditor({
  session,
  detail,
  checking,
  action,
  award,
  initialDay,
  host,
  onCancel,
  onSaved,
  onDenied,
  onReload,
}: Props) {
  const target = award ?? detail.current,
    correction = action === 'CORRECT',
    withdrawing = action === 'WITHDRAW';
  const original = useRead(correction ? award?.revision : undefined, async () => {
    const prepared = await payContext(detail.assignmentId, award!.effectiveDate, 1, undefined, false, award, action);
    if (!prepared.target) throw new Error('所选核定不可用');
    return prepared.target;
  }, 'fresh');
  const [day, setDay] = useState(initialDay);
  const [editedAmount, setEditedAmount] = useState<string>();
  const [editedFactor, setFactor] = useState<string>();
  const [rateRevision, setRateRevision] = useState<string>();
  const [compare, setCompare] = useState(false);
  const [editedReason, setReason] = useState<string>();
  const originalReason = correction ? (original.data?.reason ?? '') : '';
  const reason = editedReason ?? originalReason;
  const [note, setNote] = useState('');
  const [differenceReason, setDifferenceReason] = useState('');
  const [plan, setPlan] = useState<string>();
  const [version, setVersion] = useState(detail.version);
  const [issue, setIssue] = useState<{ text: string; field?: string }>();
  const [conflict, setConflict] = useState(false);
  const [reloading, setReloading] = useState(false);
  const [candidatePage, setCandidatePage] = useState(1);
  const originalPlan = original.data?.basis?.planId;
  const [autoPlan, setAutoPlan] = useState<string>();
  const requestedPlan = plan ?? (correction ? originalPlan : undefined);
  const chosen = requestedPlan ?? autoPlan;
  const basis = useRead(
    /^\d{4}-\d{2}-\d{2}$/.test(day)
      ? JSON.stringify([detail.assignmentId, day, candidatePage, requestedPlan, compare,action,award?.revision])
      : undefined,
    () => payContext(detail.assignmentId, day, candidatePage, requestedPlan, compare, award, action),
    withdrawing ? 'fresh' : 'retain',
  );
  const preparedTarget = withdrawing ? basis.data?.target : original.data;
  const candidates = basis.data?.candidates ?? [];
  const selected = chosen ?? (basis.data?.candidateCount === 1 ? candidates[0]?.planId : undefined);
  const candidate = basis.data?.selectedBasis ?? candidates.find((b) => b.planId === selected);
  const options =
    candidate && !candidates.some((b) => b.planId === candidate.planId)
      ? [candidate, ...candidates]
      : candidates;
  useEffect(() => {
    if (!correction && !chosen && basis.data?.candidateCount === 1)
      setAutoPlan(basis.data.candidates[0]?.planId);
  }, [day, basis.data, chosen, correction]);
  const samePlan = correction && (!plan || plan === originalPlan);
  const keepOriginal = samePlan && !rateRevision;
  const annual = (keepOriginal ? award?.frequency : candidate?.frequency) === 'YEAR';
  const prior = basis.data?.current;
  const yearToMonth = action === 'ADJUST' && prior?.frequency === 'YEAR' && candidate?.frequency === 'MONTH';
  const priorMonthly = action === 'ADJUST' && prior?.frequency === 'MONTH' ? prior.amount : '';
  const suggestedMonthly = yearToMonth ? candidate?.guidance : priorMonthly;
  const canSetFactor = basis.data?.canSetFullTimeFactor === true;
  const lostFullTimeDraft = basis.data?.canSetFullTimeFactor === false && Boolean(editedFactor);
  useEffect(() => {
    if (lostFullTimeDraft) {
      setFactor(undefined);
      setEditedAmount('');
      setIssue({ field: 'amount', text: '全职报价办理权限已变更，请重新填写个人基本工资。' });
    }
  }, [lostFullTimeDraft]);
  const factor = canSetFactor ? (editedFactor ?? (keepOriginal ? award?.fullTimeFactor ?? '' : '')) : '';
  const defaultAmount = keepOriginal ? (award?.fullTimeAmount ?? award?.amount) : annual ? candidate?.fixed : suggestedMonthly;
  const amount = lostFullTimeDraft ? '' : annual ? (defaultAmount ?? '') : (editedAmount ?? defaultAmount ?? '');
  const changesPay = !withdrawing && (!correction || !keepOriginal || (canSetFactor && editedFactor !== undefined) ||
    (editedAmount !== undefined && amount !== (award?.fullTimeAmount ?? award?.amount)));
  const offer = correction ? original.data?.offer : basis.data?.offer;
  const salaryInput: Command = { action, effectiveDate: day, expectedVersion: version };
  if (award) {
    salaryInput.awardId = award.awardId;
    salaryInput.expectedRevision = award.revision;
  }
  if (changesPay && candidate) {
    salaryInput.planId = candidate.planId;
    salaryInput.componentId = candidate.componentId;
    salaryInput.basisToken = candidate.token;
    if (candidate.frequency === 'MONTH') {
      salaryInput.amount = amount;
      if (factor) salaryInput.fullTimeFactor = factor;
    }
    if (offer) salaryInput.expectedOffer = offer.source;
  }
  const comparisonKey = offer?.quote && salaryInput.expectedOffer && (annual || amount) ?
    JSON.stringify([session.subjectId, detail.assignmentId, salaryInput]) : undefined;
  const [settledComparison, setSettledComparison] = useState<string>();
  useEffect(() => {
    if (!comparisonKey) return;
    const timer = window.setTimeout(() => setSettledComparison(comparisonKey), 200);
    return () => window.clearTimeout(timer);
  }, [comparisonKey]);
  const comparison = useRead(!conflict && !reloading && comparisonKey === settledComparison ? comparisonKey : undefined,
    () => previewAwardOffer(session, detail.assignmentId, salaryInput), 'fresh');
  const comparisonField = comparison.status === 422 ? comparison.field : undefined;
  const retryableComparison = !!comparison.error && (comparison.status === undefined ||
    comparison.status === 408 || comparison.status === 429 || comparison.status >= 500);
  const keepDraftReason = comparisonKey && !comparison.data && differenceReason !== '' &&
    (!comparison.error || retryableComparison || comparison.status === 409);
  function fieldFeedback(field: string, hint?: string) {
    const error = comparisonField === field ? comparison.error : issue?.field === field ? issue.text : undefined;
    return { error: Boolean(error), helperText: error ?? hint };
  }
  const dirty =
    day !== initialDay ||
    (canSetFactor && editedFactor !== undefined && editedFactor !== (target?.fullTimeFactor ?? '')) ||
    (editedAmount !== undefined && editedAmount !== (target?.amount ?? '')) ||
    rateRevision !== undefined ||
    reason !== originalReason ||
    differenceReason !== '' ||
    note !== '' ||
    plan !== undefined;
  const sent = useRef<{ key: string; body: Command } | undefined>(undefined);
  const [retry, setRetry] = useState<string>();
  useEffect(
    () => () => {
      if (sent.current) releaseAward(sent.current.body);
    },
    [],
  );
  useEffect(() => {
    if (conflict) focusObjectField('pay-refresh-basis', 'pay-error');
    else if (issue) focusObjectField('pay-' + (issue.field ?? ''), 'pay-error');
  }, [conflict, issue]);
  function completed(r: AwardResult) {
    if (r.outcome === 'accepted' && r.award) {
      if (sent.current) releaseAward(sent.current.body);
      onSaved({ submissionId: r.submissionId, award: r.award });
      return;
    }
    if (r.outcome === 'not_applied' && sent.current?.key === r.submissionId) {
      setRetry(r.confirmation);
      setIssue({ text: '已确认原申请未执行，可按原申请重送。' });
    }
  }
  const { flow, pending, sessionBlocked } = useObjectSubmission<Command, AwardResult>(
    session,
    awardChannel,
    (body, key) => {
      if (sent.current) releaseAward(sent.current.body);
      sent.current = { body, key };
      return submitAward(session, detail.assignmentId, body, key, retry);
    },
    (ref) => recoverAward(session, ref),
    completed,
    (e) => e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status),
  );
  const exit = useDraftExit(
    dirty,
    () => flow.saved,
    () => {
      if (sent.current) releaseAward(sent.current.body);
      flow.clearPayload();
    },
  );
  const targetChanged =
    !!award && (detail.current?.awardId !== award.awardId || detail.current.revision !== award.revision || (withdrawing ? basis.status : original.status) === 409);
  const refreshSource = () => {
    setReloading(true);
    setIssue(undefined);
    basis.invalidate();
    onReload();
  };
  const snapshot = useRef<{ day: string; plan?: string; token?: string } | undefined>(undefined);
  useEffect(() => {
    if (reloading && basis.data) {
      snapshot.current = candidate ? { day, plan: candidate.planId, token: candidate.token } : undefined;
      if (rateRevision && rateRevision !== candidate?.rateRevision) setRateRevision(undefined);
      setVersion(basis.data.version);
      setConflict(false);
      setReloading(false);
      return;
    }
    if (!candidate) return;
    const last = snapshot.current;
    if (last?.day === day && last.plan === candidate.planId && last.token !== candidate.token)
      setConflict(true);
    snapshot.current = { day, plan: candidate.planId, token: candidate.token };
  }, [day, candidate?.planId, candidate?.token, reloading, basis.data]);
  useEffect(() => {
    if ([basis.status, original.status, comparison.status].some(status => status === 403 || status === 404))
      onDenied();
    else if (comparison.status === 409) setConflict(true);
  }, [basis.status, original.status, comparison.status]);
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (
      flow.inFlight ||
      lostFullTimeDraft ||
      flow.unknown ||
      pending ||
      sessionBlocked ||
      conflict ||
      reloading || checking ||
      targetChanged ||
      (rateRevision && rateRevision !== candidate?.rateRevision) ||
      (day && !basis.data) || (award && !preparedTarget) ||
      version !== detail.version
    )
      return;
    const command: Command = { ...salaryInput };
    if (award) command.note = note;
    if (!withdrawing) {
      if (correction ? reason !== originalReason : action === 'ADJUST' || reason !== '') command.reason = reason;
      if (changesPay) {
        if (!day) {
          setIssue({ text: '请填写决定生效日期', field: 'effectiveDate' });
          return;
        }
        if (!candidate) {
          setIssue({ text: '请选择此生效日的基本工资计划', field: 'planId' });
          return;
        }
      }
      if (comparisonKey && !comparison.data) return;
      if (comparison.data?.requiresConfirmation) command.differenceReason = differenceReason;
    }
    setIssue(undefined);
    const result =
      retry && sent.current
        ? await flow.submit(sent.current.body, sent.current.key)
        : await flow.submit(command);
    if (result.kind === 'saved') {
      completed(result.result);
      return;
    }
    if (result.kind === 'failed') {
      const e = result.error;
      if (result.definitive && sent.current) {
        releaseAward(sent.current.body);
        sent.current = undefined;
        setRetry(undefined);
      }
      if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        onDenied();
        return;
      }
      if (e instanceof ApiError && e.status === 409) setConflict(true);
      setIssue({ text: message(e), field: e instanceof ApiError ? e.field : undefined });
    }
  };
  const selectDay = (d: string) => {
    setDay(d);
    setCompare(false);
    setEditedAmount(undefined);
    setDifferenceReason('');
    setFactor(undefined);
    setAutoPlan(undefined);
    setCandidatePage(1);
    setPlan(undefined);
    setIssue(undefined);
  };
  const disabled = checking || flow.inFlight || flow.unknown || pending || sessionBlocked;
  const readingBasis = /^\d{4}-\d{2}-\d{2}$/.test(day) && !basis.data && !basis.error;
  const controls = (
    <>
      <Button disabled={flow.inFlight} onClick={() => exit.request(onCancel)}>
        取消
      </Button>
      <Button
        type="submit"
        form="pay-award-form"
        variant="contained"
        color={withdrawing ? 'error' : 'primary'}
        disabled={
          disabled ||
          readingBasis || (!!comparisonKey && !comparison.data) || (!!award && !preparedTarget) ||
          !!basis.error ||
          conflict ||
          reloading ||
          targetChanged ||
          version !== detail.version
        }
      >
        {retry ? '按原申请重送' : withdrawing ? '确认撤去' : '保存'}
      </Button>
    </>
  );
  const restoration = preparedTarget?.restoration;
  if (checking) return <Typography role="status">正在读取个人基本工资…</Typography>;
  return (
    <ObjectForm>
      <form id="pay-award-form" onSubmit={submit} noValidate>
        {host ? createPortal(controls, host) : controls}
        <UnsavedChangesDialog {...exit.dialog} />
        {issue && <ObjectFormError id="pay-error" message={issue.text} />}
        {original.error && !targetChanged && <Alert severity="error" action={<Button onClick={original.refresh}>重试</Button>}>{original.error}</Alert>}
        {targetChanged && <Alert severity="warning">原笔已更正或撤去，请返回核定记录选择最新修订。</Alert>}
        {!targetChanged && (conflict || version !== detail.version) && (
          <Alert severity="warning" action={<Button type="button" id="pay-refresh-basis" disabled={reloading && !basis.error} onClick={refreshSource}>重读依据</Button>}>
            核定或依据已变化，请核对最新资料。
          </Alert>
        )}
        <fieldset disabled={disabled || !!retry} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
          <ObjectDetailSection title={awardLabels[action]}>
            {award ? (
              <ObjectDetailField label="生效日期">{award.effectiveDate}</ObjectDetailField>
            ) : (
              <ObjectTextField
                type="date"
                required
                id="pay-effectiveDate"
                label="生效日期"
                value={day}
                onChange={(e) => selectDay(e.target.value)}
                {...fieldFeedback('effectiveDate')}
              />
            )}
            {withdrawing ? (
              <>
                <ObjectDetailField label="被撤去的基本工资">{award && payMoney(award)}</ObjectDetailField>
                <ObjectDetailField label="撤去后">
                  {restoration?.amount ? payMoney(restoration) : restoration ? '尚未定薪' : '办理影响不可用'}
                  {restoration?.nextEffectiveDate &&
                    '，' + restoration.nextEffectiveDate + ' 起接续下一笔核定'}
                </ObjectDetailField>
              </>
            ) : (
              <>
                <ObjectTextField
                  select
                  required
                  id="pay-planId"
                  label="薪酬计划"
                  value={selected && options.some((b) => b.planId === selected) ? selected : ''}
                  {...fieldFeedback('planId')}
                  onChange={(e) => {
                    setPlan(e.target.value || undefined);
                    setEditedAmount(undefined);
    setFactor(undefined);
                    setRateRevision(undefined);
                    setCompare(false);
                  }}
                >
                  <MenuItem value="">请选择</MenuItem>
                  {options.map((b) => (
                    <MenuItem key={b.planId} value={b.planId}>
                      {[b.planCode, b.planName].filter(Boolean).join(' · ')}{b.recommendationRank && ' · 推荐顺序 ' + b.recommendationRank}
                    </MenuItem>
                  ))}
                </ObjectTextField>
                {basis.data && basis.data.candidateCount > basis.data.candidatePageSize && (
                  <Pagination
                    aria-label="薪酬计划候选分页"
                    count={Math.ceil(basis.data.candidateCount / basis.data.candidatePageSize)}
                    page={basis.data.candidatePage}
                    onChange={(_, page) => setCandidatePage(page)}
                  />
                )}
                {correction && award && (
                  <ObjectDetailField label="原核定工资">{payMoney(award)}</ObjectDetailField>
                )}
                {samePlan &&
                  candidate?.rateRevision &&
                  original.data?.basis?.rateRevision &&
                  candidate.rateRevision !== original.data.basis.rateRevision && (
                    <ObjectTextField
                      select
                      label="核定依据"
                      value={rateRevision ?? ''}
                      onChange={(e) => {
                        setRateRevision(e.target.value || undefined);
                        setEditedAmount(undefined);
    setFactor(undefined);
                      }}
                    >
                      <MenuItem value="">沿用原核定依据</MenuItem>
                      <MenuItem value={candidate.rateRevision}>
                        采用原生效日的现行薪标{candidate.fixed && ' · ' + money(candidate.fixed) + ' 元/年'}
                      </MenuItem>
                    </ObjectTextField>
                  )}
                {yearToMonth && prior && (
                  <>
                    <ObjectDetailField label="前笔基本年薪">{payMoney(prior)}</ObjectDetailField>
                    {basis.data?.monthlyEquivalent ? (
                      <ObjectDetailField label="折算参考（12 个等额月）">
                        {money(basis.data.monthlyEquivalent)} 元/月
                      </ObjectDetailField>
                    ) : (
                      <Button onClick={() => setCompare(true)}>按 12 个等额月比较</Button>
                    )}
                  </>
                )}
                {annual ? (
                  <ObjectDetailField label="个人基本年薪">{money(amount)} 元/年</ObjectDetailField>
                ) : (
                  (candidate || (correction && award?.frequency === 'MONTH')) && (
                    <>
                    <ObjectTextField
                      required
                      id="pay-amount"
                      label={factor ? "全职基本工资（元/月）" : "个人基本工资（元/月）"}
                      value={amount}
                      onChange={(e) => {
                        setEditedAmount(e.target.value);
                        if (issue?.field === 'amount') setIssue(undefined);
                      }}
                      {...fieldFeedback('amount', yearToMonth && candidate?.guidance
                        ? '建议值来自生效日薪带指导值，请按个人决定核定。' : undefined)}
                      slotProps={{ htmlInput: { inputMode: 'decimal' } }}
                    />
                    {canSetFactor && <ObjectTextField id="pay-fullTimeFactor" label="按全职报价核定的全职当量" value={factor}
                      onChange={e => setFactor(e.target.value)} {...fieldFeedback('fullTimeFactor')} />}
                    </>
                  )
                )}
                {offer && (
                  <>
                    <AwardOfferFacts offer={offer} />
                    {comparison.data && (
                      <>
                        <ObjectDetailField label="本次实际核定">{payMoney(comparison.data)}</ObjectDetailField>
                        <ObjectDetailField label="核定与报价差额">
                          {comparison.data.difference === undefined ? '币种或频率不同，分别按原口径确认' :
                            quoteMoney(comparison.data.difference, comparison.data.currency, comparison.data.frequency, true)}
                        </ObjectDetailField>
                      </>
                    )}
                    {(comparison.data?.requiresConfirmation || keepDraftReason) && (
                      <ObjectTextField id="pay-differenceReason" label="差异确认理由" required
                        value={differenceReason} onChange={e => setDifferenceReason(e.target.value)}
                        error={issue?.field === 'differenceReason'} helperText={issue?.field === 'differenceReason' ? issue.text : undefined} />
                    )}
                    {comparison.error && comparison.status !== 409 && (
                      <Alert severity="error" action={retryableComparison &&
                        <Button type="button" onClick={comparison.refresh}>重试报价比较</Button>}>
                        {comparison.error}
                      </Alert>
                    )}
                  </>
                )}
                <ObjectTextField
                  id="pay-reason"
                  label="业务原因"
                  required={action === 'ADJUST'}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </>
            )}
            {award && (
              <ObjectTextField
                required
                id="pay-note"
                label={withdrawing ? '撤去缘由' : '更正缘由'}
                value={note}
                onChange={(e) => setNote(e.target.value)}
              />
            )}
          </ObjectDetailSection>
        </fieldset>
        {candidate && <PayBasisFacts basis={candidate} title="生效日制度" day={day} />}
        {basis.data?.message && <Typography>{basis.data.message}</Typography>}
        {basis.error && (
          <Alert severity="error" action={<Button onClick={basis.refresh}>重试</Button>}>
            {basis.error}
          </Alert>
        )}
      </form>
    </ObjectForm>
  );
}
