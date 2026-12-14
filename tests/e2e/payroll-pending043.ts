import { randomUUID } from 'node:crypto';
import type { APIResponse, Request, Response, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { deskRow, payrollMenu } from './payroll225-support';
import { button, day, focusTab, month, nativeTab, sample, write } from './payroll043-support';
import { select } from './payroll043-cases';
import { visiblePageFocus } from './payroll-paging043';

type Kind = 'input' | 'rule';
type Sample = Awaited<ReturnType<typeof sample>>;
type RecordRef = { id: string; revision: string };
type Submission = { key: string; locator: string; result: RecordRef; command: Record<string, unknown> };
const scopeKey = (x: Sample, kind: Kind) => JSON.stringify(['payroll', x.instanceId, x.subject, kind]);
const endpoint = (kind: Kind) => '/api/v1/payroll/' + (kind === 'rule' ? 'rules' : 'inputs');
const receipt = (kind: Kind, locator: string) => endpoint(kind) + '/receipts/' + locator;
const keyOf = (r: Request) => r.headers()['idempotency-key'];
const label = (kind: Kind) => kind === 'rule' ? '计薪规则' : '一次计薪输入';

export function storedRequests(page: Page, scope: string) {
  return page.evaluate(prefix => Object.keys(localStorage).filter(name =>
    name.startsWith(prefix) && localStorage.getItem(name) === 'pending').map(name => name.slice(prefix.length)).sort(), scope + '/');
}
function lookup(page: Page, kind: Kind, id: string) {
  return page.getByRole(kind === 'rule' ? 'link' : 'button', { name: '查回待确认请求 ' + id, exact: true });
}
async function enter(page: Page, kind: Kind) {
  await page.goto('/');
  await expect(button(page, '退出')).toBeVisible();
  await payrollMenu(page, label(kind));
}

// Only the local locator operation fails. Session and permission checks stay live.
async function failStorage(page: Page, scope: string, operation: 'setItem' | 'removeItem') {
  await page.evaluate(({ prefix, operation }) => {
    const original = Storage.prototype[operation];
    function failOnce(this: Storage, key: string, ...values: string[]) {
      if (this === localStorage && key.startsWith(prefix)) {
        Object.defineProperty(Storage.prototype, operation, { value: original });
        throw new DOMException('storage unavailable', 'QuotaExceededError');
      }
      return Reflect.apply(original, this, [key, ...values]);
    }
    Object.defineProperty(Storage.prototype, operation, { value: failOnce });
  }, { prefix: scope + '/', operation });
}

function gate() {
  let release!: () => void;
  const wait = new Promise<void>(resolve => { release = resolve; });
  return { wait, release };
}

// Pause after the page issues the original request. Release it exactly once
// to Go. We can then delay a real read or drop a real successful write reply.
async function hold(page: Page, method: 'GET' | 'POST', path: string, start: () => Promise<unknown>, tab = '') {
  const send = gate(), deliver = gate();
  function record(event: string, status?: number) {
    if (tab) console.info('043 双页时序', Date.now(), tab, method, path, event, status ?? '');
  }
  const intercepted: Request[] = [];
  let reply: APIResponse | undefined, failure: unknown;
  const handler = async (route: Route) => {
    if (route.request().method() !== method) return route.fallback();
    intercepted.push(route.request());
    if (intercepted.length > 1) return route.fallback();
    record('扣住请求');
    await send.wait;
    try {
      record('发往服务');
      reply = await route.fetch();
      record('收到服务响应', reply.status());
      await deliver.wait;
      if (method === 'GET') await route.fulfill({ response: reply });
      else await route.abort('failed');
    } catch (e) { failure = e; }
  };
  await page.route('**' + path, handler);
  const [r] = await Promise.all([
    page.waitForRequest(q => q.method() === method && new URL(q.url()).pathname === path),
    start(),
    expect.poll(() => intercepted.length, { timeout: 12000 }).toBe(1),
  ]);
  expect(intercepted[0]).toBe(r);
  return {
    r, send: send.release,
    async body() {
      await expect.poll(() => !!reply || !!failure, { timeout: 12000 }).toBe(true);
      if (failure) throw failure;
      expect(intercepted).toHaveLength(1);
      expect(intercepted[0]).toBe(r);
      expect(reply!.status()).toBe(200);
      return reply!.json();
    },
    async finish() {
      const done = method === 'GET' ? page.waitForResponse(res => res.request() === r) :
        page.waitForEvent('requestfailed', { predicate: req => req === r });
      record(method === 'GET' ? '交付回包' : '中断回包');
      deliver.release();
      await done;
      record(method === 'GET' ? '页面响应事件' : '页面收到失败事件');
      await page.unroute('**' + path, handler);
      expect(intercepted).toHaveLength(1);
    },
    release() { send.release(); deliver.release(); },
  };
}

async function checkTrial(admin: Page, x: Sample, rows: Submission[]) {
  await deskRow(admin, x.name, x.term.assignment, month);
  const trial = (await write(admin, '执行试算', 'trials')).result;
  const lines = trial.lines.filter((line: { resultItem: string }) => line.resultItem === 'PAIR');
  expect(trial.gross).toBe('8240.00');
  expect(lines.map((line: { displayAmount: string }) => line.displayAmount)).toEqual(['120.00', '120.00']);
  for (const id of [x.instanceId, trial.id]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  const used = database()(`select t.position, i.input_id, t.input_revision from payroll.trial_calculation t
    join payroll.once_input_revision i on i.instance_id=t.instance_id and i.revision=t.input_revision
    where t.instance_id='${x.instanceId}' and t.trial_id='${trial.id}' order by t.position`)
    .split('\n').map(row => row.split('|'));
  expect(used.map(([n]) => Number(n))).toEqual(lines.map((line: { originalLine: number }) => line.originalLine));
  expect(used.map(([, id, rev]) => id + '/' + rev).sort()).toEqual(
    rows.map(({ result }) => result.id + '/' + result.revision).sort());
  console.info('043 双页采用', trial.id, used.map(row => row.join('/')).join(' '), trial.gross);
}

async function chooseRule(page: Page, code: string) {
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(code, 'i'));
}
async function setup(admin: Page, kind: Kind) {
  const x = await sample(admin);
  if (kind === 'rule') {
    const second = 'B' + x.tag;
    const other = await x.define(second);
    const revokeRead = await x.read();
    const revoke = await x.maintain();
    await x.read(undefined, other.group);
    await x.grant('payroll.rule.maintain', [], ['payrollRule'], x.subject, other.group);
    return { x, revoke, second, revokeRead };
  }
  x.allowAssignment();
  const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: randomUUID(), code: 'PAIR', name: '双页补贴', method: 'FIXED', amount: '100', proration: 'NONE', months: [5] }] });
  const revokeRead = await x.grant('payroll.input.read', fields, []);
  const revoke = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await x.grant('payroll.input.correct', [], fields);
  await x.grant('payroll.input.withdraw', [], []);
  return { x, revoke, second: '', revokeRead };
}

