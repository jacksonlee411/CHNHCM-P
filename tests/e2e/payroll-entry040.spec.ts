import { developmentRemount } from './payroll-receipt-support';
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
  await expect(page.getByRole('alert').filter({ hasText: '无法核对所选工资记录' })).toBeVisible();
  await expect(button(page, '准备正式封存')).toHaveCount(0);
  await expect(link(page, '准备正式封存')).toHaveCount(0);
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
        const path = info.outputPath('payroll-entry040.json');
        await writeFile(path, JSON.stringify({
          viewport, assignment, revision, next: tax.current.revision, contribution: contribution.first.revision,
          denied: denied.status(), period: assessment.searchParams.get('period'),
        }), { mode: 0o600 });
        await info.attach('040 工资原件和撤读', { contentType: 'application/json', path });
      } finally { await native.close(); }
    });
}

// Isolated UI fault injection. No tax registration, real authorization or
// business acceptance is claimed by this test. The regular integration path
// must independently exercise the actual services and grants.
test('040 模拟税务投影仅验编辑隔离、原号重送与旧版手查', async ({ page }) => sourceRetry(page));
for (const deny of [false, true]) {
  const label = '040 模拟扣缴登记保存中切标签' + (deny ? '撤权不准重发' : '回焦同号原载重送');
  test(label, async ({ page }) => sourceRetry(page, { deny }));
  native200Test(label + ' 原生 200%', async ({ page }) => sourceRetry(page, { deny }));
}
async function sourceRetry(page: Page, switched?: { deny: boolean }) {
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
  let current = '', ready = false, denied = false;
  const originals: (string | null)[] = [];
  const sent = Promise.withResolvers<void>(), finish = Promise.withResolvers<void>();
  await page.route('**/api/v1/tax/**', async route => {
    const request = route.request(), url = new URL(request.url());
    const path = url.pathname.slice('/api/v1/tax/'.length);
    if (path === 'workspace' && denied)
      return route.fulfill({ json: { capabilities: { 'tax.read': yes } } });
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
      originals.push(url.searchParams.get('passive'));
      const revision = url.searchParams.get('revision')!;
      return route.fulfill({ json: row(revision, current === first && revision === first) });
    }
    if (path === 'registrations' && request.method() === 'POST') {
      posts.push({ key: request.headers()['idempotency-key'], body: request.postData()! });
      if (posts.length === 1) {
        if (switched) { sent.resolve(); await finish.promise; }
        return route.abort('failed');
      }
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
  const number = page.getByLabel(/^扣缴登记号/);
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
  if (switched) {
    await sent.promise;
    const tab = await page.context().newPage();
    try {
      await tab.bringToFront();
      await page.evaluate(() => window.dispatchEvent(new Event('blur')));
      denied = switched.deny;
      const failure = page.waitForEvent('requestfailed', r => r.method() === 'POST' && r.url().endsWith('/tax/registrations'));
      finish.resolve();
      await failure;
      await page.bringToFront();
      await page.evaluate(() => window.dispatchEvent(new Event('focus')));
      await expect(button(page, '按原请求重送')).toHaveCount(0);
      if (denied) {
        await expect(page.getByText('当前不可查看此记录。')).toBeVisible();
        await expect(button(page, '查看保存结果')).toHaveCount(0);
        await expect(number).toHaveCount(0);
        denied = false;
        await page.evaluate(() => window.dispatchEvent(new Event('focus')));
      }
      const check = button(page, '查看保存结果');
      await expect(check).toBeEnabled();
      expect(lookups).toEqual([]);
      await check.press('Enter');
      await expect.poll(() => lookups).toEqual([posts[0].key]);
      if (switched.deny) {
        await expect(check).toBeEnabled();
        await expect(button(page, '按原请求重送')).toHaveCount(0);
        await expect(number).toHaveCount(0);
        expect(posts).toHaveLength(1);
        return;
      }
      await expect(button(page, '按原请求重送')).toBeEnabled();
    } finally { finish.resolve(); await tab.close(); }
  }
  await button(page, '按原请求重送').click();
  await expect(button(page, '更正记录')).toBeVisible();
  expect(posts).toHaveLength(2);
  expect(posts[1]).toEqual(posts[0]);
  expect(JSON.parse(posts[0].body)).toMatchObject({ action: 'create', authorityId: principal, purposeVersion: version,
    registration: { registrationNo: '登记甲', region: 'SH' } });
  expect(lookups).toEqual([posts[0].key]);
  expect(originals).toEqual(['true']);
  if (switched) return;
  await button(page, '更正记录').click();
  const until = page.getByLabel('失效日（不含）', { exact: true });
  await until.fill('2027-01-01');
  await expect(button(page, '保存')).toBeEnabled();
  await until.fill('');
  await number.fill(' 登记甲 ');
  await expect(button(page, '保存')).toBeDisabled();
  await number.press('Enter');
  await button(page, '取消编辑').click();
  await button(page, '更正记录').click();
  expect(posts).toHaveLength(2);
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
  const remount = await developmentRemount(page);
  expect(lookups).toEqual([posts[0].key, ...Array(2 + remount).fill(posts[2].key)]);
  expect(originals.slice(-2)).toEqual(['true', null]);
  expect(posts).toHaveLength(3);
}

async function sourceRequired({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [scope, personId, accountId, authorityId, revision, enrollmentId] = Array.from({ length: 6 }, () => randomUUID());
  const yes = { allowed: true };
  const writes: string[] = [];
  await page.route(/\/api\/v1\/(tax|contribution)\//, async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.split('/').at(-1);
    if (r.method() !== 'GET') { writes.push(r.method() + url.pathname); return route.abort(); }
    if (path === 'workspace') return route.fulfill({ json: { capabilities: {
      'tax.read': yes, 'tax.opening': yes, 'contribution.read': yes, 'contribution.enroll': yes,
    } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose');
      const items = kind === 'withholding' ? [{ kind, id: scope, label: '甲扣缴', authorityId }] :
        kind === 'account' ? [{ kind, id: accountId, label: '甲账户', revision, authorityId }] :
        kind === 'person' ? [{ kind, id: personId, label: '甲人员', capabilities: { opening: yes } }] :
        kind === 'enrollment' ? [{ kind, id: enrollmentId, label: 'pension', revision, accountId, personId,
          capabilities: { create: yes } }] : [];
      return route.fulfill({ json: { page: 1, items, hasMore: false } });
    }
    if (path === 'opening-balances' || path === 'proofs') return route.fulfill({
      json: { page: 1, items: [], hasMore: false },
    });
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/tax/opening-balances');
  const start = async (title: string, owner: string) => {
    await button(page, '新建' + title).press('Enter');
    await page.getByLabel(/^生效日/).fill('2025-03-01');
    await button(page, owner).press('Enter');
    await button(page, '甲人员').press('Enter');
  };
  await start('个税期初', '甲扣缴');
  const save = button(page, '保存');
  await page.getByLabel(/^期初来源/).fill('一二月合成');
  const answer = page.getByRole('combobox', { name: /^以前月份是否有发生额/ });
  await save.press('Enter');
  await expect(answer).toBeFocused();
  await answer.click();
  await page.getByRole('option', { name: '有', exact: true }).click();
  const through = page.getByLabel(/^截至月份/);
  await save.press('Enter');
  await expect(through).toBeFocused();
  await through.fill('2025-02');
  const add = button(page, '添加所得月');
  await save.press('Enter');
  await expect(add).toBeFocused();
  for (let i = 0; i < 2; i++) {
    await add.press('Enter');
    await page.getByLabel(/^所得月/).nth(i).fill(i ? '2025-02' : '2025-01');
    await page.getByLabel(/^来源行号/).nth(i).fill(i ? 'L2' : 'L1');
    await page.getByRole('combobox', { name: /^当月是否任职/ }).nth(i).click();
    await page.getByRole('option', { name: '否', exact: true }).click();
    for (const field of ['收入', '免税收入', '减除费用', '专项扣除', '专项附加扣除', '其他扣除', '减免税额', '已预扣税额']) {
      if (i && field === '收入') continue;
      await page.getByLabel(new RegExp('^' + field + '（元）')).nth(i).fill('0');
    }
  }
  const income = page.getByLabel(/^收入（元）/).last();
  await save.press('Enter');
  await expect(income).toBeFocused();
  await expect(page.getByText('请填写第 2 个所得月的收入（元）。')).toBeVisible();
  await expect(page.getByLabel(/^失效日/)).not.toHaveAttribute('required');
  await captureSimulation(page, info, '个税期初第二行漏收入');
  await income.fill('0');
  await button(page, '添加扣除明细').last().press('Enter');
  await save.press('Enter');
  await expect(page.getByLabel(/^扣除信息修订/)).toBeFocused();
  await expect(page.getByText(/第 2 个所得月第 1 条扣除明细的扣除信息修订/)).toBeVisible();
  await answer.click();
  await page.getByRole('option', { name: '无', exact: true }).click();
  await expect(through).toHaveCount(0);
  await expect(income).toHaveCount(0);
  await expect(page.locator('#source-editor input:invalid')).toHaveCount(0);
  await button(page, '取消编辑').press('Enter');
  await button(page, '放弃修改').press('Enter');
  await page.goto('/contribution/proofs');
  await start('参缴证明', '甲账户');
  await button(page, '养老保险 · ' + enrollmentId).press('Enter');
  await page.getByLabel(/^证明来源/).fill('账单');
  await page.getByLabel(/^原事件号/).fill('EV01');
  await page.getByLabel(/^原行号/).fill('L1');
  await page.getByLabel(/^来源版本/).fill('V1');
  await page.getByRole('combobox', { name: /^缴费状态/ }).click();
  await page.getByRole('option', { name: '已缴', exact: true }).click();
  await page.getByLabel(/^业务日/).fill('2025-03-01');
  await save.press('Enter');
  await expect(page.getByLabel(/^实际缴费/)).toBeFocused();
  await expect(page.getByText('请填写实际缴费（元）。')).toBeVisible();
  expect(writes).toEqual([]);
}

const requiredTitle = '040 模拟来源登记动态必填、个税期初多行与参缴证明缺项定位';
test(requiredTitle, sourceRequired);
native200Test(requiredTitle + ' 原生 200%', sourceRequired);

async function incomeReturn({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [scope, person, control, revision, member, result, requestId, line, other, taxLine, paid, recognition, otherTax] =
    Array.from({ length: 13 }, () => randomUUID());
  let taxRead = true, bankRead = true, confirmed = false;
  let recognitionStatus = 0, holdControl = false, controlStatus = 0;
  const controlRequested = Promise.withResolvers<void>(), controlReleased = Promise.withResolvers<void>();
  const retrying = Promise.withResolvers<void>(), respond = Promise.withResolvers<void>();
  let blockTax = 0, delayRead = false, direct = false;
  const returning = Promise.withResolvers<void>(), resume = Promise.withResolvers<void>();
  const wait = Promise.withResolvers<void>(), startedTax = Promise.withResolvers<void>();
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
    if (path === 'workspace' && delayRead) { returning.resolve(); await resume.promise; }
    if (path === 'workspace' && blockTax) {
      if (direct && blockTax === 403) { startedTax.resolve(); await wait.promise; }
      if (blockTax === 200) return route.fulfill({ json: { capabilities: {} } });
      return route.fulfill({ status: blockTax, json: { message: '不可见' } });
    }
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
      retrying.resolve();
      await respond.promise;
      confirmed = true;
    }
    if (path === 'recognitions/' + recognition && recognitionStatus) {
      expect(url.searchParams.has('passive')).toBe(false);
      return route.fulfill({ status: recognitionStatus, json: { message: '确认原件暂不可读' } });
    }
    if (path === 'commitments/' + control) {
      if (holdControl) { controlRequested.resolve(); await controlReleased.promise; }
      if (controlStatus) return route.fulfill({ status: controlStatus, json: { message: '控制记录暂不可读' } });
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
  const main = page.getByRole('region', { name: '所得确认正文' });
  const automatic = page.waitForRequest(r => new URL(r.url()).pathname === '/api/v1/tax/recognitions/' + recognition);
  try {
    await button(page, '按原请求重送').click();
    await retrying.promise;
    await main.focus();
  } finally { respond.resolve(); }
  await expect(page.getByText(recognition, { exact: true })).toBeVisible();
  expect(new URL((await automatic).url()).searchParams.getAll('passive')).toEqual(['true']);
  await expect(main).toBeFocused();
  expect(writes).toHaveLength(2);
  expect(writes[1]).toEqual(writes[0]);
  const controlBack = button(page, '返回控制记录'), recognitionLink = button(page, '查看所得确认原件');
  await expect(controlBack).toBeVisible();
  await controlBack.press('Enter');
  await expect(recognitionLink).toBeFocused();
  for (recognitionStatus of [503, 404]) {
    await recognitionLink.press('Enter');
    await expect(page.getByRole('alert').filter({ hasText: '确认原件暂不可读' })).toBeFocused();
    await expect(page.getByText(taxLine, { exact: true })).toHaveCount(0);
    await controlBack.press('Enter');
    await expect(recognitionLink).toBeFocused();
  }
  recognitionStatus = 503;
  await recognitionLink.press('Enter');
  const broken = page.getByRole('alert').filter({ hasText: '确认原件暂不可读' });
  await expect(broken).toBeFocused();
  await button(page, '重新读取').press('Enter');
  await expect(broken).toBeFocused();
  recognitionStatus = 0;
  await button(page, '重新读取').press('Enter');
  await expect(controlBack).toBeFocused();
  controlStatus = 503;
  await controlBack.press('Enter');
  await expect(page.getByRole('alert').filter({ hasText: '控制记录暂不可读' })).toBeFocused();
  controlStatus = 0;
  await button(page, '重新读取').press('Enter');
  await recognitionLink.press('Enter');
  await expect(controlBack).toBeFocused();
  holdControl = true;
  const region = page.getByRole('region', { name: '所得确认正文' });
  try {
    await controlBack.press('Enter');
    await controlRequested.promise;
    await region.focus();
  } finally { holdControl = false; controlReleased.resolve(); }
  await expect(recognitionLink).toBeVisible();
  await expect(region).toBeFocused();
  await recognitionLink.press('Enter');
  await expect(controlBack).toBeFocused();
  expect(writes).toHaveLength(2);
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
  taxRead = true;
  const deepLink = '/tax/commitments?' + new URLSearchParams({ control, request: requestId, memberLine: taxLine, paymentLine: line });
  const back = link(page, '返回所得确认');
  const problem = page.getByRole('heading', { name: '付款依据不可用' });
  bankRead = true;
  const reselect = page.locator('#income-reselect');
  for (const status of [200, 403]) {
    await page.goto('/tax/commitments');
    for (const option of Object.values(choices)) await button(page, option.label).click();
    await original.press('Enter');
    await expect(page.getByText('付款甲', { exact: true })).toBeVisible();
    blockTax = status;
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(problem).toBeVisible();
    await expect(page.getByText('付款甲', { exact: true })).toHaveCount(0);
    blockTax = 0;
    await button(page, '重新读取').press('Enter');
    await expect(page.getByText('付款甲', { exact: true })).toBeVisible();
    if (status === 200) {
      await back.press('Enter');
      await expect(reselect).toBeFocused();
      await captureSimulation(page, info, '撤读后重新选择');
    } else {
      delayRead = true;
      const body = page.getByRole('region', { name: '所得确认正文' });
      try {
        await page.goBack();
        await returning.promise;
        await body.focus();
      } finally { delayRead = false; resume.resolve(); }
      await expect(reselect).toBeVisible();
      await expect(body).toBeFocused();
    }
    await expect(page.getByText(taxLine, { exact: true })).toHaveCount(0);
    await expect(original).toHaveCount(0);
  }
  direct = true;
  for (const status of [403, 404, 200]) {
    blockTax = status;
    const previous = reads.length;
    await page.goto(deepLink);
    if (status === 403) {
      await startedTax.promise;
      try { await back.focus(); } finally { wait.resolve(); }
    }
    await expect(problem).toBeVisible();
    await expect(status === 403 ? back : problem).toBeFocused();
    await expect(page.getByText('回执甲', { exact: true })).toHaveCount(0);
    expect(reads).toHaveLength(previous);
    blockTax = 0;
    await button(page, '重新读取').press('Enter');
    await expect(page.getByText('回执甲', { exact: true })).toBeVisible();
    await back.press('Enter');
    await expect(page).toHaveURL(/\/tax\/commitments$/);
  }
}

const incomeTitle = '040 模拟所得读投影仅验原行返回、独立撤读和查回失联';
test(incomeTitle, incomeReturn);
native200Test(incomeTitle + ' 原生 200%', incomeReturn);

test('040 模拟工资投影核跨月多岗拟发、连续建立及错期失效', async ({ page }) => {
  const [assignment, other, person, period, wrongPeriod, t1, t2] = Array.from({ length: 7 }, () => randomUUID());
  const allowed = { allowed: true };
  let stale = false;
  const posts: { key: string; body: { periodId: string; plannedPaymentDate: string; trialIds: string[] } }[] = [];
  const originals = new Map<string, unknown>();
  const receipts = new Map<string, {id: string; revision: string}>();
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
      receipts.set(req.headers()['idempotency-key'], { id, revision });
      return route.fulfill({ json: data });
    }
    const id = path.split('/').at(-1)!;
    if (req.method() === 'GET' && path === 'command-receipts/' + id && receipts.has(id)) {
      return route.fulfill({ json: {
        requestId: id, action: 'create', assignmentId: assignment, periodId: period, personId: person,
        original: { kind: 'proposal', ...receipts.get(id) },
      } });
    }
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
  const background: string[] = [];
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
    if (recorded && r.method() === 'GET' && path.startsWith('opening-balances')) {
      if (path !== 'opening-balances/' + next || url.searchParams.get('passive') !== 'true') background.push(path);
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
  await expect(page.getByText(/当前无法核对原请求和对应期初/)).toBeVisible();
  expect(posts).toHaveLength(1);
  expect(posts[0].body).toMatchObject({ previous: id, action: 'correct', sourceId: external, month, payerId, personId,
    lines: [{ sourceLine: 'L1', definitionRevision: definition, amountCents: 23400, member: 'GROSS' }] });
  await refresh();
  await expect(button(page, '重读原件')).toBeVisible();
  unavailable = false;
  await button(page, '重读原件').click();
  await expect(page.getByText(next, { exact: true })).toBeVisible();
  expect(background).toEqual([]);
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
  let read = true, failed = true, refuse = false, hideCurrent = false, workspaceDown = false;
  let openingRevision = randomUUID();
  let choiceOpening = randomUUID();
  let nextRead: Promise<void> | undefined;
  let waiting = false, answered = false;
  let conflict: { key: string; body: unknown } | undefined;
  let held: Promise<void> | undefined;
  const value = { assignmentId, revision, memberId, proposalId, proposalRevision, ledgerVersion: 9,
    taxCents: 5100, monthTaxCents: 6500 };
  await page.route('**/api/v1/tax/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    const q = url.searchParams;
    const reject = () => route.fulfill({ status: 404, json: { message: '当前不可查看。' } });
    if (!read) return reject();
    if (path === 'workspace' && workspaceDown) return route.fulfill({ status: 503, json: { message: '税务工作区暂不可读。' } });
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
        kind === 'ledger' ? [{ ...base, id: ledgerId, revision: choiceOpening, label: '年度账甲' }] :
        kind === 'proposal' ? [other, proposalId].map(id => ({
          ...base, id, revision: id === other ? other : proposalRevision, assignmentId, label: due,
        })) :
        kind === 'assessment' && writes.length && q.get('page') === '2' ? [other, revision].map((id, i) => ({
          ...base, id, revision: id, assignmentId, sourceVersion: i ? proposalRevision : other, label: '评估第' + (i + 1) + '笔',
        })) : [];
      return route.fulfill({ json: { items, page: Number(q.get('page')), hasMore: kind === 'assessment' && q.get('page') === '1' } });
    }
    if (path === 'ledgers/' + ledgerId) {
      const json = { id: ledgerId, personId, scopeId: accountId, year: '2025', openingRevision, throughSequence: 9 };
      const hold = nextRead;
      nextRead = undefined;
      if (hold) { waiting = true; await hold; }
      await route.fulfill({ json });
      if (hold) answered = true;
      return;
    }
    if (path === 'command-receipts/' + writes[0]?.key) {
      lookups.push(writes[0].key);
      return route.fulfill({ json: { requestId: writes[0].key, action: 'evaluate', assignmentId, month: '2025-07',
        proposalId, proposalRevision, original: { kind: 'assessment', id: revision, revision } } });
    }
    if (url.pathname !== oldTaxPath(assignmentId) || q.get('month') !== '2025-07') return reject();
    if (r.method() === 'POST') {
      const attempt = { body: r.postDataJSON(), key: r.headers()['idempotency-key'] };
      if (!conflict) {
        conflict = attempt;
        return route.fulfill({ status: 409, json: { message: '累计账已变更' } });
      }
      writes.push(attempt);
      return route.abort('failed');
    }
    if (!q.has('revision') && workspaceDown) return route.fulfill({ json: { record: null } });
    if (!q.has('revision') && hideCurrent) return reject();
    if (!q.has('revision')) return writes.length ?
      route.fulfill({ status: 409, json: { code: 'M11_PENDING', message: '扣缴原件待核' } }) : route.fulfill({ json: { record: null } });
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
  for (const name of ['扣缴甲', '个税甲', '年度账甲', due + ' · ' + proposalId]) await button(page, name).click();
  // Same ledger and sequence. The independently read opening differs
  // from the chosen revision, so no evaluation can be submitted.
  await expect(page.locator('#settlement-read-error')).toContainText('请核对拟发清单、扣缴范围和税务累计账');
  await expect(button(page, '评估个税')).toHaveCount(0);
  expect(writes).toHaveLength(0);
  choiceOpening = openingRevision;
  await button(page, '更换税务累计账').click();
  await button(page, '放弃修改').click();
  let resume = () => {};
  nextRead = new Promise<void>(resolve => { resume = resolve; });
  for (const name of ['年度账甲', due + ' · ' + proposalId]) await button(page, name).click();
  await expect.poll(() => waiting).toBe(true);
  const firstOpening = openingRevision;
  choiceOpening = openingRevision = randomUUID();
  const reset = page.locator('#settlement-read-error').filter({ hasText: '请重新选择扣缴范围和累计账' });
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(reset).toBeVisible();
  resume();
  await expect.poll(() => answered).toBe(true);
  await expect(page.getByText(firstOpening, { exact: true })).toHaveCount(0);
  await expect(button(page, '评估个税')).toHaveCount(0);
  const selectAgain = async () => {
    for (const name of ['扣缴甲', '个税甲', '年度账甲', due + ' · ' + proposalId]) await button(page, name).click();
    await expect(button(page, '评估个税')).toBeVisible();
  };
  await selectAgain();
  const secondOpening = openingRevision;
  choiceOpening = openingRevision = randomUUID();
  await button(page, '评估个税').click();
  await expect(reset).toBeVisible();
  expect(conflict?.body).toEqual({ ledgerId, expectedVersion: 9, openingRevision: secondOpening, proposalId, proposalRevision });
  await expect(button(page, '评估个税')).toHaveCount(0);
  await expect(page.getByText(openingRevision, { exact: true })).toHaveCount(0);
  expect(writes).toHaveLength(0);
  await selectAgain();
  await expect(page.getByText(openingRevision, { exact: true })).toBeVisible();
  await page.getByLabel(/^拟发日/).fill('2025-08-04');
  await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
  await button(page, '继续编辑').click();
  await expect(page.getByLabel(/^拟发日/)).toHaveValue(due);
  await button(page, '评估个税').click();
  await expect(button(page, '重读原件')).toBeVisible();
  expect(writes).toHaveLength(1);
  expect(writes[0].key).not.toEqual(conflict?.key);
  expect(writes[0].body).toEqual({ ledgerId, expectedVersion: 9, openingRevision, proposalId, proposalRevision });
  expect(lookups).toEqual(Array(1 + await developmentRemount(page)).fill(writes[0].key));
  failed = false;
  choiceOpening = openingRevision = randomUUID();
  await button(page, '重读原件').press('Enter');
  await expect(page.getByText(openingRevision, { exact: true })).toHaveCount(0);
  await expect(page.getByText('51.00 元', { exact: true })).toBeVisible();
  await button(page, '返回当前办理').click();
  const prompt = page.getByText('请按拟发修订选择本月的评估原版。');
  await expect(page.getByText('没有可选记录。')).toBeVisible();
  await expect(prompt).toHaveCount(0);
  await expect(button(page, '按拟发清单评估')).toHaveCount(0);
  const version = page.getByRole('link', { name: /评估第2笔/ });
  await page.getByLabel('查找评估原版').fill('第2笔');
  await button(page, '下一页').click();
  await expect(version).toBeVisible();
  await expect(prompt).toHaveCount(0);
  await expect(button(page, '按拟发清单评估')).toHaveCount(0);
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
    if (active) {
      await expect(page.getByLabel('查找评估原版')).toBeVisible();
      await back.focus();
      release();
    }
    const denied = page.getByRole('alert').filter({ hasText: '当前不可查看评估原版' });
    await expect(denied).toBeVisible();
    await expect(page.getByLabel('查找评估原版')).toHaveValue('');
    await expect(active ? back : denied).toBeFocused();
    refuse = false;
    await button(page, '重新查询').click();
    await page.getByLabel('查找评估原版').fill('第2笔');
    await button(page, '下一页').click();
  }
  await version.press('Enter');
  await expect(page.getByText(revision, { exact: true })).toBeVisible();
  workspaceDown = true;
  await page.goBack();
  await expect(page.locator('#settlement-read-error')).toBeFocused();
  await expect(page.getByLabel('查找评估原版')).toHaveCount(0);
  await expect(page.getByText('51.00 元', { exact: true })).toHaveCount(0);
  workspaceDown = false;
  await page.locator('.object-page').getByRole('button', { name: '重新读取', exact: true }).click();
  await expect(page.getByLabel('查找评估原版')).toBeVisible();
  await button(page, '返回税务评估').click();
  await expect(enter).toBeFocused();
  hideCurrent = true;
  await enter.click();
  await expect(page.locator('#settlement-read-error')).toBeVisible();
  await expect(button(page, '按拟发清单评估')).toHaveCount(0);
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

async function singleAccountVisit({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(90_000);
  const [social, housing, secondPerson, secondAssignment, id, houseId, old, current, houseRev, firstPerson, firstAssignment] =
    Array.from({ length: 11 }, () => randomUUID());
  const from = '2025-08-01', month = '2025-08';
  const unexpected: string[] = [];
  let accountId = social, employer = true;
  await page.route('**/api/v1/contribution/**', route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/contribution/'.length);
    const q = url.searchParams, kind = q.get('purpose'), pension = accountId === social;
    const personId = pension ? secondPerson : firstPerson, assignmentId = pension ? secondAssignment : firstAssignment;
    const wrong = () => { unexpected.push(req.method() + ' ' + path); return route.fulfill({ status: 404, json: {} }); };
    const chosen = pension ? id : houseId, root = 'accounts/' + accountId + '/obligations';
    const detail = path === root + '/' + chosen;
    if (req.method() !== 'GET' || (!detail && q.has('includePayrollCollections'))) return wrong();
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'contribution.read': { allowed: true } } } });
    if (path === 'choices') {
      const items = kind === 'account' ? [{ id: accountId, kind, label: pension ? '社保乙' : '住房甲' }] :
        kind === 'person' ? [{ id: personId, kind, accountId, label: '获权人员' }] : [];
      return route.fulfill({ json: { page: 1, items, hasMore: false } });
    }
    const revision = q.get('revision');
    if (q.get('personId') !== personId || q.get('month') !== month ||
        (detail ? q.size !== 4 || q.get('includePayrollCollections') !== 'true' ||
          (pension ? revision !== current && revision !== old : revision !== houseRev) :
          path !== root || q.size !== 2)) return wrong();
    const earlier = revision === old;
    return route.fulfill({ json: { accountId, personId, month, capabilities: {}, items: [{
      accountId, assignmentId, id: chosen, revision: revision || (pension ? current : houseRev),
      previous: pension && !earlier ? old : undefined, from, status: 'determined', kind: pension ? 'pension' : 'housing',
      employeeCents: pension ? earlier ? 59200 : 59680 : 50000, deltaCents: pension && !earlier ? 480 : 0,
      payrollCents: pension ? earlier ? 0 : 59200 : detail ? 0 : 50000, reservedCents: 0,
      availableCents: pension ? earlier ? 59200 : 480 : detail ? 50000 : 0, collectedCents: 0, excessCents: 0,
      employerCents: employer ? 124000 : undefined,
    }] } });
  });
  await signIn(page);
  const text = (name: string) => page.getByText(name, { exact: true });
  const value = (name: string) => text(name).locator('..').locator('.object-field-value');
  for (accountId of [social, housing]) {
    const pension = accountId === social;
    await page.goto('/contribution/obligations');
    await page.getByLabel(/^业务日期/).fill(from);
    await button(page, pension ? '社保乙' : '住房甲').press('Enter');
    await button(page, '获权人员').press('Enter');
    await expect(value('当前工资已扣')).toHaveText(pension ? '592.00 元' : '500.00 元');
    await expect(text(pension ? housing : social)).toHaveCount(0);
    const open = link(page, '查看义务原件'), back = button(page, '返回参缴义务');
    await open.press('Enter');
    await expect(value('个人义务')).toHaveText(pension ? '596.80 元' : '500.00 元');
    await expect(value('承担任职')).toHaveText(pension ? secondAssignment : firstAssignment);
    await expect(value('核定时工资已扣')).toHaveText(pension ? '592.00 元' : '0.00 元');
    await expect(value('核定时可扣余额')).toHaveText(pension ? '4.80 元' : '500.00 元');
    await expect(text(pension ? houseId : id)).toHaveCount(0);
    await expect(page.getByText(/工资实扣历史|尚无工资实扣|扣收依据|分配号/)).toHaveCount(0);
    if (pension) {
      await expect(value('义务变化')).toHaveText('4.80 元');
      await expect(value('单位义务')).toHaveText('1,240.00 元');
      employer = false;
      await page.evaluate(() => window.dispatchEvent(new Event('focus')));
      await expect(text('单位义务')).toHaveCount(0);
      await expect(value('核定时工资已扣')).toHaveText('592.00 元');
      await expect(text('单位义务')).toHaveCount(0);
      await expect(text('1,240.00 元')).toHaveCount(0);
      await captureSimulation(page, info, '单账保留个人撤单位');
      await link(page, '查看上版义务').press('Enter');
      await expect(value('义务修订')).toHaveText(old);
      await expect(value('核定时工资已扣')).toHaveText('0.00 元');
      await expect(value('核定时可扣余额')).toHaveText('592.00 元');
      await page.goBack();
      await expect(link(page, '查看上版义务')).toBeFocused();
    }
    await back.press('Enter');
    await expect(open).toBeFocused();
  }
  // Independent, social-only sample for the same concurrent worker as housing above.
  const sole = randomUUID(), ledger = 'accounts/' + sole + '/obligations';
  const rows = ['pension', 'medical', 'unemployment', 'injury'].map((kind, i) => ({
    kind, accountId: sole, id: randomUUID(), revision: randomUUID(), assignmentId: firstAssignment,
    from, status: 'determined', employeeCents: [80000, 20000, 5000, 0][i], deltaCents: 0,
    payrollCents: [80000, 20000, 5000, 0][i], reservedCents: 0, availableCents: 0, collectedCents: 0, excessCents: 0,
  }));
  const actual: string[] = [];
  await page.route('**/api/v1/contribution/**', route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/contribution/'.length);
    const q = url.searchParams, kind = q.get('purpose'), row = rows.find(r => path === ledger + '/' + r.id);
    const reject = () => { unexpected.push(req.method() + ' ' + path); return route.fulfill({ status: 404, json: {} }); };
    if (req.method() !== 'GET' || (!row && q.has('includePayrollCollections'))) return reject();
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'contribution.read': { allowed: true } } } });
    if (path === 'choices') {
      const items = kind === 'account' ? [{ id: sole, kind, label: '甲的社保' }] :
        kind === 'person' ? [{ id: firstPerson, kind, accountId: sole, label: '兼岗人员甲' }] : [];
      return route.fulfill({ json: { items, page: 1, hasMore: false } });
    }
    if (q.get('personId') !== firstPerson || q.get('month') !== month ||
        (row ? q.size !== 4 || q.get('revision') !== row.revision || q.get('includePayrollCollections') !== 'true' :
          path !== ledger || q.size !== 2)) return reject();
    if (row) actual.push(row.id);
    return route.fulfill({ json: { accountId: sole, personId: firstPerson, month, capabilities: {},
      items: row ? [{ ...row, payrollCents: 0, availableCents: row.employeeCents }] : rows } });
  });
  await page.goto('/contribution/obligations');
  await page.getByLabel(/^业务日期/).fill(from);
  await button(page, '甲的社保').press('Enter');
  await button(page, '兼岗人员甲').press('Enter');
  const amounts = ['800.00 元', '200.00 元', '50.00 元', '0.00 元'];
  const names = ['养老保险', '医疗保险', '失业保险', '工伤保险'];
  const absent = async () => {
    await expect(page.getByText(/住房公积金|工资实扣历史|尚无工资实扣|扣收依据|分配号|1,550.00 元/)).toHaveCount(0);
    for (const code of [houseId, housing, secondAssignment, houseRev]) await expect(text(code)).toHaveCount(0);
  };
  await expect(value('个人义务')).toHaveText(amounts);
  await expect(value('当前工资已扣')).toHaveText(amounts);
  await expect(value('承担任职')).toHaveText(Array(4).fill(firstAssignment));
  await absent();
  for (const [i, name] of names.entries()) {
    const open = text(name).locator('..').getByRole('link', { name: '查看义务原件', exact: true });
    await open.press('Enter');
    await expect(value('义务修订')).toHaveText(rows[i].revision);
    await expect(value('义务原号')).toHaveText(rows[i].id);
    await expect(value('个人义务')).toHaveText(amounts[i]);
    await expect(value('承担任职')).toHaveText(firstAssignment);
    await expect(value('核定时工资已扣')).toHaveText('0.00 元');
    await absent();
    if (i === 3) await captureSimulation(page, info, '单账工伤明确为零');
    await button(page, '返回参缴义务').press('Enter');
    await expect(open).toBeFocused();
  }
  expect(actual).toEqual(rows.map(row => row.id));
  expect(unexpected).toEqual([]);
}

