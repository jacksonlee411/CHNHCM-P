import type { TestInfo } from '@playwright/test';
import { writeFile } from 'node:fs/promises';
import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { postAwardFixture } from './compensation214-support';
import { nativeTab, focusTab } from './payroll043-support';
import { deskRow } from './payroll225-support';
import { settlementOperators } from './payroll226-operators';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { calibrateDesktopWindow, captureDesktopWindow, nativeZoomBrowser, native200Test } from './native-zoom-support';

import { prepareLegacyAssessments, month } from './payroll-history-support';
const link = (page: Page, name: string) => page.getByRole('link', { name, exact: true });
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const oldTaxPath = (assignment: string) => '/api/v1/tax/assignments/' + assignment + '/assessment';

async function checkReturn(page: Page, name: string, assignment: string) {
  await deskRow(page, name, assignment, month);
  const row = new URL(page.url());
  const control = link(page, '工资封存与更正');
  await control.press('Enter');
  const source = link(page, '税务评估');
  await expect(source).toBeVisible();
  const desk = page.url();
  const assessment = new URL((await source.getAttribute('href'))!, desk);
  expect(assessment.searchParams.get('assignment')).toBe(assignment);
  const returnDesk = button(page, '返回工资封存与更正');
  const returnRow = button(page, '返回工资工作台');
  await source.focus();
  await page.keyboard.press('Tab');
  await expect(link(page, '参缴义务')).toBeFocused();
  await page.keyboard.press('Shift+Tab');
  await expect(source).toBeFocused();
  await source.press('Enter');
  await expect(page.getByText('税区', { exact: true })).toBeVisible();
  await expect(page.getByText('0.00 元', { exact: true })).toBeVisible();
  await expect(page.getByText(/四月更正版/)).toBeVisible();
  await expect(button(page, '更正税务评估')).toHaveCount(0);
  await expect(page.getByLabel('税额（元）')).toHaveCount(0);
  await returnDesk.press('Enter');
  await expect(source).toBeFocused();
  await expect(source).toBeInViewport();

  // Hold the real read after it reached the server. The operator has moved on.
  const path = '/api/v1/payroll/assignments/' + assignment + '/settlement';
  await source.press('Enter');
  await expect(page.getByText('税区', { exact: true })).toBeVisible();
  const held = Promise.withResolvers<void>(), resume = Promise.withResolvers<void>();
  await page.route(url => url.pathname === path, async route => {
    const response = await route.fetch();
    held.resolve();
    await resume.promise;
    await route.fulfill({ response });
  }, { times: 1 });
  try {
    await page.goBack();
    await held.promise;
    await returnRow.focus();
    await expect(returnRow).toBeFocused();
  } finally { resume.resolve(); }
  await expect(source).toBeVisible();
  await expect(returnRow).toBeFocused();
  await returnRow.press('Enter');
  await expect(control).toBeFocused();
  await expect(control).toBeInViewport();
  await expect(page).toHaveURL(row.href);
  await returnRow.press('Enter');
  const term = page.locator('a[data-object-link][href*="' + assignment + '"]');
  await expect(term).toBeFocused();
  await expect(term).toBeInViewport();
  await expect(page.getByLabel('姓名或人员编号')).toHaveValue(name);
  for (const key of ['ref', 'period', 'primary', 'sort', 'page', 'pageSize']) {
    expect(new URL(page.url()).searchParams.get(key)).toBe(row.searchParams.get(key));
  }
  return { desk, assessment };
}

async function checkBookmarks(page: Page, desk: string, assessment: URL, assignment: string, revision: string) {
  const reads: string[] = [];
  page.on('request', r => {
    if (new URL(r.url()).pathname === oldTaxPath(assignment) || r.url().includes('/settlement?periodId=')) reads.push(r.method());
  });
  for (const target of [desk + '&assignment=' + assignment, desk + '&task=tax',
    desk + '&result=A&result=B', assessment.href + '&month=' + month]) {
    await page.goto(target);
    await expect(page.getByRole('alert').filter({ hasText: '无法定位所选工资记录' })).toBeVisible();
    await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
  }
  expect(reads).toEqual([]);
  await page.goto(desk + '&result=' + randomUUID());
  await expect(page.getByRole('alert').filter({ hasText: '已失效或无法查看' })).toBeVisible();
  await expect(button(page, '准备正式封存')).toHaveCount(0);
  await expect(link(page, '税务评估')).toHaveCount(0);
  assessment.searchParams.set('revision', revision);
  await page.goto(assessment.href);
  await expect(page.getByText(revision, { exact: true })).toBeVisible();
  await expect(page.getByText(/四月首版/)).toBeVisible();
  await expect(page.getByText(/四月更正版/)).toHaveCount(0);
  await expect(button(page, '更正税务评估')).toHaveCount(0);
  expect(reads.every(method => method === 'GET')).toBe(true);
}

