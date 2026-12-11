import { randomUUID } from 'node:crypto';
import { test, expect, type Page } from '@playwright/test';
import { apiBU, apiDepartment, request } from './dated-object-support';
import { namedMenu308, seed308 } from './staffing308-support';
import { postAwardFixture } from './compensation214-support';
import { database } from './community-list-support.mjs';
import {
  nativeZoomBrowser,
  calibrateDesktopWindow,
  captureDesktopWindow,
} from './native-zoom-support';

const button = (p: Page, name: string) =>
  p.getByRole('button', { name, exact: true });
async function prepare(page: Page) {
  const tag = randomUUID().slice(0, 6),
    code = 'S' + tag.toUpperCase(),
    login = 'multi-' + tag;
  const bu = await apiBU(page, '运营 ' + tag),
    other = await apiBU(page, '研发 ' + tag);
  const roots: string[] = [];
  for (let i = 0; i < 240; i++) {
    const unit = i < 120 ? 0 : 1,
      root = i % 120 === 0;
    const d = await apiDepartment(page, unit ? other.id : bu.id, {
      name: root ? '事业部 ' + tag : '服务组 ' + (i % 120),
      code: code + 'D' + String(i + 1).padStart(3, '0'),
      parent: root ? undefined : roots[unit],
    });
    if (root) roots.push(d.id);
  }
  const grade = await seed308(page, 'grade', undefined, {
    code: code + 'P5',
    name: '实际 P5 ' + tag,
  });
  const rate = await postAwardFixture(page, 'compensation/grade-rates', {
    action: 'CREATE',
    gradeId: grade.id,
    currency: 'CNY',
    frequency: 'MONTH',
    unit: 'PER_MONTH',
    effectiveDate: '2026-01-01',
    changes: {
      form: 'RANGE',
      minimum: '7000',
      maximum: '12000',
      guidance: '9000',
    },
  });
  for (let i = 1; i <= 60; i++) {
    const plan = code + 'P' + String(i).padStart(2, '0');
    await postAwardFixture(page, 'compensation/plans', {
      code: plan,
      action: 'CREATE',
      effectiveDate: '2026-01-01',
      changes: {
        name: '月薪 ' + plan,
        scope: { mode: 'ENTERPRISE' },
        components: [
          {
            id: randomUUID(),
            code: 'BASIC',
            name: '基本工资',
            nature: 'BASIC',
            method: 'GRADE_RATE',
            currency: 'CNY',
            frequency: 'MONTH',
            unit: 'PER_MONTH',
            precision: 2,
            rates: [{ gradeId: grade.id, rateId: rate.objectId }],
          },
        ],
      },
    });
  }
  const session = (await request(page, 'GET', '/api/v1/session')).body;
  const catalog = (await request(page, 'GET', '/api/v1/access/roles')).body;
  const command = async (operation: string, rest: object) => {
    const r = await request(page, 'POST', '/api/v1/access/commands', {
      instanceId: session.instanceId,
      requestId: randomUUID(),
      operation,
      ...rest,
    });
    expect(r.status, r.body.message).toBe(200);
    return r.body.target as string;
  };
  const role = await command('role.add', {
    version: {
      kind: 'role',
      name: '基本工资经办员 · 调薪 ' + tag,
      actions: ['basepay.adjust', 'basepay.use'],
      effectiveOn: '1900-01-01',
    },
    newScope: {
      kind: 'scope',
      name: '负责的任职',
      targetKind: 'enterprise',
      targetId: catalog.targets.find(
        (r: { kind: string }) => r.kind === 'enterprise',
      ).id,
    },
    newFields: {
      kind: 'fields',
      name: '调薪办理字段',
      readFields: ['amount'],
      writeFields: [
        'amount',
        'planId',
        'componentId',
        'effectiveDate',
        'reason',
      ],
    },
  });
  const subject = await command('account.create', {
    login,
    displayName: '小王 ' + tag,
    owner: bu.id,
    password: 'admin1234567',
  });
  return { code, tag, login, subject, role, bu: bu.name, grade: grade.code };
}

