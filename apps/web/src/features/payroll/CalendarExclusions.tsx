import { Alert, Button, Checkbox, FormControlLabel, Stack, Typography } from '@mui/material';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import type { CalendarInput } from './GroupFields';

function sameSet(a: string[], b: string[]) {
  const ids = new Set(a);
  return ids.size === b.length && b.every(id => ids.has(id));
}

export function useCalendarExclusions(input?: CalendarInput) {
  const { groupId = '', month = '', expectedVersion, excludedElements } = input ?? {};
  const key = groupId && month ? JSON.stringify([groupId, month, expectedVersion]) : undefined;
  const read = useRead(key, async () => unwrap(await api.GET('/api/v1/payroll/member-calendars/exclusion-candidates', {
    params: { query: { groupId, month } },
  })), 'fresh');
  const stale = !!read.data && read.data.expectedVersion !== expectedVersion;
  const current = stale ? undefined : read.data;
  const initial = current?.excludedElements ?? [];
  const selected = excludedElements ?? initial;
  const items = current?.items ?? [];
  const segments = new Map<string, typeof items>();
  for (const item of items) {
    const rows = segments.get(item.id);
    if (rows) rows.push(item);
    else segments.set(item.id, [item]);
  }
  // Go checks all affected segments, including segments unavailable for display.
  const editable = (id: string) => segments.get(id)?.every(item => item.editable) === true;
  const changes = current && excludedElements !== undefined
    ? [...new Set([...selected, ...initial])].filter(id => selected.includes(id) !== initial.includes(id))
    : [];
  const lost = changes.some(id => !editable(id));
  // Retain readable edits. For a hidden item keep only the stored calendar
  // selection so that restoring access cannot replay a private draft.
  const hidden = changes.some(id => !segments.has(id));
  const readable = hidden
    ? [...selected.filter(id => segments.has(id)), ...initial.filter(id => !segments.has(id))]
    : selected;
  const restored = sameSet(readable, initial) ? undefined : readable;
  const blocked = read.status === 403 || stale || (excludedElements !== undefined && (!current || lost));
  return { modified: excludedElements !== undefined, read, current, initial, selected, segments, editable, stale, lost, hidden, restored, blocked };
}

export function CalendarExclusions({ context, update }: {
  context: ReturnType<typeof useCalendarExclusions>;
  update: (ids: string[] | undefined) => void;
}) {
  const { read, current, initial, selected, segments, editable, stale, lost } = context;
  const retained = initial.filter(id => !segments.has(id));
  return <ObjectDetailSection title="本期排除项目">
    {stale ? <Alert severity="warning">日历版本已变化。请核对未保存内容后重新读取整份日历。</Alert>
      : read.error ? <Alert severity="warning">
          暂时无法读取排除项目，未更改的排除项将保留。
          <Button onClick={read.invalidate}>重新读取</Button>
          {context.modified && <Button onClick={() => update(undefined)}>恢复排除原值</Button>}
        </Alert>
      : !current ? <Typography role="status">正在读取本期项目…</Typography>
      : <>
        {lost && <Alert severity="warning">
          部分改动已不允许办理，请恢复原排除选择。
          <Button onClick={() => update(undefined)}>恢复排除原值</Button>
        </Alert>}
        {!segments.size && !initial.length && <Typography>本期没有可见的排除项目。</Typography>}
        {retained.length > 0 && <Typography>保留 {retained.length} 项不在可选范围内的原排除。</Typography>}
        {[...segments].map(([id, rows]) => {
          const allowed = editable(id);
          return <Stack key={id}>
            <FormControlLabel control={<Checkbox checked={selected.includes(id)} disabled={!allowed || lost}
              onChange={(_, checked) => {
                const next = checked ? [...selected, id] : selected.filter(value => value !== id);
                update(sameSet(next, initial) ? undefined : next);
              }} />} label={rows[0].code + ' · ' + rows[0].name} />
            {rows.map(row => <Typography key={row.revision + '/' + row.from} variant="body2">
              {row.code} · {row.name} · {row.from} 至 {row.until} 前
            </Typography>)}
            <details><summary>查看项目来源</summary>
              <ObjectDetailField label="项目号">{id}</ObjectDetailField>
              {rows.map(row => <ObjectDetailField key={row.revision + '/' + row.from} label={row.from + ' 生效段'}>
                处理列表 {row.programId} · 修订 {row.revision}
              </ObjectDetailField>)}
            </details>
          </Stack>;
        })}
      </>}
  </ObjectDetailSection>;
}

export function OriginalExclusions({ ids }: { ids?: string[] }) {
  return <ObjectDetailField label="本期排除项目">
    {ids?.length ? ids.map(id => <div key={id}>{id}</div>) : '无'}
  </ObjectDetailField>;
}
