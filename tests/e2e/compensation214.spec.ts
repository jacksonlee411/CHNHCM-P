import { expect, test, type Page } from './fixtures';
import { openPersonnel } from './app-navigation';
import { desktopViewports } from './desktop-viewports.mjs';
import { signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { request } from './dated-object-support';
import { preparePay, openPay, first, january } from './compensation214-support';

async function payJourney(page: Page) {
  const sample = await preparePay(page, {deferRateChange:true});
  await openPay(page, sample);
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  const amount = page.getByLabel('个人基本工资（元/月）');
  await expect(page.getByText('尚未定薪', { exact: true })).toBeVisible();
  await button('首次定薪').click();
  await page.getByLabel('生效日期').fill(first);
  await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
  await amount.fill('999');
  await button('取消').click();
  await button('放弃修改').click();
  const root = '/api/v1/compensation/assignments/' + sample.assignment + '/base-pay';
  expect((await request(page, 'GET', root)).body.items).toHaveLength(0);
  await button('首次定薪').click();
  await page.getByLabel('生效日期').fill(first);
  await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
  await amount.fill('15500');
  const [invalid] = await Promise.all([
    page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === root),
    button('保存').click(),
  ]);
  expect(invalid.status()).toBe(422);
  expect((await invalid.json()).field).toBe('amount');
  await expect(amount).toBeFocused();
  await amount.fill('12100');
  let key = '';
  let originalReceipt: { submissionId: string; award: { revision: string } } | undefined;
  await page.route('**' + root, async (route) => {
    if (route.request().method() !== 'POST' || key) return route.continue();
    key = route.request().headers()['idempotency-key'];
    const applied = await route.fetch();
    originalReceipt = await applied.json();
    await route.abort('failed');
  });
  const [recovered] = await Promise.all([
    page.waitForResponse(
      (r) => r.request().method() === 'POST'
        && new URL(r.url()).pathname === '/api/v1/compensation/award-receipts/' + key + '/resolve',
      { timeout: 25000 },
    ),
    button('保存').click(),
  ]);
  await page.unroute('**' + root);
  expect(originalReceipt?.submissionId).toBe(key);
  expect(originalReceipt?.award?.revision).toBeTruthy();
  expect(recovered.status()).toBe(200);
  expect(await recovered.json()).toMatchObject({
    submissionId: key,
    outcome: 'accepted',
    award: { revision: originalReceipt?.award.revision },
  });
  await expect(page.getByText('已保存 · 申请号 ' + key, { exact: true })).toBeVisible({ timeout: 25000 });
  await sample.publishRateChange();
  const records = page.getByRole('table', { name: '按日核定记录' });
  await records.getByRole('button', { name: '更正' }).click();
  await expect(amount).toHaveValue('12100.00');
  await amount.fill('12000');
  await page.getByLabel('更正缘由').fill('核对原通知');
  await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
  await button('保存').click();
  // Open the next decision as soon as the prior form closes. Its timeline version must include the correction.
  await expect(page.locator('#pay-award-form')).toHaveCount(0);
  await button('调薪').click();
  await page.getByLabel('生效日期').fill(january);
  await expect(page.getByText('350.00 元/月', { exact: true })).toBeVisible();
  await amount.fill('13000');
  await page.getByLabel('业务原因').fill('新年度聘任决定');
  await button('保存').click();
  await expect(records).toContainText('13,000.00');
  await page.getByLabel('工资查询日').fill('2026-12-31');
  await button('查询').click();
  await expect(page.getByText('12,000.00 元/月', { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: /16,000.00/ })).toBeVisible();
  const original = records
    .getByRole('row')
    .filter({ hasText: '12,100.00' })
    .getByRole('button', { name: '查看原件' });
  await original.click();
  await expect(button('返回核定记录')).toBeVisible();
  await page.goBack();
  await expect(original).toBeFocused();
  await original.click();
  await expect(page.getByText('12,100.00 元/月', { exact: true })).toBeVisible();
  await page.getByRole('link', { name: /15,000.00/ }).click();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await page.getByRole('link', { name: '返回员工薪酬' }).click();
  await expect(page.getByRole('link', { name: /15,000.00/ })).toBeFocused();
  await button('返回核定记录').click();
  await expect(original).toBeFocused();
  const adjusted = records.getByRole('row').filter({hasText:'13,000.00'});
  await adjusted.getByRole('button', {name:'撤去'}).click();
  await page.getByLabel('撤去缘由').fill('双方撤回新年度调薪决定');
  await button('确认撤去').click();
  await expect(records.getByRole('row').filter({hasText:'撤去'}).filter({hasText:'13,000.00'}).getByRole('button',{name:'查看原件'})).toBeFocused();
  await expect(page.getByText('12,000.00 元/月', {exact:true})).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await page.getByRole('link', { name: '返回人员' }).click();
  await expect(page.locator('a[data-object-link][href*="' + sample.assignment + '"]')).toBeFocused();
}
for (const [width, height] of desktopViewports) {
  test(`214 人员名录同级薪酬、断线查回及跨日原件 ${width}×${height}`, async ({ page }) => {
    test.setTimeout(120000);
    await page.setViewportSize({ width, height });
    await signIn(page);
    await payJourney(page);
  });
}
test('214 同级薪酬键盘办理及原件返回 原生200%', async () => {
  test.setTimeout(150000);
  const zoom = await nativeZoomBrowser(true);
  try {
    await signIn(zoom.page);
    await openPersonnel(zoom.page);
    await calibrateDesktopWindow(zoom.page);
    await zoom.setZoom(2);
    await payJourney(zoom.page);
  } finally {
    await zoom.close();
  }
});

