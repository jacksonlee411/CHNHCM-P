import { randomUUID } from 'node:crypto';
import type { Locator, Request, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { payrollMenu } from './payroll225-support';
import { button, day, month, sample } from './payroll043-support';
import { select } from './payroll043-cases';

const inputs = '/api/v1/payroll/inputs', definitions = '/api/v1/payroll/rules/definitions';
const targets = inputs + '/target-query';
async function turn(page: Page, label: string) {
  const key = button(page, label);
  await expect(key).toBeEnabled();
  await key.focus();
  await expect(key).toBeFocused();
  await page.keyboard.press('Enter');
}
export async function visiblePageFocus(control: Locator) {
  await expect(control).toBeFocused();
  await expect(control).toBeInViewport();
  // Allow both the page scroll restoration and the next paint to run.
  await control.page().evaluate(() => new Promise<void>(done =>
    requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  await expect(control).toBeFocused();
  await expect(control).toBeInViewport();
}
type LastDefinition = { revoke: () => Promise<unknown>; id: string };
async function pages(page: Page, path: string, lastDefinition?: LastDefinition) {
  const title = page.locator(path === definitions ? '#rules-title' : '#input-title');
  const moved = path === definitions ? page.getByLabel('定义编号或名称') :
    path === inputs ? button(page, '新建') : page.getByLabel('查找任职、日历或项目');
  const current = (n: number) => page.getByRole('status').filter({ hasText: '第 ' + n + ' 页 · 共 21 条' });
  const number = (r: Request) => {
    const url = new URL(r.url());
    if (url.pathname !== path) return 0;
    return path === targets ? r.postDataJSON().page : Number(url.searchParams.get('page'));
  };
  await expect(current(1)).toBeVisible({ timeout: 12000 });
  // Fail just the requested read. The current page's contents and count
  // cannot be kept while that read is in flight.
  const pattern = (u: URL) => u.pathname === path;
  const failed: Request[] = [];
  const abort = async (route: Route) => {
    if (number(route.request()) !== 2) return route.fallback();
    failed.push(route.request());
    await route.abort('internetdisconnected');
  };
  await page.route(pattern, abort);
  await turn(page, '下一页');
  const error = page.locator('#payroll-read-error');
  await visiblePageFocus(error);
  await expect(current(1)).toHaveCount(0);
  await page.unroute(pattern, abort);
  expect(failed.length).toBeGreaterThan(0);
  const [recovered] = await Promise.all([
    page.waitForResponse(r => number(r.request()) === 2), turn(page, '重新读取'),
  ]);
  expect(recovered.status()).toBe(200);
  expect(recovered.url()).toBe(failed[0].url());
  expect(recovered.request().postData()).toBe(failed[0].postData());
  const payload = await recovered.json();
  expect(payload).toMatchObject({ page: 2, total: 21 });
  expect(payload.items).toHaveLength(1);
  await expect(current(2)).toBeVisible();
  await visiblePageFocus(title);
  await turn(page, '上一页');
  await visiblePageFocus(current(1));
  await turn(page, '下一页');
  await visiblePageFocus(current(2));
  // Move the focus after the request, before returning the genuine reply.
  let resume!: () => void;
  const wait = new Promise<void>(resolve => { resume = resolve; });
  const hold = async (route: Route) => {
    if (number(route.request()) !== 1) return route.fallback();
    const response = await route.fetch();
    await wait;
    await route.fulfill({ response });
  };
  await page.route(pattern, hold);
  try {
    const [pending] = await Promise.all([page.waitForRequest(r => number(r) === 1), turn(page, '上一页')]);
    await expect(page.getByText('正在读取第 1 页…', { exact: true })).toBeVisible();
    await expect(current(2)).toHaveCount(0);
    await moved.focus();
    await expect(moved).toBeFocused();
    resume();
    expect((await pending.response())?.status()).toBe(200);
    await expect(current(1)).toBeVisible();
    await visiblePageFocus(moved);
  } finally { resume(); await page.unroute(pattern, hold); }
  // Go clamps the requested page to the last available page. Revoke one
  // definition for real, and simulate zero items only for rows and targets.
  if (lastDefinition) {
    expect(payload.items[0].definitionId).toBe(lastDefinition.id);
    await lastDefinition.revoke();
  }
  const shrink = async (route: Route) => {
    if (number(route.request()) !== 2) return route.fallback();
    const response = await route.fetch();
    const original = await response.json();
    expect(response.status()).toBe(200);
    expect(original).toMatchObject({ page: 2, total: 21 });
    await route.fulfill({ response, json: { ...original, page: 1, total: 0, items: [] } });
  };
  if (!lastDefinition) await page.route(pattern, shrink);
  const [last] = await Promise.all([
    page.waitForResponse(r => number(r.request()) === 2), turn(page, '下一页'),
  ]);
  if (!lastDefinition) await page.unroute(pattern, shrink);
  expect(last.status()).toBe(200);
  const reduced = await last.json();
  expect(reduced).toMatchObject({ page: 1, total: lastDefinition ? 20 : 0 });
  expect(reduced.items).toHaveLength(reduced.total);
  if (lastDefinition) expect(reduced.items).not.toContainEqual(expect.objectContaining({ definitionId: lastDefinition.id }));
  await visiblePageFocus(title);
  await expect(button(page, '下一页')).toHaveCount(0);
  console.info('043 翻页焦点', path, failed.length, recovered.status(), payload.total, '首末页状态，保留主动移焦',
    lastDefinition ? '撤最后一份定义读' : '合成空页', reduced.page, reduced.total, '回标题');
}

export async function definitionPages(page: Page, admin: Page) {
  const x = await sample(admin);
  await x.read();
  let last!: LastDefinition;
  for (let i = 1; i <= 20; i++) {
    const next = await x.define('B' + x.tag + String(i).padStart(2, '0'));
    last = { revoke: await x.read(x.subject, next.group), id: next.definition.id };
  }
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await expect(page).toHaveURL(u => u.searchParams.get('businessAt') === day);
  await pages(page, definitions, last);
}

export async function inputPages(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  const elements = Array.from({ length: 21 }, (_, i) => ({ id: randomUUID(), code: 'PG' + i,
    name: '翻页补贴' + i, method: 'FIXED', amount: '80', proration: 'NONE' }));
  await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements });
  const revoke = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], []);
  await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await signIn(page, x.login);
  const before = x.counts('once_input');
  for (const element of elements) {
    const body = { entryKey: randomUUID(), directive: 'ADD', value: { amount: '120' },
      target: { assignmentId: x.term.assignment, calendarId: x.calendar.id, periodId: x.calendar.periodId,
        businessAt: day, elementId: element.id } };
    expect((await request(page, 'POST', inputs, body, randomUUID())).status).toBe(200);
  }
  const seeded = before.map(n => n + 21);
  expect(x.counts('once_input')).toEqual(seeded);
  await payrollMenu(page, '一次计薪输入');
  await pages(page, inputs);
  await turn(page, '新建');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  await pages(page, targets);
  await turn(page, '取消');
  const discard = button(page, '放弃修改');
  await expect(discard.or(button(page, '新建'))).toBeVisible();
  if (await discard.isVisible()) await discard.press('Enter');
  await page.goto('/');
  await expect(button(page, '退出')).toBeVisible();
  await payrollMenu(page, '一次计薪输入');
  await expect(button(page, '下一页')).toBeEnabled();
  await revoke();
  const [access] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === inputs + '/access'),
    turn(page, '下一页'),
  ]);
  expect(access.status()).toBe(200);
  expect((await access.json()).read).toBeFalsy();
  await visiblePageFocus(page.locator('#input-title'));
  await expect(button(page, '上一页')).toHaveCount(0);
  await expect(page.locator('[id^=original-]')).toHaveCount(0);
  expect(x.counts('once_input')).toEqual(seeded);
  console.info('043 翻页撤读', access.status(), seeded.join('/'), '无原行，标题持焦');
}
