import { developmentRemount } from './payroll-receipt-support';
import { execFileSync } from 'node:child_process';
import { generateKeyPairSync, randomUUID, sign, type KeyObject } from 'node:crypto';
import { existsSync, readFileSync, writeFileSync, renameSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, type Page } from './fixtures';
import { withPolicy } from './grants';
import { holdPayrollReply } from './payroll225-support';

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
  activity: () => string, suspendHistory?: () => () => void,
) {
  const target = '**/settlement/' + action;
  let key = '', saved = '', submissions = 0, checks = 0;
  const receipt = '**/payroll/command-receipts/*';
  const pending = () => page.evaluate(value => Object.keys(localStorage).some(k => {
    if (!k.includes('/bonus/')) return false;
    const entries = JSON.parse(localStorage.getItem(k) || '[]');
    return Array.isArray(entries) && entries.some(x => x.submissionId === value);
  }), key);
  const isDesk = (r: import('@playwright/test').Response) => r.request().method() === 'GET' &&
    /^\/api\/v1\/payroll\/assignments\/[^/]+\/settlement$/.test(new URL(r.url()).pathname);
  async function restore() {
    const retained = await pending();
    expect(retained).toBe(true);
    const started = Date.now();
    const [desk] = await Promise.all([page.waitForResponse(isDesk), page.reload()]);
    await desk.finished();
    const still = await pending();
    console.log('单发原号刷新', action, retained, still, desk.status(), Date.now() - started);
    expect(still).toBe(true);
    expect(desk.status()).toBe(200);
  }
  let committed = '', active = '';
  const urls: URL[] = [];
  const observe = (request: import('@playwright/test').Request) => {
    const url = new URL(request.url());
    if (request.method() === 'GET' && /^\/api\/v1\/payroll\/assignments\/[^/]+\/settlement$/.test(url.pathname)) urls.push(url);
  };
  await page.route(receipt, async route => {
    if (!key || !route.request().url().endsWith('/' + key)) return route.fallback();
    checks++;
    if (action === 'prepare' && checks === 1) {
      // Lose focus while the automatic receipt is outstanding. No
      // command reached the server, and only its number may survive.
      await page.evaluate(() => window.dispatchEvent(new Event('blur')));
      return route.abort('failed');
    }
    if (checks === (action === 'prepare' ? 4 : 1)) return route.abort('failed');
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
    active = activity();
    const response = await route.fetch();
    committed = activity();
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
      await expect.poll(() => checks).toBe(1);
      await expect(check).toBeEnabled();
      const [refocused] = await Promise.all([
        page.waitForResponse(isDesk),
        page.evaluate(() => window.dispatchEvent(new Event('focus'))),
      ]);
      expect(refocused.status()).toBe(200);
      await expect(check).toBeEnabled();
      const [absent] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/command-receipts/' + key)),
        check.press('Enter'),
      ]);
      expect(absent.status()).toBe(404);
      await expect(page.getByRole('button', {name: '按原请求重试' + label, exact: true})).toBeEnabled({ timeout: 45000 });
      expect(submissions).toBe(1);
      console.log('未抵达申请失焦后保留原号，可按原输入显式重送');
      expect(key).toBeTruthy();
      await restore();
      await expect(check).toHaveAttribute('data-prior-request', '');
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
    expect(checks).toBe(action === 'prepare' ? 4 : 1);
    expect(key).toBeTruthy();
    expect(saved).toBeTruthy();
    expect(committed).not.toBe(active);
    expect(activity()).toBe(committed);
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
    await restore();
    await expect(check).toHaveAttribute('data-prior-request', '');
    await expect(check).toBeEnabled();
    console.log('刷新查回', action, key);
    const prior = activity();
    page.on('request', observe);
    if (action === 'cancel') {
      // Close while the successful receipt is still in flight. The
      // close refresh is independent of the withdrawn inspection.
      let held = false;
      let late: Promise<import('@playwright/test').Response>;
      const release = Promise.withResolvers<void>();
      await page.route('**/payroll/command-receipts/' + key, async route => {
        try {
          const response = await route.fetch();
          expect(response.status()).toBe(200);
          held = true;
          await release.promise;
          await route.fulfill({ response });
        } catch (error) {
          await route.abort('failed').catch(() => {});
          throw error;
        }
      }, { times: 1 });
      try {
        await check.press('Enter');
        await expect.poll(() => held, {timeout: 45_000}).toBe(true);
        const [close] = await Promise.all([
          page.waitForResponse(isDesk),
          page.getByRole('button', {name: '关闭上次查回结果'}).press('Enter'),
        ]);
        expect(close.status()).toBe(200);
        await close.finished();
        expect(urls).toHaveLength(1);
        expect(urls[0]!.searchParams.get('passive')).toBe('true');
        late = page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/command-receipts/' + key));
      } finally { release.resolve(); }
      await (await late).finished();
      // The editor's inquiry lock has to be released first.
      await expect(check).toBeEnabled();
      await expect(page.getByRole('button', {name: '关闭上次查回结果'})).toHaveCount(0);
      expect(await pending()).toBe(true);
      expect(urls).toHaveLength(1);
      expect(activity()).toBe(prior);
      console.log('单发取消查回提前关闭，关闭刷新一次，迟到成功未查工作台，保留原号');
      urls.length = 0;
    }
    const [result] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/command-receipts/' + key)),
      check.press('Enter'),
    ]);
    expect(result.status()).toBe(200);
    expect(await result.json()).toMatchObject({ requestId: key, action, original: { id: saved } });
    await expect(page.getByText(new RegExp('已.*' + saved))).toBeVisible();
    expect(submissions).toBe(action === 'prepare' ? 2 : 1);
    const remount = await developmentRemount(page);
    expect(checks).toBe((action === 'prepare' ? 5 : 2) + (suspendHistory ? 1 : 0) + remount);
    expect(activity()).toBe(prior);
    expect(urls).toHaveLength(1 + remount);
    console.log('原号查回', action, key, submissions, checks);
    const readBeforeClose = urls.length;
    const [afterClose] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' &&
        /^\/api\/v1\/payroll\/assignments\/[^/]+\/settlement$/.test(new URL(r.url()).pathname)),
      page.getByRole('button', { name: '关闭上次查回结果' }).press('Enter'),
    ]);
    expect(afterClose.status()).toBe(200);
    await afterClose.finished();
    await expect(check).toHaveCount(0);
    expect(urls).toHaveLength(readBeforeClose + 1);
    expect(urls.every(url => url.searchParams.get('passive') === 'true')).toBe(true);
    expect(activity()).toBe(prior);
    console.log('单发原号和自动重读未续期', action, urls.length);
    return saved;
  } finally {
    page.off('request', observe);
    await page.unroute(target);
    await page.unroute(receipt);
  }
}

