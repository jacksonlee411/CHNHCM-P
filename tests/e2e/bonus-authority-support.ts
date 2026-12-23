import { execFileSync } from 'node:child_process';
import { generateKeyPairSync, randomUUID, sign, type KeyObject } from 'node:crypto';
import { existsSync, readFileSync, writeFileSync, renameSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, type Page } from './fixtures';

// Two independent synthetic organizations, outside the application, issue
// explicit decisions against the actual authorized statement. Never write a
// payroll or statutory row here. All keys remain private to this test process.
export function bonusAuthorities(instance: string, person: string, period: string, authority: string, assignments: string[]) {
  const cwd = resolve(import.meta.dirname, '../..');
  const file = execFileSync('python3', ['-B', '-c', [
    'import sys, os',
    'sys.path.insert(0, "scripts")',
    'import local_runtime as r',
    'if not r.temporary_profile() or r.PROFILE != os.environ.get("CHNHCM_LOCAL_PROFILE"): sys.exit(1)',
    'print(r.STATE / "synthetic-bonus-register.json")',
  ].join('\n')], { cwd, encoding: 'utf8' }).trim();
  const book = existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) :
    { Edition: 0, Withdrawals: [], Appointments: [], Originals: [] };
  const deploy = () => {
    book.Edition++;
    const next = file + '.' + randomUUID();
    writeFileSync(next, JSON.stringify(book), { mode: 0o600, flag: 'wx' });
    renameSync(next, file);
    execFileSync('python3', ['scripts/local-bu.py', 'restart-api', '--keep-build'], {
      cwd, timeout: 120000, stdio: 'pipe', env: { ...process.env, CHNHCM_BONUS_AUTHORITY_FILE: file },
    });
  };
  const privateKeys = new Map<string, KeyObject>();
  for (const post of assignments) {
    for (const role of ['withholding', 'contribution']) {
      const keys = generateKeyPairSync('ed25519');
      const office = { Appointment: randomUUID(), Authority: authority, Assignment: post, Region: '上海合成样本' };
      privateKeys.set(office.Appointment, keys.privateKey);
      book.Appointments.push({
        Instance: instance, Person: person, Period: period, Month: '2027-08', Role: role,
        Posts: [post], Office: office, Issuer: randomUUID(), From: '2020-01-01T00:00:00Z',
        Until: '2099-01-01T00:00:00Z', PublicKey: Buffer.from(keys.publicKey.export({ format: 'jwk' }).x!, 'base64url').toString('base64'),
        RevokedAt: '',
      });
    }
  }
  deploy();
  let version = 0;
  return async (page: Page, post: string, gross: number) => {
    const opener = page.getByRole('button', { name: '核对单发依据', exact: true });
    await opener.press('Enter');
    const dialog = page.getByRole('dialog', { name: '核对单发依据' });
    await expect(dialog.getByText(/应发合计/)).toBeVisible();
    const [file] = await Promise.all([
      page.waitForEvent('download'),
      dialog.getByRole('button', { name: '下载核对清单' }).press('Enter'),
    ]);
    const { facts, digest } = JSON.parse(readFileSync(await file.path(), 'utf8'));
    await file.delete();
    expect(digest).toMatch(/^[0-9a-f]{64}$/);
    expect(facts.person).toBe(person);
    expect(facts.period).toBe(period);
    expect(facts.grossCents).toBe(gross);
    expect(facts.after.some((line: {payerUses: unknown[]}) => line.payerUses.length > 0)).toBeTruthy();
    expect(await dialog.evaluate(e => e.scrollWidth <= e.clientWidth)).toBe(true);
    await dialog.getByRole('button', { name: '关闭', exact: true }).press('Enter');
    await expect(opener).toBeFocused();
    console.log('已从页面下载 %s 核对清单，工资行 %d 条', facts.month, facts.after.length);
    const pair = randomUUID(), tax = randomUUID(), fee = randomUUID();
    version++;
    for (const role of ['withholding', 'contribution']) {
      const office = facts[role], withholding = role === 'withholding';
      expect(office.assignment).toBe(post);
      expect(office.authority).toBe(authority);
      const decision = {
        Format: 'CHNHCM-separate-1', Instance: instance, Role: role, Appointment: office.appointment,
        Original: withholding ? tax : fee, Version: version, Pair: pair, Other: withholding ? fee : tax,
        Statement: digest, Kind: 'SYNTHETIC', IssuedAt: new Date().toISOString().slice(0, 19) + 'Z',
        ExpiresAt: '2098-12-31T00:00:00Z', Reference: (withholding ? '合成单发扣缴核定 ' : '合成个人缴费核定 ') + pair,
        GrossCents: withholding ? gross : null, AmountCents: 0, EmployerCents: withholding ? null : 0,
        EmployerReference: withholding ? '' : '合成单位缴费核定 ' + pair,
      };
      const signature = sign(null, Buffer.from(JSON.stringify(decision)), privateKeys.get(office.appointment)!);
      book.Originals.push({ Decision: decision, Signature: signature.toString('base64'), RevokedAt: '' });
    }
    deploy();
  };
}

