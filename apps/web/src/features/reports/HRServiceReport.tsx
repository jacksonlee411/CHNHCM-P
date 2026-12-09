import { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Link as MuiLink,
  MenuItem,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { DateField, recordedTime } from '@chnhcm/ui';
import { sessionGuard, type Models } from '@chnhcm/api-client';
import {
  downloadReport,
  exportReport,
  publishReport,
  queryMembers,
  queryReport,
  readMember,
  readMembers,
  readRequest,
  readSnapshot,
  reportEntry,
  reportPath,
  reportTitle,
  type Filter,
  type Member,
} from './hrServiceApi';

const scopeNames: Record<Filter['scope'], string> = {
  all: '全部获权范围',
  direct: '仅上层本级',
  subtree: '上层及子范围',
  child: '指定子范围',
  unregistered: '未登记',
};
const originNames: Record<Member['sourceKind'], string> = {
  employment: '工作关系',
  assignment: '任职例外',
  unregistered: '未登记',
};
type Session = Models['Principal'];
type Summary = Models['HRReportSummary'];
const fieldRow = {
  display: 'flex',
  flexWrap: 'wrap',
  gap: 2,
  alignItems: 'center',
} as const;

function SummaryView({ value }: { value: Summary }) {
  return (
    <Stack spacing={1} aria-label="报告汇总">
      <Typography variant="h6">报告汇总</Typography>
      <Typography>
        <strong>
          {value.assignments} 份任职，{value.people} 人
        </strong>
      </Typography>
      {value.groups.map((g) => (
        <Typography
          key={(g.areaId || 'none') + '/' + (g.subareaId || 'direct')}
        >
          {g.areaName || '未登记'}
          {g.subareaName ? ' / ' + g.subareaName : g.areaId ? '（本级）' : ''}　
          {g.assignments} 份任职，{g.people} 人
        </Typography>
      ))}
    </Stack>
  );
}

function MemberView({ rows, snapshot }: { rows: Member[]; snapshot?: string }) {
  return (
    <Stack spacing={1} aria-label="获权任职名单">
      <Typography variant="h6">任职名单</Typography>
      {rows.length === 0 && <Typography>没有匹配的任职。</Typography>}
      {rows.map((m) => (
        <Paper
          variant="outlined"
          key={m.assignmentId}
          sx={{ p: 2, overflowWrap: 'anywhere' }}
        >
          <Typography component="h3" variant="subtitle1">
            {m.personName || m.personId}
            {m.personNumber ? ' · ' + m.personNumber : ''}
          </Typography>
          <Typography>
            {m.areaName || '未登记'}
            {m.subareaName ? ' / ' + m.subareaName : ''} ·{' '}
            {originNames[m.sourceKind]}
            {m.buCode ? ' · 业务管理单元 ' + m.buCode : ''}
          </Typography>
          <Typography>
            任期{' '}
            {snapshot ? (
              <MuiLink
                component={Link}
                to={
                  reportPath +
                  '/snapshots/' +
                  snapshot +
                  '/members/' +
                  m.assignmentId
                }
              >
                {m.assignmentId}
              </MuiLink>
            ) : (
              m.assignmentId
            )}
          </Typography>
          <details>
            <summary>查看来源依据</summary>
            <dl>
              {Object.entries({
                工作关系: m.employmentId,
                任职采用版本: m.termSourceVersion,
                创设动作: m.foundingActionId,
                创设修订: m.foundingRevision,
                归属版本: m.sourceVersion,
                归属记录: m.recordId,
                归属修订: m.revision,
                上层目录版本: m.areaSource,
                上层记录: m.areaRecord,
                上层修订: m.areaRevision,
                子范围版本: m.subareaSource,
                子范围记录: m.subareaRecord,
                子范围修订: m.subareaRevision,
              })
                .filter(([, v]) => v)
                .map(([name, value]) => (
                  <div key={name}>
                    <dt>{name}</dt>
                    <dd>{value}</dd>
                  </div>
                ))}
            </dl>
          </details>
        </Paper>
      ))}
    </Stack>
  );
}

function useReportWork() {
  const generation = useRef(0);
  const [busy, setBusy] = useState(false),
    [error, setError] = useState('');
  const invalidate = () => {
    generation.current++;
    setBusy(false);
    setError('');
  };
  useEffect(
    () => () => {
      generation.current++;
    },
    [],
  );
  async function act<T>(
    work: () => Promise<T>,
    accept: (value: T) => void,
    onError?: () => void,
  ) {
    const own = ++generation.current,
      same = sessionGuard();
    setBusy(true);
    setError('');
    try {
      const value = await work();
      if (own === generation.current && same()) accept(value);
    } catch (e) {
      if (own === generation.current && same()) {
        onError?.();
        setError(e instanceof Error ? e.message : '读取失败，请重试');
      }
    } finally {
      if (own === generation.current && same()) setBusy(false);
    }
  }
  return { busy, error, invalidate, act };
}

function OriginalLookup({
  canPublish,
  canDownload,
  defaultRequest,
}: {
  canPublish: boolean;
  canDownload: boolean;
  defaultRequest: string;
}) {
  const navigate = useNavigate(),
    w = useReportWork();
  const [kind, setKind] = useState('snapshot'),
    [id, setID] = useState('');
  return (
    <Box
      component="form"
      sx={fieldRow}
      onSubmit={(e) => {
        e.preventDefault();
        const key = id.trim();
        if (kind === 'request') {
          void w.act(
            () => readRequest(key),
            (r) => navigate(reportPath + '/snapshots/' + r.snapshotId),
          );
        } else
          navigate(
            reportPath +
              (kind === 'file' ? '/exports/' : '/snapshots/') +
              encodeURIComponent(key),
          );
      }}
    >
      <TextField
        select
        label="查回方式"
        value={kind}
        onChange={(e) => {
          setKind(e.target.value);
          setID(e.target.value === 'request' ? defaultRequest : '');
        }}
      >
        <MenuItem value="snapshot">快照号</MenuItem>
        {canPublish && <MenuItem value="request">发布请求号</MenuItem>}
        {canDownload && <MenuItem value="file">导出号</MenuItem>}
      </TextField>
      <TextField
        label={
          kind === 'file'
            ? '导出号'
            : kind === 'request'
              ? '发布请求号'
              : '快照号'
        }
        required
        value={id}
        onChange={(e) => setID(e.target.value)}
        sx={{ minWidth: 200, flex: '1 1 260px' }}
      />
      <Button type="submit" disabled={w.busy}>
        查回原件
      </Button>
      {w.error && <Alert severity="error">{w.error}</Alert>}
    </Box>
  );
}

export function HRServiceReport({ session }: { session: Session }) {
  const location = useLocation(),
    navigate = useNavigate(),
    w = useReportWork();
  const previous = location.state?.reportFilter as Filter | undefined;
  const [q, setQ] = useState<Filter>(
    previous ?? { reportDay: '', mode: 'daily', scope: 'all' },
  );
  const [entry, setEntry] = useState<Models['HRReportEntry']>(),
    [entryError, setEntryError] = useState('');
  const [summary, setSummary] = useState<Summary>(),
    [rows, setRows] = useState<Member[]>(),
    [receipt, setReceipt] = useState<Models['HRReportReceipt']>();
  const [refresh, setRefresh] = useState(0);
  const pendingKey =
    'hr-report-publication/' + session.instanceId + '/' + session.subjectId;
  const pending = useRef<{ filter: string; key: string } | undefined>(
    undefined,
  );
  useEffect(() => {
    if (q.reportDay && !/^\d{4}-\d{2}-\d{2}$/.test(q.reportDay)) {
      setEntry(undefined);
      return;
    }
    let live = true;
    setEntry(undefined);
    setEntryError('');
    void reportEntry(q.reportDay || undefined)
      .then((v) => {
        if (live) {
          setEntry(v);
          if (!q.reportDay)
            setQ((old) => ({ ...old, reportDay: v.businessDay }));
        }
      })
      .catch((e) => {
        if (live) setEntryError(e.message);
      });
    return () => {
      live = false;
    };
  }, [q.reportDay, refresh]);
  useEffect(() => {
    document.title = reportTitle + ' · CHNHCM';
  }, []);
  const rights = entry?.[q.mode],
    canAny =
      entry &&
      [entry.daily, entry.bydate].some((mode) =>
        Object.values(mode).some(Boolean),
      );
  const clear = () => {
    setSummary(undefined);
    setRows(undefined);
    setReceipt(undefined);
  };
  function edit(patch: Partial<Filter>) {
    w.invalidate();
    clear();
    setQ((v) => ({ ...v, ...patch }));
  }
  const reportFilter: Filter = {
    ...q,
    area: ['direct', 'subtree', 'child'].includes(q.scope) ? q.area : undefined,
    subarea: q.scope === 'child' ? q.subarea : undefined,
  };
  const snapshot = (id: string) =>
    navigate(reportPath + '/snapshots/' + id, { state: { reportFilter } });
  function publish() {
    clear();
    const filter = JSON.stringify(reportFilter);
    if (pending.current?.filter !== filter)
      pending.current = { filter, key: crypto.randomUUID() };
    const key = pending.current.key;
    sessionStorage.setItem(pendingKey, key);
    void w.act(
      () => publishReport(reportFilter, session.csrf, key),
      (r) => {
        setReceipt(r);
        pending.current = undefined;
      },
      clear,
    );
  }
  return (
    <Stack
      spacing={2}
      sx={{ maxWidth: 1120, mx: 'auto', px: { xs: 1, md: 3 }, py: 2 }}
    >
      <Typography variant="h4" component="h1">
        {reportTitle}
      </Typography>
      {entryError && (
        <Alert
          severity="error"
          action={
            <Button onClick={() => setRefresh((v) => v + 1)}>重试</Button>
          }
        >
          {entryError}
        </Alert>
      )}
      {entry && !canAny ? (
        <Alert severity="info">当前职责未获授报告用途。</Alert>
      ) : (
        <Paper variant="outlined" sx={{ p: 2 }}>
          <Stack
            component="form"
            spacing={2}
            onSubmit={(e) => {
              e.preventDefault();
              clear();
              if (rights?.summary)
                void w.act(
                  () => queryReport(reportFilter, session.csrf),
                  setSummary,
                  clear,
                );
            }}
          >
            <Box sx={fieldRow}>
              <DateField
                required
                label="报告日期"
                value={q.reportDay}
                onChange={(e) => edit({ reportDay: e.target.value })}
              />
              <TextField
                label="统计方式"
                select
                value={q.mode}
                onChange={(e) =>
                  edit({ mode: e.target.value as Filter['mode'] })
                }
              >
                <MenuItem value="daily">按今日可见任职</MenuItem>
                <MenuItem value="bydate">按报告日服务范围</MenuItem>
              </TextField>
              <TextField
                label="人员编号或姓名"
                value={q.person ?? ''}
                onChange={(e) => edit({ person: e.target.value })}
              />
              <TextField
                label="任职业务管理单元编码"
                value={q.bu ?? ''}
                onChange={(e) => edit({ bu: e.target.value })}
              />
            </Box>
            <Box sx={fieldRow}>
              <TextField
                label="服务归属"
                select
                value={q.scope}
                onChange={(e) =>
                  edit({ scope: e.target.value as Filter['scope'] })
                }
              >
                {Object.entries(scopeNames).map(([k, v]) => (
                  <MenuItem key={k} value={k}>
                    {v}
                  </MenuItem>
                ))}
              </TextField>
              {['direct', 'subtree', 'child'].includes(q.scope) && (
                <TextField
                  required
                  label="上层范围名称或原号"
                  value={q.area ?? ''}
                  onChange={(e) => edit({ area: e.target.value })}
                />
              )}
              {q.scope === 'child' && (
                <TextField
                  required
                  label="子范围名称或原号"
                  value={q.subarea ?? ''}
                  onChange={(e) => edit({ subarea: e.target.value })}
                />
              )}
            </Box>
            <Box sx={fieldRow}>
              {rights?.summary && (
                <Button type="submit" variant="contained" disabled={w.busy}>
                  查询汇总
                </Button>
              )}
              {rights?.detail && (
                <Button
                  disabled={w.busy}
                  onClick={() => {
                    clear();
                    void w.act(
                      () => queryMembers(reportFilter, session.csrf),
                      (v) => setRows(v.rows),
                      clear,
                    );
                  }}
                >
                  查看任职名单
                </Button>
              )}
              {rights?.publish && (
                <Button disabled={w.busy} onClick={publish}>
                  发布快照
                </Button>
              )}
            </Box>
          </Stack>
        </Paper>
      )}
      {w.error && <Alert severity="error">{w.error}</Alert>}
      {summary && <SummaryView value={summary} />}{' '}
      {rows && <MemberView rows={rows} />}
      {receipt && (
        <Alert severity="success" sx={{ overflowWrap: 'anywhere' }}>
          快照已发布。请求号 {receipt.requestId}，快照号 {receipt.snapshotId}。
          {rights?.original && (
            <Button onClick={() => snapshot(receipt.snapshotId)}>
              打开快照
            </Button>
          )}
        </Alert>
      )}
      {canAny && (
        <OriginalLookup
          canPublish={!!(entry?.daily.publish || entry?.bydate.publish)}
          canDownload={!!(entry?.daily.download || entry?.bydate.download)}
          defaultRequest={sessionStorage.getItem(pendingKey) ?? ''}
        />
      )}
    </Stack>
  );
}

export function SavedHRReport({
  session,
  file = false,
}: {
  session: Session;
  file?: boolean;
}) {
  const { id = '', assignmentId } = useParams(),
    location = useLocation(),
    navigate = useNavigate(),
    w = useReportWork();
  const [saved, setSaved] = useState<Models['HRReportSnapshot']>(),
    [members, setMembers] = useState<Member[]>();
  const [permission, setPermission] = useState<Models['HRReportEntry']>(),
    [purpose, setPurpose] = useState(''),
    [exported, setExported] = useState<Models['HRReportExport']>();
  const exportKey = useRef<{ purpose: string; key: string } | undefined>(
    undefined,
  );
  const [version, setVersion] = useState(0);
  const clean = () => {
    setSaved(undefined);
    setMembers(undefined);
    setExported(undefined);
  };
  useEffect(() => {
    document.title =
      (file ? '下载报告' : assignmentId ? '报告任职原件' : '报告快照') +
      ' · CHNHCM';
    clean();
    setPermission(undefined);
    void w.act(
      async () => {
        const entry = await reportEntry();
        if (file) return { entry };
        if (assignmentId) {
          const member = await readMember(id, assignmentId);
          return { entry, member };
        }
        // An export-only role can operate on a known original without reading its contents.
        if (![entry.daily, entry.bydate].some((a) => a.original && a.summary))
          return { entry };
        const value = await readSnapshot(id);
        return { entry: await reportEntry(value.filter.reportDay), value };
      },
      (result) => {
        setPermission(result.entry);
        if (result.value) setSaved(result.value);
        if (result.member) setMembers([result.member]);
      },
      clean,
    );
    return () => w.invalidate();
  }, [id, assignmentId, file, version]);
  const modes = permission
    ? saved
      ? [permission[saved.filter.mode]]
      : [permission.daily, permission.bydate]
    : [];
  const any = (action: keyof Models['HRReportActions']) =>
    modes.some((right) => right[action]);
  const back = () =>
    assignmentId
      ? navigate(reportPath + '/snapshots/' + id, { state: location.state })
      : navigate(reportPath, { state: location.state });
  const generate = () => {
    if (exportKey.current?.purpose !== purpose)
      exportKey.current = { purpose, key: crypto.randomUUID() };
    const key = exportKey.current.key;
    void w.act(
      () => exportReport(id, purpose, session.csrf, key),
      (result) => {
        setExported(result);
        exportKey.current = undefined;
      },
      clean,
    );
  };
  function download(id: string) {
    void w.act(
      () => downloadReport(id),
      (blob) => {
        const url = URL.createObjectURL(blob),
          link = document.createElement('a');
        link.href = url;
        link.download = 'HR服务归属.csv';
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      },
      clean,
    );
  }
  return (
    <Stack
      spacing={2}
      sx={{
        maxWidth: 1050,
        mx: 'auto',
        px: { xs: 1, md: 3 },
        py: 2,
        overflowWrap: 'anywhere',
      }}
    >
      <Typography variant="h4" component="h1">
        {file ? '下载报告' : assignmentId ? '报告任职原件' : '报告快照'}
      </Typography>
      <Box>
        <Button onClick={back}>
          {assignmentId ? '返回报告快照' : '返回报告查询'}
        </Button>
      </Box>
      {w.error && (
        <Alert
          severity="error"
          action={
            <Button onClick={() => setVersion((n) => n + 1)}>重试</Button>
          }
        >
          {w.error}
        </Alert>
      )}
      {file ? (
        <>
          <Typography>导出号 {id}</Typography>
          {any('download') ? (
            <Box>
              <Button
                variant="contained"
                disabled={w.busy}
                onClick={() => download(id)}
              >
                下载 CSV
              </Button>
            </Box>
          ) : (
            permission && (
              <Alert severity="info">当前职责不允许下载报告。</Alert>
            )
          )}
        </>
      ) : (
        <>
          <Typography>快照号 {id}</Typography>
          {saved && (
            <>
              <Typography>
                报告日期 {saved.filter.reportDay} ·{' '}
                {saved.filter.mode === 'daily'
                  ? '按今日可见任职'
                  : '按报告日服务范围'}{' '}
                · {scopeNames[saved.filter.scope]} {saved.filter.area}{' '}
                {saved.filter.subarea}
              </Typography>
              {saved.filter.person && (
                <Typography>人员 {saved.filter.person}</Typography>
              )}
              {saved.filter.bu && (
                <Typography>任职业务管理单元 {saved.filter.bu}</Typography>
              )}
              <Typography>
                发布时间 {recordedTime(saved.recordedAt)}（北京时间）
              </Typography>
              <Typography>发布请求号 {saved.requestId}</Typography>
              <SummaryView value={saved} />
            </>
          )}
          {!assignmentId && any('original') && any('detail') && (
            <Box>
              <Button
                disabled={w.busy}
                onClick={() =>
                  void w.act(
                    () => readMembers(id),
                    (v) => setMembers(v.rows),
                    clean,
                  )
                }
              >
                查看快照名单
              </Button>
            </Box>
          )}
          {members && (
            <MemberView
              rows={members}
              snapshot={assignmentId ? undefined : id}
            />
          )}
          {!assignmentId && any('export') && (
            <Box
              component="form"
              sx={fieldRow}
              onSubmit={(e) => {
                e.preventDefault();
                generate();
              }}
            >
              <TextField
                required
                label="导出用途"
                value={purpose}
                onChange={(e) => {
                  setPurpose(e.target.value);
                  setExported(undefined);
                }}
              />
              <Button type="submit" disabled={w.busy}>
                生成导出文件
              </Button>
            </Box>
          )}
          {exported && (
            <Alert severity="success">
              导出号 {exported.exportId}。
              {any('download') && (
                <MuiLink
                  component={Link}
                  to={reportPath + '/exports/' + exported.exportId}
                >
                  打开下载
                </MuiLink>
              )}
            </Alert>
          )}
          {permission &&
            !saved &&
            !members &&
            !any('export') &&
            !(any('original') && any('detail')) && (
              <Alert severity="info">当前职责不允许回看这份报告。</Alert>
            )}
        </>
      )}
    </Stack>
  );
}
