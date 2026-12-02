import { useEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField,
  ObjectDetailSection,
  ObjectForm,
  ObjectTextField,
  RecordPage,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { PlanEligibility } from './PlanEligibility';

export const recommendationItem = {
  label: '计划适用与推荐',
  path: '/settings/compensation/plan-recommendations',
};
type View = Models['PlanRecommendationView'];
type Input = Models['PlanRecommendationInput'];
type Draft = {
  from: string;
  expectedVersion?: string;
  ranks: Record<string, string>;
  names: Record<string, string>;
};

export function PlanRecommendations({ session }: { session: Models['Principal'] }) {
  usePageTitle(recommendationItem.label);
  const [at, setAt] = useState(''),
    [draft, setDraft] = useState<Draft>(),
    [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState('');
  const [preview, setPreview] = useState('');
  const key = useRef(''),
    committed = useRef(false),
    opener = useRef(''),
    live = useRef(true);
  const day = draft?.from || at;
  const query = useRead(
    JSON.stringify([session.subjectId, day]),
    () =>
      api
        .GET('/api/v1/compensation/plan-recommendations', {
          params: { query: { businessAt: day || undefined } },
        })
        .then(unwrap),
    'fresh',
  );
  const data = query.data;
  function reset() {
    setDraft(undefined);
    setDirty(false);
    setError('');
  }
  const exit = useDraftExit(!!draft && dirty, () => committed.current, reset);
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);
  useEffect(() => {
    if (query.status === 403 || query.status === 404) {
      reset();
      setPreview('');
      setNotice('');
    }
  }, [query.status]);
  function focus() {
    requestAnimationFrame(() =>
      (document.getElementById(opener.current) || document.getElementById('recommendation-title'))?.focus(),
    );
  }
  function open(view: View, correct: boolean) {
    const entries = view.current?.entries || [];
    opener.current = correct ? 'correct-order' : 'add-order';
    key.current = crypto.randomUUID();
    committed.current = false;
    setDraft({
      from: correct ? view.current!.from : view.version ? '' : view.defaultEffectiveDate,
      expectedVersion: view.version,
      ranks: Object.fromEntries(entries.map((v) => [v.planId, String(v.priority)])),
      names: Object.fromEntries(entries.map((v) => [v.planId, v.name])),
    });
    setDirty(false);
    setError('');
    setNotice('');
  }
  function update(next: Draft) {
    setDraft(next);
    setDirty(true);
    setError('');
    key.current = crypto.randomUUID();
  }
  async function submit(input: Input, request: string) {
    if (busy) return;
    setBusy(true);
    setError('');
    const same = sessionGuard();
    try {
      const result = unwrap(
        await api.POST('/api/v1/compensation/plan-recommendations', {
          params: { header: { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': request } },
          body: input,
        }),
      );
      if (!live.current || !same()) return;
      committed.current = true;
      reset();
      setAt(result.from);
      setNotice(result.deleted ? '已删除记录' : '已保存推荐顺序');
      query.invalidate();
      focus();
    } catch (e) {
      if (live.current && same()) {
        setError(message(e));
        if (e instanceof ApiError && [403, 404].includes(e.status)) {
          reset();
          query.invalidate();
        }
      }
    } finally {
      if (live.current && same()) setBusy(false);
    }
  }
  const candidates = data?.candidates || [];
  const planIds = draft
    ? [
        ...new Set([
          ...candidates.map((p) => p.planId),
          ...Object.keys(draft.ranks).filter((id) => draft.ranks[id]),
        ]),
      ]
    : [];
  function save() {
    if (!draft || !data) return;
    const entries: Input['entries'] = [];
    for (const [planId, rank] of Object.entries(draft.ranks)) {
      if (!rank) continue;
      const plan = candidates.find((p) => p.planId === planId);
      if (!plan) {
        setError('请清除所选日期已不适用的计划顺序');
        return;
      }
      entries.push({ planId, priority: Number(rank), planRevision: plan.planRevision });
    }
    void submit({ from: draft.from, expectedVersion: draft.expectedVersion, entries }, key.current);
  }
  const actions = data?.actions || [];
  return (
    <RecordPage
      identity={
        <Typography id="recommendation-title" component="h1" tabIndex={-1} className="record-control-name">
          {recommendationItem.label}
        </Typography>
      }
      bodyLabel="计划适用与推荐正文"
      ready={!!data || !!draft}
      busy={busy}
      actions={
        draft ? (
          <>
            <Button variant="contained" type="submit" form="recommendation-editor" disabled={busy || !data}>
              保存顺序
            </Button>
            <Button
              disabled={busy}
              onClick={() =>
                exit.request(() => {
                  reset();
                  focus();
                })
              }
            >
              取消编辑
            </Button>
          </>
        ) : (
          data && (
            <>
              {actions.includes(data.version ? 'add' : 'create') && (
                <Button id="add-order" variant="contained" onClick={() => open(data, false)}>
                  新增生效记录
                </Button>
              )}
              {data.current && actions.includes('correct') && (
                <Button id="correct-order" onClick={() => open(data, true)}>
                  更正
                </Button>
              )}
              {data.current && actions.includes('delete') && (
                <Button
                  disabled={busy}
                  onClick={() =>
                    void submit(
                      { from: data.current!.from, expectedVersion: data.version, entries: [], delete: true },
                      crypto.randomUUID(),
                    )
                  }
                >
                  删除记录
                </Button>
              )}
            </>
          )
        )
      }
    >
      <Stack spacing={2} sx={{ p: 2, maxWidth: 1260, mx: 'auto' }}>
        {(error || query.error) && <Alert severity="error">{error || query.error}</Alert>}
        {notice && <Typography role="status">{notice}</Typography>}
        <ObjectForm>
          {draft ? (
            <form
              id="recommendation-editor"
              onSubmit={(e) => {
                e.preventDefault();
                save();
              }}
            >
              <ObjectDetailSection title="推荐顺序">
                <ObjectTextField
                  id="recommendation-from"
                  label="生效日期"
                  type="date"
                  required
                  value={draft.from}
                  onChange={(e) => update({ ...draft, from: e.target.value })}
                />
                {draft.from &&
                  planIds.map((id) => (
                    <ObjectTextField
                      key={id}
                      label={
                        (candidates.find((p) => p.planId === id)?.name || draft.names[id] || '') + ' 推荐顺序'
                      }
                      type="number"
                      inputProps={{ min: 1, step: 1 }}
                      value={draft.ranks[id] || ''}
                      onChange={(e) => update({ ...draft, ranks: { ...draft.ranks, [id]: e.target.value } })}
                    />
                  ))}
                {draft.from && data && !planIds.length && <Typography>该日无可推荐的计划</Typography>}
              </ObjectDetailSection>
            </form>
          ) : (
            data && (
              <>
                <ObjectDetailSection title="推荐顺序">
                  <ObjectTextField
                    label="查看日期"
                    type="date"
                    value={at || data.businessAt}
                    onChange={(e) => {
                      setAt(e.target.value);
                      setPreview('');
                      setNotice('');
                      setError('');
                    }}
                  />
                  {data.current ? (
                    <>
                      <ObjectDetailField label="生效日期">{data.current.from}</ObjectDetailField>
                      {data.current.entries.map((v) => (
                        <ObjectDetailField key={v.planId} label={v.name}>
                          {v.priority}
                        </ObjectDetailField>
                      ))}
                    </>
                  ) : (
                    <Typography>该日尚无推荐顺序</Typography>
                  )}
                </ObjectDetailSection>
                <ObjectDetailSection title="按当前策略预览">
                  <ObjectTextField
                    label="薪酬计划"
                    select
                    value={candidates.some((p) => p.planId === preview) ? preview : ''}
                    onChange={(e) => setPreview(e.target.value)}
                  >
                    {candidates.map((p) => (
                      <MenuItem key={p.planId} value={p.planId}>
                        {p.name}
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                  {candidates.some((p) => p.planId === preview) && (
                    <PlanEligibility key={preview + data.businessAt} id={preview} from={data.businessAt} />
                  )}
                </ObjectDetailSection>
                {data.history.length > 0 && (
                  <details>
                    <summary>变更日志</summary>
                    {data.history.map((v, index) => (
                      <details key={v.revision} id={'recommendation-' + v.revision}>
                        <summary>
                          {v.from} · {v.deleted ? '删除记录' : '推荐顺序'} · {recordedTime(v.recordedAt)}
                        </summary>
                        {v.deleted && (
                          <Button
                            onClick={() => {
                              const prior = data.history
                                .slice(index + 1)
                                .find((row) => row.from === v.from && !row.deleted);
                              const details =
                                prior &&
                                (document.getElementById(
                                  'recommendation-' + prior.revision,
                                ) as HTMLDetailsElement | null);
                              if (details) {
                                details.open = true;
                                details.querySelector('summary')?.focus();
                              }
                            }}
                          >
                            查看被删原件
                          </Button>
                        )}
                        {v.entries.map((p) => (
                          <ObjectDetailField key={p.planId} label={p.name}>
                            {p.priority} · 计划修订 {p.planRevision} · 资格版本 {p.scopeVersion}
                          </ObjectDetailField>
                        ))}
                        <ObjectDetailField label="修订">{v.revision}</ObjectDetailField>
                        {v.operator && <ObjectDetailField label="操作人">{v.operator}</ObjectDetailField>}
                      </details>
                    ))}
                  </details>
                )}
              </>
            )
          )}
        </ObjectForm>
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} />
    </RecordPage>
  );
}
