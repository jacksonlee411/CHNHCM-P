import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Link, useLocation, useParams, useSearchParams } from 'react-router-dom';
import { Alert, Autocomplete, Box, Button, Stack, TextField, Typography } from '@mui/material';
import PersonIcon from '@mui/icons-material/Person';
import { api, ApiError, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSection,
  ObjectDetailSheet,
  ObjectForm,
  ObjectTextField,
  RecordBackButton,
  RecordControl,
  UnsavedChangesDialog,
  recordedTime,
} from '@chnhcm/ui';
import { rememberDetailOpener, useDetailOpener, usePageTitle } from '../../shared/navigation';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRuleSubmission } from '../readiness/useRuleSubmission';
import { message, path, useRead } from '../personnel/api';
import { lastDutyDay } from './ActualDutyFields';
import { RelationshipContracts } from './RelationshipContracts';

type Session = Models['Principal'];
type Command = Models['HRServiceCommand'];
type Fact = Models['HRServiceFact'];
const operations = {
  assign: '首次指派',
  transfer: '移交',
  correct: '更正',
  end: '提前结束例外',
  delete: '删除误增记录',
};

export async function contractRelationships(id: string) {
  return unwrap(await api.GET('/api/v1/persons/{id}/contract-relationships', { params: { path: { id } } }));
}

function label(fact: Fact) {
  if (fact.sourceKind === 'unregistered') return '未登记';
  return [fact.areaName || fact.areaId, fact.subareaName || fact.subareaId].filter(Boolean).join(' / ');
}

export function RelationshipLinks({ person, items }: { person: string; items: Models['ContractRelationship'][] }) {
  const route = useLocation();
  useDetailOpener(items.length > 0);
  return (
    <ObjectDetailSection title="工作关系">
      {items.map((item) => {
        const to = path + '/' + person + '/relationships/' + item.employmentId;
        const dates = item.from + ' 至 ' + (lastDutyDay(item.until) || '长期');
        const contractLink = 'relationship-contract-' + item.employmentId;
        const serviceLink = 'relationship-service-' + item.employmentId;
        return (
          <ObjectDetailField key={item.employmentId} label={dates}>
            <Typography>工作关系号 {item.employmentId}</Typography>
            {item.contracts && (
              <Button id={contractLink} onClick={rememberDetailOpener} component={Link} to={to + '/contracts'}
                state={{ returnSearch: route.search, detailParent: contractLink }}>
                工作关系合同
              </Button>
            )}
            {item.hrService && (
              <Button id={serviceLink} onClick={rememberDetailOpener} component={Link} to={to + '/service'}
                state={{ returnSearch: route.search, detailParent: serviceLink }}>
                HR 服务归属
              </Button>
            )}
            {item.serviceTerms?.map((term) => (
              <Button
                key={term.assignmentId}
                id={'term-service-' + term.assignmentId}
                onClick={rememberDetailOpener}
                component={Link}
                to={to + '/service?assignmentId=' + term.assignmentId}
                state={{ returnSearch: route.search, fromPerson: true, detailParent: 'term-service-' + term.assignmentId }}
              >
                {term.recordNumber} 号{term.recordNumber === 0 ? '主岗' : '兼岗'} · {term.from} 起 · 任期服务归属
              </Button>
            ))}
          </ObjectDetailField>
        );
      })}
    </ObjectDetailSection>
  );
}

function ServicePageLayout({
  title,
  back,
  backLabel,
  actions,
  children,
}: {
  title: string;
  back: string;
  backLabel: string;
  actions: ReactNode;
  children: ReactNode;
}) {
  usePageTitle(title);
  const route = useLocation();
  return (
    <Box className="standard-page object-page">
      <RecordControl
        identity={<RecordBackButton component={Link} to={back} state={{detailReturn:route.state?.detailParent}} label={backLabel} />}
        navigation={null}
        actions={actions}
      />
      <Box className="page-scroll" data-page-scroll role="region" aria-label={title} tabIndex={0}>
        <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<PersonIcon />} title={title} />}>
          {children}
        </ObjectDetailSheet>
      </Box>
    </Box>
  );
}