for (const zoomed of [false, true]) {
  test('040 工资菜单查历史税区、迟到回包、原岗返回及撤读 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: manager }, info) => {
      test.setTimeout(240_000);
      const tag = randomUUID().slice(0, 8);
      const name = '工资查回' + tag;
      const { sample, tax, contribution } = await prepareLegacyAssessments(manager, name);
      const { assignment } = sample;
      const { revision } = tax.first;
      const width = zoomed ? 1280 : 1440;
      const native = await nativeZoomBrowser(true, width);
      const page = native.page;
      try {
        page.setDefaultTimeout(15000);
        await signIn(page);
        await calibrateDesktopWindow(page, width);
        await native.setZoom(zoomed ? 2 : 1);
        const viewport = await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]);
        expect(viewport).toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
        const { desk, assessment } = await checkReturn(page, name, assignment);
        await checkBookmarks(page, desk, assessment, assignment, revision);
        const evidence = info.outputPath('original-tax-' + width + '.png');
        await captureDesktopWindow(page, evidence, width, 900);
        await info.attach('040 原税务评估' + (zoomed ? '原生 200%' : '1440×900'), { path: evidence, contentType: 'image/png' });
        const contributionOriginal = new URL(assessment);
        contributionOriginal.searchParams.set('task', 'contribution');
        contributionOriginal.searchParams.set('revision', contribution.first.revision);
        await page.goto(contributionOriginal.href);
        await expect(page.getByText(contribution.first.revision, { exact: true })).toBeVisible();
        await expect(page.getByText('参缴地', { exact: true })).toBeVisible();
        await expect(page.getByText('税区', { exact: true })).toHaveCount(0);
        await expect(page.getByText('0.00 元', { exact: true })).toHaveCount(2);
        await button(page, '退出').click();
        await expect(page.getByLabel('登录名')).toBeVisible();
        const grants = new Map<string, string>();
        const accounts = await settlementOperators(manager, sample, tag, ['tax'], async (key, work) => {
          const value = await work();
          if (key.startsWith('grant-') && typeof value === 'string') grants.set(key, value);
          return value;
        });
        await signIn(page, accounts.tax!);
        const { instanceId, subjectId: subject } = (await request(page, 'GET', '/api/v1/session')).body;
        await page.goto(assessment.href);
        await expect(page.getByText(revision, { exact: true })).toBeVisible();
        const other = await nativeTab(page);
        await focusTab(other, page);
        expect(grants.size).toBeGreaterThan(0);
        for (const id of grants.values()) {
          await postAwardFixture(manager, 'access/commands', {
            instanceId, requestId: randomUUID(), operation: 'grant.revoke', subject, id, revision: 1,
          });
        }
        const [denied] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname === oldTaxPath(assignment) && [403, 404].includes(r.status())),
          focusTab(page, other),
        ]);
        expect(await denied.text()).not.toContain(revision);
        await expect(page.locator('#settlement-read-error')).toBeVisible();
        await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
        await expect(page.getByText('0.00 元', { exact: true })).toHaveCount(0);
        await page.reload();
        await expect(page.locator('#settlement-read-error')).toBeVisible();
        await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
        await other.close();
        const delayed = await revokeBeforeReply(manager, page, sample, randomUUID().slice(0, 8));
        const path = info.outputPath('payroll-entry040.json');
        await writeFile(path, JSON.stringify({
          viewport, delayed, assignment, revision, next: tax.current.revision, contribution: contribution.first.revision,
          denied: denied.status(), period: assessment.searchParams.get('period'),
        }), { mode: 0o600 });
        await info.attach('040 工资原件和撤读', { contentType: 'application/json', path });
      } finally { await native.close(); }
    });
}

// Exercise a real preparation that has already committed by the time the
// operator loses read access. Only the delivery of the response is delayed.
async function revokeBeforeReply(manager: Page, actor: Page, sample: {id: string; name: string; assignment: string}, tag: string) {
  const grants: string[] = [];
  const users = await settlementOperators(manager, sample, tag, ['payroll'], async (key, work) => {
    const value = await work();
    if (key.startsWith('grant-') && typeof value === 'string') grants.push(value);
    return value;
  });
  await actor.context().clearCookies();
  await signIn(actor, users.payroll!);
  const { subjectId: subject, instanceId } = (await request(actor, 'GET', '/api/v1/session')).body;
  await deskRow(actor, sample.name, sample.assignment, month);
  await link(actor, '工资封存与更正').press('Enter');
  const prepare = button(actor, '准备正式封存');
  await expect(prepare).toBeVisible();
  const desk = '/api/v1/payroll/assignments/' + sample.assignment + '/settlement';
  const periodId = new URL(actor.url()).searchParams.get('period')!;
  const source = desk + '?periodId=' + periodId;
  for (const id of [instanceId, subject, sample.id, sample.assignment, periodId]) expect(id).toMatch(/^[a-f0-9-]{36}$/);
  const sql = database();
  const counts = () => sql(
    "SELECT (SELECT count(*) FROM payroll.settlement_candidate WHERE instance_id='" + instanceId +
      "' AND person_id='" + sample.id + "' AND period_id='" + periodId + "')," +
      "(SELECT count(*) FROM payroll.trial WHERE instance_id='" + instanceId +
      "' AND assignment_id='" + sample.assignment + "' AND period_id='" + periodId + "')," +
      "(SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id='" + instanceId +
      "' AND subject_id='" + subject + "')");
  expect(counts()).toBe('0|0|0');
  const lost = Promise.withResolvers<{id: string; key: string}>();
  await actor.route(url => url.pathname === desk + '/prepare', async route => {
    try {
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      const { id } = await response.json();
      const key = await route.request().headerValue('idempotency-key');
      expect(key).toBeTruthy();
      lost.resolve({ id, key: key! });
      await route.abort('failed');
    } catch (error) { lost.reject(error); throw error; }
  }, { times: 1 });
  await prepare.press('Enter');
  const committed = await lost.promise;
  await expect(actor.locator('#settlement-read-error')).toBeVisible();
  const firstCounts = counts();
  expect(firstCounts).toBe('1|1|1');
  await actor.route(url => url.pathname === desk, route => route.fulfill({
    status: 503, json: { code: 'UNAVAILABLE', message: '本次重读不可用' },
  }), { times: 1 });
  const refresh = () => actor.evaluate(() => window.dispatchEvent(new Event('focus')));
  await refresh();
  await expect(actor.getByText('本次重读不可用', { exact: true })).toBeVisible();
  await refresh();
  await expect(prepare).toBeEnabled();
  const arrived = Promise.withResolvers<{ id: string; key: string }>();
  const resume = Promise.withResolvers<void>();
  const finished = Promise.withResolvers<void>();
  await actor.route(url => url.pathname === desk + '/prepare', async route => {
    try {
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      const { id } = await response.json();
      const key = await route.request().headerValue('idempotency-key');
      expect(key).toBeTruthy();
      arrived.resolve({ id, key: key! });
      await resume.promise;
      await route.fulfill({ response });
    } catch (error) {
      arrived.reject(error);
      throw error;
    } finally { finished.resolve(); }
  }, { times: 1 });
  let original;
  try {
    await prepare.press('Enter');
    original = await arrived.promise;
    expect(original).toEqual(committed);
    const before = await request(manager, 'GET', source);
    expect(before.status).toBe(200);
    expect(before.body.candidates.map((c: {id: string}) => c.id)).toEqual([original.id]);
    const other = await nativeTab(actor);
    await focusTab(other, actor);
    for (const id of grants) {
      await postAwardFixture(manager, 'access/commands', {
        instanceId, requestId: randomUUID(), operation: 'grant.revoke', subject, id, revision: 1,
      });
    }
    const [refused] = await Promise.all([
      actor.waitForResponse(r => new URL(r.url()).pathname === desk && [403, 404].includes(r.status())),
      focusTab(actor, other),
    ]);
    expect(await refused.text()).not.toContain(original.id);
    await expect(actor.locator('#settlement-read-error')).toBeVisible();
    await other.close();
  } finally { resume.resolve(); }
  await finished.promise;
  await expect(actor.locator('.object-page[aria-busy="false"]')).toBeVisible();
  await expect(actor.locator('#settlement-read-error')).toBeVisible();
  await expect(actor.getByText('已形成待确认的工资候选')).toHaveCount(0);
  expect(new URL(actor.url()).searchParams.has('candidate')).toBe(false);
  await expect(prepare).toHaveCount(0);
  await expect(actor.getByText(original.id, {exact: true})).toHaveCount(0);
  const replay = await request(actor, 'POST', desk + '/prepare', { periodId }, original.key);
  expect([403, 404]).toContain(replay.status);
  const after = await request(manager, 'GET', source);
  expect(after.body.candidates.map((c: {id: string}) => c.id)).toEqual([original.id]);
  expect(counts()).toBe(firstCounts);
  return { firstCounts, afterReplay: counts(), candidate: original.id, request: original.key, replay: replay.status };
}