// Commit the correction and discard its response. Drop the initial
// withdrawal before delivery. Only an explicit second submission may retry.
export async function verifyGrantReceipt(page: Page, action: 'CORRECT' | 'WITHDRAW', activity: () => string) {
  const target = '**/compensation/bonus-cycles/*';
  const correct = action === 'CORRECT';
  const submit = page.getByRole('button', { name: correct ? '保存授予更正' : '确认撤回授予', exact: true });
  const check = page.getByRole('button', { name: '按原号查明本行结果', exact: true });
  const draft = page.getByLabel('撤改依据');
  let key = '', received = '', sent = 0, checked = 0;
  const sheets: URL[] = [];
  const onRequest = (req: import('@playwright/test').Request) => {
    const url = new URL(req.url());
    if (req.method() === 'GET' && /^\/api\/v1\/compensation\/bonus-cycles\/[^/]+$/.test(url.pathname)) sheets.push(url);
    if (req.method() === 'GET' && key && url.pathname.endsWith('/bonus-receipts/' + key)) checked++;
  };
  const before = activity();
  const intercept = async (route: import('@playwright/test').Route) => {
    const req = route.request();
    if (req.method() !== 'POST' || req.postDataJSON()?.action !== action) return route.fallback();
    sent++;
    const number = req.headers()['idempotency-key'];
    expect(number).toBeTruthy();
    console.log('授予动作发出', action, sent, checked);
    if (sent === 1) {
      await expect(draft).toBeDisabled({timeout: 30000});
      key = number;
      if (correct) {
        const res = await route.fetch();
        expect(res.status()).toBe(200);
        received = activity();
        expect(received !== before).toBe(true);
      }
      return route.abort('failed');
    }
    // Revalidation may have hidden the form while reloading the
    // authorized line. On a retry no editable basis may remain.
    await expect(draft.and(page.locator(':enabled'))).toHaveCount(0);
    expect(correct).toBe(false);
    expect(number).toBe(key);
    expect(checked).toBe(2);
    expect(sheets.some(u => u.searchParams.get('passive') === 'true')).toBe(true);
    expect(activity() === before).toBe(true);
    return route.continue();
  };
  // Focus also refreshes unrelated navigation rights. Queue those actual
  // requests separately while measuring this worksheet and its receipt.
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const menus: string[] = [];
  const delayed: Promise<void>[] = [];
  const isolate = async (route: import('@playwright/test').Route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    if (req.method() !== 'GET' || path.startsWith('/api/v1/compensation/bonus-')) return route.fallback();
    menus.push(path);
    const job = gate.then(() => route.fallback());
    delayed.push(job);
    await job;
  };
  page.on('request', onRequest);
  await page.route(target, intercept);
  await page.route('**/api/v1/**', isolate);
  try {
    await submit.press('Enter');
    await expect(check).toBeEnabled({timeout: 45000});
    expect(sent).toBe(1);
    const prior = correct ? received : before;
    const read = () => page.waitForResponse(r => r.request().method() === 'GET' && r.url().endsWith('/bonus-receipts/' + key));
    const worksheet = () => page.waitForResponse(r => r.request().method() === 'GET' &&
      /^\/api\/v1\/compensation\/bonus-cycles\/[^/]+$/.test(new URL(r.url()).pathname));
    const [focused] = await Promise.all([worksheet(), page.evaluate(() => {
      window.dispatchEvent(new Event('blur'));
      window.dispatchEvent(new Event('focus'));
    })]);
    expect(focused.status()).toBe(200);
    await focused.finished();
    expect(activity() === prior).toBe(true);
    await expect(check).toBeEnabled();
    const [receipt, sheet] = await Promise.all([read(), worksheet(), (correct ? submit : check).press('Enter')]);
    expect(receipt.status()).toBe(correct ? 200 : 404);
    await sheet.finished();
    expect(sheet.status()).toBe(200);
    expect(activity() === prior).toBe(true);
    expect(sent).toBe(1);
    if (correct) {
      await expect(check).toHaveCount(0);
      await expect(draft).toHaveCount(0);
    } else {
      await expect(page.getByText('当前查不到原申请，请核对工作表和原输入。')).toBeVisible();
      await expect(submit).toBeEnabled();
      const [missing, saved] = await Promise.all([read(), page.waitForResponse(r =>
        r.request().method() === 'POST' && r.request().headers()['idempotency-key'] === key), submit.press('Enter')]);
      expect(missing.status()).toBe(404);
      expect(saved.status()).toBe(200);
      await expect(draft).toHaveCount(0, { timeout: 45000 });
      expect(activity() !== before).toBe(true);
    }
    expect(sheets.every(u => u.searchParams.get('passive') === 'true')).toBe(true);
    expect(menus.length).toBeGreaterThan(0);
    console.log('授予动作、提交尝试、原号查询、被动工作表及另计的导航查询', action, sent, checked, sheets.length, menus.length);
  } finally {
    release();
    await Promise.all(delayed);
    await page.unroute('**/api/v1/**', isolate);
    page.off('request', onRequest);
    await page.unroute(target, intercept);
  }
}