export function RelationshipContractPage({ session }: { session: Session }) {
  const { id = '', employment = '' } = useParams();
  const route = useLocation();
  const [params] = useSearchParams();
  const [slot, setSlot] = useState<HTMLSpanElement | null>(null);
  const [draft, setDraft] = useState<Models['EmploymentContractCommand']>();
  const original = useRef(draft);
  const saved = useRef(false);
  const opener = useRef('');
  const rows = useRead(id, () => contractRelationships(id));
  const visible = rows.data?.find((r) => r.employmentId === employment && r.contracts);
  const finish = () => {
    saved.current = true;
    setDraft(undefined);
  };
  const cancel = () => {
    finish();
    requestAnimationFrame(() => document.getElementById(opener.current)?.focus());
  };
  const exit = useDraftExit(
    !!draft && JSON.stringify(draft) !== JSON.stringify(original.current),
    () => saved.current,
    finish,
  );
  return (
    <ServicePageLayout
      title="工作关系合同"
      back={path + '/' + id + (route.state?.returnSearch || '')}
      backLabel="返回本人"
      actions={<span ref={setSlot} />}
    >
      {rows.error && (
        <Alert severity="error" action={<Button onClick={rows.refresh}>重试</Button>}>
          {rows.error}
        </Alert>
      )}
      {rows.data && !visible && <Alert severity="info">所选工作关系不可用。</Alert>}
      {visible && (
        <ObjectForm>
          <ObjectDetailField label="工作关系号">{employment}</ObjectDetailField>
          <ObjectDetailField label="工作关系期间">
            {visible.from} 至 {lastDutyDay(visible.until) || '长期'}
          </ObjectDetailField>
          <RelationshipContracts
            actionSlot={slot}
            view={{ employment, businessAt: params.get('businessAt') || undefined }}
            session={session}
            draft={draft}
            update={setDraft}
            begin={(cmd, button) => {
              opener.current = button.id;
              saved.current = false;
              original.current = cmd;
              setDraft(cmd);
            }}
            cancel={() => exit.request(cancel)}
            finish={finish}
          />
        </ObjectForm>
      )}
      <UnsavedChangesDialog {...exit.dialog} />
    </ServicePageLayout>
  );
}

