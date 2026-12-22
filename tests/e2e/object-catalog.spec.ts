import { test, expect, type Page } from './fixtures';
import { calibrateDesktopWindow, native200Test, nativeZoomBrowser } from './native-zoom-support';
import { personalProfilePaths, staffingPaths, payAndTimePaths } from './catalog-personnel-journeys';
import { hrCatalogReturns, nestedReturns, returnBelowHeader, returnQuotaInDocument } from './catalog-return';

import { catalog, openCatalog } from './catalog-support';
import { signIn as login } from './hire-fixture';

async function apply(page: Page, field: string, value: string) {
  await page.getByRole('button', { name: '列筛选…' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('combobox', { name: '列', exact: true }).click();
  await page.getByRole('option', { name: field, exact: true }).click();
  await dialog.getByRole('combobox', { name: '值', exact: true }).click();
  await page.getByRole('option', { name: value, exact: true }).click();
  await dialog.getByRole('button', { name: '应用', exact: true }).click();
}

async function payGroupAliases(page: Page) {
  await openCatalog(page);
  const query = page.getByRole('textbox', { name: '查询对象名称' });
  const links = page.locator('a[data-object-link]');
  for (const word of ['薪资组', '工资组', 'Pay Group', 'PayrollGroup']) {
    await query.fill(word);
    await query.press('Enter');
    await expect(links).toHaveText(['薪资组']);
    await expect(links.first()).toHaveAttribute('href', /\/payGroup\?/);
  }
  await apply(page, '所属模块', 'M09');
  await expect(links).toHaveCount(0);
  await expect(page.getByText('没有匹配的业务对象')).toBeVisible();
  await apply(page, '所属模块', 'M10');
  const group = links.first();
  await expect(group).toHaveText('薪资组');
  await group.press('Enter');
  const entry = page.getByRole('link', { name: '前往办理入口' });
  await entry.press('Enter');
  await expect(page.getByRole('button', { name: '新建薪资组', exact: true })).toBeVisible();
  await page.goBack();
  await expect(entry).toBeFocused();
  await page.getByRole('link', { name: '返回目录' }).press('Enter');
  await expect(group).toBeFocused();
  await expect(query).toHaveValue('PayrollGroup');
  await expect(page.getByRole('button', { name: '所属模块：M10' })).toBeVisible();
  await query.fill('工资组成员日历');
  await query.press('Enter');
  await expect(links).toHaveText(['薪资组成员日历']);
  await expect(links.first()).toHaveAttribute('href', /\/payCalendar\?/);
}

test('321 薪资组四词同项、列筛选与办理返回 1440×900', async ({ page }) => {
  await login(page, 'admin');
  expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual([1440, 900, 1]);
  await payGroupAliases(page);
});

native200Test('321 薪资组四词同项、列筛选与办理返回 原生 200%', async ({ page }) => {
  await login(page, 'admin');
  await payGroupAliases(page);
});
test('管理员从设置查询类型、筛选及键盘返回；新增工资对象随本版交付', async ({ page }) => {
  test.setTimeout(90_000);
  await login(page, 'admin');
  const referenceHeader = await page.locator('header').first().boundingBox();
  await openCatalog(page);
  await expect(page.locator('header').first()).toHaveCSS('height', referenceHeader!.height + 'px');
  expect(await page.evaluate(() => [innerWidth, innerHeight, document.documentElement.scrollWidth])).toEqual([
    1440, 900, 1440,
  ]);
  await apply(page, '所属模块', 'M09');
  await expect(page.getByRole('button', { name: '所属模块：M09' })).toBeVisible();
  const filterIcon = page.getByRole('columnheader', { name: /所属模块/ }).getByRole('button', { name: '编辑列筛选' });
  await filterIcon.click();
  await expect(page.getByRole('dialog').getByRole('combobox', { name: '值', exact: true })).toHaveText('M09');
  await page.getByRole('button', { name: '取消', exact: true }).click();
  await expect(filterIcon).toBeFocused();
  await apply(page, '对象类别', '规则配置');
  await expect(page.getByRole('button', { name: '对象类别：规则配置' })).toBeVisible();
  const query = page.getByRole('textbox', { name: '查询对象名称' });
  await query.fill('组成');
  await query.press('Enter');
  await expect(page.getByRole('button', { name: '清除查询「组成」' })).toBeVisible();
  const item = page.getByRole('link', { name: '薪酬计划组成项', exact: true });
  await item.focus();
  await item.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: '薪酬计划组成项' })).toBeVisible();
  await expect(page.getByText('薪酬计划整版', { exact: true })).toBeVisible();
  await expect(page.getByText('薪酬计划', { exact: true })).toBeVisible();
  await page.getByRole('link', { name: '返回目录' }).click();
  await expect(item).toBeFocused();
  await expect(query).toHaveValue('组成');
  await expect(page.getByRole('button', { name: '对象类别：规则配置' })).toBeVisible();
  await page.getByRole('button', { name: '所属模块：M09' }).click();
  await page.getByRole('button', { name: '取消', exact: true }).click();
  await expect(item).toBeVisible();
  await page.goto(catalog);
  await query.fill('工资试算');
  await query.press('Enter');
  await page.getByRole('link', { name: '工资试算', exact: true }).click();
  await expect(page.getByText('一份试算结果', { exact: true })).toBeVisible();
  await page.goto(catalog);
  await query.fill('工资付款行');
  await query.press('Enter');
  await page.getByRole('link', { name: '工资付款行', exact: true }).click();
  await expect(page.getByText('工资付款请求', { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: '前往办理入口' })).toHaveAttribute('href', '/payroll/workbench');
  await page.goto(catalog + '/bu');
  await page.getByRole('link', { name: '前往办理入口' }).click();
  await expect(page.getByRole('heading', { name: '业务单元', exact: true, level: 1 })).toBeVisible();
});
test('跨环境治理列可在同一张表查看，返回保留列组和选中行', async ({ page }) => {
  test.setTimeout(90_000);
  await login(page, 'admin');
  await openCatalog(page);
  await apply(page, '所属模块', 'M09');
  const query = page.getByRole('textbox', { name: '查询对象名称' });
  await query.fill('薪酬计划组成项');
  await query.press('Enter');
  const grid = page.getByRole('grid');
  const item = grid.getByRole('link', { name: '薪酬计划组成项', exact: true });
  await expect(grid.getByRole('columnheader', { name: '维护和使用角色' })).toBeVisible();
  await expect(grid.getByText(/薪酬计划维护人随计划维护组成/)).toBeVisible();
  const choose = (name: string) => page.getByRole('button', { name, exact: true }).click();
  await choose('办理与历史');
  await expect(grid.getByRole('columnheader', { name: '生命周期、更正与原件' })).toBeVisible();
  await expect(grid.getByText(/比例项依赖同计划的基准项/)).toBeVisible();
  await expect(grid.getByText('薪酬计划', { exact: true })).toBeVisible();
  await choose('合同与实现');
  await expect(grid.getByText('apps/web/src/features/compensation/PlanComponents.tsx', { exact: true })).toBeVisible();
  await expect(grid.getByText('internal/contexts/compensation/infra/postgres/plan_write.go', { exact: true })).toBeVisible();
  await choose('验证与复核');
  await expect(grid.getByText('TestCompensationPlanSharedRatesAndAdoptions', { exact: true })).toBeVisible();
  await expect(grid.getByText('docs/verification/210-compensation-i2.md', { exact: true })).toBeVisible();
  await item.focus();
  await item.press('Enter');
  const checks = page.locator('details').filter({ has: page.locator('summary', { hasText: '验证与复核' }) });
  await expect(checks).toHaveAttribute('open', '');
  await expect(checks.getByText('internal/bootstrap/compensation_plan_integration_test.go#TestCompensationPlanSharedRatesAndAdoptions', { exact: true })).toBeVisible();
  await page.getByRole('link', { name: '返回目录' }).click();
  await expect(item).toBeFocused();
  await expect(query).toHaveValue('薪酬计划组成项');
  await expect(page.getByRole('button', { name: '所属模块：M09' })).toBeVisible();
  await expect(page.getByRole('button', { name: '验证与复核', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await choose('全部列');
  await expect(grid).toHaveAttribute('aria-colcount', '21');
  await grid.locator('.MuiDataGrid-virtualScroller').evaluate((el) => { el.scrollLeft = el.scrollWidth; });
  await expect(grid.getByRole('columnheader', { name: '可重跑用例定位' })).toBeInViewport();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
test('目录列筛选一次应用查询草稿，取消和翻页保留原条件', async ({ page }) => {
  await login(page, 'admin');
  await openCatalog(page);
  const grid = page.getByRole('grid');
  const query = page.getByRole('textbox', { name: '查询对象名称' });
  await query.fill('薪酬计划');
  await page.getByRole('button', { name: '列筛选…' }).click();
  await page.getByRole('dialog').getByRole('button', { name: '取消' }).click();
  await expect(query).toHaveValue('薪酬计划');
  await expect(grid.getByRole('link', { name: '人员档案', exact: true })).toBeVisible();
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  expect(new URL(page.url()).searchParams.get('q')).toBeNull();
  await expect(query).toHaveValue('薪酬计划');
  await page.getByRole('combobox', { name: '每页条数' }).click();
  await page.getByRole('option', { name: '50', exact: true }).click();
  await expect(query).toHaveValue('薪酬计划');
  expect(new URL(page.url()).searchParams.get('q')).toBeNull();
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  await page.getByRole('button', { name: '办理与历史', exact: true }).click();
  await apply(page, '所属模块', 'M09');
  await expect(grid.getByRole('link')).toHaveCount(2);
  await expect(grid.getByRole('link', { name: '薪酬计划', exact: true })).toHaveAttribute('href', /\/plan\?/);
  await expect(grid.getByRole('link', { name: '薪酬计划组成项', exact: true })).toHaveAttribute('href', /\/component\?/);
  const params = new URL(page.url()).searchParams;
  expect([params.get('q'), params.get('module'), params.get('page'), params.get('view')])
    .toEqual(['薪酬计划', 'M09', '1', 'maintenance']);
  await query.fill('基准组');
  await apply(page, '对象类别', '规则配置');
  await expect(grid.getByRole('link')).toHaveCount(1);
  await expect(grid.getByRole('link')).toHaveText('计划组成项基准组');
  await query.fill('工资日历');
  await page.getByRole('button', { name: '所属模块：M09' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: '清除条件' }).click();
  await dialog.getByRole('button', { name: '应用', exact: true }).click();
  expect(new URL(page.url()).searchParams.get('module')).toBeNull();
  expect(new URL(page.url()).searchParams.get('q')).toBe('工资日历');
  await expect(page.getByRole('button', { name: '对象类别：规则配置' })).toBeVisible();
});

test('浏览器退回同词的目录页时丢弃未提交输入', async ({ page }) => {
  await login(page, 'admin');
  await openCatalog(page);
  const search = page.getByRole('textbox', { name: '查询对象名称' });
  await search.fill('工资');
  await search.press('Enter');
  await page.getByRole('button', { name: '办理与历史', exact: true }).click();
  await search.fill('尚未提交');
  await page.goBack();
  await expect(search).toHaveValue('工资');
  await expect(page.getByRole('button', { name: '业务概览', exact: true })).toHaveAttribute('aria-pressed', 'true');
});

async function findByPageTerms(page: Page) {
  const query = page.getByRole('textbox', { name: '查询对象名称' });
  const links = page.getByRole('grid').getByRole('link');
  const calendarName = '薪资组成员日历';
  for (const { key, name, aliases } of [
    { key: 'payCalendar', name: calendarName, aliases: ['工资日历', '工资组成员日历'] },
    { key: 'country', name: '国家／地区', aliases: ['国家/地区'] },
    { key: 'credential', name: '专业技术与资格证书', aliases: ['专业技术职称'] },
  ]) {
    for (const term of [...aliases, name]) {
      await query.fill(term);
      await query.press('Enter');
      await expect(links).toHaveCount(1);
      await expect(links).toHaveText(name);
      await expect(links).toHaveAttribute('href', new RegExp('/' + key + '\\?'));
      await links.press('Enter');
      await expect(page.getByRole('heading', { name, level: 1, exact: true })).toBeVisible();
      await page.getByRole('link', { name: '返回目录' }).press('Enter');
      await expect(links).toBeFocused();
      await expect(query).toHaveValue(term);
    }
  }
  await query.fill('工资日历');
  await query.press('Enter');
  await query.fill('国家/地区');
  await expect(links).toHaveText(calendarName);
  await expect(query).toHaveValue('国家/地区');
  await query.press('Enter');
  await expect(links).toHaveText('国家／地区');
  await page.goBack();
  await expect(query).toHaveValue('工资日历');
  await expect(links).toHaveText(calendarName);
}

test('目录按页面用词与正式名称查到同一类型', async ({ page }) => {
  await login(page, 'admin');
  await openCatalog(page);
  await findByPageTerms(page);
});

async function checkFundingAndPeriod(page: Page) {
  await login(page, 'admin');
  await openCatalog(page);
  const search = page.getByRole('textbox', { name: '查询对象名称' });
  const hits = page.getByRole('grid').getByRole('link');
  for (const item of [
    { key: 'bonusFunding', name: '年度奖金拨付', parent: '年度奖金周期', path: '/compensation/bonus-cycles',
      menu: '薪酬管理 → 调薪与奖金周期 → 选定年度奖金周期 → 登记拨付额度', heading: '调薪与奖金周期' },
    { key: 'accountingPeriod', name: '会计期间', parent: '', path: '/payroll/workbench',
      menu: '工资 → 工资核算 → 工资工作台 → 工资封存与更正 → 成本与过账', heading: '工资工作台' },
  ]) {
    await search.fill(item.name);
    await search.press('Enter');
    await expect(page).toHaveURL(url => url.searchParams.get('q') === item.name);
    await expect(hits).toHaveCount(1);
    await expect(hits).toHaveText(item.name);
    await expect(hits).toHaveAttribute('href', new RegExp('/' + item.key + '\\?'));
    await hits.press('Enter');
    await expect(page.getByRole('heading', { name: item.name, exact: true, level: 1 })).toBeVisible();
    await expect(page.getByText(item.key, { exact: true })).toBeVisible();
    await expect(page.getByText(item.menu, { exact: true })).toBeVisible();
    if (item.parent) {
      await expect(page.getByText(item.parent, { exact: true })).toBeVisible();
    } else {
      await expect(page.getByText('父对象', { exact: true })).toHaveCount(0);
    }
    const entry = page.getByRole('link', { name: '前往办理入口' });
    await expect(entry).toHaveAttribute('href', item.path);
    await entry.press('Enter');
    await expect(page.getByRole('heading', { name: item.heading, exact: true, level: 1 })).toBeVisible();
    await page.goBack();
    await expect(entry).toBeFocused();
    await page.getByRole('link', { name: '返回目录' }).press('Enter');
    await expect(hits).toBeFocused();
    await expect(search).toHaveValue(item.name);
  }
}

test('目录按中文名定位年度奖金拨付与会计期间', async ({ page }) => {
  await checkFundingAndPeriod(page);
});

native200Test('原生 200% 从目录查询年度奖金拨付与会计期间', async ({ page }) => {
  await checkFundingAndPeriod(page);
});

for (const [area, journey] of [
  ['M01 个人资料八条', personalProfilePaths],
  ['M04 任用与任职六条', staffingPaths],
  ['薪酬、工时与税费七条', payAndTimePaths],
] as const) {
  test('人员路径逐段走查 · ' + area, async ({ page }) => {
    test.setTimeout(journey === payAndTimePaths ? 300_000 : 180_000);
    page.setDefaultTimeout(12_000);
    await login(page, 'admin');
    await journey(page);
  });
}

test('原生 200% 从目录逐段走查人员路径', async () => {
  test.setTimeout(360_000);
  const browser = await nativeZoomBrowser(true);
  try {
    const page = browser.page;
    page.setDefaultTimeout(12_000);
    await login(page, 'admin');
    await calibrateDesktopWindow(page);
    await browser.setZoom(2);
    await expect(page.locator('[data-navigation-mode]')).toHaveAttribute('data-navigation-mode', 'drawer');
    console.log(JSON.stringify(await page.evaluate(() => ({
      viewport: [innerWidth, innerHeight], outer: [outerWidth, outerHeight], zoom: devicePixelRatio,
    }))));
    await personalProfilePaths(page);
    await staffingPaths(page);
    await payAndTimePaths(page);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await browser.setZoom(1);
  } finally {
    await browser.close();
  }
});

test('四类办理入口后退和真实撤权，返回原页原行及滚动位置', async ({ page }) => {
  test.setTimeout(150_000);
  await login(page, 'admin');
  await nestedReturns(page);
});

test('原生 200% 四类办理入口后退与失权还焦', async () => {
  test.setTimeout(180_000);
  const browser = await nativeZoomBrowser(true);
  try {
    await login(browser.page, 'admin');
    await calibrateDesktopWindow(browser.page);
    await browser.setZoom(2);
    await expect(browser.page.locator('[data-navigation-mode]')).toHaveAttribute('data-navigation-mode', 'drawer');
    await nestedReturns(browser.page);
    await hrCatalogReturns(browser.page);
    await returnQuotaInDocument(browser.page);
    await browser.setZoom(1);
  } finally {
    await browser.close();
  }
});

test('HR管理范围和子范围返回目录时保留查询、页码及原行', async ({ page }) => {
  await login(page, 'admin');
  await hrCatalogReturns(page);
});

test('返回时前一行变矮，原行仍能在固定表头下点击', async ({ page }) => {
  await login(page, 'admin');
  await returnBelowHeader(page);
});

test('目录详情直达保留原生焦点，后退读取失败时聚焦错误', async ({ page, context }) => {
  await login(page, 'admin');
  await page.goto(catalog + '/component');
  const entry = page.getByRole('link', { name: '前往办理入口' });
  await expect(entry).toBeVisible();
  await expect(entry).not.toBeFocused();
  const popup = context.waitForEvent('page');
  await entry.click({ modifiers: ['Control'] });
  const other = await popup;
  await expect(other.getByRole('heading', { name: '薪酬计划', exact: true, level: 1 })).toBeVisible();
  await other.close();
  await page.bringToFront();
  expect(await page.evaluate(() => history.state?.detailOpener)).toBeUndefined();
  await entry.press('Enter');
  await expect(page.getByRole('heading', { name: '薪酬计划', exact: true, level: 1 })).toBeVisible();
  const detailApi = '/api/v1/object-catalog/component';
  await page.route('**' + detailApi, route =>
    route.fulfill({ status: 503, json: { code: 'TEMPORARY', message: '目录暂时不可用' } }));
  await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === detailApi && r.status() === 503),
    page.goBack(),
  ]);
  const error = page.getByRole('alert').filter({ hasText: '目录暂时不可用' });
  await expect(error).toBeFocused();
  await expect(entry).toHaveCount(0);
  await page.unroute('**' + detailApi);
  await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === detailApi && r.ok()),
    error.getByRole('button', { name: '重试' }).click(),
  ]);
  await expect(entry).toBeVisible();
});

