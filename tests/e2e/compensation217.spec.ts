import { randomUUID } from 'node:crypto';
import type { Route } from '@playwright/test';
import { expect, test, type Page } from './fixtures';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { seed308 } from './staffing308-support';
import { signIn } from './hire-fixture';
import { openPersonnel } from './app-navigation';
import { december, entry, january, openPay, selectPayDate, returnToLog, postAwardFixture, preparePay } from './compensation214-support';

async function prepareAnnual(page: Page) {
  const family = await seed308(page, 'jobfamily', undefined, { name: '管理系列' + randomUUID().slice(0, 7) });
  const term = await preparePay(page, {guidance: '15000', familyId: family.id, gradeName: 'P5'});
  const code = 'Y' + randomUUID().slice(0, 7);
  const rate = await postAwardFixture(page, 'compensation/grade-rates', {
    action: 'CREATE',
    gradeId: term.gradeId,
    currency: 'CNY',
    frequency: 'YEAR',
    unit: 'PER_YEAR',
    effectiveDate: entry,
    changes: { form: 'FIXED', amount: '180000' },
  });
  const basic = {
    id: randomUUID(),
    code: 'BASIC',
    name: '基本年薪',
    nature: 'BASIC',
    method: 'GRADE_RATE',
    currency: 'CNY',
    frequency: 'YEAR',
    unit: 'PER_YEAR',
    precision: 2,
    rates: [{ gradeId: term.gradeId, rateId: rate.objectId }],
  };
  const bonus = {
    id: randomUUID(),
    code: 'BONUS',
    name: '目标奖金',
    nature: 'BONUS',
    method: 'PERCENT',
    currency: 'CNY',
    frequency: 'YEAR',
    unit: 'PER_YEAR',
    precision: 2,
    baseId: basic.id,
    percent: '12.50',
    rounding: 'HALF_UP',
  };
  const plan = await postAwardFixture(page, 'compensation/plans', {
    action: 'CREATE',
    code,
    effectiveDate: entry,
    changes: {
      name: '管理年薪' + code,
      scope: { mode: 'SELECTED', choices: [{ dimension: 'jobFamily', id: family.id }] },
      components: [basic, bonus],
    },
  });
  return { term, code, rate, annualPlanId: plan.objectId };
}

async function choosePlan(page: Page, planId: string, code: string) {
  await page.getByRole('combobox', { name: '薪酬计划' }).click();
  const option = page.getByRole('option', { name: new RegExp(code, 'i') });
  await expect(option).toHaveAttribute('data-value', planId);
  const day = await page.getByLabel('生效日期').inputValue();
  const [response] = await Promise.all([
    page.waitForResponse(response => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname.endsWith('/base-pay/context') &&
        url.searchParams.get('planId') === planId && url.searchParams.get('businessAt') === day;
    }, { timeout: 30_000 }),
    option.click(),
  ]);
  expect(response.status()).toBe(200);
  expect(await response.json()).toMatchObject({ businessAt: day, selectedBasis: { planId, planCode: code.toUpperCase() } });
  await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
}
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const fields = (page: Page) => page.locator('.object-detail-field');
async function savePay(page: Page) {
  await button(page, '保存').click();
  await expect(page.locator('#pay-award-form')).toHaveCount(0);
}
async function crossUnitJourney(page: Page) {
  const { term, code, annualPlanId } = await prepareAnnual(page);
  await openPay(page, term);
  const amount = page.getByLabel('个人基本工资（元/月）');
  await button(page, '首次定薪').click();
  await page.getByLabel('生效日期').fill(december);
  await choosePlan(page, term.planId, term.monthlyCode);
  await amount.fill('12000');
  await savePay(page);
  await button(page, '调薪').click();
  await page.getByLabel('生效日期').fill('2026-12-15');
  await choosePlan(page, annualPlanId, code);
  await expect(fields(page).filter({ hasText: '实际职级' })).toContainText('P5');
  await expect(fields(page).filter({ hasText: '个人基本年薪' })).toContainText('180,000.00 元/年');
  await expect(fields(page).filter({ hasText: '目标奖金' })).toContainText('22,500.00 元/年');
  await page.getByLabel('业务原因').fill('按管理职级决定基本年薪');
  const payPath = '/api/v1/compensation/assignments/' + term.assignment + '/base-pay';
  const [saved] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === payPath && r.request().method() === 'POST'),
    savePay(page),
  ]);
  expect(saved.status()).toBe(200);
  const { award: annual } = await saved.json();
  expect(annual).toMatchObject({ effectiveDate: '2026-12-15', awardId: expect.any(String), revision: expect.any(String) });
  await button(page, '调薪').click();
  await page.getByLabel('生效日期').fill(january);
  await choosePlan(page, term.planId, term.monthlyCode);
  await expect(amount).toHaveValue('15000.00');
  await button(page, '按 12 个等额月比较').click();
  await expect(fields(page).filter({ hasText: '折算参考' })).toContainText('15,000.00 元/月');
  await amount.fill('13200');
  await Promise.all([
    page.waitForResponse((r) => r.url().includes('/base-pay/context')),
    page.evaluate(() => window.dispatchEvent(new Event('focus'))),
  ]);
  await expect(amount).toHaveValue('13200');
  await page.getByLabel('业务原因').fill('回到专业系列后的个人月薪约定');
  await savePay(page);
  await selectPayDate(page,'2026-12-15');
  const menu=button(page,'更多操作 · 2026-12-15');
  await menu.click();
  await page.getByRole('menuitem',{name:'撤去本次核定'}).click();
  await expect(fields(page).filter({ hasText: '被撤去的基本工资' })).toContainText('180,000.00 元/年');
  await expect(fields(page).filter({ hasText: '撤去后' })).toContainText('12,000.00 元/月，2027-01-01');
  await button(page, '取消').click();
  await expect(menu).toBeFocused();
  await menu.click();
  const withdrawalContext = (url: URL) => url.pathname === payPath + '/context' && url.searchParams.get('action') === 'WITHDRAW';
  const pendingReads: Route[] = [];
  await page.route(withdrawalContext, (route) => { pendingReads.push(route); });
  const confirm = button(page, '确认撤去');
  try {
    await page.getByRole('menuitem',{name:'撤去本次核定'}).click();
    await page.getByLabel('撤去缘由').fill('误建年薪');
    await expect.poll(() => pendingReads.length).toBeGreaterThan(0);
    await expect(confirm).toBeDisabled();
    // As soon as the pay clerk can confirm, a single click must submit
    // even if another read is still in flight.
    await expect.poll(async () => {
      if (await confirm.isEnabled()) return true;
      const next = pendingReads.shift();
      if (next) {
        await next.continue();
        const response = await next.request().response();
        if (response) await response.finished();
      }
      return confirm.isEnabled();
    }).toBe(true);
    const withdrawn = new URL(page.url()).searchParams.get('selectedAwardId');
    expect(withdrawn).toBeTruthy();
    expect(withdrawn).toBe(annual.awardId);
    const [submitted, refreshed] = await Promise.all([
      page.waitForResponse((r) => new URL(r.url()).pathname === payPath && r.request().method() === 'POST'),
      page.waitForResponse(response => {
        const url = new URL(response.url());
        const selected = url.searchParams.get('selectedAwardId');
        return response.request().method() === 'GET' && url.pathname === payPath && !!selected && selected !== withdrawn;
      }),
      confirm.click(),
    ]);
    expect(submitted.status()).toBe(200);
    expect(refreshed.status()).toBe(200);
    const timeline = await refreshed.json();
    expect(timeline.dates.map((node: { effectiveDate: string }) => node.effectiveDate)).toEqual([december, january]);
    await expect(page.locator('#pay-award-form')).toHaveCount(0);
  } finally {
    await page.unroute(withdrawalContext);
    await Promise.all(pendingReads.map((route) => route.continue()));
  }
  for (const [day, expected] of [
    [december, '12,000.00 元/月'],
    [january, '13,200.00 元/月'],
  ]) {
    await selectPayDate(page, day);
    await expect(fields(page).filter({ hasText: '个人基本工资' })).toContainText(expected);
  }
  await page.getByRole('tab',{name:'变更日志'}).click();
  const records=page.getByRole('table',{name:'变更日志'});
  const original = records
    .getByRole('row')
    .filter({ hasText: '180,000.00 元/年' })
    .filter({ hasText: '调薪' })
    // The same day may also appear in the recording time of a later adjustment.
    .filter({ has: page.locator('td[data-label="生效日期"]').filter({ hasText: /^2026-12-15$/ }) })
    .getByRole('link', { name: '查看当次资料', exact: true });
  await expect(original).toHaveCount(1);
  await original.click();
  await expect(page).toHaveURL(url =>
    url.searchParams.get('award') === annual.awardId && url.searchParams.get('awardRevision') === annual.revision);
  await expect(fields(page).filter({ hasText: '个人基本工资' })).toContainText('180,000.00 元/年');
  await returnToLog(page, term.id, term.assignment);
  await expect(original).toBeFocused();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
}

