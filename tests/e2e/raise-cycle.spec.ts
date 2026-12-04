import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { entry, openPay, preparePay } from './compensation214-support';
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

for (const zoomed of [false, true]) {
  test('222 春季调薪工作表与取消草稿 ' + (zoomed ? '原生200%' : '桌面'), async ({ page: initial }) => {
    test.setTimeout(240000);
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
      if (zoom) {
        await calibrateDesktopWindow(page);
        await zoom.setZoom(2);
      }
      await test.step('从当前视口的导航进入调薪周期', () => openCycles(page));
      await page.getByRole('link', { name: '建立调薪周期', exact: true }).press('Enter');
      await expect(page.locator('.app-header')).toHaveCSS('background-color', theme);
      const title = '春季调薪 ' + randomUUID().slice(0, 8),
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
      await page.getByLabel('姓名或人员编号').fill(sample.name);
      await button('查询任职').press('Enter');
      const candidate = page
        .getByRole('checkbox', { name: new RegExp(sample.name) })
        .and(page.locator('input[value="' + sample.assignment + '"]'));
      await candidate.check();
      await button('保存并冻结名单').press('Enter');
      await expect(page.getByRole('heading', { name: title })).toBeVisible({ timeout: 30000 });
      await expect(page.getByText('原基本月薪 10,000.00 元', { exact: true })).toBeVisible();
      for (const [i, reason, amount] of [
        [0, '绩效加薪', '300'],
        [1, '普调', '200'],
      ] as const) {
        await button('添加增资项').click();
        await page.getByLabel('增资原因', { exact: true }).nth(i).fill(reason);
        await page.getByLabel('月增额（元）', { exact: true }).nth(i).fill(amount);
      }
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
