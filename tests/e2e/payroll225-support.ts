import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { entry, postAwardFixture, grantPay, preparePay } from './compensation214-support';
import { request } from './dated-object-support';
import { ensureEmployeePolicy } from './hire-fixture';

export async function declarePayer(page: Page, employer: string) {
  const path = 'legal-entities/' + employer + '/purposes';
  const prev = await request(page, 'GET', '/api/v1/' + path);
  await postAwardFixture(page, path, {
    expectedVersion: prev.body.version,
    row: { id: randomUUID(), role: 'payroll', kind: 'declaration', from: entry, basis: '薪资责任声明' },
  });
}
export async function readySingleCalendar(
  page: Page,
  sample: { employerId: string; assignment: string },
  month: string,
  annual: boolean,
  memberFrom = entry,
): Promise<{ id: string; definitionId: string; employerName: string; definitionName: string; code: string; periodId: string }> {
  await declarePayer(page, sample.employerId);
  const group = await postAwardFixture(page, 'payroll/groups', {
    code: 'T' + randomUUID().slice(0, 8),
    name: '单组月薪',
    employerId: sample.employerId,
    from: entry,
    basis: annual ? 'CALENDAR' : 'WEEKDAYS',
    payDay: 10,
  });
  await postAwardFixture(page, 'payroll/assignments/' + sample.assignment + '/membership', {
    from: memberFrom,
    basis: '聘任通知',
    shares: [{ groupId: group.id, percent: '100' }],
  });
  const calendar = await postAwardFixture(page, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  return { ...group, periodId: calendar.periodId };
}

export async function addSecondaryPost(
  page: Page, main: { assignment: string; jobId: string; departmentId: string }, day: string, gradeId: string,
) {
  const root = 'assignments/' + main.assignment;
  await ensureEmployeePolicy(page, 'secondary', day);
  const head = await request(page, 'GET', '/api/v1/' + root + '?businessAt=' + day);
  const side = (
    await postAwardFixture(page, root + '/additional-assignments', {
      expectedSourceVersion: head.body.sourceVersion,
      from: day,
      parallel: false,
      job: main.jobId,
      department: main.departmentId,
      notice: 'JS-47',
    })
  ).assignment as string;
  const sideHead = await request(page, 'GET', '/api/v1/assignments/' + side + '?businessAt=' + day);
  await postAwardFixture(page, 'assignments/' + side + '/grade-records', {
    expectedSourceVersion: sideHead.body.sourceVersion,
    grade: gradeId,
    businessDate: day,
    notice: 'JS-47 职级',
  });
  const actor = (await request(page, 'GET', '/api/v1/session')).body;
  grantPay(actor.instanceId, actor.subjectId, side, ['read', 'history', 'first', 'use']);
  return side;
}

export async function twoPosts(page: Page, options: {name?:string; sideStart?:string; sideAmount?:string; menuAwards?:boolean} = {}) {
  const name = options.name ?? '许澄',
    main = await preparePay(page, { name, deferRateChange: true, minimum: '2000', guidance: '8000',
      arrival: options.menuAwards ? '2027-04-01' : undefined });
  await declarePayer(page, main.employerId);
  const day = options.sideStart ?? '2027-04-21';
  const side = await addSecondaryPost(page, main, day, main.gradeId);
  if (!options.menuAwards) {
    await seedAward(page, main.assignment, main.planId, '2027-04-01', '8000');
    await seedAward(page, side, main.planId, day, options.sideAmount ?? '2200');
  }
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: main.componentId,
    purpose: 'BASE_PAY',
    item: 'BASIC',
    from: entry,
    frequency: 'MONTH',
    factor: 1,
    expectedRevision: '',
  });
  return { ...main, side };
}

export async function seedAward(
  page: Page,
  assignment: string,
  planId: string,
  day: string,
  amount: string,
  action = 'FIRST',
) {
  const root = 'compensation/assignments/' + assignment + '/base-pay';
  const q = await request(
    page,
    'GET',
    '/api/v1/' + root + '/context?businessAt=' + day + '&planId=' + planId,
    undefined,
    undefined,
    { 'X-Base-Pay-Format': '4' },
  );
  expect(q.status, q.body.message).toBe(200);
  return postAwardFixture(page, root, {
    action,
    effectiveDate: day,
    expectedVersion: q.body.version,
    planId,
    componentId: q.body.selectedBasis.componentId,
    basisToken: q.body.selectedBasis.token,
    amount,
    reason: '个人工资决定',
  });
}

