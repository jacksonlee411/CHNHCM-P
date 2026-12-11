import { basePayOriginalPath } from '../compensation/basePay';
import { bonusRosterPath } from '../compensation/BonusCycles';
import { settlementLink } from './SettlementForm';
import { Button, Stack, Typography } from '@mui/material';
import { HistoryNotice, ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { rememberDetailOpener } from '../../shared/navigation';
import { message } from '../../shared/useRead';
import { useLayoutEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { money } from '../compensation/rates';

export const trialStatus: Record<string, string> = {
  READY: '已试算',
  STALE: '需重新计算',
  CANCELLED: '已取消',
};
let originalLink: { visit: string; id: string } | undefined;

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
  const visit = useLocation().key;
  const prefix = 'pay-eligibility-' + (original || assignment) + '-';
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
              onClick={(event) => {
                rememberDetailOpener(event);
                if (original) originalLink = {visit, id: event.currentTarget.id};
              }}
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

type DetailProps = {
  value: Models['PayrollTrial'];
  history: boolean;
  canCancel: boolean;
  cancel: () => void;
};
export function TrialFacts({ value, history, canCancel, cancel }: DetailProps) {
  const location = useLocation(),
    visit = location.key,
    navigate = useNavigate(),
    [params] = useSearchParams();
  const membership = params.get('membershipRevision');
  const originalLine = params.get('memberLine');
  const matches = value.lines.filter((line, index) =>
    line.member?.membershipRevision === membership && (originalLine === null || originalLine === String(index)),
  );
  const first = matches[0]?.member;
  const selected = matches.every(({ member }) =>
    member?.group.revision === first?.group.revision && member?.calendar.revision === first?.calendar.revision &&
    member?.assignmentSource === first?.assignmentSource && member?.percent === first?.percent,
  ) ? first : undefined;
  const heading = useRef<HTMLHeadingElement>(null);
  const focused = useRef<{ visit: string; trial: string } | null>(null);
  useLayoutEffect(() => {
    if (focused.current?.visit === visit && focused.current.trial === value.id) return;
    const link = originalLink?.visit === visit ? document.getElementById(originalLink.id) : null;
    (link ?? heading.current)?.focus();
    focused.current = { visit, trial: value.id };
    if (!membership) originalLink = undefined;
  }, [visit, value.id, membership]);
  const [replayed, setReplay] = useState<{ id: string; text: string }>();
  if (membership)
    return (
      <ObjectDetailSection>
        <HistoryNotice
          label="返回工资试算"
          onReturn={() => {
            if (location.state?.payrollMembership) navigate(-1);
            else {
              const next = new URLSearchParams(params);
              next.delete('membershipRevision');
              next.delete('memberLine');
              navigate('?' + next, { replace: true });
            }
          }}
        />
        {selected && history ? (
          <>
            <Typography component="h2" ref={heading} tabIndex={-1}>
              计薪归属原件
            </Typography>
            <ObjectDetailField label="工资组">{selected.group.name}</ObjectDetailField>
            <ObjectDetailField label="本任职分配">{selected.percent}%</ObjectDetailField>
            <ObjectDetailField label="归组依据">{selected.selectionBasis}</ObjectDetailField>
            <ObjectDetailField label="计划支付日">{selected.calendar.payDate}</ObjectDetailField>
            <ObjectDetailField label="日历修订">{selected.calendar.revision}</ObjectDetailField>
            <ObjectDetailField label="支付主体">{selected.group.employerName}</ObjectDetailField>
            <ObjectDetailField label="工资定义">
              {selected.group.definitionName || selected.group.definitionId}
            </ObjectDetailField>
            <ObjectDetailField label="归属修订">{selected.membershipRevision}</ObjectDetailField>
            <ObjectDetailField label="任职来源">{selected.assignmentSource}</ObjectDetailField>
          </>
        ) : (
          <Typography>所选归属原件不可用</Typography>
        )}
      </ObjectDetailSection>
    );
  return (
    <ObjectDetailSection>
      <Typography component="h2" className="object-section-title" tabIndex={-1} ref={heading}>
        试算结果
      </Typography>
      <ObjectDetailField label={value.lines.some((l) => l.allowance || l.bonus) ? '试算毛薪' : '基本工资试算毛薪'}>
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
      {history && <ElementDecisions rows={value.eligibility} person={value.personId}
        assignment={value.assignmentId} original={value.id} title="查看试算采用的项目资格" />}
      {history && (
        <>
          <Button
            onClick={async () => {
              try {
                const v = unwrap(
                  await api.GET('/api/v1/payroll/trials/{id}/replay', { params: { path: { id: value.id } } }),
                );
                setReplay({ id: value.id, text: '原快照重演毛薪 ' + money(v.gross) + ' 元' });
              } catch (e) {
                setReplay({ id: value.id, text: message(e) });
              }
            }}
          >
            按原快照重演
          </Button>
          {replayed?.id === value.id && <Typography role="status">{replayed.text}</Typography>}
        </>
      )}
      {value.lines.map((line, index) => (
        <Stack
          key={(line.time?.kind || '') + line.from + line.adoptionId + (line.member?.group.id || '')}
          spacing={0.5}
        >
          <Typography component="h3" variant="subtitle2">
            {line.time?.kind === 'absence' ? '无薪缺勤' : line.bonus?.name || line.allowance?.name || '基本工资'} · {line.from}{' '}
            起，至 {line.until} 前
          </Typography>
          {line.member && (
            <>
              <ObjectDetailField label="工资组">{line.member.group.name}</ObjectDetailField>
              <ObjectDetailField label="计划支付日">{line.member.calendar.payDate}</ObjectDetailField>
              {history && (
                <Link
                  id={'member-' + line.adoptionId + '-' + line.from + '-' + line.member.group.id}
                  state={{ payrollMembership: true }}
                  onClick={(e) => {
                    originalLink = { visit, id: e.currentTarget.id };
                  }}
                  to={
                    '?' +
                    new URLSearchParams({
                      ...Object.fromEntries(params),
                      membershipRevision: line.member.membershipRevision,
                      memberLine: String(index),
                    })
                  }
                >
                  查看归组原件
                </Link>
              )}
            </>
          )}
          <ObjectDetailField label="原约定">
            {money(line.amount)} 元/
            {line.bonus ? '次' : line.frequency === 'YEAR' ? '年' : line.frequency === 'DAY' ? '天' : '月'}
          </ObjectDetailField>
          {line.time && (
            <>
              <ObjectDetailField
                label={line.time.kind === 'attendance' ? '已采用出勤天数' : '已采用缺勤天数'}
              >
                {line.covered} 天
              </ObjectDetailField>
              {history && (
                <Link
                  id={'quantity-' + line.adoptionId + '-' + line.from + '-' + line.member?.group.id}
                  to={settlementLink(
                    {
                      assignment: value.assignmentId,
                      month: value.month,
                      period: value.periodId,
                      revision: line.time.revision,
                    },
                    line.time.kind,
                  )}
                  onClick={(e) => {
                    originalLink = { visit, id: e.currentTarget.id };
                  }}
                  state={{ fromPayroll: true, returnLabel: '返回工资试算' }}
                >
                  查看数量原件
                </Link>
              )}
            </>
          )}
          {!line.bonus && line.frequency !== 'DAY' && (
            <>
              <ObjectDetailField label="原报价折算期数">{line.mapping.factor}</ObjectDetailField>
              <ObjectDetailField label="覆盖量 / 完整期分母">
                {line.covered} / {line.member?.calendar.denominator ?? value.calendar.denominator}
              </ObjectDetailField>
            </>
          )}
          {line.displayAmount && (
            <ObjectDetailField label="本段金额（显示到分）">{money(line.displayAmount)} 元</ObjectDetailField>
          )}
          <ObjectDetailField label="舍入前金额（元）">{line.exact}</ObjectDetailField>
          <details>
            <summary>查看采用依据</summary>
            {history && !line.bonus && !line.allowance && line.frequency !== 'DAY' && (
              <>
                <ObjectDetailField label="工资原行号">{value.id}/{index + 1}</ObjectDetailField>
                <ObjectDetailField label="工资采用号">{line.adoptionId}</ObjectDetailField>
                <ObjectDetailField label="基本工资核定号">{line.awardId}</ObjectDetailField>
                <ObjectDetailField label="核定下发事件号">{line.deliveryId}</ObjectDetailField>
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
                <ObjectDetailField label="支付主体">{line.member.group.employerName}</ObjectDetailField>
                <ObjectDetailField label="归组原件">{line.member.membershipRevision}</ObjectDetailField>
                <ObjectDetailField label="日历修订">{line.member.calendar.revision}</ObjectDetailField>
                <ObjectDetailField label="计薪日">{line.member.calendar.days.join('、')}</ObjectDetailField>
                {line.member.calendar.adjustment && (
                  <ObjectDetailField label="支付日调整依据">
                    {line.member.calendar.adjustment}
                  </ObjectDetailField>
                )}
              </>
            )}
            <ObjectDetailField label="核定修订">{line.revision}</ObjectDetailField>
            <ObjectDetailField label="项目映射">
              {line.mapping.item || value.item} · {line.mapping.from} 起 · {line.mapping.revision}
            </ObjectDetailField>
          </details>
          {line.appliedSteps.length > 0 && (
            <ObjectDetailField label="原报价已应用步骤">{line.appliedSteps.join('、')}</ObjectDetailField>
          )}
          {history && (
            <Link
              id={'trial-original-' + line.adoptionId + '-' + line.from + '-' + (line.member?.group.id || '')}
              onClick={(e) => {
                originalLink = { visit, id: e.currentTarget.id };
              }}
              state={{ payrollSource: true }}
              to={line.bonus ? bonusRosterPath(line.bonus) : line.allowance ?
                '/personnel/employees/' + value.personId + '/assignments/' + value.assignmentId + '?' +
                  new URLSearchParams({ tab: 'pay', allowanceId: line.awardId, allowanceRevision: line.revision }) :
                basePayOriginalPath(value.personId, value.assignmentId, line.awardId, line.revision)
              }
            >
              {line.bonus ? '查看奖金授予原件' : line.frequency === 'DAY' ? '查看单价原件' : line.allowance ? '查看待遇原件' : '查看核定原件'}
            </Link>
          )}
        </Stack>
      ))}
      <ObjectDetailField label="舍入规则">各段按原额计算，各工资项目合计四舍五入到分</ObjectDetailField>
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
