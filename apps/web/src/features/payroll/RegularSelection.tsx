import { Button, Stack, Typography } from '@mui/material';
import { ObjectDetailField } from '@chnhcm/ui';
import type { PayDomain } from './regularReceipt';
import { RegularChoice, choiceLabel } from './RegularChoice';
import { changePick, type Picks, type Stage } from './sourceSelection';

type Props = {
  order: Stage[];
  domain: PayDomain;
  day: string;
  picks: Picks;
  change: (next: Picks) => void;
  onDenied?: (status?: number) => void;
};

export function RegularSelection({ order, domain, day, picks, change, onDenied }: Props) {
  const next = order.findIndex(([purpose]) => !picks[purpose]);
  const index = next === -1 ? order.length : next;
  const [purpose, label] = order[index] ?? [];
  return <>
    {order.slice(0, index).map(([key, name]) => (
      <ObjectDetailField key={key} label={name}>
        <Stack direction="row" flexWrap="wrap" alignItems="center" gap={1}>
          <Typography>{choiceLabel(picks[key]!)}</Typography>
          <Button onClick={() => change(changePick(order, picks, key))}>更换{name}</Button>
        </Stack>
      </ObjectDetailField>
    ))}
    {purpose && /^\d{4}-\d{2}-\d{2}$/.test(day) && (
      <RegularChoice domain={domain} label={label} onDenied={onDenied} criteria={{
        purpose, businessAt: day, payerId: picks.payer?.id, accountId: picks.account?.id ?? picks.withholding?.id,
        personId: picks.person?.id, assignmentId: picks.assignment?.id,
      }} select={item => change(changePick(order, picks, purpose, item))} />
    )}
  </>;
}
