import { useEffect, useRef, useState } from 'react';
import { Alert, Button, Menu, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  recordedTime,
} from '@chnhcm/ui';
import { invalidIdentifier } from '../../shared/dated/SourceRoute';
import { rememberDetailOpener } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { benefitLink, benefitsPath, BenefitFrame, ConfirmAction, useBenefitCommand } from './BenefitFrame';
import { BenefitCosts, CostOriginal } from './BenefitCosts';
export { benefitsPath };

type Enrollment = Models['BenefitEnrollment'];
const enrollments = '/api/v1/benefits/people/{personId}/enrollments';
const peoplePageSize = 20;
const state = { fromBenefits: true };
export const personLink = (personId: string) => benefitLink({ view: 'person', personId });
const historyLink = (personId: string, enrollmentId: string, revision: string) =>
  benefitLink({ view: 'enrollment', personId, enrollmentId, revision });

type Session = { csrf: string; instanceId: string; subjectId: string };
export function Benefits({ session }: { session: Session }) {
  const { csrf, instanceId, subjectId } = session;
  const owner = [instanceId, subjectId].join('/');
  const [params] = useSearchParams();
  const view = params.get('view'),
    personId = params.get('personId')!,
    enrollmentId = params.get('enrollmentId')!,
    revision = params.get('revision')!;
  const exact = (...keys: string[]) =>
    params.size === keys.length + 1 && keys.every((k) => params.has(k) && !invalidIdentifier(params, k));
  if (
    !view &&
    [...params.keys()].every((k) => ['ref', 'page'].includes(k) && params.getAll(k).length === 1) &&
    (!params.has('ref') || !invalidIdentifier(params, 'ref')) &&
    (!params.has('page') || /^[1-9]\d{0,5}$/.test(params.get('page')!))
  )
    return <People csrf={csrf} />;
  if (view === 'person' && exact('personId')) return <Participation {...{ personId, csrf, owner }} />;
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
    return <BenefitCosts {...{ personId, enrollmentId, csrf, owner }} />;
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

function People({ csrf }: { csrf: string }) {
  const [params, set] = useSearchParams();
  const page = Number(params.get('page') || 1),
    ref = params.get('ref') ?? undefined;
  const [term, search] = useState<string>();
  const [creating, setCreating] = useState(false);
  const [failed, fail] = useState<{ word: string; error: string }>();
  const alive = useRef(true);
  const generation = useRef(0);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      generation.current++;
    };
  }, []);
  const list = useRead(
    creating || failed ? undefined : params.toString() || 'first',
    async () => unwrap(await api.GET('/api/v1/benefits/people', { params: { query: { ref, page } } })),
    'fresh',
  );
  const unavailable = list.status === 403 || list.status === 404;
  const outOfRange = page > 1 && !!list.data && (page - 1) * peoplePageSize >= list.data.total;
  useEffect(() => {
    if (unavailable) search(undefined);
    else if (list.data) {
      const applied = list.data.keyword;
      search((old) => old ?? applied);
    }
  }, [unavailable, list.data]);
  const move = (next: number, selected = ref) => {
    const values = new URLSearchParams({ page: String(next) });
    if (selected) values.set('ref', selected);
    set(values, { replace: true });
  };
  useEffect(() => {
    if (outOfRange) move(1);
  }, [outOfRange, page, ref]);
  async function apply(word: string) {
    const current = sessionGuard(),
      issued = ++generation.current;
    const valid = () => alive.current && current() && issued === generation.current;
    setCreating(true);
    fail(undefined);
    list.invalidate();
    try {
      const selected = word.trim()
        ? unwrap(
            await api.POST('/api/v1/benefits/people/queries', {
              params: { header: { 'X-CSRF-Token': csrf } },
              body: { keyword: word.trim() },
            }),
          ).ref
        : '';
      if (valid()) move(1, selected);
    } catch (e) {
      if (!valid()) return;
      const denied = e instanceof ApiError && [401, 403, 404].includes(e.status);
      if (denied) search(undefined);
      fail({ word: denied ? '' : word, error: message(e) });
    } finally {
      if (valid()) setCreating(false);
    }
  }
  return (
    <BenefitFrame
      title="福利参与"
      ready={(!outOfRange && !!list.data) || !!list.error || !!failed}
      busy={creating}
      error={failed?.error || list.error}
      notices={
        failed || list.error ? (
          <Button
            onClick={() =>
              failed ? void apply(failed.word) : unavailable ? void apply('') : list.invalidate()
            }
          >
            {unavailable ? '重新查询' : '重试查询'}
          </Button>
        ) : undefined
      }
      actions={
        !outOfRange &&
        list.data && (
          <>
            <Button disabled={page <= 1} onClick={() => move(page - 1)}>
              上一页
            </Button>
            <Typography>
              第 {page} 页，共 {list.data.total} 人
            </Typography>
            <Button disabled={page * peoplePageSize >= list.data.total} onClick={() => move(page + 1)}>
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
          if (!creating) void apply(term ?? '');
        }}
      >
        <ObjectTextField
          size="small"
          label="姓名或人员编号"
          value={term ?? list.data?.keyword ?? ''}
          onChange={(e) => search(e.target.value)}
        />
        <Button type="submit" disabled={creating}>
          查询
        </Button>
      </Stack>
      {term !== undefined && (list.data || failed) && term !== (failed?.word ?? list.data?.keyword) && (
        <Typography>
          输入已修改，点击查询后生效。{list.data && '已应用条件为' + (list.data.keyword || '全部人员')}
        </Typography>
      )}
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
        {!outOfRange && list.data?.rows.length === 0 && <Typography>没有可选人员。</Typography>}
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
      {row.recordedAt && (
        <ObjectDetailField label="办理时间">{recordedTime(row.recordedAt)}</ObjectDetailField>
      )}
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
      retry={original.invalidate}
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
function Participation({ personId, csrf, owner }: { personId: string; csrf: string; owner: string }) {
  const path = { personId };
  const list = useRead(
    personId,
    async () => unwrap(await api.GET(enrollments, { params: { path } })),
    'fresh',
  );
  const [draft, setDraft] = useState<Draft>();
  const [more, menu] = useState<{ anchor: HTMLElement; row: Enrollment }>();
  const [deletion, remove] = useState<string>();
  const current = list.data;
  const selected = current?.records.find((row) => row.id === draft?.row?.id);
  const editing = !!draft && !!current && (!draft.row || !!selected);
  const stale = !!draft?.row && selected?.revision !== draft.row.revision;
  const canSave = draft?.row ? selected?.canCorrect : current?.canCreate;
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
  const cmd = useBenefitCommand(
    { owner, csrf, personId },
    changed,
    discard,
    list.invalidate,
    current,
    (result) => current?.records.find((r) => r.id === result.id)?.revision,
  );
  const removing = current?.records.find((r) => r.revision === deletion && r.canDelete);
  // Fresh reads replace the menu's DOM anchor even if the row is still present.
  useEffect(() => {
    menu(undefined);
    if (cmd.locked || (current && !removing)) remove(undefined);
  }, [current, cmd.locked]);
  useEffect(() => {
    if ((list.error && [401, 403, 404].includes(list.status ?? 0)) || (current && draft && !editing)) {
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
    if (cmd.locked || (!removing && !draft)) return;
    const row = removing ?? draft?.row;
    const operation = removing ? 'delete_enrollment' : row ? 'correct_enrollment' : 'enroll';
    const body = {
      optionId: row?.optionId ?? draft!.optionId,
      ...(row && { enrollmentId: row.id, expected: row.revision }),
      ...(!removing && { effective: { from: draft!.from, ...(draft!.until && { until: draft!.until }) } }),
    };
    remove(undefined);
    void cmd.execute(
      { operation },
      { optionId: body.optionId, id: row?.id, previous: row?.revision },
      async (requestId) =>
        unwrap(
          await api.POST('/api/v1/benefits/people/{personId}/enrollments/actions/{operation}', {
            params: { path: { personId, operation }, header: { 'X-CSRF-Token': csrf } },
            body: { requestId, ...body },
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
      retry={list.invalidate}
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
                cmd.locked ||
                stale ||
                !canSave ||
                !changed ||
                (!draft?.row && !options.data?.some((o) => o.id === draft?.optionId))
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
          {stale && selected && (
            <ObjectDetailSection title="当前记录已变化，请核对本次输入">
              <EnrollmentFields row={selected} />
              {selected.canCorrect && (
                <Button
                  disabled={cmd.locked}
                  onClick={() => {
                    cmd.clear();
                    setDraft({
                      ...draft,
                      row: selected,
                      from: draft.from === draft.row?.effective.from ? selected.effective.from : draft.from,
                      until:
                        draft.until === (draft.row?.effective.until ?? '')
                          ? (selected.effective.until ?? '')
                          : draft.until,
                    });
                  }}
                >
                  核对后按当前记录更正
                </Button>
              )}
            </ObjectDetailSection>
          )}
          <ObjectDetailSection title={draft.row?.optionName ?? '新建参与'}>
            <ObjectTextField
              autoFocus
              type="date"
              label="开始日期"
              required
              error={!!cmd.issue('from')}
              helperText={cmd.issue('from')}
              value={draft.from}
              disabled={cmd.locked || !canSave || stale}
              onChange={(e) => {
                cmd.clear();
                setDraft({ ...draft, from: e.target.value, optionId: draft.row?.optionId ?? '' });
              }}
            />
            <ObjectTextField
              type="date"
              label="结束日期（不含）"
              error={!!cmd.issue('until')}
              helperText={cmd.issue('until')}
              value={draft.until}
              disabled={cmd.locked || !canSave || stale}
              onChange={(e) => {
                cmd.clear();
                setDraft({ ...draft, until: e.target.value });
              }}
            />
            {!draft.row && (
              <ObjectTextField
                select
                label="福利选项"
                required
                value={draft.optionId}
                disabled={cmd.locked || !canSave || !options.data?.length}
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
            {!draft.row && options.error && <Button onClick={options.invalidate}>重试选项</Button>}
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
            <Menu
              open={!!more && !cmd.locked && current.records.includes(more.row)}
              anchorEl={more?.anchor}
              onClose={() => menu(undefined)}
            >
              <MenuItem
                onClick={() => {
                  if (!cmd.locked && more?.row.canDelete && current.records.includes(more.row))
                    remove(more.row.revision);
                  menu(undefined);
                }}
              >
                删除记录
              </MenuItem>
            </Menu>
            {removing && !cmd.locked && (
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
