import { useEffect, useId, useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import { ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';

type Candidate = Omit<Models['AccessQueryCandidate'], 'record'> & { record?: number };
function identity(t: Candidate, sourceAssignment: boolean) {
  const person = t.name + ' · ' + t.number;
  if (t.record === undefined) return person;
  if (sourceAssignment) return person + ' · ' + (t.record === 0 ? '主岗' : '兼岗 ' + t.record) + ' · 任职标识 ' + t.id;
  if (!t.from) return person;
  return [
    person,
    (t.record === 0 ? '主岗' : '兼岗') + ' · 雇用记录 ' + t.record,
    t.departmentName,
    t.from + ' 至 ' + (t.last || '长期'),
  ]
    .filter(Boolean)
    .join(' / ');
}

export default function QueryTargetPicker({
  role,
  subject,
  scope,
  fields,
  value,
  selectedLabel,
  title,
  change,
}: {
  role: string;
  subject?: string;
  scope?: string;
  fields?: string;
  value?: string;
  selectedLabel?: string;
  title: string;
  change: (candidate?: Candidate) => void;
}) {
  const [q, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [result, setResult] = useState<Models['AccessQueryCandidates']>();
  const [failure, setFailure] = useState('');
  const id = useId();
  useEffect(() => {
    const controller = new AbortController();
    setResult(undefined);
    setFailure('');
    api
      .GET('/api/v1/access/query-targets', {
        params: { query: { role, subject, scope, fields, q, page } },
        signal: controller.signal,
      })
      .then(unwrap)
      .then((r) => {
        if (!controller.signal.aborted) setResult(r);
      })
      .catch((err: unknown) => {
        if (!controller.signal.aborted)
          setFailure(err instanceof Error ? err.message : '候选暂不可用');
      });
    return () => controller.abort();
  }, [q, page, role, subject, scope, fields]);
  return (
    <Stack gap={1}>
      <ObjectTextField
        label={role === 'payroll-source-assignment-scope' ? '姓名、人员编号或任职标识' : '姓名或人员编号'}
        value={q}
        onChange={(e) => {
          change();
          setSearch(e.target.value);
          setPage(1);
        }}
      />
      <ObjectDetailField label={title} inputId={id} required>
        <select
          id={id}
          className="access-select"
          required
          value={value ?? ''}
          onChange={(e) =>
            change(result?.rows.find((r) => r.id === e.target.value))
          }
        >
          <option value="">请选择</option>
          {value && selectedLabel && result && !result.rows.some((t) => t.id === value) &&
            <option value={value}>{selectedLabel}</option>}
          {result?.rows.map((t) => (
            <option key={t.id} value={t.id}>
              {identity(t, role === 'payroll-source-assignment-scope')}
            </option>
          ))}
        </select>
      </ObjectDetailField>
      {failure && <Typography role="alert">{failure}</Typography>}
      {result?.total === 0 && (
        <Typography role="status">没有符合条件的可授目标</Typography>
      )}
      {result && result.total > 20 && (
        <Stack direction="row" alignItems="center">
          <Button
            disabled={page === 1}
            onClick={() => {
              change();
              setPage(page - 1);
            }}
          >
            上一页
          </Button>
          <span>
            {page} / {Math.ceil(result.total / 20)}
          </span>
          <Button
            disabled={page * 20 >= result.total}
            onClick={() => {
              change();
              setPage(page + 1);
            }}
          >
            下一页
          </Button>
        </Stack>
      )}
    </Stack>
  );
}
