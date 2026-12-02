import { randomUUID } from 'node:crypto';
import { test, expect, type Locator, type Page } from './fixtures';
import { open, choose } from './bu-support';
import { withPolicy } from './grants';
import { request, writeEvidence } from './dated-object-support';
import { action308, base308, click308, enter308, menu308, seed308, web308 } from './staffing308-support';
import { seedPosition } from './staffing312-support';
import { namedMenu308, labels308, type Kind308 } from './staffing308-support';
import { staffingPageSuite } from './staffing-page-suite';

staffingPageSuite(['jobfamily', 'job'], '308');

test('职务系列撤下英文名称后，列表、详情、更正和原来源使用主名称', async ({ page }) => {
  test.setTimeout(90_000);
  page.setDefaultNavigationTimeout(45_000);
  await open(page);
  const sample = await seed308(page, 'jobfamily');
  await menu308(page, 'jobfamily');
  await expect(page.getByRole('columnheader', { name: /英文名/ })).toHaveCount(0);
  await queryFamilies(page, sample.code);
  await page.getByRole('link', { name: sample.name, exact: true }).click();
  await expect(page.getByRole('heading', { name: sample.name, exact: true })).toBeVisible();
  await expect(page.locator('.object-detail-sheet')).not.toContainText('英文名称');
  const path = base308.jobfamily + '/' + sample.id;
  const current = (await request(page, 'GET', path)).body;
  const original = (await request(page, 'GET', path + '?sourceVersion=' + current.headSourceVersion)).body;
  expect(original.selectedRecord.name).toBe(sample.name);
  expect(original.selectedRecord).not.toHaveProperty('nameEn');
  expect(current.capabilities.readFields).not.toContain('nameEn');
  const rejected = await request(page, 'POST', path + '/records/' + current.selectedRecord.recordId + '/correct', {
    expectedSourceVersion: current.headSourceVersion,
    expectedRecordRevision: current.selectedRecord.revision,
    changes: { name: '不得部分保存', nameEn: null },
  }, randomUUID());
  expect(rejected.status).toBe(400);
  expect((await request(page, 'GET', path)).body.headSourceVersion).toBe(current.headSourceVersion);
  await action308(page, '更正记录');
  await expect(page.getByRole('textbox', { name: '名称', exact: true })).toHaveValue(sample.name);
  await expect(page.getByRole('textbox', { name: '英文名称', exact: true })).toHaveCount(0);
});

const familyList = base308.jobfamily;
const searchBox = (page: Page) => page.getByRole('textbox', { name: '搜索编码或名称' });
async function tabTo(page: Page, target: Locator) {
  for (let step = 0; step < 40; step++) {
    if (await target.evaluate(element => element.matches(':focus'))) return;
    await page.keyboard.press('Tab');
  }
  await expect(target).toBeFocused();
}

async function queryFamilies(page: Page, value: string) {
  await searchBox(page).fill(value);
  const loaded = page.waitForResponse(response => {
    const url = new URL(response.url());
    return response.request().method() === 'GET' && url.pathname === familyList && url.searchParams.get('q') === value;
  });
  await click308(page, page.getByRole('button', { name: '查询', exact: true }));
  expect((await loaded).status()).toBe(200);
  await expect(page.locator('.standard-page[aria-busy]')).toHaveAttribute('aria-busy', 'false');
}

test('308 重选当前职务菜单保留搜索草稿，浏览器后退恢复地址中的关键词', async ({ page }) => {
  await open(page, 'reader');
  await page.setViewportSize({ width: 640, height: 450 });
  await menu308(page, 'job');
  const search = searchBox(page);
  const keyword = 'DRAFT-' + randomUUID().slice(0, 7);
  await search.fill(keyword);
  const listResponse = (q: string | null) => page.waitForResponse(response => {
    const url = new URL(response.url());
    return response.request().method() === 'GET' && url.pathname === base308.job && url.searchParams.get('q') === q;
  });
  const reopened = listResponse(null);
  await menu308(page, 'job');
  expect((await reopened).status()).toBe(200);
  await expect(page.locator('.standard-page[aria-busy]')).toHaveAttribute('aria-busy', 'false');
  await expect(search).toHaveValue(keyword);
  const applied = listResponse(keyword);
  await click308(page, page.getByRole('button', { name: '查询', exact: true }));
  expect((await applied).status()).toBe(200);
  await expect(page).toHaveURL(url => url.searchParams.get('q') === keyword);
  const restored = listResponse(null);
  await page.goBack();
  expect((await restored).status()).toBe(200);
  await expect(search).toHaveValue('');
});