test('翻至第二页并从对象详情返回同页原行', async ({ page }) => {
  await login(page, 'admin');
  await openCatalog(page);
  const response = await page.request.get('/api/v1/object-catalog');
  expect(response.ok()).toBe(true);
  const entries: { key: string; name: string }[] = await response.json();
  const target = entries[20];
  expect(target).toBeDefined();
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  const count = page.getByRole('status').filter({ hasText: `21–${Math.min(40, entries.length)} / ${entries.length}` });
  await expect(count).toBeVisible();
  await page.getByRole('button', { name: '办理与历史', exact: true }).click();
  await expect(count).toBeVisible();
  const link = page.locator(`a[data-object-link][href^="${catalog}/${target.key}?"]`);
  await link.click();
  await expect(page.getByRole('heading', { name: target.name, exact: true, level: 1 })).toBeVisible();
  await page.getByRole('link', { name: '返回目录' }).click();
  await expect(count).toBeVisible();
  await expect(link).toBeFocused();
});
test('带筛选的第二页书签切换列组后仍返回同页原行', async ({ page }) => {
  await login(page, 'admin');
  const model = '业务对象／业务记录';
  const response = await page.request.get('/api/v1/object-catalog');
  expect(response.ok()).toBe(true);
  const entries: { name: string; model: string }[] = await response.json();
  const matching = entries.filter((entry) => entry.model === model);
  expect(matching.length).toBeGreaterThan(20);
  await page.goto(catalog + '?' + new URLSearchParams({ model, page: '2' }));
  const count = page.getByRole('status').filter({ hasText: `21–${Math.min(40, matching.length)} / ${matching.length}` });
  await expect(count).toBeVisible();
  await page.getByRole('button', { name: '合同与实现', exact: true }).click();
  const grid = page.getByRole('grid');
  await expect(grid.getByRole('columnheader', { name: '服务端实现' })).toBeVisible();
  const target = matching[20].name;
  const link = grid.getByRole('link', { name: target, exact: true });
  await link.click();
  await expect(page.getByRole('heading', { name: target, exact: true, level: 1 })).toBeVisible();
  await page.getByRole('link', { name: '返回目录' }).click();
  await expect(link).toBeFocused();
  await expect(count).toBeVisible();
  await expect(page.getByRole('button', { name: '对象类别：' + model })).toBeVisible();
  await expect(page.getByRole('button', { name: '合同与实现', exact: true })).toHaveAttribute('aria-pressed', 'true');
});
test('查询者从菜单、书签和直接接口均无法读取目录', async ({ page }) => {
  await login(page, 'reader');
  await expect(page.getByRole('button', { name: '组织配置' })).toBeVisible();
  await expect(page.getByRole('button', { name: '业务对象目录' })).toHaveCount(0);
  for (const path of [catalog, catalog + '/bank', catalog + '/bonusFunding', catalog + '/accountingPeriod']) {
    await page.goto(path);
    await expect(page.getByRole('alert').filter({ hasText: '无权查看业务对象目录' })).toBeVisible();
    await expect(page.getByText('人员银行账户', { exact: true })).toHaveCount(0);
  }
  expect((await page.request.get('/api/v1/object-catalog')).status()).toBe(403);
});
test('抽屉打开期间刷新权限后可继续进入目录', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await login(page, 'admin');
  await page.goto('/settings/organization/legal-entities');
  const catalogButton = { name: '业务对象目录', exact: true };
  await expect(page.getByRole('button', catalogButton)).toBeVisible();
  await page.setViewportSize({ width: 900, height: 900 });
  const navigation = page.locator('[data-navigation-mode]');
  await expect(navigation).toHaveAttribute('data-navigation-mode', 'drawer');

  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const contextPath = '**/api/v1/access/context';
  await page.route(contextPath, async route => { await gate; await route.continue(); });
  const drawer = page.locator('#navigation-drawer');
  try {
    const read = page.waitForRequest(contextPath);
    await page.getByRole('button', { name: '打开导航', exact: true }).click();
    await read;
    await expect(drawer.getByRole('button', catalogButton)).toHaveCount(0);
    await expect(drawer.getByRole('button', { name: '法律实体', exact: true })).toBeVisible();
    await expect(navigation).toHaveAttribute('data-navigation-mode', 'drawer');
  } finally {
    release();
  }
  await drawer.getByRole('button', catalogButton).click();
  await expect(page).toHaveURL(new RegExp(catalog + '$'));
  await expect(page.getByRole('grid')).toBeVisible();
});

