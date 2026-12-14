import type { Locator, Route } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { entry, grantPay, postAwardFixture, preparePay } from './compensation214-support';
import { declarePayer, seedAward } from './payroll225-support';
import { database } from './community-list-support.mjs';

export const month = '2027-04', day = month + '-01';
export const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

// A development remount can issue the same GET twice. Keep the outage
// in effect for this return, then recover using the exact original URL.
export async function interruptReturn(page: Page, match: (url: URL) => boolean,
  back: () => Promise<unknown>, label = '重新读取') {
  const reads: string[] = [];
  const interrupt = async (route: Route) => {
    expect(route.request().method()).toBe('GET');
    reads.push(route.request().url());
    await route.abort('internetdisconnected');
  };
  await page.route(match, interrupt);
  await back();
  await expect.poll(() => reads.length).toBeGreaterThan(0);
  const retry = button(page, label);
  const alert = page.getByRole('alert').filter({ has: retry });
  await expect(alert).toBeFocused();
  await expect(alert).toBeInViewport();
  // Some callers install their own delayed response and use the retry
  // button directly. The interruption ends before either retry path.
  await page.unroute(match, interrupt);
  const interrupted = reads[0];
  expect([...new Set(reads)]).toEqual([interrupted]);
  console.info('043 回程读取中断', new URL(interrupted).pathname, label, reads.length);
  return {
    retry, url: interrupted,
    recover: async () => {
      const [reply] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'GET' && r.url() === interrupted),
        retry.press('Enter'),
      ]);
      expect(reply.status()).toBe(200);
      await expect(alert).toHaveCount(0);
      return reply;
    },
  };
}
// Hold the actual Go response, not a synthetic authorization outcome.
export async function heldReplay(page: Page, trial: string, during?: () => Promise<void>) {
  let release!: () => void, held: import('@playwright/test').Request | undefined;
  const gate = new Promise<void>(resolve => { release = resolve; });
  await page.route('**/trials/' + trial + '/replay', async route => {
    const result = await route.fetch();
    held = route.request();
    await gate;
    await route.fulfill({ response: result });
  }, { times: 1 });
  try {
    await button(page, '按原快照重演').press('Enter');
    await expect.poll(() => !!held, { timeout: 18000 }).toBe(true);
    await expect(page.getByText('正在按原快照重演…', { exact: true })).toBeVisible();
    await assertCheckingReplay(page);
    if (during) await during();
    const received = page.waitForResponse(r => r.request() === held);
    release();
    return await received;
  } finally { release(); }
}
export async function assertCheckingReplay(page: Page) {
  await expect(page.locator('[data-result-item]')).toHaveCount(0);
  await expect(page.getByText(/原快照重演毛薪|查看本次计算|查看输入原件|查看数量原件|工资采用号/)).toHaveCount(0);
  await expect(page.locator('.payroll-trials')).toHaveCount(0);
}
export function trialCount(assignment: string) {
  expect(assignment).toMatch(/^[0-9a-f-]{36}$/);
  return Number(database()("select count(*) from payroll.trial where assignment_id='" + assignment + "'"));
}

export async function write(page: Page, label: string, path: string, expected = 200) {
  await expect(button(page, label)).toBeEnabled();
  const [response] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/' + path)),
    button(page, label).press('Enter'),
  ]);
  const result = await response.json();
  if (response.ok()) console.info('043 原件', label, result.id, result.revision ?? result.gross);
  expect(response.status(), label + ' ' + (result.message ?? '')).toBe(expected);
  return { result, command: response.request().postDataJSON(), key: response.request().headers()['idempotency-key'] };
}

// Deliver the exact revision after the user has focused Return. Callers
// send Enter to the current focus so a second locator focus cannot mask a loss.
export async function saveBeforeOriginal(page: Page, path: 'inputs' | 'rules') {
  const back = button(page, path === 'rules' ? '返回计薪规则' : '返回');
  const endpoint = '/api/v1/payroll/' + path + '/';
  const revision = (url: URL) => url.pathname.startsWith(endpoint) && url.pathname.includes('/revisions/');
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const hold = async (route: Route) => {
    const response = await route.fetch();
    await gate;
    await route.fulfill({ response });
  };
  await page.route(revision, hold);
  try {
    const [saved, read] = await Promise.all([
      write(page, path === 'rules' ? '保存' : '送交', path),
      page.waitForRequest(r => r.method() === 'GET' && revision(new URL(r.url()))),
    ]);
    expect(new URL(read.url()).pathname).toBe(endpoint + saved.result.id + '/revisions/' + saved.result.revision);
    await expect(back).toBeVisible();
    await back.focus();
    await expect(back).toBeFocused();
    const result = page.locator('#payroll-result');
    await expect(result).toHaveCount(0);
    const delivered = page.waitForResponse(r => r.url() === read.url());
    release();
    expect((await delivered).status()).toBe(200);
    await expect(result).toHaveText(saved.result.revision);
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    console.info('043 原件晚到后焦点', path, saved.result.revision,
      await page.evaluate(() => document.activeElement?.id || document.activeElement?.tagName));
    // Record the destination of the single keystroke even on a focus failure.
    await expect.soft(back).toBeFocused();
    await expect(back).toBeInViewport();
    return saved;
  } finally {
    release();
    await page.unroute(revision, hold);
  }
}

