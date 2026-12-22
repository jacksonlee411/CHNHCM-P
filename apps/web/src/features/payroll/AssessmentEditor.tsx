import { useLayoutEffect, useState } from 'react';
import { Alert, Button } from '@mui/material';
import { api, unwrap } from '@chnhcm/api-client';
import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField, UnsavedChangesDialog } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { useVerifiedPicks } from './regularReads';
import { RegularChoice, choiceLabel } from './RegularChoice';
import { RegularSelection } from './RegularSelection';
import { type Picks, type Choice, type Stage } from './sourceSelection';
import { taxInputs, determineInputs } from './assessmentModel';
import { AssessmentForm, type AssessmentProps } from './AssessmentForm';

function useReplaceSelection() {
  const [replacement, ask] = useState<{ apply: () => void }>();
  return {
    change(protectedInput: boolean, apply: () => void) {
      if (protectedInput) ask({ apply });
      else apply();
    },
    cancel() { ask(undefined); },
    dialog: <UnsavedChangesDialog open={!!replacement} onContinue={() => ask(undefined)}
      onDiscard={() => { ask(undefined); replacement?.apply(); }} />,
  };
}

const taxOrder: Stage[] = [['withholding', '扣缴范围'], ['person', '人员'], ['ledger', '税务累计账']];
const contributionOrder: Stage[] = [['account', '经办账户'], ['person', '人员'], ['assignment', '承担任职']];

const mayEvaluate = (row?: Choice) => row?.capabilities?.evaluate?.allowed === true;

export function TaxEvaluation(props: AssessmentProps) {
  const { ready, scope } = props;
  const replacement = useReplaceSelection();
  const [day, date] = useState('');
  const [reselect, warn] = useState(false);
  const [picks, update] = useState<Picks>({});
  const checked = useVerifiedPicks('tax', picks, ready);
  const { assignmentId } = scope;
  const { proposal, ledger, person, withholding } = checked.data ?? {};
  // Workspace access may remain true for a different person. A change on
  // either selected row requires a new choice. A pending read is not a change.
  const changed = !!checked.data && ['ledger', 'proposal'].some(key =>
    mayEvaluate(picks[key]) !== mayEvaluate(checked.data?.[key]));
  const info = useRead(!changed && proposal && ledger && person && withholding ?
    JSON.stringify([scope, day, proposal, ledger, person, withholding]) : undefined, async () => {
    if (!proposal || !ledger || !person || !withholding) throw Error('请先选择原件。');
    const balance = unwrap(await api.GET('/api/v1/tax/ledgers/{id}', { params: { path: { id: ledger.id } } }));
    if (balance.year !== day.slice(0, 4)) throw Error('所选累计账与拟发年度不一致。');
    return taxInputs(assignmentId, proposal, ledger, withholding, person, balance);
  }, 'fresh');
  const allowed = !changed && mayEvaluate(ledger) && mayEvaluate(proposal);
  // A failed batch cannot attest the other rows, even if the failed
  // request was for a different pick. Preserve the date, never the payload.
  const stale = changed || !!checked.error || checked.unavailable || [401, 403, 404].includes(info.status ?? 0);
  function resetSelection() {
    replacement.cancel();
    update({});
    warn(true);
  }
  useLayoutEffect(() => {
    if (stale) resetSelection();
    else if (!ready) replacement.cancel();
  }, [stale, ready]);
  return <AssessmentForm {...props} action="evaluate" rejected={resetSelection} body={allowed ? info.data : undefined}
    paused={!!picks.proposal && !info.data && !info.error && !stale} personId={person?.id}
    error={props.error || checked.error || info.error || (reselect ? '原选择已变化或不可用，请重新选择扣缴范围和累计账。' : undefined)}
    retry={() => { checked.invalidate(); info.invalidate(); props.retry(); }}
    dirty={!!day || !!Object.keys(picks).length}>
    {replacement.dialog}
    <ObjectDetailSection title={scope.month + ' 所属工资'}>
      <ObjectTextField type="date" label="拟发日" required value={day}
        onChange={e => {
          const next = e.target.value;
          replacement.change(!!picks.withholding, () => { date(next); update({}); });
        }} />
      {checked.data && <RegularSelection domain="tax" day={day} picks={checked.data} change={next =>
        replacement.change(!!proposal || (!!ledger && !next.person) || (!!person && !next.withholding), () => { warn(false); update(next); })}
        order={taxOrder} />}
      {ledger && person && withholding && !proposal &&
        <RegularChoice domain="tax" label="拟发清单" criteria={{ purpose: 'proposal', businessAt: day,
          assignmentId, accountId: withholding.id, personId: person.id }} select={row => update({ ...picks, proposal: row })} />}
      {proposal && <ObjectDetailField label="拟发清单">
        {choiceLabel(proposal)} · {proposal.revision}
        <Button onClick={() => update({ ...picks, proposal: undefined })}>更换拟发清单</Button>
      </ObjectDetailField>}
      {info.data && <>
        <ObjectDetailField label="期初修订">{info.data.openingRevision}</ObjectDetailField>
        <ObjectDetailField label="税务累计账序">{info.data.expectedVersion}</ObjectDetailField>
      </>}
      {info.data && !allowed && <Alert severity="info">当前清单或累计账不可评估。</Alert>}
    </ObjectDetailSection>
  </AssessmentForm>;
}

