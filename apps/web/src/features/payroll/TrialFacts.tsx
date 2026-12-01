import { Button, Stack, Typography } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { useLayoutEffect, useRef } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { money } from '../compensation/rates';

export const trialStatus: Record<string, string> = {
  READY: '已试算',
  STALE: '需重新计算',
  CANCELLED: '已取消',
};
let originalLink: { visit: string; id: string } | undefined;

type DetailProps = {
  value: Models['PayrollTrial'];
  history: boolean;
  canCancel: boolean;
  cancel: () => void;
};
export function TrialFacts({ value, history, canCancel, cancel }: DetailProps) {
  const visit = useLocation().key;
  const heading = useRef<HTMLHeadingElement>(null);
  const focused = useRef<{ visit: string; trial: string } | null>(null);
  useLayoutEffect(() => {
    if (focused.current?.visit === visit && focused.current.trial === value.id) return;
    const link = originalLink?.visit === visit ? document.getElementById(originalLink.id) : null;
    (link ?? heading.current)?.focus();
    focused.current = { visit, trial: value.id };
    originalLink = undefined;
  }, [visit, value.id]);
  return (
    <ObjectDetailSection>
      <Typography component="h2" className="object-section-title" tabIndex={-1} ref={heading}>
        试算结果
      </Typography>
      <ObjectDetailField label="基本工资试算毛薪">{money(value.gross)} 元</ObjectDetailField>
      <ObjectDetailField label="工资期">
        {value.calendar.month} · {value.calendarName} ·{' '}
        {value.calendar.basis === 'WEEKDAYS' ? '周一至周五' : '自然日'}
      </ObjectDetailField>
      <ObjectDetailField label="状态">{trialStatus[value.status]}</ObjectDetailField>
      {value.lines.map((line) => (
        <Stack key={line.from} spacing={0.5}>
          <Typography component="h3" variant="subtitle2">
            基本工资 · {line.from} 起，至 {line.until} 前
          </Typography>
          <ObjectDetailField label="原约定">
            {money(line.amount)} 元/{line.frequency === 'YEAR' ? '年' : '月'}
          </ObjectDetailField>
          <ObjectDetailField label="原报价折算期数">{line.mapping.factor}</ObjectDetailField>
          <ObjectDetailField label="覆盖量 / 完整期分母">
            {line.covered} / {value.calendar.denominator}
          </ObjectDetailField>
          <ObjectDetailField label="舍入前金额（元）">{line.exact}</ObjectDetailField>
          <details>
            <summary>查看采用依据</summary>
            <ObjectDetailField label="核定修订">{line.revision}</ObjectDetailField>
            <ObjectDetailField label="项目映射">
              {line.mapping.from} 起 · {line.mapping.revision}
            </ObjectDetailField>
          </details>
          {line.appliedSteps.length > 0 && (
            <ObjectDetailField label="原报价已应用步骤">{line.appliedSteps.join('、')}</ObjectDetailField>
          )}
          {history && (
            <Link
              id={'trial-original-' + line.from}
              onClick={(e) => {
                originalLink = { visit, id: e.currentTarget.id };
              }}
              state={{ payrollSource: true }}
              to={
                '/personnel/employees/' +
                value.personId +
                '/assignments/' +
                value.assignmentId +
                '?' +
                new URLSearchParams({ tab: 'pay', award: line.awardId, awardRevision: line.revision })
              }
            >
              查看核定原件
            </Link>
          )}
        </Stack>
      ))}
      <ObjectDetailField label="舍入规则">各段按原额计算，基本工资合计四舍五入到分</ObjectDetailField>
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