export async function openDesk(page: Page) {
  const drawer = page.getByRole('button', { name: '打开导航', exact: true });
  if (await drawer.isVisible()) {
    await drawer.click();
    const nav = page.locator('#navigation-drawer'),
      app = nav.getByRole('button', { name: '工资', exact: true });
    if ((await app.getAttribute('aria-expanded')) !== 'true') await app.click();
    const section = nav.getByRole('button', { name: '工资核算', exact: true });
    if ((await section.getAttribute('aria-expanded')) !== 'true') await section.click();
    await nav.getByRole('button', { name: '工资工作台', exact: true }).click();
  } else {
    await page.getByRole('button', { name: '切换应用', exact: true }).click();
    await page.getByRole('menuitem', { name: '工资', exact: true }).click();
  }
  await expect(page.getByRole('heading', { name: '工资工作台', exact: true })).toBeVisible();
}

export async function payrollMenu(page: Page, label: string) {
  const section = label === '工资工作台' || label === '一次计薪输入' ? '工资核算' : '工资配置';
  const drawer = page.getByRole('button', { name: '打开导航', exact: true });
  let target = page.getByRole('menuitem', { name: label, exact: true });
  // Native zoom can change the viewport before the navigation renders its drawer.
  if (await page.evaluate(() => innerWidth < 900)) await expect(drawer).toBeVisible();
  if (await drawer.isVisible()) {
    await drawer.click();
    const nav = page.locator('#navigation-drawer'),
      app = nav.getByRole('button', { name: '工资', exact: true });
    if ((await app.getAttribute('aria-expanded')) !== 'true') await app.click();
    const group = nav.getByRole('button', { name: section, exact: true });
    if ((await group.getAttribute('aria-expanded')) !== 'true') await group.click();
    target = nav.getByRole('button', { name: label, exact: true });
  } else {
    if (!(await page.getByRole('button', { name: section, exact: true }).isVisible())) {
      await page.getByRole('button', { name: '切换应用', exact: true }).click();
      await page.getByRole('menuitem', { name: '工资', exact: true }).click();
    }
    await page.getByRole('button', { name: section, exact: true }).click();
  }
  if (label === '工资工作台' && new URL(page.url()).pathname !== '/payroll/workbench') {
    // Keep focus on the selected item while the native zoom drawer expands.
    await expect(target).toBeVisible();
    // Let the menu finish opening before its own focus manager runs.
    // The actionability check does not click the item.
    await target.click({ trial: true });
    await target.focus();
    await expect(target).toBeFocused();
    const [request] = await Promise.all([
      page.waitForRequest(request => {
        const url = new URL(request.url());
        return new URL(page.url()).pathname === '/payroll/workbench'
          && request.method() === 'GET' && url.pathname === '/api/v1/payroll/workbench'
          && !url.searchParams.has('assignment') && url.searchParams.get('passive') !== 'true';
      }, { timeout: 30_000 }),
      target.press('Enter'),
    ]);
    expect((await request.response())?.status()).toBe(200);
  } else {
    await target.click();
  }
  await expect(page.getByRole('heading', { level: 1, name: label, exact: true })).toBeVisible();
}
type ReadGateMatch = { path: string; method: 'GET' | 'POST'; query?: Record<string, string | null>; keyword?: string };
type ReadGate = {
  match: ReadGateMatch;
  wait: Promise<void>;
  release: () => void;
  taken?: boolean;
  status?: number;
  returned?: boolean;
};
type ReadGateWindow = Window & { payrollReadGates: Map<string, ReadGate> };
export async function installPayrollReadGates(page: Page) {
  // Let the browser's real authenticated fetch go all the way to Go. Hold
  // only the delivery to the app, so several reads can be released in order.
  await page.addInitScript(() => {
    const gates = (window as ReadGateWindow).payrollReadGates = new Map<string, ReadGate>();
    const fetch = window.fetch.bind(window);
    window.fetch = async (input, init) => {
      const url = new URL(input instanceof Request ? input.url : String(input), location.origin);
      const method = init?.method ?? (input instanceof Request ? input.method : 'GET');
      let selected: ReadGate | undefined;
      for (const gate of gates.values()) {
        const match = gate.match;
        if (gate.taken || match.path !== url.pathname || match.method !== method ||
          Object.entries(match.query ?? {}).some(([name, value]) => url.searchParams.get(name) !== value)) continue;
        if (match.keyword !== undefined) {
          const copy = new Request(input instanceof Request ? input.clone() : input, init);
          if ((await copy.json()).keyword !== match.keyword) continue;
        }
        if (gate.taken) continue;
        gate.taken = true;
        selected = gate;
        break;
      }
      const response = await fetch(input, init);
      if (selected) {
        selected.status = response.status;
        await selected.wait;
        selected.returned = true;
      }
      return response;
    };
  });
}
export async function holdPayrollReply(page: Page, match: ReadGateMatch) {
  const id = randomUUID();
  await page.evaluate(({ id, match }) => {
    let release!: () => void;
    const wait = new Promise<void>(resolve => { release = resolve; });
    (window as ReadGateWindow).payrollReadGates.set(id, { match, wait, release });
  }, { id, match });
  return {
    reachedGo: () => expect.poll(() => page.evaluate(id => (window as ReadGateWindow).payrollReadGates.get(id)?.status, id)).toBe(200),
    returnToPage: () => page.evaluate(id => { (window as ReadGateWindow).payrollReadGates.get(id)?.release(); }, id),
    returned: () => expect.poll(() => page.evaluate(id => (window as ReadGateWindow).payrollReadGates.get(id)?.returned, id)).toBe(true),
  };
}

