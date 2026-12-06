import { desktopViewports } from './desktop-viewports.mjs';
import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { open } from './bu-support';
import { withPolicy } from './grants';
import { request, writeEvidence } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { postAwardFixture } from './compensation214-support';
import { namedMenu308, seed308 } from './staffing308-support';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

const listPath = '/settings/compensation/grade-rates';
const menu = (page: Page) => namedMenu308(page, '职级薪酬标准', '薪酬配置', listPath);
async function gradeFixture(page: Page, code: string) {
  const session = await (await page.request.get('/api/v1/session')).json();
  const grade = await page.request.post('/api/v1/grades', { headers: { Origin: new URL(page.url()).origin, 'X-CSRF-Token': session.csrf, 'Idempotency-Key': randomUUID() },
    data: { code, name: '薪标验收职级', effectiveDate: '2027-01-01', operationType: 'CREATE', operationReason: 'NEW_GRADE' } });
  const detail = await grade.json();
  expect(grade.status(), detail.code + " " + detail.message).toBe(201);
}
async function choose(page: Page, field: string, option: string) {
  await page.getByRole('combobox', { name: field, exact: true }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}
async function more(page: Page, name: string) {
  await page.getByRole('button', { name: '更多操作', exact: true }).click();
  await page.getByRole('menuitem', { name, exact: true }).click();
}
async function save(page: Page, label = '保存') {
  const request = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.includes('/compensation/grade-rates'));
  await page.getByRole('button', { name: label, exact: true }).click();
  expect((await request).status()).toBe(200);
  await expect(page.locator('.object-form')).toHaveCount(0);
}
async function createRate(page: Page, code: string) {
  await menu(page);
  const [createContext] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === '/api/v1/compensation/grade-rates/create-context'),
    page.getByRole('link', { name: '新建', exact: true }).click(),
  ]);
  expect(createContext.status()).toBe(200);
  expect(await createContext.json()).toMatchObject({ defaultEffectiveDate: '1900-01-01' });
  const date = page.getByRole('textbox', { name: '生效日期' });
  await expect(date).toHaveValue('1900-01-01');
  await date.fill('2027-01-01');
  await expect(page.getByLabel('办理原因')).toHaveCount(0);
  await page.getByRole('combobox', { name: '职级', exact: true }).fill(code);
  await page.getByRole('option', { name: code + ' 薪标验收职级', exact: true }).click();
  await choose(page, '标准形式', '连续薪带');
  for (const [name, value] of [['下限','10000'], ['指导值','12500'], ['上限','15000']]) await page.getByRole('textbox', { name, exact: true }).fill(value);
  await save(page);
  await expect(page.getByText('15,000.00', { exact: true })).toBeVisible();
}
test.describe.configure({ timeout: 160000 });
for (const [, height] of desktopViewports) {
  test('210 职级薪标正常菜单、未来调整、更正撤去与原件 ' + height, async ({ page }) => {
    await page.setViewportSize({width:1440, height}); await open(page);
    const code = 'G210' + randomUUID().slice(0,8).toUpperCase();
    await gradeFixture(page, code); await createRate(page, code);
    await page.getByRole('button', { name: '新增记录', exact: true }).click();
    await page.getByRole('textbox', {name:'生效日期'}).fill('2027-07-01');
    await expect(page.getByLabel('办理原因')).toHaveCount(0);
    for (const [name,value] of [['下限','11000'],['指导值','13500'],['上限','16500']]) await page.getByRole('textbox',{name,exact:true}).fill(value);
    await save(page); await expect(page.getByText('16,500.00',{exact:true})).toBeVisible();
    await more(page,'更正记录');
    const maximum = page.getByRole('textbox',{name:'上限',exact:true});
    await expect(maximum).toHaveValue('16500.00'); await maximum.fill('16000');
    await page.getByRole('button',{name:'取消编辑',exact:true}).click();
    await page.getByRole('button',{name:'放弃修改',exact:true}).click();
    await expect(page.getByRole('button', { name: '更多操作', exact: true })).toBeFocused();
    await expect(page.getByText('16,500.00',{exact:true})).toBeVisible();
    await more(page,'更正记录'); await maximum.fill('16000'); await save(page);
    await expect(page.getByText('16,000.00',{exact:true})).toBeVisible();
    await page.getByRole('tab',{name:'变更日志'}).click();
    await page.getByRole('button',{name:'来源明细'}).first().click();
    await page.getByRole('link',{name:'办理前资料'}).first().click();
    const original = page.url();
    expect(new URL(original).searchParams.get('selectedRecordId')).toBeTruthy();
    await expect(page.getByText('正在查看只读历史资料',{exact:true})).toBeVisible();
    await expect(page.locator('.object-detail-field').filter({has:page.getByText('上限',{exact:true})})).toContainText('16,500.00');
    await expect(page.getByRole('button',{name:'更多操作'})).toHaveCount(0);
    await page.getByRole('button',{name:'返回变更日志'}).click();
    await expect(page.getByRole('link',{name:'办理前资料'})).toBeFocused();
    await page.getByRole('tab',{name:'基本资料'}).click();
    await more(page,'删除记录'); await save(page,'确认删除');
    await expect(page.getByText('15,000.00',{exact:true})).toBeVisible();
    await page.goto(original);
    await expect(page.getByText('16,500.00',{exact:true})).toBeVisible();
    await expect(page.getByRole('button',{name:'更多操作'})).toHaveCount(0);
    await page.getByRole('button',{name:'返回变更日志'}).press('Enter');
    await expect(page.getByRole('link',{name:'办理前资料'})).toBeFocused();
    await page.getByRole('link',{name:'返回列表'}).click();
    const search=page.getByRole('textbox',{name:'搜索职级编码或名称'}); await search.fill(code); await search.press('Enter');
    await expect(page.getByRole('link',{name:code+' 薪标验收职级'})).toBeVisible();
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
  });
}
test('210 职级薪标原生 200% 菜单与表单保存', async () => {
  const zoom = await nativeZoomBrowser(true);
  try {
    const {page}=zoom; await open(page); await calibrateDesktopWindow(page); await zoom.setZoom(2);
    const code='Z210'+randomUUID().slice(0,8).toUpperCase(); await gradeFixture(page,code); await createRate(page,code);
    await menu(page);
    await page.getByRole('textbox', { name: '搜索职级编码或名称' }).fill(code);
    await more(page, '列筛选…');
    await choose(page, '列', '约定频率');
    await choose(page, '值', '月');
    await page.getByRole('dialog', { name: '列筛选' }).getByRole('button', { name: '应用' }).press('Enter');
    await expect(page.getByRole('link', { name: code + ' 薪标验收职级' })).toBeVisible();
    await expect(page.getByRole('grid')).toContainText('下限 10,000.00');
    expect(await page.evaluate(()=>devicePixelRatio)).toBe(2);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1)).toBe(true);
  } finally { await zoom.close(); }
});

