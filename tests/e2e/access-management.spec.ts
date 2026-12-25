import { nestedTypes, openCatalog } from './catalog-support';
import { randomUUID } from 'node:crypto';
import { test, expect, type Page } from './fixtures';
import { namedMenu308, seed308 } from './staffing308-support';
import { localConnection } from '../../scripts/local-runtime.mjs';
import { calibrateDesktopWindow, captureDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { apiBU, apiDepartment, request } from './dated-object-support';
import { postAwardFixture } from './compensation214-support';
import { twoPosts } from './payroll225-support';
import { ensureEmployeePolicy, seed as hireSeed } from './hire-fixture';
import { open as openBU } from './bu-support';
import { database } from './community-list-support.mjs';

import { bootstrap, devPassword, login, loginName, requireTemporaryProfile } from './access-manager-support';

const directory = '/settings/security/';
const click = (p: Page, n: string) =>
  p.getByRole('button', { name: n, exact: true }).click();
async function more(p: Page, name: string) {
  await click(p, '更多操作');
  await p.getByRole('menuitem', { name, exact: true }).click();
}
const save = (p: Page) =>
  p.locator('button[type=submit][form=security-command-form]').click();
async function menu(p: Page, name: string, part: string) {
  await namedMenu308(p, name, '安全管理', directory + part);
}

for (const scale of [1, 2]) {
  test(`520 常规净薪按组角色与税费指定人员草稿 ${scale === 2 ? '原生 200%' : '1440×900'}`, async () => {
    test.setTimeout(120000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      await menu(page, '角色', 'roles');
      const role = '按组反向 ' + randomUUID().slice(0, 8);
      const newRole = async (name: string) => {
        await click(page, '新建角色');
        await page.getByLabel('角色名称').fill(name);
        await page.getByLabel('范围策略').first().selectOption({ label: '新建范围策略' });
      };
      await newRole('参缴账户范围');
      const target = page.getByLabel('业务目标');
      await target.selectOption({ label: '按职务直接首聘' });
      await expect(page.getByRole('combobox', {name: /^首聘人员/})).toBeVisible();
      await target.selectOption({ label: '参缴账户 · 指定人员' });
      const day = page.getByRole('textbox', {name: /^业务日期/});
      const account = page.getByRole('combobox', {name: /^参缴账户/});
      await expect(day).toHaveValue('');
      // Simulate just the dated owner directory for a draft. No mocked save.
      const accountId = randomUUID();
      let release!: () => void;
      const suspended = new Promise<void>(resolve => { release = resolve; });
      await page.route('**/api/v1/access/scope-candidates', async route => {
        const q = route.request().postDataJSON();
        if (q.dimension !== 'contribution_account') return route.continue();
        expect([q.subject, q.role]).toEqual(['', '']);
        const old = q.statutoryAt === '2025-06-01';
        if (old) await suspended;
        await route.fulfill({json:{rows:[{id:accountId,code:'U1-S',name:old ? '旧账户' : '本期社保'}],
          page:1,total:1,snapshot:'scope',allPlans:false}});
      });
      const earlier = page.waitForRequest(r => r.url().endsWith('/scope-candidates'));
      await day.fill('2025-06-01');
      await earlier;
      const late = page.waitForResponse(r => r.url().endsWith('/scope-candidates') && r.request().postDataJSON().statutoryAt === '2025-06-01');
      await day.fill('2025-07-01');
      await expect(account).toContainText('本期社保');
      release();
      await late;
      await expect(account).not.toContainText('旧账户');
      await page.getByLabel('编码或名称').press('Tab');
      await expect(account).toBeFocused();
      await account.selectOption(accountId);
      await expect(page.getByRole('combobox',{name:/^指定人员/})).toBeVisible();
      await day.fill('2025-08-01');
      await expect(account).toHaveValue('');
      await expect(page.getByRole('combobox',{name:/^指定人员/})).toHaveCount(0);
      await target.selectOption({ label: '参缴账户 · 范围内全部人员' });
      await expect(day).toHaveValue('');
      await day.fill('2025-07-01');
      await account.selectOption(accountId);
      await expect(page.getByRole('combobox',{name:/^指定人员/})).toHaveCount(0);
      await page.getByLabel('字段策略').first().selectOption({label:'新建字段策略'});
      const readable = page.getByRole('group', { name: '可读字段', exact: true });
      for (const name of ['福利单位承担金额','参缴单位承担金额']) {
        await expect(readable.getByRole('checkbox',{name,exact:true})).not.toBeChecked();
      }
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      await click(page,'取消');
      await click(page,'放弃修改');
      await expect(page).toHaveURL(/\/settings\/security\/roles\?versionKind=role$/);
      await newRole(role);
      await target.selectOption({label:'按计薪归属'});
      await page.getByLabel('字段策略').first().selectOption({label:'新建字段策略'});
      await readable.getByRole('checkbox',{name:'工资金额',exact:true}).check();
      await page.getByRole('checkbox',{name:/反向处理工资$/}).check();
      const preview = page.waitForResponse(r => r.url().endsWith('/access/preview'));
      await page.getByRole('button',{name:'预览影响',exact:true}).focus();
      await page.keyboard.press('Enter');
      expect((await preview).status()).toBe(200);
      await expect(page.getByText(/预览未保存/)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      const saved = page.waitForResponse(r => r.url().endsWith('/access/commands'));
      await save(page);
      const response = await saved;
      expect(response.status()).toBe(200);
      await expect(page.getByRole('heading',{name:role,exact:true})).toBeVisible();
      await expect(page.getByText('按计薪归属',{exact:true}).first()).toBeVisible();
      console.log('520 按组角色', (await response.json()).target, '视口', pixels.join('/'));
    } finally {
      await session.close();
    }
  });
}

for (const scale of [1, 2]) {
  test(`520 未归薪资组任职的来源授阅与撤权 ${scale === 2 ? '原生 200%' : '1440×900'}`, async () => {
    test.setTimeout(120000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      const tag = randomUUID().slice(0, 8);
      const user = 'source-clerk-' + tag;
      const role = '来源读者 ' + tag;
      const person = '520 林蕴 ' + tag;
      const sample = await twoPosts(page, { name: person });
      const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
      const account = await request(page, 'POST', '/api/v1/access/commands', {
        operation: 'account.create', instanceId, requestId: randomUUID(), owner: instanceId,
        login: user, password: devPassword,
      });
      expect(account.status).toBe(200);
      await menu(page, '角色', 'roles');
      await click(page, '新建角色');
      await page.getByLabel('角色名称').fill(role);
      await page.getByRole('checkbox', { name: /查看出勤月结来源$/ }).check();
      await page.getByLabel('范围策略').first().selectOption({ label: '新建范围策略' });
      await page.getByLabel('业务目标').selectOption({ label: '指定来源任职' });
      const search = page.getByLabel('姓名、人员编号或任职标识', { exact: true });
      await search.fill(person);
      await search.press('Tab');
      const source = page.getByRole('combobox', { name: /^来源任职/ });
      await expect(source).toBeFocused();
      await expect(source.getByRole('option', { name: /主岗/ })).toHaveCount(1);
      await expect(source.getByRole('option', { name: /兼岗/ })).toHaveCount(1);
      await expect(source.getByRole('option', {name: /主岗/})).toHaveText(/^520 林蕴 .* · [^/]+ · 主岗 · 任职标识 [a-f0-9-]{36}$/);
      await source.selectOption(sample.assignment);
      await expect(source).toHaveValue(sample.assignment);
      await page.getByLabel('字段策略').first().selectOption({ label: '新建字段策略' });
      await page.getByRole('group', { name: '可读字段', exact: true })
        .getByRole('checkbox', { name: '工时数量', exact: true }).check();
      await save(page);
      await expect(page.getByRole('heading', { name: role, exact: true })).toBeVisible();
      await menu(page, '授权', 'grants');
      await page.getByLabel('搜索登录名或显示名').fill(user);
      await click(page, '查询');
      await page.getByRole('link', { name: user, exact: true }).click();
      await click(page, '授予权限');
      await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: role });
      await save(page);
      const grant = page.getByRole('row').filter({ hasText: role }).filter({ hasText: '本职' });
      await expect(grant).toContainText('生效中');
      const undo = grant.getByRole('button', { name: '撤销此份授予' });
      await undo.press('Enter');
      await click(page, '取消');
      await expect(undo).toBeFocused();
      await undo.press('Enter');
      await save(page);
      await expect(grant).toContainText('已撤销');
      const stored = await request(page, 'GET', '/api/v1/access/grants?subject=' + account.body.target);
      expect(stored.status).toBe(200);
      const original = stored.body.grants.find((g: { state: string; source: string }) => g.state === 'revoked' && g.source === 'duty');
      expect(original?.id).toBeTruthy();
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      console.log('520 原授予 ' + original.id + '，主岗 ' + sample.assignment + '，兼岗 ' + sample.side + '，视口 ' + pixels.join('/'));
    } finally {
      await session.close();
    }
  });
}

async function createSecurityAccount(page: Page, user: string): Promise<string> {
  const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
  const account = await request(page, 'POST', '/api/v1/access/commands', {
    operation: 'account.create', instanceId, requestId: randomUUID(), owner: instanceId,
    login: user, password: devPassword,
  });
  expect(account.status).toBe(200);
  return account.body.target;
}

async function openSecurityGrants(page: Page, user: string, fromRole = false) {
  // Stay within Settings when following a saved role. Switching apps to
  // the same home first replaces the desktop menu during its activation.
  if (fromRole && await page.evaluate(() => matchMedia('(min-width:900px)').matches)) {
    await click(page, '安全管理');
    const grants = page.getByRole('menuitem', { name: '授权', exact: true });
    await grants.press('Enter');
    await expect(page).toHaveURL(url => url.pathname === directory + 'grants');
    await expect(page.getByRole('heading', { level: 1, name: '授权', exact: true })).toBeVisible();
  } else {
    await menu(page, '授权', 'grants');
  }
  await page.getByLabel('搜索登录名或显示名').fill(user);
  await click(page, '查询');
  await page.getByRole('link', { name: user, exact: true }).click();
  return (name: string) => page.getByRole('row').filter({ hasText: name }).filter({ hasText: '本职' });
}

for (const scale of [1, 2]) {
  test('520 待生效参与授权按起授日展示并撤销 ' + (scale === 2 ? '原生 200%' : '1440×900'), async () => {
    test.setTimeout(150000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      const tag = randomUUID().slice(0, 8);
      const user = 'scheduled-' + tag;
      const subject = await createSecurityAccount(page, user);
      const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
      const { today } = (await request(page, 'GET', '/api/v1/access/roles')).body;
      const tomorrow = new Date(Date.parse(today + 'T00:00:00Z') + 86400000).toISOString().slice(0, 10);
      const people = ['福利参与甲 ' + tag, '福利参与乙 ' + tag];
      const ids: string[] = [];
      for (const name of people) {
        const created = await request(page, 'POST', '/api/v1/persons', { submissionId: randomUUID(), name });
        expect(created.status).toBe(200);
        ids.push(created.body.id);
      }
      const command = async (data: Record<string, unknown>): Promise<string> => {
        const result = await request(page, 'POST', '/api/v1/access/commands', { instanceId, requestId: randomUUID(), ...data });
        expect(result.status).toBe(200);
        return result.body.target;
      };
      const publish = (name: string, targetId: string, effectiveOn: string, revision: number, definitionId?: string) =>
        command({
          operation: 'role.add', revision,
          version: { kind: 'role', name, definitionId, effectiveOn, actions: ['benefits.enrollment.read'] },
          newScope: { kind: 'scope', name: name + '范围', targetKind: 'benefit_enrollment_person', targetId },
          newFields: { kind: 'fields', name: name + '字段', readFields: ['enrollmentOption', 'enrollmentPeriod'] },
        });
      const original = '原配置甲 ' + tag;
      const future = '明日甲 ' + tag;
      const role = await publish(original, ids[0], '1900-01-01', 0);
      await publish(future, ids[0], tomorrow, 1, role);
      const grant = await command({
        operation: 'grant.issue', subject, role, configId: role, source: 'duty', from: tomorrow + 'T00:00:00+08:00',
      });
      await publish('仅今日乙 ' + tag, ids[1], today, 2, role);
      const row = await openSecurityGrants(page, user);
      await expect(row(future)).toContainText('待生效');
      await expect(row(future)).toContainText(people[0]);
      await expect(row(future)).not.toContainText(people[1]);
      const link = row(future).locator('#detail-' + grant);
      await link.press('Enter');
      const facts = page.locator('.grant-facts').last();
      await expect(facts).toContainText(grant);
      await expect(facts).toContainText(future + '范围');
      await expect(facts).toContainText(people[0]);
      await expect(facts).not.toContainText(people[1]);
      await page.getByRole('button', { name: '返回业务授予' }).press('Enter');
      await expect(link).toBeFocused();
      const undo = row(future).getByRole('button', { name: '撤销此份授予' });
      await undo.press('Enter');
      const form = page.locator('#security-command-form');
      await expect(form).toContainText(grant);
      await expect(form).toContainText(people[0]);
      await expect(form).not.toContainText(people[1]);
      await click(page, '取消');
      await expect(undo).toBeFocused();
      await undo.press('Enter');
      await save(page);
      await expect(row(original)).toContainText('已撤销');
      await expect(row(original)).toContainText(people[0]);
      await expect(row(original).locator('#detail-' + grant)).toBeVisible();
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      console.log('520 待生效参与原授予', grant, tomorrow, pixels);
    } finally {
      await session.close();
    }
  });
}

