import { checkMiddleDelete, checkCatalogCorrection, checkCatalogPermissions, checkCatalogReceipt } from './delete-history-support';
import { randomUUID } from 'node:crypto';
import { test, expect, openMoreActions, deferAutomaticConfirmation } from './fixtures';
import { open, choose, select } from './bu-support';
import { checkAdoptedLabelOnDelete, checkFutureReceipt, request } from './dated-object-support';
import { menu308 } from './staffing308-support';
import { withPolicy } from './grants';
import { create, detail, menu, root } from './legal-entity206-support';

test.describe.configure({ timeout: 90000 });
for (const [country, category, code] of [['中国', '法人组织', 'legal_person'], ['香港', '分支机构', 'branch'], ['台湾', '非法人组织', 'unincorporated'], ['美国', '其他组织', 'other']]) {
  test(`法律实体206 ${category} ${country}正常菜单和独立历史`, async ({ page }) => {
    await open(page); await create(page, country, category); const before = await detail(page);
    expect(before.selectedRecord.subjectType).toBe(code); expect(before.selectedRecord.registrationNumber).toBe('00100');
    await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
    await expect(page.getByRole('textbox', { name: '登记类型', exact: true })).toHaveValue('登记证');
    await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('000aB');
    await page.getByRole('button', { name: '保存', exact: true }).click(); await expect(page.locator('.object-form')).toHaveCount(0);
    const after = await detail(page); expect(after.selectedRecord.registrationNumber).toBe('000aB'); expect(after.selectedRecord.adoptionDate).toBe('2020-01-01');
    const old = await request(page, 'GET', `/api/v1/legal-entities/${before.id}?sourceVersion=${before.headSourceVersion}`); expect(old.body.selectedRecord.registrationNumber).toBe('00100');
    await page.getByRole('tab', { name: /变更日志/ }).click(); await expect(page.locator('#legalentity-history-panel').getByText('000aB', { exact: true }).first()).toBeVisible();
  });
}

test('法律实体206 登记半对定位、完整清空与未保存保护', async ({ page }) => {
  await open(page); await create(page); const before = await detail(page);
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page.getByText('登记类型和登记号码须同时填写或同时清空', { exact: false }).first()).toBeVisible();
  await expect(page.getByRole('textbox', { name: '登记类型', exact: true })).toHaveValue('登记证');
  expect((await detail(page)).headSourceVersion).toBe(before.headSourceVersion);
  await page.getByRole('textbox', { name: '登记类型', exact: true }).fill('');
  await page.getByRole('button', { name: '保存', exact: true }).click(); await expect(page.locator('.object-form')).toHaveCount(0);
  expect((await detail(page)).selectedRecord.registrationNumber).toBeNull();
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  await page.getByRole('textbox', { name: '设立单位说明', exact: true }).fill('未保存草稿');
  await page.getByRole('button', { name: '取消编辑', exact: true }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.getByRole('button', { name: '继续编辑', exact: true }).click();
  await expect(page.getByRole('textbox', { name: '设立单位说明', exact: true })).toHaveValue('未保存草稿');
});

test('法律实体206 国家候选失败保留资料并允许不变引用更正', async ({ page }) => {
  await open(page); await create(page); const before = await detail(page);
  await page.route('**/api/v1/legal-entities/reference-context', route => route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ code: 'SERVICE_UNAVAILABLE', message: '候选暂不可用' }) }));
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  await expect(page.getByText('候选暂不可用', { exact: true })).toBeVisible();
  await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('000new');
  await page.getByRole('button', { name: '保存', exact: true }).click(); await expect(page.locator('.object-form')).toHaveCount(0);
  const after = await detail(page); expect(after.selectedRecord.countryRegionId).toBe(before.selectedRecord.countryRegionId); expect(after.selectedRecord.registrationNumber).toBe('000new');
});

