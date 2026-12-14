import { randomUUID } from 'node:crypto';
import type { Request, Response } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { postAwardFixture } from './compensation214-support';
import { payrollMenu } from './payroll225-support';
import { button, day, interruptReturn, sample, write } from './payroll043-support';
import { payrollCases, select } from './payroll043-cases';

async function rulesAndPreview(page: Page, admin: Page) {
  const x = await sample(admin);
  const withdrawRead = await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  await expect(page.getByLabel('拟生效日')).toHaveValue('1900-01-01');
  await page.getByLabel('拟生效日').fill(day);
  await button(page, '新建').press('Enter');
  await button(page, '添加取整规则').press('Enter');
  await page.getByLabel('取整规则名称').fill('工资段取整');
  await select(page, '取整方法', '向零取整');
  await page.getByLabel('保留小数位').fill('0');
  await button(page, '添加取整规则').press('Enter');
  await page.getByLabel('取整规则名称').last().fill('工资段取整');
  await page.getByLabel('项目编号').fill('SHIFT');
  await page.getByLabel('项目名称').fill('全月班次补助');
  await page.getByLabel('固定金额').fill('71.85');
  await select(page, '期间分摊', '按工资日历');
  await page.getByRole('combobox', { name: '取整规则', exact: true }).click();
  await expect(page.getByRole('option', { name: /工资段取整.*分摊后金额.*四舍五入.*保留 2 位/ })).toBeVisible();
  const selection = /工资段取整.*分摊后金额.*向零取整.*保留 0 位/;
  await page.getByRole('option', { name: selection }).press('Enter');
  await select(page, '生成控制', /^4 月$/);
  await page.keyboard.press('Escape');
  const first = await write(page, '保存', 'rules');
  expect(first.command.roundingRules[0]).toMatchObject({ stage: 'COVERED_VALUE', direction: 'TOWARD_ZERO', places: 0 });
  expect(first.command.elements[0]).toMatchObject({ roundingId: first.command.roundingRules[0].id, proration: 'CALENDAR', months: [4] });
  await expect(page.getByText('4 月', { exact: true })).toBeVisible();
  await expect(page.getByText('工资段取整 · 分摊后金额 · 向零取整 · 保留 0 位小数', { exact: true })).toBeVisible();
  const trial = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials', { periodId: x.calendar.periodId });
  expect(trial.gross).toBe('8071.00');
  await button(page, '返回计薪规则').press('Enter');
  const source = page.getByRole('combobox', { name: '来源组成项' });
  const basic = new RegExp(x.term.monthlyCode + ' · BASIC · ', 'i');
  async function addSource() {
    await button(page, '添加项目').press('Enter');
    await page.getByLabel('项目编号').last().fill('BASE');
    await page.getByLabel('项目名称').last().fill('原额草稿');
    await page.getByRole('combobox', { name: '计价方式' }).last().click();
    await page.getByRole('option', { name: '采用已核金额' }).press('Enter');
    await select(page, '来源组成项', basic);
    await expect(source).toContainText(basic);
    await expect(button(page, '保存')).toBeEnabled();
  }
  function checkSources(permission: { allowed: boolean; sourceComponents: { id: string; purpose: string }[] }) {
    expect(permission.allowed).toBe(true);
    expect(permission.sourceComponents).toContainEqual(expect.objectContaining({
      id: x.term.componentId, purpose: 'BASE_PAY',
    }));
  }
  function preview(r: Request, from: string) {
    const url = new URL(r.url());
    return url.pathname === '/api/v1/payroll/rules/maintenance-context' && r.method() === 'GET'
      && url.searchParams.get('definitionId') === x.definition.id && url.searchParams.get('businessAt') === day
      && url.searchParams.get('action') === 'insert' && url.searchParams.get('from') === from;
  }
  async function cleared() {
    await expect(source).toHaveCount(0);
    await expect(page.getByText(x.term.componentId, { exact: true })).toHaveCount(0);
    await expect(page.getByLabel('固定金额')).toHaveCount(0);
    await expect(page.getByLabel('项目名称')).toHaveCount(0);
    await expect(page.getByText(/全月班次补助|原额草稿/)).toHaveCount(0);
    await expect(button(page, '保存')).toHaveCount(0);
  }
  await page.getByLabel('拟生效日').fill('2027-05-01');
  await button(page, '新增记录').press('Enter');
  await page.getByLabel('固定金额').fill('111.11');
  await addSource();
  const before = x.counts('calculation_program');
  let release!: () => void;
  const hold = new Promise<void>(resolve => { release = resolve; });
  let arrived: Request | undefined;
  await page.route('**/rules/maintenance-context?**', async route => {
    if (!preview(route.request(), '2027-06-01')) return route.continue();
    const allowed = await route.fetch();
    checkSources(await allowed.json());
    arrived = route.request();
    await hold;
    await route.fulfill({ response: allowed });
  });
  const date = page.getByLabel('拟生效日');
  await date.fill('2027-06-01');
  try {
    await expect.poll(() => !!arrived, { timeout: 12000 }).toBe(true);
    await expect(page.getByLabel('固定金额')).toHaveValue('111.11');
    await expect(page.getByLabel('项目名称').last()).toHaveValue('原额草稿');
    await expect(button(page, '保存')).toHaveCount(0);
    await expect(source).toHaveCount(0);
    await withdrawRead();
    const [denied] = await Promise.all([
      page.waitForResponse(r => preview(r.request(), '2027-07-01')),
      date.fill('2027-07-01'),
    ]);
    expect([403, 404]).toContain(denied.status());
    await expect(page.getByLabel('固定金额')).toHaveCount(0);
    const late = page.waitForResponse(r => r.request() === arrived);
    release();
    const delivered = await late;
    expect(delivered.status()).toBe(200);
    checkSources(await delivered.json());
    console.info('043 撤规则读后旧候选实收', x.definition.id, denied.status(), x.term.componentId);
  } finally { release(); }
  await page.waitForLoadState('networkidle');
  await cleared();
  expect(x.counts('calculation_program')).toEqual(before);
  await x.read();
  await page.unroute('**/rules/maintenance-context?**');
  await page.reload();
  const sibling = await page.context().newPage();
  try {
    await sibling.goto('/');
    await expect(button(sibling, '退出')).toBeVisible();
    await payrollMenu(sibling, '计薪规则');
    await sibling.waitForLoadState('networkidle');
    await page.bringToFront();
    await date.fill('2027-05-01');
    await button(page, '新增记录').press('Enter');
    await page.getByLabel('固定金额').fill('133.33');
    await addSource();
    let resume!: () => void, ready: Request | undefined;
    const paused = new Promise<void>(r => { resume = r; });
    await page.route('**/rules/maintenance-context?**', async route => {
      if (!preview(route.request(), '2027-08-01')) return route.continue();
      const permission = await route.fetch();
      checkSources(await permission.json());
      ready = route.request();
      await paused;
      await route.fulfill({ response: permission });
    });
    try {
      await date.fill('2027-08-01');
      await expect.poll(() => !!ready, { timeout: 12000 }).toBe(true);
      await expect(source).toHaveCount(0);
      await expect(page.getByLabel('项目名称').last()).toHaveValue('原额草稿');
      expect(new URL(sibling.url()).origin).toBe(new URL(page.url()).origin);
      await sibling.bringToFront();
      await sibling.waitForLoadState('networkidle');
      let complete!: () => void, committed = false;
      const delayed = new Promise<void>(resolve => { complete = resolve; });
      // Reproduce a protected read observing the ended session before the
      // initiating tab receives the successful DELETE response.
      await sibling.route('**/api/v1/session', async route => {
        if (route.request().method() !== 'DELETE') return route.continue();
        const result = await route.fetch();
        expect(result.ok()).toBe(true);
        committed = true;
        await delayed;
        await route.fulfill({ response: result });
      });
      const result = sibling.waitForResponse(r => r.request().method() === 'DELETE'
        && new URL(r.url()).pathname === '/api/v1/session');
      try {
        await expect(page.getByLabel('固定金额')).toHaveValue('133.33');
        await button(sibling, '退出').click();
        await expect.poll(() => committed, { timeout: 12000 }).toBe(true);
        const [expired] = await Promise.all([
          sibling.waitForResponse(r => new URL(r.url()).pathname.endsWith('/rules/definitions')),
          sibling.getByLabel('查询业务日').fill('2027-09-01'),
        ]);
        expect(expired.status()).toBe(401);
        await expect(sibling.getByLabel('登录名')).toBeVisible();
        // Check the background tab before focusing it or releasing DELETE.
        await expect(page.getByLabel('登录名')).toBeVisible();
        await expect(page.getByLabel('固定金额')).toHaveCount(0);
        await expect(button(page, '保存')).toHaveCount(0);
      } finally { complete(); }
      expect((await result).ok()).toBe(true);
      await page.bringToFront();
      await expect(page.getByLabel('登录名')).toBeVisible();
      await signIn(sibling, 'reader');
      await expect(button(page, '退出')).toBeVisible();
      const late = page.waitForResponse(r => r.request() === ready);
      resume();
      const delivered = await late;
      expect(delivered.status()).toBe(200);
      checkSources(await delivered.json());
      console.info('043 会话更换后旧候选实收', x.definition.id, x.term.componentId);
    } finally { resume(); }
    await page.bringToFront();
    await page.waitForLoadState('networkidle');
    await cleared();
    expect(x.counts('calculation_program')).toEqual(before);
  } finally { await sibling.close(); }
}

