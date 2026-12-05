import { deskRow, readySingleCalendar } from './payroll225-support';
import { request } from './dated-object-support';
import { randomUUID } from 'node:crypto';
import type { Locator } from '@playwright/test';
import { expect, test, type Page } from './fixtures';
import { entry, openPay, preparePay, postAwardFixture } from './compensation214-support';
import { signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

async function openCycles(page: Page) {
  const drawer = page.getByRole('button', { name: '打开导航', exact: true });
  // The media query changes before React finishes replacing the desktop header.
  // Wait for the control corresponding to the actual post-zoom viewport.
  const desktop = await page.evaluate(() => matchMedia('(min-width:900px)').matches);
  if (!desktop) {
    await drawer.click();
    const nav = page.locator('#navigation-drawer'),
      app = nav.getByRole('button', { name: '薪酬管理', exact: true });
    if ((await app.getAttribute('aria-expanded')) !== 'true') await app.click();
    await nav.getByRole('button', { name: '调薪与奖金周期', exact: true }).last().click();
  } else {
    await page.getByRole('button', { name: '切换应用', exact: true }).click();
    await page.getByRole('menuitem', { name: '薪酬管理', exact: true }).click();
  }
  await expect(page.getByRole('heading', { name: '调薪与奖金周期', exact: true })).toBeVisible();
}

async function enterRaiseParts(page: Page) {
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  for (const [i, reason, amount] of [
    [0, '绩效加薪', '300'],
    [1, '普调', '200'],
  ] as const) {
    await button('添加增资项').click();
    await page.getByLabel('增资原因', { exact: true }).nth(i).fill(reason);
    await page.getByLabel('月增额（元）', { exact: true }).nth(i).fill(amount);
  }
}

// Use the same monthly pay group in all three periods. The zero tax and
// contribution decisions are synthetic prerequisites for a formal settlement.
async function springPayroll(page: Page, sample: Awaited<ReturnType<typeof preparePay>>) {
  const { id: groupId } = await readySingleCalendar(page, sample, '2027-03', true);
  for (const month of ['2027-04', '2027-05'])
    await postAwardFixture(page, 'payroll/member-calendars', { groupId, month, payDate: '' });
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: sample.componentId,
    purpose: 'BASE_PAY',
    item: 'BASIC',
    from: entry,
    frequency: 'MONTH',
    factor: 1,
    expectedRevision: '',
  });
  const path = 'legal-entities/' + sample.employerId + '/purposes';
  for (const role of ['withholding', 'contribution']) {
    const view = await request(page, 'GET', '/api/v1/' + path);
    await postAwardFixture(page, path, {
      expectedVersion: view.body.version,
      row: { id: randomUUID(), role, kind: 'declaration', from: entry, basis: '合成春季调薪计发' },
    });
  }
  for (const month of ['2027-03', '2027-04', '2027-05']) {
    for (const kind of ['tax', 'contribution']) {
      await postAwardFixture(
        page,
        kind + '/assignments/' + sample.assignment + '/assessment?month=' + month,
        {
          authorityId: sample.employerId,
          region: '合成地区',
          basisKind: 'SYNTHETIC',
          evidence: '合成春季调薪零税费',
          amount: '0',
          ...(kind === 'tax' ? { gross: month === '2027-03' ? '10000' : '10500' } : { employerAmount: '0' }),
        },
      );
    }
  }
}
async function openAwardOriginal(page: Page, link: Locator, heading: string) {
  const href = await link.getAttribute('href');
  expect(href).toBeTruthy();
  const params = new URL(href!, page.url()).searchParams;
  const awardId = params.get('award'), revision = params.get('awardRevision');
  expect(awardId).toBeTruthy();
  expect(revision).toBeTruthy();
  const [original] = await Promise.all([
    page.waitForResponse((response) =>
      response.request().method() === 'GET' &&
      new URL(response.url()).pathname === '/api/v1/compensation/awards/' + awardId + '/revisions/' + revision,
      { timeout: 30_000 },
    ),
    link.press('Enter'),
  ]);
  expect(original.status()).toBe(200);
  expect(await original.json()).toMatchObject({ awardId, revision });
  await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible({ timeout: 30_000 });
  return href!;
}