for (const scale of [1, 2]) {
  test(`520 福利参与人员的独立读建授权与收回 ${scale === 2 ? '原生 200%' : '1440×900'}`, async () => {
    test.setTimeout(150000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      const tag = randomUUID().slice(0, 8);
      const user = 'enrollment-' + tag;
      const person = '520 苏妍 ' + tag;
      const created = await request(page, 'POST', '/api/v1/persons', { submissionId: randomUUID(), name: person });
      expect(created.status).toBe(200);
      const subject = await createSecurityAccount(page, user);
      const roles = ['参与读 ' + tag, '参与建 ' + tag];
      for (const [i, role] of roles.entries()) {
        await menu(page, '角色', 'roles');
        await click(page, '新建角色');
        await page.getByLabel('角色名称').fill(role);
        await page.getByRole('checkbox', { name: i ? /新建福利参与$/ : /查看福利参与$/ }).check();
        await page.getByLabel('范围策略').first().selectOption({ label: '新建范围策略' });
        const target = page.getByLabel('业务目标');
        await target.selectOption({ label: '指定福利参与人员' });
        const select = page.getByRole('combobox', { name: /^福利参与人员/ });
        const search = page.getByLabel('姓名或人员编号', { exact: true });
        const response = page.waitForResponse(r => {
          const url = new URL(r.url());
          return url.pathname === '/api/v1/access/query-targets' && url.searchParams.get('role') === 'benefit-enrollment-person-scope'
            && url.searchParams.get('q') === person && r.status() === 200;
        });
        await search.fill(person);
        await search.press('Tab');
        await expect(select).toBeFocused();
        const hits = await (await response).json();
        expect(hits).toEqual({ page: 1, total: 1, rows: [{ id: created.body.id, name: person, number: expect.stringMatching(/.+/) }] });
        await select.selectOption({ label: person + ' · ' + hits.rows[0].number });
        await expect(select).toHaveValue(created.body.id);
        await page.getByLabel('字段策略').first().selectOption({ label: '新建字段策略' });
        const fields = page.getByRole('group', { name: i ? '可写字段' : '可读字段', exact: true });
        for (const name of ['福利参与选项', '福利参与期间']) {
          await fields.getByRole('checkbox', { name, exact: true }).check();
        }
        await save(page);
        await expect(page.getByRole('heading', { name: role, exact: true })).toBeVisible();
      }
      const row = await openSecurityGrants(page, user);
      for (const role of roles) {
        await click(page, '授予权限');
        await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: role });
        await save(page);
        await expect(row(role)).toContainText('生效中');
      }
      const undo = row(roles[1]).getByRole('button', { name: '撤销此份授予' });
      await undo.press('Enter');
      await click(page, '取消');
      await expect(undo).toBeFocused();
      await undo.press('Enter');
      await save(page);
      await expect(row(roles[1])).toContainText('已撤销');
      await expect(row(roles[0])).toContainText('生效中');
      const stored = await request(page, 'GET', '/api/v1/access/grants?subject=' + subject);
      expect(stored.status).toBe(200);
      const grants = stored.body.grants;
      expect(grants).toHaveLength(2);
      expect(grants.filter((g: { state: string }) => g.state === 'revoked')).toHaveLength(1);
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      console.log('520 参与人员', created.body.id, '授予', grants.map((g: { id: string, state: string }) => [g.id, g.state]), pixels);
    } finally {
      await session.close();
    }
  });
}

for (const scale of [1, 2]) {
  test(`520 福利单位金额的企业读写分别授予与撤回 ${scale === 2 ? '原生 200%' : '1440×900'}`, async () => {
    test.setTimeout(150000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      const tag = randomUUID().slice(0, 8);
      const user = 'amount-' + tag;
      const subject = await createSecurityAccount(page, user);
      const roles = ['费用个人读 ', '费用双额读 ', '费用双额更正 '].map(name => name + tag);
      for (const [i, role] of roles.entries()) {
        await menu(page, '角色', 'roles');
        await click(page, '新建角色');
        await page.getByLabel('角色名称').fill(role);
        const action = i === 2 ? '更正福利费用' : '查看福利费用';
        await page.getByRole('checkbox', { name: '人员 → 福利参与 · ' + action, exact: true }).check();
        const apis = page.getByText('查看对应 API', { exact: true });
        await apis.click();
        const entry = i === 2 ? 'BenefitCostCommandEntry' : 'BenefitCostRead';
        await expect(page.getByText(action + ' · ' + entry + '、PayrollOriginAccess', { exact: true })).toBeVisible();
        await apis.click();
        await page.getByLabel('范围策略').first().selectOption({ label: '新建范围策略' });
        await page.getByLabel('业务目标').selectOption({ label: '企业 · LOCAL · 本地学习企业' });
        await page.getByLabel('字段策略').first().selectOption({ label: '新建字段策略' });
        const fields = page.getByRole('group', { name: i === 2 ? '可写字段' : '可读字段', exact: true });
        await fields.getByRole('checkbox', { name: '福利个人扣费金额', exact: true }).check();
        const employer = fields.getByRole('checkbox', { name: '福利单位承担金额', exact: true });
        await expect(employer).not.toBeChecked();
        if (i > 0) await employer.check();
        await save(page);
        await expect(page.getByRole('heading', { name: role, exact: true })).toBeVisible();
      }
      const row = await openSecurityGrants(page, user);
      const issued: string[] = [];
      for (const role of roles) {
        await click(page, '授予权限');
        const select = page.getByRole('combobox', { name: /^角色\s*\*?$/ });
        await select.selectOption({ label: role });
        const chosen = await select.inputValue();
        const [posted] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/access/commands'),
          save(page),
        ]);
        expect(posted.status()).toBe(200);
        const command = posted.request().postDataJSON();
        expect(command).toMatchObject({ operation: 'grant.issue', role: chosen, configId: chosen, subject });
        const receipt = await posted.json();
        expect(receipt).toMatchObject({ operation: 'grant.issue', requestId: command.requestId, target: expect.any(String) });
        issued.push(receipt.target);
        await expect(row(role)).toContainText('生效中');
      }
      for (const i of [1, 2]) {
        const undo = row(roles[i]).getByRole('button', { name: '撤销此份授予' });
        await undo.press('Enter');
        await click(page, '取消');
        await expect(undo).toBeFocused();
        await undo.press('Enter');
        await save(page);
        await expect(row(roles[i])).toContainText('已撤销');
        await expect(row(roles[0])).toContainText('生效中');
        if (i === 1) await expect(row(roles[2])).toContainText('生效中');
      }
      const stored = await request(page, 'GET', '/api/v1/access/grants?subject=' + subject);
      expect(stored.status).toBe(200);
      expect(stored.body.grants).toHaveLength(3);
      for (const [i, id] of issued.entries()) {
        const record = stored.body.grants.find((g: { id: string }) => g.id === id);
        expect(record).toMatchObject({ id, revision: i ? 2 : 1, source: 'duty' });
        if (i) expect(record.state).toBe('revoked');
        else expect(record.state).not.toBe('revoked');
      }
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      console.log('520 福利单位金额', issued, pixels);
    } finally {
      await session.close();
    }
  });
}

async function rehireSources(page: Page, pixels: number[]) {
  const tag = randomUUID().slice(0, 8);
  const person = await hireSeed(page, true, '2027-04-01', { name: '520 再聘 ' + tag });
  const employment = { person: person.id, employer: person.employerId, department: person.departmentId, job: person.jobId };
  const first = await postAwardFixture(page, 'hires', { ...employment, arrival: '2027-04-01', notice: '原任用通知' });
  const day = '2027-08-31';
  const path = 'assignments/' + first.assignment;
  const prior = await request(page, 'GET', '/api/v1/' + path + '?businessAt=' + day);
  expect(prior.status).toBe(200);
  const left = await postAwardFixture(page, path + '/leave', { date: day, meaning: 'last-active',
    notice: '原退出通知', expectedSourceVersion: prior.body.sourceVersion });
  const arrival = '2027-10-01';
  const decisionID = randomUUID();
  const decision = await postAwardFixture(page, 'appointment-decisions', {
    source: decisionID, number: '再聘决定 ' + tag, roster: false, rows: [{ person: person.id, arrival }],
  });
  const rehire = { ...employment, arrival, rehireOf: { action: left.action, revision: left.revision },
    decision: { source: decisionID, version: decision.version } };
  const preview = await request(page, 'POST', '/api/v1/hires/preview', rehire);
  expect(preview.status).toBe(200);
  const next = await postAwardFixture(page, 'hires', { ...rehire, expected: preview.body.adoption });
  expect(first.recordNumber).toBe(0);
  expect(next.recordNumber).toBe(0);
  expect(next.assignment).not.toBe(first.assignment);
  const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
  const user = 'source-rehire-' + tag;
  const account = await request(page, 'POST', '/api/v1/access/commands', {
    operation: 'account.create', instanceId, requestId: randomUUID(), owner: instanceId,
    login: user, password: devPassword,
  });
  expect(account.status).toBe(200);
  const roles: { label: string; assignment: string }[] = [];
  for (const [index, original] of [first, next].entries()) {
    const id = original.assignment as string;
    const other: string = (index === 0 ? next : first).assignment;
    const role = '520 再聘来源 ' + tag + ' ' + (index + 1);
    await menu(page, '角色', 'roles');
    await click(page, '新建角色');
    await page.getByLabel('角色名称').fill(role);
    await page.getByRole('checkbox', { name: /查看出勤月结来源$/ }).check();
    await page.getByLabel('范围策略').first().selectOption({ label: '新建范围策略' });
    await page.getByLabel('业务目标').selectOption({ label: '指定来源任职' });
    const search = page.getByLabel('姓名、人员编号或任职标识', { exact: true });
    await search.fill(person.name);
    const scope = page.getByRole('combobox', { name: /^来源任职/ });
    await expect(scope.getByRole('option', { name: /主岗 · 任职标识/ })).toHaveCount(2);
    const option = (assignment: string) =>
      scope.getByRole('option', { name: new RegExp('主岗 · 任职标识 ' + assignment + '$') });
    if (index === 1) {
      await search.fill(id);
      await expect(option(other)).toHaveCount(0);
    }
    const label = (await option(id).textContent())!.trim();
    await scope.selectOption({ label });
    await expect(scope).toHaveValue(id);
    await page.getByLabel('字段策略').first().selectOption({ label: '新建字段策略' });
    await page.getByRole('group', { name: '可读字段', exact: true })
      .getByRole('checkbox', { name: '工时数量', exact: true }).check();
    await save(page);
    await expect(page.getByRole('heading', { name: role, exact: true })).toBeVisible();
    await expect(page.getByText(new RegExp('任职标识 ' + id)).first()).toBeVisible();
    await menu(page, '授权', 'grants');
    await page.getByLabel('搜索登录名或显示名').fill(user);
    await click(page, '查询');
    await page.getByRole('link', { name: user, exact: true }).click();
    await click(page, '授予权限');
    await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: role });
    await save(page);
    const grant = page.getByRole('row').filter({ hasText: role }).filter({ hasText: '本职' });
    await expect(grant).toContainText('任职标识 ' + id);
    await expect(grant).toContainText('生效中');
    roles.push({ label: role, assignment: id });
  }
  for (const [index, role] of roles.entries()) {
    const other = roles[1 - index];
    const grant = page.getByRole('row').filter({ hasText: role.label }).filter({ hasText: '本职' });
    const otherGrant = page.getByRole('row').filter({ hasText: other.label }).filter({ hasText: '本职' });
    await grant.getByRole('button', { name: '撤销此份授予' }).click();
    await expect(page.locator('#security-command-form')).toContainText('任职标识 ' + role.assignment);
    await expect(page.locator('#security-command-form')).not.toContainText(other.assignment);
    await save(page);
    await expect(grant).toContainText('已撤销');
    await expect(otherGrant).toContainText(index === 0 ? '生效中' : '已撤销');
  }
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
  console.log('520 同人两个 0 号岗位分别授予和撤销 ' + first.assignment + ' / ' + next.assignment + '，视口 ' + pixels.join('/'));
}

for (const scale of [1, 2]) {
  test('520 再聘的两个 0 号任职分别确认真实原件 ' + (scale === 2 ? '原生 200%' : '1440×900'), async () => {
    test.setTimeout(120000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      await rehireSources(page, pixels);
    } finally {
      await session.close();
    }
  });
}

