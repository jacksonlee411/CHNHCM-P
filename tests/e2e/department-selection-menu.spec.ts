import { test, expect } from './fixtures';
import { open } from './bu-support';
import { apiBU, apiDepartment, departmentKind, menu } from './dated-object-support';
import { withPolicy } from './grants';

test('Q131-V15 正常新建首次无搜索父候选，无选择和导航预热', async ({ page }) => {
  await open(page);
  const bu = await apiBU(page), parent = await apiDepartment(page, bu.id);
  const hidden = await apiDepartment(page, bu.id);
  const calls: string[] = [];
  page.on('request', request => {
    const path = new URL(request.url()).pathname;
    if (path.startsWith('/api/v1/departments')) calls.push(path);
  });
  expect(parent.id).toMatch(/^[0-9a-f-]{36}$/);
  await withPolicy(page, async (where, mutate) => {
    // Both parents have the same dated BU. Only one is granted as a reference.
    mutate(`UPDATE access.subject_grant SET scope_kind='department',scope_id='${parent.id}' WHERE ${where}`);
    await menu(page, departmentKind);
    await expect(page.getByRole('grid', { name: '部门列表', exact: true })).toBeVisible();
    expect(calls.filter(path => /selection|navigation|references\/parents/.test(path))).toEqual([]);
    await page.getByRole('link', { name: '新建', exact: true }).click();
    // The candidate fixture starts in 2026; initial master-data default remains 1900.
    await expect(page.locator('#department-effectiveDate')).toHaveValue('1900-01-01');
    await page.locator('#department-effectiveDate').fill('2026-01-01');
    const response = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/departments/references/parents');
    await page.getByRole('combobox', { name: '行政上级', exact: true }).click();
    const received = await response;
    expect(received.status()).toBe(200);
    const input = received.request().postDataJSON();
    expect(input.q ?? '').toBe('');
    expect(input.context).toMatchObject({ mode: 'create', effectiveDate: '2026-01-01' });
    expect(input.context).not.toHaveProperty('managementBuId');
    const data = await received.json();
    expect(data.count).toBeUndefined(); expect(data.hasMore).toBe(false); expect(data.items.map((v: { id: string }) => v.id)).toEqual([parent.id]);
    await expect(page.getByRole('option').filter({ hasText: hidden.code })).toHaveCount(0);
    await page.getByRole('option').filter({ hasText: parent.code }).click();
    await expect(page.getByRole('combobox', { name: '归属方式', exact: true })).toHaveText('沿用上级');
    await expect(page.locator('#department-managementBuId')).toContainText(bu.code);
    expect(calls.filter(path => /selection|navigation/.test(path))).toEqual([]);
  }, 'department.reference.read');
});
