import type { Request, Response } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { button, checkLockedMenus, day, sample, write } from './payroll043-support';
import { payrollMenu } from './payroll225-support';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { storedRequests } from './payroll-pending043';

type Sample = Awaited<ReturnType<typeof sample>>;
const endpoint = '/api/v1/payroll/rules';

export async function sameName(page: Page, x: Sample, other: string, hidden: string) {
  const label = '常规月薪' + x.tag;
  // The date change navigates. Verify the new day's unfiltered choices
  // before using its search form, even when the previous day was empty.
  await expect(page.getByLabel('查询业务日')).toHaveValue(day);
  await expect(page.getByRole('combobox', { name: '选择工资定义' })).toBeVisible();
  async function find(text: string, ids: string[]) {
    const search = page.getByLabel('定义编号或名称');
    await search.fill(text);
    await expect(search).toBeFocused();
    await expect(search).toHaveValue(text);
    const [answer] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return url.pathname === endpoint + '/definitions' && url.searchParams.get('search') === text
          && url.searchParams.get('businessAt') === day;
      }),
      button(page, '查询').press('Enter'),
    ]);
    expect(answer.status()).toBe(200);
    await expect(search).toHaveValue(text);
    const list = await answer.json();
    console.info('043 定义筛选', day, text, answer.status(), list.total, '搜索框已获焦');
    expect(list.total).toBe(ids.length);
    expect(list.items.map((item: { definitionId: string }) => item.definitionId).sort()).toEqual([...ids].sort());
    expect(JSON.stringify(list)).not.toContain(hidden);
    if (!ids.length) {
      await expect(page.getByText(/当日没有可选的工资定义/)).toBeVisible();
      await expect(page.getByRole('combobox', { name: '选择工资定义' })).toHaveCount(0);
    }
  }
  await find('C' + x.tag, []);
  await find('Z' + x.tag, []);
  await find('B' + x.tag, [other]);
  await page.getByRole('combobox', { name: '选择工资定义' }).click();
  const [selected] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === endpoint
      && new URL(r.url()).searchParams.get('definitionId') === other),
    page.getByRole('option', { name: new RegExp('B' + x.tag, 'i') }).press('Enter'),
  ]);
  expect(selected.status()).toBe(200);
  expect(await selected.json()).toEqual([]);
  await expect(page.getByText('所选日没有生效的处理列表。')).toBeVisible();
  await find(x.code, [x.definition.id]);
  await find(label, [x.definition.id, other]);
  console.info('043 同名定义', x.definition.id, other, '未授权与未知均为空', hidden);
}

