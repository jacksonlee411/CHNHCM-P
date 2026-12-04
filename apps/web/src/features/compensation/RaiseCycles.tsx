import { useEffect, useRef, useState } from 'react';
import { Alert, Button, Checkbox, FormControlLabel, MenuItem, Stack, Typography } from '@mui/material';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectTextField, RecordPage, UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useDetailOpener, usePageTitle } from '../../shared/navigation';
import { message, useRead } from '../../shared/useRead';

const listPath = '/compensation/bonus-cycles';
export const raisePath = listPath + '/raises';
const endpoint = '/api/v1/compensation/raise-cycles';
const detail = '/api/v1/compensation/raise-cycles/{id}';
type Session = Models['Principal'];
type Policy = Models['RaisePolicy'];
type Candidate = Models['RaiseCandidate'];
type PoolDraft = { reference: string; measure: string; amount: string };
type PartDraft = { reference: string; reason: string; amount: string };

const blank: Policy = {
  name: '',
  fiscalFrom: '',
  fiscalThrough: '',
  effectiveDate: '',
  openDate: '',
  closeDate: '',
};
const dates = {
  fiscalFrom: '财年起日',
  fiscalThrough: '财年末日',
  effectiveDate: '调薪生效日',
  openDate: '分配开放日',
  closeDate: '分配截止日',
};
const newPool = (): PoolDraft => ({ reference: '', measure: 'FISCAL', amount: '' });
const group = { p: 2, maxWidth: 1150, mx: 'auto', width: '100%', boxSizing: 'border-box' } as const;
const row = { direction: 'row', flexWrap: 'wrap', useFlexGap: true, gap: 2 } as const;
const money = (cents: number) =>
  (cents / 100).toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
function toCents(value: string) {
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(value)) throw Error('请输入最多两位小数的人民币金额');
  const [yuan, fen = ''] = value.split('.');
  return Number(yuan) * 100 + Number(fen.padEnd(2, '0'));
}
function labelMeasure(measure: string) {
  return measure === 'FISCAL' ? '本财年增资' : '年化增资';
}
function Heading({ title }: { title: string }) {
  return (
    <Typography component="h1" className="record-control-name">
      {title}
    </Typography>
  );
}
export function RaiseLinks({ session }: { session: Session }) {
  const cycles = useRead(session.subjectId, () => api.GET(endpoint).then(unwrap), 'fresh');
  return (
    <>
      {cycles.error && <Alert severity="error">{cycles.error}</Alert>}
      {cycles.data?.map((c) => (
        <Link key={c.id} to={raisePath + '/' + c.id}>
          {c.name} · {c.effectiveDate} 生效
        </Link>
      ))}
    </>
  );
}

