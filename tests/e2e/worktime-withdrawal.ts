import { randomUUID } from 'node:crypto';
import { openPersonnel } from './app-navigation';
import { entry, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { expect, type Page } from './fixtures';
import type { Request, Response, Route, TestInfo } from '@playwright/test';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { settlementOperators } from './payroll226-operators';

async function slotKey(page: Page, scope: string[]) {
  return page.evaluate(async parts => {
    const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(parts.join('/'))));
    return 'chnhcm:withdrawal:' + Array.from(hash, b => b.toString(16).padStart(2, '0')).join('');
  }, scope);
}

// Inspect the committed value from a separate connection, not the component.
function readSlot(page: Page, key: string) {
  return page.evaluate(name => new Promise<{ requestId: string; target: string } | undefined>((resolve, reject) => {
    const open = indexedDB.open('chnhcm-worktime-withdrawals');
    open.onerror = () => reject(open.error);
    open.onsuccess = () => {
      const db = open.result;
      const tx = db.transaction('pending');
      const get = tx.objectStore('pending').get(name);
      tx.oncomplete = () => resolve(get.result);
      tx.onabort = () => reject(tx.error);
      db.close();
    };
  }), key);
}

// Drop only the wake-up for this slot. Keep real locks, reads and writes.
function missNotifications(page: Page, slot: string) {
  return page.addInitScript(key => {
    window.BroadcastChannel = class extends BroadcastChannel {
      constructor(name: string) {
        super(name);
        if (name === key) this.addEventListener('message', e => e.stopImmediatePropagation());
      }
    };
  }, slot);
}

// Simulate a failed logout elsewhere between a real initial read and commit.
// The tab stays mounted. Only the request generation changes.
function interruptInitialRead(key: string) {
  const getAll = IDBObjectStore.prototype.getAll;
  IDBObjectStore.prototype.getAll = function(query, count) {
    const read = getAll.call(this, query, count);
    if (query === key && this.transaction.mode === 'readonly') {
      IDBObjectStore.prototype.getAll = getAll;
      read.addEventListener('success', () => {
        document.documentElement.dataset.interruptedRead = read.result[0]?.requestId ?? 'empty';
        localStorage.setItem('chnhcm-session-generation', 'requests:' + crypto.randomUUID());
      });
    }
    return read;
  };
}

function holdSlot(page: Page, key: string) {
  return page.evaluateHandle(name => new Promise<() => void>(ready => {
    void navigator.locks.request(name, () => new Promise<void>(release => ready(release)));
  }), key);
}

function queued(page: Page, key: string) {
  return page.evaluate(async name =>
    (await navigator.locks.query()).pending?.filter(lock => lock.name === name).length, key);
}

// Hold the same real origin lock until both tabs have computed their bindings
// for the same empty slot. Neither the storage API nor the digest is mocked.
async function raceTabs(page: Page, other: Page, key: string, send: () => Promise<void>) {
  const gate = await holdSlot(page, key);
  try {
    const count = () => queued(page, key);
    await send();
    await expect.poll(count).toBe(1);
    await other.getByRole('button', { name: '确认撤回', exact: true }).press('Enter');
    await expect.poll(count).toBe(2);
    expect(await readSlot(page, key)).toBeUndefined();
  } finally {
    await gate.evaluate(release => release());
    await gate.dispose();
  }
}