async function journey(p: Page, changeRole = false) {
  p.setDefaultTimeout(15000);
  const tag = randomUUID().slice(0, 8),
    user = 'clerk-' + tag,
    role = '部门名单 ' + tag;
  await menu(p, '账号', 'accounts');
  await click(p, '开户');
  await p
    .locator('.object-form')
    .getByLabel('登录名')
    .fill(user + 'cancel');
  await p.locator('.object-form').getByLabel('登录名').press('Tab');
  await expect(p.getByLabel('显示名', { exact: true })).toBeFocused();
  await click(p, '取消');
  await click(p, '放弃修改');
  await expect(p).toHaveURL(/security\/accounts\??$/);
  await click(p, '开户');
  await p.locator('.object-form').getByLabel('登录名').fill(user);
  await p.getByLabel('管理归属').selectOption({ label: '实例直管' });
  await p.getByLabel('初始凭据').fill(devPassword);
  // Drop the acknowledged HTTP response. The original request must resolve to the same account exactly once.
  await p.evaluate(() => {
    const send = window.fetch;
    window.fetch = async (input, init) => {
      const request = input instanceof Request ? input : new Request(input, init);
      if (request.method !== 'POST' || new URL(request.url).pathname !== '/api/v1/access/commands')
        return send(input, init);
      window.fetch = send;
      const response = await send(input, init);
      if (!response.ok) return response;
      await response.arrayBuffer();
      throw new TypeError('Failed to fetch');
    };
  });
  const [posted, recovered] = await Promise.all([
    p.waitForResponse(response => response.request().method() === 'POST'
      && new URL(response.url()).pathname === '/api/v1/access/commands'),
    p.waitForResponse(response => response.request().method() === 'POST'
      && /^\/api\/v1\/access\/submissions\/[^/]+\/resolve$/.test(new URL(response.url()).pathname)),
    p.getByLabel('初始凭据').press('Enter'),
  ]);
  expect(posted.status()).toBe(200);
  const requestId = posted.request().postDataJSON().requestId;
  const receipt = await posted.json();
  expect(receipt).toMatchObject({ requestId, operation: 'account.create', target: expect.any(String) });
  expect(new URL(recovered.url()).pathname).toBe(`/api/v1/access/submissions/${requestId}/resolve`);
  expect(recovered.status()).toBe(200);
  expect(await recovered.json()).toMatchObject({ requestId, operation: 'account.create', target: receipt.target });
  await expect(
    p.getByRole('heading', { name: user, exact: true }),
  ).toBeVisible();
  const context = await p
    .context()
    .browser()!
    .newContext({ baseURL: localConnection().webOrigin });
  try {
    const clerk = await context.newPage();
    await login(clerk, user);
    expect((await clerk.request.get('/api/v1/departments')).status()).toBe(403);
    await menu(p, '角色', 'roles');
    await click(p, '新建角色');
    await expect(p.getByRole('button', { name: '保存', exact: true })).toBeVisible();
    await expect(p.getByRole('button', { name: /发布/ })).toHaveCount(0);
    const nameField = p.getByLabel('角色名称');
    await nameField.fill(role);
    await nameField.press('Tab');
    await expect(p.getByLabel('范围策略', { exact: false }).first()).toBeFocused();
    await p
      .getByRole('checkbox', { name: '部门 · 查看部门', exact: true })
      .check();
    await p
      .getByLabel('范围策略', { exact: false })
      .first()
      .selectOption({ label: '新建范围策略' });
    await p
      .getByLabel('业务目标')
      .selectOption({ label: '企业 · LOCAL · 本地学习企业' });
    await p
      .getByLabel('字段策略', { exact: false })
      .first()
      .selectOption({ label: '新建字段策略' });
    const fields = p.getByRole('group', { name: '可读字段', exact: true });
    await fields.getByRole('checkbox', { name: '编码', exact: true }).check();
    await fields.getByRole('checkbox', { name: '名称', exact: true }).check();
    await save(p);
    await expect(
      p.getByRole('heading', { name: role, exact: true }),
    ).toBeVisible();
    await menu(p, '授权', 'grants');
    await p.getByLabel('搜索登录名或显示名').fill(user);
    await more(p, '列筛选…');
    await p.getByRole('dialog').getByRole('button', { name: '取消' }).click();
    await expect(p.getByLabel('搜索登录名或显示名')).toHaveValue(user);
    await more(p, '列筛选…');
    await p.getByRole('dialog').getByRole('combobox', { name: '值' }).click();
    await p.getByRole('option', { name: '启用', exact: true }).click();
    await p
      .getByRole('dialog')
      .getByRole('button', { name: '应用' })
      .press('Enter');
    await expect(p).toHaveURL(new RegExp('q=' + user));
    await p.getByRole('link', { name: user, exact: true }).click();
    const name = '权限查询' + tag;
    const source = await p.context().browser()!.newContext({ baseURL: localConnection().webOrigin });
    try {
      const seed = await source.newPage();
      await login(seed, 'admin');
      await postAwardFixture(seed, 'persons', { submissionId: randomUUID(), name });
    } finally {
      await source.close();
    }
    const inquiry = p.getByRole('tab', { name: '实际查阅权限', exact: true });
    await inquiry.focus();
    await inquiry.press('Enter');
    const subjectKind = p.getByRole('combobox', { name: '查阅内容', exact: true });
    await subjectKind.selectOption('directory');
    await expect(p).toHaveURL(/inquiryKind=directory/);
    const search = p.getByLabel('搜索姓名或人员编号', { exact: true });
    await search.fill(name);
    await search.press('Enter');
    await expect(p).toHaveURL(url =>
      url.searchParams.get('personQuery') === name && url.searchParams.get('inquiryKind') === 'directory');
    await expect(subjectKind).toHaveValue('directory');
    const who = p.getByRole('button', { name: new RegExp(name) });
    await expect(who).toBeVisible();
    // This person has no assignment. Reuse the same search while switching
    // both ways, and verify the server used the selected kind each time.
    for (const source of ['employment', 'basepay', 'basepay-history', 'directory']) {
      const [response] = await Promise.all([
        p.waitForResponse(r => {
          const url = new URL(r.url());
          return r.request().method() === 'GET' && url.pathname === '/api/v1/access/grants' &&
            url.searchParams.get('panel') === 'diagnosis' && url.searchParams.get('source') === source &&
            url.searchParams.get('q') === name;
        }),
        subjectKind.selectOption(source),
      ]);
      expect(response.status()).toBe(200);
      await expect(subjectKind).toHaveValue(source);
      await expect(search).toHaveValue(name);
      if (source !== 'directory') {
        await expect(p.getByText('没有符合条件的记录', { exact: true })).toBeVisible();
        await expect(who).toHaveCount(0);
      } else await expect(who).toBeVisible();
    }
    await who.focus();
    await who.press('Enter');
    const refused = p.locator('#inquiry-result');
    await expect(refused).toContainText('缺少相应的有效业务职责');
    await expect(refused).toBeFocused();
    await expect(refused).toBeInViewport();
    await p.getByRole('button', { name: '返回查询结果' }).press('Enter');
    await expect(who).toBeFocused();
    await p.getByRole('tab', { name: '业务授予', exact: true }).press('Enter');
    async function grant(proxy: boolean) {
      await click(p, '授予权限');
      await p.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: role });
      if (proxy) {
        await p.getByLabel('授予来源').selectOption('proxy');
        const time = new Date(Date.now() + 9 * 3600e3)
          .toISOString()
          .slice(0, 16);
        await p.getByLabel('代理到期').fill(time);
      }
      const preview = p.getByRole('button', { name: '预览影响', exact: true });
      await preview.focus();
      await preview.press('Enter');
      const changes = p.getByRole('status').filter({ hasText: '变更影响' });
      await expect(changes).toContainText(user);
      await expect(changes).toContainText(role);
      await expect(changes).toContainText('预览未保存');
      await changes.scrollIntoViewIfNeeded();
      await expect(changes).toBeInViewport();
      await expect(p.locator('.object-form')).toBeVisible();
      await save(p);
      await expect(p.locator('.object-form')).toHaveCount(0);
    }
    await grant(false);
    await grant(true);
    const grants = p.locator('.access-grant');
    await expect(grants).toHaveCount(2);
    // State is returned by Go at read time. Query again when a recorded start is still ahead of that read.
    if (await grants.filter({ hasText: '待生效' }).count()) {
      await expect
        .poll(
          async () => {
            const response = p.waitForResponse(
              (r) =>
                r.request().method() === 'GET' &&
                r.url().includes('/api/v1/access/grants?subject=') &&
                r.ok(),
            );
            await click(p, '查询');
            await response;
            await expect(grants).toHaveCount(2);
            return grants.filter({ hasText: '生效中' }).count();
          },
          { timeout: 12000 },
        )
        .toBe(2);
    }
    await expect(grants.filter({ hasText: '生效中' })).toHaveCount(2);
    expect((await clerk.request.get('/api/v1/departments')).status()).toBe(200);
    const inspectDuty = grants.filter({ hasText: '本职' }).getByRole('link').first();
    await inspectDuty.click();
    const explanation = p.getByText('这份授予如何适用', { exact: true });
    await explanation.focus();
    let requests = 0;
    const observe = (request: { url(): string }) => {
      if (new URL(request.url()).pathname.startsWith('/api/v1/access/')) requests++;
    };
    p.on('request', observe);
    await explanation.press('Enter');
    const conditions = p.getByText(/账号已启用。此份许可生效中。/);
    await expect(conditions).toBeVisible();
    await conditions.scrollIntoViewIfNeeded();
    await expect(conditions).toBeInViewport();
    p.off('request', observe);
    expect(requests).toBe(0);
    expect(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    await click(p, '返回业务授予');
    await expect(inspectDuty).toBeFocused();
    await expect(
      grants.getByRole('button', { name: '采用新版本' }),
    ).toHaveCount(0);
    if (changeRole) {
      await menu(p, '角色', 'roles');
      await p.getByLabel('搜索名称').fill(role);
      await click(p, '查询');
      await p.getByRole('link', { name: role, exact: true }).click();
      await p.getByRole('tab', { name: '角色授权' }).click();
      const references = p.getByRole('link', { name: user, exact: true });
      await expect(references).toHaveCount(2);
      const referenceId = await references.first().getAttribute('id');
      await references.first().click();
      await expect(p.getByRole('heading', { name: '授予明细' })).toBeVisible();
      await p.getByRole('link', { name: '返回授权引用' }).click();
      await expect(p.locator('#' + referenceId)).toBeFocused();
      await expect(p.locator('.standard-page.object-page')).not.toContainText(/角色\s*·\s*V\d/);
      await click(p, '新增生效记录');
      await p.getByLabel('生效日期').fill('2000-01-01');
      await p
        .getByRole('checkbox', { name: '部门 · 查看部门历史', exact: true })
        .check();
      await save(p);
      await expect(p.locator('.object-form')).toHaveCount(0);
      await menu(p, '授权', 'grants');
      await p.getByLabel('搜索登录名或显示名').fill(user);
      await click(p, '查询');
      await p.getByRole('link', { name: user, exact: true }).click();
      await expect(grants.filter({ hasText: role })).toHaveCount(2);
      await expect(grants.getByRole('button',{name:'采用新版本'})).toHaveCount(0);
      await grants.filter({hasText:'本职'}).getByRole('link').first().click();
      await expect(p.getByText('查看部门历史',{exact:false}).first()).toBeVisible();
      await p.goBack();
    }
    await grants
      .filter({ hasText: '限期代理' })
      .getByRole('button', { name: '撤销此份授予' })
      .click();
    const confirm = p.locator('#security-command-form');
    await expect(confirm).toContainText('限期代理');
    await expect(confirm).toContainText('授予编号');
    await expect(confirm).toContainText(role);
    await click(p, '取消');
    const revokeProxy = grants
      .filter({ hasText: '限期代理' })
      .getByRole('button', { name: '撤销此份授予' });
    await expect(revokeProxy).toBeFocused();
    await revokeProxy.press('Enter');
    await save(p);
    await expect(grants.filter({ hasText: '限期代理' })).toContainText(
      '已撤销',
    );
    await expect(grants.filter({ hasText: '本职' })).toContainText('生效中');
    expect((await clerk.request.get('/api/v1/departments')).status()).toBe(200);
    await grants
      .filter({ hasText: '本职' })
      .getByRole('button', { name: '撤销此份授予' })
      .click();
    await save(p);
    await expect(grants.filter({ hasText: '已撤销' })).toHaveCount(2);
    expect((await clerk.request.get('/api/v1/departments')).status()).toBe(403);
    await p.getByRole('tab', { name: '变更日志' }).click();
    if (changeRole) {
      await click(p, '操作者列筛选');
      await p
        .getByRole('dialog')
        .getByLabel('值', { exact: true })
        .fill('missing-user');
      await p.getByRole('dialog').getByRole('button', { name: '取消' }).click();
      await click(p, '记录处理列筛选');
      await p.getByRole('dialog').getByRole('combobox', { name: '值' }).click();
      await p.getByRole('option', { name: '撤销授予' }).click();
      await p.getByRole('dialog').getByRole('button', { name: '应用' }).click();
      await expect(p.locator('.change-operation')).toHaveCount(2);
      await p.reload();
      await expect(p.locator('.change-operation')).toHaveCount(2);
    }
    const log = p.getByRole('table', { name: '变更日志', exact: true });
    await expect(log.locator('th').filter({ hasText: '原值' })).toBeAttached();
    const event = log.locator('tbody').first();
    await expect(event.locator('[data-label="变更内容"]')).toContainText(
      '本职',
    );
    await expect(event.locator('[data-label="原值"]')).toContainText(role);
    await expect(event.locator('[data-label="新值"]')).toHaveText('已撤销');
    await event.getByRole('button', { name: '来源明细' }).click();
    await expect(event.locator('.change-source-detail')).toContainText(
      '提交编号',
    );
    await event.getByRole('button', { name: '查看这份授予' }).click();
    await expect(p.getByRole('heading', { name: '授予明细' })).toBeVisible();
    await explanation.click();
    await expect(p.getByText(/此份授予已撤销，其他授予仍各自判断/)).toBeVisible();
    await click(p, '返回变更日志');
    await expect(
      p.getByRole('button', { name: '查看这份授予' }).first(),
    ).toBeFocused();
    if (changeRole) await expect(p.locator('.change-operation')).toHaveCount(2);
    await p.getByRole('tab', { name: '业务授予' }).click();
    await p.reload();
    await expect(grants.filter({ hasText: '已撤销' })).toHaveCount(2);
    await expect
      .poll(() =>
        p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth + 1,
        ),
      )
      .toBe(true);
  } finally {
    await context.close();
  }
}
test('028 内置 admin 查看长期管理职责并从页面办理授权', async ({ page }) => {
  test.setTimeout(120000);
  requireTemporaryProfile();
  await login(page, 'admin');
  await menu(page, '授权', 'grants');
  await page.getByLabel('搜索登录名或显示名').fill('admin');
  await click(page, '查询');
  await page.getByRole('link', { name: /^admin(?: ·|$)/ }).click();
  await expect(
    page.getByText('全部安全管理权限 · 长期', { exact: true }),
  ).toBeInViewport();
  await expect(page.getByRole('button', { name: '撤销管理职责' })).toHaveCount(0);
  await journey(page, true);
});

test('027 T04 管理员开户、调整角色和逐份撤销', async ({ page }) => {
  test.setTimeout(120000);
  bootstrap();
  await login(page, loginName);
  await journey(page, true);
});
test('027 T04 管理员关键流程原生 200%', async () => {
  test.setTimeout(150000);
  bootstrap();
  const browser = await nativeZoomBrowser(true, 1280);
  try {
    await login(browser.page, loginName);
    await calibrateDesktopWindow(browser.page);
    await browser.setZoom(2);
    await journey(browser.page);
  } finally {
    await browser.close();
  }
});