test('210 职级薪标并发重读保留输入及响应丢失查回', async ({ page }) => {
  await open(page);
  const code='C210'+randomUUID().slice(0,8).toUpperCase();
  await gradeFixture(page,code);
  await createRate(page,code);
  const object= new URL(page.url()).pathname.split('/').at(-1)!;
  const path='/api/v1/compensation/grade-rates/'+object;
  await more(page,'更正记录');
  const upper=page.getByRole('textbox',{name:'上限',exact:true});
  await upper.fill('15666');
  const remote=await page.evaluate(async path=>{
    const principal=await(await fetch('/api/v1/session')).json();
    const head=await(await fetch(path)).json();
    const response=await fetch(path,{method:'POST',
      headers:{'Content-Type':'application/json','X-CSRF-Token':principal.csrf,'Idempotency-Key':crypto.randomUUID()},
      body:JSON.stringify({action:'CORRECT',expectedVersion:head.sourceVersion,expectedRevision:head.record.revision,
        recordId:head.record.recordId,changes:{minimum:'10600'}})});
    return response.status;
  },path);
  expect(remote).toBe(200);
  await page.getByRole('button',{name:'保存',exact:true}).click();
  await page.getByRole('button',{name:'重新读取',exact:true}).click();
  await expect(upper).toHaveValue('15666');
  await expect(page.getByRole('textbox',{name:'下限',exact:true})).toHaveValue('10600.00');
  await save(page);
  await expect(page.getByText('15,666.00', {exact:true})).toBeVisible();
  await more(page,'更正记录');
  await upper.fill('16000');
  let submission = '', recordId = '', revision = '';
  await page.route(url=>url.pathname===path, async route=>{
    if (route.request().method()!=='POST') return route.continue();
    submission = (await route.request().allHeaders())['idempotency-key'];
    const applied=await route.fetch();
    expect(applied.status()).toBe(200);
    const stored = await applied.json();
    expect(stored).toMatchObject({submissionId: submission, objectId: object});
    recordId = stored.recordId;
    revision = stored.revision;
    await route.abort('failed');
  });
  const recovered = page.waitForResponse(r => r.request().method() === 'POST' && !!submission &&
    new URL(r.url()).pathname === '/api/v1/compensation/grade-rate-receipts/' + submission + '/resolve');
  const reloaded = page.waitForResponse(r => {
    const url = new URL(r.url());
    return !!recordId && r.request().method() === 'GET' && url.pathname === path && url.searchParams.get('recordId') === recordId;
  });
  await page.getByRole('button',{name:'保存',exact:true}).click();
  const [original, detail] = await Promise.all([recovered, reloaded]);
  expect(original.status()).toBe(200);
  expect(await original.json()).toMatchObject({submissionId: submission, objectId: object, recordId, revision});
  expect(detail.status()).toBe(200);
  expect(await detail.json()).toMatchObject({id: object, record: {recordId, revision, maximum: '16000.00'}});
  await expect(page.getByText('16,000.00',{exact:true})).toBeVisible();
  const results=await page.request.get(path+'/history');
  expect((await results.json()).items).toHaveLength(4);
});

