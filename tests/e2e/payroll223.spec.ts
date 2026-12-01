import { randomUUID } from 'node:crypto';
import { writeFileSync } from 'node:fs';
import { expect, test, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { openPersonnel } from './app-navigation';
import { grantPay, postAwardFixture, prepareTerm, entry } from './compensation214-support';
import { seed308 } from './staffing308-support';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

async function openDesk(page: Page) {
  const drawer = page.getByRole('button', { name: '打开导航', exact: true });
  if (await drawer.isVisible()) {
    await drawer.click();
    const nav = page.locator('#navigation-drawer'),
      app = nav.getByRole('button', { name: '工资', exact: true });
    if ((await app.getAttribute('aria-expanded')) !== 'true') await app.click();
    const section = nav.getByRole('button', { name: '工资核算', exact: true });
    if ((await section.getAttribute('aria-expanded')) !== 'true') await section.click();
    await nav.getByRole('button', { name: '工资工作台', exact: true }).click();
  } else {
    await page.getByRole('button', { name: '切换应用', exact: true }).click();
    await page.getByRole('menuitem', { name: '工资', exact: true }).click();
  }
  await expect(page.getByRole('heading', { name: '工资工作台', exact: true })).toBeVisible();
}
async function shellLayout(page: Page) {
  return page.evaluate(() => {
    const header = document.querySelector<HTMLElement>('.app-header')!;
    const controls = document.querySelector<HTMLElement>('.record-control')!;
    return {
      theme: getComputedStyle(header).backgroundColor,
      controlsTop: Math.round(controls.getBoundingClientRect().top),
    };
  });
}
async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label, exact: true }).click();
  await page.getByRole('option', { name: option, exact: false }).click();
}
async function fixture(page: Page, annual: boolean) {
  const name = (annual ? '试算年薪' : '试算月薪') + randomUUID().slice(0, 6);
  const grade = await seed308(page, 'grade');
  const term = await prepareTerm(page, grade.id, name);
  const who = (await request(page, 'GET', '/api/v1/session')).body;
  grantPay(who.instanceId, who.subjectId, term.assignment, [
    'read',
    'history',
    'first',
    'adjust',
    'correct',
    'withdraw',
    'use',
  ]);
  const frequency = annual ? 'YEAR' : 'MONTH',
    unit = 'PER_' + frequency;
  const rate = await postAwardFixture(page, 'compensation/grade-rates', {
    action: 'CREATE',
    gradeId: grade.id,
    currency: 'CNY',
    frequency,
    unit,
    effectiveDate: entry,
    reason: '建立标准',
    changes: annual
      ? { form: 'FIXED', amount: '100000' }
      : { form: 'RANGE', minimum: '5000', maximum: '10000', guidance: '7500' },
  });
  const basic = {
    id: randomUUID(),
    code: 'BASIC',
    name: '基本工资',
    nature: 'BASIC',
    method: 'GRADE_RATE',
    currency: 'CNY',
    frequency,
    unit,
    precision: 2,
    rates: [{ gradeId: grade.id, rateId: rate.objectId }],
  };
  await postAwardFixture(page, 'compensation/plans', {
    action: 'CREATE',
    code: 'T' + randomUUID().slice(0, 8),
    effectiveDate: entry,
    reason: '建立计划',
    changes: { name, scope: { mode: 'ENTERPRISE' }, components: [basic] },
  });
  return { ...term, who };
}
for (const annual of [false, true]) {
  test('223 ' + (annual ? '年薪原额与原生放大' : '月薪、原号查回与撤权'), async ({ page: initial }, info) => {
    test.setTimeout(180000);
    const zoom = annual ? await nativeZoomBrowser(!!process.env.CHNHCM_HEADED_ZOOM) : undefined;
    const page = zoom?.page ?? initial;
    try {
      await signIn(page);
      const term = await fixture(page, annual);
      await openPersonnel(page);
      const search = page.getByLabel('姓名或人员编号');
      await search.fill(term.name);
      await search.press('Enter');
      await page
        .locator('a[data-object-link][href*="/assignments/' + term.assignment + '"]')
        .first()
        .click();
      const job = page.getByRole('tab', { name: '职务信息', exact: true });
      await expect(job).toHaveAttribute('aria-selected', 'true');
      await page.getByRole('tab', { name: '薪酬', exact: true }).press('Enter');
      if (zoom) {
        await calibrateDesktopWindow(page);
        await zoom.setZoom(2);
      }
      await page.getByRole('button', { name: '首次定薪', exact: true }).click();
      await page.getByLabel('生效日期').fill(annual ? '2027-04-11' : '2027-02-15');
      await choose(page, '薪酬计划', term.name);
      await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
      if (!annual) await page.getByLabel('个人基本工资（元/月）').fill('5000');
      await page.getByRole('button', { name: '保存', exact: true }).click();
      await expect(page.getByText('已保存', { exact: true })).toBeVisible();
      await expect(page.locator('#pay-award-form')).toHaveCount(0);
      await expect(page.getByText(/第 \d+ 版 · 申请号/)).toHaveCount(0);
      await expect(page.getByRole('button', { name: /下发|补拉/ })).toHaveCount(0);
      const reference = await shellLayout(page);
      await openDesk(page);
      expect(await shellLayout(page)).toEqual(reference);
      const bounds = await page.evaluate(() => ({
        width: innerWidth,
        height: innerHeight,
        outerWidth,
        outerHeight,
        zoom: devicePixelRatio,
        clientWidth: document.documentElement.clientWidth,
        scrollWidth: document.documentElement.scrollWidth,
      }));
      expect([bounds.width, bounds.height]).toEqual(annual ? [640, 450] : [1440, 900]);
      expect(bounds.scrollWidth).toBe(bounds.clientWidth);
      console.log('223 ' + (annual ? '年薪' : '月薪') + ' ' + JSON.stringify(bounds));
      const month = annual ? '2027-04' : '2027-02';
      await page.getByRole('button', { name: '建立工资期', exact: true }).press('Enter');
      await page.getByLabel('工资月份').fill(month);
      if (annual) await choose(page, '计薪日', '自然日');
      await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
      await expect(page.getByRole('combobox', { name: '工资期', exact: true })).toContainText(month);
      await choose(page, '人员与任职', term.name);
      await expect(page.getByText(/缺少生效日适用的工资项目映射/)).toBeVisible();
      await page.getByRole('button', { name: '建立项目映射' }).press('Enter');
      await expect(page.getByLabel('映射生效日期')).toHaveValue('1900-01-01');
      await page.getByLabel('原报价折算期数').fill(annual ? '12' : '1');
      await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
      const button = page.getByRole('button', { name: '执行试算', exact: true });
      await expect(button).toBeEnabled();
      if (!annual)
        await page.route(
          '**/assignments/*/trials',
          async (route) => {
            await route.fetch();
            await route.abort('failed');
          },
          { times: 1 },
        );
      await button.press('Enter');
      const expected = annual ? '5,555.56 元' : '2,500.00 元';
      await expect(page.getByText(expected, { exact: true })).toBeVisible();
      await expect(page.getByText(new RegExp(annual ? '20 / 30' : '10 / 20'))).toBeVisible();
      await page.getByText(expected, { exact: true }).scrollIntoViewIfNeeded();
      const proof = info.outputPath(annual ? 'annual-200.png' : 'monthly-100.png');
      if (annual) {
        await page
          .getByRole('heading', { name: '试算结果', exact: true })
          .evaluate((el) => el.scrollIntoView({ block: 'start' }));
        const mask = await page.addStyleTag({ content: '.app-account-name {visibility:hidden!important}' });
        const cdp = await page.context().newCDPSession(page);
        try {
          const capture = await cdp.send('Page.captureScreenshot', {
            format: 'png',
            fromSurface: true,
            captureBeyondViewport: false,
          });
          const png = Buffer.from(capture.data, 'base64');
          expect(png.byteLength).toBeGreaterThan(4000);
          writeFileSync(proof, png);
        } finally {
          await cdp.detach();
          await mask.evaluate((el) => el.remove());
        }
      } else {
        await page.screenshot({ path: proof, mask: [page.locator('.app-account-name')] });
      }
      await info.attach('试算结果', { path: proof, contentType: 'image/png' });
      const scroll = page.getByRole('region', { name: '工资工作台正文' });
      await scroll.focus();
      await scroll.press('End');
      await expect
        .poll(() => scroll.evaluate((el) => el.scrollTop > 0 || el.scrollHeight <= el.clientHeight))
        .toBe(true);
      const link = page.getByRole('link', { name: '查看核定原件' });
      await link.press('Enter');
      await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
      await page.getByRole('button', { name: '返回工资试算' }).press('Enter');
      await expect(link).toBeFocused();
      await expect(page.getByText(expected, { exact: true })).toBeVisible();
      await page.getByRole('button', { name: '取消试算', exact: true }).press('Enter');
      await expect(page.getByText('已取消', { exact: true })).toBeVisible();
      if (!annual) {
        const sql = database();
        const actor = term.who.subjectId;
        try {
          sql(
            "UPDATE access.subject_grant SET read_fields=ARRAY[]::text[] WHERE action='payroll.read' AND principal_id='" +
              actor +
              "'",
          );
          // Stay on the open result. This also covers browsers which keep a
          // background tab focused and consequently emit no visibility event.
          await expect(page.getByText(expected, { exact: true })).toHaveCount(0, {timeout: 20000});
          await expect(page.getByRole('alert').first()).toContainText('权限');
          await page.reload();
          await expect(page.getByText(expected, { exact: true })).toHaveCount(0);
        } finally {
          sql(
            "UPDATE access.subject_grant SET read_fields=ARRAY['amount'] WHERE action='payroll.read' AND principal_id='" +
              actor +
              "'",
          );
        }
      }
      if (zoom) await zoom.setZoom(1);
    } finally {
      await zoom?.close();
    }
  });
}
