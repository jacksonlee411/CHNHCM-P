import { randomUUID } from 'node:crypto';
import type { Request, Response, Route } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { signIn } from './hire-fixture';
import { postAwardFixture } from './compensation214-support';
import { declarePayer, payrollMenu } from './payroll225-support';
import { button, day, focusTab, month, nativeTab, sample, write } from './payroll043-support';
import { select } from './payroll043-cases';

const mid = '2027-04-16', businessAt = '2027-04-20', until = '2027-05-01';
const inputs = '/api/v1/payroll/inputs', targets = inputs + '/target-query';
const all = ['inputTarget', 'inputOperation', 'inputAmount', 'inputRate', 'quantity', 'inputUnit'];
const amountFields = ['inputOperation', 'inputAmount'], measureFields = ['inputOperation', 'inputRate', 'quantity', 'inputUnit'];

type Sample = Awaited<ReturnType<typeof sample>>;

// Get the two IDs independently from compensation. Never derive either from the order or size of the option list.
async function twoAwards(admin: Page, x: Sample) {
  const { planId, componentId, assignment } = x.term;
  const path = 'compensation/plans/' + planId;
  const plan = await request(admin, 'GET', '/api/v1/' + path + '/on-date?businessAt=' + day);
  expect(plan.status).toBe(200);
  const current = await postAwardFixture(admin, path, {
    action: 'ADD', effectiveDate: mid, recordId: plan.body.record.recordId,
    expectedRevision: plan.body.record.revision, expectedVersion: plan.body.sourceVersion,
    changes: { components: [{ id: componentId, code: 'ALW', name: '后续个人津贴', nature: 'ALLOWANCE',
      method: 'FIXED', currency: 'CNY', unit: 'PER_MONTH', frequency: 'MONTH', precision: 2,
      entitlement: 'ASSIGNMENT', amount: '100' }] },
  });
  const extra = await postAwardFixture(admin, 'compensation/assignments/' + assignment + '/allowances', {
    planId, componentId, planRevision: current.revision, payAssignment: assignment, from: mid, mode: 'FIXED', amount: '100',
  });
  await postAwardFixture(admin, 'payroll/mappings', {
    componentId, purpose: 'RECURRING_ALLOWANCE', item: 'MEAL', from: day, frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  for (const id of [x.award.awardId, extra.allowanceId]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  expect(extra.allowanceId).not.toBe(x.award.awardId);
  return { full: 'award/' + x.award.awardId, half: 'award/' + extra.allowanceId };
}

export async function preparePayers(admin: Page, x: Sample) {
  const countries = await request(admin, 'GET', '/api/v1/country-regions?q=CN');
  const cn = countries.body.items.find((v: { code: string }) => v.code === 'CN');
  const legal = await request(admin, 'POST', '/api/v1/legal-entities', {
    code: 'P' + x.tag, name: '支付主体乙' + x.tag, countryRegionId: cn.id,
    subjectType: 'legal_person', registrationType: '登记证', registrationNumber: 'T' + x.tag,
    establishingOrganization: '合成设立单位', operationType: 'CREATE', operationReason: 'NEW_LEGAL_ENTITY',
  }, randomUUID());
  expect(legal.status, legal.body.message).toBe(201);
  const payer = legal.body.legalEntityId;
  await declarePayer(admin, payer);
  // The grant must start on a date with a real attribution to this payer.
  const prior = '2026-11-02';
  const move = (expectedVersion: string, from: string, employerId: string) =>
    postAwardFixture(admin, 'payroll/groups', { id: x.group.id, code: x.group.code, name: x.group.name,
      definitionId: x.definition.id, basis: 'CALENDAR', payDay: 10, expectedVersion, from, employerId });
  const earlier = await move(x.group.revision, prior, payer);
  const first = await move(earlier.revision, '2026-11-03', x.term.employerId);
  // Keep the date of the change independent of when the original input is created.
  async function change() {
    const group = await move(first.revision, mid, payer);
    expect(group).toMatchObject({ id: x.group.id, employerId: payer, definitionId: x.definition.id });
    const member = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/membership', {
      from: mid, correct: true, expectedVersion: x.membership.revision, shares: [{ groupId: x.group.id, percent: '100' }],
    });
    return { group: group.revision, membership: member.revision, payer };
  }
  const second = async (action: string, readFields: string[], writeFields: string[], subject = x.subject) => {
    const { target: role } = await x.command('role.add', {
      version: { kind: 'role', name: action + '-' + randomUUID(), effectiveOn: '1900-01-01', actions: [action] },
      newScope: { kind: 'scope', name: '计薪归属', targetKind: 'payroll_attribution', targetId: x.instanceId },
      newFields: { kind: 'fields', name: '计薪字段', readFields, writeFields },
    });
    const { target } = await x.command('grant.issue', {
      subject, role, source: 'duty', configId: role, from: prior + 'T00:00:00+08:00',
      attribution: { payer: { id: payer }, definition: { id: x.definition.id }, groups: [{ id: x.group.id }] },
    });
    return () => x.command('grant.revoke', { subject, id: target, revision: 1 });
  };
  async function register(elements: object[]) {
    const login = 'rules-' + x.tag;
    const { target: clerk } = await x.command('account.create', {
      login, displayName: '双归属规则维护' + x.tag, owner: x.instanceId, password: 'admin1234567',
    });
    for (const grant of [x.grant, second]) {
      await grant('payroll.rule.read', ['payrollRule'], [], clerk);
      await grant('payroll.rule.maintain', [], ['payrollRule'], clerk);
    }
    const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
    try {
      const maintainer = await context.newPage();
      await signIn(maintainer, login);
      await postAwardFixture(maintainer, 'payroll/rules', { action: 'create', definitionId: x.definition.id, from: day,
        elements });
    } finally { await context.close(); }
  }
  return { change, register, second };
}

async function multiple(page: Page, admin: Page, withNeighbour = false) {
  const x = await sample(admin);
  const { full, half } = await twoAwards(admin, x);
  const { change, register, second } = await preparePayers(admin, x);
  await change();
  const item = { id: randomUUID(), code: 'MIXED', name: '同日多份核定额', method: 'ADOPTED_AMOUNT',
    proration: 'CALENDAR', sourceComponentId: x.term.componentId, unit: 'DAY' };
  const neighbour = { id: randomUUID(), code: 'WHOLE', name: '同页整月固定额', method: 'FIXED', amount: '100', proration: 'NONE' };
  await register(withNeighbour ? [item, neighbour] : [item]);
  x.allowAssignment();
  const firstRead = await x.grant('payroll.input.read', all, []);
  const secondRead = await second('payroll.input.read', all, []);
  await signIn(page, x.login);
  console.info('043 两份原额', x.term.assignment, x.group.id, full, half);
  return { x, full, half, item, neighbour, second, firstRead, secondRead };
}

type Mixed = Awaited<ReturnType<typeof multiple>>;
const both = ['AMOUNT', 'RATE_UNITS'];
const amountOnly = ['AMOUNT'];

async function choices(response: Response, z: Mixed, fullForms: string[] | undefined, halfForms: string[] | undefined) {
  expect(response.status()).toBe(200);
  const { items, total } = await response.json();
  if (!fullForms && !halfForms) {
    expect(total).toBe(0);
    expect(items).toEqual([]);
    return;
  }
  expect(total).toBe(1);
  expect(items).toHaveLength(1);
  const row = items[0];
  expect(row).toMatchObject({ assignmentId: z.x.term.assignment, calendarId: z.x.calendar.id,
    periodId: z.x.calendar.periodId, businessAt, elementId: z.item.id,
    directives: fullForms?.length || halfForms?.length ? ['OVERRIDE'] : [] });
  if (fullForms && halfForms) {
    expect(row.overrideTargets.slice().sort()).toEqual([z.full, z.half].sort());
    expect(row.overrideOptions).toHaveLength(2);
    const expected = [
      { overrideTarget: z.full, purpose: 'BASE_PAY', from: day, until, valueForms: fullForms },
      { overrideTarget: z.half, purpose: 'RECURRING_ALLOWANCE', from: mid, until, valueForms: halfForms },
    ];
    for (const [i, id] of row.overrideTargets.entries()) {
      const option = expected.find(item => item.overrideTarget === id)!;
      expect(row.overrideOptions[i]).toEqual({ ...option,
        ...(option.valueForms.includes('RATE_UNITS') && { units: ['DAY'] }) });
    }
  } else {
    expect(row.overrideTargets).toEqual([halfForms ? z.half : z.full]);
    expect(row).not.toHaveProperty('overrideOptions');
  }
  // The full-month award in these fixtures never has quantity permission.
  const shared = fullForms && halfForms ? (halfForms.length ? fullForms : []) : halfForms ?? fullForms!;
  if (shared.length) expect(row.valueForms).toEqual(shared);
  else expect(row).not.toHaveProperty('valueForms');
  if (shared.includes('RATE_UNITS')) expect(row.units).toEqual(['DAY']);
  else expect(row).not.toHaveProperty('units');
}

async function savedInput(page: Page, z: Mixed, id: string, value: object) {
  const before = z.x.counts('once_input');
  const { command, result, key } = await write(page, '送交', 'inputs');
  const expected = { target: { businessAt, assignmentId: z.x.term.assignment, calendarId: z.x.calendar.id,
    periodId: z.x.calendar.periodId, elementId: z.item.id }, directive: 'OVERRIDE', overrideTarget: id, value };
  expect(command).toMatchObject(expected);
  expect(result).toMatchObject(expected);
  const record = await request(page, 'GET', inputs + '/' + result.id + '/revisions/' + result.revision);
  const receipt = await request(page, 'GET', inputs + '/receipts/submit/' + key);
  for (const answer of [record, receipt]) {
    expect(answer.status).toBe(200);
    expect(answer.body).toMatchObject({ ...expected, id: result.id, revision: result.revision });
  }
  await expect(page.locator('#payroll-result')).toHaveText(result.revision);
  await expect(page.locator('#payroll-result')).toBeFocused();
  await expect(page.getByText(id, { exact: true })).toBeVisible();
  expect(z.x.counts('once_input')).toEqual(before.map(n => n + 1));
  console.info('043 逐号首送', key, command.overrideTarget, JSON.stringify(command.value), result.id, result.revision, before.join('/'));
  return result;
}

const coverage = (p: Page) => p.getByRole('combobox', { name: '覆盖对象' });
const mode = (p: Page) => p.getByRole('combobox', { name: '录入方式' });
const price = (p: Page) => p.getByLabel('金额（元）');
const query = (page: Page, search = '') => page.waitForResponse(r => {
  if (new URL(r.url()).pathname !== targets) return false;
  const q = r.request().postDataJSON();
  return !q.inputId && q.businessAt === businessAt && q.directive === 'OVERRIDE' && q.search === search;
});

async function begin(page: Page, z: Mixed, full: string[] | undefined, half: string[]) {
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(businessAt);
  const [listed] = await Promise.all([query(page), select(page, '计薪指令', '覆盖')]);
  await choices(listed, z, full, half);
  await select(page, '任职、工资日历与项目', z.item.name);
  await expect(button(page, '送交')).toBeDisabled();
  await expect(coverage(page)).toBeVisible();
  await expect(coverage(page)).not.toHaveText(/award\//);
}

async function pick(page: Page, no: string) {
  await select(page, '覆盖对象', new RegExp(no));
  await expect(coverage(page)).toContainText(no);
}

async function checkLabels(page: Page, z: Mixed) {
  await coverage(page).click();
  await expect(page.getByRole('option')).toHaveCount(2);
  for (const [id, purpose, from] of [[z.full, '基本工资', day], [z.half, '个人津贴', mid]]) {
    const item = page.getByRole('option', { name: new RegExp(id) });
    for (const label of [purpose, from, until, '不含']) await expect(item).toContainText(label);
    await expect(item).not.toHaveText(/元/);
    await expect(item).toBeInViewport();
    expect(await item.evaluate(e => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(1);
  }
  await page.keyboard.press('Escape');
}

async function measured(page: Page) {
  await select(page, '录入方式', '单价和数量');
  await page.getByLabel('单价').fill('25.5');
  await page.getByLabel('数量').fill('8');
  await select(page, '单位', /^天$/);
  await expect(button(page, '送交')).toBeEnabled();
}

// Only permute one array, using a real response. Never issue a business command during this display check.
async function reverseDisplay(page: Page, z: Mixed) {
  const search = page.getByLabel('查找任职、日历或项目');
  let changed = false;
  const url = '**' + targets;
  await page.route(url, async route => {
    const fresh = await route.fetch();
    const data = await fresh.json();
    data.items[0].overrideOptions.reverse();
    changed = true;
    await route.fulfill({ response: fresh, json: data });
  }, { times: 1 });
  const [flipped] = await Promise.all([query(page, z.item.name), search.fill(z.item.name)]);
  expect(flipped.status()).toBe(200);
  expect(changed).toBe(true);
  await checkLabels(page, z);
  await pick(page, z.full);
  await expect(price(page)).toHaveCount(0);
  await expect(mode(page)).toHaveCount(0);
  await expect(button(page, '送交')).toBeDisabled();
  await pick(page, z.half);
  await expect(mode(page)).toBeVisible();
  const [fresh] = await Promise.all([query(page), search.fill('')]);
  await choices(fresh, z, [], both);
  await expect(coverage(page)).toContainText(z.half);
}

async function refocus(page: Page, z: Mixed, change: () => Promise<unknown>, full: string[] | undefined, half: string[] | undefined) {
  const other = await nativeTab(page);
  try {
    await focusTab(other, page);
    await change();
    const [reply] = await Promise.all([query(page), focusTab(page, other)]);
    await choices(reply, z, full, half);
  } finally { await other.close(); }
}

// Hold an unmodified authorized list, revoke in a second session, let a new list win.
async function delayed(page: Page, z: Mixed, change: () => Promise<unknown>, verify: () => Promise<void>, revokeAll = false) {
  const search = page.getByLabel('查找任职、日历或项目');
  let release!: () => void, received!: (request: Request) => void;
  const start = new Promise<Request>(r => { received = r; });
  const wait = new Promise<void>(r => { release = r; });
  const url = '**' + targets;
  await page.route(url, async route => {
    const answer = await route.fetch();
    received(route.request());
    await wait;
    await route.fulfill({ response: answer });
  }, { times: 1 });
  let previous: Request | undefined;
  try {
    await search.fill(z.item.name);
    previous = await start;
    expect(previous.postDataJSON().search).toBe(z.item.name);
    if (revokeAll) {
      const other = await nativeTab(page);
      try {
        await focusTab(other, page);
        await change();
        await focusTab(page, other);
      } finally { await other.close(); }
    } else {
      await change();
      const [fresh] = await Promise.all([query(page), search.fill('')]);
      await choices(fresh, z, amountOnly, amountOnly);
    }
    await verify();
  } finally {
    release();
  }
  const released = await previous.response();
  expect(released).not.toBeNull();
  await choices(released!, z, amountOnly, both);
  await released!.finished();
  await page.evaluate(() => new Promise<void>(r => requestAnimationFrame(() => requestAnimationFrame(() => r()))));
  await verify();
  console.info('043 覆盖许可迟到', z.half, revokeAll ? '撤全部送交保留核对' : '仅撤量价', released!.status());
}

export async function individualCapabilities(page: Page, admin: Page) {
  const z = await multiple(page, admin);
  const { x, second, full, half } = z;
  const before = x.counts('once_input');
  let amount = await second('payroll.input.submit', [], amountFields);
  let measure = await second('payroll.input.submit', [], measureFields);
  await begin(page, z, [], both);
  await checkLabels(page, z);
  await expect(price(page)).toHaveCount(0);
  await pick(page, full);
  await expect(button(page, '送交')).toBeDisabled();
  await expect(mode(page)).toHaveCount(0);
  await expect(price(page)).toHaveCount(0);
  await pick(page, half);
  await expect(mode(page)).toBeVisible();
  await reverseDisplay(page, z);
  let first!: Awaited<ReturnType<typeof x.grant>>;
  await refocus(page, z, async () => {
    first = await x.grant('payroll.input.submit', [], amountFields);
  }, amountOnly, both);
  await pick(page, full);
  await expect(mode(page)).toHaveCount(0);
  await price(page).fill('300');
  await pick(page, half);
  await expect(price(page)).toHaveValue('');
  await measured(page);
  await pick(page, full);
  await expect(price(page)).toHaveValue('');
  await pick(page, half);
  await measured(page);
  await delayed(page, z, measure, async () => {
    await expect(coverage(page)).toContainText(half);
    await expect(mode(page)).toBeVisible();
    await expect(mode(page)).not.toHaveText(/单价和数量|金额/);
    await expect(page.getByLabel('单价', { exact: true })).toHaveCount(0);
    await expect(page.getByLabel('数量', { exact: true })).toHaveCount(0);
    await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
    await expect(button(page, '送交')).toBeDisabled();
  });
  await refocus(page, z, async () => {
    measure = await second('payroll.input.submit', [], measureFields);
  }, amountOnly, both);
  await select(page, '录入方式', '单价和数量');
  await expect(page.getByLabel('单价')).toHaveValue('');
  await expect(page.getByLabel('数量')).toHaveValue('');
  await expect(page.getByRole('combobox', { name: '单位' })).not.toHaveText(/天/);
  await page.getByLabel('单价').fill('25.5');
  await page.getByLabel('数量').fill('8');
  await select(page, '单位', /^天$/);
  await expect(button(page, '送交')).toBeEnabled();
  await refocus(page, z, async () => { await measure(); await amount(); }, [], []);
  await expect(button(page, '送交')).toBeDisabled();
  await expect(coverage(page)).toHaveCount(0);
  await refocus(page, z, async () => {
    amount = await second('payroll.input.submit', [], amountFields);
    measure = await second('payroll.input.submit', [], measureFields);
  }, amountOnly, both);
  await expect(coverage(page)).not.toHaveText(/award\//);
  await pick(page, half);
  await price(page).fill('412');
  await delayed(page, z, async () => {
    await first();
    await amount();
    await measure();
  }, async () => {
    await expect(page.getByText('412 元', { exact: true })).toBeVisible();
    await expect(button(page, '送交')).toHaveCount(0);
    await expect(button(page, '重新核对')).toBeEnabled();
  }, true);
  await second('payroll.input.submit', [], all.slice(1));
  await button(page, '重新核对').press('Enter');
  await expect(coverage(page)).toBeVisible();
  await expect(coverage(page)).not.toHaveText(/award\//);
  await pick(page, half);
  await expect(price(page)).toHaveValue('');
  await measured(page);
  expect(x.counts('once_input')).toEqual(before);
  const saved = await savedInput(page, z, half, { rate: '25.5', units: '8', unit: 'DAY' });
  const quantityRead = ['inputTarget', 'inputOperation', 'quantity'];
  const removeFirstRead = await x.grant('payroll.input.read', quantityRead, []);
  await second('payroll.input.read', quantityRead, []);
  await x.grant('payroll.input.correct', [], ['quantity']);
  await second('payroll.input.correct', [], ['quantity']);
  await z.firstRead();
  await z.secondRead();
  await button(page, '返回').press('Enter');
  const after = x.counts('once_input');
  // A partial original cannot supply hidden rate or unit to a different
  // award. Switch once before the original preview arrives and once after
  // the form has applied it. The first request differs between these paths.
  const originalPath = inputs + '/' + saved.id + '/revisions/' + saved.revision;
  const preview = (r: Request) => {
    if (new URL(r.url()).pathname !== targets) return;
    const q = r.postDataJSON();
    if (q.inputId === saved.id && q.expectedRevision === saved.revision) return q.draft;
  };
  const deniedState = async () => {
    await expect(page.getByText('计薪目标或录入方式已变化，请重新选择。')).toBeVisible();
    await expect(button(page, '送交更正')).toBeDisabled();
    await expect(page.getByLabel('数量')).toHaveCount(0);
    await expect(page.getByLabel('单价')).toHaveCount(0);
    await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
  };
  for (const early of [true, false]) {
    const proposed = early ? { overrideTarget: full } : { overrideTarget: full, value: { units: '8' } };
    const drafts: unknown[] = [], writes: string[] = [];
    const collect = (r: Request) => {
      const path = new URL(r.url()).pathname;
      if (r.method() === 'POST' && path.startsWith(inputs) && path !== targets) writes.push(path);
      const draft = preview(r);
      if (draft) drafts.push(draft);
    };
    let release!: () => void;
    const gate = new Promise<void>(done => { release = done; });
    const hold = async (route: Route) => {
      if (preview(route.request())?.overrideTarget !== half) return route.fallback();
      const response = await route.fetch();
      await gate;
      await route.fulfill({ response });
    };
    if (early) await page.route('**' + targets, hold);
    page.on('request', collect);
    try {
      const [prior] = await Promise.all([
        page.waitForRequest(r => preview(r)?.overrideTarget === half),
        page.locator('#correct-' + saved.id).press('Enter'),
      ]);
      const originalDraft = { overrideTarget: half, value: { units: '8' } };
      expect(preview(prior)).toEqual(originalDraft);
      await expect(coverage(page)).toContainText(half);
      await expect(page.getByLabel('数量')).toHaveValue('8');
      await expect(page.getByLabel('单价')).toHaveCount(0);
      await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
      const unchanged = page.getByText('没有修改内容', { exact: true });
      if (early) await expect(unchanged).toHaveCount(0);
      else await expect(unchanged).toBeVisible();
      const [crossed] = await Promise.all([
        page.waitForResponse(r => preview(r.request())?.overrideTarget === full),
        select(page, '覆盖对象', new RegExp(full)),
      ]);
      expect(crossed.status()).toBe(200);
      expect(preview(crossed.request())).toEqual(proposed);
      const [denied] = (await crossed.json()).items;
      expect(denied.overrideTargets.slice().sort()).toEqual([full, half].sort());
      expect(denied.directives).toEqual([]);
      for (const key of ['availableForms', 'units', 'valueForms', 'changedFields']) expect(denied).not.toHaveProperty(key);
      await deniedState();
      if (early) {
        // First let the denied target's list refresh finish its own original
        // read. Then bind the next read to the delayed preview, not the list.
        await expect(page.getByRole('combobox', { name: '任职、工资日历与项目' })).toBeVisible();
        let seen = false;
        const recognize = (response: Response) => { if (response.request() === prior) seen = true; };
        page.on('response', recognize);
        try {
          const verified = page.waitForRequest(r => r.method() === 'GET' && new URL(r.url()).pathname === originalPath);
          release();
          const next = await verified;
          expect(seen).toBe(true);
          expect((await prior.response())?.status()).toBe(200);
          const checked = await next.response();
          expect(checked?.status()).toBe(200);
          const row = await checked!.json();
          expect(row).toMatchObject({ id: saved.id, revision: saved.revision, overrideTarget: half });
          expect(row.value).toEqual({ units: '8' });
        } finally { page.off('response', recognize); }
        await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
        await deniedState();
      }
      await button(page, '取消').press('Enter');
      await button(page, '放弃修改').press('Enter');
      await expect(button(page, '新建')).toBeVisible();
      const old = await request(page, 'GET', originalPath);
      expect(old.status).toBe(200);
      expect(old.body).toMatchObject({ id: saved.id, revision: saved.revision, overrideTarget: half });
      expect(old.body.value).toEqual({ units: '8' });
      expect(drafts).toEqual([originalDraft, proposed]);
      expect(writes).toEqual([]);
      expect(x.counts('once_input')).toEqual(after);
      console.info('043 隐藏量价跨号禁送', early ? '原号预览前' : '原号预览后', saved.revision,
        half, full, JSON.stringify(drafts), after.join('/'));
    } finally {
      release();
      page.off('request', collect);
      if (early) await page.unroute('**' + targets, hold);
    }
  }
  await removeFirstRead();
  await page.locator('#correct-' + saved.id).press('Enter');
  await expect(coverage(page)).toHaveText(half);
  await expect(page.getByLabel('数量')).toHaveValue('8');
  await expect(page.getByLabel('单价')).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
  const [reply] = await Promise.all([
    page.waitForResponse(r => preview(r.request())?.value?.units === '9'),
    page.getByLabel('数量').fill('9'),
  ]);
  expect(reply.request().postDataJSON().draft).toEqual({ overrideTarget: half, value: { units: '9' } });
  const item = (await reply.json()).items[0];
  expect(item).toMatchObject({ overrideTargets: [half], changedFields: ['quantity'], directives: ['OVERRIDE'] });
  expect(item).not.toHaveProperty('overrideOptions');
  const corrected = await write(page, '送交更正', 'revisions');
  expect(corrected.command.overrideTarget).toBe(half);
  expect(corrected.command.value).toEqual({ units: '9' });
  expect(corrected.result).toMatchObject({ id: saved.id, overrideTarget: half });
  expect(corrected.result.value).toEqual({ units: '9' });
  await expect(page.locator('#payroll-result')).toHaveText(corrected.result.revision);
  expect(x.counts('once_input')).toEqual([before[0] + 1, before[1] + 2, before[2] + 2]);
  console.info('043 多号仅见后段改数量', saved.revision, corrected.result.revision, half);
}


export async function restoreWholeMonth(page: Page, admin: Page) {
  const z = await multiple(page, admin);
  const { x, second, full, half } = z;
  const before = x.counts('once_input');
  const firstSend = () => x.grant('payroll.input.submit', [], amountFields);
  const secondSend = () => second('payroll.input.submit', [], all.slice(1));
  const removeFirst = await firstSend();
  const removeSecond = await secondSend();
  await begin(page, z, amountOnly, both);
  await pick(page, full);
  await price(page).fill('416');
  await removeFirst();
  await removeSecond();
  // Only disrupt the subsequent read. The old form goes to Go unchanged.
  await page.route('**' + inputs + '/access', route => route.abort('failed'), { times: 1 });
  const denied = await write(page, '送交', 'inputs', 403);
  expect(denied.command).toMatchObject({ directive: 'OVERRIDE', overrideTarget: full, value: { amount: '416' } });
  await expect(page.getByText(/无法核对输入权限/)).toBeVisible();
  await expect(page.getByText('416 元', { exact: true })).toHaveCount(0);
  await expect(page.getByText(new RegExp(full))).toHaveCount(0);
  await expect(button(page, '送交')).toHaveCount(0);
  const [retried] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === inputs + '/access'),
    button(page, '重试').press('Enter'),
  ]);
  expect(retried.status()).toBe(200);
  await expect(page.getByText('416 元', { exact: true })).toBeVisible();
  await expect(page.getByText('拟覆盖对象 · ' + full, { exact: true })).toBeVisible();
  console.info('043 入口中断后重试', denied.key, retried.status(), full);
  await expect(button(page, '送交')).toHaveCount(0);
  expect(x.counts('once_input')).toEqual(before);
  await firstSend();
  await secondSend();
  await button(page, '重新核对').press('Enter');
  await expect(coverage(page)).toBeVisible();
  await expect(coverage(page)).not.toHaveText(/award\//);
  await expect(price(page)).toHaveCount(0);
  await pick(page, full);
  await expect(price(page)).toHaveValue('');
  await price(page).fill('300');
  const saved = await savedInput(page, z, full, { amount: '300' });
  expect(saved.overrideTarget).not.toBe(half);
  console.info('043 整月撤送恢复', denied.command.overrideTarget, denied.command.value.amount,
    denied.key, 403, saved.id, saved.revision);
}

export async function lostOriginal(page: Page, admin: Page) {
  const z = await multiple(page, admin);
  const { x, second, full, half } = z;
  const before = x.counts('once_input');
  await x.grant('payroll.input.submit', [], amountFields);
  await second('payroll.input.submit', [], all.slice(1));
  await begin(page, z, amountOnly, both);
  await pick(page, full);
  await price(page).fill('314');
  await expect(button(page, '送交')).toBeEnabled();
  const remaining = await x.grant('payroll.input.read', ['inputAmount'], []);
  await z.firstRead();
  const [listed, rejected] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === targets && r.request().postDataJSON().search === x.term.assignment),
    write(page, '送交', 'inputs', 403),
  ]);
  expect(rejected.command).toMatchObject({ directive: 'OVERRIDE', overrideTarget: full, value: { amount: '314' } });
  expect(rejected.result.code).toBe('M10_FORBIDDEN');
  await choices(listed, z, undefined, both);
  await expect(page.getByText('当前无法读取所选计薪目标，请重新选择输入记录。')).toBeVisible();
  await expect(page.getByText(/314 元/)).toHaveCount(0);
  await expect(page.getByText(full, { exact: true })).toHaveCount(0);
  await expect(price(page)).toHaveCount(0);
  expect(x.counts('once_input')).toEqual(before);
  console.info('043 只撤甲目标读', rejected.key, rejected.command.overrideTarget, rejected.command.value.amount,
    rejected.result.code, half, before.join('/'));
  await begin(page, z, undefined, both);
  await expect(price(page)).toHaveValue('');
  await price(page).fill('152');
  await expect(button(page, '送交')).toBeDisabled();
  let fullRead!: Awaited<ReturnType<typeof x.grant>>;
  async function restore() { fullRead = await x.grant('payroll.input.read', all, []); }
  await refocus(page, z, restore, amountOnly, both);
  await expect(price(page)).toHaveCount(0);
  await pick(page, half);
  await expect(price(page)).toHaveValue('152');
  await pick(page, full);
  await expect(price(page)).toHaveValue('');
  await price(page).fill('153');
  await refocus(page, z, fullRead, undefined, both);
  await expect(coverage(page)).not.toHaveText(/award\//);
  await expect(price(page)).toHaveValue('');
  await price(page).fill('154');
  await refocus(page, z, restore, amountOnly, both);
  await pick(page, full);
  await expect(price(page)).toHaveValue('');
  await refocus(page, z, fullRead, undefined, both);
  await expect(coverage(page)).not.toHaveText(/award\//);
  await price(page).fill('157');
  await expect(button(page, '送交')).toBeDisabled();
  await pick(page, half);
  await expect(price(page)).toHaveValue('157');
  expect(x.counts('once_input')).toEqual(before);
  const saved = await savedInput(page, z, half, { amount: '157' });
  await button(page, '返回').press('Enter');
  await begin(page, z, undefined, both);
  await price(page).fill('173');
  await pick(page, half);
  const after = x.counts('once_input');
  const conflict = await write(page, '送交', 'inputs', 409);
  expect(conflict.command.overrideTarget).toBe(half);
  await expect(page.getByText('173 元', { exact: true })).toBeVisible();
  await expect(page.getByText('拟覆盖对象 · ' + half, { exact: true })).toBeVisible();
  await button(page, '重新核对').press('Enter');
  await expect(coverage(page)).toHaveText(half);
  await expect(price(page)).toHaveValue('173');
  expect(x.counts('once_input')).toEqual(after);
  const unrelated = await x.define('Z' + x.tag);
  const removeOther = await x.grant('payroll.input.read', all, [], x.subject, unrelated.group);
  await refocus(page, z, async () => { await remaining(); await z.secondRead(); }, undefined, undefined);
  await expect(coverage(page)).toHaveCount(0);
  await expect(price(page)).toHaveCount(0);
  await expect(button(page, '送交')).toBeDisabled();
  const tab = await nativeTab(page);
  async function onReturn() {
    const [sent] = await Promise.all([
      page.waitForRequest(r => new URL(r.url()).pathname === inputs + '/access'),
      focusTab(page, tab),
    ]);
    const response = await sent.response();
    expect(response?.status()).toBe(200);
    return response!.json();
  }
  try {
    await focusTab(tab, page);
    await removeOther();
    expect(await onReturn()).toMatchObject({ read: false, submit: false, periods: [] });
    await expect(page.getByText('当前无法查看一次计薪输入。')).toBeVisible();
    await expect(button(page, '新建')).toHaveCount(0);
    await expect(page.locator('#input-command')).toHaveCount(0);
    await expect(page.getByText('173 元', { exact: true })).toHaveCount(0);
    await expect(page.getByText(saved.revision, { exact: true })).toHaveCount(0);
    await focusTab(tab, page);
    await second('payroll.input.read', all, []);
    const restored = await onReturn();
    expect(restored).toMatchObject({ read: true, submit: true });
    expect(restored.periods).toContainEqual(expect.objectContaining({ id: x.calendar.periodId }));
    await expect(button(page, '新建')).toBeVisible();
    await expect(page.locator('#original-' + saved.id)).toBeVisible();
    await expect(page.locator('#input-command')).toHaveCount(0);
    await expect(page.getByText(/173 元/)).toHaveCount(0);
    const [exact] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === inputs + '/' + saved.id + '/revisions/' + saved.revision),
      page.locator('#original-' + saved.id).press('Enter'),
    ]);
    expect(exact.status()).toBe(200);
    expect(await exact.json()).toMatchObject({ id: saved.id, revision: saved.revision, overrideTarget: half,
      target: { periodId: x.calendar.periodId }, value: { amount: '157' } });
    await expect(page.locator('#payroll-result')).toHaveText(saved.revision);
    await expect(page.getByText(half, { exact: true })).toBeVisible();
    await expect(page.getByText(/157 元/)).toBeVisible();
    console.info('043 最后一份读权恢复', saved.id, saved.revision, half, x.calendar.periodId, restored.periods.length);
  } finally { await tab.close(); }
  expect(x.counts('once_input')).toEqual(after);
  console.info('043 冲突保稿与全撤', saved.id, conflict.key, conflict.command.overrideTarget,
    conflict.command.value.amount, 409, after.join('/'));
}


