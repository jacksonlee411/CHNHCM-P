import { originalNumber, resultName } from './trialLine';
import { basePayOriginalPath } from '../compensation/basePay';
import { bonusRosterPath } from '../compensation/BonusCycles';
import { inputMenu } from './OnceInputs';
import { cents, settlementLink } from './SettlementForm';
import { Button, Stack, Typography } from '@mui/material';
import { recordedTime, HistoryNotice, ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { rememberDetailOpener } from '../../shared/navigation';
import { useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router-dom';
import { money } from '../compensation/rates';

export const trialStatus: Record<string, string> = {
  READY: '已试算',
  STALE: '需重新计算',
  CANCELLED: '已取消',
};
const calculationOutcomes = {
  CALENDAR_EXCLUDED: '工资日历排除', INELIGIBLE: '资格排除', GENERATION_EXCLUDED: '生成条件未满足',
  STOPPED: '停止处理', OVERRIDDEN: '已覆盖', ZERO: '本实例按零计算',
};
const decisionText = {
  INCLUDED: '可计入',
  EXCLUDED: '资格组排除',
  UNASSIGNED: '本期本任职无可采用分配',
};

export function ElementDecisions({ rows, person, assignment, title, original }: {
  rows?: Models['PayrollElementDecision'][];
  person: string;
  assignment: string;
  title: string;
  original?: string;
}) {
  const prefix = original ? 'payroll-line-' + original + '-eligibility-' : 'pay-eligibility-' + assignment + '-';
  const [open, setOpen] = useState(() => !!window.history.state?.detailOpener?.startsWith(prefix));
  if (!rows?.length) return null;
  return (
    <details open={open} onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>{title}</summary>
      {rows.map((row, index) => (
        <Stack spacing={0.5} key={[row.from, row.groupRevision, row.componentId, row.deliveryId].join('/')}>
          <Typography>{row.name} · {decisionText[row.outcome]}</Typography>
          <ObjectDetailField label="适用期间">{row.from} 至 {row.until} 前</ObjectDetailField>
          <ObjectDetailField label="实际项目资格组">{row.selectionName} · {row.inherited ? '薪资组默认' : '本任职指定'}</ObjectDetailField>
          <ObjectDetailField label="归组修订">{row.membershipRevision}</ObjectDetailField>
          <ObjectDetailField label="薪资组修订">{row.groupRevision}</ObjectDetailField>
          <ObjectDetailField label="日历修订">{row.calendarRevision}</ObjectDetailField>
          {row.mappingRevision && <ObjectDetailField label="项目映射修订">{row.mappingRevision}</ObjectDetailField>}
          {row.deliveryId && <ObjectDetailField label="待遇下发">{row.deliveryId} · {row.received ? '已接收' : '未接收'}</ObjectDetailField>}
          {row.adoptionId && <ObjectDetailField label="采用号">{row.adoptionId}</ObjectDetailField>}
          {row.awardId && row.revision && (
            <Link id={prefix + index} state={{payrollSource: true, returnLabel: '返回工资工作台'}}
              onClick={rememberDetailOpener}
              to={'/personnel/employees/' + person + '/assignments/' + assignment + '?' +
                new URLSearchParams({tab: 'pay', allowanceId: row.awardId, allowanceRevision: row.revision})}>
              查看本项分配原件
            </Link>
          )}
        </Stack>
      ))}
    </details>
  );
}

function BenefitOriginal({ cost, onDenied }: {
  cost: Models['PayrollBenefitDeduction']; onDenied: () => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const { assignmentId, costId, sourceRevision: revision, month } = cost;
  const original = useRead(expanded ? JSON.stringify([assignmentId, costId, revision, month]) : undefined,
    () => api.GET('/api/v1/benefits/assignments/{assignmentId}/personal-costs/{costId}/revisions/{revision}', {
      params: { path: { assignmentId, costId, revision }, query: { month } },
    }).then(unwrap), 'fresh');
  useLayoutEffect(() => {
    if (original.status === 401 || original.status === 403 || original.status === 404) onDenied();
  }, [original.status, onDenied]);
  const data = original.data;
  return <details onToggle={event => setExpanded(event.currentTarget.open)}>
    <summary>查看个人费用原件</summary>
    {expanded && (original.error ? <>
      <Typography role="status">暂时无法读取这份个人费用原件。</Typography>
      <Button onClick={original.invalidate}>重新读取</Button>
    </> : data ? <>
      <ObjectDetailField label="所属月">{data.month}</ObjectDetailField>
      <ObjectDetailField label="业务日">{data.businessAt}</ObjectDetailField>
      {data.personalCents != null &&
        <ObjectDetailField label="个人费用">{cents(data.personalCents)} 元</ObjectDetailField>}
      {data.recordedAt && <ObjectDetailField label="办理时间">
        <time dateTime={data.recordedAt}>{recordedTime(data.recordedAt)}</time>
      </ObjectDetailField>}
      <ObjectDetailField label="个人费用号">{data.id}</ObjectDetailField>
      <ObjectDetailField label="费用来源修订">{data.revision}</ObjectDetailField>
      <ObjectDetailField label="个人费用采用号">{cost.adoptionId}</ObjectDetailField>
    </> : <Typography role="status">正在读取个人费用原件…</Typography>)}
  </details>;
}

type DetailProps = {
  value: Models['PayrollTrial'];
  history: boolean;
  deferFocus?: boolean;
  matchTrial?: boolean;
  backFromMembership: (opener?: string) => void;
  canCancel: boolean;
  cancel: () => void;
  showOriginal?: boolean;
  // null while the comparison reads access to salary sources separately.
  salaryHistory?: boolean | null;
  replay?: { run: () => void; notice?: string };
  onSourceDenied: () => void;
};
// A line can retain the same membership and number across multiple trials.
export function matchesPayrollTrial(params:URLSearchParams,value:DetailProps['value']) {
  return [['assignment',value.assignmentId],['period',value.periodId],['trial',value.id]]
    .every(([key,id]) => params.getAll(key).length === 1 && params.get(key)===id);
}
export function TrialFacts({ value, history, backFromMembership, canCancel, cancel, showOriginal, salaryHistory = history, replay, onSourceDenied, deferFocus, matchTrial }: DetailProps) {
  const { key: visit, state } = useLocation(),
    navigation = useNavigationType(),
    [params] = useSearchParams();
  const target = !matchTrial || matchesPayrollTrial(params,value);
  const membership = target ? params.get('membershipRevision') : null;
  const originalLine = params.get('memberLine');
  const matches = membership && params.getAll('membershipRevision').length === 1 && params.getAll('memberLine').length <= 1
    ? value.lines.filter((line, index) => line.member?.membershipRevision === membership && (originalLine === null || originalLine === String(originalNumber(line, index) - 1)))
    : [];
  const bookedLine = originalLine !== null && matches.length === 1 ? matches[0] : undefined;
  const first = matches[0]?.member;
  const selected = matches.every(({ member }) =>
    member?.group.revision === first?.group.revision && member?.calendar.revision === first?.calendar.revision &&
    member?.assignmentSource === first?.assignmentSource && member?.percent === first?.percent,
  ) ? first : undefined;
  const heading = useRef<HTMLHeadingElement>(null);
  const focused = useRef<{ visit: string; trial: string; target?: HTMLElement } | null>(null);
  const prefix = 'payroll-line-' + value.id + '-';
  useLayoutEffect(() => {
    if ((deferFocus && !(matchTrial && membership)) || focused.current?.visit === visit && focused.current.trial === value.id) return;
    focused.current = { visit, trial: value.id };
    const saved: unknown = navigation === 'POP' ? window.history.state?.detailOpener : state?.membershipOpener;
    if ((navigation === 'POP' || state?.payrollMembershipReturn) && document.activeElement !== document.body) return;
    // Let the workbench restore its own opener once its reads have settled.
    if (navigation === 'POP' && typeof saved === 'string' && !saved.startsWith(prefix)) return;
    const link = typeof saved === 'string' && saved.startsWith(prefix) ? document.getElementById(saved) : null;
    const row = state?.original === value.id && document.getElementById(prefix + state.originalLine);
    const target = link || row || heading.current;
    if (target) {
      focused.current.target = target;
      target.focus();
    }
  }, [visit, value.id, navigation, prefix, state, deferFocus, matchTrial, membership]);
  // Source links on preceding lines can appear after the page restores its
  // offset. Follow only the initial focus, until the user takes over.
  const waitingForHistory = salaryHistory === null;
  useLayoutEffect(() => {
    const entry = focused.current;
    const target = entry?.target;
    // A late read error adds a notice above an already focused line.
    // Defer new focus on error, but keep that existing line in view.
    if (!entry || !target || document.activeElement !== target) return;
    const pending = new AbortController();
    const cancel = () => {
      delete entry.target;
      pending.abort();
    };
    target.addEventListener('blur', cancel, { signal: pending.signal });
    for (const event of ['wheel', 'touchstart', 'pointerdown', 'keydown']) {
      window.addEventListener(event, cancel, { capture: true, passive: true, signal: pending.signal });
    }
    const frame = requestAnimationFrame(() => {
      if (pending.signal.aborted) return;
      if (document.activeElement === target) target.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      if (!waitingForHistory) cancel();
    });
    return () => { pending.abort(); cancelAnimationFrame(frame); };
  }, [visit, value.id, navigation, prefix, state, deferFocus, waitingForHistory]);
  const membershipPath = (revision: string, index: number) => {
    const source = new URLSearchParams(params);
    source.set('assignment', value.assignmentId);
    source.set('period', value.periodId);
    source.set('trial', value.id);
    source.set('membershipRevision', revision);
    source.set('memberLine', String(index));
    return '?' + source;
  };
  if (membership !== null)
    return (
      <ObjectDetailSection>
        <HistoryNotice label="返回工资试算" onReturn={() => backFromMembership(
          history && selected && bookedLine ? prefix + (Number(originalLine) + 1) + '-membership' : undefined,
        )} />
        {selected && history ? (
          <>
            <Typography component="h2" ref={heading} tabIndex={-1}>
              计薪归属原件
            </Typography>
            {bookedLine && (
              <>
                <ObjectDetailField label="工资原行号">{value.id}/{Number(originalLine) + 1}</ObjectDetailField>
                <ObjectDetailField label="工资项目">{resultName(bookedLine)}</ObjectDetailField>
                {bookedLine.displayAmount && <ObjectDetailField label="本段金额（显示到分）">{money(bookedLine.displayAmount)} 元</ObjectDetailField>}
              </>
            )}
            <ObjectDetailField label="薪资组">{selected.group.name}</ObjectDetailField>
            <ObjectDetailField label="本任职分配">{selected.percent}%</ObjectDetailField>
            <ObjectDetailField label="归组依据">{selected.selectionBasis}</ObjectDetailField>
            <ObjectDetailField label="计划支付日">{selected.calendar.payDate}</ObjectDetailField>
            <ObjectDetailField label="日历修订">{selected.calendar.revision}</ObjectDetailField>
            <ObjectDetailField label="薪资责任主体">{selected.group.employerName}</ObjectDetailField>
            <ObjectDetailField label="工资定义">
              {selected.group.definitionName || selected.group.definitionId}
            </ObjectDetailField>
            <ObjectDetailField label="归属修订">{selected.membershipRevision}</ObjectDetailField>
            <ObjectDetailField label="任职来源">{selected.assignmentSource}</ObjectDetailField>
          </>
        ) : (
          <Typography component="h2" ref={heading} tabIndex={-1}>所选归属原件不可用</Typography>
        )}
      </ObjectDetailSection>
    );
  return (
    <ObjectDetailSection>
      <Typography component="h2" className="object-section-title" tabIndex={-1} ref={heading}>
        试算结果
      </Typography>
      {showOriginal && <ObjectDetailField label="试算号">{value.id}</ObjectDetailField>}
      <ObjectDetailField label={value.lines.some((l) => l.allowance || l.bonus || l.benefit || l.calculation || l.resultItem && l.resultItem !== 'BASIC') ? '试算毛薪' : '基本工资试算毛薪'}>
        {money(value.gross)} 元
      </ObjectDetailField>
      <ObjectDetailField label="工资期">
        {value.calendar.month} · {value.calendarName} ·{' '}
        {value.calendar.basis === 'MIXED'
          ? '按期间折算'
          : value.calendar.basis === 'WEEKDAYS'
            ? '周一至周五'
            : '自然日'}
      </ObjectDetailField>
      <ObjectDetailField label="状态">{trialStatus[value.status]}</ObjectDetailField>
      {value.calculationDecisions?.map((d, index) => <Stack key={index}>
        <ObjectDetailField label={d.resultItemName}>{d.from} 至 {d.until} 前 · {calculationOutcomes[d.outcome]}</ObjectDetailField>
      </Stack>)}
      {history && <ElementDecisions rows={value.eligibility} person={value.personId}
        assignment={value.assignmentId} original={value.id} title="查看试算采用的项目资格" />}
      {history && replay && (
        <>
          <Button onClick={replay.run}>按原快照重演</Button>
          {replay.notice && <Typography role="status">{replay.notice}</Typography>}
        </>
      )}
      {value.lines.map((line, index) => {
        const number = originalNumber(line, index);
        // A daily award carries actual days in covered. For a configured
        // earning, covered measures the span, not the quantity used for pay.
        const configured = line.calculation && !line.frequency;
        const days = configured ? line.calculation?.quantity : line.covered;
        const denominator = configured ? undefined
          : line.member ? line.member.calendar.denominator : value.calendar.denominator;
        const source = line.bonus ? bonusRosterPath(line.bonus)
          : line.awardId && line.revision ? (line.allowance
            ? '/personnel/employees/' + value.personId + '/assignments/' + value.assignmentId + '?' +
              new URLSearchParams({ tab: 'pay', allowanceId: line.awardId, allowanceRevision: line.revision })
            : basePayOriginalPath(value.personId, value.assignmentId, line.awardId, line.revision))
          : undefined;
        return (
          <Stack key={prefix + number} data-result-item={line.resultItem} spacing={0.5}>
            <Typography component="h3" variant="subtitle2" id={prefix + number} tabIndex={-1}>
              {resultName(line)} · {line.from}{' '}
              起{line.until && '，至 ' + line.until + ' 前'}
            </Typography>
            {line.calculation && <details>
              <summary>查看本次计算</summary>
              <ObjectDetailField label="规则修订">{line.calculation.programRevision}</ObjectDetailField>
              {line.calculation.inputRevision && <ObjectDetailField label="输入修订">{line.calculation.inputRevision}</ObjectDetailField>}
              {line.calculation.fullQuantity != null && <ObjectDetailField label="全期数量">{line.calculation.fullQuantity}</ObjectDetailField>}
              {line.calculation.fullBasis != null && <ObjectDetailField label="全期基数">{line.calculation.fullBasis}</ObjectDetailField>}
              {line.calculation.partBasis != null && <ObjectDetailField label="分段基数">{line.calculation.partBasis}</ObjectDetailField>}
              {!configured && line.calculation.coverage != null && <ObjectDetailField label="覆盖比例">{line.calculation.coverage}</ObjectDetailField>}
              {line.calculation.quantity != null && <ObjectDetailField label="实际数量">{line.calculation.quantity}</ObjectDetailField>}
              {line.calculation?.unrounded && (
                <ObjectDetailField label={line.calculation.inputRevision ? '一次输入金额（元）' :
                  line.awardId ? '本段采用额（元）' : '本段规则计算值（元）'}>
                  {line.calculation.unrounded}
                </ObjectDetailField>
              )}
            </details>}
            {(history || showOriginal) && line.calculation?.inputRevision && (
              <Link id={prefix + number + '-input'} onClick={rememberDetailOpener}
                state={{ inputBack: true, fromTrial: true }}
                to={inputMenu.path + '?' + new URLSearchParams({
                  id: line.calculation.instanceId, revision: line.calculation.inputRevision,
                })}>
                查看输入原件
              </Link>
            )}
            {(history || showOriginal) && line.benefit && <BenefitOriginal cost={line.benefit} onDenied={onSourceDenied} />}
            {line.member && (
              <>
                <ObjectDetailField label="薪资组">{line.member.group.name}</ObjectDetailField>
                <ObjectDetailField label="计划支付日">{line.member.calendar.payDate}</ObjectDetailField>
                {history && (
                  <Link
                    id={prefix + number + '-membership'}
                    state={{ payrollMembership: true }}
                    onClick={rememberDetailOpener}
                    to={membershipPath(line.member.membershipRevision, number - 1)}
                  >
                    查看归组原件
                  </Link>
                )}
              </>
            )}
            {line.amount && (line.bonus || line.frequency) && <ObjectDetailField label="原约定">
              {money(line.amount)} 元/
              {line.bonus ? '次' : line.frequency === 'YEAR' ? '年' : line.frequency === 'DAY' ? '天' : '月'}
            </ObjectDetailField>}
            {line.time && (
              <>
                {days != null && days !== '' && <ObjectDetailField
                  label={line.time.kind === 'attendance' ? '已采用出勤天数' : '已采用缺勤天数'}
                >
                  {days} 天
                </ObjectDetailField>}
                {(history || showOriginal) && (
                  <Link
                    id={prefix + number + '-quantity'}
                    to={settlementLink(
                      {
                        assignment: value.assignmentId,
                        month: value.month,
                        period: value.periodId,
                        revision: line.time.revision,
                      },
                      line.time.kind,
                    )}
                    onClick={rememberDetailOpener}
                    state={{ fromPayroll: true, returnLabel: '返回工资试算' }}
                  >
                    查看数量原件
                  </Link>
                )}
              </>
            )}
            {configured && line.calculation?.coverage != null && <>
              {line.covered != null && <ObjectDetailField label="覆盖量">{line.covered}</ObjectDetailField>}
              <ObjectDetailField label="覆盖比例">{line.calculation.coverage}</ObjectDetailField>
            </>}
            {!line.bonus && !line.benefit && line.frequency !== 'DAY' && (
              <>
                {!!line.mapping?.revision && line.mapping.factor != null && <ObjectDetailField label="原报价折算期数">{line.mapping.factor}</ObjectDetailField>}
                {line.covered != null && denominator != null && denominator > 0 && <ObjectDetailField label="覆盖量 / 完整期分母">
                  {line.covered} / {denominator}
                </ObjectDetailField>}
              </>
            )}
            {line.displayAmount && (
              <ObjectDetailField label="本段金额（显示到分）">{money(line.displayAmount)} 元</ObjectDetailField>
            )}
            {!line.benefit && line.exact && <ObjectDetailField label="本段精确额（元）">{line.exact}</ObjectDetailField>}
            <details>
              <summary>查看采用依据</summary>
              {(history || showOriginal) && <ObjectDetailField label="工资原行号">{value.id}/{number}</ObjectDetailField>}
              {(history || showOriginal) && line.time && <>
                <ObjectDetailField label="数量采用号">{line.time.adoptionId}</ObjectDetailField>
                <ObjectDetailField label="数量来源修订">{line.time.revision}</ObjectDetailField>
              </>}
              {(showOriginal || history) && line.adoptionId &&
                <ObjectDetailField label="工资采用号">{line.adoptionId}</ObjectDetailField>}
              {salaryHistory && !line.benefit && !line.bonus && (
                <>
                  {line.awardId && <ObjectDetailField label={line.allowance ? '待遇分配号' : '基本工资核定号'}>{line.awardId}</ObjectDetailField>}
                  {line.deliveryId && <ObjectDetailField label={line.allowance ? '待遇下发事件号' : '核定下发事件号'}>{line.deliveryId}</ObjectDetailField>}
                </>
              )}
              {line.allowance && (
                <>
                  <ObjectDetailField label="享受口径">
                    {line.allowance.entitlement === 'PERSON' ? '按人' : '按任职'} ·{' '}
                    {line.allowance.entitlementMonth}
                  </ObjectDetailField>
                  <ObjectDetailField label="金额取法">
                    {line.allowance.mode === 'FIXED' ? '个人固定额' : '随计划标准'}
                  </ObjectDetailField>
                  <ObjectDetailField label="计划及资格原版">
                    {line.allowance.planSource} · {line.allowance.scopeVersion}
                  </ObjectDetailField>
                </>
              )}
              {line.member && (
                <>
                  <ObjectDetailField label="归组依据">
                    {line.member.selectionBasis} · {line.member.percent}%
                  </ObjectDetailField>
                  <ObjectDetailField label="薪资责任主体">{line.member.group.employerName}</ObjectDetailField>
                  <ObjectDetailField label="归组原件">{line.member.membershipRevision}</ObjectDetailField>
                  <ObjectDetailField label="日历修订">{line.member.calendar.revision}</ObjectDetailField>
                  {!!line.member.calendar.days?.length && <ObjectDetailField label="计薪日">{line.member.calendar.days.join('、')}</ObjectDetailField>}
                  {line.member.calendar.adjustment && (
                    <ObjectDetailField label="支付日调整依据">
                      {line.member.calendar.adjustment}
                    </ObjectDetailField>
                  )}
                </>
              )}
              {line.revision && <ObjectDetailField label={line.allowance ? '待遇修订' : '核定修订'}>{line.revision}</ObjectDetailField>}
              {line.mapping?.revision && <ObjectDetailField label="项目映射">
                {line.mapping.item || value.item} · {line.mapping.from} 起 · {line.mapping.revision}
              </ObjectDetailField>}
            </details>
            {!!line.appliedSteps?.length && (
              <ObjectDetailField label="原报价已应用步骤">{line.appliedSteps.join('、')}</ObjectDetailField>
            )}
            {(line.bonus ? history : salaryHistory) && source && (
              <Link
                id={prefix + number + '-source'}
                onClick={rememberDetailOpener}
                state={{ payrollSource: true }}
                to={source}
              >
                {line.bonus ? '查看奖金授予原件' : line.frequency === 'DAY' ? '查看单价原件' : line.allowance ? '查看待遇原件' : '查看核定原件'}
              </Link>
            )}
          </Stack>
        );
      })}
      <ObjectDetailField label="金额计算">
        常规计薪如需取整，先按规则取整，再按归组份额确定本段精确额。各工资项目分别汇总各段精确额，四舍五入到分。
      </ObjectDetailField>
      <details>
        <summary>日历、任职及规则版本</summary>
        <ObjectDetailField label="日历标识">{value.calendarId}</ObjectDetailField>
        <ObjectDetailField label="计薪归属">{value.allocationId}</ObjectDetailField>
        <ObjectDetailField label="任职来源">{value.assignmentSource}</ObjectDetailField>
        <ObjectDetailField label="基本工资规则">{value.rule}</ObjectDetailField>
      </details>
      {value.status !== 'CANCELLED' && canCancel && <Button onClick={cancel}>取消试算</Button>}
    </ObjectDetailSection>
  );
}
