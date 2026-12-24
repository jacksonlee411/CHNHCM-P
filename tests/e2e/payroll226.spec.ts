import { prepareHistoricalCandidate, restoreAssessment, restorePublication } from './payroll-history-support';
import { randomUUID } from 'node:crypto';
import { writeFileSync } from 'node:fs';
import { grantPayrollGroup, publishPayrollGroupRole } from './payroll-attribution-workflow';
import { expect, test, type Locator, type Page } from './fixtures';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { declarePayer, twoPosts, deskRow, readySingleCalendar, seedAward } from './payroll225-support';
import { entry, preparePay, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';

test.use({ actionTimeout: 15000 });
const nameOf = (page: Page, label: string) => page.getByRole('button', { name: label, exact: true });
async function openLink(page: Page, targetLink: string | Locator) {
  const link = typeof targetLink === 'string' ? page.getByRole('link', { name: targetLink, exact: true }) : targetLink;
  await link.focus();
  await expect(link).toBeFocused();
  const target = new URL((await link.getAttribute('href'))!, page.url()).href;
  await Promise.all([page.waitForURL(target, { timeout: 15000 }), link.press('Enter')]);
}

async function openSettlement(page: Page) {
  const title = '工资封存与更正';
  await openLink(page, title);
  await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
}

async function submit(page: Page, label: string, suffix: string, trigger = nameOf(page, label)) {
  await expect(trigger).toBeEnabled();
  const [r] = await Promise.all([
    page.waitForResponse(
      (r) => new URL(r.url()).pathname.endsWith(suffix) && r.request().method() === 'POST',
    ),
    trigger.press('Enter'),
  ]);
  expect(r.status(), await r.text()).toBe(200);
  return r.json();
}
async function prepareSingle(page: Page, name: string, month: string, basic: string) {
  const x = await preparePay(page, { name, minimum: '2000', guidance: '8000', deferRateChange: true });
  await seedAward(page, x.assignment, x.planId, month + '-01', basic);
  const group = await readySingleCalendar(page, x, month, true);
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: x.componentId,
    purpose: 'BASE_PAY',
    item: 'BASIC',
    from: entry,
    frequency: 'MONTH',
    factor: 1,
    expectedRevision: '',
  });
  return { ...x, group };
}
async function allowance(page: Page, id: string, from: string, daily: boolean) {
  const item = daily ? 'MEAL' : 'ALLOWANCE',
    frequency = daily ? 'DAY' : 'MONTH',
    amount = daily ? '25.50' : '7600';
  const component = {
    id: randomUUID(),
    code: item,
    name: daily ? '出勤餐补' : '岗位津贴',
    nature: 'ALLOWANCE',
    method: 'FIXED',
    currency: 'CNY',
    unit: 'PER_' + frequency,
    frequency,
    precision: 2,
    entitlement: 'ASSIGNMENT',
    amount,
  };
  const plan = await postAwardFixture(page, 'compensation/plans', {
    action: 'CREATE',
    code: 'B' + randomUUID().slice(0, 7),
    effectiveDate: entry,
    changes: { name: component.name, scope: { mode: 'ENTERPRISE' }, components: [component] },
  });
  const path = 'compensation/assignments/' + id + '/allowances';
  const choice = (await request(page, 'GET', '/api/v1/' + path + '?businessAt=' + from)).body.choices.find(
    (v: { componentId: string }) => v.componentId === component.id,
  );
  const cmd = {
    planId: plan.objectId,
    componentId: component.id,
    planRevision: choice.planRevision,
    payAssignment: id,
    from,
    mode: 'FIXED',
    amount,
  };
  const decision = await postAwardFixture(page, path, cmd);
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: component.id,
    purpose: 'RECURRING_ALLOWANCE',
    item,
    from: entry,
    frequency,
    factor: 1,
    expectedRevision: '',
  });
  return { decision, cmd, path };
}
async function roles(page: Page, entity: string) {
  for (const role of ['withholding', 'contribution']) {
    const path = 'legal-entities/' + entity + '/purposes';
    const v = (await request(page, 'GET', '/api/v1/' + path)).body;
    await postAwardFixture(page, path, {
      expectedVersion: v.version,
      row: { id: randomUUID(), role, kind: 'declaration', from: entry, basis: '上海合成责任登记' },
    });
  }
}
// These originals precede the switch to regular net pay. Confirmation of
// an open old candidate is forbidden, even when the clerk may seal pay.
// 045 independently covers the current browser preparation and confirmation.
async function original226(
  page: Page, sample: { assignment: string; employerId: string },
  kind: 'tax' | 'contribution', gross: string, amount: string, month = '2027-04',
) {
  const label = kind === 'tax' ? '税务评估' : '参缴义务';
  const record = await restoreAssessment(page, sample, month, kind, gross, amount);
  await openLink(page, label);
  await expect(page.getByText(record.revision, { exact: true })).toBeVisible();
  await expect(nameOf(page, '更正' + label)).toHaveCount(0);
  await nameOf(page, '返回工资封存与更正').press('Enter');
  await expect(page.getByRole('link', { name: label, exact: true })).toBeFocused();
}

