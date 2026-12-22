import { useContext, useId, useLayoutEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { ObjectTextField } from '@chnhcm/ui';
import { useRegularChoices } from './regularReads';
import { EvidenceContext, useEvidenceFallback, useEvidenceFocus } from './EvidenceReturn';

export function AssessmentVersions({ assignmentId, month, enabled, conflict }: { assignmentId: string; month: string; enabled: boolean; conflict: boolean }) {
  const [params] = useSearchParams();
  const visit = useContext(EvidenceContext)!;
  const restore = useEvidenceFocus();
  const id = useId();
  const [search, change] = useState(visit.point?.search ?? '');
  const [page, move] = useState(visit.point?.page ?? 1);
  const [refused, refuse] = useState(false);
  const list = useRegularChoices('tax', enabled && !refused ? {
    purpose: 'assessment', businessAt: month + '-01', assignmentId, q: search.trim() || undefined, page,
  } : undefined);
  const denied = [401, 403, 404].includes(list.status ?? 0);
  useLayoutEffect(() => {
    if (denied) { refuse(true); change(''); move(1); visit.restrict(); }
  }, [denied]);
  const items = list.data?.items;
  const error = refused || denied ? '当前不可查看评估原版，请重新查询。' : list.error || (items?.some(row => row.id !== row.revision || !row.sourceVersion) ?
    '无法核对评估与拟发修订。' : undefined);
  // The current assessment can have an independent error above this list.
  const originalError = useRef<HTMLDivElement>(null);
  useEvidenceFallback(enabled && (!!items || !!error), !!error, originalError);
  if (!enabled) return null;
  return <Stack spacing={1}>
    {conflict && !error && !!items?.length && <Typography role="status">请按拟发修订选择本月的评估原版。</Typography>}
    <ObjectTextField label="查找评估原版" value={search} slotProps={{ htmlInput: { 'aria-controls': id } }}
      onChange={event => { visit.clear(); refuse(false); move(1); change(event.target.value); }} />
    <Stack id={id} role="group" aria-label="评估原版查询结果">
      {error && <Alert ref={originalError} severity="warning" tabIndex={-1} action={<Button onClick={() => { refuse(false); list.invalidate(); }}>重新查询</Button>}>{error}</Alert>}
      {!error && items?.map(({ id, label, revision, sourceVersion }) => {
        const next = new URLSearchParams(params);
        next.set('revision', id);
        const reference = id + '/' + sourceVersion;
        return <Button key={reference} component={Link} to={'?' + next} ref={node => restore(node, reference)}
          sx={{ justifyContent: 'flex-start', overflowWrap: 'anywhere' }}
          onClick={event => visit.leaving(event, { reference, page, search })}
          state={{ fromPayroll: true, returnLabel: '返回税务评估', assessmentSelection: { revision, sourceVersion } }}>
          {label || '评估修订'}{label?.includes(id) ? '' : ' · ' + id} · 拟发修订 {sourceVersion}
        </Button>;
      })}
      {!items?.length && items && <Typography role="status">没有可选记录。</Typography>}
      {items && (page > 1 || list.data?.hasMore) && <Stack direction="row">
        <Button disabled={page === 1} onClick={() => { visit.clear(); move(page - 1); }}>上一页</Button>
        <Typography role="status">第 {page} 页</Typography>
        <Button disabled={!list.data?.hasMore} onClick={() => { visit.clear(); move(page + 1); }}>下一页</Button>
      </Stack>}
    </Stack>
  </Stack>;
}
