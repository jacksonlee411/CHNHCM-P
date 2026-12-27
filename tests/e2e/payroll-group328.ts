import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { database } from './community-list-support.mjs';
import { signIn, seed, ensureEmployeePolicy } from './hire-fixture';
import { apiBU, apiDepartment, request } from './dated-object-support';
import { postAwardFixture } from './compensation214-support';
import { openDesk } from './payroll225-support';
import { calibrateDesktopWindow, captureDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

async function censusSample(page: Page, tag: string, swap: boolean) {
  const from = '2024-01-01',
    start = '2025-01-01';
  const sample = await seed(page, true, from, { name: tag + '001', setupFrom: from, arrival: from });
  const post = (url: string, data: object) => postAwardFixture(page, url, data);
  const legal = 'legal-entities/' + sample.employerId + '/purposes';
  const current = await request(page, 'GET', '/api/v1/' + legal);
  await post(legal, {
    expectedVersion: current.body.version,
    row: {
      id: randomUUID(),
      role: 'payroll',
      kind: 'declaration',
      from,
      basis: '承担工资支付',
    },
  });
  const bu = await apiBU(page, '乙组织' + tag, from);
  const dep = await apiDepartment(page, bu.id, { date: from });
  await ensureEmployeePolicy(page, 'secondary', from);
  const name = tag + '常规月薪';
  const g = await post('payroll/groups', {
    code: 'G' + randomUUID().slice(0, 8),
    name,
    employerId: sample.employerId,
    from,
    basis: 'CALENDAR',
    payDay: 25,
  });
  const other = swap
    ? await post('payroll/groups', {
        code: 'G' + randomUUID().slice(0, 8),
        name: tag + '其他组',
        employerId: sample.employerId,
        from,
        basis: 'CALENDAR',
        payDay: 25,
      })
    : undefined;
  const member = (id: string, groupId = g.id) =>
    post('payroll/assignments/' + id + '/membership', {
      from: start,
      basis: '当期计薪',
      shares: [{ groupId, percent: '100' }],
    });
  // No personal trial is required to enter the census. Build the two
  // organizations through normal contracts and leave all awards absent.
  const first20: string[] = [];
  const exchange: { assignment: string; expectedVersion: string; to: string }[] = [];
  for (let n = 1; n <= (swap ? 101 : 100); n++) {
    const person =
      n === 1
        ? sample.id
        : (
            await post('persons', {
              submissionId: randomUUID(),
              name: tag + String(n).padStart(3, '0'),
              primaryDocument: { kind: 'passport', number: randomUUID() },
            })
          ).id;
    if (n <= 20) first20.push(person);
    const hire = await post('hires', {
      person,
      employer: sample.employerId,
      department: n <= 20 ? sample.departmentId : dep.id,
      job: sample.jobId,
      arrival: from,
      notice: '合成任职',
    });
    const saved = await member(hire.assignment, n === 101 ? other.id : g.id);
    if (swap && n >= 100)
      exchange.push({
        assignment: hire.assignment,
        expectedVersion: saved.revision,
        to: n === 100 ? other.id : g.id,
      });
    if (n === 1) {
      const root = 'assignments/' + hire.assignment;
      const head = await request(page, 'GET', '/api/v1/' + root + '?businessAt=' + start);
      const side = await post(root + '/additional-assignments', {
        expectedSourceVersion: head.body.sourceVersion,
        from: start,
        parallel: false,
        job: sample.jobId,
        department: sample.departmentId,
        notice: '兼岗任用',
      });
      await member(side.assignment);
    }
  }
  for (const group of other ? [g, other] : [g])
    await post('payroll/member-calendars', {
      groupId: group.id,
      month: '2025-07',
      payDate: '2025-07-25',
      adjustment: '当月发薪',
    });
  return { name, employer: sample.employer, g, first20, tag, exchange };
}

// Another login uses the real payroll contracts. No interception of list
// responses or clock changes: the menu must reject substitution even when
// the visible names on the first page and the population size are unchanged.
async function refresh328(
  page: Page,
  sample: Awaited<ReturnType<typeof censusSample>>,
  step: 'swap' | 'restart',
) {
  const ctx = await page
    .context()
    .browser()!
    .newContext({ baseURL: new URL(page.url()).origin });
  try {
    const actor = await ctx.newPage();
    await signIn(actor);
    const path = '/api/v1/payroll/group-runs';
    const endpoint = 'payroll/group-runs';
    const url = new URL(page.url()).searchParams;
    const scope = { periodId: url.get('groupPeriod')!, groupId: sample.g.id, payerId: url.get('payerId')! };
    const address = path + '?' + new URLSearchParams(scope);
    const read = async () => {
      const r = await request(actor, 'GET', address);
      expect(r.status).toBe(200);
      expect(r.body.visible).toBe(100);
      return r.body;
    };
    const before = await read();
    const table = page.getByRole('table', { name: '应算人员' });
    const original = await table.innerText();
    const query = page.getByRole('button', { name: '清点应算人员' });
    const hint = page.getByText('请重新清点并核对当前名单和批次后再办理');
    const action = page.getByRole('button', { name: step === 'swap' ? '冻结名单' : '取消本批', exact: true });
    await expect(action).toBeEnabled();
    if (step === 'swap') {
      for (const { assignment, expectedVersion, to } of sample.exchange) {
        await postAwardFixture(actor, 'payroll/assignments/' + assignment + '/membership', {
          expectedVersion,
          from: '2025-01-01',
          basis: '更正归组',
          shares: [{ groupId: to, percent: '100' }],
        });
      }
    } else {
      await postAwardFixture(actor, endpoint, {
        ...scope,
        action: 'cancel',
        expectedVersion: before.current,
      });
      const next = await read();
      await postAwardFixture(actor, endpoint, { ...scope, action: 'freeze', preview: next.preview });
    }
    const after = await read();
    expect(after.preview).not.toBe(before.preview);
    if (step === 'restart') expect(after.current).not.toBe(before.current);
    const check = async (event: 'focus' | 'visibilitychange' | 'pageshow' | 'timer' | 'query') => {
      const reply = page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === path &&
          r.request().method() === 'GET' &&
          new URL(r.url()).searchParams.has('groupId') &&
          r.ok(),
        { timeout: 25000 },
      );
      if (event === 'query') await query.press('Enter');
      else if (event !== 'timer')
        await page.evaluate((type) => {
          const target = type === 'visibilitychange' ? document : window;
          target.dispatchEvent(new Event(type));
        }, event);
      const r = await reply;
      expect(new URL(r.url()).searchParams.get('passive')).toBe(String(event !== 'query'));
      expect((await r.json()).preview).toBe(after.preview);
      if (event !== 'query') {
        await expect(hint).toBeVisible();
        await expect(action).toHaveCount(0);
        expect(await table.innerText()).toBe(original);
      }
    };
    if (step === 'swap') {
      await check('timer');
      await page.getByRole('link', { name: '下一页' }).press('Enter');
      await expect(page.getByText('第 2 页')).toBeVisible();
      await expect(action).toHaveCount(0);
      await expect(hint).toBeVisible();
    } else {
      await check('focus');
      await check('visibilitychange');
      await check('pageshow');
      expect((await read()).current).toBe(after.current);
    }
    await check('query');
    await expect(action).toBeEnabled();
    await expect(hint).toHaveCount(0);
    console.log('328 两会话复核通过', step);
  } finally {
    await ctx.close();
  }
}

