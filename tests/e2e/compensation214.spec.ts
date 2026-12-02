import { expect, test, type Page } from './fixtures';
import { randomUUID } from 'node:crypto';
import { localConnection } from '../../scripts/local-runtime.mjs';
import { database } from './community-list-support.mjs';
import { openPersonnel } from './app-navigation';
import { desktopViewports } from './desktop-viewports.mjs';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { request } from './dated-object-support';
import { preparePay, openPay, selectPayDate, entry, first, january } from './compensation214-support';

test('219 失效的人员和任职日志书签返回名录标题', async ({ page }) => {
  await signIn(page, 'reader');
  const directory = '/personnel/employees';
  const person = directory + '/' + randomUUID();
  for (const detail of [person, person + '/assignments/' + randomUUID()]) {
    await page.goto(detail + '?tab=history');
    await expect(page).toHaveURL(url => url.pathname === directory);
    await expect(page.getByRole('heading', { name: '人员', exact: true })).toBeFocused();
  }
});

test('219 无日志列举权的读者可从复制的链接查阅准确职务原件', async ({ page, browser }) => {
  test.setTimeout(120000);
  await signIn(page);
  const sample = await seed(page, true, entry, { arrival: entry });
  const saved = await request(page, 'POST', '/api/v1/hires', {
    person: sample.id, employer: sample.employerId, department: sample.departmentId,
    job: sample.jobId, arrival: entry, notice: '原件独立查阅样本',
  }, randomUUID());
  expect(saved.status).toBe(200);
  const path = '/personnel/employees/' + sample.id + '/assignments/' + saved.body.assignment;
  await page.goto(path);
  await page.getByRole('tab', {name: '变更日志'}).click();
  const row = page.getByRole('table', {name: '变更日志'}).locator('tbody').filter({has: page.getByText('入职', {exact: true})});
  const original = row.getByRole('link', {name: '查看当次资料'});
  const assignmentLink = new URL((await original.getAttribute('href'))!, page.url());
  expect(assignmentLink.searchParams.get('logRevision')).toBe(saved.body.revision);
  const personLink = new URL(assignmentLink);
  personLink.pathname = '/personnel/employees/' + sample.id;
  personLink.searchParams.set('assignment', saved.body.assignment);
  await original.press('Enter');
  await page.getByRole('button', {name: '返回变更日志'}).click();
  await expect(original).toBeFocused();

  const sql = database(), grant = randomUUID(), read = randomUUID(), profileDeny = randomUUID();
  const reader = await browser.newContext({baseURL: localConnection().webOrigin});
  try {
    for (const [id, action] of [[read, 'read'], [grant, 'history']]) {
      sql(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,grant_id,action,person_id,fields)
        SELECT instance_id,principal_id,'${id}','${action}','${sample.id}',ARRAY['arrangement','basis'] FROM access.principal WHERE login='reader'`);
    }
    sql(`INSERT INTO access.person_grant(instance_id,principal_id,grant_id,action,purpose,fields,person_ids,denied)
      SELECT instance_id,principal_id,'${profileDeny}','history.read','history',ARRAY['name','number'],ARRAY['${sample.id}'::uuid],true
      FROM access.principal WHERE login='reader'`);
    const screen = await reader.newPage();
    await signIn(screen, 'reader');
    const access = await request(screen, 'POST', '/api/v1/persons/' + sample.id + '/changes', {mode: 'access', assignmentId: saved.body.assignment});
    expect(access.body.sources).toEqual([]);
    const listed = await request(screen, 'POST', '/api/v1/persons/' + sample.id + '/changes', {mode: 'unified', assignmentId: saved.body.assignment});
    expect(listed.status).toBe(404);
    for (const link of [assignmentLink, personLink]) {
      await screen.goto(link.href);
      await expect(screen.getByRole('heading', {name: '入职原件', exact: true})).toBeVisible();
      await expect(screen.getByRole('table', {name: '变更日志'})).toHaveCount(0);
      await screen.getByRole('button', {name: '返回人员详情'}).click();
      await expect(screen).toHaveURL(url => url.pathname === link.pathname && !url.searchParams.has('logRevision') && url.searchParams.get('tab') !== 'history');
      await expect(screen.getByRole('tab', {name: '变更日志'})).toHaveCount(0);
    }
    sql(`DELETE FROM access.fixture_employment_grant WHERE grant_id='${grant}'`);
    for (const link of [assignmentLink, personLink]) {
      await screen.goto(link.href);
      await expect(screen.getByRole('alert')).toBeVisible();
      await expect(screen.getByRole('heading', {name: '入职原件', exact: true})).toHaveCount(0);
    }
  } finally {
    sql(`DELETE FROM access.fixture_employment_grant WHERE grant_id IN ('${grant}','${read}')`);
    sql(`DELETE FROM access.person_grant WHERE grant_id='${profileDeny}'`);
    await reader.close();
  }
});

async function payJourney(page: Page) {
  const sample = await preparePay(page);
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
  const empty = (await request(page, 'GET', root, undefined, undefined, { 'X-Base-Pay-Format': '4' })).body;
  expect(empty.dates).toHaveLength(0);
  expect(empty).not.toHaveProperty('items');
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
      (r) => r.request().method() === 'GET'
        && new URL(r.url()).pathname === '/api/v1/compensation/award-receipts/' + key,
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
    award: { revision: originalReceipt?.award.revision },
  });
  await expect(page.getByText('已保存', { exact: true })).toBeVisible({ timeout: 25000 });
  await expect(page.getByRole('table', { name: '按日核定记录' })).toHaveCount(0);
  await button('更多操作 · ' + first).click();
  await page.getByRole('menuitem', {name:'更正本次核定'}).click();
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
  await expect(page.locator('.object-detail-field').filter({hasText:'个人基本工资'})).toContainText('13,000.00');
  const effectivePeriod = page.locator('.object-detail-field')
    .filter({ has: page.getByText('生效期间', { exact: true }) }).locator('.object-field-value');
  await expect(effectivePeriod).toContainText(january + ' 起');
  await selectPayDate(page, first);
  await expect(effectivePeriod).toHaveText(first + ' 至 2026-12-31');
  const policy = page.getByRole('heading', { name: '适用制度', exact: true }).locator('..');
  await expect(policy.getByRole('heading', { level: 3 })).toHaveText([first, '2026-12-01 至 2026-12-31']);
  await expect(policy.getByRole('region', { name: first })).toContainText('15,000.00');
  const decemberRate = policy.getByRole('region', { name: '2026-12-01 至 2026-12-31' }).getByRole('link', { name: /16,000.00/ });
  await decemberRate.click();
  await page.getByRole('link', { name: '返回员工薪酬' }).click();
  await expect(decemberRate).toBeFocused();
  await expect(page.getByLabel('工资查询日')).toHaveCount(0);
  await expect(page.locator('.object-detail-field').getByText('12,000.00 元/月', { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: /16,000.00/ })).toBeVisible();
  await page.getByRole('tab',{name:'变更日志'}).click();
  const records=page.getByRole('table',{name:'变更日志'});
  const columnFilter = async () => {
    await button('日志更多操作').click();
    await page.getByRole('menuitem', {name: '列筛选…'}).click();
    return page.getByRole('dialog', {name: '列筛选'});
  };
  const filters = await columnFilter();
  await filters.getByRole('combobox', {name: '列', exact: true}).click();
  await page.getByRole('option', {name: '操作者'}).click();
  await filters.getByRole('textbox', {name: '值', exact: true}).fill('reader');
  await filters.getByRole('button', {name: '应用'}).click();
  const groups = records.locator('tbody[data-source-version]');
  await expect(page.getByText('操作者：reader', {exact: true})).toBeVisible();
  await page.getByRole('combobox', {name: '来源'}).click();
  await page.getByRole('option', {name: '薪酬', exact: true}).click();
  await expect(page.getByRole('combobox', {name: '来源'})).toHaveText('薪酬');
  await expect(page.getByText('操作者：reader', {exact: true})).toBeVisible();
  await expect(groups).toHaveCount(0);
  await expect(page.getByText('没有符合条件的办理记录。', {exact: true})).toBeVisible();
  const clear = await columnFilter();
  await clear.getByRole('button', {name: '清除条件'}).click();
  await clear.getByRole('button', {name: '应用'}).click();
  await expect(groups).toHaveCount(3);
  const correction=records.getByRole('row').filter({hasText:'更正核定记录'});
  await expect(correction).toContainText('12,100.00 元/月');
  await expect(correction).toContainText('12,000.00 元/月');
  const original = records
    .getByRole('row')
    .filter({ hasText: '首次定薪' })
    .getByRole('link', { name: '查看当次资料' });
  await original.click();
  await expect(page.locator('.object-detail-field').filter({hasText:'个人基本工资'}).first()).toContainText('12,100.00 元/月');
  await page.getByRole('link', { name: /15,000.00/ }).click();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await page.getByRole('link', { name: '返回员工薪酬' }).click();
  await expect(page.getByRole('link', { name: /15,000.00/ })).toBeFocused();
  await button('返回变更日志').click();
  await expect(original).toBeFocused();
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
  const zoom = await nativeZoomBrowser();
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
    const prior=(await request(page,'GET',root+'/context?businessAt=2027-01-01',undefined,undefined,{'X-Base-Pay-Format':'4'})).body;
    expect(prior.current.amount).toBe('10800.00');
    expect(prior.policy.minimum).toBe('11000.00');
    expect(prior.policy.allowances[0].amount).toBe('350.00');
    const recovered=(await request(page,'GET','/api/v1/compensation/award-receipts/'+original.submissionId,undefined,undefined,{'X-Base-Pay-Format':'2'})).body;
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
    await expect(page.locator('.object-detail-field').filter({hasText:'个人基本工资'}).first()).toContainText('11,100.00');
  } finally {await other.close();}
});
