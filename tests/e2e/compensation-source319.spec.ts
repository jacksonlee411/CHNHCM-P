import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { request } from './dated-object-support';
import { namedMenu308, seed308 } from './staffing308-support';
import { postAwardFixture } from './compensation214-support';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

test.describe.configure({ timeout: 150_000 });
test.use({ actionTimeout: 12_000 });

const devPassword = 'admin1234567';

async function login(page: Page, user: string) {
  await page.goto('/', { waitUntil: 'domcontentloaded' });
  await page.getByLabel('登录名').fill(user);
  await page.getByLabel('密码').fill(devPassword);
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await expect(page.getByRole('button', { name: '退出', exact: true })).toBeVisible();
}

async function openCompensation(page: Page, title: string, path: string) {
  if (await page.evaluate(() => matchMedia('(max-width:899px)').matches)) {
    return namedMenu308(page, title, '薪酬配置', path);
  }
  await page.getByRole('button', { name: '薪酬配置', exact: true }).press('Enter');
  await page.getByRole('menuitem', { name: title, exact: true }).press('Enter');
  await expect(page).toHaveURL(url => url.pathname === path);
  await expect(page.getByRole('heading', { name: title, level: 1 })).toBeVisible();
}

for (const zoom of [1, 2]) {
  test(`319 经办人从菜单查看指定计划和薪标 ${zoom * 100}%`, async ({ page: admin }) => {
    await login(admin, 'admin');
    const { instanceId } = (await request(admin, 'GET', '/api/v1/session')).body;
    const tag = randomUUID().slice(0, 8);
    const user = 'm09-source-' + tag;
    async function command(operation: string, data: object) {
      const result = await request(admin, 'POST', '/api/v1/access/commands', {
        instanceId, requestId: randomUUID(), operation, ...data,
      });
      expect(result.status, result.body.message).toBe(200);
      return result.body.target as string;
    }
    const subject = await command('account.create', { login: user, owner: instanceId, password: devPassword });
    const day = '2028-04-01';
    const grade = await seed308(admin, 'grade', undefined, { code: 'P5-' + tag, name: '实际五级 ' + tag, date: day });
    const rate = await postAwardFixture(admin, 'compensation/grade-rates', {
      action: 'CREATE', gradeId: grade.id, currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH',
      effectiveDate: day, changes: { form: 'RANGE', minimum: '5000', maximum: '5500', guidance: '5250' },
    });
    const code = 'PLAN-' + tag.toUpperCase();
    const name = '四月计划 ' + tag;
    const plan = await postAwardFixture(admin, 'compensation/plans', {
      action: 'CREATE', code, effectiveDate: day,
      changes: {
        name, scope: { mode: 'ENTERPRISE' },
        components: [{
          id: randomUUID(), code: 'BASIC', name: '基本工资', nature: 'BASIC', method: 'GRADE_RATE',
          currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH', precision: 2,
          rates: [{ rateId: rate.objectId, gradeId: grade.id }],
        }],
      },
    });
    let planGrant = '';
    for (const [kind, id, fields] of [
      ['compplan', plan.objectId, ['code', 'components', 'rates', 'scope']],
      ['graderate', rate.objectId, ['minimum', 'maximum']],
      ['grade', grade.id, ['name']],
    ] as const) {
      const label = kind + ' ' + tag;
      const role = await command('role.add', {
        version: { kind: 'role', effectiveOn: '1900-01-01', name: label, actions: [kind + '.read'] },
        newScope: { kind: 'scope', name: label, targetKind: kind, targetId: id },
        newFields: { kind: 'fields', name: label, readFields: fields },
      });
      const grant = await command('grant.issue', { subject, role, configId: role, source: 'duty' });
      if (kind === 'compplan') planGrant = grant;
    }

    const browser = await nativeZoomBrowser(true, 1440);
    const page = browser.page;
    page.setDefaultTimeout(12_000);
    page.setDefaultNavigationTimeout(45_000);
    try {
      await login(page, user);
      await calibrateDesktopWindow(page, 1440);
      await browser.setZoom(zoom);
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual([1440 / zoom, 900 / zoom, zoom]);
      await openCompensation(page, '薪酬计划', '/settings/compensation/plans');
      await page.getByRole('link', { name: code, exact: true }).first().click();
      await expect(page.getByText('基本工资', { exact: true }).first()).toBeVisible();
      const planURL = page.url();
      await expect(page.getByText(name, { exact: true })).toHaveCount(0);
      await expect(page.getByRole('tab', { name: '变更日志' })).toHaveCount(0);
      await expect(page.getByLabel('适用日期', { exact: true })).toHaveCount(0);
      await openCompensation(page, '职级薪酬标准', '/settings/compensation/grade-rates');
      await page.getByRole('link', { name: '查看标准', exact: true }).first().click();
      await expect(page.getByText('5,000.00', { exact: false }).first()).toBeVisible();
      await expect(page.getByText('5,500.00', { exact: false }).first()).toBeVisible();
      await expect(page.getByText('5,250.00', { exact: false })).toHaveCount(0);
      await expect(page.getByLabel('适用日期', { exact: true })).toHaveCount(0);
      await expect(page).toHaveURL(url => url.pathname.endsWith('/' + rate.objectId));
      const datedURL = new URL(page.url());
      datedURL.searchParams.set('referenceDate', day);
      const refused = page.waitForResponse(r =>
        r.url().includes('/on-date?') && r.request().method() === 'GET' && r.status() === 403);
      await page.goto(datedURL.toString(), { waitUntil: 'domcontentloaded' });
      await refused;
      await expect(page.getByRole('alert').first()).toBeVisible();
      await expect(page.getByLabel('适用日期', { exact: true })).toHaveCount(0);
      await command('grant.revoke', { subject, id: planGrant, revision: 1 });
      await page.goto(planURL, { waitUntil: 'domcontentloaded' });
      await expect(page.getByText('基本工资', { exact: true })).toHaveCount(0);
      expect((await request(page, 'GET', '/api/v1/compensation/plans/' + plan.objectId)).status).toBe(404);
    } finally {
      await browser.close();
    }
  });
}