async function days(page: Page, absence: boolean, n: number, existing = false) {
  const label = absence ? '无薪缺勤' : '出勤月结';
  await openLink(page, label);
  await nameOf(page, existing ? '更正确认' : '登记并确认').press('Enter');
  await page.getByLabel(absence ? '无薪缺勤天数' : '实际出勤天数').fill(String(n));
  if (absence)
    await page
      .getByLabel('实际日期')
      .fill(Array.from({ length: n }, (_, i) => '2027-04-' + String(i + 1).padStart(2, '0')).join('\n'));
  const saved = await submit(page, '确认保存', absence ? '/absence' : '/attendance');
  await expect(page.getByText(saved.revision, { exact: true })).toBeVisible();
  return saved;
}
async function action(page: Page, label: string, path: string, fields: Record<string, string> = {}) {
  const form = page.locator('form');
  await expect(form).toHaveCount(0);
  const start = nameOf(page, label);
  await expect(start).toBeEnabled();
  await start.press('Enter');
  await expect(form).toBeVisible();
  for (const [name, value] of Object.entries(fields)) await form.getByLabel(name).fill(value);
  const result = await submit(page, label, path, form.getByRole('button', { name: label, exact: true }));
  await expect(form).toHaveCount(0);
  return result;
}
async function payAndClear(page: Page, result: string, amount: string) {
  await openLink(page, '付款与到账');
  const path = '/payment/results/' + result;
  const request = await action(page, '建立付款请求', path);
  expect(request.lines).toHaveLength(1);
  expect(request.lines[0].cents).toBe(Number(amount) * 100);
  await nameOf(page, '登记逐笔到账').press('Enter');
  await page.getByLabel('渠道回执号').fill('CR-' + request.id);
  await page.getByRole('combobox', { name: '付款行' }).click();
  await page.getByRole('option').first().click();
  await page.getByLabel('本次到账金额（元）').fill(amount);
  const cleared = await submit(page, '登记逐笔到账', path);
  expect(cleared.status).toBe('CREDITED');
  expect(cleared.lines[0].creditedCents).toBe(Number(amount) * 100);
  await expectNextTaskFocus(page, 'to-absence', () => nameOf(page, '返回工资封存与更正').press('Enter'));
}
// A keyboard user can select the next task as soon as it mounts, before the next paint.
async function expectNextTaskFocus(page: Page, id: string, finish: () => Promise<unknown>) {
  await page.evaluate(id => {
    const mounted = new MutationObserver(() => {
      const next = document.getElementById(id);
      if (!next) return;
      mounted.disconnect();
      next.focus();
    });
    mounted.observe(document.body, { childList: true, subtree: true });
  }, id);
  await finish();
  const next = page.locator('#' + id);
  await expect(next).toBeVisible({ timeout: 30_000 });
  await page.evaluate(() => new Promise<void>((done) => {
    requestAnimationFrame(() => requestAnimationFrame(() => done()));
  }));
  await expect(next).toBeFocused();
}
for (const zoomed of [false, true]) {
  for (const scenario of ['餐补', '双主体', '连续更正'] as const) {
    test(
      '226 ' + scenario + (scenario === '餐补' ? ' 正常菜单 ' : ' 历史原件与现行办理 ') + (zoomed ? '原生 200%' : '1440×900'),
      async ({ page: initial }, info) => {
        test.setTimeout(900000);
        const zoom = zoomed ? await nativeZoomBrowser(true) : undefined,
          page = zoom?.page ?? initial;
        page.setDefaultTimeout(15000);
        try {
          await signIn(page);
          if (zoom) {
            await calibrateDesktopWindow(page);
            await zoom.setZoom(2);
          } else await page.setViewportSize({ width: 1440, height: 900 });
          const money = (text: string) => page.getByText(text + ' 元', { exact: true }).first();
          if (scenario === '餐补') {
            const x = await prepareSingle(page, '沈青', '2027-06', '8000');
            const price = await allowance(page, x.assignment, '2027-06-01', true);
            await deskRow(page, '沈青', x.assignment, '2027-06');
            await expect(nameOf(page, '执行试算')).toBeDisabled();
            await openLink(page, '出勤月结');
            await nameOf(page, '登记并确认').press('Enter');
            await page.getByLabel('实际出勤天数').fill('18');
            await nameOf(page, '取消编辑').press('Enter');
            await expect(nameOf(page, '登记并确认')).toBeFocused();
            await expect(page.getByText('本期尚无确认记录。')).toBeVisible();
            await nameOf(page, '返回工资工作台').press('Enter');
            await expect(page.getByRole('link', { name: '出勤月结', exact: true })).toBeFocused();
            const source = await days(page, false, 22);
            await nameOf(page, '返回工资工作台').press('Enter');
            const trial = await submit(page, '执行试算', '/trials');
            await expect(money('8,561.00')).toBeVisible();
            const bookmark = page.url();
            await openLink(page, '查看数量原件');
            await expect(page.getByText(source.revision, { exact: true })).toBeVisible();
            await nameOf(page, '返回工资试算').press('Enter');
            await expect(page.getByRole('link', { name: '查看数量原件' })).toBeFocused();
            await openLink(page, '查看单价原件');
            await expect(page.getByRole('heading', { name: '个人待遇原件' })).toBeVisible();
            await expect(page.getByText(/25\.50/).first()).toBeVisible();
            await nameOf(page, '返回工资试算').press('Enter');
            await expect(page.getByRole('link', { name: '查看单价原件' })).toBeFocused();
            await page.goto(bookmark);
            await expect(money('8,561.00')).toBeVisible();
            expect(trial.lines.find((l: { frequency: string }) => l.frequency === 'DAY')).toMatchObject({
              revision: price.decision.revision,
              exact: '561',
              time: { revision: source.revision },
            });
            await deskRow(page, '沈青', x.assignment, '2027-06');
            await openSettlement(page);
            await openLink(page, '无薪缺勤');
            await nameOf(page, '登记并确认').press('Enter');
            await page.getByLabel('无薪缺勤天数').fill('1');
            await page.getByLabel('实际日期').fill('2027-06-01');
            const absence = await submit(page, '确认保存', '/absence');
            await deskRow(page, '沈青', x.assignment, '2027-06');
            await expect(nameOf(page, '执行试算')).toBeDisabled();
            await expect(page.getByText(/缺勤确认已变化/).first()).toBeVisible();
            const reconciled = await days(page, false, 22, true);
            expect(reconciled.absenceCoverage).toBe(absence.revision);
            await nameOf(page, '返回工资工作台').press('Enter');
            const corrected = await submit(page, '执行试算', '/trials');
            expect(corrected.absenceRevision).toBe(absence.revision);
            expect(corrected.attendanceRevision).toBe(reconciled.revision);
          } else if (scenario === '双主体') {
            const x = await twoPosts(page, { name: '周澄', sideStart: '2027-04-01', sideAmount: '2000' });
            const cn = (await request(page, 'GET', '/api/v1/country-regions?q=CN')).body.items.find(
              (v: { code: string }) => v.code === 'CN',
            );
            const saved = await request(
              page,
              'POST',
              '/api/v1/legal-entities',
              {
                code: 'L' + randomUUID().slice(0, 7),
                name: '江南第二付款主体',
                countryRegionId: cn.id,
                subjectType: 'legal_person',
                registrationType: '登记证',
                registrationNumber: 'SH-' + randomUUID().slice(0, 7),
                establishingOrganization: '合成设立单位',
                operationType: 'CREATE',
                operationReason: 'NEW_LEGAL_ENTITY',
              },
              randomUUID(),
            );
            expect(saved.status, saved.body.message).toBe(201);
            const payer = saved.body.legalEntityId;
            await declarePayer(page, payer);
            for (const [id, employerId] of [
              [x.assignment, x.employerId],
              [x.side, payer],
            ]) {
              const group = await postAwardFixture(page, 'payroll/groups', {
                code: 'G' + randomUUID().slice(0, 6),
                name: id === x.assignment ? '江南主岗' : '江南兼岗',
                employerId,
                basis: 'CALENDAR',
                payDay: 10,
                from: entry,
              });
              await postAwardFixture(page, 'payroll/assignments/' + id + '/membership', {
                from: '2027-04-01',
                basis: '上海合成聘用',
                shares: [{ groupId: group.id, percent: '100' }],
              });
              await postAwardFixture(page, 'payroll/member-calendars', {
                groupId: group.id,
                month: '2027-04',
                payDate: '',
              });
            }
            await roles(page, x.employerId);
            await deskRow(page, '周澄', x.assignment);
            await openSettlement(page);
            await original226(page, x, 'tax', '10000', '0');
            await original226(page, x, 'contribution', '0', '1000');
            const bookmark = new URL(page.url());
            const desk = '/api/v1/payroll/assignments/' + x.assignment + '/settlement?periodId=' + bookmark.searchParams.get('period');
            for (const linkedMonth of ['2027-05', '']) {
              if (linkedMonth) bookmark.searchParams.set('month', linkedMonth);
              else bookmark.searchParams.delete('month');
              await page.goto(bookmark.href);
              await expect(page.getByRole('heading', { name: '2027-04 办理依据' })).toBeVisible();
              for (const label of ['出勤月结', '无薪缺勤', '税务评估', '参缴义务']) {
                await expect(page.getByRole('link', { name: label, exact: true })).toHaveAttribute('href', /month=2027-04/);
              }
              const before = await request(page, 'GET', desk);
              expect(before.status).toBe(200);
              expect(before.body.month).toBe('2027-04');
              expect(before.body.candidates || []).toHaveLength(0);
              expect(before.body.results || []).toHaveLength(0);
            }
            await prepareHistoricalCandidate(page, x);
            await submit(page, '取消候选', '/cancel');
            await expect(nameOf(page, '确认封存')).toHaveCount(0);
            const historical = await prepareHistoricalCandidate(page, x);
            await expect(money('9,000.00')).toBeVisible();
            const result = await restorePublication(page, x, historical);
            expect(result.net.map((n: { cents: number }) => n.cents).sort()).toEqual([200000, 700000]);
            const slip = await submit(page, '发布工资单', '/publish');
            expect(slip.resultId).toBe(result.id);
            await openLink(page, '付款与到账');
            const path = '/payment/results/' + result.id;
            const bank = await action(page, '建立付款请求', path);
            await action(page, '登记状态未知', path);
            await action(page, '登记银行受理', path, { 渠道回执号: 'ACK-' + bank.id });
            const acknowledged = await action(page, '查询原付款请求', path);
            expect(acknowledged.status).toBe('ACCEPTED');
            expect(acknowledged.lines.every((line: { creditedCents: number }) => line.creditedCents === 0)).toBe(true);
            await expect(page.getByText('银行已受理', { exact: true })).toBeVisible();
            await action(page, '登记状态未知', path);
            await nameOf(page, '登记逐笔到账').press('Enter');
            await page.getByLabel('渠道回执号').fill('CR-' + bank.id);
            await page.getByRole('combobox', { name: '付款行' }).click();
            await page.getByRole('option', { name: /2,000\.00/ }).click();
            await page.getByLabel('本次到账金额（元）').fill('2000');
            await submit(page, '登记逐笔到账', path);
            const queried = await action(page, '查询原付款请求', path);
            expect(queried.id).toBe(bank.id);
            expect(queried.status).toBe('PARTIAL');
            await expect(page.getByText(/应付 7,000.00 元 · 已到账 0.00 元/)).toBeVisible();
            await nameOf(page, '返回工资封存与更正').press('Enter');
            await expect(page.getByRole('link', { name: '付款与到账' })).toBeFocused();
          } else {
            const x = await prepareSingle(page, '林禾', '2027-04', '3000');
            const extra = await allowance(page, x.assignment, '2027-04-01', false);
            await roles(page, x.employerId);
            await deskRow(page, '林禾', x.assignment);
            await openSettlement(page);
            await days(page, true, 6);
            await nameOf(page, '返回工资封存与更正').press('Enter');
            const coverage = await days(page, false, 20);
            expect(coverage.absenceCoverage).toBeTruthy();
            await nameOf(page, '返回工资封存与更正').press('Enter');
            await original226(page, x, 'tax', '10000', '0');
            await original226(page, x, 'contribution', '0', '0');
            const historical = await prepareHistoricalCandidate(page, x);
            const original = await restorePublication(page, x, historical);
            const slip1 = await submit(page, '发布工资单', '/publish');
            await payAndClear(page, original.id, '10000');
            let prior = original;
            for (const [count, gross, delta] of [
              [1, 10500, 50000],
              [3, 10300, -20000],
            ]) {
              await days(page, true, count, true);
              await nameOf(page, '返回工资封存与更正').press('Enter');
              await expect(page.getByText(/已确认来源发生变化/)).toBeVisible();
              await original226(page, x, 'tax', String(gross), '0');
              const replacement = await prepareHistoricalCandidate(page, x);
              const result = await restorePublication(page, x, replacement);
              expect(result).toMatchObject({ grossDeltaCents: delta, previous: prior.id });
              prior = result;
            }
            await payAndClear(page, prior.id, '300');
            const slip2 = await submit(page, '发布替代工资单', '/publish');
            expect(slip2.replaces).toBe(slip1.id);
            await openLink(page, '成本与过账');
            const path = '/cost/results/' + prior.id;
            const baselineMonth = zoomed ? '2027-06' : '2027-04';
            // The payroll history case posts April wages in May. Use a separate open period for this correction.
            const postingMonth = zoomed ? '2027-07' : '2027-10';
            await nameOf(page, '开放会计期').press('Enter');
            await nameOf(page, '取消办理').press('Enter');
            await expect(nameOf(page, '开放会计期')).toBeFocused();
            await page.keyboard.press('Enter');
            await page.locator('form').getByLabel('会计期间').fill(baselineMonth);
            await expectNextTaskFocus(page, 'do-prepare', () => submit(page, '开放会计期', path));
            await page.keyboard.press('Enter');
            await page.locator('form').getByLabel('会计期间').fill(baselineMonth);
            const baseline = await submit(page, '生成成本凭证', path);
            expect(baseline.postingMonth).toBe(baselineMonth);
            const sql = database();
            const { instanceId } = (await request(page, 'GET', '/api/v1/session')).body;
            const closeCount = () => Number(sql(
              `SELECT count(*) FROM cost.period_state WHERE instance_id='${instanceId}' AND month='${baselineMonth}-01' AND NOT open`,
            ));
            const pendingCount = () => Number(sql(
              `SELECT count(*) FROM cost.journal j
               LEFT JOIN cost.posting_receipt r ON (r.instance_id,r.journal_id)=(j.instance_id,j.id)
               WHERE j.instance_id='${instanceId}' AND j.posting_month='${baselineMonth}-01' AND r.journal_id IS NULL`,
            ));
            const beforeClose = closeCount();
            expect(pendingCount()).toBe(1);
            await nameOf(page, '关闭会计期').press('Enter');
            const closeForm = page.locator('form');
            await closeForm.getByLabel('会计期间').fill(baselineMonth);
            const [pendingClose] = await Promise.all([
              page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith(path)),
              closeForm.getByRole('button', { name: '关闭会计期', exact: true }).press('Enter'),
            ]);
            expect(pendingClose.status()).toBe(409);
            expect((await pendingClose.json()).message).toContain('待查过账凭证');
            expect(closeCount()).toBe(beforeClose);
            await nameOf(page, '取消办理').press('Enter');
            await action(page, '登记过账回执', path, { 渠道回执号: 'GL-' + prior.id });
            expect(pendingCount()).toBe(0);
            await action(page, '关闭会计期', path, { 会计期间: baselineMonth });
            expect(closeCount()).toBe(beforeClose + 1);
            await nameOf(page, '返回工资封存与更正').press('Enter');
            await seedAward(page, x.assignment, x.planId, '2027-04-16', '3400', 'ADJUST');
            await postAwardFixture(page, extra.path, {
              ...extra.cmd,
              amount: '7400',
              allowanceId: extra.decision.allowanceId,
              expectedVersion: extra.decision.revision,
            });
            const revised = await prepareHistoricalCandidate(page, x);
            const same = await restorePublication(page, x, revised);
            expect(same).toMatchObject({ netCents: 1030000, netDeltaCents: 0 });
            expect((await submit(page, '发布替代工资单', '/publish')).replaces).toBe(slip2.id);
            await openLink(page, '成本与过账');
            const target = '/cost/results/' + same.id;
            await action(page, '开放会计期', target, { 会计期间: postingMonth });
            const correction = await action(page, '生成成本凭证', target, { 会计期间: postingMonth });
            expect(correction.postingMonth).toBe(postingMonth);
            expect(correction.entries.map((v: { deltaCents: number }) => v.deltaCents).sort()).toEqual([
              -20000, 20000,
            ]);
            expect(
              correction.entries.every((v: { previousJournal: string }) => v.previousJournal === baseline.id),
            ).toBe(true);
            const posted = await action(page, '登记过账回执', target, { 渠道回执号: 'GL-' + same.id });
            await expect(page.getByText(new RegExp(posted.receipt))).toBeVisible();
            await action(page, '关闭会计期', target, { 会计期间: postingMonth });
          }
          expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(
            true,
          );
          await info.attach('验收视口', {
            body: JSON.stringify(
              await page.evaluate(() => ({ width: innerWidth, height: innerHeight, zoom: devicePixelRatio })),
            ),
            contentType: 'application/json',
          });
        } finally {
          await zoom?.close();
        }
      },
    );
  }
}

