import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { writeFileSync } from 'node:fs';
import { createInterface } from 'node:readline';
import { resolve } from 'node:path';
import type { Page } from './fixtures';

type PromiseRef = { ID: string; Revision: string; Result: string; Person: string; Period: string; Authority: string };
const cwd = resolve(import.meta.dirname, '../..');

function issuer(page: Page, kind: 'credit' | 'income') {
  const child = spawn(process.execPath, ['tests/e2e/payroll-issuer327.mjs', kind], {
    cwd, stdio: ['pipe', 'pipe', 'inherit'], env: {}, timeout: 900_000,
  });
  const stop = () => child.kill();
  page.once('close', stop);
  child.once('exit', () => page.off('close', stop));
  const messages = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  const next = async () => {
    const line = await messages.next();
    if (line.done) throw Error('未收到机构原件');
    return JSON.parse(line.value);
  };
  return {
    registration: next(),
    async issue(input: object) {
      child.stdin.end(JSON.stringify(input) + '\n');
      return next();
    },
  };
}

export async function channel327(page: Page, Instance: string, promise: PromiseRef,
  Request: string, Targets: { Line: string; Assignment: string; Payer: string }[], Sample: 'single' | 'R07' | 'R08' | 'R08A') {
  const bank = issuer(page, 'credit'), tax = issuer(page, 'income');
  const directory = { Instance, Bank: await bank.registration, Withholding: await tax.registration };
  const root = execFileSync('python3', ['-B', 'tests/e2e/channel-register327.py'], {
    cwd, input: JSON.stringify(directory), encoding: 'utf8', stdio: ['pipe', 'pipe', 'inherit'],
  }).trim();
  const archive = (document: object) => {
    const body = JSON.stringify(document);
    const id = createHash('sha256').update(body).digest('hex');
    writeFileSync(resolve(root, id + '.json'), body, { mode: 0o600, flag: 'wx' });
    return id;
  };
  const deliver = (id: string) => {
    execFileSync('python3', ['scripts/local-bu.py', 'local-channel', '--channel', 'LOCAL_TEST', '--original', id],
      { cwd, timeout: 120000, stdio: ['ignore', 'inherit', 'inherit'] });
    return id;
  };
  const payment = await bank.issue({ Instance, Promise: promise, Request, Targets, Sample });
  const original = archive(payment);
  const { Event, PaidOn, Lines } = payment.Statement.Credit;
  return {
    lines: Lines as { Line: string; Assignment: string; Reference: string; Cents: number }[],
    event: Event as string,
    day: PaidOn as string,
    reference: Lines[0].Reference as string,
    amount: Lines[0].Cents as number,
    credit() { return deliver(original); },
    async income() {
      const record = await tax.issue({ Instance, Promise: promise, PaymentEvent: Event, Sample });
      return deliver(archive(record));
    },
  };
}
