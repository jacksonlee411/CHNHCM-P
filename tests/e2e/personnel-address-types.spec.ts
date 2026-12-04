import { randomUUID } from 'node:crypto';
import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';
import { namedMenu308, reference308, reach308 } from './staffing308-support';
import { openPersonnel as menu } from './app-navigation';
import { request } from './dated-object-support';
import { nativeZoomBrowser } from './native-zoom-support';

async function search(page: Page, name: string) {
  await page.getByLabel('姓名或人员编号').fill(name);
  await page.getByLabel('姓名或人员编号').press('Enter');
  await expect(page.getByRole('link', { name, exact: true })).toBeVisible();
}
async function select(page: Page, name: string, option: string) {
  await page.getByRole('combobox', { name, exact: true }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}
async function sample(page: Page) {
  await page.goto('/');
  await page.getByLabel('登录名').fill('admin');
  await page.getByLabel('密码').fill('admin1234567');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await expect(page.getByRole('button', { name: '退出' })).toBeVisible();
  const name = '配置试点' + randomUUID().slice(0, 8);
  const person = await request(page, 'POST', '/api/v1/persons', { submissionId: randomUUID(), name });
  expect(person.status).toBe(200);
  const path = '/api/v1/persons/' + person.body.id;
  const source = await request(page, 'POST', path + '/corrections', {
    submissionId: randomUUID(),
    expectedSourceVersion: person.body.sourceVersion,
    addresses: [{ fields: { addressType: '居住地址', addressCountry: '合成地区', street: '一号' } }],
  });
  expect(source.status).toBe(200);
  return { name, path };
}

for (const mode of ['1440×900', '1440×540', '原生200%']) {
  test('317 地址类型配置与个人资料整页保存 ' + mode, async ({ page: standard }) => {
    test.setTimeout(180000);
    const zoom = mode === '原生200%' ? await nativeZoomBrowser() : undefined;
    const page = zoom?.page || standard;
    try {
      if (!zoom) await page.setViewportSize({ width: 1440, height: mode === '1440×540' ? 540 : 900 });
      const { path, name } = await sample(page);
      if (zoom) await zoom.setZoom(2);
      await reference308(page, 'admin');
      const button = (label: string) => page.getByRole('button', { name: label, exact: true });
      const catalog = '/api/v1/person-address-types',
        title = '宿舍' + randomUUID().slice(0, 6);
      await namedMenu308(page, '地址类型', '人员配置', '/settings/personnel/address-types');
      const beforeCancel = (await request(page, 'GET', catalog)).body.items;
      await page.getByRole('link', { name: '新建' }).click();
      await expect(page.getByRole('heading', { name: '新建地址类型', exact: true })).toBeVisible();
      await button('保存').press('Enter');
      await expect(page.getByRole('textbox', { name: '编码', exact: true })).toBeFocused();
      expect(await page.locator('#type-code').evaluate(el => (el as HTMLInputElement).validity.valueMissing)).toBe(true);
      const nameField = page.getByRole('textbox', { name: '名称', exact: true });
      await reach308(page, nameField);
      expect(
        await nameField.evaluate((el) => ({
          label: getComputedStyle(document.querySelector('.object-form .object-field-label')!).fontSize,
          value: getComputedStyle(el).fontSize,
          height: el.closest('.MuiInputBase-root')!.getBoundingClientRect().height,
        })),
      ).toEqual({ label: '13px', value: '14px', height: 32 });
      await page.getByRole('textbox', { name: '名称', exact: true }).fill('取消样本');
      await button('取消').click();
      await button('放弃修改').click();
      expect((await request(page, 'GET', catalog)).body.items).toEqual(beforeCancel);
      await page.getByRole('link', { name: '新建' }).click();
      await expect(page.getByRole('heading', { name: '新建地址类型', exact: true })).toBeVisible();
      await expect(page.getByRole('textbox', { name: '首次生效日', exact: true })).toHaveValue(
        '1900-01-01',
      );
      await page
        .getByRole('textbox', { name: '编码', exact: true })
        .fill('DORM-' + randomUUID().slice(0, 8));
      await page.getByRole('textbox', { name: '名称', exact: true }).fill(title);
      await page.getByRole('spinbutton', { name: '排序', exact: true }).fill('5');
      await button('取消').click();
      await button('继续编辑').click();
      await button('保存').click();
      await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
      const created = (await request(page, 'GET', catalog)).body.items.find(
        (v: { name: string }) => v.name === title,
      );
      const selectDay = async (day: string) => {
        const timeline = page.getByRole('navigation', { name: '生效日期' });
        await expect(timeline).toBeVisible();
        const compact = timeline.locator('[data-date-menu="all"]');
        if (await compact.isVisible()) {
          await compact.click();
          await page.getByRole('menuitem', { name: day, exact: true }).click();
        } else if (day === '1900-01-01') {
          await timeline.getByRole('button', { name: '2099-06-01', exact: true }).press('Home');
          await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
          await expect(timeline.getByRole('button', { name: day, exact: true })).toBeFocused();
          await page.keyboard.press('Enter');
        } else {
          await timeline.getByRole('button', { name: day, exact: true }).press('Enter');
        }
      };
      const detailPage = page.getByRole('region', { name: '地址类型详情' });
      await button('停用').click();
      const stopInput = page.getByRole('textbox', { name: '停用生效日', exact: true });
      await stopInput.fill('1899-12-31');
      await button('保存').click();
      await expect(page.getByRole('alert')).toContainText('不得早于首次生效日');
      await expect(stopInput).toBeFocused();
      expect((await request(page, 'GET', catalog + '/' + created.id)).body.item.revision).toBe(created.revision);
      await stopInput.fill('2099-06-01');
      await button('保存').click();
      await expect(page.getByRole('navigation', { name: '生效日期' }).locator('[aria-current="date"]')).toContainText('2099-06-01');
      await expect(detailPage).toContainText('2099-06-01 · 停用');
      await button('更正').click();
      await page.getByRole('spinbutton', { name: '排序', exact: true }).fill('6');
      await button('保存').click();
      await expect(detailPage).toContainText('2099-06-01 · 停用');
      expect(new URL(page.url()).searchParams.get('day')).toBe('2099-06-01');
      await selectDay('1900-01-01');
      await expect(detailPage).toContainText('1900-01-01 · 启用');
      const scheduled = (await request(page, 'GET', catalog + '/' + created.id)).body.item;
      await menu(page);
      await search(page, name);
      await page.getByRole('link', { name, exact: true }).click();
      await button('更正资料').click();
      await button('编辑 · 居住地址').click();
      await select(page, '地址类型', title);
      await page.getByLabel('详细地址').fill('合成宿舍三号');
      await button('应用').click();
      const rename = await request(page, 'POST', catalog, {
        id: created.id,
        expectedRevision: scheduled.revision,
        submissionId: randomUUID(),
        name: title + '新名',
        sortOrder: 5,
        selectable: true,
      });
      expect(rename.status).toBe(200);
      await button('保存').click();
      const dialog = page.getByRole('dialog');
      await expect(dialog).toBeVisible();
      await expect(dialog.getByLabel('详细地址')).toHaveValue('合成宿舍三号');
      await expect(dialog).toContainText('重新选择');
      await select(page, '地址类型', title + '新名');
      await button('应用').click();
      await button('保存').click();
      await expect(button('更正资料')).toBeVisible();
      const prior = (await request(page, 'GET', path)).body.addresses[0];
      expect(prior.addressTypeAdoption.revision).toBe(rename.body.revision);
      await namedMenu308(page, '地址类型', '人员配置', '/settings/personnel/address-types');
      await page.getByRole('link', { name: title + '新名', exact: true }).click();
      await selectDay('2099-06-01');
      await button('更正').click();
      await expect(page.getByRole('textbox', { name: '停用生效日', exact: true })).toHaveValue(
        '2099-06-01',
      );
      await page.getByRole('textbox', { name: '停用生效日', exact: true }).fill('2001-01-01');
      await button('保存').click();
      await expect(detailPage).toContainText('2001-01-01 · 停用');
      expect(new URL(page.url()).searchParams.get('day')).toBe('2001-01-01');
      await expect(detailPage.locator('.object-identity-summary')).toContainText('停用');
      await menu(page);
      await search(page, name);
      await page.getByRole('link', { name, exact: true }).click();
      await button('更正资料').click();
      await button('编辑 · ' + title + '新名').click();
      await page.getByLabel('详细地址').fill('合成宿舍五号');
      await button('应用').click();
      await button('保存').click();
      await expect(button('更正资料')).toBeVisible();
      const after = (await request(page, 'GET', path)).body.addresses[0];
      expect(after.addressTypeAdoption).toEqual(prior.addressTypeAdoption);
      expect(after.fields.street).toBe('合成宿舍五号');
      await namedMenu308(page, '地址类型', '人员配置', '/settings/personnel/address-types');
      await page.getByRole('link', { name: title + '新名', exact: true }).click();
      await selectDay('2001-01-01');
      await button('删除记录').click();
      await button('取消').click();
      await expect(detailPage).toContainText('2001-01-01 · 停用');
      await button('删除记录').click();
      await button('确认删除').click();
      await expect(detailPage.locator('.object-identity-summary')).toContainText('启用');
      await expect(detailPage).toContainText('1900-01-01 · 启用');
      await expect(detailPage).toContainText('未安排');
      await expect(button('重新启用')).toHaveCount(0);
      await page.getByRole('tab', { name: '变更日志' }).click();
      await expect(page.getByRole('tabpanel', { name: '变更日志' })).toBeVisible();
      await expect(detailPage).toContainText('删除记录');
      await button('被删停用原件').click();
      await expect(detailPage).toContainText('2001-01-01');
      await expect(detailPage).toContainText('正在查看只读历史资料');
      const original = new URL(page.url());
      expect(original.searchParams.get('revision')).toBeTruthy();
      await page.reload();
      await expect(detailPage).toContainText('2001-01-01');
      await expect(detailPage.locator('.object-identity-summary')).not.toContainText('今日状态');
      await expect(button('更正')).toHaveCount(0);
      const rawTime = detailPage.locator('time');
      const originalTime = await rawTime.getAttribute('datetime');
      expect(originalTime).toMatch(/^\d{4}-\d{2}-\d{2}T/);
      await detailPage.getByText('原始记录时刻', { exact: true }).click();
      await expect(detailPage.locator('details[open]')).toContainText(originalTime!);
      await button('返回当前修订').press('Enter');
      await expect(button('被删停用原件')).toBeFocused();
      expect(new URL(page.url()).searchParams.has('revision')).toBe(false);
      await expect(detailPage).toContainText('未安排');
      const missingDay = new URL(page.url());
      missingDay.searchParams.delete('tab');
      missingDay.searchParams.set('day', '2005-08-01');
      await page.goto(missingDay.href);
      await expect(page.getByRole('alert')).toContainText('所选日期已不在当前时间轴');
      await expect(button('更正')).toHaveCount(0);
      await button('返回当前记录').click();
      await expect(button('更正')).toBeVisible();
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1),
      ).toBeTruthy();
    } finally {
      await zoom?.close();
    }
  });
}

