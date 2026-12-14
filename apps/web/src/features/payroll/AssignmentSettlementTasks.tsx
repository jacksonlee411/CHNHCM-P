import { useLayoutEffect } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailSection, ObjectTextField } from '@chnhcm/ui';
import { rememberDetailOpener, useDetailOpener } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { personalCostsLink } from '../benefits/PersonalCosts';
import { settlementLink } from './SettlementForm';

const titles = { attendance: '出勤月结', absence: '无薪缺勤', tax: '税务评估', contribution: '参缴义务' };
const taskNames = Object.keys(titles) as Array<keyof typeof titles>;

export function AssignmentSettlementTasks({ assignmentId, day, onReady }: {
  assignmentId: string;
  day: string;
  onReady: (entry: string) => void;
}) {
  const route = useLocation();
  const [params, setParams] = useSearchParams();
  const months = params.getAll('settlementMonth');
  const month = months.length > 1 ? '' : (months[0] ?? day.slice(0, 7));
  function setMonth(value: string) {
    const next = new URLSearchParams(params);
    next.set('settlementMonth', value);
    setParams(next, { replace: true, state: route.state, preventScrollReset: true });
  }
  const source = useRead(
    month ? JSON.stringify([assignmentId, month]) : undefined,
    () => api.GET('/api/v1/worktime/assignments/{assignmentId}/access', {
      params: { path: { assignmentId }, query: { month } },
    }).then(unwrap),
    'fresh',
  );
  const returningFromCosts = window.history.state?.detailOpener === 'assignment-personal-costs';
  const ready = !!source.data || !!source.error;
  useLayoutEffect(() => {
    if (ready && returningFromCosts) onReady(route.key);
  }, [ready, returningFromCosts, route.key, onReady]);
  useDetailOpener(ready, returningFromCosts ? 'settlement-month' : undefined);
  const showCosts = source.data?.deductionRead;
  const tasks = taskNames.filter((task) =>
    task === 'attendance' || task === 'absence' ? source.data?.[`${task}Read`] : source.data?.[task],
  );
  return (
    <ObjectDetailSection title="工时与税费">
      <ObjectTextField
        id="settlement-month"
        label="办理所属月"
        type="month"
        value={month}
        onChange={(e) => setMonth(e.target.value)}
      />
      {months.length > 1 && <Typography role="alert">请选择一个办理所属月。</Typography>}
      {source.error && (
        <Stack direction="row" alignItems="center" spacing={1}>
          <Typography role="alert">{source.error}</Typography>
          <Button onClick={source.invalidate}>重试查询办理权限</Button>
        </Stack>
      )}
      {source.data && !tasks.length && !showCosts && <Typography>本月无可用事项。</Typography>}
      <Stack direction="row" spacing={2} useFlexGap flexWrap="wrap">
        {tasks.map((task) => (
            <Link
              key={task}
              id={'assignment-' + task}
              onClick={rememberDetailOpener}
              to={settlementLink({ assignment: assignmentId, month }, task)}
              state={{ fromPayroll: true, returnLabel: '返回任职资料' }}
            >
              {titles[task]}
            </Link>
          ))}
        {showCosts && (
          <Link id="assignment-personal-costs" onClick={rememberDetailOpener}
            to={personalCostsLink(assignmentId, month)} state={{ costReturn: 'assignment' }}>
            福利个人费用
          </Link>
        )}
      </Stack>
    </ObjectDetailSection>
  );
}