test('027 T04 委派管理员仅见获管归属，撤去职责后旧表单和直接请求均拒绝', async ({
  page,
  browser,
}) => {
  test.setTimeout(120000);
  bootstrap();
  const tag = randomUUID().slice(0, 8);
  await openBU(page);
  const a = await apiBU(page, '管理甲' + tag);
  const b = await apiBU(page, '管理乙' + tag);
  const referenceBar = page.locator('.list-control-main');
  await expect(referenceBar).toBeInViewport();
  const referenceTop = (await referenceBar.boundingBox())!.y;
  const rootContext = await browser.newContext({
    baseURL: localConnection().webOrigin,
  });
  const limitedContext = await browser.newContext({
    baseURL: localConnection().webOrigin,
    viewport: page.viewportSize(),
  });
  try {
    const root = await rootContext.newPage();
    await login(root, loginName);
    const instanceId = (await request(root, 'GET', '/api/v1/session')).body
      .instanceId;
    const command = (p: Page, cmd: object) =>
      request(p, 'POST', '/api/v1/access/commands', {
        ...cmd,
        requestId: randomUUID(),
        instanceId,
      });
    const rootCommand = async (cmd: object) => {
      const response = await command(root, cmd);
      expect(response.status).toBe(200);
      return response.body.target as string;
    };
    const loginId = 'limited-' + tag;
    const subject = await rootCommand({
      operation: 'account.create',
      login: loginId,
      owner: a.id,
      password: devPassword,
    });
    const role = await rootCommand({
      operation: 'role.add',
      version: {
        kind: 'role', effectiveOn:'1900-01-01',
        name: '甲办事上限' + tag,
        actions: ['department.read'],
      },
      newScope: {
        kind: 'scope',
        name: '甲范围' + tag,
        targetKind: 'bu',
        targetId: a.id,
      },
      newFields: { kind: 'fields', name: '编码' + tag, readFields: ['code'] },
    });
    const def = (
      await request(root, 'GET', '/api/v1/access/roles?object=' + role)
    ).body.versions.find((d: { id: string }) => d.id === role);
    const mandate = await rootCommand({
      operation: 'mandate.issue',
      subject,
      limit: {
        owner: a.id,
        rights: ['account'],
        role,
        scope: def.scope,
        fields: def.fields,
        maxProxyDays: 1,
      },
    });
    const limited = await limitedContext.newPage();
    await login(limited, loginId);
    await menu(limited, '账号', 'accounts');
    const bar = limited.locator('.list-control-main');
    await expect(bar).toBeInViewport();
    expect(Math.abs((await bar.boundingBox())!.y - referenceTop)).toBeLessThanOrEqual(2);
    expect((await request(limited, 'GET', '/api/v1/departments')).status).toBe(
      403,
    );
    expect((await request(limited, 'GET', '/api/v1/access/roles')).status).toBe(
      403,
    );
    await click(limited, '开户');
    const owner = limited.getByLabel('管理归属');
    await expect(owner.locator('option')).toHaveCount(2);
    await expect(owner.locator('option', { hasText: a.name })).toHaveCount(1);
    await expect(owner.locator('option', { hasText: b.name })).toHaveCount(0);
    const permitted = 'allowed-' + tag;
    await limited.locator('.object-form').getByLabel('登录名').fill(permitted);
    await owner.selectOption(a.id);
    await limited.getByLabel('初始凭据').fill(devPassword);
    await save(limited);
    await expect(limited.getByRole('heading',{name:permitted,exact:true})).toBeVisible();
    expect((await request(root, 'GET', '/api/v1/access/accounts?q=' + permitted)).body.total).toBe(1);
    await limited.getByRole('link',{name:'返回列表'}).click();
    await click(limited, '开户');
    const draft = {
      operation: 'account.create',
      login: 'pending-' + tag,
      owner: b.id,
      password: devPassword,
    };
    expect((await command(limited, draft)).status).toBe(403);
    await limited
      .locator('.object-form')
      .getByLabel('登录名')
      .fill(draft.login);
    await owner.selectOption(a.id);
    await limited.getByLabel('初始凭据').fill(devPassword);
    await rootCommand({ operation: 'mandate.revoke', subject, id: mandate });
    await save(limited);
    await expect(limited.locator('input[type=password]')).toHaveCount(0);
    await expect(limited.locator('.object-form')).toHaveCount(0);
    expect((await command(limited, { ...draft, owner: a.id })).status).toBe(
      403,
    );
    const accounts = (
      await request(root, 'GET', '/api/v1/access/accounts?q=' + draft.login)
    ).body;
    expect(accounts.total).toBe(0);
    const accountsForPreview = await request(root, 'GET', '/api/v1/access/accounts?q=' + permitted);
    // Keep one narrower mandate when a second one is withdrawn. A delayed
    // preview from the previous visit must not restore the lost grant.
    const recipient = accountsForPreview.body.accounts.find((row: { login: string }) => row.login === permitted).id;
    const widerName = '部门名称查阅' + tag;
    const wider = await rootCommand({
      operation: 'role.add',
      version: { kind: 'role', effectiveOn: '1900-01-01', name: widerName, actions: ['department.read'] },
      newScope: { kind: 'scope', name: '可看名称的范围' + tag, targetKind: 'bu', targetId: a.id },
      newFields: { kind: 'fields', name: '编码及名称' + tag, readFields: ['code', 'name'] },
    });
    let withdrawn = '';
    const widerDef = (await request(root, 'GET', '/api/v1/access/roles?object=' + wider))
      .body.versions.find((d: { id: string }) => d.id === wider);
    for (const entry of [def, widerDef]) {
      const binding = { role: entry.id, scope: entry.scope, fields: entry.fields };
      const assigned = await rootCommand({
        operation: 'mandate.issue', subject,
        limit: { owner: a.id, rights: ['assign'], ...binding, maxProxyDays: 1 },
      });
      if (entry.id === wider) withdrawn = assigned;
      await rootCommand({ operation: 'grant.issue', subject: recipient, ...binding, source: 'duty' });
    }
    async function limitedGrants(operator: Page) {
      await menu(operator, '授权', 'grants');
      await operator.getByLabel('搜索登录名或显示名').fill(permitted);
      await click(operator, '查询');
      await operator.getByRole('link', { name: permitted, exact: true }).click();
      await expect(operator.locator('.access-grant').filter({ hasText: '甲办事上限' + tag })).toBeVisible();
      await expect(operator.getByRole('tab', { name: '实际查阅权限' })).toHaveCount(0);
      const denied = await request(operator, 'GET',
        '/api/v1/access/grants?subject=' + recipient + '&panel=diagnosis&source=basepay-history&q=' + tag);
      expect(denied.status).toBe(403);
      expect(denied.body).not.toHaveProperty('diagnosis');
      expect(denied.body).not.toHaveProperty('inquiry');
    }
    await limited.goto('/');
    await limitedGrants(limited);
    const widerRow = limited.locator('.access-grant').filter({ hasText: widerName });
    const retained = limited.locator('.access-grant').filter({ hasText: '甲办事上限' + tag });
    const revoke = widerRow.getByRole('button', { name: '撤销此份授予' });
    await expect(retained).toBeVisible();
    await revoke.click();
    const endpoint = '/api/v1/access/preview';
    let release!: () => void, received!: (status: number) => void;
    const hold = new Promise<void>(resolve => { release = resolve; });
    const original = new Promise<number>(resolve => { received = resolve; });
    await limited.route('**' + endpoint, async route => {
      const response = await route.fetch();
      received(response.status());
      await hold;
      await route.fulfill({ response });
    }, { times: 1 });
    const preview = limited.getByRole('button', { name: '预览影响', exact: true });
    try {
      await preview.click();
      expect(await original).toBe(200);
      await click(limited, '取消');
      await revoke.click();
      await rootCommand({ operation: 'mandate.revoke', subject, id: withdrawn });
      const denied = limited.waitForResponse(r => r.url().endsWith(endpoint) && r.status() === 403);
      await preview.click();
      await denied;
      await expect(limited.locator('#security-command-form')).toHaveCount(0);
      await expect(widerRow).toHaveCount(0);
      await expect(retained).toBeVisible();
      const delayed = limited.waitForResponse(r => r.url().endsWith(endpoint) && r.ok());
      release();
      await delayed;
      await expect(limited.getByText(widerName, { exact: false })).toHaveCount(0);
      await expect(preview).toHaveCount(0);
      await expect(retained).toBeVisible();
    } finally {
      release();
    }
    const zoomed = await nativeZoomBrowser(true);
    try {
      await login(zoomed.page, loginId);
      await calibrateDesktopWindow(zoomed.page);
      await zoomed.setZoom(2);
      await limitedGrants(zoomed.page);
      await expect(zoomed.page.getByText(widerName, { exact: false })).toHaveCount(0);
      await captureDesktopWindow(zoomed.page, test.info().outputPath('limited-200.png'), 1280, 900);
    } finally {
      await zoomed.close();
    }
  } finally {
    await limitedContext.close();
    await rootContext.close();
  }
});

test('027 T04 从账号页启停及重置，两个旧会话均失效', async ({
  page,
  playwright,
}) => {
  test.setTimeout(120000);
  bootstrap();
  await login(page, loginName);
  const user = 'sessions-' + randomUUID().slice(0, 8);
  await menu(page, '账号', 'accounts');
  await click(page, '开户');
  await page.locator('.object-form').getByLabel('登录名').fill(user);
  await page.getByLabel('管理归属').selectOption({ label: '实例直管' });
  await page.getByLabel('初始凭据').fill(devPassword);
  await save(page);
  await expect(
    page.getByRole('heading', { name: user, exact: true }),
  ).toBeVisible();

  const origin = localConnection().webOrigin;
  const sessions = await Promise.all(
    [0, 1].map(() =>
      playwright.request.newContext({
        baseURL: origin,
        extraHTTPHeaders: { Origin: origin },
      }),
    ),
  );
  const signIn = async (client: (typeof sessions)[number], password: string) =>
    (
      await client.post('/api/v1/session/login', {
        data: { login: user, password },
      })
    ).status();
  const statuses = () =>
    Promise.all(
      sessions.map(async (c) => (await c.get('/api/v1/session')).status()),
    );
  try {
    for (const client of sessions)
      expect(await signIn(client, devPassword)).toBe(200);
    expect(await statuses()).toEqual([200, 200]);
    await more(page, '停用账号');
    await save(page);
    await expect(
      page.locator('.object-identity-summary .MuiChip-label'),
    ).toHaveText('停用');
    expect(await statuses()).toEqual([401, 401]);
    expect(await signIn(sessions[0], devPassword)).toBe(401);

    await more(page, '启用账号');
    await save(page);
    await expect(
      page.locator('.object-identity-summary .MuiChip-label'),
    ).toHaveText('启用');
    expect(await statuses()).toEqual([401, 401]);
    for (const client of sessions)
      expect(await signIn(client, devPassword)).toBe(200);
    // Reopen after the two replacement logins, which can advance the account revision.
    await page.reload();
    const changed = randomUUID();
    await click(page, '重置凭据');
    await page.getByLabel('新凭据').fill(changed);
    await save(page);
    await page.getByRole('tab', { name: '变更日志' }).click();
    await expect(page.locator('.change-operation').first()).toContainText(
      '重置凭据',
    );
    expect(await statuses()).toEqual([401, 401]);
    expect(await signIn(sessions[0], devPassword)).toBe(401);
    expect(await signIn(sessions[1], changed)).toBe(200);
    expect((await sessions[1].get('/api/v1/departments')).status()).toBe(403);
    await expect(
      page.getByRole('table', { name: '变更日志', exact: true }),
    ).not.toContainText(changed);
  } finally {
    await Promise.all(sessions.map((c) => c.dispose()));
  }
});

test('027 T04 从角色页单独发布范围、字段策略并停用指定版本', async ({
  page,
}) => {
  test.setTimeout(120000);
  bootstrap();
  await login(page, loginName);
  const tag = randomUUID().slice(0, 8);
  for (const kind of ['范围策略', '字段策略']) {
    await menu(page, '角色', 'roles');
    await more(page, '新建' + kind);
    const name = kind + tag;
    const identity = page.locator('.object-identity-layout').filter({
      has: page.getByRole('heading', { name, exact: true }),
    });
    await page.getByLabel(kind + '名称').fill(name);
    if (kind === '范围策略') {
      await page
        .getByLabel('业务目标')
        .selectOption({ label: '企业 · LOCAL · 本地学习企业' });
    } else {
      await page
        .getByRole('group', { name: '可读字段' })
        .getByRole('checkbox', { name: '名称', exact: true })
        .check();
    }
    await save(page);
    await expect(
      page.getByRole('heading', { name, exact: true }),
    ).toBeVisible();
    await click(page, '新增版本');
    await save(page);
    await expect(page.locator('.object-form')).toHaveCount(0);
    await menu(page, '角色', 'roles');
    await more(page, '列筛选…');
    await page
      .getByRole('dialog')
      .getByRole('combobox', { name: '值' })
      .click();
    await page.getByRole('option', { name: kind, exact: true }).click();
    await page
      .getByRole('dialog')
      .getByRole('button', { name: '应用' })
      .click();
    await expect(
      page.getByRole('button', { name: '新建' + kind, exact: true }),
    ).toBeVisible();
    await page.getByLabel('搜索名称').fill(name);
    await click(page, '查询');
    await page.getByRole('link', { name: name + ' · V1', exact: true }).click();
    await page.getByRole('button', { name: '上一个对象' }).click();
    await expect(page.locator('.record-control-name')).toContainText('V2');
    await page.getByRole('button', { name: '下一个对象' }).click();
    await expect(page.locator('.record-control-name')).toContainText('V1');
    await more(page, '停用版本');
    await save(page);
    await expect(identity).toContainText(kind + ' · V1');
    await expect(identity.getByText('已停用', { exact: true })).toBeVisible();
    await page.getByRole('tab', { name: '变更日志' }).click();
    await expect(page.locator('.change-operation').first()).toContainText(
      '停用版本',
    );
    const changes = page.getByRole('table', { name: '变更日志', exact: true });
    await expect(
      changes.locator('tbody').first().locator('[data-label="原值"]'),
    ).toHaveText('可用');
    await expect(
      changes.locator('tbody').first().locator('[data-label="新值"]'),
    ).toHaveText('已停用');
    await expect(
      changes
        .locator('tbody')
        .filter({ hasText: '新建' + kind })
        .locator('[data-label="新值"]'),
    ).toHaveText(name + ' · V1');
    await menu(page, '角色', 'roles');
    await page.getByRole('tab', { name: kind, exact: true }).click();
    await page.getByLabel('搜索名称').fill(name);
    await click(page, '查询');
    await page.getByRole('link', { name: name + ' · V2', exact: true }).click();
    await expect(identity).toContainText(kind + ' · V2');
    await expect(identity.getByText('可用', { exact: true })).toBeVisible();
  }
});

test('策略目录切换类型后立即查询仍按所选策略取数', async ({ page }) => {
  bootstrap();
  await login(page, loginName);
  await menu(page, '角色', 'roles');
  for (const [title, kind] of [['范围策略', 'scope'], ['字段策略', 'fields']]) {
    const query = title + '查询';
    await page.getByLabel('搜索名称').fill(query);
    const tab = page.getByRole('tab', { name: title, exact: true });
    const [response] = await Promise.all([
      page.waitForResponse((r) => {
        const url = new URL(r.url());
        return url.pathname === '/api/v1/access/roles' && url.searchParams.get('q') === query;
      }),
      // Place both user actions in one task so a deferred render cannot mask a lost tab.
      tab.evaluate((target) => {
        (target as HTMLElement).click();
        const input = document.querySelector<HTMLInputElement>('input[aria-label="搜索名称"]');
        if (!input?.form) throw new Error('未找到策略查询表单');
        input.form.requestSubmit();
      }),
    ]);
    expect(response.status()).toBe(200);
    expect(new URL(response.url()).searchParams.get('versionKind')).toBe(kind);
    await expect(tab).toHaveAttribute('aria-selected', 'true');
    await expect.poll(() => new URL(page.url()).searchParams.get('versionKind')).toBe(kind);
  }
});

test('原授权的可读和可写字段仅在国家/地区显示英文名称', async ({ page }) => {
  await login(page, 'admin');
  await menu(page, '账号', 'accounts');
  await page.getByLabel('搜索登录名或显示名').fill('admin');
  await click(page, '查询');
  await page.getByRole('link', { name: /^admin(?: ·|$)/ }).click();
  await page.getByRole('link', { name: '查看账号授权' }).click();
  for (const object of ['国家/地区', '行政区划']) {
    const action = '更正' + object + '记录';
    await page.getByLabel('搜索角色或业务范围').fill(action);
    await click(page, '查询');
    await page.locator('.grant-table tbody tr').filter({ hasText: action }).getByRole('link').click();
    await expect(page.getByRole('heading', { name: '授予明细' })).toBeVisible();
    for (const label of ['可读字段', '可写字段']) {
      const value = page.locator('.grant-facts .object-detail-field')
        .filter({ has: page.getByText(label, { exact: true }) }).locator('.object-field-value');
      const fields = (await value.innerText()).split('、');
      expect(fields).toContain('名称');
      expect(fields.includes('英文名称')).toBe(object === '国家/地区');
      expect(fields).not.toContain('nameEn');
    }
    await click(page, '返回业务授予');
  }
});