async function removedChoices(page: Page, admin: Page) {
  const x = await sample(admin);
  const rounding = { id: randomUUID(), name: '到分取整', stage: 'COVERED_VALUE', direction: 'HALF_UP', places: 2 };
  const meal = { id: randomUUID(), code: 'MEAL', name: '餐补', method: 'FIXED', amount: '200', proration: 'NONE' };
  const rent = { ...meal, id: randomUUID(), code: 'RENT', name: '房补' };
  const ratio = { id: randomUUID(), code: 'RATIO', name: '房补比例', method: 'PERCENTAGE',
    percent: '10', proration: 'NONE', bases: [{ elementId: rent.id, scope: 'FULL_PERIOD' }] };
  const initial = await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ ...meal, roundingId: rounding.id }, rent, ratio], roundingRules: [rounding] });
  await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  const counts = x.counts('calculation_program');
  await button(page, '更正记录').press('Enter');
  const round = page.getByRole('combobox', { name: '取整规则', exact: true }).first();
  const base = page.getByRole('combobox', { name: '基准项目' });
  const save = button(page, '保存');
  const writes: Request[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/payroll/rules')) writes.push(r);
  });
  await expect(round).toContainText(rounding.name);
  await expect(base).toHaveText('RENT · 房补');
  await button(page, '移除取整规则').press('Enter');
  expect.soft(await save.isDisabled()).toBe(true);
  expect.soft(await round.textContent()).toContain(rounding.id);
  await button(page, '移除项目').nth(1).press('Enter');
  console.info('043 移除关联后', rounding.id, rent.id, await round.textContent(), await base.textContent(), await save.isEnabled());
  await expect(page.getByText('取整规则已移除，请重新选择或选「不指定」。')).toBeVisible();
  await expect(page.getByText('基准项目已移除，请重新选择或移除这项基准。')).toBeVisible();
  await expect(round).toContainText(rounding.id);
  await expect(base).toContainText(rent.id);
  await expect(save).toBeDisabled();
  await button(page, '添加取整规则').press('Enter');
  await page.getByLabel('取整规则名称').fill(rounding.name);
  await button(page, '添加项目').press('Enter');
  await page.getByLabel('项目编号').last().fill(rent.code);
  await page.getByLabel('项目名称').last().fill(rent.name);
  await page.getByLabel('固定金额').last().fill('300');
  await button(page, '上移').last().press('Enter');
  await expect(round).toContainText(rounding.id);
  await expect(base).toContainText(rent.id);
  await page.locator('#rule-command').evaluate(form => (form as HTMLFormElement).requestSubmit());
  await round.click();
  await page.getByRole('option', { name: '不指定', exact: true }).press('Enter');
  await expect(save).toBeDisabled();
  await page.locator('#rule-command').evaluate(form => (form as HTMLFormElement).requestSubmit());
  await select(page, '基准项目', 'RENT · 房补');
  await expect(save).toBeEnabled();
  await button(page, '移除基准').press('Enter');
  await button(page, '添加基准').press('Enter');
  await select(page, '基准项目', 'RENT · 房补');
  await round.click();
  await page.getByRole('option', { name: /到分取整/ }).press('Enter');
  await expect(page.getByText(/已移除/)).toHaveCount(0);
  expect(writes).toHaveLength(0);
  expect(x.counts('calculation_program')).toEqual(counts);
  const saved = await write(page, '保存', 'rules');
  expect(writes).toHaveLength(1);
  const [first, second, third] = saved.result.elements;
  expect(saved.command).toMatchObject({ sourceRevision: initial.revision, expectedRevision: initial.revision });
  expect(second).toMatchObject({ code: 'RENT', name: rent.name, amount: '300' });
  expect(second.id).not.toBe(rent.id);
  expect(third.bases).toEqual([{ elementId: second.id, scope: 'FULL_PERIOD' }]);
  expect(first.roundingId).toBe(saved.result.roundingRules[0].id);
  expect(first.roundingId).not.toBe(rounding.id);
  expect(JSON.stringify(saved.command)).not.toContain(rent.id);
  expect(JSON.stringify(saved.command)).not.toContain(rounding.id);
  await expect(page.locator('#payroll-result')).toHaveText(saved.result.revision);
  const revisions = '/api/v1/payroll/rules/' + initial.id + '/revisions/';
  for (const version of [initial, saved.result]) {
    const read = await request(page, 'GET', revisions + version.revision);
    expect(read.status).toBe(200);
    expect(read.body).toMatchObject({ id: initial.id, revision: version.revision,
      elements: version.elements, roundingRules: version.roundingRules });
  }
  await page.locator('#prior-rule').press('Enter');
  await expect(page.locator('#payroll-result')).toHaveText(initial.revision);
  expect(x.counts('calculation_program')).toEqual([counts[0], counts[1] + 1, counts[2] + 1]);
  console.info('043 同名重选', saved.result.revision, first.roundingId, second.id, counts.join('/'));
}

