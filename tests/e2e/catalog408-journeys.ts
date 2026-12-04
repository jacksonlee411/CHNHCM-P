import { expect, openMoreActions, type Page } from './fixtures';
import { seed } from './hire-fixture';
import { request } from './dated-object-support';
import { namedMenu308, date308, reach308, reference308, evidence308 } from './staffing308-support';
import { pickPositionReference } from './staffing312-support';
import { create as createLocation } from './location204-support';
import { openPersonnel } from './app-navigation';

type Sample = Awaited<ReturnType<typeof seed>>;
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

async function action(page: Page, label: string) {
  await openMoreActions(page);
  await page.getByRole('menuitem', { name: label, exact: true }).click();
}
async function submit(page: Page, label: string, path: string, status: number) {
  const control = button(page, label);
  await reach308(page, control);
  await expect(control).toBeEnabled();
  await control.focus();
  await expect(control).toBeFocused();
  const geometry = await control.evaluate((el) => {
    const bounds = el.getBoundingClientRect();
    const body = document.querySelector<HTMLElement>('[data-page-scroll]');
    const internalScroll = body && /auto|scroll/.test(getComputedStyle(body).overflowY);
    const scroll = internalScroll ? body : document.scrollingElement!;
    return {
      viewport: [innerWidth, innerHeight],
      dpr: devicePixelRatio,
      focused: el === document.activeElement,
      top: bounds.top,
      bottom: bounds.bottom,
      scrollContainer: scroll.getAttribute('aria-label') ?? scroll.tagName,
      scrollHeight: scroll.scrollHeight,
      clientHeight: scroll.clientHeight,
      scrollTop: scroll.scrollTop,
    };
  });
  console.log(JSON.stringify({ action: label, ...geometry }));
  expect(geometry.top).toBeGreaterThanOrEqual(-1);
  expect(geometry.bottom).toBeLessThanOrEqual(geometry.viewport[1] + 1);
  const read = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === path,
    { timeout: 15000 },
  );
  await control.press('Enter');
  const response = await read;
  const body = await response.json();
  expect(response.status(), body.message).toBe(status);
  return body;
}
async function enterLegal(page: Page, name: string) {
  await namedMenu308(page, '法律实体', '组织配置', '/settings/organization/legal-entities');
  await page.getByRole('textbox', { name: '搜索编码或名称' }).fill(name);
  await button(page, '查询').click();
  await page.getByRole('link', { name, exact: true }).click();
}
export async function location408(page: Page, sample: Sample) {
  await reference308(page, 'admin');
  const code = await createLocation(page, '澳门');
  const site = code + '办公地点';
  const id = new URL(page.url()).pathname.split('/').at(-1);
  const path = '/api/v1/locations/' + id;
  await action(page, '关闭运营');
  await page.locator('#record-date').fill('2027-04-16');
  await submit(page, '确认关闭', path + '/deactivate', 201);
  await date308(page, '2027-04-16');
  await expect(page.getByText('已关闭', { exact: true })).toBeVisible();
  await action(page, '重开运营');
  await page.locator('#record-date').fill('2027-04-20');
  const reopened = await submit(page, '确认重开', path + '/reactivate', 201);
  await date308(page, '2027-04-20');
  await expect(page.getByText('运营中', { exact: true })).toBeVisible();
  await namedMenu308(page, '岗位', '职务配置', '/settings/staffing/positions');
  await page.getByRole('link', { name: '新建', exact: true }).click();
  await page.getByRole('textbox', { name: '名称', exact: true }).fill('重开日岗位' + code);
  await page.getByRole('textbox', { name: '编码', exact: true }).fill('P' + code);
  await page.getByLabel('生效日期').and(page.locator('input')).fill('2027-04-15');
  await pickPositionReference(page, 'departmentId', '所属部门', sample.department);
  await pickPositionReference(page, 'jobId', '职务', sample.job);
  await page.locator('#staffing-locationId').click();
  const picker = page.getByRole('dialog', { name: '选择工作地点' });
  await picker.getByRole('textbox').fill(site);
  await expect(picker.getByText('拟定期间没有匹配的资料')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByLabel('生效日期').and(page.locator('input')).fill('2027-04-20');
  await pickPositionReference(page, 'locationId', '工作地点', site);
  const saved = await submit(page, '保存', '/api/v1/positions', 201);
  await expect(page.getByRole('heading', { name: '重开日岗位' + code, level: 1 })).toBeVisible();
  await page.getByRole('tab', { name: '变更日志', exact: true }).click();
  await page.getByRole('link', { name: '查看当次资料', exact: true }).first().click();
  await expect(page.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
  await expect(page.getByText(site, { exact: true }).first()).toBeVisible();
  const original = await request(
    page,
    'GET',
    '/api/v1/positions/' + saved.objectId + '?sourceVersion=' + saved.sourceVersion,
  );
  expect(original.body.selectedRecord.positionAdoptions.locationId.sourceVersion).toBe(
    reopened.sourceVersion,
  );
  await evidence308(page, '408 地点和岗位');
}
export async function legal408(page: Page, sample: Sample) {
  await reference308(page, 'admin');
  await enterLegal(page, sample.employer);
  await page.getByRole('link', { name: '用途与绑定', exact: true }).click();
  await expect(page.getByRole('heading', { name: '用途与绑定' })).toBeVisible();
  const path = '/api/v1/legal-entities/' + sample.employerId + '/purposes';
  const purposePage = page;
  const person = await page.context().newPage();
  page.setDefaultTimeout(12000);
  person.setDefaultTimeout(12000);
  try {
    await person.goto(page.url());
    await openPersonnel(person);
    const search = person.getByLabel('姓名或人员编号');
    await search.fill(sample.name);
    await search.press('Enter');
    await person.locator('a[data-object-link]').filter({ hasText: sample.name }).first().click();
    await person.getByRole('link', { name: '办理入职', exact: true }).click();
    for (const [label, value] of [
      ['到岗日', '2027-04-01'],
      ['任期至（含当日）', '2027-04-18'],
    ]) {
      const date = person.getByRole('textbox', { name: new RegExp('^' + label.split('（')[0]) });
      await date.fill(value);
      await date.press('Tab');
    }
    for (const [label, value] of [
      ['部门', sample.department],
      ['职务', sample.job],
      ['用人单位', sample.employer],
    ]) {
      await person.getByRole('combobox', { name: new RegExp('^' + label) }).fill(value);
      await person.getByRole('option', { name: value, exact: true }).click();
    }
    await person.getByRole('textbox', { name: /^任用通知说明/ }).fill('四月任用通知');
    await expect(button(person, '保存')).toBeEnabled();
    await button(purposePage, '更正记录').click();
    const until = purposePage.getByLabel('首个不适用日');
    await until.fill('2027-04-16');
    await until.press('Tab');
    const ended = await submit(purposePage, '保存', path, 200);
    await submit(person, '保存', '/api/v1/hires', 409);
    const daily = await request(
      person,
      'GET',
      '/api/v1/persons/' + sample.id + '/employment?businessAt=2027-04-01',
    );
    expect(daily.body).toMatchObject({ people: 0, assignments: 0 });
    const last = person.getByRole('textbox', { name: /^任期至/ });
    await last.fill('2027-04-15');
    await last.press('Tab');
    const hire = await submit(person, '保存', '/api/v1/hires', 200);
    await expect(person.getByRole('heading', { name: '本人办理历史' })).toBeVisible();
    await button(purposePage, '更正记录').click();
    await until.fill('2027-04-15');
    await until.press('Tab');
    await submit(purposePage, '保存', path, 409);
    await expect(purposePage.getByRole('alert').filter({ hasText: '任职期间' })).toBeFocused();
    await button(purposePage, '取消编辑').click();
    await button(purposePage, '放弃修改').click();
    await purposePage.getByRole('link', { name: '返回法律实体' }).click();
    await action(purposePage, '更正记录');
    await purposePage
      .getByRole('textbox', { name: '法律实体名称', exact: true })
      .fill(sample.employer + '更名');
    await purposePage.getByLabel('法定登记日').fill('1998-05-06');
    const before = await request(page, 'GET', '/api/v1/legal-entities/' + sample.employerId);
    await submit(
      purposePage,
      '保存',
      '/api/v1/legal-entities/' +
        sample.employerId +
        '/records/' +
        before.body.selectedRecord.recordId +
        '/correct',
      200,
    );
    await expect(
      purposePage.getByRole('heading', { name: sample.employer + '更名', level: 1 }),
    ).toBeVisible();
    await expect(button(person, '查看原办理')).toHaveAttribute('aria-expanded', 'true');
    await person.getByText('主体与用途来源', { exact: true }).click();
    await expect(person.getByText('单位身份 ' + sample.employerId, { exact: true })).toBeVisible();
    await expect(person.getByText('2027-04-01 起 · ' + sample.employer, { exact: true })).toBeVisible();
    await person.getByRole('link', { name: '查看当时用途与绑定' }).click();
    await expect(person).toHaveURL((u) => u.searchParams.get('ruleVersion') === ended.version);
    await expect(person.getByText('设立及用工资格', { exact: true })).toBeVisible();
    const sources = await request(page, 'GET', '/api/v1/employment-actions/' + hire.action);
    expect(sources.body.sources.legal[0]).toMatchObject({
      entityName: sample.employer,
      purposeVersion: ended.version,
      entityVersion: before.body.headSourceVersion,
    });
    await purposePage.getByRole('link', { name: '用途与绑定' }).click();
    await button(purposePage, '新增').click();
    await purposePage.getByRole('combobox', { name: '主体用途' }).click();
    await purposePage.getByRole('option', { name: '付款', exact: true }).click();
    await purposePage.getByLabel('生效日期').fill('2027-04-17');
    await purposePage.getByLabel('资格或绑定依据').fill('试办付款资格');
    const published = await submit(purposePage, '保存', path, 200);
    const payment = purposePage.locator('.object-detail-section').filter({
      has: purposePage.getByRole('heading', { name: '付款 · 资格声明' }),
    });
    await payment.getByRole('button', { name: '删除记录' }).click();
    await button(purposePage, '取消编辑').click();
    expect((await request(page, 'GET', path)).body.version).toBe(published.version);
    await payment.getByRole('button', { name: '删除记录' }).click();
    const deleted = await submit(purposePage, '确认删除', path + '/delete', 200);
    expect(deleted.deleted.previousVersion).toBe(published.version);
    await button(purposePage, '查看删除后当日资料').click();
    await expect(purposePage.getByText('2027-04-17 适用资料')).toBeVisible();
    await expect(purposePage.getByText('试办付款资格', { exact: true })).toHaveCount(0);
    await button(purposePage, '查看被删原件').click();
    await expect(purposePage.getByText('试办付款资格', { exact: true })).toBeVisible();
    await expect(purposePage).toHaveURL((u) => u.searchParams.get('ruleRecord') === deleted.deleted.recordId);
    await button(purposePage, '查看整份来源').click();
    await expect(purposePage.getByText('设立及用工资格', { exact: true })).toBeVisible();
    await evidence308(person, '408 直接入职及原件');
    await evidence308(page, '408 法律实体及用途');
  } finally {
    await person.close();
  }
}