test('029 从账号资料检索存量授予并恢复返回位置', async ({ page }) => {
  test.setTimeout(100000);
  bootstrap();
  await login(page, loginName);
  await menu(page, '账号', 'accounts');
  const search = page.getByLabel('搜索登录名或显示名');
  await search.fill('admin');
  const [accounts] = await Promise.all([
    page.waitForResponse(response => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname === '/api/v1/access/accounts'
        && url.searchParams.get('q') === 'admin';
    }),
    search.press('Enter'),
  ]);
  expect(accounts.status()).toBe(200);
  const admin = page.getByRole('link', { name: /^admin(?: ·|$)/ });
  await expect(admin).toHaveAttribute('href', /[?&]q=admin(?:&|$)/);
  await admin.click();
  await page.getByRole('link', { name: '查看账号授权' }).click();
  const table = page.locator('.grant-table tbody tr');
  await expect(table).toHaveCount(20);
  const fresh = page.waitForResponse(
    (r) =>
      r.request().method() === 'GET' &&
      r.url().includes('/api/v1/access/grants?subject=') &&
      r.ok(),
  );
  await click(page, '查询');
  await fresh;
  await expect(table).toHaveCount(20);
  await click(page, '下一页');
  await expect(page.locator('.grant-pager')).toContainText('21–40');
  await page.locator('.grant-pager').getByRole('combobox').click();
  await page.getByRole('option', { name: '50', exact: true }).click();
  await expect(table).toHaveCount(50);
  await page.getByLabel('搜索角色或业务范围').fill('岗位');
  await click(page, '筛选授予');
  await page
    .getByRole('dialog')
    .getByLabel('授予来源')
    .selectOption('development');
  await page.getByRole('dialog').getByRole('button', { name: '应用' }).click();
  await expect(table.first()).toContainText('岗位');
  await table.first().getByRole('link').click();
  await expect(page.getByRole('heading', { name: '授予明细' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: '授予明细' })).toBeVisible();
  await click(page, '返回业务授予');
  await expect(page.getByLabel('搜索角色或业务范围')).toHaveValue('岗位');
  await page.getByRole('link', { name: '返回账号资料' }).click();
  await expect(page.getByRole('link', { name: '查看账号授权' })).toBeFocused();
  await page.getByRole('link', { name: '返回列表' }).click();
  await expect(page.getByLabel('搜索登录名或显示名')).toHaveValue('admin');
});

