import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { entry, postAwardFixture, preparePay } from './compensation214-support';
import { deskRow, readySingleCalendar, seedAward } from './payroll225-support';
import { settlementOperators } from './payroll226-operators';
import { request } from './dated-object-support';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

const month = '2027-04';
const link = (page: Page, name: string) => page.getByRole('link', { name, exact: true });
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const oldTaxPath = (assignment: string) => '/api/v1/tax/assignments/' + assignment + '/assessment';

async function samplePayroll(manager: Page, tag: string) {
  const name = '工资查回' + tag;
  const sample = await preparePay(manager, { name, minimum: '2000', guidance: '8000', deferRateChange: true });
  await seedAward(manager, sample.assignment, sample.planId, month + '-01', '8000');
  await postAwardFixture(manager, 'payroll/mappings', {
    componentId: sample.componentId, purpose: 'BASE_PAY', item: 'BASIC',
    from: entry, frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  await readySingleCalendar(manager, sample, month, true);
  return { ...sample, name };
}

// This is a historical given-amount fixture, never the new assessment workflow.
async function seedLegacyTax(manager: Page, assignment: string, employer: string) {
  const purpose = 'legal-entities/' + employer + '/purposes';
  const existing = await request(manager, 'GET', '/api/v1/' + purpose);
  await postAwardFixture(manager, purpose, {
    expectedVersion: existing.body.version,
    row: { id: randomUUID(), role: 'withholding', kind: 'declaration', from: entry, basis: '历史扣缴登记' },
  });
  return postAwardFixture(manager, 'tax/assignments/' + assignment + '/assessment?month=' + month, {
    authorityId: employer, region: '历史税区', basisKind: 'SYNTHETIC', evidence: '四月历史依据',
    amount: '25.50', gross: '8000',
  });
}

async function checkReturn(page: Page, name: string, assignment: string) {
  await deskRow(page, name, assignment, month);
  const row = new URL(page.url());
  const control = link(page, '工资封存与更正');
  await control.press('Enter');
  const desk = page.url();
  const source = link(page, '税务评估');
  await expect(source).toBeVisible();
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
  await expect(page.getByText('25.50 元', { exact: true })).toBeVisible();
  await button(page, '更正税务评估').press('Enter');
  const evidence = page.getByLabel('核准依据');
  await expect(evidence).toHaveValue('四月历史依据');
  await evidence.fill('四月核对草稿');
  await returnDesk.press('Enter');
  const dialog = page.getByRole('dialog', { name: '尚有未保存修改' });
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(evidence).toHaveValue('四月核对草稿');
  await evidence.fill('四月历史依据');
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
  await expect(button(page, '更正税务评估')).toHaveCount(0);
  expect(reads.every(method => method === 'GET')).toBe(true);
}

for (const zoomed of [false, true]) {
  test('040 工资菜单查历史税区、迟到回包、原岗返回及撤读 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: manager }, info) => {
      test.setTimeout(240_000);
      await signIn(manager);
      const tag = randomUUID().slice(0, 8);
      const sample = await samplePayroll(manager, tag);
      const { assignment, name, employerId } = sample;
      const { revision } = await seedLegacyTax(manager, assignment, employerId);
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
        const other = await page.context().newPage();
        await other.bringToFront();
        await expect.poll(() => page.evaluate(() => document.hasFocus())).toBe(false);
        expect(grants.size).toBeGreaterThan(0);
        for (const id of grants.values()) {
          await postAwardFixture(manager, 'access/commands', {
            instanceId, requestId: randomUUID(), operation: 'grant.revoke', subject, id, revision: 1,
          });
        }
        const [denied] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname === oldTaxPath(assignment) && [403, 404].includes(r.status())),
          page.bringToFront(),
        ]);
        expect(await denied.text()).not.toContain(revision);
        await expect(page.locator('#settlement-read-error')).toBeVisible();
        await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
        await expect(page.getByText('25.50 元', { exact: true })).toHaveCount(0);
        await page.reload();
        await expect(page.locator('#settlement-read-error')).toBeVisible();
        await expect(page.getByText(revision, { exact: true })).toHaveCount(0);
        await info.attach('040 工资原件和撤读', { contentType: 'application/json',
          body: JSON.stringify({ viewport, assignment, revision, denied: denied.status(), period: assessment.searchParams.get('period') }) });
      } finally { await native.close(); }
    });
}