test('210 重复建标返回原件、错误取消、仅目录角色及撤权后保存', async ({ page }) => {
  await open(page);
  const code = 'AC6' + randomUUID().slice(0, 8).toUpperCase();
  await gradeFixture(page, code);
  await createRate(page, code);
  const detailURL = page.url();
  const id = new URL(detailURL).pathname.split('/').at(-1)!;
  const api = '/api/v1/compensation/grade-rates/' + id;
  const before = await (await page.request.get(api)).json();
  await menu(page);
  await page.getByRole('link', { name: '新建', exact: true }).click();
  await page.getByRole('textbox', { name: '生效日期' }).fill('2027-01-01');
  await expect(page.getByLabel('办理原因')).toHaveCount(0);
  await page.getByRole('combobox', { name: '职级', exact: true }).fill(code);
  await page.getByRole('option', { name: code + ' 薪标验收职级', exact: true }).click();
  await page.getByRole('textbox', { name: '定额', exact: true }).fill('9000');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  const existing = page.getByRole('link', { name: '打开已有职级薪酬标准', exact: true });
  await expect(existing).toHaveAttribute('href', new RegExp(id + '[?]back='));
  await existing.click();
  await page.getByRole('button', { name: '放弃修改', exact: true }).click();
  await expect(page.getByText('15,000.00', { exact: true })).toBeVisible();

  await more(page, '更正记录');
  const guide = page.getByRole('textbox', { name: '指导值', exact: true });
  await guide.fill('17000');
  const invalid = page.waitForResponse((r) => new URL(r.url()).pathname === api && r.request().method() === 'POST');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  expect((await invalid).status()).toBe(422);
  await expect(guide).toBeFocused();
  await expect(guide).toHaveAttribute('aria-invalid', 'true');
  await page.getByRole('button', { name: '取消编辑', exact: true }).click();
  await page.getByRole('button', { name: '放弃修改', exact: true }).click();
  expect((await (await page.request.get(api)).json()).sourceVersion).toBe(before.sourceVersion);
  await more(page, '更正记录');
  const lower = page.getByRole('textbox', { name: '下限', exact: true });
  await lower.fill('10500');
  await page.getByRole('textbox', { name: '上限', exact: true }).fill('18888');
  await withPolicy(page, async (where, mutate) => {
    mutate(
      `UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'maximum') WHERE ${where} AND action IN ('graderate.read','graderate.history.read'); UPDATE access.subject_grant SET write_fields=array_remove(write_fields,'maximum') WHERE ${where} AND action='graderate.correct'`,
    );
    const result = page.waitForResponse((r) => new URL(r.url()).pathname === api && r.request().method() === 'POST');
    await page.getByRole('button', { name: '保存', exact: true }).click();
    expect((await result).status()).toBe(403);
    await expect(page.getByRole('textbox', { name: '上限', exact: true })).toHaveCount(0);
    await expect(lower).toHaveValue('10500');
    await expect(page.locator('main')).not.toContainText('15,000.00');
    const fresh = await (await page.request.get(api)).json();
    expect(fresh.sourceVersion).toBe(before.sourceVersion);
    expect(fresh.record.maximum).toBeUndefined();
    expect(fresh.record.minimum).toBe('10000.00');
    await save(page);
    await expect(page.getByText('10,500.00', { exact: true })).toBeVisible();
    await page.getByRole('tab', { name: '变更日志' }).click();
    await page.getByRole('link', { name: '查看当次资料' }).first().click();
    await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
    await expect(page.locator('main')).not.toContainText('15,000.00');
    const historical = await (await page.request.get(api + '/history?sourceVersion=' + before.sourceVersion)).json();
    expect(historical.items[0].after.maximum).toBeUndefined();
    const oldURL = page.url();
    mutate(
      `DELETE FROM access.subject_grant WHERE ${where} AND (action LIKE 'graderate.%' OR action LIKE 'compplan.%')`,
    );
    await page.goto(oldURL);
    await expect(page.getByRole('alert').last()).toBeVisible();
    await expect(page.locator('.object-detail-sheet')).toHaveCount(0);
    expect((await page.request.get(api)).status()).toBe(404);
    expect((await page.request.get('/api/v1/compensation/grade-rates/' + randomUUID())).status()).toBe(404);
    await namedMenu308(page, '职级', '职务配置', '/settings/staffing/grades');
    await page.getByRole('button', { name: '切换应用', exact: true }).click();
    await page.getByRole('menuitem', { name: '设置', exact: true }).click();
    await expect(page.getByRole('button', { name: '薪酬配置', exact: true })).toHaveCount(0);
  });
});