test('408 任职原额与新日制度，另一会话换标使已打开的调薪草稿失效', async ({page,browser,baseURL}) => {
  await signIn(page);
  const sample=await preparePay(page,{deferRateChange:true});
  await openPay(page,sample);
  const root='/api/v1/compensation/assignments/'+sample.assignment+'/base-pay';
  const button=(label:string)=>page.getByRole('button',{name:label,exact:true});
  const amount=page.getByLabel('个人基本工资（元/月）');
  const submit=async (status:number)=>{
    const [response]=await Promise.all([page.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname===root),button('保存').press('Enter')]);
    expect(response.status()).toBe(status);return response.json();
  };
  await button('首次定薪').click(); await page.getByLabel('生效日期').fill(first);
  await expect(page.getByText('生效日制度',{exact:true})).toBeVisible();
  await amount.fill('10800');
  const original=await submit(200);
  await expect(page.locator('#pay-award-form')).toHaveCount(0);
  await button('调薪').click(); await page.getByLabel('生效日期').fill('2026-12-01');
  await expect(page.getByText('生效日制度',{exact:true})).toBeVisible();
  await amount.fill('10900'); await page.getByLabel('业务原因').fill('合成任职调薪决定');
  const other=await browser.newContext({baseURL});
  try {
    const operator=await other.newPage();await signIn(operator);await sample.publishRateChange(operator);
    await submit(409);
    const prior=(await request(page,'GET',root+'?businessAt=2027-01-01')).body;
    expect(prior.current.amount).toBe('10800.00');
    expect(prior.policy.minimum).toBe('11000.00');
    expect(prior.policy.allowances[0].amount).toBe('350.00');
    const recovered=(await request(page,'GET','/api/v1/compensation/award-receipts/'+original.submissionId)).body;
    expect(recovered.award.revision).toBe(original.award.revision);
    expect(recovered.award.amount).toBe('10800.00');
    expect(recovered.award.basis.minimum).toBe('10000.00');
    expect(recovered.award.basis.allowances[0].amount).toBe('300.00');
    expect(recovered.award.basis.scopeVersion).toBe(original.award.basis.scopeVersion);
    await button('重读依据').click();
    await expect(button('保存')).toBeEnabled();
    await expect(amount).toHaveValue('10900');
    await expect(page.getByLabel('业务原因')).toHaveValue('合成任职调薪决定');
    expect(await submit(422)).toMatchObject({field:'amount'});
    await expect(amount).toBeFocused();
    await amount.fill('11100');await submit(200);
    await expect(page.getByRole('table',{name:'按日核定记录'})).toContainText('11,100.00');
  } finally {await other.close();}
});
