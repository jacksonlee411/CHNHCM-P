import { useEffect, useState } from 'react';
import { Button, MenuItem, Typography } from '@mui/material';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  recordedTime,
} from '@chnhcm/ui';
import { rememberDetailOpener } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { cents } from '../payroll/SettlementForm';
import { benefitLink, benefitsPath, BenefitFrame, ConfirmAction, useBenefitCommand } from './BenefitFrame';

type Selection = { personId: string; enrollmentId: string };
type Target = { enrollmentId: string; assignmentId: string; month: string };
type Original = Target & { costId: string; revision: string };
type Cost = Models['BenefitManagedCost'];
const endpoint = '/api/v1/benefits/assignments/{assignmentId}/enrollments/{enrollmentId}/cost';
const inputAmount = (v?: number) => (v === undefined ? '' : cents(v).replaceAll(',', ''));

function CostFields({ row, target, original = false }: { row: Cost; target: Target; original?: boolean }) {
  const revision = original ? row.previous : row.revision;
  return (
    <ObjectDetailSection title={row.status === 'confirmed' ? '已确认' : '已撤回'}>
      <ObjectDetailField label="费用月份">{row.month}</ObjectDetailField>
      <ObjectDetailField label="业务日期">{row.businessAt}</ObjectDetailField>
      {row.personalCents !== undefined && (
        <ObjectDetailField label="个人金额（元）">{cents(row.personalCents)}</ObjectDetailField>
      )}
      {row.employerCents !== undefined && (
        <ObjectDetailField label="单位金额（元）">{cents(row.employerCents)}</ObjectDetailField>
      )}
      {row.operator && <ObjectDetailField label="办理人">{row.operator}</ObjectDetailField>}
      {row.recordedAt && (
        <ObjectDetailField label="办理时间">{recordedTime(row.recordedAt)}</ObjectDetailField>
      )}
      {original && (
        <>
          <ObjectDetailField label="费用号">{row.id}</ObjectDetailField>
          <ObjectDetailField label="修订">{row.revision}</ObjectDetailField>
        </>
      )}
      {revision && (
        <Link
          id={'benefit-cost-' + (original ? revision : row.id)}
          state={{ fromBenefits: true }}
          onClick={rememberDetailOpener}
          to={benefitLink({ view: 'cost', ...target, costId: row.id, revision })}
        >
          {original ? '查看前一版' : '费用原件'}
        </Link>
      )}
    </ObjectDetailSection>
  );
}

export function CostOriginal({ costId, revision, ...target }: Original) {
  const { assignmentId, enrollmentId, month } = target;
  const source = useRead(
    revision,
    async () =>
      unwrap(
        await api.GET(
          '/api/v1/benefits/assignments/{assignmentId}/enrollments/{enrollmentId}/cost/records/{costId}/revisions/{revision}',
          { params: { path: { assignmentId, enrollmentId, costId, revision }, query: { month } } },
        ),
      ),
    'fresh',
  );
  return (
    <BenefitFrame
      title="费用原件"
      parent={benefitsPath}
      ready={!!source.data || !!source.error}
      error={source.error}
      retry={source.invalidate}
    >
      {source.data && <CostFields row={source.data} target={target} original />}
    </BenefitFrame>
  );
}

