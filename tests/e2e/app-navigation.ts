import { expect, type Page } from './fixtures';

// Click the real application entry without waiting for navigation: callers
// exercising an unsaved-draft dialog must be able to answer it first.
export async function chooseApplication(page: Page, label: '部门' | '设置') {
  if (await page.getByRole('button', { name: '打开导航', exact: true }).isVisible()) {
    await page.getByRole('button', { name: '打开导航', exact: true }).click();
    const drawer = page.locator('#navigation-drawer');
    const app = drawer.getByRole('button', { name: label, exact: true });
    if (label === '部门') { await app.click(); return; }
    if (await app.getAttribute('aria-expanded') !== 'true') await app.click();
    const section = drawer.getByRole('button', { name: '组织配置', exact: true });
    if (await section.getAttribute('aria-expanded') !== 'true') await section.click();
    await drawer.getByRole('button', { name: '业务单元', exact: true }).click();
  } else {
    await page.getByRole('button', { name: '切换应用', exact: true }).click();
    await page.getByRole('menuitem', { name: label, exact: true }).click();
  }
}

export async function chooseOrganizationEntry(page: Page, name: string) {
  const mode = await page.locator('[data-navigation-mode]').evaluate(async nav => {
    await document.fonts.ready;
    // ResizeObserver measures the bar after a viewport or native zoom change.
    await new Promise<void>(resolve => {
      const observer = new ResizeObserver(() => {
        observer.disconnect();
        requestAnimationFrame(() => resolve());
      });
      observer.observe(nav);
    });
    return nav.getAttribute('data-navigation-mode');
  });
  if (mode === 'drawer') {
    await page.getByRole('button', { name: '打开导航', exact: true }).click();
    const drawer = page.locator('#navigation-drawer');
    const group = drawer.getByRole('button', { name: '组织配置', exact: true });
    if (await group.getAttribute('aria-expanded') !== 'true') await group.click();
    await drawer.getByRole('button', { name, exact: true }).click();
  } else {
    await page.getByRole('button', { name: '组织配置', exact: true }).click();
    await page.getByRole('menuitem', { name, exact: true }).click();
  }
}

export async function openPersonnel(page: Page) {
  const drawerButton = page.getByRole('button',{name:'打开导航',exact:true});
  if (await page.evaluate(() => innerWidth < 900)) await drawerButton.waitFor();
  if(await drawerButton.isVisible()){
    await drawerButton.click();
    const drawer=page.locator('#navigation-drawer');
    const app=drawer.getByRole('button',{name:'人员',exact:true}).first();
    if(await app.getAttribute('aria-expanded')!=='true') await app.click();
    await drawer.getByRole('button',{name:'人员',exact:true}).last().click();
  } else {
    await page.getByRole('button',{name:'切换应用',exact:true}).click();
    await page.getByRole('menuitem',{name:'人员',exact:true}).click();
  }
  await page.getByRole('heading',{name:'人员',level:1,exact:true}).waitFor();
}

export async function openRegister(page: Page) {
  const heading = page.getByRole('heading', {name:'办理记录', exact:true});
  if (new URL(page.url()).pathname === '/personnel/actions') {
    await expect(heading).toBeVisible();
    return;
  }
  const desktop = page.getByRole('button', { name: '切换应用', exact: true });
  if (await desktop.isVisible()) {
    const transactions = page.getByRole('button', { name: '人事事务', exact: true });
    if (!(await transactions.isVisible())) {
      await desktop.click();
      await page.getByRole('menuitem', { name: '人员', exact: true }).click();
      await expect(page.getByRole('heading', { name: /^(人员|办理记录)$/ }).first()).toBeVisible();
      if (new URL(page.url()).pathname === '/personnel/actions') {
        await expect(heading).toBeVisible();
        return;
      }
    }
    await transactions.focus();
    await page.keyboard.press('Enter');
    const register = page.getByRole('menuitem', { name: '办理记录', exact: true });
    await register.focus();
    await page.keyboard.press('Enter');
  } else {
    await page.getByRole('button', { name: '打开导航', exact: true }).click();
    const personnel = page.locator('#navigation-drawer').getByRole('button', { name: '人员', exact: true }).first();
    if ((await personnel.getAttribute('aria-expanded')) !== 'true') await personnel.click();
    const transactions = page.getByRole('button', { name: '人事事务', exact: true });
    if ((await transactions.getAttribute('aria-expanded')) !== 'true') await transactions.click();
    await page.getByRole('button', { name: '办理记录', exact: true }).click();
  }
  await expect(heading).toBeVisible();
}