// Hold a successful permission response from the same selection across the
// rejected command. Wait for the new read before delivering the old response.
export async function deniedCorrection(page: Page, x: Sample, revision: string,
  lost: 'read' | 'maintain', open: () => Promise<unknown>, revoke: () => Promise<unknown>) {
  const canRead = lost === 'maintain', draft = canRead ? '123' : '126';
  const attempts: Request[] = [];
  const count = (r: Request) => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === endpoint) attempts.push(r);
  };
  let release!: () => void, old: Request | undefined, rejected = false;
  const gate = new Promise<void>(resolve => { release = resolve; });
  const preview = '**/rules/maintenance-context?**';
  await page.route(preview, async route => {
    const params = new URL(route.request().url()).searchParams;
    if (old || params.get('action') !== 'delete' || params.get('sourceRevision') !== revision) return route.continue();
    const response = await route.fetch();
    expect(await response.json()).toMatchObject({ allowed: true, expectedRevision: revision });
    old = route.request();
    await gate;
    await route.fulfill({ response });
  });
  const watch = (r: Response) => {
    if (new URL(r.url()).pathname === endpoint && r.request().method() === 'POST' && r.status() === 403) rejected = true;
  };
  page.on('response', watch);
  const amount = page.getByLabel('固定金额');
  async function check() {
    await expect(button(page, '保存')).toHaveCount(0);
    await expect(button(page, '删除记录')).toHaveCount(0);
    if (canRead) {
      await checkLockedMenus(page, '#rule-command', '计价方式', '固定金额');
      await expect(amount).toHaveValue(draft);
      await expect(amount).toBeDisabled();
      await expect(page.getByLabel('项目名称')).toHaveValue('合成餐补');
      await expect(page.getByText(revision, { exact: false })).toBeVisible();
    } else {
      await expect(amount).toHaveCount(0);
      await expect(page.getByLabel('项目名称')).toHaveCount(0);
      await expect(page.getByText('合成餐补')).toHaveCount(0);
      await expect(page.getByText(revision, { exact: false })).toHaveCount(0);
      await expect(page.getByRole('combobox', { name: '选择工资定义' })).toBeVisible();
    }
  }
  try {
    await open();
    await expect.poll(() => !!old, { timeout: 15000 }).toBe(true);
    await button(page, '更正记录').press('Enter');
    await expect(amount).toHaveValue('105');
    await amount.fill(draft);
    const before = x.counts('calculation_program');
    page.on('request', count);
    await revoke();
    const [denied, issued] = await Promise.all([
      write(page, '保存', 'rules', 403),
      page.waitForRequest(r => rejected && r.method() === 'GET' && new URL(r.url()).pathname === endpoint
        && new URL(r.url()).searchParams.get('definitionId') === x.definition.id),
    ]);
    const fresh = await issued.response();
    if (!fresh) throw new Error('拒绝提交后的定义读未收到响应');
    expect(denied.command).toMatchObject({ action: 'correct', sourceRevision: revision, expectedRevision: revision });
    expect(fresh.status()).toBe(canRead ? 200 : 404);
    if (canRead) expect((await fresh.json())[0].revision).toBe(revision);
    await check();
    const delivered = page.waitForResponse(r => r.request() === old);
    release();
    expect((await delivered).status()).toBe(200);
    await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
    await check();
    if (canRead) {
      expect(attempts).toHaveLength(1);
      expect(x.counts('calculation_program')).toEqual(before);
      await x.maintain();
      await check();
      console.info('043 拒后已复权未重核', revision, draft, attempts.length, before.join('/'));
      const again = button(page, '重新核对');
      await expect(again).toBeEnabled();
      const correct = (url: URL) => url.pathname === endpoint + '/maintenance-context' &&
        url.searchParams.get('action') === 'correct' && url.searchParams.get('definitionId') === x.definition.id &&
        url.searchParams.get('businessAt') === day && url.searchParams.get('from') === day &&
        url.searchParams.get('sourceRevision') === revision;
      await page.route(correct, route => route.abort('internetdisconnected'));
      const [record, lost] = await Promise.all([
        page.waitForRequest(r => {
          const url = new URL(r.url());
          return r.method() === 'GET' && url.pathname === endpoint &&
            url.searchParams.get('definitionId') === x.definition.id && url.searchParams.get('businessAt') === day;
        }),
        page.waitForRequest(r => {
          const url = new URL(r.url());
          return r.method() === 'GET' && url.pathname === endpoint + '/maintenance-context' &&
            url.searchParams.get('action') === 'correct' && url.searchParams.get('definitionId') === x.definition.id &&
            url.searchParams.get('businessAt') === day && url.searchParams.get('from') === day &&
            url.searchParams.get('sourceRevision') === revision;
        }),
        again.press('Enter'),
      ]);
      await expect(page.locator('#payroll-read-error')).toContainText('无法读取更正许可');
      await expect(amount).toBeDisabled();
      await expect(amount).toHaveValue(draft);
      await expect(button(page, '保存')).toHaveCount(0);
      await page.unroute(correct);
      const retried: string[] = [];
      const recordRead = (r: Request) => {
        if (r.method() === 'GET' && new URL(r.url()).pathname.startsWith(endpoint)) retried.push(r.url());
      };
      page.on('request', recordRead);
      const [context] = await Promise.all([
        page.waitForRequest(r => r.method() === 'GET' && r.url() === lost.url()),
        button(page, '重新读取').press('Enter'),
      ]);
      const [read, allowed] = await Promise.all([record.response(), context.response()]);
      expect(read?.status()).toBe(200);
      expect(allowed?.status()).toBe(200);
      expect(await read!.json()).toMatchObject([{ id: denied.command.id, revision }]);
      expect(await allowed!.json()).toMatchObject({
        allowed: true, programId: denied.command.id, expectedRevision: revision, sourceComponents: expect.any(Array),
      });
      await expect(amount).toBeEnabled();
      page.off('request', recordRead);
      expect(retried).toEqual([lost.url()]);
      console.info('043 更正许可原位重试', revision, draft, retried.length, before.join('/'));
      await expect(amount).toHaveValue(draft);
      await expect(button(page, '保存')).toBeEnabled();
      await expect(page.locator('#rules-title')).toBeFocused();
      await button(page, '取消编辑').press('Enter');
      await button(page, '放弃修改').press('Enter');
      await expect(button(page, '更正记录')).toBeEnabled();
      await expect(page.locator('#rule-correct')).toBeFocused();
      await expect(page.locator('#rule-correct')).toBeInViewport();
      console.info('043 被拒更正原稿重核', revision, denied.command.id, draft, read!.status(), allowed!.status());
    } else {
      await page.getByRole('combobox', { name: '选择工资定义' }).click();
      await expect(page.getByRole('option', { name: new RegExp(x.code, 'i') })).toHaveCount(0);
      await page.getByRole('option', { name: new RegExp('B' + x.tag, 'i') }).press('Enter');
      await expect(page.getByText('所选日没有生效的处理列表。')).toBeVisible();
      await page.goBack();
      await expect(page.getByRole('combobox', { name: '选择工资定义' })).toBeVisible();
    }
    expect(x.counts('calculation_program')).toEqual(before);
    expect(attempts).toHaveLength(1);
    console.info('043 拒绝后实收旧许可', lost, revision, fresh.status(), before.join('/'));
    return denied.key;
  } finally {
    release();
    page.off('response', watch);
    page.off('request', count);
    await page.unroute(preview);
  }
}