export async function returnFromSaved(page: Page, destination: string) {
  const previews: string[] = [];
  const inspect = (r: import('@playwright/test').Request) => {
    const url = new URL(r.url());
    if (url.pathname.endsWith('/rules/maintenance-context')) previews.push(url.searchParams.get('action') || '');
  };
  page.on('request', inspect);
  try {
    const target = await page.evaluate(() => document.activeElement?.id || document.activeElement?.tagName);
    await page.keyboard.press('Enter');
    try { await expect(page).toHaveURL(destination); }
    finally { console.info('043 原件单次回车', target, page.url() === destination, previews.join(',')); }
  } finally { page.off('request', inspect); }
}

export async function ruleClerk(admin: Page, term: { employerId: string }, tag: string, basis: 'CALENDAR' | 'WEEKDAYS' = 'CALENDAR') {
  await declarePayer(admin, term.employerId);
  async function define(code: string) {
    const definition = await postAwardFixture(admin, 'payroll/definitions', {
      code, name: '常规月薪' + tag, frequency: 'MONTH', currency: 'CNY', runType: 'REGULAR', from: '1900-01-01',
    });
    const group = await postAwardFixture(admin, 'payroll/groups', {
      code: 'G' + code, name: '月薪组' + code, employerId: term.employerId, definitionId: definition.id,
      from: entry, basis, payDay: 10,
    });
    return { definition, group };
  }
  const code = 'A' + tag, { definition, group } = await define(code);
  const { instanceId, subjectId } = (await request(admin, 'GET', '/api/v1/session')).body;
  const command = (operation: string, args: object, manager = admin) => postAwardFixture(manager, 'access/commands', {
    operation, requestId: randomUUID(), instanceId, ...args,
  });
  const login = 'a043-' + tag;
  const { target: subject } = await command('account.create', {
    login, displayName: '计薪经办' + tag, owner: instanceId, password: 'admin1234567',
  });
  async function grant(action: string, readFields: string[], writeFields: string[], actor = subject, scope = group, manager = admin) {
    const { target: role } = await command('role.add', {
      version: { kind: 'role', name: action + '-' + randomUUID(), effectiveOn: '1900-01-01', actions: [action] },
      newScope: { kind: 'scope', name: '计薪归属', targetKind: 'payroll_attribution', targetId: instanceId },
      newFields: { kind: 'fields', name: '计薪字段', readFields, writeFields },
    }, manager);
    const grant = await command('grant.issue', {
      subject: actor, source: 'duty', role, configId: role,
      attribution: { payer: { id: term.employerId }, definition: { id: scope.definitionId }, groups: [{ id: scope.id }] },
    }, manager);
    return () => command('grant.revoke', { subject: actor, id: grant.target, revision: 1 }, manager);
  }
  const read = (actor = subject, scope = group) => grant('payroll.rule.read', ['payrollRule'], [], actor, scope);
  const maintain = (actor = subject) => grant('payroll.rule.maintain', [], ['payrollRule'], actor);
  async function register(body: object, scope = group) {
    const login = 'rule-' + tag + '-' + randomUUID().slice(0, 4);
    const { target } = await command('account.create', {
      login, displayName: '规则维护' + tag, owner: instanceId, password: 'admin1234567',
    });
    await read(target, scope);
    await grant('payroll.rule.maintain', [], ['payrollRule'], target, scope);
    const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
    try {
      const other = await context.newPage();
      await signIn(other, login);
      return await postAwardFixture(other, 'payroll/rules', body);
    } finally { await context.close(); }
  }
  return { instanceId, subjectId, subject, definition, group, command, login, define, code, grant, read, maintain, register };
}