async function sealMonth(
  page: Page,
  sample: Awaited<ReturnType<typeof preparePay>>,
  month: string,
  amount: number,
) {
  await deskRow(page, sample.name, sample.assignment, month);
  await page.getByRole('link', { name: '工资封存与更正', exact: true }).press('Enter');
  await page.getByRole('button', { name: '准备正式封存', exact: true }).press('Enter');
  const [result] = await Promise.all([
    page.waitForResponse(
      (r) => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/settlement/confirm'),
    ),
    page.getByRole('button', { name: '确认封存', exact: true }).press('Enter'),
  ]);
  expect(result.status()).toBe(200);
  const value = await result.json();
  expect(value.grossCents).toBe(amount * 100);
  await expect(page.getByText(value.id, { exact: true })).toBeVisible({ timeout: 30000 });
  const link = page.getByRole('link', { name: '查看基本工资核定原件', exact: true });
  await expect(link).toHaveCount(1);
  const href = await openAwardOriginal(page, link, month === '2027-03' ? '首次定薪原件' : '调薪原件');
  await page.getByRole('button', { name: '返回工资封存与更正', exact: true }).press('Enter');
  await expect(link).toBeFocused();
  return { href, id: value.id as string, periodId: value.periodId as string, url: page.url() };
}
async function createWorkbook(page: Page, sample: { name: string; assignment: string }, annual: boolean) {
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  await page.getByRole('link', { name: '建立调薪周期', exact: true }).press('Enter');
  const title = (annual ? '年化调薪 ' : '春季调薪 ') + randomUUID().slice(0, 8),
    ref = '调薪拨付 ' + randomUUID().slice(0, 8);
  for (const [label, value] of Object.entries({
    周期名称: title,
    财年起日: '2027-01-01',
    财年末日: '2027-12-31',
    调薪生效日: '2027-04-01',
    分配开放日: '1900-01-01',
    分配截止日: '9999-12-31',
    拨付原号: ref,
    '拨付额度（元）': '5000',
  })) {
    await page.getByLabel(label, { exact: true }).fill(value);
  }
  if (annual) {
    await page.getByLabel('预算口径', { exact: true }).click();
    await page.getByRole('option', { name: '年化增资', exact: true }).click();
  }
  await page.getByLabel('姓名或人员编号').fill(sample.name);
  await button('查询任职').press('Enter');
  const candidate = page
    .getByRole('checkbox', { name: new RegExp(sample.name) })
    .and(page.locator('input[value="' + sample.assignment + '"]'));
  await candidate.check();
  await button('保存并冻结名单').press('Enter');
  await expect(page.getByRole('heading', { name: title })).toBeVisible({ timeout: 30000 });
  await expect(page.getByText('原基本月薪 10,000.00 元', { exact: true })).toBeVisible();
  return { title, ref };
}

