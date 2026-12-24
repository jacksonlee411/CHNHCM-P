import { bonusAuthorities, loseBonusReply, verifyGrantReceipt, loseOldGrant, separateGrant, checkGrantRights } from './bonus-authority-support';
import { openDesk, addSecondaryPost, deskRow, readySingleCalendar, returnDuringPayrollPeriodChange, installPayrollReadGates, holdPayrollReply } from './payroll225-support';
import { randomUUID } from 'node:crypto';
import { writeFileSync } from 'node:fs';
import { expect, test, type Page } from './fixtures';
import { ensureEmployeePolicy, ensureTestRecruitRule, clearTestRecruitRule, seed, signIn } from './hire-fixture';
import { openPersonnel, openRegister } from './app-navigation';
import { grantPay, openPay, postAwardFixture, prepareTerm, entry } from './compensation214-support';
import { seed308 } from './staffing308-support';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { grantPayrollGroup, publishPayrollGroupRole } from './payroll-attribution-workflow';

test.afterEach(async ({ browser, baseURL }, info) => clearTestRecruitRule(browser, baseURL, info));

async function shellLayout(page: Page) {
  return page.evaluate(() => {
    const header = document.querySelector<HTMLElement>('.app-header')!;
    const controls = document.querySelector<HTMLElement>('.list-control')!;
    return {
      theme: getComputedStyle(header).backgroundColor,
      controlsTop: Math.round(controls.getBoundingClientRect().top),
    };
  });
}
async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label, exact: true }).click();
  await page.getByRole('option', { name: option, exact: false }).click();
}
async function delayRead(page: Page, matches: (url: URL) => boolean) {
  let intercepted!: () => void;
  const started = new Promise<void>((resolve) => {
    intercepted = resolve;
  });
  let release!: () => void;
  const ready = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(
    matches,
    async (route) => {
      intercepted();
      const response = await route.fetch();
      await ready;
      await route.fulfill({ response });
    },
    { times: 1 },
  );
  return { started, release, response: page.waitForResponse((response) => matches(new URL(response.url()))) };
}
async function fixture(page: Page, annual: boolean, bonus = false,
  makeTerm?: (page: Page, grade: Awaited<ReturnType<typeof seed308>>, name: string) => ReturnType<typeof prepareTerm>) {
  const name = (annual ? '试算年薪' : '试算月薪') + randomUUID().slice(0, 6);
  const grade = await seed308(page, 'grade');
  const term = makeTerm ? await makeTerm(page, grade, name) : await prepareTerm(page, grade.id, name);
  const who = (await request(page, 'GET', '/api/v1/session')).body;
  grantPay(who.instanceId, who.subjectId, term.assignment, [
    'read',
    'history',
    'first',
    'adjust',
    'correct',
    'withdraw',
    'use',
  ]);
  const frequency = annual ? 'YEAR' : 'MONTH',
    unit = 'PER_' + frequency;
  const rate = await postAwardFixture(page, 'compensation/grade-rates', {
    action: 'CREATE',
    gradeId: grade.id,
    currency: 'CNY',
    frequency,
    unit,
    effectiveDate: entry,
    changes: annual
      ? { form: 'FIXED', amount: bonus ? '180000' : '100000' }
      : { form: 'RANGE', minimum: '5000', maximum: '10000', guidance: '7500' },
  });
  const basic = {
    id: randomUUID(),
    code: 'BASIC',
    name: '基本工资',
    nature: 'BASIC',
    method: 'GRADE_RATE',
    currency: 'CNY',
    frequency,
    unit,
    precision: 2,
    rates: [{ gradeId: grade.id, rateId: rate.objectId }],
  };
  const target = {
    id: randomUUID(),
    code: 'BONUS',
    name: '年度目标奖金',
    nature: 'BONUS',
    method: 'PERCENT',
    currency: 'CNY',
    frequency: 'YEAR',
    unit: 'PER_YEAR',
    precision: 2,
    baseId: basic.id,
    percent: '12.50',
    rounding: 'HALF_UP',
  };
  const plan = await postAwardFixture(page, 'compensation/plans', {
    action: 'CREATE',
    code: 'T' + randomUUID().slice(0, 8),
    effectiveDate: entry,
    changes: {
      name,
      scope: bonus ? { mode: 'SELECTED', choices: [{ dimension: 'grade', id: grade.id }] } : { mode: 'ENTERPRISE' },
      components: bonus ? [basic, target] : [basic],
    },
  });
  return { ...term, who, gradeId: grade.id, rate, planId: plan.objectId, basicComponent: basic.id, bonusComponent: target.id };
}
test('223 按住工资菜单时补到的薪酬权限保留点击位置', async ({ page }) => {
  let release!: () => void;
  const held = new Promise<void>(resolve => { release = resolve; });
  await page.route('**/api/v1/compensation/access', async route => {
    const response = await route.fetch();
    await held;
    await route.fulfill({ response });
  });
  try {
    await signIn(page);
    const switchApp = page.getByRole('button', { name: '切换应用', exact: true });
    await switchApp.click();
    const payroll = page.getByRole('menuitem', { name: '工资', exact: true });
    const compensation = page.getByRole('menuitem', { name: '薪酬管理', exact: true });
    await expect(payroll).toBeVisible();
    await expect(compensation).toHaveCount(0);
    const point = await payroll.evaluate(element => {
      const { x, y, width, height } = element.getBoundingClientRect();
      return { x: x + width / 2, y: y + height / 2 };
    });
    await page.mouse.move(point.x, point.y);
    await page.mouse.down();
    release();
    await expect(compensation).toBeVisible();
    expect(await page.evaluate(({ x, y }) => document.elementFromPoint(x, y)?.closest('[role="menuitem"]')?.textContent, point)).toBe('工资');
    await page.mouse.up();
    await expect(page).toHaveURL(/\/payroll\/workbench$/);
    await expect(page.getByRole('heading', { name: '工资工作台', exact: true })).toBeVisible();
    await switchApp.click();
    const reopened = await page.getByRole('menuitem').allTextContents();
    expect(reopened.indexOf('薪酬管理')).toBeGreaterThanOrEqual(0);
    expect(reopened.indexOf('工资')).toBeGreaterThan(reopened.indexOf('薪酬管理'));
  } finally {
    release();
  }
});
for (const annual of [false, true]) {
  test('223 ' + (annual ? '年薪原额与原生放大' : '月薪、原号查回与撤权'), async ({ page: initial }, info) => {
    test.setTimeout(180000);
    const zoom = annual ? await nativeZoomBrowser(!!process.env.CHNHCM_HEADED_ZOOM) : undefined;
    const page = zoom?.page ?? initial;
    try {
      await signIn(page);
      const term = await fixture(page, annual);
      await openPersonnel(page);
      const search = page.getByLabel('姓名或人员编号');
      await search.fill(term.name);
      await search.press('Enter');
      await page
        .locator('a[data-object-link][href*="/assignments/' + term.assignment + '"]')
        .first()
        .click();
      const job = page.getByRole('tab', { name: '职务信息', exact: true });
      await expect(job).toHaveAttribute('aria-selected', 'true');
      await page.getByRole('tab', { name: '薪酬', exact: true }).press('Enter');
      if (zoom) {
        await calibrateDesktopWindow(page);
        await zoom.setZoom(2);
      }
      await page.getByRole('button', { name: '首次定薪', exact: true }).click();
      await page.getByLabel('生效日期').fill(annual ? '2027-04-11' : '2027-02-15');
      await choose(page, '薪酬计划', term.name);
      await expect(page.getByText('生效日制度', { exact: true })).toBeVisible();
      if (!annual) await page.getByLabel('个人基本工资（元/月）').fill('5000');
      await page.getByRole('button', { name: '保存', exact: true }).click();
      await expect(page.getByText('已保存', { exact: true })).toBeVisible();
      await expect(page.locator('#pay-award-form')).toHaveCount(0);
      await expect(page.getByText(/第 \d+ 版 · 申请号/)).toHaveCount(0);
      await expect(page.getByRole('button', { name: /下发|补拉/ })).toHaveCount(0);
      await openPersonnel(page);
      await page.getByRole('grid').waitFor();
      const reference = await shellLayout(page);
      await openDesk(page);
      expect(await shellLayout(page)).toEqual(reference);
      const bounds = await page.evaluate(() => ({
        width: innerWidth,
        height: innerHeight,
        outerWidth,
        outerHeight,
        zoom: devicePixelRatio,
        clientWidth: document.documentElement.clientWidth,
        scrollWidth: document.documentElement.scrollWidth,
      }));
      expect([bounds.width, bounds.height]).toEqual(annual ? [640, 450] : [1440, 900]);
      expect(bounds.scrollWidth).toBe(bounds.clientWidth);
      console.log('223 ' + (annual ? '年薪' : '月薪') + ' ' + JSON.stringify(bounds));
      const month = annual ? '2027-04' : '2027-02';
      await page.getByRole('button', { name: '更多操作', exact: true }).press('Enter');
      await page.getByRole('menuitem', { name: '建立工资期', exact: true }).press('Enter');
      await page.getByLabel('工资月份').fill(month);

      await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
      await expect(page.getByRole('combobox', { name: '工资期', exact: true })).toContainText(month);
      await readySingleCalendar(page, term, month, annual);
      const findTerm = page.getByLabel('姓名或人员编号');
      await findTerm.fill(term.name);
      await findTerm.press('Enter');
      const rowLink = page.getByRole('link', { name: term.name, exact: true });
      await expect(page.locator('a[data-object-link]')).toHaveCount(1);
      await expect(rowLink).toHaveAttribute('href', /[?&]ref=/);
      await expect.poll(() => new URL(page.url()).searchParams.has('ref')).toBe(true);
      expect(page.url()).not.toContain(encodeURIComponent(term.name));
      await rowLink.press('Enter');
      await expect(page.getByRole('heading', { name: '本期基本工资输入' })).toBeVisible();
      await expect(page.getByText(/缺少生效日适用的工资项目映射/)).toBeVisible();
      await page.getByRole('link', { name: '建立项目映射' }).press('Enter');
      await expect(page.getByLabel('映射生效日期')).toHaveValue('1900-01-01');
      await page.getByRole('button', { name: '取消编辑' }).press('Enter');
      await expect(page.getByRole('link', { name: '建立项目映射' })).toBeFocused();
      await page.getByRole('link', { name: '建立项目映射' }).press('Enter');
      await page.getByLabel('原报价折算期数').fill(annual ? '12' : '1');
      await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
      const button = page.getByRole('button', { name: '执行试算', exact: true });
      await expect(button).toBeEnabled();
      await page.getByRole('button', { name: '返回工资工作台' }).press('Enter');
      await expect(rowLink).toBeFocused();
      await expect(findTerm).toHaveValue(term.name);
      if (!annual) {
        await page.route(
          '**/assignments/*/trials',
          async (route) => {
            const accepted = await route.fetch({
              headers: { ...(await route.request().allHeaders()), origin: new URL(page.url()).origin },
            });
            expect(accepted.status()).toBe(200);
            await route.abort('failed');
          },
          { times: 1 },
        );
        const [receipt] = await Promise.all([
          page.waitForResponse((r) => r.url().includes('/payroll/trial-receipts/')),
          button.press('Enter'),
        ]);
        expect(receipt.status()).toBe(200);
        await expect(page).toHaveURL(new RegExp('trial=' + (await receipt.json()).id));
      } else await button.press('Enter');
      const expected = annual ? '5,555.56 元' : '2,500.00 元';
      const amountIn = (label: string) =>
        page
          .locator('.object-detail-field')
          .filter({ has: page.getByText(label, { exact: true }) })
          .getByText(expected, { exact: true });
      const gross = amountIn('基本工资试算毛薪');
      await expect(gross).toBeVisible();
      await expect(amountIn('本段金额（显示到分）')).toBeVisible();
      await expect(page.getByText(new RegExp(annual ? '20 / 30' : '10 / 20'))).toBeVisible();
      await expect(page.getByRole('heading', { name: '试算结果' })).toBeFocused();
      await expect(page.getByRole('heading', { name: '试算结果' })).toBeInViewport();
      const proof = info.outputPath(annual ? 'annual-200.png' : 'monthly-100.png');
      if (annual) {
        const mask = await page.addStyleTag({ content: '.app-account-name {visibility:hidden!important}' });
        const cdp = await page.context().newCDPSession(page);
        try {
          const capture = await cdp.send('Page.captureScreenshot', {
            format: 'png',
            fromSurface: true,
            captureBeyondViewport: false,
          });
          const png = Buffer.from(capture.data, 'base64');
          expect(png.byteLength).toBeGreaterThan(4000);
          writeFileSync(proof, png);
        } finally {
          await cdp.detach();
          await mask.evaluate((el) => el.remove());
        }
      } else {
        await page.screenshot({ path: proof, mask: [page.locator('.app-account-name')] });
      }
      await info.attach('试算结果', { path: proof, contentType: 'image/png' });
      const scroll = page.getByRole('region', { name: '工资工作台正文' });
      await scroll.focus();
      await scroll.press('End');
      await expect
        .poll(() => scroll.evaluate((el) => el.scrollTop > 0 || el.scrollHeight <= el.clientHeight))
        .toBe(true);
      const link = page.getByRole('link', { name: '查看核定原件' });
      await link.press('Enter');
      await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
      await page.getByRole('button', { name: '返回工资试算' }).press('Enter');
      await expect(link).toBeFocused();
      await expect(gross).toBeVisible();
      await page.getByRole('button', { name: '取消试算', exact: true }).press('Enter');
      await expect(page.getByText('已取消', { exact: true }).first()).toBeVisible();
      if (!annual) {
        const sql = database();
        const actor = term.who.subjectId;
        try {
          sql(
            "UPDATE access.subject_grant SET read_fields=ARRAY[]::text[] WHERE action='payroll.read' AND principal_id='" +
              actor +
              "'",
          );
          // Stay on the open result. This also covers browsers which keep a
          // background tab focused and consequently emit no visibility event.
          await expect(page.getByText(expected, { exact: true })).toHaveCount(0, { timeout: 20000 });
          await expect(page.getByRole('alert').first()).toContainText('权限');
          await page.reload();
          await expect(page.getByText(expected, { exact: true })).toHaveCount(0);
        } finally {
          sql(
            "UPDATE access.subject_grant SET read_fields=ARRAY['amount'] WHERE action='payroll.read' AND principal_id='" +
              actor +
              "'",
          );
        }
      }
      if (zoom) await zoom.setZoom(1);
    } finally {
      await zoom?.close();
    }
  });
}