type PeriodWrite = Window & { payrollPeriodWrite?: { links: string[]; wentBack: boolean } };
export async function watchPayrollPeriodWrite(page: Page, period: string, goBack = false) {
  // Observe the native URL write before any later React commit. For the
  // interrupted variant, use actual browser history to cancel that visit.
  await page.evaluate(({ period, goBack }) => {
    const push = history.pushState, browser = window as PeriodWrite;
    delete browser.payrollPeriodWrite;
    history.pushState = function (...args) {
      push.apply(this, args);
      if (new URLSearchParams(location.search).get('period') !== period) return;
      history.pushState = push;
      const observation = {
        links: Array.from(document.querySelectorAll<HTMLAnchorElement>('a[data-object-link]'), link => link.href),
        wentBack: false,
      };
      browser.payrollPeriodWrite = observation;
      if (goBack) {
        window.addEventListener('popstate', () => { observation.wentBack = true; }, { once: true });
        history.back();
      }
    };
  }, { period, goBack });
  return () => page.evaluate(() => (window as PeriodWrite).payrollPeriodWrite);
}

export async function returnDuringPayrollPeriodChange(page: Page, period: string, choose: () => Promise<void>) {
  const previous = page.url();
  const slowdown = await page.context().newCDPSession(page);
  try {
    await slowdown.send('Emulation.setCPUThrottlingRate', { rate: 6 });
    const observe = await watchPayrollPeriodWrite(page, period, true);
    await choose();
    await expect.poll(async () => (await observe())?.wentBack).toBe(true);
    expect((await observe())?.links).toEqual([]);
    await expect(page).toHaveURL(previous);
  } finally {
    await slowdown.send('Emulation.setCPUThrottlingRate', { rate: 1 });
    await slowdown.detach();
  }
}

export async function deskRow(page: Page, name: string, id: string, month = '2027-04', observeDetail?: () => Promise<void>) {
  await payrollMenu(page, '工资工作台');
  const period = page.getByRole('combobox', { name: '工资期', exact: true });
  await expect(period).toHaveText(/\d{4}-\d{2}/, { timeout: 30_000 });
  await expect(page).toHaveURL(url => !!url.searchParams.get('period'), { timeout: 30_000 });
  if ((await period.textContent()) !== month) {
    await period.click();
    const option = page.getByRole('option', { name: month, exact: true });
    const periodId = await option.getAttribute('data-value');
    expect(periodId).toBeTruthy();
    const loaded = page.waitForResponse((response) => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.pathname === '/api/v1/payroll/workbench' &&
        url.searchParams.get('period') === periodId && !url.searchParams.has('assignment');
    }, { timeout: 30_000 });
    await option.click();
    const response = await loaded;
    expect(response.status()).toBe(200);
    expect((await response.json()).period).toBe(periodId);
    await expect(page).toHaveURL(url => url.searchParams.get('period') === periodId);
  }
  await expect(period).toHaveText(month, { timeout: 30_000 });
  const search = page.getByLabel('姓名或人员编号');
  await search.fill(name);
  await search.press('Enter');
  const link = page.locator('a[data-object-link][href*="' + id + '"]');
  await expect(link).toBeVisible({ timeout: 30_000 });
  await expect(async () => {
    const href = await link.getAttribute('href');
    const current = new URL(page.url());
    const target = new URL(href!, current);
    expect(current.searchParams.get('ref')).toBeTruthy();
    expect(target.searchParams.get('ref')).toBe(current.searchParams.get('ref'));
    expect(target.searchParams.get('period')).toBe(current.searchParams.get('period'));
    expect(target.searchParams.get('assignment')).toBe(id);
  }).toPass({ timeout: 30_000 });
  await link.focus();
  await expect(link).toBeFocused();
  // The detail request starts on Enter, after the separate menu, period
  // and authorized list queries have completed.
  await Promise.all([observeDetail?.(), link.press('Enter')]);
  await expect(page).toHaveURL(new RegExp('assignment=' + id));
  await expect(page.getByRole('heading', { name: /本期(基本)?工资输入/ })).toBeVisible();
}