async function draft(page: Page, kind: Kind, code: string) {
  if (kind === 'rule') {
    await chooseRule(page, code);
    await button(page, '新建').press('Enter');
    await page.getByLabel('项目编号').fill('PAIR');
    await page.getByLabel('项目名称').fill('双页补贴');
    await page.getByLabel('固定金额').fill('120');
  } else {
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', /双页补贴/);
    await page.getByLabel('金额（元）').fill('120');
  }
}

async function successor(page: Page, kind: Kind, code: string, prior: RecordRef) {
  if (kind === 'rule') {
    await chooseRule(page, code);
    await page.getByLabel('拟生效日').fill('2027-05-01');
    await button(page, '新增记录').press('Enter');
    await page.getByLabel('固定金额').fill('130');
  } else {
    await page.locator('#correct-' + prior.id).press('Enter');
    await expect(page.getByLabel('金额（元）')).toHaveValue('120');
    await page.getByLabel('金额（元）').fill('130');
  }
}

function assertReceipt(kind: Kind, data: Record<string, unknown>, submitted: Submission) {
  const { key, result: { id, revision } } = submitted;
  expect(data).toMatchObject(kind === 'rule' ? { requestId: key, result: { id, revision } } : { id, revision });
}

async function submitPair(pages: Page[], kind: Kind, x: Sample, second: string, counts: () => number[]) {
  const scope = scopeKey(x, kind), path = endpoint(kind);
  const commit = (page: Page) => button(page, kind === 'rule' ? '保存' : '送交');
  const before = counts();
  const posts: Request[] = [];
  const observe = (r: Request) => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === path) posts.push(r);
  };
  for (const p of pages) p.on('request', observe);
  await expect(commit(pages[0])).toBeEnabled();
  await failStorage(pages[0], scope, 'setItem');
  await commit(pages[0]).press('Enter');
  await expect(pages[0].getByText(/无法在本机记录请求号，本次未提交/)).toBeVisible();
  await expect(pages[0].getByLabel(kind === 'rule' ? '固定金额' : '金额（元）')).toHaveValue('120');
  expect(posts).toHaveLength(0);
  expect(counts()).toEqual(before);
  const [first, tab] = pages;
  const pair = [await hold(first, 'POST', path, () => commit(first).press('Enter'))];
  try {
    // The first command is still in flight. The other open page must pick up
    // the locator without a reload and keep it when the receipt is not yet available.
    const firstKey = keyOf(pair[0].r);
    const firstLocator = kind === 'rule' ? firstKey : 'submit/' + firstKey;
    await expect(lookup(tab, kind, firstKey)).toBeVisible();
    await focusTab(tab, first);
    await expect(lookup(tab, kind, firstKey)).toBeEnabled();
    const [early] = await Promise.all([
      tab.waitForResponse(r => new URL(r.url()).pathname === receipt(kind, firstLocator)),
      lookup(tab, kind, firstKey).press('Enter'),
    ]);
    expect(early.status()).toBe(404);
    await expect(tab.getByText(kind === 'rule' ? /该请求暂时无法查回/ : /暂时无法查回，请保留请求号/)).toBeVisible();
    expect(await storedRequests(tab, scope)).toEqual([firstLocator]);
    await enter(tab, kind);
    await expect(lookup(tab, kind, firstKey)).toBeVisible();
    await draft(tab, kind, second);
    await expect(commit(tab)).toBeEnabled();
    pair.push(await hold(tab, 'POST', path, () => commit(tab).press('Enter')));
    const keys = pair.map(item => keyOf(item.r));
    expect(new Set(keys).size).toBe(2);
    expect(posts).toHaveLength(2);
    for (const p of pages) p.off('request', observe);
    const locators = keys.map(key => kind === 'rule' ? key : 'submit/' + key);
    for (const [index, page] of pages.entries()) {
      expect(keys[index]).toMatch(/^[0-9a-f-]{36}$/);
      await expect.poll(() => storedRequests(page, scope)).toEqual([...locators].sort());
      expect((await request(page, 'GET', receipt(kind, locators[index]))).status).toBe(404);
      expect(await storedRequests(page, scope)).toEqual([...locators].sort());
    }
    expect(counts()).toEqual(before);
    pair.forEach(item => item.send());
    const saved: Submission[] = await Promise.all(pair.map(async (item, i) => ({
      key: keys[i], locator: locators[i], command: item.r.postDataJSON(), result: await item.body(),
    })));
    expect(new Set(saved.map(item => item.result.id)).size).toBe(2);
    expect(new Set(saved.map(item => item.result.revision)).size).toBe(2);
    await Promise.all(pair.map(item => item.finish()));
    for (const page of pages) {
      await expect(page.getByText(/结果待确认，请/)).toBeVisible();
      await page.reload();
      for (const key of keys) await expect(lookup(page, kind, key)).toBeVisible();
    }
    expect(counts()).toEqual(before.map(n => n + 2));
    console.info('043 双页首发', kind, '各1 提前404 提交200后断回包', keys.join('/'),
      saved.map(s => s.result.id + '/' + s.result.revision).join(' '), before.join('/'), counts().join('/'));
    return saved;
  } finally { pair.forEach(item => item.release()); }
}

