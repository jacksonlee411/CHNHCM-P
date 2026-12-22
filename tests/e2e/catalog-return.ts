import type { Locator } from '@playwright/test';
import { expect, test, type Page } from './fixtures';
import { catalog, nestedTypes, openCatalog } from './catalog-support';
import { withPolicy } from './grants';

function scrollPosition(page: Page) {
  return page.evaluate(() => ({
    grid: document.querySelector('.MuiDataGrid-virtualScroller')!.scrollTop,
    document: document.scrollingElement!.scrollTop,
  }));
}

// Sample at the link activation. Auto-height rows can move between keyboard actions.
export async function openRow(row: Locator, activate = () => row.press('Enter')) {
  const click = await row.evaluateHandle(() => {
    const reading: { position?: { grid: number; document: number } } = {};
    document.addEventListener('click', event => {
      const link = event.target instanceof Element && event.target.closest('a[data-object-link]');
      if (link) reading.position = {
        grid: link.closest('[role=grid]')!.querySelector('.MuiDataGrid-virtualScroller')!.scrollTop,
        document: document.scrollingElement!.scrollTop,
      };
    }, { capture: true, once: true });
    return reading;
  });
  try {
    await activate();
    const position = await click.evaluate(reading => reading.position);
    if (!position) throw new Error('未采到目录行实际打开时的滚动位置');
    return position;
  } finally {
    await click.dispose();
  }
}

function nextLayout(page: Page) {
  return page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
}

export async function checkReturn(page: Page, row: Locator, before: { grid: number; document: number }) {
  await expect(row).toBeFocused();
  await expect(row).toBeInViewport();
  await expect.poll(() => row.evaluate(link => {
    const rect = link.getBoundingClientRect();
    return link.contains(document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2));
  })).toBe(true);
  // A transient match before the virtual rows are measured is insufficient.
  await expect.poll(async () => {
    const first = await scrollPosition(page);
    await nextLayout(page);
    return [first, await scrollPosition(page)];
  }).toEqual([before, before]);
}

// Wheel through virtual rows, including the document-scrolling summary at native 200%.
export async function reachRow(page: Page, name: string) {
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
    await nextLayout(page);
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
    const entry = page.getByRole('link', { name: '前往办理入口' });
    const menu = item.key === 'component' ? '/api/v1/compensation/access' : '/api/v1/payroll/access';
    const capability = item.key === 'component' ? 'plans' : item.key === 'payCalendar' ? 'calendar' : 'read';
    for (const revoke of [false, true]) await test.step(revoke ? '撤权后返回' : '普通后退', async () => {
      const before = await openRow(row);
      expect(before.document + before.grid).toBeGreaterThan(0);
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
      await expect(counter).toBeVisible();
      await expect(page.getByRole('button', { name: '办理与历史', exact: true })).toHaveAttribute('aria-pressed', 'true');
      expect(new URL(page.url()).searchParams.get('page')).toBe(String(pageNo));
      await checkReturn(page, row, before);
      if (!revoke && item.key === 'payrollJournalLine' && before.grid > 0) {
        // Force the virtualizer to replace the focused row during restoration.
        // No user input has intervened. The replacement must regain focus.
        const original = await row.elementHandle();
        try {
          await page.locator('.MuiDataGrid-virtualScroller').evaluate(el => { el.scrollTop = el.scrollHeight; });
          await expect.poll(() => original.evaluate(el => el.isConnected)).toBe(false);
          await checkReturn(page, row, before);
        } finally {
          await original.dispose();
        }
      }
      console.log(JSON.stringify({ key: item.key, page: pageNo, size, revoke, before, after: await scrollPosition(page) }));
    });
    if (item.key === 'component') {
      await row.hover();
      const offset = async () => {
        const { grid, document } = await scrollPosition(page);
        return grid + document;
      };
      const restored = await offset();
      await page.mouse.wheel(0, -200);
      await expect.poll(offset).toBeLessThan(restored);
      await nextLayout(page);
      expect(await offset()).toBeLessThan(restored);
    }
  });
}

export async function hrCatalogReturns(page: Page) {
  await openCatalog(page);
  const view = page.getByRole('button', { name: '办理与历史', exact: true });
  await view.click();
  const search = page.getByRole('textbox', { name: '查询对象名称' });
  await search.fill('HR管理');
  await search.press('Enter');
  await expect(page).toHaveURL(url => url.searchParams.get('q') === 'HR管理');
  const response = await page.request.get('/api/v1/object-catalog');
  expect(response.ok()).toBe(true);
  const entries: { name: string; aliases?: string[] }[] = await response.json();
  const count = entries.filter(item => [item.name, ...(item.aliases ?? [])].some(name => name.includes('HR管理'))).length;
  const range = page.getByRole('status').filter({ hasText: `1–${Math.min(20, count)} / ${count}` });
  await expect(range).toBeVisible();
  for (const [key, name] of [['hrManagementArea', 'HR管理范围'], ['hrManagementSubarea', 'HR管理子范围']]) {
    await test.step(name, async () => {
      const row = page.getByRole('grid').getByRole('link', { name, exact: true });
      await expect(row).toHaveAttribute('href', new RegExp(catalog + '/' + key + '[?]'));
      const before = await openRow(row);
      await expect(page.getByRole('heading', { name, exact: true, level: 1 })).toBeVisible();
      if (key === 'hrManagementArea') await page.goBack();
      else await page.getByRole('link', { name: '返回目录' }).press('Enter');
      await expect(search).toHaveValue('HR管理');
      await expect(range).toBeVisible();
      await expect(view).toHaveAttribute('aria-pressed', 'true');
      await checkReturn(page, row, before);
      console.log(JSON.stringify({ key, page: 1, before, after: await scrollPosition(page) }));
    });
  }
}

