import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import { Typography } from '@mui/material';
import { yuan } from './settlementAmount';
import { insurance } from './sourceFields';

type Events = NonNullable<Models['ContributionDetail']['payrollCollections']>;

export function PayrollCollections({ events }: { events?: Events }) {
  if (!events) return null;
  if (!events.length) return <Typography role="status">本版及此前尚无工资实扣。</Typography>;
  return <ObjectDetailSection title="工资实扣历史">
    {events.map((entry, index) => <ObjectDetailSection key={entry.eventId}
      title={'第 ' + (index + 1) + ' 次' + (entry.reversal ? ' · 冲回' : '')}>
      <ObjectDetailField label="该次实扣">{yuan(entry.deltaCents)}</ObjectDetailField>
      <ObjectDetailField label="该次后全月实扣">{yuan(entry.monthCents)}</ObjectDetailField>
      <ObjectDetailField label="原采用现状">{entry.status === 'valid' ? '核验通过' : '已失效'}</ObjectDetailField>
      <details>
        <summary>查看第 {index + 1} 次扣收依据</summary>
        <ObjectDetailField label="扣收事件号">{entry.eventId}</ObjectDetailField>
        {entry.previousEventId && <ObjectDetailField label="上一事件号">{entry.previousEventId}</ObjectDetailField>}
        <ObjectDetailField label="该次核定修订">{entry.assessmentRevision}</ObjectDetailField>
        {entry.lines.map(line => <ObjectDetailSection key={line.obligationId + '/' + line.revision}
          title={insurance[line.kind] + (line.carried ? ' · 沿用原分配' : '')}>
          <ObjectDetailField label="承担任职">{line.assignmentId}</ObjectDetailField>
          <ObjectDetailField label="该次实扣">{yuan(line.deltaCents)}</ObjectDetailField>
          <ObjectDetailField label="该次后全月实扣">{yuan(line.monthCents)}</ObjectDetailField>
          <ObjectDetailField label="义务原号">{line.obligationId}</ObjectDetailField>
          <ObjectDetailField label="义务修订">{line.revision}</ObjectDetailField>
          {line.allocationId && <ObjectDetailField label="分配号">{line.allocationId}</ObjectDetailField>}
          {line.originalAllocationId && <ObjectDetailField label="冲回所指分配号">{line.originalAllocationId}</ObjectDetailField>}
        </ObjectDetailSection>)}
      </details>
    </ObjectDetailSection>)}
  </ObjectDetailSection>;
}
