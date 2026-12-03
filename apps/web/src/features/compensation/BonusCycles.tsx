import { useEffect, useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, ApiError, unwrap, sessionGuard, type Models } from '@chnhcm/api-client';
import { ObjectTextField, RecordPage, UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';
import { listPlans, planOnDate } from './plans';

export const bonusPath = '/compensation/bonus-cycles';
export const bonusTitle = '调薪与奖金周期';
export function bonusRosterPath(grant: { cycleId: string; lineId: string; rosterVersion: number }) {
  const query = new URLSearchParams({ line: grant.lineId, version: String(grant.rosterVersion) });
  return bonusPath + '/' + grant.cycleId + '?' + query;
}
const endpoint = '/api/v1/compensation/bonus-cycles';
const detail = '/api/v1/compensation/bonus-cycles/{id}';
type Session = Models['Principal'];
type Command = Models['BonusCommand'];
type Basis = Models['BonusBasis'];
type Policy = Models['BonusPolicy'];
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
  async function save(input: Command) {
    if (active.current) return;
    active.current = true;
    setBusy(true);
    setError('');
    const current = sessionGuard();
    const name = [
      'bonus-pending',
      session.instanceId,
      session.subjectId,
      id,
      input.lineId || input.action,
    ].join('/');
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
  return { error, setError, busy, save };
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
  creating = false,
  canManage,
}: {
  session: Session;
  creating?: boolean;
  canManage: boolean;
}) {
  const navigate = useNavigate();
  const [draft, setDraft] = useState(blank),
    [cap, setCap] = useState(''),
    [search, setSearch] = useState(''),
    [page, setPage] = useState(1);
  const cycles = useRead(
    !creating ? session.subjectId : undefined,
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
  const dirty = JSON.stringify(draft) !== JSON.stringify(blank) || cap !== '';
  const exit = useDraftExit(
    creating && dirty,
    () => done.current,
    () => {
      setDraft(blank);
      setCap('');
    },
  );
  const title = creating ? '建立年度奖金周期' : bonusTitle;
  usePageTitle(title);
  async function create() {
    try {
      const result = await cmd.save({ action: 'CREATE', policy: { ...draft, capCents: cents(cap) } });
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
      ready={creating || !!cycles.data}
      actions={
        creating ? (
          <>
            <Button variant="contained" disabled={cmd.busy || !canManage} onClick={create}>
              保存并建册
            </Button>
            <Button onClick={() => navigate(bonusPath)}>取消</Button>
          </>
        ) : (
          canManage && (
            <Button variant="contained" component={Link} to={bonusPath + '/new'}>
              建立年度奖金周期
            </Button>
          )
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
            {cycles.data?.map((c) => (
              <Link key={c.id} to={bonusPath + '/' + c.id}>
                {c.name} · {c.periodFrom} 至 {c.periodThrough}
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
            <Typography>按人建册。考核年内每个自然月末的合格任职计一个服务月，同月多岗计一次。</Typography>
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
          {p.status === 'ELIGIBLE' ? '符合资格' : p.status === 'INELIGIBLE' ? '排除' : '待核'}{' '}
          {p.matchedGroups?.join('、')} {p.assignmentId === basis.assignmentId && '· 发薪任职'}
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
  const [mode, setMode] = useState(''),
    [payer, setPayer] = useState(''),
    [coef, setCoef] = useState(''),
    [ref, setRef] = useState(''),
    [amount, setAmount] = useState(''),
    [reason, setReason] = useState(''),
    [preview, setPreview] = useState<Basis>();
  const [dirty, setDirty] = useState(false);
  const cmd = useBonusSave(session, id, view.invalidate);
  const sequence = useRef(0);
  const cancel = () => {
    sequence.current++;
    setMode('');
    setPreview(undefined);
    setDirty(false);
  };
  const exit = useDraftExit(dirty, () => false, cancel);
  const title = sheet?.cycle.name || '年度奖金工作表';
  usePageTitle(title);
  useEffect(() => {
    if (view.status === 403 || view.status === 404 || (sheet && selected && !line)) {
      cancel();
      setAmount('');
      setPayer('');
      setCoef('');
      setReason('');
      setRef('');
    }
  }, [view.status, sheet, selected, line]);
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
    setMode(action);
    setPayer(line?.basis.assignmentId || '');
    setCoef(line?.basis.coefficient || '');
    setRef(action === 'FUND' ? '' : line?.basis.performanceRef || '');
    setAmount(
      action === 'RESERVE' && line
        ? ((line.state === 'RESERVED' ? line.amountCents : line.basis.suggestedCents) / 100).toFixed(2)
        : '',
    );
    setReason(line?.reason || '');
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
    const input: Command =
      action === 'FUND'
        ? { action }
        : {
            action,
            lineId: line?.id,
            expectedRoster: line?.rosterVersion,
            expectedAllocation: line?.allocationVersion,
          };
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
      if (action === 'RESERVE' || action === 'FUND') input.amountCents = cents(amount);
      if (action === 'FUND') input.reference = ref;
      if (action === 'RESERVE') input.reason = reason;
      if (await cmd.save(input)) cancel();
    } catch (e) {
      cmd.setError(message(e));
    }
  }
  const acts = sheet?.actions || [];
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
          {location.state?.payrollSource ? (location.state.returnLabel || '返回工资试算') : '返回周期列表'}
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
            {acts.includes('budget') && !mode && <Button onClick={() => edit('FUND')}>登记拨付额度</Button>}
            {mode === 'FUND' && (
              <>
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
                <Button disabled={cmd.busy} onClick={() => submit('FUND')}>
                  保存拨付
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
                {l.name} ·{' '}
                {l.state === 'GRANTED'
                  ? '已授予'
                  : l.state === 'RESERVED'
                    ? '已预占'
                    : l.basis.issue || '待分配'}
              </Button>
            ))}
            {original && (
              <>
                {history.error && <Alert severity="error">{history.error}</Alert>}
                {history.data && (
                  <>
                    <Typography component="h2">原授予采用的名单第 {params.get('version')} 版</Typography>
                    {line?.grantId && line.rosterVersion === Number(params.get('version')) && (
                      <Typography>授予金额 {money(line.amountCents)} 元 · 授予原号 {line.grantId}</Typography>
                    )}
                    {history.data[Number(params.get('version')) - 1] ? (
                      <BasisDetails basis={history.data[Number(params.get('version')) - 1]} />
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
                <BasisDetails basis={line.basis} />
                {line.state !== 'DRAFT' && (
                  <Typography>
                    分配金额 {money(line.amountCents)} 元　{line.reason}
                  </Typography>
                )}
                {line.grantId && <Typography>授予原号　{line.grantId}</Typography>}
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
                {!mode && line.state !== 'GRANTED' && (
                  <Stack direction="row" flexWrap="wrap">
                    {acts.includes('manage') && <Button onClick={() => edit('FREEZE')}>核对名单变化</Button>}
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
                {mode === 'FREEZE' && (
                  <>
                    <ObjectTextField
                      select
                      id="bonus-payer"
                      slotProps={{ select: { SelectDisplayProps: { 'aria-labelledby': 'bonus-payer-label' } } }}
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
                {mode === 'RESERVE' && (
                  <>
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
