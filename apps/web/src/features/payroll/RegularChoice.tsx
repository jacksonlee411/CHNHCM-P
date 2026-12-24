import { useId, useLayoutEffect, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { ObjectTextField } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { insurance } from './sourceFields';
import { selectedChoice, useRegularChoices, type ChoiceCriteria } from './regularReads';
import type { PayDomain } from './regularReceipt';

export function choiceLabel(item: Models['RegularChoice']) {
  const label = item.kind === 'enrollment' && item.label && Object.hasOwn(insurance, item.label)
    ? insurance[item.label] : item.label;
  const text = [label, item.code].filter(Boolean).join(' · ');
  const showId = ['assignment', 'enrollment', 'proposal', 'assessment'].includes(item.kind);
  return text && showId && !text.includes(item.id) ? text + ' · ' + item.id : text || item.id;
}

type Props = {
  domain: PayDomain;
  criteria: ChoiceCriteria;
  label: string;
  select: (choice: Models['RegularChoice']) => void;
  automatic?: () => boolean;
  onDenied?: (status?: number) => void;
};

// The date, purpose and upstream objects are part of the search identity.
// Re-entering a previous scope starts at page one with no stale matches.
export function RegularChoice(props: Props) {
  return <ChoiceResults key={JSON.stringify([props.domain, props.criteria])} {...props} />;
}

function ChoiceResults({ domain, criteria, label, select, onDenied, automatic }: Props) {
  const id = useId();
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [edited, edit] = useState(false);
  const view = useRegularChoices(domain, criteria.businessAt ? {
    ...criteria, page, q: search.trim() || undefined,
  } : undefined, edited ? undefined : automatic);
  useLayoutEffect(() => {
    if ([401, 403, 404].includes(view.status ?? 0)) onDenied?.(view.status);
  }, [view.status]);
  const items = view.data?.items;
  return (
    <Stack spacing={1}>
      <ObjectTextField
        label={'查找' + label}
        value={search}
        onChange={event => { edit(true); setPage(1); setSearch(event.target.value); }}
        slotProps={{ htmlInput: { 'aria-controls': id } }}
      />
      <Stack id={id} role="group" aria-label={label + '查询结果'} spacing={1}>
        {view.error && <Alert severity="error" action={<Button onClick={view.invalidate}>重试查询</Button>}>
          {view.error}
        </Alert>}
        {items?.length === 0 && <Typography role="status">没有可选记录。</Typography>}
        {items?.map(item => (
          <Button
            key={JSON.stringify([item.kind, item.id, item.revision, item.sourceVersion])}
            sx={{ justifyContent: 'flex-start', overflowWrap: 'anywhere' }}
            onClick={() => select(selectedChoice(item, { ...criteria, page, q: search.trim() || undefined }))}
          >
            {choiceLabel(item)}
          </Button>
        ))}
        {view.data && (page > 1 || view.data.hasMore) && (
          <Stack direction="row" alignItems="center" flexWrap="wrap">
            <Button disabled={page === 1} onClick={() => { edit(true); setPage(page - 1); }}>上一页</Button>
            <Typography role="status">第 {page} 页</Typography>
            <Button disabled={!view.data.hasMore} onClick={() => { edit(true); setPage(page + 1); }}>下一页</Button>
          </Stack>
        )}
      </Stack>
    </Stack>
  );
}