// Isolated UI fault injection. No tax registration, real authorization or
// business acceptance is claimed by this test. The regular integration path
// must independently exercise the actual services and grants.
test('040 模拟税务投影仅验编辑隔离、原号重送与旧版手查', async ({ page }) => {
  const principal = randomUUID(), other = randomUUID(), version = randomUUID();
  const id = randomUUID(), first = randomUUID(), second = randomUUID();
  const yes = { allowed: true };
  const base = { id, kind: 'registration', from: '1900-01-01', authorityId: principal,
    purposeVersion: version, recordedAt: '2025-08-01T00:00:00Z' };
  const row = (revision: string, writable = false) => ({
    ...base, revision, action: revision === first ? 'create' : 'correct',
    previous: revision === first ? undefined : first,
    registration: { region: 'SH', registrationNo: revision === first ? '登记甲' : '登记乙' },
    capabilities: writable ? { correct: yes } : {},
  });
  const posts: { key: string; body: string }[] = [];
  const lookups: string[] = [];
  let current = '', ready = false;
  await page.route('**/api/v1/tax/**', async route => {
    const request = route.request(), url = new URL(request.url());
    const path = url.pathname.slice('/api/v1/tax/'.length);
    if (path === 'workspace') return route.fulfill({ json: {
      capabilities: { 'tax.setup.read': yes, 'tax.setup': yes },
    } });
    if (path === 'choices') return route.fulfill({ json: {
      page: 1, hasMore: false, items: [principal, other].map((id, index) => ({
        id, kind: 'principal', sourceVersion: version, label: index ? '乙主体' : '甲主体', capabilities: { create: yes },
      })),
    } });
    if (path === 'registrations' && request.method() === 'GET') return route.fulfill({
      json: { page: 1, hasMore: false, items: current ? [row(current)] : [] },
    });
    if (path === 'registrations/' + id) {
      const revision = url.searchParams.get('revision')!;
      return route.fulfill({ json: row(revision, current === first && revision === first) });
    }
    if (path === 'registrations' && request.method() === 'POST') {
      posts.push({ key: request.headers()['idempotency-key'], body: request.postData()! });
      if (posts.length === 1) return route.abort('failed');
      if (posts.length === 2) {
        current = first;
        return route.fulfill({ json: row(first, true) });
      }
      current = second;
      return route.abort('failed');
    }
    if (path.startsWith('command-receipts/')) {
      const requestId = path.split('/')[1];
      lookups.push(requestId);
      if (!ready) return route.fulfill({ status: current ? 503 : 404, json: { message: '暂未取得回执' } });
      return route.fulfill({ json: { requestId, action: 'correct', original: { kind: 'registration', id, revision: second } } });
    }
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/tax/registrations');
  await button(page, '新建扣缴义务人登记').click();
  await button(page, '甲主体').click();
  const number = page.getByLabel('扣缴登记号', { exact: true });
  await number.fill('不应带入');
  await button(page, '更换责任主体').click();
  await button(page, '放弃修改').click();
  await button(page, '乙主体').click();
  await expect(number).toHaveValue('');
  await button(page, '更换责任主体').click();
  await button(page, '甲主体').click();
  await page.getByRole('combobox', { name: '税区' }).click();
  await page.getByRole('option', { name: '上海' }).click();
  await number.fill('登记甲');
  await button(page, '保存').click();
  await button(page, '按原请求重送').click();
  await expect(button(page, '更正记录')).toBeVisible();
  expect(posts).toHaveLength(2);
  expect(posts[1]).toEqual(posts[0]);
  expect(JSON.parse(posts[0].body)).toMatchObject({ action: 'create', authorityId: principal, purposeVersion: version,
    registration: { registrationNo: '登记甲', region: 'SH' } });
  expect(lookups).toEqual([posts[0].key]);
  await button(page, '更正记录').click();
  await number.fill('登记乙');
  await button(page, '保存').click();
  await expect(button(page, '按原请求重送')).toBeEnabled();
  expect(lookups).toEqual([posts[0].key, posts[2].key]);
  ready = true;
  await page.reload();
  await expect(button(page, '更正记录')).toHaveCount(0);
  await expect(button(page, '查看保存结果')).toBeEnabled();
  expect(lookups).toHaveLength(2);
  await button(page, '查看保存结果').click();
  await link(page, '查看保存原件').click();
  await expect(page.getByText('登记乙', { exact: true })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('revision')).toBe(second);
  expect(lookups).toEqual([posts[0].key, posts[2].key, posts[2].key]);
  expect(posts).toHaveLength(3);
});

test('040 模拟所得读投影仅验原行返回、独立撤读和查回失联', async ({ page }) => {
  const [scope, person, control, revision, member, result, requestId, line, other, taxLine, paid, recognition, otherTax] =
    Array.from({ length: 13 }, () => randomUUID());
  let taxRead = true, bankRead = true, confirmed = false;
  const reads: string[] = [], writes: { key: string; body: string }[] = [];
  const yes = { allowed: true };
  const choices: Record<string, { id: string; label: string }> = {
    withholding: { id: scope, label: '扣缴甲' }, person: { id: person, label: '所得甲' },
    commitment: { id: control, label: '七月成员' },
  };
  await page.route('**/api/v1/payment/results/' + result, route => {
    reads.push(route.request().method());
    return route.fulfill({ json: {
      resultId: result, month: '2025-07', periodId: randomUUID(),
      records: [{ id: requestId, resultId: result, status: 'CREDITED', channel: 'LOCAL_TEST',
        lines: [other, line].map(id => ({
          id, payerId: randomUUID(), payerName: id === line ? '付款甲' : '付款乙',
          assignmentId: randomUUID(), cents: 800000, creditedCents: 800000,
        })),
        history: [line, other].map(lineId => ({
          id: randomUUID(), lineId, paymentEventId: paid, paidOn: '2025-07-25', kind: 'credit', cents: 800000,
          reference: lineId === line ? '回执甲' : '回执乙', recordedAt: '2025-07-25T03:00:00Z',
        })),
      }],
    } });
  });
  await page.route('**/api/v1/tax/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    if (!taxRead || path.startsWith('command-receipts/'))
      return route.fulfill({ status: 404, json: { message: '不可见' } });
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'tax.read': yes } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose')!;
      return route.fulfill({ json: { page: 1, hasMore: false, items: [{ kind, ...choices[kind] }] } });
    }
    if (path === 'commitments/' + control + '/recognitions') {
      writes.push({ key: r.headers()['idempotency-key'], body: r.postData()! });
      if (writes.length === 1) return route.abort('failed');
      confirmed = true;
    }
    if (path.startsWith('commitments/') || path === 'recognitions/' + recognition) {
      return route.fulfill({ json: {
        commitmentId: control, memberId: member, resultId: result, revision, plannedPaymentDate: '2025-07-25',
        status: confirmed ? 'confirmed' : 'pending', capabilities: confirmed ? {} : { recognize: yes },
        ...(confirmed && { recognitionId: recognition, incomeDate: '2025-07-25' }),
        recognitionPreview: {
          memberId: member, status: confirmed ? 'confirmed' : 'ready', grossCents: 1600000, personalCents: 0,
          taxCents: 0, netCents: 1600000, incomeDate: '2025-07-25',
          ...(bankRead && { paymentEventId: paid, requestId }),
          lines: [
            { id: taxLine, amountCents: 800000, status: 'matched', ...(bankRead && { paymentLineId: line }) },
            { id: otherTax, amountCents: 800000, status: 'matched', ...(bankRead && { paymentLineId: other }) },
          ],
        },
      } });
    }
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/tax/commitments');
  for (const option of Object.values(choices)) await button(page, option.label).click();
  const original = link(page, '查看原付款行 ' + line);
  await expect(page.getByText('已承诺，尚未确认所得')).toBeVisible();
  await original.press('Enter');
  await expect(page.getByText('付款甲', { exact: true })).toBeVisible();
  await expect(page.getByText('回执甲', { exact: true })).toBeVisible();
  await expect(page.getByText('付款乙', { exact: true })).toHaveCount(0);
  await expect(page.getByText('回执乙', { exact: true })).toHaveCount(0);
  expect(reads).toEqual(['GET']);
  expect(writes).toHaveLength(0);
  await page.goBack();
  await expect(original).toBeFocused();
  await button(page, '确认所得').click();
  await expect(button(page, '按原请求重送')).toBeEnabled();
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(button(page, '按原请求重送')).toBeEnabled();
  await button(page, '按原请求重送').click();
  await expect(page.getByText(recognition, { exact: true })).toBeVisible();
  expect(writes).toHaveLength(2);
  expect(writes[1]).toEqual(writes[0]);
  await original.click();
  await expect(page.getByText('付款甲', { exact: true })).toBeVisible();
  bankRead = false;
  await link(page, '返回所得确认').click();
  await expect(page.getByText('所得确认原件', { exact: true })).toBeVisible();
  await expect(page.getByText(taxLine, { exact: true })).toBeVisible();
  await expect(original).toHaveCount(0);
  for (const value of [paid, requestId, line]) await expect(page.getByText(value, { exact: true })).toHaveCount(0);
  taxRead = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByText('当前不可查看。')).toBeVisible();
  await expect(page.getByText(taxLine, { exact: true })).toHaveCount(0);
});

