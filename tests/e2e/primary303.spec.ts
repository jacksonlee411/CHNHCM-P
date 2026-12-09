import { randomUUID } from 'node:crypto';
import { test, expect } from './fixtures';
import { open } from './bu-support';
import { apiBU, apiDepartment, request } from './dated-object-support';
import { chooseApplication } from './app-navigation';

const departmentPath = '/settings/organization/departments';
const buPath = '/settings/organization/business-units';
const adminApps = ['部门', '人员', '薪酬管理', '工资', '设置'];
const readerApps = ['部门', '人员', '工资', '设置'];
const hrCatalog = '/api/v1/hr-management-catalog';
const hrEntries = [
  { kind: 'areas', label: 'HR管理范围', path: '/settings/organization/hr-management-areas' },
  { kind: 'subareas', label: 'HR管理子范围', path: '/settings/organization/hr-management-subareas' },
] as const;

for (const role of ['admin', 'reader']) test(`303 ${role}一级顺序、直接入口、详情历史刷新及设置切换`, async ({ page }) => {
  test.setTimeout(120000);
  await open(page);
  const bu = await apiBU(page), name = '一级菜单验证' + Date.now();
  const dep = await apiDepartment(page, bu.id, { name });
  const tag = randomUUID().slice(0, 8);
  const catalogItems: { id: string; name: string; code: string; sourceVersion: string }[] = [];
  for (const entry of hrEntries) {
    const seed = { code: `HR303_${tag}_${entry.kind}`, name: `一级菜单验证${entry.label} ${tag}` };
    const parentId = catalogItems[0]?.id;
    const created = await request(page, 'POST', hrCatalog + '/' + entry.kind, {
      ...seed, requestId: randomUUID(), action: 'create', effectiveDate: '1900-01-01', ...(parentId && { parentId }),
    });
    expect(created.status, entry.label + '实办新建').toBe(200);
    catalogItems.push({ ...seed, id: created.body.id, sourceVersion: created.body.sourceVersion });
  }
  if (role === 'reader') {
    await page.getByRole('button', { name: '退出', exact: true }).click();
    await open(page, role);
  }
  await expect(page).toHaveURL(new RegExp(`${buPath}$`));
  const app = page.getByRole('button', { name: '切换应用', exact: true });
  await app.click();
  await expect(page.locator('#navigation-apps-menu').getByRole('menuitem')).toHaveText(role === 'admin' ? adminApps : readerApps);
  await page.getByRole('menuitem', { name: '部门', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: '部门', exact: true })).toBeVisible();
  await expect(app).toHaveText('部门');
  await expect(page.getByRole('button', { name: '组织配置', exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: '部门', exact: true })).toHaveCount(0);
  const create = page.getByRole('link', { name: '新建', exact: true });
  if (role === 'reader') await expect(create).toHaveCount(0);
  else await expect(create).toBeEnabled();
  await page.getByRole('textbox', { name: '搜索编码或名称', exact: true }).fill(dep.code);
  await page.getByRole('button', { name: '查询', exact: true }).click();
  await page.getByRole('link', { name, exact: true }).click();
  const detail = page.url();
  await page.reload();
  await expect(app).toHaveText('部门');
  await page.getByRole('tab', { name: '变更日志', exact: true }).click();
  await page.getByRole('link', { name: '查看当次资料', exact: true }).first().click();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await expect(app).toHaveText('部门');
  await page.reload();
  await expect(app).toHaveText('部门');
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await page.goto(detail);
  await page.getByRole('link', { name: '返回列表', exact: true }).click();
  await expect(page.getByRole('textbox', { name: '搜索编码或名称', exact: true })).toHaveValue(dep.code);
  await expect(page.locator('.list-return-selected')).toContainText(dep.code);
  await expect(page.getByRole('link', { name, exact: true })).toBeFocused();
  await chooseApplication(page, '设置');
  await expect(app).toHaveText('设置');
  const manage = role === 'admin';
  const catalogContext = await request(page, 'GET', hrCatalog + '/context');
  expect(catalogContext.status).toBe(200);
  expect(catalogContext.body).toMatchObject({ canRead: true, canMaintain: manage });
  const orgMenu = page.getByRole('button', { name: '组织配置', exact: true });
  await orgMenu.click();
  await expect(page.locator('#navigation-section-menu').getByRole('menuitem')).toHaveText([
    '业务单元', '企业', '法律实体', '地点', 'HR管理范围', 'HR管理子范围',
  ]);
  await page.keyboard.press('Escape');
  for (const [index, entry] of hrEntries.entries()) {
    const item = catalogItems[index];
    const api = `${hrCatalog}/${entry.kind}`;
    const listing = page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === api);
    await orgMenu.click();
    await page.getByRole('menuitem', { name: entry.label, exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${entry.path}$`));
    const list = await listing;
    expect(list.status()).toBe(200);
    expect(await list.json()).toMatchObject({ canMaintain: manage });
    await expect(page.getByRole('heading', { level: 1, name: entry.label, exact: true })).toBeVisible();
    const newEntry = page.getByRole('link', { name: '新建', exact: true });
    if (manage) await expect(newEntry).toBeEnabled();
    else await expect(newEntry).toHaveCount(0);
    await page.getByRole('textbox', { name: '搜索编码或名称', exact: true }).fill(item.code);
    await page.getByRole('button', { name: '查询', exact: true }).click();
    await page.getByRole('link', { name: item.name, exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: item.name, exact: true })).toBeVisible();
    const original = await request(page, 'GET', `${hrCatalog}/items/${item.id}?sourceVersion=${item.sourceVersion}`);
    expect(original.status).toBe(200);
    expect(original.body).toMatchObject({ id: item.id, sourceVersion: item.sourceVersion, canMaintain: false });
    const edit = page.getByRole('button', { name: '更正记录', exact: true });
    if (manage) await expect(edit).toBeEnabled();
    else {
      await expect(edit).toHaveCount(0);
      const before = new URLSearchParams({ search: `${item.code}_DENIED` });
      const rejected = await request(page, 'POST', api, {
        requestId: randomUUID(), action: 'create', effectiveDate: '1900-01-01',
        code: `${item.code}_DENIED`, name: '只读账号不得新建', ...(index && { parentId: catalogItems[0].id }),
      });
      expect(rejected.status, entry.label + '只读不能新建').toBe(403);
      const after = await request(page, 'GET', `${api}?${before}`);
      expect(after.status).toBe(200);
      expect(after.body.items).toEqual([]);
    }
    await expect(app).toHaveText('设置');
  }
  for (const name of ['国家/地区', '行政区划']) {
    await page.getByRole('button', { name: '基础资料', exact: true }).click();
    await page.getByRole('menuitem', { name, exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
    await expect(page.getByRole('row').nth(1)).toBeVisible();
    await expect(app).toHaveText('设置');
  }
});

for (const width of [1440, 899]) test(`303 ${width}跨应用取消离开与放弃保留正确归属`, async ({ page }) => {
  test.setTimeout(60000);
  await open(page);
  await page.setViewportSize({ width, height: 900 });
  await expect(page.locator('[data-navigation-mode]')).toHaveAttribute('data-navigation-mode', width >= 900 ? 'desktop' : 'drawer');
  for (const [from, to, field, path] of [
    ['部门', '设置', '部门名称', departmentPath],
    ['设置', '部门', '中文名称', buPath],
  ] as const) {
    await chooseApplication(page, from);
    await expect(page.getByRole('heading', { level: 1, name: from === '部门' ? '部门' : '业务单元', exact: true })).toBeVisible();
    await page.getByRole('link', { name: '新建', exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${path}/new`));
    await page.getByRole('textbox', { name: field, exact: true }).fill('保留未保存输入');
    await chooseApplication(page, to);
    await page.getByRole('button', { name: '继续编辑', exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${path}/new`));
    await expect(page.getByRole('textbox', { name: field, exact: true })).toHaveValue('保留未保存输入');
    if (width >= 900) await expect(page.getByRole('button', { name: '切换应用', exact: true })).toHaveText(from);
    else await expect(page.locator('[data-navigation-mode]')).toContainText(from);
    await chooseApplication(page, to);
    await page.getByRole('button', { name: /^(放弃修改|离开此页)$/ }).click();
    await expect(page.getByRole('heading', { level: 1, name: to === '部门' ? '部门' : '业务单元', exact: true })).toBeVisible();
  }
});

test('303 一级菜单键盘、抽屉顺序与尺寸切换焦点', async ({ page }) => {
  test.setTimeout(60000);
  await open(page);
  const app = page.getByRole('button', { name: '切换应用', exact: true });
  await app.focus(); await page.keyboard.press('Enter');
  await expect(page.locator('#navigation-apps-menu').getByRole('menuitem')).toHaveText(adminApps);
  await expect(page.getByRole('menuitem', { name: '设置', exact: true })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitem', { name: '工资', exact: true })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitem', { name: '薪酬管理', exact: true })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitem', { name: '人员', exact: true })).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(page.getByRole('menuitem', { name: '部门', exact: true })).toBeFocused();
  await page.keyboard.press('Escape'); await expect(app).toBeFocused();
  await app.click();
  await page.keyboard.press('Home');
  await expect(page.getByRole('menuitem', { name: '部门', exact: true })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: '部门', exact: true })).toBeVisible();
  await page.setViewportSize({ width: 899, height: 900 });
  await expect(page.locator('[data-navigation-mode]')).toHaveAttribute('data-navigation-mode', 'drawer');
  const trigger = page.getByRole('button', { name: '打开导航', exact: true });
  await trigger.click();
  const drawer = page.locator('#navigation-drawer');
  await expect(drawer.getByRole('button', { name: /^(部门|人员|薪酬管理|工资|设置)$/ })).toHaveText(adminApps);
  await expect(drawer.getByRole('button', { name: '部门', exact: true })).not.toHaveAttribute('aria-expanded');
  await drawer.getByRole('button', { name: '部门', exact: true }).click();
  await expect(drawer).not.toBeVisible();
  await page.getByRole('button', { name: '打开部门树', exact: true }).click();
  await expect(page.getByRole('tree', { name: '部门树', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await trigger.click(); await page.keyboard.press('Escape'); await expect(trigger).toBeFocused();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  await page.getByRole('button', { name: '打开导航', exact: true }).click();
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(page.locator('#navigation-drawer')).not.toBeVisible();
  await expect(app).toBeFocused();
});
