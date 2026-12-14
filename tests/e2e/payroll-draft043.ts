import { randomUUID } from 'node:crypto';
import type { Request, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { payrollMenu } from './payroll225-support';
import { button, day, focusTab, month, nativeTab, sample, write } from './payroll043-support';
import { preparePayers } from './payroll-overrides043';
import { select } from './payroll043-cases';

const inputs = '/api/v1/payroll/inputs', targets = inputs + '/target-query';
const mid = '2027-04-16', end = '2027-05-01';
const picker = '任职、工资日历与项目', whole = '截止日留空，按整期停止处理';

// The original and the new head can both belong to the first payer while
// the unsaved, full-period stop also requires the second payer's read.
export async function stoppedDraft(page: Page, admin: Page) {
  const x = await sample(admin);
  const { change, second, register } = await preparePayers(admin, x);
  await change();
  const item = { id: randomUUID(), code: 'STOPCHECK', name: '期内补贴', method: 'FIXED', amount: '300', proration: 'CALENDAR' };
  await register([item]);
  x.allowAssignment();
  const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
  await x.grant('payroll.input.read', fields, []);
  const readSecond = () => second('payroll.input.read', fields, []);
  const removeSecond = await readSecond();
  const submit = async () => Promise.all([x.grant, second].map(grant =>
    grant('payroll.input.submit', [], ['inputOperation', 'inputAmount'])));
  const revokes = await submit();
  for (const grant of [x.grant, second]) await grant('payroll.input.correct', [], fields);
  const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  try {
    const peer = await context.newPage();
    await signIn(peer, x.login);
    await signIn(page, x.login);
    await payrollMenu(page, '一次计薪输入');
    const before = x.counts('once_input');
    const writes: string[] = [];
    page.on('request', r => {
      const path = new URL(r.url()).pathname;
      if (r.method() === 'POST' && path.startsWith(inputs) && path !== targets) writes.push(path);
    });
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '计薪指令', '停止处理');
    await select(page, picker, /期内补贴/);
    const send = button(page, '送交');
    await expect(send).toBeEnabled();
    for (const remove of revokes) await remove();
    const refused = await write(page, '送交', 'inputs', 403);
    expect(refused.command).not.toHaveProperty('stopUntil');
    const full = page.getByText(whole, { exact: true });
    const target = page.getByText(/^拟计薪目标 · /);
    await expect(full).toBeVisible();
    await expect(target).toContainText(x.term.assignment);
    await expect(target).toContainText(x.calendar.id);
    await expect(target).toContainText(item.id);
    await expect(send).toHaveCount(0);
    expect(x.counts('once_input')).toEqual(before);
    await submit();
    await button(page, '重新核对').press('Enter');
    const { result: original } = await write(page, '送交', 'inputs');
    expect(original).toMatchObject({ directive: 'STOP', target: { elementId: item.id, businessAt: day } });
    expect(original).not.toHaveProperty('stopUntil');
    await button(page, '返回').press('Enter');
    const counts = (extra: number) => [before[0] + 1, before[1] + 1 + extra, before[2] + 1 + extra];
    expect(x.counts('once_input')).toEqual(counts(0));
    const correction = button(page, '送交更正');
    const summary = page.getByText(/^未送交的更正 · /);
    const ref = (r: Request) => new URL(r.url()).pathname === targets && r.postDataJSON().pageSize === 100;
    const tab = await nativeTab(page);
    try {
      await focusTab(page, tab);
      let prior = original.revision;
      for (const [proposal, other, n] of [[end, mid, 1], ['', '2027-04-12', 2]] as const) {
        const open = page.locator('#correct-' + original.id);
        await open.press('Enter');
        const date = page.getByLabel('停止至该日前');
        await expect(date).toHaveValue(n === 1 ? '' : mid);
        await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
        await date.fill(proposal);
        await select(page, picker, /期内补贴/);
        await expect(correction).toBeEnabled();
        await focusTab(tab, page);
        const command = { target: original.target, directive: 'STOP', expectedRevision: prior, stopUntil: other };
        const response = await request(peer, 'POST', inputs + '/' + original.id + '/revisions', command, randomUUID());
        expect(response.status).toBe(200);
        expect(response.body).toMatchObject({ id: original.id, previousRevision: prior, stopUntil: other });
        const current = response.body.revision;
        const held = page.getByText(proposal ? '停止至 ' + proposal + ' 前' : whole, { exact: true });
        let release!: () => void;
        const gate = new Promise<void>(done => { release = done; });
        const delay = async (route: Route) => {
          if (!ref(route.request())) return route.fallback();
          const actual = await route.fetch();
          await gate;
          await route.fulfill({ response: actual });
        };
        await page.route('**/inputs/target-query', delay);
        try {
          const [q] = await Promise.all([page.waitForRequest(ref), focusTab(page, tab)]);
          expect(q.postDataJSON()).toMatchObject({ stopUntil: proposal, directive: 'STOP', businessAt: day,
            periodId: x.calendar.periodId, search: x.term.assignment });
          for (const field of ['inputId', 'expectedRevision', 'draft']) expect(q.postDataJSON()).not.toHaveProperty(field);
          await expect(page.getByText(prior, { exact: true })).toBeVisible();
          await expect(page.getByText(current, { exact: true })).toBeVisible();
          await expect(summary).toHaveCount(0);
          await expect(held).toHaveCount(0);
          release();
          const reply = await q.response();
          expect(reply?.status()).toBe(200);
          expect((await reply!.json()).items).toContainEqual(expect.objectContaining({ elementId: item.id }));
          await expect(summary).toContainText(day + ' · 停止处理');
          await expect(held).toBeVisible();
          await expect(correction).toHaveCount(0);
        } finally { release(); await page.unroute('**/inputs/target-query', delay); }
        expect(x.counts('once_input')).toEqual(counts(n));
        console.info('043 停止拟改', original.id, prior, proposal || '整期', current, other, counts(n).join('/'));
        if (n === 2) {
          await focusTab(tab, page);
          await removeSecond();
          const [lost] = await Promise.all([page.waitForResponse(r => ref(r.request())), focusTab(page, tab)]);
          expect(lost.status()).toBe(200);
          expect(lost.request().postDataJSON().stopUntil).toBe('');
          expect((await lost.json()).items).not.toContainEqual(expect.objectContaining({ elementId: item.id }));
          await expect(page.getByText(/所选计薪目标已不可用/)).toBeVisible();
          await expect(full).toHaveCount(0);
          await expect(summary).toHaveCount(0);
          for (const rev of [prior, current]) await expect(page.getByText(rev, { exact: true })).toBeVisible();
          await focusTab(tab, page);
          await readSecond();
          await focusTab(page, tab);
          await expect(page.getByText(current, { exact: true })).toBeVisible();
          await expect(summary).toHaveCount(0);
          await expect(full).toHaveCount(0);
        }
        await button(page, '取消').press('Enter');
        await button(page, '放弃修改').press('Enter');
        await expect(open).toBeFocused();
        await expect(open).toBeInViewport();
        const stored = await request(page, 'GET', inputs + '/' + original.id + '/revisions/' + prior);
        expect(stored.status).toBe(200);
        expect(stored.body.stopUntil ?? '').toBe(n === 1 ? '' : mid);
        prior = current;
      }
      expect(writes).toEqual([inputs, inputs]);
      expect(x.counts('once_input')).toEqual(counts(2));
      console.info('043 停止撤读和复权', refused.key, original.id, original.revision, prior, writes.length, counts(2).join('/'));
    } finally { await tab.close(); }
  } finally { await context.close(); }
}