// Preserve a genuinely unissued correction in the worksheet's own
// session. The business server will still validate all new requests.
export async function loseOldGrant(page: Page, path: string) {
  let prior = '';
  const once = async (route: import('@playwright/test').Route) => {
    const req = route.request();
    if (req.method() !== 'POST') return route.fallback();
    expect(req.postDataJSON().action).toBe('CORRECT');
    prior = req.headers()['idempotency-key'];
    await route.abort('failed');
  };
  await page.route('**'+path,once);
  try {
    await page.getByRole('button',{name:'保存授予更正'}).press('Enter');
    await expect(page.getByRole('button',{name:'按原号查明本行结果'})).toBeVisible();
    expect(prior).toBeTruthy();
  } finally {
    await page.unroute('**'+path,once);
  }
  return prior;
}

export async function separateGrant(page: Page, path: string, prior: string, name: string, suspend: () => () => void) {
  const button = (name: string) => page.getByRole('button',{name,exact:true});
  const send = button('保存授予更正'), independent = button('保留原号，另办本次申请');
  let posts = 0, lookups = 0, current = '', reads = 0, preflight = 0;
  const count = (req: import('@playwright/test').Request) => {
    if (req.method()==='GET' && req.url().endsWith('/bonus-receipts/'+prior)) lookups++;
    if (req.method()==='GET' && new URL(req.url()).pathname===path && new URL(req.url()).searchParams.get('passive')==='true') reads++;
  };
  const loseSuccess = async (route: import('@playwright/test').Route) => {
    const req = route.request();
    if (req.method() !== 'POST') return route.fallback();
    posts++;
    current = req.headers()['idempotency-key'];
    preflight = reads;
    expect(current).not.toBe(prior);
    expect(req.postDataJSON().amountCents).toBe(1600000);
    expect(req.postDataJSON().expectedAllocation).toBeGreaterThan(2);
    const result = await route.fetch();
    expect(result.status()).toBe(200);
    await route.abort('failed');
  };
  await page.route('**'+path,loseSuccess);
  page.on('request',count);
  try {
    await send.press('Enter');
    await expect(independent).toBeEnabled();
    expect([lookups,posts]).toEqual([1,0]);
    // If both numbers cannot be kept, no command may leave the browser.
    await page.evaluate(()=>{
      const save=Storage.prototype.setItem;
      Storage.prototype.setItem=function(k,v) {
        if(k.startsWith('bonus-pending/')){
          Storage.prototype.setItem=save;
          throw new DOMException('storage unavailable');
        }
        return save.call(this,k,v);
      };
    });
    await independent.press('Enter');
    await expect(page.getByText('无法保存待查申请，请检查浏览器存储。',{exact:true})).toBeVisible();
    await expect(button('按原号查明本行结果')).toBeVisible();
    expect([lookups,posts]).toEqual([2,0]);
    await send.press('Enter');
    await expect(independent).toBeEnabled();
    reads = 0;
    await independent.press('Enter');
    await expect.poll(()=>posts).toBe(1);
    await expect(button('查明申请 '+current)).toBeEnabled();
    await expect(button('查明申请 '+prior)).toBeEnabled();
    expect([lookups,posts]).toEqual([4,1]);
    expect(preflight).toBe(1);
    console.log('另办重核、失答后工作表刷新',preflight,reads-preflight);
    // A successful receipt from a previous grant must not retire a
    // locator after the periodic worksheet recheck observes denial.
    const delayed = await holdPayrollReply(page,{method:'GET',path:'/api/v1/compensation/bonus-receipts/'+current});
    await button('查明申请 '+current).press('Enter');
    await delayed.reachedGo();
    await withPolicy(page,async(where,mutate)=>{
      mutate("DELETE FROM access.subject_grant WHERE "+where);
      const denied=await page.waitForResponse(r=>r.request().method()==='GET' && new URL(r.url()).pathname===path && r.status()===403,{timeout:30000});
      await denied.finished();
      await expect(button('重新核对工作表')).toBeVisible();
      await delayed.returnToPage();
      await delayed.returned();
      await expect(button('查明申请 '+current)).toHaveCount(0);
    },'bonus.read');
    await button('重新核对工作表').press('Enter');
    await expect(button('查明申请 '+prior)).toBeEnabled();
    await expect(button('查明申请 '+current)).toBeEnabled();
    console.log('工作表撤读后迟到成功回执未清原号');
    const byRow = await holdPayrollReply(page,{method:'GET',path:'/api/v1/compensation/bonus-receipts/'+current});
    await button('查明申请 '+current).press('Enter');
    await byRow.reachedGo();
    const row = page.getByRole('button').filter({hasText:name});
    const sheet = () => page.waitForResponse(r=>r.request().method()==='GET' && new URL(r.url()).pathname===path && r.status()===200);
    const restore = suspend();
    try {
      const removed = await sheet();
      const {lines} = await removed.json();
      expect(lines.length).toBeGreaterThan(0);
      expect(lines.some((r: {name:string})=>r.name.startsWith(name))).toBe(false);
      await expect(row).toHaveCount(0);
      await byRow.returnToPage();
      await byRow.returned();
      await expect(button('查明申请 '+current)).toHaveCount(0);
    } finally { restore(); }
    await sheet();
    await expect(row).toBeVisible();
    if (!await button('查明申请 '+current).isVisible()) await row.press('Enter');
    await expect(button('查明申请 '+current)).toBeEnabled();
    await expect(button('查明申请 '+prior)).toBeEnabled();
    await expect(page.getByLabel('更正后奖金（元）')).toHaveCount(0);
    expect(posts).toBe(1);
    console.log('工作表仍成功但本行失权，迟到回执未消号，复权两号在、旧稿不回显');
    await button('查明申请 '+current).press('Enter');
    await expect(button('按原号查明本行结果')).toBeEnabled();
    await button('按原号查明本行结果').press('Enter');
    await expect(page.getByText('当前查不到原申请，请核对工作表和原输入。')).toBeVisible();
    expect([lookups,posts]).toEqual([5,1]);
    console.log('原申请未抵达，核新版，存储拒绝时零提交，另办实交失答，双号各自查回',lookups,posts);
  } finally {
    page.off('request',count);
    await page.unroute('**'+path,loseSuccess);
  }
}

