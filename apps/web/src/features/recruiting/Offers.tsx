import { personnelReturn } from '../hire/jobLinks';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Alert, Box, Button, MenuItem, Stack, Typography } from '@mui/material';
import DescriptionOutlinedIcon from '@mui/icons-material/DescriptionOutlined';
import { useGridApiRef, type GridColDef, type GridSortModel } from '@mui/x-data-grid';
import {
  Link,
  useLocation,
  useNavigate,
  useParams,
  useSearchParams,
} from 'react-router-dom';
import { api, ApiError, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import {
  DataGridPage,
  ListControl,
  ListPager,
  SearchControl,
  ObjectForm,
  ObjectTextField,
  HistoryNotice,
  ObjectDetailIdentity,
  ObjectDetailSheet,
  ObjectDetailField,
  ObjectDetailSection,
  RecordBackButton,
  RecordPage,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useListReturn, usePageTitle } from '../../shared/navigation';
import { useRead, path as people } from '../personnel/api';
import { Target, type Option } from '../hire/Target';
import { useRuleSubmission } from '../readiness/useRuleSubmission';

import { OfferHireHandoff } from './OfferHireHandoff';

import { issueOfferQuery, offerPath } from './OfferQuery';
import { useListKeyword } from '../../shared/useListKeyword';
const sortModel: GridSortModel = [];
type Frequency = Models['OfferPayQuote']['frequency'];
const frequencies: Record<Frequency, string> = { MONTH: '按月', YEAR: '按年', DAY: '按日', HOUR: '按小时', ONCE: '一次性' };
type Session = Models['Principal'];
type Offer = Models['RecruitingOffer'];
type Change = Models['OfferChange'];
type Operation = Change['operation'];
type Key = 'department' | 'job' | 'employer' | 'position';
const operations: Record<Operation, string> = {
  issue: '发出录用',
  reschedule: '调整录用日期',
  accept: '登记接受',
  decline: '登记放弃',
  reserve: '重新预留',
  release: '释放预留',
};
const statuses: Record<string, string> = {
  issued: '已发出',
  accepted: '已接受',
  declined: '已放弃',
  converted: '已入职',
};
export const offerAccess = (person?: string) =>
  api
    .GET('/api/v1/recruiting/context', { params: { query: { person } } })
    .then(unwrap);
const detailURL = (id: string, params: URLSearchParams) =>
  offerPath + '/' + id + '?' + params.toString();

export function OfferList({ session }: { session: Session }) {
  usePageTitle('招聘录用');
  const [params, setParams] = useSearchParams(),
    apiRef = useGridApiRef();
  const route = useLocation();
  const person = params.get('person') || undefined,
    ref = params.get('ref') ?? undefined;
  const pageNumber = Number(params.get('page')),
    page = Number.isSafeInteger(pageNumber) && pageNumber > 0 ? pageNumber - 1 : 0;
  const sizeParam = Number(params.get('size')),
    size = [20, 50, 100].includes(sizeParam) ? sizeParam : 20;
  const data = useRead(
    JSON.stringify([route.key, person, ref]),
    () => api.GET('/api/v1/recruiting/offers', { params: { query: { person, ref } } }).then(unwrap),
    'fresh',
  );
  const [failure, setFailure] = useState<{ message: string; status?: number; word: string }>();
  const issued = useRef(0);
  useLayoutEffect(() => {
    setFailure(undefined);
    return () => {
      issued.current++;
    };
  }, [route.key]);
  const readDenied = data.status === 401 || data.status === 403;
  const denied = readDenied || failure?.status === 401 || failure?.status === 403;
  const expired = data.status === 404 && ref !== undefined;
  const found = denied ? undefined : data.data;
  const input = useListKeyword(found?.keyword, denied || expired);
  const rows = found?.offers ?? [];
  useLayoutEffect(() => {
    if (denied || expired) issued.current++;
  }, [denied, expired]);
  useLayoutEffect(() => {
    if (readDenied || expired) setFailure(undefined);
  }, [readDenied, expired]);
  const visible = rows.slice(page * size, (page + 1) * size);
  const returned = useListReturn({
    key: JSON.stringify(['offer-list', session.instanceId, session.subjectId, person, ref]),
    ready: !!found,
    apiRef,
    selected: params.get('selected'),
    rows: visible,
    pageOffset: page * size,
  });
  function update(changes: Record<string, string>, word?: string, replace = false) {
    const q = new URLSearchParams(params);
    q.delete('selected');
    for (const [k, v] of Object.entries(changes)) {
      if (v) q.set(k, v);
      else q.delete(k);
    }
    if (q.toString() === params.toString()) {
      data.refresh();
      return;
    }
    input.carry(q, word);
    setParams(q, { replace });
  }
  async function search(word = input.text.trim()) {
    if (denied) return;
    const token = ++issued.current,
      current = sessionGuard();
    try {
      const next = word ? (await issueOfferQuery(session.csrf, word, person)).ref : '';
      if (token !== issued.current || !current()) return;
      setFailure(undefined);
      update({ ref: next, page: '1' }, word);
    } catch (e) {
      if (token !== issued.current || !current()) return;
      const status = e instanceof ApiError ? e.status : undefined;
      setFailure({
        status,
        message: e instanceof Error ? e.message : '录用查询暂时不可用',
        word: status === 403 || status === 401 ? '' : word,
      });
    }
  }
  const lastPage = Math.max(0, Math.ceil(rows.length / size) - 1);
  useLayoutEffect(() => {
    if (found && page > lastPage) update({ page: String(lastPage + 1) }, undefined, true);
  }, [found, page, lastPage]);
  const link = (v: Offer) => {
    const q = new URLSearchParams(params);
    q.set('selected', v.id);
    return (
      <Link data-object-link to={detailURL(v.id, q)} onClick={() => returned.rememberRow(v.id)}>
        {v.number}
      </Link>
    );
  };
  const cols: GridColDef<Offer>[] = [
    {
      field: 'number',
      headerName: '录用编号',
      flex: 1,
      minWidth: 155,
      renderCell: ({ row }) => link(row),
    },
    { field: 'personName', headerName: '候选人', flex: 1, minWidth: 120 },
    { field: 'arrival', headerName: '约定到岗日', width: 132 },
    {
      field: 'status',
      headerName: '录用状态',
      width: 112,
      renderCell: ({ row }) => statuses[row.status],
    },
  ];
  return (
    <div className="standard-page">
      <DataGridPage<Offer>
        apiRef={apiRef}
        scrollerRef={returned.scroller}
        selected={returned.selected}
        label="招聘录用列表"
        loading={!found && !data.error && !denied}
        ready={!!found}
        empty="没有匹配的录用"
        rows={visible}
        rowCount={found ? rows.length : undefined}
        columns={cols.map((c) => ({ ...c, sortable: false }))}
        summaryColumn={{
          field: 'summary',
          headerName: '录用',
          flex: 1,
          sortable: false,
          renderCell: ({ row }) => (
            <Stack>
              {link(row)}
              <small>
                {row.personName} · {row.arrival} · {statuses[row.status]}
              </small>
            </Stack>
          ),
        }}
        sortModel={sortModel}
        onSortModelChange={() => {}}
        paginationModel={{ page, pageSize: size }}
        onPaginationModelChange={(v) =>
          found &&
          page <= lastPage &&
          (v.page !== page || v.pageSize !== size) &&
          update({
            page: String(v.pageSize === size ? v.page + 1 : 1),
            size: String(v.pageSize),
          })
        }
        toolbar={
          <ListControl
            title="招聘录用"
            pager={<ListPager />}
            search={
              !denied && (
                <SearchControl
                  label="录用编号或姓名"
                  value={input.text}
                  onChange={input.edit}
                  onSearch={() => void search()}
                />
              )
            }
          >
            {found && input.text.trim() !== found.keyword && (
              <Typography role="status" variant="body2">
                输入已修改，点击查询后生效。已应用关键词：{found.keyword || '无'}
              </Typography>
            )}
            {found?.canIssue && (
              <Button component={Link} to={person ? detailURL('new', params) : people}>
                {person ? '发出录用' : '选择录用人员'}
              </Button>
            )}
          </ListControl>
        }
        messages={
          (failure || data.error) && (
            <Alert
              severity="error"
              action={
                denied ? (
                  <Button
                    onClick={() => {
                      setFailure(undefined);
                      data.invalidate();
                    }}
                  >
                    重新核对权限
                  </Button>
                ) : expired && !failure ? (
                  <Button
                    onClick={() => {
                      input.edit('');
                      void search('');
                    }}
                  >
                    清除查询条件
                  </Button>
                ) : (
                  <Button onClick={() => (failure ? void search(failure.word) : data.refresh())}>重试</Button>
                )
              }
            >
              {failure?.message || data.error}
            </Alert>
          )
        }
      />
    </div>
  );
}

export function OfferDetail({
  session,
  creating = false,
}: {
  session: Session;
  creating?: boolean;
}) {
  const { id = '' } = useParams(),
    [params,setParams] = useSearchParams(),
    navigate = useNavigate();
  const location = useLocation();
  const person = params.get('person') ?? '',
    header = { 'X-CSRF-Token': session.csrf };
  const revision = params.get('sourceVersion') ?? '';
  function setRevision(version: string) {
    const next = new URLSearchParams(params);
    if (version) next.set('sourceVersion', version);
    else next.delete('sourceVersion');
    if (next.toString() !== params.toString()) setParams(next);
  }
  const [requestedOperation,setOp] = useState<Operation | undefined>(creating ? 'issue' : undefined);
  const [handoffActions, setHandoffActions] = useState<HTMLSpanElement | null>(null);
  const op = revision ? undefined : requestedOperation;
  useEffect(() => {
    if (revision) setOp(undefined);
  }, [revision]);
  const [day, setDay] = useState(''),
    [basis, setBasis] = useState(''),
    [number, setNumber] = useState(''),
    [amount, setAmount] = useState(''),
    [currency, setCurrency] = useState(''),
    [frequency, setFrequency] = useState<Frequency | ''>(''),
    [arrival, setArrival] = useState(''),
    [start, setStart] = useState(''),
    [last, setLast] = useState('');
  const [options, setOptions] = useState<Partial<Record<Key, Option>>>({});
  const [error, setError] = useState(''),
    [message, setMessage] = useState('');
  const saved = useRef(false),
    failure = useRef<HTMLDivElement>(null),
    opener = useRef<HTMLButtonElement | null>(null),
    lastOperation = useRef(''),
    openedOffer = useRef<Pick<Models['RecruitingOffer'], 'version' | 'arrival' | 'reserveFrom' | 'lastDay'>>(undefined);
  const entry = useRead(creating ? person : undefined, () =>
    offerAccess(person),
  );
  const view = useRead(
    !creating ? JSON.stringify([id, revision]) : undefined,
    () =>
      api
        .GET('/api/v1/recruiting/offers/{id}', {
          params: {
            path: { id },
            query: { sourceVersion: revision || undefined },
          },
        })
        .then(unwrap),
  );
  const item = view.data;
  const readMode = (position?: string) =>
    api
      .POST('/api/v1/recruiting/arrangement', {
        params: { header },
        body: { person, arrival: start, lastDay: last || undefined, position },
      })
      .then(unwrap);
  const mode = useRead(
    creating && person && start
      ? JSON.stringify([person, start, last])
      : undefined,
    () => readMode(),
  );
  const m = mode.data;
  const hasQuote = !!(amount || currency || frequency);
  const derived = useRead(
    creating && m?.positionRequired && !m.jobRequired && options.position
      ? JSON.stringify([options.position.id, start, last])
      : undefined,
    () => readMode(options.position?.id),
  );
  const scheduleChanged =
    arrival !== openedOffer.current?.arrival ||
    start !== openedOffer.current?.reserveFrom ||
    last !== (openedOffer.current?.lastDay ?? '');
  const dirty = !!(
    day ||
    basis ||
    (op === 'reschedule'
      ? scheduleChanged
      : creating &&
        (number || amount || currency || frequency || arrival || start || last || Object.keys(options).length))
  );
  const close = () => {
    setOp(undefined);
    setDay('');
    setBasis('');
    setAmount('');
    setCurrency('');
    setFrequency('');
    if (!creating) requestAnimationFrame(() => opener.current?.focus());
  };
  const leave = useDraftExit(!!op && dirty, () => saved.current, close);
  const send = useRuleSubmission<Change, Models['OfferReceipt']>(
    'recruiting-offer-' + (creating ? person : id),
    session,
    {
      send: (body, key) =>
        creating
          ? api
              .POST('/api/v1/recruiting/offers', {
                params: { header: { ...header, 'Idempotency-Key': key } },
                body,
              })
              .then(unwrap)
          : api
              .POST('/api/v1/recruiting/offers/{id}/changes', {
                params: {
                  path: { id },
                  header: { ...header, 'Idempotency-Key': key },
                },
                body,
              })
              .then(unwrap),
      resolve: (sub) =>
        api
          .POST('/api/v1/recruiting/submissions/{sub}/resolve', {
            params: { path: { sub }, header },
            body: {},
          })
          .then(unwrap),
      finished: (r) => {
        if (r.outcome !== 'accepted' || !r.id) {
          setError('原提交未办理。');
          return;
        }
        saved.current = true;
        close();
        setRevision('');
        setError('');
        setMessage('已保存录用办理。');
        if (creating) navigate(detailURL(r.id, params), { replace: true });
        else view.refresh();
      },
      failed: (e) => {
        setError(e instanceof Error ? e.message : '保存失败');
        view.refresh();
      },
    },
  );
  const beginSubmission = send.start;
  useEffect(() => {
    if (creating) beginSubmission();
  }, [creating, beginSubmission]);
  useEffect(() => {
    if (error) failure.current?.focus();
  }, [error]);
  const deniedDraft = !!op && !creating && ([401,403,404].includes(view.status ?? 0) || !!item && !item.actions?.includes(op));
  useEffect(() => {
    if (!deniedDraft) return;
    setOp(undefined);
    setDay(''); setBasis(''); setArrival(''); setStart(''); setLast('');
    openedOffer.current=undefined;
    setError('已重新核对权限和录用状态，当前不可办理。');
  },[deniedDraft]);
  const staleDraft=!!op && !creating && !!item && openedOffer.current?.version !== item.version;
  const title = creating ? '发出录用' : (item?.number ?? '招聘录用');
  usePageTitle(title);
  const backParams = new URLSearchParams(params);
  backParams.delete('sourceVersion');
  const fromPersonnel = personnelReturn(backParams.get('returnTo'));
  backParams.delete('returnTo');
  const back = fromPersonnel ?? offerPath + '?' + backParams.toString();
  const fromAward = fromPersonnel && new URL(fromPersonnel, window.location.origin).searchParams.has('awardRevision');
  const ready =
    !!op && !deniedDraft &&
    !!day &&
    !!basis.trim() &&
    (op !== 'reschedule' || (!!arrival && !!start && scheduleChanged)) &&
    (!creating ||
      (entry.data?.canIssue &&
        !!number.trim() &&
        (!hasQuote || (!!amount && !!currency && !!frequency)) &&
        !!arrival &&
        !!start &&
        !!options.employer &&
        !!m &&
        (!m.jobRequired || (!!options.department && !!options.job)) &&
        (!m.positionRequired ||
          (!!options.position &&
            (m.jobRequired || !!derived.data?.department)))));
  const input: Models['HireInput'] = {
    person,
    arrival: start,
    lastDay: last || undefined,
    employer: options.employer?.id ?? '',
    department: m?.jobRequired ? options.department?.id : undefined,
    job: m?.jobRequired ? options.job?.id : undefined,
  };
  function choose(kind: Key) {
    return (
      <Target
        recruiting
        key={kind}
        kind={kind}
        draft={input}
        session={session}
        choice={options[kind]}
        onChange={(v) => setOptions((old) => ({ ...old, [kind]: v }))}
      />
    );
  }
  function beginOperation(action: Operation, trigger: HTMLButtonElement) {
    if (!item) return;
    openedOffer.current = item;
    lastOperation.current = action;
    opener.current = trigger;
    saved.current = false;
    setOp(action);
    if (action === 'reschedule') {
      setArrival(item.arrival);
      setStart(item.reserveFrom);
      setLast(item.lastDay ?? '');
    }
    setDay('');
    setBasis('');
    setError('');
    setMessage('');
    send.start();
  }
  function submit() {
    if (!ready || !op || send.busy || staleDraft) return;
    void send.submit({
      operation: op,
      businessDate: day,
      basis,
      expected: creating ? undefined : openedOffer.current?.version,
      dates:
        op === 'reschedule'
          ? { arrival, reserveFrom: start, lastDay: last || undefined }
          : undefined,
      terms: creating
        ? {
            number,
            person,
            employer: input.employer,
            department: input.department,
            job: input.job,
            position: m?.positionRequired ? options.position?.id : undefined,
            arrival,
            reserveFrom: start,
            lastDay: last || undefined,
            quote: frequency ? { amount, currency, frequency } : undefined,
          }
        : undefined,
    });
  }
  return (
    <RecordPage
      bodyLabel="录用详情"
      identity={
          <>
            <RecordBackButton component={Link} to={back}
              label={fromAward ? '返回核定原件' : fromPersonnel ? (fromPersonnel.startsWith('/personnel/actions/') ? '返回办理明细' : '返回任职') : undefined}
              onClick={fromAward && location.state?.fromAward ? event => {
                if (event.button || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
                event.preventDefault();
                navigate(-1);
              } : undefined} />
            招聘录用
          </>
        }
      notices={revision && item && <HistoryNotice onReturn={() => setRevision('')} label="返回当前录用" />}
      actions={op ? (
        !deniedDraft && (!creating || entry.data?.canIssue) && (
          <>
            <Button type="submit" form="offer-record-form" variant="contained" disabled={!ready || send.busy || staleDraft}>
              保存
            </Button>
            <Button onClick={() => leave.request(() => creating ? navigate(back) : close())}>取消</Button>
          </>
        )
      ) : !revision && item && (
        <>
          {item.actions?.map(action => (
            <Button
              key={action}
              ref={node => { if (action === lastOperation.current) opener.current = node; }}
              onClick={event => beginOperation(action as Operation, event.currentTarget)}
            >
              {operations[action as Operation]}
            </Button>
          ))}
          <span ref={setHandoffActions} style={{ display: 'contents' }} />
        </>
      )}
    >
        <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<DescriptionOutlinedIcon />} title={title} />}>
          {(error ||
            view.error ||
            entry.error ||
            mode.error ||
            derived.error) && (
            <Alert tabIndex={-1} ref={failure} severity="error" action={view.error && <>
              <Button onClick={view.refresh}>重试</Button>
              {revision && <Button onClick={() => setRevision('')}>返回当前录用</Button>}
            </>}>
              {error ||
                view.error ||
                entry.error ||
                mode.error ||
                derived.error}
            </Alert>
          )}
          {message && <Alert severity="success">{message}</Alert>}
          {send.pending.map((ref) => (
            <Button
              key={ref.submissionId}
              onClick={() => void send.recover(ref)}
            >
              查回原提交
            </Button>
          ))}
          {send.storageError && (
            <Alert severity="error">
              无法保存提交号，请恢复浏览器存储后办理。
            </Alert>
          )}
          {item && (
            <ObjectForm>
              <ObjectDetailField label="候选人">
                {item.personName}
              </ObjectDetailField>
              <ObjectDetailField label="用人单位">
                {item.employerName}
              </ObjectDetailField>
              <ObjectDetailField label="约定到岗日">
                {item.arrival}
              </ObjectDetailField>
              <ObjectDetailField label="录用状态">
                {statuses[item.status]}
              </ObjectDetailField>
              {item.canReadQuote && <ObjectDetailField label="录用报价">
                {item.quote ? [item.quote.amount, item.quote.currency, frequencies[item.quote.frequency]].join(' · ') : '未记录结构化报价'}
              </ObjectDetailField>}
              {item.basis && <ObjectDetailField label="办理依据">{item.basis}</ObjectDetailField>}
              <ObjectDetailField label="登记时间">
                <time dateTime={item.recordedAt}>
                  {recordedTime(item.recordedAt)}
                </time>
              </ObjectDetailField>
              {!!item.segments?.length && (
                <ObjectDetailSection title="录用安排">
                  {item.segments.map((s) => (
                    <ObjectDetailField key={s.from} label={s.from + ' 起'}>
                      {[
                        s.departmentName,
                        s.jobName,
                        s.positionName,
                        s.seats ? '预留 1 编' : '免预留',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                      {s.until ? '（至 ' + s.until + ' 前）' : ''}
                    </ObjectDetailField>
                  ))}
                </ObjectDetailSection>
              )}
              {!op && (
                <ObjectDetailSection title="办理历史">
                  {item.revisions?.map((r) => (
                    <Button
                      key={r.version}
                      aria-pressed={r.version === item.version}
                      onClick={() => setRevision(r.version)}
                    >
                      {r.businessDate} ·{' '}
                      {operations[r.operation as Operation] ??
                        (
                          {
                            convert: '转入职',
                            cancel_conversion: '撤销未来入职',
                          } as Record<string, string>
                        )[r.operation] ??
                        r.operation}
                    </Button>
                  ))}
                </ObjectDetailSection>
              )}
              {!op && (
                <OfferHireHandoff
                  key={JSON.stringify([session.subjectId, item.id, item.version, !!revision])}
                  item={item}
                  session={session}
                  historical={!!revision}
                  actionSlot={handoffActions}
                  refresh={view.refresh}
                />
              )}
            </ObjectForm>
          )}
          {staleDraft && <Alert severity="warning">这份录用已被修改。请取消草稿，核对当前录用后重新办理。</Alert>}
          {op && !deniedDraft && (!creating || entry.data?.canIssue) && (
            <Box
              id="offer-record-form" component="form"
              onSubmit={(e) => {
                e.preventDefault();
                submit();
              }}
            >
              <ObjectForm><div className="object-detail-columns"><ObjectDetailSection title="录用安排">

                {!creating && (
                  <Typography component="h2" variant="h6">
                    {operations[op]}
                  </Typography>
                )}
                {creating && (
                  <>
                    <ObjectTextField
                      required
                      label="录用编号"
                      value={number}
                      onChange={(e) => setNumber(e.target.value)}
                    />
                    <ObjectTextField required={hasQuote} label="报价金额" value={amount}
                      onChange={(e) => setAmount(e.target.value)} slotProps={{ htmlInput: { inputMode: 'decimal' } }} />
                    <ObjectTextField required={hasQuote} label="报价币种" value={currency} placeholder="CNY"
                      onChange={(e) => setCurrency(e.target.value.toUpperCase())} />
                    <ObjectTextField select required={hasQuote} label="计付频率" value={frequency}
                      onChange={(e) => setFrequency(e.target.value as Frequency | '')}>
                      <MenuItem value="">未选择</MenuItem>
                      {Object.entries(frequencies).map(([value, label]) => <MenuItem key={value} value={value}>{label}</MenuItem>)}
                    </ObjectTextField>
                  </>
                )}
                {(creating || op === 'reschedule') && (
                  <>
                    <ObjectTextField
                      required
                      type="date"
                      label="约定到岗日"
                      value={arrival}
                      onChange={(e) => {
                        setArrival(e.target.value);
                        if (!start) setStart(e.target.value);
                      }}
                    />
                    <ObjectTextField
                      required
                      type="date"
                      label="安排起日"
                      value={start}
                      onChange={(e) => setStart(e.target.value)}
                    />
                    <ObjectTextField
                      type="date"
                      label="任期至"
                      value={last}
                      onChange={(e) => setLast(e.target.value)}
                    />
                  </>
                )}
                {creating && (
                  <>
                    {choose('employer')}
                    {m?.jobRequired && (
                      <>
                        {choose('department')}
                        {choose('job')}
                      </>
                    )}
                    {m?.positionRequired && choose('position')}
                    {derived.data?.department && (
                      <ObjectDetailField label="岗位所属部门">
                        {derived.data.department.name}
                      </ObjectDetailField>
                    )}
                    {derived.data?.job && (
                      <ObjectDetailField label="岗位对应职务">
                        {derived.data.job.name}
                      </ObjectDetailField>
                    )}
                  </>
                )}
                </ObjectDetailSection><ObjectDetailSection title="本次办理">
                <ObjectTextField
                  required
                  type="date"
                  label="业务日期"
                  value={day}
                  onChange={(e) => setDay(e.target.value)}
                />
                <ObjectTextField
                  required
                  label="办理依据"
                  value={basis}
                  onChange={(e) => setBasis(e.target.value)}
                />

                </ObjectDetailSection></div>
              </ObjectForm>
            </Box>
          )}
        </ObjectDetailSheet>
      <UnsavedChangesDialog {...leave.dialog} />
    </RecordPage>
  );
}