test('408 地址类型从列表查回删除回执，后来更名仍打开原修订', async ({ page }) => {
  const catalog = '/api/v1/person-address-types';
  const list = '/settings/personnel/address-types';
  await page.goto('/');
  await page.getByLabel('登录名').fill('admin');
  await page.getByLabel('密码').fill('admin1234567');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await page.getByRole('button', { name: '切换应用', exact: true }).waitFor();
  const title = '回执地址' + randomUUID().slice(0, 8);
  const created = await request(page, 'POST', catalog, {
    submissionId: randomUUID(), code: 'RE-' + randomUUID().slice(0, 8),
    name: title, sortOrder: 0, firstDay: '1900-01-01', stopDay: '1900-01-01',
  });
  expect(created.status).toBe(200);
  await namedMenu308(page, '地址类型', '人员配置', list);
  await page.getByRole('link', { name: title, exact: true }).click();
  await page.getByRole('button', { name: '删除记录', exact: true }).click();
  const deletePath = catalog + '/' + created.body.id + '/stop/delete';
  await page.route('**' + deletePath, async route => {
    const accepted = await route.fetch();
    expect(accepted.status()).toBe(200);
    await route.abort('connectionreset');
  });
  await page.getByRole('button', { name: '确认删除', exact: true }).click();
  const checkResult = page.getByRole('button', { name: '查回结果', exact: true });
  await expect(checkResult).toBeEnabled();
  const removed = (await request(page, 'GET', catalog + '/' + created.body.id)).body.item;
  expect(removed.stopDay).toBeUndefined();
  expect((await request(page, 'POST', catalog, {
    submissionId: randomUUID(), id: removed.id, expectedRevision: removed.revision,
    name: title + '后来更名', sortOrder: 2,
  })).status).toBe(200);
  await page.getByRole('link', { name: '返回列表', exact: true }).click();
  await page.reload();
  await checkResult.click();
  await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
  expect(new URL(page.url()).searchParams.get('revision')).toBe(removed.revision);
  const history = page.getByRole('tabpanel', { name: '变更日志' });
  await expect(history).toContainText('删除记录');
  await page.getByRole('button', { name: '被删停用原件', exact: true }).click();
  await expect(history).toContainText('1900-01-01');
  expect(new URL(page.url()).searchParams.get('revision')).toBe(created.body.revision);
  await expect(history).toContainText('操作者标识');
  await page.goBack();
  await expect(page.getByRole('button', { name: '被删停用原件', exact: true })).toBeFocused();
  await page.getByRole('button', { name: '返回当前修订', exact: true }).click();
  await expect(page.getByRole('heading', { name: title + '后来更名', exact: true })).toBeVisible();
});

