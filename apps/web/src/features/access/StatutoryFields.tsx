import { useId, useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { DateField, ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import QueryTargetPicker from './QueryTargetPicker';
import { statutoryKinds, targetName, type Definition, type View } from './management';

const titles = {
  tax_principal: '扣缴配置主体',
  contribution_principal: '参缴配置主体',
  tax_withholding: '扣缴范围',
  contribution_account: '参缴账户',
};

export default function StatutoryFields({ csrf, d, view, kind, change }: {
  csrf: string;
  d: Definition;
  view: View;
  kind: keyof typeof statutoryKinds;
  change: (scope: Definition) => void;
}) {
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const id = useId();
  const dimension = statutoryKinds[kind];
  const body: Models['AccessScopeSearch'] = {
    subject: '', role: '', dimension, statutoryAt: d.statutoryAt, page, search,
  };
  const result = useRead(
    /^\d{4}-\d{2}-\d{2}$/.test(d.statutoryAt ?? '') ? JSON.stringify(body) : undefined,
    () => api.POST('/api/v1/access/scope-candidates', {
      params: { header: { 'X-CSRF-Token': csrf } }, body,
    }).then(unwrap),
    'fresh',
  );
  const original = view.versions?.find(s => s.kind === 'scope' && s.definitionId === d.definitionId && s.number === d.number);
  const selected = original?.targetId === d.targetId && original?.statutoryAt === d.statutoryAt
    ? view.targets?.find(t => t.kind === kind && t.id === original?.id) : undefined;
  const person = view.targets?.find(t => t.kind === 'person' && t.id === d.statutoryPersonId);
  const clear = (nextPage: number) => {
    setPage(nextPage);
    change({ ...d, targetId: undefined, statutoryPersonId: undefined });
  };
  const data = result.data;
  return <Stack gap={1}>
    <DateField required label="业务日期" value={d.statutoryAt ?? ''} onChange={e => {
      setPage(1);
      setSearch('');
      change({ ...d, statutoryAt: e.target.value || undefined, targetId: undefined, statutoryPersonId: undefined });
    }}/>
    <ObjectTextField label="编码或名称" value={search} disabled={!d.statutoryAt}
      onChange={e => { setSearch(e.target.value); clear(1); }}/>
    <ObjectDetailField label={titles[dimension]} inputId={id} required>
      <select id={id} className="access-select" required value={d.targetId ?? ''}
        onChange={e => change({ ...d, targetId: e.target.value || undefined, statutoryPersonId: undefined })}>
        <option value="">{d.statutoryAt ? '请选择' : '请先选择业务日期'}</option>
        {data && d.targetId && selected && !data.rows.some(r => r.id === d.targetId) &&
          <option value={d.targetId}>{targetName(view, selected.id, kind)}</option>}
        {data?.rows.map(t => <option key={t.id} value={t.id}>{[t.code, t.name].filter(Boolean).join(' · ')}</option>)}
      </select>
    </ObjectDetailField>
    {result.error && <Typography role="alert">{result.error}</Typography>}
    {data?.total === 0 && <Typography role="status">所选日期没有符合条件的授权目标</Typography>}
    {data && data.total > 20 && <Stack direction="row" alignItems="center">
      <Button disabled={data.page === 1} onClick={() => clear(data.page - 1)}>上一页</Button>
      <span>{data.page} / {Math.ceil(data.total / 20)}</span>
      <Button disabled={data.page * 20 >= data.total} onClick={() => clear(data.page + 1)}>下一页</Button>
    </Stack>}
    {data && d.targetId && (kind === 'tax_withholding' || kind === 'contribution_account') &&
      <QueryTargetPicker key={d.targetId} role="person-scope" title="指定人员" value={d.statutoryPersonId}
        selectedLabel={person ? targetName(view, person.id, 'person') : undefined}
        change={p => change({ ...d, statutoryPersonId: p?.id })}/>}
  </Stack>;
}