async function openReceipt(page: Page, kind: Kind, item: Submission, tab: string) {
  const control = lookup(page, kind, item.key);
  await expect(control).toBeEnabled();
  await control.focus();
  await expect(control).toBeFocused();
  expect(await page.evaluate(() => document.hasFocus())).toBe(true);
  const keys = await control.evaluateHandle(node => {
    const observed: { at: number; key: string; trusted: boolean; focused: boolean }[] = [];
    node.addEventListener('keydown', event => {
      if (event instanceof KeyboardEvent) observed.push({ at: Date.now(), key: event.key, trusted: event.isTrusted,
        focused: document.hasFocus() && document.activeElement === node });
    }, { capture: true, once: true });
    return observed;
  });
  try {
    console.info('043 双页目标', Date.now(), tab, item.locator);
    return await hold(page, 'GET', receipt(kind, item.locator), async () => {
      await control.press('Enter');
      const events = await keys.jsonValue();
      console.info('043 双页按键', tab, item.locator, JSON.stringify(events));
      expect(events).toMatchObject([{ key: 'Enter', trusted: true, focused: true }]);
    }, tab);
  } finally { await keys.dispose(); }
}

async function clearPair(pages: Page[], kind: Kind, scope: string, saved: Submission[]) {
  // A damaged legacy list must not hide new locators or prevent exact removal.
  await pages[0].evaluate(k => localStorage.setItem(k, '{'), scope);
  await pages[0].reload();
  await expect(pages[0].getByText('部分旧待查记录无法读取。')).toBeVisible();
  for (const p of pages) {
    for (const item of saved) await expect(lookup(p, kind, item.key)).toBeVisible();
  }
  // Only one tab can receive a real keyboard action at a time. Keep both
  // requests in flight before forwarding either one to the server.
  const reads: Awaited<ReturnType<typeof openReceipt>>[] = [];
  try {
    for (const [i, page] of pages.entries()) {
      await focusTab(page, pages[1 - i]);
      reads.push(await openReceipt(page, kind, saved[i], i === 0 ? '甲页' : '乙页'));
    }
    reads.forEach(item => item.send());
    for (const [index, item] of reads.entries()) assertReceipt(kind, await item.body(), saved[index]);
    expect(await storedRequests(pages[0], scope)).toEqual(saved.map(item => item.locator).sort());
    await reads[0].finish();
    await expect.poll(() => storedRequests(pages[0], scope)).toEqual([saved[1].locator]);
    console.info('043 双页已清甲保留乙', kind, saved[0].key, saved[1].key);
    await reads[1].finish();
    for (const [i, page] of pages.entries()) {
      await expect(page.getByText(saved[i].result.revision, { exact: true })).toBeVisible();
      await expect.poll(() => storedRequests(page, scope)).toEqual([]);
      expect(await page.evaluate(k => localStorage.getItem(k), scope)).toBe('{');
    }
  } finally { reads.forEach(item => item.release()); }
}

