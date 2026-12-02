import { Typography } from '@mui/material';
import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField } from '@chnhcm/ui';
import { labels } from './Target';

export function AppointmentOriginal({ decision }: { decision: Models['DecisionOption'] }) {
  const { ref } = decision;
  return (
    <>
      <Typography>任用决定 {decision.number}</Typography>
      <Typography>原单 {ref.source}，修订 {ref.version}</Typography>
      {ref.line && <Typography>名单行 {ref.line}，修订 {ref.lineRevision}</Typography>}
      {(['employer', 'department', 'job', 'position', 'bu', 'location'] as const).map(key =>
        decision[key] && <ObjectDetailField key={key} label={'原单' + labels[key]}>{decision[key].name}</ObjectDetailField>
      )}
      {decision.arrival && <ObjectDetailField label="原单到岗日">{decision.arrival}</ObjectDetailField>}
      {decision.lastDay && <ObjectDetailField label="原单最后任职日">{decision.lastDay}</ObjectDetailField>}
    </>
  );
}
