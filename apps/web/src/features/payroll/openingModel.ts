import type { Models } from '@chnhcm/api-client';
import { amountInput, hundredths } from './settlementAmount.ts';

export type Party = Pick<Models['OpeningBalance'], 'payerId' | 'personId' | 'month'>;
export type Opening = Models['OpeningBalance'];
type Choice = Models['RegularChoice'];
export type Input = {
  definition?: Choice;
  assignment?: Choice;
  definitionRevision?: string;
  assignmentId?: string;
  member: string;
  sourceLine: string;
  amount: string;
};
export const emptyLine = (): Input => ({ member: '', sourceLine: '', amount: '' });
export function initialLines(original?: Opening): Input[] {
  return original ? original.lines.map(({ amountCents, ...row }) => ({ ...row, amount: amountInput(amountCents) })) : [emptyLine()];
}
export function sameParty(x: Party, y: Party) {
  return !!x.payerId && x.payerId === y.payerId && !!x.personId && x.personId === y.personId && !!x.month && x.month === y.month;
}
export function openingCommand(party: Party, sourceId: string, rows: Input[], prior?: Opening): Models['OpeningBalanceCommand'] {
  if (prior && (!prior.id || !sameParty(prior, party))) throw Error('无法核对被更正的原批次。');
  const lines = rows.map(row => {
    const definitionRevision = row.definition ? row.definition.revision : row.definitionRevision;
    if (!definitionRevision || (row.definition && row.definition.kind !== 'definition')) throw Error('请选择累计指标修订。');
    if (row.assignment && (row.assignment.kind !== 'assignment' || row.assignment.personId !== party.personId ||
        (row.assignment.payerId && row.assignment.payerId !== party.payerId))) throw Error('请重新选择当前人员的任职。');
    return { definitionRevision, assignmentId: row.assignment?.id ?? row.assignmentId, member: row.member,
      sourceLine: row.sourceLine, amountCents: hundredths(row.amount, '期初金额') };
  });
  return { payerId: party.payerId, personId: party.personId, month: party.month,
    action: prior ? 'correct' : 'opening', previous: prior?.id, sourceId, lines };
}
export function checkedOpening(row: Opening, body: Models['OpeningBalanceCommand']) {
  if (!row.id || !sameParty(row, body) || row.action !== body.action || row.sourceId !== body.sourceId ||
      row.previous !== body.previous || !Number.isSafeInteger(row.throughSequence) ||
      row.lines.length !== body.lines.length) throw Error('未能核对期初原件。');
  const key = (l: Models['OpeningBalanceLine']) =>
    JSON.stringify([l.definitionRevision, l.assignmentId, l.member, l.sourceLine, l.amountCents]);
  const expected = body.lines.map(key).sort();
  if (row.lines.map(key).sort().some((v, i) => v !== expected[i])) throw Error('期初各行与原请求不一致。');
  return row;
}