test('308 查询重查最新匹配，前进后退恢复已应用关键词', async ({ page }) => {
  await open(page);
  const tag = 'QUERY' + randomUUID().slice(0, 7), a = tag + 'A', b = tag + 'B';
  const first = await seed308(page, 'jobfamily', undefined, { code: a + '1' });
  const other = await seed308(page, 'jobfamily', undefined, { code: b + '1' });
  await menu308(page, 'jobfamily');
  await queryFamilies(page, a);
  await expect(page.getByRole('link', { name: first.name, exact: true })).toBeVisible();
  const second = await seed308(page, 'jobfamily', undefined, { code: a + '2' });
  await expect(page.getByRole('link', { name: second.name })).toHaveCount(0);
  const historyLength = await page.evaluate(() => history.length);
  await queryFamilies(page, a);
  expect(await page.evaluate(() => history.length)).toBe(historyLength);
  await expect(page.getByRole('link', { name: second.name, exact: true })).toBeVisible();
  await queryFamilies(page, b);
  await expect(page.getByRole('link', { name: other.name, exact: true })).toBeVisible();
  await searchBox(page).fill('尚未应用的输入');
  await page.goBack();
  await expect(searchBox(page)).toHaveValue(a);
  await expect(page.getByRole('link', { name: second.name, exact: true })).toBeVisible();
  await page.goForward();
  await expect(searchBox(page)).toHaveValue(b);
  await expect(page.getByRole('link', { name: other.name, exact: true })).toBeVisible();
});

test('308 筛选摘要可用键盘复开，取消保留条件与焦点', async ({ page }) => {
  await open(page);
  await menu308(page, 'jobfamily');
  await click308(page, page.getByRole('button', { name: '更多操作', exact: true }));
  await click308(page, page.getByRole('menuitem', { name: '列筛选…', exact: true }));
  await choose(page, '列', '状态');
  await choose(page, '值', '启用');
  await click308(page, page.getByRole('button', { name: '应用', exact: true }));
  const summary = page.getByRole('button', { name: '状态 等于 启用', exact: true });
  await expect(summary).toBeVisible();
  await tabTo(page, summary);
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog', { name: '列筛选', exact: true });
  await expect(dialog.getByRole('combobox', { name: '列', exact: true })).toHaveText('状态');
  await expect(dialog.getByRole('combobox', { name: '值', exact: true })).toHaveText('启用');
  await choose(page, '值', '停用');
  await page.keyboard.press('Escape');
  await expect(summary).toBeFocused();
  expect(new URL(page.url()).searchParams.get('filterValue')).toBe('active');
  await summary.press('Enter');
  await dialog.getByRole('button', { name: '清除条件' }).click();
  await dialog.getByRole('button', { name: '应用', exact: true }).click();
  await expect(page).toHaveURL(url => !url.searchParams.has('filterField'));
  await expect(summary).toHaveCount(0);
});

test('308 新建取消只确认一次，继续编辑保留输入，放弃零写', async ({ page }) => {
  await open(page);
  await menu308(page, 'jobfamily');
  await click308(page, page.getByRole('link', { name: '新建', exact: true }));
  const code = page.getByRole('textbox', { name: '编码', exact: true });
  const name = page.getByRole('textbox', { name: '名称', exact: true });
  await code.fill('DISCARD');
  await name.fill('准备放弃的系列');
  let writes = 0;
  page.on('request', req => { if (req.method() === 'POST' && new URL(req.url()).pathname === familyList) writes++; });
  const cancel = page.getByRole('button', { name: '取消', exact: true });
  const dialog = page.getByRole('dialog', { name: '尚有未保存修改' });
  await cancel.click();
  await dialog.getByRole('button', { name: '继续编辑' }).click();
  await expect(code).toHaveValue('DISCARD');
  await expect(name).toHaveValue('准备放弃的系列');
  await cancel.click();
  await dialog.getByRole('button', { name: '放弃修改' }).click();
  await expect(page).toHaveURL(url => url.pathname === web308.jobfamily);
  await expect(searchBox(page)).toBeVisible();
  await expect(dialog).toHaveCount(0);
  expect(writes).toBe(0);
});