// Limit the disposable administrator's quote permission to the synthetic person.
// The ordinary employment, pay and payroll permissions are exercised throughout.
async function scopeQuoteToPerson(page: Page, person: string) {
  const { instanceId, subjectId } = (await request(page, 'GET', '/api/v1/session')).body;
  for (const id of [instanceId, subjectId, person]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  const sql = database(), grantId = randomUUID();
  const actor = `instance_id='${instanceId}' AND principal_id='${subjectId}'`;
  const quotes = `${actor} AND action='read_quote'`;
  const prior = sql(`SELECT coalesce(json_agg(g), '[]') FROM access.offer_grant g WHERE ${quotes}`);
  const change = (statement: string) => sql(`BEGIN;
    SELECT principal_id FROM access.policy_guard WHERE ${actor} FOR UPDATE;
    ${statement};
    UPDATE access.policy_guard SET policy_no=policy_no+1 WHERE ${actor};
    COMMIT`);
  const drop = `DELETE FROM access.offer_grant WHERE grant_id='${grantId}' AND ${quotes}`;
  const insert = `INSERT INTO access.offer_grant(instance_id,principal_id,grant_id,action,person_id)
    VALUES('${instanceId}','${subjectId}','${grantId}','read_quote','${person}')`;
  change(`DELETE FROM access.offer_grant WHERE ${quotes}; ${insert}`);
  return {
    revoke: () => change(drop),
    grant: () => change(insert),
    restore: () => change(`${drop}; INSERT INTO access.offer_grant
      SELECT * FROM json_populate_recordset(NULL::access.offer_grant,'${prior.replaceAll("'", "''")}')`),
  };
}

function offerPayCounts(instance: string, assignment: string): number[] {
  for (const id of [instance, assignment]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  const tables = [
    'compensation.award_revision', 'compensation.award_accepted_offer_source',
    'compensation.award_offer_confirmation',
    'compensation.award_receipt JOIN compensation.award_revision USING (instance_id, award_id, revision)',
    'compensation.award_delivery',
  ];
  const where = `instance_id='${instance}' AND assignment_id='${assignment}'`;
  const counts = tables.map(table => `(SELECT count(*) FROM ${table} WHERE ${where})`);
  counts.push(`(SELECT count(*) FROM payroll.adoption WHERE instance_id='${instance}' AND source_id='${assignment}')`);
  return JSON.parse(database()(`SELECT json_build_array(${counts.join(',')})`));
}

async function acceptedOfferHire(page: Page, day: string) {
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  const path = (tail: string) => page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith(tail));
  let offer = '', acceptance = '', hireAction = '', hireRevision = '';
  let quoteAccess!: Awaited<ReturnType<typeof scopeQuoteToPerson>>;
  try {
    const term = await fixture(page, false, false, async (p, grade, name) => {
      const sample = await seed(p, true, entry, { gradeId: grade.id, name, arrival: day });
      quoteAccess = await scopeQuoteToPerson(p, sample.id);
      await ensureTestRecruitRule(p, '2027-01-01', 'JobOnly');
      await openPersonnel(p);
      const search = p.getByLabel('姓名或人员编号');
      await search.fill(sample.name);
      await search.press('Enter');
      await p.locator('a[data-object-link]').filter({ hasText: sample.name }).first().press('Enter');
      await p.getByRole('link', { name: '招聘录用', exact: true }).press('Enter');
      await p.getByRole('link', { name: '发出录用', exact: true }).press('Enter');
      await expect(p.getByRole('heading', { name: '发出录用', exact: true })).toBeVisible();
      const text = (label: string) => p.getByRole('textbox', { name: new RegExp('^' + label) });
      const date = async (label: string, value: string) => {
        const input = text(label);
        await input.fill(value);
        await input.press('Tab');
      };
      await text('录用编号').fill('薪酬联验-' + sample.name);
      await date('约定到岗日', day);
      await date('安排起日', '2027-01-01');
      for (const [label, value] of [['用人单位', sample.employer], ['部门', sample.department], ['职务', sample.job]]) {
        await p.getByRole('combobox', { name: new RegExp('^' + label) }).fill(value);
        await p.getByRole('option', { name: value, exact: true }).click();
      }
      await text('报价金额').fill('4800.00');
      await text('报价币种').fill('CNY');
      await p.getByRole('combobox', { name: /计付频率/ }).click();
      await p.getByRole('option', { name: '按月', exact: true }).click();
      await date('业务日期', '2027-01-01');
      await text('办理依据').fill('合成书面月薪录用通知');
      await expect(button('保存')).toBeEnabled();
      const [issued] = await Promise.all([path('/recruiting/offers'), button('保存').press('Enter')]);
      expect(issued.status()).toBe(200);
      offer = (await issued.json()).id;
      await button('登记接受').press('Enter');
      await date('业务日期', '2027-01-03');
      await text('办理依据').fill('本人接受本录用及月薪约定');
      const [accepted] = await Promise.all([path('/offers/' + offer + '/changes'), button('保存').press('Enter')]);
      expect(accepted.status()).toBe(200);
      acceptance = (await accepted.json()).version;
      await expect(p.getByText('已接受', { exact: true })).toBeVisible();
      const gradeInput = p.getByRole('combobox', { name: '个人职级' });
      await gradeInput.fill(grade.name);
      const [handoff] = await Promise.all([
        p.waitForResponse(r => {
          const url = new URL(r.url());
          return url.pathname.endsWith('/hire-handoff') && url.searchParams.get('grade') === grade.id;
        }),
        p.getByRole('option', { name: grade.name, exact: true }).click(),
      ]);
      expect(handoff.status()).toBe(200);
      expect(await handoff.json()).toMatchObject({ canHire: true, binding: { grade: grade.id } });
      await expect(button('按录用办理入职')).toBeEnabled();
      const [response] = await Promise.all([path('/offers/' + offer + '/hire'), button('按录用办理入职').press('Enter')]);
      expect(response.status()).toBe(200);
      const hire = await response.json();
      hireAction = hire.action;
      hireRevision = hire.revision;
      await p.getByRole('link', { name: '查看入职任职' }).press('Enter');
      await expect(p).toHaveURL(url => url.pathname.endsWith('/assignments/' + hire.assignment));
      await expect(p.getByText(grade.name, { exact: true })).toBeVisible();
      return { ...sample, assignment: hire.assignment as string };
    });
    return { term, offer, acceptance, hireAction, hireRevision, quoteAccess };
  } catch (error) {
    quoteAccess?.restore();
    throw error;
  }
}

for (const scale of [1, 2]) {
  test('105 接受录用、实际定薪及工资原件 ' + scale * 100 + '%', async ({ page: initial }, info) => {
    test.setTimeout(240000);
    const zoom = scale === 2 ? await nativeZoomBrowser(true, 1440) : undefined;
    const page = zoom?.page ?? initial;
    page.setDefaultTimeout(30_000);
    const day = '2027-02-01', payDay = '2027-02-15';
    const reason = '本人接受四千八元月薪，定薪时核准专业职责增加二百元';
    const button = (name: string) => page.getByRole('button', { name, exact: true });
    const field = (name: string, screen: Page = page) => screen.locator('.object-detail-field').filter({ has: screen.getByText(name, { exact: true }) });
    const path = (tail: string) => page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith(tail));
    let quoteAccess: Awaited<ReturnType<typeof scopeQuoteToPerson>> | undefined;
    try {
      await signIn(page);
      if (zoom) {
        await calibrateDesktopWindow(page, 1440);
        await zoom.setZoom(2);
      }
      const hire = await acceptedOfferHire(page, day);
      quoteAccess = hire.quoteAccess;
      const { term, offer, acceptance, hireAction, hireRevision } = hire;
      await openPay(page, term);
      await button('首次定薪').press('Enter');
      await page.getByLabel('生效日期').fill(payDay);
      await choose(page, '薪酬计划', term.name);
      await expect(field('已接受录用报价')).toContainText('4,800.00');
      const payAmount = page.getByLabel('个人基本工资（元/月）');
      const retryComparison = button('重试报价比较');
      const [invalidAmount] = await Promise.all([path('/offer-comparison'), payAmount.fill('5000.001')]);
      expect(invalidAmount.status()).toBe(422);
      const diagnostic = await invalidAmount.json();
      expect(diagnostic).toMatchObject({ field: 'amount', message: '请输入符合本制度精度的非负数' });
      await expect(payAmount).toHaveAttribute('aria-invalid', 'true');
      await expect(payAmount).toHaveAccessibleDescription(diagnostic.message);
      await expect(button('保存')).toBeDisabled();
      await expect(retryComparison).toHaveCount(0);

      await payAmount.fill('5100');
      await expect(field('核定与报价差额')).toContainText('+300.00');
      await expect(payAmount).toHaveAttribute('aria-invalid', 'false');
      const explanation = page.getByLabel('差异确认理由');
      await button('保存').press('Enter');
      await expect(explanation).toBeFocused();
      await explanation.fill(reason);

      let saveRequests = 0;
      page.on('request', request => {
        if (request.method() === 'POST' && new URL(request.url()).pathname.endsWith('/base-pay')) saveRequests++;
      });
      await page.route('**/base-pay/offer-comparison', route => route.fulfill({
        status: 503, json: { code: 'SERVICE_ERROR', message: '报价比较暂时不可用' },
      }), { times: 1 });
      const [unavailable] = await Promise.all([path('/offer-comparison'), payAmount.fill('5000')]);
      expect(unavailable.status()).toBe(503);
      await expect(retryComparison).toBeEnabled();
      await expect(button('保存')).toBeDisabled();
      await expect(payAmount).toHaveValue('5000');
      await expect(explanation).toHaveValue(reason);
      const businessReason = page.getByLabel('业务原因');
      await businessReason.fill('到岗后按实际职责核定');
      await businessReason.press('Tab');
      await expect(retryComparison).toBeEnabled();
      const [recovered] = await Promise.all([path('/offer-comparison'), retryComparison.press('Enter')]);
      expect(recovered.status()).toBe(200);
      expect(recovered.request().postDataJSON()).toEqual(unavailable.request().postDataJSON());
      await expect(field('核定与报价差额')).toContainText('+200.00');
      await expect(field('本次实际核定')).toContainText('5,000.00');
      await expect(explanation).toHaveValue(reason);
      await expect(businessReason).toHaveValue('到岗后按实际职责核定');
      await expect(button('保存')).toBeEnabled();
      expect(saveRequests).toBe(0);
      const beforeSave = offerPayCounts(term.who.instanceId, term.assignment);
      expect(beforeSave).toEqual([0, 0, 0, 0, 0, 0]);
      const [posted] = await Promise.all([path('/base-pay'), button('保存').press('Enter')]);
      expect(posted.status()).toBe(200);
      expect(saveRequests).toBe(1);
      const { award, submissionId } = await posted.json();
      expect(award.offer.source).toMatchObject({offerId:offer, acceptedRevision:acceptance, hireAction, hireRevision});
      expect(award.offer.confirmation).toMatchObject({revision:award.revision, reason, difference:'200.00', operator:award.operator});
      await expect(page.getByText('已保存', { exact: true })).toBeVisible();
      await readySingleCalendar(page, term, '2027-02', false, day);
      await deskRow(page, term.name, term.assignment, '2027-02');
      await page.getByRole('link', { name: '建立项目映射' }).press('Enter');
      await page.getByLabel('原报价折算期数').fill('1');
      await button('保存').press('Enter');
      const [ran] = await Promise.all([path('/trials'), button('执行试算').press('Enter')]);
      expect(ran.status()).toBe(200);
      const trial = await ran.json(), line = trial.lines[0];
      expect(line).toMatchObject({awardId:award.awardId, revision:award.revision, amount:'5000.00', covered:10});
      expect(trial.calendar.denominator).toBe(20);
      expect(trial.gross).toBe('2500.00');
      await expect(page.getByText(/10 \/ 20/)).toBeVisible();
      await expect(page).toHaveURL(url => url.searchParams.get('trial') === trial.id);
      const trialBookmark = page.url();
      await page.getByText('查看采用依据', { exact: true }).press('Enter');
      await expect(field('工资原行号')).toBeVisible();
      await expect(field('工资原行号')).toContainText(trial.id + '/1');
      await expect(field('工资采用号')).toContainText(line.adoptionId);
      await expect(field('基本工资核定号')).toContainText(award.awardId);
      await expect(field('核定下发事件号')).toContainText(line.deliveryId);
      const original = page.getByRole('link', { name: '查看核定原件' });
      await original.press('Enter');
      await expect(field('个人基本工资')).toContainText('5,000.00');
      await expect(field('已接受录用报价')).toContainText('4,800.00');
      await expect(field('核定与报价差额')).toContainText('+200.00');
      await expect(field('差异确认人')).toContainText(award.operator);
      await expect(field('差异确认理由')).toContainText(reason);
      const awardBookmark = page.url();
      const acceptedLink = page.getByRole('link', { name: '查看接受时的录用' });
      await acceptedLink.press('Enter');
      await expect(page).toHaveURL(url => url.pathname.endsWith(offer) && url.searchParams.get('sourceVersion') === acceptance);
      await expect(page.getByText('已接受', { exact: true })).toBeVisible();
      await expect(field('录用报价')).toContainText('4800.00 · CNY · 按月');
      const offerBookmark = page.url();
      await page.getByRole('link', { name: '返回核定原件' }).press('Enter');
      await expect(page).toHaveURL(url => url.searchParams.get('awardRevision') === award.revision);
      await button('返回工资试算').press('Enter');
      await expect(original).toBeFocused();
      await expect(page).toHaveURL(url => url.searchParams.get('trial') === trial.id);
      quoteAccess.revoke();
      await original.press('Enter');
      await expect(field('个人基本工资')).toContainText('5,000.00');
      for (const label of ['已接受录用报价', '录用原件', '核定与报价差额', '差异确认人', '差异确认理由']) {
        await expect(field(label)).toHaveCount(0);
      }
      await expect(acceptedLink).toHaveCount(0);
      await expect(page.getByText(reason, {exact:true})).toHaveCount(0);
      await button('返回工资试算').press('Enter');
      await expect(page.getByText('2,500.00 元', { exact: true }).first()).toBeVisible();
      const bookmark = await page.context().newPage();
      try {
        await bookmark.goto(trialBookmark);
        await expect(bookmark.getByText('2,500.00 元', { exact: true }).first()).toBeVisible();
        await expect(bookmark.getByRole('link', { name: '查看核定原件' })).toHaveAttribute('href', new RegExp(award.revision));
        await bookmark.goto(awardBookmark);
        await expect(field('个人基本工资', bookmark)).toContainText('5,000.00');
        await expect(field('差异确认理由', bookmark)).toHaveCount(0);
        await expect(bookmark.getByRole('link', { name: '查看接受时的录用' })).toHaveCount(0);
        await bookmark.goto(offerBookmark);
        await expect(bookmark.getByText('已接受', {exact:true})).toBeVisible();
        await expect(bookmark.getByText('录用报价', {exact:true})).toHaveCount(0);
        await expect(bookmark.getByText('本人接受本录用及月薪约定', {exact:true})).toHaveCount(0);
        quoteAccess.grant();
        await bookmark.reload();
        await expect(bookmark.getByText('4800.00 · CNY · 按月', {exact:true})).toBeVisible();
      } finally {
        await bookmark.close();
      }
      await original.press('Enter');
      await expect(field('差异确认理由')).toContainText(reason);
      await expect(acceptedLink).toHaveAttribute('href', new RegExp(acceptance));
      await button('返回工资试算').press('Enter');
      await expect(original).toBeFocused();
      const viewport = await page.evaluate(() => ({
        width: innerWidth, height: innerHeight, scale: devicePixelRatio, scrollWidth: document.documentElement.scrollWidth,
      }));
      expect(viewport).toEqual({ width: 1440 / scale, height: 900 / scale, scale, scrollWidth: 1440 / scale });
      await openPay(page, term, '5,000.00 元/月');
      await button('更多操作 · ' + payDay).press('Enter');
      await page.getByRole('menuitem', { name: '撤去本次核定', exact: true }).press('Enter');
      await page.getByLabel('撤去缘由').fill('到岗前撤回本次定薪');
      const confirmWithdrawal = button('确认撤去');
      await expect(confirmWithdrawal).toBeEnabled();
      await confirmWithdrawal.focus();
      await expect(confirmWithdrawal).toBeFocused();
      const [withdrawal] = await Promise.all([path('/base-pay'), page.keyboard.press('Enter')]);
      expect(withdrawal.status()).toBe(200);
      const withdrawn = (await withdrawal.json()).award;
      expect(withdrawn).toMatchObject({ action: 'WITHDRAW', awardId: award.awardId, previous: award.revision });
      await expect(page.getByText('尚未定薪', { exact: true })).toBeVisible();
      await button('首次定薪').press('Enter');
      await page.getByLabel('生效日期').fill(payDay);
      await choose(page, '薪酬计划', term.name);
      const [newPreview] = await Promise.all([path('/offer-comparison'), page.getByLabel('个人基本工资（元/月）').fill('5000')]);
      expect(newPreview.status()).toBe(200);
      expect(await newPreview.json()).toMatchObject({ amount: '5000.00', difference: '200.00', requiresConfirmation: true });
      await page.getByLabel('差异确认理由').fill(reason);
      await expect(button('保存')).toBeEnabled();
      const prepared = { ...newPreview.request().postDataJSON(), differenceReason: reason };
      expect(prepared).toMatchObject({ action: 'FIRST', effectiveDate: payDay, expectedOffer: award.offer.source });
      const history = await page.context().newPage();
      const [acceptedOriginal] = await Promise.all([
        history.waitForResponse(response => {
          const url = new URL(response.url());
          return response.request().method() === 'GET' && url.pathname === '/api/v1/recruiting/offers/' + offer &&
            url.searchParams.get('sourceVersion') === acceptance;
        }),
        history.goto(offerBookmark),
      ]);
      expect(acceptedOriginal.status()).toBe(200);
      expect(await acceptedOriginal.json()).toMatchObject({ id: offer, version: acceptance, status: 'accepted' });
      await expect(history.getByText('已接受', { exact: true })).toBeVisible();
      await openRegister(history);
      const people = history.getByRole('textbox', { name: '姓名或人员编号' });
      await people.fill(term.name);
      const previousRef = new URL(history.url()).searchParams.get('ref');
      const [hireList] = await Promise.all([
        history.waitForResponse(response => {
          const url = new URL(response.url()), ref = url.searchParams.get('ref');
          return response.request().method() === 'GET' && url.pathname === '/api/v1/employment-actions' &&
            !!ref && ref !== previousRef;
        }, { timeout: 30_000 }),
        people.press('Enter'),
      ]);
      expect(hireList.status()).toBe(200);
      expect(await hireList.json()).toMatchObject({
        total: 1, keyword: term.name, rows: [{ id: hireAction, assignment: term.assignment, kind: 'Hire' }],
      });
      await expect(history.getByText('1 笔办理', { exact: true })).toBeVisible();
      await history.locator('a[data-object-link]').filter({ hasText: '入职' }).click();
      await history.getByRole('link', { name: '撤销未来入职' }).click();
      await history.getByRole('textbox', { name: /^撤销说明/ }).fill('到岗前撤回本次录用入职');
      const [cancel] = await Promise.all([
        history.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/employment-actions/' + hireAction + '/cancel')),
        history.getByRole('button', { name: '保存', exact: true }).click(),
      ]);
      expect(cancel.status()).toBe(200);
      const cancellation = await cancel.json();
      expect(cancellation).toMatchObject({ assignment: term.assignment });
      await history.getByRole('button', { name: '查看撤销依据' }).click();
      await expect(history.getByText('到岗前撤回本次录用入职', { exact: true })).toBeVisible();
      const hireOriginal = await request(history, 'GET', '/api/v1/employment-actions/' + hireAction + '?adoptedRef=' + hireRevision);
      expect(hireOriginal.status).toBe(200);
      const initialGrade = hireOriginal.body.sources.grade;
      expect(initialGrade).toMatchObject({ id: term.gradeId, revision: expect.any(String) });

      await history.goto(trialBookmark);
      await expect(history.getByText('2,500.00 元', { exact: true }).first()).toBeVisible();
      await expect(history.getByText(/10 \/ 20/)).toBeVisible();
      await history.getByRole('link', { name: '查看核定原件' }).press('Enter');
      await expect(history).toHaveURL(awardBookmark);
      await expect(field('个人基本工资', history)).toContainText('5,000.00');
      await expect(field('核定与报价差额', history)).toContainText('+200.00');
      await expect(field('差异确认人', history)).toContainText(award.operator);
      await expect(field('差异确认理由', history)).toContainText(reason);
      await history.getByRole('link', { name: '查看接受时的录用' }).press('Enter');
      await expect(history).toHaveURL(offerBookmark);
      await expect(history.getByText('已接受', { exact: true })).toBeVisible();
      await expect(field('录用报价', history)).toContainText('4800.00 · CNY · 按月');
      quoteAccess.revoke();
      await history.goto(trialBookmark);
      await expect(history.getByText('2,500.00 元', { exact: true }).first()).toBeVisible();
      await history.getByRole('link', { name: '查看核定原件' }).press('Enter');
      await expect(field('个人基本工资', history)).toContainText('5,000.00');
      await expect(field('差异确认理由', history)).toHaveCount(0);
      await expect(history.getByRole('link', { name: '查看接受时的录用' })).toHaveCount(0);
      await history.goto(offerBookmark);
      await expect(history.getByText('已接受', { exact: true })).toBeVisible();
      await expect(field('录用报价', history)).toHaveCount(0);
      quoteAccess.grant();
      await history.reload();
      await expect(field('录用报价', history)).toContainText('4800.00 · CNY · 按月');
      await history.close();

      const before = offerPayCounts(term.who.instanceId, term.assignment);
      const [rejected] = await Promise.all([path('/base-pay'), button('保存').press('Enter')]);
      expect(rejected.request().postDataJSON()).toEqual(prepared);
      expect(rejected.status()).toBe(422);
      const rejection = await rejected.json();
      expect(rejection).toMatchObject({ field: 'effectiveDate', message: '所选日无有效任职' });
      const rejectedKey = await rejected.request().headerValue('Idempotency-Key');
      expect(rejectedKey).toBeTruthy();
      const receipt = await page.request.get('/api/v1/compensation/award-receipts/' + rejectedKey, {
        headers: { 'X-Base-Pay-Format': '2' },
      });
      expect(receipt.status()).toBe(404);
      expect(receipt.headers()['x-base-pay-format']).toBe('2');
      const after = offerPayCounts(term.who.instanceId, term.assignment);
      expect(after).toEqual(before);
      const proof = info.outputPath('accepted-offer-pay.json');
      writeFileSync(proof, JSON.stringify({
        viewport, name: term.name, person: term.id, assignment: term.assignment, initialGrade,
        comparisonRecovery: { field: diagnostic.field, invalid: invalidAmount.status(), unavailable: unavailable.status(),
          retry: recovered.status(), amount: recovered.request().postDataJSON().amount, beforeSave },
        source: award.offer.source, quote: award.offer.quote, confirmation: award.offer.confirmation,
        award: award.awardId, revision: award.revision, submissionId,
        delivery: line.deliveryId, adoption: line.adoptionId, trial: trial.id,
        withdrawal: withdrawn.revision,
        cancellation: { action: cancellation.action, revision: cancellation.revision, submissionId: cancellation.submissionId },
        rejectedFirst: { submissionId: rejectedKey, status: rejected.status(), code: rejection.code, field: rejection.field, receipt: receipt.status(), before, after },
        bookmarks: { trial: trialBookmark, award: awardBookmark, offer: offerBookmark },
        pay: line.amount, covered: line.covered, denominator: trial.calendar.denominator, gross: trial.gross,
      }, null, 2));
      await info.attach('录用到工资的原件', { contentType: 'application/json', path: proof });
    } finally {
      quoteAccess?.restore();
      await zoom?.close();
    }
  });

  test('105 首次定薪在另一会话换标后按原日重读 ' + scale * 100 + '%', async ({ page: initial, browser, baseURL }, info) => {
    test.setTimeout(240000);
    const zoom = scale === 2 ? await nativeZoomBrowser(true, 1440) : undefined;
    const page = zoom?.page ?? initial;
    const other = await browser.newContext({ baseURL });
    let quoteAccess: Awaited<ReturnType<typeof scopeQuoteToPerson>> | undefined;
    try {
      const operator = await other.newPage();
      await signIn(operator);
      await signIn(page);
      if (zoom) {
        await calibrateDesktopWindow(page, 1440);
        await zoom.setZoom(2);
      }
      const day = '2027-02-01', payDay = '2027-02-15';
      const hire = await acceptedOfferHire(page, day);
      const { term, acceptance } = hire;
      quoteAccess = hire.quoteAccess;
      await openPay(page, term);
      const button = (name: string) => page.getByRole('button', { name, exact: true });
      const root = '/api/v1/compensation/assignments/' + term.assignment + '/base-pay';
      const nextComparison = () => page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === root + '/offer-comparison');
      let saves = 0;
      page.on('request', r => { if (r.method() === 'POST' && new URL(r.url()).pathname === root) saves++; });
      await button('首次定薪').press('Enter');
      await page.getByLabel('生效日期').fill(payDay);
      await choose(page, '薪酬计划', term.name);
      const amount = page.getByLabel('个人基本工资（元/月）');
      const explanation = page.getByLabel('差异确认理由');
      const reason = '按到岗岗位职责核定月薪';
      const [original] = await Promise.all([nextComparison(), amount.fill('5000')]);
      expect(original.status()).toBe(200);
      await explanation.fill(reason);

      const rate = term.rate;
      const published = await postAwardFixture(operator, 'compensation/grade-rates/' + rate.objectId, {
        action: 'ADD', recordId: rate.recordId, expectedRevision: rate.revision, expectedVersion: rate.sourceVersion,
        effectiveDate: day, changes: { minimum: '5050', maximum: '10500' },
      });
      expect(published.revision).not.toBe(rate.revision);
      const [stale] = await Promise.all([nextComparison(), amount.fill('5100')]);
      expect(stale.status()).toBe(409);
      expect(await stale.json()).toMatchObject({ code: 'M09_VERSION_CONFLICT' });
      const requestBefore = stale.request().postDataJSON();
      expect(requestBefore.basisToken).toBe(original.request().postDataJSON().basisToken);
      const reload = button('重读依据');
      await expect(reload).toBeEnabled();
      await expect(button('重试报价比较')).toHaveCount(0);
      await expect(button('保存')).toBeDisabled();
      await expect(amount).toHaveValue('5100');
      await expect(explanation).toHaveValue(reason);
      const businessReason = page.getByLabel('业务原因');
      await businessReason.fill('到岗后核定');
      await businessReason.press('Tab');
      const beforeReload = { saves, counts: offerPayCounts(term.who.instanceId, term.assignment) };
      expect(beforeReload).toEqual({ saves: 0, counts: [0, 0, 0, 0, 0, 0] });

      const [context, compared] = await Promise.all([
        page.waitForResponse(r => {
          const url = new URL(r.url());
          return r.request().method() === 'GET' && url.pathname === root + '/context' && url.searchParams.get('businessAt') === payDay;
        }),
        nextComparison(),
        reload.press('Enter'),
      ]);
      expect(context.status()).toBe(200);
      const fresh = await context.json();
      const basis = fresh.selectedBasis ?? fresh.candidates.find((c: { planId: string }) => c.planId === term.planId);
      expect(basis).toMatchObject({ planId: term.planId, rateRevision: published.revision, minimum: '5050.00', maximum: '10500.00' });
      const requestAfter = compared.request().postDataJSON();
      expect(requestAfter.basisToken).not.toBe(requestBefore.basisToken);
      expect(requestAfter).toMatchObject({ amount: '5100', effectiveDate: payDay, planId: term.planId,
        basisToken: basis.token, expectedOffer: requestBefore.expectedOffer });
      expect(compared.status()).toBe(200);
      expect(await compared.json()).toMatchObject({ amount: '5100.00', difference: '300.00', requiresConfirmation: true });
      await expect(page.locator('.object-detail-field').filter({ has: page.getByText('核定与报价差额', { exact: true }) })).toContainText('+300.00');
      await expect(amount).toHaveValue('5100');
      await expect(explanation).toHaveValue(reason);
      await expect(businessReason).toHaveValue('到岗后核定');
      await expect(button('保存')).toBeEnabled();
      const afterReload = { saves, counts: offerPayCounts(term.who.instanceId, term.assignment) };
      expect(afterReload).toEqual(beforeReload);
      const [posted] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === root),
        button('保存').press('Enter'),
      ]);
      expect(posted.status()).toBe(200);
      const { award, submissionId } = await posted.json();
      expect(award).toMatchObject({ amount: '5100.00', effectiveDate: payDay, basis: { planId: term.planId, rateRevision: published.revision },
        offer: { source: { acceptedRevision: acceptance }, confirmation: { difference: '300.00', reason } } });
      const afterSave = { saves, counts: offerPayCounts(term.who.instanceId, term.assignment) };
      expect(afterSave).toEqual({ saves: 1, counts: [1, 1, 1, 1, 1, 0] });
      const proof = info.outputPath('offer-basis-reload.json');
      writeFileSync(proof, JSON.stringify({
        at: new Date().toISOString(), scale, assignment: term.assignment, plan: term.planId, payDay, acceptance,
        oldRate: rate.revision, newRate: published.revision, adoptedRate: award.basis.rateRevision,
        conflict: stale.status(), comparison: compared.status(), amount: award.amount, confirmation: award.offer.confirmation,
        award: award.awardId, revision: award.revision, submissionId, beforeReload, afterReload, afterSave,
      }, null, 2));
      await info.attach('薪标换版后首次定薪的原件', { contentType: 'application/json', path: proof });
    } finally {
      quoteAccess?.restore();
      await other.close();
      await zoom?.close();
    }
  });
}