test('040 模拟工资投影核跨月多岗拟发、连续建立及错期失效', async ({ page }) => {
  const [assignment, other, person, period, wrongPeriod, t1, t2] = Array.from({ length: 7 }, () => randomUUID());
  const allowed = { allowed: true };
  let stale = false;
  const posts: { key: string; body: { periodId: string; plannedPaymentDate: string; trialIds: string[] } }[] = [];
  const originals = new Map<string, unknown>();
  await page.route('**/api/v1/payroll/**', async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/payroll/'.length);
    if (path === 'workspace') return route.fulfill({ json: {
      capabilities: { 'payroll.read': allowed, 'payroll.run': allowed },
    } });
    if (path === 'assignments/' + assignment + '/settlement') return route.fulfill({
      json: { month: '2025-07', results: [], candidates: [], canSeal: false },
    });
    if (path === 'choices' && url.searchParams.get('purpose') === 'trial') {
      expect(url.searchParams.get('periodId')).toBe(period);
      expect(url.searchParams.get('assignmentId')).toBe(assignment);
      return route.fulfill({ json: { page: 1, hasMore: false,
        items: [assignment, other].map((assignmentId, i) => ({
          id: i ? t2 : t1, assignmentId, personId: person, periodId: i && stale ? wrongPeriod : period,
          sourceVersion: period, kind: 'trial', label: i ? '兼岗试算' : '主岗试算', capabilities: { propose: allowed },
        })) } });
    }
    if (path === 'assignments/' + assignment + '/income-proposals' && req.method() === 'POST') {
      const body = req.postDataJSON();
      posts.push({ key: req.headers()['idempotency-key'], body });
      const id = randomUUID(), revision = randomUUID();
      const data = { ...body, assignmentId: assignment, personId: person, id, revision, grossCents: 2000000,
        personalCents: 155000, recordedAt: '2025-07-31T19:21:43Z' };
      originals.set(id, data);
      return route.fulfill({ json: data });
    }
    const id = path.split('/').at(-1)!;
    if (originals.has(id)) return route.fulfill({ json: originals.get(id) });
    return route.fallback();
  });
  await signIn(page);
  const url = '/payroll/settlement?' + new URLSearchParams({ task: 'proposal', assignment, period, month: '2025-07' });
  await page.goto(url);
  const submit = button(page, '建立拟发清单');
  for (const order of [1, 2]) {
    await page.getByLabel(/^拟发日/).fill('2025-08-05');
    await page.getByLabel(/^拟发顺序/).fill(String(order));
    const selects = page.getByRole('combobox', { name: '原试算' });
    await expect(selects).toHaveCount(2);
    await selects.first().selectOption(t1);
    await expect(submit).toHaveCount(0);
    await selects.last().selectOption(t2);
    await submit.click();
    await expect.poll(() => posts.length).toBe(order);
    await expect(page.getByText([...originals.keys()].at(-1)!, { exact: true })).toBeVisible();
    expect(posts.at(-1)!.body.periodId).toBe(period);
    expect(posts.at(-1)!.body.trialIds).toEqual([t1, t2]);
  }
  expect(posts[0].key).not.toBe(posts[1].key);
  stale = true;
  await page.getByLabel(/^拟发日/).fill('2025-08-07');
  await expect(page.getByText('无法核对原工资期、任职与清单，请重新查询。')).toBeVisible();
  await expect(submit).toHaveCount(0);
  expect(posts).toHaveLength(2);
});