test('210 薪标列表独立金额列、组合条件、取消还焦及受限投影', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page);
  const code = 'L210' + randomUUID().slice(0, 8).toUpperCase();
  await gradeFixture(page, code);
  await createRate(page, code);
  await menu(page);
  const header = (field: string) => page.locator('[role="columnheader"][data-field="' + field + '"]');
  for (const field of ['amount', 'minimum', 'guidance', 'maximum']) await expect(header(field)).toBeVisible();
  const query = page.getByRole('textbox', { name: '搜索职级编码或名称' });
  await query.fill(code);
  await expect(page.getByText(/输入已修改/)).toBeVisible();
  let reads = 0;
  page.on('request', r => { if (r.method() === 'GET' && new URL(r.url()).pathname === '/api/v1/compensation/grade-rates') reads++; });
  await header('frequency').hover();
  await header('frequency').getByRole('button', { name: '列操作' }).click();
  await page.getByRole('menuitem', { name: '筛选…' }).click();
  const panel = page.getByRole('dialog', { name: '列筛选' });
  await expect(panel.getByRole('combobox', { name: '列', exact: true })).toHaveText('约定频率');
  await choose(page, '值', '年');
  await panel.getByRole('button', { name: '取消' }).click();
  await expect(header('frequency')).toBeFocused();
  expect(reads).toBe(0);
  await more(page, '列筛选…');
  await choose(page, '列', '约定频率');
  await choose(page, '值', '月');
  await panel.getByRole('button', { name: '应用' }).click();
  await expect(page.getByRole('link', { name: code + ' 薪标验收职级' })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('q')).toBe(code);
  await more(page, '列筛选…');
  await choose(page, '列', '标准形式');
  await choose(page, '值', '连续薪带');
  await panel.getByRole('button', { name: '应用' }).click();
  await expect(page.getByRole('button', { name: '标准形式：连续薪带' })).toBeVisible();
  await expect(page.getByRole('button', { name: '约定频率：月' })).toBeVisible();
  await page.getByRole('button', { name: '编辑约定频率筛选' }).click();
  await panel.getByRole('button', { name: '清除条件' }).click();
  await panel.getByRole('button', { name: '应用' }).click();
  await expect(page.getByRole('button', { name: '约定频率：月' })).toHaveCount(0);
  expect(new URL(page.url()).searchParams.get('form')).toBe('RANGE');
  await withPolicy(page, async (where, mutate) => {
    mutate("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'maximum') WHERE " + where + " AND action='graderate.read'");
    await page.reload();
    await expect(page.getByRole('link', { name: code + ' 薪标验收职级' })).toBeVisible();
    await expect(header('maximum')).toHaveCount(0);
    await expect(header('minimum')).toBeVisible();
    await page.setViewportSize({ width: 800, height: 900 });
    await expect(page.getByRole('grid')).toContainText('指导值 12,500.00');
    await expect(page.getByRole('grid')).not.toContainText('15,000.00');
    await more(page, '列筛选…');
    await expect(panel.getByRole('combobox', { name: '列', exact: true })).toHaveText('标准形式');
  });
});