async function interleave(page: Page, tab: Page, kind: Kind, x: Sample, saved: Submission[], counts: () => number[]) {
  const scope = scopeKey(x, kind), [a, b] = saved, before = counts();
  // Seed only locators from real receipts, in the previous release's format.
  await focusTab(page, tab);
  await enter(page, kind);
  await focusTab(tab, page);
  await enter(tab, kind);
  await expect(page.getByText('凭请求号查回', { exact: true })).toBeVisible();
  await expect(tab.getByText('凭请求号查回', { exact: true })).toBeVisible();
  // Same-document writes have no storage event. The locator is picked up
  // when the user switches back to the first page.
  await page.evaluate(({ scope, a }) => localStorage.setItem(scope, JSON.stringify([a])), { scope, a: a.locator });
  await expect(lookup(page, kind, a.key)).toHaveCount(0);
  await focusTab(page, tab);
  await expect(lookup(page, kind, a.key)).toBeVisible();
  await expect(lookup(tab, kind, a.key)).toBeVisible();
  await focusTab(tab, page);
  await successor(tab, kind, x.code, a.result);
  await focusTab(page, tab);
  const read = await openReceipt(page, kind, a, '甲页迟返');
  const path = endpoint(kind) + (kind === 'input' ? '/' + a.result.id + '/revisions' : '');
  read.send();
  assertReceipt(kind, await read.body(), a);
  await focusTab(tab, page);
  const submit = button(tab, kind === 'rule' ? '保存' : '送交更正');
  await expect(submit).toBeEnabled();
  const update = await hold(tab, 'POST', path, () => submit.press('Enter'), '乙页后继');
  const key = keyOf(update.r), locator = kind === 'input' ? 'correct/' + key : key;
  let result: RecordRef;
  try {
    expect([a.key, b.key]).not.toContain(key);
    expect(update.r.postDataJSON().expectedRevision).toBe(a.result.revision);
    update.send();
    result = await update.body();
    expect(result.id).toBe(a.result.id);
    expect(result.revision).not.toBe(a.result.revision);
    await read.finish();
    await expect(page.getByText(a.result.revision, { exact: true })).toBeVisible();
    await expect.poll(() => tab.evaluate(k => localStorage.getItem(k), scope + '/' + a.locator)).toBe('cleared');
    expect(await storedRequests(tab, scope)).toEqual([locator]);
    await update.finish();
    await expect(lookup(tab, kind, key)).toBeVisible();
    await expect(lookup(tab, kind, a.key)).toHaveCount(0);
  } finally { read.release(); update.release(); }
  const expected = [before[0], before[1] + 1, before[2] + 1];
  expect(counts()).toEqual(expected);
  assertReceipt(kind, (await request(page, 'GET', receipt(kind, a.locator))).body, a);
  console.info('043 双页增清', kind, a.key, a.result.revision, key, result.revision, before.join('/'), expected.join('/'));

  await focusTab(page, tab);
  await enter(page, kind);
  await expect(lookup(page, kind, key)).toBeVisible();
  // Emulate a still-open old page writing its snapshot after A was cleared.
  await tab.evaluate(({ scope, ids }) => localStorage.setItem(scope, JSON.stringify(ids)),
    { scope, ids: [a.locator, b.locator] });
  await tab.reload();
  await expect(lookup(tab, kind, b.key)).toBeVisible();
  await expect(lookup(tab, kind, a.key)).toHaveCount(0);
  await expect(lookup(tab, kind, key)).toBeVisible();
  await expect(lookup(page, kind, b.key)).toBeVisible();

  // Separate the reload check from the stale-list check. Re-establish the
  // legacy [A] fixture, leaving the actual receipt and all per-key data alone.
  await page.evaluate(({ scope, a }) => localStorage.setItem(scope, JSON.stringify([a])), { scope, a: a.locator });
  await expect(lookup(tab, kind, b.key)).toHaveCount(0);
  await focusTab(page, tab);
  await enter(page, kind);
  await expect(lookup(page, kind, key)).toBeVisible();
  await expect(lookup(page, kind, b.key)).toHaveCount(0);
  await page.getByText('凭请求号查回', { exact: true }).press('Enter');
  await page.getByRole('textbox', { name: kind === 'rule' ? '规则请求号' : '请求号' }).fill(b.key);
  // Same-document writes do not deliver a storage event to the author.
  // The earlier page has a stale list. The other tab must see the update.
  await page.evaluate(({ scope, ids }) => localStorage.setItem(scope, JSON.stringify(ids)),
    { scope, ids: [a.locator, b.locator] });
  await expect(lookup(tab, kind, b.key)).toBeVisible();
  await expect(lookup(tab, kind, a.key)).toHaveCount(0);
  await expect(lookup(tab, kind, key)).toBeVisible();
  await expect(lookup(page, kind, b.key)).toHaveCount(0);
  await expect(lookup(page, kind, key)).toBeVisible();
  expect(await page.evaluate(() => document.hasFocus())).toBe(true);
  console.info('043 双页手录前', kind, b.key, '甲页未见乙，乙页已见乙，丙仍在');
  const [manual] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === receipt(kind, b.locator)),
    button(page, '查回').press('Enter'),
  ]);
  expect(manual.status()).toBe(200);
  assertReceipt(kind, await manual.json(), b);
  await expect(page.getByText(b.result.revision, { exact: true })).toBeVisible();
  await expect.poll(() => tab.evaluate(k => localStorage.getItem(k), scope + '/' + b.locator)).toBe('cleared');
  await expect(lookup(tab, kind, b.key)).toHaveCount(0);
  await expect(lookup(tab, kind, key)).toBeVisible();
  await focusTab(tab, page);
  await tab.reload();
  await expect(lookup(tab, kind, key)).toBeVisible();
  for (const old of saved) await expect(lookup(tab, kind, old.key)).toHaveCount(0);
  await failStorage(tab, scope, 'removeItem');
  await lookup(tab, kind, key).press('Enter');
  await expect(tab.getByText(result.revision, { exact: true })).toBeVisible();
  await expect(tab.getByText('本地待查记录未能清理。')).toBeVisible();
  expect(await storedRequests(tab, scope)).toEqual([locator]);
  await button(tab, '重试本地处理').press('Enter');
  await expect.poll(() => storedRequests(tab, scope)).toEqual([]);
  await expect(tab.getByText('本地待查记录未能清理。')).toHaveCount(0);
  await enter(tab, kind);
  await expect(tab.getByText('凭请求号查回', { exact: true })).toBeVisible();
  await expect(tab.getByText(/^查回待确认请求/)).toHaveCount(0);
  expect(counts()).toEqual(expected);
  console.info('043 双页旧号与手录', kind, a.key, b.key, key, '200 旧号未复活 清理失败重试', counts().join('/'));
}