test('040 模拟工资期初整批更正、回执重读、历史回程、单撤人期与换人清页', async ({ page }) => {
  const [payerId, personId, other, id, next, external, definition] = Array.from({ length: 7 }, () => randomUUID());
  const yes = { allowed: true };
  const posts: { body: Record<string, unknown>; key: string }[] = [];
  let recorded = false, unavailable = false, canOpen = true;
  const month = '2025-08';
  function batch(changed = false) {
    return {
      payerId, personId, month, sourceId: external, action: changed ? 'correct' : 'opening',
      id: changed ? next : id, ...(changed && { previous: id }), throughSequence: changed ? 20 : 19,
      capabilities: recorded || changed ? {} : { correct: yes }, recordedAt: '2025-08-04T16:05:11Z',
      lines: [{ sourceLine: 'L1', definitionRevision: definition, amountCents: changed ? 23400 : 11500, member: 'GROSS' }],
    };
  }
  await page.route('**/api/v1/payroll/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/payroll/'.length);
    if (path === 'workspace') return route.fulfill({ json: { capabilities: {
      'payroll.read': yes, 'payroll.accumulator.read': yes, 'payroll.accumulator.opening': yes, 'payroll.accumulator.correct': yes,
    } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose')!;
      if (kind !== 'payer' && url.searchParams.get('businessAt') !== month + '-01') return route.fulfill({ status: 400, json: {} });
      const choices = kind === 'payer' ? [{ id: payerId, kind, label: '责任甲' }] : kind === 'person' ?
        [personId, other].map((id, i) => ({ kind, id, payerId, label: i ? '乙员工' : '甲员工',
          capabilities: i || !canOpen ? {} : { opening: yes } })) : [];
      return route.fulfill({ json: { page: 1, hasMore: false, items: choices } });
    }
    if (path === 'opening-balances' && r.method() === 'GET') {
      const history = url.searchParams.get('history') === 'true', p = Number(url.searchParams.get('page'));
      const current = url.searchParams.get('personId');
      const items = current === personId && (history ? p === 2 : p === 1) ? [batch(!history && recorded)] : [];
      return route.fulfill({ json: { page: p, hasMore: history && p === 1, items } });
    }
    if (path === 'opening-balances' && r.method() === 'POST') {
      posts.push({ body: r.postDataJSON(), key: r.headers()['idempotency-key'] });
      recorded = unavailable = true;
      return route.abort('failed');
    }
    if (path === 'command-receipts/' + posts[0]?.key) return route.fulfill({ json: {
      requestId: posts[0].key, action: 'correct', personId, month, payerId,
      original: { kind: 'openingBalance', id: next, revision: next },
    } });
    if (path === 'opening-balances/' + id) return route.fulfill({ json: batch() });
    if (path === 'opening-balances/' + next) return unavailable ?
      route.fulfill({ status: 503, json: { message: '暂不可读' } }) : route.fulfill({ json: batch(true) });
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/payroll/balances');
  await page.getByLabel(/^业务日期/).fill(month + '-23');
  await button(page, '责任甲').click();
  await button(page, '甲员工').click();
  const register = button(page, '登记工资期初');
  await expect(register).toBeVisible();
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  canOpen = false;
  await refresh();
  await expect(button(page, '查看期初历史')).toBeVisible();
  await expect(register).toHaveCount(0);
  const origin = page.getByRole('link', { name: new RegExp(id) });
  await origin.press('Enter');
  await expect(page).toHaveURL(new RegExp('batch=' + id));
  await button(page, '更正工资期初').click();
  const amount = page.getByLabel(/^期初金额（元）/);
  await expect(amount).toHaveValue('115.00');
  await amount.fill('234');
  await button(page, '取消编辑').click();
  await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(amount).toHaveValue('234');
  await button(page, '保存期初').click();
  await expect(page.getByText(/已收到回执，当前无法核对对应期初/)).toBeVisible();
  expect(posts).toHaveLength(1);
  expect(posts[0].body).toMatchObject({ previous: id, action: 'correct', sourceId: external, month, payerId, personId,
    lines: [{ sourceLine: 'L1', definitionRevision: definition, amountCents: 23400, member: 'GROSS' }] });
  await refresh();
  await expect(button(page, '重读原件')).toBeVisible();
  unavailable = false;
  await button(page, '重读原件').click();
  await expect(page.getByText(next, { exact: true })).toBeVisible();
  await button(page, '返回期初批次').click();
  await button(page, '查看期初历史').click();
  await button(page, '期初下一页').click();
  await origin.press('Enter');
  await page.goBack();
  await expect(origin).toBeFocused();
  await button(page, '更换人员').click();
  await button(page, '乙员工').click();
  await expect(button(page, '查看期初历史')).toBeVisible();
  await expect(button(page, '期初上一页')).toHaveCount(0);
  await expect(register).toHaveCount(0);
  expect(posts).toHaveLength(1);
});

async function captureSimulation(page: Page, info: TestInfo, label: string) {
  const zoomed = info.title.endsWith('原生 200%');
  await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
    .toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
  const path = info.outputPath('simulated-' + (zoomed ? 200 : 100) + '.png');
  await captureDesktopWindow(page, path, zoomed ? 1280 : 1440, 900);
  await info.attach('040 模拟' + label, { path, contentType: 'image/png' });
}

async function taxChoice({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [accountId, personId, assignmentId, ledgerId, proposalId, proposalRevision, memberId, revision, other] =
    Array.from({ length: 9 }, () => randomUUID());
  const yes = { allowed: true };
  const due = '2025-08-03', first = '2025-07-01';
  const writes: { key: string; body: unknown }[] = [], lookups: string[] = [];
  let read = true, failed = true, refuse = false;
  let held: Promise<void> | undefined;
  const value = { assignmentId, revision, memberId, proposalId, proposalRevision, ledgerVersion: 9,
    taxCents: 5100, monthTaxCents: 6500 };
  await page.route('**/api/v1/tax/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    const q = url.searchParams;
    const reject = () => route.fulfill({ status: 404, json: { message: '当前不可查看。' } });
    if (!read) return reject();
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'tax.read': yes, 'tax.evaluate': yes } } });
    if (path === 'choices') {
      const kind = q.get('purpose'), date = q.get('businessAt');
      if (kind === 'assessment' && refuse) { if (held) await held; return reject(); }
      if (kind === 'assessment' && (date !== first || q.get('assignmentId') !== assignmentId)) return reject();
      if (kind === 'proposal' && (date !== due || q.get('assignmentId') !== assignmentId ||
          q.get('accountId') !== accountId || q.get('personId') !== personId)) return reject();
      const base = { kind, personId, accountId, capabilities: { evaluate: yes } };
      const items = kind === 'withholding' ? [{ kind, id: accountId, label: '扣缴甲' }] :
        kind === 'person' ? [{ ...base, id: personId, label: '个税甲' }] :
        kind === 'assignment' ? [{ ...base, id: assignmentId, assignmentId, label: '任职甲' }] :
        kind === 'ledger' ? [{ ...base, id: ledgerId, label: '年度账甲' }] :
        kind === 'proposal' ? [{ ...base, id: proposalId, revision: proposalRevision, assignmentId, label: '清单甲' }] :
        kind === 'assessment' && writes.length && q.get('page') === '2' ? [other, revision].map((id, i) => ({
          ...base, id, revision: id, assignmentId, sourceVersion: i ? proposalRevision : other, label: '评估第' + (i + 1) + '笔',
        })) : [];
      return route.fulfill({ json: { items, page: Number(q.get('page')), hasMore: kind === 'assessment' && q.get('page') === '1' } });
    }
    if (path === 'ledgers/' + ledgerId) return route.fulfill({ json: {
      id: ledgerId, personId, scopeId: accountId, year: '2025', throughSequence: 9,
    } });
    if (path === 'command-receipts/' + writes[0]?.key) {
      lookups.push(writes[0].key);
      return route.fulfill({ json: { requestId: writes[0].key, action: 'evaluate', assignmentId, month: '2025-07',
        proposalId, proposalRevision, original: { kind: 'assessment', id: revision, revision } } });
    }
    if (url.pathname !== oldTaxPath(assignmentId) || q.get('month') !== '2025-07') return reject();
    if (r.method() === 'POST') {
      writes.push({ body: r.postDataJSON(), key: r.headers()['idempotency-key'] });
      return route.abort('failed');
    }
    if (!q.has('revision')) return writes.length ?
      route.fulfill({ status: 409, json: { message: '请选择原修订。' } }) : route.fulfill({ json: { record: null } });
    if (q.get('revision') !== revision) return reject();
    if (failed) return route.fulfill({ status: 503, json: { message: '临时不可读' } });
    return route.fulfill({ json: { record: null, regular: value } });
  });
  await signIn(page);
  await page.goto('/tax/assessments');
  await page.getByLabel(/^业务日期/).fill(first);
  await button(page, '扣缴甲').click();
  await button(page, '个税甲').click();
  await page.getByRole('button', { name: /^任职甲/ }).click();
  const enter = link(page, '查看任职税务评估');
  await enter.press('Enter');
  await button(page, '按拟发清单评估').press('Enter');
  await page.getByLabel(/^拟发日/).fill(due);
  await button(page, '取消编辑').click();
  await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByLabel(/^拟发日/)).toHaveValue(due);
  for (const name of ['扣缴甲', '个税甲', '年度账甲', '清单甲']) await button(page, name).click();
  await page.getByLabel(/^拟发日/).fill('2025-08-04');
  await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
  await button(page, '继续编辑').click();
  await expect(page.getByLabel(/^拟发日/)).toHaveValue(due);
  await button(page, '评估个税').click();
  await expect(button(page, '重读原件')).toBeVisible();
  expect(writes).toHaveLength(1);
  expect(writes[0].body).toEqual({ ledgerId, expectedVersion: 9, proposalId, proposalRevision });
  expect(lookups).toEqual([writes[0].key]);
  failed = false;
  await button(page, '重读原件').press('Enter');
  await expect(page.getByText('51.00 元', { exact: true })).toBeVisible();
  await button(page, '返回当前办理').click();
  await expect(page.getByText('请按拟发修订选择本月的评估原版。')).toBeVisible();
  await expect(button(page, '按拟发清单评估')).toHaveCount(0);
  const version = page.getByRole('link', { name: /评估第2笔/ });
  await page.getByLabel('查找评估原版').fill('第2笔');
  await button(page, '下一页').click();
  await version.press('Enter');
  await expect(page).toHaveURL(new RegExp('revision=' + revision));
  await page.getByText('拟发与累计依据', { exact: true }).click();
  await expect(page.getByText(proposalRevision, { exact: true })).toBeVisible();
  await captureSimulation(page, info, '评估原版');
  await button(page, '返回税务评估').click();
  await expect(page.getByLabel('查找评估原版')).toHaveValue('第2笔');
  await expect(version).toBeFocused();
  for (const active of [false, true]) {
    await version.press('Enter');
    await expect(page.getByText(revision, { exact: true })).toBeVisible();
    refuse = true;
    let release = () => {};
    held = active ? new Promise<void>(resolve => { release = resolve; }) : undefined;
    await page.goBack();
    const back = button(page, '返回税务评估');
    if (active) { await back.focus(); release(); }
    const denied = page.getByRole('alert').filter({ hasText: '当前不可查看评估原版' });
    await expect(denied).toBeVisible();
    await expect(page.getByLabel('查找评估原版')).toHaveValue('');
    await expect(active ? back : denied).toBeFocused();
    refuse = false;
    await button(page, '重新查询').click();
    await page.getByLabel('查找评估原版').fill('第2笔');
    await button(page, '下一页').click();
  }
  await button(page, '返回税务评估').click();
  await expect(enter).toBeFocused();
  await enter.click();
  await button(page, '下一页').click();
  await version.click();
  await expect(page.getByText(revision, { exact: true })).toBeVisible();
  read = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByRole('alert').first()).toBeVisible();
  await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
  await expect(page.getByText('51.00 元', { exact: true })).toHaveCount(0);
  expect(writes).toHaveLength(1);
}