async function checkLogReturn(page: Page, path: string, recordId: string) {
  await page.getByRole('link', {name:'查看当次资料', exact:true}).first().click();
  await expect(page.getByText('正在查看只读历史资料', {exact:true})).toBeVisible();
  const source = new URL(page.url()).searchParams.get('sourceVersion');
  const link = page.locator('tbody[data-source-version="' + source + '"]').getByRole('link', {name:'查看当次资料', exact:true});
  const isDetail = (url: URL) => url.pathname === '/api/v1/' + path && url.searchParams.get('recordId') === recordId;
  let releaseDetail!: () => void;
  const released = new Promise<void>(resolve => { releaseDetail = resolve; });
  await page.route(isDetail, async route => {
    const response = await route.fetch();
    await released;
    await route.fulfill({response});
  }, {times:1});
  const returned = page.waitForResponse(response => isDetail(new URL(response.url())));
  try {
    await page.getByRole('button', {name:'返回变更日志', exact:true}).press('Enter');
    await expect(link).toBeFocused();
  } finally {
    releaseDetail();
  }
  expect((await returned).status()).toBe(200);
  await expect(page.getByRole('button', {name:'更多操作', exact:true})).toBeVisible();
  await expect(link).toBeFocused();
}

for (const kind of ['rate','plan'] as const) test('513 薪酬配置旧日志书签 '+kind,async({page})=>{
  await open(page);
  const code='C'+randomUUID().slice(0,7);
  const since='2026-01-01', future='2098-07-01', rate=kind==='rate';
  const root=rate?'compensation/grade-rates':'compensation/plans';
  const one=rate ? await postAwardFixture(page,root,{
    action:'CREATE',gradeId:(await seed308(page,'grade',undefined,{code})).id,currency:'CNY',frequency:'MONTH',unit:'PER_MONTH',effectiveDate:since,
    changes:{form:'RANGE',minimum:'10000',maximum:'15000',guidance:'12500'}
  }):await postAwardFixture(page,root,{
    action:'CREATE',code,effectiveDate:since,
    changes:{name:'一月计划'+code,scope:{mode:'ENTERPRISE'},components:[{id:randomUUID(),code:'ALLOW',name:'岗位津贴',nature:'ALLOWANCE',method:'FIXED',currency:'CNY',frequency:'MONTH',unit:'PER_MONTH',precision:2,amount:'300'}]}
  });
  const path=root+'/'+one.objectId, web='/settings/'+path;
  const after=await postAwardFixture(page,path,{action:'ADD',recordId:one.recordId,expectedVersion:one.sourceVersion,expectedRevision:one.revision,
    effectiveDate:future,changes:rate?{maximum:'16000'}:{name:'七月计划'+code}});
  await page.goto(web);
  const futureNode = page.getByRole('button', {name:future, exact:true});
  if (rate) {
    let releaseSelection!: () => void;
    const released = new Promise<void>(resolve => { releaseSelection = resolve; });
    const selectedRead = (url: URL) => url.pathname === '/api/v1/'+path && url.searchParams.get('recordId') === after.recordId;
    await page.route(selectedRead, async route => {
      const response = await route.fetch();
      await released;
      await route.fulfill({response});
    }, {times:1});
    const requested = page.waitForRequest(request => selectedRead(new URL(request.url())));
    try {
      await futureNode.click();
      await requested;
      await expect(page.getByRole('textbox', {name:'适用日期'})).toHaveCount(0);
      await expect(page.getByRole('button', {name:'更多操作'})).toHaveCount(0);
    } finally {
      releaseSelection();
    }
  } else {
    await futureNode.click();
  }
  await expect(page).toHaveURL(u=>u.searchParams.get('selectedRecordId')===after.recordId);
  const ordinary=page.url();
  if (rate) {
    await page.getByRole('textbox',{name:'适用日期'}).fill('2098-06-30');
    await page.getByRole('button',{name:'查看该日'}).click();
    await expect(page.getByText('制度业务日 2098-06-30（只读）')).toBeVisible();
    await expect(page.getByText('15,000.00',{exact:true})).toBeVisible();
    await expect(page.getByRole('button',{name:'更多操作'})).toHaveCount(0);
    await page.reload();
    await page.getByRole('button',{name:'返回当前记录'}).click();
    await expect(page.getByRole('button',{name:'查看该日'})).toBeFocused();
    await expect(page.getByText('16,000.00',{exact:true})).toBeVisible();
  }
  // Keep the real history response pending while the clerk selects another record.
  let signalReady!: () => void, releaseLog!: () => void;
  const logReady = new Promise<void>(resolve => { signalReady = resolve; });
  const release = new Promise<void>(resolve => { releaseLog = resolve; });
  await page.route(url => url.pathname === '/api/v1/'+path+'/history', async route => {
    const response = await route.fetch();
    signalReady();
    await release;
    await route.fulfill({ response });
  }, { times: 1 });
  await page.getByRole('tab',{name:'变更日志',exact:true}).click();
  await logReady;
  await page.getByRole('tab', { name: '基本资料', exact: true }).click();
  const firstRead = page.waitForResponse(response => {
    const url = new URL(response.url());
    return url.pathname === '/api/v1/'+path && url.searchParams.get('recordId') === one.recordId;
  });
  await page.getByRole('button', { name: since, exact: true }).click();
  await expect(page).toHaveURL(url => url.searchParams.get('selectedRecordId') === one.recordId);
  expect((await firstRead).status()).toBe(200);
  await expect(page.getByRole('button', { name: since, exact: true })).toHaveAttribute('aria-current', 'date');
  const lateLog = page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/'+path+'/history');
  releaseLog();
  expect((await lateLog).status()).toBe(200);
  await expect(page.getByRole('tab', { name: '基本资料' })).toHaveAttribute('aria-selected', 'true');
  await expect(page.getByRole('button', { name: since, exact: true })).toHaveAttribute('aria-current', 'date');
  await page.getByRole('button', { name: future, exact: true }).click();
  await page.getByRole('tab',{name:'变更日志',exact:true}).click();
  await expect(page).toHaveURL(u=>u.searchParams.get('selectedRecordId')===after.recordId&&u.searchParams.get('tab')==='history');
  const old=page.url();
  await checkLogReturn(page, path, after.recordId);
  await postAwardFixture(page,path,{action:'DELETE',recordId:after.recordId,expectedRevision:after.revision,expectedVersion:after.sourceVersion});
  const denied=await request(page,'GET','/api/v1/'+path+'?recordId='+after.recordId);
  expect(denied.status).toBe(404);
  const [retired] = await Promise.all([
    page.waitForResponse(response => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname === '/api/v1/'+path &&
        url.searchParams.get('recordId') === after.recordId;
    }, { timeout: 30_000 }),
    page.goto(ordinary),
  ]);
  expect(retired.status()).toBe(404);
  await expect(page.getByText('请重新选择需要办理的生效记录。')).toBeVisible();
  await expect(page.getByRole('button',{name:'更多操作',exact:true})).toHaveCount(0);
  const [history] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'GET' &&
      new URL(response.url()).pathname === '/api/v1/'+path+'/history', { timeout: 30_000 }),
    page.goto(old),
  ]);
  expect(history.status()).toBe(200);
  await expect(page.locator('tbody[data-source-version="'+after.sourceVersion+'"]')).toBeVisible();
  await expect(page).toHaveURL(u=>u.searchParams.get('selectedRecordId')===after.recordId&&u.searchParams.get('tab')==='history');
  await expect(page.getByRole('tab',{name:'变更日志'})).toHaveAttribute('aria-selected','true');
  await expect(page.getByRole('button',{name:'更多操作',exact:true})).toHaveCount(0);
  await page.getByRole('link',{name:'查看当次资料'}).first().click();
  await page.getByRole('button',{name:'返回变更日志'}).click();
  await page.getByRole('tab',{name:'基本资料'}).click();
  const before=(await request(page,'GET','/api/v1/'+path+'?recordId='+one.recordId)).body;
  expect(before.record.revision).toBe(one.revision);
  if(!rate) { expect(Number(before.record.components[0].amount)).toBe(300); expect(before.record.scope.mode).toBe('ENTERPRISE'); }
  await page.getByRole('button',{name:since,exact:true}).click();
  await page.getByRole('button',{name:'更多操作',exact:true}).click();
  await page.getByRole('menuitem',{name:'更正记录',exact:true}).click();
  await expect(page.getByRole('textbox',{name:'生效日期',exact:true})).toHaveValue(since);
  const f=page.getByRole('textbox',{name:rate?'上限':'计划名称',exact:true});
  if(rate)expect(Number((await f.inputValue()).replaceAll(',',''))).toBe(15000);
  else await expect(f).toHaveValue('一月计划'+code);
  await f.fill(rate?'15555':'旧书签更正'+code);
  if(!rate){
    await seed308(page,'grade',undefined,{code});
    await page.getByRole('button',{name:'编辑 岗位津贴',exact:true}).click();
    const amount=page.getByRole('textbox',{name:'固定金额',exact:true});
    expect(Number(await amount.inputValue())).toBe(300);
    await amount.fill('333');
    await page.getByRole('dialog').getByRole('button',{name:'应用',exact:true}).click();
    await page.getByRole('combobox',{name:'适用方式',exact:true}).click();
    await page.getByRole('option',{name:'指定范围',exact:true}).click();
    await page.getByRole('combobox',{name:'适用职级',exact:true}).fill(code);
    await page.getByRole('option',{name:new RegExp(code)}).click();
    await page.keyboard.press('Escape');
  }
  const [s]=await Promise.all([page.waitForResponse(r=>new URL(r.url()).pathname==='/api/v1/'+path&&r.request().method()==='POST'),page.getByRole('button',{name:'保存',exact:true}).click()]);
  expect(s.request().postDataJSON().recordId).toBe(one.recordId);
  expect(s.status()).toBe(200);
  const evidence = await writeEvidence(s);
  const current=await request(page,'GET','/api/v1/'+path+'?recordId='+one.recordId);
  expect(current.status).toBe(200);
  if(rate)expect(Number(current.body.record.maximum)).toBe(15555);
  else {
    expect(current.body.record.name).toBe('旧书签更正'+code);
    expect(Number(current.body.record.components.find((c:any)=>c.code==='ALLOW').amount)).toBe(333);
    expect(current.body.record.scope.mode).toBe('SELECTED');
    expect(current.body.record.scope.members.some((c:any)=>c.dimension==='grade')).toBe(true);
  }
  const authority = rate ? 'graderate' : 'compplan';
  await withPolicy(page, async (where, mutate) => {
    mutate("DELETE FROM access.subject_grant WHERE "+where+" AND action='"+authority+".history.read'");
    await page.goto(old);
    await expect(page.getByRole('button',{name:'更多操作',exact:true})).toHaveCount(0);
    await expect(page.getByRole('button',{name:since,exact:true})).toBeVisible();
    expect((await request(page,'GET','/api/v1/'+path+'/history')).status).toBe(403);
    mutate("DELETE FROM access.subject_grant WHERE "+where+" AND action='"+authority+".read'");
    await page.reload();
    await expect(page.getByRole('alert').first()).toBeVisible();
    await expect(page.getByRole('link',{name:'查看当次资料'})).toHaveCount(0);
    expect((await request(page,'GET','/api/v1/'+path)).status).toBe(404);
  });
  // Existing retained originals can outlive every current period. Model only this synthetic object's projection.
  expect(one.objectId).toMatch(/^[a-f0-9-]{36}$/);
  const table=rate?'grade_rate_period':'plan_period', owner=rate?'rate_id':'plan_id';
  database()("DELETE FROM compensation."+table+" WHERE "+owner+"='"+one.objectId+"'");
  await page.goto(old);
  await page.getByRole('link',{name:'查看当次资料'}).first().click();
  await page.getByRole('button',{name:'返回变更日志'}).click();
  await page.getByRole('tab',{name:'基本资料'}).click();
  await expect(page.getByText('当前没有可选记录。')).toBeVisible();
  await expect(page.getByRole('button',{name:'更多操作',exact:true})).toHaveCount(0);
  await test.info().attach('配置来源与目标',{contentType:'application/json',body:JSON.stringify({
    kind,objectId:one.objectId,selected:one.recordId,retired:after.recordId,originalVersion:after.sourceVersion,
    correctedRevision:current.body.record.revision,...evidence,
  })});
});