test('原生 200% 通过设置查找对象并返回原行', async () => {
  test.setTimeout(90_000);
  const browser = await test.step('启动独立桌面浏览器', () => nativeZoomBrowser(true));
  try {
    const p = browser.page;
    p.setDefaultTimeout(15_000);
    await test.step('登录并等待 200% 缩放后的抽屉导航', async () => {
      await login(p, 'admin');
      await calibrateDesktopWindow(p);
      await browser.setZoom(2);
      await expect(p.locator('[data-navigation-mode]')).toHaveAttribute('data-navigation-mode', 'drawer');
      await expect(p.getByRole('button', { name: '打开导航', exact: true })).toBeVisible();
    });
    await test.step('从设置进入目录', () => openCatalog(p));
    await findByPageTerms(p);
    const query = p.getByRole('textbox', { name: '查询对象名称' });
    await query.fill('薪酬计划');
    await apply(p, '所属模块', 'M09');
    await expect(p.getByRole('grid').getByRole('link')).toHaveText(['薪酬计划', '薪酬计划组成项']);
    await p.getByRole('button', { name: '所属模块：M09' }).click();
    await p.getByRole('dialog').getByRole('button', { name: '清除条件' }).click();
    await p.getByRole('dialog').getByRole('button', { name: '应用', exact: true }).click();
    await query.fill('工资期');
    await query.press('Enter');
    await p.getByRole('button', { name: '验证与复核', exact: true }).click();
    await expect(p.getByRole('grid').getByText(/同月主兼岗共用工资期，按各自组日历计算并保存原件/)).toBeVisible();
    const row = p.getByRole('link', { name: '工资期', exact: true });
    await row.focus();
    await row.press('Enter');
    await expect(p.getByText('一个日历月份', { exact: true })).toBeVisible();
    expect(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await p.getByRole('link', { name: '返回目录' }).click();
    await expect(row).toBeFocused();
    await expect(p.getByRole('button', { name: '验证与复核', exact: true })).toHaveAttribute('aria-pressed', 'true');
    await query.fill('工资日历');
    await apply(p, '所属模块', 'M10');
    const calendar = p.getByRole('link', { name: '薪资组成员日历', exact: true });
    await calendar.press('Enter');
    const entry = p.getByRole('link', { name: '前往办理入口' });
    await entry.press('Enter');
    await expect(p.getByRole('heading', { name: '工资日历', exact: true, level: 1 })).toBeVisible();
    await p.goBack();
    await expect(entry).toBeFocused();
    await p.getByRole('link', { name: '返回目录' }).press('Enter');
    await expect(calendar).toBeFocused();
    await expect(query).toHaveValue('工资日历');
    expect(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await browser.setZoom(1);
  } finally {
    await browser.close();
  }
});

test('读取失败可以重试，零匹配可清除并恢复目录', async ({ page }) => {
  await login(page, 'admin');
  await page.route(
    '**/api/v1/object-catalog',
    (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'TEMPORARILY_UNAVAILABLE', message: '目录暂时不可用' }),
      }),
  );
  await page.goto(catalog);
  const error = page.getByRole('alert').filter({ hasText: '目录暂时不可用' });
  await expect(error).toBeVisible();
  await page.unroute('**/api/v1/object-catalog');
  await error.getByRole('button', { name: '重试' }).click();
  await expect(page.getByRole('link', { name: '人员档案', exact: true })).toBeVisible();
  const query = page.getByRole('textbox', { name: '查询对象名称' });
  await query.fill('查无此类对象');
  await page.getByRole('button', { name: '查询', exact: true }).click();
  await expect(page.getByText('没有匹配的业务对象', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: '清除查询「查无此类对象」' }).click();
  await expect(page.getByRole('link', { name: '人员档案', exact: true })).toBeVisible();
});