async function refuseWithFailedCleanup(page: Page, kind: Kind, x: Sample, revoke: () => Promise<unknown>,
  counts: () => number[]) {
  if (kind === 'rule') {
    await chooseRule(page, x.code);
    await button(page, '更正记录').press('Enter');
    await page.getByLabel('固定金额').fill('153');
  } else {
    await draft(page, kind, '');
    await page.getByLabel('金额（元）').fill('153');
  }
  const submit = kind === 'rule' ? '保存' : '送交';
  const scope = scopeKey(x, kind), before = counts();
  await expect(button(page, submit)).toBeEnabled();
  await revoke();
  await failStorage(page, scope, 'removeItem');
  let rejected = '';
  const watch = (r: Response) => {
    if (r.status() === 403 && r.request().method() === 'POST' && new URL(r.url()).pathname === endpoint(kind)) {
      rejected = keyOf(r.request());
    }
  };
  page.on('response', watch);
  const [denied, issued] = await Promise.all([
    write(page, submit, kind === 'rule' ? 'rules' : 'inputs', 403),
    page.waitForRequest(r => {
      if (!rejected || r.method() !== 'GET') return false;
      const url = new URL(r.url());
      return kind === 'rule' ? url.pathname === endpoint(kind) &&
        url.searchParams.get('definitionId') === x.definition.id && url.searchParams.get('businessAt') === day
        : url.pathname === endpoint(kind) + '/access';
    }),
  ]);
  page.off('response', watch);
  expect(rejected).toBe(denied.key);
  const reread = await issued.response();
  if (!reread) throw new Error('拒写后未收到重读响应');
  expect(reread.status()).toBe(200);
  const data = await reread.json();
  if (kind === 'rule') expect(data[0].revision).toBe(denied.command.sourceRevision);
  else {
    expect(data.read).toBe(true);
    expect(data.submit).toBeFalsy();
  }
  await expect(page.getByText('本地待查记录未能清理。')).toBeVisible();
  await expect(button(page, submit)).toHaveCount(0);
  if (kind === 'rule') {
    await expect(page.getByLabel('固定金额')).toBeDisabled();
    await expect(page.getByLabel('固定金额')).toHaveValue('153');
  } else await expect(page.getByText('153 元', { exact: true })).toBeVisible();
  expect(await storedRequests(page, scope)).toEqual([kind === 'rule' ? denied.key : 'submit/' + denied.key]);
  await button(page, '重试本地处理').press('Enter');
  await expect.poll(() => storedRequests(page, scope)).toEqual([]);
  expect(counts()).toEqual(before);
  console.info('043 双页拒写清理', kind, denied.key, '403 现权重读', reread.status(), before.join('/'), counts().join('/'));
}