test('法律实体206 丢响应查回原提交且不重复来源', async ({ page }) => {
  await deferAutomaticConfirmation(page); await open(page); await create(page); const before = await detail(page);
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click(); await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('000lost');
  let lost = true, saved: any;
  await page.route('**/api/v1/legal-entities/*/records/*/correct', async route => { const response = await route.fetch(); if (lost) { lost = false; saved = await response.json(); await route.abort('failed'); } else await route.fulfill({ response }); });
  await page.getByRole('button', { name: '保存', exact: true }).click(); await expect(page.getByRole('button', { name: '重试保存', exact: true })).toBeVisible();
  await page.getByRole('button', { name: '重试保存', exact: true }).click(); await expect(page.locator('.object-form')).toHaveCount(0);
  const after = await detail(page); expect(after.headSourceVersion).toBe(saved.sourceVersion); expect(after.selectedRecord.registrationNumber).toBe('000lost');
  expect((await request(page, 'GET', `/api/v1/legal-entities/${before.id}/changes`)).body.total).toBe(2);
});

test('法律实体206 查询者菜单、完整条件导航、选择与CSV', async ({ page }) => {
  await open(page); const prefix = `CSV206-${Date.now()}`;
  const countries = (await request(page, 'GET', '/api/v1/country-regions?q=US')).body.items; const country = countries.find((v: any) => v.code === 'US');
  for (let i = 0; i < 23; i++) {
    const saved = await request(page, 'POST', '/api/v1/legal-entities', { code: `${prefix}-${String(i).padStart(2, '0')}`, name: `${prefix}主体${i}`, countryRegionId: country.id, subjectType: 'branch', registrationType: '登记证', registrationNumber: `00${i}`, effectiveDate: '2020-01-01', operationType: 'CREATE', operationReason: 'NEW_LEGAL_ENTITY' }, randomUUID()); expect(saved.status).toBe(201);
  }
  await page.context().clearCookies(); await open(page, 'reader'); await menu(page); await expect(page.getByRole('link', { name: '新建', exact: true })).toHaveCount(0);
  await page.getByRole('textbox', { name: '搜索编码或名称', exact: true }).fill(prefix); await page.getByRole('button', { name: '查询', exact: true }).click();
  await expect(page.getByRole('link', { name: `${prefix}主体0`, exact: true })).toBeVisible(); await page.getByRole('link', { name: `${prefix}主体0`, exact: true }).click();
  await expect(page.getByRole('button', { name: '新增记录', exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: '下一个对象', exact: true }).click(); await expect.poll(async () => (await detail(page)).code).toBe(`${prefix}-01`);
  await page.getByRole('link', { name: '返回列表', exact: true }).click(); await expect(page.getByRole('textbox', { name: '搜索编码或名称', exact: true })).toHaveValue(prefix);
  await page.getByRole('checkbox', { name: '全选查询结果', exact: true }).check();
  const downloaded = page.waitForEvent('download'); await page.getByRole('button', { name: /导出所选/ }).click(); const file = await downloaded;
  expect(file.suggestedFilename()).toMatch(/chnhcm-legal-entities/); const stream = await file.createReadStream(); let csv = ''; for await (const chunk of stream!) csv += chunk;
  expect(csv).toContain('登记号码'); expect(csv).toContain('分支机构'); expect(csv.split('\r\n').filter(Boolean)).toHaveLength(24);
  const grid = page.getByRole('grid', { name: '法律实体列表', exact: true });
  await page.locator('.MuiDataGrid-virtualScroller').hover();
  await page.mouse.wheel(0, 3000);
  await grid.getByRole('link', { name: `${prefix}主体19`, exact: true }).click();
  await page.getByRole('button', { name: '下一个对象', exact: true }).click();
  await expect(page.getByRole('navigation', { name: '对象导航' })).toContainText('21 / 23');
  await page.getByRole('link', { name: '返回列表', exact: true }).click();
  await expect(grid.getByRole('link', { name: `${prefix}主体20`, exact: true })).toBeFocused();
  await expect(page).toHaveURL(url => url.searchParams.get('q') === prefix && url.searchParams.get('page') === '2');
});

test('法律实体206 资料、停选与记录日志', async ({ page }) => {
    test.setTimeout(180000);
    await open(page);
    await create(page, '澳门');
    await page.getByRole('button', { name: '新增记录', exact: true }).click();
    await page.locator('#record-date').fill('2021-01-01');
    await page.getByRole('textbox', { name: '法律实体名称', exact: true }).fill('法律实体后继独立资料');
    await expect(page.getByRole('combobox',{name:'操作原因'})).toHaveCount(0);
    await page.getByRole('button', { name: '保存', exact: true }).click();
    await expect(page.locator('.object-form')).toHaveCount(0);
    await select(page, '2021-01-01');
    await openMoreActions(page);
    await page.getByRole('menuitem', { name: '停止选用', exact: true }).click();
    await page.locator('#record-date').fill('2022-01-01');
    await page.getByRole('button', { name: '确认停止选用', exact: true }).click();
    await expect(page.locator('.object-form')).toHaveCount(0);
    await select(page, '2022-01-01');
    await openMoreActions(page);
    await expect(page.getByRole('menuitem',{name:'重新启用法律实体'})).toHaveCount(0);
    await page.keyboard.press('Escape');
    const after = await detail(page);
    expect(after.selectedRecord.state).toBe('inactive');
    await openMoreActions(page);
    await page.getByRole('menuitem',{name:'删除记录',exact:true}).click();
    await page.getByRole('button',{name:'确认删除',exact:true}).click();
    await expect(page.locator('.object-form')).toHaveCount(0);
    expect((await detail(page)).selectedRecord.state).toBe('active');
    await page.getByRole('tab', { name: '变更日志', exact: true }).click();
    await page.getByRole('button', { name: '变更字段列菜单', exact: true }).click();
    await page.getByRole('menuitem', { name: '筛选…', exact: true }).click();
    const filter = page.getByRole('dialog', { name: '列筛选', exact: true });
    const value = filter.getByRole('combobox', { name: '值', exact: true });
    await value.press('ArrowDown');
    const options = page.getByRole('listbox');
    const statusOption = options.getByRole('option', { name: '状态', exact: true });
    await expect(statusOption).toBeVisible();
    await page.keyboard.press('Home');
    for (const label of await options.getByRole('option').allTextContents()) {
      if (label === '状态') break;
      await page.keyboard.press('ArrowDown');
    }
    await expect(statusOption).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(options).toBeHidden();
    await expect(value).toHaveText('状态');
    const [filtered] = await Promise.all([
      page.waitForResponse(response => {
        const url = new URL(response.url());
        return response.request().method() === 'GET' && url.pathname === `/api/v1/legal-entities/${after.id}/changes`
          && url.searchParams.get('filterField') === 'changedField' && url.searchParams.get('filterOperator') === 'is'
          && url.searchParams.get('filterValue') === 'status';
      }),
      filter.getByRole('button', { name: '应用', exact: true }).click(),
    ]);
    expect(filtered.status()).toBe(200);
    await expect(page.getByRole('button', { name: '变更字段 等于 状态', exact: true })).toBeVisible();

});
for (const role of ['admin', 'reader'])
    test(`法律实体206 ${role}列表筛选和正常菜单`, async ({ page }) => { await open(page, role); await menu(page); if (role === 'reader') await expect(page.getByRole('link', { name: '新建', exact: true })).toHaveCount(0); else await expect(page.getByRole('link', { name: '新建', exact: true })).toBeEnabled(); await expect(page.getByRole('combobox', { name: '国家/地区', exact: true })).toBeVisible(); });

test('408 法律实体十六日误停后保留十七日的独立资料', async ({page}) => {
  await open(page);
  await create(page,'澳门');
  await openMoreActions(page);
  await expect(page.getByRole('menuitem',{name:'插入停用与重新启用'})).toHaveCount(0);
  await page.getByRole('menuitem',{name:'停止选用',exact:true}).click();
  await page.locator('#record-date').fill('2026-12-16');
  await page.getByRole('button',{name:'确认停止选用',exact:true}).click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  await select(page,'2026-12-16');
  await page.getByRole('button',{name:'新增记录',exact:true}).click();
  await page.locator('#record-date').fill('2026-12-17');
  await page.getByRole('textbox',{name:"法律实体名称",exact:true}).fill('十七日的独立资料');
  await page.getByRole('button',{name:'保存',exact:true}).click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  await select(page,'2026-12-16');
  await openMoreActions(page);
  await page.getByRole('menuitem',{name:'删除记录',exact:true}).click();
  await page.getByRole('button',{name:'确认删除',exact:true}).click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  const saved=await detail(page);
  expect(saved.timeline.map((r:{state:string})=>r.state)).toEqual(['active','active']);
  expect(saved.timeline[1]).toMatchObject({name:'十七日的独立资料',effectiveDate:'2026-12-17'});
});


test('法律实体206 切换采用日后迟到国家候选不覆盖当前输入', async ({ page }) => {
  await open(page); await create(page, '美国');
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  let observed!: () => void;
  const started = new Promise<void>(resolve => { observed = resolve; });
  await page.route('**/api/v1/legal-entities/reference-context', async route => {
    const body = route.request().postDataJSON();
    const response = await route.fetch();
    if (body.newEffectiveDate === '2021-01-01') {
      const data = await response.json();
      for (const option of data.countries) option.name = '迟到旧日期候选';
      observed(); await gate;
      await route.fulfill({ response, json: data });
    } else await route.fulfill({ response });
  });
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('001-draft');
  const date = page.getByLabel('生效日期', { exact: true }).and(page.locator('input'));
  await date.fill('2021-01-01'); await started;
  const updated = page.waitForResponse(r => r.url().endsWith('/legal-entities/reference-context') && r.request().postDataJSON()?.newEffectiveDate === '2022-01-01');
  await date.fill('2022-01-01'); await updated; release();
  await page.getByRole('combobox', { name: '国家/地区', exact: true }).click();
  await expect(page.getByRole('option', { name: '美国', exact: true })).toBeVisible();
  await expect(page.getByRole('option', { name: '迟到旧日期候选', exact: true })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('textbox', { name: '登记号码', exact: true })).toHaveValue('001-draft');
  await page.getByRole('button', { name: '保存', exact: true }).click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  const saved = await detail(page);
  expect(saved.selectedRecord.effectiveDate).toBe('2022-01-01');
  expect(saved.selectedRecord.adoptionDate).toBe('2022-01-01');
  expect(saved.selectedRecord.registrationNumber).toBe('001-draft');
});

test('法律实体206 编辑上下文重新核权原标签且候选缺失不清空获权旧名', async ({ page }) => {
  await open(page); await create(page, '美国');
  let restricted = false;
  await page.route('**/api/v1/legal-entities/reference-context', async route => {
    const response = await route.fetch();
    const data = await response.json();
    if (route.request().postDataJSON().action === 'CORRECT') {
      expect(data.newAdoption).toBe(false);
      expect(data.countryName).toBe('美国');
      if (restricted) {
        // Current candidates can remain readable when exact history is denied.
        data.countryName = undefined; data.countryRestricted = true;
      } else {
        // Eligibility may change while the original adopted label stays readable.
        data.countries = []; data.countryRestricted = false;
      }
    }
    await route.fulfill({ response, json: data });
  });
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  const country = page.getByRole('combobox', { name: '国家/地区', exact: true });
  await expect(country).toHaveText('美国');
  await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('000-preserved');
  await page.getByRole('button', { name: '保存', exact: true }).click(); await expect(page.locator('.object-form')).toHaveCount(0);
  restricted = true;
  await openMoreActions(page); await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  await expect(country).toHaveText('名称无读取权限');
  await expect(page.getByRole('textbox', { name: '登记号码', exact: true })).toHaveValue('000-preserved');
  await page.getByRole('textbox', { name: '登记号码', exact: true }).fill('000-after-restriction');
  await page.getByRole('button', { name: '保存', exact: true }).click(); await expect(page.locator('.object-form')).toHaveCount(0);
  expect((await detail(page)).selectedRecord.registrationNumber).toBe('000-after-restriction');
});

test('140 法律实体单条删除保留准确采用的登记国家名称', async ({page}) => {
  await open(page);
  await create(page, '美国');
  await checkAdoptedLabelOnDelete(page, 'legal-entities');
});

test('140 法律实体删除中段后选中适用记录，查询者可回看删除前原件', async ({page}) => {
  await checkMiddleDelete(page, 'legal-entities', 'REGISTRATION_ADJUSTMENT', create, menu);
});

test('408 法律实体未来记录保存后离开，独立更改后回读第一笔修订',async({page})=>{
  await open(page);
  await create(page,'澳门');
  await checkFutureReceipt(page,'legal-entities');
});

test('408 法律实体删除回执分别打开被删修订和接管资料', async ({ page }) => {
  await deferAutomaticConfirmation(page, 'legal-entities');
  await checkCatalogReceipt(page, 'legal-entities', create);
});

test('408 法律实体经办字段受限和打开后撤权', async ({ page }) => {
  await checkCatalogPermissions(page, 'legal-entities', create, menu);
});

test('408 法律实体受限停选资料和旧修订的错误焦点', async ({ page }) => {
  await checkCatalogCorrection(page, 'legal-entities', create);
});

test('516 法律实体、职务和职级的双角色创建入口及用途撤权返回', async ({ page }) => {
  const createLink = page.getByRole('link', { name: '新建', exact: true });
  await open(page);
  const code = await create(page);
  const id = new URL(page.url()).pathname.split('/').at(-1)!;
  const country = (await request(page, 'GET', '/api/v1/country-regions?q=US')).body.items.find((r: {code: string}) => r.code === 'US');
  for (const role of ['admin', 'reader']) {
    if (role === 'reader') { await page.context().clearCookies(); await open(page, role); }
    for (const kind of ['job', 'grade', 'legal'] as const) {
      if (kind === 'legal') await menu(page); else await menu308(page, kind);
      if (role === 'admin') await expect(createLink).toBeEnabled();
      else await expect(createLink).toHaveCount(0);
    }
  }
  const req = await request(page, 'POST', '/api/v1/legal-entities', {
    code: code + 'R', name: '受限创建', countryRegionId: country.id, subjectType: 'branch',
    effectiveDate: '2020-01-01', operationType: 'CREATE', operationReason: 'NEW_LEGAL_ENTITY',
  }, randomUUID());
  expect(req.status).toBe(403);
  const search = page.getByRole('textbox', { name: '搜索编码或名称' });
  await search.fill(code);
  await search.press('Enter');
  await page.getByRole('link', { name: code + '主体', exact: true }).press('Enter');
  const link = page.getByRole('link', { name: '用途与绑定' });
  const original = page.url();
  await expect(page.getByRole('tab', { name: '用途与绑定' })).toHaveCount(0);
  await link.press('Enter');
  await expect(page.getByRole('heading', { name: '用途与绑定' })).toBeVisible();
  await withPolicy(page, async (where, mutate) => {
    mutate('DELETE FROM access.subject_grant WHERE ' + where);
    expect((await page.request.get('/api/v1/legal-entities/' + id + '/purposes')).ok()).toBe(false);
    await page.goBack();
    await expect(page).toHaveURL(original);
    await expect(page.getByRole('tab', { name: '基本资料' })).toBeFocused();
    await expect(link).toHaveCount(0);
  }, 'legalpurpose.read');
});