const singleTitle = '040 模拟单账参缴、养老重核两版快照、单位单撤与公积金隔离';
test(singleTitle, singleAccountVisit);
native200Test(singleTitle + ' 原生 200%', singleAccountVisit);

async function collectionVisit({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(155_000);
  const uuid = () => randomUUID();
  const [accountId, personId, assignmentId, old, current, assessment, newer, e1, e2, e3, e4] =
    Array.from({ length: 11 }, uuid);
  const kinds = ['pension', 'medical', 'unemployment', 'injury', 'housing'];
  const positive = kinds.map(uuid), originalPositive = kinds.map(uuid);
  const negative = kinds.map(uuid), replaced = kinds.map(uuid);
  const base = kinds.map((kind, i) => ({ kind, assignmentId, obligationId: uuid(), revision: i ? uuid() : old }));
  // The housing line is taken over by another eligible assignment on re-assessment.
  const otherAssignment = uuid();
  const fresh = base.map((row, i) => ({ ...row, revision: i ? uuid() : current,
    assignmentId: row.kind === 'housing' ? otherAssignment : assignmentId }));
  const id = base[0].obligationId, month = '2025-08', from = month + '-01';
  const amounts = [80000, 20000, 5000, 0, 50000];
  const [first, refundEvent, replacement] = Array.from({ length: 3 }, uuid);
  function event(eventId: string, previousEventId: string | undefined, mode: 'initial' | 'extra' | 'cancel-extra' | 'cancel' | 'new') {
    const carry = mode === 'extra' || mode === 'cancel-extra', refund = mode === 'cancel';
    return { eventId, previousEventId, assessmentRevision: mode === 'new' ? newer : assessment,
      status: 'valid', reversal: refund || mode === 'cancel-extra',
      deltaCents: carry ? 0 : refund ? -155000 : 155000, monthCents: refund ? 0 : 155000,
      lines: (mode === 'new' ? fresh : base).map((row, index) => ({
        ...row, carried: index !== 3 && carry, allocationId: index === 3 ? undefined :
          (refund ? negative : mode === 'new' ? replaced : eventId === first ? originalPositive : positive)[index],
        originalAllocationId: refund && index !== 3 ? originalPositive[index] : undefined,
        deltaCents: carry ? 0 : refund ? -amounts[index] : amounts[index], monthCents: refund ? 0 : amounts[index],
      })),
    };
  }
  const head = event(e1, undefined, 'initial');
  const chain = [head, { ...event(e2, e1, 'extra'), status: 'invalid' },
    { ...event(e3, e2, 'cancel-extra'), status: 'invalid' }, event(e4, e3, 'extra')];
  const reversed = [{ ...event(first, undefined, 'initial'), status: 'invalid' },
    { ...event(refundEvent, first, 'cancel'), status: 'invalid' }, event(replacement, refundEvent, 'new')];
  const item = (revision: string, snapshot: boolean) => ({
    accountId, id, assignmentId, revision, previous: revision === old ? undefined : old, from, kind: 'pension',
    status: 'determined', reviewRequired: snapshot, employeeCents: 80000, deltaCents: 0, reservedCents: 0, collectedCents: 0, excessCents: 0,
    payrollCents: snapshot ? 0 : 80000, availableCents: snapshot ? 80000 : 0,
  });
  const original = 'accounts/' + accountId + '/obligations';
  let events = chain, wait = false, failure = 0;
  // The mock supplies the two wire variants. No registration rights are sent to the browser.
  let proofRegistrationRedacted = false;
  const held = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
  const requests: string[] = [], unexpected: string[] = [];
  await page.route('**/api/v1/contribution/**', async route => {
    const req = route.request(), url = new URL(req.url()), q = url.searchParams;
    const path = url.pathname.slice('/api/v1/contribution/'.length);
    const bad = () => { unexpected.push(req.method() + ' ' + path); return route.fulfill({ status: 400, json: {} }); };
    if (req.method() !== 'GET' || (path !== original + '/' + id && q.has('includePayrollCollections'))) return bad();
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'contribution.read': { allowed: true } } } });
    if (path === 'choices') {
      const kind = q.get('purpose');
      const items = kind === 'account' ? [{ kind, id: accountId, label: '上海社保' }] :
        kind === 'person' ? [{ kind, accountId, id: personId, label: '兼岗甲' }] : [];
      return route.fulfill({ json: { page: 1, hasMore: false, items } });
    }
    if (q.get('personId') !== personId || q.get('month') !== month) return bad();
    const result = { accountId, personId, month, capabilities: {} };
    if (path === original && q.size === 2) return route.fulfill({ json: { ...result, items: [item(current, false)] } });
    const revision = q.get('revision');
    if (path !== original + '/' + id || q.size !== 4 || q.get('includePayrollCollections') !== 'true' ||
      (revision !== old && revision !== current)) return bad();
    requests.push(revision);
    if (failure) return route.fulfill({ status: failure, json: { message: '无法核对原件。' } });
    const payrollCollections = proofRegistrationRedacted ? undefined :
      revision === old && events === reversed ? reversed.slice(0, 2) : events;
    const json = { ...result, items: [item(revision, true)], payrollCollections };
    if (wait) { wait = false; held.resolve(); await release.promise; }
    return route.fulfill({ json });
  });
  await signIn(page);
  await page.goto('/contribution/obligations');
  await page.getByLabel(/^业务日期/).fill(from);
  await button(page, '上海社保').press('Enter');
  await button(page, '兼岗甲').press('Enter');
  const exact = (text: string) => page.getByText(text, { exact: true });
  const value = (text: string) => exact(text).locator('..').locator('.object-field-value:visible');
  const open = link(page, '查看义务原件'), prior = link(page, '查看上版义务');
  const back = button(page, '返回参缴义务');
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  const history = exact('工资实扣历史'), empty = page.getByText(/本版及此前尚无工资实扣/);
  await expect(value('当前工资已扣')).toHaveText('800.00 元');
  await expect(exact(assignmentId)).toBeVisible();
  await expect(history).toHaveCount(0);
  expect(requests).toEqual([]);
  await prior.press('Enter');
  await expect(history).toBeVisible();
  expect(requests).toEqual([old]);
  await expect(exact('核定时义务与扣收情况需要核对。')).toBeVisible();
  await expect(exact('当前义务与扣收情况需要核对。')).toHaveCount(0);
  await expect(value('核定时工资已扣')).toHaveText('0.00 元');
  await expect(value('该次实扣')).toHaveText(['1,550.00 元', '0.00 元', '0.00 元', '0.00 元']);
  await expect(value('该次后全月实扣')).toHaveText(Array(4).fill('1,550.00 元'));
  await expect(value('原采用现状')).toHaveText(['核验通过', '已失效', '已失效', '核验通过']);
  await expect(exact('第 3 次 · 冲回')).toBeVisible();
  const details = page.locator('details').filter({ hasText: '扣收依据' });
  const positiveAmounts = ['800.00 元', '200.00 元', '50.00 元', '0.00 元', '500.00 元'];
  const zero = Array(5).fill('0.00 元');
  const rowValues = (index: number, name: string) => details.nth(index).getByText(name, { exact: true })
    .locator('..').locator('.object-field-value');
  const insuranceNames = ['养老保险', '医疗保险', '失业保险', '工伤保险', '住房公积金'];
  const checkLines = async (index: number, lines: typeof base, allocations: string[], carried = false, targets?: string[]) => {
    const breakdown = details.nth(index).locator('section.object-detail-section');
    await expect(breakdown).toHaveCount(5);
    for (const [i, name] of insuranceNames.entries()) {
      const row = breakdown.nth(i);
      await expect(row.getByRole('heading')).toHaveText(name + (i !== 3 && carried ? ' · 沿用原分配' : ''));
      for (const [label, ids] of [['分配号', allocations], ['冲回所指分配号', targets]] as const) {
        const field = row.getByText(label, { exact: true });
        if (i === 3 || !ids) await expect(field).toHaveCount(0);
        else await expect(field.locator('..').locator('.object-field-value')).toHaveText(ids[i]);
      }
    }
    await expect(rowValues(index, '义务原号')).toHaveText(lines.map(line => line.obligationId));
    await expect(rowValues(index, '义务修订')).toHaveText(lines.map(line => line.revision));
    await expect(rowValues(index, '承担任职')).toHaveText(lines.map(line => line.assignmentId));
  };
  const checkEvent = async (index: number, entry: typeof head) => {
    await expect(rowValues(index, '扣收事件号')).toHaveText(entry.eventId);
    await expect(rowValues(index, '该次核定修订')).toHaveText(entry.assessmentRevision);
    if (entry.previousEventId) await expect(rowValues(index, '上一事件号')).toHaveText(entry.previousEventId);
    else await expect(rowValues(index, '上一事件号')).toHaveCount(0);
  };
  for (let index = 0; index < 4; index++) {
    const section = details.nth(index);
    await section.locator('summary').press('Enter');
    await expect(rowValues(index, '该次实扣')).toHaveText(index ? zero : positiveAmounts);
    await expect(rowValues(index, '该次后全月实扣')).toHaveText(positiveAmounts);
    await checkEvent(index, chain[index]);
    for (const i of [0, 1, 2, 4]) await expect(section.getByText(positive[i], { exact: true })).toBeVisible();
    await expect(section.getByText(positive[3], { exact: true })).toHaveCount(0);
    await checkLines(index, base, positive, index !== 0);
    await expect(section.getByText(/沿用原分配/)).toHaveCount(index ? 4 : 0);
    await section.locator('summary').press('Enter');
  }
  await details.nth(2).locator('summary').press('Enter');
  await captureSimulation(page, info, '追加反向沿用分配');
  // Only the intermediate enrollment used by a proof loses read permission.
  // The selected original stays readable, both with and without collection events.
  let oldReads = 1;
  const checkOldRead = () => expect(requests).toEqual(Array(++oldReads).fill(old));
  const checkOmitted = async () => {
    const response = page.waitForResponse(r => r.url().includes(original + '/' + id) && r.status() === 200);
    await refresh();
    expect(await (await response).json()).not.toHaveProperty('payrollCollections');
    await expect(value('义务修订')).toHaveText(old);
    await expect(value('个人义务')).toHaveText('800.00 元');
    await expect(history).toHaveCount(0);
    await expect(empty).toHaveCount(0);
    await expect(details).toHaveCount(0);
    checkOldRead();
    for (const code of [e1, e2, e3, e4, ...positive, base[4].obligationId, assessment]) await expect(exact(code)).toHaveCount(0);
  };
  proofRegistrationRedacted = true;
  await checkOmitted();
  await captureSimulation(page, info, '中间登记撤权保留目标原件');
  proofRegistrationRedacted = false;
  await refresh();
  await expect(value('该次实扣')).toHaveText(['1,550.00 元', '0.00 元', '0.00 元', '0.00 元']);
  checkOldRead();
  events = [];
  proofRegistrationRedacted = true;
  await checkOmitted();
  proofRegistrationRedacted = false;
  await refresh();
  await expect(empty).toBeVisible();
  await expect(history).toHaveCount(0);
  checkOldRead();
  await captureSimulation(page, info, '足权无事件');
  events = reversed;
  await refresh();
  await expect(value('该次实扣')).toHaveText(['1,550.00 元', '-1,550.00 元']);
  await expect(value('该次后全月实扣')).toHaveText(['1,550.00 元', '0.00 元']);
  await expect(value('原采用现状')).toHaveText(['已失效', '已失效']);
  await expect(exact('第 2 次 · 冲回')).toBeVisible();
  const checkReversedPrefix = async () => {
    for (const i of [0, 1]) {
      const toggle = details.nth(i).locator('summary');
      await toggle.press('Enter');
      await checkEvent(i, reversed[i]);
      await checkLines(i, base, i ? negative : originalPositive, false, i ? originalPositive : undefined);
      await expect(rowValues(i, '分配号')).toHaveText((i ? negative : originalPositive).filter((_, j) => j !== 3));
      await expect(rowValues(i, '冲回所指分配号')).toHaveText(i ? originalPositive.filter((_, j) => j !== 3) : []);
      await expect(rowValues(i, '该次后全月实扣')).toHaveText(i ? zero : positiveAmounts);
      await expect(rowValues(i, '该次实扣')).toHaveText(i ?
        ['-800.00 元', '-200.00 元', '-50.00 元', '0.00 元', '-500.00 元'] : positiveAmounts);
      await toggle.press('Enter');
    }
  };
  await checkReversedPrefix();
  await details.nth(1).locator('summary').press('Enter');
  await expect(exact(otherAssignment)).toHaveCount(0);
  await expect(exact(replacement)).toHaveCount(0);
  checkOldRead();
  await expect(exact(newer)).toHaveCount(0);
  await captureSimulation(page, info, '原版整笔冲回截至前件');
  await back.press('Enter');
  await expect(prior).toBeFocused();
  await open.press('Enter');
  await expect(value('该次实扣')).toHaveText(['1,550.00 元', '-1,550.00 元', '1,550.00 元']);
  await expect(value('原采用现状')).toHaveText(['已失效', '已失效', '核验通过']);
  await expect(exact('第 2 次 · 冲回')).toBeVisible();
  await checkReversedPrefix();
  await details.nth(2).locator('summary').press('Enter');
  expect(requests).toEqual([...Array(oldReads).fill(old), current]);
  await checkLines(2, fresh, replaced);
  await expect(rowValues(2, '该次实扣')).toHaveText(positiveAmounts);
  await expect(rowValues(2, '该次后全月实扣')).toHaveText(positiveAmounts);
  await expect(rowValues(2, '分配号')).toHaveText(replaced.filter((_, i) => i !== 3));
  await checkEvent(2, reversed[2]);
  await captureSimulation(page, info, '重核后公积金承担岗变更');
  const delayed = Promise.withResolvers<void>(), deliver = Promise.withResolvers<void>();
  const query = (url: URL) => url.pathname.endsWith('/' + original + '/' + id);
  await page.route(query, async route => {
    delayed.resolve();
    await deliver.promise;
    await route.fulfill({ json: { accountId, personId, month, capabilities: {},
      items: [item(current, true)], payrollCollections: reversed } });
  }, { times: 1 });
  const pending = page.waitForRequest(r => query(new URL(r.url())));
  await refresh();
  const request = await pending;
  try {
    await delayed.promise;
    const q = new URL(request.url()).searchParams;
    expect(request.method()).toBe('GET');
    expect(Object.fromEntries(q)).toEqual({ personId, month, revision: current, includePayrollCollections: 'true' });
    expect(q.size).toBe(4);
    failure = 404;
    await refresh();
    await expect(button(page, '重新读取')).toBeVisible();
    await expect(history).toHaveCount(0);
    await expect(exact(current)).toHaveCount(0);
  } finally { deliver.resolve(); }
  const response = await request.response();
  expect(response?.status()).toBe(200);
  await response!.finished();
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(button(page, '重新读取')).toBeVisible();
  await expect(history).toHaveCount(0);
  await expect(exact(current)).toHaveCount(0);
  await expect(exact(replacement)).toHaveCount(0);
  failure = 0;
  await button(page, '重新读取').press('Enter');
  await expect(value('该次实扣')).toHaveText(['1,550.00 元', '-1,550.00 元', '1,550.00 元']);
  // The housing enrollment changes after the new adoption. The server rechecks
  // that same event and reports it invalid without changing historical amounts.
  events = reversed.map(entry => ({ ...entry, status: 'invalid' }));
  await refresh();
  await expect(value('原采用现状')).toHaveText(['已失效', '已失效', '已失效']);
  await expect(value('该次实扣')).toHaveText(['1,550.00 元', '-1,550.00 元', '1,550.00 元']);
  await details.nth(2).locator('summary').press('Enter');
  await checkEvent(2, reversed[2]);
  await checkLines(2, fresh, replaced);
  await expect(rowValues(2, '该次实扣')).toHaveText(positiveAmounts);
  await captureSimulation(page, info, '后续登记改变仍查原来实扣');
  events = [{ ...head, status: 'unknown' }];
  await refresh();
  await expect(button(page, '重新读取')).toBeVisible();
  await expect(exact(assignmentId)).toHaveCount(0);
  await expect(exact(otherAssignment)).toHaveCount(0);
  await expect(history).toHaveCount(0);
  for (failure of [503, 404]) {
    const done = page.waitForResponse(r => r.url().includes(original + '/' + id) && r.status() === failure);
    await button(page, '重新读取').press('Enter');
    await done;
    await expect(button(page, '重新读取')).toBeVisible();
    await expect(exact(current)).toHaveCount(0);
    await expect(empty).toHaveCount(0);
  }
  failure = 0;
  events = reversed;
  const late = page.waitForEvent('requestfinished', r => r.url().includes(original + '/' + id));
  wait = true;
  try {
    await button(page, '重新读取').press('Enter');
    await held.promise;
    await page.goBack();
    await expect(open).toBeFocused();
  } finally { release.resolve(); }
  await late;
  await expect(value('当前工资已扣')).toHaveText('800.00 元');
  await expect(history).toHaveCount(0);
  expect(requests).toEqual([...Array(oldReads).fill(old), ...Array(8).fill(current)]);
  expect(unexpected).toEqual([]);
}