test('408 新增地址类型已提交，离开表单后按原提交查回', async ({ page }) => {
  const catalog = '/api/v1/person-address-types';
  const list = '/settings/personnel/address-types';
  await page.goto('/');
  await page.getByLabel('登录名').fill('admin');
  await page.getByLabel('密码').fill('admin1234567');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await namedMenu308(page, '地址类型', '人员配置', list);
  await page.getByRole('link', { name: '新建', exact: true }).click();
  const title = '保存后离开' + randomUUID().slice(0, 8);
  await page.getByRole('textbox', { name: '编码', exact: true }).fill('AW-' + randomUUID().slice(0, 8));
  await page.getByRole('textbox', { name: '名称', exact: true }).fill(title);
  let acknowledge!: () => void;
  const delayedReply = new Promise<void>(resolve => { acknowledge = resolve; });
  let accepted!: (value: { id: string; revision: string }) => void;
  const receipt = new Promise<{ id: string; revision: string }>(resolve => { accepted = resolve; });
  await page.route('**' + catalog, async route => {
    if (route.request().method() !== 'POST') return route.continue();
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    accepted(await response.json());
    await delayedReply;
    await route.fulfill({ response });
  });
  await page.getByRole('button', { name: '保存', exact: true }).click();
  const saved = await receipt;
  await page.getByRole('link', { name: '返回列表', exact: true }).click();
  await page.getByRole('button', { name: '放弃修改', exact: true }).click();
  await expect(page.getByRole('heading', { name: '地址类型', exact: true })).toBeVisible();
  const delivered = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === catalog);
  acknowledge();
  await (await delivered).finished();
  await page.getByRole('button', { name: '查回结果', exact: true }).click();
  await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
  const url = new URL(page.url());
  expect(url.pathname).toBe(list + '/' + saved.id);
  expect(url.searchParams.get('revision')).toBe(saved.revision);
});