// Lose only the response. The API and transaction run normally. A new visit
// must resolve the pending number without creating another command.
export async function loseBonusReply(page: Page, action: 'prepare' | 'confirm' | 'cancel', label: string,
  suspendHistory?: () => () => void,
) {
  const target = '**/settlement/' + action;
  let key = '', saved = '', submissions = 0, checks = 0;
  const receipt = '**/payroll/command-receipts/*';
  await page.route(receipt, async route => {
    if (!key || !route.request().url().endsWith('/' + key)) return route.fallback();
    checks++;
    if (checks === (action === 'prepare' ? 3 : 1)) return route.abort('failed');
    await route.continue();
  });
  await page.route(target, async route => {
    submissions++;
    const currentKey = route.request().headers()['idempotency-key'];
    if (action === 'prepare' && submissions === 1) {
      key = currentKey;
      return route.abort('failed');
    }
    if (key) expect(currentKey).toBe(key);
    key = currentKey;
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    saved = (await response.json()).id;
    await route.abort('failed');
  });
  try {
    const check = page.getByRole('button', { name: '查看保存结果', exact: true });
    const submit = page.getByRole('button', { name: label, exact: true });
    await expect(submit).toBeEnabled();
    console.log('开始单发失答验证', action);
    await submit.press('Enter');
    if (action === 'prepare') {
      await expect(page.getByText('保存结果尚未确认，请按原请求查看。', {exact: true})).toBeVisible();
      expect(checks).toBe(1);
      expect(key).toBeTruthy();
      await page.reload();
      await expect(check).toHaveAttribute('data-prior-request', key);
      const [notSent] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/command-receipts/' + key)),
        check.press('Enter'),
      ]);
      expect(notSent.status()).toBe(404);
      await expect(page.getByText('尚未取得原请求结果，请关闭后再查。', {exact:true})).toBeVisible();
      await page.getByRole('button', { name: '关闭上次查回结果' }).press('Enter');
      const retry = page.getByRole('button', {name: '按原请求重试' + label, exact:true});
      await expect(retry).toBeEnabled();
      await retry.press('Enter');
    }
    await expect(page.getByText('保存结果尚未确认，请按原请求查看。', { exact: true })).toBeVisible({ timeout: 45000 });
    await expect(check).toBeEnabled();
    expect(checks).toBe(action === 'prepare' ? 3 : 1);
    expect(key).toBeTruthy();
    expect(saved).toBeTruthy();
    await expect(page.getByRole('button', {name: '按原请求重试' + label, exact: true})).toHaveCount(0);
    if (suspendHistory) {
      // Simulate a real loss of read access while the editor still displays
      // the saved candidate. The receipt and the next read must come from Go.
      const url = page.url();
      const gross = page.getByText(/18,000\.00/);
      await expect(gross.first()).toBeVisible();
      const resume = suspendHistory();
      try {
        const [denied, hidden] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'GET' &&
            /\/payroll\/assignments\/[^/]+\/settlement\?/.test(r.url()) && new URL(r.url()).searchParams.has('periodId')),
          page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/command-receipts/' + key)),
          check.press('Enter'),
        ]);
        expect(hidden.status()).toBe(404);
        expect(denied.status()).toBe(403);
        await expect(page.getByRole('button', {name: '重新读取', exact: true})).toBeVisible();
        await expect(gross).toHaveCount(0, {timeout: 45000});
        await expect(page.getByRole('button', {name: '按原请求重试' + label, exact: true})).toHaveCount(0);
        expect(page.url()).toBe(url);
        expect(submissions).toBe(1);
        console.log('同页撤权查回隐藏，已清除原金额，无重发', key);
      } finally {
        resume();
      }
    }
    await page.reload();
    await expect(check).toHaveAttribute('data-prior-request', key);
    await expect(check).toBeEnabled();
    console.log('刷新查回', action, key);
    const [result] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/command-receipts/' + key)),
      check.press('Enter'),
    ]);
    expect(result.status()).toBe(200);
    expect(await result.json()).toMatchObject({ requestId: key, action, original: { id: saved } });
    await expect(page.getByText(new RegExp('已.*' + saved))).toBeVisible();
    expect(submissions).toBe(action === 'prepare' ? 2 : 1);
    expect(checks).toBe((action === 'prepare' ? 4 : 2) + (suspendHistory ? 1 : 0));
    console.log('原号查回', action, key, submissions, checks);
    await page.getByRole('button', { name: '关闭上次查回结果' }).press('Enter');
    await expect(check).toHaveCount(0);
    return saved;
  } finally {
    await page.unroute(target);
    await page.unroute(receipt);
  }
}
