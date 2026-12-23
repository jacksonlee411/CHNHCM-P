import { BonusStatementButton } from '../payroll/BonusStatementButton';
import { RaiseLinks, raisePath } from './RaiseCycles';
import { useEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, ApiError, unwrap, sessionGuard, type Models } from '@chnhcm/api-client';
import { ObjectTextField, RecordPage, UnsavedChangesDialog, recordedTime } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { listPlans, planOnDate } from './plans';

export const bonusPath = '/compensation/bonus-cycles';
export const bonusTitle = '调薪与奖金周期';
export function bonusRosterPath(grant: {
  cycleId: string;
  lineId: string;
  rosterVersion: number;
  revisionId?: string;
}) {
  const query = new URLSearchParams({ line: grant.lineId, version: String(grant.rosterVersion) });
  if (grant.revisionId) query.set('grantRevision', grant.revisionId);
  return bonusPath + '/' + grant.cycleId + '?' + query;
}
const endpoint = '/api/v1/compensation/bonus-cycles';
const detail = '/api/v1/compensation/bonus-cycles/{id}';
type Session = Models['Principal'];
type Command = Models['BonusCommand'];
type Basis = Models['BonusBasis'];
type Policy = Models['BonusPolicy'];
function lineVersion(line: Models['BonusLine']) {
  return { lineId: line.id, expectedRoster: line.rosterVersion, expectedAllocation: line.allocationVersion };
}
function isFundingAction(action: string) {
  return ['FUND', 'TRANSFER', 'RETURN'].includes(action);
}
const money = (v: number) =>
  (v / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
function cents(text: string) {
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(text)) throw Error('请输入最多两位小数的人民币金额');
  const [yuan, fen = ''] = text.split('.');
  return Number(yuan) * 100 + Number(fen.padEnd(2, '0'));
}
function useBonusSave(session: Session, id: string, refresh: () => void) {
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false);
  const active = useRef(false);
  const prefix = ['bonus-pending', session.instanceId, session.subjectId, id, ''].join('/');
  function hasPending(lineId: string) {
    try {
      return sessionStorage.getItem(prefix + lineId) !== null;
    } catch {
      return false;
    }
  }
  async function checkLine(lineId: string) {
    if (active.current) return;
    const current = sessionGuard();
    active.current = true;
    setBusy(true);
    try {
      const saved = sessionStorage.getItem(prefix + lineId);
      if (!saved) return;
      const { key } = JSON.parse(saved) as { key: string };
      unwrap(await api.GET('/api/v1/compensation/bonus-receipts/{key}', { params: { path: { key } } }));
      if (current()) {
        sessionStorage.removeItem(prefix + lineId);
        setError('');
        refresh();
      }
    } catch (e) {
      if (current()) setError(e instanceof ApiError && e.status === 404 ? '原申请尚无可查回执，请按原输入重试' : message(e));
    } finally {
      active.current = false;
      if (current()) setBusy(false);
    }
  }
  async function save(input: Command) {
    if (active.current) return;
    active.current = true;
    setBusy(true);
    setError('');
    const current = sessionGuard();
    const name = prefix + (input.lineId || input.action);
    let sent = false;
    try {
      const raw = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify(input)));
      const signature = Array.from(new Uint8Array(raw), (n) => n.toString(16).padStart(2, '0')).join('');
      const saved = sessionStorage.getItem(name);
      const prior = saved ? (JSON.parse(saved) as { key: string; signature: string }) : undefined;
      if (prior) {
        try {
          const result = unwrap(
            await api.GET('/api/v1/compensation/bonus-receipts/{key}', {
              params: { path: { key: prior.key } },
            }),
          );
          if (!current()) return;
          sessionStorage.removeItem(name);
          refresh();
          if (prior.signature === signature) return result;
          setError('上一笔已办理，请核对最新结果后提交本次修改');
          return;
        } catch (e) {
          if (!(e instanceof ApiError && e.status === 404)) throw e;
          if (prior.signature !== signature) {
            setError('上一笔尚无可查回执，请按原输入重试');
            return;
          }
        }
      }
      if (!current()) return;
      const key = prior?.key || crypto.randomUUID(),
        header = { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': key };
      sessionStorage.setItem(name, JSON.stringify({ key, signature }));
      sent = true;
      const result = unwrap(
        id
          ? await api.POST(detail, { params: { path: { id }, header }, body: input })
          : await api.POST(endpoint, { params: { header }, body: input }),
      );
      if (!current()) return;
      sessionStorage.removeItem(name);
      refresh();
      return result;
    } catch (e) {
      if (current()) {
        setError(message(e));
        if (sent && e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status)) {
          sessionStorage.removeItem(name);
          refresh();
        }
      }
    } finally {
      active.current = false;
      if (current()) setBusy(false);
    }
  }
  return { error, setError, busy, save, hasPending, checkLine };
}
const dateLabels = {
  periodFrom: '考核起日',
  periodThrough: '考核末日',
  censusDate: '任职资料取数日',
  qualificationDate: '资格判定日',
  targetDate: '目标取值日',
  effectiveDate: '授予生效日',
  openDate: '分配开放日',
  closeDate: '分配截止日',
};
const blank: Policy = {
  name: '',
  planId: '',
  componentId: '',
  periodFrom: '',
  periodThrough: '',
  censusDate: '',
  qualificationDate: '',
  targetDate: '',
  effectiveDate: '',
  openDate: '',
  closeDate: '',
  capCents: 0,
  synthetic: false,
};
const group = { p: 2, maxWidth: 1150, mx: 'auto', width: '100%', boxSizing: 'border-box' } as const;
export function BonusList({
  session,
  creating = false, canRead = true, canRaise = false, canCreateRaise = false,
  canManage,
}: {
  session: Session;
  creating?: boolean; canRead?: boolean; canRaise?: boolean; canCreateRaise?: boolean;
  canManage: boolean;
}) {
  const navigate = useNavigate();
  const [draft, setDraft] = useState(blank),
    [cap, setCap] = useState(''),
    [personLimit, setPersonLimit] = useState(''),
    [search, setSearch] = useState(''),
    [page, setPage] = useState(1);
  const cycles = useRead(
    !creating && canRead ? session.subjectId : undefined,
    () => api.GET(endpoint).then(unwrap),
    'fresh',
  );
  const plans = useRead(
    creating ? search + '/' + page : undefined,
    () => listPlans({ q: search, page, pageSize: 20 }),
    'fresh',
  );
  const plan = useRead(
    creating && draft.targetDate && draft.planId ? draft.planId + '/' + draft.targetDate : undefined,
    () => planOnDate(draft.planId, draft.targetDate),
    'fresh',
  );
  const cmd = useBonusSave(session, '', cycles.invalidate);
  const done = useRef(false);
  const dirty = JSON.stringify(draft) !== JSON.stringify(blank) || cap !== '' || personLimit !== '';
  const exit = useDraftExit(
    creating && dirty,
    () => done.current,
    () => {
      setDraft(blank);
      setCap('');
      setPersonLimit('');
    },
  );
  const title = creating ? '建立年度奖金周期' : bonusTitle;
  usePageTitle(title);
  async function create() {
    try {
      const result = await cmd.save({
        action: 'CREATE',
        policy: {
          ...draft,
          capCents: cents(cap),
          personLimitCents:
            draft.participation === 'ASSIGNMENT' && personLimit ? cents(personLimit) : undefined,
        },
      });
      if (result) {
        done.current = true;
        navigate(bonusPath + '/' + result.cycleId);
      }
    } catch (e) {
      cmd.setError(message(e));
    }
  }
  const update = (field: keyof Policy, value: string | boolean) =>
    setDraft((d) => ({
      ...d,
      [field]: value,
      ...(['planId', 'targetDate'].includes(field) ? { componentId: '' } : {}),
    }));
  return (
    <RecordPage
      identity={
        <Typography component="h1" className="record-control-name">
          {title}
        </Typography>
      }
      bodyLabel={title + '正文'}
      ready={creating || !!cycles.data || canRaise}
      actions={
        creating ? (
          <>
            <Button variant="contained" disabled={cmd.busy || !canManage} onClick={create}>
              保存并建册
            </Button>
            <Button onClick={() => navigate(bonusPath)}>取消</Button>
          </>
        ) : (
          <>
          {canCreateRaise && <Button variant="contained" component={Link} to={raisePath+'/new'}>建立调薪周期</Button>}
          {canManage && (
            <Button variant="contained" component={Link} to={bonusPath + '/new'}>
              建立年度奖金周期
            </Button>
          )}</>
        )
      }
    >
      <Stack spacing={2} sx={group}>
        {[cmd.error, cycles.error, plans.error, plan.error].filter(Boolean).map((x) => (
          <Alert severity="error" key={x}>
            {x}
          </Alert>
        ))}
        {!creating ? (
          <>
            {canRaise && <RaiseLinks session={session}/>}
            {cycles.data?.map((c) => (
              <Link key={c.id} to={bonusPath + '/' + c.id}>
                {c.name} · {c.periodFrom} 至 {c.periodThrough}{c.closedAt && ' · 已关闭'}
              </Link>
            ))}
            {cycles.data?.length === 0 && <Typography>尚无年度奖金周期</Typography>}
          </>
        ) : (
          <>
            <ObjectTextField
              label="周期名称"
              value={draft.name}
              onChange={(e) => update('name', e.target.value)}
            />
            <Stack direction="row" flexWrap="wrap" useFlexGap gap={2}>
              {Object.entries(dateLabels).map(([k, v]) => (
                <ObjectTextField
                  key={k}
                  label={v}
                  type="date"
                  value={String(draft[k as keyof Policy])}
                  onChange={(e) => update(k as keyof Policy, e.target.value)}
                />
              ))}
            </Stack>
            <ObjectTextField
              label="查找薪酬计划"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(1);
              }}
            />
            <ObjectTextField
              select
              id="bonus-plan"
              slotProps={{ select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-plan-label' } } }}
              label="薪酬计划"
              value={draft.planId}
              onChange={(e) => update('planId', e.target.value)}
            >
              {(plans.data?.items || []).map((p) => (
                <MenuItem key={p.id} value={p.id}>
                  {p.record.name} · {p.code}
                </MenuItem>
              ))}
            </ObjectTextField>
            {(plans.data?.total || 0) > 20 && (
              <Stack direction="row">
                <Button disabled={page <= 1} onClick={() => setPage(page - 1)}>
                  上一页
                </Button>
                <Button disabled={20 * page >= (plans.data?.total || 0)} onClick={() => setPage(page + 1)}>
                  下一页
                </Button>
              </Stack>
            )}
            <ObjectTextField
              select
              id="bonus-component"
              slotProps={{ select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-component-label' } } }}
              label="年度奖金组成"
              value={draft.componentId}
              onChange={(e) => update('componentId', e.target.value)}
            >
              {(plan.data?.record.components || [])
                .filter(
                  (p) =>
                    ['BONUS', 'PERFORMANCE'].includes(p.nature) &&
                    p.method === 'PERCENT' &&
                    p.frequency === 'YEAR',
                )
                .map((p) => (
                  <MenuItem key={p.id} value={p.id}>
                    {p.name} · {p.percent}%
                  </MenuItem>
                ))}
            </ObjectTextField>
            <ObjectTextField label="个人封顶（元）" value={cap} onChange={(e) => setCap(e.target.value)} />
            <ObjectTextField
              select
              id="bonus-performance"
              slotProps={{ select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-performance-label' } } }}
              label="绩效来源"
              value={draft.synthetic ? 'synthetic' : 'confirmed'}
              onChange={(e) => update('synthetic', e.target.value === 'synthetic')}
            >
              <MenuItem value="confirmed">已确认绩效</MenuItem>
              <MenuItem value="synthetic">合成制度测试样本</MenuItem>
            </ObjectTextField>
            <ObjectTextField
              select
              id="bonus-choice-participation"
              slotProps={{
                select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-choice-participation-label' } },
              }}
              label="参与口径"
              value={draft.participation || 'PERSON'}
              onChange={(e) => update('participation', e.target.value)}
            >
              <MenuItem value="PERSON">按人</MenuItem>
              <MenuItem value="ASSIGNMENT">按任职</MenuItem>
            </ObjectTextField>
            {draft.participation === 'ASSIGNMENT' && (
              <ObjectTextField
                label="跨任职总上限（元）"
                value={personLimit}
                onChange={(e) => setPersonLimit(e.target.value)}
              />
            )}
            <ObjectTextField
              select
              id="bonus-choice-budget-level"
              slotProps={{
                select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-choice-budget-level-label' } },
              }}
              label="预算分配层级"
              value={draft.departmentPools ? 'department' : 'cycle'}
              onChange={(e) => update('departmentPools', e.target.value === 'department')}
            >
              <MenuItem value="cycle">周期额度</MenuItem>
              <MenuItem value="department">周期及部门额度</MenuItem>
            </ObjectTextField>
          </>
        )}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} />
    </RecordPage>
  );
}
function BasisDetails({ basis }: { basis: Basis }) {
  return (
    <Stack spacing={0.5}>
      {basis.posts.map((p) => (
        <Typography key={p.assignmentId}>
          雇用记录 {p.recordNumber} ·{' '}
          {p.status === 'ELIGIBLE' ? '符合资格' : p.status === 'EXCLUDED' ? '排除' : '待核'}{' '}
          {p.matchedGroups?.join('、')} {p.assignmentId === basis.assignmentId && '· 名单所选发薪任职'}
        </Typography>
      ))}
      {basis.base && (
        <Typography>
          已核年基薪 {basis.base} 元 × {basis.percent}% × {basis.coefficient || '待补绩效'} ×{' '}
          {basis.serviceMonths}/{basis.totalMonths}
        </Typography>
      )}
      {basis.performanceRef && <Typography>合成绩效依据　{basis.performanceRef}</Typography>}
      {basis.issue ? (
        <Typography>{basis.issue}</Typography>
      ) : (
        <Typography>
          折算额 {money(basis.uncappedCents)} 元　封顶建议 {money(basis.suggestedCents)} 元
        </Typography>
      )}
      <details>
        <summary>查看原采用</summary>
        <Typography sx={{ overflowWrap: 'anywhere' }}>
          资格制度 {basis.planRevision} · 资格规则 {basis.scopeVersion} · 目标制度 {basis.targetRevision} ·
          个人核定 {basis.baseRevision || '待补'}
        </Typography>
        {basis.posts.map((p) => (
          <Typography key={p.assignmentId}>
            雇用记录 {p.recordNumber} · 资格原件 {p.qualificationSource} · 取数原件 {p.censusSource}
          </Typography>
        ))}
        {basis.service?.map((m) => (
          <Typography key={m.day}>
            {m.day} 服务月 · {m.sourceVersion}
          </Typography>
        ))}
        {basis.hrServiceSources?.map(({ purpose, day, recordNumber, fact }) => (
          <Typography key={[purpose, day, fact.assignmentId].join('/')} sx={{ overflowWrap: 'anywhere' }}>
            雇用记录 {recordNumber} · {day} {purpose === 'qualification' ? '资格日' : '服务月末'} ·
            {' '}{[fact.areaName, fact.subareaName].filter(Boolean).join(' / ') || '归属未登记'}
            {fact.revision && ' · 归属修订 ' + fact.revision}
          </Typography>
        ))}
      </details>
    </Stack>
  );
}
export function BonusSheet({ session }: { session: Session }) {
  const id = useParams().id || '',
    [params, setParams] = useSearchParams(),
    selected = params.get('line') || '',
    navigate = useNavigate(),
    location = useLocation();
  const passive = useRef(false);
  const view = useRead(
      session.subjectId + id,
      () => {
        const background = passive.current;
        passive.current = false;
        return api.GET(detail, { params: { path: { id }, query: { passive: background } } }).then(unwrap);
      },
      'retain',
    ),
    sheet = view.data;
  const line = sheet?.lines.find((l) => l.id === selected);
  const original = params.has('version');
  const history = useRead(
    line ? line.id + '/' + line.rosterVersion : undefined,
    () =>
      api
        .GET('/api/v1/compensation/bonus-cycles/{id}/lines/{line}/history', {
          params: { path: { id, line: selected } },
        })
        .then(unwrap),
    'retain',
  );
  const [editor, setEditor] = useState<{ action: string; line?: ReturnType<typeof lineVersion> }>(),
    [payer, setPayer] = useState(''),
    [pool, setPool] = useState(''),
    [coef, setCoef] = useState(''),
    [ref, setRef] = useState(''),
    [amount, setAmount] = useState(''),
    [reason, setReason] = useState(''),
    [preview, setPreview] = useState<Basis>();
  const [dirty, setDirty] = useState(false);
  const mode = editor?.action ?? '';
  const cmd = useBonusSave(session, id, view.invalidate);
  const sequence = useRef(0);
  const cancel = () => {
    sequence.current++;
    setEditor(undefined);
    setPreview(undefined);
    setDirty(false);
  };
  const exit = useDraftExit(dirty, () => false, cancel);
  const title = sheet?.cycle.name || '年度奖金工作表';
  usePageTitle(title);
  useEffect(() => {
    if (view.status === 403 || view.status === 404 || (sheet && selected && !line) ||
        (editor?.line && editor.line.lineId !== selected)) {
      cancel();
      setAmount('');
      setPayer('');
      setCoef('');
      setReason('');
      setRef('');
    }
  }, [view.status, sheet, selected, line, editor]);
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        passive.current = true;
        view.refresh();
        if (selected) history.refresh();
      }
    }, 10000);
    return () => window.clearInterval(timer);
  }, [view.refresh, history.refresh, selected]);
  const edit = (action: string) => {
    setEditor({ action, line: line && !isFundingAction(action) ? lineVersion(line) : undefined });
    setPayer(
      line?.currentGrant?.assignmentId || line?.participantAssignment || line?.basis.assignmentId || '',
    );
    setPool(
      ['TRANSFER', 'RETURN'].includes(action)
        ? sheet?.pools?.[0]?.departmentId || ''
        : line?.departmentPool || '',
    );
    setCoef(line?.basis.coefficient || '');
    setRef(isFundingAction(action) ? '' : line?.basis.performanceRef || '');
    setAmount(
      action === 'CORRECT' && line
        ? (line.amountCents / 100).toFixed(2)
        : action === 'RESERVE' && line
          ? ((line.state === 'RESERVED' ? line.amountCents : line.basis.suggestedCents) / 100).toFixed(2)
          : '',
    );
    setReason(['CORRECT', 'WITHDRAW', 'EXIT'].includes(action) ? '' : line?.reason || '');
    setPreview(undefined);
    setDirty(false);
    cmd.setError('');
  };
  const change = (fn: (s: string) => void, value: string) => {
    sequence.current++;
    fn(value);
    setPreview(undefined);
    setDirty(true);
  };
  async function submit(action: string) {
    const input: Command = action === 'CLOSE' || isFundingAction(action)
      ? { action }
      : { action, ...(editor?.line ?? (line && lineVersion(line))) };
    try {
      if (action === 'PREVIEW' || action === 'FREEZE') {
        Object.assign(input, {
          ...(action === 'FREEZE' ? { preview } : {}),
          personId: line?.personId,
          assignmentId: payer,
          coefficient: coef,
          performanceRef: ref,
        });
        if (action === 'PREVIEW') {
          const current = ++sequence.current;
          const guard = sessionGuard();
          const res = unwrap(
            await api.POST('/api/v1/compensation/bonus-cycles/{id}/preview', {
              params: { path: { id }, header: { 'X-CSRF-Token': session.csrf } },
              body: input,
            }),
          );
          if (guard() && sequence.current === current) setPreview(res);
          return;
        }
      }
      if (['RESERVE', 'FUND', 'TRANSFER', 'RETURN', 'CORRECT'].includes(action))
        input.amountCents = cents(amount);
      if (isFundingAction(action)) input.reference = ref;
      if (['TRANSFER', 'RETURN', 'RESERVE'].includes(action)) input.departmentPool = pool;
      if (['RESERVE', 'CORRECT', 'WITHDRAW', 'EXIT'].includes(action)) input.reason = reason;
      if (action === 'CORRECT') input.assignmentId = payer;
      if (await cmd.save(input)) cancel();
    } catch (e) {
      cmd.setError(message(e));
    }
  }
  const acts = sheet?.actions || [];
  const open = !sheet?.cycle.closedAt;
  const pendingLines = sheet?.lines.some(l => cmd.hasPending(l.id));
  const grantRevisions = params.getAll('grantRevision');
  const grantRevision = grantRevisions[0];
  const rosterVersion = Number(params.get('version'));
  const originalBasis = history.data?.[rosterVersion - 1];
  const originalGrant =
    line?.currentGrant?.revisionId === grantRevision
      ? line?.currentGrant
      : line?.changes?.find(({ grant }) => grant.revisionId === grantRevision)?.grant;
  const versionChanged =
    editor?.line && line && editor.line.lineId === line.id &&
    (editor.line.expectedRoster !== line.rosterVersion || editor.line.expectedAllocation !== line.allocationVersion);
  const canContinue = mode === 'CORRECT' || mode === 'WITHDRAW'
    ? line?.state === 'GRANTED' && line.impact?.status !== 'IN_FLIGHT' && acts.includes('grant')
    : open && !line?.grantId && line?.state !== 'EXITED' &&
      (mode === 'FREEZE' || mode === 'EXIT' ? acts.includes('manage') : acts.includes('allocate') && !line?.basis.issue);
  const poolDepartment = line?.basis.posts.find(
    (p) => p.assignmentId === line.basis.assignmentId,
  )?.departmentId;
  const impactLabels: Record<string, string> = {
    UNCONSUMED: '工资尚未正式采用',
    SEALED: '已封存，尚未付款',
    IN_FLIGHT: '付款在途，请按原请求查明',
    PAID: '工资付款已到账',
  };
  return (
    <RecordPage
      identity={
        <Typography component="h1" className="record-control-name">
          {title}
        </Typography>
      }
      actions={null}
      bodyLabel="奖金工作表正文"
      ready={!!sheet}
      navigation={
        <Button onClick={() => (location.state?.payrollSource ? navigate(-1) : navigate(bonusPath))}>
          {location.state?.payrollSource ? location.state.returnLabel || '返回工资试算' : '返回周期列表'}
        </Button>
      }
    >
      <Stack spacing={2} sx={group}>
        {(view.error || cmd.error) && <Alert severity="error">{view.error || cmd.error}</Alert>}
        {sheet && (
          <>
            <Typography>
              {sheet.cycle.periodFrom} 至 {sheet.cycle.periodThrough} · 资格日 {sheet.cycle.qualificationDate}{' '}
              · 目标取值日 {sheet.cycle.targetDate} · 授予日 {sheet.cycle.effectiveDate}
            </Typography>
            {sheet.availableCents !== undefined && (
              <Typography>可用预算 {money(sheet.availableCents)} 元</Typography>
            )}
            {sheet.cycle.closedAt && <Typography>周期已关闭 · {recordedTime(sheet.cycle.closedAt)}</Typography>}
            {open && !original && !mode && acts.includes('manage') && (
              <Button disabled={cmd.busy || pendingLines} onClick={() => submit('CLOSE')}>关闭周期</Button>
            )}
            {open && !original && acts.includes('budget') && !mode && <Button onClick={() => edit('FUND')}>登记拨付额度</Button>}
            {sheet.pools?.map((p) => (
              <Typography key={p.departmentId}>
                部门 {p.name || p.departmentId} · 可用 {money(p.availableCents)} 元
              </Typography>
            ))}
            {open && !original && acts.includes('budget') && sheet.cycle.departmentPools && !!sheet.pools?.length && !mode && (
              <Stack direction="row">
                <Button onClick={() => edit('TRANSFER')}>拨给部门</Button>
                <Button onClick={() => edit('RETURN')}>收回部门余款</Button>
              </Stack>
            )}
            {open && isFundingAction(mode) && (
              <>
                {mode !== 'FUND' && (
                  <ObjectTextField
                    select
                    id="bonus-choice-department"
                    slotProps={{
                      select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-choice-department-label' } },
                    }}
                    label="部门预算池"
                    value={pool}
                    onChange={(e) => change(setPool, e.target.value)}
                  >
                    {sheet.pools?.map((p) => (
                      <MenuItem key={p.departmentId} value={p.departmentId}>
                        {p.name || p.departmentId}
                      </MenuItem>
                    ))}
                  </ObjectTextField>
                )}
                <ObjectTextField
                  label="拨付原号"
                  value={ref}
                  onChange={(e) => change(setRef, e.target.value)}
                />
                <ObjectTextField
                  label="本次拨付（元）"
                  value={amount}
                  onChange={(e) => change(setAmount, e.target.value)}
                />
                <Button disabled={cmd.busy} onClick={() => submit(mode)}>
                  {mode === 'RETURN' ? '保存退拨' : '保存拨付'}
                </Button>
              </>
            )}
            {sheet.lines.length === 0 && <Typography>本周期没有可查看的名单行</Typography>}
            {sheet.lines.map((l) => (
              <Button
                key={l.id}
                aria-pressed={l.id === selected}
                onClick={() =>
                  exit.request(() => {
                    cancel();
                    setParams({ line: l.id });
                  })
                }
              >
                {l.name}
                {l.participantAssignment &&
                  ' · 雇用记录 ' +
                    l.basis.posts.find((p) => p.assignmentId === l.participantAssignment)?.recordNumber}{' '}
                ·{' '}
                {l.state === 'GRANTED'
                  ? '已授予'
                  : l.state === 'RESERVED'
                    ? '已预占'
                    : l.state === 'WITHDRAWN'
                      ? '已撤回'
                      : l.state === 'EXITED' ? '已退出' : l.basis.issue || '待分配'}
                {!cmd.busy && cmd.hasPending(l.id) && ' · 办理结果待查明'}
              </Button>
            ))}
            {original && (
              <>
                {history.error && <Alert severity="error">{history.error}</Alert>}
                {history.data && (
                  <>
                    <Typography component="h2">原授予采用的名单第 {params.get('version')} 版</Typography>
                    {originalGrant && originalGrant.rosterVersion === rosterVersion && grantRevisions.length <= 1 ? (
                      <Typography>
                        授予金额 {money(originalGrant.amountCents)} 元 · 授予原号 {originalGrant.grantId}
                        {' · '}本版授予承接任职：雇用记录 {originalGrant.recordNumber}
                      </Typography>
                    ) : (
                      grantRevisions.length > 0 && <Typography>所选授予修订不可用</Typography>
                    )}
                    {originalBasis ? (
                      <BasisDetails basis={originalBasis} />
                    ) : (
                      <Typography>所选名单版本不可用</Typography>
                    )}
                  </>
                )}
              </>
            )}
            {line && !original && (
              <>
                <Typography component="h2">
                  {line.name} · 名单第 {line.rosterVersion} 版
                </Typography>
                {open && line.closeIssue && acts.includes('manage') && <Typography>结案待办 · {line.closeIssue}</Typography>}
                {!cmd.busy && cmd.hasPending(line.id) && (
                  <Button onClick={() => cmd.checkLine(line.id)}>按原号查明本行结果</Button>
                )}
                <BasisDetails basis={line.basis} />
                {line.state === 'EXITED' && <Typography>退出依据　{line.reason}</Typography>}
                {line.state !== 'DRAFT' && line.state !== 'EXITED' && (
                  <Typography>
                    分配金额 {money(line.amountCents)} 元　{line.reason}
                  </Typography>
                )}
                {line.currentGrant && (
                  <Typography>
                    授予原号　{line.currentGrant.grantId} · 本版授予承接任职：雇用记录 {line.currentGrant.recordNumber}
                  </Typography>
                )}
                {history.data && history.data.length > 1 && (
                  <details>
                    <summary>历版名单</summary>
                    {history.data.map((b, i) => (
                      <section key={i}>
                        <h3>名单第 {i + 1} 版</h3>
                        <BasisDetails basis={b} />
                      </section>
                    ))}
                  </details>
                )}
                {line.impact && (
                  <Typography>
                    {impactLabels[line.impact.status]}
                  </Typography>
                )}
                {line.changes && (
                  <details>
                    <summary>授予修订记录</summary>
                    {line.changes.map(({ grant, reason, recordedAt }) => (
                      <p key={grant.revisionId || grant.grantId}>
                        第 {grant.version || 1} 版 ·{' '}
                        {grant.withdrawn ? '已撤回' : money(grant.amountCents) + ' 元'} · 雇用记录{' '}
                        {grant.recordNumber} · {reason} · {recordedTime(recordedAt)}
                      </p>
                    ))}
                  </details>
                )}
                {versionChanged && (
                  <Alert
                    severity="warning"
                    action={canContinue && (
                      <Button
                        disabled={cmd.busy}
                        onClick={() => {
                          sequence.current++;
                          setPreview(undefined);
                          setEditor({ action: mode, line: lineVersion(line) });
                          cmd.setError('');
                        }}
                      >
                        核对后沿用草稿
                      </Button>
                    )}
                  >
                    {canContinue ? '本行已更新，请核对当前记录与草稿。' : '本行状态已改变，请退出编辑查看当前记录。'}
                  </Alert>
                )}
                {!mode && line.state === 'GRANTED' && acts.includes('grant') && (
                  <Stack direction="row">
                    <Button disabled={line.impact?.status === 'IN_FLIGHT'} onClick={() => edit('CORRECT')}>
                      更正原授予
                    </Button>
                    <Button disabled={line.impact?.status === 'IN_FLIGHT'} onClick={() => edit('WITHDRAW')}>
                      撤回原授予
                    </Button>
                  </Stack>
                )}
                {open && !mode && !line.grantId && line.state !== 'EXITED' && (
                  <Stack direction="row" flexWrap="wrap">
                    {acts.includes('manage') && <Button onClick={() => edit('FREEZE')}>核对名单变化</Button>}
                    {acts.includes('manage') && (line.state !== 'RESERVED' || acts.includes('allocate')) && (
                      <Button disabled={cmd.busy || cmd.hasPending(line.id)} onClick={() => edit('EXIT')}>登记退出</Button>
                    )}
                    {acts.includes('allocate') && !line.basis.issue && (
                      <Button onClick={() => edit('RESERVE')}>分配奖金</Button>
                    )}
                    {acts.includes('allocate') && line.state === 'RESERVED' && (
                      <Button disabled={cmd.busy} onClick={() => submit('RELEASE')}>
                        释放预占
                      </Button>
                    )}
                    {acts.includes('grant') && line.state === 'RESERVED' && (
                      <Button disabled={cmd.busy} onClick={() => submit('GRANT')}>
                        确认个人授予
                      </Button>
                    )}
                  </Stack>
                )}
                {open && mode === 'FREEZE' && (
                  <>
                    <ObjectTextField
                      select
                      id="bonus-payer"
                      slotProps={{
                        select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-payer-label' } },
                      }}
                      label="发薪任职"
                      value={payer}
                      onChange={(e) => change(setPayer, e.target.value)}
                    >
                      <MenuItem value="">按制度取唯一合格任职</MenuItem>
                      {(preview || line.basis).posts
                        .filter((p) => p.status === 'ELIGIBLE')
                        .map((p) => (
                          <MenuItem key={p.assignmentId} value={p.assignmentId}>
                            雇用记录 {p.recordNumber}
                          </MenuItem>
                        ))}
                    </ObjectTextField>
                    {sheet.cycle.synthetic && (
                      <>
                        <ObjectTextField
                          label="合成绩效系数"
                          value={coef}
                          onChange={(e) => change(setCoef, e.target.value)}
                        />
                        <ObjectTextField
                          label="合成样本来源及版本"
                          value={ref}
                          onChange={(e) => change(setRef, e.target.value)}
                        />
                      </>
                    )}
                    <Button onClick={() => submit('PREVIEW')}>试算新建议</Button>
                    {preview && (
                      <>
                        <Typography component="h3">本次取数</Typography>
                        <BasisDetails basis={preview} />
                        <Button disabled={cmd.busy} onClick={() => submit('FREEZE')}>
                          采用本次名单与建议
                        </Button>
                      </>
                    )}
                  </>
                )}
                {open && mode === 'EXIT' && (
                  <>
                    {line.state === 'RESERVED' && <Typography>退出同时释放本行预占 {money(line.amountCents)} 元</Typography>}
                    <ObjectTextField label="退出依据" value={reason} onChange={(e) => change(setReason, e.target.value)} />
                    <Button disabled={cmd.busy} onClick={() => submit('EXIT')}>保存退出</Button>
                  </>
                )}
                {['CORRECT', 'WITHDRAW'].includes(mode) && (
                  <>
                    {mode === 'CORRECT' && (
                      <>
                        <ObjectTextField
                          label="更正后奖金（元）"
                          value={amount}
                          onChange={(e) => change(setAmount, e.target.value)}
                        />
                        <ObjectTextField
                          select
                          id="bonus-choice-pay-assignment"
                          slotProps={{
                            select: {
                              SelectDisplayProps: { 'aria-labelledby': 'bonus-choice-pay-assignment-label' },
                            },
                          }}
                          label="承接发薪任职"
                          value={payer}
                          onChange={(e) => change(setPayer, e.target.value)}
                        >
                          {line.payAssignments?.map((p) => (
                            <MenuItem key={p.assignmentId} value={p.assignmentId}>
                              雇用记录 {p.recordNumber}
                            </MenuItem>
                          ))}
                        </ObjectTextField>
                      </>
                    )}
                    <ObjectTextField
                      label="撤改依据"
                      value={reason}
                      onChange={(e) => change(setReason, e.target.value)}
                    />
                    {acts.includes('statement') && line.impact && line.impact.status !== 'UNCONSUMED' && (
                      <BonusStatementButton
                        disabled={cmd.busy}
                        read={async () => {
                          const input: Command = { action: mode, ...(editor?.line ?? lineVersion(line)), reason };
                          if (mode === 'CORRECT') {
                            input.assignmentId = payer;
                            input.amountCents = cents(amount);
                          }
                          return unwrap(await api.POST('/api/v1/compensation/bonus-cycles/{id}/statement', {
                            params: { path: { id }, header: { 'X-CSRF-Token': session.csrf } },
                            body: input,
                          }));
                        }}
                      />
                    )}
                    <Button disabled={cmd.busy} onClick={() => submit(mode)}>
                      {mode === 'CORRECT' ? '保存授予更正' : '确认撤回授予'}
                    </Button>
                  </>
                )}
                {open && mode === 'RESERVE' && (
                  <>
                    {sheet.cycle.departmentPools && (
                      <ObjectTextField
                        select
                        id="bonus-choice-pool"
                        slotProps={{
                          select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-choice-pool-label' } },
                        }}
                        label="占用预算池"
                        value={pool}
                        onChange={(e) => change(setPool, e.target.value)}
                      >
                        <MenuItem value="">周期额度</MenuItem>
                        {poolDepartment && (
                          <MenuItem value={poolDepartment}>承接部门 · {poolDepartment}</MenuItem>
                        )}
                      </ObjectTextField>
                    )}
                    <ObjectTextField
                      label="最终分配（元）"
                      value={amount}
                      onChange={(e) => change(setAmount, e.target.value)}
                    />
                    <ObjectTextField
                      label="改额依据"
                      value={reason}
                      onChange={(e) => change(setReason, e.target.value)}
                    />
                    <Button disabled={cmd.busy} onClick={() => submit('RESERVE')}>
                      保存预占
                    </Button>
                  </>
                )}
              </>
            )}
            {mode && <Button onClick={() => exit.request(cancel)}>取消编辑</Button>}
          </>
        )}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} />
    </RecordPage>
  );
}
