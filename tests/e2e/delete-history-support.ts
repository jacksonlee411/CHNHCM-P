import { randomUUID } from 'node:crypto';
import { open, select } from './bu-support';
import { request } from './dated-object-support';
import { expect, openMoreActions, type Page } from './fixtures';
import { nativeZoomBrowser } from './native-zoom-support';

export async function checkMiddleDelete(
  page: Page, segment: string, reason: string,
  create: (page: Page, country: string) => Promise<string>, menu: (page: Page) => Promise<void>,
) {
  await open(page);
  const code = await create(page, '澳门');
  const path = new URL(page.url()).pathname;
  const api = '/api/v1/' + segment + '/' + path.split('/').at(-1);
  const read = async () => (await request(page, 'GET', api)).body;
  let detail = await read();
  for (const date of ['2021-01-01', '2022-01-01', '2023-01-01']) {
    const result = await request(page, 'POST', api + '/records', {
      expectedSourceVersion: detail.headSourceVersion, anchorRecordId: detail.selectedRecord.recordId,
      effectiveDate: date, operationType: 'CHANGE', operationReason: reason, changes: { name: code + ' ' + date },
    }, randomUUID());
    expect(result.status).toBe(201);
    detail = await read();
  }
  const [, second, removed] = detail.timeline;
  const deletion = api + '/records/' + removed.recordId + '/delete';
  async function editDelete(p: Page, compact = false) {
    if (compact) {
      await p.getByRole('button', {name: /选择生效日期/}).click();
      await p.getByRole('menuitem', {name: '2022-01-01', exact: true}).click();
      await expect(p.getByRole('button', {name: /选择生效日期/})).toContainText('2022-01-01');
    } else {
      await select(p, '2022-01-01');
    }
    await openMoreActions(p);
    await p.getByRole('menuitem', {name: '删除记录', exact: true}).click();
    await expect(p.getByText('2022-01-01 至 2022-12-31', {exact: true})).toBeVisible();
  }
  await page.goto(path);
  let deleteRequests = 0;
  page.on('request', req => { if (req.method() === 'POST' && new URL(req.url()).pathname === deletion) deleteRequests++; });
  await editDelete(page);
  await page.getByRole('button', {name: '取消编辑', exact: true}).click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  expect((await read()).headSourceVersion).toBe(detail.headSourceVersion);
  expect(deleteRequests).toBe(0);

  const zoom = await nativeZoomBrowser();
  try {
    const p = zoom.page;
    await open(p);
    await p.goto(path);
    await zoom.setZoom(2);
    await editDelete(p, true);
    const submitted = p.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === deletion);
    await p.getByRole('button', {name: '确认删除', exact: true}).press('Enter');
    const response = await submitted;
    expect(response.status()).toBe(200);
    const receipt = await response.json();
    expect(receipt).toMatchObject({targetRecordId: removed.recordId, targetRevision: removed.revision,
      effectiveDate: '2022-01-01', selectedRecordId: second.recordId});
    const dates = p.getByRole('button', {name: /选择生效日期/});
    await expect(dates).toContainText('2021-01-01');
    await expect(dates).toHaveAttribute('aria-current', 'date');
    expect(new URL(p.url()).searchParams.get('selectedRecordId')).toBe(second.recordId);
    await dates.click();
    await expect(p.getByRole('menuitem', {name: '2022-01-01', exact: true})).toHaveCount(0);
    await expect(p.getByRole('menuitem', {name: '2023-01-01', exact: true})).toBeVisible();
    await p.keyboard.press('Escape');
    const recovered = await request(p, 'POST', '/api/v1/' + segment + '/submissions/' + receipt.submissionId + '/resolve');
    expect(recovered.status).toBe(200);
    expect(recovered.body).toMatchObject({sourceVersion: receipt.sourceVersion, targetRevision: removed.revision, selectedRecordId: second.recordId});
  } finally {
    await zoom.close();
  }

  await page.setViewportSize({width: 1440, height: 900});
  await page.context().clearCookies();
  await open(page, 'reader');
  await menu(page);
  await page.getByRole('textbox', {name: '搜索编码或名称', exact: true}).fill(code);
  await page.getByRole('button', {name: '查询', exact: true}).click();
  await page.getByRole('link', {name: code + ' 2023-01-01', exact: true}).click();
  await page.getByRole('tab', {name: '变更日志', exact: true}).click();
  await page.getByRole('link', {name: '查看删除前原件', exact: true}).click();
  expect(new URL(page.url()).searchParams.get('selectedRecordId')).toBe(removed.recordId);
  expect(new URL(page.url()).searchParams.get('sourceVersion')).toBe(detail.headSourceVersion);
  await expect(page.getByText(code + ' 2022-01-01', {exact: true}).first()).toBeVisible();
  await expect(page.getByRole('button', {name: '新增记录', exact: true})).toHaveCount(0);
}