const taxChoiceTitle = '040 模拟独立税务入口按清单明选、原号重读、回程及撤读';
test(taxChoiceTitle, taxChoice);
native200Test(taxChoiceTitle + ' 原生 200%', taxChoice);

async function accounts({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [personId, assignmentId, social, housing, x, y, l1, l2, s1, s2, old, current, proof, proofRev] =
    Array.from({ length: 14 }, () => randomUUID());
  const yes = { allowed: true }, month = '2025-07', from = month + '-01';
  const writes: { key: string; body: unknown }[] = [];
  let unavailable = true, home = true, employer = true;
  const lines = (previous: boolean) => [social, housing].map((accountId, i) => ({
    id: i ? l2 : l1, revision: i ? y : previous ? old : current, accountId,
    previous: !previous && !i ? old : undefined, from, status: 'determined', kind: i ? 'housing' : 'pension',
    employeeCents: previous ? 20100 : 20400, employerCents: employer ? 71300 : undefined,
    availableCents: 20100, payrollCents: 0, collectedCents: 0, reservedCents: 0, deltaCents: 300, excessCents: 0,
    enrollmentVersion: i ? y : x, proofs: i ? [] : [
      { id: proof, revision: proofRev, paidOn: from, status: 'paid', amountCents: 1700 },
    ],
  }));
  const data = (prior: boolean) => ({ personId, month, revision: prior ? s1 : s2,
    capabilities: prior && !writes.length ? { reassess: yes } : {}, items: lines(prior) });
  await page.route('**/api/v1/contribution/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/contribution/'.length);
    const q = url.searchParams, accountId = q.get('accountId');
    const missing = () => route.fulfill({ status: 404, json: { message: '当前不可查看。' } });
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'contribution.read': yes } } });
    if (path === 'choices') {
      const kind = q.get('purpose');
      if (q.get('businessAt') !== from || (!home && accountId === housing)) return missing();
      const base = { kind, accountId, personId };
      const items = kind === 'account' ? [{ kind, id: social, label: '社保甲' },
        ...(home ? [{ kind, id: housing, label: '公积金乙' }] : [])] :
        kind === 'person' ? [{ ...base, id: personId, label: '参缴人甲' }] :
        kind === 'assignment' ? [{ ...base, id: assignmentId, assignmentId, label: '承担岗甲' }] :
        kind === 'enrollment' ? [{ ...base, assignmentId, id: accountId === social ? l1 : l2,
          revision: accountId === social ? x : y, label: accountId === social ? 'pension' : 'housing' }] : [];
      return route.fulfill({ json: { items, page: 1, hasMore: false } });
    }
    if (path === 'proofs/' + proof && q.get('revision') === proofRev) return route.fulfill({ json: {
      id: proof, revision: proofRev, kind: 'proof', action: 'create', capabilities: {}, from, recordedAt: '2025-07-03T00:00:00Z',
      proof: { status: 'paid', amountCents: 1700, enrollmentVersion: x, origin: '社保原证明', businessDay: from },
    } });
    const base = 'accounts/' + social + '/obligations';
    if (path === base || path === base + '/' + l1) {
      if (q.get('personId') !== personId || q.get('month') !== month) return missing();
      const revision = q.get('revision');
      if (path !== base && revision !== old && revision !== current) return missing();
      return route.fulfill({ json: { accountId: social, personId, month, capabilities: {}, items: [lines(revision === old)[0]] } });
    }
    if (path === 'command-receipts/' + writes[0]?.key) return route.fulfill({ json: {
      requestId: writes[0].key, action: 'reassess', assignmentId, personId, month,
      original: { kind: 'assessment', id: assignmentId, revision: s2 },
    } });
    if (!home || path !== 'assignments/' + assignmentId + '/assessment' || q.get('month') !== month) return missing();
    if (r.method() === 'POST') {
      writes.push({ key: r.headers()['idempotency-key'], body: r.postDataJSON() });
      return route.abort('failed');
    }
    if (q.get('revision') === s2 && unavailable) return route.fulfill({ status: 503, json: { message: '暂不可读' } });
    return route.fulfill({ json: { record: null, regular: data(!writes.length) } });
  });
  await signIn(page);
  await page.goto('/contribution/obligations');
  await page.getByLabel(/^业务日期/).fill(from);
  async function selectAssignment() {
    await button(page, '社保甲').click();
    await button(page, '参缴人甲').click();
    await page.getByRole('button', { name: /^承担岗甲/ }).click();
  }
  await selectAssignment();
  const original = link(page, '查看上版义务');
  await original.press('Enter');
  await expect(page.getByText(old, { exact: true })).toBeVisible();
  await button(page, '返回参缴义务').click();
  await expect(original).toBeFocused();
  await link(page, '查看任职参缴义务').click();
  await button(page, '重核参缴义务').click();
  await selectAssignment();
  await page.getByRole('button', { name: /^养老保险/ }).click();
  await button(page, '追加其他账户的登记').click();
  await button(page, '公积金乙').click();
  await page.getByRole('button', { name: /^住房公积金/ }).click();
  await button(page, '更换人员').click();
  await button(page, '继续编辑').click();
  await expect(button(page, '移除登记 2')).toBeVisible();
  await button(page, '重核参缴义务').click();
  await expect(button(page, '重读原件')).toBeVisible();
  expect(writes).toHaveLength(1);
  expect(writes[0].body).toEqual({ assignmentId, month, enrollmentRevisions: [x, y], expectedRevision: s1 });
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await refresh();
  await expect(button(page, '重读原件')).toBeVisible();
  unavailable = false;
  await button(page, '重读原件').click();
  await expect(page.getByText(s2, { exact: true })).toBeVisible();
  await expect(page.getByText('713.00 元', { exact: true })).toHaveCount(2);
  employer = false;
  await refresh();
  await expect(page.getByText('713.00 元', { exact: true })).toHaveCount(0);
  await button(page, '查看核定依据').first().click();
  const evidence = link(page, '查看证明原件');
  await evidence.press('Enter');
  await expect(page.getByText('社保原证明', { exact: true })).toBeVisible();
  await button(page, '返回参缴义务').click();
  await expect(evidence).toBeFocused();
  await expect(evidence).toBeInViewport();
  await captureSimulation(page, info, '证明返回');
  home = false;
  await refresh();
  await expect(button(page, '重读原件')).toBeVisible();
  await expect(page.getByText(s2, { exact: true })).toHaveCount(0);
  await expect(page.getByText(housing, { exact: true })).toHaveCount(0);
  await expect(evidence).toHaveCount(0);
  await button(page, '返回参缴义务').click();
  await expect(original).toBeVisible();
  expect(writes).toHaveLength(1);
}