import { settlementOperators, type Duty } from './payroll226-operators';
import { openPersonnel } from './app-navigation';
import { checkPersonalCosts } from './benefit-personal-costs';
import { checkBenefitManagement } from './benefit-management';
import { checkTimeWithdrawal } from './worktime-withdrawal';

for (const zoomed of [false, true]) {
  test('321 福利参与和费用办理、撤回分权、原件及再确认 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page }) => {
      test.setTimeout(180_000);
      await checkBenefitManagement(page, zoomed);
    });
  test('321 仅凭本岗福利个人费用读权查同额多件、前版及撤权 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page }) => {
      test.setTimeout(180_000);
      await checkPersonalCosts(page, zoomed);
    });
  for (const kind of ['attendance', 'absence'] as const) {
    const source = kind === 'attendance' ? '出勤' : '缺勤';
    test('321 ' + source + '确认与撤回分权、撤权拒办和同量重新确认 ' + (zoomed ? '原生 200%' : '1440×900'),
      async ({ page: admin }, info) => {
        test.setTimeout(180_000);
        await checkTimeWithdrawal(admin, kind, zoomed, info);
      });
  }
}

for (const zoomed of [false, true]) {
  test('321 追溯离岗后从任职查原出勤及撤读 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: admin }, info) => {
      test.setTimeout(180_000);
      await signIn(admin);
      await expect(admin.getByRole('heading', { name: '业务单元', exact: true })).toBeVisible();
      const tag = randomUUID().slice(0, 8);
      const person = await seed(admin, true, entry, { name: '追溯出勤' + tag, arrival: entry });
      const { assignment } = await postAwardFixture(admin, 'hires', {
        person: person.id, employer: person.employerId, department: person.departmentId,
        job: person.jobId, arrival: entry, notice: '合成任职决定',
      });
      const path = 'worktime/assignments/' + assignment;
      const attendance = path + '/attendance?month=2027-06';
      const absence = await postAwardFixture(admin, path + '/absence?month=2027-06', { days: 0 });
      const first = await postAwardFixture(admin, attendance, { days: 22 });
      const latest = await postAwardFixture(admin, attendance, { days: 23, expectedRevision: first.revision });
      expect(latest).toMatchObject({ previous: first.revision, absenceCoverage: absence.revision });
      const users = await settlementOperators(admin, { ...person, assignment }, tag, ['personnel'], (_, work) => work());
      const day = '2027-05-31';
      const term = 'assignments/' + assignment;
      const before = await request(admin, 'GET', '/api/v1/' + term + '?businessAt=' + day);
      expect(before.status).toBe(200);
      const leave = await postAwardFixture(admin, term + '/leave', {
        expectedSourceVersion: before.body.sourceVersion, date: day, meaning: 'last-active', notice: '合成追溯离岗',
      });

      const width = zoomed ? 1280 : 1440;
      const session = await nativeZoomBrowser(true, width);
      try {
        const page = session.page;
        page.setDefaultTimeout(15_000);
        await signIn(page, users.personnel!);
        await calibrateDesktopWindow(page, width);
        await session.setZoom(zoomed ? 2 : 1);
        const viewport = await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]);
        expect(viewport).toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
        const { instanceId, subjectId: subject } = (await request(page, 'GET', '/api/v1/session')).body;
        const command = (operation: string, fields: object) => postAwardFixture(admin, 'access/commands', {
          instanceId, requestId: randomUUID(), operation, ...fields,
        });
        const name = '本岗出勤量' + tag;
        const { target: role } = await command('role.add', {
          version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['worktime.attendance.read'] },
          newScope: { kind: 'scope', name: name + '范围', targetKind: 'payroll_source_assignment', targetId: assignment },
          newFields: { kind: 'fields', name: name + '字段', readFields: ['quantity'] },
        });
        const { target: grant } = await command('grant.issue', { subject, role, configId: role, source: 'duty' });
        await openPersonnel(page);
        const search = page.getByRole('textbox', { name: '姓名或人员编号' });
        await search.fill(person.name);
        await search.press('Enter');
        await page.locator('a[data-object-link][href*="/assignments/' + assignment + '"]').filter({ hasText: person.name }).press('Enter');
        const job = page.getByRole('tab', { name: '职务信息', exact: true });
        if (await job.getAttribute('aria-selected') !== 'true') await job.press('Enter');
        const link = page.getByRole('link', { name: '出勤月结', exact: true });
        const month = page.getByLabel('办理所属月');
        async function choose(value: string, available: boolean) {
          const [response] = await Promise.all([
            page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + path + '/access' &&
              new URL(r.url()).searchParams.get('month') === value),
            month.fill(value),
          ]);
          expect(response.status()).toBe(200);
          expect(await response.json()).toMatchObject({ attendanceRead: available, attendance: false, absenceRead: false });
          if (available) await expect(link).toHaveAttribute('href', new RegExp('month=' + value));
          else await expect(page.getByText('本月无可用事项。', { exact: true })).toBeVisible();
          await expect(link).toHaveCount(available ? 1 : 0);
        }
        await choose('2027-07', false);
        await choose('2027-06', true);
        const bookmark = new URL((await link.getAttribute('href'))!, page.url());
        const check = await session.context.newPage();
        try {
          const lookups: string[] = [];
          check.on('request', r => {
            if (new URL(r.url()).pathname.startsWith('/api/v1/worktime/assignments/')) lookups.push(r.url());
          });
          for (const suffix of ['&month=2027-07', '&assignment=' + randomUUID(), '&task=absence']) {
            await check.goto(bookmark.href + suffix);
            await expect(check.getByRole('alert').filter({ hasText: '无法定位假勤记录' })).toBeVisible();
            await expect(check.getByText(latest.revision, { exact: true })).toHaveCount(0);
          }
          const duplicate = new URL(page.url());
          duplicate.searchParams.append('settlementMonth', '2027-07');
          await check.goto(duplicate.href);
          await expect(check.getByRole('alert').filter({ hasText: '请选择一个办理所属月' })).toBeVisible();
          await expect(check.getByRole('link', { name: '出勤月结', exact: true })).toHaveCount(0);
          expect(lookups).toEqual([]);
        } finally {
          await check.close();
          await page.bringToFront();
        }
        await openLink(page, '出勤月结');
        await expect(page.getByText(latest.revision, { exact: true })).toBeVisible();
        await expect(page.getByText('23 天', { exact: true })).toBeVisible();
        await expect(nameOf(page, '更正确认')).toHaveCount(0);
        await expect(page.getByRole('link', { name: '查看覆盖的缺勤原件' })).toHaveCount(0);
        const prior = page.getByRole('link', { name: '查看前一修订', exact: true });
        const [read] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + path + '/attendance' &&
            new URL(r.url()).searchParams.get('revision') === first.revision),
          openLink(page, '查看前一修订'),
        ]);
        expect(read.status()).toBe(200);
        const old = await read.json();
        expect(old).toMatchObject({ canConfirm: false, record: {
          assignmentId: assignment, revision: first.revision, month: '2027-06', days: 22,
        } });
        expect(old.record.absenceCoverage).toBeUndefined();
        expect(old.record.operator).toBeUndefined();
        await info.attach('在岗段移出六月后原出勤可读', {
          body: JSON.stringify({ viewport, assignment, day, leave: leave.revision, first: old.record.revision,
            latest: latest.revision, month: old.record.month, days: old.record.days, canConfirm: old.canConfirm }),
          contentType: 'application/json',
        });
        const original = page.getByText(first.revision, { exact: true });
        await expect(original).toBeVisible();
        await expect(page.getByText('22 天', { exact: true })).toBeVisible();
        await expect(nameOf(page, '更正确认')).toHaveCount(0);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
        await nameOf(page, '返回本次确认').press('Enter');
        await expect(prior).toBeFocused();
        await nameOf(page, '返回任职资料').press('Enter');
        await expect(link).toBeFocused();
        await expect(month).toHaveValue('2027-06');
        await choose('2027-07', false);
        await choose('2027-06', true);
        await openLink(page, '出勤月结');
        await openLink(page, '查看前一修订');
        await expect(original).toBeVisible();
        // Disable Playwright's forced focus on each tab before testing a real focus refresh.
        async function nativeFocus(target: Page) {
          const client = await session.context.newCDPSession(target);
          await client.send('Emulation.setFocusEmulationEnabled', { enabled: true });
          await client.send('Emulation.setFocusEmulationEnabled', { enabled: false });
        }
        await nativeFocus(page);
        const otherTab = await session.context.newPage();
        await nativeFocus(otherTab);
        await otherTab.bringToFront();
        await expect.poll(() => otherTab.evaluate(() => document.hasFocus())).toBe(true);
        await expect.poll(() => page.evaluate(() => document.hasFocus())).toBe(false);
        await command('grant.revoke', { subject, id: grant, revision: 1 });
        const [denied] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + path + '/attendance' &&
            new URL(r.url()).searchParams.get('revision') === first.revision && r.status() === 403),
          page.bringToFront(),
        ]);
        await expect.poll(() => page.evaluate(() => document.hasFocus())).toBe(true);
        expect(await denied.text()).not.toContain(first.revision);
        await expect(page.getByRole('alert').filter({ hasText: '当前权限不能查看此项原件' })).toBeVisible();
        await expect(original).toHaveCount(0);
        await expect(page.getByText('22 天', { exact: true })).toHaveCount(0);
        await nameOf(page, '返回本次确认').press('Enter');
        await expect(page.getByRole('alert').filter({ hasText: '当前权限不能查看此项原件' })).toBeVisible();
        await expect(page.getByText(latest.revision, { exact: true })).toHaveCount(0);
        await nameOf(page, '返回任职资料').press('Enter');
        await expect(month).toHaveValue('2027-06');
        await expect(page.getByText('本月无可用事项。', { exact: true })).toBeVisible();
        await expect(link).toHaveCount(0);
        expect((await request(page, 'GET', '/api/v1/' + attendance)).status).toBe(403);
        await info.attach('追溯离岗后出勤原件', {
          body: JSON.stringify({ viewport, assignment, day, leave: leave.revision, first: first.revision,
            latest: latest.revision, revoked: grant, denied: denied.status() }),
          contentType: 'application/json',
        });
      } finally {
        await session.close();
      }
    });
}