async function ruleReturn(page: Page, admin: Page) {
  const x = await sample(admin);
  const initial = await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: randomUUID(), code: 'MEAL', name: '餐补', method: 'FIXED', amount: '200', proration: 'NONE' }] });
  await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  const applied = page.url();
  await button(page, '更正记录').press('Enter');
  await page.getByLabel('固定金额').fill('201');
  const { result } = await write(page, '保存', 'rules');
  const counts = x.counts('calculation_program');
  const prior = page.locator('#prior-rule');
  const back = () => button(page, '返回计薪规则').press('Enter');
  const path = '/api/v1/payroll/rules';
  await prior.press('Enter');
  await expect(page.locator('#payroll-result')).toHaveText(initial.revision);
  const exact = await interruptReturn(page, u => u.pathname === path + '/' + result.id + '/revisions/' + result.revision, back);
  await expect(prior).toHaveCount(0);
  expect(await (await exact.recover()).json()).toMatchObject({ id: result.id, revision: result.revision });
  await expect(prior).toBeFocused();
  for (const list of [true, false]) {
    const failure = await interruptReturn(page,
      u => u.pathname === (list ? path + '/definitions' : path) && u.searchParams.get('businessAt') === day, back);
    await expect(page).toHaveURL(applied);
    await expect(page.getByLabel('查询业务日')).toHaveValue(day);
    await failure.recover();
    await expect(page.getByRole('combobox', { name: '选择工资定义' })).toContainText(new RegExp(x.code, 'i'));
    await expect(button(page, '更正记录')).toBeEnabled();
    await expect(page.locator('#rules-title')).toBeFocused();
    if (list) {
      await page.goForward();
      await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    }
  }
  expect(x.counts('calculation_program')).toEqual(counts);
  console.info('043 规则回程重取', x.definition.id, initial.revision, result.revision, counts.join('/'));
}

