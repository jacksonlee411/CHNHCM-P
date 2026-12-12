import { randomUUID } from 'node:crypto';
import { openPersonnel } from './app-navigation';
import { entry, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { expect, type Page } from './fixtures';
import type { TestInfo } from '@playwright/test';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { settlementOperators } from './payroll226-operators';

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
  const first = await postAwardFixture(admin, root + '?month=' + month, confirmation);
  const users = await settlementOperators(admin, { ...person, assignment }, tag, ['time'], (_, work) => work());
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
    await link.press('Enter');
    const button = (name: string) => page.getByRole('button', { name, exact: true });
    const open = button('撤回确认');
    const original = page.getByText(first.revision, { exact: true });
    await expect(original).toBeVisible();
    await expect(button('更正确认')).toBeVisible();
    await expect(open).toHaveCount(0);
    const body = { expectedRevision: first.revision };
    const withdraw = (key: string) => request(page, 'POST', path + '?month=' + month, body, key);
    expect((await withdraw(randomUUID())).status).toBe(403);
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
    await open.press('Enter');
    const cancel = dialog.getByRole('button', { name: '取消', exact: true });
    await expect(cancel).toBeFocused();
    await cancel.press('Enter');
    await expect(open).toBeFocused();
    await open.press('Enter');
    await expect(dialog).toBeVisible();
    await command('grant.revoke', { subject, id: grant, revision: 1 });
    const denied = await submit();
    expect(denied.status()).toBe(403);
    expect(await denied.text()).not.toContain(first.revision);
    await expect(dialog).toBeHidden();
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
    const lookupPrefix = '/api/v1/' + root + '/withdrawals/';
    page.on('request', req => {
      const url = new URL(req.url());
      if (url.pathname.startsWith(lookupPrefix)) queries.push(url.pathname.slice(lookupPrefix.length));
      if (url.pathname === path && req.method() === 'POST') writes.push(req.headers()['idempotency-key']);
    });
    await page.route(url => url.pathname === path, route => route.abort('failed'), { times: 1 });
    await open.press('Enter');
    const send = () => dialog.getByRole('button', { name: '确认撤回', exact: true }).press('Enter');
    await send();
    const retry = button('重试保存');
    const check = button('查看保存结果');
    await expect(retry).toBeEnabled();
    expect(writes).toHaveLength(1);
    expect(queries).toEqual(writes);
    await expect(open).toHaveCount(0);
    await expect(button('更正确认')).toHaveCount(0);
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
    const days = page.getByLabel(absence ? '无薪缺勤天数' : '实际出勤天数');
    await expect(days).toHaveValue('');
    await days.fill(String(quantity));
    if (absence) {
      const dates = page.getByLabel('实际日期');
      await expect(dates).toHaveValue('');
      await dates.fill(date);
    }
    const [saved] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + root && r.request().method() === 'POST'),
      button('确认保存').press('Enter'),
    ]);
    expect(saved.status(), await saved.text()).toBe(200);
    const latest = await saved.json();
    if (absence) {
      expect(saved.request().postDataJSON().dates).toEqual([date]);
      expect(latest.dates).toEqual([date]);
    }
    expect(latest).toMatchObject({ status: 'confirmed', previous: withdrawn.revision, days: quantity });
    await expect(page.getByText(latest.revision, { exact: true })).toBeVisible();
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
    await expect(prior).toBeFocused();
    await expect(page.getByText(concurrent!, { exact: true })).toBeVisible();
    // A real withdrawal W has committed and another operator has already
    // confirmed B. Drop the POST response, not the write itself.
    let lost = '', nextHead = '';
    const priorReads = queries.length, priorWrites = writes.length;
    await page.route(url => url.pathname === path, async route => {
      const result = await route.fetch();
      expect(result.status(), await result.text()).toBe(200);
      const saved = await result.json();
      expect(saved.previous).toBe(concurrent);
      lost = saved.revision;
      const next = await postAwardFixture(admin, root + '?month=' + month, {
        ...confirmation, expectedRevision: lost,
      });
      nextHead = next.revision;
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
    await open.press('Enter');
    await send();
    if (absence) {
      await expect(check).toBeEnabled();
      await expect(retry).toHaveCount(0);
      await expect(open).toHaveCount(0);
      await expect(button('更正确认')).toHaveCount(0);
      expect(queries).toHaveLength(priorReads + 1);
      await command('grant.revoke', { subject, id: restoredGrant, revision: 1 });
      if (zoomed) await page.reload();
      else await check.press('Enter');
    }
    await expect(exact).toBeFocused();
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
    await button('返回本次确认').press('Enter');
    await expect(page.getByText(nextHead, { exact: true })).toBeVisible();
    if (absence) await expect(open).toHaveCount(0);
    expect((await request(page, 'GET', current)).body.record).toMatchObject({
      revision: nextHead, previous: lost, status: 'confirmed', days: quantity,
    });
    expect(writes).toHaveLength(priorWrites + 1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await info.attach(label + '撤回与重确认', {
      body: JSON.stringify({ viewport, assignment, month, original: first.revision,
        withdrawal: withdrawn.revision, confirmed: latest.revision, raced: receipt.revision, concurrent, denied: denied.status(),
        originalRequest: writes[0], lostRequest, lost, nextHead, writes, queries }),
      contentType: 'application/json',
    });
  } finally {
    await session.close();
  }
}
