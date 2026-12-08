import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Alert, Autocomplete, Button, Stack, TextField } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection } from '@chnhcm/ui';
import { Link } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { useRead, path as people } from '../personnel/api';
import { useRuleSubmission } from '../readiness/useRuleSubmission';

const missingNames: Record<string, string> = {
  document: '适用的身份证件',
  expiryDate: '证件期限',
  inspection: '原件查验结论',
};

type GradeOption = Models['OfferGradeOption'];
function gradeLabel(option: GradeOption) {
  if (!option.duplicateName) return option.name;
  return option.code ? option.name + ' · ' + option.code : option.name + '（同名，缺少可见的区分信息）';
}

export function OfferHireHandoff({
  item,
  session,
  historical,
  actionSlot,
  refresh,
}: {
  item: Models['RecruitingOffer'];
  session: Models['Principal'];
  historical: boolean;
  actionSlot: HTMLElement | null;
  refresh: () => void;
}) {
  const header = { 'X-CSRF-Token': session.csrf };
  const view = useRead(
    JSON.stringify([session.subjectId, item.id, item.version]),
    () =>
      api
        .GET('/api/v1/recruiting/offers/{id}/hire-handoff', {
          params: {
            path: { id: item.id },
            query: { sourceVersion: item.version },
          },
        })
        .then(unwrap),
  );
  const [grade, setGrade] = useState<GradeOption | null>(null);
  const [input, setInput] = useState('');
  const query = grade ? '' : input;
  const [page, setPage] = useState(1);
  const editable = !historical && !!view.data?.canChooseGrade;
  const options = useRead(
    editable ? JSON.stringify([session.subjectId, item.id, item.version, query, page]) : undefined,
    async () => unwrap(await api.POST('/api/v1/recruiting/offers/{id}/hire-grade-options', {
      params: { path: { id: item.id }, header },
      body: { version: item.version, search: query, page },
    })),
    'fresh',
  );
  const preview = useRead(
    editable && grade ? JSON.stringify([session.subjectId, item.id, item.version, grade.id]) : undefined,
    async () => unwrap(await api.GET('/api/v1/recruiting/offers/{id}/hire-handoff', {
      params: { path: { id: item.id }, query: { sourceVersion: item.version, grade: grade!.id } },
    })),
    'fresh',
  );
  const [error, setError] = useState(''),
    [notice, setNotice] = useState('');
  const failure = useRef<HTMLDivElement>(null);
  const send = useRuleSubmission<
    Models['OfferHireCommand'],
    Models['HireReceipt']
  >('offer-hire-' + item.id, session, {
    send: (body, key) =>
      api
        .POST('/api/v1/recruiting/offers/{id}/hire', {
          params: {
            path: { id: item.id },
            header: { ...header, 'Idempotency-Key': key },
          },
          body,
        })
        .then(unwrap),
    resolve: (sub) =>
      api
        .POST('/api/v1/employment-actions/submissions/{sub}/resolve', {
          params: { path: { sub }, header },
        })
        .then(unwrap),
    finished: (receipt) => {
      setError('');
      setNotice(
        receipt.outcome === 'accepted' ? '入职已办理。' : '原提交未办理。',
      );
      refresh();
      view.refresh();
      preview.refresh();
    },
    failed: (cause) => {
      setError(cause instanceof Error ? cause.message : '暂时无法确认入职结果');
      view.refresh();
      preview.refresh();
    },
  });
  useEffect(() => {
    if (error) failure.current?.focus();
  }, [error]);
  const state = view.data;
  const preparation = grade ? preview.data : state;
  const confirmed = preview.data?.selectedGrade;
  const changed = !!grade && !!confirmed &&
    (grade.name !== confirmed.name ||
      (grade.duplicateName && grade.code !== confirmed.code) ||
      (confirmed.duplicateName && !confirmed.code));
  useEffect(() => {
    if (changed) options.refresh();
  }, [changed, options.refresh]);
  const binding = !historical && state && !query && (!grade || (editable && confirmed?.id === grade.id && !changed)) && preparation?.canHire
    && (preparation.binding?.grade ?? '') === (grade?.id ?? '') ? preparation.binding : undefined;
  return (
    <Stack spacing={1} sx={{ '& > a, & > button': { alignSelf: 'flex-start' } }}>
      {(error || view.error || preview.error || send.storageError) && (
        <Alert ref={failure} tabIndex={-1} severity="error">
          {error || view.error || preview.error || '无法保存提交号，请恢复浏览器存储后办理。'}
        </Alert>
      )}
      {notice && <Alert severity="info">{notice}</Alert>}
      {!!state?.missing?.length && (
        <Alert severity="info">
          入职资料待补齐：
          {state.missing.map((k) => missingNames[k] ?? k).join('、')}。{' '}
          <Link to={people + '/' + item.person}>查看人员档案</Link>
        </Alert>
      )}
      {editable && (
        <ObjectDetailSection title="入职安排">
          <ObjectDetailField label="个人职级" inputId="offer-hire-grade">
            <Autocomplete
              id="offer-hire-grade"
              size="small"
              fullWidth
              clearOnBlur={false}
              disabled={send.busy}
              options={options.data?.items ?? []}
              value={grade}
              inputValue={grade ? (confirmed ? gradeLabel(confirmed) : grade.name) : input}
              filterOptions={(items) => items}
              getOptionKey={(item) => item.id}
              getOptionLabel={gradeLabel}
              getOptionDisabled={(item) => !!item.duplicateName && !item.code}
              isOptionEqualToValue={(a, b) => a.id === b.id}
              onInputChange={(_, text, reason) => {
                if (reason === 'input' || reason === 'clear') {
                  setGrade(null);
                  setInput(text);
                  setPage(1);
                }
              }}
              onChange={(_, next) => {
                setGrade(next);
                setInput(next?.name ?? '');
                setPage(1);
                setError('');
              }}
              noOptionsText={options.error || (options.data ? '没有匹配的可用职级' : '正在读取职级…')}
              renderInput={(props) => <TextField {...props} variant="standard" error={!!options.error || changed}
                helperText={options.error || (changed && '职级资料已更新，请重新选择。')} />}
            />
            {(page > 1 || options.data?.hasMore) && (
              <Stack direction="row" spacing={1}>
                <Button size="small" disabled={page === 1 || !options.data} onClick={() => setPage(page - 1)}>上一页职级</Button>
                <Button size="small" disabled={!options.data?.hasMore} onClick={() => setPage(page + 1)}>下一页职级</Button>
              </Stack>
            )}
          </ObjectDetailField>
        </ObjectDetailSection>
      )}
      {preparation?.gradeIssue && !changed && <Alert severity="info">{preparation.gradeIssue}</Alert>}
      {!historical && (state?.canHire || editable) && actionSlot && createPortal(
        <Button
          variant="contained"
          disabled={send.busy || !binding}
          onClick={() => {
            if (!binding) return;
            setNotice('');
            setError('');
            send.start();
            void send.submit(binding);
          }}
        >
          按录用办理入职
        </Button>, actionSlot
      )}
      {state?.assignment && (
        <Button
          component={Link}
          to={
            people +
            '/' +
            item.person +
            '/assignments/' +
            state.assignment +
            '?businessAt=' +
            item.arrival +
            '&assignmentDay=' +
            item.arrival
          }
        >
          查看入职任职
        </Button>
      )}
      {send.pending.map((ref) => (
        <Button key={ref.submissionId} onClick={() => void send.recover(ref)}>
          查回入职提交
        </Button>
      ))}
    </Stack>
  );
}