async function basisOrder(page: Page, admin: Page) {
  const x = await sample(admin);
  const first = { id: randomUUID(), code: 'MEAL', name: '餐补', method: 'FIXED', amount: '200', proration: 'NONE' };
  const second = { ...first, id: randomUUID(), code: 'RENT', name: '房补' };
  const bases = [first, second].map(item => ({ elementId: item.id, scope: 'FULL_PERIOD' }));
  const percent = { id: randomUUID(), code: 'RATIO', name: '两项合计比例', method: 'PERCENTAGE',
    percent: '10', proration: 'NONE', bases };
  const initial = await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [first, second, percent] });
  await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  const counts = x.counts('calculation_program');
  const writes: Request[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/payroll/rules')) writes.push(r);
  });
  await button(page, '更正记录').press('Enter');
  const choices = page.getByRole('combobox', { name: '基准项目' });
  const ranges = page.getByRole('combobox', { name: '基准范围' });
  await expect(choices).toHaveCount(2);
  const original = await choices.allTextContents();
  expect(original.slice().sort()).toEqual(['MEAL · 餐补', 'RENT · 房补']);
  await button(page, '移除基准').first().press('Enter');
  await button(page, '添加基准').press('Enter');
  await choices.last().click();
  await page.getByRole('option', { name: original[0], exact: true }).press('Enter');
  await expect(choices).toHaveText([original[1], original[0]]);
  await button(page, '保存').press('Enter');
  await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  await button(page, '取消编辑').press('Enter');
  await expect(button(page, '更正记录')).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(writes).toHaveLength(0);
  expect(x.counts('calculation_program')).toEqual(counts);
  await button(page, '更正记录').press('Enter');
  await expect(choices).toHaveCount(2);
  const meal = (await choices.allTextContents()).findIndex(text => text.includes('MEAL'));
  expect(meal).toBeGreaterThanOrEqual(0);
  await ranges.nth(meal).click();
  await page.getByRole('option', { name: '已覆盖期间', exact: true }).press('Enter');
  const saved = await write(page, '保存', 'rules');
  expect(saved.command).toMatchObject({ sourceRevision: initial.revision, expectedRevision: initial.revision });
  expect(saved.result.elements[2].bases).toHaveLength(2);
  expect(saved.result.elements[2].bases).toEqual(expect.arrayContaining([
    { elementId: first.id, scope: 'COVERED' }, bases[1],
  ]));
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  await page.locator('#prior-rule').press('Enter');
  await expect(page.getByText(initial.revision, { exact: true })).toBeVisible();
  await expect(page.getByText('MEAL · 完整期', { exact: true })).toBeVisible();
  expect(writes).toHaveLength(1);
  expect(x.counts('calculation_program')).toEqual([counts[0], counts[1] + 1, counts[2] + 1]);
  console.info('043 基准反序还原和仅改范围', initial.revision, saved.result.revision);
}