export async function checkCatalogReceipt(
  page: Page, segment: 'locations' | 'legal-entities', create: (page: Page, country: string) => Promise<string>,
) {
  await open(page);
  await create(page, '澳门');
  const path = '/api/v1/' + segment + '/' + new URL(page.url()).pathname.split('/').at(-1);
  const original = (await request(page, 'GET', path)).body;
  const day = '2098-12-16';
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  await openMoreActions(page);
  await page.getByRole('menuitem', { name: '停止选用', exact: true }).click();
  await page.locator('#record-date').fill(day);
  const ending = page.waitForResponse(r => r.request().method() === 'POST' &&
    new URL(r.url()).pathname === path + (segment === 'locations' ? '/stop-selection' : '/deactivate'));
  await button('确认停止选用').click();
  const stop = await (await ending).json();
  await expect(page.locator('.object-form')).toHaveCount(0);
  await select(page, day);
  await openMoreActions(page);
  await page.getByRole('menuitem', { name: '删除记录', exact: true }).click();
  const region = page.getByRole('region', { name: (segment === 'locations' ? '地点' : '法律实体') + '提交结果' });
  const recover = region.getByRole('button', { name: '查看保存结果', exact: true });
  let releaseResponse!: () => void;
  const held = new Promise<void>(resolve => { releaseResponse = resolve; });
  await page.route('**' + path + '/records/' + stop.targetRecordId + '/delete', async route => {
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    expect(await response.json()).toMatchObject({
      targetRecordId: stop.targetRecordId, targetRevision: stop.targetRevision,
      selectedRecordId: original.selectedRecord.recordId,
    });
    await held;
    await route.abort('connectionreset');
  }, { times: 1 });
  try {
    await button('确认删除').click();
    await expect(recover).toBeVisible();
    await expect(recover).toBeDisabled();
  } finally {
    releaseResponse();
  }
  await expect(recover).toBeEnabled();
  await page.reload({ waitUntil: 'domcontentloaded' });
  await recover.click();
  const applicable = region.getByRole('link', { name: '查看删除后当日资料' });
  const newTab = await page.context().newPage();
  try {
    await newTab.goto(new URL((await applicable.getAttribute('href'))!, page.url()).href);
    await expect(newTab.getByText('正在查看只读历史资料', { exact: true })).toBeVisible();
    expect(new URL(newTab.url()).searchParams.get('selectedRecordId')).toBe(original.selectedRecord.recordId);
  } finally { await newTab.close(); }
  await region.getByRole('link', { name: '查看被删原件' }).click();
  await expect(page.getByText('已删除记录原件，只读。下方保留删除前内容与期间。', { exact: true })).toBeVisible();
  const ref = new URL(page.url()).searchParams;
  const selected = (await request(page, 'GET', path + '?' + new URLSearchParams({
    sourceVersion: ref.get('sourceVersion')!, selectedRecordId: ref.get('selectedRecordId')!,
  }))).body.selectedRecord;
  expect(selected.revision).toBe(stop.targetRevision);
  expect(selected.operationSummary.operationSourceVersion).toBe(stop.sourceVersion);
}

