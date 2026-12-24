import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import PersonIcon from '@mui/icons-material/Person';
import { Alert, Autocomplete, Box, Button, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSheet,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  RecordBackButton,
  RecordControl,
  UnsavedChangesDialog,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';
import { message, path, useRead } from '../personnel/api';
import { useRuleSubmission } from '../readiness/useRuleSubmission';
import { labels, type Option } from './Target';

type Input = Models['AdditionalAssignmentInput'];
type Search = Models['AdditionalAssignmentOptions'];
type Principal = Models['Principal'];
type Kind = Search['kind'];

function SecondaryTarget({
  kind,
  request,
  assignment,
  session,
  selected,
  enabled,
  gradeRequired,
  choose,
  verify,
}: {
  kind: Kind;
  request: Omit<Search, 'kind' | 'search' | 'page'>;
  assignment: string;
  session: Principal;
  selected?: Option;
  enabled: boolean;
  gradeRequired: boolean;
  verify: (kind: Kind, value?: Option) => void;
  choose: (kind: Kind, value?: Option) => void;
}) {
  const [typed, setTyped] = useState('');
  const search = selected?.name ?? typed;
  const body = { ...request, kind, search, page: 1 };
  const choices = useRead(enabled && request.from ? JSON.stringify([assignment, body]) : undefined, async () =>
    unwrap(
      await api.POST('/api/v1/assignments/{id}/additional-options', {
        params: { path: { id: assignment }, header: { 'X-CSRF-Token': session.csrf } },
        body,
      }),
    ), 'fresh',
  );
  // Withdrawing just the target grant returns a successful empty list.
  // Recheck the exact selection as well as failures when the tab regains focus.
  const unavailable = !!selected && (!!choices.error || (!!choices.data &&
    !choices.data.some(item => item.id === selected.id && item.name === selected.name)));
  useEffect(() => {
    if (unavailable) choose(kind);
  }, [unavailable, kind, choose]);
  const checking = !!selected && !choices.data && !choices.error;
  const verified = checking || unavailable ? undefined : selected;
  // A target counts towards saving only while its current response is
  // mounted. Clear it before paint on refocus, date or arrangement changes.
  useLayoutEffect(() => {
    if (!verified) return;
    verify(kind, verified);
    return () => verify(kind);
  }, [verify, kind, verified]);
  const required = kind !== 'bu' && kind !== 'location' && (kind !== 'grade' || gradeRequired);
  return (
    <ObjectDetailField label={labels[kind]} inputId={'secondary-' + kind} required={required}>
      <Autocomplete
        id={'secondary-' + kind}
        disabled={!enabled || checking}
        value={verified ?? null}
        inputValue={checking || unavailable ? '' : search}
        options={choices.data ?? []}
        filterOptions={(v) => v}
        size="small"
        fullWidth
        getOptionLabel={(v) => v.name}
        isOptionEqualToValue={(a, b) => a.id === b.id}
        onInputChange={(_, v, why) => {
          if (why === 'input' || why === 'clear') {
            setTyped(v);
            if (selected) choose(kind);
          }
        }}
        onChange={(_, v) => { setTyped(''); choose(kind, v ?? undefined); }}
        noOptionsText={choices.error ?? '没有匹配记录'}
        renderInput={(props) => (
          <TextField
            {...props}
            variant="standard"
            required={required}
            error={!!choices.error}
            helperText={choices.error}
          />
        )}
      />
    </ObjectDetailField>
  );
}

export function SecondaryAssignmentPage({ session }: { session: Principal }) {
  const { id = '', assignment = '' } = useParams(),
    [params] = useSearchParams(),
    navigate = useNavigate();
  const initialDay = params.get('assignmentDay') ?? '';
  const [from, setFrom] = useState(initialDay),
    [last, setLast] = useState(''),
    [notice, setNotice] = useState('');
  const [selected, setSelected] = useState<Partial<Record<Kind, Option>>>({});
  const [verified, setVerified] = useState<Partial<Record<Kind, Option>>>({});
  const verify = useCallback((kind: Kind, value?: Option) => {
    setVerified(previous => previous[kind] === value ? previous : { ...previous, [kind]: value });
  }, []);
  const choose = useCallback((kind: Kind, value?: Option) => {
    setSelected(previous => {
      if (kind === 'employer') return { employer: value };
      if (kind === 'department') return { employer: previous.employer, department: value };
      if (kind === 'job' || kind === 'position') return { ...previous, [kind]: value, grade: undefined };
      return { ...previous, [kind]: value };
    });
  }, []);
  const [mode, setMode] = useState<'existing' | 'parallel'>();
  const [error, setError] = useState('');
  const saved = useRef(false),
    errorRef = useRef<HTMLDivElement>(null);
  const header = { 'X-CSRF-Token': session.csrf };
  const view = useRead(JSON.stringify([assignment, from]), async () =>
    unwrap(
      await api.GET('/api/v1/assignments/{id}', {
        params: { path: { id: assignment }, query: { businessAt: from || undefined } },
      }),
    ),
  );
  const data = view.data?.person === id ? view.data : undefined;
  const parallel =
    mode === 'parallel' || (mode === undefined && !!data?.canAddParallel && !data.canAddSecondary);
  const available = parallel ? data?.canAddParallel : data?.canAddSecondary;
  const back = path + '/' + id + '/assignments/' + assignment + '?' + params;
  const dirty =
    !!notice || !!last || from !== initialDay || Object.values(selected).some(Boolean) || mode !== undefined;
  const exit = useDraftExit(
    dirty,
    () => saved.current,
    () => {
      saved.current = true;
    },
  );
  usePageTitle('新增兼岗');
  const command = useRuleSubmission<Input, Models['HireReceipt']>('secondary-assignment', session, {
    send: async (body, key) =>
      unwrap(
        await api.POST('/api/v1/assignments/{id}/additional-assignments', {
          params: { path: { id: assignment }, header: { ...header, 'Idempotency-Key': key } },
          body,
        }),
      ),
    resolve: async (sub) =>
      unwrap(
        await api.POST('/api/v1/hires/submissions/{sub}/resolve', { params: { path: { sub }, header } }),
      ),
    finished: (r, recovery) => {
      if (recovery === 'other') return;
      if (r.outcome !== 'accepted') {
        view.invalidate();
        setError(r.outcome === 'not_applied' ? '原号已确认未执行。' : '原提交已拒绝。');
        return;
      }
      saved.current = true;
      const q = new URLSearchParams(params);
      if (from) q.set('assignmentDay', from);
      navigate(r.assignment ? path + '/' + id + '/assignments/' + r.assignment + '?' + q : back, {
        replace: true,
      });
    },
    failed: (e) => {
      setError(message(e));
      view.invalidate();
    },
  });
  useEffect(() => {
    command.start();
  }, [command.start]);
  useEffect(() => {
    if (error) errorRef.current?.focus();
  }, [error]);
  const effective = from || data?.businessAt || '';
  const arrangementRequest = {from:effective, lastDay:last||undefined, parallel, employer:parallel?selected.employer?.id:undefined,position:selected.position?.id};
  const arrangement = useRead(available && effective ? JSON.stringify([assignment, arrangementRequest]) : undefined,()=>api.POST('/api/v1/assignments/{id}/additional-arrangement',{
    params:{path:{id:assignment},header},body:arrangementRequest,
  }).then(unwrap), 'fresh');
  useEffect(() => {
    if (arrangement.error || view.error || (data && !available)) setSelected({});
  }, [arrangement.error, view.error, data, available]);
  const arrangementMode=arrangement.data;
  useLayoutEffect(() => {
    if (!arrangementMode) return;
    // A policy revision can switch between job, position and split periods
    // without changing the dates. Drop only the paths that stopped applying.
    setSelected(previous => {
      const clearJob = !arrangementMode.jobRequired && (previous.department || previous.job);
      const clearPosition = !arrangementMode.positionRequired && previous.position;
      if (!clearJob && !clearPosition) return previous;
      return {
        ...previous,
        ...(clearJob && { department: undefined, job: undefined }),
        ...(clearPosition && { position: undefined }),
        grade: undefined,
      };
    });
  }, [arrangementMode]);
  const query = {
    from: effective,
    lastDay: last || undefined,
    parallel,
    employer: parallel ? selected.employer?.id : undefined,
    department: arrangementMode?.jobRequired ? selected.department?.id : undefined,
    job: arrangementMode?.jobRequired ? selected.job?.id : arrangementMode?.job?.id,
    bu: selected.bu?.id,
    location: selected.location?.id,
  };
  const valid = !!(
    available &&
    effective &&
    arrangementMode &&
    (Object.keys(selected) as Kind[]).every(kind => !selected[kind] || verified[kind] === selected[kind]) &&
    (!arrangementMode.jobRequired || (!!selected.department && !!selected.job)) &&
    (!arrangementMode.positionRequired || !!selected.position) &&
    (!arrangementMode.gradeRequired || !!selected.grade) &&
    (!parallel || selected.employer) &&
    notice.trim()
  );
  const departmentFirst = !!arrangementMode?.gradeRequired && !!arrangementMode.jobRequired;
  const target = (kind: Kind) => (
    <SecondaryTarget
      key={JSON.stringify([kind, assignment, effective, last, parallel,
        kind === 'employer' ? null : query.employer,
        kind === 'department' || kind === 'employer' ? null : query.department,
        kind === 'grade' ? query.job : null])}
      enabled={kind === 'employer' || (!!arrangementMode && (!departmentFirst || kind === 'department' || !!query.department))}
      gradeRequired={!!arrangementMode?.gradeRequired}
      kind={kind}
      request={query}
      assignment={assignment}
      session={session}
      selected={selected[kind]}
      choose={choose}
      verify={verify}
    />
  );
  function save() {
    if (!valid || !data || command.busy) return;
    setError('');
    void command.submit({
      ...query,
      expectedSourceVersion: data.sourceVersion,
      position: arrangementMode?.positionRequired ? selected.position?.id:undefined,
      department: arrangementMode?.jobRequired ? selected.department?.id:undefined,
      job: arrangementMode?.jobRequired ? selected.job?.id:undefined,
      grade: selected.grade?.id,
      notice,
    });
  }
  return (
    <Box className="standard-page object-page">
      <RecordControl
        identity={
          <>
            <RecordBackButton component={Link} to={back} state={{detailReturn:'assignment-additional'}} label="返回任职" />
            {data?.name} {data?.number}
          </>
        }
        navigation={null}
        actions={
          available && (
            <Stack direction="row" gap={1}>
              <Button
                variant="contained"
                type="submit"
                form="secondary-form"
                disabled={!valid || command.busy}
              >
                保存
              </Button>
              <Button component={Link} to={back} state={{detailReturn:'assignment-additional'}}>
                取消
              </Button>
            </Stack>
          )
        }
      />
      <Box className="page-scroll" data-page-scroll role="region" aria-label="新增兼岗" tabIndex={0}>
        <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<PersonIcon />} title="新增兼岗"
          summary={data && `${data.name} · ${data.number} · ${data.recordNumber} 号`} />}>
        {view.error && (
          <Alert severity="error" action={<Button onClick={view.refresh}>重试</Button>}>
            {view.error}
          </Alert>
        )}
        {data && !available && <Alert severity="info">该日无可办理的兼岗。</Alert>}
        <Box
          component="form"
          id="secondary-form"
          onSubmit={(e) => {
            e.preventDefault();
            save();
          }}
        >
          <ObjectForm>
            <ObjectDetailSection title="任职安排">
              <ObjectTextField
                type="date"
                label="开始日期"
                required
                value={effective}
                onChange={(e) => { setSelected({}); setFrom(e.target.value); }}
              />
              {data && available && (
                <>
                  {data.canAddParallel && data.canAddSecondary && (
                    <ObjectTextField
                      select
                      label="所属关系"
                      value={parallel ? 'parallel' : 'existing'}
                      onChange={(e) => { setSelected({}); setMode(e.target.value as 'parallel' | 'existing'); }}
                    >
                      <MenuItem value="existing">当前工作关系</MenuItem>
                      <MenuItem value="parallel">新增并行工作关系</MenuItem>
                    </ObjectTextField>
                  )}
                  {parallel ? (
                    target('employer')
                  ) : (
                    <ObjectDetailField label="用人单位">{data.employerName}</ObjectDetailField>
                  )}
                  {arrangementMode?.jobRequired && <>{target('department')}{target('job')}</>}
                  {(arrangementMode?.positionRequired || selected.position) && target('position')}
                  {arrangementMode?.department && <ObjectDetailField label="岗位所属部门">{arrangementMode.department.name}</ObjectDetailField>}
                  {arrangementMode?.job && <ObjectDetailField label="岗位对应职务">{arrangementMode.job.name}</ObjectDetailField>}
                  {query.job && target('grade')}
                  {arrangement.error && <Alert severity="error">{arrangement.error}</Alert>}
                  <ObjectTextField
                    type="date"
                    label="最后任职日（含）"
                    value={last}
                    onChange={(e) => {
                      // A last day can be entered after the position. Reload
                      // its full-period arrangement and choices before saving.
                      setSelected(({ employer, position }) => position ? { employer, position } : {});
                      setLast(e.target.value);
                    }}
                  />
                  {target('bu')}
                  {target('location')}
                  <ObjectTextField
                    label="任用依据"
                    required
                    value={notice}
                    onChange={(e) => setNotice(e.target.value)}
                  />
                </>
              )}
            </ObjectDetailSection>
          </ObjectForm>
        </Box>
        {error && (
          <Alert severity="error" ref={errorRef} tabIndex={-1}>
            {error}
          </Alert>
        )}
        {command.pending.map((ref) => (
          <Button key={ref.submissionId} onClick={() => void command.recover(ref)}>
            查回兼岗提交
          </Button>
        ))}
        {command.storageError && <Alert severity="error">无法保存提交号，请恢复浏览器存储后办理。</Alert>}
        </ObjectDetailSheet>
      </Box>
      <UnsavedChangesDialog {...exit.dialog} />
    </Box>
  );
}
