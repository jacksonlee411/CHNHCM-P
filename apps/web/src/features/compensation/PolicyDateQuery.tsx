import { useEffect, useState } from 'react';
import { Button, Stack } from '@mui/material';
import { DateField } from '@chnhcm/ui';

export function PolicyDateQuery({ referenceDate, selectedDate, onSelect }: {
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
      <Button type="submit">查看该日</Button>
      {referenceDate && <Button onClick={() => onSelect()}>返回当前记录</Button>}
    </Stack>
  );
}
