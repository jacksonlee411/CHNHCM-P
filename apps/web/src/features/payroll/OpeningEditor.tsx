import { useRef, useState } from 'react';
import { Alert, Button, MenuItem, Stack } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField, UnsavedChangesDialog } from '@chnhcm/ui';
import { message } from '../../shared/useRead';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { RegularChoice, choiceLabel } from './RegularChoice';
import { useVerifiedPicks } from './regularReads';
import { useRegularCommand } from './useRegularCommand';
import { PendingActions } from './PendingActions';
import { usePriorRequest, type PriorReturn } from './PriorRequest';
import { VerifiedBatch } from './OpeningDetails';
import { openingChanged, checkedOpening, emptyLine, initialLines, openingCommand, type Opening, type Party, type Input } from './openingModel';

type Props = {
  day: string; party: Party; session: Models['Principal']; prior?: Opening;
  returning: PriorReturn; readFailed: boolean; permitted?: boolean; invalidate: () => void; finish: () => void;
  verified: (receipt: Models['CommandReceipt'], body?: Models['OpeningBalanceCommand']) => void;
};
const members = { GROSS: '毛薪', PERSONAL: '个人扣减', TAX: '个税', NET: '净额' };
export function OpeningEditor({ party, session, day, prior, returning, readFailed, permitted, invalidate, finish, verified }: Props) {
  const [initial] = useState(() => initialLines(prior));
  const [rows, change] = useState(initial);
  const [source, setSource] = useState(prior?.sourceId ?? '');
  const [error, fail] = useState('');
  const done = useRef(false);
  const attempt = useRef<Models['OpeningBalanceCommand'] | undefined>(undefined);
  const action = prior ? 'correct' : 'opening';
  const picks = Object.fromEntries(rows.flatMap((row, i) => [
    ['definition/' + i, row.definition], ['assignment/' + i, row.assignment],
  ]));
  const checked = useVerifiedPicks('payroll', picks, permitted, true);
  const assignmentsAllowed = !!prior || rows.every((row, i) => !row.assignment ||
    checked.data?.['assignment/' + i]?.capabilities?.opening?.allowed === true);
  const ready = checked.unavailable ? false : permitted && checked.data ? true : permitted === false ? false : undefined;
  const lookup = usePriorRequest(permitted ? 'ready' : undefined, invalidate, readFailed || permitted !== undefined, returning);
  const command = useRegularCommand<Models['OpeningBalanceCommand']>({
    ...lookup.callbacks,
    session, domain: 'payroll', target: { ...party, kind: 'openingBalance', action },
    permitted: ready && assignmentsAllowed, invalidate,
    send: async (body, requestId) => {
      const header = { 'X-CSRF-Token': session.csrf, 'Idempotency-Key': requestId };
      const saved = checkedOpening(unwrap(await api.POST('/api/v1/payroll/opening-balances', { params: { header }, body })), body);
      return { requestId, action: saved.action, original: { kind: 'openingBalance', id: saved.id, revision: saved.id },
        personId: saved.personId, payerId: saved.payerId, month: saved.month };
    },
    saved: receipt => { done.current = true; verified(receipt, attempt.current); },
  });
  const locked = command.busy || command.pending.length > 0;
  const changed = openingChanged(party, source, rows, prior);
  const exit = useDraftExit(changed || locked, () => done.current, () => { done.current = true; });
  const set = (i: number, patch: Partial<Input>) => {
    fail('');
    change(rows.map((v, n) => n === i ? { ...v, ...patch } : v));
  };
  function submit() {
    if (!ready || !assignmentsAllowed || locked || !changed) return;
    fail('');
    try {
      attempt.current = openingCommand(party, source, rows, prior);
      void command.submit(attempt.current);
    }
    catch (e) { fail(message(e)); }
  }
  if (lookup.active) return <>
    {lookup.panel(receipt => <VerifiedBatch receipt={receipt} />)}
    <UnsavedChangesDialog {...exit.dialog} pending={locked} />
  </>;
  const lost = checked.code === 'SELECTION_UNAVAILABLE' && checked.field
    ? /^(definition|assignment)\/(\d+)$/.exec(checked.field) : null;
  const index = lost ? Number(lost[2]) : -1;
  const definition = lost?.[1] === 'definition';
  const criteria = { businessAt: day, payerId: party.payerId };
  return <>
    <Stack direction="row" flexWrap="wrap">
      {ready && !locked && <Button form="opening-form" type="submit" variant="contained" disabled={!changed || !assignmentsAllowed}>保存期初</Button>}
      <Button disabled={command.busy} onClick={() => exit.request(() => finish())}>取消编辑</Button>
    </Stack>
    {permitted && <PendingActions command={command} allowed={ready && assignmentsAllowed} label="工资期初" />}
    {permitted && checked.error && <Alert severity="warning" action={<>
      <Button onClick={checked.invalidate}>重新核对</Button>
      {lost && rows[index] && !locked && <Button onClick={() => set(index,
        definition ? { definition: undefined } : { assignment: undefined })}>
        重新选择第 {index + 1} 行{definition ? '指标' : '任职'}
      </Button>}
    </>}>
      {lost ? '原选择已变化或不再可用。' : '暂时无法核对原选择。'}
    </Alert>}
    {ready && !assignmentsAllowed && <Alert severity="warning">所选任职不可登记期初，请重新选择。</Alert>}
    {ready && error && <Alert severity="error">{error}</Alert>}
    {ready && !locked && <form id="opening-form" onSubmit={e => { e.preventDefault(); submit(); }}>
      <ObjectDetailSection title={party.month + (prior ? ' 更正工资期初' : ' 登记工资期初')}>
        {prior && <ObjectDetailField label="被更正批次">{prior.id}</ObjectDetailField>}
        <ObjectTextField required label="外部业务批号" value={source} onChange={e => setSource(e.target.value)} />
      </ObjectDetailSection>
      {rows.map((row, i) => <ObjectDetailSection key={i} title={'期初行 ' + (i + 1)}>
        {row.definition || row.definitionRevision
          ? <ObjectDetailField label="累计指标修订">
              {row.definition ? choiceLabel(checked.data!['definition/' + i]!) + ' · ' + checked.data!['definition/' + i]!.revision : row.definitionRevision}
              <Button onClick={() => set(i, { definition: undefined, definitionRevision: undefined })}>更换指标</Button>
            </ObjectDetailField>
          : <RegularChoice domain="payroll" criteria={{ ...criteria, purpose: 'definition' }}
              label="累计指标" select={definition => set(i, { definition })} />}
        {row.assignment || row.assignmentId
          ? <ObjectDetailField label="任职">
              {row.assignment ? choiceLabel(checked.data!['assignment/' + i]!) : row.assignmentId}
              <Button onClick={() => set(i, { assignment: undefined, assignmentId: undefined })}>清除任职</Button>
            </ObjectDetailField>
          : <RegularChoice domain="payroll" criteria={{ ...criteria, personId: party.personId, purpose: 'assignment' }}
              label="任职（按任职累计时选择）" select={assignment => set(i, { assignment })} />}
        <ObjectTextField select required label="成员" value={row.member} onChange={e => set(i, { member: e.target.value })}>
          {Object.entries(members).map(([code, name]) => <MenuItem key={code} value={code}>{name}</MenuItem>)}
        </ObjectTextField>
        <ObjectTextField required label="外部原行号" value={row.sourceLine} onChange={e => set(i, { sourceLine: e.target.value })} />
        <ObjectTextField required label="期初金额（元）" value={row.amount} onChange={e => set(i, { amount: e.target.value })} />
        <Button onClick={() => change(rows.filter((_, n) => n !== i))}>移除期初行 {i + 1}</Button>
      </ObjectDetailSection>)}
      <Button onClick={() => change([...rows, emptyLine()])}>添加期初行</Button>
    </form>}
    <UnsavedChangesDialog {...exit.dialog} pending={locked} />
  </>;
}
