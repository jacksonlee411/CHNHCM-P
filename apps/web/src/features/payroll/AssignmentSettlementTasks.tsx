import { Stack, Typography } from '@mui/material';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailSection, ObjectTextField } from '@chnhcm/ui';
import { rememberDetailOpener, useDetailOpener } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { settlementLink } from './SettlementForm';

const titles = { attendance: '出勤月结', absence: '无薪缺勤', tax: '税务评估', contribution: '参缴义务' };
const taskNames = Object.keys(titles) as Array<keyof typeof titles>;

export function AssignmentSettlementTasks({ assignmentId, day }: { assignmentId: string; day: string }) {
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
  useDetailOpener(!!source.data);
  const tasks = taskNames.filter((task) =>
    task === 'attendance' || task === 'absence' ? source.data?.[`${task}Read`] : source.data?.[task],
  );
  return (
    <ObjectDetailSection title="工时与税费">
      <ObjectTextField
        label="办理所属月"
        type="month"
        value={month}
        onChange={(e) => setMonth(e.target.value)}
      />
      {months.length > 1 && <Typography role="alert">请选择一个办理所属月。</Typography>}
      {source.error && <Typography role="alert">{source.error}</Typography>}
      {source.data && !tasks.length && <Typography>本月无可用事项。</Typography>}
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
      </Stack>
    </ObjectDetailSection>
  );
}