export function HRServicePage({ session }: { session: Session }) {
  const { id = '', employment = '' } = useParams();
  const [params, setParams] = useSearchParams();
  const route = useLocation();
  const assignment = params.get('assignmentId') || undefined;
  const businessAt = params.get('businessAt') || undefined;
  const read = useRead(JSON.stringify([id, employment, assignment, businessAt]), async () =>
    unwrap(
      await api.GET('/api/v1/employments/{id}/hr-service', {
        params: { path: { id: employment }, query: { assignmentId: assignment, businessAt } },
      }),
    ),
  );
  const view = read.data?.personId === id ? read.data : undefined;
  const [selected, setSelected] = useState('');
  const [draft, setDraft] = useState<Command>();
  const initial = useRef(draft);
  const opener = useRef('');
  const [search, setSearch] = useState('');
  const [page, setPage] = useState(1);
  const [showHistory, setShowHistory] = useState(false);
  const [feedback, setFeedback] = useState('');
  const [failure, setFailure] = useState('');
  const saved = useRef(false);
  const finish = () => {
    saved.current = true;
    setDraft(undefined);
    setSearch('');
    requestAnimationFrame(() => document.getElementById(opener.current)?.focus());
  };
  const exit = useDraftExit(
    !!draft && JSON.stringify(draft) !== JSON.stringify(initial.current),
    () => saved.current,
    finish,
  );
  const history = useRead(
    view?.actions.includes('history') && showHistory
      ? JSON.stringify([employment, assignment, view.termVersion, view.employmentVersion])
      : undefined,
    async () =>
      unwrap(
        await api.GET('/api/v1/employments/{id}/hr-service/history', {
          params: { path: { id: employment }, query: { assignmentId: assignment } },
        }),
      ),
  );
  const picksTarget = !!draft && ['assign', 'transfer', 'correct'].includes(draft.operation);
  const header = { 'X-CSRF-Token': session.csrf };
  const options = useRead(
    picksTarget && draft?.from ? JSON.stringify([employment, assignment, draft.operation, draft.from, search, page]) : undefined,
    async () =>
      unwrap(
        await api.POST('/api/v1/employments/{id}/hr-service/choices', {
          params: { path: { id: employment }, header },
          body: {
            assignmentId: assignment,
            businessAt: draft!.from!,
            operation: draft!.operation === 'correct' ? 'correct' : undefined,
            search,
            page,
          },
        }),
      ),
  );
  const [target, setTarget] = useState<Models['HRServiceChoice'] | null>(null);
  const flow = useRuleSubmission<Command, Models['HRServiceReceipt']>('hr-service', session, {
    send: async (body, key) =>
      unwrap(
        await api.POST('/api/v1/employments/{id}/hr-service', {
          params: { path: { id: employment }, header: { ...header, 'Idempotency-Key': key } },
          body,
        }),
      ),
    resolve: async (sub) =>
      unwrap(await api.POST('/api/v1/hr-service/submissions/{sub}/resolve', { params: { path: { sub }, header } })),
    finished: (r, recovery) => {
      read.invalidate();
      history.invalidate();
      if (recovery === 'other') return;
      if (r.outcome === 'accepted') {
        finish();
        setSelected(r.recordId || '');
        setFailure('');
        setFeedback('服务归属办理已保存。');
      } else setFailure('原提交已确认未执行。');
    },
    failed: (error) => {
      setFailure(message(error));
      if (error instanceof ApiError && [403, 404, 409].includes(error.status)) read.refresh();
    },
    definitive: (e) => e instanceof ApiError && [400, 401, 403, 404, 409, 422].includes(e.status),
  });
  useEffect(() => {
    flow.start();
  }, [flow.start]);
  const row = view?.direct.find((r) => r.recordId === selected);
  const begin = (operation: Command['operation'], button: HTMLButtonElement) => {
    if (!view) return;
    const correcting = operation === 'correct';
    const editing = correcting || operation === 'delete' || operation === 'end';
    if (editing && !row) return;
    const cmd: Command = {
      operation,
      objectVersion: view.objectVersion,
      employmentVersion: view.employmentVersion,
      termVersion: view.termVersion,
      assignmentId: assignment,
    };
    if (editing) {
      cmd.recordId = row!.recordId;
      cmd.originalRevision = row!.revision;
    }
    if (correcting || !editing) {
      cmd.from = correcting ? row!.from : view.businessAt;
    }
    if (correcting) {
      Object.assign(cmd, {
        areaId: row!.areaId,
        subareaId: row!.subareaId,
        areaSource: row!.areaSource,
        subareaSource: row!.subareaSource,
        areaRevision: row!.areaRevision,
        subareaRevision: row!.subareaRevision,
        lastDay: assignment ? lastDutyDay(row!.until) || undefined : undefined,
      });
    }
    if (operation === 'end') cmd.firstInherited = view.businessAt;
    opener.current = button.id;
    saved.current = false;
    initial.current = cmd;
    setDraft(cmd);
    setTarget(null);
    setPage(1);
    setSearch(correcting ? label(row!) : '');
    setFailure('');
    setFeedback('');
    flow.start();
  };
  const choose = (v: Models['HRServiceChoice'] | null) => {
    if (!draft) return;
    setTarget(v);
    setSearch(v ? [v.parentName, v.name].filter(Boolean).join(' / ') : '');
    setDraft({
      ...draft,
      areaId: v?.target.areaId,
      subareaId: v?.target.subareaId,
      areaSource: v?.area.sourceVersion,
      subareaSource: v?.subarea?.sourceVersion,
      areaRevision: v?.area.revision,
      subareaRevision: v?.subarea?.revision,
    });
  };
  const back =
    path +
    '/' +
    id +
    (assignment && !route.state?.fromPerson ? '/assignments/' + assignment : '') +
    (route.state?.returnSearch || '');
  return (
    <ServicePageLayout
      title={assignment ? '任期 HR 服务归属' : '工作关系 HR 服务归属'}
      back={back}
      backLabel={assignment && !route.state?.fromPerson ? '返回职务信息' : '返回本人'}
      actions={
        draft ? (
          <Stack direction="row" gap={1}>
            <Button variant="contained" form="hr-service-form" type="submit" disabled={flow.busy}>
              保存
            </Button>
            <Button onClick={() => exit.request(finish)} disabled={flow.busy}>
              取消编辑
            </Button>
          </Stack>
        ) : null
      }
    >
      {read.error && (
        <Alert severity="error" action={<Button onClick={read.refresh}>重试</Button>}>
          {read.error}
        </Alert>
      )}
      {read.data && !view && <Alert severity="info">所选对象不可用。</Alert>}
      {failure && (
        <Alert severity="error" role="alert">
          {failure}
        </Alert>
      )}
      {feedback && (
        <Alert severity="success" role="status">
          {feedback}
        </Alert>
      )}
      {flow.pending.map((p) => (
        <Button key={p.submissionId} onClick={() => void flow.recover(p)}>
          查回原提交
        </Button>
      ))}
      {view && (
        <ObjectForm>
          {draft ? (
            <Box
              component="form"
              id="hr-service-form"
              onSubmit={(e) => {
                e.preventDefault();
                void flow.submit(draft);
              }}
            >
              <ObjectDetailSection title={operations[draft.operation]}>
                {picksTarget && (
                  <>
                    <ObjectTextField
                      autoFocus
                      required
                      type="date"
                      label="生效日"
                      value={draft.from || ''}
                      onChange={(e) => setDraft({ ...draft, from: e.target.value })}
                    />
                    {assignment && (
                      <ObjectTextField
                        required
                        type="date"
                        label="最后适用日"
                        value={draft.lastDay || ''}
                        onChange={(e) => setDraft({ ...draft, lastDay: e.target.value })}
                      />
                    )}
                    <Autocomplete
                      options={options.data || []}
                      value={target}
                      inputValue={search}
                      filterOptions={(v) => v}
                      onChange={(_, v) => choose(v)}
                      isOptionEqualToValue={(a, b) =>
                        a.target.areaId === b.target.areaId && a.target.subareaId === b.target.subareaId
                      }
                      getOptionLabel={(v) => [v.parentName, v.name].filter(Boolean).join(' / ')}
                      onInputChange={(_, v, reason) => {
                        if (reason === 'input') {
                          choose(null);
                          setSearch(v);
                          setPage(1);
                        }
                      }}
                      renderInput={(args) => <TextField {...args} required label="目标服务范围" />}
                    />
                    {(page > 1 || options.data?.length === 25) && (
                      <Stack direction="row" gap={1}>
                        <Button disabled={page === 1} onClick={() => setPage(page - 1)}>
                          上一页候选
                        </Button>
                        <Button disabled={options.data?.length !== 25} onClick={() => setPage(page + 1)}>
                          下一页候选
                        </Button>
                      </Stack>
                    )}
                    {options.error && (
                      <Alert severity="error" action={<Button onClick={options.refresh}>重试</Button>}>
                        {options.error}
                      </Alert>
                    )}
                  </>
                )}
                {draft.operation === 'end' && (
                  <ObjectTextField
                    required
                    autoFocus
                    type="date"
                    label="恢复关系归属的首日"
                    value={draft.firstInherited || ''}
                    onChange={(e) => setDraft({ ...draft, firstInherited: e.target.value })}
                  />
                )}
                {draft.operation === 'delete' && row && (
                  <ObjectDetailField label="所选记录">
                    {row.from} · {label(row)}
                  </ObjectDetailField>
                )}
              </ObjectDetailSection>
            </Box>
          ) : (
            <>
              <ObjectDetailSection title="实际服务归属">
                <ObjectTextField
                  type="date"
                  label="业务日期"
                  value={view.businessAt}
                  onChange={(e) => {
                    if (e.target.value) {
                      const q = new URLSearchParams(params);
                      q.set('businessAt', e.target.value);
                      setParams(q, { state: route.state });
                      setSelected('');
                    }
                  }}
                />
                <ObjectDetailField label="服务范围">{label(view.fact)}</ObjectDetailField>
                <ObjectDetailField label="来源">
                  {view.fact.sourceKind === 'assignment'
                    ? '本任期限期例外'
                    : view.fact.sourceKind === 'employment'
                      ? assignment
                        ? '沿用工作关系'
                        : '工作关系基础归属'
                      : '未登记'}
                </ObjectDetailField>
                {view.fact.revision && (
                  <details>
                    <summary>归属原件</summary>
                    {view.fact.recordId} · {view.fact.revision}
                  </details>
                )}
                {view.actions.includes(view.fact.sourceKind === 'unregistered' ? 'assign' : 'transfer') && (
                  <Button
                    id="hr-service-new"
                    onClick={(e) =>
                      begin(view.fact.sourceKind === 'unregistered' ? 'assign' : 'transfer', e.currentTarget)
                    }
                  >
                    {view.fact.sourceKind === 'unregistered' ? '首次指派' : '移交'}
                  </Button>
                )}
              </ObjectDetailSection>
              {!!view.direct.length && (
                <ObjectDetailSection title={assignment ? '本任期例外记录' : '关系归属记录'}>
                  {view.direct.map((r) => (
                    <Button
                      key={r.recordId}
                      aria-pressed={selected === r.recordId}
                      onClick={() => setSelected(r.recordId || '')}
                    >
                      {r.from} 至 {lastDutyDay(r.until) || '长期'} · {label(r)}
                    </Button>
                  ))}
                  {row && (view.actions.includes('correct') || view.actions.includes('transfer')) && (
                    <Stack direction="row" flexWrap="wrap" gap={1}>
                      {view.actions.includes('correct') && <Button id="hr-service-correct" onClick={(e) => begin('correct', e.currentTarget)}>更正</Button>}
                      {assignment && view.actions.includes('transfer') && <Button id="hr-service-end" onClick={(e) => begin('end', e.currentTarget)}>提前结束例外</Button>}
                      {view.actions.includes('transfer') && <Button id="hr-service-delete" onClick={(e) => begin('delete', e.currentTarget)}>删除误增记录</Button>}
                    </Stack>
                  )}
                </ObjectDetailSection>
              )}
              {view.actions.includes('history') && (
                <ObjectDetailSection title="办理历史">
                  <Button aria-expanded={showHistory} onClick={() => setShowHistory(!showHistory)}>
                    {showHistory ? '收起历史' : '查看历史'}
                  </Button>
                  {showHistory && history.error && (
                    <Alert severity="error" action={<Button onClick={history.refresh}>重试</Button>}>
                      {history.error}
                    </Alert>
                  )}
                  {showHistory &&
                    history.data?.map((item) => (
                      <ObjectDetailField key={item.revision} label={operations[item.operation as Command['operation']]}>
                        {item.from} · {item.operator} ·{' '}
                        <time dateTime={item.recordedAt}>{recordedTime(item.recordedAt)}</time>
                        <details>
                          <summary>原件</summary>
                          {label(item)} · {item.revision}
                          {item.previousRevision && ' · 原修订 ' + item.previousRevision}
                        </details>
                      </ObjectDetailField>
                    ))}
                  {showHistory && history.data?.length === 0 && <Typography>暂无办理记录。</Typography>}
                </ObjectDetailSection>
              )}
            </>
          )}
        </ObjectForm>
      )}
      <UnsavedChangesDialog {...exit.dialog} />
    </ServicePageLayout>
  );
}
