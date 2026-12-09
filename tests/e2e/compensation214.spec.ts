import { expect, test, type Page } from './fixtures';
import { randomUUID } from 'node:crypto';
import { localConnection } from '../../scripts/local-runtime.mjs';
import { database } from './community-list-support.mjs';
import { openPersonnel } from './app-navigation';
import { desktopViewports } from './desktop-viewports.mjs';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { request, writeEvidence } from './dated-object-support';
import { postAwardFixture, preparePay, openPay, selectPayDate, returnToLog, entry, first, january } from './compensation214-support';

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
  await returnToLog(page, sample.id, saved.body.assignment);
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
  const root = '/api/v1/compensation/assignments/' + sample.assignment + '/base-pay';
  async function readFirstBasis() {
    const contextRead = page.waitForResponse(response => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname === root + '/context' &&
        url.searchParams.get('businessAt') === first && url.searchParams.get('action') === 'FIRST';
    }, { timeout: 30_000 });
    await button('首次定薪').click();
    await page.getByLabel('生效日期').fill(first);
    const context = await contextRead;
    expect(context.status()).toBe(200);
    expect((await context.json()).candidates).toContainEqual(expect.objectContaining({ planId: sample.planId }));
    await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
  }
  await expect(page.getByText('尚未定薪', { exact: true })).toBeVisible();
  await readFirstBasis();
  await amount.fill('999');
  await button('取消').click();
  await button('放弃修改').click();
  const empty = (await request(page, 'GET', root, undefined, undefined, { 'X-Base-Pay-Format': '4' })).body;
  expect(empty.dates).toHaveLength(0);
  expect(empty).not.toHaveProperty('items');
  await readFirstBasis();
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
  const [savedJanuary] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST' &&
      new URL(response.url()).pathname === root && response.request().postDataJSON().action === 'ADJUST',
      { timeout: 30_000 }),
    button('保存').click(),
  ]);
  expect(savedJanuary.status()).toBe(200);
  expect((await savedJanuary.json()).award).toMatchObject({ effectiveDate: january, amount: '13000.00' });
  await expect(page.locator('.object-detail-field').filter({hasText:'个人基本工资'})).toContainText('13,000.00', { timeout: 30_000 });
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
  const [timeline] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === root),
    page.getByRole('link', { name: '返回员工薪酬' }).click(),
  ]);
  expect(timeline.status()).toBe(200);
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
  const award = new URL(page.url()).searchParams;
  const originalPath = '/api/v1/compensation/awards/' + award.get('award') + '/revisions/' + award.get('awardRevision');
  await page.getByRole('link', { name: /15,000.00/ }).click();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  const [reopened] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === originalPath),
    page.getByRole('link', { name: '返回员工薪酬' }).click(),
  ]);
  expect(reopened.status()).toBe(200);
  await expect(page.getByRole('link', { name: /15,000.00/ })).toBeFocused();
  await returnToLog(page, sample.id, sample.assignment);
  await expect(original).toBeFocused();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await page.getByRole('link', { name: '返回人员' }).click();
  await expect(page.locator('a[data-object-link][href*="' + sample.assignment + '"]')).toBeFocused();
}
for (const [width, height] of desktopViewports) {
  test(`214 人员名录同级薪酬、断线查回及跨日原件 ${width}×${height}`, async ({ page }) => {
    test.setTimeout(210000);
    await page.setViewportSize({ width, height });
    await signIn(page);
    await payJourney(page);
  });
}
test('214 同级薪酬键盘办理及原件返回 原生200%', async () => {
  test.setTimeout(210000);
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
  test.setTimeout(120_000);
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

test('513 个人月薪原件复制及返回',async({page})=>{
 test.setTimeout(180_000);
 const opener=await page.context().newPage();
 await signIn(opener);const sample=await preparePay(opener);await openPay(opener,sample);const api='compensation/assignments/'+sample.assignment+'/base-pay';
 const make=async (action:string,day:string,amount:string)=>{
  const ctx=(await request(opener,'GET','/api/v1/'+api+'/context?businessAt='+day,undefined,undefined,{'X-Base-Pay-Format':'4'})).body;
  const c=ctx.candidates.find((b:any)=>b.planId===sample.planId);expect(c).toBeTruthy();
  return (await postAwardFixture(opener,api,{action,effectiveDate:day,amount,expectedVersion:ctx.version,planId:c.planId,componentId:c.componentId,basisToken:c.token,reason:'原件定位复核'})).award;
 };
 const a=await make('FIRST','2026-11-30','12000');const b=await make('ADJUST','2027-01-01','13000');
 expect(a.awardId).not.toBe(b.awardId);
 const url=new URL('/personnel/employees/'+sample.id+'/assignments/'+sample.assignment,opener.url());
 url.searchParams.set('tab','pay');url.searchParams.set('award',b.awardId);url.searchParams.set('awardRevision',b.revision);
 const explicitReturn=new URL(url);
 explicitReturn.searchParams.set('selectedAwardId',a.awardId);
 async function openJanuaryOriginal(bookmark: URL) {
   const [original] = await Promise.all([
     page.waitForResponse(response => response.request().method() === 'GET' &&
       new URL(response.url()).pathname === '/api/v1/compensation/awards/' + b.awardId + '/revisions/' + b.revision,
       { timeout: 30_000 }),
     page.goto(bookmark.toString()),
   ]);
   expect(original.status()).toBe(200);
   expect(await original.json()).toMatchObject({ awardId: b.awardId, revision: b.revision, amount: '13000.00' });
   await expect(page.getByText(/13,000\.00/).first()).toBeVisible();
 }
 await openJanuaryOriginal(explicitReturn);
 await page.getByRole('button',{name:'返回工资核定',exact:true}).click();
 await expect(page).toHaveURL(u=>u.searchParams.get('selectedAwardId')===a.awardId&&!u.searchParams.has('award'));
 await expect(page.getByRole('button',{name:'更多操作 · '+a.effectiveDate,exact:true})).toBeVisible();
 await openJanuaryOriginal(url);
 await page.getByRole('button',{name:'返回工资核定',exact:true}).click();
 await page.getByRole('button',{name:'更多操作 · 2027-01-01',exact:true}).click();
 await page.getByRole('menuitem',{name:'更正本次核定',exact:true}).click();
 const field=page.locator('#pay-amount');expect(Number(await field.inputValue())).toBe(13000);
 await field.fill('13100');await page.getByRole('textbox',{name:'业务原因'}).fill('复核另一笔的写入');
 await page.getByRole('textbox',{name:'更正缘由'}).fill('核对原件返回的办理目标');
 const result=page.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname==='/api/v1/'+api);
 await page.locator('button[type=submit][form=pay-award-form]').click();
 const saved=await result;expect(saved.status(),await saved.text()).toBe(200);expect(saved.request().postDataJSON().awardId).toBe(b.awardId);
 const corrected=(await saved.json()).award;
  const evidence = await writeEvidence(saved);
 for(const [target,amt] of [[a,'12000'],[b,'13100']] as const){
  const read=await request(page,'GET','/api/v1/'+api+'?selectedAwardId='+target.awardId,undefined,undefined,{'X-Base-Pay-Format':'4'});
  expect(Number(read.body.current.amount)).toBe(Number(amt));
  if(target===a)expect(read.body.current.revision).toBe(a.revision);
 }
 const pay=new URL(url);
 pay.searchParams.delete('award'); pay.searchParams.delete('awardRevision'); pay.searchParams.set('payDay',b.effectiveDate);
 const [resolved] = await Promise.all([
   page.waitForResponse(response => {
     const u = new URL(response.url());
     return response.request().method() === 'GET' && u.pathname === '/api/v1/'+api+'/selection' &&
       u.searchParams.get('legacyDay') === b.effectiveDate;
   }, { timeout: 30_000 }),
   page.goto(pay.toString()),
 ]);
 expect(resolved.status()).toBe(200);
 expect(await resolved.json()).toMatchObject({ resolvedAwardId: b.awardId });
 await expect(page).toHaveURL(u=>u.searchParams.get('selectedAwardId')===b.awardId);
 const byId=new URL(pay);
 byId.searchParams.set('selectedAwardId',a.awardId);
 await page.goto(byId.toString());
 await expect(page.getByRole('button',{name:'更多操作 · '+a.effectiveDate,exact:true})).toBeVisible();
 const current=await request(opener,'GET','/api/v1/'+api+'?selectedAwardId='+b.awardId,undefined,undefined,{'X-Base-Pay-Format':'4'});
 expect(current.status).toBe(200);
 const byJanuaryId = (url: URL) => url.pathname === '/api/v1/'+api && url.searchParams.get('selectedAwardId') === b.awardId;
 const oldJanuaryDate = (url: URL) => url.pathname === '/api/v1/'+api+'/selection' && url.searchParams.get('legacyDay') === b.effectiveDate;
 let release!: () => void;
 const committed = new Promise<void>(resolve => { release = resolve; });
 // The legacy date resolves normally. Every detail read for that ID reaches the server after the withdrawal.
 await page.route(byJanuaryId, async route => {
   await committed;
   await route.continue();
 });
 let withdrawalRevision: string;
 try {
   const [selection] = await Promise.all([
     page.waitForResponse(r => oldJanuaryDate(new URL(r.url()))),
     page.waitForRequest(r => byJanuaryId(new URL(r.url()))),
     page.goto(pay.toString()),
   ]);
   expect(selection.status()).toBe(200);
   expect(await selection.json()).toMatchObject({resolvedAwardId: b.awardId});
   const withdrawal = await postAwardFixture(opener, api, {action:'WITHDRAW', effectiveDate:b.effectiveDate,
     awardId:b.awardId, expectedRevision:corrected.revision, expectedVersion:current.body.version, note:'核定误增'});
   expect(withdrawal.award).toMatchObject({awardId:b.awardId, action:'WITHDRAW'});
   withdrawalRevision = withdrawal.award.revision;
   // A missing selected award triggers a separate read of the permitted alternatives.
   const responses = Promise.all([
     page.waitForResponse(r => byJanuaryId(new URL(r.url())), {timeout:30_000}),
     page.waitForResponse(r => {
       const url = new URL(r.url());
       return r.request().method() === 'GET' && url.pathname === '/api/v1/'+api+'/selection' && !url.searchParams.has('legacyDay');
     }, {timeout:30_000}),
   ]);
   release();
   const [withdrawnDetail, choices] = await responses;
   expect(withdrawnDetail.status()).toBe(404);
   expect(await withdrawnDetail.json()).toMatchObject({code:'M09_UNAVAILABLE'});
   expect(choices.status()).toBe(200);
   expect(await choices.json()).toMatchObject({dates:[{awardId:a.awardId, effectiveDate:a.effectiveDate}]});
   await expect(page).toHaveURL(u => u.searchParams.get('selectedAwardId')===b.awardId && !u.searchParams.has('payDay'));
   await expect(page.getByText('请重新选择工资核定。')).toBeVisible();
   await expect(page.getByRole('button',{name:a.effectiveDate,exact:true})).toBeVisible();
   await expect(page.locator('#pay-more')).toHaveCount(0);
 } finally {
   release();
   await page.unroute(byJanuaryId);
 }
 await openJanuaryOriginal(url);
 await page.getByRole('button',{name:'返回工资核定',exact:true}).click();
 await expect(page).toHaveURL(u=>u.searchParams.get('selectedAwardId')===b.awardId && !u.searchParams.has('award'));
 await expect(page.getByText('请重新选择工资核定。')).toBeVisible();
 await expect(page.getByRole('button',{name:a.effectiveDate,exact:true})).toBeVisible();
 await expect(page.locator('#pay-more')).toHaveCount(0);
 for(const replacement of [false,true]){
   if(replacement)await make('ADJUST',b.effectiveDate,'13500');
   await page.goto(pay.toString());
   await expect(page.getByText('请重新选择工资核定。')).toBeVisible();
   await expect(page.locator('#pay-more')).toHaveCount(0);
   await page.getByRole('button',{name:a.effectiveDate,exact:true}).click();
   await expect(page).toHaveURL(u=>u.searchParams.get('selectedAwardId')===a.awardId);
 }
 await test.info().attach('核定原件与更正目标',{contentType:'application/json',body:JSON.stringify({assignment:sample.assignment,november:a.awardId,novemberRevision:a.revision,january:b.awardId,januaryRevision:b.revision,correctedRevision:corrected.revision,withdrawalRevision,...evidence})});
 for(const key of ['award','awardRevision']){
   const partial=new URL(url);partial.searchParams.delete(key);partial.searchParams.set('selectedAwardId',a.awardId);
   await page.goto(partial.toString()); await expect(page.getByText(/资料链接无效/)).toBeVisible();
   await expect(page.locator('#pay-more')).toHaveCount(0);
 }
});

test('513 残缺及重复来源在业务父页停止读取', async ({page}) => {
  // Each of the twenty entry points opens two real bookmarks and checks both API rejections.
  test.setTimeout(360_000);
  await signIn(page);
  const id = randomUUID();
  const routes: [string,string,string][] = [
    ['/personnel/employees/'+id,'source','/api/v1/persons/'+id],
    ['/personnel/employees/'+id+'/assignments/'+id,'sourceVersion','/api/v1/assignments/'+id],
    ['/personnel/actions/'+id,'adoptedRef','/api/v1/employment-actions/'+id],
    ['/settings/organization/legal-entities/'+id+'/purposes','ruleVersion','/api/v1/legal-entities/'+id+'/purposes'],
    ['/settings/staffing/assignment-policies','ruleVersion','/api/v1/assignment-policies'],
    ['/settings/staffing/position-hierarchies','sourceVersion','/api/v1/position-hierarchies/reporting/structure'],
    ['/settings/staffing/positions/'+id,'structureVersion','/api/v1/positions/'+id],
    ['/settings/staffing/positions/'+id+'/quota','sourceVersion','/api/v1/staffing-quotas/positions/'+id],
    ['/settings/staffing/quotas/departments/'+id,'sourceVersion','/api/v1/staffing-quotas/departments/'+id],
    ['/recruiting/offers/'+id,'sourceVersion','/api/v1/recruiting/offers/'+id],
    ...['allowanceId','allowanceRevision'].map((key):[string,string,string]=>['/personnel/employees/'+id+'/assignments/'+id,key,'/api/v1/compensation/assignments/'+id+'/allowances']),
    ...['grade-rates','plans'].map((kind):[string,string,string]=>['/settings/compensation/'+kind+'/'+id,'sourceVersion','/api/v1/compensation/'+kind+'/'+id]),
    ...['job-functions','job-families','jobs','grades','grade-ladders','positions'].map((kind):[string,string,string]=>['/settings/staffing/'+kind+'/'+id,'sourceVersion','/api/v1/'+kind+'/'+id]),
  ];
  for (const [route,key,api] of routes) {
    const bookmark = await page.context().newPage();
    try {
      const requests: string[] = [];
      bookmark.on('request', req => requests.push(new URL(req.url()).pathname));
      const queries = [key+'=',key+'='+id+'&'+key+'='+id];
      if (api.endsWith('/allowances')) queries.push(key+'='+id);
      for (const query of queries) {
        const start = requests.length;
        await bookmark.goto(route+'?'+query);
        await expect(bookmark.getByRole('alert').filter({hasText:'资料链接无效'}), route+'?'+query).toBeVisible({timeout:20000});
        const reads = requests.slice(start);
        expect(reads, route).not.toContain(api);
        if (api.endsWith('/allowances')) expect(reads.some(path => path.startsWith('/api/v1/compensation/allowances/')), route).toBe(false);
      }
    } finally {
      await bookmark.close();
    }
    let endpoint=api, field='sourceVersion';
    if(key==='adoptedRef') field=key;
    if(key==='source') field='source';
    if (api.endsWith('/allowances')) field=key;
    else if(api.includes('/compensation/')) endpoint+='/history';
    if(key==='structureVersion') endpoint='/api/v1/position-hierarchies/reporting/structure';
    for (const value of ['',id+'&'+field+'='+id]) {
      const resp=await request(page,'GET',endpoint+'?'+field+'='+value);
      expect(resp.status,endpoint+' '+field).toBe(400);
    }
  }
});