export const parallelReceipts = (kind: Kind) => async (page: Page, admin: Page) => {
  const { x, revoke, second } = await setup(admin, kind);
  const scope = scopeKey(x, kind);
  const counts = () => x.counts(kind === 'rule' ? 'calculation_program' : 'once_input');
  await signIn(page, x.login);
  await payrollMenu(page, label(kind));
  const tab = await nativeTab(page);
  try {
    await enter(tab, kind);
    await expect(tab.getByText('凭请求号查回', { exact: true })).toBeVisible();
    expect(await tab.evaluate(() => devicePixelRatio)).toBe(await page.evaluate(() => devicePixelRatio));
    await focusTab(page, tab);
    await draft(page, kind, x.code);
    const pages = [page, tab];
    const saved = await submitPair(pages, kind, x, second, counts);
    const after = counts();
    for (const item of saved) {
      const other = await request(admin, 'GET', receipt(kind, item.locator));
      expect([403, 404]).toContain(other.status);
      expect(JSON.stringify(other.body)).not.toContain(item.result.revision);
      const replay = await request(page, 'POST', endpoint(kind), item.command, item.key);
      expect(replay.status).toBe(200);
      expect(replay.body).toMatchObject({ id: item.result.id, revision: item.result.revision });
      expect(counts()).toEqual(after);
      console.info('043 双页重送', kind, item.key, item.command.entryKey ?? item.command.definitionId,
        item.result.id, item.result.revision, '异人', other.status, '重送', replay.status, after.join('/'));
    }
    if (kind === 'input') {
      for (const item of saved) {
        expect(item.command.entryKey).toMatch(/^[0-9a-f-]{36}$/);
        expect(item.command).toMatchObject({ value: { amount: '120' }, directive: 'ADD',
          target: { assignmentId: x.term.assignment, businessAt: day } });
      }
      expect(saved[0].command.entryKey).not.toBe(saved[1].command.entryKey);
      expect(saved[0].command.target).toEqual(saved[1].command.target);
      await checkTrial(admin, x, saved);
    }
    await clearPair(pages, kind, scope, saved);
    expect(counts()).toEqual(after);
    await interleave(page, tab, kind, x, saved, counts);
    await refuseWithFailedCleanup(tab, kind, x, revoke, counts);
  } finally {
    await tab.close();
  }
};

