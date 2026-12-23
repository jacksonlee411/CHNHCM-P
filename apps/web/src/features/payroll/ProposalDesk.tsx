import { Link, useLocation } from 'react-router-dom';
import { useOriginalVisit } from './EvidenceReturn';
import { ListedProposals } from './ListedProposals';
import { useLayoutEffect, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { usePayrollRead } from './regularReads';
import { SettlementPageFrame, useSettlementLocation, type Operator } from './SettlementForm';
import { useRegularWorkspace } from './regularReads';
import { usePriorRequest } from './PriorRequest';
import { useRegularCommand } from './useRegularCommand';
import { choiceLabel } from './RegularChoice';
import { chosenTrials } from './proposalModel';
import { propose } from './proposalRequests';
import { useTrials } from './useTrialChoices';
import { SavedWage } from './SavedWage';
import { PendingActions } from './PendingActions';

type Receipt = Models['CommandReceipt'];
type Draft = { date: string; order: string; previous: string; trials: Record<string, string>; extra: Record<string, string> };
const blank: Draft = { date: '', order: '', previous: '', trials: {}, extra: {} };
const authorized = (v: Models['RegularChoice']) => v.capabilities?.propose?.allowed === true;

export function ProposalDesk({ session }: { session: Operator }) {
  const { assignmentId, periodId, month } = useSettlementLocation();
  const scope = { assignmentId, periodId };
  const [draft, change] = useState(blank);
  const visit = useOriginalVisit(session);
  const location = useLocation();
  const browsing = new URLSearchParams(location.search).get('list') === '1';
  const [saved, setSaved] = useState<Receipt | undefined>(visit.point?.receipt);
  const { date, order, previous, trials, extra } = draft;
  const access = useRegularWorkspace(session, 'payroll', true);
  const caps = access.data?.capabilities;
  const read = caps?.['payroll.read']?.allowed === true;
  const run = caps?.['payroll.run']?.allowed === true;
  const desk = usePayrollRead(read ? JSON.stringify(scope) : undefined, async passive => {
    const v = unwrap(await api.GET('/api/v1/payroll/assignments/{assignmentId}/settlement', {
      params: { path: { assignmentId }, query: { periodId, passive: passive || undefined } },
    }));
    if (v.month !== month) throw Error('所属月与工资期不一致，请返回工作台重新选择。');
    return v;
  });
  const results = desk.data?.results?.filter(row => row.regular && row.periodId === periodId && row.month === month) ?? [];
  const prior = previous ? results.find(row => row.id === previous) : undefined;
  const stale = !!previous && !!desk.data && !prior;
  const eligible = !!desk.data && !!run && !stale;
  const mayBrowse = eligible && caps?.['payroll.accumulator.read']?.allowed === true;
  const available = useTrials(scope, date, previous, eligible);
  const groups = available.data?.groups;
  const chosen = chosenTrials(groups, trials);
  const additions = available.data?.additions ?? [];
  const selected = additions.filter(item => extra[item.id] === item.revision);
  const valid = !!chosen?.every(authorized) && selected.length === Object.keys(extra).length &&
    selected.every(authorized) && (!prior || prior.personId === chosen?.[0]?.personId);
  const denied = (!!access.data && !read) || [access, desk].some(v => v.error && !!v.status && v.status < 500);
  const refused = denied || (!!access.data && !run) || stale ||
    [401, 403, 404].includes(available.status ?? 0);
  const hidden = !!access.error || !!desk.error || !!available.error;
  const invalidate = () => { access.invalidate(); desk.invalidate(); available.invalidate(); };
  const reread = () => { access.invalidate(); desk.reread(); available.invalidate(); };
  const lookup = usePriorRequest(access.key, invalidate, !!desk.data || denied || hidden);
  const command = useRegularCommand<Models['IncomeProposalCommand']>({
    ...lookup.callbacks, session, domain: 'payroll', completedRequest: saved?.requestId, target: { ...scope, action: 'create', kind: 'proposal' },
    permitted: refused ? false : available.data ? valid : undefined, invalidate,
    send: (body, id) => propose({ ...scope, personId: chosen?.[0]?.personId }, session.csrf, body, id),
    saved: receipt => { setSaved(receipt); change(blank); },
  });
  useLayoutEffect(() => {
    if (refused) change(blank);
    if (denied) setSaved(undefined);
  }, [refused, denied]);
  const error = access.error || desk.error || (denied ? '当前不可查看此工资期。' : '') ||
    (stale ? '前一结果已经失效，请重新选择。' : '') || available.error || command.error;
  const locked = command.busy || !!command.pending.length;
  const orderOk = /^[1-9]\d*$/.test(order) && Number.isSafeInteger(Number(order));
  function submit() {
    if (!chosen || !valid || !orderOk || locked || !eligible) return;
    void command.submit({ periodId, plannedPaymentDate: date, plannedOrder: Number(order),
      trialIds: chosen.map(t => t.id), previousResultId: previous || undefined,
      additionalInputIds: selected.length ? selected.map(v => v.id) : undefined });
  }
  useLayoutEffect(() => {
    if (browsing || !visit.point?.receipt) return;
    if (error) visit.restore(document.getElementById('settlement-read-error'));
    else if (desk.data && !mayBrowse) visit.restore(document.getElementById('settlement-title'));
  }, [browsing, error, desk.data, mayBrowse]);
  if (browsing) {
    const failure = error || (desk.data && !mayBrowse ? '当前无法查看已存清单。' : undefined);
    return <SettlementPageFrame title="拟发清单" ready={!!desk.data || !!failure} readError={failure}
      feedback={{ busy: false, notice: '', error: '' }}
      actions={failure && <Button onClick={reread}>重新读取</Button>}>
      <ListedProposals denied={denied || (!!desk.data && !mayBrowse)} ready={mayBrowse} failure={failure} visit={visit} scope={{ ...scope, month }} session={session} />
    </SettlementPageFrame>;
  }
  const dirty = !!date || !!order || !!previous || !!Object.keys(trials).length || !!Object.keys(extra).length;
  if (lookup.active) return <SettlementPageFrame title="拟发清单" ready dirty={dirty} discard={() => change(blank)}
    pending={locked} feedback={{ busy: false, notice: '', error: '' }} actions={null}>
    {lookup.panel(receipt => <SavedWage receipt={receipt} />)}
  </SettlementPageFrame>;
  const forecast = mayBrowse && !locked ? { session, visit, scope: { ...scope, month } } : undefined;
  return <SettlementPageFrame title="拟发清单" ready={!!desk.data || !!error} dirty={dirty}
    discard={() => change(blank)} pending={locked} feedback={{ busy: command.busy, notice: '', error: '' }}
    readError={error} actions={<>
      {error && <Button onClick={reread}>重新读取</Button>}
      {mayBrowse && !locked && <Button component={Link} to={location.pathname + location.search + '&list=1'}
        state={{ fromPayroll: true, returnLabel: '返回拟发清单' }}>查已存清单</Button>}
      {eligible && valid && !locked && <Button variant="contained" type="submit" form="proposal" disabled={!orderOk}>建立拟发清单</Button>}
    </>}>
    {desk.data && <>
      <PendingActions command={{ ...command, error: '' }} label="建立拟发清单" allowed={valid} />
      {saved && <SavedWage receipt={saved} scope={scope} forecast={forecast} />}
    </>}
    {eligible && !locked && !hidden && <form id="proposal" onSubmit={event => { event.preventDefault(); submit(); }}>
      <ObjectForm>
        <ObjectDetailSection title={month + ' 所属工资'}>
          <ObjectDetailField label="工资期">{periodId}</ObjectDetailField>
          <ObjectTextField required type="date" label="拟发日" value={date}
            onChange={e => change({ ...draft, date: e.target.value, trials: {}, extra: {} })} />
          <ObjectTextField required label="拟发顺序" value={order} onChange={e => change({ ...draft, order: e.target.value })} />
          {order && !orderOk && <Alert severity="warning">请输入可准确表示的正整数。</Alert>}
          {results.length > 0 && <label>追加所依据的封存结果{' '}
            <select value={previous} style={{ maxWidth: '100%' }} onChange={e =>
              change({ ...draft, previous: e.target.value, trials: {}, extra: {} })}>
              <option value="">常规发放</option>
              {results.map(row => <option key={row.id} value={row.id}>{recordedTime(row.recordedAt)} · {row.id}</option>)}
            </select>
          </label>}
        </ObjectDetailSection>
        {groups && [...groups].map(([assignment, rows]) =>
          <ObjectDetailSection key={assignment} title={'任职 ' + assignment}>
            <label>原试算{' '}
              <select value={rows.some(r => r.id === trials[assignment]) ? trials[assignment] : ''}
                style={{ maxWidth: '100%' }} required onChange={e => change({ ...draft,
                  trials: { ...trials, [assignment]: e.target.value } })}>
                <option value="" disabled>请选择本期试算</option>
                {rows.map(row => <option value={row.id} key={row.id} disabled={!authorized(row)}>
                  {choiceLabel(row)}{row.label && ' · ' + row.id}
                </option>)}
              </select>
            </label>
            {previous && additions.filter(row => row.assignmentId === assignment).map(row =>
              <Stack key={row.id}><label>
                <input type="checkbox" disabled={!authorized(row)} checked={!!row.revision && extra[row.id] === row.revision}
                  onChange={e => {
                    const next = { ...extra };
                    if (e.target.checked) next[row.id] = row.revision!;
                    else delete next[row.id];
                    change({ ...draft, extra: next });
                  }} />
                追加输入 {choiceLabel(row)} · 修订 {row.revision}
              </label></Stack>)}
          </ObjectDetailSection>)}
        {available.data && !groups && <Typography role="status">未取得完整的获权试算，请先逐岗试算。</Typography>}
        {available.data && Object.keys(extra).length !== selected.length &&
          <Alert severity="warning" action={<Button onClick={() => change({ ...draft, extra: {} })}>重新选择</Button>}>追加输入已变化。</Alert>}
      </ObjectForm>
    </form>}
  </SettlementPageFrame>;
}
