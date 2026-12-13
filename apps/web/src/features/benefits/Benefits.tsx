import { useEffect, useState } from 'react';
import { Alert, Button, Menu, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { invalidIdentifier } from '../../shared/dated/SourceRoute';
import { rememberDetailOpener } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { benefitLink, benefitsPath, BenefitFrame, ConfirmAction, useBenefitCommand } from './BenefitFrame';
import { BenefitCosts, CostOriginal } from './BenefitCosts';
export { benefitsPath };

type Enrollment = Models['BenefitEnrollment'];
const enrollments = '/api/v1/benefits/people/{personId}/enrollments';
const state = { fromBenefits: true };
export const personLink = (personId: string) => benefitLink({ view: 'person', personId });
const historyLink = (personId: string, enrollmentId: string, revision: string) =>
  benefitLink({ view: 'enrollment', personId, enrollmentId, revision });

export function Benefits({ csrf }: { csrf: string }) {
  const [params] = useSearchParams();
  const view = params.get('view'),
    personId = params.get('personId')!,
    enrollmentId = params.get('enrollmentId')!,
    revision = params.get('revision')!;
  const exact = (...keys: string[]) =>
    params.size === keys.length + 1 && keys.every((k) => params.has(k) && !invalidIdentifier(params, k));
  if (!view && [...params.keys()].every((k) => ['q', 'page'].includes(k) && params.getAll(k).length === 1))
    return <People />;
  if (view === 'person' && exact('personId')) return <Participation personId={personId} csrf={csrf} />;
  if (view === 'enrollment' && exact('personId', 'enrollmentId', 'revision'))
    return <EnrollmentHistory {...{ personId, enrollmentId, revision }} />;
  if (
    (view === 'costs' && exact('personId', 'enrollmentId')) ||
    (view === 'costs' &&
      /^\d{4}-\d{2}-\d{2}$/.test(params.get('day') ?? '') &&
      params.getAll('day').length === 1 &&
      params.getAll('view').length === 1 &&
      ['personId', 'enrollmentId'].every((k) => params.has(k) && !invalidIdentifier(params, k)) &&
      (params.size === 4 ||
        (params.size === 5 && params.has('assignmentId') && !invalidIdentifier(params, 'assignmentId'))))
  )
    return <BenefitCosts {...{ personId, enrollmentId, csrf }} />;
  const month = params.get('month')!;
  if (
    view === 'cost' &&
    /^\d{4}-(0[1-9]|1[0-2])$/.test(month) &&
    params.getAll('month').length === 1 &&
    params.size === 6 &&
    ['enrollmentId', 'assignmentId', 'costId', 'revision'].every(
      (k) => params.has(k) && !invalidIdentifier(params, k),
    )
  )
    return (
      <CostOriginal
        {...{ enrollmentId, month, revision }}
        assignmentId={params.get('assignmentId')!}
        costId={params.get('costId')!}
      />
    );
  return <Alert severity="error">福利链接无效，请从福利参与重新选择。</Alert>;
}

function People() {
  const [params, set] = useSearchParams();
  const page = Number(params.get('page') || 1),
    q = params.get('q') ?? '';
  const [term, search] = useState(q);
  const list = useRead(
    params.toString() || 'first',
    async () => unwrap(await api.GET('/api/v1/benefits/people', { params: { query: { q, page } } })),
    'fresh',
  );
  const move = (next: number) => set({ q, page: String(next) }, { replace: true });
  return (
    <BenefitFrame
      title="福利参与"
      ready={!!list.data || !!list.error}
      error={list.error}
      actions={
        list.data && (
          <>
            <Button disabled={page <= 1} onClick={() => move(page - 1)}>
              上一页
            </Button>
            <Typography>
              第 {page} 页，共 {list.data.total} 人
            </Typography>
            <Button disabled={page * 20 >= list.data.total} onClick={() => move(page + 1)}>
              下一页
            </Button>
          </>
        )
      }
    >
      <Stack
        component="form"
        direction="row"
        spacing={1}
        alignItems="center"
        onSubmit={(e) => {
          e.preventDefault();
          set({ q: term, page: '1' }, { replace: true });
        }}
      >
        <ObjectTextField
          size="small"
          label="姓名或人员编号"
          value={term}
          onChange={(e) => search(e.target.value)}
        />
        <Button type="submit">查询</Button>
      </Stack>
      <ObjectDetailSection title="人员">
        {list.data?.rows.map((row) => (
          <ObjectDetailField key={row.id} label={row.number}>
            <Link
              id={'benefit-person-' + row.id}
              state={state}
              onClick={rememberDetailOpener}
              to={personLink(row.id)}
            >
              {row.name}
            </Link>
          </ObjectDetailField>
        ))}
        {list.data?.rows.length === 0 && <Typography>没有可选人员。</Typography>}
      </ObjectDetailSection>
    </BenefitFrame>
  );
}

function EnrollmentFields({ row }: { row: Enrollment }) {
  return (
    <>
      <ObjectDetailField label="开始日期">{row.effective.from}</ObjectDetailField>
      {row.effective.until && (
        <ObjectDetailField label="结束日期（不含）">{row.effective.until}</ObjectDetailField>
      )}
      {row.operator && <ObjectDetailField label="办理人">{row.operator}</ObjectDetailField>}
      {row.recordedAt && <ObjectDetailField label="办理时间">{recordedTime(row.recordedAt)}</ObjectDetailField>}
    </>
  );
}

function EnrollmentHistory({
  personId,
  enrollmentId,
  revision,
}: {
  personId: string;
  enrollmentId: string;
  revision: string;
}) {
  const original = useRead(
    revision,
    async () =>
      unwrap(
        await api.GET(
          '/api/v1/benefits/people/{personId}/enrollments/records/{enrollmentId}/revisions/{revision}',
          { params: { path: { personId, enrollmentId, revision } } },
        ),
      ),
    'fresh',
  );
  const row = original.data;
  return (
    <BenefitFrame
      title="参与变更日志"
      parent={personLink(personId)}
      ready={!!row || !!original.error}
      error={original.error}
    >
      {row && (
        <ObjectDetailSection title={row.optionName}>
          <ObjectDetailField label="动作">
            {row.deleted ? '删除记录' : row.previous ? '更正期间' : '新建参与'}
          </ObjectDetailField>
          <EnrollmentFields row={row} />
          <ObjectDetailField label="参与号">{row.id}</ObjectDetailField>
          <ObjectDetailField label="修订">{row.revision}</ObjectDetailField>
          {row.previous && (
            <Link
              id="prior-enrollment"
              state={state}
              onClick={rememberDetailOpener}
              to={historyLink(personId, row.id, row.previous)}
            >
              查看前一版
            </Link>
          )}
        </ObjectDetailSection>
      )}
    </BenefitFrame>
  );
}

type Draft = { row?: Enrollment; from: string; until: string; optionId: string };
function Participation({ personId, csrf }: { personId: string; csrf: string }) {
  const path = { personId };
  const list = useRead(personId, async () => unwrap(await api.GET(enrollments, { params: { path } })), 'fresh');
  const [draft, setDraft] = useState<Draft>();
  const [more, menu] = useState<{ anchor: HTMLElement; row: Enrollment }>();
  const [removing, remove] = useState<Enrollment>();
  const current = list.data;
  const selected = current?.records.find((row) => row.revision === draft?.row?.revision);
  const editing = !!draft && (draft.row ? selected?.canCorrect : current?.canCreate);
  const options = useRead(
    editing && !draft?.row && /^\d{4}-\d{2}-\d{2}$/.test(draft!.from) ? draft!.from : undefined,
    async () =>
      unwrap(
        await api.GET('/api/v1/benefits/people/{personId}/enrollments/options', {
          params: { path, query: { from: draft!.from } },
        }),
      ),
    'fresh',
  );
  const changed =
    !!draft &&
    (draft.from !== (draft.row?.effective.from ?? '1900-01-01') ||
      draft.until !== (draft.row?.effective.until ?? '') ||
      draft.optionId !== (draft.row?.optionId ?? ''));
  const discard = () => {
    setDraft(undefined);
    remove(undefined);
    menu(undefined);
  };
  const cmd = useBenefitCommand(changed, discard, list.invalidate, current, (result) =>
    historyLink(personId, result.id, result.revision),
  );
  useEffect(() => {
    if (
      list.error ||
      (current &&
        ((draft && !editing) ||
          (removing && !current.records.some((r) => r.revision === removing.revision && r.canDelete))))
    ) {
      discard();
      cmd.reset();
    }
  }, [list.error, current]);
  function start(row?: Enrollment) {
    cmd.clear();
    setDraft({
      row,
      optionId: row?.optionId ?? '',
      from: row?.effective.from ?? '1900-01-01',
      until: row?.effective.until ?? '',
    });
  }
  function submit() {
    const row = removing ?? draft?.row;
    const operation = removing ? 'delete_enrollment' : row ? 'correct_enrollment' : 'enroll';
    const body = {
      optionId: row?.optionId ?? draft!.optionId,
      ...(row && { enrollmentId: row.id, expected: row.revision }),
      ...(!removing && { effective: { from: draft!.from, ...(draft!.until && { until: draft!.until }) } }),
    };
    remove(undefined);
    void cmd.execute(
      async (requestId) =>
        unwrap(
          await api.POST('/api/v1/benefits/people/{personId}/enrollments/actions/{operation}', {
            params: { path: { personId, operation }, header: { 'X-CSRF-Token': csrf } },
            body: { requestId, ...body },
          }),
        ),
      async (requestId) =>
        unwrap(
          await api.GET('/api/v1/benefits/people/{personId}/enrollments/receipts/{operation}/{requestId}', {
            params: { path: { personId, operation, requestId } },
          }),
        ),
    );
  }
  return (
    <BenefitFrame
      title="福利参与"
      ready={!!current || !!list.error}
      parent={benefitsPath}
      error={list.error}
      notices={cmd.notices}
      busy={cmd.busy}
      actions={
        editing ? (
          <>
            <Button disabled={cmd.locked} onClick={cmd.cancel}>
              取消
            </Button>
            <Button
              disabled={
                cmd.locked || !changed || (!draft?.row && !options.data?.some((o) => o.id === draft?.optionId))
              }
              variant="contained"
              onClick={submit}
            >
              保存
            </Button>
          </>
        ) : (
          current?.canCreate && (
            <Button variant="contained" disabled={cmd.locked} onClick={() => start()}>
              新建参与
            </Button>
          )
        )
      }
    >
      {current && (
        <ObjectDetailSection title={current.person.name}>
          <ObjectDetailField label="人员编号">{current.person.number}</ObjectDetailField>
        </ObjectDetailSection>
      )}
      {editing && draft ? (
        <ObjectForm>
          <ObjectDetailSection title={draft.row?.optionName ?? '新建参与'}>
            <ObjectTextField
              autoFocus
              type="date"
              label="开始日期"
              required
              value={draft.from}
              disabled={cmd.locked}
              onChange={(e) => setDraft({ ...draft, from: e.target.value, optionId: draft.row?.optionId ?? '' })}
            />
            <ObjectTextField
              type="date"
              label="结束日期（不含）"
              value={draft.until}
              disabled={cmd.locked}
              onChange={(e) => setDraft({ ...draft, until: e.target.value })}
            />
            {!draft.row && (
              <ObjectTextField
                select
                label="福利选项"
                required
                value={draft.optionId}
                disabled={cmd.locked || !options.data?.length}
                helperText={options.error || (options.data?.length === 0 ? '此日无可选福利。' : '')}
                onChange={(e) => setDraft({ ...draft, optionId: e.target.value })}
              >
                {(options.data ?? []).map((opt) => (
                  <MenuItem key={opt.id} value={opt.id}>
                    {opt.name}
                  </MenuItem>
                ))}
              </ObjectTextField>
            )}
          </ObjectDetailSection>
        </ObjectForm>
      ) : (
        current && (
          <>
            {!current.records.some((r) => !r.deleted) && <Typography>暂无福利参与。</Typography>}
            {current.records.map((row) => (
              <ObjectDetailSection
                key={row.id}
                title={row.deleted ? '已删除 · ' + row.optionName : row.optionName}
              >
                <EnrollmentFields row={row} />
                <Stack direction="row" alignItems="center" spacing={2} useFlexGap flexWrap="wrap">
                  {!row.deleted && (
                    <Link
                      id={'costs-' + row.id}
                      state={state}
                      onClick={rememberDetailOpener}
                      to={benefitLink({ view: 'costs', personId, enrollmentId: row.id })}
                    >
                      办理费用
                    </Link>
                  )}
                  <Link
                    id={'log-' + row.id}
                    state={state}
                    onClick={rememberDetailOpener}
                    to={historyLink(personId, row.id, row.revision)}
                  >
                    变更日志
                  </Link>
                  {row.canCorrect && (
                    <Button disabled={cmd.locked} onClick={() => start(row)}>
                      更正期间
                    </Button>
                  )}
                  {row.canDelete && (
                    <Button
                      disabled={cmd.locked}
                      aria-haspopup="menu"
                      onClick={(e) => menu({ anchor: e.currentTarget, row })}
                    >
                      更多
                    </Button>
                  )}
                </Stack>
              </ObjectDetailSection>
            ))}
            <Menu open={!!more} anchorEl={more?.anchor} onClose={() => menu(undefined)}>
              <MenuItem
                onClick={() => {
                  remove(more?.row);
                  menu(undefined);
                }}
              >
                删除记录
              </MenuItem>
            </Menu>
            {removing && (
              <ConfirmAction
                title="删除记录"
                text={'删除 ' + removing.optionName + ' 自 ' + removing.effective.from + ' 起的参与记录？'}
                cancel={() => remove(undefined)}
                confirm={submit}
              />
            )}
          </>
        )
      )}
    </BenefitFrame>
  );
}
