import { writeFileSync } from 'node:fs';
import { randomUUID } from 'node:crypto';
import { test, expect, type Page } from './fixtures';
import { namedMenu308 } from './staffing308-support';
import { deskRow, twoPosts } from './payroll225-support';
import { postAwardFixture, grantPay } from './compensation214-support';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

export async function publishPayrollGroupRole(page: Page, role: string, actions: string[]) {
  await namedMenu308(page, '角色', '安全管理', '/settings/security/roles');
  await page.getByRole('button', { name: '新建角色', exact: true }).click();
  await page.getByLabel('角色名称').fill(role);
  for (const action of actions)
    await page.getByRole('checkbox', { name: new RegExp(action + '$') }).check();
  await page
    .getByLabel('范围策略', { exact: false })
    .first()
    .selectOption({ label: '新建范围策略' });
  await page.getByLabel('业务目标').selectOption({ label: '按计薪归属' });
  await page
    .getByLabel('字段策略', { exact: false })
    .first()
    .selectOption({ label: '新建字段策略' });
  await page
    .getByRole('group', { name: '可读字段', exact: true })
    .getByRole('checkbox', { name: '工资金额', exact: true })
    .check();
  const published = page.waitForResponse(
    (r) => r.url().endsWith('/access/commands') && r.request().method() === 'POST',
  );
  await page.locator('button[form=security-command-form]').click();
  const response = await published;
  expect(response.status(), await response.text()).toBe(200);
  const roleId = (await response.json()).target as string;
  await expect(page.getByRole('heading', { name: role, exact: true })).toBeVisible();
  return roleId;
}

export async function grantPayrollGroup(page: Page, login: string, role: string,
  group: { employerName: string; definitionName: string; code: string }) {
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  await namedMenu308(page, '授权', '安全管理', '/settings/security/grants');
  await page.getByLabel('搜索登录名或显示名').fill(login);
  await button('查询').click();
  await page.getByRole('link', { name: login, exact: true }).click();
  await button('授予权限').click();
  await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: role });
  for (const [label, value] of [['薪资责任主体', group.employerName], ['工资定义', group.definitionName], ['薪资组', group.code]]) {
    await button('选择' + label).click();
    const dialog = page.getByRole('dialog', { name: '选择' + label, exact: true });
    await dialog.getByLabel('名称或编码').fill(value);
    await dialog.getByRole(label === '薪资组' ? 'checkbox' : 'radio', { name: new RegExp(value) }).check();
    await dialog.getByRole('button', { name: '应用选择' }).click();
  }
  const saved = page.waitForResponse(r => r.url().endsWith('/access/commands') && r.request().method() === 'POST');
  await page.locator('button[form=security-command-form]').press('Enter');
  const response = await saved;
  expect(response.status(), await response.text()).toBe(200);
  return (await response.json()).target as string;
}