test('308 桌面读者以受限名称打开详情并返回原行，单一资料区直接呈现', async ({ page }) => {
  await open(page);
  const sample = await seed308(page, 'jobfamily', undefined, { name: '仅管理员可读的系列名称' });
  await page.context().clearCookies();
  await open(page, 'reader');
  await withPolicy(page, async (where, mutate) => {
    mutate("DELETE FROM access.subject_grant WHERE " + where + " AND action='jobfamily.history.read'");
    mutate("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'name') WHERE " + where + " AND action='jobfamily.read'");
    await menu308(page, 'jobfamily');
    await queryFamilies(page, sample.code);
    const row = page.getByRole('row').filter({ has: page.getByRole('gridcell', { name: sample.code.toUpperCase(), exact: true }) });
    const link = row.getByRole('link', { name: '查看详情', exact: true });
    await expect(page.getByRole('columnheader', { name: '名称', exact: true })).toHaveCount(0);
    await expect(page.getByText(sample.name)).toHaveCount(0);
    await tabTo(page, link);
    await page.keyboard.press('Enter');
    await expect(page.locator('.object-detail-sheet')).toContainText(sample.code.toUpperCase());
    await expect(page.getByRole('tablist')).toHaveCount(0);
    await expect(page.getByRole('tabpanel')).toHaveCount(0);
    await expect(page.getByText(sample.name)).toHaveCount(0);
    await page.getByRole('link', { name: '返回列表', exact: true }).click();
    await expect(link).toBeFocused();
    mutate("DELETE FROM access.subject_grant WHERE " + where + " AND action='jobfamily.read'");
    const denied = page.waitForResponse(r => r.status() === 403 && new URL(r.url()).pathname === familyList);
    await click308(page, page.getByRole('button', { name: '查询', exact: true }));
    await denied;
    await expect(page.locator('.list-pager')).toContainText('尚无查询结果');
    await expect(searchBox(page)).toHaveValue('');
    await expect(link).toHaveCount(0);
  });
});

test('308 两页并发更正必须重读原记录并显式保存获权草稿', async ({ page }) => {
  await open(page);
  const sample = await seed308(page, 'jobfamily');
  const peer = await page.context().newPage();
  await peer.goto('/');
  for (const editor of [page, peer]) {
    await enter308(editor, sample);
    await action308(editor, '更正记录');
  }
  const description = page.getByRole('textbox', { name: '说明', exact: true });
  const name = page.getByRole('textbox', { name: '名称', exact: true });
  await name.fill('曾经编辑');
  await name.fill(sample.name);
  await description.fill('我保留的说明');
  await peer.getByRole('textbox', { name: '名称', exact: true }).fill('另一页保存的名称');
  await peer.getByRole('textbox', { name: '说明', exact: true }).fill('另一页保存的说明');
  await peer.getByRole('button', { name: '保存', exact: true }).click();
  await expect(peer.getByRole('heading', { name: '另一页保存的名称', exact: true })).toBeVisible();
  const detailPath = familyList + '/' + sample.id;
  const before = (await request(peer, 'GET', detailPath)).body;
  await page.bringToFront();
  const writes: { expectedSourceVersion: string; changes: Record<string, string> }[] = [];
  page.on('request', req => { if (req.method() === 'POST' && new URL(req.url()).pathname.endsWith('/correct')) writes.push(req.postDataJSON()); });
  const save = page.getByRole('button', { name: '保存', exact: true });
  await save.click();
  const recheck = page.getByRole('button', { name: '重新核对当前资料' });
  await expect(recheck).toBeFocused();
  await expect(save).toBeDisabled();
  await expect(description).toHaveValue('我保留的说明');
  // A failed reread must neither discard the draft nor permit a stale write.
  const readRoute = '**' + detailPath + '?selectedRecordId=*';
  await page.route(readRoute, route => route.abort('failed'), { times: 1 });
  await recheck.press('Enter');
  await expect(recheck).toBeEnabled();
  await expect(page.locator('#staffing-error')).toContainText('网络连接失败，请重试');
  await expect(recheck).toBeFocused();
  await expect(description).toHaveValue('我保留的说明');
  await expect(save).toBeDisabled();
  const reload = page.waitForRequest(req => req.method() === 'GET' && new URL(req.url()).pathname === detailPath);
  await recheck.press('Enter');
  expect(new URL((await reload).url()).searchParams.get('selectedRecordId')).toBe(before.selectedRecord.recordId);
  await expect(name).toHaveValue('另一页保存的名称');
  await expect(description).toHaveValue('我保留的说明');
  await expect(page.getByText('另一页保存的说明', { exact: true })).toBeVisible();
  expect(writes).toHaveLength(1);
  await save.click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  const after = (await request(peer, 'GET', detailPath)).body;
  expect(after.selectedRecord).toMatchObject({ recordId: before.selectedRecord.recordId, name: '另一页保存的名称', description: '我保留的说明' });
  expect(writes).toHaveLength(2);
  expect(writes[0].expectedSourceVersion).not.toBe(before.headSourceVersion);
  expect(writes[1]).toMatchObject({ expectedSourceVersion: before.headSourceVersion });
  expect(writes[1].changes).toEqual({ description: '我保留的说明' });
  await peer.close();
});