for (const zoomed of [false, true]) {
  test('222 春季调薪工作表与取消草稿 ' + (zoomed ? '原生200%' : '桌面'), async ({ page: initial }) => {
    test.setTimeout(420000);
    const zoom = zoomed
      ? await test.step('启动有界面的原生缩放窗口', () => nativeZoomBrowser(true))
      : undefined;
    const page = zoom?.page ?? initial;
    page.setDefaultTimeout(30_000);
    page.setDefaultNavigationTimeout(30_000);
    try {
      if (!zoom) await page.setViewportSize({ width: 1440, height: 900 });
      await signIn(page);
      const sample = await preparePay(page, { name: '沈妍', deferRateChange: true });
      await openPay(page, sample);
      const button = (name: string) => page.getByRole('button', { name, exact: true });
      await button('首次定薪').click();
      await page.getByLabel('生效日期').fill(entry);
      await page.getByRole('combobox', { name: '薪酬计划' }).click();
      await page.getByRole('option', { name: new RegExp(sample.monthlyCode) }).click();
      await page.getByLabel('个人基本工资（元/月）').fill('10000');
      await button('保存').click();
      await expect(page.getByText('已保存', { exact: true })).toBeVisible();
      const theme = await page.locator('.app-header').evaluate((e) => getComputedStyle(e).backgroundColor);
      let march: Awaited<ReturnType<typeof sealMonth>> | undefined;
      if (zoomed) {
        await springPayroll(page, sample);
        march = await sealMonth(page, sample, '2027-03', 10000);
      }
      if (zoom) {
        await calibrateDesktopWindow(page);
        await zoom.setZoom(2);
      }
      await test.step('从当前视口的导航进入调薪周期', () => openCycles(page));
      if (!zoomed) {
        const annual = await createWorkbook(page, sample, true);
        await enterRaiseParts(page);
        const [response] = await Promise.all([
          page.waitForResponse(
            (r) =>
              r.request().method() === 'POST' &&
              new URL(r.url()).pathname.includes('/compensation/raise-cycles/'),
          ),
          button('保存预占').press('Enter'),
        ]);
        expect(response.status()).toBe(409);
        await expect(
          page.getByText('拨付 ' + annual.ref + ' 预算缺 1000.00 元', { exact: true }),
        ).toBeVisible();
        await expect(
          page.getByText('可用 5,000.00 元 · 预占 0.00 元 · 正式占用 0.00 元', { exact: true }),
        ).toBeVisible();
        await button('取消草稿').press('Enter');
        await page.getByRole('dialog').getByRole('button', { name: '放弃修改' }).press('Enter');
        await button('返回周期列表').press('Enter');
      }
      const { title, ref } = await createWorkbook(page, sample, false);
      await expect(page.locator('.app-header')).toHaveCSS('background-color', theme);
      await enterRaiseParts(page);
      await button('试算增资').press('Enter');
      await expect(page.getByText('调后月薪 10,500.00 元', { exact: true })).toBeVisible();
      await expect(page.getByText('本财年增资 4,500.00 元', { exact: true })).toBeVisible();
      await expect(page.getByText('年化增资 6,000.00 元', { exact: true })).toBeVisible();
      await button('取消草稿').press('Enter');
      await page.getByRole('dialog').getByRole('button', { name: '放弃修改' }).press('Enter');
      await expect(page.getByLabel('月增额（元）')).toHaveCount(0);
      await expect(page.getByText(ref + ' · 本财年增资 · 拨付 5,000.00 元', { exact: true })).toBeVisible();
      await button('返回周期列表').press('Enter');
      await page.getByRole('link', { name: new RegExp(title) }).press('Enter');
      await expect(page.getByText('原基本月薪 10,000.00 元', { exact: true })).toBeVisible();
      await enterRaiseParts(page);
      await button('保存预占').press('Enter');
      const balance = page.getByText('可用 500.00 元 · 预占 4,500.00 元 · 正式占用 0.00 元', { exact: true });
      await expect(balance).toBeVisible();
      await button('办理调薪').press('Enter');
      await button('返回工作表').press('Enter');
      await expect(balance).toBeVisible();
      const other = await page.context().newPage();
      try {
        await other.goto(page.url());
        await expect(other.getByText('已预占', { exact: true })).toBeVisible();
        await other.getByRole('button', { name: '办理调薪', exact: true }).press('Enter');
        await button('办理调薪').press('Enter');
        // Release both real HTTP submissions together after both windows have
        // committed their forms. A focus refresh must not turn this into two serial clicks.
        let arrived = 0,
          release!: () => void;
        const both = new Promise<void>((resolve) => {
          release = resolve;
        });
        for (const w of [page, other]) {
          await w.route('**/api/v1/compensation/raise-cycles/*', async (route) => {
            if (route.request().method() === 'POST') {
              if (++arrived === 2) release();
              await both;
            }
            await route.continue();
          });
        }
        const confirms = await Promise.all(
          [page, other].map(async (w) => {
            const [response] = await Promise.all([
              w.waitForResponse(
                (r) => r.request().method() === 'POST' && r.url().includes('/compensation/raise-cycles/'),
              ),
              w.getByRole('button', { name: '确认调薪', exact: true }).press('Enter'),
            ]);
            expect(response.status()).toBe(200);
            return response.json();
          }),
        );
        expect(confirms[0].awardId).toBe(confirms[1].awardId);
        expect(confirms[0].revision).toBe(confirms[1].revision);
        await expect(
          page.getByText('可用 500.00 元 · 预占 0.00 元 · 正式占用 4,500.00 元', { exact: true }),
        ).toBeVisible();
      } finally {
        await other.close();
      }
      const award = page.getByRole('link', { name: '查看调薪核定' });
      const awardLink = await openAwardOriginal(page, award, '调薪原件');
      await button('返回调薪工作表').press('Enter');
      await expect(page.getByText('已确认', { exact: true })).toBeVisible();
      await expect(page.getByRole('link', { name: '查看调薪核定' })).toBeFocused();
      if (march) {
        const april = await sealMonth(page, sample, '2027-04', 10500);
        const may = await sealMonth(page, sample, '2027-05', 10500);
        expect(april.href).toBe(awardLink);
        expect(may.href).toBe(awardLink);
        expect(march.href).not.toBe(awardLink);
        const { periodId } = march;
        const [statement] = await Promise.all([
          page.waitForResponse(response => {
            const url = new URL(response.url());
            return response.request().method() === 'GET' &&
              url.pathname === '/api/v1/payroll/assignments/' + sample.assignment + '/settlement' &&
              url.searchParams.get('periodId') === periodId;
          }, { timeout: 30_000 }),
          page.goto(march.url),
        ]);
        expect(statement.status()).toBe(200);
        const archived = await statement.json();
        expect(archived.month).toBe('2027-03');
        expect(archived.results).toContainEqual(expect.objectContaining({
          id: march.id, periodId, month: '2027-03', grossCents: 1_000_000,
        }));
        await expect(page.getByText(march.id, { exact: true })).toBeVisible({ timeout: 30_000 });
        await expect(page.getByRole('link', { name: '查看基本工资核定原件' })).toHaveAttribute(
          'href',
          march.href!,
        );
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (zoom) await zoom.setZoom(1);
    } catch (error) {
      if (zoom && !page.isClosed()) {
        // The native zoom page has its own browser context, separate from the fixture screenshot.
        await page
          .screenshot({
            path: test.info().outputPath('native-zoom-masked.png'),
            mask: [page.locator('.app-account-name'), page.getByLabel('登录名'), page.getByLabel('密码')],
            timeout: 5000,
          })
          .catch(() => {});
      }
      throw error;
    } finally {
      await zoom?.close();
    }
  });
}
