import { useEffect, useId, useState } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle } from '@mui/material';
import { ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';

type Selection = Models['AccessHRServiceSelection'];
type Binding = Omit<Models['AccessScopeSearch'], 'page' | 'dimension' | 'draft' | 'payrollDraft'>;
const dimensions = {
  hr_service_area: '仅本范围',
  hr_service_tree: '含HR管理子范围',
  hr_service_subarea: '指定HR管理子范围',
};
type Dimension = keyof typeof dimensions;

export function hrServiceSummary(selection: Selection) {
  const area = [selection.area.code, selection.area.name].filter(Boolean).join(' ');
  if (selection.subarea) return area + ' / ' + selection.subarea.code + ' ' + selection.subarea.name;
  return area + '（' + (selection.includeSubareas ? dimensions.hr_service_tree : dimensions.hr_service_area) + '）';
}

export function HRServiceOriginal({ selection }: { selection: Selection }) {
  const units = selection.subarea ? [selection.area, selection.subarea] : [selection.area];
  return (
    <details>
      <summary>查看授予时的目录来源</summary>
      {units.map((unit) => (
        <section key={unit.id} aria-label={unit.name}>
          <h4>{unit.code} {unit.name}</h4>
          <ObjectDetailField label="目录编号">{unit.id}</ObjectDetailField>
          <ObjectDetailField label="生效记录编号">{unit.recordId}</ObjectDetailField>
          <ObjectDetailField label="原修订">{unit.revision}</ObjectDetailField>
          <ObjectDetailField label="来源版本">{unit.sourceVersion}</ObjectDetailField>
        </section>
      ))}
    </details>
  );
}

export function HRServiceScopeFields({ csrf, binding, selection, change, refreshRole }: {
  csrf: string;
  binding: Binding;
  selection?: Selection;
  change: (selected: Selection) => void;
  refreshRole: () => void;
}) {
  const [opened, setOpened] = useState(false);
  return (
    <ObjectDetailField label="HR 服务范围" required>
      {selection && <span>{hrServiceSummary(selection)} </span>}
      <Button onClick={() => setOpened(true)}>{selection ? '更换服务范围' : '选择服务范围'}</Button>
      {opened && <HRServicePicker csrf={csrf} binding={binding} original={selection} refreshRole={refreshRole}
        close={() => setOpened(false)} apply={(selected) => { change(selected); setOpened(false); }} />}
    </ObjectDetailField>
  );
}

function HRServicePicker({ csrf, binding, original, close, apply, refreshRole }: {
  csrf: string;
  binding: Binding;
  original?: Selection;
  close: () => void;
  apply: (selected: Selection) => void;
  refreshRole: () => void;
}) {
  const id = useId();
  const initialMode = original?.subarea ? 'hr_service_subarea' : original?.includeSubareas ? 'hr_service_tree' : 'hr_service_area';
  const [dimension, setDimension] = useState<Dimension>(initialMode);
  const [query, setQuery] = useState('');
  const [page, setPage] = useState(1);
  const [chosen, setChosen] = useState(original);
  const body = { ...binding, dimension, search: query, page };
  const { data, error, status, refresh } = useRead(JSON.stringify(body), () =>
    api.POST('/api/v1/access/scope-candidates', { body, params: { header: { 'X-CSRF-Token': csrf } } }).then(unwrap), 'fresh');
  useEffect(() => {
    if (status === 403 || status === 409) refreshRole();
  }, [status, refreshRole]);
  const rows = data?.hrServices ?? [];
  const current = rows.find((row) => chosen && row.area.id === chosen.area.id && row.area.revision === chosen.area.revision &&
    row.subarea?.id === chosen.subarea?.id && row.subarea?.revision === chosen.subarea?.revision && !!row.includeSubareas === !!chosen.includeSubareas);
  return (
    <Dialog open onClose={close} fullWidth maxWidth="sm" aria-labelledby={id}>
      <DialogTitle id={id}>选择服务范围</DialogTitle>
      <DialogContent dividers>
        <ObjectDetailField label="适用方式" inputId={id + '-mode'}>
          <select id={id + '-mode'} className="access-select" value={dimension} onChange={(e) => {
            setDimension(e.target.value as Dimension); setPage(1); setChosen(undefined);
          }}>
            {Object.entries(dimensions).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
          </select>
        </ObjectDetailField>
        <ObjectTextField label="搜索编码或名称" value={query} onChange={(e) => {
          setQuery(e.target.value); setPage(1); setChosen(undefined);
        }}/>
        {error && <Alert severity="error" action={<Button onClick={() => {
          if (status === 403 || status === 409) refreshRole();
          refresh();
        }}>重试</Button>}>{error}</Alert>}
        <ul className="scope-values">
          {rows.map((row) => <li key={row.subarea?.id ?? row.area.id}>
            <label><input type="radio" name={id + '-choice'} checked={current === row}
              onChange={() => setChosen(row)}/> {hrServiceSummary(row)}</label>
          </li>)}
        </ul>
        {!error && !rows.length && <p role="status">{data ? '没有符合条件的记录' : '正在查询…'}</p>}
        {data && data.total > 20 && <div className="scope-controls">
          <Button disabled={data.page === 1} onClick={() => setPage(data.page - 1)}>上一页</Button>
          <span>{data.page} / {Math.ceil(data.total / 20)} 页</span>
          <Button disabled={data.page * 20 >= data.total} onClick={() => setPage(data.page + 1)}>下一页</Button>
        </div>}
      </DialogContent>
      <DialogActions>
        <Button onClick={close}>取消</Button>
        <Button disabled={!current} onClick={() => current && apply(current)}>应用</Button>
      </DialogActions>
    </Dialog>
  );
}