const accountsTitle = '040 模拟参缴两账户、单账旧版、原号回执、证明回程与单撤';
test(accountsTitle, accounts);
native200Test(accountsTitle + ' 原生 200%', accounts);

test('040 模拟双标签同一经办人查回另一任职，重读失败和成功均保留本页草稿', async ({ page }) => {
  const [a, b, accountId, personId, ledgerId, proposalId, proposalRevision, revision, memberId] =
    Array.from({ length: 9 }, () => randomUUID());
  const yes = { allowed: true };
  const posts: string[] = [];
  let reveal = false, readable = false;
  const month = '2025-07';
  await page.context().route('**/api/v1/tax/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    const missing = () => route.fulfill({ status: 503, json: { message: '原件暂不可读' } });
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'tax.read': yes, 'tax.evaluate': yes } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose');
      const base = { kind, personId, accountId, capabilities: { evaluate: yes } };
      const items = kind === 'withholding' ? [{ kind, id: accountId, label: '甲扣缴' }] :
        kind === 'person' ? [{ ...base, id: personId, label: '甲人员' }] :
        kind === 'ledger' ? [{ ...base, id: ledgerId, label: '甲税账' }] :
        kind === 'proposal' ? [{ ...base, assignmentId: b, id: proposalId, revision: proposalRevision, label: '乙岗清单' }] : [];
      return route.fulfill({ json: { items, page: 1, hasMore: false } });
    }
    if (path === 'ledgers/' + ledgerId) return route.fulfill({ json: {
      id: ledgerId, personId, scopeId: accountId, year: '2025', throughSequence: 0,
    } });
    if (path === 'command-receipts/' + posts[0]) return reveal ? route.fulfill({ json: {
      requestId: posts[0], action: 'evaluate', assignmentId: b, month,
      original: { kind: 'assessment', id: revision, revision },
    } }) : missing();
    if (url.pathname === oldTaxPath(b) && r.method() === 'POST') {
      posts.push(r.headers()['idempotency-key']);
      return route.abort('failed');
    }
    if (r.method() !== 'GET' || ![oldTaxPath(a), oldTaxPath(b)].includes(url.pathname)) return missing();
    if (!url.searchParams.has('revision')) return route.fulfill({ json: { record: null } });
    if (url.pathname !== oldTaxPath(b) || !readable || url.searchParams.get('revision') !== revision) return missing();
    return route.fulfill({ json: { record: null, regular: {
      assignmentId: b, revision, proposalId, proposalRevision, memberId, ledgerVersion: 0, taxCents: 123, monthTaxCents: 123,
    } } });
  });
  await signIn(page);
  const start = async (tab: Page, assignment: string, day: string) => {
    await tab.goto('/tax/assessments?' + new URLSearchParams({ task: 'tax', assignment, month }));
    await button(tab, '按拟发清单评估').click();
    await tab.getByLabel(/^拟发日/).fill(day);
    await button(tab, '甲扣缴').click();
    await expect(button(tab, '甲人员')).toBeVisible();
  };
  await start(page, a, '2025-07-25');
  const second = await page.context().newPage();
  try {
    await start(second, b, '2025-07-26');
    for (const name of ['甲人员', '甲税账', '乙岗清单', '评估个税']) await button(second, name).click();
    await expect(button(second, '按原请求重试评估个税')).toBeVisible();
    await page.bringToFront();
    reveal = true;
    await button(page, '查看保存结果').click();
    await expect(button(page, '重读原件')).toBeVisible();
    await expect(page.getByLabel(/^拟发日/)).toHaveValue('2025-07-25');
    readable = true;
    await button(page, '重读原件').click();
    await expect(page.getByText(revision, { exact: true })).toBeVisible();
    await button(page, '关闭上次查回结果').click();
    await expect(button(page, '甲人员')).toBeVisible();
    await expect(page.getByLabel(/^拟发日/)).toHaveValue('2025-07-25');
    expect(new URL(page.url()).searchParams.get('assignment')).toBe(a);
    expect(posts).toHaveLength(1);
  } finally { await second.close(); }
});