type Draft = {
  key: string;
  personal: string;
  employer: string;
  initialPersonal: string;
  initialEmployer: string;
};
export function BenefitCosts({
  personId,
  enrollmentId,
  csrf,
  owner,
}: Selection & { csrf: string; owner: string }) {
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const [date, setDate] = useState(params.get('day') ?? '');
  const day = /^\d{4}-\d{2}-\d{2}$/.test(date) ? date : '';
  const assignmentId = day && params.get('day') === day ? (params.get('assignmentId') ?? '') : '',
    month = day.slice(0, 7);
  function select(assignmentId: string) {
    setParams(
      { view: 'costs', personId, enrollmentId, day, assignmentId },
      { replace: true, state: location.state },
    );
  }
  const path = { assignmentId, enrollmentId };
  const list = useRead(
    personId,
    async () =>
      unwrap(
        await api.GET('/api/v1/benefits/people/{personId}/enrollments', { params: { path: { personId } } }),
      ),
    'fresh',
  );
  const enrollment = list.data?.records.find((e) => e.id === enrollmentId && !e.deleted);
  const posts = useRead(
    day || undefined,
    async () =>
      unwrap(
        await api.GET('/api/v1/benefits/people/{personId}/enrollments/{enrollmentId}/posts', {
          params: { path: { personId, enrollmentId }, query: { day } },
        }),
      ),
    'fresh',
  );
  const post = posts.data?.find((p) => p.assignmentId === assignmentId);
  const current = useRead(
    assignmentId || undefined,
    async () => unwrap(await api.GET(endpoint, { params: { path, query: { month } } })),
    'fresh',
  );
  const state = enrollment && post && current.data,
    row = state?.record;
  const [draft, edit] = useState<Draft>();
  const [removing, remove] = useState('');
  const clear = () => {
    edit(undefined);
    remove('');
  };
  const initialPersonal = inputAmount(row?.personalCents),
    initialEmployer = inputAmount(row?.employerCents);
  const key = JSON.stringify([
    enrollment?.revision,
    post?.assignmentSource,
    row?.revision,
    state?.canCorrect,
    state?.canCorrectBoth,
    state?.canConfirm,
    state?.canReadEmployer,
    row?.employerCents !== undefined,
  ]);
  const error =
    list.error ||
    posts.error ||
    current.error ||
    (list.data && !enrollment
      ? '该参与已不可办理。'
      : posts.data && assignmentId && !post
        ? '该任职已不可办理。'
        : '');
  const editing = !!state && !!draft;
  const stale = editing && draft?.key !== key;
  const canWrite =
    !!post?.assignmentSource &&
    !post.originalOnly &&
    (state?.canConfirm || state?.canCorrectBoth || (state?.canCorrect && day === row?.businessAt));
  const canReadEmployer =
    current.data?.record?.status === 'confirmed'
      ? current.data.record.employerCents !== undefined
      : current.data?.canReadEmployer === true;
  const canWriteBoth = canReadEmployer && (state?.canConfirm || state?.canCorrectBoth);
  const changed =
    !!draft &&
    (!editing ||
      (row?.status === 'confirmed' && !!state?.basisChanged) ||
      draft.personal !== initialPersonal ||
      draft.employer !== initialEmployer ||
      (row?.status === 'confirmed' && row.businessAt !== day));
  const reload = () => {
    current.invalidate();
    list.invalidate();
    posts.invalidate();
  };
  const cmd = useBenefitCommand(
    { owner, csrf, personId, enrollmentId },
    changed,
    clear,
    reload,
    state,
    (result) => (row?.id === result.id ? row.revision : undefined),
  );
  useEffect(() => {
    const denied = [list, posts, current].some((read) => [401, 403, 404].includes(read.status ?? 0));
    if (denied || (list.data && !enrollment) || (posts.data && assignmentId && !post)) {
      clear();
      cmd.reset();
      return;
    }
    // The cost response is authoritative even when a parallel lookup failed.
    // Do not retain a restricted amount or reuse a two-field command.
    if (
      current.data &&
      !canReadEmployer &&
      draft &&
      (draft.employer !== '' || draft.initialEmployer !== '')
    ) {
      edit({ ...draft, key: '', initialEmployer: '', employer: '' });
      cmd.reset();
    } else if (state && draft && !canWrite && draft.key !== '') {
      edit({ ...draft, key: '' });
    }
    if (cmd.locked || (state && removing && (row?.revision !== removing || !state.canWithdraw))) remove('');
  }, [
    list.status,
    list.data,
    posts.status,
    posts.data,
    current.status,
    current.data,
    state,
    key,
    cmd.locked,
  ]);
  function submit() {
    if (cmd.locked || !state || !post || !enrollment || (!removing && (!canWrite || stale))) return;
    const operation = removing
      ? 'withdraw_cost'
      : row?.status === 'confirmed'
        ? 'correct_cost'
        : 'confirm_cost';
    const both =
      operation === 'confirm_cost' ||
      state.basisChanged ||
      !state.canCorrect ||
      day !== row?.businessAt ||
      draft?.employer !== initialEmployer;
    if (!removing && both && !canWriteBoth) return;
    const body = {
      ...(row && { costId: row.id, expected: row.revision }),
      ...(!removing &&
        draft && {
          businessAt: day,
          enrollmentRevision: enrollment.revision,
          assignmentSource: post.assignmentSource,
          personalAmount: draft.personal,
          ...(both && { employerAmount: draft.employer }),
        }),
    };
    remove('');
    void cmd.execute(
      { operation, assignmentId, month },
      { id: row?.id, previous: row?.revision },
      async (requestId) =>
        unwrap(
          await api.POST(
            '/api/v1/benefits/assignments/{assignmentId}/enrollments/{enrollmentId}/cost/actions/{operation}',
            {
              params: { path: { ...path, operation }, query: { month }, header: { 'X-CSRF-Token': csrf } },
              body: { requestId, ...body },
            },
          ),
        ),
    );
  }
  const title = state?.canConfirm ? (row ? '再确认' : '首次确认') : '更正费用';
  const locked = cmd.locked || !!draft;
  return (
    <BenefitFrame
      title="福利费用"
      parent={benefitLink({ view: 'person', personId })}
      ready={!!error || (!!enrollment && (!day || !!posts.data) && (!assignmentId || !!state))}
      error={error}
      retry={list.error || posts.error || current.error ? reload : undefined}
      notices={cmd.notices}
      busy={cmd.busy}
      actions={
        editing ? (
          <>
            <Button disabled={cmd.locked} onClick={cmd.cancel}>
              取消
            </Button>
            <Button
              variant="contained"
              disabled={cmd.locked || !canWrite || stale || !changed}
              onClick={submit}
            >
              保存
            </Button>
          </>
        ) : (
          state && (
            <>
              {canWrite && (
                <Button
                  variant="contained"
                  disabled={locked}
                  onClick={() => {
                    cmd.clear();
                    edit({
                      key,
                      personal: initialPersonal,
                      employer: initialEmployer,
                      initialPersonal,
                      initialEmployer,
                    });
                  }}
                >
                  {title}
                </Button>
              )}
              {state.canWithdraw && row && (
                <Button disabled={locked} onClick={() => remove(row.revision)}>
                  撤回确认
                </Button>
              )}
            </>
          )
        )
      }
    >
      {list.data && enrollment && (
        <ObjectForm>
          <ObjectDetailSection title={list.data.person.name + ' · ' + enrollment.optionName}>
            <ObjectTextField
              label="业务日期"
              required
              type="date"
              disabled={locked}
              value={date}
              onChange={(e) => {
                cmd.clear();
                setDate(e.target.value);
              }}
            />
            <ObjectTextField
              label="任职"
              required
              select
              disabled={locked || !posts.data?.length}
              value={post?.assignmentId ?? ''}
              helperText={posts.data?.length === 0 ? '当日无可选任职。' : ''}
              onChange={(e) => select(e.target.value)}
            >
              {(posts.data ?? []).map((p) => (
                <MenuItem key={p.assignmentId} value={p.assignmentId}>
                  任职记录 {p.recordNumber}
                  {p.originalOnly && '（原任职，仅查阅或撤回）'}
                </MenuItem>
              ))}
            </ObjectTextField>
          </ObjectDetailSection>
          {editing && draft ? (
            <ObjectDetailSection title={title}>
              {stale && (
                <>
                  <Typography>当前记录已变化，请核对本次输入。</Typography>
                  {row && <CostFields row={row} target={{ enrollmentId, assignmentId, month }} />}
                  {!canWriteBoth &&
                    row?.employerCents !== undefined &&
                    draft.employer !== draft.initialEmployer && (
                      <Typography>
                        现仅可查看单位金额，本次未保存的单位金额为 {draft.employer || '空'}。
                      </Typography>
                    )}
                  {canWrite && (
                    <Button
                      disabled={cmd.locked}
                      onClick={() => {
                        cmd.clear();
                        edit({
                          key,
                          initialPersonal,
                          initialEmployer,
                          personal:
                            draft.personal === draft.initialPersonal ? initialPersonal : draft.personal,
                          employer:
                            !canWriteBoth || draft.employer === draft.initialEmployer
                              ? initialEmployer
                              : draft.employer,
                        });
                      }}
                    >
                      {!canWriteBoth && draft.employer !== draft.initialEmployer
                        ? '放弃单位金额修改，按当前记录核对'
                        : '核对后按当前记录办理'}
                    </Button>
                  )}
                </>
              )}
              {state.basisChanged && <Typography>参与或任职记录已变更，保存后将采用现有记录。</Typography>}
              <ObjectTextField
                label="个人金额（元）"
                autoFocus
                required
                disabled={cmd.locked || !canWrite || stale}
                error={!!cmd.issue('personalAmount')}
                helperText={cmd.issue('personalAmount')}
                value={draft.personal}
                onChange={(e) => {
                  cmd.clear();
                  edit({ ...draft, personal: e.target.value });
                }}
              />
              {canWriteBoth || (!canWrite && row?.status !== 'confirmed' && canReadEmployer) ? (
                <ObjectTextField
                  label="单位金额（元）"
                  required
                  disabled={cmd.locked || !canWrite || stale}
                  error={!!cmd.issue('employerAmount')}
                  helperText={cmd.issue('employerAmount')}
                  value={draft.employer}
                  onChange={(e) => {
                    cmd.clear();
                    edit({ ...draft, employer: e.target.value });
                  }}
                />
              ) : (
                row?.employerCents !== undefined && (
                  <ObjectDetailField label="单位金额（元）">{initialEmployer}</ObjectDetailField>
                )
              )}
            </ObjectDetailSection>
          ) : row ? (
            <CostFields row={row} target={{ enrollmentId, assignmentId, month }} />
          ) : (
            state && <Typography>{month} 暂无费用记录。</Typography>
          )}
          {!cmd.locked && state?.canWithdraw && removing && row?.revision === removing && (
            <ConfirmAction
              title="撤回确认"
              text={
                '撤回 ' + list.data.person.name + ' 的 ' + month + ' ' + enrollment.optionName + ' 费用确认？'
              }
              cancel={() => remove('')}
              confirm={submit}
            />
          )}
        </ObjectForm>
      )}
    </BenefitFrame>
  );
}