export async function returnBelowHeader(page: Page) {
  await openCatalog(page);
  await page.getByRole('button', { name: '办理与历史', exact: true }).click();
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  await expect(page).toHaveURL(url => url.searchParams.get('page') === '2' && url.searchParams.get('view') === 'maintenance');
  await expect(page.getByRole('status').filter({ hasText: /21–40 \/ \d+/ })).toBeVisible();
  const grid = page.getByRole('grid', { name: '业务对象目录' });
  const row = grid.getByRole('link', { name: '编制额度', exact: true });
  const previous = grid.locator('[data-id="hierarchy"]');
  await expect(previous).toBeVisible();
  const height = await previous.evaluate(el => el.getBoundingClientRect().height);
  // Reproduce a preceding row losing a line on the return read, without changing catalog facts.
  const taller = await page.addStyleTag({ content:
    `.MuiDataGrid-row[data-id="hierarchy"] { min-height: ${height + 28}px !important; }` });
  await expect.poll(() => previous.evaluate(el => el.getBoundingClientRect().height)).toBeGreaterThan(height + 20);
  const geometry = () => row.evaluate(link => {
    const grid = link.closest('[role=grid]')!;
    const header = grid.querySelector('.MuiDataGrid-topContainer')!.getBoundingClientRect();
    const rect = link.getBoundingClientRect();
    const x = rect.x + rect.width / 2, y = rect.y + rect.height / 2;
    const hit = document.elementFromPoint(x, y);
    const scroller = grid.querySelector('.MuiDataGrid-virtualScroller')!;
    const bounds = link.closest('[data-id]')!.getBoundingClientRect();
    return {
      x, y, headerBottom: header.bottom, rowTop: bounds.top, rowBottom: bounds.bottom,
      linkTop: rect.top, linkBottom: rect.bottom, gap: rect.top - header.bottom,
      gridTop: scroller.scrollTop, documentTop: document.scrollingElement!.scrollTop,
      hit: link.contains(hit), hitTag: hit?.tagName, hitHeader: !!hit?.closest('[role=columnheader]'), hitField: hit?.closest('[data-field]')?.getAttribute('data-field'),
      hitRow: hit?.closest('[data-id]')?.getAttribute('data-id'), hitRole: hit?.closest('[role]')?.getAttribute('role'),
    };
  });
  // Only prepare the departure here. Scrolling can remeasure virtual rows after
  // the initial offset is applied. Recheck the actual link before opening it.
  let start = await geometry();
  await expect(async () => {
    await row.evaluate(link => {
      const grid = link.closest('[role=grid]')!;
      const header = grid.querySelector('.MuiDataGrid-topContainer')!.getBoundingClientRect();
      grid.querySelector('.MuiDataGrid-virtualScroller')!.scrollTop += link.getBoundingClientRect().top - header.bottom - 5;
    });
    await nextLayout(page);
    const initial = await geometry();
    console.log(JSON.stringify({ key: 'quota', stage: 'before opening', initial }));
    expect(initial.hit).toBe(true);
    expect(initial.gap).toBeGreaterThanOrEqual(0);
    expect(initial.gap).toBeLessThan(10);
    await nextLayout(page);
    start = await geometry();
    expect(start).toEqual(initial);
  }).toPass({ timeout: 5000 });
  const before = await openRow(row, () => page.mouse.click(start.x, start.y));
  await expect(page.getByRole('heading', { name: '编制额度', exact: true, level: 1 })).toBeVisible();
  await taller.evaluate(style => style.remove());
  await page.goBack();
  await expect(row).toBeFocused();
  console.log(JSON.stringify({ key: 'quota', before, firstReturn: await scrollPosition(page), start, firstGeometry: await geometry() }));
  // The former offset now hides the name. Restoring the closest clickable
  // position puts it at the header edge, within one rounded CSS pixel.
  let returned = await geometry();
  await expect(async () => {
    const initial = await geometry();
    expect(initial.hit).toBe(true);
    expect(initial.gap).toBeGreaterThanOrEqual(0);
    expect(initial.gap).toBeLessThanOrEqual(1);
    expect(initial.gridTop).toBeLessThan(before.grid);
    await nextLayout(page);
    returned = await geometry();
    expect(returned).toEqual(initial);
  }, '原行应稳定地紧贴固定表头下沿且能点击').toPass({ timeout: 5000 });
  const reopened = await openRow(row, () => page.mouse.click(returned.x, returned.y));
  expect(reopened).toEqual({ grid: returned.gridTop, document: returned.documentTop });
  console.log(JSON.stringify({ key: 'quota', before, start, returned, reopened }));
  await expect(page.getByRole('heading', { name: '编制额度', exact: true, level: 1 })).toBeVisible();
}

export async function returnQuotaInDocument(page: Page) {
  await openCatalog(page);
  await page.getByRole('button', { name: '办理与历史', exact: true }).click();
  await page.getByRole('button', { name: '下一页', exact: true }).click();
  const range = page.getByRole('status').filter({ hasText: /21–40 \/ \d+/ });
  await expect(range).toBeVisible();
  const row = await reachRow(page, '编制额度');
  const before = await openRow(row);
  expect(before.grid).toBe(0);
  expect(before.document).toBeGreaterThan(0);
  await expect(page.getByRole('heading', { name: '编制额度', exact: true, level: 1 })).toBeVisible();
  await page.goBack();
  await expect(range).toBeVisible();
  await checkReturn(page, row, before);
  console.log(JSON.stringify({ key: 'quota', before, after: await scrollPosition(page) }));
}