export function ContributionDetermination(props: AssessmentProps & { current?: Models['ContributionView'] }) {
  const { scope, current, ready } = props;
  const replacement = useReplaceSelection();
  const [previous] = useState(current?.revision);
  const [additional, choose] = useState<Choice>();
  const [browsing, browse] = useState(false);
  const [picks, update] = useState<Picks>({});
  const [enrollments, select] = useState<Choice[]>([]);
  const action = previous ? 'reassess' : 'determine';
  const revisions = Object.fromEntries(enrollments.map((row, i) => ['enrollment/' + i, row]));
  const checked = useVerifiedPicks('contribution', { ...picks, ...revisions, 'account/next': additional }, ready, true);
  const { person, assignment, account } = checked.data ?? {};
  const selected = browsing ? checked.data?.['account/next'] : account;
  const rows = checked.data ? enrollments.map((_, i) => checked.data!['enrollment/' + i]!) : [];
  const sameVersion = !!ready && previous === current?.revision;
  const same = assignment?.id === scope.assignmentId && !!person && assignment.personId === person.id &&
    (!current || current.personId === person.id);
  const allowed = sameVersion && same && (previous ? current?.capabilities.reassess?.allowed : assignment?.capabilities?.determine?.allowed) === true;
  const day = scope.month + '-01';
  const stale = checked.unavailable;
  useLayoutEffect(() => { if (!ready || stale) replacement.cancel(); if (stale) { update({}); select([]); choose(undefined); browse(false); } }, [stale, ready]);
  let body: Models['DetermineRequest'] | undefined;
  let error = props.error || checked.error;
  if (ready && !sameVersion) error = '义务版本已发生变化，请返回当前办理核对。';
  else if (allowed && rows.length && person) {
    try { body = determineInputs({ ...scope, revision: previous }, person.id, rows); }
    catch { error = '登记原件和当前人员、任职不一致，请重新选择。'; }
  }
  return <AssessmentForm {...props} action={action} body={body} personId={person?.id}
    paused={!checked.data && !stale} dirty={!!Object.keys(picks).length || !!enrollments.length}
    error={error} retry={() => { checked.invalidate(); props.retry(); }}>
    {replacement.dialog}
    {sameVersion && checked.data && <ObjectDetailSection title={scope.month + ' 参缴登记'}>
      {previous && <ObjectDetailField label="被重核修订">{previous}</ObjectDetailField>}
      <RegularSelection domain="contribution" day={day} picks={checked.data} change={next => {
        replacement.change(!!enrollments.length || (!!assignment && !next.person) || (!!person && !next.account), () => {
          update(next);
          select([]); choose(undefined); browse(false);
        });
      }} order={contributionOrder} />
      {assignment && !same && <Alert severity="warning">请核对所选人员与承担任职。</Alert>}
      {same && !allowed && <Alert severity="info">当前任职暂不可办理。</Alert>}
      {browsing && allowed && !selected && <RegularChoice domain="contribution" label="其他经办账户"
        criteria={{ purpose: 'account', businessAt: day }} select={choose} />}
      {browsing && selected && <ObjectDetailField label="追加账户">{choiceLabel(selected)}</ObjectDetailField>}
      {allowed && selected && person && <RegularChoice domain="contribution" label="参缴登记" criteria={{
        purpose: 'enrollment', businessAt: day, assignmentId: scope.assignmentId,
        accountId: selected.id, personId: person.id,
      }} select={row => {
        if (row.revision && row.assignmentId === scope.assignmentId && row.personId === person.id && row.accountId === selected.id)
          select([...enrollments.filter(v => v.id !== row.id), row]);
      }} />}
      {allowed && rows.length > 0 && <Button onClick={() => { choose(undefined); browse(!browsing); }}>
        {browsing ? '返回首个账户选择' : '追加其他账户的登记'}
      </Button>}
      {rows.map((row, index) => <ObjectDetailField key={row.revision} label={'登记 ' + (index + 1)}>
        {choiceLabel(row)} · 账户 {row.accountId} · 修订 {row.revision}
        <Button onClick={() => select(enrollments.filter((_, n) => n !== index))}>移除登记 {index + 1}</Button>
      </ObjectDetailField>)}
    </ObjectDetailSection>}
  </AssessmentForm>;
}