for (const zoom of [1, 2])
  test(
    '030 安全管理员逐份开通同部门主兼岗的个人工资查询 ' + zoom * 100 + '%',
    async ({ page, browser }) => {
      test.setTimeout(240000);
      bootstrap();
      await login(page, 'admin');
      const { preparePay, postAwardFixture, grantPay, openPay, first, entry } =
        await import('./compensation214-support');
      const tag = randomUUID().slice(0, 8);
      const sample = await preparePay(page, {
        name: '陈禾' + tag,
        minimum: '7000',
      });
      const who = (await request(page, 'GET', '/api/v1/session')).body;
      await ensureEmployeePolicy(page, 'secondary', first);
      const detail = async (id: string) =>
        (
          await request(
            page,
            'GET',
            '/api/v1/assignments/' + id + '?businessAt=' + first,
          )
        ).body;
      const secondary = (
        await postAwardFixture(
          page,
          'assignments/' + sample.assignment + '/additional-assignments',
          {
            expectedSourceVersion: (await detail(sample.assignment))
              .sourceVersion,
            from: first,
            parallel: false,
            job: sample.jobId,
            department: sample.departmentId,
            notice: '同部门兼岗通知',
          },
        )
      ).assignment;
      await postAwardFixture(
        page,
        'assignments/' + secondary + '/grade-records',
        {
          businessDate: first,
          expectedSourceVersion: (await detail(secondary)).sourceVersion,
          grade: sample.gradeId,
          notice: '兼岗职级',
        },
      );
      grantPay(who.instanceId, who.subjectId, secondary, [
        'read',
        'first',
        'adjust',
        'use',
        'history',
      ]);
      const originals = new Map<string, string>();
      const alternateDate = '2099-02-01';
      async function saveSalary(id: string, action: 'FIRST' | 'ADJUST', day: string, amount: string) {
        const path = 'compensation/assignments/' + id + '/base-pay';
        const context = (
          await request(
            page,
            'GET',
            '/api/v1/' + path + '/context?businessAt=' + day,
            undefined, undefined, { 'X-Base-Pay-Format': '4' },
          )
        ).body;
        const basis = context.candidates.find(
          (r: { planId: string }) => r.planId === sample.planId,
        );
        expect(basis).toBeTruthy();
        const { award } = await postAwardFixture(page, path, {
          action,
          effectiveDate: day,
          expectedVersion: context.version,
          amount,
          planId: basis.planId,
          componentId: basis.componentId,
          basisToken: basis.token,
          reason: '任期个人月薪',
        });
        if (action === 'FIRST') originals.set(id, '/api/v1/compensation/awards/' + award.awardId + '/revisions/' + award.revision);
      }
      await saveSalary(sample.assignment, 'FIRST', first, '12000');
      await saveSalary(secondary, 'FIRST', first, '8000');
      if (zoom === 1) await saveSalary(secondary, 'ADJUST', alternateDate, '12500');
      const population = '分页' + tag;
      const roster = new Set<string>();
      for (let i = 0; i < 21; i++) {
        const person = await request(page, 'POST', '/api/v1/persons', {
          submissionId: randomUUID(), name: population + String(i).padStart(2, '0'),
          primaryDocument: { kind: 'passport', number: 'SYN-' + randomUUID() },
        });
        expect(person.status, person.body.message).toBe(200);
        const post = await postAwardFixture(page, 'hires', {
          person: person.body.id, employer: sample.employerId, job: sample.jobId,
          department: sample.departmentId, arrival: entry, notice: '跨页查阅验证',
        });
        roster.add('inquiry-' + post.assignment);
      }
      const nativeManager = zoom === 2 ? await nativeZoomBrowser(true) : undefined;
      const nativeClerk = zoom === 2 ? await nativeZoomBrowser(true) : undefined;
      try {
        const manager =
          nativeManager?.page ??
          (await browser.newPage({ viewport: { width: 1440, height: 900 } }));
        manager.setDefaultTimeout(14000);
        await login(manager, loginName);
        if (nativeManager) {
          await calibrateDesktopWindow(manager);
          await nativeManager.setZoom(2);
        }
        expect(await manager.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
          .toEqual(zoom === 2 ? [640, 450, 2] : [1440, 900, 1]);
        const user = 'pay-' + tag;
        await menu(manager, '账号', 'accounts');
        await click(manager, '开户');
        await manager.locator('.object-form').getByLabel('登录名').fill(user);
        await manager.getByLabel('管理归属').selectOption(sample.buId);
        await manager.getByLabel('初始凭据').fill(devPassword);
        await save(manager);
        await expect(manager.locator('.object-form')).toHaveCount(0);
        const identityRole = '识别-' + tag,
          termRole = '任职-' + tag,
          payRole = '工资-' + tag;
        async function publish(
          name: string,
          actions: string[],
          fields: string[],
          target?: string,
        ) {
          await menu(manager, '角色', 'roles');
          await click(manager, '新建角色');
          await manager.getByLabel('角色名称').fill(name);
          for (const action of actions)
            await manager
              .getByRole('checkbox', { name: new RegExp(' · ' + action + '$') })
              .check();
          await manager.getByLabel('范围策略').first().selectOption('new');
          await manager
            .getByLabel('业务目标')
            .selectOption(target || { label: '企业 · LOCAL · 本地学习企业' });
          await manager.getByLabel('字段策略').first().selectOption('new');
          for (const field of fields)
            await manager
              .getByRole('group', { name: '可读字段', exact: true })
              .getByRole('checkbox', { name: field, exact: true })
              .check();
          const [saved] = await Promise.all([
            manager.waitForResponse(
              (r) =>
                r.request().method() === 'POST' &&
                new URL(r.url()).pathname === '/api/v1/access/commands',
            ),
            save(manager),
          ]);
          expect(saved.status(), await saved.text()).toBe(200);
          await expect(
            manager.getByRole('heading', { name, exact: true }),
          ).toBeVisible();
          return (await saved.json()).target as string;
        }
        await publish(
          identityRole,
          ['识别人员姓名和现用编号'],
          ['名称', '人员编号'],
        );
        await publish(
          termRole,
          ['在名录定位任职', '查看任职职务信息'],
          ['任职安排', '任职依据'],
        );
        await publish(payRole, ['查看任职的个人基本工资'], ['工资金额']);
        const historyRole = '工资历史-' + tag;
        await publish(
          historyRole,
          ['查看任职的个人基本工资', '查看个人工资核定历史'],
          ['工资金额', '核定历史'],
        );
        async function accountGrants(operator: Page) {
          await menu(operator, '授权', 'grants');
          const filter = operator.getByLabel('搜索登录名或显示名');
          await filter.fill(user);
          await filter.press('Enter');
          await operator.getByRole('link', { name: user, exact: true }).click();
        }
        await accountGrants(manager);
        async function issue(
          role: string,
          id: string,
          proxy = false,
          count = 2,
        ) {
          await click(manager, '授予权限');
          await manager
            .getByRole('combobox', { name: /^角色\s*\*?$/ })
            .selectOption({ label: role });
          const isPerson = role === identityRole;
          const [candidates] = await Promise.all([
            manager.waitForResponse(
              (r) =>
                new URL(r.url()).pathname === '/api/v1/access/query-targets' &&
                new URL(r.url()).searchParams.get('q') === sample.name,
            ),
            manager.getByLabel('姓名或人员编号').fill(sample.name),
          ]);
          expect(candidates.status(), await candidates.text()).toBe(200);
          const picker = manager.getByRole('combobox', {
            name: isPerson ? /被查询人员/ : /指定任期/,
          });
          await expect(picker.locator('option')).toHaveCount(
            isPerson ? 2 : count + 1,
          );
          await picker.selectOption(id);
          if (proxy) {
            await manager.getByLabel('授予来源').selectOption('proxy');
            await manager
              .getByLabel('代理到期')
              .fill(
                new Date(Date.now() + 9 * 3600000).toISOString().slice(0, 16),
              );
          }
          const [res] = await Promise.all([
            manager.waitForResponse(
              (r) =>
                r.request().method() === 'POST' &&
                new URL(r.url()).pathname === '/api/v1/access/commands',
            ),
            save(manager),
          ]);
          expect(res.status(), await res.text()).toBe(200);
          await expect(manager.locator('.object-form')).toHaveCount(0);
          return (await res.json()).target as string;
        }
        const clerk =
          nativeClerk?.page ??
          (await browser.newPage({ viewport: { width: 1440, height: 900 } }));
        clerk.setDefaultTimeout(14000);
        await login(clerk, user);
        if (nativeClerk) {
          await calibrateDesktopWindow(clerk);
          await nativeClerk.setZoom(2);
        }
        expect(await clerk.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
          .toEqual(zoom === 2 ? [640, 450, 2] : [1440, 900, 1]);
        const directory = async () =>
          await request(clerk, 'POST', '/api/v1/personnel/directory/query', {
            page: 1,
            pageSize: 20,
          });
        const pay = async (id: string) =>
          await request(
            clerk,
            'GET',
            '/api/v1/compensation/assignments/' +
              id +
              '/base-pay/context?businessAt=' + first,
            undefined, undefined, { 'X-Base-Pay-Format': '4' },
          );
        const expectAmount = async (term: string, amount: string) => {
          const response = await pay(term);
          expect(response.status, response.body.code ?? response.body.message).toBe(200);
          expect(response.body.current?.amount, response.body.message).toBe(amount);
        };
        expect((await pay(secondary)).status).toBe(404);
        await issue(identityRole, sample.id);
        expect((await directory()).body).toMatchObject({
          people: 1,
          assignments: 0,
          total: 1,
        });
        await issue(termRole, secondary);
        const duty = await issue(payRole, secondary);
        const [context] = await Promise.all([
          clerk.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/access/context'),
          clerk.reload(),
        ]);
        expect(context.status()).toBe(200);
        if (nativeClerk) {
          await click(clerk, '打开导航');
          const drawer = clerk.locator('#navigation-drawer');
          const settings = drawer.getByRole('button', { name: '设置', exact: true });
          if ((await settings.getAttribute('aria-expanded')) !== 'true') await settings.click();
          await expect(drawer.getByRole('button', { name: '组织配置', exact: true })).toBeVisible();
          await expect(drawer.getByRole('button', { name: '安全管理', exact: true })).toHaveCount(0);
          await clerk.keyboard.press('Escape');
          await expect(drawer).toBeHidden();
        } else {
          await expect(clerk.getByRole('button', { name: '组织配置', exact: true })).toBeVisible();
          await expect(clerk.getByRole('button', { name: '安全管理', exact: true })).toHaveCount(0);
        }
        const self = (await request(clerk, 'GET', '/api/v1/session')).body.subjectId;
        const management = await request(clerk, 'GET',
          '/api/v1/access/grants?subject=' + self + '&panel=diagnosis&source=basepay-history&record=' + secondary);
        expect(management.status).toBe(403);
        expect(management.body).not.toHaveProperty('diagnosis');
        expect(management.body).not.toHaveProperty('inquiry');
        let diagnosisStep = 0;
        async function diagnose(kind: 'basepay' | 'basepay-history', id: string, message: string) {
          await manager.getByRole('tab', { name: '实际查阅权限', exact: true }).press('Enter');
          const purpose = manager.getByRole('combobox', { name: '查阅内容', exact: true });
          await purpose.selectOption(kind);
          await expect(manager).toHaveURL(new RegExp('inquiryKind=' + kind + '(&|$)'));
          const find = manager.getByLabel('搜索姓名或人员编号', { exact: true });
          await find.fill(sample.name);
          await find.press('Enter');
          const choice = manager.locator('#inquiry-' + id);
          await expect(choice).toContainText(id === secondary ? '兼岗' : '主岗');
          await choice.press('Enter');
          const result = manager.locator('#inquiry-result');
          await expect(result).toBeFocused();
          await expect(result).toContainText(message);
          await expect(result).not.toContainText(/8,?000|12,?500/);
          await expect(result).toBeInViewport({ ratio: 1 });
          expect(await manager.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
          const header = manager.locator('.app-header');
          // At 640 CSS pixels the shared layout scrolls the document.
          if (zoom === 1) await expect(header).toBeInViewport({ ratio: 1 });
          await expect(header.getByRole('button', { name: '退出' })).toBeVisible();
          const bounds = await result.evaluate(el => {
            const bar = document.querySelector('.app-header')!;
            const bounds = bar.getBoundingClientRect();
            const fixed = getComputedStyle(bar).position === 'fixed';
            return [fixed, bounds.top + scrollY, el.getBoundingClientRect().top >= bounds.bottom];
          });
          expect(bounds).toEqual([zoom === 1, 0, true]);
          const path = test.info().outputPath(`diagnosis-${zoom * 100}-${++diagnosisStep}.png`);
          if (nativeManager) await captureDesktopWindow(manager, path, 1280, 900);
          else await manager.screenshot({ path });
          await test.info().attach(kind + '-' + message, { path, contentType: 'image/png' });
          const back = manager.getByRole('button', { name: '返回查询结果' });
          await manager.keyboard.press('Tab');
          await expect(back).toBeFocused();
          await expect(back).toBeInViewport({ ratio: 1 });
          await back.press('Enter');
          await expect(choice).toBeFocused();
          await expect(find).toHaveValue(sample.name);
          await manager.getByRole('tab', { name: '业务授予', exact: true }).press('Enter');
          await expect(manager.getByRole('button', { name: '授予权限', exact: true })).toBeVisible();
        }
        await manager.getByRole('tab', { name: '实际查阅权限', exact: true }).press('Enter');
        await manager.getByRole('combobox', { name: '查阅内容', exact: true }).selectOption('basepay-history');
        await expect(manager).toHaveURL(/inquiryKind=basepay-history(&|$)/);
        const query = manager.getByLabel('搜索姓名或人员编号', { exact: true });
        await query.fill(population);
        await query.press('Enter');
        const results = manager.locator('button[id^="inquiry-"]');
        await expect(results).toHaveCount(20);
        const firstPage = await results.evaluateAll(rows => rows.map(row => row.id));
        const pager = manager.locator('#inquiry-query');
        await pager.getByRole('button', {name: '下一页'}).press('Enter');
        await expect(results).toHaveCount(1);
        await expect(pager).toBeFocused();
        const last = await results.first().getAttribute('id');
        expect(new Set([...firstPage, last])).toEqual(roster);
        await results.first().press('Enter');
        await expect(manager.locator('#inquiry-result')).toContainText('任职查阅未通过');
        await manager.getByRole('button', { name: '返回查询结果' }).press('Enter');
        await expect(results).toHaveCount(1);
        await expect(results.first()).toBeFocused();
        await expect(results.first()).toHaveAttribute('id', last!);
        await expect(query).toHaveValue(population);
        await pager.getByRole('button', {name: '上一页'}).press('Enter');
        await expect(results).toHaveCount(20);
        expect(await results.evaluateAll(rows => rows.map(row => row.id))).toEqual(firstPage);
        await manager.getByRole('tab', { name: '业务授予', exact: true }).press('Enter');
        await expect(manager.getByRole('button', { name: '授予权限', exact: true })).toBeVisible();
        await diagnose('basepay', secondary, '已取得此项查阅权限');
        await diagnose('basepay', sample.assignment, '任职查阅未通过');
        await diagnose('basepay-history', secondary, '基本工资历史查阅未通过');
        const history = await issue(historyRole, secondary);
        await diagnose('basepay-history', secondary, '已取得此项查阅权限');
        await revoke(history);
        await diagnose('basepay-history', secondary, '基本工资历史查阅未通过');
        expect((await directory()).body).toMatchObject({
          people: 1,
          assignments: 1,
          total: 1,
        });
        try {
          await openPay(clerk, { name: sample.name, assignment: secondary }, '8,000.00 元/月');
        } catch (error) {
          throw new Error(
            String(error) +
              ' ' +
              clerk.url() +
              ' ' +
              (await clerk.locator('main').innerText()).slice(0, 1800),
          );
        }
        await expect(clerk.getByText(/8,?000\.00/).first()).toBeVisible();
        const salaryPath = test.info().outputPath(`salary-${zoom * 100}.png`);
        await clerk.screenshot({ path: salaryPath });
        await test
          .info()
          .attach('工资', { path: salaryPath, contentType: 'image/png' });
        expect((await pay(sample.assignment)).status).toBe(404);
        await expectAmount(secondary, '8000.00');
        await expect(clerk.getByRole('button',{name:'查看原件'})).toHaveCount(0);
        for (const path of originals.values()) {
          const original = await request(clerk, 'GET', path, undefined, undefined, { 'X-Base-Pay-Format': '2' });
          expect(original.status).toBe(404);
          expect(original.body).not.toHaveProperty('amount');
        }
        await issue(termRole, sample.assignment);
        expect((await directory()).body).toMatchObject({
          people: 1,
          assignments: 2,
          total: 2,
        });
        const proxy = await issue(payRole, secondary, true);
        async function revoke(id: string) {
          await manager.locator('#revoke-' + id).click();
          await save(manager);
          await expect(manager.locator('.object-form')).toHaveCount(0);
        }
        await manager.locator('#revoke-' + proxy).click();
        const selectedGrant = manager.locator('.object-form');
        await expect(selectedGrant.getByText(/兼岗/).first()).toBeVisible();
        const grantsPath = test.info().outputPath(`grants-${zoom * 100}.png`);
        await manager.screenshot({ path: grantsPath });
        await test
          .info()
          .attach('逐份授予', { path: grantsPath, contentType: 'image/png' });
        await click(manager, '取消');
        await expect(manager.locator('.object-form')).toHaveCount(0);
        await revoke(proxy);
        await expectAmount(secondary, '8000.00');
        await clerk.bringToFront();
        const salaryEndpoint = '/api/v1/compensation/assignments/' + secondary + '/base-pay';
        const refreshSalary = clerk.getByRole('button', { name: '刷新工资', exact: true });
        const [allowed] = await Promise.all([
          clerk.waitForResponse(r => new URL(r.url()).pathname === salaryEndpoint),
          refreshSalary.click(),
        ]);
        expect(allowed.status()).toBe(200);
        await expect(clerk.getByText(/8,?000\.00/).first()).toBeVisible();
        const subject = (await request(clerk, 'GET', '/api/v1/session')).body.subjectId;
        // Keep the clerk's window active while another authenticated session revokes.
        const removal = await request(manager, 'POST', '/api/v1/access/commands', {
          requestId: randomUUID(), instanceId: who.instanceId, subject,
          operation: 'grant.revoke', id: duty, revision: 1,
        });
        expect(removal.status).toBe(200);
        const [lostPay] = await Promise.all([
          clerk.waitForResponse(r => new URL(r.url()).pathname === salaryEndpoint),
          refreshSalary.click(),
        ]);
        expect(lostPay.status()).toBe(404);
        await expect(clerk.getByText(/8,?000\.00/)).toHaveCount(0);
        await clerk.reload();
        await expect(
          clerk.getByRole('tab', { name: '薪酬', exact: true }),
        ).toHaveCount(0);
        await expect(clerk.getByText(/8,?000\.00/)).toHaveCount(0);
        expect((await pay(secondary)).status).toBe(404);
        if (zoom === 1) {
          const oldRole = '原部门工资-' + tag,
            newRole = '现部门工资-' + tag;
          const oldID = await publish(
            oldRole,
            ['查看任职的个人基本工资'],
            ['工资金额'],
            sample.departmentId,
          );
          await accountGrants(manager);
          await issue(oldRole, secondary);
          await expectAmount(secondary, '8000.00');
          await click(manager, '授予权限');
          const draft = manager.locator('#security-command-form');
          await draft.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption(oldID);
          await draft.getByLabel('姓名或人员编号').fill(sample.name);
          const termPicker = draft.getByRole('combobox', {name: /指定任期/});
          await expect(termPicker.locator('option')).toHaveCount(3);
          await termPicker.selectOption(secondary);
          await draft.getByLabel('授予来源').selectOption('proxy');
          const until = new Date(Date.now() + 9 * 3600000).toISOString().slice(0, 16);
          await draft.getByLabel('代理到期').fill(until);
          const destination = await apiDepartment(page, sample.buId, {
            name: '调入部门' + tag,
          });
          const policies = (
            await request(page, 'GET', '/api/v1/assignment-policies')
          ).body;
          if (
            !policies.rows?.some(
              (r: { purpose: string; mode: string }) =>
                r.purpose === 'transfer' && r.mode === 'JobOnly',
            )
          )
            await postAwardFixture(page, 'assignment-policies', {
              expectedVersion: policies.version,
              row: {
                id: randomUUID(),
                category: 'Employee',
                purpose: 'transfer',
                mode: 'JobOnly',
                from: entry,
              },
            });
          const source = (
            await request(
              page,
              'GET',
              '/api/v1/assignments/' + secondary + '?businessAt=' + first,
            )
          ).body.sourceVersion;
          await postAwardFixture(
            page,
            'assignments/' + secondary + '/transfers',
            {
              businessDate: first,
              expectedSourceVersion: source,
              department: destination.id,
              job: sample.jobId,
              notice: '兼岗调入',
            },
          );
          expect((await pay(secondary)).status).toBe(404);
          const [stale] = await Promise.all([
            manager.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/access/commands'),
            save(manager),
          ]);
          expect(stale.status()).toBe(403);
          expect((await stale.json()).code).toBe('ACCESS_QUERY_TARGET_UNAVAILABLE');
          await expect(draft.getByRole('combobox', { name: /^角色\s*\*?$/ })).toHaveValue(oldID);
          await expect(draft.getByLabel('授予来源')).toHaveValue('proxy');
          await expect(draft.getByLabel('代理到期')).toHaveValue(until);
          await expect(termPicker).toHaveValue('');
          // The rejected draft reloads the department, including the other
          // employees used for paging. Check the original person again.
          const search = draft.getByLabel('姓名或人员编号');
          await expect(search).toHaveValue('');
          await expect(termPicker.locator('option')).toHaveCount(21);
          await expect(termPicker.locator('option[value="' + secondary + '"]')).toHaveCount(0);
          await search.fill(sample.name);
          await expect(termPicker.locator('option')).toHaveCount(2);
          await expect(termPicker.locator('option').last()).toHaveAttribute('value', sample.assignment);
          await termPicker.selectOption(sample.assignment);
          await save(manager);
          await expect(draft).toHaveCount(0);
          await expectAmount(sample.assignment, '12000.00');
          const limitedLogin = 'finite-' + tag;
          const command = async (input: object) => {
            const r = await request(
              manager,
              'POST',
              '/api/v1/access/commands',
              { ...input, requestId: randomUUID(), instanceId: who.instanceId },
            );
            expect(r.status, JSON.stringify(r.body)).toBe(200);
            return r.body.target as string;
          };
          const limitedID = await command({
            operation: 'account.create',
            owner: sample.buId,
            login: limitedLogin,
            password: devPassword,
          });
          const published = (
            await request(
              manager,
              'GET',
              '/api/v1/access/roles?object=' + oldID,
            )
          ).body.versions.find((v: { id: string }) => v.id === oldID);
          await command({
            operation: 'mandate.issue',
            subject: limitedID,
            limit: {
              owner: sample.buId,
              rights: ['assign'],
              role: oldID,
              scope: published.scope,
              fields: published.fields,
              maxProxyDays: 7,
            },
          });
          const limited = await browser.newPage({
            viewport: { width: 1440, height: 900 },
          });
          try {
            await login(limited, limitedLogin);
            await accountGrants(limited);
            await click(limited, '授予权限');
            await limited.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption(oldID);
            await limited.getByLabel('姓名或人员编号').fill(sample.name);
            const picker = limited.getByRole('combobox', { name: /指定任期/ });
            await expect(picker.locator('option')).toHaveCount(2);
            await expect(picker.locator('option').last()).toHaveAttribute(
              'value',
              sample.assignment,
            );
            await click(limited, '取消');
          } finally {
            await limited.close();
          }
          await publish(
            newRole,
            ['查看任职的个人基本工资'],
            ['工资金额'],
            destination.id,
          );
          await accountGrants(manager);
          const movedDuty = await issue(newRole, secondary, false, 1);
          await openPay(clerk, { name: sample.name, assignment: secondary }, '8,000.00 元/月');
          await expect(clerk.getByText(/8,?000\.00/).first()).toBeVisible();

          // Reproduce the legacy allow plus explicit deny produced by the upgrader.
          const deny = randomUUID();
          for (const id of [who.instanceId, subject, sample.id]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
          database()(`SELECT access.import_query_grant('${who.instanceId}', '${subject}', '${deny}', 'migration',
            'directory.read', ARRAY['name','number'], ARRAY['${sample.id}'::uuid], NULL,NULL,NULL,NULL,true,NULL,NULL,NULL)`);
          const profile = () => request(clerk, 'GET', '/api/v1/persons/' + sample.id);
          expect((await profile()).status).toBe(404);
          await manager.reload();
          const row = manager.locator('#row-' + deny);
          await expect(row).toContainText('显式拒绝');
          await expect(row).toContainText(sample.name);
          await row.getByRole('button', {name: '移除此条拒绝'}).click();
          await expect(draft.getByRole('alert')).toContainText('其他有效授予');
          await click(manager, '取消');
          expect((await profile()).status).toBe(404);
          await row.getByRole('button', {name: '移除此条拒绝'}).click();
          await save(manager);
          await expect(draft).toHaveCount(0);
          expect((await profile()).status).toBe(200);

          // Return to a previously read day while both real salary requests are pending.
          await clerk.bringToFront();
          const salary = clerk.getByText(/8,?000\.00/);
          await expect(salary.first()).toBeVisible();
          const isSalary = (url: URL) => url.pathname === salaryEndpoint;
          const [previous] = await Promise.all([
            clerk.waitForResponse(r => isSalary(new URL(r.url()))),
            refreshSalary.click(),
          ]);
          const priorResult = await previous.json();
          expect(previous.status(), priorResult.code ?? priorResult.message).toBe(200);
          expect(priorResult.current?.amount, priorResult.message).toBe('8000.00');
          const previousSelection = new URL(previous.url()).searchParams.get('selectedAwardId');
          await expect(salary.first()).toBeVisible();
          let release!: () => void;
          const delivery = new Promise<void>(resolve => { release = resolve; });
          const pendingRequests: Promise<void>[] = [];
          const alternate = clerk.getByRole('navigation', { name: '生效日期' }).locator('[data-day="' + alternateDate + '"]');
          await expect(alternate).toBeVisible();
          await clerk.route(isSalary, route => {
            const pending = delivery.then(() => route.continue());
            pendingRequests.push(pending);
            return pending;
          });
          try {
            await Promise.all([
              clerk.waitForRequest(r => isSalary(new URL(r.url()))),
              alternate.click(),
            ]);
            await expect(salary).toHaveCount(0);
            expect((await request(manager, 'POST', '/api/v1/access/commands', {
              requestId: randomUUID(), instanceId: who.instanceId, subject,
              operation: 'grant.revoke', id: movedDuty, revision: 1,
            })).status).toBe(200);
            await Promise.all([
              clerk.waitForRequest(r => isSalary(new URL(r.url()))),
              clerk.goBack(),
            ]);
            await expect(salary).toHaveCount(0, { timeout: 2000 });
            const result = clerk.waitForResponse(r => {
              const url = new URL(r.url());
              return isSalary(url) && url.searchParams.get('selectedAwardId') === previousSelection;
            });
            release();
            expect((await result).status()).toBe(404);
            await expect(salary).toHaveCount(0);
          } finally {
            release();
            await Promise.all(pendingRequests);
            await clerk.unroute(isSalary);
          }
        }
        await clerk.close();
        await manager.close();
      } finally {
        await nativeClerk?.close();
        await nativeManager?.close();
      }
    },
  );

for (const zoom of [1, 2]) {
  test(`033 授予表单用键盘提交、重选用途和取消 ${zoom * 100}%`, async () => {
    requireTemporaryProfile();
    const browser = await nativeZoomBrowser(true, 1440);
    const p = browser.page;
    try {
      await login(p, 'admin');
      await calibrateDesktopWindow(p, 1440);
      await browser.setZoom(zoom);
      const { instanceId } = (await request(p, 'GET', '/api/v1/session')).body;
      const catalog = (await request(p, 'GET', '/api/v1/access/roles')).body;
      const enterprise = catalog.targets.find((t: { kind: string }) => t.kind === 'enterprise');
      const tag = randomUUID().slice(0, 8);
      const user = 'focus-' + tag;
      const command = async (body: object) => {
        const r = await request(p, 'POST', '/api/v1/access/commands', { ...body, instanceId, requestId: randomUUID() });
        expect(r.status, r.body.message).toBe(200);
        return r.body.target as string;
      };
      const subject = await command({ operation: 'account.create', login: user, owner: instanceId, password: devPassword });
      const makeRole = (name: string, actions: string[]) => command({
        operation: 'role.add',
        version: { kind: 'role', name: name + tag, effectiveOn: '1900-01-01', actions },
        newScope: { kind: 'scope', name: '企业 ' + tag, targetKind: 'enterprise', targetId: enterprise.id },
        newFields: { kind: 'fields', name: '名称 ' + tag, readFields: ['name'] },
      });
      const multi = await makeRole('名录查阅', ['bu.reference.read', 'department.read']);
      const single = await makeRole('部门查阅', ['department.read']);
      const sql = database();
      const counts = () => sql(`SELECT
        (SELECT count(*) FROM access.grant_assignment WHERE principal_id='${subject}'),
        (SELECT count(*) FROM access.grant_revision JOIN access.grant_assignment USING(instance_id,grant_id) WHERE principal_id='${subject}'),
        (SELECT count(*) FROM access.management_receipt WHERE subject_id='${subject}' AND operation='grant.issue')`);

      await menu(p, '授权', 'grants');
      await p.getByLabel('搜索登录名或显示名').fill(user);
      await click(p, '查询');
      await p.getByRole('link', { name: user, exact: true }).click();
      const issue = p.getByRole('button', { name: '授予权限', exact: true });
      const cancel = p.getByRole('button', { name: '取消', exact: true });
      const role = p.getByRole('combobox', { name: /^角色\s*\*?$/ });
      const purpose = p.getByLabel('用途', { exact: false });
      const until = p.getByLabel('到期，留空为长期');
      const startDraft = async () => {
        await issue.click();
        await role.selectOption(multi);
        await purpose.selectOption('bu');
        await role.selectOption(single);
      };
      const tabToActions = async () => {
        const preview = p.getByRole('button', { name: '预览影响', exact: true });
        // Chromium gives each segment of the two native date-time inputs its own Tab stop.
        await p.getByLabel('授予来源').focus();
        await p.keyboard.press('Tab');
        await expect(p.getByLabel('开始，留空即生效')).toBeFocused();
        for (const field of [p.getByLabel('开始，留空即生效'), until]) {
          await expect(field).toBeFocused();
          for (let i = 0; i < 12 && await field.evaluate(el => el === document.activeElement); i++)
            await p.keyboard.press('Tab');
        }
        await expect(preview).toBeFocused();
        await expect(preview).toBeInViewport();
        await p.keyboard.press('Tab');
        await expect(issue).toBeFocused();
        await expect(issue).toBeInViewport();
        await p.keyboard.press('Tab');
        await expect(cancel).toBeFocused();
        await expect(cancel).toBeInViewport();
        await p.keyboard.press('Shift+Tab');
        await expect(issue).toBeFocused();
        await p.keyboard.press('Shift+Tab');
        await expect(preview).toBeFocused();
        await p.keyboard.press('Shift+Tab');
        await expect(until).toBeFocused();
        await p.keyboard.press('Tab');
        await expect(preview).toBeFocused();
        await p.keyboard.press('Tab');
        await expect(issue).toBeFocused();
      };
      let posts = 0;
      p.on('request', r => {
        if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/access/commands') posts++;
      });
      const submit = async (expectedPurpose: string) => {
        const [response] = await Promise.all([
          p.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/access/commands'),
          p.keyboard.press('Enter'),
        ]);
        expect(response.status()).toBe(200);
        const receipt = await response.json();
        expect(receipt).toMatchObject({ operation: 'grant.issue', subject });
        await expect(p.locator('#row-' + receipt.target)).toBeFocused();
        const original = await request(p, 'GET', '/api/v1/access/submissions/' + receipt.requestId);
        expect(original.status).toBe(200);
        expect(original.body).toMatchObject({ requestId: receipt.requestId, target: receipt.target });
        const detail = await request(p, 'GET', '/api/v1/access/grants?subject=' + subject + '&record=' + original.body.target);
        expect(detail.status).toBe(200);
        expect(detail.body.grants.find((g: { id: string }) => g.id === receipt.target)).toMatchObject({ purpose: expectedPurpose });
      };
      expect(counts()).toBe('0|0|0');
      await startDraft();
      await role.focus();
      for (let i = 0; i < 35 && !await cancel.evaluate(el => el === document.activeElement); i++)
        await p.keyboard.press('Shift+Tab');
      await expect(cancel).toBeFocused();
      await p.keyboard.press('Shift+Tab');
      await expect(issue).toBeFocused();
      await tabToActions();
      await submit('department');
      expect(counts()).toBe('1|1|1');

      await startDraft();
      await role.selectOption(multi);
      await expect(purpose).toHaveValue('');
      await tabToActions();
      await p.keyboard.press('Enter');
      await expect(purpose).toBeFocused();
      expect(posts).toBe(1);
      expect(counts()).toBe('1|1|1');
      await purpose.selectOption('bu');
      await tabToActions();
      await submit('bu');
      expect(counts()).toBe('2|2|2');

      await startDraft();
      await tabToActions();
      await p.keyboard.press('Tab');
      await p.keyboard.press('Enter');
      await p.getByRole('button', { name: '放弃修改' }).press('Enter');
      await expect(issue).toBeFocused();
      expect(posts).toBe(2);
      expect(counts()).toBe('2|2|2');
    } finally {
      await browser.close();
    }
  });
}

test('036 按部门授予任职查询并按原授予查回', async () => {
  test.setTimeout(120000);
  requireTemporaryProfile();
  const zoom = await nativeZoomBrowser(true, 1440);
  const page = zoom.page;
  const tag = randomUUID().slice(0, 8);
  try {
    await login(page, 'admin');
    await calibrateDesktopWindow(page, 1440);
    await zoom.setZoom(1);
    const session = (await request(page, 'GET', '/api/v1/session')).body;
    const bu = await apiBU(page, '查询事业部 ' + tag);
    const department = await apiDepartment(page, bu.id, { name: '运营部 ' + tag });
    const loginName = 'scope-' + tag;
    const account = await request(page, 'POST', '/api/v1/access/commands', {
      requestId: randomUUID(), instanceId: session.instanceId, operation: 'account.create',
      login: loginName, displayName: '部门经办 ' + tag, owner: bu.id, password: devPassword,
    });
    expect(account.status, account.body.message).toBe(200);
    const name = '部门工资查询 ' + tag;
    await menu(page, '角色', 'roles');
    await click(page, '新建角色');
    await page.getByLabel('角色名称').fill(name);
    for (const action of ['查看任职的个人基本工资', '查看个人工资核定历史']) {
      await page.getByRole('checkbox', {name: new RegExp(' · ' + action + '$')}).check();
    }
    await page.getByLabel('范围策略').first().selectOption('new');
    await page.getByLabel('业务目标').selectOption({label: '按部门匹配任职'});
    await page.getByLabel('字段策略').first().selectOption('new');
    for (const field of ['工资金额', '核定历史']) {
      await page.getByRole('group', {name: '可读字段', exact: true}).getByRole('checkbox', {name: field, exact: true}).check();
    }
    const published = page.waitForResponse(r => r.url().endsWith('/access/commands') && r.request().method() === 'POST');
    await save(page);
    const receipt = await published;
    expect(receipt.status()).toBe(200);
    const role = (await receipt.json()).target;
    await expect(page.getByRole('heading', {name, exact:true})).toBeVisible();
    await namedMenu308(page, '授权', '安全管理', '/settings/security/grants');
    await page.getByLabel('搜索登录名或显示名').fill(loginName);
    await click(page, '查询');
    await page.getByRole('link', {name: new RegExp(loginName)}).click();
    await click(page, '授予权限');
    await page.getByRole('combobox', {name: /^角色/}).selectOption(role);
    await expect(page.getByRole('button', {name: '选择准用计划'})).toHaveCount(0);
    await click(page, '选择部门');
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('名称、编码或组织路径').fill(department.code);
    await dialog.getByRole('checkbox', {name: new RegExp(department.code)}).check();
    await dialog.getByRole('button', {name: '应用选择'}).press('Enter');
    await expect(page.locator('.pay-scope-line').first()).toContainText('运营部 ' + tag);
    const response = page.waitForResponse(r => r.url().endsWith('/access/commands') && r.request().method() === 'POST');
    await page.locator('button[form=security-command-form]').press('Enter');
    const saved = await response;
    expect(saved.status()).toBe(200);
    const grant = (await saved.json()).target;
    const link = page.locator('#detail-' + grant);
    await link.click();
    const facts = page.locator('.grant-facts').last();
    await expect(facts).toContainText('按部门匹配任职');
    await expect(facts).toContainText('运营部 ' + tag);
    await page.screenshot({path: test.info().outputPath('department-grant-desktop.png'), mask: [page.locator('.app-account-name')]});
    await zoom.setZoom(2);
    const selectedDepartment = facts.locator('.pay-scope-detail li').filter({hasText: department.code});
    await selectedDepartment.evaluate(el => el.scrollIntoView({block: 'center'}));
    await expect(selectedDepartment).toBeInViewport();
    await expect(selectedDepartment).toContainText('仅本部门');
    await captureDesktopWindow(page, test.info().outputPath('department-grant-200.png'), 1440, 900);
    await page.getByRole('button', {name: '返回业务授予'}).press('Enter');
    await expect(link).toBeFocused();
  } finally {
    await zoom.close();
  }
});

test('031 多部门和准用计划在逐份授予中保存、取消和查回', async ({page})=>{
  test.setTimeout(420000);
  requireTemporaryProfile();
  await login(page,'admin');
  const {verifyPayScopePicker}=await import('./pay-scope-workflow');
  await verifyPayScopePicker(page,login);
});

for(const order of ['revoke-first','save-first','proxy-only','correct-100','correct-200'] as const){
  const name = order.startsWith('correct') ? '228 无说明写权的普通核定更正 ' : '031 工资旧表单与逐份撤权 ';
  test(name+order,async({page,browser,baseURL})=>{
    test.setTimeout(150000);
    requireTemporaryProfile();bootstrap();await login(page,'admin');
    const manager=await browser.newPage({baseURL,viewport:{width:1440,height:900}});
    const native=order==='save-first'||order==='correct-100'?undefined:await nativeZoomBrowser(true,1440);
    const clerk=native?.page??await browser.newPage({baseURL,viewport:{width:1440,height:900}});
    try{
      manager.setDefaultTimeout(12000);clerk.setDefaultTimeout(12000);
      await login(manager,loginName);
      const {verifyPaySaveOrder}=await import('./pay-scope-workflow');
      await verifyPaySaveOrder(page,manager,clerk,login,order,native?async()=>{await calibrateDesktopWindow(clerk,1440);await native.setZoom(2)}:undefined);
    }finally{await manager.close();if(native)await native.close();else await clerk.close()}
  });
}

test('仅有目录资格的客户管理员查看四个类型及父对象', async ({ page }) => {
  bootstrap();
  await login(page, loginName);
  const hrCatalog = '/api/v1/hr-management-catalog';
  const serviceAccess = await request(page, 'GET', hrCatalog + '/context');
  expect(serviceAccess.status).toBe(200);
  expect(serviceAccess.body).toMatchObject({ canRead: false, canMaintain: false });
  await page.getByRole('button', { name: '组织配置', exact: true }).click();
  await expect(page.locator('#navigation-section-menu').getByRole('menuitem')).toHaveText(['业务单元', '企业', '法律实体', '地点']);
  await page.keyboard.press('Escape');
  for (const kind of ['areas', 'subareas']) {
    const denied = await request(page, 'GET', `${hrCatalog}/${kind}`);
    expect(denied.status).toBe(403);
  }
  await openCatalog(page);
  const search = page.getByRole('textbox', { name: '查询对象名称' });
  for (const item of nestedTypes) {
    await search.fill(item.name);
    await search.press('Enter');
    const row = page.getByRole('grid').getByRole('link', { name: item.name, exact: true });
    const reading = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/object-catalog/' + item.key);
    await row.press('Enter');
    const response = await reading;
    expect(response.status()).toBe(200);
    const detail = await response.json();
    expect(detail.object.key).toBe(item.key);
    expect(detail).not.toHaveProperty('entryPath');
    expect(detail).not.toHaveProperty('entryUnavailable');
    await expect(page.getByRole('heading', { name: item.name, level: 1 })).toBeVisible();
    await expect(page.getByText(item.parent, { exact: true })).toBeVisible();
    await expect(page.getByRole('link', { name: '前往办理入口' })).toHaveCount(0);
    await page.getByRole('link', { name: '返回目录' }).press('Enter');
    await expect(row).toBeFocused();
    await expect(search).toHaveValue(item.name);
  }
});

for (const zoom of [1, 2]) {
  test(`319 安全管理员从菜单授予并撤回目录维护 ${zoom * 100}%`, async () => {
    requireTemporaryProfile();
    const session = await nativeZoomBrowser(true, 1440);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, 1440);
      await session.setZoom(zoom);
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual([1440 / zoom, 900 / zoom, zoom]);
      const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
      const tag = randomUUID().slice(0, 8);
      const user = 'hr-directory-' + tag;
      const role = '服务目录维护 ' + tag;
      const account = await request(page, 'POST', '/api/v1/access/commands', {
        operation: 'account.create', instanceId, requestId: randomUUID(), owner: instanceId, login: user, password: devPassword,
      });
      expect(account.status).toBe(200);

      await menu(page, '角色', 'roles');
      await click(page, '新建角色');
      await page.getByLabel('角色名称').fill(role);
      await page.getByRole('checkbox', { name: /查看 HR 服务目录$/ }).check();
      await page.getByRole('checkbox', { name: /维护 HR 服务目录$/ }).check();
      await page.getByLabel('范围策略', { exact: false }).first().selectOption({ label: '新建范围策略' });
      await page.getByLabel('业务目标').selectOption({ label: '企业 · LOCAL · 本地学习企业' });
      await page.getByLabel('字段策略', { exact: false }).first().selectOption({ label: '新建字段策略' });
      for (const group of ['可读字段', '可写字段']) {
        await page.getByRole('group', { name: group, exact: true }).getByRole('checkbox', { name: 'HR 服务目录资料', exact: true }).check();
      }
      await save(page);
      await expect(page.getByRole('heading', { name: role, exact: true })).toBeVisible();
      await menu(page, '授权', 'grants');
      await page.getByLabel('搜索登录名或显示名').fill(user);
      await click(page, '查询');
      await page.getByRole('link', {name: user, exact:true}).click();
      await click(page, '授予权限');
      await page.getByRole('combobox', {name: /^角色\s*\*?$/}).selectOption({label:role});
      await save(page);
      const grant = page.getByRole('row').filter({hasText:role}).filter({hasText:'本职'});
      await expect(grant).toContainText('生效中');
      const undo = grant.getByRole('button', { name: '撤销此份授予' });
      await undo.press('Enter');
      await click(page, '取消');
      await expect(undo).toBeFocused();
      await undo.press('Enter');
      await save(page);
      await expect(grant).toContainText('已撤销');
      const check = await request(page, 'GET', '/api/v1/access/grants?subject=' + account.body.target);
      expect(check.status).toBe(200);
      const original = check.body.grants.find((g: {state:string; source:string})=>g.state==='revoked' && g.source==='duty');
      expect(original?.id).toBeTruthy();
      console.log('319 目录维护', zoom * 100, '主体', account.body.target, '原授予', original.id);
    } finally {
      await session.close();
    }
  });
}

for (const zoom of [1, 2]) {
  test(`319 安全管理指定计划、薪标和职级的单独授撤 ${zoom * 100}%`, async () => {
    // 本例包含浏览器启动与关闭、三份授权的发放、撤销和逐份查回。
    test.setTimeout(60000);
    requireTemporaryProfile();
    const session = await nativeZoomBrowser(true, 1440);
    const page = session.page;
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, 1440);
      await session.setZoom(zoom);
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual([1440 / zoom, 900 / zoom, zoom]);
      const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
      const tag = randomUUID().slice(0, 8);
      const user = 'pay-source-' + tag;
      const account = await request(page, 'POST', '/api/v1/access/commands', {
        operation: 'account.create', instanceId, requestId: randomUUID(), owner: instanceId, login: user, password: devPassword,
      });
      expect(account.status).toBe(200);
      const day = '2028-04-01';
      const grade = await seed308(page, 'grade', undefined, { code: 'PAY-' + tag, name: '五级 ' + tag, date: day });
      const rate = await postAwardFixture(page, 'compensation/grade-rates', {
        action: 'CREATE', gradeId: grade.id, currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH',
        effectiveDate: day, changes: { form: 'RANGE', minimum:'5000', maximum:'5500', guidance:'5250' },
      });
      const plan = await postAwardFixture(page, 'compensation/plans', {
        action: 'CREATE', code:'SOURCE-' + tag.toUpperCase(), effectiveDate:day,
        changes: { name:'四月方案 ' + tag, scope:{mode:'ENTERPRISE'}, components:[{
          id:randomUUID(), code:'BASIC', name:'基本工资', nature:'BASIC', method:'GRADE_RATE',
          currency:'CNY',frequency:'MONTH',unit:'PER_MONTH',precision:2,rates:[{gradeId:grade.id,rateId:rate.objectId}],
        }]},
      });
      const roles = [
        { kind:'compplan', name:'薪酬计划', id:plan.objectId, fields:['编码','计划组成项','薪标关联','计划适用范围'] },
        { kind:'graderate', name:'职级薪标', id:rate.objectId, fields:['薪标下限','薪标上限'] },
        { kind:'grade', name:'职级', id:grade.id, fields:['名称'] },
      ];
      const issued: {kind:string; role:string; config:string; grant:string; request:string}[] = [];
      for (const item of roles) {
        const role = item.name + '查阅 ' + tag;
        await menu(page,'角色','roles');
        await click(page,'新建角色');
        await page.getByLabel('角色名称').fill(role);
        await page.getByRole('checkbox',{name:new RegExp('查看指定' + item.name + '$')}).check();
        await page.getByLabel('范围策略').first().selectOption({label:'新建范围策略'});
        await page.getByLabel('业务目标').selectOption(item.kind + '/' + item.id);
        await page.getByLabel('字段策略').first().selectOption({label:'新建字段策略'});
        for (const field of item.fields) {
          await page.getByRole('group',{name:'可读字段',exact:true}).getByRole('checkbox',{name:field,exact:true}).check();
        }
        await save(page);
        await expect(page.getByRole('heading',{name:role,exact:true})).toBeVisible();
        await menu(page,'授权','grants');
        await page.getByLabel('搜索登录名或显示名').fill(user);
        await click(page,'查询');
        await page.getByRole('link',{name:user,exact:true}).click();
        await click(page,'授予权限');
        await page.getByRole('combobox',{name:/^角色\s*\*?$/}).selectOption({label:role});
        const retirePlan = zoom === 2 && item.kind === 'graderate';
        if (zoom === 1 && item.kind === 'compplan' || retirePlan) {
          const selector = page.getByRole('combobox',{name:/^角色\s*\*?$/});
          const planLabel = '薪酬计划查阅 ' + tag;
          if (retirePlan) await selector.selectOption({label:planLabel});
          const deadline = page.getByLabel('到期，留空为长期');
          const roleId = await selector.inputValue();
          const before = await request(page, 'GET', '/api/v1/access/roles?object=' + roleId);
          expect(before.status).toBe(200);
          await deadline.fill((Number(before.body.today.slice(0,4)) + 1) + '-04-30T18:00');
          const expectedDeadline = await deadline.inputValue();
          const d = before.body.roleRecords[0];
          const changed = await request(page, 'POST', '/api/v1/access/commands', {
            instanceId, requestId: randomUUID(), operation:'role.correct', id:d.id, revision:d.number,
            version: {kind:'role',name:d.name,id:d.id,definitionId:d.definitionId,recordId:d.recordId,
              effectiveOn:d.effectiveOn,scope:d.scope,fields:d.fields,inactive:retirePlan,
              actions:retirePlan ? d.actions : [...d.actions,'compplan.history.read']},
          });
          expect(changed.status).toBe(200);
          const [stale] = await Promise.all([
            page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/access/commands'),
            save(page),
          ]);
          expect(stale.status()).toBe(409);
          await expect(page.getByText('角色配置或授权已变化，请重新选择角色并核对业务动作')).toBeVisible();
          await expect(selector).toHaveValue('');
          await expect(page.getByLabel('授予来源')).toHaveValue('duty');
          await expect(deadline).toHaveValue(expectedDeadline);
          if (retirePlan) await expect(selector.getByRole('option',{name:planLabel,exact:true})).toHaveCount(0);
          await selector.selectOption({label:role});
          if (!retirePlan) await expect(page.getByText(/查看指定薪酬计划历史/)).toBeVisible();
        }
        const chosen = await page.getByRole('combobox',{name:/^角色\s*\*?$/}).inputValue();
        const [applied] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/access/commands'),
          save(page),
        ]);
        expect(applied.status()).toBe(200);
        const form = applied.request().postDataJSON();
        const receipt = await applied.json();
        expect(form).toMatchObject({operation:'grant.issue',role:chosen,configId:expect.any(String)});
        expect(receipt).toMatchObject({operation:'grant.issue',requestId:form.requestId,target:expect.any(String)});
        issued.push({kind:item.kind,role:chosen,config:form.configId,grant:receipt.target,request:receipt.requestId});
        await expect(page.getByRole('row').filter({hasText:role}).filter({hasText:'本职'})).toContainText('生效中');
      }
      for (const item of roles) {
        const row = page.getByRole('row').filter({hasText:item.name + '查阅 ' + tag}).filter({hasText:'本职'});
        await row.getByRole('button',{name:'撤销此份授予'}).press('Enter');
        await save(page);
        await expect(row).toContainText('已撤销');
      }
      const original = await request(page,'GET','/api/v1/access/grants?subject=' + account.body.target);
      expect(original.body.grants.filter((g:{state:string}) => g.state === 'revoked')).toHaveLength(3);
      for (const saved of issued) {
        const prior = await request(page,'GET','/api/v1/access/submissions/' + saved.request);
        expect(prior.status).toBe(200);
        expect(prior.body.target).toBe(saved.grant);
        const byId = await request(page,'GET','/api/v1/access/grants?subject=' + account.body.target + '&record=' + saved.grant);
        expect(byId.status).toBe(200);
        const grant = byId.body.grants.find((g:{id:string}) => g.id === saved.grant);
        expect(grant).toMatchObject({role:saved.config,configId:saved.config,state:'revoked',revision:2,source:'duty'});
        const d = byId.body.roleRecords.find((r:{id:string}) => r.id === saved.config);
        expect(d).toMatchObject({definitionId:saved.role,actions:expect.arrayContaining([saved.kind + '.read'])});
        if (zoom === 1 && saved.kind === 'compplan') {
          expect(saved.config).not.toBe(saved.role);
          expect(d.actions).toContain('compplan.history.read');
        }
        console.log('319 撤回读回',zoom * 100,saved.kind,'原角色',saved.role,'配置',saved.config,'授予',saved.grant,'授予请求',saved.request,'修订',grant.revision);
      }
    } finally {
      await session.close();
    }
  });
}