for (const zoomed of [false, true])
  test(
    '226 对应角色从任职及工资菜单办理并拒绝越权 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page, browser }) => {
      test.setTimeout(900000);
      await signIn(page);
      await expect(page.getByRole('heading', { name: '业务单元', exact: true })).toBeVisible();
      const tag = randomUUID().slice(0, 6);
      const x = await prepareSingle(page, '江宁', '2027-08', '8000');
      await roles(page, x.employerId);
      const logins = await settlementOperators(
        page,
        x,
        tag,
        ['time', 'tax', 'payroll', 'bank', 'cost'],
        async (_key, work) => work(),
      );
      const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
      const ctx =
          zoom?.context ??
          (await browser.newContext({
            baseURL: new URL(page.url()).origin,
            viewport: { width: 1440, height: 900 },
          })),
        actor = zoom?.page ?? (await ctx.newPage());
      let calibrated = false;
      actor.setDefaultTimeout(15000);
      async function use(duty: Duty) {
        await ctx.clearCookies();
        await signIn(actor, logins[duty]!);
        if (zoom && !calibrated) {
          await calibrateDesktopWindow(actor);
          await zoom.setZoom(2);
          calibrated = true;
        }
      }
      async function postTask(label: string) {
        await openPersonnel(actor);
        await actor.getByLabel('姓名或人员编号').fill(x.name);
        await actor.getByLabel('姓名或人员编号').press('Enter');
        await actor
          .locator('a[data-object-link][href*="' + x.assignment + '"]')
          .first()
          .press('Enter');
        await actor.getByLabel('办理所属月').fill('2027-08');
        await expect(actor.getByRole('link', { name: label, exact: true })).toHaveAttribute(
          'href',
          /month=2027-08/,
        );
        await openLink(actor, label);
      }
      async function wageTask() {
        await deskRow(actor, x.name, x.assignment, '2027-08');
        await openSettlement(actor);
      }
      try {
        await use('time');
        await postTask('出勤月结');
        await nameOf(actor, '登记并确认').press('Enter');
        await actor.getByLabel('实际出勤天数').fill('22');
        const confirmed = await submit(actor, '确认保存', '/attendance');
        expect(confirmed).toMatchObject({ assignmentId: x.assignment, days: 22, operator: logins.time });
        await expect(actor.getByText(confirmed.revision, { exact: true })).toBeVisible();
        await expect(actor.getByRole('region', { name: '出勤月结正文' }).getByText(logins.time!, { exact: true })).toBeVisible();
        expect(
          (
            await request(
              actor,
              'POST',
              '/api/v1/tax/assignments/' + x.assignment + '/assessment?month=2027-08',
              {},
              randomUUID(),
            )
          ).status,
        ).toBe(403);
        await use('tax');
        let taxRevision = '';
        for (const [label, kind] of [['税务评估', 'tax'], ['参缴义务', 'contribution']] as const) {
          const record = await restoreAssessment(actor, x, '2027-08', kind, '8000', '0', logins.tax);
          expect(record.operator).toBe(logins.tax);
          if (kind === 'tax') taxRevision = record.revision;
          await postTask(label);
          await expect(actor.getByText(record.revision, { exact: true })).toBeVisible();
          await expect(nameOf(actor, '更正' + label)).toHaveCount(0);
          await nameOf(actor, '返回任职资料').press('Enter');
          await expect(actor.getByRole('link', { name: label, exact: true })).toBeFocused();
          await expect(actor.getByLabel('办理所属月')).toHaveValue('2027-08');
        }
        await use('time');
        const original = '/api/v1/tax/assignments/' + x.assignment + '/assessment?month=2027-08&revision=';
        expect(taxRevision).toBeTruthy();
        const hidden = await request(actor, 'GET', original + taxRevision);
        const unknown = await request(actor, 'GET', original + randomUUID());
        expect(hidden.status).toBe(404);
        expect(unknown.status).toBe(404);
        expect(hidden.body).toEqual(unknown.body);
        expect(hidden.body).toEqual({ code: 'STATUTORY_ORIGINAL', message: '所选税费原件不可用' });
        await use('payroll');
        await wageTask();
        await nameOf(actor, '返回工资工作台').press('Enter');
        await expect(actor.getByRole('link', { name: '工资封存与更正', exact: true })).toBeFocused();
        await openSettlement(actor);
        const historical = await prepareHistoricalCandidate(actor, x);
        const result = await restorePublication(actor, x, historical, logins.payroll);
        expect(result.operator).toBe(logins.payroll);
        expect((await submit(actor, '发布工资单', '/publish')).operator).toBe(logins.payroll);
        await expect(actor.getByRole('link', { name: '付款与到账' })).toHaveCount(0);
        await use('bank');
        await wageTask();
        await expect(nameOf(actor, '建立更正候选')).toHaveCount(0);
        await openLink(actor, '付款与到账');
        const bank = await action(actor, '建立付款请求', '/payment/results/' + result.id);
        expect(bank.lines[0].cents).toBe(800000);
        await action(actor, '登记银行受理', '/payment/results/' + result.id, {
          渠道回执号: 'ACK-' + bank.id,
        });
        expect(
          (
            await request(
              actor,
              'POST',
              '/api/v1/cost/results/' + result.id,
              { action: 'open', postingMonth: '2027-08' },
              randomUUID(),
            )
          ).status,
        ).toBe(403);
        await use('cost');
        await wageTask();
        await openLink(actor, '成本与过账');
        const path = '/cost/results/' + result.id;
        const postingMonth = zoomed ? '2027-09' : '2027-08';
        await action(actor, '开放会计期', path, { 会计期间: postingMonth });
        const voucher = await action(actor, '生成成本凭证', path, { 会计期间: postingMonth });
        expect(voucher).toMatchObject({ resultId: result.id, postingMonth });
        expect((await action(actor, '登记过账回执', path, { 渠道回执号: 'GL-' + result.id })).channel).toBe(
          'LOCAL_TEST',
        );
        await action(actor, '关闭会计期', path, { 会计期间: postingMonth });
      } finally {
        if (zoom) await zoom.close();
        else await ctx.close();
      }
    },
  );

