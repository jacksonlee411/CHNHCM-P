import { randomUUID } from 'node:crypto';
import { expect, test } from './fixtures';
import { signIn } from './hire-fixture';
import { openDesk } from './payroll225-support';

// This scenario requires a real empty instance before any calendar has been published.
test('223 首次进入工资工作台、取消建期及恢复无效查询', async ({ page }) => {
  await signIn(page);
  const workbench = '/payroll/workbench';
  async function readDesk(action: () => Promise<unknown>, period: string | null = null) {
    const [request] = await Promise.all([
      page.waitForRequest(req => {
        const url = new URL(req.url());
        return req.method() === 'GET' && url.pathname === '/api/v1/payroll/workbench'
          && url.searchParams.get('period') === period && !url.searchParams.has('assignment')
          && url.searchParams.get('passive') !== 'true';
      }),
      action(),
    ]);
    const response = await request.response();
    expect(response?.status()).toBe(period === null ? 200 : 404);
    if (period === null) {
      expect((await response!.json()).calendars).toEqual([]);
      await expect(page).toHaveURL(url => url.pathname === workbench && !url.searchParams.has('period'));
      await expect(page.getByRole('alert')).toHaveCount(0);
      await expect(page.getByText('尚未建立工资期', { exact: true })).toBeVisible();
    }
  }
  await readDesk(() => openDesk(page));
  const create = page.getByRole('button', { name: '建立工资期', exact: true });
  await create.press('Enter');
  await page.getByLabel('工资月份').fill('2027-01');
  await page.getByRole('button', { name: '取消编辑' }).press('Enter');
  await page.getByRole('dialog').getByRole('button', { name: '放弃修改' }).press('Enter');
  await expect(create).toBeFocused();
  const missing = randomUUID();
  await readDesk(() => page.goto(workbench + '?period=' + missing), missing);
  await expect(page.getByRole('alert')).toBeVisible();
  await readDesk(() => page.getByRole('button', { name: '重置查询' }).press('Enter'));
});
