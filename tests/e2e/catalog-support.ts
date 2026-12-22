import { expect, type Page } from './fixtures';

export const catalog = '/settings/business-objects';
export async function openCatalog(page: Page) {
  const drawer = page.getByRole('button', { name: '打开导航', exact: true });
  const switcher = page.getByRole('button', { name: '切换应用', exact: true });
  // A reload can finish before the signed-in navigation is rendered.
  await expect(drawer.or(switcher).first()).toBeVisible();
  if (await drawer.isVisible()) {
    await drawer.click();
    const settings = page.locator('#navigation-drawer').getByRole('button', { name: '设置', exact: true });
    if ((await settings.getAttribute('aria-expanded')) !== 'true') await settings.click();
  } else {
    await switcher.click();
    await page.getByRole('menuitem', { name: '设置', exact: true }).click();
    await expect(page).toHaveURL(/\/settings\/organization\/business-units(?:\?.*)?$/);
  }
  await page.getByRole('button', { name: '业务对象目录', exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/business-objects(?:\?.*)?$/);
  await expect(page.getByRole('grid', { name: '业务对象目录', exact: true })).toBeVisible();
}

export const nestedTypes = [
  { key: 'component', name: '薪酬计划组成项', parent: '薪酬计划', path: '/settings/compensation/plans', heading: '薪酬计划', action: 'compplan.read' },
  { key: 'payCalendar', name: '薪资组成员日历', parent: '薪资组', path: '/payroll/config/calendars', heading: '工资日历', action: 'payroll.calendar' },
  { key: 'paymentLine', name: '工资付款行', parent: '工资付款请求', path: '/payroll/workbench', heading: '工资工作台', action: 'payroll.read' },
  { key: 'payrollJournalLine', name: '工资成本凭证行', parent: '工资成本凭证', path: '/payroll/workbench', heading: '工资工作台', action: 'payroll.read' },
] as const;
