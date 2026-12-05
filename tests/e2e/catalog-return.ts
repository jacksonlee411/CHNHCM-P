import { expect, test, type Page } from './fixtures';
import { nestedTypes, openCatalog } from './catalog-support';
import { withPolicy } from './grants';

function scrollPosition(page: Page) {
  return page.evaluate(() => ({
    grid: document.querySelector('.MuiDataGrid-virtualScroller')!.scrollTop,
    document: document.scrollingElement!.scrollTop,
  }));
}

// Wheel through virtual rows, including the document-scrolling summary at native 200%.
async function reachRow(page: Page, name: string) {
  const grid = page.getByRole('grid');
  const row = grid.getByRole('link', { name, exact: true });
  const scroller = grid.locator('.MuiDataGrid-virtualScroller');
  for (let i = 0; i < 100; i++) {
    const bounds = await scroller.boundingBox();
    const viewport = await page.evaluate(() => ({ width: innerWidth, height: innerHeight }));
    const top = Math.max(0, bounds!.y);
    const bottom = Math.min(viewport.height, bounds!.y + bounds!.height);
    const rect = await row.count() ? await row.boundingBox() : null;
    if (rect && rect.y >= top + 54 && rect.y + rect.height < bottom) {
      const here = await scrollPosition(page);
      if (here.document + here.grid > 0) return row;
    }
    const direction = rect && rect.y < top + 54 ? -1 : 1;
    await page.mouse.move(viewport.width / 2, Math.max(1, Math.min(viewport.height - 5, (top + bottom) / 2)));
    await page.mouse.wheel(0, direction * 200);
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  }
  throw new Error('滚轮未到达目录行 ' + name);
}

export async function nestedReturns(page: Page) {
  for (const item of nestedTypes) await test.step(item.name, async () => {
    await openCatalog(page);
    // Put each record past page one and well inside a scrollable page.
    const size = item.action === 'payroll.read' ? 50 : 20;
    if (size === 50) {
      await page.getByRole('combobox', { name: '每页条数' }).click();
      await page.getByRole('option', { name: '50', exact: true }).click();
    }
    await page.getByRole('button', { name: '办理与历史', exact: true }).click();
    await expect(page).toHaveURL(url => url.searchParams.get('view') === 'maintenance');
    const list = await page.request.get('/api/v1/object-catalog');
    expect(list.ok()).toBe(true);
    const rows: {key: string}[] = await list.json();
    const pageNo = Math.floor(rows.findIndex(r => r.key === item.key) / size) + 1;
    expect(pageNo).toBeGreaterThan(1);
    const pageRange = (pageNumber: number) => page.getByRole('status').filter({
      hasText: `${(pageNumber - 1) * size + 1}–${Math.min(pageNumber * size, rows.length)} / ${rows.length}`,
    });
    await expect(pageRange(1)).toBeVisible();
    for (let n = 1; n < pageNo; n++) {
      await page.getByRole('button', { name: '下一页', exact: true }).click();
      await expect(page).toHaveURL(url => url.searchParams.get('page') === String(n + 1) && url.searchParams.get('view') === 'maintenance');
      // The URL can advance before the pager displays the new record range.
      await expect(pageRange(n + 1)).toBeVisible();
    }
    const counter = pageRange(pageNo);
    const row = await reachRow(page, item.name);
    await expect(row).toBeInViewport();
    await row.focus();
    const before = await scrollPosition(page);
    expect(before.document + before.grid).toBeGreaterThan(0);
    const entry = page.getByRole('link', { name: '前往办理入口' });
    const menu = item.key === 'component' ? '/api/v1/compensation/access' : '/api/v1/payroll/access';
    const capability = item.key === 'component' ? 'plans' : item.key === 'payCalendar' ? 'calendar' : 'read';
    for (const revoke of [false, true]) {
      await row.press('Enter');
      await expect(page.getByRole('heading', { name: item.name, exact: true, level: 1 })).toBeVisible();
      await expect(page.getByText(item.parent, { exact: true })).toBeVisible();
      await expect(entry).toHaveAttribute('href', item.path);
      await entry.press('Enter');
      await expect(page.getByRole('heading', { name: item.heading, exact: true, level: 1 })).toBeVisible();
      if (revoke) {
        await withPolicy(page, async (where, mutate) => {
          mutate(`DELETE FROM access.subject_grant WHERE ${where}`);
          const rights = await page.request.get(menu);
          expect(rights.status()).toBe(200);
          expect((await rights.json())[capability]).toBe(false);
          const read = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/object-catalog/' + item.key && r.ok());
          await page.goBack();
          const detail = await (await read).json();
          expect(detail.object.key).toBe(item.key);
          expect(detail).not.toHaveProperty('entryPath');
          expect(detail).not.toHaveProperty('entryUnavailable');
          await expect(entry).toHaveCount(0);
          const overview = page.getByRole('heading', { name: '业务概览', exact: true });
          await expect(overview).toBeFocused();
          await expect(overview).toBeInViewport();
          await page.getByRole('link', { name: '返回目录' }).press('Enter');
        }, item.action);
        const restored = await page.request.get('/api/v1/object-catalog/' + item.key);
        expect((await restored.json()).entryPath).toBe(item.path);
      } else {
        await page.goBack();
        await expect(entry).toBeFocused();
        await expect(entry).toBeInViewport();
        await page.goBack();
      }
      await expect(row).toBeFocused();
      await expect(row).toBeInViewport();
      await expect(counter).toBeVisible();
      await expect(page.getByRole('button', { name: '办理与历史', exact: true })).toHaveAttribute('aria-pressed', 'true');
      expect(new URL(page.url()).searchParams.get('page')).toBe(String(pageNo));
      await expect.poll(() => scrollPosition(page)).toEqual(before);
    }
    console.log(JSON.stringify({ key: item.key, page: pageNo, size, ...before }));
  });
}
