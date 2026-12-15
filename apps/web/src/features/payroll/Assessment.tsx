import { Button } from '@mui/material';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, recordedTime } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { SettlementPageFrame, cents, useSettlementCommand, useSettlementLocation, type Operator } from './SettlementForm';

const tax = '/api/v1/tax/assignments/{assignmentId}/assessment';
const contribution = '/api/v1/contribution/assignments/{assignmentId}/assessment';
export function Assessment({ session }: { session: Operator }) {
  const { task, assignmentId, month, revision, invalidOriginal } = useSettlementLocation();
  const taxes = task === 'tax';
  const title = taxes ? '税务评估' : '参缴义务';
  const invalid = invalidOriginal || !assignmentId || !/^\d{4}-(0[1-9]|1[0-2])$/.test(month);
  const params = { path: { assignmentId }, query: { month, revision } };
  const view = useRead(
    invalid ? undefined : JSON.stringify([session.instanceId, session.subjectId, task, params]),
    () => api.GET(taxes ? tax : contribution, { params }).then(unwrap),
    'fresh',
  );
  const feedback = useSettlementCommand(session, view.invalidate);
  const record = view.data?.record;
  const mismatch = !!view.data && (!!record && (record.assignmentId !== assignmentId || record.month !== month ||
    !record.revision || taxes !== ('grossCents' in record)) || !!revision && record?.revision !== revision);
  const error = invalid || mismatch || (view.data && 'regular' in view.data && view.data.regular) ? '当前无法查看所选原件，请核对修订。' : view.error;
  const v = error ? undefined : record;
  return <SettlementPageFrame title={title} ready={!!view.data || !!error} readError={error} feedback={feedback}
    actions={view.error && <Button onClick={view.invalidate}>重新读取</Button>}>
    <ObjectForm>
      <ObjectDetailSection title={month + ' 工资薪金'}>
        {v ? <>
          <ObjectDetailField label="责任主体">{v.authorityId}</ObjectDetailField>
          <ObjectDetailField label={taxes ? '税区' : '参缴地'}>{v.region}</ObjectDetailField>
          <ObjectDetailField label="核准依据">{v.evidence} · {v.basisKind === 'SYNTHETIC' ? '合成样本' : '业务核准原件'}</ObjectDetailField>
          <ObjectDetailField label={taxes ? '适用税额' : '个人应缴'}>{cents(v.amountCents)} 元</ObjectDetailField>
          {'grossCents' in v ? <ObjectDetailField label="评估毛薪">{cents(v.grossCents)} 元</ObjectDetailField> :
            v.employerCents != null && <ObjectDetailField label="单位承担">{cents(v.employerCents)} 元</ObjectDetailField>}
          <ObjectDetailField label="确认时刻"><time dateTime={v.recordedAt}>{recordedTime(v.recordedAt)}</time></ObjectDetailField>
          <ObjectDetailField label="确认人">{v.operator}</ObjectDetailField>
          <ObjectDetailField label="确认修订">{v.revision}</ObjectDetailField>
        </> : view.data && !error && '本期尚无确认依据。'}
      </ObjectDetailSection>
    </ObjectForm>
  </SettlementPageFrame>;
}