test('308 冲突重读时字段失权只保留其余获权输入', async ({ page }) => {
  await open(page);
  const sample = await seed308(page, 'jobfamily');
  const path = familyList + '/' + sample.id;
  await enter308(page, sample);
  await action308(page, '更正记录');
  await page.getByRole('textbox', { name: '说明', exact: true }).fill('即将失权的说明');
  await page.getByRole('textbox', { name: '名称', exact: true }).fill('有权保存的名称');
  const original = (await request(page, 'GET', path)).body;
  const result = await request(page, 'POST', path + '/records/' + original.selectedRecord.recordId + '/correct', {
    expectedSourceVersion: original.headSourceVersion, expectedRecordRevision: original.selectedRecord.revision,
    changes: { name: '已保存的新名称' },
  }, randomUUID());
  expect(result.body.outcome).toBe('accepted');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  const recheck = page.getByRole('button', { name: '重新核对当前资料' });
  await expect(recheck).toBeVisible();
  await withPolicy(page, async (where, mutate) => {
    mutate("UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'description') WHERE " + where + " AND action='jobfamily.read'");
    await recheck.click();
    await expect(page.getByRole('textbox', { name: '说明', exact: true })).toHaveCount(0);
    await expect(page.getByText('即将失权的说明', { exact: true })).toHaveCount(0);
    await expect(page.getByRole('textbox', { name: '名称', exact: true })).toHaveValue('有权保存的名称');
    const sent = page.waitForRequest(req => req.method() === 'POST' && new URL(req.url()).pathname.endsWith('/correct'));
    await page.getByRole('button', { name: '保存', exact: true }).click();
    expect((await sent).postDataJSON().changes).toEqual({ name: '有权保存的名称' });
    await expect(page.locator('.object-form')).toHaveCount(0);
  });
  const saved = (await request(page, 'GET', path)).body.selectedRecord;
  expect(saved.description).toBe(original.selectedRecord.description);
  expect(saved.name).toBe('有权保存的名称');
});

test('308 冲突重读时原记录已删除，草稿不会落到回退记录', async ({ page }) => {
  await open(page);
  const sample = await seed308(page, 'jobfamily');
  const path = familyList + '/' + sample.id;
  const first = (await request(page, 'GET', path)).body;
  const added = await request(page, 'POST', path + '/records', {
    expectedSourceVersion: first.headSourceVersion, anchorRecordId: first.selectedRecord.recordId,
    effectiveDate: '2026-01-02', operationType: 'CHANGE', operationReason: 'NAME_ADJUSTMENT',
    changes: { name: '等待更正的记录' },
  }, randomUUID());
  expect(added.body.outcome).toBe('accepted');
  await enter308(page, { ...sample, name: '等待更正的记录' });
  await action308(page, '更正记录');
  await page.getByRole('textbox', { name: '说明', exact: true }).fill('已删除记录的草稿');
  const target = (await request(page, 'GET', path + '?selectedRecordId=' + added.body.selectedRecordId)).body;
  const removed = await request(page, 'POST', path + '/records/' + target.selectedRecord.recordId + '/delete', {
    expectedSourceVersion: target.headSourceVersion, expectedRecordRevision: target.selectedRecord.revision,
  }, randomUUID());
  expect(removed.body.outcome).toBe('accepted');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await page.getByRole('button', { name: '重新核对当前资料' }).click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  await expect(page.getByText('已删除记录的草稿')).toBeVisible();
  await expect(page.getByRole('button',{name:'保存',exact:true})).toHaveCount(0);
  const current = (await request(page, 'GET', path)).body;
  expect(current.selectedRecord.recordId).toBe(first.selectedRecord.recordId);
  expect(current.selectedRecord.description).toBe(first.selectedRecord.description);
  expect(current.headSourceVersion).toBe(removed.body.sourceVersion);
});