export async function checkTimeWithdrawal(admin: Page, kind: 'attendance' | 'absence', zoomed: boolean, info: TestInfo) {
  const absence = kind === 'absence';
  const label = absence ? '无薪缺勤' : '出勤月结';
  const quantity = absence ? 1 : 22;
  const date = '2027-06-14';
  const confirmation = absence ? { days: quantity, dates: [date] } : { days: quantity };
  await signIn(admin);
  await expect(admin.getByRole('heading', { name: '业务单元', exact: true })).toBeVisible();
  const tag = randomUUID().slice(0, 8);
  const person = await seed(admin, true, entry, { name: label + tag, arrival: entry });
  const { assignment } = await postAwardFixture(admin, 'hires', {
    person: person.id, employer: person.employerId, department: person.departmentId,
    job: person.jobId, arrival: entry, notice: '合成任职决定',
  });
  const month = '2027-06';
  const root = 'worktime/assignments/' + assignment + '/' + kind;
  const path = '/api/v1/' + root + '/withdraw';
  const current = '/api/v1/' + root + '?month=' + month;
  const coverage = absence ? undefined : (await postAwardFixture(admin, 'worktime/assignments/' + assignment + '/absence?month=' + month, { days: 0 })).revision;
  const first = await postAwardFixture(admin, root + '?month=' + month, confirmation);
  const workRoles = new Set<string>(), readGrants: string[] = [];
  const users = await settlementOperators(admin, { ...person, assignment }, tag, ['time'], async (key, work) => {
    const value = await work();
    if (key.startsWith('binding-worktime.')) workRoles.add((value as { role: string }).role);
    if (key.startsWith('grant-') && [...workRoles].some(id => key.endsWith('-' + id + '-'))) readGrants.push(String(value));
    return value;
  });
  const width = zoomed ? 1280 : 1440;
  const session = await nativeZoomBrowser(true, width);
  try {
    const page = session.page;
    page.setDefaultTimeout(15_000);
    await signIn(page, users.time!);
    await calibrateDesktopWindow(page, width);
    await session.setZoom(zoomed ? 2 : 1);
    const viewport = await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]);
    expect(viewport).toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
    const { instanceId, subjectId: subject } = (await request(page, 'GET', '/api/v1/session')).body;
    const slot = await slotKey(page, [instanceId, subject, assignment, month, kind]);
    const command = (operation: string, fields: object) => postAwardFixture(admin, 'access/commands', {
      instanceId, requestId: randomUUID(), operation, ...fields,
    });
    const issue = async (name: string) => {
      const { target: role } = await command('role.add', {
        version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['worktime.' + kind + '.withdraw'] },
        newScope: { kind: 'scope', name: name + '范围', targetKind: 'payroll_source_assignment', targetId: assignment },
        newFields: { kind: 'fields', name: name + '字段', readFields: [] },
      });
      return (await command('grant.issue', { subject, role, configId: role, source: 'duty' })).target;
    };
    await openPersonnel(page);
    const search = page.getByRole('textbox', { name: '姓名或人员编号' });
    await search.fill(person.name);
    await search.press('Enter');
    await page.locator('a[data-object-link][href*="/assignments/' + assignment + '"]')
      .filter({ hasText: person.name }).press('Enter');
    const job = page.getByRole('tab', { name: '职务信息', exact: true });
    if (await job.getAttribute('aria-selected') !== 'true') await job.press('Enter');
    await page.getByLabel('办理所属月').fill(month);
    const link = page.getByRole('link', { name: label, exact: true });
    await expect(link).toHaveAttribute('href', /[?&]month=2027-06(?:&|$)/);
    await page.evaluate(interruptInitialRead, slot);
    await link.press('Enter');
    const button = (name: string) => page.getByRole('button', { name, exact: true });
    const days = page.getByLabel(absence ? '无薪缺勤天数' : '实际出勤天数');
    const dates = page.getByLabel('实际日期');
    const open = button('撤回确认');
    const original = page.getByText(first.revision, { exact: true });
    await expect(page.locator('html')).toHaveAttribute('data-interrupted-read', 'empty');
    await expect(original).toBeVisible();
    await expect(button('更正确认')).toBeVisible();
    await expect(open).toHaveCount(0);
    // A cancelled draft must not be submitted when the empty slot is finally read.
    let draftPosts = 0;
    const watchDraft = (req: Request) => {
      if (req.method() === 'POST' && new URL(req.url()).pathname === '/api/v1/' + root) draftPosts++;
    };
    page.on('request', watchDraft);
    await button('更正确认').press('Enter');
    await days.fill(String(quantity + 1));
    if (absence) await dates.fill(date + '\n2027-06-15');
    const gate = await holdSlot(page, slot);
    try {
      await button('确认保存').press('Enter');
      await expect.poll(() => queued(page, slot)).toBe(1);
      await expect(button('确认保存')).toBeDisabled();
      await button('取消编辑').press('Enter');
      await expect(button('更正确认')).toBeFocused();
    } finally {
      await gate.evaluate(release => release());
      await gate.dispose();
    }
    await page.evaluate(name => navigator.locks.request(name, () => {}), slot);
    await expect(original).toBeVisible();
    expect(draftPosts).toBe(0);
    // Editing while queued invalidates this save without discarding the draft.
    await button('更正确认').press('Enter');
    const editGate = await holdSlot(page, slot);
    try {
      await button('确认保存').press('Enter');
      await expect.poll(() => queued(page, slot)).toBe(1);
      await days.fill('2');
      await dates.fill(date + '\n2027-06-15');
    } finally {
      await editGate.evaluate(release => release());
      await editGate.dispose();
    }
    await expect(button('确认保存')).toBeEnabled();
    await expect(days).toHaveValue('2');
    await expect(dates).toHaveValue(date + '\n2027-06-15');
    expect(draftPosts).toBe(0);
    await button('取消编辑').press('Enter');
    // An aborted read on an already open form cannot authorize a save.
    await button('更正确认').press('Enter');
    await page.evaluate(key => {
      const getAll = IDBObjectStore.prototype.getAll;
      IDBObjectStore.prototype.getAll = function(query, count) {
        const read = getAll.call(this, query, count);
        if (query === key && this.transaction.mode === 'readonly') {
          read.addEventListener('success', () => {
            this.transaction.abort();
            document.documentElement.dataset.readAborted = 'yes';
          });
        }
        return read;
      };
    }, slot);
    await button('确认保存').press('Enter');
    await expect(page.locator('html')).toHaveAttribute('data-read-aborted', 'yes');
    await expect(page.getByText('暂时无法读取撤回进度，请重新加载。', { exact: true })).toBeVisible();
    await button('取消编辑').press('Enter');
    await expect(original).toBeVisible();
    expect((await request(page, 'GET', current)).body.record.revision).toBe(first.revision);
    expect(draftPosts).toBe(0);
    page.off('request', watchDraft);
    const body = { expectedRevision: first.revision };
    const withdraw = (key: string) => request(page, 'POST', path + '?month=' + month, body, key);
    const unauthorizedId = randomUUID();
    expect((await withdraw(unauthorizedId)).status).toBe(403);
    const grant = await issue('撤回' + label + tag);
    await page.reload();
    const dialog = page.getByRole('dialog', { name: '撤回 ' + month + ' ' + label + '确认' });
    const submit = async () => {
      const [response] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST'),
        dialog.getByRole('button', { name: '确认撤回', exact: true }).press('Enter'),
      ]);
      expect(response.request().postDataJSON()).toEqual(body);
      return response;
    };
    let cancellationPosts = 0;
    const countWithdrawals = (req: Request) => {
      if (req.method() === 'POST' && new URL(req.url()).pathname === path) cancellationPosts++;
    };
    page.on('request', countWithdrawals);
    await open.press('Enter');
    const cancel = dialog.getByRole('button', { name: '取消', exact: true });
    const confirm = dialog.getByRole('button', { name: '确认撤回', exact: true });
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(confirm).toBeFocused();
    await page.keyboard.press('Shift+Tab');
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(open).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(open).toBeFocused();
    expect(cancellationPosts).toBe(0);
    page.off('request', countWithdrawals);
    await page.keyboard.press('Enter');
    await expect(dialog).toBeVisible();
    await expect(cancel).toBeFocused();
    await command('grant.revoke', { subject, id: grant, revision: 1 });
    const lookupPrefix = '/api/v1/' + root + '/withdrawals/';
    // The refusal may reach the sender while a second tab is still
    // checking that same request. Delay both real responses in turn.
    const refusal = Promise.withResolvers<string>();
    const releaseRefusal = Promise.withResolvers<void>();
    const checked = Promise.withResolvers<string>();
    const releaseCheck = Promise.withResolvers<void>();
    await page.route(url => url.pathname === path, async route => {
      const response = await route.fetch();
      refusal.resolve(route.request().headers()['idempotency-key']);
      await releaseRefusal.promise;
      await route.fulfill({ response });
    }, { times: 1 });
    const submitting = submit();
    const refusedId = await refusal.promise;
    const waiting = await session.context.newPage();
    await waiting.route(url => url.pathname.startsWith(lookupPrefix), async route => {
      const response = await route.fetch();
      const lookup = await response.json();
      expect(lookup.outcome).toBe('pending');
      checked.resolve(lookup.submissionId);
      await releaseCheck.promise;
      await route.fulfill({ response });
    }, { times: 1 });
    await waiting.goto(page.url());
    expect(await checked.promise).toBe(refusedId);
    expect((await readSlot(waiting, slot))?.requestId).toBe(refusedId);
    await waiting.evaluate(name => {
      const watch = new BroadcastChannel(name);
      watch.onmessage = () => {
        document.documentElement.dataset.releaseSeen = 'yes';
        watch.close();
      };
    }, slot);
    releaseRefusal.resolve();
    const denied = await submitting;
    expect(denied.status()).toBe(403);
    expect(await denied.text()).not.toContain(first.revision);
    await expect(dialog).toBeHidden();
    await expect(waiting.locator('html')).toHaveAttribute('data-release-seen', 'yes');
    expect(await readSlot(waiting, slot)).toBeUndefined();
    releaseCheck.resolve();
    await expect(waiting.getByRole('button', { name: '更正确认', exact: true })).toBeEnabled();
    await expect(waiting.getByRole('button', { name: /查看保存结果|重试保存/ })).toHaveCount(0);
    await waiting.close();
    await page.bringToFront();
    await expect(original).toBeVisible();
    await expect(open).toHaveCount(0);
    expect((await request(page, 'GET', current)).body).toMatchObject({
      canConfirm: true, canWithdraw: false, record: { revision: first.revision, days: quantity },
    });

    const restoredGrant = await issue('恢复本岗撤回' + tag);
    await page.reload();
    // Nothing reached the server. Recover from the immutable original on
    // refresh, or from this page's original request, without auto-posting.
    const queries: string[] = [];
    const writes: string[] = [];
    page.on('request', req => {
      const url = new URL(req.url());
      if (url.pathname.startsWith(lookupPrefix)) queries.push(url.pathname.slice(lookupPrefix.length));
      if (url.pathname === path && req.method() === 'POST') writes.push(req.headers()['idempotency-key']);
    });
    const send = () => dialog.getByRole('button', { name: '确认撤回', exact: true }).press('Enter');
    // Without a cross-tab reservation no command may leave the browser.
    await open.press('Enter');
    await page.evaluate(() => { Object.defineProperty(navigator, 'locks', { value: undefined, configurable: true }); });
    await send();
    await expect(page.getByText('暂时无法保留撤回进度，请重新加载。', { exact: true })).toBeVisible();
    expect(writes).toEqual([]);
    expect(queries).toEqual([]);
    await page.reload();
    // An add can succeed inside a transaction which ultimately rolls back.
    // Inject only this abort. The subsequent real two-tab race is unmodified.
    await open.press('Enter');
    await page.evaluate(key => {
      const add = IDBObjectStore.prototype.add;
      IDBObjectStore.prototype.add = function(value, id) {
        const added = add.call(this, value, id);
        if (id === key) added.addEventListener('success', () => {
          this.transaction.abort();
          document.documentElement.dataset.claimAborted = 'yes';
        });
        return added;
      };
    }, slot);
    await send();
    await expect(page.locator('html')).toHaveAttribute('data-claim-aborted', 'yes');
    await expect(page.getByText('暂时无法保留撤回进度，请重新加载。', { exact: true })).toBeVisible();
    expect(await readSlot(page, slot)).toBeUndefined();
    expect(writes).toEqual([]);
    expect(queries).toEqual([]);
    await page.reload();
    await expect(original).toBeVisible();
    await page.route(url => url.pathname === path, route => route.abort('failed'), { times: 1 });
    await open.press('Enter');
    await send();
    const retry = button('重试保存');
    const check = button('查看保存结果');
    await expect(retry).toBeEnabled();
    expect(writes).toHaveLength(1);
    expect(queries).toEqual(writes);
    await expect(open).toHaveCount(0);
    await expect(button('更正确认')).toHaveCount(0);
    if (absence) {
      // Re-enter with the original identity still pending. Do this before
      // opening the separate page whose delayed lookup must stay current.
      const recovering = await session.context.newPage();
      await recovering.addInitScript(interruptInitialRead, slot);
      const recoveredQueries: string[] = [], recoveredPosts: string[] = [];
      recovering.on('request', req => {
        const pathname = new URL(req.url()).pathname;
        if (pathname.startsWith(lookupPrefix)) recoveredQueries.push(pathname.slice(lookupPrefix.length));
        if (pathname === path && req.method() === 'POST') recoveredPosts.push(req.headers()['idempotency-key']);
      });
      await recovering.goto(page.url());
      await expect(recovering.locator('html')).toHaveAttribute('data-interrupted-read', writes[0]);
      await expect(recovering.getByRole('button', { name: '重试保存', exact: true })).toBeEnabled();
      expect(recoveredQueries).toEqual([writes[0]]);
      expect(recoveredPosts).toEqual([]);
      await recovering.close();
      await page.bringToFront();
    }
    const delayed = absence && zoomed ? await session.context.newPage() : undefined;
    const releaseOld = Promise.withResolvers<void>();
    if (delayed) {
      const started = Promise.withResolvers<void>();
      await delayed.route(url => url.pathname.startsWith(lookupPrefix), async route => {
        started.resolve();
        await releaseOld.promise;
        const response = await route.fetch();
        expect((await response.json()).revision).toBeTruthy();
        await route.fulfill({ response });
      }, { times: 1 });
      await delayed.goto(page.url());
      await started.promise;
      await page.bringToFront();
    }
    if (absence) {
      await page.reload();
      await expect(retry).toBeEnabled();
      expect(queries).toEqual([writes[0], writes[0]]);
      expect(writes).toHaveLength(1);
    } else {
      await page.route(url => url.pathname === path, route => route.abort('failed'), { times: 1 });
      await retry.press('Enter');
      await expect(retry).toHaveCount(0);
      await expect(check).toBeEnabled();
      expect(queries).toEqual([writes[0]]);
      await check.press('Enter');
      await expect(retry).toBeEnabled();
      expect(queries).toEqual([writes[0], writes[0]]);
    }
    const [posted] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST'),
      retry.press('Enter'),
    ]);
    expect(posted.request().postDataJSON()).toEqual(body);
    expect(writes).toEqual(Array(absence ? 2 : 3).fill(writes[0]));
    expect(posted.status(), await posted.text()).toBe(200);
    const withdrawn = await posted.json();
    expect(withdrawn).toMatchObject({ previous: first.revision, status: 'withdrawn' });
    expect(withdrawn.days).toBeUndefined();
    await expect(page.getByText('本期确认已撤回。', { exact: true })).toBeFocused();
    await expect(open).toHaveCount(0);
    await button('重新确认').press('Enter');
    await expect(days).toHaveValue('');
    await expect(dates).toHaveValue('');
    const sendConfirmation = () => Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + root && r.request().method() === 'POST'),
      button('确认保存').press('Enter'),
    ]);
    // A real rejection must unlock both controls and preserve both inputs.
    await days.fill('2');
    await dates.fill(date);
    const [invalid] = await sendConfirmation();
    expect(invalid.status()).toBe(422);
    const invalidId = invalid.request().headers()['idempotency-key'];
    expect(invalidId).toBeTruthy();
    await expect(days).toBeEditable();
    await expect(dates).toBeEditable();
    await expect(days).toHaveValue('2');
    await expect(dates).toHaveValue(date);
    await days.fill(String(quantity));
    if (!absence) await dates.fill('');
    const currentEndpoint = (u: URL) => u.pathname === '/api/v1/' + root && !u.searchParams.has('revision');
    const confirmIds: string[] = [];
    const watchConfirmation = (req: Request) => {
      if (req.method() === 'POST' && new URL(req.url()).pathname === '/api/v1/' + root) {
        confirmIds.push(req.headers()['idempotency-key']);
      }
    };
    page.on('request', watchConfirmation);
    let interrupted: { id: string; body: unknown; revision: string } | undefined;
    if (!zoomed) {
      // Fail logout after the real confirmation commits. Its outdated response
      // must not close the draft, report success or leave the controls locked.
      let invalidated = false;
      const invalidateConfirmation = async (route: Route) => {
        if (route.request().method() !== 'POST') return route.continue();
        const response = await route.fetch();
        expect(response.status()).toBe(200);
        await page.evaluate(() => localStorage.setItem('chnhcm-session-generation', 'requests:' + crypto.randomUUID()));
        invalidated = true;
        await route.fulfill({ response });
      };
      await page.route(currentEndpoint, invalidateConfirmation);
      const [stale] = await sendConfirmation();
      await page.unroute(currentEndpoint, invalidateConfirmation);
      expect(invalidated).toBe(true);
      expect(stale.status()).toBe(200);
      interrupted = { id: confirmIds[0], body: stale.request().postDataJSON(), revision: (await stale.json()).revision };
      await expect(button('确认保存')).toBeEnabled();
      await expect(button('取消编辑')).toBeEnabled();
      await expect(days).toBeEditable();
      await expect(dates).toBeEditable();
      await expect(page.getByText('已保存确认修订', { exact: true })).toHaveCount(0);
      await expect(days).toHaveValue(String(quantity));
      await expect(dates).toHaveValue(absence ? date : '');
      expect(confirmIds).toEqual([interrupted.id]);
    }
    // Keep the same session and hold the real receipt after commit. Neither
    // editor can accept input that a successful response would silently clear.
    const held = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
    const holdConfirmation = async (route: Route) => {
      if (route.request().method() !== 'POST') return route.continue();
      const response = await route.fetch();
      held.resolve();
      await release.promise;
      await route.fulfill({ response });
    };
    await page.route(currentEndpoint, holdConfirmation);
    const submitted = sendConfirmation();
    try {
      await Promise.race([held.promise, submitted.then(() => { throw new Error('未截留确认回包'); })]);
      await expect(button('确认保存')).toBeDisabled();
      await expect(button('取消编辑')).toBeDisabled();
      for (const field of [days, dates]) {
        await expect(field).toHaveJSProperty('readOnly', true);
        await field.press('Control+a');
        await field.press('3');
      }
      await expect(days).toHaveValue(String(quantity));
      await expect(dates).toHaveValue(absence ? date : '');
    } finally {
      release.resolve();
    }
    const [saved] = await submitted;
    await page.unroute(currentEndpoint, holdConfirmation);
    page.off('request', watchConfirmation);
    expect(saved.status(), await saved.text()).toBe(200);
    expect(saved.request().postDataJSON()).toEqual({
      days: quantity, dates: absence ? [date] : [], expectedRevision: withdrawn.revision,
    });
    expect(confirmIds).not.toContain(invalidId);
    const latest = await saved.json();
    expect(confirmIds[0]).toBeTruthy();
    expect(confirmIds).toEqual(interrupted ? [interrupted.id, interrupted.id] : [confirmIds[0]]);
    if (interrupted) {
      expect(saved.request().postDataJSON()).toEqual(interrupted.body);
      expect(latest.revision).toBe(interrupted.revision);
    }
    if (absence) {
      expect(saved.request().postDataJSON().dates).toEqual([date]);
      expect(latest.dates).toEqual([date]);
    }
    expect(latest).toMatchObject({ status: 'confirmed', previous: withdrawn.revision, days: quantity });
    await expect(page.getByText(latest.revision, { exact: true })).toBeVisible();
    await expect(days).toHaveCount(0);
    await expect(dates).toHaveCount(0);
    const currentRecord = (await request(page, 'GET', current)).body.record;
    expect(currentRecord).toMatchObject({ revision: latest.revision, days: quantity });
    expect(currentRecord.dates ?? []).toEqual(absence ? [date] : []);
    const key = await posted.request().headerValue('Idempotency-Key');
    expect(key).toBeTruthy();
    const replay = await withdraw(key!);
    expect(replay.status).toBe(200);
    expect(replay.body).toEqual(withdrawn);
    expect((await request(page, 'GET', current)).body.record.revision).toBe(latest.revision);
    const prior = page.getByRole('link', { name: '查看前一修订', exact: true });
    await prior.press('Enter');
    await expect(page.getByText(withdrawn.revision, { exact: true })).toBeVisible();
    await expect(button('重新确认')).toHaveCount(0);
    await prior.press('Enter');
    await expect(original).toBeVisible();
    await expect(page.getByText(quantity + ' 天', { exact: true })).toBeVisible();
    if (absence) await expect(page.getByText(date, { exact: true })).toBeVisible();
    await expect(open).toHaveCount(0);
    await button('返回本次确认').press('Enter');
    await expect(prior).toBeFocused();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await button('返回本次确认').press('Enter');
    await expect(page.getByText(latest.revision, { exact: true })).toBeVisible();

    // Let the other operator confirm again between the committed withdrawal
    // and the first operator receiving the successful HTTP response.
    let concurrent: string | undefined;
    if (absence) {
      await page.route(url => url.pathname === '/api/v1/' + root && url.searchParams.has('revision'), route =>
        route.fulfill({ status: 503, json: { code: 'TEMPORARY', message: '合成原件读取中断' } }), { times: 1 });
    }
    await page.route(url => url.pathname === path, async route => {
      const result = await route.fetch();
      if (result.status() === 200) {
        const receipt = await result.json();
        const next = await postAwardFixture(admin, root + '?month=' + month, {
          ...confirmation, expectedRevision: receipt.revision,
        });
        concurrent = next.revision;
      }
      await route.fulfill({ response: result });
    }, { times: 1 });
    await open.press('Enter');
    const [raced] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST'),
      dialog.getByRole('button', { name: '确认撤回', exact: true }).press('Enter'),
    ]);
    expect(raced.status(), await raced.text()).toBe(200);
    const receipt = await raced.json();
    expect(receipt).toMatchObject({ previous: latest.revision, status: 'withdrawn' });
    expect(concurrent).toBeTruthy();
    await expect(page.getByText(concurrent!, { exact: true })).toBeVisible();
    if (absence) await button('重读撤回结果').press('Enter');
    const exact = page.getByRole('link', { name: '查看本次撤回原件', exact: true });
    await expect(exact).toBeFocused();
    await exact.press('Enter');
    await expect(page.getByText(receipt.revision, { exact: true })).toBeVisible();
    await expect(page.getByText('此修订为撤回记录。', { exact: true })).toBeVisible();
    await expect(open).toHaveCount(0);
    await button('返回本次确认').press('Enter');
    await expect(exact).toBeFocused();
    await expect(exact).toHaveAttribute('href', new RegExp('revision=' + receipt.revision));
    await expect(page.getByText(concurrent!, { exact: true })).toBeVisible();
    // A real withdrawal W has committed and another operator has already
    // confirmed B. Drop the POST response, not the write itself.
    let lost = '', nextHead = '';
    const observedClaim = Promise.withResolvers<void>();
    let withdrawal: Request | undefined;
    let recovery: Promise<Response[]> | undefined;
    // Register before releasing the POST. Only count requests started after
    // the loss or the preceding response, never a stale in-flight read.
    async function attendanceRecovery(requestId: string, target: string) {
      let dropped = false;
      let pending: Request | undefined;
      let readFailure: string | undefined;
      const seen: Response[] = [];
      const failed = (req: Request) => {
        if (req === pending) {
          const code = req.failure()?.errorText;
          readFailure = code && /^net::ERR_[A-Z0-9_]+$/.test(code) ? code : 'transport failure';
        }
        if (req === withdrawal && req.method() === 'POST' && req.headers()['idempotency-key'] === requestId
            && new URL(req.url()).searchParams.get('month') === month) dropped = true;
      };
      const started = (req: Request) => {
        if (!dropped || pending || req.method() !== 'GET') return;
        const url = new URL(req.url());
        if (url.searchParams.get('month') !== month) return;
        if (seen.length === 0) {
          if (url.pathname !== lookupPrefix + requestId || req.headers()['x-withdrawal-target'] !== target) return;
        } else if (seen.length === 1) {
          if (!currentEndpoint(url)) return;
        } else if (url.pathname !== '/api/v1/' + root || url.searchParams.get('revision') !== lost) return;
        pending = req;
      };
      page.on('requestfailed', failed);
      page.on('request', started);
      try {
        await page.waitForResponse(response => {
          if (response.request() !== pending) return false;
          seen.push(response);
          pending = undefined;
          return response.status() !== 200 || seen.length === 3;
        });
      } catch (cause) {
        const stage = dropped ? ['accepted', 'current', 'original'][seen.length] : 'dropped POST';
        const detail = readFailure ?? (pending ? 'awaiting response' : 'no matching event');
        throw new Error('Attendance withdrawal missing ' + stage + ' (' + detail + ')', { cause });
      } finally {
        page.off('request', started);
        page.off('requestfailed', failed);
      }
      expect(seen.map(r => r.status())).toEqual([200, 200, 200]);
      return seen;
    }
    const priorReads = queries.length, priorWrites = writes.length;
    await page.route(url => url.pathname === path, async route => {
      if (!absence) withdrawal = route.request();
      expect(route.request().postDataJSON()).toEqual({ expectedRevision: concurrent });
      const result = await route.fetch();
      expect(result.status(), await result.text()).toBe(200);
      const saved = await result.json();
      expect(saved.previous).toBe(concurrent);
      lost = saved.revision;
      const next = await postAwardFixture(admin, root + '?month=' + month, {
        ...confirmation, expectedRevision: lost,
      });
      nextHead = next.revision;
      // Attendance immediately resolves the unknown result. Keep its response
      // in flight until the losing tab has observed the committed owner.
      if (!absence) await observedClaim.promise;
      await route.abort('failed');
    }, { times: 1 });
    // Test both automatic resolution and a temporarily unavailable lookup.
    if (absence) {
      await page.route(url => url.pathname.startsWith(lookupPrefix), async route => {
        // Model a failed logout in another tab: invalidate this response's
        // generation without changing the signed-in principal or credentials.
        if (!zoomed) {
          const result = await route.fetch();
          expect(result.status()).toBe(200);
          await page.evaluate(() => localStorage.setItem('chnhcm-session-generation', 'requests:' + crypto.randomUUID()));
          await route.fulfill({ response: result });
        } else {
          await route.fulfill({ status: 503, json: { code: 'TEMPORARY', message: '合成查回中断' } });
        }
      }, { times: 1 });
    }
    const form = absence && !zoomed ? await session.context.newPage() : undefined;
    const confirmations: string[] = [];
    if (form) {
      await missNotifications(form, slot);
      await form.goto(page.url());
      await form.getByRole('button', { name: '更正确认', exact: true }).press('Enter');
      await form.getByLabel('实际日期').fill('2027-06-15');
      form.on('request', req => {
        if (req.method() === 'POST' && new URL(req.url()).pathname === '/api/v1/' + root) confirmations.push(req.url());
      });
    }
    const other = await session.context.newPage();
    const otherPosts: string[] = [];
    if (!zoomed) await missNotifications(other, slot);
    other.on('request', req => {
      if (new URL(req.url()).pathname === path && req.method() === 'POST') otherPosts.push(req.headers()['idempotency-key']);
    });
    await other.goto(page.url());
    await other.getByRole('button', { name: '撤回确认', exact: true }).press('Enter');
    await page.bringToFront();
    await expect(page.getByText(concurrent!, { exact: true })).toBeVisible();
    await open.press('Enter');
    let competing = '';
    try {
      await raceTabs(page, other, slot, send);
      await expect(other.getByRole('button', { name: '查看保存结果', exact: true })).toBeEnabled();
      await expect.poll(() => writes.length).toBe(priorWrites + 1);
      expect(otherPosts).toEqual([]);
      const target = await other.evaluate(async parts => {
        const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(parts.join('/')));
        return Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2, '0')).join('');
      }, ['withdraw', instanceId, subject, writes[priorWrites], assignment, month, kind, concurrent]);
      const binding = { requestId: writes[priorWrites], target };
      expect(await readSlot(page, slot)).toEqual(binding);
      expect(await readSlot(other, slot)).toEqual(binding);
      if (!absence) recovery = attendanceRecovery(binding.requestId, binding.target);
    } finally {
      observedClaim.resolve();
    }
    if (absence) {
      await expect(check).toBeEnabled();
      expect(otherPosts).toEqual([]);
      // An independent late command cannot replace the winning request.
      competing = randomUUID();
      expect((await request(other, 'POST', path + '?month=' + month, { expectedRevision: concurrent }, competing)).status).toBe(409);
      expect(otherPosts).toEqual([competing]);
      expect((await readSlot(other, slot))?.requestId).toBe(writes[priorWrites]);
      await other.close();
      if (delayed) {
        releaseOld.resolve();
        await expect(delayed.getByRole('button', { name: '查看保存结果', exact: true })).toBeEnabled();
        await expect(delayed.getByRole('button', { name: '更正确认', exact: true })).toHaveCount(0);
        expect((await readSlot(delayed, slot))?.requestId).toBe(writes[priorWrites]);
        await delayed.close();
      }
      if (form) {
        await form.getByRole('button', { name: '确认保存', exact: true }).press('Enter');
        await expect(form.getByRole('button', { name: '查看保存结果', exact: true })).toBeEnabled();
        expect(confirmations).toEqual([]);
        await form.close();
      }
      await expect(check).toBeEnabled();
      await expect(retry).toHaveCount(0);
      await expect(open).toHaveCount(0);
      await expect(button('更正确认')).toHaveCount(0);
      expect(queries).toHaveLength(priorReads + 1);
      await command('grant.revoke', { subject, id: restoredGrant, revision: 1 });
      if (zoomed) await page.reload();
      else await check.press('Enter');
    }
    const recovered = recovery && await recovery;
    await expect(exact).toBeFocused();
    if (!absence) {
      const [lookup, head, original] = recovered!;
      expect(await lookup.json()).toMatchObject({ submissionId: writes[priorWrites], outcome: 'accepted', revision: lost });
      expect((await head.json()).record).toMatchObject({ revision: nextHead, previous: lost, status: 'confirmed' });
      expect((await original.json()).record).toMatchObject({ revision: lost, previous: concurrent, status: 'withdrawn' });
      expect(otherPosts).toEqual([]);
      await other.close();
    }
    expect(await readSlot(page, slot)).toBeUndefined();
    expect(lost).toBeTruthy();
    expect(nextHead).toBeTruthy();
    const lostRequest = writes[priorWrites];
    expect(writes).toHaveLength(priorWrites + 1);
    expect(queries.slice(priorReads)).toEqual(absence ? [lostRequest, lostRequest] : [lostRequest]);
    await expect(page.getByText(nextHead, { exact: true })).toBeVisible();
    await expect(exact).toHaveAttribute('href', new RegExp('revision=' + lost));
    await exact.press('Enter');
    await expect(page.getByText(lost, { exact: true })).toBeVisible();
    await expect(open).toHaveCount(0);
    expect((await request(page, 'GET', current)).body.record).toMatchObject({
      revision: nextHead, previous: lost, status: 'confirmed', days: quantity,
    });
    if (!absence) {
      await prior.press('Enter');
      await expect(page.getByText(concurrent!, { exact: true })).toBeVisible();
      const covered = page.getByRole('link', { name: '查看覆盖的缺勤原件', exact: true });
      await covered.press('Enter');
      await expect(page.getByText(coverage, { exact: true })).toBeVisible();
      await button('返回出勤月结').press('Enter');
      await expect(covered).toBeFocused();
      // Only the linked absence loses read access. W itself is still readable.
      // A remount may read this revision more than once. Deny the whole visit.
      const coveredRead = (url: URL) => url.pathname === '/api/v1/worktime/assignments/' + assignment + '/absence'
        && url.searchParams.get('revision') === coverage;
      await page.route(coveredRead,
        route => route.fulfill({ status: 403, json: { code: 'FORBIDDEN', message: '合成缺勤原件不可读' } }));
      await covered.press('Enter');
      await expect(page.locator('#settlement-read-error')).toBeVisible();
      await expect(page.getByText(coverage, { exact: true })).toHaveCount(0);
      expect((await request(page, 'GET', current + '&revision=' + lost)).status).toBe(200);
      await button('返回出勤月结').press('Enter');
      await expect(covered).toBeFocused();
      await page.unroute(coveredRead);
      await button('返回本次确认').press('Enter');
      await expect(prior).toBeFocused();
      await expect(page.getByText(lost, { exact: true })).toBeVisible();
    }
    // C replaces B while W is open. Returning to the generic previous
    // revision of C would focus B, not the W that opened this history entry.
    const correction = await postAwardFixture(admin, root + '?month=' + month, {
      expectedRevision: nextHead, days: quantity + 1, ...(absence ? { dates: [date, '2027-06-15'] } : {}),
    });
    expect(correction).toMatchObject({ previous: nextHead, status: 'confirmed', days: quantity + 1 });
    if (zoomed) await page.goBack();
    else await button('返回本次确认').press('Enter');
    await expect(page.getByText(correction.revision, { exact: true })).toBeVisible();
    await expect(prior).toHaveAttribute('href', new RegExp('revision=' + nextHead));
    await expect(exact).toHaveAttribute('href', new RegExp('revision=' + lost));
    await expect(exact).toBeFocused();
    if (absence) await expect(open).toHaveCount(0);
    expect(writes).toHaveLength(priorWrites + 1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await exact.press('Enter');
    await expect(page.getByText(lost, { exact: true })).toBeVisible();
    if (absence) {
      expect(workRoles.size).toBe(2);
      expect(new Set(readGrants).size).toBe(2);
      for (const id of readGrants) await command('grant.revoke', { subject, id, revision: 1 });
      expect((await request(page, 'GET', current + '&revision=' + lost)).status).toBe(403);
    } else {
      // Simulate narrower history rights with the current record still readable.
      await page.route(url => url.pathname === '/api/v1/' + root && url.searchParams.get('revision') === lost, route =>
        route.fulfill({ status: 403, json: { code: 'FORBIDDEN', message: '合成原件不可读' } }));
    }
    await button('返回本次确认').press('Enter');
    await expect(page.locator(absence ? '#settlement-read-error' : '#time-record-heading')).toBeFocused();
    await expect(exact).toHaveCount(0);
    await expect(page.getByText(lost, { exact: true })).toHaveCount(0);
    expect(writes).toHaveLength(priorWrites + 1);
    const pair: { id: string; revision: string; next: string }[] = [];
    if (!absence) {
      // Follow W1 from this entry. Before returning, W2 is committed in
      // another tab and superseded, with its POST and first lookup lost.
      const url = page.url();
      const withdrawAndConfirm = async (actor: Page, previous: string, drop: boolean) => {
        await actor.route(u => u.pathname === path, async route => {
          const response = await route.fetch();
          expect(response.status()).toBe(200);
          const w = await response.json();
          expect(w).toMatchObject({ previous, status: 'withdrawn' });
          const next = await postAwardFixture(admin, root + '?month=' + month, {
            expectedRevision: w.revision, days: quantity + 1,
          });
          pair.push({ id: route.request().headers()['idempotency-key'], revision: w.revision, next: next.revision });
          if (drop) await route.abort('failed');
          else await route.fulfill({ response });
        }, { times: 1 });
        await actor.getByRole('button', { name: '撤回确认', exact: true }).press('Enter');
        await actor.getByRole('button', { name: '确认撤回', exact: true }).press('Enter');
      };
      await withdrawAndConfirm(page, correction.revision, false);
      await expect(exact).toBeFocused();
      await exact.press('Enter');
      await expect(page.getByText(pair[0].revision, { exact: true })).toBeVisible();
      const actor = await session.context.newPage();
      await actor.route(u => u.pathname.startsWith(lookupPrefix), route =>
        route.fulfill({ status: 503, json: { code: 'TEMPORARY', message: '合成第二笔读取中断' } }), { times: 1 });
      await actor.goto(url);
      await withdrawAndConfirm(actor, pair[0].next, true);
      await expect(actor.getByRole('button', { name: '查看保存结果', exact: true })).toBeEnabled();
      await actor.close();
      await page.bringToFront();
      const [one, two] = pair;
      const releaseFirst = Promise.withResolvers<void>();
      const isFirst = (u: URL) => u.pathname === '/api/v1/' + root && u.searchParams.get('revision') === one.revision;
      await page.route(isFirst, async route => {
        await releaseFirst.promise;
        await route.continue();
      });
      const second = page.getByRole('link', { name: '查看另一次撤回原件', exact: true });
      try {
        await button('返回本次确认').press('Enter');
        await expect(second).toHaveAttribute('href', new RegExp('revision=' + two.revision));
        expect(queries.at(-1)).toBe(two.id);
      } finally {
        releaseFirst.resolve();
      }
      await expect(exact).toBeFocused();
      await page.unroute(isFirst);
      await expect(exact).toHaveAttribute('href', new RegExp('revision=' + one.revision));
      await expect(page.getByText(two.next, { exact: true })).toBeVisible();
      for (const [trigger, item] of [[second, two], [exact, one]] as const) {
        await trigger.press('Enter');
        await expect(page.getByText(item.revision, { exact: true })).toBeVisible();
        const unrelated = item === one ? two : one;
        const held = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
        const unrelatedRead = (u: URL) => u.pathname === '/api/v1/' + root && u.searchParams.get('revision') === unrelated.revision;
        await page.route(unrelatedRead, async route => {
          held.resolve();
          await release.promise;
          await route.continue();
        });
        try {
          await button('返回本次确认').press('Enter');
          await held.promise;
          await expect(trigger).toBeFocused();
        } finally {
          release.resolve();
          await page.unroute(unrelatedRead);
        }
        await expect(trigger === second ? exact : second).toBeVisible();
        await expect(trigger).toBeFocused();
      }
    }
    await info.attach(label + '撤回与重确认', {
      body: JSON.stringify({ viewport, assignment, month, original: first.revision,
        withdrawal: withdrawn.revision, confirmed: latest.revision, raced: receipt.revision, concurrent, denied: denied.status(),
        originalRequest: writes[0], lostRequest, lost, nextHead, corrected: correction.revision, coverage, competing,
        unauthorizedId, refusedId, invalidId, pair, writes, queries, otherPosts, draftPosts, confirmIds }),
      contentType: 'application/json',
    });
  } finally {
    await session.close();
  }
}