for (const zoomed of [false, true]) {
  test('223 按组封存与独立发布工资单 ' + (zoomed ? '原生 200%' : '1440×900'), async ({ page, browser }, info) => {
    test.setTimeout(900000);
    const month = '2027-08';
    const tag = randomUUID().slice(0, 7);
    await signIn(page);
    const x = await prepareSingle(page, '按组核薪 ' + tag, month, '8000');
    const session = (await request(page, 'GET', '/api/v1/session')).body;
    const api = '/api/v1/payroll/assignments/' + x.assignment + '/settlement';
    const sql = database();
    const counts = (candidate: string) => sql(
      'SELECT count(r.id),count(s.id) FROM payroll.sealed_result r LEFT JOIN payroll.payslip s ' +
      "ON (s.instance_id,s.result_id)=(r.instance_id,r.id) WHERE r.instance_id='" + session.instanceId + "' AND r.candidate_id='" + candidate + "'",
    );
    await roles(page, x.employerId);
    await deskRow(page, x.name, x.assignment, month);
    await openSettlement(page);
    await original226(page, x, 'tax', '8000', '0', month);
    await original226(page, x, 'contribution', '0', '0', month);
    const initial = await prepareHistoricalCandidate(page, x);
    const periodId = initial.periodId;
    const ga = x.group;
    const gb = await postAwardFixture(page, 'payroll/groups', {
      code: 'B' + tag, name: '乙组 ' + tag, definitionId: ga.definitionId, employerId: x.employerId,
      from: entry, basis: 'CALENDAR', payDay: 10,
    });
    await postAwardFixture(page, 'payroll/member-calendars', { groupId: gb.id, month, payDate: '' });
    const users = await settlementOperators(page, x, tag, ['sealer', 'publisher'], (_, work) => work());
    const sealRole = '工资封存 ' + tag, publishRole = '工资单发布 ' + tag;
    await publishPayrollGroupRole(page, sealRole, ['正式封存及确认更正']);
    await publishPayrollGroupRole(page, publishRole, ['发布工资单']);
    const sealA = await grantPayrollGroup(page, users.sealer!, sealRole, ga);
    const publishA = await grantPayrollGroup(page, users.publisher!, publishRole, ga);
    const zoom = zoomed ? await nativeZoomBrowser(true, 1440) : undefined;
    const ctx = zoom?.context ?? await browser.newContext({ baseURL: new URL(page.url()).origin, viewport: { width: 1440, height: 900 } });
    const actor = zoom?.page ?? await ctx.newPage();
    const openWages = async (who: string) => {
      await ctx.clearCookies();
      await signIn(actor, who);
      await deskRow(actor, x.name, x.assignment, month);
      await openSettlement(actor);
    };
    try {
      await openWages(users.sealer!);
      if (zoom) {
        await calibrateDesktopWindow(actor, 1440);
        await zoom.setZoom(2);
      }
      expect(counts(initial.id)).toBe('0|0');
      const firstResult = await restorePublication(actor, x, initial, users.sealer);
      expect(firstResult.candidateId).toBe(initial.id);
      expect(counts(initial.id)).toBe('1|0');
      await expect(nameOf(actor, '发布工资单')).toHaveCount(0);

      await postAwardFixture(page, 'payroll/assignments/' + x.assignment + '/membership', {
        expectedVersion: initial.trials[0].lines[0].member.membershipRevision, from: month + '-01',
        basis: '合成六四分摊', shares: [{groupId: ga.id, percent: '60'},{groupId: gb.id, percent: '40'}],
      });
      const full = await request(page, 'POST', api + '/prepare', {periodId}, randomUUID());
      expect(full.status, full.body.message).toBe(200);
      const candidateId = full.body.id;
      await actor.reload();
      const pending = actor.locator('section').filter({ has: actor.getByRole('heading', { name: '待确认工资', exact: true }) });
      await expect(pending).toBeVisible();
      await pending.locator('summary').press('Enter');
      const trialSource = actor.locator('#wage-trial-' + candidateId + '-' + full.body.trials[0].id);
      await trialSource.press('Enter');
      await expect(actor).toHaveURL(new RegExp('trial=' + full.body.trials[0].id));
      const other = await request(page, 'POST', api + '/prepare', {periodId}, randomUUID());
      expect(other.status, other.body.message).toBe(200);
      expect(other.body.id).not.toBe(candidateId);
      if (zoomed) await actor.goBack();
      else await nameOf(actor, '返回工资封存与更正').press('Enter');
      const choice = actor.getByRole('combobox', { name: '选择候选' });
      await expect(choice).toHaveValue(candidateId);
      await expect(trialSource).toBeVisible();
      await expect(trialSource).toBeFocused();
      // Even selecting the same candidate starts a new authorized read.
      // Wait for the chosen period and its controls before opening the original.
      const [refreshed] = await Promise.all([
        actor.waitForResponse(r => {
          const url = new URL(r.url());
          return r.request().method() === 'GET' && url.pathname === api && url.searchParams.get('periodId') === periodId;
        }, { timeout: 15000 }),
        choice.selectOption(candidateId),
      ]);
      expect(refreshed.status()).toBe(200);
      await expect(choice).toHaveValue(candidateId);
      await expect(choice).toBeFocused();
      const original = actor.locator('[id^="wage-base-' + candidateId + '-"]').first();
      await openLink(actor, original);
      await nameOf(actor, '返回工资封存与更正').press('Enter');
      await expect(choice).toHaveValue(candidateId);
      await expect(original).toBeFocused();
      await expect(nameOf(actor, '确认封存')).toHaveCount(0);
      expect((await request(actor, 'POST', api + '/confirm', {periodId, candidateId}, randomUUID())).status).toBe(403);
      expect(counts(candidateId)).toBe('0|0');
      const sealB = await grantPayrollGroup(page, users.sealer!, sealRole, gb);
      await actor.reload();
      await choice.selectOption(other.body.id);
      const cancelled = await request(page, 'POST', api + '/cancel', {periodId, candidateId: other.body.id}, randomUUID());
      expect(cancelled.status, cancelled.body.message).toBe(200);
      await actor.reload();
      await expect(choice).toHaveValue('');
      await expect(nameOf(actor, '确认封存')).toHaveCount(0);
      await choice.selectOption(candidateId);
      const selectedResult = actor.getByRole('combobox', { name: '选择确认记录' });
      await expect(selectedResult).toHaveValue(firstResult.id);
      const sealed = await restorePublication(actor, x, full.body, users.sealer);
      expect(sealed.candidateId).toBe(candidateId);
      await expect(selectedResult).toHaveValue(sealed.id);
      expect(new URL(actor.url()).searchParams.get('result')).toBe(sealed.id);
      const publish = '/api/v1/payroll/results/' + sealed.id + '/publish';
      expect((await request(actor, 'POST', publish, {}, randomUUID())).status).toBe(403);
      expect(counts(candidateId)).toBe('1|0');

      await openWages(users.publisher!);
      await selectedResult.selectOption(sealed.id);
      await expect(actor.getByText(sealed.id, { exact: true })).toBeVisible();
      await expect(nameOf(actor, '建立更正候选')).toHaveCount(0);
      await expect(nameOf(actor, '发布工资单')).toHaveCount(0);
      expect((await request(actor, 'POST', publish, {}, randomUUID())).status).toBe(403);
      expect(counts(candidateId)).toBe('1|0');
      const publishB = await grantPayrollGroup(page, users.publisher!, publishRole, gb);
      await actor.reload();
      const sent = actor.waitForRequest(r => r.method() === 'POST' && new URL(r.url()).pathname === publish);
      const slip = await submit(actor, '发布工资单', '/publish');
      expect(slip.resultId).toBe(sealed.id);
      const key = (await (await sent).allHeaders())['idempotency-key'];
      expect(key).toBeTruthy();
      const replay = await request(actor, 'POST', publish, {}, key);
      expect(replay.status, replay.body.message).toBe(200);
      expect(replay.body.id).toBe(slip.id);
      expect(counts(candidateId)).toBe('1|1');
      await expect(actor.getByText(new RegExp(slip.id))).toBeVisible();
      expect(await actor.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
      const proof = info.outputPath('group-settlement.json');
      writeFileSync(proof, JSON.stringify({
        month, periodId, instance: session.instanceId, person: x.id, assignment: x.assignment,
        single: initial.id, singleSealed: firstResult.id, groupA: ga.id, groupB: gb.id,
        trials: full.body.trials.map((trial: { id: string }) => trial.id), otherCandidate: other.body.id,
        sealA, sealB, publishA, publishB, submission: key,
        candidateId, sealed: sealed.id, slip: slip.id, counts: counts(candidateId),
        viewport: await actor.evaluate(() => ({width: innerWidth, height: innerHeight, dpr: devicePixelRatio})),
      }, null, 2));
      await info.attach('两项职责和原号', {path: proof, contentType: 'application/json'});
    } finally {
      if (zoom) await zoom.close();
      else await ctx.close();
    }
  });
}
