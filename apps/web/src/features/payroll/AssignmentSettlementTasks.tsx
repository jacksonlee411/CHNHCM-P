import { Stack } from '@mui/material';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailSection, ObjectTextField } from '@chnhcm/ui';
import { rememberDetailOpener, useDetailOpener } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { settlementLink } from './SettlementForm';

const titles = { attendance: '出勤月结', absence: '无薪缺勤', tax: '税务评估', contribution: '参缴义务' };

export function AssignmentSettlementTasks({ assignmentId, day }: { assignmentId: string; day: string }) {
  const route = useLocation();
  const [params, setParams] = useSearchParams();
  const month = params.get('settlementMonth') ?? day.slice(0, 7);
  function setMonth(value: string) {
    const next = new URLSearchParams(params);
    next.set('settlementMonth', value);
    setParams(next, { replace: true, state: route.state, preventScrollReset: true });
  }
  const source = useRead(assignmentId + day, () =>
    api
      .GET('/api/v1/worktime/assignments/{assignmentId}/access', {
        params: { path: { assignmentId }, query: { month: day.slice(0, 7) } },
      })
      .then(unwrap),
  );
  useDetailOpener(!!source.data);
  const tasks = Object.entries(titles).filter(([task]) => source.data?.[task]);
  if (!tasks.length) return null;
  return (
    <ObjectDetailSection title="工时与税费">
      <ObjectTextField
        label="办理所属月"
        type="month"
        value={month}
        onChange={(e) => setMonth(e.target.value)}
      />
      <Stack direction="row" spacing={2} useFlexGap flexWrap="wrap">
        {month &&
          tasks.map(([task, title]) => (
            <Link
              key={task}
              id={'assignment-' + task}
              onClick={rememberDetailOpener}
              to={settlementLink({ assignment: assignmentId, month }, task)}
              state={{ fromPayroll: true, returnLabel: '返回任职资料' }}
            >
              {title}
            </Link>
          ))}
      </Stack>
    </ObjectDetailSection>
  );
}