export async function earlyReceipt(page: Page, admin: Page) {
  const x = await sample(admin);
  await x.read();
  await x.maintain();
  const login = 'second-' + x.tag;
  const { target: second } = await x.command('account.create', {
    login, displayName: '同键经办' + x.tag, owner: x.instanceId, password: 'admin1234567',
  });
  await x.read(second);
  await x.maintain(second);
  await signIn(page, x.login);
  await payrollMenu(page, '计薪规则');
  await page.getByLabel('查询业务日').fill(day);
  await page.getByRole('combobox', { name: '选择工资定义' }).click();
  await page.getByRole('option', { name: new RegExp(x.code, 'i') }).press('Enter');
  await expect(page.getByLabel('拟生效日')).toHaveValue('1900-01-01');
  await button(page, '新建').press('Enter');
  await page.getByLabel('项目编号').fill('EARLY');
  await page.getByLabel('项目名称').fill('先查后到');
  await page.getByLabel('固定金额').fill('120');
  const counts = () => x.counts('calculation_program');
  const before = counts();
  let send!: () => void, pending: Request | undefined;
  const gate = new Promise<void>(resolve => { send = resolve; });
  await page.route('**' + endpoint, async route => {
    if (route.request().method() !== 'POST') return route.continue();
    pending = route.request();
    await gate;
    await route.continue();
  });
  let tab: Page | undefined;
  try {
    await button(page, '保存').press('Enter');
    await expect.poll(() => !!pending).toBe(true);
    const key = pending!.headers()['idempotency-key'];
    expect(key).toMatch(/^[0-9a-f-]{36}$/);
    const cache = JSON.stringify(['payroll', x.instanceId, x.subject, 'rule']);
    const stored = () => storedRequests(page, cache);
    expect(await stored()).toEqual([key]);
    const lookup = endpoint + '/receipts/' + key;
    tab = await page.context().newPage();
    await tab.goto(new URL('/', page.url()).href);
    await expect(button(tab, '退出')).toBeVisible();
    expect(await tab.evaluate(() => devicePixelRatio)).toBe(await page.evaluate(() => devicePixelRatio));
    await payrollMenu(tab, '计薪规则');
    const [unavailable] = await Promise.all([
      tab.waitForResponse(r => new URL(r.url()).pathname === lookup),
      tab.getByRole('link', { name: '查回待确认请求 ' + key, exact: true }).press('Enter'),
    ]);
    expect(unavailable.status()).toBe(404);
    await expect(tab.getByText(/该请求暂时无法查回/)).toBeVisible();
    expect(await stored()).toEqual([key]);
    expect(counts()).toEqual(before);
    const created = page.waitForResponse(r => r.request() === pending);
    send();
    const committed = await created;
    expect(committed.status()).toBe(200);
    const { id, revision, elements, from } = await committed.json();
    for (const value of [x.instanceId, x.subject, key, revision]) expect(value).toMatch(/^[0-9a-f-]{36}$/);
    expect(database()(`select program_id from payroll.calculation_program_receipt
      where instance_id='${x.instanceId}' and subject_id='${x.subject}' and request_id='${key}' and revision='${revision}'`)).toBe(id);
    const after = before.map(n => n + 1);
    expect(counts()).toEqual(after);
    const otherContext = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
    let successor: string;
    try {
      const other = await otherContext.newPage();
      await signIn(other, login);
      expect((await request(other, 'GET', endpoint + '/' + id + '/revisions/' + revision)).status).toBe(200);
      expect((await request(other, 'GET', lookup)).status).toBe(404);
      expect(counts()).toEqual(after);
      const correction = await request(other, 'POST', endpoint, {
        definitionId: x.definition.id, action: 'correct', from, id, sourceRevision: revision, expectedRevision: revision,
        elements: [{ ...elements[0], amount: '180' }],
      }, key);
      expect(correction.status).toBe(200);
      successor = correction.body.revision;
      expect(successor).not.toBe(revision);
      const receipt = await request(other, 'GET', lookup);
      expect(receipt.status).toBe(200);
      expect(receipt.body).toMatchObject({ requestId: key, result: { id, revision: successor } });
    } finally { await otherContext.close(); }
    const two = [after[0], after[1] + 1, after[2] + 1];
    expect(counts()).toEqual(two);
    const [received] = await Promise.all([
      tab.waitForResponse(r => new URL(r.url()).pathname === lookup),
      button(tab, '重新查回').press('Enter'),
    ]);
    expect(received.status()).toBe(200);
    expect(await received.json()).toMatchObject({ requestId: key, result: { id, revision } });
    await expect(tab.getByText(revision, { exact: true })).toBeVisible();
    await expect(tab.getByText(successor)).toHaveCount(0);
    await expect.poll(stored).toEqual([]);
    expect(counts()).toEqual(two);
    console.info('043 同会话先查后到', id, revision, successor, before.join('/'), after.join('/'), two.join('/'), '两主体各自 404/200');
  } finally {
    send();
    await page.unroute('**' + endpoint);
    await tab?.close();
  }
}