export async function checkCatalogPermissions(
  page: Page, segment: 'locations' | 'legal-entities', create: (page: Page, country: string) => Promise<string>,
  menu: (page: Page) => Promise<void>,
) {
  const { withPolicy } = await import('./grants');
  await open(page);
  const code = await create(page, '澳门');
  const path = '/api/v1/' + segment + '/' + new URL(page.url()).pathname.split('/').at(-1);
  const first = (await request(page, 'GET', path)).body;
  const site = segment === 'locations';
  const object = site ? 'location' : 'legalentity';
  const field = site ? 'postalCode' : 'registrationNumber';
  const name = site ? '地点名称' : '法律实体名称';
  await withPolicy(page, async (where, mutate) => {
    mutate(`UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'${field}') WHERE ${where} AND action='${object}.read'`);
    await menu(page);
    await page.getByRole('textbox', { name: '搜索编码或名称' }).fill(code);
    await page.getByRole('button', { name: '查询', exact: true }).click();
    await page.getByRole('link', { name: first.selectedRecord.name, exact: true }).click();
    await openMoreActions(page);
    await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
    const form = page.locator('.object-form');
    await expect(form.getByRole('textbox', {name: site ? '邮政编码' : '登记号码'})).toHaveCount(0);
    if (!site) await expect(form.getByLabel('法定登记日')).toHaveCount(0);
    const restricted = await request(page, 'GET', path + '?sourceVersion=' + first.headSourceVersion);
    expect(restricted.body.selectedRecord).not.toHaveProperty(field);
    if (!site) expect(restricted.body.selectedRecord).not.toHaveProperty('registrationDate');
    await form.getByRole('textbox', { name, exact: true }).fill('未获权提交的名称');
    const save = page.getByRole('button', { name: '保存', exact: true });
    await expect(save).toBeEnabled();
    const correction = path + '/records/' + first.selectedRecord.recordId + '/correct';
    await page.route('**' + correction, async route => {
      mutate(`DELETE FROM access.subject_grant WHERE ${where} AND action='${object}.record.correct'`);
      await route.continue();
    }, { times: 1 });
    const [refusal] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === correction),
      save.click(),
    ]);
    expect(refusal.status()).toBe(403);
    expect((await request(page, 'GET', path)).body.headSourceVersion).toBe(first.headSourceVersion);
    mutate(`DELETE FROM access.subject_grant WHERE ${where} AND action='${object}.history.read'`);
    expect((await request(page, 'GET', path + '?sourceVersion=' + first.headSourceVersion)).status).toBe(403);
  });
}

export async function checkCatalogCorrection(
  page: Page, segment: 'locations' | 'legal-entities', create: (page: Page, country: string) => Promise<string>,
) {
  const { withPolicy } = await import('./grants');
  await open(page);
  await create(page, '澳门');
  const site = segment === 'locations';
  const prefix = site ? 'location' : 'legalentity';
  const path = '/api/v1/' + segment + '/' + new URL(page.url()).pathname.split('/').at(-1);
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  const name = page.getByRole('textbox', { name: site ? '地点名称' : '法律实体名称', exact: true });
  const correct = async () => {
    await openMoreActions(page);
    await page.getByRole('menuitem', { name: '更正记录', exact: true }).click();
  };
  const base = (await request(page, 'GET', path)).body;
  await openMoreActions(page);
  await page.getByRole('menuitem', { name: '停止选用', exact: true }).click();
  await page.locator('#record-date').fill('2097-12-16');
  await button('确认停止选用').click();
  await expect(page.locator('.object-form')).toHaveCount(0);
  await withPolicy(page, async (where, mutate) => {
    mutate(`UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'operationType') WHERE ${where} AND action='${prefix}.read'`);
    await page.reload();
    await select(page, '2097-12-16');
    await correct();
    await expect(name).toBeDisabled();
    await expect(page.locator('.object-form').getByText('操作类型', { exact: true })).toHaveCount(0);
    await expect(page.locator('.object-form').getByText('操作原因', { exact: true })).toHaveCount(0);
    await expect(page.locator('#record-date')).toHaveValue('2097-12-16');
    await button('取消编辑').click();
    await expect(button('更多操作')).toBeFocused();
  });
  await page.reload();
  await select(page, base.selectedRecord.effectiveDate);
  await correct();
  await name.fill('😀');
  await button('保存').click();
  await expect(name).toBeFocused();
  await expect(page.locator('.object-form-error')).toBeVisible();
  await name.fill('本窗口更名');
  const correction = path + '/records/' + base.selectedRecord.recordId + '/correct';
  await page.route('**' + correction, async route => {
    const other = await route.fetch({
      headers: { ...route.request().headers(), 'idempotency-key': randomUUID() },
      postData: { ...route.request().postDataJSON(), changes: { name: '另一窗口更名' } },
    });
    expect(other.status()).toBe(200);
    await route.continue();
  }, {times: 1});
  const reply = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === correction);
  await button('保存').click();
  expect((await reply).status()).toBe(409);
  await expect(page.locator('.object-form-error')).toBeFocused();
  await expect(name).toHaveValue('本窗口更名');
  expect((await request(page, 'GET', path)).body.selectedRecord.name).toBe('另一窗口更名');
}