test('408 未来系列只改说明，保存后离开仍可按原回执查看', async ({page}) => {
  await open(page);
  const sample = await seed308(page, 'jobfamily');
  const path = base308.jobfamily + '/' + sample.id;
  await enter308(page, sample);
  await action308(page, '新增记录');
  await page.getByLabel('生效日期').and(page.locator('input')).fill('2099-12-17');
  await page.getByRole('textbox', {name:'名称',exact:true}).fill('未来 ' + sample.code);
  await page.getByRole('button',{name:'保存',exact:true}).click();
  await expect(page.getByRole('heading',{name:'未来 ' + sample.code,exact:true})).toBeVisible();
  await action308(page, '更正记录');
  await page.getByRole('textbox',{name:'说明',exact:true}).fill('仅更正这个未来日的说明');
  let release!: () => void;
  const wait = new Promise<void>(resolve => { release = resolve; });
  let accepted!: (value: {sourceVersion:string; selectedRecordId:string}) => void;
  const receipt = new Promise<{sourceVersion:string; selectedRecordId:string}>(resolve => { accepted = resolve; });
  await page.route('**' + path + '/records/*/correct', async route => {
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    accepted(await response.json());
    await wait;
    await route.fulfill({response});
  }, {times:1});
  try {
    await page.getByRole('button',{name:'保存',exact:true}).click();
    const saved = await receipt;
    const delayed = page.waitForResponse(r => r.request().method()==='POST' && r.url().endsWith('/correct'));
    await page.getByRole('link',{name:'返回列表',exact:true}).click();
    await page.getByRole('button',{name:'离开此页',exact:true}).click();
    await expect(page.getByRole('heading',{name:'职务系列',exact:true})).toBeVisible();
    release();
    await (await delayed).finished();
    const current = (await request(page,'GET',path+'?selectedRecordId='+saved.selectedRecordId)).body;
    expect(current.selectedRecord.effectiveDate).toBe('2099-12-17');
    expect((await request(page,'POST',path+'/records/'+saved.selectedRecordId+'/correct',{
      expectedSourceVersion:saved.sourceVersion,expectedRecordRevision:current.selectedRecord.revision,
      changes:{description:'下一笔独立更正'},
    },randomUUID())).status).toBe(200);
    await page.getByRole('button',{name:'查看保存结果',exact:true}).click();
    await expect(page.getByText('正在查看只读历史资料',{exact:true})).toBeVisible();
    expect(new URL(page.url()).searchParams.get('sourceVersion')).toBe(saved.sourceVersion);
    expect(new URL(page.url()).searchParams.get('selectedRecordId')).toBe(saved.selectedRecordId);
    await expect(page.getByText('仅更正这个未来日的说明',{exact:true})).toBeVisible();
  } finally {release();}
});

test('408 受限经办从系列菜单更正停用日只得到获权字段', async ({ page }) => {
  await open(page);
  const sample = await seed308(page, 'jobfamily');
  const path = base308.jobfamily + '/' + sample.id;
  const first = (await request(page, 'GET', path)).body;
  const stopped = await request(page, 'POST', path + '/deactivate', {
    expectedSourceVersion: first.headSourceVersion, anchorRecordId: first.selectedRecord.recordId,
    effectiveDate: '2026-02-01', operationType: 'DEACTIVATE',
  }, randomUUID());
  expect(stopped.status).toBe(200);
  await withPolicy(page, async (where, mutate) => {
    mutate("UPDATE access.subject_grant SET read_fields=array_remove(array_remove(read_fields,'operationType'),'status') WHERE " + where + " AND action='jobfamily.read'");
    await enter308(page, sample);
    await action308(page, '更正记录');
    const form = page.locator('.object-form');
    await expect(form.getByText('操作类型', { exact: true })).toHaveCount(0);
    await expect(form.getByRole('textbox', { name: '名称', exact: true })).toHaveCount(0);
    await expect(form.getByLabel('生效日期').and(page.locator('input'))).toHaveValue('2026-02-01');
    await page.getByRole('button', { name: '取消编辑', exact: true }).click();
    await expect(page.getByRole('button', { name: '更多操作', exact: true })).toBeFocused();
    expect((await request(page, 'GET', path)).body.headSourceVersion).toBe(stopped.body.sourceVersion);
  });
});