async function unchangedRule(page: Page, admin: Page) {
  const x = await sample(admin);
  const first = { id: randomUUID(), code: 'ALL', name: '每月津贴', method: 'FIXED', amount: '200', proration: 'NONE' };
  const second = { ...first, id: randomUUID(), code: 'WINTER', name: '冬季补助', months: [1, 2] };
  const initial = await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements: [first, second] });
  await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  const counts = x.counts('calculation_program');
  const written: Request[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/payroll/rules')) written.push(r);
  });
  await button(page, '更正记录').press('Enter');
  const monthFields = page.getByRole('combobox', { name: '生成控制 · 适用月份' });
  for (let i = 0; i < 2; i++) {
    await monthFields.nth(i).click();
    const jan = page.getByRole('option', { name: '1 月', exact: true });
    await expect(jan).toHaveAttribute('aria-selected', String(i === 1));
    await jan.click();
    await expect(jan).toHaveAttribute('aria-selected', String(i !== 1));
    await jan.click();
    await expect(jan).toHaveAttribute('aria-selected', String(i === 1));
    await page.keyboard.press('Escape');
  }
  const method = page.getByRole('combobox', { name: '计价方式' }).first();
  const amount = page.getByLabel('固定金额（元）').first();
  const original = await amount.inputValue();
  for (const name of ['按比例', '固定金额']) {
    await method.click();
    await page.getByRole('option', { name, exact: true }).press('Enter');
  }
  await amount.fill(original);
  await button(page, '保存').press('Enter');
  await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  await button(page, '取消编辑').press('Enter');
  await expect(button(page, '更正记录')).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(written).toHaveLength(0);
  expect(x.counts('calculation_program')).toEqual(counts);
  await button(page, '更正记录').press('Enter');
  const equivalent = original === '200.00' ? '200' : '200.00';
  await amount.fill(equivalent);
  let rejected = false;
  const observe = (response: Response) => {
    if (response.request() === written[0] && response.status() === 409) rejected = true;
  };
  page.on('response', observe);
  const [denial, fresh] = await Promise.all([
    write(page, '保存', 'rules', 409),
    page.waitForRequest(r => {
      const url = new URL(r.url());
      return rejected && url.pathname.endsWith('/payroll/rules/maintenance-context') &&
        url.searchParams.get('action') === 'correct' && url.searchParams.get('sourceRevision') === initial.revision &&
        url.searchParams.get('from') === day && url.searchParams.get('businessAt') === day &&
        url.searchParams.get('definitionId') === x.definition.id;
    }),
  ]).finally(() => { page.off('response', observe); });
  expect(denial.result.message).toContain('没有变化');
  expect(denial.command.elements[0].amount).toBe(equivalent);
  const permission = await fresh.response();
  expect(permission?.status()).toBe(200);
  expect(await permission!.json()).toMatchObject({ allowed: true, programId: initial.id, expectedRevision: initial.revision });
  await expect(amount).toBeEnabled();
  await expect(amount).toHaveValue(equivalent);
  await expect(button(page, '保存')).toBeEnabled();
  expect(written).toHaveLength(1);
  expect(x.counts('calculation_program')).toEqual(counts);
  await button(page, '下移').first().press('Enter');
  const saved = await write(page, '保存', 'rules');
  expect(written).toHaveLength(2);
  expect(saved.key).not.toBe(denial.key);
  expect(saved.command.elements[1].amount).toBe(equivalent);
  expect(saved.command.expectedRevision).toBe(initial.revision);
  expect(saved.command.sourceRevision).toBe(initial.revision);
  expect(saved.result.elements.map((e: { id: string }) => e.id)).toEqual([second.id, first.id]);
  expect(x.counts('calculation_program')).toEqual([counts[0], counts[1] + 1, counts[2] + 1]);
  console.info('043 月份还原零送、等值 409 零写及次序更正', initial.revision, saved.result.revision);
}