const collectionTitle = '040 模拟参缴义务精确原件、实扣承继与冲回、两版截止点、撤权及迟回';
test(collectionTitle, collectionVisit);
native200Test(collectionTitle + ' 原生 200%', collectionVisit);

async function accounts({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [personId, assignmentId, social, housing, x, y, l1, l2, s1, s2, old, current, proof, proofRev] =
    Array.from({ length: 14 }, () => randomUUID());
  const yes = { allowed: true }, month = '2025-07', from = month + '-01';
  const writes: { key: string; body: unknown }[] = [];
  let unavailable = true, home = true, employer = true, allowed = true;
  let receiptReads = 0, originalReads = 0;
  const lines = (previous: boolean) => [social, housing].map((accountId, i) => ({
    id: i ? l2 : l1, revision: i ? y : previous ? old : current, accountId, assignmentId,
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
    expect(q.getAll('includePayrollCollections')).toEqual(path === 'accounts/' + social + '/obligations/' + l1 ? ['true'] : []);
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
    if (path === 'command-receipts/' + writes[0]?.key) {
      receiptReads++;
      if (!allowed) return missing();
      // The receipt projects the month and the assignment on the
      // original. The person is checked on the independently read body.
      return route.fulfill({ json: {
        requestId: writes[0].key, action: 'reassess', month,
        original: { kind: 'assessment', id: assignmentId, revision: s2 },
      } });
    }
    if (!home || path !== 'assignments/' + assignmentId + '/assessment' || q.get('month') !== month) return missing();
    if (r.method() === 'POST') {
      writes.push({ key: r.headers()['idempotency-key'], body: r.postDataJSON() });
      return route.abort('failed');
    }
    if (q.get('revision') === s2) {
      expect(q.getAll('passive')).toEqual(['true']);
      originalReads++;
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
  const remount = await developmentRemount(page);
  expect([receiptReads, originalReads]).toEqual([3 + remount, 3 + remount]);
  allowed = false;
  await refresh();
  await expect(page.getByText('当前无法核对原办理权限。')).toBeVisible();
  await expect(page.getByText(s2, { exact: true })).toHaveCount(0);
  await expect(page.getByText(writes[0].key, { exact: false })).toHaveCount(0);
  expect([receiptReads, originalReads]).toEqual([4 + remount, 3 + remount]);
  allowed = true;
  await button(page, '重读原件').click();
  await expect(page.getByText(s2, { exact: true })).toBeVisible();
  expect([receiptReads, originalReads]).toEqual([5 + remount, 4 + remount]);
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

async function limitedAssessment({ page }: { page: Page }, info: TestInfo) {
  await inspectAssessment(page, info, true);
}

async function otherAssessment({ page }: { page: Page }, info: TestInfo) {
  await inspectAssessment(page, info, false);
}

async function restoredAssessment({ page }: { page: Page }, info: TestInfo) {
  await inspectAssessment(page, info, false, true);
}

async function inspectAssessment(page: Page, info: TestInfo, restrict: boolean, revokeAfterLookup = false) {
  info.setTimeout(115_000);
  const [a, b, accountId, personId, ledgerId, proposalId, proposalRevision, revision, memberId] =
    Array.from({ length: 9 }, () => randomUUID());
  const yes = { allowed: true };
  const posts: string[] = [];
  let outage = false, restoredSelection = false;
  let revoked = false, hidden = false, receipts = 0, originals = 0;
  const openingRevision = randomUUID();
  let reveal = false, readable = false, delayedReceipt = false, block = false, pause = false, canEvaluate = true;
  const started = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
  const waitingReceipt = Promise.withResolvers<void>(), releaseReceipt = Promise.withResolvers<void>();
  const returnedReceipt = Promise.withResolvers<void>();
  const month = '2025-07';
  await page.context().route('**/api/v1/tax/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    const missing = () => route.fulfill({ status: 503, json: { message: '原件暂不可读' } });
    if (path === 'workspace' && hidden) return route.fulfill({ json: { capabilities: { 'tax.setup.read': yes } } });
    if (path === 'workspace' && outage) return route.fulfill({ status: 503, json: { message: '工作区核权失败' } });
    if (path === 'workspace' && !canEvaluate) return route.fulfill({ json: { capabilities: { 'tax.read': yes } } });
    if (path === 'workspace' && block) return route.fulfill({ status: 403, json: { message: '评估读取已撤回' } });
    if (path === 'workspace' && pause) { started.resolve(); await release.promise; }
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'tax.read': yes, 'tax.evaluate': yes } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose');
      const base = { kind, personId, accountId, capabilities: { evaluate: yes } };
      const items = kind === 'withholding' ? [{ kind, id: accountId, label: '甲扣缴' }] :
        kind === 'person' ? [{ ...base, id: personId, label: '甲人员' }] :
        kind === 'ledger' ? [{ ...base, id: ledgerId, revision: openingRevision, label: '甲税账' }] :
        kind === 'proposal' ? [{ ...base, assignmentId: b, id: proposalId, revision: proposalRevision, label: '乙岗清单' }] : [];
      return route.fulfill({ json: { items, page: 1, hasMore: false } });
    }
    if (path === 'ledgers/' + ledgerId) return route.fulfill({ json: {
      id: ledgerId, personId, scopeId: accountId, year: '2025', openingRevision, throughSequence: 1,
    } });
    if (path === 'command-receipts/' + posts[0]) {
      receipts++;
      if (revoked || hidden) return route.fulfill({ status: 404, json: { message: '回执不可用' } });
      if (delayedReceipt) { waitingReceipt.resolve(); await releaseReceipt.promise; }
      const result = await (reveal ? route.fulfill({ json: {
      requestId: posts[0], action: 'evaluate', assignmentId: b, month,
      original: { kind: 'assessment', id: revision, revision },
      } }) : missing());
      if (delayedReceipt) returnedReceipt.resolve();
      return result;
    }
    if (url.pathname === oldTaxPath(b) && r.method() === 'POST') {
      posts.push(r.headers()['idempotency-key']);
      return route.abort('failed');
    }
    if (r.method() !== 'GET' || ![oldTaxPath(a), oldTaxPath(b)].includes(url.pathname)) return missing();
    if (restoredSelection && !url.searchParams.has('revision') && url.pathname === oldTaxPath(b))
      return route.fulfill({ status: 409, json: { code: 'M11_ASSESSMENT_SELECTION', message: '请按原件选择评估记录' } });
    if (!url.searchParams.has('revision') && url.pathname === oldTaxPath(b) && posts.length)
      return route.fulfill({ status: 404, json: { message: '当前评估不可读。' } });
    if (!url.searchParams.has('revision')) return route.fulfill({ json: { record: null } });
    if (url.pathname !== oldTaxPath(b) || !readable || url.searchParams.get('revision') !== revision) return missing();
    originals++;
    expect(url.searchParams.getAll('passive')).toEqual(['true']);
    if (hidden) return route.fulfill({ status: 404, json: { message: '原件不可用' } });
    return route.fulfill({ json: { record: null, regular: {
      assignmentId: b, revision, proposalId, proposalRevision, memberId, ledgerVersion: 1, taxCents: 123, monthTaxCents: 123,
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
    for (const name of ['甲人员', '甲税账', '乙岗清单 · ' + proposalId, '评估个税']) await button(second, name).click();
    await expect(button(second, '按原请求重试评估个税')).toBeVisible();
    if (restrict) {
      outage = restoredSelection = true;
      await second.evaluate(() => window.dispatchEvent(new Event('focus')));
      await expect(second.locator('#assessment-form')).toHaveCount(0);
      await expect(second.locator('#settlement-read-error')).toBeVisible();
      outage = false;
      await second.evaluate(() => window.dispatchEvent(new Event('focus')));
      await expect(button(second, '按拟发清单评估')).toBeVisible();
      await expect(second.locator('[data-prior-request]')).toBeVisible();
      await expect(second.locator('[data-prior-request]')).toHaveAttribute('data-prior-request', '');
      await expect(second.getByText(posts[0], { exact: false })).toHaveCount(0);
      await expect(button(second, '按原请求重试评估个税')).toHaveCount(0);
      await expect(second.getByLabel(/^拟发日/)).toHaveCount(0);
      expect(posts).toHaveLength(1);
      restoredSelection = false;
    }
    await second.reload();
    await expect(second.locator('#settlement-read-error')).toBeVisible();
    await expect(button(second, '查看保存结果')).toBeVisible();
    await expect(button(second, '按拟发清单评估')).toHaveCount(0);
    const recover = button(second, '查看保存结果'), leave = button(second, '关闭上次查回结果');
    await recover.press('Enter');
    await expect(leave).toBeFocused();
    await expect(second.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    await leave.press('Enter');
    await expect(recover).toBeFocused();
    await recover.press('Enter');
    await expect(leave).toBeFocused();
    await expect(second.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    block = true;
    await leave.press('Enter');
    await expect(second.locator('#settlement-read-error')).toBeFocused();
    await expect(recover).toHaveCount(0);
    block = false;
    await page.bringToFront();
    const check = button(page, '查看保存结果');
    const close = button(page, '关闭上次查回结果');
    if (revokeAfterLookup) {
      reveal = readable = true;
      const before = receipts;
      await check.press('Enter');
      const success = page.getByText('原请求已保存。', { exact: true });
      await expect(success).toBeVisible();
      await expect(page.getByText(revision, { exact: true })).toBeVisible();
      const readsPerVisit = 1 + await developmentRemount(page);
      expect(receipts - before).toBe(readsPerVisit);
      const reads = originals;
      for (const revokeRead of [false, true]) {
        await second.bringToFront();
        revoked = true;
        canEvaluate = false;
        hidden = revokeRead;
        const current = receipts;
        await page.bringToFront();
        if (current === receipts) {
          await page.evaluate(() => window.dispatchEvent(new Event('focus')));
        }
        // Losing evaluation closes the editor and mounts the lookup on
        // the desk. Losing read access then refreshes that same panel.
        const expected = current + (revokeRead ? 1 : readsPerVisit);
        await expect.poll(() => receipts).toBe(expected);
        await expect(page.getByText(/当前无法核对原办理权限/)).toBeVisible();
        await expect(success).toHaveCount(0);
        await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
        await expect(page.getByText(posts[0], { exact: false })).toHaveCount(0);
        await expect(page.locator('[data-prior-request="' + posts[0] + '"]')).toHaveCount(0);
        expect(originals).toBe(reads);
      }
      expect(posts).toHaveLength(1);
      return;
    }
    await check.press('Enter');
    await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    await expect(page.getByLabel(/^拟发日/)).toHaveCount(0);
    if (restrict) {
      await close.press('Enter');
      await expect(check).toBeFocused();
      delayedReceipt = true;
      await check.press('Enter');
      await waitingReceipt.promise;
      try {
        await close.press('Enter');
        await expect(check).toBeDisabled();
      } finally { releaseReceipt.resolve(); }
      await returnedReceipt.promise;
      delayedReceipt = false;
      await expect(check).toBeFocused();
      await check.press('Enter');
      await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
      canEvaluate = false;
      await close.press('Enter');
      await expect(check).toBeFocused();
      await expect(button(page, '按拟发清单评估')).toHaveCount(0);
      await expect(page.getByLabel(/^拟发日/)).toHaveCount(0);
      expect(posts).toHaveLength(1);
      return;
    }
    await expect(close).toBeFocused();
    await close.press('Enter');
    await expect(check).toBeFocused();
    await check.press('Enter');
    await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    pause = true;
    const body = page.getByRole('region', { name: '税务评估正文' });
    try {
      await close.press('Enter');
      await started.promise;
      await body.focus();
    } finally { pause = false; release.resolve(); }
    await expect(check).toBeEnabled();
    await expect(body).toBeFocused();
    reveal = delayedReceipt = true;
    await check.press('Enter');
    await waitingReceipt.promise;
    try {
      await expect(page.getByLabel(/^拟发日/)).toHaveCount(0);
      const drawer = info.title.endsWith('原生 200%');
      const nav = button(page, drawer ? '打开导航' : '切换应用');
      await nav.press('Enter');
      if (drawer) await expect(button(page, '关闭导航')).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(nav).toBeFocused();
      await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    } finally { releaseReceipt.resolve(); }
    await returnedReceipt.promise;
    delayedReceipt = false;
    await close.press('Enter');
    await expect(check).toBeFocused();
    await check.press('Enter');
    await expect(button(page, '重读原件')).toBeVisible();
    await expect(page.getByLabel(/^拟发日/)).toHaveCount(0);
    readable = true;
    await button(page, '重读原件').click();
    await expect(page.getByText(revision, { exact: true })).toBeVisible();
    await close.press('Enter');
    await expect(page.locator('#settlement-title')).toBeFocused();
    await expect(button(page, '甲人员')).toBeVisible();
    await expect(page.getByLabel(/^拟发日/)).toHaveValue('2025-07-25');
    await captureSimulation(page, info, '异岗查回保留拟发日');
    expect(new URL(page.url()).searchParams.get('assignment')).toBe(a);
    expect(posts).toHaveLength(1);
  } finally { release.resolve(); await second.close(); }
}

const restoredTitle = '040 模拟评估已查回后单撤办理权和读权';
test(restoredTitle, restoredAssessment);
native200Test(restoredTitle + ' 原生 200%', restoredAssessment);
const assessmentTitle = '040 模拟双标签同一经办人查回另一任职，重读失败和成功均保留本页草稿';
const limitedTitle = '040 模拟双标签同一经办人评估单撤办理权后保留同号查回';
test(limitedTitle, limitedAssessment);
native200Test(limitedTitle + ' 原生 200%', limitedAssessment);
test(assessmentTitle, otherAssessment);
native200Test(assessmentTitle + ' 原生 200%', otherAssessment);

async function ledgerFlow({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(90_000);
  const [scopeId, personId, id, openingRevision] = Array.from({ length: 4 }, () => randomUUID());
  const amounts = (incomeCents: number, expensesCents: number, specialCents: number, withheldCents: number) => ({
    incomeCents, expensesCents, specialCents, withheldCents, additionalCents: 0, exemptCents: 0, reliefCents: 0, otherCents: 0,
  });
  const openingTotals = amounts(4800000, 3000000, 930000, 26100);
  const lines = [
    { sequence: 2, incomeDate: '2025-07-25', recordedAt: '2025-12-31T15:59:59.123456Z',
      current: amounts(2000000, 500000, 155000, 40350), cumulative: amounts(6800000, 3500000, 1085000, 66450) },
    { sequence: 3, incomeDate: '2025-08-25', recordedAt: '2025-12-31T16:00:00.654321Z',
      current: amounts(2000000, 500000, 155000, 40350), cumulative: amounts(8800000, 4000000, 1240000, 106800) },
    { sequence: 4, incomeDate: '2025-08-29', recordedAt: '2026-01-01T01:00:00Z',
      current: amounts(200000, 0, 0, 17200), cumulative: amounts(9000000, 4000000, 1240000, 124000) },
  ].map(line => ({ ...line, incomeOrder: 1, recognitionId: randomUUID(), commitmentId: randomUUID(), assessmentRevision: randomUUID() }));
  const copy = () => lines.map(line => ({ ...structuredClone(line), recognitionId: randomUUID(),
    assessmentRevision: randomUUID(), commitmentId: randomUUID() }));
  const alternate = copy(), withdrawn = copy();
  const alternateId = randomUUID(), withdrawnId = randomUUID();
  const alternateOpening = randomUUID(), withdrawnOpening = randomUUID();
  const extras = { exemptCents: 10000, otherCents: 20000, reliefCents: 300 };
  Object.assign(alternate[0].current, extras, { withheldCents: 39150 });
  Object.assign(alternate[0].cumulative, extras, { withheldCents: 65250 });
  Object.assign(alternate[1], { incomeDate: '2025-07-25', incomeOrder: 3 });
  alternate[1].current = amounts(200000, 0, 0, 6000);
  alternate[1].cumulative = { ...amounts(7000000, 3500000, 1085000, 71250), ...extras };
  let denyAccount = false, choicesFail = false;
  let paid = false, hideLater = false, menuDenied = false, temporary = false, outOfRange = false;
  const queries: (string | null)[] = [];
  const writes: string[] = [];
  let read = true, wrongSequence = true, conflict = false, changed = false;
  let delay = false, waiting = false, finished = false;
  const hold = Promise.withResolvers<void>();
  await page.route('**/api/v1/tax/**', async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/tax/'.length);
    if (req.method() !== 'GET') { writes.push(path); return route.abort(); }
    if (path === 'workspace') return temporary ?
      route.fulfill({ status: 503, json: { message: '请稍后重试。' } }) :
      route.fulfill({ json: { capabilities: { 'tax.read': { allowed: menuDenied ? 'false' : true } } } });
    if (!read) return route.fulfill({ status: 404, json: { message: '当前不可查看。' } });
    if (path === 'choices') {
      if (choicesFail) return route.fulfill({ status: 503, json: { message: '请稍后重试。' } });
      const kind = url.searchParams.get('purpose');
      const items = kind === 'withholding' ? [{ kind, id: scopeId, label: '甲范围' }] :
        kind === 'person' ? [{ kind, id: personId, personId, accountId: scopeId, label: '甲人' }] :
        kind === 'ledger' ? [
          { kind, id, personId, accountId: scopeId, revision: openingRevision, label: '甲税账' },
          { kind, id: alternateId, personId, accountId: scopeId, revision: alternateOpening, label: '异序税账' },
          ...hideLater ? [] : [{ kind, id: withdrawnId, personId, accountId: scopeId, revision: withdrawnOpening, label: '撤回税账' }],
        ] : [];
      return route.fulfill({ json: { items, page: 1, hasMore: false } });
    }
    if (path === 'opening-balances') return route.fulfill({ json: { page: 1, items: [], hasMore: false } });
    const account = path.slice('ledgers/'.length);
    if (!path.startsWith('ledgers/') || ![id, alternateId, withdrawnId].some(value => value === account)) return route.fallback();
    const q = url.searchParams.get('throughSequence');
    queries.push(q);
    if (denyAccount) return route.fulfill({ status: 403, json: { message: '当前无权查看。' } });
    if (outOfRange) return route.fulfill({ status: 404, json: { message: '原账不可用。' } });
    if (conflict) return route.fulfill({ status: 409, json: { message: '依据核对中，请重试。' } });
    const throughSequence = !q ? (account === id && paid ? 4 : 3) : q === '2' && wrongSequence ? 3 : Number(q);
    const entries = (account === id ? lines : account === alternateId ? alternate : withdrawn).slice(0, throughSequence - 1);
    const revision = account === id ? openingRevision : account === alternateId ? alternateOpening : withdrawnOpening;
    const last = entries.at(-1);
    const paused = delay;
    if (paused) {
      delay = false;
      waiting = true;
      await hold.promise;
    }
    await route.fulfill({ json: {
      id: account, scopeId, personId, openingRevision: changed ? randomUUID() : revision,
      year: '2025', throughSequence, openingTotals, entries,
      status: account === withdrawnId && throughSequence === 3 ? 'invalid' :
        account === id && !q && !paid ? 'pending' : 'confirmed',
      incomeDate: last?.incomeDate, ...(last?.cumulative ?? openingTotals),
    } });
    if (paused) finished = true;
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
  await expect(input).toBeFocused();
  await expect(current).toHaveCount(0);
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(input).toHaveValue('1');
  await expect(original).toBeVisible();
  choicesFail = true;
  const beforeRetry = queries.length;
  await select('1');
  const alert = page.locator('.object-page [role="alert"]');
  await expect(alert).toBeFocused();
  await expect(original).toHaveCount(0);
  expect(queries.length).toBe(beforeRetry);
  choicesFail = false;
  await alert.getByRole('button', { name: '重新读取' }).press('Enter');
  await expect(input).toBeFocused();
  await expect(original).toBeVisible();
  await select('9007199254740993');
  await expect(page.getByText(/正整数账序/)).toBeVisible();
  expect(queries).not.toContain('9007199254740993');
  await select('2');
  await expect(page.getByText(/年度或账序/)).toBeVisible();
  await expect(original).toHaveCount(0);
  await expect(page.getByText('1,068.00 元', { exact: true })).toHaveCount(0);
  await select('3');
  await expect(page.getByText('已确认', { exact: true })).toBeVisible();
  paid = true;
  wrongSequence = false;
  const trigger = (n: number, open = false) => button(page, (open ? '收起' : '展开') + '账序 ' + n + ' 的所得依据');
  await select('4');
  await trigger(4).press('Enter');
  await expect(trigger(4, true)).toBeFocused();
  await expect(trigger(4, true)).toHaveAttribute('aria-expanded', 'true');
  const line = page.locator('section').filter({ has: trigger(4, true) });
  for (const value of [lines[2].recognitionId, lines[2].commitmentId, lines[2].assessmentRevision, '2,000.00 元', '1,240.00 元'])
    await expect(line.getByText(value, { exact: true })).toBeVisible();
  await expect(line.getByText('172.00 元', { exact: true })).toHaveCount(2);
  const across = page.locator('time[datetime="' + lines[1].recordedAt + '"]');
  await expect(across).toContainText('2026-01-01 00:00:00');
  await expect(page.getByText('2025-08-25', { exact: true })).toBeVisible();
  await across.scrollIntoViewIfNeeded();
  await expect(across).toBeInViewport();
  if (info.title.endsWith('原生 200%'))
    expect(await page.evaluate(() => document.scrollingElement!.scrollTop)).toBeGreaterThan(0);
  await captureSimulation(page, info, '税务流水');
  await trigger(4, true).press('Enter');
  await expect(trigger(4)).toBeFocused();
  await expect(page.getByText(lines[2].recognitionId)).toHaveCount(0);
  await select('2');
  await expect(trigger(3)).toHaveCount(0);
  await trigger(2).press('Enter');
  const july = page.getByText(lines[0].recognitionId, { exact: true });
  await expect(july).toBeVisible();
  await expect(across).toHaveCount(0);
  const first = page.locator('section').filter({ has: trigger(2, true) });
  await expect(first.getByText('403.50 元', { exact: true })).toHaveCount(2);
  await expect(first.getByText('664.50 元', { exact: true })).toBeVisible();
  const toOpening = link(page, '个税期初');
  const scroll = (prepare = false) => page.evaluate(prepare => {
    const body = document.querySelector<HTMLElement>('[data-page-scroll]')!;
    const bounded = getComputedStyle(body).overflowY === 'auto';
    const root = bounded ? body : document.scrollingElement!;
    if (prepare) root.scrollTop = bounded ? 240 : 0;
    return { top: root.scrollTop, bounded };
  }, prepare);
  for (const pop of [false, true]) {
    const before = queries.length;
    await toOpening.focus();
    const prior = await scroll(true);
    expect(prior.bounded).toBe(!info.title.endsWith('原生 200%'));
    if (prior.bounded) expect(prior.top).toBeGreaterThan(0);
    await expect(toOpening).toBeInViewport();
    await toOpening.press('Enter');
    const back = button(page, '返回税务累计账');
    await expect(back).toBeVisible();
    if (pop) await page.goBack();
    else await back.press('Enter');
    await expect(july).toBeVisible();
    await expect(input).toHaveValue('2');
    await expect(toOpening).toBeFocused();
    await expect(toOpening).toBeInViewport();
    await expect.poll(() => scroll()).toEqual(prior);
    expect(queries.length).toBeGreaterThan(before);
    expect(queries.at(-1)).toBe('2');
  }
  await trigger(2, true).press('Enter');
  await page.goForward();
  await expect(button(page, '返回税务累计账')).toBeVisible();
  await page.goBack();
  await expect(trigger(2)).toBeVisible();
  await expect(july).toHaveCount(0);
  await expect(input).toHaveValue('2');
  await trigger(2).press('Enter');
  await toOpening.press('Enter');
  await expect(button(page, '返回税务累计账')).toBeVisible();
  temporary = true;
  await page.goBack();
  const retryWorkspace = page.locator('.object-page').getByRole('button', { name: '重新读取' });
  await expect(retryWorkspace).toBeVisible();
  await expect(july).toHaveCount(0);
  temporary = false;
  await retryWorkspace.click();
  await expect(july).toBeVisible();
  await expect(input).toHaveValue('2');
  outOfRange = true;
  await select('5');
  await expect(page.locator('#tax-ledger-error')).toBeVisible();
  await expect(july).toHaveCount(0);
  await expect(input).toHaveValue('5');
  outOfRange = false;
  await select('2');
  await trigger(2).press('Enter');
  await toOpening.press('Enter');
  await expect(button(page, '返回税务累计账')).toBeVisible();
  delay = true;
  await page.goBack();
  try {
    await expect.poll(() => waiting).toBe(true);
    await page.getByLabel(/^业务日期/).focus();
  } finally { hold.resolve(); }
  await expect.poll(() => finished).toBe(true);
  await expect(july).toBeVisible();
  await expect(page.getByLabel(/^业务日期/)).toBeFocused();
  conflict = true;
  await select('4');
  await expect(page.locator('#tax-ledger-error')).toBeVisible();
  await expect(july).toHaveCount(0);
  await expect(trigger(2)).toHaveCount(0);
  conflict = false;
  await page.locator('#tax-ledger-error').getByRole('button').press('Enter');
  await expect(trigger(4)).toBeVisible();
  await expect(input).toBeFocused();
  changed = true;
  await select('1');
  await expect(page.getByText(/年度或账序/)).toBeVisible();
  await expect(original).toHaveCount(0);
  changed = false;
  await button(page, '查看当前账').click();
  await expect(trigger(4)).toBeVisible();
  await expect(current).toHaveCount(0);
  expect(queries.at(-1)).toBeNull();
  read = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByText(/原选择已变化或不再可查看/)).toBeVisible();
  await expect(current).toHaveCount(0);
  await expect(page.getByText(openingRevision, { exact: true })).toHaveCount(0);
  // Separate authorized originals. Switching the original never mutates a previous prefix.
  read = true;
  await page.reload();
  const chooseLedger = async (name = '甲税账') => {
    await page.getByLabel(/^业务日期/).fill('2025-08-25');
    for (const value of ['甲范围', '甲人', name]) await button(page, value).click();
  };
  await chooseLedger('异序税账');
  const extra = page.locator('section').filter({ has: trigger(2, true) });
  await trigger(2).press('Enter');
  await expect(extra.getByText('2025-07-25', { exact: true })).toBeVisible();
  await expect(extra.getByText('391.50 元', { exact: true })).toHaveCount(2);
  const field = (label: string) => extra.locator('.object-detail-field')
    .filter({ has: page.getByText(label, { exact: true }) }).locator('.object-field-value');
  for (const [label, expected] of [['免税收入', '100.00 元'], ['其他扣除', '200.00 元'], ['减免税额', '3.00 元']])
    await expect(field(label)).toHaveText([expected, expected]);
  await trigger(3).press('Enter');
  const again = page.locator('section').filter({ has: trigger(3, true) });
  await expect(again.getByText('2025-07-25', { exact: true })).toBeVisible();
  await expect(again.locator('.object-detail-field').filter({ hasText: '同日顺序' }).locator('.object-field-value')).toHaveText('3');
  await button(page, '更换税务累计账').click();
  await button(page, '撤回税账').click();
  await expect(page.getByText('已失效，请核对')).toBeVisible();
  await select('3');
  await expect(page.getByText('已失效，请核对')).toBeVisible();
  await expect(page.getByText('本段已失效，以下金额和原件仅供历史核对。')).toBeVisible();
  await select('2');
  await expect(page.getByText('已确认', { exact: true })).toBeVisible();
  await trigger(2).press('Enter');
  const attempts = queries.length;
  hideLater = true;
  await select('2');
  await expect(page.getByText(/原选择已变化或不再可查看/)).toBeVisible();
  await expect(input).toHaveCount(0);
  expect(queries.length).toBe(attempts);
  await expect(page.locator('#ledger-unavailable')).toBeFocused();
  hideLater = false;
  await chooseLedger();
  await trigger(2).press('Enter');
  await expect(july).toBeVisible();
  menuDenied = true;
  const nav = button(page, info.title.endsWith('原生 200%') ? '打开导航' : '切换应用');
  await nav.press('Enter');
  await expect(page.locator('.object-page').getByText('当前不可查看。')).toBeAttached();
  await page.keyboard.press('Escape');
  await expect(july).toHaveCount(0);
  await expect(input).toHaveCount(0);
  await expect(toOpening).toHaveCount(0);
  menuDenied = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(button(page, '甲范围')).toBeVisible();
  await expect(july).toHaveCount(0);
  await chooseLedger();
  await trigger(2).press('Enter');
  await expect(july).toBeVisible();
  await toOpening.press('Enter');
  await expect(button(page, '返回税务累计账')).toBeVisible();
  await button(page, '退出').click();
  await page.getByLabel('登录名').fill('admin');
  await page.getByLabel('密码').fill('admin1234567');
  await button(page, '登录').press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: '个税期初' })).toBeVisible();
  await expect(button(page, '返回税务累计账')).toHaveCount(0);
  const afterLogin = queries.length;
  await page.goBack();
  await expect(button(page, '甲范围')).toBeVisible();
  await expect(input).toHaveCount(0);
  await expect(july).toHaveCount(0);
  expect(queries.length).toBe(afterLogin);
  await chooseLedger();
  await trigger(2).press('Enter');
  await expect(july).toBeVisible();
  denyAccount = true;
  await select('2');
  await expect(alert).toBeFocused();
  await expect(page.locator('.object-page').getByText('当前不可查看。')).toBeVisible();
  await expect(button(page, '甲范围')).toHaveCount(0);
  await expect(july).toHaveCount(0);
  await expect(toOpening).toHaveCount(0);
  expect(writes).toHaveLength(0);
}

const ledgerTitle = '040 模拟税务累计账按原账序核对，拒绝错版、失效和撤读不复原';
test(ledgerTitle, ledgerFlow);
native200Test(ledgerTitle + ' 原生 200%', ledgerFlow);

// 040 §4.3–4.4 的独立预期。原号由各自场景提供，页面读数须与固定预期相符。
type PayCase = 'R07' | 'R08' | 'R08A';
type PayRecord = {
  run: PayCase; result: string; member: string; proposal: string; revision: string; assessment: string;
  assignment: string; secondAssignment: string; period: string; month: string; commitment: string;
};
const byRun = {
  R07: { day: '2025-07-25', gross: '20,000.00', personal: '1,550.00', tax: '403.50', net: '18,046.50' },
  R08: { day: '2025-08-25', gross: '20,000.00', personal: '1,550.00', tax: '403.50', net: '18,046.50' },
  R08A: { day: '2025-08-29', gross: '2,000.00', personal: '0.00', tax: '172.00', net: '1,828.00' },
};
const totalAugust = { gross: '22,000.00', personal: '1,550.00', tax: '575.50', net: '19,874.50' };
async function checkPayrollRecord(page: Page, entry: PayRecord, taxRead: boolean) {
  const row = byRun[entry.run], total = entry.run === 'R08A' ? totalAugust : row;
  const section = page.locator('.object-detail-section').filter({ has: page.getByRole('heading', { name: '已确认工资', exact: true }) });
  const version = page.getByLabel('选择确认记录');
  if (await version.inputValue() !== entry.result) {
    await version.selectOption(entry.result);
    await expect(version).toBeFocused();
  }
  await expect(version).toHaveValue(entry.result);
  await expect(section.locator('.object-detail-field').filter({ hasText: '封存原号' }).locator('.object-field-value')).toHaveText(entry.result);
  await expect(section.getByText(row.day, { exact: true })).toBeVisible();
  for (const [title, data] of [['本次变动', row], ['全月合计', total]] as const) {
    const block = section.locator('.object-detail-section').filter({ has: page.getByRole('heading', { name: title, exact: true }) });
    for (const [label, amount] of [['应发', data.gross], ['个人实扣', data.personal], ['个人所得税', data.tax], ['净薪', data.net]]) {
      const field = block.locator('.object-detail-field').filter({ has: page.getByText(label, { exact: true }) });
      await expect(field.getByText(amount + ' 元', { exact: true })).toBeVisible();
    }
  }
  const net = section.locator('.object-detail-field').filter({ hasText: '应付' });
  for (const [id, due, delta] of [
    [entry.assignment, entry.run === 'R08A' ? '11,874.50' : '10,046.50', entry.run === 'R08A' ? '1,828.00' : '10,046.50'],
    [entry.secondAssignment, '8,000.00', entry.run === 'R08A' ? '0.00' : '8,000.00'],
  ]) {
    await expect(net.filter({ hasText: id })).toContainText('任职 ' + id + ' · ' + due + ' 元 · 本次变动 ' + delta + ' 元');
  }
  const basis = section.getByText('拟发与扣缴依据', { exact: true });
  await expect(basis.locator('..')).not.toHaveAttribute('open', '');
  await basis.press('Enter');
  for (const id of [entry.proposal, entry.revision]) await expect(section.getByText(id, { exact: true })).toBeVisible();
  for (const id of [entry.assessment, entry.member, entry.commitment]) {
    const value = section.getByText(id, { exact: true });
    if (taxRead) await expect(value).toBeVisible();
    else await expect(value).toHaveCount(0);
  }
}
async function checkBankOriginal(page: Page, entry: PayRecord,
  payment: { id: string; eventId: string; lines: { id: string; assignment: string; reference: string }[] }) {
  const section = page.locator('.object-detail-section').filter({ has: page.getByRole('heading', { name: '付款原件', exact: true }) });
  await expect(section.getByText(payment.id, { exact: true })).toBeVisible();
  const expected = entry.run === 'R08A' ? [[entry.assignment, '1,828.00']] :
    [[entry.assignment, '10,046.50'], [entry.secondAssignment, '8,000.00']];
  const fields = section.locator('.object-detail-field');
  await expect(fields.filter({ hasText: '逐行核销' })).toHaveCount(expected.length);
  for (const [assignment, amount] of expected) {
    const bindings = payment.lines.filter(value => value.assignment === assignment);
    expect(bindings).toHaveLength(1);
    const line = bindings[0];
    const row = fields.filter({ hasText: '付款行 ' + line.id }).filter({ hasText: '逐行核销' });
    await expect(row).toContainText('任职 ' + assignment);
    await expect(row).toContainText('应付 ' + amount + ' 元 · 已到账 ' + amount + ' 元');
    const observation = fields.filter({ hasText: '回执 ' + line.reference });
    for (const v of [payment.eventId, line.id, assignment, byRun[entry.run].day, amount + ' 元'])
      await expect(observation).toContainText(v);
  }
}

async function paymentOriginals({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const personId = randomUUID(), assignment = randomUUID(), secondAssignment = randomUUID(), payerId = randomUUID();
  const july = randomUUID(), august = randomUUID();
  function item(run: PayCase): PayRecord {
    return {
      run, result: randomUUID(), member: randomUUID(), proposal: randomUUID(), revision: randomUUID(), assessment: randomUUID(),
      assignment, secondAssignment, period: run === 'R07' ? july : august,
      month: run === 'R07' ? '2025-07' : '2025-08', commitment: randomUUID(),
    };
  }
  const entries = [item('R07'), item('R08'), item('R08A')];
  const payments = entries.map(entry => ({
    id: randomUUID(), resultId: entry.result, eventId: randomUUID(),
    lines: (entry.run === 'R08A' ? [assignment] : [assignment, secondAssignment]).map(assignment => ({
      id: randomUUID(), assignment, reference: randomUUID(),
    })),
  }));
  const writes: string[] = [];
  let taxRead = true, payRead = true, wrongPeriod = false, multiLine = false;
  const recordedAt = '2025-08-29T04:00:00Z';
  const trials = new Map(entries.map(entry => [entry.result,
    (entry.run === 'R08A' ? [assignment] : [assignment, secondAssignment]).map((assignmentId, index) => ({
      id: randomUUID(), periodId: entry.period, assignmentId, month: entry.month,
      calendarName: index ? '兼岗' : '主岗', lines: [],
      gross: entry.run === 'R08A' ? '2000.00' : index ? '8000.00' : '12000.00',
    })),
  ]));
  function projected(r: PayRecord) {
    const added = r.run === 'R08A';
    const current = added ? { grossCents: 200000, personalCents: 0, taxCents: 17200, netCents: 182800 }
      : { grossCents: 2000000, personalCents: 155000, taxCents: 40350, netCents: 1804650 };
    const month = added ? { grossCents: 2200000, personalCents: 155000, taxCents: 57550, netCents: 1987450 } : current;
    return {
      id: r.result, personId, periodId: r.period, month: r.month, recordedAt, state: 'SEALED', trials: trials.get(r.result)!, earnings: [],
      grossCents: month.grossCents, netCents: month.netCents, grossDeltaCents: current.grossCents, netDeltaCents: current.netCents,
      tax: { amountCents: month.taxCents }, contribution: { amountCents: month.personalCents },
      regular: {
        current, month, plannedPaymentDate: r.month + (added ? '-29' : '-25'), capabilities: {},
        proposalId: r.proposal, proposalRevision: r.revision,
        ...(taxRead && { assessmentRevision: r.assessment, memberId: r.member, commitmentId: r.commitment }),
      },
      net: [
        { payerId, assignmentId: secondAssignment, cents: 800000, deltaCents: added ? 0 : 800000 },
        { payerId, assignmentId: assignment, cents: added ? 1187450 : 1004650, deltaCents: added ? 182800 : 1004650 },
      ],
    };
  }
  await page.route('**/api/v1/payroll/**', route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() !== 'GET') { writes.push(url.pathname); return route.abort(); }
    if (url.pathname.endsWith('/workspace')) return route.fulfill({ json: { capabilities: { 'payroll.read': { allowed: true } } } });
    if (url.pathname !== '/api/v1/payroll/assignments/' + assignment + '/settlement') return route.fallback();
    const records = entries.filter(r => r.period === url.searchParams.get('periodId'));
    if (!records.length) return route.fulfill({ status: 404, json: {} });
    return route.fulfill({ json: {
      month: records[0].month, canPay: payRead, candidates: [], results: records.map(projected).reverse(),
    } });
  });
  await page.route('**/api/v1/payment/**', route => {
    const req = route.request(), url = new URL(req.url());
    if (req.method() !== 'GET') { writes.push(url.pathname); return route.abort(); }
    const index = entries.findIndex(e => url.pathname === '/api/v1/payment/results/' + e.result);
    const r = entries[index], p = payments[index], q = url.searchParams;
    if (!payRead || !r || q.get('periodId') !== r.period || q.get('month') !== r.month || q.get('assignmentId') !== assignment)
      return route.fulfill({ status: 403, json: { message: '当前不可查看付款原件。' } });
    const lines = p.lines.map(({ id, assignment: assignmentId }) => {
      const cents = r.run === 'R08A' ? 182800 : assignmentId === assignment ? 1004650 : 800000;
      return { id, assignmentId, payerId, cents, creditedCents: cents };
    });
    if (multiLine) for (const line of lines) line.cents = line.creditedCents = 800000;
    const history = lines.map((l, i) => ({
      id: randomUUID(), kind: 'credit', resultId: r.result, lineId: l.id, reference: p.lines[i].reference,
      recordedAt, cents: l.cents, paymentEventId: p.eventId, paidOn: r.month + (r.run === 'R08A' ? '-29' : '-25'),
    })).reverse();
    return route.fulfill({ json: {
      periodId: wrongPeriod ? july : r.period, month: r.month, resultId: r.result,
      ...(multiLine && { recoverable: lines.map(l => ({ requestId: p.id, lineId: l.id, assignmentId: l.assignmentId,
        payerId, resultId: r.result, cents: l.cents })).reverse() }),
      records: [{ id: p.id, resultId: p.resultId, status: 'CREDITED', lines, history }],
    } });
  });
  await signIn(page);
  const open = (r: PayRecord) => page.goto('/payroll/settlement?' + new URLSearchParams({
    assignment, period: r.period, month: r.month,
  }));
  const pay = link(page, '付款与到账');
  const back = button(page, '返回工资封存与更正');
  for (const i of [0, 1, 2, 1]) {
    const entry = entries[i];
    if (i === 0 || (i === 1 && !page.url().includes(august))) await open(entry);
    await checkPayrollRecord(page, entry, true);
    await pay.press('Enter');
    await checkBankOriginal(page, entry, payments[i]);
    if (i === 2) await captureSimulation(page, info, '追加付款原件');
    await back.press('Enter');
    await expect(pay).toBeFocused();
    await expect(page.getByLabel('选择确认记录')).toHaveValue(entry.result);
  }
  const r = entries[1];
  taxRead = false;
  await checkPayrollRecord(page, entries[2], false);
  await checkPayrollRecord(page, r, false);
  wrongPeriod = true;
  await pay.press('Enter');
  await expect(page.locator('#settlement-read-error')).toBeVisible();
  await expect(page.getByText(payments[1].id, { exact: true })).toHaveCount(0);
  wrongPeriod = false;
  await page.reload();
  await checkBankOriginal(page, r, payments[1]);
  // Separate ambiguity probe. Both amounts and payers coincide, and the
  // recovery list arrives in the opposite order from the payment request.
  multiLine = true;
  await page.reload();
  for (const action of ['登记逐笔到账', '登记实际归还']) {
    await button(page, action).click();
    const submit = page.locator('form').getByRole('button', { name: action, exact: true });
    await expect(submit).toBeDisabled();
    const selector = page.getByRole('combobox', { name: '付款行' });
    await selector.click();
    const target = payments[1].lines[1];
    await page.getByRole('option').filter({ hasText: secondAssignment }).filter({ hasText: target.id }).click();
    await expect(selector).toContainText(target.id);
    await expect(submit).toBeEnabled();
    await button(page, '取消办理').click();
    await button(page, '放弃修改').click();
  }
  payRead = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.locator('#settlement-read-error')).toBeVisible();
  for (const value of [payments[1].id, payments[1].eventId, ...payments[1].lines.map(l => l.id)])
    await expect(page.getByText(value, { exact: false })).toHaveCount(0);
  await back.click();
  await expect(page.getByLabel('选择确认记录')).toHaveValue(r.result);
  await expect(pay).toHaveCount(0);
  expect(writes).toHaveLength(0);

  // Exercise both an exact candidate URL and the single pending row.
  // Another candidate must never silently take the place of either one.
  const confirm = randomUUID(), cancel = randomUUID(), result = randomUUID();
  const status = new Map([[confirm, 'PENDING'], [cancel, 'PENDING']]);
  const commands: { action: string; key: string; candidateId: string; periodId: string }[] = [];
  const reads: string[] = [];
  const closedResult = { ...projected(r), id: result, candidateId: confirm };
  const foreign = randomUUID(), nextCandidate = randomUUID();
  const owners: string[] = [];
  let extraResult = false;
  const path = '/api/v1/payroll/assignments/' + assignment + '/settlement';
  await page.route('**/api/v1/payroll/**', route => {
    const req = route.request(), url = new URL(req.url());
    if (url.pathname.endsWith('/workspace')) return route.fulfill({ json: { capabilities: {
      'payroll.read': { allowed: true }, 'payroll.seal': { allowed: true },
    } } });
    if (req.method() === 'GET' && url.pathname.endsWith('/income-proposals/' + r.proposal)) {
      const owner = url.pathname.split('/')[5];
      owners.push(owner);
      if (owner !== secondAssignment || url.searchParams.get('revision') !== r.revision)
        return route.fulfill({ status: 404, json: {} });
      return route.fulfill({ json: {
        id: r.proposal, revision: r.revision, assignmentId: owner, personId, periodId: august,
      } });
    }
    if ([path, path.replace(assignment, secondAssignment)].includes(url.pathname) && req.method() === 'GET') {
      return route.fulfill({ json: {
        month: r.month, canSeal: true, results: extraResult ? [closedResult, projected(entries[2])]
          : status.get(confirm) === 'CONFIRMED' ? [closedResult] : [],
        candidates: [...status].map(([id, state]) => ({
          ...projected(r), id, state, canConfirm: state === 'PENDING', canCancel: state === 'PENDING',
        })),
      } });
    }
    if (url.pathname.startsWith(path + '/') && req.method() === 'POST') {
      const action = url.pathname.slice(path.length + 1), { periodId, candidateId } = req.postDataJSON();
      commands.push({ action, key: req.headers()['idempotency-key'], candidateId, periodId });
      if (action === 'confirm' && candidateId === confirm) {
        status.set(confirm, 'CONFIRMED');
        return route.fulfill({ json: closedResult });
      }
      if (action === 'cancel' && candidateId === cancel) {
        status.set(cancel, 'CANCELLED');
        status.set(nextCandidate, 'PENDING');
        return route.abort('failed');
      }
    }
    if (req.method() === 'GET' && commands[0]?.action === 'confirm' && status.get(confirm) === 'CONFIRMED'
        && url.pathname === '/api/v1/payroll/command-receipts/' + commands[0].key) {
      return route.fulfill({ json: {
        requestId: commands[0].key, action: 'confirm', assignmentId: assignment, personId, periodId: august,
        original: { kind: 'result', id: result, revision: result },
      } });
    }
    if (req.method() === 'GET' && commands[1] && url.pathname === '/api/v1/payroll/command-receipts/' + commands[1].key) {
      reads.push(commands[1].key);
      if (reads.length === 1) return route.fulfill({ status: 503, json: { message: '暂不可查' } });
      return route.fulfill({ json: {
        requestId: commands[1].key, assignmentId: reads.length === 2 ? foreign : reads.length === 3 ? assignment : secondAssignment,
        periodId: august, personId, month: r.month, action: 'cancel', proposalId: r.proposal, proposalRevision: r.revision,
        original: { kind: 'candidate', id: cancel, revision: cancel },
      } });
    }
    return route.fulfill({ status: 404, json: {} });
  });
  await open(r);
  await page.getByLabel('选择候选').selectOption(confirm);
  await expect(page.getByLabel('选择候选')).toBeFocused();
  await button(page, '确认封存').press('Enter');
  await expect(page.getByText('已确认封存 · ' + result)).toBeVisible();
  await expect(button(page, '确认封存')).toHaveCount(0);
  await expect(page.getByLabel('选择候选')).toHaveValue('');
  await button(page, '返回本期工资').click();
  await expect(page.getByLabel('选择候选')).toHaveCount(0);
  expect(new URL(page.url()).searchParams.get('candidate')).toBeNull();
  await button(page, '取消候选').press('Enter');
  await expect.poll(() => reads.length).toBe(1);
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByText('所选候选已取消。')).toBeVisible();
  await expect(button(page, '确认封存')).toHaveCount(0);
  await expect(button(page, '取消候选')).toHaveCount(0);
  // A stale desk bookmark must not strand an outstanding command. A failed
  // inquiry in this tab must leave the first tab's original request intact.
  const staleTab = await page.context().newPage();
  try {
    const prior = '/api/v1/payroll/command-receipts/' + commands[1].key;
    await staleTab.route('**/api/v1/payroll/workspace', route => route.fulfill({ json: {
      capabilities: { 'payroll.read': { allowed: true }, 'payroll.seal': { allowed: true } },
    } }));
    await staleTab.route('**' + path + '?*', route => route.fulfill({ json: {
      month: r.month, results: [closedResult], candidates: [],
    } }));
    await staleTab.route('**' + prior, route => route.fulfill({ status: 503, json: {} }));
    await staleTab.goto('/payroll/settlement?' + new URLSearchParams({ assignment, period: august, month: '2025-07' }));
    await expect(button(staleTab, '按本期重新核对')).toBeDisabled();
    const [read] = await Promise.all([
      staleTab.waitForResponse(res => new URL(res.url()).pathname === prior),
      button(staleTab, '查看保存结果').press('Enter'),
    ]);
    expect(read.status()).toBe(503);
    await expect(staleTab.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
  } finally { await staleTab.close(); }
  await button(page, '查看保存结果').press('Enter');
  await expect.poll(() => owners).toEqual([foreign]);
  await expect(page.getByText('已取消候选 · ' + cancel)).toHaveCount(0);
  await button(page, '查看保存结果').press('Enter');
  await expect.poll(() => owners).toEqual([foreign, assignment]);
  await expect(page.getByText('已取消候选 · ' + cancel)).toHaveCount(0);
  await button(page, '查看保存结果').press('Enter');
  await expect(page.getByText('已取消候选 · ' + cancel)).toBeVisible();
  expect(commands.map(c => [c.action, c.periodId, c.candidateId])).toEqual([
    ['confirm', august, confirm], ['cancel', august, cancel],
  ]);
  expect(reads).toEqual(Array(4 + await developmentRemount(page)).fill(commands[1].key));
  expect(owners).toEqual([foreign, assignment, secondAssignment]);
  await expect(button(page, '取消候选')).toHaveCount(0);
  await expect(page.getByLabel('选择候选')).toHaveValue('');
  await button(page, '返回本期工资').click();
  await expect(page.getByLabel('选择确认记录')).toHaveValue(result);
  extraResult = true;
  await open(r);
  await expect(button(page, '确认封存')).toBeVisible();
  status.set(nextCandidate, 'CANCELLED');
  status.set(randomUUID(), 'PENDING');
  await page.getByLabel('选择确认记录').selectOption(result);
  await expect(page.getByText('所选候选已取消。')).toBeVisible();
  await expect(page.getByLabel('选择候选')).toHaveValue('');
  await expect(button(page, '确认封存')).toHaveCount(0);
  await expect(button(page, '取消候选')).toHaveCount(0);
  expect(commands).toHaveLength(2);

  // Independent unpaid copy. The response is lost after submission. No
  // balance, reference or fresh action is evidence of this command's outcome.
  const bank = '/api/v1/payment/results/' + r.result;
  await page.unroute('**/api/v1/payment/**');
  const attempts: string[] = [];
  const target = payments[1].lines[1];
  const reply = '渠道回执-' + randomUUID();
  const paymentLookups: string[] = [];
  await page.context().route(url => url.pathname.startsWith(bank + '/command-receipts/'), route => {
    const request = route.request(), url = new URL(request.url());
    expect(request.method()).toBe('GET');
    expect(url.search).toBe('');
    expect(url.pathname).toBe(bank + '/command-receipts/' + attempts[0]);
    paymentLookups.push(url.pathname);
    return route.fulfill({ status: 404, json: { message: '无法核对本命令。' } });
  });
  await page.context().route(url => url.pathname === bank, async route => {
    const req = route.request();
    if (req.method() === 'POST') {
      attempts.push(req.headers()['idempotency-key']);
      expect(req.postDataJSON()).toEqual({ action: 'credit', requestId: payments[1].id,
        lineId: target.id, reference: reply, amount: '17.23' });
      return route.abort('failed');
    }
    const lines = payments[1].lines.map(line => ({
      id: line.id, assignmentId: line.assignment, payerId, cents: 800000, creditedCents: 0,
    }));
    return route.fulfill({ json: { resultId: r.result, month: r.month, periodId: r.period,
      records: [{ id: payments[1].id, resultId: r.result, status: 'ACCEPTED', channel: 'test', lines, history: [] }] } });
  });
  const paymentUrl = '/payroll/settlement?' + new URLSearchParams({
    task: 'payment', result: r.result, assignment, period: r.period, month: r.month,
  });
  await page.goto(paymentUrl);
  await button(page, '登记逐笔到账').press('Enter');
  await page.getByLabel(/^渠道回执号/).fill(reply);
  await page.getByRole('combobox', { name: '付款行' }).click();
  await page.getByRole('option').filter({ hasText: target.id }).click();
  await page.getByLabel(/^本次到账金额/).fill('17.23');
  await page.locator('form').getByRole('button', { name: '登记逐笔到账', exact: true }).press('Enter');
  const unknown = page.getByText(/付款办理结果尚未确认/);
  await expect(unknown).toBeVisible();
  expect(attempts).toHaveLength(1);
  await expect(unknown).toContainText(attempts[0]);
  const [reference, reserved] = await page.evaluate(id => {
    const refs = Object.values(localStorage).filter(value =>
      typeof value === 'string' && value.startsWith('{') && value.includes(id)).map(value => JSON.parse(value));
    return [refs.find(ref => ref.commandId === id), refs.find(ref => ref.pendingId === id)];
  }, attempts[0]);
  expect(reserved).toEqual({ pendingId: attempts[0], lineId: target.id });
  expect(reference).toEqual({ resultId: r.result, commandId: attempts[0], action: 'credit',
    requestId: payments[1].id, lineId: target.id, conflict: false });
  for (const tab of [page, await page.context().newPage()]) {
    if (tab !== page) await tab.goto(paymentUrl);
    try {
      await expect(tab.getByText(/付款办理结果尚未确认/)).toContainText(attempts[0]);
      await expect(tab.getByText(/8,000\.00|17\.23/)).toHaveCount(0);
      await expect(button(tab, '登记逐笔到账')).toHaveCount(0);
      await expect(button(tab, '查询原付款请求')).toHaveCount(0);
    } finally { if (tab !== page) await tab.close(); }
  }
  expect(attempts).toHaveLength(1);
  expect(paymentLookups).toEqual([bank + '/command-receipts/' + attempts[0]]);
}

const paymentTitle = '040 模拟同一付款方双任职、两期与追加的全月净薪及逐行核销';
test(paymentTitle, paymentOriginals);
native200Test(paymentTitle + ' 原生 200%', paymentOriginals);

// The server owns every amount and grant. Exercise browser selection, origin,
// visibility and focus independently of the database/transaction checks.
async function forecastMenu({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(180_000);
  const [personId, other, payerId, assignmentId, second, periodId] = Array.from({ length: 6 }, () => randomUUID());
  const yes = { allowed: true }, month = '2025-08', day = month + '-29';
  const make = () => ({ id: randomUUID(), revision: randomUUID(), candidate: randomUUID() });
  const a = make(), b = make();
  const recordedAt = day + 'T01:20:00Z';
  const origin = '/payroll/settlement?' + new URLSearchParams({ assignment: assignmentId, period: periodId, month });
  const caps = { 'payroll.read': yes, 'payroll.run': yes, 'payroll.accumulator.read': yes };
  const current = { grossCents: 200000, personalCents: 0, taxCents: 17200, netCents: 182800 };
  const sum = { grossCents: 2200000, personalCents: 155000, taxCents: 57550, netCents: 1987450 };
  const writes: string[] = [], queries: string[] = [];
  let removed = false, refused = false, missingKey = false, wrong = false, failList = false;
  const gate = () => ({ entered: Promise.withResolvers<void>(), resume: Promise.withResolvers<void>(),
    done: Promise.withResolvers<void>() });
  let denySearch = false, single = false;
  let pathUnderTest: 'candidate' | 'proposal' = 'proposal';
  let delayed: ReturnType<typeof gate> | undefined;
  let slowReturn: ReturnType<typeof gate> | undefined;
  const ids = Array.from({ length: 6 }, () => ({ definitionId: randomUUID(), definitionRevision: randomUUID() }));
  const history = [randomUUID(), randomUUID()];
  await page.route('**/api/v1/payroll/**', async route => {
    const request = route.request(), url = new URL(request.url()), q = url.searchParams;
    const path = url.pathname.slice('/api/v1/payroll/'.length);
    if (request.method() !== 'GET') { writes.push(path); return route.abort(); }
    const fail = (status = 404) => route.fulfill({ status, json: { message: '原件暂不可查。' } });
    const deliver = async (json: object, hold?: ReturnType<typeof gate>) => {
      if (hold) { hold.entered.resolve(); await hold.resume.promise; }
      await route.fulfill({ json });
      hold?.done.resolve();
    };
    if (path === 'workspace') return deliver({ capabilities: caps });
    const records = removed ? [b] : single ? [a] : [a, b];
    if (path === 'assignments/' + assignmentId + '/settlement') {
      const hold = pathUnderTest === 'candidate' ? slowReturn : undefined;
      if (hold) slowReturn = undefined;
      if (failList && pathUnderTest === 'candidate') return fail(503);
      return deliver({ month, canSeal: false, results: [], candidates: records.map(r => ({
        id: r.candidate, personId, periodId, month, state: 'PENDING', recordedAt,
        canConfirm: false, canCancel: false, net: [], trials: [], earnings: [],
        grossCents: sum.grossCents, tax: {}, contribution: {},
        regular: { proposalId: r.id, proposalRevision: r.revision, current, month: sum, plannedPaymentDate: day,
          capabilities: missingKey ? {} : { forecast: { allowed: r === a && !refused } } },
      })) }, hold);
    }
    if (path === 'choices') {
      const kind = q.get('purpose'), number = Number(q.get('page'));
      if (denySearch && kind === 'assignment' && q.has('q')) return fail(403);
      if (kind === 'forecastProposal') {
        if (q.get('assignmentId') !== assignmentId || q.get('periodId') !== periodId || q.get('businessAt') !== day ||
            [...q.keys()].length !== 5) return fail(400);
        if (failList) return fail(503);
        const hold = slowReturn;
        slowReturn = undefined;
        return deliver({ page: number, hasMore: number === 1, items: number === 1 || refused ? [] :
          records.map(r => ({ kind, id: r.id, revision: r.revision, personId, assignmentId, periodId,
            plannedPaymentDate: day, plannedOrder: 2, recordedAt, capabilities: { forecast: yes } })) }, hold);
      }
      const items = kind === 'payer' ? [{ kind, id: payerId, label: '甲付款方' }] :
        kind === 'person' ? [other, personId].map(id => ({ kind, id, personId: id, payerId, label: '同名', code: id })) :
        kind === 'assignment' ? [assignmentId, second].map(id => ({ kind, id, assignmentId: id, personId, payerId, label: '任职' })) : [];
      return deliver({ page: number, items, hasMore: false });
    }
    if (path !== 'balances') return fail();
    queries.push(q.toString());
    const candidate = q.get('candidateId') === a.candidate;
    if (q.has('throughSequence') || q.get('personId') !== personId || q.get('payerId') !== payerId || q.get('toMonth') !== month ||
        (candidate ? q.has('proposalId') || q.has('proposalRevision') : q.has('candidateId') ||
          q.get('proposalId') !== a.id || q.get('proposalRevision') !== a.revision)) return fail(400);
    if (refused) return fail(403);
    const filter = q.get('assignmentId');
    const fromMonth = q.get('fromMonth');
    const missing = fromMonth === '2025-06' ? ['2025-06'] : [];
    const base = (i: number, stage: string, postedCents: number) => ({
      ...ids[i], dimension: i < 4 ? 'person' : 'assignment', ...(i >= 4 && { assignmentId: second }),
      code: stage.toUpperCase(), stage, postedMissingMonths: missing, postedCents,
    });
    const later = { reached: false, unavailableReason: 'notReached' };
    const reached = (currentCents: number, projectedCents: number) => ({
      reached: true, currentCents, projectedCents, projectedMissingMonths: missing,
    });
    const rows = filter ? [
      { ...base(4, 'gross', 800000), reached: false, unavailableReason: 'noMember' },
      { ...base(5, 'net', 800000), ...candidate ? reached(0, 800000) : later },
    ] : [
      { ...base(0, 'gross', 2000000), ...reached(200000, 2200000) },
      { ...base(3, 'net', 1804650), ...candidate ? reached(182800, 1987450) : later },
      { ...base(1, 'personal', 155000), ...candidate ? reached(0, 155000) : later },
      { ...base(2, 'tax', 40350), ...candidate ? reached(17200, 57550) : later },
    ];
    const lines = rows.flatMap(r => (fromMonth === month ? [month] : ['2025-07', month]).map(posted => ({
      month: posted, code: r.code, assignmentId: r.assignmentId,
      definitionRevision: r.definitionRevision, amountCents: r.postedCents, member: r.code,
      sourceId: history[posted === month ? 1 : 0], sourceLine: r.definitionId,
      throughSequence: posted === month ? 8 : 7, sourceKind: 'seal',
    })));
    const prior = [4000000, 3609300, 310000, 80700];
    const projected = [4200000, 3792100, 310000, 97900];
    const hold = delayed;
    delayed = undefined;
    return deliver({ personId, payerId, fromMonth, toMonth: month, throughSequence: 8,
      posted: true, complete: !missing.length, lines, forecast: {
        mode: candidate ? 'candidate' : 'proposal', condition: candidate ? 'awaitingSeal' : 'awaitingAssessment',
        ...(candidate && { candidateId: a.candidate }), proposalId: a.id, proposalRevision: wrong ? b.revision : a.revision,
        rows: fromMonth === month ? rows : rows.map((r, i) => ({ ...r, postedCents: prior[i],
          ...(r.reached && { projectedCents: projected[i] }) })),
      } }, hold);
  });
  await signIn(page);
  const present = (text: string) => page.getByText(text, { exact: true });
  // The interval total and its coverage label share the same value cell.
  const intervalTotal = (amount: string) => page.locator('.object-detail-field')
    .filter({ has: present('含本次的区间合计') }).locator('.object-field-value')
    .filter({ hasText: new RegExp('^' + amount.replace('.', '\\.') + ' 元') });
  const enter = async (candidate: boolean) => {
    if (candidate) {
      await page.goto(origin);
      const chooseCandidate = async (id: string) => {
        // Both candidates have the same summary. Changing the selection
        // navigates and reloads the settlement before returning keyboard focus.
        const choice = page.getByLabel('选择候选');
        await choice.selectOption(id);
        await expect(page).toHaveURL(url => url.searchParams.get('candidate') === id);
        await expect(choice).toHaveValue(id);
        await expect(choice).toBeFocused();
      };
      await chooseCandidate(b.candidate);
      await expect(link(page, '按候选查累计预测')).toHaveCount(0);
      await chooseCandidate(a.candidate);
      await expect(link(page, '按候选查累计预测')).toBeVisible();
      await expect(button(page, '确认封存')).toHaveCount(0);
      await present('拟发与扣缴依据').press('Enter');
      await expect(present(a.revision)).toBeVisible();
      return link(page, '按候选查累计预测');
    }
    await page.goto(origin + '&task=proposal');
    const order = page.getByLabel(/^拟发顺序/);
    await order.fill('2');
    await order.fill('');
    await link(page, '查已存清单').press('Enter');
    await expect(page.locator('#proposals-title')).toBeVisible();
    await button(page, '返回拟发清单').press('Enter');
    await expect(order).toHaveValue('');
    await page.getByLabel(/^拟发日/).fill(day);
    await link(page, '查已存清单').press('Enter');
    await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByLabel(/^拟发日/)).toHaveValue(day);
    await link(page, '查已存清单').press('Enter');
    await button(page, '放弃修改').press('Enter');
    await expect(page.locator('#proposals-title')).toBeVisible();
    await page.getByLabel(/^拟发日/).fill(day);
    await button(page, '下一页').press('Enter');
    await expect(link(page, '按清单查累计预测')).toHaveCount(2);
    await expect(present(b.id)).toBeVisible();
    return page.locator('section').filter({ has: present(a.id) }).getByRole('link', { name: '按清单查累计预测' });
  };
  const query = button(page, '查询累计预测');
  const who = (id: string) => page.getByRole('button').filter({ hasText: id });
  const choose = async () => {
    await button(page, '甲付款方').press('Enter');
    await who(other).press('Enter');
    await expect(page.getByText('当前选择与预测依据不一致，请重新选择。')).toBeVisible();
    await expect(query).toHaveCount(0);
    await button(page, '更换人员').press('Enter');
    await who(personId).press('Enter');
    await expect(page.getByLabel('截至账序')).toHaveCount(0);
    await expect(query).toBeVisible();
  };
  // The source list also shows this revision and the same Back label.
  // Wait for the actual forecast before changing the response or history.
  const checkForecast = async () => {
    await expect(page).toHaveURL(url => url.pathname === '/payroll/balances' &&
      url.searchParams.get('forecast') === pathUnderTest && url.searchParams.get('revision') === a.revision);
    await expect(page.getByRole('heading', { name: '工资累计', exact: true, level: 1 })).toBeVisible();
    await expect(present(a.revision)).toBeVisible();
  };
  const focusWindow = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  for (const candidate of [false, true]) {
    pathUnderTest = candidate ? 'candidate' : 'proposal';
    const original = await enter(candidate);
    const back = button(page, candidate ? '返回工资封存与更正' : '返回拟发清单');
    await original.press('Enter');
    await checkForecast();
    await expect(present(b.id)).toHaveCount(0);
    await choose();
    const code = page.getByLabel('指标代码');
    const start = page.getByLabel(/^起始月/);
    const hold = delayed = gate();
    await query.press('Enter');
    await hold.entered.promise;
    await code.fill('NET');
    await code.fill('');
    hold.resume.resolve();
    await hold.done.promise;
    await expect(intervalTotal('22,000.00')).toHaveCount(0);
    wrong = true;
    await query.press('Enter');
    await expect(present('无法核对预测依据、指标或期间，请重新查询。')).toBeVisible();
    await expect(intervalTotal('22,000.00')).toHaveCount(0);
    wrong = false;
    for (let i = 0; i < 2; ++i) {
      const count = queries.length;
      await query.press('Enter');
      await expect.poll(() => queries.length).toBe(count + 1);
      await expect(intervalTotal('22,000.00')).toBeVisible();
      await expect(intervalTotal('22,000.00')).toHaveText(/^22,000\.00 元\s*期间完整$/);
      await expect(present('未到节点')).toHaveCount(candidate ? 0 : 3);
      await expect(intervalTotal('19,874.50')).toHaveCount(candidate ? 1 : 0);
    }
    if (candidate) {
      await intervalTotal('19,874.50').scrollIntoViewIfNeeded();
      await captureSimulation(page, info, '候选累计');
    }
    await start.fill('2025-06');
    await expect(intervalTotal('22,000.00')).toHaveCount(0);
    await query.press('Enter');
    await expect(page.getByText('资料不完整，缺月 2025-06').first()).toBeVisible();
    await start.fill(month);
    await who(second).press('Enter');
    await query.press('Enter');
    await expect(present('本次没有对应分录')).toBeVisible();
    await expect(present('0.00 元')).toHaveCount(candidate ? 1 : 0);
    await expect(present('未到节点')).toHaveCount(candidate ? 0 : 1);
    await expect(intervalTotal('19,874.50')).toHaveCount(0);
    await expect(intervalTotal('22,000.00')).toHaveCount(0);
    expect(new URLSearchParams(queries.at(-1)).get('assignmentId')).toBe(second);
    await back.press('Enter');
    await expect(original).toBeFocused();
    await expect(original).toBeInViewport();
    if (candidate) {
      await expect(present(a.revision)).toBeVisible();
      await expect(page.getByLabel('选择候选')).toHaveValue(a.candidate);
    } else {
      await expect(page.getByLabel(/^拟发日/)).toHaveValue(day);
      await expect(present('第 2 页')).toBeVisible();
    }
    await page.goForward();
    await checkForecast();
    await page.goBack();
    await expect(original).toBeFocused();
    await original.press('Enter');
    await checkForecast();
    const slow = slowReturn = gate();
    await page.goBack();
    await slow.entered.promise;
    const exit = button(page, candidate ? '返回工资工作台' : '返回拟发清单');
    await exit.focus();
    slow.resume.resolve();
    await slow.done.promise;
    await expect(original).toBeVisible();
    await expect(exit).toBeFocused();

    await original.press('Enter');
    await checkForecast();
    await choose();
    const old = delayed = gate();
    await query.press('Enter');
    await old.entered.promise;
    refused = true;
    await focusWindow();
    await expect(present('预测依据不可用，请返回重新选择。')).toBeVisible();
    old.resume.resolve();
    await old.done.promise;
    await expect(present(a.revision)).toHaveCount(0);
    await expect(intervalTotal('22,000.00')).toHaveCount(0);
    await expect(query).toHaveCount(0);
    refused = false;
    removed = true;
    await page.goBack();
    await expect(page.locator(candidate ? '#pending-title' : '#proposals-title')).toBeFocused();
    await expect(original).toHaveCount(0);
    if (candidate) await expect(page.getByLabel('选择候选')).toHaveValue('');
    else await expect(present(b.id)).toBeVisible();
    removed = false;
    await focusWindow();
    await expect(original).toBeVisible();
    await original.press('Enter');
    await checkForecast();
    failList = true;
    await back.press('Enter');
    await expect(page.locator(candidate ? '#settlement-read-error' : '#proposals-unavailable')).toBeFocused();
    await expect(original).toHaveCount(0);
    failList = false;
  }
  single = true;
  await page.goto(origin);
  const sole = link(page, '按候选查累计预测');
  await sole.press('Enter');
  await checkForecast();
  await expect(present('拟发任职')).toHaveCount(0);
  await page.reload();
  await checkForecast();
  await page.goBack();
  await expect(sole).toBeFocused();
  await page.goForward();
  await checkForecast();
  await choose();
  await query.press('Enter');
  await expect(intervalTotal('19,874.50')).toBeVisible();
  denySearch = true;
  await page.getByLabel('查找任职').fill('失权');
  await expect(present('预测依据不可用，请返回重新选择。')).toBeVisible();
  await expect(present(a.revision)).toHaveCount(0);
  await expect(intervalTotal('19,874.50')).toHaveCount(0);
  removed = true;
  await page.goBack();
  await expect(page.locator('#pending-title')).toBeFocused();
  await expect(page.getByLabel('选择候选')).toHaveValue('');
  await expect(sole).toHaveCount(0);
  single = false;
  removed = false;
  missingKey = true;
  await page.goto(origin + '&candidate=' + a.candidate);
  await expect(page.getByLabel('选择候选')).toHaveValue(a.candidate);
  await expect(link(page, '按候选查累计预测')).toHaveCount(0);
  await page.goto('/payroll/balances?forecast');
  await expect(present('预测依据不可用，请返回重新选择。')).toBeVisible();
  await expect(query).toHaveCount(0);
  expect(writes).toHaveLength(0);
}

const forecastTitle = '040 模拟清单与候选累计预测，逐件授权、缺月、切窗与原行返回';
test(forecastTitle, forecastMenu);
native200Test(forecastTitle + ' 原生 200%', forecastMenu);

async function forecastPages({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(90_000);
  const [personId, assignmentId, periodId] = Array.from({ length: 3 }, () => randomUUID());
  const day = '2025-08-29', month = day.slice(0, 7), yes = { allowed: true };
  const make = () => ({ kind: 'forecastProposal', id: randomUUID(), revision: randomUUID(),
    personId, periodId, assignmentId, plannedPaymentDate: day, plannedOrder: 2,
    recordedAt: day + 'T01:20:00Z', capabilities: { forecast: yes } });
  const payer = { kind: 'payer', id: randomUUID(), label: '本期薪资责任主体' };
  const all = Array.from({ length: 21 }, make);
  const original = all[20], hidden = all[19], extra = make();
  let visible = all;
  let error = 0;
  const requests: number[] = [];
  const writes: string[] = [];
  const release = Promise.withResolvers<void>();
  let entered = false, done = false;
  let delay = false;
  await page.route('**/api/v1/payroll/**', async route => {
    const request = route.request(), url = new URL(request.url()), q = url.searchParams;
    const path = url.pathname.slice('/api/v1/payroll/'.length);
    if (request.method() !== 'GET') { writes.push(path); return route.abort(); }
    if (path === 'workspace') return route.fulfill({ json: { capabilities: {
      'payroll.read': yes, 'payroll.run': yes, 'payroll.accumulator.read': yes,
    } } });
    if (path === 'assignments/' + assignmentId + '/settlement')
      return route.fulfill({ json: { month, canSeal: false, results: [], candidates: [] } });
    if (path === 'choices' && q.get('purpose') === 'payer' && q.get('businessAt') === month + '-01')
      return route.fulfill({ json: { page: 1, items: [payer], hasMore: false } });
    if (path !== 'choices' || q.get('purpose') !== 'forecastProposal' || q.get('periodId') !== periodId ||
      q.get('assignmentId') !== assignmentId || q.get('businessAt') !== day)
      return route.fulfill({ status: 404, json: { message: '无此原件。' } });
    const number = Number(q.get('page'));
    requests.push(number);
    if (error) return route.fulfill({ status: error, json: { message: '无法读取所选清单。' } });
    const end = number * 20;
    const items = visible.slice(end - 20, end);
    const held = delay && number === 2;
    if (held) {
      delay = false;
      entered = true;
      await release.promise;
    }
    await route.fulfill({ json: { page: number, hasMore: visible.length > end, items } });
    if (held) done = true;
  });
  await signIn(page);
  await page.goto('/payroll/settlement?' + new URLSearchParams({ assignment: assignmentId, period: periodId, month, task: 'proposal' }));
  await link(page, '查已存清单').press('Enter');
  // The creation form also has a planned payment date. Only operate on the list.
  await expect(page.locator('#proposals-title')).toBeVisible();
  const input = page.locator('section').filter({ has: page.locator('#proposals-title') }).getByLabel(/^拟发日/);
  const links = link(page, '按清单查累计预测');
  const next = button(page, '下一页');
  const back = button(page, '上一页');
  const check = async (rows: typeof all, number: number) => {
    await expect(links).toHaveCount(rows.length);
    expect(await links.evaluateAll(elements => elements.map(element => {
      const search = new URL((element as HTMLAnchorElement).href).searchParams;
      return [search.get('proposal'), search.get('revision'), search.get('order'), search.get('page')];
    }))).toEqual(rows.map(row => [row.id, row.revision, '2', String(number)]));
  };
  await input.fill(day);
  await expect(input).toHaveValue(day);
  await expect.poll(() => requests.includes(1)).toBe(true);
  await check(all.slice(0, 20), 1);
  await expect(next).toBeEnabled();
  await next.press('Enter');
  await check([original], 2);
  await expect(next).toBeDisabled();
  await links.press('Enter');
  await expect(page.getByText(original.revision, { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByText(original.revision, { exact: true })).toBeVisible();
  await page.goBack();
  await expect(links).toBeFocused();
  await expect(input).toHaveValue(day);
  await check([original], 2);
  await links.press('Enter');
  await expect(page.getByText(original.revision, { exact: true })).toBeVisible();
  // The old last row of page 1 is now hidden. The chosen original moved to page 1.
  visible = all.filter(row => row !== hidden);
  await page.reload();
  await expect(page.getByText('预测依据不可用，请返回重新选择。')).toBeVisible();
  await expect(page.getByText(original.revision, { exact: true })).toHaveCount(0);
  await page.goBack();
  await expect(page.locator('#proposals-title')).toBeFocused();
  await expect(page.getByText('没有可选记录。')).toBeVisible();
  await check([], 2);
  await back.press('Enter');
  await check(visible, 1);
  await expect(page.getByText(hidden.id, { exact: true })).toHaveCount(0);
  await expect(next).toHaveCount(0);
  visible = [...visible, extra];
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await refresh();
  await expect(next).toBeEnabled();
  delay = true;
  await next.press('Enter');
  try {
    await expect.poll(() => entered).toBe(true);
    await input.fill('');
  } finally { release.resolve(); }
  await expect.poll(() => done).toBe(true);
  await expect(links).toHaveCount(0);
  await expect(page.getByText(extra.id, { exact: true })).toHaveCount(0);
  await input.fill(day);
  await next.press('Enter');
  await check([extra], 2);
  for (const status of [503, 403]) {
    error = status;
    await refresh();
    await expect(page.locator('#proposals-unavailable')).toBeVisible();
    await expect(links).toHaveCount(0);
    await expect(page.getByText('没有可选记录。')).toHaveCount(0);
    error = 0;
    await button(page, '重新查询').press('Enter');
    await check([extra], 2);
  }
  expect(requests).toContain(2);
  expect(writes).toHaveLength(0);
}

const forecastPagesTitle = '040 模拟同日同序二十一件，页界撤读、空页、原号刷新与迟回';
test(forecastPagesTitle, forecastPages);
native200Test(forecastPagesTitle + ' 原生 200%', forecastPages);

test('040 模拟候选工作区故障，不得显示有效原号和失效旧号下的工资金额', async ({ page }) => {
  test.setTimeout(150_000);
  await checkWorkspaceFailure(page, false);
  const browser = await nativeZoomBrowser(true);
  try {
    await browser.page.goto('/');
    await calibrateDesktopWindow(browser.page);
    await browser.setZoom(2);
    await checkWorkspaceFailure(browser.page, true);
  } finally { await browser.close(); }
});

async function checkWorkspaceFailure(page: Page, zoomed: boolean) {
  expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
    .toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
  const [assignmentId, periodId, personId, selected, other, missing] = Array.from({ length: 6 }, () => randomUUID());
  const month = '2025-08', recordedAt = '2025-08-29T01:20:00Z';
  const current = { grossCents: 200000, personalCents: 0, taxCents: 17200, netCents: 182800 };
  const sum = { grossCents: 2200000, personalCents: 155000, taxCents: 57550, netCents: 1987450 };
  const candidates = [selected, other].map(id => ({
    id, periodId, personId, month, state: 'PENDING', recordedAt, canConfirm: false, canCancel: false,
    net: [], trials: [], earnings: [], grossCents: sum.grossCents, tax: {}, contribution: {},
    regular: { proposalId: randomUUID(), proposalRevision: randomUUID(), current, month: sum,
      plannedPaymentDate: '2025-08-29', capabilities: { forecast: { allowed: true } } },
  }));
  await signIn(page);
  const path = '/api/v1/payroll/assignments/' + assignmentId + '/settlement';
  const result = { ...candidates[0], id: randomUUID(), state: 'SEALED', canPublish: true, netCents: sum.netCents,
    grossDeltaCents: current.grossCents, netDeltaCents: current.netCents };
  const slip = { id: randomUUID(), resultId: result.id, recordedAt };
  let unavailable = false;
  await page.route('**' + path + '?*', route => unavailable
    ? route.fulfill({ status: 503, json: { message: '明细暂不可读。' } })
    : route.fulfill({ json: { month, canSeal: true, results: [result], slips: [slip], candidates } }));
  let failure: number | 'malformed' = 503;
  await page.route('**/api/v1/payroll/workspace', route => failure === 'malformed'
    ? route.fulfill({ json: { capabilities: { 'payroll.read': { allowed: 'false' } } } })
    : failure ? route.fulfill({ status: failure, json: { message: '暂时无法核对。' } })
    : route.fulfill({ json: { capabilities: { 'payroll.read': { allowed: true }, 'payroll.seal': { allowed: true } } } }));
  for (const status of [503, 403, 404, 'malformed'] as const) {
    failure = status;
    for (const candidate of [selected, missing]) {
      const [desk, access] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === path),
        page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/workspace'),
        page.goto('/payroll/settlement?' + new URLSearchParams({ assignment: assignmentId, period: periodId, month, candidate })),
      ]);
      expect(desk.status()).toBe(200);
      expect(access.status()).toBe(failure === 'malformed' ? 200 : failure);
      await expect(page.locator('#settlement-read-error, #pending-title').first()).toBeVisible();
      const prefix = (zoomed ? '200% ' : '100% ') + status + (candidate === selected ? ' 原号' : ' 旧号');
      await test.step(prefix, async () => {
        await expect.soft(page.locator('#settlement-read-error'), prefix + ' 不可读提示').toBeVisible();
        await expect.soft(page.locator('#candidate-choice, #result-choice'), prefix + ' 候选与结果').toHaveCount(0);
        await expect.soft(page.locator('.object-detail-field').filter({ hasText: /22,000|19,874|1,828/ }), prefix + ' 工资金额').toHaveCount(0);
        await expect.soft(link(page, '准备正式封存'), prefix + ' 封存动作').toHaveCount(0);
        await expect.soft(link(page, '按候选查累计预测'), prefix + ' 预测动作').toHaveCount(0);
        await expect.soft(page.getByText(slip.id, { exact: false }), prefix + ' 工资单').toHaveCount(0);
      });
    }
  }
  failure = 0;
  const origin = '/payroll/settlement?' + new URLSearchParams({
    assignment: assignmentId, period: periodId, month, candidate: selected, result: result.id,
  });
  await page.goto(origin);
  const published = page.getByText(slip.id, { exact: false });
  await expect(published).toBeVisible();
  unavailable = true;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.locator('#settlement-read-error')).toBeVisible();
  await expect(published).toHaveCount(0);
  await expect(page.locator('#candidate-choice, #result-choice')).toHaveCount(0);
  unavailable = false;
  await page.locator('#settlement-read-error').waitFor();
  await button(page, '重新读取').press('Enter');
  await expect(published).toBeVisible();
  await expect(page.locator('#candidate-choice')).toHaveValue(selected);
  await expect(page.locator('#result-choice')).toHaveValue(result.id);
}

async function settlementReread({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [assignment, periodId, personId, first, added, candidate, other, sealed, reversed, slip] =
    Array.from({ length: 10 }, () => randomUUID());
  const month = '2025-08', recordedAt = '2025-08-29T04:00:00Z';
  const current = { grossCents: 200000, personalCents: 0, taxCents: 17200, netCents: 182800 };
  const proposalId = randomUUID(), proposalRevision = randomUUID();
  // Payment follows the assignment on the original trial, even after a desk refresh.
  const trial = { id: randomUUID(), assignmentId: assignment, periodId, month, calendarName: '八月追加', gross: '2000.00', lines: [] };
  const row = (id: string, canReverse = false) => ({
    id, periodId, personId, month, recordedAt, state: 'SEALED', trials: [trial], earnings: [], net: [],
    grossCents: current.grossCents, netCents: current.netCents, tax: {}, contribution: {},
    regular: { current, month: current, plannedPaymentDate: '2025-08-29', proposalId, proposalRevision,
      capabilities: { reverse: { allowed: canReverse } } },
  });
  const confirmed = { ...row(sealed, true), candidateId: candidate };
  const reversal = { ...row(reversed), regular: { ...row(reversed).regular, reverses: sealed } };
  const path = '/api/v1/payroll/assignments/' + assignment + '/settlement';
  const url = '/payroll/settlement?' + new URLSearchParams({ assignment, period: periodId, month, task: 'results' });
  const writes: string[] = [];
  let results = [row(added), row(first)], candidates: string[] = [], closed = false;
  let workspace = 200, desk = 200, hold = false;
  const started = Promise.withResolvers<void>(), resume = Promise.withResolvers<void>(), done = Promise.withResolvers<void>();
  await signIn(page);
  await page.route('**/api/v1/payroll/workspace', route => workspace === 200
    ? route.fulfill({ json: { capabilities: {
      'payroll.read': { allowed: true }, 'payroll.seal': { allowed: true }, 'payroll.reverse': { allowed: true },
    } } }) : route.fulfill({ status: workspace, json: { message: '工作区暂不可用。' } }));
  await page.route('**' + path + '?*', async route => {
    if (desk !== 200) return route.fulfill({ status: desk, json: { message: '暂时无法核实正文。' } });
    const json = { month, results, canPay: true, slips: [{ id: slip, resultId: first, recordedAt }],
      candidates: candidates.map(id => ({ ...row(id), state: closed && id === candidate ? 'CONFIRMED' : 'PENDING',
        canConfirm: id === candidate && !closed })) };
    if (!hold) return route.fulfill({ json });
    hold = false;
    started.resolve();
    await resume.promise;
    await route.fulfill({ json });
    done.resolve();
  });
  const saved = new Map<string, { action: 'confirm' | 'reverse'; id: string }>();
  await page.route('**/api/v1/payroll/command-receipts/*', route => {
    const req = route.request();
    const requestId = new URL(req.url()).pathname.split('/').at(-1)!;
    const command = saved.get(requestId);
    if (req.method() !== 'GET' || !command) return route.fulfill({ status: 404, json: {} });
    return route.fulfill({ json: {
      requestId, action: command.action, periodId, personId, assignmentId: assignment,
      original: { kind: 'result', id: command.id, revision: command.id },
    } });
  });
  await page.route('**' + path + '/confirm', route => {
    writes.push(route.request().postDataJSON().candidateId);
    saved.set(route.request().headers()['idempotency-key'], { action: 'confirm', id: sealed });
    closed = true;
    results = [confirmed, row(first)];
    return route.fulfill({ json: confirmed });
  });
  await page.route('**/api/v1/payroll/results/*/reverse', route => {
    writes.push(new URL(route.request().url()).pathname.split('/').at(-2)!);
    saved.set(route.request().headers()['idempotency-key'], { action: 'reverse', id: reversed });
    results = [reversal, row(sealed), row(first)];
    return route.fulfill({ json: reversal });
  });
  const choice = page.locator('#result-choice'), pending = page.locator('#candidate-choice');
  const savedSlip = page.getByText(slip, { exact: false });
  const action = button(page, '反向处理'), error = page.locator('#settlement-read-error');
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  const retry = () => page.locator('.object-page').getByRole('button', { name: '重新读取', exact: true }).press('Enter');
  await page.goto(url);
  await expect(choice).toHaveValue('');
  await expect(savedSlip).toHaveCount(0);
  // A stale month on a desk link is only a hint. A numbered original
  // still requires an exact month even if the period matches.
  results = [row(first, true)];
  candidates = [candidate];
  const stale = url.replace('2025-08', '2025-07');
  await page.goto(stale);
  await expect(choice).toHaveValue(first);
  await expect(button(page, '确认封存')).toHaveCount(0);
  await expect(action).toHaveCount(0);
  desk = 503;
  await refresh();
  await expect(error).toBeVisible();
  desk = 200;
  await retry();
  await expect(choice).toHaveValue(first);
  await expect(page.getByText('链接月份已过期，已按工资期显示 2025-08。')).toBeVisible();
  await expect(button(page, '确认封存')).toHaveCount(0);
  await expect(action).toHaveCount(0);
  await button(page, '按本期重新核对').press('Enter');
  await expect(choice).toBeFocused();
  await expect(choice).toHaveValue(first);
  await expect(button(page, '确认封存')).toBeVisible();
  expect(new URL(page.url()).searchParams.get('month')).toBe(month);
  expect(new URL(page.url()).searchParams.get('candidate')).toBe(candidate);
  expect(writes).toEqual([]);
  await page.goto(stale);
  await expect(choice).toHaveValue(first);
  closed = true;
  candidates = [candidate, other];
  await refresh();
  await expect(error).toContainText('所选候选已确认');
  await expect(pending).toHaveValue('');
  await expect(button(page, '返回本期工资')).toBeVisible();
  closed = false;
  candidates = [candidate];
  for (const selectCandidate of [true, false]) {
    await page.goto(stale);
    await expect(choice).toHaveValue(first);
    workspace = 403;
    await refresh();
    await expect(error).toBeVisible();
    workspace = 200;
    await retry();
    await expect(choice).toHaveValue('');
    await expect(pending).toHaveValue('');
    await (selectCandidate ? pending : choice).press('End');
    await expect.poll(() => new URL(page.url()).searchParams.get('month')).toBe(month);
    await expect(choice).toHaveValue(selectCandidate ? '' : first);
    if (selectCandidate) {
      await expect(button(page, '确认封存')).toBeVisible();
      await expect(action).toHaveCount(0);
      await expect(page.locator('#settlement-title')).toBeFocused();
    } else {
      await expect(choice).toBeFocused();
      await expect(pending).toHaveValue('');
      await expect(button(page, '确认封存')).toHaveCount(0);
    }
  }
  await page.goto(stale + '&candidate=' + candidate);
  await expect(error).toContainText('工资期与链接中的所属月不一致');
  await expect(button(page, '确认封存')).toHaveCount(0);
  candidates = [];
  await page.goto(url);
  await expect(choice).toHaveValue(first);
  await expect(action).toBeVisible();
  expect(new URL(page.url()).searchParams.has('result')).toBe(false);
  for (const outage of ['menu', 'desk', 'navigation']) {
    if (outage !== 'desk') workspace = 503;
    else desk = 503;
    await refresh();
    await expect(error).toBeVisible();
    await expect(choice).toHaveCount(0);
    await expect(action).toHaveCount(0);
    await expect(savedSlip).toHaveCount(0);
    await expect(page.getByText('1,828.00 元', { exact: true })).toHaveCount(0);
    workspace = desk = 200;
    results = [row(added, true), row(first)];
    if (outage === 'navigation') {
      await page.locator('.app-notices').getByRole('button', { name: '重新读取', exact: true }).press('Enter');
    } else {
      await retry();
      await expect(choice).toBeFocused();
    }
    await expect(choice).toHaveValue(first);
    await expect(link(page, '付款与到账')).toHaveAttribute('href', new RegExp('result=' + first));
    await expect(savedSlip).toBeVisible();
    await expect(action).toHaveCount(0);
  }
  await captureSimulation(page, info, '同额新增后仍查原确认号');
  // A synthetic projection containing only the other row is not proof that
  // adjacent revisions can be independently withheld by the live service.
  results = [row(added, true)];
  await refresh();
  await expect(choice).toHaveValue('');
  await expect(page.getByText('暂时无法核对原确认记录。')).toBeVisible();
  await expect(savedSlip).toHaveCount(0);
  await expect(action).toHaveCount(0);
  await expect(link(page, '付款与到账')).toHaveCount(0);
  results = [row(first, true)];
  hold = true;
  await refresh();
  await started.promise;
  await expect(choice).toHaveCount(0);
  const back = button(page, '返回工资工作台');
  await back.focus();
  results = [row(added), row(first)];
  await refresh();
  await expect(choice).toHaveValue(first);
  resume.resolve();
  await done.promise;
  await expect(choice.locator('option')).toHaveCount(2);
  await expect(action).toHaveCount(0);
  await expect(back).toBeFocused();
  workspace = 403;
  await refresh();
  await expect(error).toBeVisible();
  await expect(choice).toHaveCount(0);
  workspace = 200;
  results = [row(first, true)];
  await retry();
  await expect(choice).toHaveValue('');
  await expect(savedSlip).toHaveCount(0);
  await expect(action).toHaveCount(0);
  results = [row(added, true)];
  await refresh();
  await expect(choice.locator('option').last()).toHaveAttribute('value', added);
  await expect(choice).toHaveValue('');
  await expect(action).toHaveCount(0);
  await choice.press('End');
  await expect(choice).toHaveValue(added);
  await expect(action).toBeVisible();
  await expect(choice).toBeFocused();
  results = [row(first)];
  await refresh();
  await expect(error).toContainText('无法核对所选工资记录');
  await expect(savedSlip).toHaveCount(0);
  await page.goto(url);
  await expect(choice).toHaveValue(first);
  results = [row(added)];
  await button(page, '退出').click();
  await page.getByLabel('登录名').fill('admin');
  await page.getByLabel('密码').fill('admin1234567');
  await button(page, '登录').press('Enter');
  await expect(choice).toHaveValue(added);
  candidates = [other, candidate];
  results = [row(first)];
  await page.goto(url);
  await expect(choice).toHaveValue(first);
  results = [row(added), row(first)];
  await pending.press('End');
  await expect(pending).toHaveValue(candidate);
  await expect(pending).toBeFocused();
  await expect(choice).toHaveValue(first);
  expect(writes).toEqual([]);
  await button(page, '确认封存').press('Enter');
  await expect(page.getByText('已确认封存 · ' + sealed)).toBeVisible();
  await link(page, '查看工资原件').press('Enter');
  await expect(choice).toHaveValue(sealed);
  await action.press('Enter');
  await expect(page.getByText('已反向处理 · ' + reversed)).toBeVisible();
  await link(page, '查看工资原件').press('Enter');
  await expect(choice).toHaveValue(reversed);
  await expect(page.getByText(sealed, { exact: true })).toBeVisible();
  await expect(action).toHaveCount(0);
  expect(writes).toEqual([candidate, sealed]);
}

const rereadTitle = '040 模拟封存重读同额新增、缺件、迟回、撤权、重登和确认反向原号';
test(rereadTitle, settlementReread);
native200Test(rereadTitle + ' 原生 200%', settlementReread);

async function paymentRecovery(page: Page) {
  const [resultId, requestId, lineId, payerId, periodId, assignmentId] = Array.from({ length: 6 }, () => randomUUID());
  const query = { period: periodId, month: '2025-07', assignment: assignmentId, result: resultId };
  const url = (task: string) => '/payroll/settlement?' + new URLSearchParams({ ...query, task });
  const bank = '/api/v1/payment/results/' + resultId, receipts = bank + '/command-receipts/';
  const posts: { key: string; body: Record<string, string> }[] = [], reads: string[] = [];
  const result = { id: requestId, resultId, status: 'ACCEPTED', channel: 'test', history: [],
    lines: [{ id: lineId, assignmentId, payerId, cents: 800000, creditedCents: 0 }] };
  const plan = {
    prepared: true, desk: 200, reply: 'lost', receipt: 200, wrong: false, desks: 0,
    hold: undefined as Promise<void> | undefined, done: 0,
  };
  await page.context().route(url => url.pathname === '/api/v1/cost/results/' + resultId,
    route => route.fulfill({ json: { records: [] } }));
  await page.context().route(url => url.pathname === bank || url.pathname.startsWith(receipts), async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.pathname.startsWith(receipts)) {
      expect(request.method()).toBe('GET');
      expect(url.search).toBe('');
      const commandId = url.pathname.slice(receipts.length);
      reads.push(commandId);
      const post = posts.find(p => p.key === commandId);
      expect(post).toBeDefined();
      if (plan.hold) await plan.hold;
      if (plan.receipt === 200) {
        await route.fulfill({ json: { commandId, resultId, requestId,
          ...(post?.body.action === 'credit' && { lineId: plan.wrong ? randomUUID() : lineId }) } });
      } else await route.fulfill({ status: plan.receipt, json: { message: '尚无法核对本次付款。' } });
      plan.done++;
      return;
    }
    expect(url.searchParams.get('assignmentId')).toBe(assignmentId);
    expect(url.searchParams.get('periodId')).toBe(periodId);
    expect(url.searchParams.get('month')).toBe(query.month);
    if (request.method() === 'POST') {
      posts.push({ key: request.headers()['idempotency-key'], body: request.postDataJSON() });
      if (plan.reply !== 'lost') return route.fulfill({ status: 409,
        json: { code: plan.reply, message: plan.reply === 'M14_PAYMENT' ? '已确认到账超过原付款行' : '此申请号已用于其他办理内容' } });
      if (plan.receipt === 200) plan.prepared = true;
      return route.abort('failed');
    }
    plan.desks++;
    if (plan.desk !== 200) return route.fulfill({ status: plan.desk, json: { message: '付款原件暂不可读。' } });
    return route.fulfill({ json: { resultId, periodId, month: query.month, records: plan.prepared ? [result] : [] } });
  });
  const label = '登记逐笔到账', reference = '测试回执-' + randomUUID();
  const submit = (name: string) => page.locator('form').getByRole('button', { name, exact: true }).press('Enter');
  const credit = async (amount = '17.23', channel = reference) => {
    await button(page, label).press('Enter');
    await page.getByLabel(/^渠道回执号/).fill(channel);
    await page.getByLabel(/^本次到账金额/).fill(amount);
    await submit(label);
  };
  const check = button(page, '查看保存结果'), retry = button(page, '按原号重送');
  async function pending(index: number) {
    await expect.poll(() => posts.length).toBeGreaterThan(index);
    await expect(page.getByText(/付款办理结果尚未确认/)).toContainText(posts[index].key);
    await expect(check).toBeEnabled();
    await expect(button(page, label)).toHaveCount(0);
    await expect(page.getByText(/8,000\.00|17\.23/)).toHaveCount(0);
  }
  return { plan, url, posts, reads, label, submit, credit, check, retry, pending, requestId, lineId, reference };
}

async function lostPayment({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(100_000);
  await signIn(page);
  const { plan, url, posts, reads, label, submit, check, credit, requestId, lineId, reference } = await paymentRecovery(page);
  plan.prepared = false;
  const accepted = '受理回执-' + randomUUID();
  await page.goto(url('payment'));
  for (const [name, body] of [
    ['建立付款请求', { action: 'prepare' }],
    ['登记状态未知', { action: 'unknown', requestId }],
    ['查询原付款请求', { action: 'query', requestId }],
    ['登记银行受理', { action: 'accepted', requestId, reference: accepted }],
  ] as const) {
    const count = posts.length;
    await button(page, name).press('Enter');
    if (body.action === 'accepted') await page.getByLabel(/^渠道回执号/).fill(accepted);
    await submit(name);
    await expect.poll(() => reads.length).toBe(count + 1);
    await expect(button(page, label)).toBeEnabled();
    await expect(page.getByText('原付款命令已有记录，请核对付款原件。')).toBeVisible();
    expect(posts[count].body).toEqual(body);
    expect(reads).toEqual(posts.map(p => p.key));
    await expect(check).toHaveCount(0);
  }
  plan.reply = 'M14_PAYMENT';
  await credit('8000.01');
  await expect(page.getByText('已确认到账超过原付款行')).toBeVisible();
  await expect(page.getByLabel(/^本次到账金额/)).toHaveValue('8000.01');
  await expect(check).toHaveCount(0);
  expect(reads).toHaveLength(4);
  plan.reply = 'lost';
  plan.desk = 503;
  await page.getByLabel(/^本次到账金额/).fill('17.23');
  await submit(label);
  await expect(page.getByText('付款原件暂不可读。')).toBeVisible();
  expect(posts).toHaveLength(6);
  expect(new Set(posts.map(p => p.key)).size).toBe(6);
  expect(posts[5].body).toEqual({ action: 'credit', requestId, lineId, reference, amount: '17.23' });
  expect(reads).toEqual([0, 1, 2, 3, 5].map(i => posts[i].key));
  await expect(check).toHaveCount(0);
  await expect(page.getByText(/8,000\.00|17\.23/)).toHaveCount(0);
  plan.desk = 200;
  await page.locator('.object-page').getByRole('button', { name: '重新读取', exact: true }).press('Enter');
  await expect(button(page, label)).toBeEnabled();
  expect(posts).toHaveLength(6);
  expect(reads).toHaveLength(5);
}

async function paymentRetry({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(100_000);
  await signIn(page);
  const { plan, url, posts, reads, credit, retry, pending, check, label } = await paymentRecovery(page);
  await page.goto(url('payment'));
  plan.receipt = 404;
  await credit();
  await expect(retry).toBeEnabled();
  await pending(0);
  await expect(page.getByText('原命令尚未查明，重送可能首次办理。')).toBeVisible();
  expect(plan.desks).toBeGreaterThanOrEqual(2);
  expect(reads).toEqual([posts[0].key]);
  await captureSimulation(page, info, '付款待查');
  plan.reply = 'M14_PAYMENT';
  await retry.press('Enter');
  await expect.poll(() => reads.length).toBe(2);
  await pending(0);
  expect(posts).toHaveLength(2);
  expect(posts[1]).toEqual(posts[0]);
  plan.receipt = 200;
  const held = Promise.withResolvers<void>();
  plan.hold = held.promise;
  await check.press('Enter');
  await expect.poll(() => reads.length).toBe(3);
  await expect(check).toBeDisabled();
  await expect(retry).toHaveCount(0);
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect.poll(() => plan.desks).toBeGreaterThanOrEqual(5);
  held.resolve();
  await expect.poll(() => plan.done).toBe(3);
  await pending(0);
  await expect(retry).toHaveCount(0);
  await check.press('Enter');
  await expect(button(page, label)).toBeEnabled();
  expect(reads).toEqual(Array(4).fill(posts[0].key));
  expect(posts).toHaveLength(2);
  plan.reply = 'COMMAND_REUSE';
  await credit('17.24', '另一回执-' + randomUUID());
  await expect.poll(() => posts.length).toBe(3);
  await expect(page.getByText(/原付款命令发生冲突/)).toContainText(posts[2].key);
  expect(posts[2].key).not.toBe(posts[0].key);
  await check.press('Enter');
  await expect.poll(() => plan.done).toBe(5);
  await expect(check).toBeEnabled();
  await expect(page.getByText(/原付款命令发生冲突/)).toContainText(posts[2].key);
  await expect(button(page, label)).toHaveCount(0);
  await expect(retry).toHaveCount(0);
  expect(posts).toHaveLength(3);
  expect(reads[4]).toBe(posts[2].key);
}

async function paymentVisits({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(100_000);
  await signIn(page);
  const { plan, url, posts, reads, credit, retry, pending, check, label } = await paymentRecovery(page);
  await page.goto(url('payment'));
  await expect(button(page, label)).toBeEnabled();
  plan.receipt = 404;
  plan.desk = 403;
  await credit();
  await expect(page.getByText('付款原件暂不可读。')).toBeVisible();
  await expect(page.getByText(posts[0].key, { exact: false })).toHaveCount(0);
  await expect(retry).toHaveCount(0);
  plan.desk = 200;
  await page.locator('.object-page').getByRole('button', { name: '重新读取', exact: true }).click();
  await pending(0);
  await check.press('Enter');
  await expect.poll(() => plan.done).toBe(2);
  await pending(0);
  await expect(retry).toHaveCount(0);
  await button(page, '退出').click();
  await button(page, '留在此页').click();
  await pending(0);
  await button(page, '退出').click();
  await button(page, '离开此页').click();
  await page.getByLabel('登录名').fill('admin');
  await page.getByLabel('密码').fill('admin1234567');
  await button(page, '登录').press('Enter');
  await pending(0);
  await expect(retry).toHaveCount(0);
  expect(reads).toHaveLength(2);
  await page.goto(url('cost'));
  await expect(button(page, '生成成本凭证')).toBeVisible();
  await expect(check).toHaveCount(0);
  await expect(page.getByText(posts[0].key, { exact: false })).toHaveCount(0);
  await page.goto(url('payment'));
  await pending(0);
  expect(reads).toHaveLength(2);
  plan.receipt = 200;
  plan.wrong = true;
  await check.press('Enter');
  await expect(page.getByText(/原付款命令发生冲突/)).toContainText(posts[0].key);
  await expect(retry).toHaveCount(0);
  expect(reads).toEqual(Array(3).fill(posts[0].key));
  expect(posts).toHaveLength(1);
}

for (const [title, flow] of [
  ['040 模拟付款五种命令断联查回、初次明确拒绝和原件重读失败', lostPayment],
  ['040 模拟付款未明后同包重送、迟回隔离与已知异载不解锁', paymentRetry],
  ['040 模拟付款查无后撤权、重登、切成本与错行查回', paymentVisits],
] as const) {
  test(title, flow);
  native200Test(title + ' 原生 200%', flow);
}

async function changedPayment({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(100_000);
  await signIn(page);
  const { plan, url, posts, reads, credit, retry, pending, check, label } = await paymentRecovery(page);
  plan.prepared = false;
  await page.goto(url('payment'));
  await button(page, '建立付款请求').press('Enter');
  await expect(page.locator('form')).toBeVisible();
  plan.prepared = true;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByText('付款请求已变更，请取消本次编辑并核对原件。')).toBeVisible();
  await expect(page.locator('form').getByRole('button', { name: '建立付款请求' })).toBeDisabled();
  expect(posts).toHaveLength(0);
  await button(page, '取消办理').click();
  await expect(button(page, label)).toBeVisible();
  plan.receipt = 404;
  await credit();
  await expect(retry).toBeEnabled();
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect.poll(() => plan.desks).toBeGreaterThanOrEqual(4);
  await pending(0);
  await check.press('Enter');
  await expect.poll(() => reads.length).toBe(2);
  await expect(retry).toBeEnabled();
  const signout = Promise.withResolvers<void>(), attempted = Promise.withResolvers<void>();
  await page.route('**/api/v1/session', async route => {
    if (route.request().method() !== 'DELETE') return route.fallback();
    attempted.resolve();
    await signout.promise;
    return route.fulfill({ status: 503, json: { message: '退出未完成。' } });
  });
  await button(page, '退出').click();
  await button(page, '离开此页').click();
  await attempted.promise;
  await expect(retry).toHaveCount(0);
  signout.resolve();
  await expect(page.getByText('退出未完成，请重试')).toBeVisible();
  await pending(0);
  await check.press('Enter');
  await expect.poll(() => plan.done).toBe(3);
  await pending(0);
  await expect(retry).toHaveCount(0);
  plan.receipt = 200;
  plan.prepared = false;
  await check.press('Enter');
  await expect(page.getByText('无法定位所选工资结果的原件，请重新选择。')).toBeVisible();
  await expect(button(page, '建立付款请求')).toHaveCount(0);
  await expect(check).toHaveCount(0);
  const reload = page.locator('.object-page').getByRole('button', { name: '重新读取', exact: true });
  plan.prepared = true;
  await reload.press('Enter');
  await expect(button(page, label)).toBeEnabled();
  expect(posts).toHaveLength(1);
  expect(reads).toEqual(Array(4).fill(posts[0].key));
}

const changedPaymentTitle = '040 模拟付款首办已变化、切窗、退出未完成和回执后原件不符';
test(changedPaymentTitle, changedPayment);
native200Test(changedPaymentTitle + ' 原生 200%', changedPayment);

async function paymentStorage({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(100_000);
  await signIn(page);
  const { plan, url, posts, reads, credit, retry, pending, check, label } = await paymentRecovery(page);
  await page.goto(url('payment'));
  await expect(button(page, label)).toBeVisible();
  const second = await page.context().newPage();
  try {
    await second.goto(url('payment'));
    await button(second, label).click();
    const draft = second.getByLabel(/^渠道回执号/);
    await draft.fill('另一标签草稿');
    const rollback = second.evaluateHandle(() => {
      const observed: string[] = [];
      window.addEventListener('storage', event => {
        if (event.key?.startsWith('["payment-attempt",') && event.key.endsWith(':matching'))
          observed.push(event.newValue ? 'reserved' : 'removed');
      });
      return observed;
    });
    const markerEvents = await rollback;
    // Only this synthetic page refuses the primary reference after reserving
    // the matching marker. No mutation of other keys or existing storage.
    await page.evaluate(() => {
      const save = Storage.prototype.setItem;
      Storage.prototype.setItem = function (key, value) {
        if (key.startsWith('["payment-attempt",') && !key.endsWith(':matching')) {
          Storage.prototype.setItem = save;
          throw new DOMException('容量已满', 'QuotaExceededError');
        }
        return save.call(this, key, value);
      };
    });
    await credit();
    await expect(page.getByText('无法独占本次付款或核对原命令号，请重新读取。')).toBeVisible();
    await expect.poll(() => markerEvents.jsonValue()).toEqual(['reserved', 'removed']);
    await markerEvents.dispose();
    await expect(draft).toHaveValue('另一标签草稿');
    expect(posts).toHaveLength(0);
    plan.receipt = 404;
    await page.locator('form').getByRole('button', { name: label }).press('Enter');
    await expect(retry).toBeEnabled();
    await pending(0);
    const otherCheck = button(second, '查看保存结果');
    await expect(otherCheck).toBeEnabled();
    await expect(draft).toHaveCount(0);
    const held = Promise.withResolvers<void>();
    plan.hold = held.promise;
    await otherCheck.click();
    await expect.poll(() => reads.length).toBe(2);
    await check.press('Enter');
    await expect(check).toBeEnabled();
    expect(reads).toHaveLength(2);
    held.resolve();
    await expect.poll(() => plan.done).toBe(2);
    await expect(otherCheck).toBeEnabled();
    await check.press('Enter');
    await expect.poll(() => reads.length).toBe(3);
    await expect(retry).toBeEnabled();
    plan.receipt = 200;
    plan.prepared = false;
    await otherCheck.click();
    for (const tab of [page, second]) {
      await expect(tab.getByText('无法定位所选工资结果的原件，请重新选择。')).toBeVisible();
      await expect(button(tab, '建立付款请求')).toHaveCount(0);
    }
    expect(reads).toEqual(Array(4).fill(posts[0].key));
    expect(posts).toHaveLength(1);
  } finally { await second.close(); }
}

const paymentStorageTitle = '040 模拟付款双标签存储失败保留草稿、互斥查回与原件错配';
test(paymentStorageTitle, paymentStorage);
native200Test(paymentStorageTitle + ' 原生 200%', paymentStorage);

async function otherOpening({ page }: { page: Page }, info: TestInfo) {
  await inspectOpening(page, info, false);
}

async function lostOpening({ page }: { page: Page }, info: TestInfo) {
  await inspectOpening(page, info, true);
}

async function inspectOpening(page: Page, info: TestInfo, verifyRevocation: boolean) {
  info.setTimeout(115_000);
  const [payerId, a, b, first, second, revision, saved] = Array.from({ length: 7 }, () => randomUUID());
  const yes = { allowed: true }, month = '2025-08';
  const posts: string[] = [], reads: string[] = [];
  const started = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
  let reveal = false, hold = false, available = false, revoked = false, missingPerson = false, denied = false;
  const batch = (personId: string, corrected = false) => ({
    payerId, personId, month, sourceId: personId === a ? '当前批号' : '外部批号',
    id: corrected ? saved : personId === a ? first : second, action: corrected ? 'correct' : 'opening',
    ...(corrected && { previous: second }), throughSequence: corrected ? 8 : 7,
    capabilities: corrected ? {} : { correct: yes }, recordedAt: '2025-08-03T16:05:11Z',
    lines: [{ sourceLine: 'L1', definitionRevision: revision, amountCents: corrected ? 78900 : 12300, member: 'GROSS' }],
  });
  await page.context().route('**/api/v1/payroll/**', async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/payroll/'.length);
    const failed = () => route.fulfill({ status: 503, json: { message: '暂不可核对' } });
    if (denied && path === 'workspace') return route.fulfill({ status: 403, json: { message: '工资工作区已撤权' } });
    if (path === 'workspace') return route.fulfill({ json: { capabilities: {
      'payroll.read': yes, 'payroll.accumulator.read': yes, 'payroll.accumulator.correct': yes,
    } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose');
      const items = kind === 'payer' ? [{ id: payerId, kind, label: '工资主体' }] :
        kind === 'person' && !missingPerson ? [{ id: a, payerId, kind, label: '甲员工' }, { id: b, payerId, kind, label: '乙员工' }] : [];
      return route.fulfill({ json: { page: 1, hasMore: false, items } });
    }
    if (path === 'opening-balances' && req.method() === 'POST') {
      expect(req.postDataJSON()).toMatchObject({ personId: b, previous: second, lines: [{ amountCents: 78900 }] });
      posts.push(req.headers()['idempotency-key']);
      return route.abort('failed');
    }
    if (path === 'opening-balances') return route.fulfill({ json: { page: 1, hasMore: false,
      items: [batch(url.searchParams.get('personId')!)] } });
    if (path === 'opening-balances/' + saved) expect(url.searchParams.getAll('passive')).toEqual(['true']);
    if (path === 'opening-balances/' + saved && revoked) return route.fulfill({ status: 403, json: {} });
    if (path === 'opening-balances/' + saved) return available ? route.fulfill({ json: batch(b, true) }) : failed();
    if (path === 'opening-balances/' + first || path === 'opening-balances/' + second)
      return route.fulfill({ json: batch(path.endsWith(first) ? a : b) });
    if (path === 'command-receipts/' + posts[0]) {
      reads.push(posts[0]);
      if (!reveal) return failed();
      if (hold) { started.resolve(); await release.promise; }
      return route.fulfill({ json: { requestId: posts[0], action: 'correct', personId: b, month, payerId,
        original: { kind: 'openingBalance', id: saved, revision: saved } } });
    }
    return route.fallback();
  });
  await signIn(page);
  const open = async (tab: Page, name: string, id: string, value: string) => {
    await tab.goto('/payroll/balances');
    await tab.getByLabel(/^业务日期/).fill(month + '-23');
    await button(tab, '工资主体').click();
    await button(tab, name).click();
    await tab.getByRole('link', { name: new RegExp(id) }).press('Enter');
    await button(tab, '更正工资期初').click();
    if (value) await tab.getByLabel(/^期初金额（元）/).fill(value);
  };
  await open(page, '甲员工', first, '357');
  const tab = await page.context().newPage();
  try {
    await open(tab, '乙员工', second, '789');
    await button(tab, '保存期初').click();
    await expect(button(tab, '按原请求重试工资期初')).toBeVisible();
    await page.bringToFront();
    const check = button(page, '查看保存结果'), close = button(page, '关闭上次查回结果');
    const amount = page.getByLabel(/^期初金额（元）/);
    await check.press('Enter');
    await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    await expect(amount).toHaveCount(0);
    await close.press('Enter');
    await expect(check).toBeFocused();
    if (verifyRevocation) {
      for (const block of ['person', 'workspace']) {
        await check.press('Enter');
        await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
        missingPerson = block === 'person';
        denied = block === 'workspace';
        await close.press('Enter');
        const fallback = page.locator('[data-prior-error]').filter({
          hasText: missingPerson ? '请重新选择' : '工资工作区已撤权',
        });
        await expect(fallback).toBeFocused();
        await expect(amount).toHaveCount(0);
        denied = missingPerson = false;
        if (block === 'person') await open(page, '甲员工', first, '');
      }
      expect(posts).toHaveLength(1);
      // 自动查回一次，关闭留在同号一次，失人和撤权各一次。
      expect(reads).toEqual(Array(4).fill(posts[0]));
      return;
    }
    reveal = hold = true;
    await check.press('Enter');
    await started.promise;
    const late = page.waitForEvent('requestfinished', request => request.url().endsWith('/command-receipts/' + posts[0]));
    try {
      await expect(close).toBeFocused();
      await close.press('Enter');
      await expect(check).toBeDisabled();
      const pageBody = page.getByRole('region', { name: '工资累计正文' });
      await pageBody.focus();
    } finally { release.resolve(); }
    await late;
    hold = false;
    await expect(check).toBeEnabled();
    await expect(page.getByRole('region', { name: '工资累计正文' })).toBeFocused();
    await expect(close).toHaveCount(0);
    await check.press('Enter');
    await expect(button(page, '重读原件')).toBeVisible();
    await expect(amount).toHaveCount(0);
    available = true;
    await button(page, '重读原件').press('Enter');
    await expect(page.getByText('789.00 元', { exact: false })).toBeVisible();
    await expect(page.getByText(b, { exact: true })).toBeVisible();
    await expect(page.getByText(first, { exact: true })).toHaveCount(0);
    await expect(button(page, '保存期初')).toHaveCount(0);
    revoked = true;
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(button(page, '重读原件')).toBeVisible();
    await expect(page.getByText('789.00 元', { exact: false })).toHaveCount(0);
    await expect(page.getByText(b, { exact: true })).toHaveCount(0);
    await expect(amount).toHaveCount(0);
    await close.press('Enter');
    await expect(amount).toHaveValue('357');
    await expect(page.getByRole('heading', { level: 1, name: '工资累计' })).toBeFocused();
    await expect(page.getByText(first, { exact: true })).toBeVisible();
    await expect(page.getByText(b, { exact: true })).toHaveCount(0);
    expect(posts).toHaveLength(1);
    // Initial loss, explicit lookup, delayed lookup and retry, followed
    // by a manual original reread and a focus change. The latter two
    // require fresh action receipts before the exact batch can be read.
    expect(reads).toEqual(Array(6 + await developmentRemount(page)).fill(posts[0]));
  } finally { release.resolve(); await tab.close(); }
}

async function otherProposal({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(115_000);
  const [assignment, other, person, another, period, t1, t2, current, target, revision, version] =
    Array.from({ length: 11 }, () => randomUUID());
  const yes = { allowed: true }, posts: string[] = [];
  const month = '2025-07', next = '2025-08', later = randomUUID();
  let available = false, seen = 0, pause = false, reject = false;
  const start = Promise.withResolvers<void>(), resume = Promise.withResolvers<void>();
  const proposal = (first: boolean) => ({
    id: first ? current : target, revision: first ? revision : version, periodId: first ? period : later,
    personId: first ? person : another, assignmentId: first ? assignment : other,
    plannedPaymentDate: (first ? month : next) + '-25', plannedOrder: 1, trialIds: [first ? t1 : t2],
    grossCents: first ? 340000 : 820000, personalCents: 0, recordedAt: '2025-07-23T12:00:00Z',
  });
  await page.context().route('**/api/v1/payroll/**', async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname.slice('/api/v1/payroll/'.length);
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'payroll.read': yes, 'payroll.run': yes } } });
    if (path.endsWith('/settlement') && path.includes(assignment)) {
      if (pause) { start.resolve(); await resume.promise; }
      if (reject) return route.fulfill({ status: 503, json: { message: '工资期读取中断' } });
    }
    if (path.endsWith('/settlement')) return route.fulfill({ json: { month: path.includes(assignment) ? month : next, results: [], candidates: [], canSeal: false } });
    if (path === 'choices') {
      const first = url.searchParams.get('assignmentId') === assignment;
      return route.fulfill({ json: { page: 1, hasMore: false, items: [{
        kind: 'trial', id: first ? t1 : t2, assignmentId: first ? assignment : other, personId: first ? person : another,
        periodId: first ? period : later, sourceVersion: first ? period : later, capabilities: { propose: yes },
      }] } });
    }
    if (path.endsWith('/income-proposals') && req.method() === 'POST') {
      posts.push(req.headers()['idempotency-key']);
      return path.includes(assignment) ? route.fulfill({ json: proposal(true) }) : route.abort('failed');
    }
    if (path === 'command-receipts/' + posts[0]) return route.fulfill({ json: {
      action: 'create', requestId: posts[0], personId: person, assignmentId: assignment, periodId: period,
      original: { kind: 'proposal', id: current, revision },
    } });
    if (path === 'command-receipts/' + posts[1]) return available ? route.fulfill({ json: {
      action: 'create', requestId: posts[1], personId: another, assignmentId: other, periodId: later,
      original: { kind: 'proposal', id: target, revision: version },
    } }) : route.fulfill({ status: 503, json: {} });
    if (path === 'assignments/' + assignment + '/income-proposals/' + current) {
      seen++;
      return route.fulfill({ json: proposal(true) });
    }
    if (path === 'assignments/' + other + '/income-proposals/' + target) return route.fulfill({ json: proposal(false) });
    return route.fallback();
  });
  await signIn(page);
  const order = page.getByLabel(/^拟发顺序/);
  const submit = async (tab: Page, id: string, trial: string) => {
    const entry = id === assignment ? { period, month } : { period: later, month: next };
    await tab.goto('/payroll/settlement?' + new URLSearchParams({ task: 'proposal', assignment: id, ...entry }));
    await tab.getByLabel(/^拟发日/).fill(entry.month + '-25');
    await tab.getByLabel(/^拟发顺序/).fill('1');
    await tab.getByRole('combobox', { name: '原试算' }).selectOption(trial);
    await button(tab, '建立拟发清单').click();
  };
  await submit(page, assignment, t1);
  const before = page.getByText('3,400.00 元', { exact: true }), after = page.getByText('8,200.00 元', { exact: true });
  await expect(before).toBeVisible();
  await order.fill('7');
  const tab = await page.context().newPage();
  try {
    await submit(tab, other, t2);
    await expect(button(tab, '按原请求重试建立拟发清单')).toBeVisible();
    await page.bringToFront();
    const check = button(page, '查看保存结果'), close = button(page, '关闭上次查回结果');
    await expect(before).toBeVisible();
    await check.press('Enter');
    await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    await expect(before).toHaveCount(0);
    await expect(after).toHaveCount(0);
    await close.press('Enter');
    await expect(before).toBeVisible();
    await expect(check).toBeFocused();
    await check.press('Enter');
    await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    pause = true;
    const desk = page.getByRole('region', { name: '拟发清单正文' });
    try {
      await close.press('Enter');
      await start.promise;
      await desk.focus();
    } finally { pause = false; resume.resolve(); }
    await expect(before).toBeVisible();
    await expect(desk).toBeFocused();
    await check.press('Enter');
    await expect(page.getByText('尚未取得原请求结果，请关闭后再查。')).toBeVisible();
    reject = true;
    await close.press('Enter');
    await expect(page.locator('#settlement-read-error')).toBeFocused();
    reject = false;
    await button(page, '重新读取').press('Enter');
    await expect(check).toBeEnabled();
    available = true;
    await check.press('Enter');
    await expect(after).toBeVisible();
    await expect(page.getByText(another, { exact: true })).toBeVisible();
    await expect(page.getByText(later, { exact: true })).toBeVisible();
    await expect(page.getByText(version, { exact: true })).toBeVisible();
    await expect(page.getByText(current, { exact: true })).toHaveCount(0);
    await expect(before).toHaveCount(0);
    await expect(order).toHaveCount(0);
    const priorReads = seen;
    await close.press('Enter');
    await expect(before).toBeVisible();
    await expect(page.getByRole('heading', { level: 1, name: '拟发清单' })).toBeFocused();
    expect(seen).toBeGreaterThan(priorReads);
    await expect(order).toHaveValue('7');
    await expect(after).toHaveCount(0);
    expect(posts).toHaveLength(2);
  } finally { await tab.close(); }
}

for (const [title, flow] of [
  ['040 模拟期初跨人查回后撤权和人员失效的重新选择', lostOpening],
  ['040 模拟期初跨人查回、关闭迟回、重读恢复和草稿隔离', otherOpening],
  ['040 模拟拟发清单跨岗跨人查回、原件互斥和草稿恢复', otherProposal],
] as const) {
  test(title, flow);
  native200Test(title + ' 原生 200%', flow);
}

async function proofVisit({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(90_000);
  const [id, revision, accountId, personId, assignment, other, proofId, proofRevision] =
    Array.from({ length: 8 }, () => randomUUID());
  const day = '2025-07-23', query = personId;
  const base = { action: 'create', from: '2025-07-01', recordedAt: '2025-07-05T16:00:00Z', capabilities: {} };
  const row = { ...base, id, revision, kind: 'enrollment', enrollment: {
    accountId, personId, assignmentId: assignment, kind: 'pension', declaredCents: 1000000, incomeYear: 2024,
  } };
  const original = { ...base, kind: 'proof', id: proofId, revision: proofRevision, proof: {
    enrollmentId: id, enrollmentVersion: revision, eventId: '已核事件', lineId: '原行', businessDay: day, amountCents: 80000,
  } };
  let canRead = true;
  const requests: string[] = [];
  await page.context().route('**/api/v1/contribution/**', async route => {
    const url = new URL(route.request().url()), q = url.searchParams;
    const path = url.pathname.slice('/api/v1/contribution/'.length);
    const n = Number(q.get('page'));
    if (path === 'workspace') return route.fulfill({ json: { capabilities: { 'contribution.read': { allowed: canRead } } } });
    if (path === 'enrollments') {
      if (q.get('history') === 'true') {
        expect([q.get('q'), q.get('businessAt')]).toEqual([query, day]);
        requests.push('history-' + n);
      }
      if (n === 2) {
        expect([q.get('q'), q.get('businessAt'), q.get('history')]).toEqual([query, day, 'true']);
        requests.push(path);
      }
      return route.fulfill({ json: { page: n, hasMore: n === 1, items: n === 2 ? [row] : [] } });
    }
    if (path === 'enrollments/' + id && q.get('revision') === revision) return route.fulfill({ json: row });
    if (path === 'proofs') {
      expect([q.get('accountId'), q.get('personId'), q.get('businessAt'), q.get('history')])
        .toEqual([accountId, personId, day, 'true']);
      requests.push(path);
      return route.fulfill({ json: { page: n, hasMore: false, items: [
        original, { ...original, id: other, proof: { ...original.proof, enrollmentVersion: other, eventId: '其他登记事件' } },
      ] } });
    }
    if (path === 'proofs/' + proofId && q.get('revision') === proofRevision) return route.fulfill({ json: original });
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/contribution/enrollments');
  await page.getByLabel(/^查询日期/).fill(day);
  await page.getByLabel('查找记录').fill(query);
  await button(page, '查询').press('Enter');
  await expect(page.getByText('当前查询条件为「' + query + '」')).toBeVisible();
  await button(page, '查看历史').press('Enter');
  await expect(button(page, '返回当前资料')).toBeVisible();
  await button(page, '下一页').press('Enter');
  const linkRow = page.getByRole('link', { name: new RegExp(personId) });
  const proof = link(page, '参缴证明'), back = button(page, '返回参保与缴存登记');
  async function openRegistration() {
    await linkRow.press('Enter');
    // The list has a link with the same name, without the selected original.
    await expect(link(page, '返回列表')).toBeVisible();
    await expect(proof).toHaveAttribute('href', new RegExp('enrollment=' + id + '&enrollmentVersion=' + revision));
  }
  await openRegistration();
  const match = page.getByRole('link', { name: /已核事件/ });
  const opened = page.context().waitForEvent('page');
  await proof.click({ modifiers: ['ControlOrMeta'] });
  const tab = await opened;
  try {
    await expect(tab.getByRole('link', { name: /已核事件/ })).toBeVisible();
    await expect(tab.getByText(/其他登记事件/)).toHaveCount(0);
    await expect(button(tab, '返回参保与缴存登记')).toHaveCount(0);
    expect(new URL(tab.url()).searchParams.get('enrollmentVersion')).toBe(revision);
  } finally { await tab.close(); }
  await page.bringToFront();
  await expect(proof).toBeVisible();
  await proof.press('Enter');
  await expect(match).toBeVisible();
  await expect(page.getByText(/其他登记事件/)).toHaveCount(0);
  await page.goBack();
  await expect(proof).toBeFocused();
  await page.goBack();
  await expect(linkRow).toBeFocused();
  const firstReads = requests.filter(v => v === 'history-1').length;
  await page.goBack();
  await expect(button(page, '下一页')).toBeEnabled();
  await expect(page.getByLabel('查找记录')).toHaveValue(query);
  await expect(page.getByLabel(/^查询日期/)).toHaveValue(day);
  expect(requests.filter(v => v === 'history-1').length).toBeGreaterThan(firstReads);
  expect(decodeURIComponent(page.url())).not.toContain(query);
  await page.goForward();
  await expect(linkRow).toBeFocused();
  await captureSimulation(page, info, '参缴登记连续后退与前进');
  await openRegistration();
  await proof.press('Enter');
  await match.press('Enter');
  await expect(page.getByText('800.00元', { exact: true })).toBeVisible();
  await back.press('Enter');
  await expect(proof).toBeFocused();
  await link(page, '返回列表').press('Enter');
  await expect(linkRow).toBeFocused();
  await expect(page.getByLabel('查找记录')).toHaveValue(query);
  expect(decodeURIComponent(page.url())).not.toContain(query);
  expect(requests.filter(s => s === 'enrollments').length).toBeGreaterThanOrEqual(2);
  await openRegistration();
  await proof.press('Enter');
  await expect(match).toBeVisible();
  canRead = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(match).toHaveCount(0);
  await expect(page.getByRole('alert').filter({ hasText: /当前不可查看|重新进入/ }).first()).toBeVisible();
  await expect(page.getByText(new RegExp(revision))).toHaveCount(0);
}

async function savedProof({ page }: { page: Page }) {
  const [accountId, personId, id, revision, proof, version, authorityId] = Array.from({ length: 7 }, () => randomUUID());
  const yes = { allowed: true }, day = '2025-03-01';
  const reads: string[] = [];
  let writes = 0;
  const saved = { id: proof, revision: version, kind: 'proof', action: 'create', from: day,
    recordedAt: '2025-03-01T01:02:03Z', capabilities: {}, proof: {
      enrollmentId: id, enrollmentVersion: revision, origin: '账单', eventId: 'EV01', lineId: 'L1',
      status: 'paid', businessDay: day, amountCents: 12300,
    } };
  await page.route('**/api/v1/contribution/**', async route => {
    const r = route.request(), url = new URL(r.url()), q = url.searchParams;
    const path = url.pathname.slice('/api/v1/contribution/'.length);
    if (path === 'workspace') return route.fulfill({ json: { capabilities: {
      'contribution.read': yes, 'contribution.enroll': yes,
    } } });
    if (path === 'choices') {
      const kind = q.get('purpose');
      const items = kind === 'account' ? [{ kind, id: accountId, label: '缴费账户', revision, authorityId }] :
        kind === 'person' ? [{ kind, id: personId, label: '缴费人' }] :
        kind === 'enrollment' ? [{ kind, id, label: 'pension', revision, accountId, personId, capabilities: { create: yes } }] : [];
      return route.fulfill({ json: { page: 1, items, hasMore: false } });
    }
    if (path === 'enrollments/' + id && q.get('revision') === revision) {
      reads.push('登记 ' + q.get('passive'));
      return route.fulfill({ json: { id, revision, kind: 'enrollment', enrollment: { accountId, personId } } });
    }
    if (path === 'proofs' && r.method() === 'GET')
      return route.fulfill({ json: { page: 1, items: [], hasMore: false } });
    if (path === 'proofs' && r.method() === 'POST') {
      writes++;
      expect(r.postDataJSON()).toMatchObject({ action: 'create', proof: { enrollmentId: id, enrollmentVersion: revision } });
      return route.fulfill({ json: saved });
    }
    if (path === 'proofs/' + proof && q.get('revision') === version) {
      reads.push('证明 ' + q.get('passive'));
      return route.fulfill({ json: saved });
    }
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/contribution/proofs?enrollment=' + id + '&enrollmentVersion=' + revision);
  await button(page, '新建参缴证明').press('Enter');
  await page.getByLabel(/^生效日/).fill(day);
  await button(page, '缴费账户').press('Enter');
  await button(page, '缴费人').press('Enter');
  await button(page, '养老保险 · ' + id).press('Enter');
  await page.getByLabel(/^证明来源/).fill('账单');
  await page.getByLabel(/^原事件号/).fill('EV01');
  await page.getByLabel(/^原行号/).fill('L1');
  await page.getByLabel(/^来源版本/).fill('V1');
  await page.getByRole('combobox', { name: /^缴费状态/ }).click();
  await page.getByRole('option', { name: '已缴', exact: true }).click();
  await page.getByLabel(/^业务日/).fill(day);
  await page.getByLabel(/^实际缴费/).fill('123');
  await button(page, '保存').press('Enter');
  await expect(page.getByText('123.00元', { exact: true })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('enrollmentVersion')).toBe(revision);
  expect(writes).toBe(1);
  expect(reads).toEqual(['登记 null', '登记 true', '证明 true']);
}
const savedProofTitle = '040 模拟保存参缴证明后按原登记自动定位，不重复记活';
test(savedProofTitle, savedProof);
native200Test(savedProofTitle + ' 原生 200%', savedProof);

const proofVisitTitle = '040 模拟参缴登记历史第二页按原修订查看证明、两种返回与撤权';
test(proofVisitTitle, proofVisit);
native200Test(proofVisitTitle + ' 原生 200%', proofVisit);

async function openingReplacement({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(90_000);
  const [payerId, personId, first, second, d1, d2, b1, job] = Array.from({ length: 8 }, () => randomUUID());
  const yes = { allowed: true };
  let failed = false, revised = false, withdrawn = false, writes = 0;
  await page.route('**/api/v1/payroll/**', async route => {
    const r = route.request(), url = new URL(r.url()), path = url.pathname.slice('/api/v1/payroll/'.length);
    if (r.method() !== 'GET') { writes++; return route.abort(); }
    if (path === 'workspace') return route.fulfill({ json: { capabilities: {
      'payroll.read': yes, 'payroll.accumulator.read': yes, 'payroll.accumulator.opening': yes,
    } } });
    if (path === 'choices') {
      const kind = url.searchParams.get('purpose')!;
      if (kind === 'definition' && failed) return route.fulfill({ status: 503, json: {} });
      if (kind === 'assignment' && withdrawn) return route.fulfill({ status: 403, json: {} });
      const items = kind === 'payer' ? [{ kind, id: payerId, label: '责任甲' }] : kind === 'person' ?
        [{ kind, id: personId, payerId, label: '甲员工', capabilities: { opening: yes } }] : kind === 'definition' ?
        [{ kind, id: first, payerId, label: revised ? '更正指标' : '旧指标', revision: revised ? d2 : d1 },
          { kind, id: second, payerId, label: '保留指标', revision: b1 }] : kind === 'assignment' ?
        [{ kind, id: job, personId, payerId, label: '任职甲', capabilities: { opening: yes } }] : [];
      return route.fulfill({ json: { page: 1, hasMore: false, items } });
    }
    if (path === 'opening-balances') return route.fulfill({ json: { page: 1, hasMore: false, items: [] } });
    return route.fallback();
  });
  await signIn(page);
  await page.goto('/payroll/balances');
  await page.getByLabel(/^业务日期/).fill('2025-08-23');
  await button(page, '责任甲').click();
  await button(page, '甲员工').click();
  await button(page, '登记工资期初').click();
  const source = page.getByLabel(/^外部业务批号/), amount = page.getByLabel(/^期初金额（元）/);
  await source.fill('OPEN-2');
  await button(page, '旧指标').click();
  await expect(button(page, '更换指标')).toHaveCount(1);
  await button(page, '添加期初行').click();
  await button(page, '保留指标').click();
  await expect(button(page, '更换指标')).toHaveCount(2);
  await button(page, '任职甲 · ' + job).nth(1).click();
  await expect(button(page, '清除任职')).toBeVisible();
  await amount.first().fill('11');
  await amount.last().fill('22');
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
  failed = true;
  await refresh();
  await expect(button(page, '重新核对')).toBeVisible();
  await expect(page.getByRole('button', { name: /^重新选择第/ })).toHaveCount(0);
  failed = false;
  await button(page, '重新核对').press('Enter');
  await expect(amount.first()).toHaveValue('11');
  revised = true;
  await refresh();
  const replace = button(page, '重新选择第 1 行指标');
  await expect(replace).toBeVisible();
  await expect(button(page, '保存期初')).toHaveCount(0);
  await replace.press('Enter');
  await button(page, '更正指标').press('Enter');
  await expect(page.getByText(new RegExp(d2))).toBeVisible();
  withdrawn = true;
  await refresh();
  await button(page, '重新选择第 2 行任职').press('Enter');
  await expect(page.getByText(new RegExp(b1))).toBeVisible();
  await expect(page.getByText(new RegExp(d2))).toBeVisible();
  await expect(page.getByText(new RegExp(d1 + '|' + job))).toHaveCount(0);
  await expect(source).toHaveValue('OPEN-2');
  await expect(amount.first()).toHaveValue('11');
  await expect(amount.last()).toHaveValue('22');
  await amount.last().focus();
  await captureSimulation(page, info, '期初逐行重选');
  await button(page, '取消编辑').press('Enter');
  await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(amount.first()).toHaveValue('11');
  expect(writes).toBe(0);
}

const replacementTitle = '040 模拟工资期初多行换版、单撤任职、临时故障和草稿保留';
test(replacementTitle, openingReplacement);
native200Test(replacementTitle + ' 原生 200%', openingReplacement);

// Only the page contract is simulated. No existing assessment is a source
// for a new submission, even when two results have the same proposal version.
async function continuedAssessment({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(120_000);
  const [assignmentId, personId, accountId, ledgerId, openingRevision, proposalId, proposalRevision] =
    Array.from({ length: 7 }, () => randomUUID());
  const yes = { allowed: true }, due = '2025-08-03';
  const results = Array.from({ length: 2 }, () => ({
    assignmentId, proposalId: randomUUID(), proposalRevision: randomUUID(), revision: randomUUID(),
    memberId: randomUUID(), ledgerVersion: 9, taxCents: 5100, monthTaxCents: 6500,
  }));
  const writes: { key: string; body: unknown }[] = [];
  let withdrawn = '';
  let evaluate = true, sealed = false, pending = false;
  await page.route('**/api/v1/tax/**', async route => {
    const r = route.request(), url = new URL(r.url()), q = url.searchParams;
    const path = url.pathname.slice('/api/v1/tax/'.length);
    const missing = () => route.fulfill({ status: 404, json: { message: '原件不可用' } });
    if (path === 'workspace') return route.fulfill({ json: {
      capabilities: { 'tax.read': yes, 'tax.evaluate': { allowed: evaluate } },
    } });
    if (path === 'choices') {
      const kind = q.get('purpose');
      if ((kind === 'assessment' || kind === 'proposal') && q.get('assignmentId') !== assignmentId) return missing();
      if (kind === 'proposal' && (q.get('businessAt') !== due ||
          q.get('accountId') !== accountId || q.get('personId') !== personId)) return missing();
      if (withdrawn === 'mixed' && kind === 'person')
        return route.fulfill({ status: 503, json: { message: '人员暂不可核实' } });
      const revoked = withdrawn === kind || (withdrawn === 'mixed' && kind === 'ledger');
      const base = { kind, personId, accountId, capabilities: { evaluate: { allowed: !revoked } } };
      const items = kind === 'assessment' ? results.map((row, i) => ({
        ...base, assignmentId, id: row.revision, revision: row.revision, sourceVersion: row.proposalRevision, label: '已评估' + (i + 1),
      })) : kind === 'withholding' ? [{ kind, id: accountId, label: '扣缴范围甲' }] :
        kind === 'person' ? [{ ...base, id: personId, label: '人员甲' }] :
        kind === 'ledger' ? [{ ...base, id: ledgerId, revision: openingRevision, label: '年度账甲' }] :
        kind === 'proposal' && !sealed ? [{ ...base, assignmentId, id: proposalId, revision: proposalRevision, label: due }] : [];
      return route.fulfill({ json: { page: 1, hasMore: false, items } });
    }
    if (path === 'ledgers/' + ledgerId) return route.fulfill({
      json: { id: ledgerId, personId, scopeId: accountId, year: '2025', openingRevision, throughSequence: 9 },
    });
    if (path.startsWith('command-receipts/') && r.method() === 'GET') {
      const index = writes.findIndex(w => path === 'command-receipts/' + w.key);
      const result = results[index + 2];
      if (!evaluate || index < 0 || !result) return missing();
      return route.fulfill({ json: {
        requestId: writes[index].key, action: 'evaluate', month: '2025-07', assignmentId,
        original: { kind: 'assessment', id: result.revision, revision: result.revision },
      } });
    }
    if (url.pathname !== oldTaxPath(assignmentId) || q.get('month') !== '2025-07') return missing();
    if (r.method() === 'POST') {
      writes.push({ key: r.headers()['idempotency-key'], body: r.postDataJSON() });
      if (sealed || pending || !evaluate || q.has('revision')) return missing();
      const result = { ...results[0], proposalId, proposalRevision, revision: randomUUID(), memberId: randomUUID() };
      results.push(result);
      return route.fulfill({ json: result });
    }
    if (!q.has('revision')) return route.fulfill({ status: 409, json: {
      code: pending ? 'M11_PENDING' : 'M11_ASSESSMENT_SELECTION',
      message: pending ? '扣缴原件待核' : '请按原件选择评估记录',
    } });
    const regular = results.find(row => row.revision === q.get('revision'));
    return regular ? route.fulfill({ json: { record: null, regular } }) : missing();
  });
  await signIn(page);
  const current = '/payroll/settlement?task=tax&month=2025-07&assignment=' + assignmentId;
  await page.goto(current);
  const start = button(page, '按拟发清单评估');
  const selectSource = async () => {
    await start.press('Enter');
    await expect(page.locator('#settlement-read-error')).toHaveCount(0);
    await expect(page.getByLabel(/^拟发日/)).toHaveValue('');
    await page.getByLabel(/^拟发日/).fill(due);
    for (const name of ['扣缴范围甲', '人员甲', '年度账甲']) await button(page, name).press('Enter');
  };
  await expect(page.getByText('请按拟发修订选择本月的评估原版。')).toBeVisible();
  await expect(page.getByRole('link', { name: /^已评估/ })).toHaveCount(2);
  await selectSource();
  await button(page, due + ' · ' + proposalId).press('Enter');
  await expect(button(page, '评估个税')).toBeVisible();
  evaluate = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByRole('link', { name: /^已评估/ })).toHaveCount(2);
  await expect(start).toHaveCount(0);
  await expect(page.getByLabel(/^拟发日/)).toHaveCount(0);
  evaluate = true;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(start).toBeVisible();
  await expect(button(page, '评估个税')).toHaveCount(0);
  // Another person still grants workspace access. Neither the revoked
  // choice nor its dependants may be reused when access returns.
  await selectSource();
  for (const kind of ['ledger', 'proposal', 'mixed']) {
    await button(page, due + ' · ' + proposalId).press('Enter');
    await expect(button(page, '评估个税')).toBeVisible();
    withdrawn = kind;
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(page.locator('#settlement-read-error')).toContainText('请重新选择扣缴范围和累计账');
    await expect(page.getByText(openingRevision, { exact: true })).toHaveCount(0);
    withdrawn = '';
    await page.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(button(page, '扣缴范围甲')).toBeVisible();
    await expect(button(page, '评估个税')).toHaveCount(0);
    await expect(page.getByLabel(/^拟发日/)).toHaveValue(due);
    for (const name of ['扣缴范围甲', '人员甲', '年度账甲']) await button(page, name).press('Enter');
  }
  for (const i of [2, 3]) {
    if (i === 3) await selectSource();
    await button(page, due + ' · ' + proposalId).press('Enter');
    await expect(page.getByText(openingRevision, { exact: true })).toBeVisible();
    expect(writes).toHaveLength(i - 2);
    await button(page, '评估个税').press('Enter');
    await expect(button(page, '返回当前办理')).toBeVisible();
    expect(writes[i - 2].key).toBeTruthy();
    expect(writes[i - 2].body).toEqual({ proposalId, proposalRevision, ledgerId, openingRevision, expectedVersion: 9 });
    await expect(page.getByText(results[i].revision, { exact: true })).toBeVisible();
    await button(page, '返回当前办理').press('Enter');
  }
  expect(writes[0].key).not.toEqual(writes[1].key);
  expect(results[2].revision).not.toEqual(results[3].revision);
  evaluate = false;
  await page.reload();
  for (const i of [3, 2]) {
    const source = page.getByRole('link', { name: new RegExp('^已评估' + (i + 1)) });
    await expect(source).toBeVisible();
    await expect(start).toHaveCount(0);
    await source.press('Enter');
    await expect(page.getByText(results[i].revision, { exact: true })).toBeVisible();
    await expect(start).toHaveCount(0);
    await page.goBack();
    await expect(source).toBeFocused();
  }
  await captureSimulation(page, info, '同清单独立评估修订');
  evaluate = true;
  pending = true;
  await page.reload();
  await expect(page.getByRole('link', { name: /^已评估/ })).toHaveCount(4);
  await expect(page.locator('#settlement-read-error')).toContainText('扣缴原件待核');
  await expect(page.getByText('请按拟发修订选择本月的评估原版。')).toHaveCount(0);
  await expect(start).toHaveCount(0);
  pending = false;
  sealed = true;
  await page.reload();
  await selectSource();
  await expect(page.getByRole('group', { name: '拟发清单查询结果' })).toContainText('没有可选记录');
  await expect(button(page, '评估个税')).toHaveCount(0);
  expect(writes).toHaveLength(2);
}
const continuedTitle = '040 模拟两份后新选拟发、同版重评和独立原件';
test(continuedTitle, continuedAssessment);
native200Test(continuedTitle + ' 原生 200%', continuedAssessment);

// The legacy GET is an independent read. Only the server can attest that
// the person's two assignments and the historical record belong together.
async function legacyBearer({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(240_000);
  const name = '旧件任职' + randomUUID().slice(0, 8);
  const { sample, month } = await prepareLegacyAssessments(page, name);
  const { assignment: origin, id: personId, employerId: authorityId } = sample;
  const bearer = randomUUID();
  const versions = { tax: randomUUID(), contribution: randomUUID() };
  const writes: string[] = [];
  let access: 'denied' | 'setup' | 'failed' = 'denied';
  let state: 'original' | 'empty' | 'inconsistent' | 'unavailable' = 'original';
  await page.route(/\/api\/v1\/(tax|contribution)\//, async route => {
    const r = route.request(), url = new URL(r.url()), q = url.searchParams;
    const domain = url.pathname.startsWith('/api/v1/tax/') ? 'tax' : 'contribution';
    const tax = domain === 'tax', revision = versions[domain];
    if (r.method() !== 'GET') {
      writes.push(url.pathname);
      return route.abort('failed');
    }
    const fail = (status: number, code: string) => route.fulfill({ status, json: { code, message: '暂时无法读取' } });
    if (url.pathname.endsWith('/workspace')) {
      if (access === 'failed') return fail(503, 'UNAVAILABLE');
      if (access === 'denied') return tax ? fail(403, 'M11_ACCESS') : fail(404, 'CONTRIBUTION_UNAVAILABLE');
      return route.fulfill({ json: { capabilities: {
        [domain + '.setup.read']: { allowed: true }, [domain + '.read']: { allowed: false },
      } } });
    }
    const match = url.pathname.match(/\/assignments\/([^/]+)\/assessment$/);
    if (!match || (match[1] !== origin && match[1] !== bearer) || q.get('month') !== month ||
        (q.has('revision') && q.get('revision') !== revision)) return fail(404, 'STATUTORY_ORIGINAL');
    if (state === 'unavailable') return fail(404, 'STATUTORY_ORIGINAL');
    if (state === 'inconsistent') return fail(503, 'STATUTORY_VERIFICATION');
    // Simulate a bad 200 as well, so the original scope is checked in the client.
    return route.fulfill({ json: { record: state === 'empty' ? null : {
      assignmentId: bearer, personId, revision, month, authorityId, authorityRevisions: [authorityId],
      basisKind: 'SYNTHETIC', region: '上海', evidence: '旧人月原件', recordedAt: '2025-07-25T01:00:00Z',
      operator: '合成经办', amountCents: 12345, ...(tax ? { grossCents: 800000 } : { employerCents: 24690 }),
    } } });
  });
  const amount = page.getByText('123.45 元', { exact: true });
  const actual = page.getByText(bearer, { exact: true });
  const error = page.locator('#settlement-read-error');
  const readOnly = async () => {
    await expect(actual).toBeVisible();
    await expect(amount).toBeVisible();
    await expect(error).toHaveCount(0);
    await expect(page.locator('#assessment-editor')).toHaveCount(0);
  };
  const unavailable = async () => {
    await expect(error).toBeVisible();
    await expect(actual).toHaveCount(0);
    await expect(amount).toHaveCount(0);
    await expect(page.getByText('本期尚无确认依据。', { exact: true })).toHaveCount(0);
    await expect(page.locator('#assessment-editor')).toHaveCount(0);
  };
  for (const task of ['tax', 'contribution'] as const) {
    state = 'original';
    access = 'denied';
    await page.goto('/');
    await deskRow(page, name, origin, month);
    const row = new URL(page.url());
    const period = row.searchParams.get('period')!;
    const address = (assignment: string, revision?: string) => '/payroll/settlement?' +
      new URLSearchParams({ task, assignment, month, period, ...(revision ? { revision } : {}) });
    const checkRead = async (open: () => Promise<unknown>, assignment: string, revision?: string, status = 200) => {
      const response = page.waitForResponse(r => {
        const url = new URL(r.url());
        return r.request().method() === 'GET' && url.pathname === '/api/v1/' + task + '/assignments/' + assignment + '/assessment' &&
          url.searchParams.get('month') === month && url.searchParams.get('revision') === (revision ?? null);
      });
      const [result] = await Promise.all([response, open()]);
      expect(result.status()).toBe(status);
      expect(await result.finished()).toBeNull();
    };
    const control = link(page, '工资封存与更正');
    await control.press('Enter');
    const source = link(page, task === 'tax' ? '税务评估' : '参缴义务');
    await checkRead(() => source.press('Enter'), origin);
    await readOnly();
    await expect(page.getByText(task === 'tax' ? '税区' : '参缴地', { exact: true })).toBeVisible();
    if (task === 'tax') await captureSimulation(page, info, '旧件实际承担任职');
    await button(page, '返回工资封存与更正').press('Enter');
    await expect(source).toBeFocused();
    await button(page, '返回工资工作台').press('Enter');
    await expect(control).toBeFocused();
    await expect(page).toHaveURL(row.href);
    await button(page, '返回工资工作台').press('Enter');
    await expect(page.locator('a[data-object-link][href*="' + origin + '"]')).toBeFocused();
    await expect(page.getByLabel('姓名或人员编号')).toHaveValue(name);
    for (const key of ['ref', 'period', 'primary', 'sort', 'page', 'pageSize'])
      expect(new URL(page.url()).searchParams.get(key)).toBe(row.searchParams.get(key));
    await checkRead(() => page.goto(address(origin, versions[task])), origin, versions[task]);
    await unavailable();
    await checkRead(() => page.goto(address(bearer, versions[task])), bearer, versions[task]);
    await readOnly();
    access = 'setup';
    await checkRead(() => page.goto(address(origin)), origin);
    await readOnly();
    for (const next of ['empty', 'inconsistent', 'unavailable'] as const) {
      state = next;
      await checkRead(() => page.reload(), origin, undefined, next === 'empty' ? 200 : next === 'inconsistent' ? 503 : 404);
      await unavailable();
    }
    state = 'original';
    access = 'failed';
    await checkRead(() => page.reload(), origin);
    await unavailable();
  }
  expect(writes).toEqual([]);
}
const legacyTitle = '040 模拟旧税和参缴旧件跨岗只读、原岗返回与指定错岗拒绝';
test(legacyTitle, legacyBearer);
native200Test(legacyTitle + ' 原生 200%', legacyBearer);

// Only the local pending references and the two business APIs are simulated.
// A real session owns the references. No command is sent for these cases.
async function pendingAssessments({ page }: { page: Page }, info: TestInfo) {
  info.setTimeout(130_000);
  await signIn(page);
  const { instanceId, subjectId } = (await request(page, 'GET', '/api/v1/session')).body;
  const yes = { allowed: true };
  for (const domain of ['tax', 'contribution'] as const) {
    const tax = domain === 'tax';
    const action = tax ? 'evaluate' : 'determine';
    const path = tax ? '/tax/assessments' : '/contribution/obligations';
    const key = JSON.stringify(['regular-pay', domain, 'assessment', action, instanceId, subjectId]);
    const [assignment, other, revision, personId, proposalId, proposalRevision, memberId] =
      Array.from({ length: 7 }, () => randomUUID());
    const month = '2025-08';
    const reads: string[] = [], bodies: string[] = [], writes: string[] = [];
    let mode = '';
    await page.route('**/api/v1/' + domain + '/**', async route => {
      const req = route.request(), url = new URL(req.url()), p = url.pathname.slice(('/api/v1/' + domain + '/').length);
      if (req.method() !== 'GET') {
        writes.push(req.method());
        return route.abort();
      }
      if (p === 'workspace') return route.fulfill({ json: { capabilities: { [domain + '.read']: yes } } });
      if (p.startsWith('command-receipts/')) {
        const requestId = p.split('/')[1];
        reads.push(requestId);
        if (['403', '404', '503'].includes(mode)) return route.fulfill({ status: Number(mode), json: { message: '暂不能核对' } });
        return route.fulfill({ json: {
          requestId, action, month: mode === 'period' ? '2025-09' : month,
          ...(tax && { assignmentId: assignment }),
          original: { kind: 'assessment', id: tax ? revision : assignment, revision },
        } });
      }
      if (p === 'assignments/' + other + '/assessment') return route.fulfill({ json: { record: null } });
      if (p === 'assignments/' + assignment + '/assessment') {
        expect(url.searchParams.getAll('passive')).toEqual(['true']);
        expect(url.searchParams.get('month')).toBe(month);
        bodies.push(url.searchParams.get('revision')!);
        return route.fulfill({ json: { record: null, regular: tax ?
          { assignmentId: assignment, revision, proposalId, proposalRevision, memberId, ledgerVersion: 1, taxCents: 127, monthTaxCents: 127 } :
          { personId, revision, month, items: [], capabilities: {} } } });
      }
      return route.fulfill({ status: 404, json: { message: '当前不可查看' } });
    });
    for (const count of [1, 4]) {
      mode = '';
      reads.length = bodies.length = 0;
      const pending = Array.from({ length: count }, () => ({ instanceRef: instanceId, subjectRef: subjectId, submissionId: randomUUID() }));
      pending.push({ ...pending[0], subjectRef: randomUUID(), submissionId: randomUUID() });
      await page.evaluate(({ key, pending }) => localStorage.setItem(key, JSON.stringify(pending)), { key, pending });
      await page.goto(path + '?' + new URLSearchParams({ task: domain, assignment: other, month }));
      const check = button(page, '查看保存结果');
      await expect(check).toHaveCount(count);
      expect(reads).toEqual([]);
      const selected = count - 1;
      const id = pending[selected].submissionId;
      for (const ref of pending) await expect(page.getByText(ref.submissionId, { exact: false })).toHaveCount(0);
      await check.nth(selected).press('Enter');
      const success = page.getByText('原请求已保存。', { exact: true });
      await expect(success).toBeVisible();
      await expect(page.getByText(revision, { exact: true })).toBeVisible();
      const firstReads = 1 + await developmentRemount(page);
      expect(reads).toEqual(Array(firstReads).fill(id));
      expect(bodies).toEqual(Array(firstReads).fill(revision));
      for (mode of ['period', '503', '403', '404']) {
        const before = reads.length;
        await page.evaluate(() => window.dispatchEvent(new Event('focus')));
        await expect.poll(() => reads.length).toBe(before + 1);
        await expect(page.getByText('当前无法核对原办理权限。')).toBeVisible();
        await expect(success).toHaveCount(0);
        await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
        await expect(page.getByText(id, { exact: false })).toHaveCount(0);
        expect(bodies).toEqual(Array(firstReads).fill(revision));
      }
      mode = '';
      await button(page, '重读原件').press('Enter');
      await expect(success).toBeVisible();
      await button(page, '关闭上次查回结果').press('Enter');
      await expect(check).toHaveCount(count - 1);
      const left = await page.evaluate(k => JSON.parse(localStorage.getItem(k)!), key);
      expect(left).toEqual(pending.filter(ref => ref.submissionId !== id));
      expect(reads).toEqual(Array(firstReads + 5).fill(id));
      expect(bodies).toEqual(Array(firstReads + 1).fill(revision));
      expect(writes).toEqual([]);
      console.log('查回计量', domain, count, reads.length, bodies.length, writes.length);
    }
  }
}
const pendingTitle = '040 模拟个税及参缴一笔和四笔待查、原号、错月及撤权';
test(pendingTitle, pendingAssessments);
native200Test(pendingTitle + ' 原生 200%', pendingAssessments);