export async function checkGrantRights(page: Page, path: string, prior: string) {
  const button = (name: string) => page.getByRole('button',{ name,exact:true });
  const amount = page.getByLabel('更正后奖金（元）');
  const displayed = page.getByText(/分配金额 16,000.00/);
  const check = button('按原号查明本行结果');
  const reload = () => page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === path);
  const refocus = async (status: number) => {
    const [r] = await Promise.all([reload(),page.evaluate(()=>{
      window.dispatchEvent(new Event('blur'));
      window.dispatchEvent(new Event('focus'));
    })]);
    expect(r.status()).toBe(status);
    expect(new URL(r.url()).searchParams.get('passive')).toBe('true');
    await r.finished();
  };
  let posts=0;
  const count=(r: import('@playwright/test').Request) => {
    if (r.method()==='POST' && new URL(r.url()).pathname===path) posts++;
  };
  page.on('request',count);
  try {
    // The second correction committed and its receipt was checked. The
    // unissued first correction remains in this tab across re-entry.
    await page.reload();
    await button('更正原授予').press('Enter');
    await amount.fill('15200');
    await withPolicy(page,async(where,mutate)=>{
      mutate("DELETE FROM access.subject_grant WHERE "+where);
      await refocus(200);
      await expect(displayed).toBeVisible();
      await expect(button('更正原授予')).toHaveCount(0);
      await expect(amount).toHaveCount(0);
      await expect(button('保存授予更正')).toHaveCount(0);
      await expect(check).toBeEnabled();
    },'bonus.grant');
    await refocus(200);
    await button('更正原授予').press('Enter');
    await amount.fill('15100');
    await withPolicy(page,async(where,mutate)=>{
      mutate("DELETE FROM access.subject_grant WHERE "+where);
      const [r]=await Promise.all([
        page.waitForResponse(r=>r.url().endsWith('/bonus-receipts/'+prior)),
        button('保存授予更正').press('Enter'),
      ]);
      expect(r.status()).toBe(403);
      await expect(button('重新核对工作表')).toBeVisible();
      await expect(displayed).toHaveCount(0);
      await expect(amount).toHaveCount(0);
    },'bonus.read');
    await button('重新核对工作表').press('Enter');
    await expect(displayed).toBeVisible();
    await expect(check).toBeEnabled();
    const historyPath=path+'/lines/'+new URL(page.url()).searchParams.get('line')+'/history';
    // On the next timer cycle keep this page focused. Let the real
    // worksheet succeed before revoking only the history read's grant.
    await button('更正原授予').press('Enter');
    await amount.fill('15300');
    const held = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
    const historyRoute = async (route:import('@playwright/test').Route) => {
      held.resolve();
      await release.promise;
      await route.continue();
    };
    await page.route('**'+historyPath,historyRoute,{times:1});
    try {
      const [visible] = await Promise.all([reload(),held.promise]);
      expect(visible.status()).toBe(200);
      await visible.finished();
      await expect(amount).toHaveValue('15300');
      await withPolicy(page,async(where,mutate)=>{
        mutate("DELETE FROM access.subject_grant WHERE "+where);
        const response = page.waitForResponse(r=>new URL(r.url()).pathname===historyPath);
        release.resolve();
        expect((await response).status()).toBe(403);
        await expect(button('重新核对工作表')).toBeVisible();
        await expect(displayed).toHaveCount(0);
        await expect(amount).toHaveCount(0);
        await expect(check).toHaveCount(0);
      },'bonus.read');
    } finally {
      release.resolve();
      await page.unroute('**'+historyPath,historyRoute);
    }
    await button('重新核对工作表').press('Enter');
    await expect(check).toBeEnabled();
    await expect(amount).toHaveCount(0);
    console.log('同页工作表 200 后名单历史 403，隐藏金额并清除编辑');
    const sheet=await holdPayrollReply(page,{method:'GET',path});
    await check.press('Enter');
    await sheet.reachedGo();
    await page.evaluate(()=>window.dispatchEvent(new Event('blur')));
    await expect(displayed).toHaveCount(0);
    await withPolicy(page,async(where,mutate)=>{
      mutate("DELETE FROM access.subject_grant WHERE "+where);
      await sheet.returnToPage();
      await sheet.returned();
      await refocus(403);
      await expect(displayed).toHaveCount(0);
      await expect(page.getByText(/本版授予承接任职/)).toHaveCount(0);
    },'bonus.read');
    await refocus(200);
    await expect(displayed).toBeVisible();
    const history=await holdPayrollReply(page,{method:'GET',path:historyPath});
    await check.press('Enter');
    await history.reachedGo();
    await page.evaluate(()=>window.dispatchEvent(new Event('blur')));
    await withPolicy(page,async(where,mutate)=>{
      mutate("DELETE FROM access.subject_grant WHERE "+where);
      await history.returnToPage();
      await history.returned();
      await refocus(403);
      await expect(displayed).toHaveCount(0);
    },'bonus.read');
    await refocus(200);
    await expect(check).toBeEnabled();
    expect(posts).toBe(0);
    console.log('年奖单撤授予、撤读、查号拒绝及工作表和名单迟答，保留原号，新增提交',posts);
  } finally {
    page.off('request',count);
  }
}