test('040 模拟税务累计账按原账序核对，拒绝错版、失效和撤读不复原', async ({ page }) => {
  const [scopeId, personId, id, openingRevision] = Array.from({ length: 4 }, () => randomUUID());
  const queries: (string | null)[] = [];
  let read = true;
  await page.route('**/api/v1/tax/**', async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    if (req.method() !== 'GET') return route.abort();
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'tax.read': { allowed: true } } } });
    if (!read) return route.fulfill({ status: 404, json: { message: '当前不可查看。' } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose');
      const items = kind === 'withholding' ? [{ kind, id: scopeId, label: '甲范围' }] :
        kind === 'person' ? [{ kind, id: personId, personId, accountId: scopeId, label: '甲人' }] :
        kind === 'ledger' ? [{ kind, id, personId, accountId: scopeId, revision: openingRevision, label: '甲税账' }] : [];
      return route.fulfill({ json: { items, page: 1, hasMore: false } });
    }
    if (path !== 'ledgers/' + id) return route.fallback();
    const q = url.searchParams.get('throughSequence');
    queries.push(q);
    const old = q === '1';
    return route.fulfill({ json: {
      id, scopeId, personId, openingRevision, year: '2025', throughSequence: old ? 1 : 3,
      status: q === '3' ? 'invalid' : old ? 'confirmed' : 'pending',
      incomeCents: old ? 4800000 : 8800000, expensesCents: old ? 3000000 : 4000000,
      specialCents: old ? 930000 : 1240000, additionalCents: 0, withheldCents: old ? 26100 : 106800,
    } });
  });
  await signIn(page);
  await page.goto('/tax/ledgers');
  await page.getByLabel(/^业务日期/).fill('2025-08-25');
  for (const name of ['甲范围', '甲人', '甲税账']) await button(page, name).click();
  const current = page.getByText('有待确认所得', { exact: true });
  await expect(current).toBeVisible();
  const input = page.getByLabel('查询截至账序');
  const select = async (q: string) => { await input.fill(q); await input.press('Enter'); };
  await select('1');
  const original = page.getByText('261.00 元', { exact: true });
  await expect(original).toBeVisible();
  await expect(current).toHaveCount(0);
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(input).toHaveValue('1');
  await expect(original).toBeVisible();
  await select('9007199254740993');
  await expect(page.getByText(/正整数账序/)).toBeVisible();
  expect(queries).not.toContain('9007199254740993');
  await select('2');
  await expect(page.getByText(/年度或账序/)).toBeVisible();
  await expect(original).toHaveCount(0);
  await expect(page.getByText('1,068.00 元', { exact: true })).toHaveCount(0);
  await select('3');
  await expect(page.getByText('已失效，请核对')).toBeVisible();
  await button(page, '查看当前账').click();
  await expect(current).toBeVisible();
  expect(queries.at(-1)).toBeNull();
  read = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByText(/原选择已变化或不再可查看/)).toBeVisible();
  await expect(current).toHaveCount(0);
  await expect(page.getByText(openingRevision, { exact: true })).toHaveCount(0);
});
