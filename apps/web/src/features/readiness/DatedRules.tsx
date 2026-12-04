import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Box, Button, MenuItem, Stack, TextField, Typography } from '@mui/material';
import RuleOutlined from '@mui/icons-material/RuleOutlined';
import { Link, useLocation, useNavigationType, useSearchParams } from 'react-router-dom';
import { ApiError, type Models } from '@chnhcm/api-client';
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
import { useRead } from '../../shared/useRead';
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
  load: (version: string) => Promise<View<R>>;
  save: (expected: string, row: R, key: string, insertAfter?: string) => Promise<Models['RuleSaved']>;
  remove?: (expected: string, row: R, key: string) => Promise<Models['RuleSaved']>;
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
  remove,
  blank,
  label,
  summary,
  fields,
}: Props<R>) {
  usePageTitle(title);
  const [params, setParams] = useSearchParams();
  const location = useLocation(), navigation = useNavigationType();
  const version = params.get('ruleVersion') ?? '', savedFilter = params.get('ruleFilter') ?? '';
  const [pendingFilter, setPendingFilter] = useState<string>();
  const search = pendingFilter ?? savedFilter;
  useLayoutEffect(() => {
    setPendingFilter(pending => navigation === 'POP' || pending === savedFilter ? undefined : pending);
  }, [location.key, navigation, savedFilter]);
  const changeQuery = (key: 'ruleVersion' | 'ruleFilter', value: string, record?: { day: string; id?: string }) => {
    const next = new URLSearchParams(params);
    if (key === 'ruleFilter') setPendingFilter(value);
    else if (search) next.set('ruleFilter', search);
    else next.delete('ruleFilter');
    if (key === 'ruleVersion') {
      next.delete('ruleRecord');
      next.delete('ruleDay');
      if (record) {
        next.delete('ruleFilter');
        setPendingFilter(undefined);
        next.set('ruleDay', record.day);
        if (record.id) next.set('ruleRecord', record.id);
      }
    }
    if (value) next.set(key, value); else next.delete(key);
    setParams(next, { replace: key === 'ruleFilter' });
  };
  const read = useRead(JSON.stringify([scope, session.instanceId, session.subjectId, version]), () => load(version));
  const view = read.data;
  const day = params.get('ruleDay');
  const selectedRow = version ? params.get('ruleRecord') : null;
  const visibleRows = view?.rows.filter(r =>
    (!day || (r.from <= day && (!r.until || day < r.until))) &&
    (!selectedRow || selectedRow === r.id) && label(r).includes(search.trim())
  ) ?? [];
  const deletion = view?.history.find(h => h.version === (version || view.version))?.deleted;
  const [deleting, setDeleting] = useState(false);
  const [commandError, setError] = useState(''), [notice, setNotice] = useState(''),
    [stale, setStale] = useState(false);
  const error = read.error || commandError;
  const [receipt, setReceipt] = useState<Models['RuleSaved']>();
  const [draft, setDraft] = useState<R>(), [original, setOriginal] = useState<R>();
  const expectedVersion = useRef('');
  const anchor = useRef<string | undefined>(undefined),
    errorBox = useRef<HTMLDivElement>(null),
    returnFocus = useRef(false),
    newButton = useRef<HTMLButtonElement>(null),
    saveButton = useRef<HTMLButtonElement>(null),
    editButton = useRef('');
  const lastVersion = useRef(version);
  const focusVersion = useRef(false);
  useLayoutEffect(() => {
    if (lastVersion.current !== version) {
      lastVersion.current = version;
      focusVersion.current = true;
    }
    if (focusVersion.current && view) {
      (document.getElementById('rule-version') ?? document.getElementById('rule-filter'))?.focus();
      focusVersion.current = false;
    }
  }, [version, view]);
  useEffect(() => {
    setReceipt(undefined);
    setDraft(undefined);
    setOriginal(undefined);
    setStale(false);
    setError('');
    setNotice('');
  }, [version]);
  useEffect(() => {
    if (read.status === 401 || read.status === 403 || read.status === 404 || (view && !view.canWrite)) {
      if (read.status === 401 || read.status === 403 || read.status === 404) setReceipt(undefined);
      setDraft(undefined);
      setOriginal(undefined);
    }
  }, [read.status, view?.canWrite]);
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
  const submission = useRuleSubmission<{ expected: string; row: R; insertAfter?: string; deleting?: boolean }>(scope, session, {
    send: (cmd, key) => cmd.deleting && remove ? remove(cmd.expected, cmd.row, key) : save(cmd.expected, cmd.row, key, cmd.insertAfter),
    resolve,
    finished: (result, recovery) => {
      setReceipt(result);
      if (
        (result.outcome === 'accepted' || result.outcome === 'no_change') &&
        (!draft || recovery !== 'other')
      ) {
        close();
        if (result.effectiveDate && !version && (!recovery || scope === 'assignment-policy' || view?.history.some(h => h.version === result.version))) {
          editButton.current = 'rule-all-days';
          changeQuery('ruleVersion', '', { day: result.effectiveDate });
        }
        read.invalidate();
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
        read.invalidate();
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
    if (!view?.canWrite || version) return;
    setDeleting(false);
    expectedVersion.current = view.version;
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
    if (!draft || !view?.canWrite || version || submission.busy) return;
    setError('');
    await submission.submit({ expected: expectedVersion.current, row: draft, insertAfter: anchor.current, deleting });
  };
  return (
    <RecordPage
      bodyLabel={title + '正文'}
      ready={!!view}
      busy={!view && !error}
      identity={back && <RecordBackButton component={Link} label="返回法律实体" to={back} state={{ detailReturn: 'legal-entity-purposes' }} />}
      actions={draft && view?.canWrite && !version ? (
        <>
          <Button ref={saveButton} size="small" type="submit" form="dated-rule-form" variant="contained" disabled={submission.busy}>
            {deleting ? '确认删除' : '保存'}
          </Button>
          <Button size="small" disabled={submission.busy} onClick={() => leave.request(close)}>取消编辑</Button>
        </>
      ) : !version && view?.canWrite && (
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
        {!version && view && receipt?.version && view.history.some(h => h.version === receipt.version) && <Stack direction="row" gap={1}>
          <Button onClick={() => changeQuery('ruleVersion', receipt.version, receipt.deleted && {day: receipt.deleted.from})}>
            {receipt.deleted ? '查看删除后当日资料' : '查看当次资料'}
          </Button>
          {receipt.deleted && !(deletion && view.version === receipt.version) && <Button onClick={() => {
            const original = receipt.deleted;
            if (original) changeQuery('ruleVersion', original.previousVersion, { day: original.from, id: original.recordId });
          }}>查看被删原件</Button>}
        </Stack>}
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
                      read.refresh();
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
                      read.refresh();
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
      {version && view && <HistoryNotice onReturn={() => changeQuery('ruleVersion', '')} />}
      {version && read.error && <Button onClick={() => changeQuery('ruleVersion', '')}>返回当前资料</Button>}
      {view && (
        <ObjectDetailSheet
          identity={<ObjectDetailIdentity icon={<RuleOutlined />} title={title} summary={view.name !== title ? view.name : undefined} />}
        >
          {draft && view.canWrite && !version ? (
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
                {deleting ? <ObjectDetailSection title="删除记录">
                  <Typography>{label(draft)} · {draft.from} 起{draft.until ? '，' + draft.until + ' 起不再适用' : ''}</Typography>
                  {summary(draft)}
                </ObjectDetailSection> : <Box
                  component="fieldset"
                  disabled={submission.busy}
                  sx={{ border: 0, p: 0, m: 0, minWidth: 0 }}
                >
                  <div className="object-detail-columns">
                    <ObjectDetailSection title={draft.revision ? '更正记录' : '新增期间'}>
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
                </Box>}
              </form>
            </ObjectForm>
          ) : (
            <Stack spacing={2}>
              <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                <TextField
                  size="small"
                  id="rule-filter"
                  label="筛选规则"
                  value={search}
                  onChange={(e) => changeQuery('ruleFilter', e.target.value)}
                />
                {view.history.length > 0 && (
                  <TextField
                    size="small"
                    select
                    id="rule-version"
                    label="资料版本"
                    value={version || 'current'}
                    onChange={(e) => {
                      setNotice('');
                      setError('');
                      changeQuery('ruleVersion', e.target.value === 'current' ? '' : e.target.value);
                    }}
                  >
                    <MenuItem value="current">当前资料</MenuItem>
                    {view.history.map((h, i) => (
                      <MenuItem key={h.version} value={h.version}>
                        第 {view.history.length - i} 版 · {recordedTime(h.recordedAt)}
                      </MenuItem>
                    ))}
                  </TextField>
                )}
              </Stack>

              {deletion && <ObjectDetailSection title="删除记录">
                <Typography>{recordedTime(deletion.recordedAt)} · {deletion.operator}</Typography>
                <Typography>被删记录自 {deletion.from} 生效，修订 {deletion.revision}</Typography>
                <Button onClick={() => changeQuery('ruleVersion', deletion.previousVersion, { day: deletion.from, id: deletion.recordId })}>查看被删原件</Button>
              </ObjectDetailSection>}
              {day && <Stack direction="row" alignItems="center" gap={1}>
                <Typography>{day} 适用资料</Typography>
                <Button id="rule-all-days" onClick={() => changeQuery('ruleVersion', version)}>查看整份来源</Button>
              </Stack>}
              {visibleRows.map((r) => (
                  <ObjectDetailSection key={r.id} title={label(r)}>
                    <Typography>
                      {r.from} 起{r.until ? '，' + r.until + ' 起不再适用' : ''}
                    </Typography>
                    {summary(r)}
                    {!version && view.canWrite && (
                      <Button
                        id={'rule-edit-' + r.id}
                        disabled={submission.busy}
                        onClick={(e) => edit(r, e.currentTarget)}
                      >
                        更正记录
                      </Button>
                    )}
                    {!version && view.canWrite && remove && (
                      <Button id={'rule-delete-' + r.id} disabled={submission.busy} onClick={e => {
                        edit(r, e.currentTarget);
                        setDeleting(true);
                      }}>删除记录</Button>
                    )}
                    {!version && view.canWrite && (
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
              {visibleRows.length === 0 && (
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
