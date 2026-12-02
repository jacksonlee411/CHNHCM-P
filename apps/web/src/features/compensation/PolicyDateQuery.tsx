import { useEffect, useState } from 'react';
import { Button, Stack } from '@mui/material';
import { DateField } from '@chnhcm/ui';

export function PolicyDateQuery({ referenceDate, selectedDate, onSelect, buttonId }: {
  buttonId?: string;
  referenceDate?: string;
  selectedDate?: string;
  onSelect: (day?: string) => void;
}) {
  const display = referenceDate ?? selectedDate ?? '';
  const [draft, setDraft] = useState(display);
  useEffect(() => setDraft(display), [display]);
  return (
    <Stack component="form" direction="row" alignItems="center" flexWrap="wrap" gap={1} sx={{ my: 1 }}
      onSubmit={event => { event.preventDefault(); onSelect(draft || undefined); }}>
      <DateField label="适用日期" size="small" value={draft} onChange={event => setDraft(event.target.value)} />
      <Button id={buttonId} type="submit" disabled={!draft}>查看该日</Button>
      {referenceDate !== undefined && <Button onClick={() => onSelect()}>返回当前记录</Button>}
    </Stack>
  );
}