type Header = { 'X-CSRF-Token': string; 'Idempotency-Key': string };
// Keep only the request number and its digest across reloads. A lost response is
// looked up before sending another command for this cycle or line.
function useRaiseSave(session: Session, resource: string) {
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false);
  const running = useRef(false),
    mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  async function save(body: object, send: (header: Header) => Promise<Models['RaiseReceipt']>) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError('');
    const same = sessionGuard(),
      name = ['raise', session.instanceId, session.subjectId, resource].join('/');
    let sent = false;
    try {
      const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify(body)));
      const signature = Array.from(new Uint8Array(hash), (n) => n.toString(16).padStart(2, '0')).join('');
      const prior = JSON.parse(sessionStorage.getItem(name) || 'null') as {
        key: string;
        signature: string;
      } | null;
      if (prior) {
        try {
          const receipt = unwrap(
            await api.GET('/api/v1/compensation/raise-receipts/{key}', {
              params: { path: { key: prior.key } },
            }),
          );
          if (!same() || !mounted.current) return;
          sessionStorage.removeItem(name);
          if (prior.signature === signature) return receipt;
          throw Error('上一笔已办理，请重新核对工作表');
        } catch (e) {
          if (!(e instanceof ApiError && e.status === 404)) throw e;
        }
        if (prior.signature !== signature) throw Error('上次提交结果待查，请用原输入重试');
      }
      if (!same() || !mounted.current) return;
      const key = prior?.key ?? crypto.randomUUID();
      sessionStorage.setItem(name, JSON.stringify({ key, signature }));
      sent = true;
      const receipt = await send({ 'X-CSRF-Token': session.csrf, 'Idempotency-Key': key });
      if (!same() || !mounted.current) return;
      sessionStorage.removeItem(name);
      return receipt;
    } catch (e) {
      if (same() && mounted.current) {
        setError(message(e));
        if (sent && e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status))
          sessionStorage.removeItem(name);
      }
    } finally {
      running.current = false;
      if (same() && mounted.current) setBusy(false);
    }
  }
  return { save, error, setError, busy };
}
export function RaiseCreate({ session, allowed }: { session: Session; allowed: boolean }) {
  const navigate = useNavigate(),
    done = useRef(false);
  const [policy, setPolicy] = useState(blank),
    [pools, setPools] = useState([newPool()]);
  const [people, setPeople] = useState<Candidate[]>([]),
    [search, setSearch] = useState(''),
    [query, setQuery] = useState<string>();
  const candidates = useRead(
    query !== undefined && policy.effectiveDate ? JSON.stringify([query, policy.effectiveDate]) : undefined,
    () =>
      api
        .GET('/api/v1/compensation/raise-cycles/candidates', {
          params: { query: { effectiveDate: policy.effectiveDate, q: query } },
        })
        .then(unwrap),
    'fresh',
  );
  const cmd = useRaiseSave(session, 'create'),
    title = '建立调薪周期';
  usePageTitle(title);
  const dirty = JSON.stringify([policy, pools, people]) !== JSON.stringify([blank, [newPool()], []]);
  const exit = useDraftExit(
    dirty,
    () => done.current,
    () => {
      setPolicy(blank);
      setPools([newPool()]);
      setPeople([]);
    },
  );
  async function create() {
    try {
      const body = {
        policy,
        assignments: people.map((p) => p.assignmentId),
        pools: pools.map((p) => ({
          reference: p.reference.trim(),
          measure: p.measure,
          fundedCents: toCents(p.amount),
        })),
      };
      const result = await cmd.save(body, (header) =>
        api.POST(endpoint, { params: { header }, body }).then(unwrap),
      );
      if (result) {
        done.current = true;
        navigate(raisePath + '/' + result.cycleId);
      }
    } catch (e) {
      cmd.setError(message(e));
    }
  }
  function updatePool(i: number, field: keyof PoolDraft, value: string) {
    setPools((old) => old.map((p, n) => (n === i ? { ...p, [field]: value } : p)));
  }
  return (
    <RecordPage
      identity={<Heading title={title} />}
      ready
      bodyLabel="建立调薪周期正文"
      actions={
        <>
          {allowed && (
            <Button variant="contained" disabled={cmd.busy} onClick={create}>
              保存并冻结名单
            </Button>
          )}
          <Button onClick={() => navigate(listPath)}>取消</Button>
        </>
      }
    >
      <Stack spacing={2} sx={group}>
        {cmd.error && <Alert severity="error">{cmd.error}</Alert>}
        <ObjectTextField
          label="周期名称"
          value={policy.name}
          onChange={(e) => setPolicy({ ...policy, name: e.target.value })}
        />
        <Stack {...row}>
          {Object.entries(dates).map(([key, label]) => (
            <ObjectTextField
              key={key}
              type="date"
              label={label}
              value={policy[key as keyof Policy]}
              onChange={(e) => {
                setPolicy({ ...policy, [key]: e.target.value });
                if (key === 'effectiveDate') {
                  setPeople([]);
                  setQuery(undefined);
                }
              }}
            />
          ))}
        </Stack>
        <Typography component="h2" variant="h6">
          调薪预算池
        </Typography>
        <Typography>人民币月薪 · 全年 12 个等额月，部分月按日历天数折算，每池四舍五入到分。</Typography>
        {pools.map((p, i) => (
          <Stack key={i} {...row}>
            <ObjectTextField
              label="拨付原号"
              value={p.reference}
              onChange={(e) => updatePool(i, 'reference', e.target.value)}
            />
            <ObjectTextField
              label="拨付额度（元）"
              value={p.amount}
              onChange={(e) => updatePool(i, 'amount', e.target.value)}
            />
            <ObjectTextField
              select
              label="预算口径"
              value={p.measure}
              onChange={(e) => updatePool(i, 'measure', e.target.value)}
            >
              <MenuItem value="FISCAL">本财年增资</MenuItem>
              <MenuItem value="ANNUAL">年化增资</MenuItem>
            </ObjectTextField>
            {pools.length > 1 && (
              <Button onClick={() => setPools(pools.filter((_, n) => n !== i))}>移除此池</Button>
            )}
          </Stack>
        ))}
        <Button sx={{ alignSelf: 'flex-start' }} onClick={() => setPools([...pools, newPool()])}>
          添加预算池
        </Button>
        <Typography component="h2" variant="h6">
          参调任职
        </Typography>
        <Stack {...row}>
          <ObjectTextField
            label="姓名或人员编号"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') setQuery(search);
            }}
          />
          <Button disabled={!policy.effectiveDate} onClick={() => setQuery(search)}>
            查询任职
          </Button>
        </Stack>
        {candidates.error && <Alert severity="error">{candidates.error}</Alert>}
        {candidates.data?.length === 0 && <Typography>未找到生效日可选任职</Typography>}
        {candidates.data?.map((p) => (
          <FormControlLabel
            key={p.assignmentId}
            label={p.name + ' · 雇用记录 ' + p.recordNumber}
            control={
              <Checkbox
                value={p.assignmentId}
                checked={people.some((v) => v.assignmentId === p.assignmentId)}
                onChange={(_, on) =>
                  setPeople((old) =>
                    on ? [...old, p] : old.filter((v) => v.assignmentId !== p.assignmentId),
                  )
                }
              />
            }
          />
        ))}
        {people.length > 0 && (
          <Typography>
            已选任职　{people.map((p) => p.name + '（雇用记录 ' + p.recordNumber + '）').join('、')}
          </Typography>
        )}
      </Stack>
      <UnsavedChangesDialog {...exit.dialog} />
    </RecordPage>
  );
}