export async function payrollAttributionWorkflow(initial: Page, zoomed: boolean) {
  const zoom = zoomed ? await nativeZoomBrowser(true, 1440) : undefined;
  const page = zoom?.page ?? initial;
  const btn = (name: string) => page.getByRole('button', { name, exact: true });
  const tag = randomUUID().slice(0, 6);
  const login = '036-wang-' + tag,
    name = '036 许澄 ' + tag;
  try {
    await signIn(page);
    if (zoom) {
      await calibrateDesktopWindow(page, 1440);
      await zoom.setZoom(2);
    } else await page.setViewportSize({ width: 1440, height: 900 });
    const sample = await twoPosts(page, { name });
    const session = (await request(page, 'GET', '/api/v1/session')).body;
    const command = async (operation: string, body: object) =>
      postAwardFixture(page, 'access/commands', {
        instanceId: session.instanceId,
        requestId: randomUUID(),
        operation,
        ...body,
      });
    const subject = (
      await command('account.create', {
        login,
        owner: session.instanceId,
        displayName: '036 小王',
        password: 'admin1234567',
      })
    ).target;
    const managerLogin = '036-manager-' + tag;
    await command('account.create', {
      login: managerLogin,
      owner: session.instanceId,
      displayName: '036 委派管理员',
      password: 'admin1234567',
    });
    const definition = await postAwardFixture(page, 'payroll/definitions', {
      code: 'D' + tag, name: '本期月薪 ' + tag, frequency: 'MONTH', currency: 'CNY', runType: 'REGULAR', from: '1900-01-01',
    });
    const groups = [];
    const revisions = new Map<string, string>();
    for (let i = 0; i < 21; i++) {
      const code = 'PG' + tag + String(i).padStart(2, '0');
      const group = await postAwardFixture(page, 'payroll/groups', {
        code,
        name: '月薪 ' + code,
        definitionId: definition.id,
        from: '2026-11-01',
        employerId: sample.employerId,
        basis: i === 20 ? 'WEEKDAYS' : 'CALENDAR',
        payDay: i === 20 ? 15 : 10,
      });
      groups.push(group);
    }
    for (const [group, id, from] of [
      [groups[0], sample.assignment, '2027-04-01'],
      [groups[20], sample.side, '2027-04-21'],
    ] as const) {
      const member = await postAwardFixture(page, 'payroll/assignments/' + id + '/membership', {
        from,
        basis: '聘用通知',
        shares: [{ groupId: group.id, percent: '100' }],
      });
      await postAwardFixture(page, 'payroll/member-calendars', {
        groupId: group.id,
        month: '2027-04',
        payDate: '',
      });
      revisions.set(id, member.revision);
      grantPay(session.instanceId, subject, id, ['read', 'history']);
    }
    const db = database();
    db(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES('${session.instanceId}','${subject}','read','${sample.id}',ARRAY['arrangement','basis']);
 INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields) VALUES('${session.instanceId}','${subject}',gen_random_uuid(),'read','directory',ARRAY['${sample.id}'::uuid],ARRAY['name','number']);
 INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant WHERE principal_id='${session.subjectId}' AND action IN ('legalentity.read','legalpurpose.check')`);
    const role = '036 工资核算员 ' + tag;
    const roleId = await publishPayrollGroupRole(page, role, ['查看工资试算', '办理工资试算']);
    await namedMenu308(page, '授权', '安全管理', '/settings/security/grants');
    await page.getByLabel('搜索登录名或显示名').fill(login);
    await btn('查询').click();
    await page.getByRole('link', { name: new RegExp(login) }).click();
    await btn('授予权限').click();
    await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: role });
    const open = async (label: string) => {
      await btn('选择' + label).click();
      return page.getByRole('dialog', { name: '选择' + label, exact: true });
    };
    for (const [label, text] of [
      ['薪资责任主体', sample.employer],
      ['工资定义', groups[0].definitionName],
    ]) {
      const dlg = await open(label);
      await dlg.getByRole('radio', { name: new RegExp(text) }).check();
      await dlg.getByRole('button', { name: '应用选择' }).click();
    }
    const selectGroups = async (cancel: boolean) => {
      const dlg = await open('薪资组');
      await dlg.getByLabel('名称或编码').fill('PG' + tag);
      await expect(dlg.getByText(/21 项$/)).toBeVisible();
      await dlg.getByRole('checkbox', { name: new RegExp(groups[0].code) }).check();
      await dlg.getByRole('button', { name: '下一页' }).click();
      await dlg.getByRole('checkbox', { name: new RegExp(groups[20].code) }).check();
      await expect(dlg.getByText('已选 2 项')).toBeVisible();
      if (cancel) {
        await page.keyboard.press('Escape');
        await expect(btn('选择薪资组')).toBeFocused();
        return;
      }
      // Retain only the primary group for the limited payroll session.
      await dlg.getByRole('checkbox', { name: new RegExp(groups[20].code) }).uncheck();
      await dlg.getByRole('button', { name: '应用选择' }).click();
    };
    await selectGroups(true);
    expect(
      db(
        `select count(*) from access.grant_assignment where principal_id='${subject}' and purpose='payroll'`,
      ),
    ).toBe('0');
    await selectGroups(false);
    const nextDefinition = await postAwardFixture(page, 'payroll/definitions', {
      ...definition, expectedVersion: definition.revision, name: '新版月薪 ' + tag, from: '2099-01-01',
    });
    const start = page.getByLabel('开始，留空即生效', { exact: false });
    const warning = page.getByText(/在所选起授日或当前委派内已不可用/);
    for (const [date, name] of [['2099-03-01T09:00', nextDefinition.name], ['', definition.name]]) {
      await start.fill(date);
      await expect(warning).toBeVisible();
      const picker = await open('工资定义');
      const version = picker.getByRole('radio', { name: new RegExp(name) });
      await expect(version).not.toBeChecked();
      await version.check();
      await picker.getByRole('button', { name: '应用选择' }).click();
      await expect(warning).toHaveCount(0);
      await expect(page.getByText(groups[0].code + ' · ' + groups[0].name, { exact: true })).toBeVisible();
    }
    await page.locator('button[form=security-command-form]').click();
    const row = page.locator('.access-grant').filter({ hasText: role });
    await expect(row).toContainText('生效中');
    await row.getByRole('link').first().click();
    await expect(
      page.getByText(groups[0].code + ' · ' + groups[0].name, { exact: true }),
    ).toBeVisible();
    await page.screenshot({
      path: test.info().outputPath('036-grant.png'),
      mask: [page.locator('.app-account-name')],
    });
    const enterAccount = async (actor: Page, account: string) => {
      await namedMenu308(actor, '授权', '安全管理', '/settings/security/grants');
      await actor.getByLabel('搜索登录名或显示名').fill(account);
      await actor.getByRole('button', { name: '查询', exact: true }).click();
      await actor.getByRole('link', { name: account, exact: true }).click();
    };
    const chooseScope = async (codes: string[]) => {
      for (const [label, text] of [
        ['薪资责任主体', sample.employer],
        ['工资定义', groups[0].definitionName],
      ]) {
        const dlg = await open(label);
        await dlg.getByRole('radio', { name: new RegExp(text) }).check();
        await dlg.getByRole('button', { name: '应用选择' }).click();
      }
      const dlg = await open('薪资组');
      for (const code of codes) {
        await dlg.getByLabel('名称或编码').fill(code);
        await dlg.getByRole('checkbox', { name: new RegExp(code) }).check();
      }
      await dlg.getByRole('button', { name: '应用选择' }).click();
    };
    const saveScope = async () => {
      const receipt = page.waitForResponse(
        (r) => r.url().endsWith('/access/commands') && r.request().method() === 'POST',
      );
      await page.locator('button[form=security-command-form]').press('Enter');
      const result = await receipt;
      expect(result.status(), await result.text()).toBe(200);
      return (await result.json()).target as string;
    };
    const publisherLogin = '117-publish-' + tag;
    const publisher = (await command('account.create', {
      login: publisherLogin, owner: session.instanceId, displayName: '117 发布员', password: 'admin1234567',
    })).target;
    const dutyGrants = [];
    for (const duty of [
      { name: '117 封存员 ' + tag, label: '正式封存及确认更正', action: 'payroll.seal', login, subject, groups: [groups[0]] },
      { name: '117 发布员 ' + tag, label: '发布工资单', action: 'payroll.publish', login: publisherLogin, subject: publisher, groups: [groups[0], groups[20]] },
    ]) {
      await publishPayrollGroupRole(page, duty.name, [duty.label]);
      await enterAccount(page, duty.login);
      await btn('授予权限').click();
      await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption({ label: duty.name });
      await chooseScope(duty.groups.map(g => g.code));
      const grant = await saveScope();
      const row = page.locator('.access-grant').filter({ hasText: duty.name });
      await expect(row).toContainText('生效中');
      await row.getByRole('link').first().press('Enter');
      const groupField = page.locator('.object-detail-field')
        .filter({ has: page.getByText('薪资组', { exact: true }) }).locator('.object-field-value');
      const expectedGroups = duty.groups.map(g => g.code + ' · ' + g.name).sort();
      await expect.poll(async () => (await groupField.innerText()).split('、').sort()).toEqual(expectedGroups);
      const issued = JSON.parse(db(`select json_build_object('action',action,'kind',scope_kind,'read',read_fields,'write',write_fields,'binding',attribution)
        from access.read_subject_grants('${session.instanceId}','${duty.subject}') where grant_id='${grant}'`));
      expect(issued).toMatchObject({ action: duty.action, kind: 'payroll_attribution', read: ['amount'], write: [],
        binding: { payer: { id: sample.employerId }, definition: { id: definition.id } } });
      expect(issued.binding.groups.map((g: { id: string }) => g.id).sort()).toEqual(duty.groups.map(g => g.id).sort());
      dutyGrants.push({ grant, recipient: duty.subject, ...issued });
    }
    const dutyEvidence = test.info().outputPath('117-安全管理授予.json');
    writeFileSync(dutyEvidence, JSON.stringify(dutyGrants, null, 2));
    await test.info().attach('117-安全管理授予', { path: dutyEvidence, contentType: 'application/json' });
    await enterAccount(page, managerLogin);
    await page.getByRole('tab', { name: '管理职责' }).click();
    await btn('委派管理职责').click();
    await page.getByLabel('获管账号归属').selectOption(session.instanceId);
    await page.getByRole('checkbox', { name: '业务授权', exact: true }).check();
    await page.getByLabel('可委派业务的角色上限').selectOption(roleId);
    await page.getByLabel('代理期限上限', { exact: false }).fill('2');
    await chooseScope([groups[1].code, groups[20].code]);
    await saveScope();
    const switchUser = async (account: string) => {
      await btn('退出').click();
      await expect(page.getByLabel('登录名')).toBeVisible();
      await signIn(page, account);
    };
    await switchUser(login);
    await deskRow(page, name, sample.assignment);
    const sources = page.locator('details').filter({has:page.getByText('本期工资来源', {exact:true})});
    await sources.locator('summary').press('Enter');
    const original = sources.getByRole('link', {name:'查看核定原件'});
    await original.press('Enter');
    await expect(page.getByRole('heading', {name:'首次定薪原件'})).toBeVisible();
    const memberPath = '/api/v1/payroll/assignments/' + sample.assignment;
    const [sourcesRead] = await Promise.all([
      page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === memberPath),
      btn('返回工资工作台').press('Enter'),
    ]);
    expect(sourcesRead.status()).toBe(200);
    await expect(original).toBeFocused();
    const done = page.waitForResponse(
      (r) => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/trials'),
    );
    await btn('执行试算').press('Enter');
    const res = await done;
    expect(res.status(), await res.text()).toBe(200);
    await expect(page.getByText('8,000.00 元', { exact: true }).first()).toBeVisible();
    await expect(page.getByText('8,800.00 元', { exact: true })).toHaveCount(0);
    await page.screenshot({
      path: test.info().outputPath('036-payroll.png'),
      mask: [page.locator('.app-account-name')],
    });
    const adminContext = await initial
      .context()
      .browser()!
      .newContext({ baseURL: new URL(page.url()).origin });
    try {
      const admin = await adminContext.newPage();
      await signIn(admin);
      await switchUser(managerLogin);
      await enterAccount(page, login);
      await btn('授予权限').click();
      await page.getByRole('combobox', { name: /^角色\s*\*?$/ }).selectOption(roleId);
      await page.getByLabel('授予来源').selectOption('proxy');
      await page
        .getByLabel('代理到期')
        .fill(new Date(Date.now() + 9 * 3600e3).toISOString().slice(0, 16));
      await chooseScope([groups[1].code, groups[20].code]);
      const proxyGrant = await saveScope();
      await expect(page.locator('#row-' + proxyGrant)).toContainText('限期代理');
      await switchUser(login);
      await postAwardFixture(admin, 'payroll/member-calendars', {
        groupId: groups[1].id,
        month: '2027-04',
        payDate: '',
      });
      const membership = async (
        id: string,
        day: string,
        shares: { groupId: string; percent: string }[],
      ) => {
        const result = await postAwardFixture(admin, 'payroll/assignments/' + id + '/membership', {
          from: day,
          expectedVersion: revisions.get(id),
          basis: '036 聘任通知',
          shares,
        });
        revisions.set(id, result.revision);
      };
      const runSide = async (label: string, amount: string, combined: string) => {
        await deskRow(page, name, sample.side);
        const result = page.waitForResponse(
          (r) => r.url().endsWith('/trials') && r.request().method() === 'POST',
        );
        await btn('执行试算').press('Enter');
        const trial = await result;
        expect(trial.status(), await trial.text()).toBe(200);
        const period = new URL(page.url()).searchParams.get('period');
        const state = await request(page, 'GET', '/api/v1/payroll/workbench?period=' + period);
        const rows = state.body.terms.filter((t: { personId: string }) => t.personId === sample.id);
        const evidence = test.info().outputPath(label + '.json');
        writeFileSync(evidence, JSON.stringify({ rows, original: await trial.json() }, null, 2));
        await test.info().attach(label, { contentType: 'application/json', path: evidence });
        expect(rows.map((r: { combinedGross: string }) => r.combinedGross)).toEqual([
          combined,
          combined,
        ]);
        await expect(page.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
        await expect(
          page.getByText(
            Number(combined).toLocaleString('en-US', { minimumFractionDigits: 2 }) + ' 元',
            { exact: true },
          ),
        ).toBeVisible();
        return (await trial.json()).id as string;
      };
      await runSide('工作日', '800.00', '8800.00');
      await membership(sample.side, '2027-04-21', [{ groupId: groups[1].id, percent: '100' }]);
      await runSide('自然日', '733.33', '8733.33');
      await membership(sample.side, '2027-04-21', [{ groupId: groups[20].id, percent: '100' }]);
      const historical = await runSide('恢复工作日', '800.00', '8800.00');
      const batchCount = () =>
        db(
          `select (select count(*) from payroll.trial)::text||'/'||(select count(*) from payroll.trial_batch)::text`,
        );
      await enterAccount(admin, login);
      await admin.locator('#revoke-' + proxyGrant).click();
      const previous = batchCount();
      await page.route(
        '**/api/v1/payroll/trial-batches',
        async (route) => {
          // The clerk has already sent the displayed form when the other session revokes its grant.
          const receipt = admin.waitForResponse(
            (r) => r.url().endsWith('/access/commands') && r.request().method() === 'POST',
          );
          await admin.locator('button[form=security-command-form]').press('Enter');
          expect((await receipt).status()).toBe(200);
          await route.continue();
        },
        { times: 1 },
      );
      const denied = page.waitForResponse(
        (r) => r.url().endsWith('/trial-batches') && r.request().method() === 'POST',
      );
      await btn('试算本期各岗').press('Enter');
      expect((await denied).status()).toBe(403);
      expect(batchCount()).toBe(previous);
      await deskRow(page, name, sample.assignment);
      await expect(page.getByText('8,800.00 元', { exact: true })).toHaveCount(0);
      await membership(sample.assignment, '2027-05-01', [
        { groupId: groups[20].id, percent: '100' },
      ]);
      await membership(sample.assignment, '2027-06-01', [
        { groupId: groups[0].id, percent: '60' },
        { groupId: groups[20].id, percent: '40' },
      ]);
      await btn('返回工资工作台').click();
      for (const month of ['2027-05', '2027-06']) {
        for (const group of [groups[0], groups[20]])
          await postAwardFixture(admin, 'payroll/member-calendars', {
            groupId: group.id,
            month,
            payDate: '',
          });
        await page.getByRole('combobox', { name: '工资期', exact: true }).click();
        await page.getByRole('option', { name: month, exact: true }).click();
        const search = page.getByLabel('姓名或人员编号');
        await search.fill(name);
        await search.press('Enter');
        await expect(page.getByText('8,000.00 元', { exact: true })).toHaveCount(0);
        await expect(
          page.locator('a[data-object-link][href*="' + sample.assignment + '"]'),
        ).toHaveCount(0);
      }
      await membership(sample.side, '2027-04-21', [{ groupId: groups[1].id, percent: '100' }]);
      await postAwardFixture(admin, 'access/commands', {
        instanceId: session.instanceId,
        requestId: randomUUID(),
        operation: 'grant.issue',
        role: roleId,
        configId: roleId,
        source: 'duty',
        subject,
        attribution: {
          payer: { id: sample.employerId },
          definition: { id: groups[0].definitionId },
          groups: [{ id: groups[20].id }],
        },
      });
      await deskRow(page, name, sample.side);
      await expect(btn('执行试算')).toHaveCount(0);
      await page.locator('.payroll-trials a[href*="' + historical + '"]').click();
      const cancel = page.waitForResponse(
        (r) => r.url().endsWith('/' + historical + '/cancel') && r.request().method() === 'POST',
      );
      await btn('取消试算').press('Enter');
      expect((await cancel).status()).toBe(200);
      await expect(btn('取消试算')).toHaveCount(0);
    } finally {
      await adminContext.close();
    }
  } finally {
    await zoom?.close();
  }
}