export async function sample(admin: Page, { initialAmount = '8000', basis = 'CALENDAR', membershipFrom = day }: {
  initialAmount?: string; basis?: 'CALENDAR' | 'WEEKDAYS'; membershipFrom?: string;
} = {}) {
  admin.setDefaultTimeout(18000);
  await signIn(admin);
  const tag = randomUUID().slice(0, 7), name = '输入核验' + tag;
  const term = await preparePay(admin, { name, minimum: '2000', guidance: '8000', deferRateChange: true });
  const { award } = await seedAward(admin, term.assignment, term.planId, day, initialAmount);
  await postAwardFixture(admin, 'payroll/mappings', {
    componentId: term.componentId, purpose: 'BASE_PAY', item: 'BASIC', from: entry,
    frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  const { instanceId, subjectId, subject, definition, group, command, login, define, code, grant, read, maintain, register } = await ruleClerk(admin, term, tag, basis);
  const membership = await postAwardFixture(admin, 'payroll/assignments/' + term.assignment + '/membership', {
    from: membershipFrom, basis: '任用通知', shares: [{ groupId: group.id, percent: '100' }],
  });
  const calendar = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  const db = database();
  function allowAssignment(actor = subject) {
    // Same M04 prerequisite as 225. No payroll.read, payroll.run or configuration grant.
    for (const id of [instanceId, actor, term.id]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
    db(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
      VALUES('${instanceId}','${actor}','read','${term.id}',ARRAY['arrangement','basis'])`);
  }
  console.info('043 样本', tag, definition.id, calendar.id);
  function allowCalendarSetup() {
    // Same local payroll calendar prerequisite as the setup account.
    db(`INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
      FROM access.subject_grant WHERE instance_id='${instanceId}' AND principal_id='${subjectId}' AND action='payroll.calendar';`);
  }
  function allowSalaryHistory() {
    grantPay(instanceId, subject, term.assignment, ['read', 'history']);
    // The directory name and employer are required to search from the normal workbench.
    db(`INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
      VALUES('${instanceId}','${subject}',gen_random_uuid(),'read','directory',ARRAY['${term.id}'::uuid],ARRAY['name','number']);
      INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
      FROM access.subject_grant WHERE principal_id='${subjectId}' AND action IN ('legalentity.read','legalpurpose.check');`);
  }
  const counts = (kind: 'once_input' | 'calculation_program') =>
    ['', '_revision', '_receipt'].map(suffix => Number(db("select count(*) from payroll." + kind + suffix + " where instance_id='" + instanceId + "'")));
  return { name, term, award, instanceId, subjectId, subject, definition, group, calendar, membership, allowSalaryHistory, allowCalendarSetup, command, login, tag, define, code, grant, read, maintain, register, allowAssignment, counts };
}

// A fieldset disables native controls but cannot disable a custom combobox.
export async function checkLockedMenus(page: Page, form: string, label: string, choice: string | RegExp) {
  const fields = page.locator(form + ' fieldset:disabled');
  const selected = fields.getByRole('combobox', { name: label });
  await expect(selected).toBeVisible();
  await expect(selected).toHaveText(choice);
  const menus = fields.getByRole('combobox');
  const size = await menus.count();
  expect(size).toBeGreaterThan(1);
  console.info('043 组合框实态', form, label, await selected.getAttribute('aria-disabled'), await selected.getAttribute('tabindex'));
  await page.keyboard.press('Tab');
  await expect(fields.locator('[role=combobox]:focus')).toHaveCount(0);
  await selected.scrollIntoViewIfNeeded();
  const box = await selected.boundingBox();
  if (!box) throw new Error('只读选择器未在页面中显示');
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await page.keyboard.press('ArrowDown');
  await expect(page.getByRole('listbox')).toHaveCount(0);
  for (let i = 0; i < size; i++) {
    await expect(menus.nth(i)).toHaveAttribute('aria-disabled', 'true');
    await expect(menus.nth(i)).not.toHaveAttribute('tabindex', '0');
  }
  await expect(selected).not.toBeFocused();
  await expect(selected).toHaveText(choice);
  console.info('043 组合框禁用', form, label, choice, size);
}

export async function nativeTab(page: Page) {
  async function allowBlur(target: Page) {
    const client = await page.context().newCDPSession(target);
    await client.send('Emulation.setFocusEmulationEnabled', { enabled: true });
    await client.send('Emulation.setFocusEmulationEnabled', { enabled: false });
  }
  await allowBlur(page);
  const tab = await page.context().newPage();
  await allowBlur(tab);
  return tab;
}

export async function focusTab(active: Page, hidden: Page) {
  await active.bringToFront();
  await expect.poll(() => active.evaluate(() => document.hasFocus())).toBe(true);
  await expect.poll(() => hidden.evaluate(() => document.hasFocus())).toBe(false);
}

export function bodyScroll(page: Page) {
  return page.locator('[data-page-scroll]').evaluate(node =>
    getComputedStyle(node).overflowY === 'visible' ? document.scrollingElement!.scrollTop : node.scrollTop);
}
export async function focusForReturn(page: Page, opener: Locator) {
  await opener.focus();
  await expect(opener).toBeInViewport();
  await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  return bodyScroll(page);
}
export async function checkRecordReturn(page: Page, link: string, revision: string, back?: string, inspect?: () => Promise<void>) {
  const opener = page.locator('#' + link);
  const previous = page.url();
  const top = await focusForReturn(page, opener);
  await opener.press('Enter');
  await expect(page.locator('#payroll-result')).toHaveText(revision);
  await inspect?.();
  if (back) await button(page, back).press('Enter');
  else await page.goBack();
  await expect(page).toHaveURL(previous);
  await expect(opener).toBeFocused();
  await expect(opener).toBeInViewport();
  await expect.poll(() => bodyScroll(page)).toBe(top);
  console.info('043 返回原件入口', link, revision, back || '浏览器后退', top);
}
