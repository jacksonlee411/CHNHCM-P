import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { openPersonnel } from './app-navigation';
import { database } from './community-list-support.mjs';
import { entry, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { settlementOperators } from './payroll226-operators';
import { reach308 } from './staffing308-support';

// Seed read-only history in the disposable test database. No application write
// or command receipt is being tested here. Grants and all reads use real APIs.
function costHistory(instance: string, operator: string, person: string, assignment: string, source: string) {
  const sql = database();
  const costs = [randomUUID(), randomUUID()].sort();
  for (const cost of costs) {
    const option = randomUUID(), enrollment = randomUUID(), enrolled = randomUUID();
    const [zero, first, current] = [randomUUID(), randomUUID(), randomUUID()];
    sql(`BEGIN;
      INSERT INTO benefits.plan_option(instance_id,id,name,period)
        VALUES('${instance}','${option}','合成个人费用 ${option}',daterange('2027-04-01',NULL,'[)'));
      INSERT INTO benefits.enrollment(instance_id,id,person_id,option_id)
        VALUES('${instance}','${enrollment}','${person}','${option}');
      INSERT INTO benefits.enrollment_revision(instance_id,revision,enrollment_id,period,deleted,subject_id,operator_name)
        VALUES('${instance}','${enrolled}','${enrollment}',daterange('2027-04-01',NULL,'[)'),false,'${operator}','合成经办');
      INSERT INTO benefits.cost(instance_id,id,enrollment_id,month,purpose,assignment_id,currency)
        VALUES('${instance}','${cost}','${enrollment}','2027-06-01','personal-deduction','${assignment}','CNY');
      ${[zero, first, current].map((rev, i) => `
        INSERT INTO benefits.cost_revision(instance_id,revision,cost_id,previous_revision,enrollment_id,
          enrollment_revision,assignment_source,business_at,status,personal_cents,employer_cents,subject_id,operator_name)
        VALUES('${instance}','${rev}','${cost}',${i === 0 ? 'NULL' : "'" + [zero, first][i - 1] + "'"},
          '${enrollment}','${enrolled}','${source}','2027-06-12','confirmed',${[0,12000,14000][i]},8000,'${operator}','合成经办');`).join('')}
      COMMIT;`);
    if (cost === costs[1]) return { cost, zero, first, current };
  }
  throw new Error('未建立合成福利');
}

export async function checkPersonalCosts(admin: Page, zoomed: boolean) {
  await signIn(admin);
  await expect(admin.getByRole('heading', { name: '业务单元', exact: true })).toBeVisible();
  const tag = randomUUID().slice(0, 8);
  const person = await seed(admin, true, entry, { name: '福利原件' + tag, arrival: entry });
  const { assignment } = await postAwardFixture(admin, 'hires', {
    person: person.id, employer: person.employerId, department: person.departmentId,
    job: person.jobId, arrival: entry, notice: '合成福利给薪任职',
  });
  const { instanceId, subjectId } = (await request(admin, 'GET', '/api/v1/session')).body;
  const source = await request(admin, 'GET', '/api/v1/assignments/' + assignment + '?businessAt=2027-06-12');
  expect(source.status).toBe(200);
  const history = costHistory(instanceId, subjectId, person.id, assignment, source.body.sourceVersion);
  const users = await settlementOperators(admin, { ...person, assignment }, tag, ['personnel'], (_, work) => work());
  await postAwardFixture(admin, 'assignments/' + assignment + '/leave', {
    expectedSourceVersion: source.body.sourceVersion, date: '2027-06-30', meaning: 'last-active', notice: '合成六月末离岗',
  });

  const width = zoomed ? 1280 : 1440;
  const session = await nativeZoomBrowser(true, width);
  try {
    const page = session.page;
    page.setDefaultTimeout(15_000);
    await signIn(page, users.personnel!);
    await calibrateDesktopWindow(page, width);
    await session.setZoom(zoomed ? 2 : 1);
    expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(zoomed ? [640,450,2] : [1440,900,1]);
    const subject = (await (await page.request.get('/api/v1/session')).json()).subjectId;
    const cmd = (operation: string, fields: object) => postAwardFixture(admin, 'access/commands', {
      operation, instanceId, requestId: randomUUID(), ...fields,
    });
    const name = '本岗个人费用' + tag;
    const { target: role } = await cmd('role.add', {
      version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['benefits.deduction.read'] },
      newScope: { kind: 'scope', name: name + '范围', targetKind: 'payroll_source_assignment', targetId: assignment },
      newFields: { kind: 'fields', name: name + '字段', readFields: ['deductionAmount'] },
    });
    const { target: grant } = await cmd('grant.issue', { subject, role, configId: role, source: 'duty' });

    await openPersonnel(page);
    const search = page.getByRole('textbox', { name: '姓名或人员编号' });
    await search.fill(person.name);
    await search.press('Enter');
    await page.locator('a[data-object-link][href*="/assignments/' + assignment + '"]').filter({ hasText: person.name }).press('Enter');
    const job = page.getByRole('tab', { name: '职务信息', exact: true });
    if (await job.getAttribute('aria-selected') !== 'true') await job.press('Enter');
    const month = page.getByLabel('办理所属月');
    const link = page.getByRole('link', { name: '福利个人费用', exact: true });
    const endpoint = '/api/v1/benefits/assignments/' + assignment + '/personal-costs';
    const choose = async (value: string, allowed: boolean) => {
      const [access] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/worktime/assignments/' + assignment + '/access' &&
          new URL(r.url()).searchParams.get('month') === value),
        month.fill(value),
      ]);
      expect(await access.json()).toMatchObject({ deductionRead: allowed });
      if (!allowed) await expect(page.getByText('本月无可用事项。', {exact: true})).toBeVisible();
      await expect(link).toHaveCount(allowed ? 1 : 0);
    };
    if (await month.inputValue() !== '2027-07') await choose('2027-07', false);
    else await expect(page.getByText('本月无可用事项。', { exact: true })).toBeVisible();
    const june = (url: URL) => url.pathname === '/api/v1/worktime/assignments/' + assignment + '/access' &&
      url.searchParams.get('month') === '2027-06';
    const unavailable = () => page.route(june, route => route.fulfill({
      status: 503, json: { code: 'TEMPORARY', message: '办理权限暂不可用' },
    }), { times: 1 });
    const retry = page.getByRole('button', { name: '重试查询办理权限', exact: true });
    const retryJune = async (allowed: boolean) => {
      await expect(month).toHaveValue('2027-06');
      await expect(page.getByText('办理权限暂不可用')).toBeVisible();
      await expect(link).toHaveCount(0);
      const [response] = await Promise.all([
        page.waitForResponse(r => june(new URL(r.url()))), retry.press('Enter'),
      ]);
      expect(response.status()).toBe(200);
      expect(await response.json()).toMatchObject({ deductionRead: allowed });
      await expect(retry).toHaveCount(0);
      await expect(month).toHaveValue('2027-06');
      await expect(link).toHaveCount(allowed ? 1 : 0);
    };
    await unavailable();
    await month.fill('2027-06');
    await retryJune(true);
    const jobURL = page.url();
    const scroll = () => page.locator('[data-page-scroll]').evaluate(node =>
      (['auto', 'scroll'].includes(getComputedStyle(node).overflowY) ? node : document.scrollingElement!).scrollTop);
    const afterPaint = () => page.evaluate(() => new Promise<void>(resolve =>
      requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    async function rememberPosition(target: typeof link) {
      await reach308(page, target);
      for (let step = 0; step < 40; step++) {
        if (await target.evaluate(node => node.matches(':focus'))) break;
        await page.keyboard.press('Tab');
      }
      await expect(target).toBeFocused();
      await afterPaint();
      await expect(target).toBeInViewport({ ratio: 0.95 });
      return scroll();
    }
    const jobTop = await rememberPosition(link);
    const [list] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === endpoint),
      page.keyboard.press('Enter'),
    ]);
    expect(list.status()).toBe(200);
    const rows = (await list.json()).records;
    expect(rows).toHaveLength(2);
    for (const row of rows) {
      expect(row.personalCents).toBe(14000);
      for (const field of ['employerCents','recordedAt','enrollmentId','personId']) expect(row).not.toHaveProperty(field);
    }
    const open = page.locator('#personal-cost-' + history.cost);
    const prior = page.getByRole('link', { name: '查看前一版', exact: true });
    const back = (name: string) => page.getByRole('button', { name, exact: true }).press('Enter');
    await expect(page.getByText('140.00 元', { exact: true })).toHaveCount(2);
    const listTop = await rememberPosition(open);
    await page.keyboard.press('Enter');
    await expect(page.getByText(history.current, { exact: true })).toBeVisible();
    await prior.press('Enter');
    await expect(page.getByText(history.first, { exact: true })).toBeVisible();
    await expect(page.getByText('120.00 元', { exact: true })).toBeVisible();
    const bookmark = new URL(page.url());
    await prior.press('Enter');
    await expect(page.getByText(history.zero, { exact: true })).toBeVisible();
    await expect(page.getByText('0.00 元', { exact: true })).toBeVisible();
    await expect(prior).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    for (const revision of [history.first, history.current]) {
      await back('返回上一份原件');
      await expect(page.getByText(revision, { exact: true })).toBeVisible();
      await expect(prior).toBeFocused();
    }
    await back('返回当月费用');
    await expect(open).toBeFocused();
    await expect(open).toBeInViewport({ ratio: 0.95 });
    await expect.poll(async () => Math.abs(await scroll() - listTop)).toBeLessThanOrEqual(2);
    // Hold the real assignment read past the first layout of the empty detail.
    let release!: () => void;
    let intercepted = false;
    const ready = new Promise<void>(resolve => { release = resolve; });
    const match = (url: URL) => url.pathname === '/api/v1/assignments/' + assignment;
    await page.route(match, async route => {
      intercepted = true;
      await ready;
      await route.continue();
    });
    try {
      await back('返回职务信息');
      await expect.poll(() => intercepted).toBe(true);
      await afterPaint();
      await expect(page.getByRole('region', { name: '任职详情' })).toHaveAttribute('data-page-scroll-ready', 'false');
    } finally {
      release();
      await page.unrouteAll({ behavior: 'wait' });
    }
    await expect(link).toBeFocused();
    await expect(link).toBeInViewport({ ratio: 0.95 });
    await expect.poll(async () => Math.abs(await scroll() - jobTop)).toBeLessThanOrEqual(2);
    await expect(month).toHaveValue('2027-06');
    await choose('2027-07', false);
    // Let a successful June retry arrive after switching back to July.
    await unavailable();
    await month.fill('2027-06');
    await expect(retry).toBeEnabled();
    let finish!: () => void;
    let waiting = false;
    const hold = new Promise<void>(resolve => { finish = resolve; });
    await page.route(june, async route => {
      const response = await route.fetch();
      expect(await response.json()).toMatchObject({ deductionRead: true });
      waiting = true;
      await hold;
      await route.fulfill({ response });
    }, { times: 1 });
    try {
      await retry.press('Enter');
      await expect.poll(() => waiting).toBe(true);
      await choose('2027-07', false);
      const late = page.waitForResponse(r => june(new URL(r.url())));
      finish();
      expect((await late).status()).toBe(200);
    } finally {
      finish();
    }
    await afterPaint();
    await expect(month).toHaveValue('2027-07');
    await expect(link).toHaveCount(0);
    await choose('2027-06', true);
    await link.press('Enter');
    await open.press('Enter');
    await prior.press('Enter');
    await expect(page.getByText(history.first, { exact: true })).toBeVisible();
    await cmd('grant.revoke', { subject, id: grant, revision: 1 });
    const [denied] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === endpoint + '/' + history.cost + '/revisions/' + history.first && r.status() === 403),
      page.evaluate(() => window.dispatchEvent(new Event('focus'))),
    ]);
    expect(await denied.text()).not.toContain(history.first);
    await expect(page.getByRole('alert').filter({ hasText: '当前权限不能查看此项福利费用' })).toBeVisible();
    await expect(page.getByText('120.00 元', {exact: true})).toHaveCount(0);
    await expect(prior).toHaveCount(0);
    const reads: string[] = [];
    page.on('request', r => { if (new URL(r.url()).pathname.startsWith(endpoint)) reads.push(r.url()); });
    for (const key of ['costId', 'revision', 'view', 'month']) {
      const damaged = new URL(bookmark);
      damaged.searchParams.delete(key);
      await page.goto(damaged.href);
      await expect(page.getByRole('alert').filter({hasText:'费用链接无效'})).toBeVisible();
    }
    expect(reads).toEqual([]);
    await unavailable();
    await page.goto(jobURL);
    if (await job.getAttribute('aria-selected') !== 'true') await job.press('Enter');
    await retryJune(false);
    console.log('321 原岗月重试', assignment, '六月恢复 七月拒旧 撤权无入口');
  } finally {
    await session.close();
  }
}