export async function rosterMenu328(initial: Page, zoomed: boolean) {
  test.setTimeout(360000);
  const browser = zoomed ? await nativeZoomBrowser(true) : undefined;
  const page = browser?.page ?? initial;
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  const link = (name: string) => page.getByRole('link', { name, exact: true });
  const tag = '名单' + randomUUID().slice(0, 5);
  const choose = async (selector: string, name: string) => {
    await page.locator(selector).click();
    await page.getByRole('option', { name, exact: true }).click();
  };
  const capture = async (file: string) => {
    const dest = test.info().outputPath(file);
    if (browser) await captureDesktopWindow(page, dest, 1280, 900);
    else await page.screenshot({ path: dest });
  };
  try {
    await signIn(page);
    if (browser) {
      await calibrateDesktopWindow(page);
      await browser.setZoom(2);
    } else await page.setViewportSize({ width: 1440, height: 900 });
    console.log(
      '328 Chromium',
      page.context().browser()?.version(),
      await page.evaluate(() => [outerWidth, outerHeight, innerWidth, innerHeight, devicePixelRatio]),
    );
    const sample = await censusSample(page, tag, !zoomed);
    await openDesk(page);
    await expect(link('整组工资核算')).toBeVisible();
    await capture('desk328.png');
    await link('整组工资核算').press('Enter');
    await choose('#group-period', '2025-07');
    await choose('#group-payer', sample.employer);
    await choose('#group-choice', sample.name);
    const query = button('清点应算人员');
    await expect(page.locator('#group-choice')).toHaveText(sample.name);
    await expect(query).toBeEnabled();
    await expect(page.locator('#group-choice')).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(query).toBeFocused();
    await page.keyboard.press('Shift+Tab');
    await page.keyboard.press('Enter');
    await expect(page.getByRole('listbox')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('#group-choice')).toBeFocused();
    if (browser) {
      await browser.setZoom(1);
      await browser.setZoom(2);
      await expect(page.locator('#group-period')).toHaveText('2025-07');
      await expect(page.locator('#group-payer')).toHaveText(sample.employer);
      await expect(page.locator('#group-choice')).toHaveText(sample.name);
      await expect(page.locator('#group-choice')).toBeFocused();
    }
    await query.press('Enter');
    const title = page.getByRole('heading', { name: '可见 100 人 · 101 岗' });
    await expect(title).toBeVisible({ timeout: 12000 });
    const body = page.getByRole('region', { name: '整组工资核算正文' });
    await expect(body).toBeVisible();
    const rows = body.getByRole('table', { name: '应算人员' }).locator('tbody tr');
    await expect(rows).toHaveCount(20);
    const layout = await body.evaluate((e) => {
      const bounded = getComputedStyle(e).overflowY === 'auto';
      const root = bounded ? e : document.scrollingElement!;
      return {
        bounded,
        width: innerWidth,
        scrollable: root.scrollHeight > root.clientHeight,
        extraWidth: Math.max(
          e.scrollWidth - e.clientWidth,
          document.documentElement.scrollWidth - innerWidth,
        ),
      };
    });
    console.log('328 名单滚动', layout);
    expect(layout.bounded).toBe(layout.width > 640);
    expect(layout.scrollable).toBeTruthy();
    expect(layout.extraWidth).toBeLessThanOrEqual(1);
    await capture('group328.png');
    await body.hover();
    await page.mouse.wheel(0, 5000);
    await expect(rows.last()).toBeInViewport();
    await page.mouse.wheel(0, -5000);
    await expect(query).toBeInViewport();
    if (!zoomed) await refresh328(page, sample, 'swap');
    await link('下一页').press('Enter');
    await expect(page.getByText('第 2 页')).toBeVisible();
    const employee = rows.first().getByRole('link');
    const label = await employee.innerText();
    await employee.press('Enter');
    await expect(body.getByText(/发薪日 2025-07-25/).first()).toBeVisible();
    await link('返回名单').press('Enter');
    await expect(page.getByText('第 2 页')).toBeVisible();
    await expect(link(label)).toBeFocused();
    await button('冻结名单').press('Enter');
    await expect(page.getByText('已冻结应算人员名单')).toBeVisible({ timeout: 20000 });
    if (!zoomed) await restricted328(page, sample);
    const summary = page.getByText('冻结记录', { exact: true });
    await expect(summary).toBeVisible();
    // A link from the collapsed list can steal the first Enter while
    // the native disclosure opens and the history read replaces it.
    await expect(summary.locator('..').locator('a')).toHaveCount(0);
    await summary.press('Enter');
    const current = page.getByRole('link', { name: /当前版/ });
    await expect(current).toBeVisible();
    await expect(summary).toBeFocused();
    await current.focus();
    await expect(current).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/[?&]rosterVersion=/);
    await expect(page.getByRole('heading', { name: '2025-07 冻结时的名单' })).toBeVisible();
    await expect(title).toBeVisible();
    await link('返回本次清点').press('Enter');
    await expect(page.getByText('第 2 页')).toBeVisible();
    await expect(page.getByRole('link', { name: /当前版/ })).toBeFocused();
    if (!zoomed) await refresh328(page, sample, 'restart');
    await button('取消本批').press('Enter');
    await expect(page.getByText('已取消本批，原名单仍可查阅')).toBeVisible({ timeout: 20000 });
    await expect(button('冻结名单')).toHaveCount(0);
    await query.press('Enter');
    await expect(button('冻结名单')).toBeVisible();
    await link('返回工资工作台').press('Enter');
    await expect(link('整组工资核算')).toBeFocused();
  } finally {
    try {
      await browser?.setZoom(1);
    } finally {
      await browser?.close();
    }
  }
}
async function restricted328(manager: Page, sample: Awaited<ReturnType<typeof censusSample>>) {
  const login = 'supervisor328-' + randomUUID().slice(0, 7);
  const session = (await request(manager, 'GET', '/api/v1/session')).body;
  const command = (operation: string, body: object) =>
    postAwardFixture(manager, 'access/commands', {
      instanceId: session.instanceId,
      requestId: randomUUID(),
      operation,
      ...body,
    });
  const subject = (
    await command('account.create', {
      login,
      owner: session.instanceId,
      displayName: '主管甲',
      password: 'admin1234567',
    })
  ).target;
  const instance = session.instanceId;
  const ids = sample.first20;
  for (const id of [instance, session.subjectId, subject, ...ids]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  const people = "ARRAY['" + ids.join("','") + "']::uuid[]";
  // This actor can read 20 employees' appointments. Only the first
  // 19 names and numbers are authorized independently by the directory.
  const namedPeople = "ARRAY['" + ids.slice(0, 19).join("','") + "']::uuid[]";
  database()(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
      SELECT '${instance}','${subject}','read',person,ARRAY['arrangement','basis'] FROM unnest(${people}) persons(person);
      INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
      VALUES('${instance}','${subject}',gen_random_uuid(),'read','directory',${namedPeople},ARRAY['name','number']);
      INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
      FROM access.subject_grant WHERE principal_id='${session.subjectId}' AND action IN ('legalentity.read','legalpurpose.check');`);
  const role = (
    await command('role.add', {
      version: {
        kind: 'role',
        name: login + '薪资组查阅',
        effectiveOn: '1900-01-01',
        actions: ['payroll.read'],
      },
      newScope: { kind: 'scope', name: '按计薪归属', targetKind: 'payroll_attribution', targetId: instance },
      newFields: { kind: 'fields', name: '工资金额', readFields: ['amount'] },
    })
  ).target;
  const grant = (
    await command('grant.issue', {
      subject,
      role,
      configId: role,
      source: 'duty',
      attribution: {
        payer: { id: sample.g.employerId },
        definition: { id: sample.g.definitionId },
        groups: [{ id: sample.g.id }],
      },
    })
  ).target;
  const ctx = await manager
    .context()
    .browser()!
    .newContext({ baseURL: new URL(manager.url()).origin, viewport: { width: 1440, height: 900 } });
  try {
    const actor = await ctx.newPage();
    await signIn(actor, login);
    await openDesk(actor);
    await actor.getByRole('link', { name: '整组工资核算', exact: true }).press('Enter');
    for (const [id, value] of [
      ['group-period', '2025-07'],
      ['group-payer', sample.employer],
      ['group-choice', sample.name],
    ]) {
      await actor.locator('#' + id).click();
      await actor.getByRole('option', { name: value, exact: true }).click();
    }
    await actor.getByRole('button', { name: '清点应算人员' }).click();
    const summary = actor.getByRole('heading', { name: '可见 20 人 · 21 岗' });
    await expect(summary).toBeVisible({ timeout: 12000 });
    await expect(actor.getByText('冻结名单', { exact: true })).toHaveCount(0);
    await expect(actor.getByText('冻结记录', { exact: true })).toHaveCount(0);
    const archives = actor.waitForResponse((r) => {
      const url = new URL(r.url());
      return url.pathname === '/api/v1/payroll/group-runs' && url.searchParams.get('archives') === 'true';
    });
    await actor.getByRole('button', { name: '查看归档记录' }).press('Enter');
    const stored = await archives;
    expect(stored.status()).toBe(200);
    const past = await stored.json();
    expect(past.versions ?? []).toEqual([]);
    await expect(actor.getByText('没有可查的归档批次')).toBeVisible();
    await expect(actor.getByRole('button', { name: '恢复原批查阅' })).toHaveCount(0);
    await actor.getByRole('button', { name: '收起归档记录' }).press('Enter');
    await expect(actor.getByRole('link', { name: '下一页' })).toHaveCount(0);
    const address = actor.url();
    const table = actor.getByRole('table', { name: '应算人员' });
    await expect(table.locator('tbody tr')).toHaveCount(20);
    await expect(table.getByRole('link', { name: '获权人员', exact: true })).toHaveCount(1);
    await expect(table).toContainText(sample.tag + '019');
    await expect(table).not.toContainText(sample.tag + '020');
    await expect(table).not.toContainText(/[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}/);
    await actor.screenshot({ path: test.info().outputPath('supervisor328.png') });
    const high = new URL(address);
    high.searchParams.set('rosterPage', '5');
    await actor.goto(high.href);
    await expect(summary).toBeVisible();
    await expect(table).toHaveCount(0);
    await actor.getByRole('link', { name: '返回第一页' }).press('Enter');
    await expect(table.locator('tbody tr')).toHaveCount(20);
    await expect(actor.getByText('冻结名单', { exact: true })).toHaveCount(0);
    await command('grant.revoke', { subject, id: grant, revision: 1 });
    await actor.evaluate(() => window.dispatchEvent(new Event('focus')));
    await expect(summary).toHaveCount(0);
    await expect(table).toHaveCount(0);
    await actor.goto(address);
    await expect(actor.getByRole('button', { name: '退出', exact: true })).toBeVisible();
    await expect(actor.getByText(sample.name, { exact: true })).toHaveCount(0);
    await expect(summary).toHaveCount(0);
    await expect(table).toHaveCount(0);
  } finally {
    await ctx.close();
  }
}
