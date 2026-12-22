import { PayrollRecordPage } from './PayrollRecordPage';
import { useLayoutEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { Alert, Button, Typography } from '@mui/material';
import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { usePageTitle } from '../../shared/navigation';
import { BalanceResults } from './BalanceResults';
import { currentSource } from './forecastVisit';
import { forecastTarget } from './forecastModel';
import { useRegularWorkspace, useVerifiedPicks } from './regularReads';
import { RegularSelection } from './RegularSelection';
import { choiceLabel, RegularChoice } from './RegularChoice';
import type { Picks } from './sourceSelection';

export function ForecastDesk({ session }: { session: Models['Principal'] }) {
  usePageTitle('工资累计');
  const navigate = useNavigate();
  const { state, search } = useLocation();
  const ticket = forecastTarget(search);
  const [back] = useState(() => state?.fromForecastSource && ticket && (ticket.source.candidateId ? '工资封存与更正' : '拟发清单'));
  const [expired, expire] = useState(false);
  const workspace = useRegularWorkspace(session, 'payroll', !!ticket && !expired);
  const caps = workspace.data?.capabilities;
  const allowed = caps?.['payroll.accumulator.read']?.allowed === true && caps['payroll.read']?.allowed === true && caps['payroll.run']?.allowed === true;
  const verify = useRead(ticket && allowed ? search : undefined, () => currentSource(ticket!), 'fresh');
  const [selection, pick] = useState<Picks>({});
  const checked = useVerifiedPicks('payroll', selection, verify.data === true);
  const { payer, person, assignment } = checked.data ?? {};
  const denied = checked.unavailable || !ticket || expired || (!!caps && !allowed) || verify.data === false ||
    [workspace, verify].some(v => [401, 403, 404, 409].includes(v.status ?? 0));
  useLayoutEffect(() => {
    if (denied) expire(true);
    if (denied) pick({});
  }, [denied]);
  const error = denied ? '预测依据不可用，请返回重新选择。' : workspace.error || verify.error || checked.error;
  const source = !error && verify.data && allowed && ticket ? ticket.source : undefined;
  const day = source?.month + '-01';
  const selected = source && person && payer && person.id === source.personId && person.payerId === payer.id;
  const matched = !assignment || (assignment.id === assignment.assignmentId && assignment.personId === person?.id &&
    assignment.payerId === payer?.id);
  return <PayrollRecordPage actions={null} bodyLabel="工资累计正文" ready={!!source || !!error}
    identity={<Typography component="h1" className="record-control-name">工资累计</Typography>}
    navigation={<Button onClick={() => back ? navigate(-1) : navigate('/payroll/balances')}>返回{back || '工资累计'}</Button>}
    notices={error && <Alert severity="error" action={!denied && <Button onClick={() => {
      workspace.invalidate(); verify.invalidate(); checked.invalidate();
    }}>重新读取</Button>}>{error}</Alert>}>
    {source && checked.data && <ObjectForm>
      <ObjectDetailSection title="预测依据">
        {source.candidateId && <ObjectDetailField label="候选号">{source.candidateId}</ObjectDetailField>}
        <ObjectDetailField label="清单号">{source.proposalId}</ObjectDetailField>
        <ObjectDetailField label="拟发修订">{source.proposalRevision}</ObjectDetailField>
        <ObjectDetailField label="工资期">{source.periodId}</ObjectDetailField>
        <ObjectDetailField label="所属月">{source.month}</ObjectDetailField>
        {!source.candidateId && <ObjectDetailField label="拟发任职">{source.assignmentId}</ObjectDetailField>}
      </ObjectDetailSection>
      <ObjectDetailSection title="累计范围">
        <RegularSelection domain="payroll" order={[['payer', '薪资责任主体'], ['person', '人员']]}
          day={day} picks={checked.data} change={pick} onDenied={() => expire(true)} />
        {person && (!selected || !matched) && <Alert severity="warning">当前选择与预测依据不一致，请重新选择。</Alert>}
        {selected && (assignment ? <>
          {matched && <ObjectDetailField label="任职筛选">{choiceLabel(assignment)}</ObjectDetailField>}
          <Button onClick={() => pick({ payer, person })}>清除任职筛选</Button>
        </> : <RegularChoice domain="payroll" label="任职" onDenied={() => expire(true)} criteria={{
          purpose: 'assignment', payerId: payer!.id, personId: person!.id, businessAt: day,
        }} select={row => pick({ payer, person, assignment: row })} />)}
      </ObjectDetailSection>
      {selected && matched && <BalanceResults key={JSON.stringify([source, selection])}
        personId={source.personId} payerId={payer!.id} month={source.month} assignmentId={assignment?.id}
        source={source} onUnavailable={() => expire(true)} />}
    </ObjectForm>}
  </PayrollRecordPage>;
}