const kinds=[...Object.keys(base308),'position'] as (Kind308|'position')[];
for(const kind of kinds) test('513 职务资料原件返回及重选 '+kind,async({page})=>{
  const since='2026-01-01', future='2098-07-01';
  await open(page);
  const family=['position','job'].includes(kind) ? (await seed308(page,'jobfamily')).id : undefined;
  const obj=kind==='position'? await seedPosition(page,'position',family!): await seed308(page,kind,family);
  const api=(kind==='position'?'/api/v1/positions':base308[kind])+'/'+obj.id;
  const webPath=kind==='position'?'/settings/staffing/positions':web308[kind];
  const label=kind==='position'?'岗位':labels308[kind];
  const early=await request(page,'GET',api);
  expect(early.status).toBe(200);
  const original=early.body.selectedRecord.recordId;
  expect(early.body.selectedRecord.effectiveDate).toBe(since);
  const secondName='七月样本'+obj.code;
  const add=await request(page,'POST',api+'/records',{
    expectedSourceVersion:early.body.headSourceVersion,anchorRecordId:original,effectiveDate:future,
    operationType:'CHANGE',...(kind==='position'?{operationReason:'NAME_ADJUSTMENT'}:{}),
    changes:{name:secondName}},randomUUID());
  expect(add.status,add.body.message).toBe(200);
  const next=add.body.selectedRecordId;
  expect(next).not.toBe(original);
  await namedMenu308(page,label,'职务配置',webPath);
  await page.getByRole('textbox',{name:'搜索编码或名称',exact:true}).fill(obj.code);
  await page.getByRole('button',{name:'查询',exact:true}).click();
  await page.getByRole('link',{name:obj.name,exact:true}).first().click();
  await page.getByRole('button',{name:future,exact:true}).click();
  await expect(page).toHaveURL(u=>u.searchParams.get('selectedRecordId')===next);
  await expect(page.getByRole('heading',{level:1,name:secondName})).toBeVisible();
  const bookmark=page.url();
  await page.getByRole('tab',{name:'变更日志',exact:true}).click();
  const sourceLink=page.locator('a').filter({hasText:'查看当次资料'}).and(page.locator('a[href*="sourceVersion='+add.body.sourceVersion+'"][href*="selectedRecordId='+next+'"]')).first();
  const originalAddress=await sourceLink.getAttribute('href');
  await sourceLink.click();
  await expect(page.getByRole('heading',{level:1,name:secondName})).toBeVisible();
  await expect(page.getByRole('button',{name:'更多操作',exact:true})).toHaveCount(0);
  await page.getByRole('button',{name:'返回当前资料',exact:true}).click();
  await expect(page).toHaveURL(u=>!u.searchParams.has('sourceVersion')&&u.searchParams.get('selectedRecordId')===next);
  await expect(page.getByRole('button',{name:future,exact:true})).toHaveAttribute('aria-current','date');
  await action308(page,'更正记录');
  const field=page.getByRole('textbox',{name:'名称',exact:true});
  await expect(field).toHaveValue(secondName);
  await page.getByRole('button',{name:'取消编辑',exact:true}).click();
  const sourceOnly = new URL(bookmark);
  sourceOnly.search = new URLSearchParams({ sourceVersion: early.body.headSourceVersion }).toString();
  await page.goto(sourceOnly.href);
  await expect(page.getByRole('heading', { level: 1, name: obj.name, exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '更多操作', exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: '返回当前资料', exact: true }).click();
  await expect(page).toHaveURL(url => !url.searchParams.has('sourceVersion') && url.searchParams.get('selectedRecordId') === original);
  await expect(page.getByRole('button', { name: since, exact: true })).toHaveAttribute('aria-current', 'date');
  const head=(await request(page,'GET',api+'?selectedRecordId='+next)).body;
  const moved=await request(page,'POST',api+'/records/'+next+'/redate',{
    expectedSourceVersion:head.headSourceVersion, expectedRecordRevision:head.selectedRecord.revision,newEffectiveDate:'2098-07-02',
  },randomUUID());
  expect(moved.status,moved.body.message).toBe(200);
  await page.goto(originalAddress!);
  await page.getByRole('button',{name:'返回当前资料',exact:true}).click();
  await expect(page.getByRole('button',{name:'2098-07-02',exact:true})).toHaveAttribute('aria-current','date');
  const selected=(await request(page,'GET',api+'?selectedRecordId='+next)).body;
  const removed=await request(page,'POST',api+'/records/'+next+'/delete',{
    expectedSourceVersion:selected.headSourceVersion,expectedRecordRevision:selected.selectedRecord.revision},randomUUID());
  expect(removed.status,removed.body.message).toBe(200);
  const retained=(await request(page,'GET',api+'?selectedRecordId='+original)).body.selectedRecord;
  const stale=(await request(page,'GET',api+'?selectedRecordId='+next)).body;
  expect(stale.selectionMissing).toBe(true);
  expect(stale.selectedRecord).toBeNull();
  expect(stale.capabilities.actions.CORRECT).toBe(false);
  const missingPast=(await request(page,'GET',api+'?sourceVersion='+early.body.headSourceVersion+'&selectedRecordId='+next)).body;
  expect(missingPast.selectedRecord).toBeNull();
  expect(missingPast.timeline[0].recordId).toBe(original);
  await page.goto(bookmark);
  await expect(page.getByText('所选记录不在这份时间轴中，请重新选择。')).toBeVisible();
  await expect(page.getByRole('button',{name:'更多操作'})).toHaveCount(0);
  const untouched=(await request(page,'GET',api+'?selectedRecordId='+original)).body;
  expect(untouched.selectedRecord.revision).toBe(retained.revision);
  await page.getByRole('button',{name:since,exact:true}).click();
  await action308(page,'更正记录');
  await expect(field).toHaveValue(obj.name);
  const changed='旧书签更正验证'+obj.code;
  await field.fill(changed);
  const [sent]=await Promise.all([page.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname===api+'/records/'+original+'/correct'),page.getByRole('button',{name:'保存',exact:true}).click()]);
  expect(sent.status()).toBe(200);
  const evidence = await writeEvidence(sent);
  expect(sent.request().postDataJSON().expectedRecordRevision).toBe(retained.revision);
  const result=(await request(page,'GET',api+'?selectedRecordId='+original)).body;
  expect(result.selectedRecord.name).toBe(changed);
  expect(result.timeline).toHaveLength(1);
  const past=(await request(page,'GET',api+'?sourceVersion='+add.body.sourceVersion+'&selectedRecordId='+next)).body;
  expect(past.readOnly).toBe(true);
  expect(past.selectedRecord.name).toBe(secondName);
  const replacement = await request(page, 'POST', api+'/records', {
    expectedSourceVersion: result.headSourceVersion, anchorRecordId: original, effectiveDate: '2098-07-02',
    operationType: 'CHANGE', ...(kind === 'position' ? { operationReason: 'NAME_ADJUSTMENT' } : {}),
    changes: { name: '同日另建'+obj.code },
  }, randomUUID());
  expect(replacement.status).toBe(200);
  expect(replacement.body.selectedRecordId).not.toBe(next);
  const replacementQuery = api+'?selectedRecordId='+replacement.body.selectedRecordId;
  const beforeReturn = (await request(page, 'GET', replacementQuery)).body.selectedRecord;
  await page.goto(originalAddress!);
  const originalTarget = page.waitForResponse(response => {
    const url = new URL(response.url());
    return url.pathname === api && !url.searchParams.has('sourceVersion') && url.searchParams.get('selectedRecordId') === next;
  });
  await page.getByRole('button', { name: '返回当前资料', exact: true }).click();
  expect(await (await originalTarget).json()).toMatchObject({ selectionMissing: true, selectedRecord: null });
  await expect(page.getByText('所选记录不在这份时间轴中，请重新选择。')).toBeVisible();
  await expect(page.getByRole('button', { name: '更多操作' })).toHaveCount(0);
  expect((await request(page, 'GET', replacementQuery)).body.selectedRecord.revision).toBe(beforeReturn.revision);
  await test.info().attach('记录定位与回读',{contentType:'application/json',body:JSON.stringify({kind,original,next,retainedRevision:retained.revision,correctedRevision:result.selectedRecord.revision,oldSource:add.body.sourceVersion,...evidence})});
});