test('223 工资列表跨页排序与原行返回，321 撤权夹页还焦', async ({ page, browser }) => {
  test.setTimeout(300000);
  await installPayrollReadGates(page);
  await signIn(page);
  const sample = await fixture(page, false);
  const prefix = '核算分页' + randomUUID().slice(0, 5),
    ids: string[] = [], people: string[] = [];
  const day = '2027-02-15';
  const headers = { 'X-Base-Pay-Format': '4' };
  for (let i = 23; i >= 1; i--) {
    const person = await postAwardFixture(page, 'persons', {
      submissionId: randomUUID(),
      name: prefix + String(i).padStart(2, '0'),
      primaryDocument: { kind: 'passport', number: 'SYN-' + randomUUID().slice(0, 8) },
    });
    const hire = await postAwardFixture(page, 'hires', {
      person: person.id,
      employer: sample.employerId,
      department: sample.departmentId,
      job: sample.jobId,
      arrival: entry,
      notice: '工资列表分页验收',
    });
    const term = 'assignments/' + hire.assignment;
    const saved = await request(page, 'GET', '/api/v1/' + term + '?businessAt=' + entry);
    await postAwardFixture(page, term + '/grade-records', {
      expectedSourceVersion: saved.body.sourceVersion,
      businessDate: entry,
      grade: sample.gradeId,
      notice: '任用职级',
    });
    grantPay(sample.who.instanceId, sample.who.subjectId, hire.assignment, [
      'read',
      'history',
      'first',
      'use',
    ]);
    const pay = '/api/v1/compensation/' + term + '/base-pay';
    const basis = await request(
      page,
      'GET',
      pay + '/context?businessAt=' + day + '&planId=' + sample.planId,
      undefined,
      undefined,
      headers,
    );
    expect(basis.status).toBe(200);
    const award = await request(
      page,
      'POST',
      pay,
      {
        action: 'FIRST',
        effectiveDate: day,
        expectedVersion: basis.body.version,
        planId: sample.planId,
        componentId: basis.body.selectedBasis.componentId,
        basisToken: basis.body.selectedBasis.token,
        reason: '基本月薪',
        amount: '5000',
      },
      randomUUID(),
      headers,
    );
    expect(award.status).toBe(200);
    ids.push(hire.assignment);
    people.push(person.id);
  }
  const cal = await request(page, 'POST', '/api/v1/payroll/periods', { month: '2027-02' });
  expect(cal.status).toBe(200);
  const later = await request(page, 'POST', '/api/v1/payroll/periods', { month: '2027-03' });
  expect(later.status).toBe(200);
  await openDesk(page);
  await choose(page, '工资期', '2027-03');
  await expect(page).toHaveURL((url) => url.searchParams.get('period') === later.body.id);
  await expect(page.getByRole('combobox', { name: '工资期', exact: true })).toHaveText('2027-03');
  const search = page.getByRole('textbox', { name: '姓名或人员编号' });
  const unfiltered = (url: URL) =>
    url.pathname === '/api/v1/payroll/workbench' &&
    url.searchParams.get('period') === cal.body.id &&
    !url.searchParams.has('ref');
  const periodRead = await delayRead(page, unfiltered);
  try {
    await choose(page, '工资期', '2027-02');
    await periodRead.started;
    await search.fill(prefix);
    await search.press('Enter');
    await expect(page).toHaveURL(
      (url) => url.searchParams.get('period') === cal.body.id && !!url.searchParams.get('ref'),
    );
  } finally {
    periodRead.release();
  }
  expect((await periodRead.response).status()).toBe(200);
  const count = page.locator('.list-pager [role=status]');
  const rowLinks = page.locator('a[data-object-link]');
  const visibleIds = () =>
    rowLinks.evaluateAll((links) =>
      links.map((a) => new URL((a as HTMLAnchorElement).href).searchParams.get('assignment')),
    );
  await expect(count).toHaveText('1–20 / 23');
  await expect.poll(visibleIds).toEqual(ids.slice(0, 20));
  await page.getByRole('button', { name: '下一页' }).press('Enter');
  await expect(count).toHaveText('21–23 / 23');
  await expect.poll(visibleIds).toEqual(ids.slice(20));
  await rowLinks.first().press('Enter');
  await expect(page.getByRole('heading', { name: '本期基本工资输入' })).toBeVisible();
  await page.getByRole('button', { name: '返回工资工作台' }).press('Enter');
  await expect(rowLinks.first()).toBeFocused();
  await expect(count).toHaveText('21–23 / 23');
  await expect(search).toHaveValue(prefix);
  await page.getByRole('columnheader', { name: /姓名/ }).click();
  await expect(count).toHaveText('1–20 / 23');
  await expect.poll(visibleIds).toEqual([...ids].reverse().slice(0, 20));

  const applied = new URL(page.url()).searchParams.get('ref');
  const narrowLookup = { path: '/api/v1/persons/queries', method: 'POST' as const, keyword: prefix + '01' };
  await page.getByRole('button', { name: '下一页' }).press('Enter');
  await expect(count).toHaveText('21–23 / 23');
  const priorPage = page.url();
  const lateLookup = await holdPayrollReply(page, narrowLookup);
  const newDraft = prefix + ' 未提交草稿';
  let visibleBeforeReply = false;
  try {
    await search.fill(prefix + '01');
    await search.press('Enter');
    await lateLookup.reachedGo();
    const originalRead = await holdPayrollReply(page, {
      path: '/api/v1/payroll/workbench',
      method: 'GET',
      query: { period: cal.body.id, ref: applied!, page: '2', sort: 'name' },
    });
    try {
      await returnDuringPayrollPeriodChange(page, later.body.id, () => choose(page, '工资期', '2027-03'));
      await originalRead.reachedGo();
      await search.fill(newDraft);
      await expect(search).toBeFocused();
    } finally {
      await originalRead.returnToPage();
    }
    await originalRead.returned();
    visibleBeforeReply = await expect.poll(visibleIds).toEqual([...ids].reverse().slice(20)).then(() => true, () => false);
  } finally {
    await lateLookup.returnToPage();
  }
  await lateLookup.returned();
  await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  expect({ visibleBeforeReply, url: page.url() }).toEqual({ visibleBeforeReply: true, url: priorPage });
  await expect(search).toHaveValue(newDraft);
  await expect(search).toBeFocused();

  const lookup = await holdPayrollReply(page, narrowLookup);
  try {
    await search.fill(prefix + '01');
    await search.press('Enter');
    await lookup.reachedGo();
    await choose(page, '工资期', '2027-03');
    await expect(page).toHaveURL((url) => url.searchParams.get('period') === later.body.id);
  } finally {
    await lookup.returnToPage();
  }
  await lookup.returned();
  await expect(page.getByRole('combobox', { name: '工资期', exact: true })).toHaveText('2027-03');
  await expect(page).toHaveURL((url) => url.searchParams.get('ref') === applied);

  // Give a second session exactly twenty retained rows and one exceptional
  // row on page 2. Revoke only the exceptional group, through X03.
  const { instanceId } = sample.who;
  const command = (operation: string, fields: object) => postAwardFixture(page, 'access/commands', {
    requestId: randomUUID(), instanceId, operation, ...fields,
  });
  const tag = randomUUID().slice(0, 6), login = 'page321-' + tag, role = '321 分页查询 ' + tag;
  const { target: subject } = await command('account.create', {
    login, displayName: role, password: 'admin1234567', owner: instanceId,
  });
  const normalGroup = await readySingleCalendar(page, sample, '2027-02', false);
  const edgeGroup = await postAwardFixture(page, 'payroll/groups', {
    code: 'R' + tag, name: '321 页尾临界组', employerId: sample.employerId,
    from: entry, basis: 'WEEKDAYS', payDay: 10,
  });
  await postAwardFixture(page, 'payroll/member-calendars', { groupId: edgeGroup.id, month: '2027-02', payDate: '' });
  const firstPage = ids.slice(0, 20), last = ids[20];
  for (const assignment of [...firstPage, last]) {
    await postAwardFixture(page, 'payroll/assignments/' + assignment + '/membership', {
      from: '2027-02-01', basis: '合成分页范围', shares: [{ groupId: assignment === last ? edgeGroup.id : normalGroup.id, percent: '100' }],
    });
    grantPay(instanceId, subject, assignment, ['read', 'history']);
  }
  database()(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
    SELECT '${instanceId}','${subject}','read',person,ARRAY['arrangement','basis']
    FROM unnest(ARRAY[${people.map(person => `'${person}'::uuid`).join(',')}]) AS person;
    INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
    VALUES('${instanceId}','${subject}',gen_random_uuid(),'read','directory',ARRAY[${people.map(person => `'${person}'::uuid`).join(',')}],ARRAY['name','number']);
    INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
    FROM access.subject_grant WHERE principal_id='${sample.who.subjectId}' AND action IN ('legalentity.read','legalpurpose.check');`);
  await publishPayrollGroupRole(page, role, ['查看工资试算']);
  await grantPayrollGroup(page, login, role, normalGroup);
  const clerk = await browser.newPage();
  try {
    await signIn(clerk, login);
    const verifyReturn = async (back: 'button' | 'browser') => {
      const edgeGrant = await grantPayrollGroup(page, login, role, edgeGroup);
      await openDesk(clerk);
      await choose(clerk, '工资期', '2027-02');
      const period = cal.body.id;
      await expect(clerk).toHaveURL(url => url.searchParams.get('period') === period && !url.searchParams.has('ref'));
      await expect(clerk.getByRole('listbox', { includeHidden: true })).toHaveCount(0);
      const query = clerk.getByRole('textbox', { name: '姓名或人员编号' });
      await query.click();
      await expect(query).toBeFocused();
      await query.fill(prefix);
      await expect(query).toHaveValue(prefix);

      // This clerk sees the same 21 rows before and after searching. Bind the
      // list reads to the reference issued for this submission, not the count.
      const issuedRef = async (): Promise<string> => {
        const lookup = await clerk.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/persons/queries' &&
          r.request().method() === 'POST' && r.request().postDataJSON().keyword === prefix);
        expect(lookup.status()).toBe(200);
        const { ref } = await lookup.json();
        expect(ref).toMatch(/\S/);
        return ref;
      };
      const issued = issuedRef();
      const list = (url: URL, number: string) => url.pathname === '/api/v1/payroll/workbench' &&
        !url.searchParams.has('assignment') && url.searchParams.get('period') === period &&
        url.searchParams.get('page') === number && url.searchParams.has('ref');
      const readPage = (number: string) => clerk.waitForResponse(async r => {
        const url = new URL(r.url());
        return r.request().method() === 'GET' && list(url, number) && url.searchParams.get('ref') === await issued;
      });
      const [ref, first] = await Promise.all([
        issued,
        readPage('1'),
        query.press('Enter'),
        expect(clerk).toHaveURL(url => !!url.searchParams.get('ref')),
      ]);
      const sameSearch = (url: URL) => url.searchParams.get('period') === period && url.searchParams.get('ref') === ref;
      const checkList = async (response: typeof first, pageNumber: number, total: number, assignments: string[]) => {
        expect(response.status()).toBe(200);
        expect(response.request().method()).toBe('GET');
        expect(sameSearch(new URL(response.url()))).toBe(true);
        const body = await response.json();
        expect(body).toMatchObject({ period, keyword: prefix, searchable: true, page: pageNumber, total });
        expect(body.terms.map((term: { assignmentId: string }) => term.assignmentId).sort()).toEqual([...assignments].sort());
      };
      await checkList(first, 1, 21, firstPage);
      await expect(clerk).toHaveURL(sameSearch);
      await expect(clerk.getByRole('combobox', { name: '工资期', exact: true })).toHaveText('2027-02');
      const pageCount = clerk.locator('.list-pager [role=status]');
      await expect(pageCount).toHaveText('1–20 / 21');
      await expect(query).toHaveValue(prefix);
      const [second] = await Promise.all([
        readPage('2'),
        clerk.getByRole('button', { name: '下一页' }).press('Enter'),
      ]);
      await checkList(second, 2, 21, [last]);
      await expect(pageCount).toHaveText('21–21 / 21');
      const original = new URL(clerk.url());
      expect(sameSearch(original)).toBe(true);
      expect(original.searchParams.get('page')).toBe('2');
      const edge = clerk.locator('a[data-object-link][href*="' + last + '"]');
      await edge.press('Enter');
      await expect(clerk.getByRole('heading', { name: /本期(基本)?工资输入/ })).toBeVisible();
      await command('grant.revoke', { subject, id: edgeGrant, revision: 1 });
      const clamped = readPage('2');
      const correction = (url: URL) => list(url, '1') && sameSearch(url);
      const correcting = clerk.waitForRequest(r => r.method() === 'GET' && correction(new URL(r.url())));
      const normalized = await delayRead(clerk, correction);
      try {
        if (back === 'button') await clerk.getByRole('button', { name: '返回工资工作台' }).press('Enter');
        else await clerk.goBack();
        await checkList(await clamped, 1, 20, firstPage);
        await normalized.started;
        await expect(pageCount).toHaveText('正在查询…');
        if (back === 'browser') {
          await query.focus();
          await expect(query).toBeFocused();
        }
      } finally {
        normalized.release();
      }
      const corrected = await normalized.response;
      expect(corrected.request() === await correcting).toBe(true);
      await checkList(corrected, 1, 20, firstPage);
      await expect(clerk).toHaveURL(url => url.searchParams.get('page') === '1' &&
        ['ref', 'period'].every(k => url.searchParams.get(k) === original.searchParams.get(k)));
      await expect(pageCount).toHaveText('1–20 / 20');
      await expect(query).toHaveValue(prefix);
      await expect(edge).toHaveCount(0);
      await expect(back === 'button' ? clerk.getByRole('heading', { name: '工资工作台', exact: true }) : query).toBeFocused();
    };
    await test.step('撤销尾行权限后用按钮返回', () => verifyReturn('button'));
    await test.step('撤销尾行权限后用浏览器后退', () => verifyReturn('browser'));
  } finally {
    await clerk.close();
  }
});

async function bonusCashFixture(page: Page, term: Awaited<ReturnType<typeof fixture>>, side: string) {
  const month = '2027-08';
  const group = await readySingleCalendar(page, term, month, true);
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: term.basicComponent, purpose: 'BASE_PAY', from: entry,
    frequency: 'YEAR', factor: 12, item: 'BASIC', expectedRevision: '',
  });
  await postAwardFixture(page, 'payroll/assignments/' + side + '/membership', {
    from: '2027-08-01', basis: '兼岗奖金单发', shares: [{ groupId: group.id, percent: '100' }],
  });
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: term.bonusComponent,
    purpose: 'ONE_TIME_BONUS',
    from: entry,
    frequency: 'ONCE',
    factor: 1,
    item: 'BONUS',
    expectedRevision: '',
  });
  const path = 'legal-entities/' + term.employerId + '/purposes';
  for (const role of ['withholding', 'contribution']) {
    const view = await request(page, 'GET', '/api/v1/' + path);
    await postAwardFixture(page, path, {
      expectedVersion: view.body.version,
      row: { id: randomUUID(), role, kind: 'declaration', from: entry, basis: '合成奖金计发' },
    });
  }
  const assess = bonusAuthorities(term.who.instanceId, term.id, group.periodId, term.employerId, [term.assignment, side]);
  return { group, assess };
}

async function bonusGroupClerk(
  page: Page,
  term: Awaited<ReturnType<typeof fixture>>,
  side: string,
  group: Awaited<ReturnType<typeof readySingleCalendar>>,
) {
  const { instanceId, subjectId } = term.who;
  const command = (operation: string, fields: object) => postAwardFixture(page, 'access/commands', {
    requestId: randomUUID(), instanceId, operation, ...fields,
  });
  const login = 'bonus-' + randomUUID().slice(0, 8);
  const { target: subject } = await command('account.create', {
    login, password: 'admin1234567', displayName: '分组奖金经办', owner: instanceId,
  });
  const { target: role } = await command('role.add', {
    version: { kind: 'role', name: login, actions: ['payroll.read', 'payroll.run'], effectiveOn: '1900-01-01' },
    newScope: { kind: 'scope', name: '按计薪归属', targetKind: 'payroll_attribution', targetId: instanceId },
    newFields: { kind: 'fields', name: '工资金额', readFields: ['amount'] },
  });
  await command('grant.issue', {
    subject, source: 'duty', role, configId: role,
    attribution: {
      payer: { id: term.employerId },
      definition: { id: group.definitionId },
      groups: [{ id: group.id }],
    },
  });
  for (const assignment of [term.assignment, side])
    grantPay(instanceId, subject, assignment, ['read', 'history']);
  database()(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
 VALUES('${instanceId}','${subject}','read','${term.id}',ARRAY['arrangement','basis']);
 INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
 VALUES('${instanceId}','${subject}',gen_random_uuid(),'read','directory',ARRAY['${term.id}'::uuid],ARRAY['name','number']);
 INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
 FROM access.subject_grant WHERE principal_id='${subjectId}' AND action IN ('legalentity.read','legalpurpose.check','bonus.read','bonus.performance','compplan.read')`);
  return login;
}

test('222 年度奖金从菜单建册、冻结、硬预算与逐人授予', async ({ browser, baseURL }) => {
  // Includes same-page revocation, delayed answers, reissue, repayment and the original close.
  test.setTimeout(12 * 60000);
  const zoom = await nativeZoomBrowser(true, 1440);
  const page = zoom.page;
  const responseTimeout = 45000;
  const expectView = expect.configure({ timeout: responseTimeout });
  page.setDefaultTimeout(responseTimeout);
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  try {
    await signIn(page);
    const term = await fixture(page, true, true);
    const exiting = await prepareTerm(page, term.gradeId, '待补奖金' + randomUUID().slice(0, 6));
    grantPay(term.who.instanceId, term.who.subjectId, exiting.assignment, ['read', 'history']);
    const otherGrade = await seed308(page, 'grade');
    const family = await seed308(page, 'jobfamily');
    const sideJob = await seed308(page, 'job', family.id, { gradeIds: [otherGrade.id, term.gradeId] });
    // The enterprise already has a secondary assignment rule effective in April.
    await ensureEmployeePolicy(page, 'secondary', '2027-04-01');
    const side = await addSecondaryPost(page, { ...term, jobId: sideJob.id }, '2027-03-01', otherGrade.id);
    const promotionDay = '2027-05-01';
    const secondary = await request(page, 'GET', '/api/v1/assignments/' + side + '?businessAt=' + promotionDay);
    await postAwardFixture(page, 'assignments/' + side + '/promotions', {
      expectedSourceVersion: secondary.body.sourceVersion, businessDate: promotionDay,
      grade: term.gradeId, notice: '兼岗在资格日后晋级',
    });
    await openPersonnel(page);
    const search = page.getByLabel('姓名或人员编号');
    await search.fill(term.name);
    await search.press('Enter');
    await page
      .locator('a[data-object-link][href*="/assignments/' + term.assignment + '"]')
      .first()
      .click();
    await page.getByRole('tab', { name: '薪酬', exact: true }).press('Enter');
    await button('首次定薪').click();
    await page.getByLabel('生效日期').fill(entry);
    await choose(page, '薪酬计划', term.name);
    await button('保存').click();
    await expectView(page.getByText('已保存', { exact: true })).toBeVisible();
    const reference = await page.locator('.app-header').evaluate((e) => getComputedStyle(e).backgroundColor);
    if (await button('打开导航').isVisible()) {
      await button('打开导航').click();
      const nav = page.locator('#navigation-drawer');
      const app = nav.getByRole('button', { name: '薪酬管理', exact: true });
      if ((await app.getAttribute('aria-expanded')) !== 'true') await app.click();
      await nav.getByRole('button', { name: '调薪与奖金周期', exact: true }).last().click();
    } else {
      await button('切换应用').click();
      await page.getByRole('menuitem', { name: '薪酬管理', exact: true }).click();
    }
    await expectView(page.getByRole('heading', { name: '调薪与奖金周期' })).toBeVisible();
    await page.getByRole('link', { name: '建立年度奖金周期', exact: true }).press('Enter');
    const title = '年度奖金 ' + randomUUID().slice(0, 8);
    await page.getByLabel('周期名称').fill(title);
    for (const [label, value] of Object.entries({
      考核起日: '2026-08-01',
      考核末日: '2027-07-31',
      任职资料取数日: '2027-04-02',
      资格判定日: '2027-04-01',
      目标取值日: '2027-04-01',
      授予生效日: '2027-08-01',
      分配开放日: '2020-01-01',
      分配截止日: '2099-12-31',
    }))
      await page.getByLabel(label).fill(value);
    await page.getByLabel('查找薪酬计划').fill(term.name);
    await choose(page, '薪酬计划', term.name);
    await choose(page, '年度奖金组成', '年度目标奖金');
    await page.getByLabel('个人封顶（元）').fill('20000');
    await page.getByRole('combobox', { name: /^绩效来源/ }).click();
    await page.getByRole('option', { name: '合成制度测试样本', exact: true }).click();
    await page.getByRole('combobox', { name: '预算分配层级' }).click();
    await page.getByRole('option', { name: '周期及部门额度' }).click();
    const cyclePath = '/api/v1/compensation/bonus-cycles';
    const [creation, worksheetRead] = await Promise.all([
      page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname === cyclePath),
      page.waitForResponse((r) => r.request().method() === 'GET' &&
        /^\/api\/v1\/compensation\/bonus-cycles\/[\da-f-]+$/.test(new URL(r.url()).pathname)),
      button('保存并建册').click(),
    ]);
    expect(creation.status()).toBe(200);
    const { cycleId } = await creation.json();
    expect(new URL(worksheetRead.url()).pathname).toBe(cyclePath + '/' + cycleId);
    expect(worksheetRead.status()).toBe(200);
    await expectView(page.getByRole('heading', { name: title })).toBeVisible();
    const cycleURL = cyclePath + '/' + cycleId;
    const { lines } = await worksheetRead.json();
    await button('关闭周期').press('Enter');
    await expectView(page.getByRole('alert')).toContainText('未结案行');
    await page.getByRole('button', { name: new RegExp(exiting.name) }).press('Enter');
    await expectView(page.getByText(/结案待办 · 待补目标日已核个人年基薪/)).toBeVisible();
    await button('登记退出').press('Enter');
    await page.getByLabel('退出依据').fill('本轮没有已核基准');
    await button('保存退出').press('Enter');
    await expectView(page.getByRole('button', { name: new RegExp(exiting.name + '.*已退出') })).toBeVisible();
    // Other scenarios sharing this temporary database may have left additional roster candidates.
    for (const row of lines.filter((r: { name: string }) => !r.name.startsWith(term.name) && !r.name.startsWith(exiting.name))) {
      const result = await request(page, 'POST', cycleURL, { action: 'EXIT', lineId: row.id,
        expectedRoster: row.rosterVersion, expectedAllocation: row.allocationVersion, reason: '合成样本不参与本轮分配' }, randomUUID());
      expect(result.status, result.body.message).toBe(200);
    }
    await page.getByRole('button', { name: new RegExp(term.name) }).press('Enter');
    await expectView(page.getByText('待补已确认绩效', { exact: true })).toBeVisible();
    await expectView(page.getByText(/雇用记录 1 · 排除/)).toBeVisible();
    await button('核对名单变化').click();
    await page.getByLabel('合成绩效系数').fill('1.2');
    await page.getByLabel('合成样本来源及版本').fill('合成评价 v1');
    await button('试算新建议').press('Enter');
    await expectView(page.getByText(/20,250.00.*20,000.00/)).toBeVisible();
    await button('采用本次名单与建议').press('Enter');
    await expectView(page.getByRole('heading', { name: /名单第 2 版/ })).toBeVisible();
    await page.reload();
    await expectView(page.getByRole('heading', { name: /名单第 2 版/ })).toBeVisible();
    expect(await page.locator('.app-header').evaluate((e) => getComputedStyle(e).backgroundColor)).toBe(
      reference,
    );
    await calibrateDesktopWindow(page, 1440);
    await zoom.setZoom(2);
    await button('登记拨付额度').press('Enter');
    await page.getByLabel('拨付原号').fill(title);
    await page.getByLabel('本次拨付（元）').fill('19000');
    await button('保存拨付').press('Enter');
    await expectView(page.getByText('可用预算 19,000.00 元')).toBeVisible();
    for (const [action, save, balance] of [
      ['拨给部门', '保存拨付', '18,000.00'],
      ['收回部门余款', '保存退拨', '19,000.00'],
    ]) {
      await button(action).press('Enter');
      await page.getByLabel('拨付原号').fill(title + action);
      await page.getByLabel('本次拨付（元）').fill('1000');
      await button(save).press('Enter');
      await expectView(page.getByText('可用预算 ' + balance + ' 元')).toBeVisible();
    }
    await button('分配奖金').click();
    await button('保存预占').click();
    await expectView(page.getByRole('alert')).toContainText('1000.00');
    await page.getByLabel('最终分配（元）').fill('18000');
    await page.getByLabel('改额依据').fill('合成分配方案 B');
    await button('保存预占').click();
    await expectView(page.getByText('可用预算 1,000.00 元')).toBeVisible();
    await expectView(page.getByText('结案待办 · 预占尚未转授或释放')).toBeVisible();
    const closer = await browser.newContext({ baseURL });
    try {
      const second = await closer.newPage();
      await signIn(second);
      await second.goto(page.url());
      await expectView(second.getByRole('button', { name: '关闭周期' })).toBeVisible();
      let grantStatus = 0;
      // Both browser actions start together. Deliver CLOSE first so that
      // we can also retry it with a pre-upgrade unresolved correction.
      const firstClose = second.waitForResponse(r => r.request().method() === 'POST' &&
        new URL(r.url()).pathname === cycleURL);
      await page.route('**' + cycleURL, async route => {
        if (route.request().method() !== 'POST' || route.request().postDataJSON().action !== 'GRANT') return route.fallback();
        await firstClose;
        grantStatus = (await route.fetch()).status();
        await route.abort('failed');
      });
      const [close] = await Promise.all([
        firstClose,
        second.getByRole('button', { name: '关闭周期' }).press('Enter'),
        button('确认个人授予').press('Enter'),
      ]);
      expect(close.status()).toBe(409);
      await expectView(page.getByRole('button', { name: new RegExp(term.name + '.*办理结果待查明') })).toBeVisible();
      expect(grantStatus).toBe(200);
      await page.unroute('**' + cycleURL);
      await button('按原号查明本行结果').press('Enter');
      await expectView(page.getByText(/授予原号/)).toBeVisible();
      await second.reload();
      await second.getByRole('button', { name: '更正原授予' }).click();
      await second.getByLabel('更正后奖金（元）').fill('17000');
      await second.getByLabel('撤改依据').fill('未送达的旧版更正');
      const unissued = await loseOldGrant(second, cycleURL);
      // Retain the actual number and digest in the previous storage format.
      await second.evaluate(prior => {
        const name = Object.keys(sessionStorage).find(k => k.startsWith('bonus-pending/') &&
          JSON.parse(sessionStorage.getItem(k)!).key === prior)!;
        const {key,signature} = JSON.parse(sessionStorage.getItem(name)!);
        sessionStorage.setItem(name,JSON.stringify({key,signature}));
      },unissued);
      second.on('dialog', d => d.accept());
      await second.reload();
      const recover = second.getByRole('button',{ name:'按原号查明本行结果' });
      await expectView(recover).toBeEnabled();
      await second.getByRole('button', { name: '关闭周期' }).press('Enter');
      await expectView(second.getByText(/周期已关闭 · /)).toBeVisible();
      const [absent] = await Promise.all([
        second.waitForResponse(r => r.url().endsWith('/bonus-receipts/'+unissued)),
        recover.press('Enter'),
      ]);
      expect(absent.status()).toBe(404);
      await expectView(recover).toBeEnabled();
      console.log('预占未转授时拒关，已授予行旧更正未达，关闭后原号仍可查');
    } finally {
      await closer.close();
    }
    await page.reload();
    await expectView(page.getByText(/周期已关闭 · /)).toBeVisible();
    await expectView(page.getByText('可用预算 1,000.00 元')).toBeVisible();
    const worksheet = page.url();
    const { group, assess } = await bonusCashFixture(page, term, side);
    const clerk = await bonusGroupClerk(page, term, side, group);
    const inspectSource = async (amount: string, firstVersion?: string) => {
      const clerkWindow = await nativeZoomBrowser(true, 1440);
      const clerkPage = clerkWindow.page;
      try {
        await signIn(clerkPage, clerk);
        await calibrateDesktopWindow(clerkPage, 1440);
        await clerkWindow.setZoom(firstVersion ? 2 : 1);
        await deskRow(clerkPage, term.name, term.assignment, '2027-08');
        await expectView(clerkPage.getByRole('button', { name: '执行试算', exact: true })).toBeEnabled();
        const sources = clerkPage.locator('details').filter({ has: clerkPage.getByText('本期工资来源', { exact: true }) });
        await sources.locator('summary').press('Enter');
        const link = sources.getByRole('link', { name: '查看奖金授予原件' });
        await link.press('Enter');
        await expectView(clerkPage).toHaveURL(url =>
          url.pathname.includes('/bonus') && url.searchParams.has('grantRevision') === Boolean(firstVersion),
        );
        await expectView(clerkPage.getByText(new RegExp('授予金额 ' + amount + ' 元 · 授予原号'))).toBeVisible();
        const original = clerkPage.url();
        await clerkPage.screenshot({
          path: test.info().outputPath(firstVersion ? 'bonus-source-revised-200.png' : 'bonus-source-issued-100.png'),
          mask: [clerkPage.locator('.app-account-name')],
        });
        await clerkPage.getByRole('button', { name: '返回工资工作台', exact: true }).press('Enter');
        await expectView(link).toBeFocused();
        if (firstVersion) {
          await clerkPage.goto(firstVersion);
          await expectView(clerkPage.getByText(/授予金额 18,000\.00 元 · 授予原号/)).toBeVisible();
        }
        return original;
      } finally {
        await clerkWindow.close();
      }
    };
    await zoom.setZoom(1);
    const firstVersion = await inspectSource('18,000.00');
    await deskRow(page, term.name, term.assignment, '2027-08');
    const past = page.locator('details').filter({has: page.locator('summary', {hasText: '查看历次工资核定'})});
    await past.locator('summary').press('Enter');
    const originalBonus = past.getByRole('link', {name: '查看奖金授予原件'});
    await expect(originalBonus).toHaveCount(1);
    await originalBonus.press('Enter');
    await expect(page.getByText(/授予金额 18,000\.00 元 · 授予原号/)).toBeVisible();
    await button('返回工资工作台').press('Enter');
    await expect(originalBonus).toBeFocused();
    await zoom.setZoom(2);
    await expect(button('打开导航')).toBeVisible();
    const activityDB = database();
    // Compare the synthetic operator's activity clocks only. Collect no
    // browser, session or database credentials for this assertion.
    const activity = () => {
      const stamp = activityDB("SELECT string_agg(last_seen_at::text, ',' ORDER BY created_at) FROM access.session " +
        "WHERE revoked_at IS NULL AND instance_id='" + term.who.instanceId + "' AND principal_id='" + term.who.subjectId + "'");
      expect(stamp.length).toBeGreaterThan(0);
      return stamp;
    };
    const sealBonus = async (first = false) => {
      await deskRow(page, term.name, term.assignment, '2027-08');
      await page.getByRole('link', { name: '工资封存与更正', exact: true }).click();
      if (first) {
        await assess(page, term.assignment, 1800000);
        await page.reload();
        const pending = await loseBonusReply(page, 'prepare', '准备奖金单发', activity);
        const cancelled = await loseBonusReply(page, 'cancel', '取消候选', activity);
        expect(cancelled).toBe(pending);
      }
      await expectView(button('准备奖金单发')).toBeEnabled();
      const [response] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'POST' && r.url().endsWith('/settlement/prepare')),
        button('准备奖金单发').press('Enter'),
      ]);
      expect(response.status()).toBe(200);
      const created = await response.json();
      expect(created).toMatchObject({bonusOnly: true, state: 'PENDING'});
      const candidate = created.id;
      console.log('已核对准备响应，候选号', candidate);
      await expectView(page).toHaveURL(url => url.searchParams.get('candidate') === candidate);
      await expectView(button('确认封存')).toBeEnabled();
      if (first) {
        const result = await loseBonusReply(page, 'confirm', '确认封存', activity, () => {
          const sql = database();
          const {instanceId, subjectId} = term.who;
          sql("DELETE FROM access.fixture_base_pay_grant WHERE instance_id='" + instanceId +
            "' AND principal_id='" + subjectId + "' AND assignment_id='" + term.assignment + "' AND action='history'");
          return () => sql("INSERT INTO access.fixture_base_pay_grant(instance_id,principal_id,assignment_id,action) VALUES ('" +
            instanceId + "','" + subjectId + "','" + term.assignment + "','history')");
        });
        await expectView(button('返回本期工资')).toBeVisible();
        await button('返回本期工资').press('Enter');
        await expectView(page.getByLabel('选择确认记录')).toHaveValue(result);
        return result;
      }
      const [confirmation] = await Promise.all([
        page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/settlement/confirm')),
        button('确认封存').press('Enter'),
      ]);
      expect(confirmation.status()).toBe(200);
      const { id } = await confirmation.json();
      await expectView(page.getByText('工资已正式封存', { exact: true })).toBeVisible();
      await expectView(page.getByLabel('选择确认记录')).toHaveValue(id);
      return id as string;
    };
    const originalSeal = await sealBonus(true);
    await page.getByLabel('选择确认记录').selectOption(originalSeal);
    await page.waitForURL(url => url.searchParams.get('result') === originalSeal);
    const originalBookmark = page.url();
    const openPayment = () => page.getByRole('link', { name: '付款与到账', exact: true }).click();
    await openPayment();
    const paymentForm = page.locator('form').filter({ has: page.getByRole('button', { name: '取消办理' }) });
    await button('建立付款请求').press('Enter');
    await paymentForm.getByRole('button', { name: '建立付款请求' }).press('Enter');
    await button('登记逐笔到账').press('Enter');
    await page.getByLabel('渠道回执号').fill(title + '-到账');
    await page.getByLabel('本次到账金额（元）').fill('18000');
    await paymentForm.getByRole('button', { name: '登记逐笔到账' }).press('Enter');
    await expectView(page.getByText('已全部到账', { exact: true })).toBeVisible();
    await page.goto(worksheet);
    const older = await page.context().newPage();
    await installPayrollReadGates(older);
    await older.goto(worksheet);
    await older.getByRole('button', { name: '更正原授予' }).click();
    await older.getByLabel('更正后奖金（元）').fill('17000');
    await older.getByLabel('撤改依据').fill('按原授予 18,000 元拟办');
    await page.bringToFront();
    await button('更正原授予').press('Enter');
    await page.getByLabel('更正后奖金（元）').fill('16000');
    await page.getByLabel('撤改依据').fill('合成授予差额');
    await assess(page, term.assignment, 1600000);
    await verifyGrantReceipt(page, 'CORRECT', activity);
    await expectView(page.getByText('可用预算 3,000.00 元')).toBeVisible();
    await older.bringToFront();
    await expectView(older.getByText(/分配金额 16,000.00/)).toBeVisible();
    const [conflict] = await Promise.all([
      older.waitForResponse(r => r.request().method() === 'POST' && r.url().includes('/compensation/bonus-cycles/')),
      older.getByRole('button', { name: '保存授予更正' }).click(),
    ]);
    expect(conflict.status()).toBe(409);
    expect(conflict.request().postDataJSON().expectedAllocation).toBe(2);
    const oldGrant = await loseOldGrant(older,cycleURL);
    await expectView(older.getByLabel('更正后奖金（元）')).toHaveValue('17000');
    await expectView(older.getByLabel('撤改依据')).toHaveValue('按原授予 18,000 元拟办');
    await page.bringToFront();
    await page.reload();
    await page.getByText('授予修订记录', { exact: true }).click();
    await expectView(page.getByText(/第 1 版 · 18,000.00 元/)).toBeVisible();
    await expectView(page.getByText(/第 2 版 · 16,000.00 元/)).toBeVisible();
    await inspectSource('16,000.00', firstVersion);
    const reducedSeal = await sealBonus();
    await openPayment();
    await expectView(page.getByText(/2,000.00 元 · 任职.*原付款行/)).toBeVisible();
    await button('登记实际归还').press('Enter');
    await page.getByLabel('收款回执号').fill(title + '-实际归还');
    await page.getByLabel('实际归还（元）').fill('2000');
    await paymentForm.getByRole('button', { name: '登记实际归还' }).press('Enter');
    await expectView(page.getByText(new RegExp(title + '-实际归还'))).toBeVisible();
    await expectView(button('登记实际归还')).toHaveCount(0);
    await older.bringToFront();
    await older.getByRole('button', { name: '核对后沿用草稿' }).click();
    await expectView(older.getByLabel('更正后奖金（元）')).toHaveValue('17000');
    await older.getByLabel('更正后奖金（元）').fill('16000');
    await choose(older, '承接发薪任职', '雇用记录 1');
    await older.getByLabel('撤改依据').fill('同额改由兼岗承接');
    await assess(older, side, 1600000);
    await separateGrant(older,cycleURL,oldGrant,term.name,() => {
      const { instanceId, subjectId } = term.who;
      const sql = database();
      const rows = sql("DELETE FROM access.fixture_base_pay_grant WHERE instance_id='" + instanceId +
        "' AND principal_id='" + subjectId + "' AND assignment_id='" + term.assignment + "' AND action='read' RETURNING action");
      expect(rows.trim()).toBe('read');
      return () => grantPay(instanceId, subjectId, term.assignment, ['read']);
    });
    await expectView(older.getByText(/本版授予承接任职：雇用记录 1/)).toBeVisible();
    await checkGrantRights(older,cycleURL,oldGrant);
    await older.close();
    await page.bringToFront();
    const reassignedSeal = await sealBonus();
    const sheetURL = new URL(worksheet);
    const rosterHistory = '/api/v1' + sheetURL.pathname + '/lines/' + sheetURL.searchParams.get('line') + '/history';
    for (const [seal, payRecord, amount] of [
      [reassignedSeal, '1', '16,000.00'], [reducedSeal, '0', '16,000.00'], [originalSeal, '0', '18,000.00'],
    ]) {
      await test.step('从工资查看 ' + amount + ' 元、雇用记录 ' + payRecord + ' 的授予原件', async () => {
        const selection = page.getByLabel('选择确认记录');
        await selection.selectOption(seal);
        await expectView(selection).toHaveValue(seal);
        const link = page.getByRole('link', { name: '查看奖金授予原件' })
          .and(page.locator('a[id^="wage-bonus-' + seal + '-"]'));
        await expectView(link).toBeVisible();
        const target = new URL((await link.getAttribute('href'))!, page.url());
        expect(target.pathname).toBe(sheetURL.pathname);
        expect(target.searchParams.get('line')).toBe(sheetURL.searchParams.get('line'));
        expect(target.searchParams.get('version')).toBe('2');
        expect(target.searchParams.has('grantRevision')).toBe(seal !== originalSeal);
        const [history] = await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'GET' && new URL(r.url()).pathname === rosterHistory),
          page.waitForURL(target.href, { waitUntil: 'commit' }),
          link.press('Enter'),
        ]);
        expect(history.status()).toBe(200);
        await expectView(page.getByRole('heading', { name: '原授予采用的名单第 2 版' })).toBeVisible();
        const source = page.getByText(/授予金额.*授予原号/);
        await expectView(source).toContainText('授予金额 ' + amount + ' 元');
        await expectView(source).toContainText('本版授予承接任职：雇用记录 ' + payRecord);
        await expectView(page.getByText(/雇用记录 0 · 符合资格.*名单所选发薪任职/)).toBeVisible();
        await expectView(page.getByText(/雇用记录 1 · 排除/)).toBeVisible();
        await button('返回工资封存与更正').press('Enter');
        await expectView(selection).toHaveValue(seal);
      });
    }
    await page.goto(worksheet);
    await zoom.setZoom(1);
    await button('撤回原授予').press('Enter');
    await page.getByLabel('撤改依据').fill('合成撤回');
    await assess(page, side, 0);
    await verifyGrantReceipt(page, 'WITHDRAW', activity);
    await expectView(page.getByText('可用预算 19,000.00 元')).toBeVisible();
    await expectView(page.getByRole('button', { name: new RegExp(term.name + '.*已撤回') })).toBeVisible();
    const withdrawn = await sealBonus();
    const origin = new URL(page.url());
    expect(origin.searchParams.get('assignment')).toBe(term.assignment);
    for (const [domain, label] of [['cost', '成本与过账'], ['payment', '付款与到账']]) {
      const target = page.getByRole('link', {name: label, exact: true});
      const href = new URL((await target.getAttribute('href'))!, origin);
      expect(href.searchParams.get('assignment')).toBe(side);
      expect(href.searchParams.get('result')).toBe(withdrawn);
      const path = '/api/v1/' + domain + '/results/' + withdrawn;
      const wrong = await request(page, 'GET', path + '?assignmentId=' + term.assignment);
      expect(wrong.status).toBe(404);
      expect(wrong.body.code).toBe('FULFILLMENT_ORIGINAL');
      const [read] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === path),
        target.press('Enter'),
      ]);
      expect(read.status()).toBe(200);
      expect(new URL(read.url()).searchParams.get('assignmentId')).toBe(side);
      if (domain === 'cost') {
        await button('返回工资封存与更正').press('Enter');
        await expectView(page).toHaveURL(origin.toString());
        await expectView(page.getByLabel('选择确认记录')).toHaveValue(withdrawn);
      }
    }
    await expectView(page.getByText(/16,000.00 元 · 任职.*原付款行/)).toBeVisible();
    await button('登记实际归还').press('Enter');
    await page.getByLabel('收款回执号').fill(title + '-撤回实退');
    await page.getByLabel('实际归还（元）').fill('16000');
    await paymentForm.getByRole('button', { name: '登记实际归还' }).press('Enter');
    await expectView(page.getByText(new RegExp(title + '-撤回实退'))).toBeVisible();
    await expectView(button('登记实际归还')).toHaveCount(0);
    await page.goto(originalBookmark);
    const originalLink = page.getByRole('link', { name: '查看奖金授予原件' }).and(page.locator('a[id^="wage-bonus-' + originalSeal + '-"]'));
    await originalLink.press('Enter');
    await expectView(page.getByText(/授予金额 18,000.00 元 · 授予原号/)).toBeVisible();
    const originalURL = page.url();
    database()(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${term.who.instanceId}' AND principal_id='${term.who.subjectId}' AND assignment_id='${term.assignment}' AND action='history'`);
    const [restricted] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === rosterHistory),
      page.goto(originalURL),
    ]);
    expect(restricted.status()).toBe(404);
    await expectView(page.getByRole('heading', { name: '原授予采用的名单第 2 版' })).toHaveCount(0);
    await expectView(page.getByText(/授予金额 18,000.00 元 · 授予原号/)).toHaveCount(0);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth),
    ).toBeTruthy();
  } finally {
    await zoom.close();
  }
});
