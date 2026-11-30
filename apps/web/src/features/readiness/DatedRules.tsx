import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Box, Button, MenuItem, Stack, TextField, Typography } from '@mui/material';
import RuleOutlined from '@mui/icons-material/RuleOutlined';
import { Link } from 'react-router-dom';
import { ApiError, sessionGuard, type Models } from '@chnhcm/api-client';
import {
  ObjectForm,
  ObjectTextField,
  ObjectDetailSection,
  RecordBackButton,
  RecordPage,
  ObjectDetailIdentity,
  ObjectDetailSheet,
  HistoryNotice,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRuleSubmission } from './useRuleSubmission';
import { usePageTitle } from '../../shared/navigation';

type Period = { id: string; revision?: string; from: string; until?: string };
type View<R> = {
  name: string;
  version: string;
  rows: R[];
  canWrite: boolean;
  history: Models['DatedRuleSource'][];
};
type Props<R extends Period> = {
  title: string;
  back?: string;
  scope: string;
  resolve: (id: string) => Promise<Models['RuleSaved']>;
  session: Models['Principal'];
  load: (version: string, signal: AbortSignal) => Promise<View<R>>;
  save: (expected: string, row: R, key: string, insertAfter?: string) => Promise<Models['RuleSaved']>;
  blank: (from: string) => R;
  label: (row: R) => string;
  summary: (row: R) => ReactNode;
  fields: (row: R, update: (patch: Partial<R>) => void) => ReactNode;
};
export function DatedRules<R extends Period>({
  title,
  back,
  scope,
  resolve,
  session,
  load,
  save,
  blank,
  label,
  summary,
  fields,
}: Props<R>) {
  usePageTitle(title);
  const [version, setVersion] = useState(''),
    [refresh, setRefresh] = useState(0);
  const [view, setView] = useState<View<R>>(),
    [error, setError] = useState(''),
    [notice, setNotice] = useState(''),
    [stale, setStale] = useState(false);
  const [draft, setDraft] = useState<R>(),
    [original, setOriginal] = useState<R>(),
    [search, setSearch] = useState('');
  const anchor = useRef<string | undefined>(undefined),
    errorBox = useRef<HTMLDivElement>(null),
    returnFocus = useRef(false),
    newButton = useRef<HTMLButtonElement>(null),
    saveButton = useRef<HTMLButtonElement>(null),
    editButton = useRef('');
  const loadRef = useRef(load);
  loadRef.current = load;
  useEffect(() => {
    const controller = new AbortController(),
      same = sessionGuard();
    setView(undefined);
    setStale(false);
    loadRef
      .current(version, controller.signal)
      .then((v) => {
        if (!controller.signal.aborted && same()) setView(v);
      })
      .catch((e) => {
        if (!controller.signal.aborted && same()) setError(e.message);
      });
    return () => controller.abort();
  }, [version, refresh, session.subjectId, session.instanceId]);
  const close = () => {
    setDraft(undefined);
    setOriginal(undefined);
    returnFocus.current = true;
  };
  useEffect(() => {
    if (!draft && view && returnFocus.current) {
      (document.getElementById(editButton.current) ?? newButton.current)?.focus();
      returnFocus.current = false;
    }
  }, [draft, view]);
  useEffect(() => {
    if (error) errorBox.current?.focus();
  }, [error]);
  const submission = useRuleSubmission<{ expected: string; row: R; insertAfter?: string }>(scope, session, {
    send: (cmd, key) => save(cmd.expected, cmd.row, key, cmd.insertAfter),
    resolve,
    finished: (result, recovery) => {
      if (
        (result.outcome === 'accepted' || result.outcome === 'no_change') &&
        (!draft || recovery !== 'other')
      ) {
        close();
        setView(undefined);
        setRefresh((n) => n + 1);
      }
      setError('');
      setNotice(
        {
          accepted: recovery ? '原提交已保存。' : '已保存。',
          no_change: recovery ? '原提交未产生变更。' : '资料没有变化。',
          rejected: '原提交已拒绝，可核对后重新保存。',
          not_applied: '原提交未生效，可核对后重新保存。',
        }[result.outcome],
      );
    },
    failed: (e) => {
      if (e instanceof ApiError && [401, 403, 404].includes(e.status)) {
        close();
        setView(undefined);
        setRefresh((n) => n + 1);
      }
      setStale(
        e instanceof ApiError &&
          ['SOURCE_CHANGED', 'M02_SOURCE_CHANGED', 'M03_SOURCE_CHANGED', 'RULE_ANCHOR'].includes(e.code),
      );
      setError(e instanceof Error ? e.message : '暂时无法确认保存结果');
    },
  });
  const leave = useDraftExit(
    !!draft && JSON.stringify(draft) !== JSON.stringify(original),
    () => false,
    close,
  );
  const edit = (row: R, button: HTMLButtonElement, insertAfter?: string) => {
    anchor.current = insertAfter;
    editButton.current = button.id;
    setOriginal(row);
    setDraft(row);
    setError('');
    setStale(false);
    setNotice('');
    submission.start();
  };
  const update = (patch: Partial<R>) => {
    if (submission.busy) return;
    setDraft((r) => r && { ...r, ...patch });
    setError('');
  };
  const submit = async () => {
    if (!draft || !view || submission.busy) return;
    setError('');
    await submission.submit({ expected: view.version, row: draft, insertAfter: anchor.current });
  };
  return (
    <RecordPage
      bodyLabel={title + '正文'}
      ready={!!view}
      busy={!view && !error}
      identity={back && <RecordBackButton component={Link} label="返回法律实体" to={back} state={{ focusPurposeTab: true }} />}
      actions={draft ? (
        <>
          <Button ref={saveButton} size="small" type="submit" form="dated-rule-form" variant="contained" disabled={submission.busy}>
            保存
          </Button>
          <Button size="small" disabled={submission.busy} onClick={() => leave.request(close)}>取消编辑</Button>
        </>
      ) : view?.canWrite && (
        <Button size="small"
          ref={newButton}
          id="rule-new"
          disabled={submission.busy}
          variant="contained"
          onClick={(e) => edit(blank(view.rows.length ? '' : '1900-01-01'), e.currentTarget)}
        >
          新增
        </Button>
      )}
    >
      <Stack spacing={1}>
        {submission.storageError && (
          <Alert severity="error">暂时无法读取上次保存进度，请刷新后重试。</Alert>
        )}
        {submission.pending.map((ref) => (
          <Alert
            key={ref.submissionId}
            severity="warning"
            action={<Button onClick={() => void submission.recover(ref)}>查看保存结果</Button>}
          >
            有一笔保存结果待确认。
          </Alert>
        ))}
        {error && (
          <Alert
            severity="error"
            tabIndex={-1}
            ref={errorBox}
            action={
              stale && draft ? (
                <Button
                  onClick={() =>
                    leave.request(() => {
                      close();
                      setError('');
                      setRefresh((n) => n + 1);
                    })
                  }
                >
                  重新读取当前资料
                </Button>
              ) : (
                !draft && (
                  <Button
                    onClick={() => {
                      setError('');
                      setRefresh((n) => n + 1);
                    }}
                  >
                    重试
                  </Button>
                )
              )
            }
          >
            {error}
          </Alert>
        )}
        {notice && (
          <Alert role="status" severity="success">
            {notice}
          </Alert>
        )}
      </Stack>
      {view && (
        <ObjectDetailSheet
          identity={<ObjectDetailIdentity icon={<RuleOutlined />} title={title} summary={view.name !== title ? view.name : undefined} />}
        >
          {draft ? (
            <ObjectForm>
              <form
                id="dated-rule-form"
                onKeyDown={(e) => {
                  if (e.key !== 'Tab' || e.shiftKey) return;
                  const fields = e.currentTarget.querySelectorAll(
                    ':is(input, button, [tabindex="0"]):not(:disabled):not([tabindex="-1"]):not([type="hidden"])',
                  );
                  if (e.target === fields[fields.length - 1]) {
                    e.preventDefault();
                    saveButton.current?.focus();
                  }
                }}
                onSubmit={(e) => {
                  e.preventDefault();
                  void submit();
                }}
              >
                <Box
                  component="fieldset"
                  disabled={submission.busy}
                  sx={{ border: 0, p: 0, m: 0, minWidth: 0 }}
                >
                  <div className="object-detail-columns">
                    <ObjectDetailSection title={draft.revision ? '更正期间' : '新增期间'}>
                      {fields(draft, update)}
                    </ObjectDetailSection>
                    <ObjectDetailSection title="适用期间">
                      <ObjectTextField
                        type="date"
                        required
                        label="生效日期"
                        value={draft.from}
                        onChange={(e) => update({ from: e.target.value } as Partial<R>)}
                      />
                      <ObjectTextField
                        type="date"
                        label="首个不适用日"
                        value={draft.until ?? ''}
                        onChange={(e) => update({ until: e.target.value } as Partial<R>)}
                      />
                    </ObjectDetailSection>
                  </div>
                </Box>
              </form>
            </ObjectForm>
          ) : (
            <Stack spacing={2}>
              <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                <TextField
                  size="small"
                  label="筛选规则"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
                {view.history.length > 0 && (
                  <TextField
                    size="small"
                    select
                    label="资料版本"
                    value={version}
                    onChange={(e) => {
                      setNotice('');
                      setError('');
                      setVersion(e.target.value);
                    }}
                  >
                    <MenuItem value="">当前资料</MenuItem>
                    {view.history.map((h, i) => (
                      <MenuItem key={h.version} value={h.version}>
                        第 {view.history.length - i} 版 · {recordedTime(h.recordedAt)}
                      </MenuItem>
                    ))}
                  </TextField>
                )}
              </Stack>
              {version && <HistoryNotice onReturn={() => { setError(''); setVersion(''); }} />}
              {view.rows
                .filter((r) => label(r).includes(search.trim()))
                .map((r) => (
                  <ObjectDetailSection key={r.id} title={label(r)}>
                    <Typography>
                      {r.from} 起{r.until ? '，' + r.until + ' 起不再适用' : ''}
                    </Typography>
                    {summary(r)}
                    {view.canWrite && (
                      <Button
                        id={'rule-edit-' + r.id}
                        disabled={submission.busy}
                        onClick={(e) => edit(r, e.currentTarget)}
                      >
                        更正期间
                      </Button>
                    )}
                    {view.canWrite && (
                      <Button
                        id={'rule-split-' + r.id}
                        disabled={submission.busy}
                        onClick={(e) =>
                          edit(
                            { ...r, id: crypto.randomUUID(), revision: undefined, from: '' },
                            e.currentTarget,
                            r.id,
                          )
                        }
                      >
                        插入后续期间
                      </Button>
                    )}
                  </ObjectDetailSection>
                ))}
              {!view.rows.some((r) => label(r).includes(search.trim())) && (
                <Typography>没有匹配的规则。</Typography>
              )}
            </Stack>
          )}
        </ObjectDetailSheet>
      )}
      <UnsavedChangesDialog {...leave.dialog} />
    </RecordPage>
  );
}
