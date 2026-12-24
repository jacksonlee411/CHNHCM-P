// Independent amounts and settlement dates for 045 and 324 §4.1.
// Each process signs one statement. Only its public registration and
// signed evidence leave this process.
import { generateKeyPairSync, randomUUID, sign } from 'node:crypto';
import { createInterface } from 'node:readline';

const Kind = process.argv[2];
if (!['credit', 'income'].includes(Kind)) throw Error('未知出具用途');
const { publicKey, privateKey } = generateKeyPairSync('ed25519');
const Issuer = randomUUID();
const Key = Buffer.from(publicKey.export({ format: 'jwk' }).x, 'base64url').toString('base64');
const send = doc => process.stdout.write(JSON.stringify(doc) + '\n');
send({ Issuer, Key });

const cases = {
  single: ['2025-07-25', 800000, 155000, 0, 645000, [645000]],
  R07: ['2025-07-25', 2000000, 155000, 40350, 1804650, [1004650, 800000]],
  R08: ['2025-08-25', 2000000, 155000, 40350, 1804650, [1004650, 800000]],
  R08A: ['2025-08-29', 200000, 0, 17200, 182800, [182800]],
};

for await (const line of createInterface({ input: process.stdin })) {
  const { Instance, Promise, Request, Targets, PaymentEvent, Sample } = JSON.parse(line);
  const { Person, Period, Result, Authority } = Promise;
  const [PaidOn, Gross, Personal, Tax, Net, amounts] = cases[Sample];
  const Event = Issuer + '/' + randomUUID(), Revision = '1';
  if (Kind === 'credit' && Targets.length !== amounts.length) throw Error('支付行数不符');
  const Statement = {
    Format: 'LOCAL_TEST-1', Instance, Issuer, Kind, Promise,
    Credit: Kind === 'credit' ? { Person, Period, Result, Request, Event, Revision, PaidOn,
      Lines: Targets.map(({ Line, Assignment, Payer }, i) =>
        ({ Line, Assignment, Payer, Reference: '到账-' + randomUUID(), Cents: amounts[i] })) } : null,
    Reversal: null,
    Income: Kind === 'income' ? { Person, Authority, Result, Event, Line: '1', Revision, PaymentEvent, PaidOn,
      Gross, Personal, Tax, Net } : null,
  };
  const Signature = sign(null, Buffer.from(JSON.stringify(Statement)), privateKey).toString('base64');
  send({ Statement, Signature });
  break;
}