async function ruleForms(page: Page, admin: Page) {
  const x = await sample(admin);
  const id = randomUUID(), roundingId = randomUUID();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    roundingRules: [{ id: roundingId, name: '到分取整', stage: 'COVERED_VALUE', direction: 'HALF_UP', places: 2 }],
    elements: [{ id, code: 'TYPE', name: '切换计价', method: 'FIXED', proration: 'CALENDAR', amount: '200',
      minimum: '1', maximum: '500', roundingId }] });
  await x.read();
  await x.maintain();
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await select(page, '选择工资定义', new RegExp(x.code, 'i'));
  await button(page, '更正记录').press('Enter');
  const proration = page.getByRole('combobox', { name: '期间分摊' });
  await expect(proration).toHaveText('按工资日历');
  await select(page, '计价方式', '按确认数量');
  await expect(proration).toHaveCount(0);
  await select(page, '确认数量', '出勤天数');
  await page.getByLabel('单价（元／天）').fill('25.50');
  await select(page, '计价方式', '分档单价');
  await expect(proration).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: '确认数量' })).toHaveText('出勤天数');
  await button(page, '添加分档').press('Enter');
  await page.getByLabel('起始数量').fill('0');
  await page.getByRole('textbox', { name: /分档单价/ }).fill('30');
  const banded = await write(page, '保存', 'rules');
  expect(banded.command.elements[0]).toMatchObject({ id, method: 'BANDED', quantityKind: 'attendance', unit: 'DAY',
    proration: 'NONE', bands: [{ from: '0', rate: '30' }], roundingId });
  for (const key of ['amount', 'rate']) expect(banded.command.elements[0]).not.toHaveProperty(key);
  await button(page, '返回计薪规则').press('Enter');
  await button(page, '更正记录').press('Enter');
  await select(page, '计价方式', '固定金额');
  await expect(proration).toHaveText('不分摊');
  await select(page, '期间分摊', '按工资日历');
  await select(page, '计价方式', '采用已核金额');
  await expect(page.getByLabel(/下限（元）|上限（元）/)).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: '取整规则', exact: true })).toHaveCount(0);
  await expect(button(page, '保存')).toBeDisabled();
  await select(page, '来源组成项', new RegExp(x.term.monthlyCode + ' · BASIC · 基本工资', 'i'));
  const adopted = await write(page, '保存', 'rules');
  expect(adopted.command.elements[0]).toMatchObject({ id, method: 'ADOPTED_AMOUNT', sourceComponentId: x.term.componentId,
    proration: 'CALENDAR' });
  for (const key of ['amount', 'rate', 'minimum', 'maximum', 'roundingId', 'bands', 'unit', 'quantityKind']) {
    expect(adopted.command.elements[0]).not.toHaveProperty(key);
  }
  await expect(page.getByText(adopted.result.revision, { exact: true })).toBeVisible();
  console.info('043 更换计价方式', banded.result.revision, adopted.result.revision);
}

payrollCases([
  ['规则定义与确切修订回程中断重取', ruleReturn],
  ['同稿移除取整和比例基准后同名重选', removedChoices],
  ['取整控制与迟到许可', rulesAndPreview],
  ['计价方式切换', ruleForms],
  ['月份与计价还原及真实次序更正', unchangedRule],
  ['基准反序还原和范围更正', basisOrder],
]);