// Visit A on this same history entry every time before looking up B. Merely
// starting with no row opener would miss a stale, still-focusable A link.
export function lookupReturn(kind: Kind) {
  return async (page: Page, admin: Page) => {
    const rule = kind === 'rule';
    const { x, revokeRead } = await setup(admin, kind);
    const counts = () => x.counts(rule ? 'calculation_program' : 'once_input');
    const back = () => button(page, rule ? '返回计薪规则' : '返回').press('Enter');
    const title = page.locator(rule ? '#rules-title' : '#input-title');
    const manual = page.locator(rule ? '#rule-request-lookup' : '#input-request-lookup');
    const number = page.locator('#input-number-lookup');
    const record = (row: RecordRef) => rule ? page.getByText(row.revision, { exact: true }) :
      page.locator('#payroll-result').filter({ hasText: row.revision });
    const save = () => write(page, rule ? '保存' : '送交', rule ? 'rules' : 'inputs');
    await signIn(page, x.login);
    await payrollMenu(page, label(kind));
    await draft(page, kind, x.code);
    const a = await save();
    await expect(record(a.result)).toBeVisible();
    await back();
    if (rule) {
      await button(page, '更正记录').press('Enter');
      await page.getByLabel('固定金额').fill('121');
    } else {
      await draft(page, kind, x.code);
      await page.getByLabel('金额（元）').fill('121');
    }
    const b = await save();
    expect(b.result.revision).not.toBe(a.result.revision);
    if (rule) expect(b.result.previousRevision).toBe(a.result.revision);
    else expect(b.result.id).not.toBe(a.result.id);
    await expect(record(b.result)).toBeVisible();
    await back();
    await expect(manual).toBeVisible();
    const list = page.url(), before = counts();
    const old = page.locator(rule ? '#prior-rule' : '#original-' + a.result.id);
    const visitA = async () => {
      await old.press('Enter');
      await expect(record(a.result)).toBeVisible();
      await back();
      await expect(page).toHaveURL(list);
      await visiblePageFocus(old);
    };
    const enterB = async () => {
      await manual.press('Enter');
      await page.getByRole('textbox', { name: rule ? '规则请求号' : '请求号' }).fill(b.key);
      const [seen] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === receipt(kind, rule ? b.key : 'submit/' + b.key)),
        button(page, '查回').press('Enter'),
      ]);
      expect(seen.status()).toBe(200);
      await expect(record(b.result)).toBeVisible();
    };
    for (const history of [false, true]) {
      await visitA();
      await enterB();
      if (history) await page.goBack();
      else await back();
      await expect(page).toHaveURL(list);
      await visiblePageFocus(manual);
      if (!rule) {
        await visitA();
        await number.press('Enter');
        await page.getByLabel('输入单号').fill(b.result.id);
        await button(page, '查询').press('Enter');
        await expect(page.locator('#original-' + b.result.id)).toBeVisible();
        await expect(old).toHaveCount(0);
        if (history) await page.goBack();
        else await button(page, '返回输入列表').press('Enter');
        await expect(page).toHaveURL(list);
        await visiblePageFocus(number);
      }
    }
    // Restore just B's locator as if its response had been lost. Keep
    // the real request key, successful revision, receipt and grants.
    const scope = scopeKey(x, kind);
    await page.evaluate(key => localStorage.setItem(key, 'pending'),
      scope + '/' + (rule ? b.key : 'submit/' + b.key));
    await page.reload();
    const pending = lookup(page, kind, b.key);
    await expect(pending).toBeVisible();
    await visitA();
    await pending.press('Enter');
    await expect(record(b.result)).toBeVisible();
    await expect.poll(() => storedRequests(page, scope)).toEqual([]);
    await back();
    await expect(page).toHaveURL(list);
    await expect(pending).toHaveCount(0);
    await visiblePageFocus(rule ? title : manual);
    expect(counts()).toEqual(before);
    await visitA();
    if (rule) {
      await button(page, '更正记录').press('Enter');
      await page.getByLabel('固定金额').fill('122');
      const c = await save();
      expect(c.result.previousRevision).toBe(b.result.revision);
      await expect(record(c.result)).toBeVisible();
      await page.goBack();
      await expect(page).toHaveURL(list);
      await visiblePageFocus(title);
      expect(counts()).toEqual([before[0], before[1] + 1, before[2] + 1]);
      console.info('043 规则保存回标题', c.result.id, c.result.revision, counts().join('/'));
    } else {
      await enterB();
      const hold = gate();
      const inputsPath = endpoint(kind);
      const rows = (u: URL) => u.pathname === inputsPath;
      const delayed = async (route: Route) => {
        const result = await route.fetch();
        await hold.wait;
        await route.fulfill({ response: result });
      };
      await page.route(rows, delayed);
      try {
        const [waiting] = await Promise.all([page.waitForRequest(r => rows(new URL(r.url()))), back()]);
        const moved = button(page, '新建');
        await moved.focus();
        await expect(moved).toBeFocused();
        hold.release();
        expect((await waiting.response())?.status()).toBe(200);
        await expect(old).toBeVisible();
        await visiblePageFocus(moved);
      } finally { hold.release(); await page.unroute(rows, delayed); }
      await visitA();
      await enterB();
      await revokeRead();
      const [access] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === inputsPath + '/access'), page.goBack(),
      ]);
      expect(access.status()).toBe(200);
      expect((await access.json()).read).toBeFalsy();
      await expect(manual).toHaveCount(0);
      await expect(old).toHaveCount(0);
      await visiblePageFocus(title);
      expect(counts()).toEqual(before);
    }
    console.info('043 先甲后乙回程', kind, a.result.revision, b.result.revision, b.key, before.join('/'));
  };
}