for (const scale of [1, 2]) {
  for (const [title, action, additional, proposal] of [
    ['首次办理按职务直接首聘授权', /按职务直接首聘$/, false, false],
    ['按职务兼岗授权 办理', /按职务新增兼岗$/, true, false],
    ['按职务兼岗授权 拟任读', /查看兼岗拟任目标$/, true, true],
  ] as const) test('520 ' + title + ' ' + (scale === 2 ? '原生 200%' : '1440×900'), async () => {
    test.setTimeout(150000);
    requireTemporaryProfile();
    const width = scale === 2 ? 1280 : 1440;
    const session = await nativeZoomBrowser(true, width);
    const page = session.page;
    page.setDefaultTimeout(12000);
    try {
      await login(page, 'admin');
      await calibrateDesktopWindow(page, width);
      await session.setZoom(scale);
      const pixels = [width / scale, 900 / scale, scale];
      await expect.poll(() => page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(pixels);
      const tag = randomUUID().slice(0, 8);
      const name = '首聘同名' + tag;
      const sample = await hireSeed(page, true, '2026-01-01', { name });
      const other = await request(page, 'POST', '/api/v1/persons', { submissionId: randomUUID(), name });
      expect(other.status).toBe(200);
      const user = 'hire-' + tag;
      const account = await createSecurityAccount(page, user);
      const role = title + ' ' + tag;
      const scope = additional ? '按职务兼岗' : '按职务直接首聘';
      const department = additional ? '兼岗授权部门' : '首聘部门';
      await menu(page, '角色', 'roles');
      await click(page, '新建角色');
      await page.getByLabel('角色名称').fill(role);
      await page.getByRole('checkbox', {name: action}).check();
      await page.getByLabel('范围策略').first().selectOption({label:'新建范围策略'});
      const target = page.getByLabel('业务目标');
      await target.selectOption({label:'指定人员'});
      await expect(page.getByLabel('范围内人员')).toBeVisible();
      await target.selectOption({label:'国家/地区目录'});
      await expect(page.getByLabel('范围内人员')).toHaveCount(0);
      await target.selectOption({label:scope});
      const search = page.getByLabel('姓名或人员编号', {exact:true});
      await search.fill(name);
      await search.press('Tab');
      const selected = page.getByRole('combobox', {name:additional ? /^兼岗人员/ : /^首聘人员/});
      await expect(selected).toBeFocused();
      const matches = selected.getByRole('option').filter({hasText:name});
      await expect(matches).toHaveCount(2);
      const labels = await matches.allTextContents();
      expect(new Set(labels).size).toBe(2);
      await selected.selectOption(sample.id);
      await page.getByRole('combobox', {name:/^用人单位/}).selectOption(sample.employerId);
      await page.getByLabel(department).selectOption(sample.departmentId);
      await target.selectOption({label:additional ? '按职务直接首聘' : '指定人员'});
      await target.selectOption({label:scope});
      await expect(selected).toHaveValue('');
      await expect(page.getByLabel(department)).toHaveValue('');
      await expect(page.getByRole('combobox', {name:/^用人单位/})).toHaveValue('');
      await search.fill(name);
      await selected.selectOption(sample.id);
      await page.getByRole('combobox', {name:/^用人单位/}).selectOption(sample.employerId);
      await page.getByLabel(department).selectOption(sample.departmentId);
      await page.getByLabel('字段策略').first().selectOption({label:'新建字段策略'});
      const read = page.getByRole('group', {name:'可读字段', exact:true});
      for (const label of (additional && !proposal ? ['任职安排','任职依据','部门','职务'] : ['任职安排','任职依据'])) await read.getByRole('checkbox',{name:label,exact:true}).check();
      await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      await save(page);
      await expect(page.getByRole('heading', {name:role,exact:true})).toBeVisible();
      for (const value of [name,sample.department,sample.employer]) await expect(page.locator('body')).toContainText(value);
      const row = (await openSecurityGrants(page, user, true))(role);
      await click(page,'授予权限');
      const origin = page.getByRole('combobox', {name:/^授予来源/});
      await origin.selectOption('proxy');
      await page.getByRole('combobox', {name:/^角色\s*\*?$/}).selectOption({label:role});
      await expect(origin.getByRole('option', {name:/代理/})).toHaveCount(additional ? 0 : 1);
      if (!additional) await origin.selectOption('duty');
      await expect(origin).toHaveValue('duty');
      await save(page);
      await expect(row).toContainText('生效中');
      const undo = row.getByRole('button',{name:'撤销此份授予'});
      await undo.press('Enter');
      await click(page,'取消');
      await expect(undo).toBeFocused();
      await undo.press('Enter');
      await save(page);
      await expect(row).toContainText('已撤销');
      const stored = await request(page,'GET','/api/v1/access/grants?subject='+account);
      expect(stored.body.grants).toMatchObject([{state:'revoked',source:'duty'}]);
      console.log('520',title,stored.body.grants[0].id,sample.id,sample.employerId,sample.departmentId,pixels);
    } finally {
      await session.close();
    }
  });
}
