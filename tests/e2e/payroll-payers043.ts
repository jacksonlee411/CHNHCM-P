import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { database } from './community-list-support.mjs';
import { request } from './dated-object-support';
import { signIn } from './hire-fixture';
import { payrollMenu } from './payroll225-support';
import { button, month, sample, write } from './payroll043-support';
import { select } from './payroll043-cases';
import { preparePayers } from './payroll-overrides043';

const start = '2027-04-10', mid = '2027-04-16';
const inputs = '/api/v1/payroll/inputs';
const readFields = ['inputTarget', 'inputOperation', 'inputAmount'];

export async function movedPayer(page: Page, admin: Page, scenario: 'correct' | 'withdraw' | 'reaccept') {
  const action = scenario === 'reaccept' ? 'correct' : scenario;
  const x = await sample(admin);
  const { change, second, register } = await preparePayers(admin, x);
  const item = { id: randomUUID(), name: '付款主体切换餐补', code: 'MEAL', method: 'FIXED',
    proration: 'CALENDAR', amount: '300' };
  await register([{ id: randomUUID(), name: '核定原额', code: 'BASIC', method: 'ADOPTED_AMOUNT',
    sourceComponentId: x.term.componentId, proration: 'CALENDAR', unit: 'DAY' }, item]);
  x.allowAssignment();
  const readFirst = () => x.grant('payroll.input.read', readFields, []);
  const removeFirst = await readFirst();
  const removeSubmit = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await x.grant('payroll.input.correct', [], ['inputTarget']);
  await x.grant('payroll.input.withdraw', [], []);
  const unrelated = await x.define('Z' + x.tag);
  expect(unrelated.definition.id).not.toBe(x.definition.id);
  expect(unrelated.group.id).not.toBe(x.group.id);
  await x.grant('payroll.input.read', readFields, [], undefined, unrelated.group);
  const db = database();
  expect(x.instanceId).toMatch(/^[0-9a-f-]{36}$/);
  const counts = () => [...x.counts('once_input'), Number(db(
    "select count(*) from payroll.once_input_attribution where instance_id='" + x.instanceId + "'"))];
  const before = counts();
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(start);
  await select(page, '计薪指令', '停止处理');
  await select(page, '任职、工资日历与项目', /付款主体切换餐补/);
  await expect(page.getByLabel('停止至该日前')).toHaveValue('');
  const first = await write(page, '送交', 'inputs');
  const { id, revision, target } = first.result;
  expect(first.result).toMatchObject({ directive: 'STOP', target: { elementId: item.id,
    assignmentId: x.term.assignment, periodId: x.calendar.periodId, calendarId: x.calendar.id, businessAt: start } });
  expect(first.result).not.toHaveProperty('stopUntil');
  const shown = page.locator('#payroll-result');
  await expect(shown).toHaveText(revision);
  const original = page.url();
  await removeSubmit();
  const base = counts();
  expect(base).toEqual(before.map(n => n + 1));
  const root = inputs + '/' + id;
  const load = (path: string) => page.waitForResponse(r =>
    r.request().method() === 'GET' && new URL(r.url()).pathname === path);
  const link = page.locator('#original-' + id);
  const opened = (op: string) => page.locator('#' + op + '-' + id);
  type Entry = { result: { revision: string }; key: string };
  async function detail(entry: Entry, row: { withdrawn?: boolean; stopUntil?: string; previousRevision?: string }) {
    const initial = entry === first;
    const cut = !initial && scenario === 'correct';
    const withdrawn = !initial && action === 'withdraw';
    expect(row).toMatchObject({ id, revision: entry.result.revision, directive: 'STOP', target });
    expect(row.previousRevision ?? '').toBe(initial ? '' : revision);
    expect(row.stopUntil ?? '').toBe(cut ? mid : '');
    expect(!!row.withdrawn).toBe(withdrawn);
    await expect(shown).toHaveText(entry.result.revision);
    await expect(page.getByText(id, { exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: withdrawn ? '已撤行' : '输入原件', exact: true })).toBeVisible();
    await expect(page.getByText('停止至该日前', { exact: true })).toHaveCount(cut ? 1 : 0);
    if (cut) await expect(page.getByText(mid, { exact: true })).toBeVisible();
  }
  async function hidden(reply: import('@playwright/test').Response, entry: Entry) {
    expect(reply.status()).toBe(404);
    const data = await reply.json();
    expect(data.code).toBe('M10_UNAVAILABLE');
    const body = JSON.stringify(data);
    for (const value of [id, revision, entry.result.revision, start, mid, item.id, x.term.assignment, x.calendar.id]) expect(body).not.toContain(value);
    await expect(shown).toHaveCount(0);
    await expect(page.getByText(id, { exact: true })).toHaveCount(0);
    await expect(page.getByText(/停止处理/)).toHaveCount(0);
  }
  async function bookmark(url: string, entry: Entry, readable = true) {
    const path = root + '/revisions/' + entry.result.revision;
    const [reply] = await Promise.all([load(path), page.goto(url)]);
    expect(reply.status()).toBe(readable ? 200 : 404);
    if (!readable) {
      await expect(button(page, '重新读取')).toBeVisible();
      await hidden(reply, entry);
      return;
    }
    await detail(entry, await reply.json());
  }
  async function listing(expectedRevision: string, actions: string[], readable = true) {
    await page.goto('/');
    const [list] = await Promise.all([load(inputs), payrollMenu(page, '一次计薪输入')]);
    expect(list.status()).toBe(200);
    const row = (await list.json()).items.find((r: { id: string }) => r.id === id);
    if (!readable) {
      expect(row).toBeUndefined();
      await expect(page.getByText('暂无输入记录')).toBeVisible();
      await expect(link).toHaveCount(0);
      return;
    }
    expect(row).toMatchObject({ revision: expectedRevision, directive: 'STOP', target });
    expect([...(row.actions ?? [])].sort()).toEqual(actions);
    await expect(link).toContainText('停止处理');
    for (const name of ['correct', 'withdraw']) {
      if (actions.includes(name)) await expect(opened(name)).toBeEnabled();
      else await expect(opened(name)).toHaveCount(0);
    }
    console.info('043 换主体入口', action, id, expectedRevision, actions.join('/') || '只读');
  }
  async function receipt(op: 'submit' | 'correct' | 'withdraw', entry: Entry, readable = true) {
    const label = { submit: '送交', correct: '更正', withdraw: '撤行' }[op];
    await page.goto('/');
    await payrollMenu(page, '一次计薪输入');
    await page.getByText('凭请求号查回', { exact: true }).press('Enter');
    if (op !== 'submit') await select(page, '办理动作', label);
    await page.getByRole('textbox', { name: '请求号' }).fill(entry.key);
    const [reply] = await Promise.all([
      load(inputs + '/receipts/' + op + '/' + entry.key), button(page, '查回').press('Enter'),
    ]);
    if (!readable) {
      await expect(page.getByText('暂时无法查回，请保留请求号。')).toBeVisible();
      await hidden(reply, entry);
    } else {
      expect(reply.status()).toBe(200);
      await detail(entry, await reply.json());
    }
    console.info('043 换主体回执', op, entry.key, entry.result.revision, reply.status());
  }
  const both = ['correct', 'withdraw'];
  const changeHint = page.getByText('计薪目标已变化，可送交更正。', { exact: true });
  const noChange = page.getByText('没有修改内容', { exact: true });
  const date = page.getByLabel('停止至该日前');
  const preview = (expected: string, until: string, draft: boolean) => page.waitForResponse(r => {
    if (new URL(r.url()).pathname !== inputs + '/target-query' || r.request().method() !== 'POST') return false;
    const body = r.request().postDataJSON();
    return body.inputId === id && body.expectedRevision === expected && body.directive === 'STOP' &&
      body.periodId === x.calendar.periodId && body.businessAt === start &&
      body.stopUntil === until && ('draft' in body) === draft;
  });
  async function offer(expected: string, until: string, trigger: () => Promise<unknown>, changed: boolean) {
    const [reply] = await Promise.all([preview(expected, until, true), trigger()]);
    expect(reply.status()).toBe(200);
    expect(reply.request().postDataJSON().draft).toEqual({});
    const selected = (await reply.json()).items.find((r: { elementId: string }) => r.elementId === item.id);
    expect(selected).toMatchObject({ assignmentId: x.term.assignment, calendarId: x.calendar.id, businessAt: start });
    if (changed) expect(selected).toMatchObject({ directives: ['STOP'], changedFields: ['inputTarget'] });
    else {
      expect(selected.directives).not.toContain('STOP');
      expect(selected).not.toHaveProperty('changedFields');
    }
    await expect(date).toHaveValue(until);
    if (changed) {
      await expect(button(page, '送交更正')).toBeEnabled();
      await expect(noChange).toHaveCount(0);
    } else {
      await expect(noChange).toBeVisible();
      await expect(button(page, '送交更正')).toBeDisabled();
    }
    if (changed && !until) await expect(changeHint).toBeVisible();
    else await expect(changeHint).toHaveCount(0);
    console.info('043 换主体带稿', scenario, id, expected, until || '无截止', selected.directives, selected.changedFields);
  }
  async function cancel(expected: number[]) {
    await button(page, '取消').press('Enter');
    await expect(opened('correct')).toBeFocused();
    await expect(button(page, '放弃修改')).toHaveCount(0);
    expect(counts()).toEqual(expected);
  }
  async function unchanged(expected: string, total: number[]) {
    await listing(expected, both);
    await offer(expected, '', () => opened('correct').press('Enter'), false);
    await cancel(total);
  }
  await receipt('submit', first);
  if (scenario === 'reaccept') await unchanged(revision, base);
  const moved = await change();
  console.info('043 换主体停止', scenario, x.term.assignment, x.group.id, x.calendar.id, moved.group, moved.membership,
    id, revision, first.key, base.join('/'));
  // The disabled path has no form. Ask the real endpoint in the same clerk's
  // session, separately from the still-open form exercised below.
  async function deniedPreview(missing: string) {
    if (action !== 'correct') return;
    const stopUntil = scenario === 'reaccept' ? '' : mid;
    const preview = await request(page, 'POST', inputs + '/target-query', {
      inputId: id, expectedRevision: revision, periodId: x.calendar.periodId, businessAt: start,
      directive: 'STOP', stopUntil, draft: {},
    });
    expect(preview.status).toBe(200);
    const matches = preview.body.items.filter((row: { elementId: string }) => row.elementId === item.id);
    for (const option of matches) {
      expect(option).toMatchObject({ assignmentId: x.term.assignment, calendarId: x.calendar.id, businessAt: start });
      expect(option.directives).not.toContain('STOP');
      expect(option).not.toHaveProperty('changedFields');
    }
    for (const fact of [moved.payer, moved.group, moved.membership]) expect(JSON.stringify(preview.body)).not.toContain(fact);
    console.info('043 换主体预览收回', scenario, stopUntil || '无截止', id, revision, missing, matches.length);
  }
  await listing(revision, []);
  await deniedPreview('only-first');
  await bookmark(original, first);
  const grantRead = () => second('payroll.input.read', readFields, []);
  const grantAction = (op: string) => second('payroll.input.' + op, [], op === 'correct' ? ['inputTarget'] : []);
  const other = action === 'correct' ? 'withdraw' : 'correct';
  const removeRead = await grantRead();
  const removeAction = await grantAction(action);
  const removeOther = await grantAction(other);
  const label = action === 'correct' ? '送交更正' : '撤行';
  // An inaccessible different input would also reject the stale form with 403.
  const endpoint = root.slice(1) + (action === 'correct' ? '/revisions' : '/withdrawals');
  const command = { expectedRevision: revision,
    ...(action === 'correct' && { directive: 'STOP', target }), ...(scenario === 'correct' && { stopUntil: mid }) };
  async function prepare() {
    await listing(revision, both);
    if (action === 'withdraw') await opened(action).press('Enter');
    else await offer(revision, '', () => opened(action).press('Enter'), true);
    if (scenario === 'correct') {
      const [list] = await Promise.all([preview(revision, mid, false), date.fill(mid)]);
      expect(list.status()).toBe(200);
      await expect(changeHint).toHaveCount(0);
      await expect(button(page, label)).toBeDisabled();
      await offer(revision, mid, () => select(page, '任职、工资日历与项目', /付款主体切换餐补/), true);
    }
    await expect(button(page, label)).toBeEnabled();
  }
  if (scenario === 'reaccept') {
    await prepare();
    await cancel(base);
  }
  let revokeRead: () => Promise<unknown> = removeRead;
  let revokeAction: () => Promise<unknown> = removeAction;
  const refused = new Set<string>();
  for (const missing of ['read', action]) {
    await prepare();
    await (missing === 'read' ? removeRead() : removeAction());
    const denied = await write(page, label, endpoint, 403);
    expect(denied.command).toEqual(command);
    expect(denied.result.code).toBe('M10_FORBIDDEN');
    for (const fact of [id, revision, moved.payer, moved.group, moved.membership, x.term.assignment,
      x.calendar.id, item.id, start, mid, '支付主体乙']) expect(JSON.stringify(denied.result)).not.toContain(fact);
    expect(denied.key).toBeTruthy();
    refused.add(denied.key);
    await expect(button(page, label)).toHaveCount(0);
    await expect(changeHint).toHaveCount(0);
    await expect(page.getByText(revision, { exact: true })).toBeVisible();
    await button(page, '取消').press('Enter');
    if (scenario === 'correct') await button(page, '放弃修改').press('Enter');
    await expect(button(page, '取消')).toHaveCount(0);
    await listing(revision, missing === 'read' ? [] : [other]);
    await deniedPreview(missing);
    await bookmark(original, first);
    const probe = await request(page, 'GET', inputs + '/receipts/' + action + '/' + denied.key);
    expect(probe.status).toBe(404);
    expect(probe.body.code).toBe('M10_UNAVAILABLE');
    expect(counts()).toEqual(base);
    console.info('043 换主体拒写', action, missing, denied.key, denied.result.code, probe.status, base.join('/'));
    if (missing === 'read') revokeRead = await grantRead();
    else revokeAction = await grantAction(action);
  }
  await prepare();
  const saved = await write(page, label, endpoint);
  expect(saved.command).toEqual(command);
  expect(saved.result).toMatchObject({ id, previousRevision: revision, target, directive: 'STOP',
    ...(scenario === 'correct' && { stopUntil: mid }), ...(action === 'withdraw' && { withdrawn: true }) });
  expect(new Set([first.key, ...refused, saved.key]).size).toBe(4);
  const latest = saved.result.revision;
  expect(latest).not.toBe(revision);
  await expect(shown).toHaveText(latest);
  const successor = page.url();
  await expect(page.locator('#previous-input')).toBeVisible();
  await page.locator('#previous-input').press('Enter');
  await expect(shown).toHaveText(revision);
  await page.locator('#current-input').press('Enter');
  await expect(shown).toHaveText(latest);
  const after = counts();
  expect(after.slice(0, 3)).toEqual([base[0], base[1] + 1, base[2] + 1]);
  expect(after[3]).toBe(base[3] + (scenario === 'reaccept' ? 4 : 3));
  console.info('043 换主体办成', scenario, id, revision, latest, saved.key, after.join('/'));
  if (scenario === 'reaccept') {
    const segments = (version: string) => {
      expect(version).toMatch(/^[0-9a-f-]{36}$/);
      return db(`select period::text,payer_id,group_id,definition_id,prior_effect_calendar_revision
        from payroll.once_input_attribution where instance_id='${x.instanceId}' and input_revision='${version}'
        order by position`).split('\n');
    };
    const scope = (range: string, payer: string) => [range, payer, x.group.id, x.definition.id, ''].join('|');
    expect(segments(revision)).toEqual([scope('[2027-04-01,2027-05-01)', x.term.employerId)]);
    const pair = [scope('[2027-04-01,2027-04-16)', x.term.employerId), scope('[2027-04-16,2027-05-01)', moved.payer)];
    expect(segments(latest)).toEqual([...pair, ...pair.map(s => s + x.calendar.revision)]);
    await bookmark(original, first);
    await bookmark(successor, saved);
    await receipt('submit', first);
    await receipt('correct', saved);
    const replay = await request(page, 'POST', '/' + endpoint, command, saved.key);
    expect(replay.status).toBe(200);
    expect(replay.body).toMatchObject({ id, revision: latest, previousRevision: revision, target, directive: 'STOP' });
    await unchanged(latest, after);
    const bad = await request(page, 'POST', '/' + endpoint, { ...command, expectedRevision: latest }, randomUUID());
    expect(bad.status).toBe(409);
    expect(bad.body).toEqual({ code: 'M10_CONFLICT', message: '工资输入没有可更正的变化' });
    expect(counts()).toEqual(after);
    console.info('043 原值重新受理', id, revision, latest, saved.key, '1/0 → 2/2', replay.status, bad.status, after.join('/'));
    return;
  }
  await revokeRead();
  await revokeAction();
  await removeOther();
  // Both accepted revisions use the first payer. The second payer only
  // participated in the scope of this change to the previous revision.
  async function reopen(readable: boolean) {
    await bookmark(original, first, readable);
    await bookmark(successor, saved, readable);
    await receipt('submit', first, readable);
    await receipt(action, saved, readable);
    expect(counts()).toEqual(after);
  }
  await reopen(true);
  await listing(latest, action === 'correct' ? both : []);
  await removeFirst();
  await listing(latest, [], false);
  await reopen(false);
  await readFirst();
  await reopen(true);
  console.info('043 换主体重开', action, id, revision, latest, after.join('/'));
  if (action === 'correct') {
    await listing(latest, both);
    await opened('withdraw').press('Enter');
    const undo = await write(page, '撤行', root.slice(1) + '/withdrawals');
    expect(undo.command).toEqual({ expectedRevision: latest });
    expect(undo.result).toMatchObject({ id, previousRevision: latest, directive: 'STOP', target,
      withdrawn: true, stopUntil: mid });
    expect([first.key, ...refused, saved.key]).not.toContain(undo.key);
    expect([revision, latest]).not.toContain(undo.result.revision);
    await expect(shown).toHaveText(undo.result.revision);
    const exact = await request(page, 'GET', root + '/revisions/' + undo.result.revision);
    const trace = await request(page, 'GET', inputs + '/receipts/withdraw/' + undo.key);
    for (const read of [exact, trace]) {
      expect(read.status).toBe(200);
      expect(read.body).toMatchObject({ id, revision: undo.result.revision, previousRevision: latest,
        directive: 'STOP', target, withdrawn: true, stopUntil: mid });
    }
    const final = counts();
    expect(final).toEqual([after[0], after[1] + 1, after[2] + 1, after[3] + 2]);
    console.info('043 仅甲撤短段', id, latest, undo.result.revision, undo.key, final.join('/'));
  }
}