export async function verifyPayScopePicker(
  page: Page,
  login: (p: Page, user: string) => Promise<void>,
) {
  page.setDefaultTimeout(15000);
  const v = await prepare(page),
    sql = database();
  const counts = () =>
    sql(
      `SELECT (SELECT count(*) FROM access.grant_assignment WHERE principal_id='${v.subject}'),(SELECT count(*) FROM access.grant_revision JOIN access.grant_assignment USING(instance_id,grant_id) WHERE principal_id='${v.subject}'),(SELECT count(*) FROM access.management_receipt WHERE subject_id='${v.subject}' AND operation LIKE 'grant.%')`,
    );
  const enter = async (p: Page) => {
    await namedMenu308(p, '授权', '安全管理', '/settings/security/grants');
    await p.getByLabel('搜索登录名或显示名').fill(v.login);
    await button(p, '查询').click();
    await p.getByRole('link', { name: new RegExp(v.login) }).click();
  };
  const begin = async (p: Page) => {
    await button(p, '授予权限').click();
    await p
      .getByRole('combobox', { name: '角色', exact: true })
      .selectOption(v.role);
    await expect(p.locator('.pay-scope-line')).toHaveCount(3);
  };
  async function open(p: Page, dimension: string) {
    await button(p, '选择' + dimension).click();
    const dialog = p.getByRole('dialog');
    await expect(
      dialog.getByRole('tab', { name: '可选' + dimension }),
    ).toHaveAttribute('aria-selected', 'true');
    return dialog;
  }
  await enter(page);
  await begin(page);
  let d = await open(page, '部门');
  await d.getByLabel('名称、编码或组织路径').fill(v.code + 'D');
  await expect(
    d.getByRole('button', { name: '选中本次筛选结果（240 项）' }),
  ).toBeEnabled();
  await page.screenshot({ path: test.info().outputPath('available-desktop.png') });
  await d.getByLabel('名称、编码或组织路径').fill('事业部 ' + v.tag);
  // A full path also matches every child. Select the two homonymous roots by stable code.
  const rootPath = async (code: string) => {
    await d.getByLabel('名称、编码或组织路径').fill(v.code + code);
    await expect(d.locator('.scope-values li')).toHaveCount(1);
    await expect(d.locator('.scope-values strong')).toHaveText(
      '事业部 ' + v.tag,
    );
    return d.locator('.scope-path').innerText();
  };
  expect(await rootPath('D001')).not.toBe(await rootPath('D121'));
  await d.getByLabel('名称、编码或组织路径').fill(v.code + 'D');
  await expect(
    d.getByRole('button', { name: '选中本次筛选结果（240 项）' }),
  ).toBeEnabled();
  await d.getByRole('button', { name: '选中本页（20 项）' }).click();
  await d.getByLabel(v.code + 'D001 下级范围').selectOption('tree');
  await d.getByRole('button', { name: '下一页' }).click();
  for (let i = 21; i <= 36; i++) {
    await d
      .getByRole('checkbox', {
        name: new RegExp(v.code + 'D' + String(i).padStart(3, '0') + '$'),
      })
      .check();
  }
  await d.getByRole('tab', { name: '已选部门（36）' }).click();
  await d.getByLabel('名称、编码或组织路径').fill(v.code + 'D001');
  await expect(d.getByLabel(v.code + 'D001 下级范围')).toHaveValue('tree');
  const selectedImage = test.info().outputPath('selected-desktop.png');
  await page.screenshot({ path: selectedImage });
  await test
    .info()
    .attach('031-selected-desktop', {
      path: selectedImage,
      contentType: 'image/png',
    });
  await d.getByRole('button', { name: '应用选择' }).click();
  d = await open(page, '准用计划');
  await d.getByLabel('名称或编码').fill(v.code + 'P');
  await expect(
    d.getByRole('button', { name: '选中本次筛选结果（60 项）' }),
  ).toBeEnabled();
  for (let i = 1; i <= 12; i++)
    await d
      .getByRole('checkbox', {
        name: new RegExp(v.code + 'P' + String(i).padStart(2, '0') + '$'),
      })
      .check();
  await d.getByRole('button', { name: '应用选择' }).click();
  d = await open(page, '实际职级');
  await d.getByRole('checkbox', { name: new RegExp(v.grade + '$') }).check();
  await d.getByRole('button', { name: '应用选择' }).click();
  await expect(page.locator('.pay-scope-line').first()).toContainText('36 项');
  d = await open(page, '部门');
  await d.getByRole('tab', { name: '已选部门（36）' }).click();
  await d.getByRole('checkbox', { name: new RegExp(v.code + 'D001$') }).click();
  await expect(d.getByRole('tab', { name: '已选部门（35）' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(button(page, '选择部门')).toBeFocused();
  await expect(page.locator('.pay-scope-line').first()).toContainText('36 项');
  expect(counts()).toBe('0|0|0');
  await page.locator('button[form=security-command-form]').click();
  await expect.poll(counts).toBe('1|1|1');
  const grant = sql(
    `SELECT grant_id FROM access.grant_assignment WHERE principal_id='${v.subject}'`,
  );
  await page.locator('#detail-' + grant).click();
  await page.getByLabel('按名称或编码查找范围').fill(v.code + 'D001');
  await expect(page.locator('.pay-scope-detail')).toContainText('含下级');
  await button(page, '返回业务授予').click();
  await expect(page.locator('#detail-' + grant)).toBeFocused();

  const zoom = await nativeZoomBrowser(true, 1440);
  try {
    const p = zoom.page;
    p.setDefaultTimeout(15000);
    await login(p, 'admin');
    await calibrateDesktopWindow(p, 1440);
    await zoom.setZoom(2);
    await enter(p);
    await begin(p);
    d = await open(p, '部门');
    await d.getByRole('button', { name: v.bu, exact: true }).click();
    await d.getByLabel('名称、编码或组织路径').fill(v.code);
    await d.getByRole('button', { name: '选中本次筛选结果（120 项）' }).click();
    await d.getByLabel(v.code + 'D001 下级范围').selectOption('tree');
    await d.getByRole('button', { name: '应用选择' }).click();
    await expect(p.locator('.pay-scope-line').first()).toContainText('120 项');
    d = await open(p, '准用计划');
    await d.getByLabel('名称或编码').fill(v.code);
    await d.getByRole('button', { name: '选中本次筛选结果（60 项）' }).click();
    await expect(d.getByLabel('计划范围')).toHaveValue('list');
    await d.getByRole('button', { name: '应用选择' }).click();
    d = await open(p, '实际职级');
    await d.getByRole('checkbox', { name: new RegExp(v.grade + '$') }).check();
    await d.getByRole('button', { name: '取消', exact: true }).click();
    await expect(p.locator('.pay-scope-line').nth(1)).toContainText(
      '不限实际职级',
    );
    expect(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth + 1,
      ),
    ).toBe(true);
    await p.locator('button[form=security-command-form]').click();
    await expect.poll(counts).toBe('2|2|2');
    const other = sql(
      `SELECT grant_id FROM access.grant_assignment WHERE principal_id='${v.subject}' AND grant_id<>'${grant}'`,
    );
    expect(
      sql(
        `SELECT s.departments_count,s.plans_count,s.plan_mode FROM access.query_target t JOIN access.salary_selection s ON (s.instance_id,s.selection_id)=(t.instance_id,t.salary_selection_id) WHERE t.grant_id='${other}'`,
      ),
    ).toBe('120|60|list');
    await p.locator('#detail-' + other).click();
    await p.getByLabel('按名称或编码查找范围').fill(v.code + 'D119');
    await expect(p.locator('.pay-scope-detail')).toContainText(v.code + 'D119');
    const scopeImage = test.info().outputPath('saved-native-200.png');
    const hit = p
      .locator('.pay-scope-detail li')
      .filter({ hasText: v.code + 'D119' });
    await hit.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await expect(hit).toBeInViewport();
    await captureDesktopWindow(p, scopeImage, 1440, 900);
    await test
      .info()
      .attach('031-saved-native-200', {
        path: scopeImage,
        contentType: 'image/png',
      });
    await button(p, '返回业务授予').click();
    await p.locator('#revoke-' + grant).click();
    await p.locator('button[form=security-command-form]').click();
    await expect.poll(counts).toBe('2|3|3');
    await begin(p);
    d = await open(p, '准用计划');
    await d.getByLabel('计划范围').selectOption('all');
    await d.getByRole('button', { name: '应用选择' }).click();
    await button(p, '取消').click();
    await button(p, '放弃修改').click();
    await expect(button(p, '授予权限')).toBeFocused();
    expect(counts()).toBe('2|3|3');
  } finally {
    await zoom.close();
  }
}

export async function verifyPaySaveOrder(
  operator: Page,
  manager: Page,
  clerk: Page,
  login: (p: Page, user: string) => Promise<void>,
  order: 'revoke-first' | 'save-first' | 'proxy-only' | 'correct-100' | 'correct-200',
  zoomClerk?: () => Promise<void>,
) {
  const { preparePay, openPay, first } = await import(
    './compensation214-support'
  );
  const tag = randomUUID().slice(0, 8),
    user = '031-clerk-' + tag;
  const sample = await preparePay(operator, {
    name: '031 调薪 ' + tag,
    deferRateChange: true,
    minimum: '7000',
  });
  const path =
    '/api/v1/compensation/assignments/' + sample.assignment + '/base-pay';
  const headers = { 'X-Base-Pay-Format': '4' };
  const basis = (
    await request(
      operator,
      'GET',
      path +
        '/context?businessAt=' +
        first +
        '&action=FIRST&planId=' +
        sample.planId,
      undefined,
      undefined,
      headers,
    )
  ).body;
  await postAwardFixture(operator, path.slice('/api/v1/'.length), {
    action: 'FIRST',
    effectiveDate: first,
    expectedVersion: basis.version,
    planId: sample.planId,
    componentId: basis.selectedBasis.componentId,
    basisToken: basis.selectedBasis.token,
    amount: '8000',
  });
  const session = (await request(manager, 'GET', '/api/v1/session')).body;
  const admin = (await request(operator, 'GET', '/api/v1/session')).body
    .subjectId;
  const catalog = (await request(manager, 'GET', '/api/v1/access/roles')).body;
  const enterprise = catalog.targets.find(
    (t: { kind: string }) => t.kind === 'enterprise',
  ).id;
  async function cmd(operation: string, data: object) {
    const r = await request(manager, 'POST', '/api/v1/access/commands', {
      operation,
      instanceId: session.instanceId,
      requestId: randomUUID(),
      ...data,
    });
    expect(r.status, r.body.message).toBe(200);
    return r.body.target as string;
  }
  const subject = await cmd('account.create', {
    login: user,
    displayName: '031 经办 ' + tag,
    owner: sample.buId,
    password: 'admin1234567',
  });
  const role = (
    name: string,
    actions: string[],
    readFields: string[],
    writeFields: string[] = [],
  ) =>
    cmd('role.add', {
      version: {
        kind: 'role',
        name: name + ' ' + tag,
        actions,
        effectiveOn: '1900-01-01',
      },
      newScope: {
        kind: 'scope',
        name: '管理范围',
        targetKind: 'enterprise',
        targetId: enterprise,
      },
      newFields: { kind: 'fields', name: '职责字段', readFields, writeFields },
    });
  let amountReadGrant = '';
  for (const row of [
    {
      name: '名录',
      actions: ['directory.read'],
      fields: ['name', 'number'],
      id: sample.id,
    },
    {
      name: '任职',
      actions: ['employment.read', 'employment.directory'],
      fields: ['arrangement', 'basis'],
      id: sample.assignment,
    },
    {
      name: '工资查询',
      actions: ['basepay.read', 'basepay.history'],
      fields: ['amount', 'awardHistory'],
      id: sample.assignment,
    },
  ]) {
    const r = await role(row.name, row.actions, row.fields);
    const results = await request(
      manager,
      'GET',
      '/api/v1/access/query-targets?subject=' +
        subject +
        '&role=' +
        r +
        '&q=' +
        encodeURIComponent(sample.name),
    );
    const target = results.body.rows.find(
      (v: { id: string }) => v.id === row.id,
    );
    expect(target).toBeTruthy();
    const grantId = await cmd('grant.issue', {
      role: r,
      subject,
      source: 'duty',
      queryTarget: row.id,
      targetVersion: target.version,
    });
    if (row.actions.includes('basepay.read')) amountReadGrant = grantId;
  }
  const sql = database();
  sql(`INSERT INTO access.subject_grant(instance_id,grant_id,principal_id,scope_kind,scope_id,action,read_fields,write_fields)
    SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields FROM access.subject_grant
    WHERE principal_id='${admin}' AND action IN ('compplan.read','graderate.read','graderate.reference','grade.read')`);
  const correcting = order === 'correct-100' || order === 'correct-200';
  const duty = await role(
    correcting ? '更正个人基本工资' : '基本工资经办员 · 调薪',
    [correcting ? 'basepay.correct' : 'basepay.adjust', 'basepay.use'],
    ['amount'],
    ['amount', 'reason', 'effectiveDate', 'planId', 'componentId'],
  );
  const grant = {
    role: duty,
    subject,
    payScope: {
      departments: [{ id: sample.departmentId }],
      grades: [{ id: sample.gradeId }],
      plans: [{ id: sample.planId }],
      planMode: 'list',
    },
  };
  let revoked = await cmd('grant.issue', { ...grant, source: 'duty' });
  if (correcting) {
    await login(clerk, user);
    await zoomClerk?.();
    await openPay(clerk, sample, '8,000.00 元/月');
    await button(clerk, '更多操作 · ' + first).press('Enter');
    await clerk.getByRole('menuitem', {name:'更正本次核定'}).press('Enter');
    const amount = clerk.getByLabel('个人基本工资（元/月）');
    await expect(amount).toHaveValue('8000.00');
    await expect(clerk.getByLabel('更正缘由')).toHaveCount(0);
    await expect(clerk.getByText('生效日制度', {exact:true})).toBeVisible();
    await amount.fill('8050');
    const save = button(clerk, '保存');
    await expect(save).toBeEnabled();
    const [saved] = await Promise.all([
      clerk.waitForResponse(r => r.request().method()==='POST' && new URL(r.url()).pathname === path, {timeout:30000}),
      save.press('Enter'),
    ]);
    expect(saved.status(), await saved.text()).toBe(200);
    expect(saved.request().postDataJSON()).not.toHaveProperty('note');
    await expect(clerk.getByText('8,050.00 元/月', {exact:true}).first()).toBeVisible();
    const receipt=await saved.json();
    console.log('228 普通核定更正',order,receipt.award.awardId,receipt.award.revision);
    return;
  }
  if (order === 'proxy-only')
    revoked = await cmd('grant.issue', {
      ...grant,
      source: 'proxy',
      until: new Date(Date.now() + 3600000).toISOString(),
    });
  expect(
    (await request(manager, 'GET', path, undefined, undefined, headers)).status,
  ).toBe(404);
  await namedMenu308(manager, '授权', '安全管理', '/settings/security/grants');
  await manager.getByLabel('搜索登录名或显示名').fill(user);
  await button(manager, '查询').click();
  await manager.getByRole('link', { name: user, exact: true }).click();
  const revoke = async () => {
    await manager.locator('#revoke-' + revoked).click();
    const [response] = await Promise.all([
      manager.waitForResponse(
        (r) =>
          r.request().method() === 'POST' &&
          new URL(r.url()).pathname === '/api/v1/access/commands',
      ),
      manager.locator('button[form=security-command-form]').click(),
    ]);
    expect(response.status()).toBe(200);
  };
  await login(clerk, user);
  if (zoomClerk) await zoomClerk();
  await openPay(clerk, sample, '8,000.00 元/月');
  await button(clerk, '调薪').click();
  await clerk.getByLabel('生效日期').fill('2026-12-16');
  await expect(clerk.getByText('生效日制度', { exact: true })).toBeVisible();
  await clerk.getByLabel('个人基本工资（元/月）').fill('8500');
  await clerk.getByLabel('业务原因').fill('年度调薪');
  // Park the real outgoing form request while the other browser commits.
  // The server receives the original payload and independently authenticates it.
  let release!: () => void, started!: () => void;
  const sent = new Promise<void>((r) => {
      started = r;
    }),
    gate = new Promise<void>((r) => {
      release = r;
    });
  await clerk.route('**' + path, async (route) => {
    if (route.request().method() === 'POST') {
      started();
      await gate;
    }
    await route.continue();
  });
  const response = clerk.waitForResponse(
    (r) =>
      r.request().method() === 'POST' && new URL(r.url()).pathname === path,
  );
  await button(clerk, '保存').click();
  await sent;
  try {
    if (order !== 'save-first') await revoke();
  } finally {
    release();
  }
  const saved = await response,
    key = saved.request().headers()['idempotency-key'];
  await clerk.unroute('**' + path);
  const counts = () =>
    sql(`SELECT (SELECT count(*) FROM compensation.award_revision WHERE assignment_id='${sample.assignment}' AND action='ADJUST'),
    (SELECT count(*) FROM compensation.award_receipt WHERE submission_id='${key}')`);
  if (order === 'revoke-first') {
    expect(saved.status()).toBe(403);
    expect(counts()).toBe('0|0');
    await expect(
      clerk.getByText('8,000.00 元/月', { exact: true }).first(),
    ).toBeVisible();
  } else {
    expect(saved.status()).toBe(200);
    expect(counts()).toBe('1|1');
    await expect(
      clerk.getByText('8,500.00 元/月', { exact: true }).first(),
    ).toBeVisible();
    if (order === 'save-first') await revoke();
    const retry = await request(
      clerk,
      'POST',
      path,
      saved.request().postDataJSON(),
      key,
      headers,
    );
    expect(retry.status).toBe(200);
    expect(counts()).toBe('1|1');
    if (order === 'save-first') {
      const receiptPath = '/api/v1/compensation/award-receipts/' + key;
      const receipt = () => request(clerk, 'GET', receiptPath, undefined, undefined, {
        'X-Base-Pay-Format': '2',
      });
      expect((await receipt()).body.award.amount).toBe('8500.00');
      await clerk.bringToFront();
      await cmd('grant.revoke', { subject, id: amountReadGrant, revision: 1 });
      const [details] = await Promise.all([
        clerk.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === path),
        button(clerk, '刷新工资').click(),
      ]);
      expect(details.status()).toBe(404);
      await expect(clerk.getByText(/8,?500\.00|8,?000\.00/)).toHaveCount(0);
      const hidden = await receipt();
      expect(hidden.status).toBe(404);
      expect(hidden.body).not.toHaveProperty('award');
    }
  }
}