export async function correctIndividual(page: Page, admin: Page) {
  const z = await multiple(page, admin);
  const { x, second, full, half } = z;
  await second('payroll.input.submit', [], amountFields);
  await second('payroll.input.correct', [], ['inputTarget', 'inputAmount']);
  await begin(page, z, [], amountOnly);
  await pick(page, half);
  await price(page).fill('120');
  const original = await savedInput(page, z, half, { amount: '120' });
  const before = x.counts('once_input');
  const save = button(page, '送交更正');
  const read = (key?: string, amount = '120') => page.waitForResponse(r => {
    if (new URL(r.url()).pathname !== targets) return false;
    const q = r.request().postDataJSON();
    return q.inputId === original.id && q.expectedRevision === original.revision &&
      (key ? q.draft?.overrideTarget === key && q.draft?.value?.amount === amount : !q.draft);
  });
  const preview = async (action: () => Promise<void>, key: string, allowed = false, amount = '120') => {
    const [response] = await Promise.all([read(key, amount), action()]);
    expect(response.status()).toBe(200);
    const body = response.request().postDataJSON();
    expect(body.draft).toEqual({ overrideTarget: key, value: { amount } });
    const { items } = await response.json();
    expect(items).toHaveLength(1);
    const row = items[0];
    expect(row.overrideOptions).toEqual(expect.arrayContaining([
      { overrideTarget: full, purpose: 'BASE_PAY', from: day, until },
      { overrideTarget: half, purpose: 'RECURRING_ALLOWANCE', from: mid, until },
    ]));
    expect(row.overrideOptions).toHaveLength(2);
    if (allowed) {
      expect(row.changedFields).toEqual(amount === '120' ? ['inputTarget'] : ['inputTarget', 'inputAmount']);
      expect(row.valueForms).toEqual(amountOnly);
      expect(row.directives).toEqual(['OVERRIDE']);
      await expect(save).toBeEnabled();
    } else {
      expect(row.directives).toEqual([]);
      expect(row).not.toHaveProperty('changedFields');
      expect(row).not.toHaveProperty('valueForms');
      await expect(save).toBeDisabled();
    }
    console.info('043 覆盖更正预览', body.expectedRevision, body.draft.overrideTarget,
      body.draft.value.amount, row.changedFields?.join('/') ?? '无可办差异');
  };
  await button(page, '返回').press('Enter');
  await preview(() => page.locator('#correct-' + original.id).press('Enter'), half);
  await expect(price(page)).toHaveValue('120');
  await checkLabels(page, z);
  await preview(() => pick(page, full), full);
  const at = async (change: () => Promise<unknown>, ids: string[]) => {
    const other = await nativeTab(page);
    try {
      await focusTab(other, page);
      await change();
      const [reply] = await Promise.all([read(), focusTab(page, other)]);
      expect(reply.status()).toBe(200);
      expect((await reply.json()).items[0].overrideTargets.slice().sort()).toEqual(ids.slice().sort());
    } finally { await other.close(); }
  };
  await at(() => x.grant('payroll.input.correct', [], ['inputTarget', 'inputAmount']), [full, half]);
  await expect(save).toBeEnabled();
  await preview(() => price(page).fill('987'), full, true, '987');
  await at(z.firstRead, [half]);
  expect(x.counts('once_input')).toEqual(before);
  await expect(coverage(page)).toBeVisible();
  await expect(coverage(page)).not.toHaveText(/award\//);
  await expect(price(page)).toHaveCount(0);
  await expect(save).toBeDisabled();
  await at(() => x.grant('payroll.input.read', all, []), [full, half]);
  await expect(coverage(page)).not.toHaveText(/award\//);
  await preview(() => pick(page, half), half);
  await expect(price(page)).toHaveValue('120');
  await preview(() => pick(page, full), full, true);
  await preview(() => pick(page, half), half);
  await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  expect(x.counts('once_input')).toEqual(before);
  await preview(() => pick(page, full), full, true);
  const { command, result, key } = await write(page, '送交更正', 'revisions');
  expect(command).toMatchObject({ overrideTarget: full, value: { amount: '120' }, expectedRevision: original.revision });
  expect(result).toMatchObject({ id: original.id, overrideTarget: full, value: { amount: '120' } });
  expect(result.revision).not.toBe(original.revision);
  await expect(page.locator('#payroll-result')).toHaveText(result.revision);
  await expect(page.locator('#payroll-result')).toBeFocused();
  const receipt = await request(page, 'GET', inputs + '/receipts/correct/' + key);
  expect(receipt.status).toBe(200);
  expect(receipt.body).toMatchObject({ id: original.id, revision: result.revision, overrideTarget: full });
  expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
  console.info('043 同额换号', original.id, original.revision, result.revision, key, before.join('/'),
    command.overrideTarget, command.value.amount);
}

// Check controls separately from the permission for a particular edit.
type DraftValue = { amount?: string; rate?: string; units?: string; unit?: string } | undefined;
function draftReply(page: Page, id: string, revision: string, no: string, matches: (v: DraftValue) => boolean) {
  return page.waitForResponse(r => {
    if (new URL(r.url()).pathname !== targets) return false;
    const q = r.request().postDataJSON();
    return q.inputId === id && q.expectedRevision === revision &&
      q.draft?.overrideTarget === no && matches(q.draft.value);
  });
}

// The original is on the second span. The proposed award spans the whole
// month. Losing only a field on the first span leaves both IDs readable.
export async function refreshSelectedAward(page: Page, admin: Page) {
  const z = await multiple(page, admin);
  const { x, half, full } = z;
  await z.second('payroll.input.submit', [], amountFields);
  for (const grant of [x.grant, z.second]) await grant('payroll.input.correct', [], all);
  await begin(page, z, [], amountOnly);
  await pick(page, half);
  await price(page).fill('120');
  const original = await savedInput(page, z, half, { amount: '120' });
  const before = x.counts('once_input');
  await button(page, '返回').press('Enter');
  await page.locator('#correct-' + original.id).press('Enter');
  await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  await pick(page, full);
  const save = button(page, '送交更正');
  await expect(save).toBeEnabled();
  const originalRead = async () => {
    const old = await request(page, 'GET', inputs + '/' + original.id + '/revisions/' + original.revision);
    expect(old.status).toBe(200);
    expect(old.body).toMatchObject({ id: original.id, revision: original.revision, overrideTarget: half, value: { amount: '120' } });
    expect(x.counts('once_input')).toEqual(before);
  };
  async function refocusWith(change: () => Promise<unknown>, expected: string[], value?: DraftValue) {
    const tab = await nativeTab(page);
    const drafts: { overrideTarget: string; value?: DraftValue }[] = [];
    const order: (Request | Response)[] = [];
    const collect = (r: Request) => {
      if (new URL(r.url()).pathname !== targets) return;
      const q = r.postDataJSON();
      if (q.inputId === original.id && q.draft) {
        drafts.push(q.draft);
        order.push(r);
      }
    };
    const receive = (r: Response) => {
      if (order.includes(r.request())) order.push(r);
    };
    try {
      await focusTab(tab, page);
      await change();
      page.on('request', collect);
      page.on('response', receive);
      const [verified] = await Promise.all([
        draftReply(page, original.id, original.revision, full, v => !v),
        focusTab(page, tab),
      ]);
      expect(verified.status()).toBe(200);
      const row = (await verified.json()).items.find((r: { elementId: string }) => r.elementId === z.item.id);
      expect(row.overrideTargets.slice().sort()).toEqual([full, half].sort());
      expect(row.availableForms).toEqual(expected);
      await expect(coverage(page)).toContainText(full);
      if (value) {
        await expect(save).toBeEnabled();
        expect(drafts).toContainEqual({ overrideTarget: full, value });
      } else {
        await expect(mode(page)).toBeVisible();
        await expect(price(page)).toHaveCount(0);
        await expect(page.getByLabel('单价')).toHaveCount(0);
        await expect(page.getByLabel('数量')).toHaveCount(0);
        await expect(save).toBeDisabled();
      }
      await originalRead();
      expect(drafts[0]).toEqual({ overrideTarget: full });
      expect(order.indexOf(verified.request())).toBe(0);
      const checked = order.indexOf(verified);
      expect(checked).toBeGreaterThan(0);
      for (const event of order.slice(0, checked)) {
        if ('postDataJSON' in event) expect(event.postDataJSON().draft).toEqual({ overrideTarget: full });
      }
      if (!value) for (const d of drafts) expect(d).toEqual({ overrideTarget: full });
      console.info('043 回焦逐号', original.id, original.revision, half, full, expected.join('/'),
        JSON.stringify(drafts), order.map(e => e === verified ? '核权返回' :
          'postDataJSON' in e ? (e.postDataJSON().draft.value ? '带值' : '仅号') : '返回').join('→'), before.join('/'), '原件120');
    } finally {
      page.off('request', collect);
      page.off('response', receive);
      await tab.close();
    }
  }
  await price(page).fill('987');
  await expect(save).toBeEnabled();
  await refocusWith(async () => {}, both, { amount: '987' });
  const onlyRate = await x.grant('payroll.input.read', ['inputTarget', ...measureFields], []);
  await refocusWith(z.firstRead, ['RATE_UNITS']);
  const revokeFull = await x.grant('payroll.input.read', all, []);
  await refocusWith(onlyRate, both);
  await select(page, '录入方式', '单价和数量');
  await page.getByLabel('单价').fill('25.5');
  await page.getByLabel('数量').fill('8');
  await select(page, '单位', /^天$/);
  await expect(save).toBeEnabled();
  await refocusWith(async () => {}, both, { rate: '25.5', units: '8', unit: 'DAY' });
  const onlyAmount = await x.grant('payroll.input.read', ['inputTarget', ...amountFields], []);
  await refocusWith(revokeFull, amountOnly);
  await x.grant('payroll.input.read', all, []);
  await refocusWith(onlyAmount, both);
  await select(page, '录入方式', /^金额$/);
  await expect(price(page)).toHaveValue('');
  await price(page).fill('121');
  const { result, command } = await write(page, '送交更正', 'revisions');
  expect(command).toMatchObject({ overrideTarget: full, expectedRevision: original.revision, value: { amount: '121' } });
  expect(result).toMatchObject({ id: original.id, overrideTarget: full, value: { amount: '121' } });
  expect(result.revision).not.toBe(original.revision);
  expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
  await expect(page.locator('#payroll-result')).toHaveText(result.revision);
}

export async function changedControls(page: Page, admin: Page) {
  const z = await multiple(page, admin);
  const { full, half, second, x } = z;
  for (const grant of [x.grant, second]) {
    await grant('payroll.input.submit', [], amountFields);
    await grant('payroll.input.correct', [], all);
  }
  await begin(page, z, amountOnly, amountOnly);
  await pick(page, full);
  await price(page).fill('120');
  const original = await savedInput(page, z, full, { amount: '120' });
  const before = x.counts('once_input');
  await x.grant('payroll.input.read', ['inputTarget', ...amountFields], []);
  await z.firstRead();
  const buttonSave = button(page, '送交更正');
  const open = async () => {
    await button(page, '返回').press('Enter');
    await page.locator('#correct-' + original.id).press('Enter');
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  };
  const noValueChange = async () => {
    await expect(coverage(page)).toContainText(full);
    await expect(mode(page)).toHaveCount(0);
    await expect(price(page)).toHaveValue('120');
    await expect(buttonSave).toBeDisabled();
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  };
  await open();
  await noValueChange();
  // Hold an actual broader reply. Going back to the original must still win.
  let release!: () => void, started!: (r: Request) => void;
  const received = new Promise<Request>(r => { started = r; });
  const hold = new Promise<void>(r => { release = r; });
  await page.route('**' + targets, async route => {
    const response = await route.fetch();
    started(route.request());
    await hold;
    await route.fulfill({ response });
  }, { times: 1 });
  let previous: Request;
  try {
    await pick(page, half);
    previous = await received;
    expect(previous.postDataJSON().draft).toEqual({ overrideTarget: half, value: { amount: '120' } });
    await expect(buttonSave).toBeDisabled();
    await pick(page, full);
    await noValueChange();
  } finally { release(); }
  const old = await previous.response();
  expect((await old!.json()).items[0]).toMatchObject({
    availableForms: both, units: ['DAY'], directives: ['OVERRIDE'], changedFields: ['inputTarget'],
  });
  await old!.finished();
  await page.evaluate(() => new Promise<void>(r => requestAnimationFrame(() => requestAnimationFrame(() => r()))));
  await noValueChange();
  const read = (no: string, check: (v: DraftValue) => boolean, rev = original.revision) =>
    draftReply(page, original.id, rev, no, check);
  const [wide] = await Promise.all([read(half, v => v?.amount === '120'), pick(page, half)]);
  expect((await wide.json()).items[0]).toMatchObject({
    availableForms: both, units: ['DAY'], valueForms: ['AMOUNT'], changedFields: ['inputTarget'],
  });
  await expect(buttonSave).toBeEnabled();
  await select(page, '录入方式', '单价和数量');
  await expect(buttonSave).toBeDisabled();
  await page.getByLabel('单价').fill('25.5');
  await page.getByLabel('数量').fill('8');
  const [ready] = await Promise.all([
    read(half, v => v?.unit === 'DAY' && v.units === '8'),
    select(page, '单位', /^天$/),
  ]);
  const changes = ['inputTarget', 'inputAmount', 'inputRate', 'quantity', 'inputUnit'];
  expect((await ready.json()).items[0]).toMatchObject({
    availableForms: both, units: ['DAY'], directives: ['OVERRIDE'], valueForms: ['RATE_UNITS'], changedFields: changes,
  });
  const measured = { rate: '25.5', units: '8', unit: 'DAY' };
  async function correct(prior: string, no: string, value: object, n: number) {
    const { command, result, key } = await write(page, '送交更正', 'revisions');
    expect(command).toMatchObject({ expectedRevision: prior, overrideTarget: no });
    expect(command.value).toEqual(value);
    expect(result).toMatchObject({ id: original.id, overrideTarget: no, value });
    expect(result.revision).not.toBe(prior);
    await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    await expect(page.locator('#payroll-result')).toBeFocused();
    for (const url of [inputs + '/receipts/correct/' + key, inputs + '/' + original.id + '/revisions/' + result.revision]) {
      const check = await request(page, 'GET', url);
      expect(check.status).toBe(200);
      expect(check.body).toMatchObject({ id: original.id, revision: result.revision, overrideTarget: no, value });
    }
    expect(x.counts('once_input')).toEqual([before[0], before[1] + n, before[2] + n]);
    console.info('043 逐号切换方式', original.id, key, prior, result.revision, command.overrideTarget, JSON.stringify(command.value));
    return result.revision;
  }
  expect(x.counts('once_input')).toEqual(before);
  const revision = await correct(original.revision, half, measured, 1);
  await open();
  await expect(mode(page)).toContainText('单价和数量');
  const [narrow] = await Promise.all([
    read(full, v => v?.unit === 'DAY', revision),
    select(page, '覆盖对象', new RegExp(full)),
  ]);
  const [limited] = (await narrow.json()).items;
  expect(limited.availableForms).toEqual(amountOnly);
  expect(limited).not.toHaveProperty('units');
  await expect(coverage(page)).toContainText(full);
  await expect(page.getByLabel('单价')).toHaveCount(0);
  await expect(page.getByLabel('数量')).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
  await expect(buttonSave).toBeDisabled();
  await select(page, '录入方式', /^金额$/);
  await expect(price(page)).toHaveValue('');
  const [back] = await Promise.all([read(full, v => v?.amount === '120', revision), price(page).fill('120')]);
  expect((await back.json()).items[0]).toMatchObject({
    availableForms: amountOnly, directives: ['OVERRIDE'], valueForms: amountOnly, changedFields: changes,
  });
  await expect(mode(page)).toHaveCount(0);
  await correct(revision, full, { amount: '120' }, 2);
}

// Revoke the other award and a whole neighbouring row without blurring the
// original. Only a draft reply, not the older unfiltered list, sees the loss.
export async function currentChoices(page: Page, admin: Page) {
  const z = await multiple(page, admin, true);
  const { full, half, second, x, neighbour, item } = z;
  await second('payroll.input.submit', [], amountFields);
  const revokeFirst = await x.grant('payroll.input.correct', [], ['inputTarget', 'inputAmount']);
  await second('payroll.input.correct', [], ['inputTarget', 'inputAmount']);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(businessAt);
  await select(page, '计薪指令', '覆盖');
  const rowLabel = '任职、工资日历与项目';
  await select(page, rowLabel, item.name);
  await pick(page, half);
  await price(page).fill('120');
  const saved = await savedInput(page, z, half, { amount: '120' });
  const before = x.counts('once_input');
  await button(page, '返回').press('Enter');
  const read = (no: string, amount: string) =>
    draftReply(page, saved.id, saved.revision, no, v => v?.amount === amount);
  async function items(reply: Response, bothVisible: boolean) {
    expect(reply.status()).toBe(200);
    const list = await reply.json();
    const ids = bothVisible ? [item.id, neighbour.id] : [item.id];
    expect(list.total).toBe(ids.length);
    expect(list.items.map((r: { elementId: string }) => r.elementId).sort()).toEqual(ids.sort());
    const selected = list.items.find((r: { elementId: string }) => r.elementId === item.id);
    expect(selected.overrideTargets.slice().sort()).toEqual(bothVisible ? [full, half].sort() : [half]);
  }
  const click = page.locator('#correct-' + saved.id);
  const [initial] = await Promise.all([read(half, '120'), click.press('Enter')]);
  await items(initial, true);
  await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
  const save = button(page, '送交更正');
  async function lists(bothVisible: boolean) {
    const allRows = page.getByRole('option');
    await page.getByRole('combobox', { name: rowLabel }).click();
    await expect(allRows).toHaveCount(bothVisible ? 2 : 1);
    await expect(allRows.filter({ hasText: item.id })).toHaveCount(1);
    await expect(allRows.filter({ hasText: neighbour.name })).toHaveCount(bothVisible ? 1 : 0);
    await page.keyboard.press('Escape');
    await coverage(page).click();
    await expect(allRows).toHaveCount(bothVisible ? 2 : 1);
    await expect(allRows.filter({ hasText: half })).toHaveCount(1);
    await expect(allRows.filter({ hasText: full })).toHaveCount(bothVisible ? 1 : 0);
    await page.keyboard.press('Escape');
  }
  await lists(true);
  await z.firstRead();
  const [narrow] = await Promise.all([read(half, '121'), price(page).fill('121')]);
  await items(narrow, false);
  await expect(coverage(page)).toHaveText(half);
  await expect(save).toBeEnabled();
  let release!: () => void, started!: (r: Request) => void;
  const received = new Promise<Request>(r => { started = r; });
  const hold = new Promise<void>(r => { release = r; });
  await page.route('**' + targets, async route => {
    const response = await route.fetch();
    started(route.request());
    await hold;
    await route.fulfill({ response });
  }, { times: 1 });
  let delayedRead: Request;
  try {
    await price(page).fill('122');
    delayedRead = await received;
    expect(delayedRead.postDataJSON().draft).toEqual({ overrideTarget: half, value: { amount: '122' } });
    await expect(save).toBeDisabled();
    await lists(false);
    await x.grant('payroll.input.read', all, []);
    const [wide] = await Promise.all([read(half, '123'), price(page).fill('123')]);
    await items(wide, true);
    await expect(save).toBeEnabled();
    await lists(true);
  } finally { release(); }
  const old = await delayedRead.response();
  await items(old!, false);
  await old!.finished();
  await page.evaluate(() => new Promise<void>(r => requestAnimationFrame(() => requestAnimationFrame(() => r()))));
  await lists(true);
  await expect(price(page)).toHaveValue('123');
  const [target] = await Promise.all([read(full, '123'), pick(page, full)]);
  await items(target, true);
  await expect(save).toBeEnabled();
  await revokeFirst();
  const denied = await write(page, '送交更正', 'revisions', 403);
  expect(denied.command).toMatchObject({ expectedRevision: saved.revision, overrideTarget: full, value: { amount: '123' } });
  await expect(page.getByText('拟覆盖对象 · ' + full, { exact: true })).toBeVisible();
  await expect(page.getByText(half, { exact: true })).toBeVisible();
  await expect(save).toHaveCount(0);
  expect(x.counts('once_input')).toEqual(before);
  console.info('043 同页撤读和换号拒写', neighbour.id, saved.revision, denied.key, half, full, 403, before.join('/'));
}