test('217 实际任职年薪、月薪和撤去预览 1440×900', async ({ page }) => {
  test.setTimeout(180000);
  await page.setViewportSize({ width: 1440, height: 900 });
  await signIn(page);
  await crossUnitJourney(page);
});
test('217 混合单位办理及原件返回 原生200%', async () => {
  test.setTimeout(180000);
  const zoom = await nativeZoomBrowser();
  try {
    await signIn(zoom.page);
    await openPersonnel(zoom.page);
    await calibrateDesktopWindow(zoom.page);
    await zoom.setZoom(2);
    await crossUnitJourney(zoom.page);
  } finally {
    await zoom.close();
  }
});
test('217 原年薪更正时选择同计划的新薪标修订', async ({ page }) => {
  test.setTimeout(150000);
  await signIn(page);
  const { term, code, rate, annualPlanId } = await prepareAnnual(page);
  await openPay(page, term);
  await button(page, '首次定薪').click();
  await page.getByLabel('生效日期').fill(december);
  await choosePlan(page, annualPlanId, code);
  await savePay(page);
  await postAwardFixture(page, 'compensation/grade-rates/' + rate.objectId, {
    action: 'CORRECT',
    recordId: rate.recordId,
    expectedRevision: rate.revision,
    expectedVersion: rate.sourceVersion,
    changes: { amount: '186000' },
  });
  await button(page, '更多操作 · ' + december).click();
  await page.getByRole('menuitem',{name:'更正本次核定'}).click();
  await expect(fields(page).filter({ hasText: '原核定工资' })).toContainText('180,000.00 元/年');
  await page.getByRole('combobox', { name: '核定依据' }).click();
  await page.getByRole('option', { name: /采用原生效日的现行薪标/ }).click();
  await expect(fields(page).filter({ hasText: '个人基本年薪' })).toContainText('186,000.00 元/年');
  await expect(page.getByLabel('更正缘由')).toHaveCount(0);
  await savePay(page);
  await page.getByRole('tab',{name:'变更日志'}).click();
  const records = page.getByRole('table', { name: '变更日志' });
  await expect(records).toContainText('186,000.00 元/年');
  await records
    .getByRole('row')
    .filter({ hasText: '首次定薪' })
    .getByRole('link', { name: '查看当次资料' })
    .click();
  await expect(fields(page).filter({ hasText: '目标奖金' })).toContainText('22,500.00 元/年');
});