export function RaiseSheet({ session }: { session: Session }) {
  const { id = '' } = useParams(),
    navigate = useNavigate();
  const sheet = useRead(id, () => api.GET(detail, { params: { path: { id } } }).then(unwrap));
  const title = sheet.data?.cycle.name || '调薪工作表';
  useDetailOpener(!!sheet.data);
  usePageTitle(title);
  return (
    <RecordPage
      identity={<Heading title={title} />}
      bodyLabel="调薪工作表正文"
      ready={!!sheet.data}
      actions={<Button onClick={() => navigate(listPath)}>返回周期列表</Button>}
    >
      <Stack spacing={2} sx={group}>
        {sheet.error && <Alert severity="error">{sheet.error}</Alert>}
        {sheet.data && (
          <>
            <Typography>
              生效日 {sheet.data.cycle.effectiveDate} · 财年 {sheet.data.cycle.fiscalFrom} 至{' '}
              {sheet.data.cycle.fiscalThrough}
            </Typography>
            <Typography>
              分配期间 {sheet.data.cycle.openDate} 至 {sheet.data.cycle.closeDate}
            </Typography>
            {sheet.data.pools?.map((p) => (
              <Stack key={p.reference}>
                <Typography>
                  {p.reference} · {labelMeasure(p.measure)}
                  {p.fundedCents !== undefined && ' · 拨付 ' + money(p.fundedCents) + ' 元'}
                </Typography>
                {p.availableCents !== undefined && (
                  <Typography>
                    可用 {money(p.availableCents)} 元 · 预占 {money(p.reservedCents!)} 元 · 正式占用{' '}
                    {money(p.committedCents!)} 元
                  </Typography>
                )}
              </Stack>
            ))}
            <RaiseLineEditor session={session} sheet={sheet.data} refresh={sheet.refresh} />
          </>
        )}
      </Stack>
    </RecordPage>
  );
}
function RaiseLineEditor({
  session,
  sheet,
  refresh,
}: {
  session: Session;
  sheet: Models['RaiseWorksheet'];
  refresh: () => void;
}) {
  const [query] = useSearchParams();
  const [selected, setSelected] = useState(query.get('line') ?? ''),
    [parts, setParts] = useState<PartDraft[]>([]);
  const [impact, setImpact] = useState<Models['RaiseImpact']>(),
    [error, setError] = useState('');
  const pending = useRef(0);
  const line = sheet.lines.find((l) => l.id === (selected || sheet.lines[0]?.id));
  const [expected, setExpected] = useState<number>(),
    [confirmVersion, setConfirmVersion] = useState<number>();
  const [notice, setNotice] = useState('');
  const cmd = useRaiseSave(session, sheet.cycle.id + '/' + (line?.id ?? ''));
  const reset = () => {
    setExpected(undefined);
    setConfirmVersion(undefined);
    setNotice('');
    cmd.setError('');
    pending.current++;
    setParts([]);
    setImpact(undefined);
    setError('');
  };
  const exit = useDraftExit(parts.length > 0, () => false, reset);
  const edit = (next: PartDraft[]) => {
    if (expected === undefined) setExpected(line?.allocation.version);
    setConfirmVersion(undefined);
    setNotice('');
    cmd.setError('');
    pending.current++;
    setParts(next);
    setImpact(undefined);
    setError('');
  };
  const add = () =>
    edit([...parts, { reason: '', amount: '', reference: sheet.pools?.[0]?.reference || '' }]);
  function change(i: number, k: keyof PartDraft, value: string) {
    edit(parts.map((p, n) => (n === i ? { ...p, [k]: value } : p)));
  }
  function enteredParts() {
    return parts.map((p) => ({
      reference: p.reference,
      reason: p.reason.trim(),
      monthlyCents: toCents(p.amount),
    }));
  }
  async function apply(action: Models['RaiseAction']['action']) {
    if (!line) return;
    try {
      const body: Models['RaiseAction'] = {
        action,
        lineId: line.id,
        expectedVersion: confirmVersion ?? expected ?? line.allocation.version,
      };
      if (action === 'RESERVE') body.parts = enteredParts();
      const result = await cmd.save(body, (header) =>
        api.POST(detail, { params: { path: { id: sheet.cycle.id }, header }, body }).then(unwrap),
      );
      if (result) {
        reset();
        setNotice({ RESERVE: '已保存预占', RELEASE: '已释放预占', CONFIRM: '调薪已确认' }[action]);
      }
      refresh();
    } catch (e) {
      setError(message(e));
    }
  }
  async function preview() {
    if (!line) return;
    const own = ++pending.current,
      same = sessionGuard();
    try {
      const body = { lineId: line.id, parts: enteredParts() };
      const result = unwrap(
        await api.POST('/api/v1/compensation/raise-cycles/{id}/preview', {
          params: { path: { id: sheet.cycle.id }, header: { 'X-CSRF-Token': session.csrf } },
          body,
        }),
      );
      if (same() && pending.current === own) {
        setImpact(result);
        setError('');
      }
    } catch (e) {
      if (same() && pending.current === own) setError(message(e));
    }
  }
  if (!line) return <Typography>没有可查看的参调任职</Typography>;
  return (
    <Stack spacing={2}>
      <ObjectTextField
        select
        label="参调任职"
        value={line.id}
        onChange={(e) => {
          const id = e.target.value;
          exit.request(() => {
            reset();
            setSelected(id);
          });
        }}
      >
        {sheet.lines.map((l) => (
          <MenuItem key={l.id} value={l.id}>
            {l.name} · 雇用记录 {l.recordNumber}
          </MenuItem>
        ))}
      </ObjectTextField>
      {line.basis.issue ? (
        <Alert severity="warning">{line.basis.issue}</Alert>
      ) : (
        <>
          <Typography>原基本月薪 {money(line.basis.monthlyCents)} 元</Typography>
          {line.allocation.state !== 'DRAFT' && (
            <Stack spacing={1}>
              <Typography>
                {{ RESERVED: '已预占', RELEASED: '已释放', CONFIRMED: '已确认' }[line.allocation.state]}
              </Typography>
              {line.allocation.impact && (
                <Typography>
                  核对月薪 {money(line.allocation.impact.newMonthlyCents)} 元 · 本财年{' '}
                  {money(line.allocation.impact.fiscalCents)} 元 · 年化{' '}
                  {money(line.allocation.impact.annualCents)} 元
                </Typography>
              )}
              {line.allocation.parts?.map((p, i) => (
                <Typography key={i}>
                  {p.reason} · {p.reference} · 月增 {money(p.monthlyCents)} 元
                </Typography>
              ))}
              {line.canReadOriginal && line.allocation.awardId && (
                <Link
                  id={'raise-award-' + line.id}
                  state={{ raiseSource: sheet.cycle.id, raiseLine: line.id }}
                  to={
                    '/personnel/employees/' +
                    line.personId +
                    '/assignments/' +
                    line.assignmentId +
                    '?' +
                    new URLSearchParams({
                      tab: 'pay',
                      award: line.allocation.awardId,
                      awardRevision: line.allocation.revision!,
                    })
                  }
                >
                  查看调薪核定
                </Link>
              )}
            </Stack>
          )}
          {parts.map((p, i) => (
            <Stack key={i} {...row}>
              <ObjectTextField
                label="增资原因"
                value={p.reason}
                onChange={(e) => change(i, 'reason', e.target.value)}
              />
              <ObjectTextField
                label="月增额（元）"
                value={p.amount}
                onChange={(e) => change(i, 'amount', e.target.value)}
              />
              <ObjectTextField
                select
                label="拨付来源"
                value={p.reference}
                onChange={(e) => change(i, 'reference', e.target.value)}
              >
                {sheet.pools?.map((p) => (
                  <MenuItem key={p.reference} value={p.reference}>
                    {p.reference} · {labelMeasure(p.measure)}
                  </MenuItem>
                ))}
              </ObjectTextField>
              <Button onClick={() => edit(parts.filter((_, n) => n !== i))}>移除此项</Button>
            </Stack>
          ))}
          <Stack {...row}>
            {line.allocation.state !== 'CONFIRMED' &&
              (line.allocation.state !== 'RESERVED' || parts.length > 0) &&
              confirmVersion === undefined && <Button onClick={add}>添加增资项</Button>}
            {line.allocation.state === 'RESERVED' && parts.length === 0 && (
              <>
                {sheet.actions.includes('allocate') && confirmVersion === undefined && (
                  <>
                    <Button
                      onClick={() =>
                        edit(
                          (line.allocation.parts ?? []).map((p) => ({
                            reason: p.reason,
                            reference: p.reference,
                            amount: (p.monthlyCents / 100).toFixed(2),
                          })),
                        )
                      }
                    >
                      调整预占
                    </Button>
                    <Button disabled={cmd.busy} onClick={() => apply('RELEASE')}>
                      释放预占
                    </Button>
                  </>
                )}
                {line.canConfirm && sheet.actions.includes('confirm') &&
                  (confirmVersion === undefined ? (
                    <Button onClick={() => setConfirmVersion(line.allocation.version)}>办理调薪</Button>
                  ) : (
                    <>
                      <Button variant="contained" disabled={cmd.busy} onClick={() => apply('CONFIRM')}>
                        确认调薪
                      </Button>
                      <Button onClick={() => setConfirmVersion(undefined)}>返回工作表</Button>
                    </>
                  ))}
              </>
            )}
            {parts.length > 0 &&
              line.allocation.state !== 'CONFIRMED' &&
              sheet.actions.includes('allocate') && (
                <Button disabled={cmd.busy} onClick={() => apply('RESERVE')}>
                  保存预占
                </Button>
              )}
            {parts.length > 0 && (
              <>
                <Button variant="contained" onClick={preview}>
                  试算增资
                </Button>
                <Button onClick={() => exit.request(reset)}>取消草稿</Button>
              </>
            )}
          </Stack>
        </>
      )}
      {(error || cmd.error) && <Alert severity="error">{error || cmd.error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {impact && (
        <Stack spacing={1} role="status">
          <Typography>调后月薪 {money(impact.newMonthlyCents)} 元</Typography>
          <Typography>本财年增资 {money(impact.fiscalCents)} 元</Typography>
          <Typography>年化增资 {money(impact.annualCents)} 元</Typography>
        </Stack>
      )}
      <UnsavedChangesDialog {...exit.dialog} />
    </Stack>
  );
}