test('408 从本人资料移除同类型两份地址中的第一份', async ({ page }) => {
  const { name, path } = await sample(page);
  const catalog = '/api/v1/person-address-types';
  const post = async (url: string, body: object) => {
    const result = await request(page, 'POST', url, { ...body, submissionId: randomUUID() });
    expect(result.status).toBe(200);
    return result.body;
  };
  const read = async () => (await request(page, 'GET', path)).body;
  const type = await post(catalog, { code: 'R408-' + randomUUID().slice(0, 8), firstDay: '1900-01-01', name: '东舍', sortOrder: 7 });
  const add = async (revision: string, street: string) => post(path + '/corrections', {
    expectedSourceVersion: (await read()).sourceVersion,
    addresses: [{ addressTypeChoice: {id: type.id, revision}, fields: {addressCountry: '合成地区', street} }],
  });
  await add(type.revision, '甲七号');
  const changed = await post(catalog, { id: type.id, expectedRevision: type.revision, name: '东舍新名', sortOrder: 7 });
  await add(changed.revision, '乙八号');
  const before = await read();
  const rows = before.addresses;
  type Address = { fields: {street: string}; addressTypeAdoption: { revision: string } };
  expect(rows.find((r: Address) => r.fields.street === '甲七号').addressTypeAdoption.revision).toBe(type.revision);
  expect(rows.find((r: Address) => r.fields.street === '乙八号').addressTypeAdoption.revision).toBe(changed.revision);
  await menu(page);
  await search(page, name);
  await page.getByRole('link', { name, exact: true }).click();
  const button = (label: string) => page.getByRole('button', {name:label, exact:true});
  const addresses = page.locator('#profile-addresses');
  for (const save of [false, true]) {
    await button('更正资料').click();
    await addresses.getByRole('row').filter({hasText:'甲七号'}).getByRole('button', {name:'移除'}).click();
    await expect(addresses).not.toContainText('甲七号');
    expect((await read()).sourceVersion).toBe(before.sourceVersion);
    if (save) await button('保存').press('Enter');
    else {
      await button('取消').click();
      await button('放弃修改').click();
      expect((await read()).addresses).toEqual(rows);
    }
    await expect(button('更正资料')).toBeVisible();
  }
  expect((await read()).addresses).toEqual(rows.filter((r: Address) => r.fields.street !== '甲七号'));
  await expect(addresses).toContainText('乙八号');
  await expect(addresses).not.toContainText('甲七号');
});
