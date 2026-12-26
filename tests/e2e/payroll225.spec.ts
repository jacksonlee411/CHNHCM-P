import { rosterMenu328 } from "./payroll-group328";
import { randomUUID } from 'node:crypto';
import { writeFileSync } from 'node:fs';
import type { components } from '../../packages/api-client/src/schema';
import { expect, test, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { namedMenu308 } from './staffing308-support';
import { create as createLegalEntity } from './legal-entity206-support';
import {
  payrollMenu as menu, deskRow, declarePayer, twoPosts, readySingleCalendar, seedAward,
  returnDuringPayrollPeriodChange, watchPayrollPeriodWrite, installPayrollReadGates, holdPayrollReply,
} from './payroll225-support';
import { preparePay, postAwardFixture, openPay, grantPay } from './compensation214-support';
import { request } from './dated-object-support';
import { withPolicy } from './grants';
import { database } from './community-list-support.mjs';
import { openPersonnel } from './app-navigation';
import { grantPayrollGroup, publishPayrollGroupRole } from './payroll-attribution-workflow';
import { requireTemporaryProfile } from './access-manager-support';

test.use({ actionTimeout: 17000 });

async function choose(page: Page, label: string, text: string) {
  await page.getByRole('combobox', { name: new RegExp('^' + label) }).click();
  await page.getByRole('option', { name: text }).click();
}
async function openPayrollSampleJob(page: Page, sample: { assignment: string; side: string }, name: string, side = true) {
  await openPersonnel(page);
  const search = page.getByRole('textbox', { name: '姓名或人员编号' });
  await search.fill(name);
  await search.press('Enter');
  const main = page.locator('a[data-object-link][href*="/assignments/' + sample.assignment + '"]');
  await main.press('Enter');
  await expect(page).toHaveURL(url => url.pathname.endsWith('/assignments/' + sample.assignment));
  await expect(page.locator('.object-detail-identity')).toContainText('0 号主岗');
  if (side) {
    const other = page.getByRole('link', { name: /^1 号兼岗/ });
    await other.scrollIntoViewIfNeeded();
    await other.focus();
    await expect(other).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(url => url.pathname.endsWith('/assignments/' + sample.side));
  }
  await expect(page.locator('.object-detail-identity')).toContainText(side ? '1 号兼岗' : '0 号主岗');
  return page.url();
}

test('321 跨岗原号查回保留来路并重新读取精确试算', async ({ page }) => {
  test.setTimeout(180000);
  await installPayrollReadGates(page);
  await signIn(page);
  const name = '321 原号 ' + randomUUID().slice(0, 7),
    sample = await twoPosts(page, { name });
  const month = '2027-04';
  const group = await postAwardFixture(page, 'payroll/groups', {
    code: 'R' + randomUUID().slice(0, 7), name: '321 查回月薪', employerId: sample.employerId,
    from: '2026-11-01', basis: 'WEEKDAYS', payDay: 15,
  });
  for (const [id, from] of [[sample.assignment, month + '-01'], [sample.side, month + '-21']]) {
    await postAwardFixture(page, 'payroll/assignments/' + id + '/membership', {
      from, basis: '合成双岗', shares: [{ groupId: group.id, percent: '100' }],
    });
  }
  const member = await postAwardFixture(page, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  await deskRow(page, name, sample.side, month);
  const trialPost = '/api/v1/payroll/assignments/' + sample.side + '/trials';
  let submissions = 0;
  page.on('request', request => {
    if (request.method() === 'POST' && new URL(request.url()).pathname === trialPost) submissions++;
  });
  let saved: { id: string; assignmentId: string; periodId: string; submissionId: string } | undefined;
  await page.route('**/assignments/' + sample.side + '/trials', async route => {
    const response = await route.fetch({ headers: { ...(await route.request().allHeaders()), origin: new URL(page.url()).origin } });
    expect(response.status()).toBe(200);
    saved = await response.json();
    await route.abort('failed');
  }, { times: 1 });
  await page.route('**/payroll/trial-receipts/*', route => route.abort('failed'), { times: 1 });
  await Promise.all([
    page.waitForEvent('requestfailed', request => request.url().includes('/payroll/trial-receipts/')),
    page.getByRole('button', { name: '执行试算', exact: true }).press('Enter'),
  ]);
  expect(saved).toMatchObject({ assignmentId: sample.side, periodId: member.periodId });
  await expect(page.getByText('试算申请 ' + saved!.submissionId, { exact: false })).toBeVisible();
  const origin = await openPayrollSampleJob(page, sample, name, false);
  const originLink = page.getByRole('link', { name: '查看本期工资试算' });
  await originLink.press('Enter');
  await expect(page).toHaveURL(url => url.searchParams.get('assignment') === sample.assignment && url.searchParams.has('period'));
  const assignedURL = page.url();
  const [confirmed] = await Promise.all([
    page.waitForResponse(response => new URL(response.url()).pathname === '/api/v1/payroll/trial-receipts/' + saved!.submissionId),
    page.getByRole('button', { name: '按原号查回' }).press('Enter'),
  ]);
  expect(confirmed.status()).toBe(200);
  expect(await confirmed.json()).toMatchObject({ id: saved!.id, assignmentId: sample.side, periodId: member.periodId, submissionId: saved!.submissionId });
  await expect(page).toHaveURL(assignedURL);
  const exact = page.getByRole('button', { name: '查看已确认的试算' });
  await expect(exact).not.toHaveAttribute('href', /./);
  await expect(exact).not.toHaveAttribute('id', new RegExp(saved!.id));
  await expect(page.getByText('800.00 元', { exact: true })).toHaveCount(0);
  const exactRead = (url: URL) => url.pathname === '/api/v1/payroll/trials/' + saved!.id && !url.searchParams.has('actions');
  const [trial] = await Promise.all([
    page.waitForResponse(response => exactRead(new URL(response.url()))),
    exact.press('Enter'),
  ]);
  expect(trial.status()).toBe(200);
  await expect(page).toHaveURL(url => url.searchParams.get('assignment') === sample.side &&
    url.searchParams.get('period') === member.periodId && url.searchParams.get('trial') === saved!.id);
  await expect(page.getByText('800.00 元', { exact: true }).first()).toBeVisible();
  const opened = page.url();
  const original = page.getByRole('link', { name: '查看核定原件' });
  await original.press('Enter');
  await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
  await page.getByRole('button', { name: '返回工资试算' }).press('Enter');
  await expect(page).toHaveURL(opened);
  await expect(original).toBeFocused();
  await page.getByRole('button', { name: '返回查回前页面' }).press('Enter');
  await expect(page).toHaveURL(assignedURL);
  await expect(exact).toBeFocused();
  await page.getByRole('button', { name: '返回职务信息' }).press('Enter');
  await expect(page).toHaveURL(origin);
  await expect(originLink).toBeFocused();

  const later = await postAwardFixture(page, 'payroll/periods', { month: '2027-05' });
  await menu(page, '工资工作台');
  await choose(page, '工资期', month);
  await expect(page).toHaveURL(url => url.searchParams.get('period') === member.periodId);
  const periodControl = page.getByRole('combobox', { name: '工资期', exact: true });
  await expect(periodControl).toHaveText(month);
  await expect(periodControl).toHaveAttribute('aria-expanded', 'false');
  await expect(page.locator('[role="listbox"]')).toHaveCount(0);
  const deskPage = page.locator('.standard-page');
  await expect(deskPage).toHaveAttribute('aria-busy', 'false');
  const search = page.getByRole('textbox', { name: '姓名或人员编号' });
  await search.fill(name);
  await search.focus();
  await expect(search).toBeFocused();
  const [submittedQuery, filteredDesk] = await Promise.all([
    page.waitForRequest(r => r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/persons/queries'
      && r.postDataJSON()?.keyword === name),
    page.waitForRequest(r => {
      const url = new URL(r.url());
      return r.method() === 'GET' && url.pathname === '/api/v1/payroll/workbench'
        && url.searchParams.get('period') === member.periodId && url.searchParams.has('ref');
    }),
    page.keyboard.press('Enter'),
  ]);
  const queryResponse = await submittedQuery.response();
  expect(queryResponse?.status()).toBe(200);
  const ref = (await queryResponse!.json()).ref;
  expect(ref).toBeTruthy();
  expect(new URL(filteredDesk.url()).searchParams.get('ref')).toBe(ref);
  expect((await filteredDesk.response())?.status()).toBe(200);
  await expect(page).toHaveURL(url => url.searchParams.get('period') === member.periodId && url.searchParams.get('ref') === ref);
  await expect(deskPage).toHaveAttribute('aria-busy', 'false');
  const list = page.url();

  // Keep the valid original read in flight while a real period change is
  // canceled by browser Back. It must not navigate later without a new click.
  const exactReply = { path: '/api/v1/payroll/trials/' + saved!.id, method: 'GET' as const, query: { actions: null } };
  const switched = await holdPayrollReply(page, exactReply);
  try {
    await exact.press('Enter');
    await switched.reachedGo();
    await returnDuringPayrollPeriodChange(page, later.id, () => choose(page, '工资期', '2027-05'));
    await search.focus();
    await expect(search).toBeFocused();
  } finally {
    await switched.returnToPage();
  }
  await switched.returned();
  await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  await expect(page).toHaveURL(list);
  await expect(search).toBeFocused();
  const [openedAgain] = await Promise.all([
    page.waitForResponse(response => exactRead(new URL(response.url()))),
    exact.press('Enter'),
  ]);
  expect(openedAgain.status()).toBe(200);
  await expect(page).toHaveURL(url => url.searchParams.get('assignment') === sample.side &&
    url.searchParams.get('period') === member.periodId && url.searchParams.get('trial') === saved!.id);
  await expect(page.getByText('800.00 元', { exact: true }).first()).toBeVisible();

  await page.getByRole('button', { name: '返回查回前页面' }).press('Enter');
  await expect(page).toHaveURL(list);
  await expect(page.locator('a[data-object-link]').first()).toBeVisible();
  await expect(exact).toBeEnabled();
  await exact.focus();
  await expect(exact).toBeFocused();
  const revoked = await holdPayrollReply(page, exactReply);
  try {
    await exact.press('Enter');
    await revoked.reachedGo();
    await withPolicy(page, async (where, mutate) => {
      mutate('DELETE FROM access.subject_grant WHERE ' + where);
      const [denied] = await Promise.all([
        page.waitForResponse(reply => {
          const url = new URL(reply.url());
          return url.pathname === '/api/v1/payroll/workbench' && url.searchParams.get('period') === member.periodId
            && url.searchParams.get('ref') === new URL(list).searchParams.get('ref') && !url.searchParams.has('assignment');
        }),
        page.evaluate(() => window.dispatchEvent(new Event('focus'))),
      ]);
      expect(denied.status()).toBe(403);
      await expect(page.getByRole('alert').filter({ hasText: (await denied.json()).message }).first()).toBeVisible();
      await expect(page.locator('a[data-object-link]')).toHaveCount(0);
      await revoked.returnToPage();
      await revoked.returned();
      await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
      await expect(page).toHaveURL(list);
      await expect(exact).toHaveCount(0);
    }, 'payroll.read');
  } finally {
    await revoked.returnToPage();
  }
  expect(submissions).toBe(1);
});

for (const zoomed of [false, true]) {
  test(
    '225 双岗归组、支付日与原件 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: initial }, info) => {
      test.setTimeout(360000);
      const zoom = zoomed ? await nativeZoomBrowser(true) : undefined,
        page = zoom?.page || initial;
      page.setDefaultTimeout(17000);
      try {
        await signIn(page);
        const name = '许澄 ' + randomUUID().slice(0, 8);
        const sample = await twoPosts(page, { name, menuAwards: true });
        if (zoom) {await calibrateDesktopWindow(page);await zoom.setZoom(2);}
        else await page.setViewportSize({ width: 1440, height: 900 });
        for (const [assignment, from, amount] of [
          [sample.assignment, '2027-04-01', '8000'], [sample.side, '2027-04-21', '2200'],
        ]) {
          await openPay(page, { name, assignment });
          await page.getByRole('button', { name: '首次定薪', exact: true }).press('Enter');
          await page.getByLabel('生效日期').fill(from);
          await choose(page, '薪酬计划', '专业月薪' + sample.monthlyCode);
          await page.getByLabel('个人基本工资（元/月）').fill(amount);
          const [saved] = await Promise.all([
            page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/' + assignment + '/base-pay')),
            page.getByRole('button', { name: '保存', exact: true }).press('Enter'),
          ]);
          expect(saved.status(), await saved.text()).toBe(200);
          expect((await saved.json()).award.revision).toBeTruthy();
          await expect(page.locator('#pay-award-form')).toHaveCount(0);
        }
        await openPersonnel(page);
        await page.getByRole('grid').waitFor();
        const top = await page
          .locator('.list-control')
          .evaluate((el) => Math.round(el.getBoundingClientRect().top));
        const slug = randomUUID().slice(0, 5);
        const names = ['自然日主岗' + slug, '工作日兼岗' + slug, '自然日兼岗' + slug];
        const groupIds: string[] = [];
        const button = (name: string) => page.getByRole('button', { name, exact: true });
        const save = async (path: string) => {
          const [r] = await Promise.all([
            page.waitForResponse(
              (r) => new URL(r.url()).pathname.endsWith(path) && r.request().method() === 'POST',
            ),
            button('保存').press('Enter'),
          ]);
          expect(r.status(), await r.text()).toBe(200);
          return r.json();
        };
        await menu(page, '核算基础');
        for (let i = 0; i < 3; i++) {
          await button('新建薪资组').press('Enter');
          await expect(page.locator('#from')).toHaveValue('1900-01-01');
          await page.locator('#from').fill('2026-11-01');
          await page.getByLabel('薪资组编号').fill('PG' + i + slug);
          await page.getByLabel('薪资组名称').fill(names[i]);
          await page.locator('#employerId').fill(sample.employer);
          await page.getByRole('option', { name: sample.employer, exact: true }).click();
          if (i === 1) await choose(page, '部分期间折算', '工作日（周一至周五）');
          await page.getByLabel('次月计划支付日（日）').fill(String([10, 15, 12][i]));
          groupIds.push((await save('/groups')).id);
        }
        await menu(page, '工资日历');
        for (const name of names) {
          await button('新建日历').press('Enter');
          await choose(page, '薪资组', name);
          await page.getByLabel('工资月份').fill('2027-04');
          await save('/member-calendars');
        }
        await menu(page, '工资工作台');
        expect(
          await page.locator('.list-control').evaluate((el) => Math.round(el.getBoundingClientRect().top)),
        ).toBe(top);
        const row = async (id: string) => {
          await deskRow(page, name, id);
        };
        const assign = async (id: string, name: string, basis: string, cancel: boolean) => {
          await row(id);
          await page.getByRole('link', { name: '计薪归属', exact: true }).press('Enter');
          await page.getByRole('button', {name: /^(更正|登记归组)$/}).press('Enter');
          await choose(page, '薪资组', name);
          await page.getByLabel('归组依据').fill(basis);
          if (cancel) {
            await button('取消编辑').press('Enter');
            await page.getByRole('dialog').getByRole('button', { name: '放弃修改' }).press('Enter');
            await expect(page.getByRole('link', { name: '计薪归属', exact: true })).toBeFocused();
            await expect(button('执行试算')).toBeDisabled();
          } else {
            await save('/membership');
            await expect(page.getByRole('link', { name: '计薪归属', exact: true })).toBeFocused();
          }
        };
        const trial = async (amount: string, payDate: string) => {
          const run = button('执行试算');
          await expect(run).toBeEnabled();
          const [receipt] = await Promise.all([
            page.waitForResponse(r=>new URL(r.url()).pathname.endsWith('/trials') && r.request().method()==='POST'),
            run.press('Enter'),
          ]);
          expect(receipt.status(), await receipt.text()).toBe(200);
          await expect(page.getByRole('heading', { name: '试算结果' })).toBeFocused({timeout:15000});
          await expect(page.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
          await expect(page.getByText(payDate, { exact: true })).toBeVisible();
          return page.url();
        };
        await assign(sample.side, names[1], 'JS-47', true);
        await assign(sample.assignment, names[0], '主岗聘用通知', false);
        const primary = await trial('8,000.00', '2027-05-10');
        await assign(sample.side, names[1], 'JS-47', false);
        const original = await trial('800.00', '2027-05-15');
        await expect(page.getByText('8,800.00 元', { exact: true })).toBeVisible();
        const source = page.getByRole('link', { name: '查看核定原件' });
        const params = new URL((await source.getAttribute('href'))!, page.url()).searchParams;
        const award = params.get('award'), revision = params.get('awardRevision');
        expect(award).toBeTruthy();
        expect(revision).toBeTruthy();
        const [awardRead] = await Promise.all([
          page.waitForResponse(response => response.request().method() === 'GET' &&
            new URL(response.url()).pathname === '/api/v1/compensation/awards/' + award + '/revisions/' + revision,
            { timeout: 30_000 }),
          source.press('Enter'),
        ]);
        expect(awardRead.status()).toBe(200);
        expect(await awardRead.json()).toMatchObject({ awardId: award, revision });
        await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
        const trialPath = '/api/v1/payroll/trials/' + new URL(original).searchParams.get('trial');
        const [reopened] = await Promise.all([
          page.waitForResponse(response => response.request().method() === 'GET' && new URL(response.url()).pathname === trialPath),
          button('返回工资试算').press('Enter'),
        ]);
        expect(reopened.status()).toBe(200);
        await expect(source).toBeFocused();
        const originalQuery = new URL(original).searchParams;
        const started = performance.now();
        const [listing] = await Promise.all([
          page.waitForRequest(request => {
            const url = new URL(request.url());
            return request.method() === 'GET' && url.pathname === '/api/v1/payroll/workbench' &&
              !url.searchParams.has('assignment') && url.searchParams.get('passive') !== 'true';
          }, { timeout: 30_000 }),
          button('返回工资工作台').press('Enter'),
        ]);
        const returnedQuery = new URL(listing.url()).searchParams;
        for (const key of ['period', 'ref', 'page']) {
          expect(originalQuery.get(key)).toBeTruthy();
          expect(returnedQuery.getAll(key)).toEqual([originalQuery.get(key)]);
        }
        const returned = await listing.response();
        expect(returned?.status()).toBe(200);
        const view = await returned!.json();
        const delivered = performance.now();
        const elapsed = listing.timing().responseEnd;
        expect(elapsed).toBeGreaterThan(0);
        expect(elapsed).toBeLessThan(10_000);
        expect(view.period).toBe(originalQuery.get('period'));
        expect(view.terms.map((term: { assignmentId: string }) => term.assignmentId).sort())
          .toEqual([sample.assignment, sample.side].sort());
        await expect(page.locator('a[data-object-link][href*="' + sample.side + '"]')).toBeFocused();
        const focused = performance.now();
        console.log('工作台列表请求、交付至回焦、回车至回焦（毫秒）', elapsed, focused - delivered, focused - started);
        expect(focused - delivered).toBeLessThan(5_000);
        await expect(page).toHaveURL(url => ['period', 'ref', 'page'].every(key =>
          originalQuery.get(key) === url.searchParams.get(key)) && !url.searchParams.has('trial'));
        await expect(page.getByLabel('姓名或人员编号')).toHaveValue(name);
        await assign(sample.side, names[2], '自然日安排', false);
        const mistaken = await trial('733.33', '2027-05-12');
        await expect(page.getByText('8,733.33 元', { exact: true })).toBeVisible();
        await assign(sample.side, names[1], '经 JS-47 核正', false);
        const corrected = await trial('800.00', '2027-05-15');
        await expect(page.getByText('8,800.00 元', { exact: true })).toBeVisible();
        await menu(page, '工资日历');
        await button(names[1] + ' · 2027-04').click();
        await button('更正').click();
        await page.getByLabel('计划支付日', { exact: true }).fill('2027-05-14');
        await button('保存').press('Enter');
        await expect(page.locator('#adjustment')).toBeFocused();
        await page.getByLabel('本期支付日调整依据').fill('休息日提前支付');
        await save('/member-calendars');
        await row(sample.side);
        const rescheduled = await trial('800.00', '2027-05-14');
        await expect(page.getByText('8,800.00 元', { exact: true })).toBeVisible();
        const reopen = async (url: string, assignment: string, amount: string, covered: number, denominator: number, day: string) => {
          const id = new URL(url).searchParams.get('trial');
          const [response] = await Promise.all([
            page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === '/api/v1/payroll/trials/' + id),
            page.goto(url),
          ]);
          expect(response.status()).toBe(200);
          const result: components['schemas']['PayrollTrial'] = await response.json();
          expect(result).toMatchObject({ id, assignmentId: assignment, gross: amount.replace(',', '') });
          expect(result.assignmentSource).toBeTruthy();
          expect(result.lines.reduce((n, line) => n + line.covered, 0)).toBe(covered);
          const line = result.lines[0];
          expect(line.revision).toBeTruthy();
          expect(line.adoptionId).toBeTruthy();
          expect(line.member?.membershipRevision).toBeTruthy();
          expect(line.member?.calendar).toMatchObject({ denominator, payDate: day });
          await expect(page.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
          await expect(page.getByText(day, { exact: true })).toBeVisible();
          return { id, amount, assignmentSource: result.assignmentSource, award: line.revision, adoption: line.adoptionId,
            membership: line.member!.membershipRevision, calendar: line.member!.calendar.revision, covered, denominator, day };
        };
        const mainOriginal = await reopen(primary, sample.assignment, '8,000.00', 30, 30, '2027-05-10');
        const wrongOriginal = await reopen(mistaken, sample.side, '733.33', 10, 30, '2027-05-12');
        const correctedOriginal = await reopen(corrected, sample.side, '800.00', 8, 22, '2027-05-15');
        const paydayOriginal = await reopen(rescheduled, sample.side, '800.00', 8, 22, '2027-05-14');
        expect(new Set([mainOriginal.id, wrongOriginal.id, correctedOriginal.id, paydayOriginal.id]).size).toBe(4);
        expect(correctedOriginal).toMatchObject({ award: wrongOriginal.award, adoption: wrongOriginal.adoption });
        expect(correctedOriginal.membership).not.toBe(wrongOriginal.membership);
        expect(paydayOriginal).toMatchObject({ award: correctedOriginal.award, adoption: correctedOriginal.adoption,
          assignmentSource: correctedOriginal.assignmentSource, membership: correctedOriginal.membership });
        expect(paydayOriginal.calendar).not.toBe(correctedOriginal.calendar);
        const proof = { mainOriginal, wrongOriginal, correctedOriginal, paydayOriginal };
        writeFileSync(info.outputPath('321-c-calendar-originals.json'), JSON.stringify(proof, null, 2));
        for (const key of ['trial', 'assignment', 'period']) {
          const ambiguous = new URL(corrected);
          ambiguous.searchParams.append(key, new URL(rescheduled).searchParams.get(key)!);
          await page.goto(ambiguous.toString());
          const warning = page.getByText('链接中的任职、工资期或试算不唯一，请返回工作台重新选择。', { exact: true });
          const originalSource = page.getByRole('link', { name: '查看归组原件' });
          await expect(warning.or(originalSource)).toBeVisible();
          if (await originalSource.isVisible()) {
            const displayed = new URL(page.url()).searchParams.get('trial');
            const target = new URL((await originalSource.getAttribute('href'))!, page.url()).searchParams.get('trial');
            await expect(page.getByText('2027-05-15', { exact: true })).toBeVisible();
            await originalSource.press('Enter');
            await expect(page.getByRole('heading', { name: '计薪归属原件' })).toBeVisible();
            const sourcePayDate = await page.locator('.object-detail-field').filter({ hasText: '计划支付日' }).innerText();
            throw new Error(`歧义书签不应显示任何试算。先显示 ${displayed} 的 2027-05-15，原件链接指向 ${target}，实际归组 ${sourcePayDate}`);
          }
          await expect(warning).toBeVisible();
          await expect(page.getByText('2027-05-15', { exact: true })).toHaveCount(0);
          await expect(page.getByText('2027-05-14', { exact: true })).toHaveCount(0);
        }
        await reopen(original, sample.side, '800.00', 8, 22, '2027-05-15');
        await info.attach('原试算', {
          body: await page.screenshot({ mask: [page.locator('.app-account-name'), page.getByLabel('登录名'), page.getByLabel('密码')] }),
          contentType: 'image/png',
        });
        console.log(
          '225 browser',
          await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]),
          new URL(original).search,
        );
        const assignmentOrigin = await openPayrollSampleJob(page, sample, name);
        const nextDesk = await request(page, 'GET', '/api/v1/payroll/workbench?assignment=' + sample.side);
        expect(nextDesk.status).toBe(200);
        const nextPeriod = nextDesk.body.period;
        const originalPeriod = nextPeriod === originalQuery.get('period');
        let selectedTrial = originalQuery.get('trial');
        // A previous suite on this disposable profile may already have opened a later period.
        if (!originalPeriod) {
          const month = nextDesk.body.calendars.find((row: { id: string }) => row.id === nextPeriod).month;
          expect(month > '2027-04').toBe(true);
          await postAwardFixture(page, 'payroll/member-calendars', { groupId: groupIds[1], month, payDate: '' });
          selectedTrial = (await postAwardFixture(page, 'payroll/assignments/' + sample.side + '/trials', { periodId: nextPeriod })).id;
        }
        const opener = page.getByRole('link', { name: '查看本期工资试算' });
        await opener.press('Enter');
        await expect(page).toHaveURL(url => url.searchParams.get('assignment') === sample.side && url.searchParams.get('period') === nextPeriod);
        await expect(page.getByText(/1 号兼岗/)).toBeVisible();
        await page.locator('a[href*="trial=' + selectedTrial + '"]').press('Enter');
        await expect(page.getByText(originalPeriod ? '800.00 元' : '2,200.00 元', { exact: true }).first()).toBeVisible();
        await button('返回职务信息').press('Enter');
        await expect(page).toHaveURL(assignmentOrigin);
        await expect(opener).toBeFocused();
      } catch (error) {
        await info.attach('失败页面', {
          body: await page.screenshot({ mask: [page.locator('.app-account-name'), page.getByLabel('登录名'), page.getByLabel('密码')] }),
          contentType: 'image/png',
        });
        throw error;
      } finally {
        await zoom?.close();
      }
    },
  );
}

for (const zoomed of [false, true]) {
  test('321 复现 319 两期原行与薪资组撤权返回 ' + (zoomed ? '原生 200%' : '1440×900'), async ({ page: admin, browser, baseURL }, info) => {
    test.setTimeout(360000);
    await signIn(admin);
    const tag = randomUUID().slice(0, 7), login = 'a321-' + tag, name = '319 兼岗 ' + tag;
    const sample = await twoPosts(admin, { name, sideStart: '2028-04-01', sideAmount: '5000' });
    const session = (await request(admin, 'GET', '/api/v1/session')).body;
    const command = (operation: string, body: object) => postAwardFixture(admin, 'access/commands', {
      instanceId: session.instanceId, requestId: randomUUID(), operation, ...body,
    });
    const subject = (await command('account.create', {
      login, owner: session.instanceId, displayName: '321 试算查询者', password: 'admin1234567',
    })).target as string;
    grantPay(session.instanceId, subject, sample.side, ['read', 'history']);
    grantPay(session.instanceId, subject, sample.assignment, ['read', 'history']);
    grantPay(session.instanceId, session.subjectId, sample.side, ['adjust']);
    const db = database();
    db(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
      VALUES('${session.instanceId}','${subject}','read','${sample.id}',ARRAY['arrangement','basis']),
            ('${session.instanceId}','${subject}','directory','${sample.id}',ARRAY['arrangement','basis']);
      INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
      VALUES('${session.instanceId}','${subject}',gen_random_uuid(),'read','directory',ARRAY['${sample.id}'::uuid],ARRAY['name','number']);
      INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
      FROM access.subject_grant WHERE principal_id='${session.subjectId}' AND action IN ('legalentity.read','legalpurpose.check');`);
    const groupSpec = { from: '2026-11-01', employerId: sample.employerId, basis: 'WEEKDAYS', payDay: 10 };
    const aprilGroup = await postAwardFixture(admin, 'payroll/groups', { ...groupSpec, code: 'A' + tag, name: '四月薪资组' });
    const mayGroup = await postAwardFixture(admin, 'payroll/groups', { ...groupSpec, code: 'M' + tag, name: '五月薪资组' });
    const ungrantedGroup = await postAwardFixture(admin, 'payroll/groups', { ...groupSpec, code: 'U' + tag, name: '另一薪资组' });
    const members = 'payroll/assignments/' + sample.side + '/membership';
    const assign = (date: string, groupId: string, expectedVersion?: string) => postAwardFixture(admin, members, {
      from: date, expectedVersion, basis: '按日合成安排', shares: [{ groupId, percent: '100' }],
    });
    const aprilMember = await assign('2028-04-01', aprilGroup.id);
    const april = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: aprilGroup.id, month: '2028-04', payDate: '' });
    const may = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: mayGroup.id, month: '2028-05', payDate: '' });
    const run = (periodId: string) => postAwardFixture(admin, 'payroll/assignments/' + sample.side + '/trials', { periodId });
    const oldTrial = await run(april.periodId);
    expect(oldTrial.lines).toHaveLength(1);
    expect(oldTrial.lines[0].covered).toBe(20);
    expect(oldTrial.gross).toBe('5000.00');
    await postAwardFixture(admin, 'payroll/groups', { ...groupSpec, id: aprilGroup.id, expectedVersion: aprilGroup.revision,
      from: '2028-04-16', code: aprilGroup.code, name: '四月后段薪资组' });
    const splitTrial = await run(april.periodId);
    expect(splitTrial.lines).toHaveLength(2);
    expect(splitTrial.gross).toBe('5000.00');
    await assign('2028-05-01', mayGroup.id, aprilMember.revision);
    await seedAward(admin, sample.side, sample.planId, '2028-05-01', '5500', 'ADJUST');
    const later = await run(may.periodId);
    expect(later.lines).toHaveLength(1);
    expect(later.lines[0].covered).toBe(23);
    expect(later.gross).toBe('5500.00');
    await postAwardFixture(admin, 'payroll/assignments/' + sample.assignment + '/membership', {
      from: '2028-05-01', basis: '主岗未授权组对照', shares: [{ groupId: ungrantedGroup.id, percent: '100' }],
    });
    await postAwardFixture(admin, 'payroll/member-calendars', { groupId: ungrantedGroup.id, month: '2028-05', payDate: '' });
    const main = await postAwardFixture(admin, 'payroll/assignments/' + sample.assignment + '/trials', { periodId: may.periodId });
    const mainPath = '/api/v1/payroll/trials/' + main.id;
    expect((await request(admin, 'GET', mainPath)).body.gross).toBe('8000.00');
    const role = '321 按薪资组只读 ' + tag;
    await publishPayrollGroupRole(admin, role, ['查看工资试算']);
    const aprilGrant = await grantPayrollGroup(admin, login, role, aprilGroup);
    const mayGrant = await grantPayrollGroup(admin, login, role, mayGroup);

    const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
    const context = zoom?.context ?? await browser.newContext({ baseURL, viewport: { width: 1440, height: 900 } });
    const page = zoom?.page ?? await context.newPage();
    page.setDefaultTimeout(20_000);
    try {
      await signIn(page, login);
      if (zoom) { await calibrateDesktopWindow(page); await zoom.setZoom(2); }
      expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
      await deskRow(page, name, sample.side, '2028-04');
      const trialLink = (id: string) => page.locator('a[href*="trial=' + id + '"]');
      await trialLink(oldTrial.id).press('Enter');
      await expect(page.getByText('5,000.00 元', { exact: true }).first()).toBeVisible();
      await expect(page.getByText('执行试算', { exact: true })).toHaveCount(0);
      await expect(page.getByText('本期各岗应计合计')).toHaveCount(0);
      const oldBookmark = page.url();
      const award = page.getByRole('link', { name: '查看核定原件' });
      const original = '/api/v1/compensation/awards/' + oldTrial.lines[0].awardId + '/revisions/' + oldTrial.lines[0].revision;
      const awardRead = page.waitForResponse(r => new URL(r.url()).pathname === original);
      await award.press('Enter');
      expect((await awardRead).status()).toBe(200);
      await expect(page.getByRole('heading', { name: '首次定薪原件' })).toBeVisible();
      await page.getByRole('button', { name: '返回工资试算' }).press('Enter');
      await expect(award).toBeFocused();

      // Keep M04 and the payroll-group grant. Revoke this reader's separate
      // M09 read just as the normal source page checks it.
      await page.route(url => url.pathname === '/api/v1/compensation/assignments/' + sample.side + '/base-pay/access', async route => {
        db(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${session.instanceId}' AND principal_id='${subject}'
          AND assignment_id='${sample.side}' AND action='read'`);
        await route.continue();
      }, { times: 1 });
      await award.press('Enter');
      await expect(page.getByText('所选任职的薪酬不可用', { exact: true })).toBeVisible();
      await page.getByRole('button', { name: '返回工资试算' }).press('Enter');
      await expect(page).toHaveURL(oldBookmark);
      await expect(page.getByRole('alert')).toBeVisible();
      await expect(page.getByText('5,000.00 元', { exact: true })).toHaveCount(0);
      grantPay(session.instanceId, subject, sample.side, ['read']);
      await page.goto(oldBookmark);
      await expect(page.getByText('5,000.00 元', { exact: true }).first()).toBeVisible();

      await trialLink(splitTrial.id).press('Enter');
      const second = page.getByRole('link', { name: '查看归组原件' }).nth(1);
      await second.press('Enter');
      await expect(page.getByRole('heading', { name: '计薪归属原件' })).toBeVisible();
      await expect(page.getByText('四月后段薪资组', { exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: '执行试算' })).toHaveCount(0);
      const sourceBookmark = page.url();

      await command('grant.revoke', { subject, id: aprilGrant, revision: 1 });
      const isRead = (url: URL) => url.pathname === '/api/v1/payroll/workbench' &&
        url.searchParams.get('period') === april.periodId && url.searchParams.get('assignment') === sample.side && url.searchParams.get('passive') !== 'true';
      let release!: () => void, arrived!: () => void;
      const hold = new Promise<void>(resolve => { release = resolve; });
      const started = new Promise<void>(resolve => { arrived = resolve; });
      await page.route(isRead, async route => { arrived(); await hold; await route.continue(); }, { times: 1 });
      const denied = page.waitForResponse(r => isRead(new URL(r.url())));
      try {
        await page.goBack();
        await started;
        await expect(page.getByText('5,000.00 元', { exact: true })).toHaveCount(0);
        await expect(page.getByText('本期各岗应计合计')).toHaveCount(0);
        await expect(second).toHaveCount(0);
      } finally { release(); }
      expect((await denied).status()).toBe(404);
      await expect(page.getByRole('alert')).toBeFocused();
      await page.getByRole('button', { name: '返回工资工作台' }).press('Enter');
      await expect(page.getByRole('heading', { name: '工资工作台' })).toBeFocused();
      expect(new URL(page.url()).searchParams.get('period')).toBe(april.periodId);
      expect((await request(page, 'GET', '/api/v1/payroll/trials/' + oldTrial.id)).status).toBe(404);
      await page.goto(oldBookmark);
      await expect(page.getByRole('alert')).toBeVisible();
      await expect(page.getByText('5,000.00 元', { exact: true })).toHaveCount(0);

      await page.goto(sourceBookmark);
      await expect(page.getByRole('alert')).toBeVisible();
      await page.getByRole('button', { name: '返回工资试算' }).press('Enter');
      await page.getByRole('button', { name: '返回工资工作台' }).press('Enter');
      await expect(page).toHaveURL(url => url.searchParams.get('period') === april.periodId && !url.searchParams.has('membershipRevision'));
      const legacy = new URL(page.url());
      legacy.searchParams.set('period', may.periodId);
      for (const key of ['membershipRevision', 'memberLine']) legacy.searchParams.set(key, new URL(sourceBookmark).searchParams.get(key)!);
      // Use the real reader tab for failure evidence, not the admin page fixture.
      type FocusRecord = { event: string; focus: string; may: boolean; detail: boolean };
      type MayReaderWindow = Window & { mayReaderFocus?: FocusRecord[] };
      await page.addInitScript(({ period, assignment, trial }) => {
        if (location.pathname !== '/payroll/workbench' || new URLSearchParams(location.search).get('period') !== period) return;
        const focus: FocusRecord[] = [];
        (window as MayReaderWindow).mayReaderFocus = focus;
        const sampleFocus = (event: FocusEvent | KeyboardEvent) => {
          if (focus.length >= 16 || (event instanceof KeyboardEvent && event.key !== 'Enter')) return;
          const current = new URLSearchParams(location.search);
          const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href]') : null;
          const target = new URLSearchParams(link?.search);
          focus.push({ event: event.type, may: current.get('period') === period, detail: current.get('assignment') === assignment,
            focus: target.get('trial') === trial ? 'trial' : target.get('assignment') === assignment ? 'assignment' : 'other' });
        };
        document.addEventListener('focusin', sampleFocus, { passive: true });
        document.addEventListener('keydown', sampleFocus, { passive: true });
      }, { period: may.periodId, assignment: sample.side, trial: later.id });
      const route = (value: string) => {
        const url = new URL(value);
        return { workbench: url.pathname === '/payroll/workbench' || url.pathname === '/api/v1/payroll/workbench',
          may: url.searchParams.get('period') === may.periodId, detail: url.searchParams.get('assignment') === sample.side,
          legacy: url.searchParams.has('membershipRevision') || url.searchParams.has('memberLine'),
          exact: url.searchParams.get('trial') === later.id || url.pathname === '/api/v1/payroll/trials/' + later.id };
      };
      const moves: ReturnType<typeof route>[] = [];
      const reads: (ReturnType<typeof route> & { status: number; listed?: boolean })[] = [];
      const onFrame = (frame: ReturnType<Page['mainFrame']>) => {
        if (frame === page.mainFrame() && moves.length < 16) moves.push(route(frame.url()));
      };
      const onRead = (response: Awaited<ReturnType<Page['waitForResponse']>>) => {
        const url = new URL(response.url()), isDesk = url.pathname === '/api/v1/payroll/workbench';
        if (reads.length >= 16 || response.request().method() !== 'GET' ||
          (!isDesk && url.pathname !== '/api/v1/payroll/trials/' + later.id)) return;
        const read: typeof reads[number] = { ...route(response.url()), status: response.status() };
        reads.push(read);
        if (isDesk && read.may && read.detail && response.ok()) void response.json().then((body: {
          terms?: { assignmentId: string; trials?: { id: string }[] }[];
        }) => {
          if (!Array.isArray(body?.terms)) return;
          const term = body.terms.find(row => row?.assignmentId === sample.side);
          if (term?.trials !== undefined && !Array.isArray(term.trials)) return;
          read.listed = term?.trials?.some(t => t?.id === later.id) ?? false;
        }).catch(() => {});
      };
      page.on('framenavigated', onFrame);
      page.on('response', onRead);
      try {
        await page.goto(legacy.toString());
        const nextRow = page.locator('a[data-object-link][href*="' + sample.side + '"]');
        await expect(nextRow).toBeVisible();
        const href = new URL((await nextRow.getAttribute('href'))!, page.url());
        expect(href.searchParams.has('membershipRevision') || href.searchParams.has('memberLine')).toBe(false);
        await nextRow.press('Enter');
        await trialLink(later.id).press('Enter');
        await expect(page.getByText('5,500.00 元', { exact: true }).first()).toBeVisible();
        await expect(page.getByText('本期各岗应计合计')).toHaveCount(0);
      } catch (error) {
        const focus = await page.evaluate(() => (window as MayReaderWindow).mayReaderFocus).catch(() => undefined);
        const hasExactLink = await trialLink(later.id).count().then(count => count > 0).catch(() => undefined);
        console.error(JSON.stringify({ event: '319-may-reader-failure', zoom: zoomed ? 200 : 100,
          current: route(page.url()), moves, focus, reads, hasExactLink }));
        await page.screenshot({ path: info.outputPath('319-reader-failure.png'),
          mask: [page.locator('.app-account-name'), page.getByLabel('登录名'), page.getByLabel('密码')] }).catch(() => {});
        throw error;
      } finally {
        page.off('framenavigated', onFrame);
        page.off('response', onRead);
      }
      // A legacy list can require two replacements. Focus its first actual
      // assignment link once, then use the physical key after the settled read.
      const repeated = new URL(legacy);
      repeated.searchParams.append('period', may.periodId);
      const repeatedPage = await context.newPage();
      try {
        const selector = 'a[data-object-link][href*="' + sample.side + '"]';
        type NormalizedListWindow = Window & { normalizedListStatus?: number };
        await repeatedPage.addInitScript(({ selector, period }) => {
          const observer = new MutationObserver(() => {
            const link = document.querySelector<HTMLAnchorElement>(selector);
            if (link) {
              observer.disconnect();
              link.focus();
            }
          });
          observer.observe(document, { childList: true, subtree: true });
          const fetch = window.fetch.bind(window);
          window.fetch = async (input, init) => {
            const url = new URL(input instanceof Request ? input.url : String(input), location.href);
            const search = new URLSearchParams(location.search);
            const settled = search.getAll('period').length === 1 && search.get('period') === period &&
              !search.has('membershipRevision') && !search.has('memberLine');
            const response = await fetch(input, init);
            if (settled && url.pathname === '/api/v1/payroll/workbench' && url.searchParams.get('period') === period &&
              !url.searchParams.has('assignment') && url.searchParams.get('passive') !== 'true') {
              (window as NormalizedListWindow).normalizedListStatus = response.status;
            }
            return response;
          };
        }, { selector, period: may.periodId });
        await repeatedPage.goto(repeated.href);
        await expect.poll(() => repeatedPage.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(
          zoomed ? [640, 450, 2] : [1440, 900, 1],
        );
        await expect.poll(() => repeatedPage.evaluate(() => (window as NormalizedListWindow).normalizedListStatus), {
          timeout: 30_000, message: '等待旧书签完成规整并读回获权五月列表',
        }).toBe(200);
        await expect(repeatedPage.locator(selector)).toBeFocused();
        const [detail] = await Promise.all([
          repeatedPage.waitForResponse(r => {
            const url = new URL(r.url());
            return url.pathname === '/api/v1/payroll/workbench' && url.searchParams.get('period') === may.periodId &&
              url.searchParams.get('assignment') === sample.side && url.searchParams.get('passive') !== 'true';
          }),
          repeatedPage.keyboard.press('Enter'),
        ]);
        expect(detail.status()).toBe(200);
        await expect(repeatedPage).toHaveURL(url => url.searchParams.get('period') === may.periodId &&
          url.searchParams.get('assignment') === sample.side);
        const [original] = await Promise.all([
          repeatedPage.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/trials/' + later.id),
          repeatedPage.locator('a[href*="trial=' + later.id + '"]').press('Enter'),
        ]);
        expect(original.status()).toBe(200);
        expect(await original.json()).toMatchObject({ id: later.id, assignmentId: sample.side, periodId: may.periodId, gross: '5500.00' });
        await expect(repeatedPage).toHaveURL(url => url.searchParams.get('trial') === later.id);
        await expect(repeatedPage.getByText('5,500.00 元', { exact: true }).first()).toBeVisible();
      } finally {
        await repeatedPage.close();
      }
      const mayBookmark = page.url();
      // Re-open the same-tab recovery control for a previously read April
      // navigation identity. Its real X03 denial must not create a link/URL
      // bearing the old trial number or affect the readable May result.
      await page.evaluate(({ key, id, assignmentId, periodId }) => {
        sessionStorage.setItem(key, JSON.stringify([{ id, assignmentId, periodId, focusKey: crypto.randomUUID() }]));
      }, { key: 'payroll-receipt-links/' + session.instanceId + '/' + subject,
        id: oldTrial.id, assignmentId: sample.side, periodId: april.periodId });
      await page.reload();
      const deferred = page.getByRole('button', { name: '查看已确认的试算' });
      await expect(deferred).not.toHaveAttribute('href', /./);
      await expect(deferred).not.toHaveAttribute('id', new RegExp(oldTrial.id));
      const [deniedReceipt] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/trials/' + oldTrial.id),
        deferred.press('Enter'),
      ]);
      expect(deniedReceipt.status()).toBe(404);
      await expect(page).toHaveURL(mayBookmark);
      await expect(deferred).toHaveCount(0);
      await expect(page.getByText('当前不可读取这次工资试算。')).toBeVisible();
      await expect(page.getByText('5,000.00 元', { exact: true })).toHaveCount(0);
      await expect(page.getByText('5,500.00 元', { exact: true }).first()).toBeVisible();
      console.log('321 319 复现', { zoom: zoomed ? 200 : 100, april: oldTrial.id, split: splitTrial.id, may: later.id, denied: 404 });
      await info.attach('撤四月权后五月原行', {
        body: await page.screenshot({ mask: [page.locator('.app-account-name')] }), contentType: 'image/png',
      });

      const forbiddenAssignment = await openPayrollSampleJob(page, sample, name, false);
      const opener = page.getByRole('link', { name: '查看本期工资试算' });
      await opener.press('Enter');
      await expect(page.getByRole('alert')).toBeVisible();
      await expect(page.getByText('8,000.00 元', { exact: true })).toHaveCount(0);
      expect((await request(page, 'GET', mainPath)).status).toBe(404);
      await page.getByRole('button', { name: '返回职务信息' }).press('Enter');
      await expect(page).toHaveURL(forbiddenAssignment);
      const allowedAssignment = await openPayrollSampleJob(page, sample, name);
      const check = await request(page, 'GET', '/api/v1/payroll/access?assignmentId=' + sample.side);
      expect(check.body.read).toBe(false);
      type PeriodBindingWindow = Window & { payrollBindingLinks?: string[] };
      await page.evaluate(({ period, assignment }) => {
        const replace = history.replaceState, w = window as PeriodBindingWindow;
        history.replaceState = function (...args) {
          replace.apply(this, args);
          const url = new URL(location.href);
          if (url.pathname !== '/payroll/workbench' || url.searchParams.get('period') !== period
            || url.searchParams.get('assignment') !== assignment) return;
          history.replaceState = replace;
          w.payrollBindingLinks = Array.from(document.querySelectorAll<HTMLAnchorElement>('.payroll-trials a'), a => a.href);
        };
      }, { assignment: sample.side, period: may.periodId });
      const periodRead = (url: URL) => url.pathname === '/api/v1/payroll/workbench'
        && url.searchParams.get('period') === may.periodId && url.searchParams.get('assignment') === sample.side;
      let releasePeriod!: () => void;
      const heldPeriod = new Promise<void>(resolve => { releasePeriod = resolve; });
      await page.route(periodRead, async route => {
        const response = await route.fetch();
        await heldPeriod;
        await route.fulfill({ response });
      }, { times: 1 });
      try {
        const [confirmedPeriod] = await Promise.all([
          page.waitForRequest(r => r.method() === 'GET' && periodRead(new URL(r.url()))),
          opener.press('Enter'),
        ]);
        await expect(page).toHaveURL(url => url.searchParams.get('assignment') === sample.side && url.searchParams.get('period') === may.periodId);
        await expect.poll(() => page.evaluate(() => (window as PeriodBindingWindow).payrollBindingLinks)).toEqual([]);
        await expect(page.locator('.payroll-trials a')).toHaveCount(0);
        await expect(page.getByRole('button', { name: '返回职务信息', exact: true })).toBeVisible();
        releasePeriod();
        expect((await confirmedPeriod.response())?.status()).toBe(200);
      } finally { releasePeriod(); }
      const mayTrial = page.locator('.payroll-trials a[href*="trial=' + later.id + '"]');
      await expect(mayTrial).toBeVisible();
      const target = new URL((await mayTrial.getAttribute('href'))!, page.url());
      expect(target.searchParams.get('assignment')).toBe(sample.side);
      expect(target.searchParams.get('period')).toBe(may.periodId);
      expect(target.searchParams.get('trial')).toBe(later.id);
      await mayTrial.focus();
      await expect(mayTrial).toBeFocused();
      const [openedMay] = await Promise.all([
        page.waitForRequest(r => r.method() === 'GET' && new URL(r.url()).pathname === '/api/v1/payroll/trials/' + later.id),
        page.keyboard.press('Enter'),
      ]);
      const mayResult = await openedMay.response();
      expect(mayResult?.status()).toBe(200);
      expect(await mayResult!.json()).toMatchObject({ id: later.id, assignmentId: sample.side, periodId: may.periodId, gross: '5500.00' });
      await expect(page.getByText('5,500.00 元', { exact: true }).first()).toBeVisible();

      const fastBack = await context.newPage();
      const inMay = (url: URL) => url.pathname === '/api/v1/payroll/workbench' && url.searchParams.get('period') === may.periodId;
      const gates = { detail: () => {}, list: () => {} };
      try {
        await fastBack.goto('/', { waitUntil: 'domcontentloaded' });
        await menu(fastBack, '工资工作台');
        await expect.poll(() => fastBack.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(
          zoomed ? [640, 450, 2] : [1440, 900, 1],
        );
        await choose(fastBack, '工资期', '2028-05');
        const listed = fastBack.locator('a[data-object-link][href*="' + sample.side + '"]');
        await expect(listed).toBeVisible();
        const listUrl = fastBack.url();
        const detailGate = new Promise<void>(resolve => { gates.detail = resolve; });
        let previousStatus: number | undefined;
        await fastBack.route(url => inMay(url) && url.searchParams.get('assignment') === sample.side,
          async route => {
            const previous = await route.fetch();
            previousStatus = previous.status();
            await detailGate;
            await route.fulfill({ response: previous }).catch(() => {});
          }, { times: 1 });
        await listed.press('Enter');
        await expect.poll(() => previousStatus).toBe(200);
        await command('grant.revoke', { subject, id: mayGrant, revision: 1 });
        const noAssignment = (url: URL) => inMay(url) && !url.searchParams.has('assignment');
        const listGate = new Promise<void>(resolve => { gates.list = resolve; });
        await fastBack.route(noAssignment, async route => { await listGate; await route.continue(); }, { times: 1 });
        const startedList = fastBack.waitForRequest(r => noAssignment(new URL(r.url())));
        const deniedList = fastBack.waitForResponse(r => noAssignment(new URL(r.url())));
        await fastBack.goBack();
        await startedList;
        await expect(fastBack).toHaveURL(listUrl);
        await expect(listed).toHaveCount(0);
        await expect(fastBack.getByText(/5,500\.00/)).toHaveCount(0);
        gates.detail();
        gates.list();
        expect((await deniedList).status()).toBe(403);
        await expect(fastBack.getByRole('alert')).toBeFocused();
        await expect(listed).toHaveCount(0);
      } finally { gates.detail(); gates.list(); await fastBack.close(); }

      const auxiliary = (url: URL) => url.pathname === '/api/v1/persons/' + sample.id + '/employment';
      let releaseHistory!: () => void, seenHistory!: (status: number) => void;
      const waitHistory = new Promise<void>(resolve => { releaseHistory = resolve; });
      const sawHistory = new Promise<number>(resolve => { seenHistory = resolve; });
      await page.route(auxiliary, async route => {
        const response = await route.fetch();
        seenHistory(response.status());
        await waitHistory;
        if (zoomed) await route.abort('failed');
        else await route.fulfill({ response });
      });
      try {
        const terminal = zoomed && page.waitForEvent('requestfailed', request => auxiliary(new URL(request.url())));
        const [assignmentRead, payrollRight] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/assignments/' + sample.side),
          page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/access' && !new URL(r.url()).searchParams.has('assignmentId')),
          page.getByRole('button', { name: '返回职务信息' }).press('Enter'),
        ]);
        expect(assignmentRead.status()).toBe(200);
        expect(await sawHistory).toBe(200);
        expect([200, 403]).toContain(payrollRight.status());
        if (payrollRight.status() === 200) expect((await payrollRight.json()).read).toBe(false);
        if (terminal) { releaseHistory(); await terminal; }
        await expect(page).toHaveURL(allowedAssignment);
        await expect(opener).toHaveCount(0);
        await expect(page.locator('#assignment-record-identity')).toBeFocused();
      } finally {
        releaseHistory();
        await page.unrouteAll({ behavior: 'wait' });
      }
      await page.goto(mayBookmark);
      await expect(page.getByRole('alert')).toBeVisible();
      await page.getByRole('button', { name: '返回工资工作台' }).press('Enter');
      await expect(page.getByRole('alert')).toBeFocused();
    } finally {
      if (zoom) await zoom.close();
      else await context.close();
    }
  });
}

for (const zoomed of [false, true]) {
  test('321 C 当前组不可读仍可查原组试算 ' + (zoomed ? '原生 200%' : '1440×900'), async ({ page: admin, browser, baseURL }) => {
    test.setTimeout(210000);
    requireTemporaryProfile();
    await signIn(admin);
    const tag = randomUUID().slice(0, 7), name = '321 原组 ' + tag, login = 'orig321-' + tag;
    const sample = await twoPosts(admin, { name });
    const { instanceId, subjectId } = (await request(admin, 'GET', '/api/v1/session')).body;
    const command = (operation: string, fields: object) => postAwardFixture(admin, 'access/commands', {
      requestId: randomUUID(), instanceId, operation, ...fields,
    });
    const { target: subject } = await command('account.create', {
      login, displayName: '321 原薪资组查询者', password: 'admin1234567', owner: instanceId,
    });
    grantPay(instanceId, subject, sample.assignment, ['read', 'history']);
    grantPay(instanceId, subject, sample.side, ['read']);
    const db = database();
    db(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
      VALUES('${instanceId}','${subject}','read','${sample.id}',ARRAY['arrangement','basis']);
      INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
      VALUES('${instanceId}','${subject}',gen_random_uuid(),'read','directory',ARRAY['${sample.id}'::uuid],ARRAY['name','number']);
      INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
      FROM access.subject_grant WHERE principal_id='${subjectId}' AND action IN ('legalentity.read','legalpurpose.check');`);
    const group = (letter: string, payDay: number) => postAwardFixture(admin, 'payroll/groups', {
      code: letter + tag, name: '321 ' + letter + ' ' + tag, from: '2026-11-01',
      employerId: sample.employerId, basis: 'CALENDAR', payDay,
    });
    const originalGroup = await group('A', 10), currentGroup = await group('B', 15);
    const membership = (assignment: string, from: string, id: string, expectedVersion?: string) =>
      postAwardFixture(admin, 'payroll/assignments/' + assignment + '/membership', {
        from, expectedVersion, basis: '合成原组改归', shares: [{ groupId: id, percent: '100' }],
      });
    const oldMembership = await membership(sample.assignment, '2027-04-01', originalGroup.id);
    await membership(sample.side, '2027-04-21', originalGroup.id);
    const month = '2027-04';
    const april = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: originalGroup.id, month, payDate: '' });
    await postAwardFixture(admin, 'payroll/member-calendars', { groupId: currentGroup.id, month, payDate: '' });
    const period = april.periodId as string;
    const run = () => postAwardFixture(admin, 'payroll/assignments/' + sample.assignment + '/trials', { periodId: period });
    const a = await run();
    expect(a).toMatchObject({ gross: '8000.00', lines: [{ member: { group: { id: originalGroup.id } } }] });
    const role = '321 原 A 薪资组 ' + tag;
    await publishPayrollGroupRole(admin, role, ['查看工资试算']);
    const grant = await grantPayrollGroup(admin, login, role, originalGroup);
    const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
    const context = zoom?.context ?? await browser.newContext({ baseURL, viewport: { width: 1440, height: 900 } });
    const clerk = zoom?.page ?? await context.newPage();
    try {
      await signIn(clerk, login);
      if (zoom) { await calibrateDesktopWindow(clerk); await zoom.setZoom(2); }
      expect(await clerk.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
      await deskRow(clerk, name, sample.assignment, month);
      await clerk.locator('.payroll-trials a[href*="trial=' + a.id + '"]').press('Enter');
      const heading = clerk.getByRole('heading', { name: '试算结果', exact: true });
      await expect(heading).toBeVisible();
      const old = new URL(clerk.url());
      expect(old.searchParams.get('ref')).toBeTruthy();
      db(`DELETE FROM access.fixture_base_pay_grant WHERE instance_id='${instanceId}' AND principal_id='${subject}'
        AND assignment_id='${sample.assignment}' AND action='history';`);
      await membership(sample.assignment, '2027-04-01', currentGroup.id, oldMembership.revision);
      const b = await run();
      expect(b).toMatchObject({ gross: '8000.00', lines: [{ member: { group: { id: currentGroup.id } } }] });
      const otherPeriod = await postAwardFixture(admin, 'payroll/periods', { month: '2027-05' });
      const api = '/api/v1/payroll', workbench = api + '/workbench', oldRead = api + '/trials/' + a.id;
      const deskURL = workbench + '?period=' + period + '&assignment=' + sample.assignment;
      expect((await request(clerk, 'GET', deskURL)).status).toBe(404);
      const byNumber = await request(clerk, 'GET', oldRead + '?actions=true');
      expect(byNumber.status).toBe(200);
      expect(byNumber.body).toMatchObject({ id: a.id, assignmentId: sample.assignment, periodId: period, gross: '8000.00' });
      expect(byNumber.body.canCancel).toBeFalsy();
      expect((await request(clerk, 'GET', api + '/trials/' + b.id + '?actions=true')).status).toBe(404);
      console.log('321 C 微缩实证', { zoom: zoomed ? 200 : 100, current: 404, original: 200, other: 404 });
      const [desk, original] = await Promise.all([
        clerk.waitForResponse(r => new URL(r.url()).pathname === workbench && new URL(r.url()).searchParams.get('assignment') === sample.assignment),
        clerk.waitForResponse(r => new URL(r.url()).pathname === oldRead, { timeout: 12_000 }),
        clerk.goto(old.toString()),
      ]);
      expect(desk.status()).toBe(404);
      expect(original.status()).toBe(200);
      await expect(heading).toBeFocused();
      await expect(clerk.getByText('8,000.00 元', { exact: true }).first()).toBeVisible();
      await expect(clerk.getByText(originalGroup.name, { exact: true })).toBeVisible();
      await expect(clerk.getByText(currentGroup.name, { exact: true })).toHaveCount(0);
      for (const label of ['本期基本工资输入', '本期各岗应计合计', '查看核定原件', '查看归组原件', '执行试算', '取消试算'])
        await expect(clerk.getByText(label, { exact: true })).toHaveCount(0);
      for (const [key, value] of [['period', otherPeriod.id], ['assignment', sample.side]]) {
        const wrong = new URL(old);
        wrong.searchParams.set(key, value);
        await clerk.goto(wrong.toString());
        await expect(clerk.getByText('所选试算与工资期或任职不符', { exact: true })).toBeVisible();
        await expect(heading).toHaveCount(0);
        await expect(clerk.getByText('8,000.00 元', { exact: true })).toHaveCount(0);
      }
      await clerk.goto(old.toString());
      await expect(heading).toBeVisible();
      await clerk.getByRole('button', { name: '返回工资工作台', exact: true }).press('Enter');
      await expect(clerk.getByRole('heading', { name: '工资工作台', exact: true })).toBeFocused();
      await expect(clerk).toHaveURL(url => url.searchParams.get('period') === period &&
        url.searchParams.get('ref') === old.searchParams.get('ref') && !url.searchParams.has('trial'));
      await expect(clerk.locator('a[data-object-link][href*="' + sample.side + '"]')).toBeVisible();
      await expect(clerk.locator('a[data-object-link][href*="' + sample.assignment + '"]')).toHaveCount(0);
      await clerk.goto(old.toString());
      await expect(heading).toBeVisible();
      const afterRevoke = clerk.waitForResponse(r => r.status() === 403 && new URL(r.url()).pathname === workbench &&
        new URL(r.url()).searchParams.get('assignment') === sample.assignment, { timeout: 25_000 });
      await command('grant.revoke', { subject, id: grant, revision: 1 });
      await afterRevoke;
      await expect(clerk.getByRole('alert')).toBeVisible();
      await expect(clerk).toHaveURL(old.toString());
      await expect(heading).toHaveCount(0);
      await expect(clerk.getByText('8,000.00 元', { exact: true })).toHaveCount(0);
    } finally {
      if (zoom) await zoom.close();
      else await context.close();
    }
  });
}

async function checkMappingDraft(page: Page) {
  const api = '/api/v1/payroll/mappings';
  const componentId = new URL(page.url()).searchParams.get('componentId')!;
  const path = api + '?componentId=' + componentId + '&purpose=BASE_PAY';
  const mapping = (await request(page, 'GET', path)).body.records[0];
  await page.getByRole('button', { name: '更正', exact: true }).click();
  const correction = await request(page, 'POST', api, {
    componentId, purpose: 'BASE_PAY', from: mapping.from, expectedRevision: mapping.revision,
    item: 'REG-BASE', factor: 1, frequency: 'MONTH',
  }, randomUUID());
  expect(correction.status).toBe(200);
  const save = page.getByRole('button', { name: '保存', exact: true });
  const post = () => page.waitForResponse(r => new URL(r.url()).pathname === api && r.request().method() === 'POST');
  const [stale] = await Promise.all([post(), save.click()]);
  expect(stale.status()).toBe(409);

  let reached!: () => void, release!: () => void;
  const waiting = new Promise<void>(resolve => { reached = resolve; });
  const gate = new Promise<void>(resolve => { release = resolve; });
  await page.route(url => url.pathname === api, async route => {
    const response = await route.fetch();
    reached();
    await gate;
    await route.fulfill({ response });
  }, { times: 1 });
  const read = page.waitForResponse(r => new URL(r.url()).pathname === api && r.request().method() === 'GET');
  try {
    await page.getByRole('button', { name: '重读并保留草稿' }).click();
    await waiting;
    await page.getByRole('button', { name: '取消编辑' }).click();
    await expect(save).toHaveCount(0);
  } finally {
    release();
  }
  const response = await read;
  expect(response.status()).toBe(200);
  await response.finished();
  await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
  await expect(save).toHaveCount(0);

  await page.getByRole('button', { name: '新增生效记录' }).click();
  await page.getByLabel('映射生效日期').fill('2027-05-01');
  await withPolicy(page, async (where, mutate) => {
    mutate("DELETE FROM access.subject_grant WHERE " + where + " AND action='payroll.configure'");
    const [denied] = await Promise.all([post(), save.click()]);
    expect(denied.status()).toBe(403);
    await expect(save).toHaveCount(0);
    expect((await request(page, 'GET', path)).status).toBe(403);
  });
  const after = await request(page, 'GET', path);
  expect(after.status).toBe(200);
  expect(after.body.records.map((r: { revision: string }) => r.revision)).toEqual([correction.body.revision]);
}
test('225 林禾共享对应的前序、当期与保存取消返回', async ({ page }) => {
  test.setTimeout(300000);
  await signIn(page);
  const x = await preparePay(page, {
    name: '林禾',
    deferRateChange: true,
    minimum: '2000',
    guidance: '8000',
  });
  await seedAward(page, x.assignment, x.planId, '2026-11-30', '8000');
  await seedAward(page, x.assignment, x.planId, '2027-01-01', '9000', 'ADJUST');
  await readySingleCalendar(page, x, '2027-04', true);
  await menu(page, '工资项目对应');
  const item = page.getByRole('combobox', { name: /薪酬组成项/ });
  await item.click();
  await page.getByRole('option', { name: x.monthlyCode.toUpperCase() + ' · BASIC · 基本工资', exact: true }).click();
  await page
    .getByRole('button', { name: /新建对应|新增生效记录|建立对应/ })
    .first()
    .click();
  await expect(page.locator('#mapping-from')).toHaveValue('1900-01-01');
  await page.locator('#mapping-from').fill('2027-04-01');
  await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
  await expect(page.getByText('已保存', { exact: true })).toBeVisible();
  await page.getByRole('button',{name:'新增生效记录'}).press('Enter');
  await expect(page.locator('#mapping-from')).toHaveValue('');
  await page.getByRole('button',{name:'取消编辑'}).press('Enter');
  await checkMappingDraft(page);
  await deskRow(page, '林禾', x.assignment);
  await expect(page.getByText(/2026-11-30 · 缺少/)).toBeVisible();
  const back = page.url();
  const missing = page.getByRole('link', { name: '建立项目映射' });
  await missing.press('Enter');
  await expect(page.getByRole('heading', { name: '工资项目对应', exact: true })).toBeVisible();
  await expect(page.getByLabel('映射生效日期')).toHaveValue('2026-11-30');
  await page.getByRole('button', { name: '取消编辑' }).press('Enter');
  await expect(page).toHaveURL(back);
  await expect(missing).toBeFocused();
  await expect(page.getByRole('button', { name: '执行试算', exact: true })).toBeDisabled();
  await missing.press('Enter');
  await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
  await expect(page).toHaveURL(back);
  const [created, loaded] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'POST'
      && new URL(response.url()).pathname === '/api/v1/payroll/assignments/' + x.assignment + '/trials'),
    page.waitForResponse(response => response.request().method() === 'GET'
      && /^\/api\/v1\/payroll\/trials\/[0-9a-f-]{36}$/.test(new URL(response.url()).pathname)),
    page.getByRole('button', { name: '执行试算', exact: true }).press('Enter'),
  ]);
  expect(created.status()).toBe(200);
  expect(loaded.status()).toBe(200);
  expect((await loaded.json()).id).toBe((await created.json()).id);
  await expect(page.getByRole('heading', { name: '试算结果' })).toBeFocused();
  await expect(page.getByText('9,000.00 元', { exact: true }).first()).toBeVisible();
});
test('225 个人待遇从任职薪酬核给、取消及查阅原件', async ({ page }) => {
  test.setTimeout(260000);
  await signIn(page);
  const x = await preparePay(page, {
    name: '待遇核给' + randomUUID().slice(0, 4),
    deferRateChange: true,
    minimum: '2000',
    guidance: '8000',
  });
  await openPay(page, x);
  await page.getByRole('link', { name: '个人待遇', exact: true }).press('Enter');
  const day = page.locator('#benefit-day');
  await day.fill('2026-11-30');
  await page.getByRole('button', { name: '核给待遇' }).press('Enter');
  await choose(page, '计划及待遇', '专业月薪' + x.monthlyCode + ' · 岗位津贴');
  await page.locator('#benefit-amount').fill('300');
  await page.getByRole('button', { name: '取消编辑' }).press('Enter');
  await page.getByRole('button', { name: '放弃修改' }).press('Enter');
  await expect(page.getByText('尚无个人待遇核给')).toBeVisible();
  await page.getByRole('button', { name: '核给待遇' }).press('Enter');
  await choose(page, '计划及待遇', '专业月薪' + x.monthlyCode + ' · 岗位津贴');
  await page.getByRole('button', { name: '保存', exact: true }).press('Enter');
  await expect(page.getByText('已保存', { exact: true })).toBeVisible();
  await expect(page.getByText('300.00 元/月', { exact: true })).toBeVisible();
  await day.fill('2027-01-01');
  await page.getByRole('button', { name: '新增生效记录' }).press('Enter');
  await expect(page.getByText(/350.00 元\/月/)).toBeVisible();
  await choose(page, '金额取法', '随计划标准');
  const [saved]=await Promise.all([
    page.waitForResponse(r=>new URL(r.url()).pathname.endsWith('/allowances') && r.request().method()==='POST'),
    page.getByRole('button', { name: '保存', exact: true }).press('Enter'),
  ]);
  expect(saved.status(),await saved.text()).toBe(200);
  await expect(page.locator('#benefit-from')).toHaveCount(0);
  await expect(page.getByText('随计划标准', { exact: true })).toBeVisible();
  await page.locator('summary').filter({hasText:'变更日志'}).click();
  await page.getByRole('button', { name: /2026-11-30 · 300.00 元/ }).click();
  await expect(page.getByRole('heading', { name: '个人待遇原件' })).toBeVisible();
  await expect(page.getByText('个人固定额', { exact: true })).toBeVisible();
});

test('225 主岗只读、主岗办理与提交前撤权', async ({ page, browser, baseURL },info) => {
  test.setTimeout(300000);
  await signIn(page);
  const name = '许澄 ' + randomUUID().slice(0, 8);
  const x = await twoPosts(page, { name });
  // Exercise a period change even when this test is run outside its CI shard.
  await postAwardFixture(page, 'payroll/periods', { month: '2027-05' });
  const group = async (id: string, code: string, basis: string, payDay: number, from: string) => {
    const g = await postAwardFixture(page, 'payroll/groups', {
      code: code + randomUUID().slice(0, 5),
      name: code,
      from: '2026-11-01',
      employerId: x.employerId,
      basis,
      payDay,
    });
    await postAwardFixture(page, 'payroll/assignments/' + id + '/membership', {
      from,
      basis: 'JS-47',
      shares: [{ groupId: g.id, percent: '100' }],
    });
    return postAwardFixture(page, 'payroll/member-calendars', {
      groupId: g.id,
      month: '2027-04',
      payDate: '',
    });
  };
  const cal = await group(x.assignment, '主岗核算', 'CALENDAR', 10, '2027-04-01');
  await group(x.side, '兼岗核算', 'WEEKDAYS', 15, '2027-04-21');
  const full = await postAwardFixture(page, 'payroll/trial-batches', {
    periodId: cal.periodId,
    assignments: [x.assignment, x.side],
  });
  const hidden = full.trials.find((t: { assignmentId: string }) => t.assignmentId === x.side).id;
  const other = await browser.newContext({ baseURL, viewport: { width: 1440, height: 900 } }),
    reader = await other.newPage();
  const db = database(),
    admin = (await request(page, 'GET', '/api/v1/session')).body;
  reader.setDefaultTimeout(15000);
  let readerId = '';
  // Each login keeps its own session; change grants in a second database connection.
  const narrow = (actor: string, actions: string[], id: string) =>
    db(
      "UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id='" +
        id +
        "' WHERE principal_id='" +
        actor +
        "' AND action IN (" +
        actions.map((a) => "'payroll." + a + "'").join(',') +
        ')',
    );
  const restore = (actor: string, actions: string[]) =>
    db(
      "UPDATE access.subject_grant SET scope_kind='enterprise',scope_id='" +
        admin.enterpriseId +
        "' WHERE principal_id='" +
        actor +
        "' AND action IN (" +
        actions.map((a) => "'payroll." + a + "'").join(',') +
        ')',
    );
  admin.enterpriseId = db(
    "SELECT scope_id::text FROM access.subject_grant WHERE principal_id='" +
      admin.subjectId +
      "' AND action='payroll.read' LIMIT 1",
  );
  try {
    await signIn(reader, 'reader');
    const who = (await request(reader, 'GET', '/api/v1/session')).body;
    readerId = who.subjectId;
    db(
      "INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields) VALUES('" +
        who.instanceId +
        "','" +
        readerId +
        "','read','" +
        x.id +
        "',ARRAY['arrangement','basis'])",
    );
    for (const id of [x.assignment, x.side]) grantPay(who.instanceId, readerId, id, ['read', 'history']);
    narrow(readerId, ['read'], x.assignment);
    const primaryOnly = await request(reader, 'GET', '/api/v1/payroll/workbench?period=' + cal.periodId);
    expect(primaryOnly.status, primaryOnly.body.message).toBe(200);
    expect(primaryOnly.body.terms.map((term: { assignmentId: string }) => term.assignmentId)).toEqual([
      x.assignment,
    ]);
    const defaultDesk = await request(reader, 'GET', '/api/v1/payroll/workbench');
    expect(defaultDesk.status).toBe(200);
    const previousPeriod = defaultDesk.body.period;
    const previousMonth = defaultDesk.body.calendars.find((row: { id: string; month: string }) => row.id === previousPeriod)?.month;
    expect(previousMonth).toMatch(/^\d{4}-\d{2}$/);
    expect(previousPeriod).not.toBe(cal.periodId);
    await menu(reader, '工资工作台');
    const periodControl = reader.getByRole('combobox', { name: '工资期', exact: true });
    await expect(reader).toHaveURL(url => url.searchParams.get('period') === previousPeriod);
    await expect(periodControl).toHaveText(previousMonth);
    const mainLink = reader.getByRole('grid', { name: '工资工作台' }).locator('a[data-object-link]');
    await expect(mainLink).toHaveCount(1);
    const previous = new URL((await mainLink.getAttribute('href'))!, reader.url());
    expect(previous.searchParams.get('period')).toBe(previousPeriod);
    expect(previous.searchParams.get('assignment')).toBe(x.assignment);
    const chooseApril = async () => {
      await periodControl.click();
      const option = reader.getByRole('option', { name: '2027-04', exact: true });
      await expect(option).toHaveAttribute('data-value', cal.periodId);
      await option.click();
    };
    await returnDuringPayrollPeriodChange(reader, cal.periodId, chooseApril);
    await expect(periodControl).toHaveText(previousMonth);
    await expect(mainLink).toHaveAttribute('href', new RegExp('period=' + previousPeriod));
    await expect(reader.locator('[role="listbox"]')).toHaveCount(0);
    const aprilRead = (url: URL, assignment: string | null) => url.pathname === '/api/v1/payroll/workbench'
      && url.searchParams.get('period') === cal.periodId && url.searchParams.get('assignment') === assignment;
    const deskRead = (assignment: string | null) => reader.waitForResponse(response =>
      response.request().method() === 'GET' && aprilRead(new URL(response.url()), assignment),
    );
    // Hold only the real April list read. The previous period's row must not be
    // present or actionable even if the new results are slow to arrive.
    let releaseList!: () => void;
    const pendingList = new Promise<void>(resolve => { releaseList = resolve; });
    await reader.route(url => aprilRead(url, null), async route => {
      await pendingList;
      await route.continue();
    });
    const readTransition = await watchPayrollPeriodWrite(reader, cal.periodId);
    let loadingApril: ReturnType<typeof deskRead>;
    try {
      await chooseApril();
      await expect(reader).toHaveURL(url => url.searchParams.get('period') === cal.periodId && !url.searchParams.has('assignment'));
      expect(await readTransition()).toEqual({ links: [], wentBack: false });
      await expect(reader.locator('a[data-object-link]')).toHaveCount(0);
      loadingApril = deskRead(null);
    } finally {
      releaseList();
    }
    const listed = await loadingApril;
    expect(listed.status()).toBe(200);
    expect((await listed.json()).terms.map((term: { assignmentId: string }) => term.assignmentId)).toEqual([x.assignment]);
    await expect(reader).toHaveURL(url => url.searchParams.get('period') === cal.periodId && !url.searchParams.has('assignment'));
    await expect(periodControl).toHaveText('2027-04');
    // A rendered row alone does not mean the period popup has released focus.
    await expect(periodControl).toHaveAttribute('aria-expanded', 'false');
    await expect(reader.locator('[role="listbox"]')).toHaveCount(0);
    await expect(mainLink).toHaveCount(1);
    await expect(mainLink).toBeVisible();
    const target = new URL((await mainLink.getAttribute('href'))!, reader.url());
    expect(target.pathname).toBe('/payroll/workbench');
    expect(target.searchParams.get('period')).toBe(cal.periodId);
    expect(target.searchParams.get('assignment')).toBe(x.assignment);
    await mainLink.focus();
    await expect(mainLink).toBeFocused();
    const [opened] = await Promise.all([deskRead(x.assignment), reader.keyboard.press('Enter')]);
    expect(opened.status()).toBe(200);
    expect((await opened.json()).terms.map((term: { assignmentId: string }) => term.assignmentId)).toEqual([x.assignment]);
    await expect(reader).toHaveURL(url => url.searchParams.get('period') === cal.periodId && url.searchParams.get('assignment') === x.assignment);
    const old = full.trials.find((t: { assignmentId: string }) => t.assignmentId === x.assignment).id;
    await reader
      .locator('a[href*="' + old + '"]')
      .first()
      .press('Enter');
    await expect(reader.getByText('2027-05-10', { exact: true })).toBeVisible();
    await expect(reader.getByText('8,000.00 元', { exact: true }).first()).toBeVisible();
    await expect(reader.getByRole('button', { name: /执行试算|试算本期各岗|取消试算/ })).toHaveCount(0);
    await expect(reader.getByText('本期各岗应计合计')).toHaveCount(0);
    expect((await request(reader, 'GET', '/api/v1/payroll/trials/' + hidden)).status).toBe(404);
    await deskRow(page, name, x.assignment);
    const batch = page.getByRole('button', { name: '试算本期各岗' });
    await expect(batch).toBeEnabled();
    const before = db('SELECT count(*) FROM payroll.trial');
    await page.route(
      '**/api/v1/payroll/trial-batches',
      async (route) => {
        narrow(admin.subjectId, ['read', 'run'], x.assignment);
        await route.continue();
      },
      { times: 1 },
    );
    const [denied] = await Promise.all([
      page.waitForResponse((r) => r.url().endsWith('/trial-batches') && r.request().method() === 'POST'),
      batch.press('Enter'),
    ]);
    expect(denied.status()).toBe(403);
    expect(db('SELECT count(*) FROM payroll.trial')).toBe(before);
    await expect(batch).toHaveCount(0);
    await page.getByRole('button', { name: '执行试算', exact: true }).press('Enter');
    await expect(page.getByRole('heading', { name: '试算结果' })).toBeFocused();
  } catch(err) {
    if(!reader.isClosed()){
      await info.attach('查询者失败页面',{body:await reader.screenshot({mask:[reader.locator('.app-account-name'),reader.getByLabel('登录名'),reader.getByLabel('密码')]}),contentType:'image/png'});
    }
    throw err;
  } finally {
    if (readerId) restore(readerId, ['read']);
    restore(admin.subjectId, ['read', 'run']);
    await other.close().catch(()=>{});
  }
});

async function verifyCalendarRecreation(page: Page) {
  const sample = await preparePay(page, { deferRateChange: true });
  await declarePayer(page, sample.employerId);
  const code = 'R' + randomUUID().slice(0, 6),
    name = '核对日历' + code;
  const group = await postAwardFixture(page, 'payroll/groups', {
    from: '2026-11-01',
    code,
    name,
    employerId: sample.employerId,
    basis: 'CALENDAR',
    payDay: 10,
  });
  const original = await postAwardFixture(page, 'payroll/member-calendars', {
    groupId: group.id,
    month: '2027-06',
    payDate: '',
  });
  await menu(page, '工资日历');
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  await button(name + ' · 2027-06').press('Enter');
  await button('更正').press('Enter');
  await button('保存').press('Enter');
  await expect(page.getByText('未检测到变更')).toBeVisible();
  await button('取消编辑').press('Enter');
  await expect(button('更正')).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(button('删除记录')).toBeFocused();
  const [deletedResponse] = await Promise.all([
    page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/member-calendars')),
    page.keyboard.press('Enter'),
  ]);
  expect(deletedResponse.status(), await deletedResponse.text()).toBe(200);
  const deleted = await deletedResponse.json();
  expect(deleted).toMatchObject({ id: original.id, deleted: true });
  expect(deleted.revision).not.toBe(original.revision);
  await expect(button(name + ' · 2027-06')).toHaveCount(0);
  await page.getByText('变更日志', { exact: true }).click();
  const deletion = page.locator('summary').filter({ hasText: '删除记录' }).last();
  await deletion.press('Enter');
  await button('查看被删原件').press('Enter');
  const details = page.locator('#calendar-' + original.revision);
  await expect(details.locator('summary')).toBeFocused();
  await expect(details.getByText(/2027-06-01、2027-06-02/)).toBeVisible();
  await button('新建日历').press('Enter');
  await choose(page, '薪资组', name);
  await page.getByLabel('工资月份').fill('2027-06');
  const [response] = await Promise.all([
    page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/member-calendars')),
    button('保存').press('Enter'),
  ]);
  expect(response.status(), await response.text()).toBe(200);
  const restored = await response.json();
  expect(restored.id).toBe(original.id);
  expect(restored.revision).not.toBe(original.revision);
  await expect(button(name + ' · 2027-06')).toBeVisible();
}

for (const zoomed of [false, true]) {
  test('225 工资日历原样保存、删除原件与同月重建' + (zoomed ? ' 原生 200%' : ''), async ({ page: desktop }) => {
    test.setTimeout(300000);
    const zoom = zoomed ? await nativeZoomBrowser(true, 1440) : undefined;
    const page = zoom?.page ?? desktop;
    try {
      await signIn(page);
      if (zoom) {
        await calibrateDesktopWindow(page, 1440);
        await zoom.setZoom(2);
      } else await page.setViewportSize({ width: 1440, height: 900 });
      await verifyCalendarRecreation(page);
    } finally {
      await zoom?.close();
    }
  });

  test(
    '225 计划适用与推荐保存、更正及取消 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: initial }) => {
      test.setTimeout(300000);
      const zoom = zoomed ? await nativeZoomBrowser(true) : undefined,
        page = zoom?.page || initial;
      try {
        await signIn(page);
        const x = await preparePay(page, { deferRateChange: true });
        if (zoom) {
          await calibrateDesktopWindow(page);
          await zoom.setZoom(2);
        } else await page.setViewportSize({ width: 1440, height: 900 });
        await namedMenu308(page, '计划适用与推荐', '薪酬配置', '/settings/compensation/plan-recommendations');
        const button = (name: string) => page.getByRole('button', { name, exact: true });
        const day = zoomed ? '2028-08-01' : '2028-07-01',
          plan = '专业月薪' + x.monthlyCode;
        await button('新增生效记录').press('Enter');
        await page.getByLabel('生效日期').fill(day);
        await page.getByLabel(plan + ' 推荐顺序', { exact: true }).fill('10');
        await button('保存顺序').press('Enter');
        await expect(page.getByText('已保存推荐顺序', { exact: true })).toBeVisible();
        await button('更正').press('Enter');
        await expect(page.getByLabel(plan + ' 推荐顺序', { exact: true })).toHaveValue('10');
        await page.getByLabel(plan + ' 推荐顺序', { exact: true }).fill('20');
        await button('取消编辑').press('Enter');
        await page.getByRole('dialog').getByRole('button', { name: '放弃修改' }).press('Enter');
        await expect(button('更正')).toBeFocused();
        await choose(page, '薪酬计划', plan);
        await button('核对资格').press('Enter');
        await expect(page.getByText(/符合资格/)).toBeVisible();
        await page.getByText('变更日志', { exact: true }).click();
        await page
          .locator('summary')
          .filter({ hasText: day + ' · 推荐顺序' })
          .first()
          .press('Enter');
        await expect(page.getByText(/10 · 计划修订/).first()).toBeVisible();
      } finally {
        await zoom?.close();
      }
    },
  );
}

for (const zoomed of [false, true]) {
  test('516 薪资组、工资定义和业务单元还原后退出 ' + (zoomed ? '原生200%' : '桌面'), async ({ page: desktop }) => {
    test.setTimeout(150000);
    const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
    const page = zoom?.page ?? desktop;
    const button = (name: string) => page.getByRole('button', { name, exact: true });
    const link = (name: string) => page.getByRole('link', { name, exact: true });
    try {
      await signIn(page);
      const suffix = randomUUID().slice(0, 8);
      await createLegalEntity(page);
      const employer = new URL(page.url()).pathname.split('/').at(-1)!;
      await declarePayer(page, employer);
      await postAwardFixture(page, 'payroll/groups', { code: 'G' + suffix, name: '组' + suffix,
        employerId: employer, from: '2027-04-01', basis: 'CALENDAR', payDay: 10 });
      await postAwardFixture(page, 'payroll/definitions', { code: 'D' + suffix, name: '定义' + suffix,
        from: '1900-01-01', currency: 'CNY', frequency: 'MONTH', runType: 'REGULAR' });
      if (zoom) { await calibrateDesktopWindow(page); await zoom.setZoom(2); }
      await menu(page, '核算基础');
      for (const [kind, name] of [['薪资组', '薪资组名称'], ['定义', '定义名称'], ['业务单元', '中文名称']]) {
        if (kind === '定义') await link('工资定义').press('Enter');
        if (kind === '业务单元') await namedMenu308(page, kind, '组织配置', '/settings/organization/business-units');
        const open = kind === '业务单元' ? link('新建') : button('新建' + kind);
        const cancel = kind === '业务单元' ? link('取消') : button('取消编辑');
        await open.press('Enter');
        const field = page.getByRole('textbox', { name, exact: true });
        await expect(field).toHaveValue('');
        if (kind !== '业务单元') {
          await button('保存').press('Enter');
          await expect(page.locator('#code')).toBeFocused();
        }
        await field.fill('合成修改');
        await cancel.press('Enter');
        await button('继续编辑').press('Enter');
        await expect(field).toHaveValue('合成修改');
        await field.fill('');
        await cancel.press('Enter');
        await expect(open).toBeVisible();
        await expect(page.getByRole('dialog')).toHaveCount(0);
        if (kind !== '业务单元') {
          await expect(open).toBeFocused();
          const original = (kind === '定义' ? '定义' : '组') + suffix;
          await button((kind === '定义' ? 'D' : 'G') + suffix + ' · ' + original).press('Enter');
          const add = button('新增生效记录');
          await add.press('Enter');
          await expect(field).toHaveValue(original);
          await field.fill(original + '临时');
          await field.fill(original);
          await cancel.press('Enter');
          await expect(add).toBeFocused();
        }
      }
    } finally { await zoom?.close(); }
  });

  test('036 计薪归属授予、跨页取消与单岗试算 ' + (zoomed ? '原生 200%' : '1440×900'), async ({ page }) => {
    test.setTimeout(480000);
    const { payrollAttributionWorkflow } = await import('./payroll-attribution-workflow');
    await payrollAttributionWorkflow(page, zoomed);
  });
}

for (const zoomed of [false, true]) {
  test('321 F 薪资组原行、试算与撤权 ' + (zoomed ? '原生 200%' : '1440×900'), async ({ page: admin, browser }, info) => {
    test.setTimeout(300000);
    requireTemporaryProfile();
    const tag = randomUUID().slice(0, 8), name = '321 F 许澄 ' + tag;
    const readerLogin = 'f321-reader-' + tag, clerkLogin = 'f321-clerk-' + tag;
    const api = '/api/v1', pay = api + '/payroll', month = '2027-04';
    const db = database();
    await signIn(admin);
    const sample = await twoPosts(admin, { name });
    const a = sample.assignment, b = sample.side, payer = sample.employerId;
    const session = (await request(admin, 'GET', api + '/session')).body;
    const instance = session.instanceId as string;
    for (const id of [instance, session.subjectId, sample.id, a, b, payer]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
    type AccessCommand = components['schemas']['AccessManagementCommand'];
    const command = async (operation: string, body: Omit<AccessCommand, 'instanceId' | 'requestId' | 'operation'>) => {
      const requestId = randomUUID();
      const result = await request(admin, 'POST', api + '/access/commands', { instanceId: instance, requestId, operation, ...body });
      expect(result.status, operation + ' ' + result.body.code + ' ' + (result.body.message ?? '')).toBe(200);
      expect(result.body).toMatchObject({ requestId, operation });
      const readback = await request(admin, 'GET', api + '/access/submissions/' + requestId);
      expect(readback.status).toBe(200);
      expect(readback.body).toEqual(result.body);
      return result.body as components['schemas']['AccessManagementResult'];
    };
    const account = async (login: string, displayName: string) => {
      const { target: subject } = await command('account.create', { login, displayName, owner: instance, password: 'admin1234567' });
      expect(subject).toMatch(/^[0-9a-f-]{36}$/);
      // Seed only the equivalent M01/M04/M09 and payer prerequisites for both actors.
      for (const term of [a, b]) grantPay(instance, subject, term, ['read', 'history']);
      db(`INSERT INTO access.fixture_employment_grant(instance_id,principal_id,action,person_id,fields)
          VALUES('${instance}','${subject}','read','${sample.id}',ARRAY['arrangement','basis']);
          INSERT INTO access.fixture_person_grant(instance_id,principal_id,grant_id,action,purpose,person_ids,fields)
          VALUES('${instance}','${subject}',gen_random_uuid(),'read','directory',ARRAY['${sample.id}'::uuid],ARRAY['name','number']);
          INSERT INTO access.subject_grant SELECT instance_id,gen_random_uuid(),'${subject}',scope_kind,scope_id,action,read_fields,write_fields
          FROM access.subject_grant WHERE principal_id='${session.subjectId}' AND action IN ('legalentity.read','legalpurpose.check');`);
      return subject;
    };
    const readerId = await account(readerLogin, '321 F A 组查询者');
    const clerkId = await account(clerkLogin, '321 F 具名组核算员');
    const role = (action: 'read' | 'run') => command('role.add', {
      version: { kind: 'role', name: '321 F ' + action + ' ' + tag, effectiveOn: '1900-01-01', actions: ['payroll.' + action] },
      newScope: { kind: 'scope', name: '按计薪归属', targetKind: 'payroll_attribution', targetId: instance },
      newFields: { kind: 'fields', name: '工资金额', readFields: ['amount'] },
    });
    const readRole = await role('read'), runRole = await role('run');
    const definition = await postAwardFixture(admin, 'payroll/definitions', {
      code: 'F' + tag, name: '321 F 常规月薪 ' + tag, frequency: 'MONTH', currency: 'CNY', runType: 'REGULAR', from: '1900-01-01',
    });
    const setup = async (label: 'A' | 'B', term: string, day: string) => {
      const group = await postAwardFixture(admin, 'payroll/groups', {
        code: 'F' + tag + label, name: '321 F ' + label + ' ' + tag, employerId: payer, definitionId: definition.id,
        from: '2026-11-01', basis: label === 'A' ? 'CALENDAR' : 'WEEKDAYS', payDay: label === 'A' ? 10 : 15,
      });
      const membership = await postAwardFixture(admin, 'payroll/assignments/' + term + '/membership', {
        from: day, basis: '321 聘用原通知', shares: [{ groupId: group.id, percent: '100' }],
      });
      const calendar = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
      return { term, group, membership, calendar, day };
    };
    const A = await setup('A', a, '2027-04-01'), B = await setup('B', b, '2027-04-21');
    const period = A.calendar.periodId as string;
    expect(B.calendar.periodId).toBe(period);
    const issue = (subject: string, roleId: string, group: string) => command('grant.issue', {
      subject, role: roleId, configId: roleId, source: 'duty',
      attribution: { payer: { id: payer }, definition: { id: definition.id }, groups: [{ id: group }] },
    });
    const revoke = (subject: string, id: string) => command('grant.revoke', { subject, id, revision: 1 });
    const readerA = await issue(readerId, readRole.target, A.group.id);
    const clerkA = await issue(clerkId, readRole.target, A.group.id);
    const clerkRunA = await issue(clerkId, runRole.target, A.group.id);
    const book = pay + '/workbench?period=' + period;
    const termPath = (id: string) => pay + '/assignments/' + id + '/trials';
    const trialPath = (id: string) => pay + '/trials/' + id;
    const receipt = (id: string) => pay + '/trial-receipts/' + id;
    const run = (page: Page, term: string, key: string) => request(page, 'POST', termPath(term), { periodId: period }, key);
    const runButton = (page: Page) => page.getByRole('button', { name: '执行试算', exact: true });
    const financial = ['payroll.sealed_result', 'payroll.payslip', 'payroll.payable', 'payroll.settlement_outbox',
      'payment.settlement_inbox', 'payment.attempt', 'payment.command_receipt', 'cost.settlement_inbox',
      'cost.journal', 'cost.command_receipt', 'tax.commitment', 'contribution.deduction'];
    const ledger = ['payroll.trial', 'payroll.trial_original', 'payroll.trial_earning_line', 'payroll.trial_batch',
      'payroll.trial_attribution_segment', 'payroll.inbox', 'payroll.received_delivery', 'payroll.input', 'payroll.adoption', 'payroll.adoption_basis', ...financial];
    const snapshot = (tables: string[]) => JSON.parse(db(`SELECT jsonb_object_agg(name, jsonb_build_object('rows', n, 'digest', digest)) FROM (${
      tables.map(t => `SELECT '${t}' AS name, count(*) AS n, md5(coalesce(string_agg(to_jsonb(x)::text, ',' ORDER BY to_jsonb(x)::text),'')) AS digest FROM ${t} x WHERE instance_id='${instance}'`).join(' UNION ALL ')
    }) evidence`)) as Record<string, {rows: number; digest: string}>;
    const formalBefore = snapshot(financial);
    const seedB = await run(admin, b, randomUUID());
    expect(seedB.status, seedB.body.code).toBe(200);
    expect(seedB.body.gross).toBe('800.00');
    const actorOptions = { baseURL: new URL(admin.url()).origin, viewport: { width: 1440, height: 900 } };
    const readerContext = await browser.newContext(actorOptions);
    const clerkContext = zoomed ? undefined : await browser.newContext(actorOptions);
    let zoom: Awaited<ReturnType<typeof nativeZoomBrowser>> | undefined;
    try {
      zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
      const clerk = zoom?.page ?? await clerkContext!.newPage();
      const readerPage = await readerContext.newPage();
      await signIn(clerk, clerkLogin);
      await signIn(readerPage, readerLogin);
      if (zoom) {
        await calibrateDesktopWindow(clerk);
        await zoom.setZoom(2);
      }
      const viewport = await clerk.evaluate(() => ({ width: innerWidth, height: innerHeight, dpr: devicePixelRatio }));
      expect(viewport).toEqual(zoomed ? { width: 640, height: 450, dpr: 2 } : { width: 1440, height: 900, dpr: 1 });
      const submit = async (page: Page, term: string) => {
        const result = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === termPath(term));
        await runButton(page).press('Enter');
        return result;
      };
      const noRun = async (page: Page, term: string) => {
        const key = randomUUID(), before = snapshot(ledger);
        const denied = await run(page, term, key);
        expect([denied.status, denied.body.code]).toEqual([403, 'M10_FORBIDDEN']);
        expect(snapshot(ledger)).toEqual(before);
        return key;
      };
      const original = async (page: Page, trial: string, amount: string) => {
        // Clicking the same trial can start a new visit at the same URL. Its old
        // heading and amount do not prove that the new authorized row is ready.
        const link = page.locator('.payroll-trials a[href*="trial=' + trial + '"]');
        await expect(link).toBeVisible();
        const entry = () => page.evaluate(() => window.history.state?.key);
        const previous = await entry();
        const [read] = await Promise.all([
          page.waitForRequest(request => {
            const url = new URL(request.url());
            return request.method() === 'GET' && url.pathname === trialPath(trial)
              && url.searchParams.get('actions') === 'true' && url.searchParams.get('passive') !== 'true'
              && new URL(page.url()).searchParams.get('trial') === trial;
          }),
          link.press('Enter'),
        ]);
        const opened = await read.response();
        expect(opened?.status()).toBe(200);
        expect(await opened?.json()).toMatchObject({ id: trial });
        await expect.poll(entry).not.toBe(previous);
        await expect(page.getByRole('heading', { name: '试算结果', exact: true })).toBeVisible();
        await expect(page.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
        const detail = page.getByText('查看采用依据', { exact: true });
        await expect(detail).toHaveCount(1);
        await detail.press('Enter');
        const disclosure = detail.locator('..');
        await expect(disclosure).toHaveJSProperty('open', true);
        await expect(disclosure.getByText(trial + '/1', { exact: true })).toBeVisible();
        return page.url();
      };
      const onlyA = async (page: Page, aTrial: string, bTrial: string) => {
        for (const path of [book, book + '&assignment=' + a]) {
          const desk = await request(page, 'GET', path);
          expect(desk.status).toBe(200);
          expect(desk.body.total).toBe(1);
          expect(desk.body.terms).toHaveLength(1);
          expect(desk.body.terms[0]).toMatchObject({ assignmentId: a, latest: { id: aTrial, gross: '8000.00' } });
          for (const key of ['combinedGross', 'runMembers']) expect(desk.body.terms[0]).not.toHaveProperty(key);
          const row = JSON.stringify(desk.body);
          for (const secret of [b, bTrial, B.group.id, '800.00', '8800.00']) expect(row).not.toContain(secret);
        }
      };
      const unavailable = async (page: Page, path: string) => {
        const hidden = await request(page, 'GET', path);
        expect([hidden.status, hidden.body.code]).toEqual([404, 'M10_UNAVAILABLE']);
        expect(hidden.body).not.toHaveProperty('lines');
        return hidden.status;
      };
      await deskRow(clerk, name, a);
      const adoptionBefore = snapshot(['payroll.adoption'])['payroll.adoption'].rows;
      // Lose the real response, then the first automatic lookup. A clerk
      // must recover exactly this request without issuing a second trial.
      let sent = 0;
      let committed: { id: string; submissionId: string } | undefined;
      clerk.on('request', request => {
        if (request.method() === 'POST' && new URL(request.url()).pathname === termPath(a)) sent++;
      });
      await clerk.route('**/assignments/' + a + '/trials', async route => {
        const response = await route.fetch({ headers: { ...(await route.request().allHeaders()), origin: new URL(clerk.url()).origin } });
        expect(response.status()).toBe(200);
        committed = await response.json();
        expect(committed!.submissionId).toBe(await route.request().headerValue('Idempotency-Key'));
        await route.abort('failed');
      }, { times: 1 });
      await clerk.route('**/payroll/trial-receipts/*', route => route.abort('failed'), { times: 1 });
      await Promise.all([
        clerk.waitForEvent('requestfailed', r => r.url().includes('/payroll/trial-receipts/')),
        runButton(clerk).press('Enter'),
      ]);
      await expect(clerk.getByText('试算申请 ' + committed!.submissionId, { exact: false })).toBeVisible();
      const [confirmed] = await Promise.all([
        clerk.waitForResponse(r => new URL(r.url()).pathname === receipt(committed!.submissionId)),
        clerk.getByRole('button', { name: '按原号查回' }).press('Enter'),
      ]);
      expect(confirmed.status()).toBe(200);
      const aTrial = await confirmed.json();
      expect(aTrial.id).toBe(committed!.id);
      expect(aTrial.submissionId).toBe(committed!.submissionId);
      expect(sent).toBe(1);
      expect(aTrial).toMatchObject({ assignmentId: a, periodId: period, gross: '8000.00', lines: [{ covered: 30 }] });
      const adoptionAdded = snapshot(['payroll.adoption'])['payroll.adoption'].rows - adoptionBefore;
      expect(adoptionAdded).toBeGreaterThan(0);
      await onlyA(clerk, aTrial.id, seedB.body.id);
      await unavailable(clerk, trialPath(seedB.body.id));
      const otherGroupRequest = await noRun(clerk, b);
      await deskRow(readerPage, name, a);
      const readBookmark = await original(readerPage, aTrial.id, '8,000.00');
      await expect(runButton(readerPage)).toHaveCount(0);
      await expect(readerPage.getByRole('button', { name: '取消试算', exact: true })).toHaveCount(0);
      await onlyA(readerPage, aTrial.id, seedB.body.id);
      await unavailable(readerPage, trialPath(seedB.body.id));
      const readerDenied = await noRun(readerPage, a);
      await unavailable(readerPage, receipt(readerDenied));
      const clerkB = await issue(clerkId, readRole.target, B.group.id);
      const fullRead = await request(clerk, 'GET', book);
      expect(fullRead.status).toBe(200);
      expect(fullRead.body.terms.map((x: {combinedGross: string}) => x.combinedGross)).toEqual(['8800.00', '8800.00']);
      const withoutRunB = await noRun(clerk, b);
      const clerkRunB = await issue(clerkId, runRole.target, B.group.id);
      await deskRow(clerk, name, b);
      const second = await submit(clerk, b);
      expect(second.status()).toBe(200);
      const bTrial = await second.json();
      expect(bTrial).toMatchObject({ assignmentId: b, periodId: period, gross: '800.00',
        lines: [{ amount: '2200.00', displayAmount: '800.00', covered: 8, member: { calendar: { denominator: 22 } } }] });
      const bRequest = await request(clerk, 'GET', receipt(bTrial.submissionId));
      expect(bRequest.status).toBe(200);
      expect(bRequest.body.id).toBe(bTrial.id);
      // First let the submission's automatic read mount the exact row, so it
      // cannot be mistaken for the fresh read issued by the link below.
      await expect(clerk.getByText(bTrial.id + '/1', { exact: true })).toHaveCount(1);
      const bBookmark = await original(clerk, bTrial.id, '800.00');
      await clerk.getByRole('link', { name: '查看归组原件', exact: true }).press('Enter');
      await expect(clerk.getByRole('heading', { name: '计薪归属原件', exact: true })).toBeVisible();
      const memberBookmark = clerk.url();
      expect(new URL(memberBookmark).searchParams.get('memberLine')).toBe('0');
      expect(new URL(memberBookmark).searchParams.get('membershipRevision')).toBe(bTrial.lines[0].member.membershipRevision);
      await expect(clerk.getByText(B.group.name, { exact: true })).toBeVisible();

      await deskRow(clerk, name, a);
      await expect(runButton(clerk)).toBeEnabled();
      const hold = (url: URL) => url.pathname === pay + '/workbench' || url.pathname.startsWith(pay + '/trials/');
      let releaseReads!: () => void;
      const held = new Promise<void>(resolve => { releaseReads = resolve; });
      const pendingReads: Promise<void>[] = [];
      await clerk.route(hold, route => {
        if (route.request().method() !== 'GET') return route.continue();
        const pending = held.then(() => route.continue());
        pendingReads.push(pending);
        return pending;
      });
      let deniedKey = '', rejectedAt = '';
      const beforeRevoke = snapshot(ledger);
      let revokeA: Awaited<ReturnType<typeof revoke>>;
      try {
        revokeA = await revoke(clerkId, clerkRunA.target);
        const denied = await submit(clerk, a);
        expect(denied.status()).toBe(403);
        expect((await denied.json()).code).toBe('M10_FORBIDDEN');
        deniedKey = (await denied.request().headerValue('Idempotency-Key'))!;
        expect(deniedKey).toMatch(/^[0-9a-f-]{36}$/);
        expect(Boolean(await denied.request().headerValue('X-CSRF-Token'))).toBe(true);
        expect(denied.request().postDataJSON()).toEqual({ periodId: period });
        rejectedAt = new Date().toISOString();
      } finally {
        releaseReads();
        await Promise.all(pendingReads);
        await clerk.unrouteAll({ behavior: 'wait' });
      }
      const afterRevoke = snapshot(ledger);
      expect(afterRevoke).toEqual(beforeRevoke);
      await unavailable(clerk, receipt(deniedKey));
      const stillA = await request(clerk, 'GET', trialPath(aTrial.id) + '?actions=true');
      expect(stillA.status).toBe(200);
      expect(stillA.body.gross).toBe('8000.00');
      expect(stillA.body.canCancel).toBeUndefined();
      const stillB = await request(clerk, 'GET', book + '&assignment=' + b);
      expect(stillB.status).toBe(200);
      expect(stillB.body.terms[0].runAllowed).toBe(true);
      const bAfterRevokingA = await run(clerk, b, randomUUID());
      expect(bAfterRevokingA.status, bAfterRevokingA.body.code).toBe(200);
      expect(bAfterRevokingA.body.gross).toBe('800.00');

      const revokeB = await revoke(clerkId, clerkB.target);
      let downloaded = false, loggedAmount = false;
      const observeMessage = (message: string) => {
        if (['800.00', '8800.00', '8,800.00', B.group.name].some(text => message.includes(text))) loggedAmount = true;
      };
      clerk.on('console', event => observeMessage(event.text()));
      clerk.on('pageerror', error => observeMessage(error.message));
      clerk.on('download', () => { downloaded = true; });
      const revokedChecks = [];
      for (const path of [book + '&assignment=' + b, trialPath(bTrial.id), trialPath(bTrial.id) + '/replay', receipt(bTrial.submissionId)])
        revokedChecks.push([path, await unavailable(clerk, path)]);
      const revokedReadKey = await noRun(clerk, b);
      for (const url of [bBookmark, memberBookmark]) {
        const loaded = clerk.waitForResponse(r => new URL(r.url()).pathname === pay + '/workbench' &&
          new URL(r.url()).searchParams.get('assignment') === b);
        await clerk.goto(url);
        expect((await loaded).status()).toBe(404);
        await expect(clerk.getByText('所选工资资料不可用', { exact: true })).toBeVisible();
        await expect(clerk.locator('a[download]')).toHaveCount(0);
        await expect(clerk.getByRole('button', { name: /下载|导出|变更日志/ })).toHaveCount(0);
        for (const text of ['800.00 元', '8,800.00 元', bTrial.id + '/1'])
          await expect(clerk.getByText(text, { exact: true })).toHaveCount(0);
        if (url === memberBookmark) {
          // The original source first returns to its exact trial. Read again
          // before continuing to the same authorized, filtered workbench.
          const [deniedReturn] = await Promise.all([
            clerk.waitForResponse(response => {
              const request = new URL(response.url());
              return request.pathname === pay + '/workbench' && request.searchParams.get('assignment') === b &&
                request.searchParams.get('period') === period;
            }),
            clerk.getByRole('button', { name: '返回工资试算', exact: true }).press('Enter'),
          ]);
          expect(deniedReturn.status()).toBe(404);
          await expect(clerk).toHaveURL(current => ['period', 'assignment', 'trial', 'ref'].every(key =>
            current.searchParams.get(key) === new URL(bBookmark).searchParams.get(key)) &&
            !current.searchParams.has('membershipRevision') && !current.searchParams.has('memberLine'));
          await expect(clerk.getByText('所选工资资料不可用', { exact: true })).toBeVisible();
          for (const text of ['800.00 元', '8,800.00 元', bTrial.id + '/1'])
            await expect(clerk.getByText(text, { exact: true })).toHaveCount(0);
        }
      }
      await clerk.getByRole('button', { name: '返回工资工作台', exact: true }).press('Enter');
      await expect(clerk.locator('a[data-object-link][href*="' + a + '"]')).toBeVisible();
      await expect(clerk.locator('a[data-object-link][href*="' + b + '"]')).toHaveCount(0);
      const returned = new URL(clerk.url());
      expect(returned.searchParams.get('period')).toBe(period);
      expect(returned.searchParams.get('ref')).toBe(new URL(memberBookmark).searchParams.get('ref'));
      expect(returned.searchParams.has('membershipRevision') || returned.searchParams.has('memberLine')).toBe(false);
      await onlyA(clerk, aTrial.id, bTrial.id);
      await deskRow(clerk, name, a);
      await original(clerk, aTrial.id, '8,000.00');
      expect({ downloaded, loggedAmount }).toEqual({ downloaded: false, loggedAmount: false });
      const revokeReader = await revoke(readerId, readerA.target);
      const access = await request(readerPage, 'GET', pay + '/access');
      expect(access.status).toBe(200);
      expect(access.body).toMatchObject({ read: false, run: false });
      for (const path of [book, trialPath(aTrial.id)]) {
        const denied = await request(readerPage, 'GET', path);
        expect([denied.status, denied.body.code]).toEqual([403, 'M10_FORBIDDEN']);
      }
      const formalAfter = snapshot(financial);
      expect(formalAfter).toEqual(formalBefore);
      const proof = (v: typeof aTrial) => {
        expect(v.id).toMatch(/^[0-9a-f-]{36}$/);
        const recordedAt = JSON.parse(db(`SELECT to_json(recorded_at) FROM payroll.trial WHERE instance_id='${instance}' AND id='${v.id}'`));
        expect(typeof recordedAt).toBe('string');
        return {
          id: v.id, submissionId: v.submissionId, line: v.id + '/1', assignmentId: v.assignmentId,
          amount: v.gross, recordedAt, assignmentSource: v.assignmentSource,
          original: { awardId: v.lines[0].awardId, adoptionId: v.lines[0].adoptionId, deliveryId: v.lines[0].deliveryId,
            revision: v.lines[0].revision, member: v.lines[0].member },
        };
      };
      const route = (url: string) => new URL(url).pathname + new URL(url).search;
      const evidence = info.outputPath('321-f-evidence.json');
      const browserWindow = await clerk.evaluate(() => ({ outerWidth, outerHeight, userAgent: navigator.userAgent }));
      writeFileSync(evidence, JSON.stringify({
        viewport, browserWindow, name, reader: { login: readerLogin, subject: readerId }, clerk: { login: clerkLogin, subject: clerkId },
        manager: { login: session.login, subject: session.subjectId }, roles: { read: readRole.target, run: runRole.target },
        payer, definition: definition.id, period, month,
        groups: [A, B].map(({term, group, membership, calendar, day}) => ({ term, id: group.id, code: group.code, day, membership: membership.revision, calendar: calendar.revision })),
        grants: { readerA, clerkA, clerkRunA, clerkB, clerkRunB }, revocations: { revokeA, revokeB, revokeReader },
        originals: { a: proof(aTrial), b: proof(bTrial), bAfterRevokingA: proof(bAfterRevokingA.body) },
        links: [readBookmark, bBookmark, memberBookmark, returned.toString()].map(route),
        denials: { otherGroupRequest, readerDenied, withoutRunB, deniedKey, rejectedAt, revokedReadKey, revokedChecks },
        adoptionAdded, beforeRevoke, afterRevoke, formalBefore, formalAfter,
      }, null, 2) + '\n', { mode: 0o600 });
      await info.attach('321-F-实际授权和工资原行', { contentType: 'application/json', path: evidence });
    } finally {
      await Promise.all([zoom?.close(), clerkContext?.close(), readerContext.close()]);
    }
  });
}

for (const zoomed of [false, true]) {
  test('327 计薪归属失答查回 ' + (zoomed ? '原生 200%' : '1440×900'), async ({ page: initial }) => {
    test.setTimeout(420000);
    requireTemporaryProfile();
    const zoom = zoomed ? await nativeZoomBrowser(true) : undefined;
    const page = zoom?.page || initial;
    page.setDefaultTimeout(25000);
    try {
      await installPayrollReadGates(page);
      await signIn(page);
      const name = '何秋 ' + randomUUID().slice(0, 8);
      const { assignment, employerId, side } = await twoPosts(page, { name });
      const groupName = '按月计薪' + randomUUID().slice(0, 5);
      const group = await postAwardFixture(page, 'payroll/groups', {
        code: 'R' + randomUUID().slice(0, 6), name: groupName, from: '2026-11-01',
        employerId, basis: 'CALENDAR', payDay: 10,
      });
      const calendarKey = randomUUID();
      expect((await request(page,'POST','/api/v1/payroll/member-calendars',
        { groupId: group.id, month: '2027-04', payDate: '' }, calendarKey)).status).toBe(200);
      const { instanceId, subjectId } = (await request(page, 'GET', '/api/v1/session')).body;
      const db = database();
      const activity = () => db("select string_agg(last_seen_at::text,',' order by created_at) from access.session " +
        "where revoked_at is null and instance_id='" + instanceId + "' and principal_id='" + subjectId + "'");
      if (zoom) { await calibrateDesktopWindow(page); await zoom.setZoom(2); }
      else await page.setViewportSize({ width: 1440, height: 900 });
      await deskRow(page, name, assignment);
      await page.getByRole('link', {name:'计薪归属',exact:true}).press('Enter');
      const button = (label: string) => page.getByRole('button', {name:label,exact:true});
      const form = page.locator('#basis');
      const url = page.url();
      const apiPath = '/api/v1/payroll/assignments/' + assignment + '/membership';
      const setupPath = '/api/v1/payroll/setup';
      const receipts = setupPath + '-receipts/';
      const setup = () => page.waitForResponse(r => new URL(r.url()).pathname === setupPath);
      let writes = 0, lookups = 0, reads = 0;
      page.on('request', r => {
        const path = new URL(r.url()).pathname;
        if (path === apiPath && r.method() === 'POST') writes++;
        if (path.startsWith(receipts)) lookups++;
        if (path === setupPath) reads++;
      });
      async function edit(basis: string, newRecord: boolean, day = '2027-04-01') {
        await button(newRecord ? '登记归组' : '更正').press('Enter');
        if (newRecord) {
          await page.locator('#from').fill(day);
          await choose(page, '薪资组', groupName);
        }
        await form.fill(basis);
      }
      await edit('主岗归组原件', true);
      // Simulate storage refusal before any command leaves the browser.
      await page.evaluate(() => {
        const original = Storage.prototype.setItem;
        Storage.prototype.setItem = function(k, v) {
          if (k.includes('membership/')) {
            Storage.prototype.setItem = original;
            throw new DOMException('storage unavailable');
          }
          return original.call(this, k, v);
        };
      });
      await button('保存').press('Enter');
      await expect(page.getByText('未提交。无法保存归组申请号，请检查浏览器存储。')).toBeVisible();
      expect(writes).toBe(0);
      // Scope the injected failure to the intended action. A late response
      // on a different path can also read the session generation.
      const denyGuard = async (label: string) => {
        const target = button(label);
        await target.evaluate(node => {
          const event = node.getAttribute('type') === 'submit' ? 'submit' : 'click';
          const owner = event === 'submit' ? (node as HTMLButtonElement).form! : node;
          owner.addEventListener(event, () => {
            const get = Storage.prototype.getItem;
            Storage.prototype.getItem = function(key) {
              if (key !== 'chnhcm-session-generation') return get.call(this,key);
              Storage.prototype.getItem = get;
              node.setAttribute('data-guard-blocked', 'true');
              throw new DOMException('storage unavailable');
            };
            setTimeout(() => { Storage.prototype.getItem = get; }, 0);
          }, { capture: true, once: true });
        });
        await target.press('Enter');
        await expect(target).toHaveAttribute('data-guard-blocked', 'true');
      };
      const savedNumbers = () => page.evaluate(post => Object.keys(localStorage)
        .filter(name=>name.includes('membership/'+post)),assignment);
      const beforeGuard = await savedNumbers();
      await denyGuard('保存');
      await expect(page.getByText('未提交。请检查浏览器存储。',{exact:true})).toBeVisible();
      expect(writes).toBe(0);
      expect(await savedNumbers()).toEqual(beforeGuard);
      const pending: string[] = [];
      let revision = '';
      async function lose(commit: boolean) {
        const size = pending.length;
        await page.route('**' + apiPath, async route => {
          const key = route.request().headers()['idempotency-key'];
          expect(key).toBeTruthy();
          pending.push(key);
          expect(await page.evaluate(([k, post]) => Object.keys(localStorage).some(name =>
            name.includes('membership/' + post) && name.endsWith('/' + k) && localStorage.getItem(name) === 'pending'),
          [key, assignment])).toBe(true);
          if (commit) {
            const res = await route.fetch();
            expect(res.status()).toBe(200);
            revision = (await res.json()).revision;
          }
          await route.abort('failed');
        }, {times: 1});
        await button('保存').press('Enter');
        await expect.poll(() => pending.length).toBe(size + 1);
        await expect(page.getByText('归组办理结果待确认。').first()).toBeVisible({timeout:30000});
        await expect(button('查回 ' + pending.at(-1))).toBeEnabled();
        await expect(form).toHaveCount(0);
      }
      await lose(false);
      const lookup = async (number: string, status: number) => {
        const prev = [lookups, reads, writes];
        const before = activity();
        expect(before.length).toBeGreaterThan(0);
        const [response] = await Promise.all([
          page.waitForResponse(r=>new URL(r.url()).pathname === receipts+number),
          button('查回 '+number).press('Enter'),
        ]);
        expect(response.status()).toBe(status);
        if (status === 200) await expect(button('查看原归组记录')).toBeVisible();
        else await expect(page.getByText(/当前查不到本任职的归组回执/)).toBeVisible();
        expect([lookups, reads, writes]).toEqual([prev[0]+1, prev[1], prev[2]]);
        expect(activity() === before).toBe(true);
      };
      await lookup(pending[0],404);
      await Promise.all([setup(),button('重新打开计薪归属').press('Enter')]);
      await edit('重新核对后登记主岗',true);
      await lose(true);
      expect(new Set(pending).size).toBe(2);
      expect(writes).toBe(2);
      const totals=[lookups,reads,writes];
      await page.reload();
      for (const k of pending) await expect(button('查回 '+k)).toBeEnabled();
      expect([lookups,reads,writes]).toEqual(totals);
      await withPolicy(page,async(where,mutate)=>{
        mutate('DELETE FROM access.subject_grant WHERE '+where+" AND action='payroll.assign'");
        await lookup(pending[1],404);
        await expect(button('查回 '+pending[1])).toBeEnabled();
      },'payroll.assign');
      await Promise.all([setup(),button('重新打开计薪归属').press('Enter')]);
      await button('更正').press('Enter');
      await expect(button('保存')).toBeDisabled();
      const prior = await form.inputValue();
      await form.fill('');
      await expect(button('保存')).toBeDisabled();
      await page.locator('#percent').fill('100.00');
      await expect(button('保存')).toBeDisabled();
      await form.fill('临时输入');
      await form.fill(prior);
      await expect(button('保存')).toBeDisabled();
      await page.locator('#percent').fill('100');
      await form.fill('后继原件');
      const [saved] = await Promise.all([
        page.waitForResponse(r=>r.request().method()==='POST' && new URL(r.url()).pathname === apiPath),
        button('保存').press('Enter'),
      ]);
      expect(saved.status()).toBe(200);
      expect(saved.request().postDataJSON().expectedVersion).toBe(revision);
      const latest = (await saved.json()).revision;
      expect(latest).not.toBe(revision);
      const link = page.getByRole('link', {name:'计薪归属',exact:true});
      await expect(link).toBeFocused({timeout:30000});
      await link.press('Enter');
      await lookup(pending[1],200);
      await expect(page.getByText(revision,{exact:true})).toBeVisible();
      await expect(button('查回 '+pending[0])).toBeEnabled();
      let start=reads;
      await Promise.all([setup(),button('查看原归组记录').press('Enter')]);
      await expect(page.getByText('重新核对后登记主岗',{exact:true})).toBeVisible();
      await expect(page.getByText('后继原件',{exact:true})).toHaveCount(0);
      expect(reads).toBe(start+1);
      const previousLookups=lookups;
      start=reads;
      await page.evaluate(()=>{window.dispatchEvent(new Event('blur'));window.dispatchEvent(new Event('focus'));});
      await expect(page.getByText('重新核对后登记主岗',{exact:true})).toHaveCount(0);
      await expect(button('查回归组回执')).toBeEnabled();
      expect([lookups,reads,writes]).toEqual([previousLookups,start,3]);
      // Hold a genuine Go response across a return from browser history.
      const numberField = page.getByRole('textbox', {name:/归组申请号/});
      const manual = async (id: string) => {
        await numberField.fill(id);
        await button('查回归组回执').press('Enter');
      };
      const held = await holdPayrollReply(page, {path: receipts + pending[1],method:'GET'});
      await manual(pending[1]);
      await held.reachedGo();
      await page.evaluate(()=>window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true})));
      await held.returnToPage();
      await held.returned();
      await expect(button('查看原归组记录')).toHaveCount(0);
      // Failure to establish a session guard keeps the locator and allows another read.
      const beforeRead = lookups;
      await denyGuard('查回 '+pending[0]);
      await expect(page.getByText(/当前查不到本任职的归组回执/)).toBeVisible();
      await expect(button('查回 '+pending[0])).toBeEnabled();
      expect(lookups).toBe(beforeRead);
      await manual(pending[1]);
      await expect(button('查看原归组记录')).toBeEnabled();
      const detail = await holdPayrollReply(page, {path:setupPath, method:'GET', query:{assignmentId:assignment}});
      await button('查看原归组记录').press('Enter');
      await detail.reachedGo();
      const second = new URL(url);
      second.searchParams.set('assignment',side);
      await page.evaluate(path => {
        history.pushState({...history.state, key:'other-post',usr:null},'',path);
        window.dispatchEvent(new PopStateEvent('popstate',{state:history.state}));
      },second.href);
      await expect(button('登记归组')).toBeEnabled();
      await detail.returnToPage();
      await detail.returned();
      await expect(page.getByText('重新核对后登记主岗',{exact:true})).toHaveCount(0);
      await expect(button('查回 '+pending[0])).toHaveCount(0);
      // Direct visit. No return context and no outstanding locators.
      await page.goto(second.href);
      await edit('兼岗初次归组',true,'2027-04-21');
      const sidePath = '/api/v1/payroll/assignments/' + side + '/membership';
      const [direct] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === sidePath && r.request().method()==='POST'),
        button('保存').press('Enter'),
      ]);
      expect(direct.status(),(await direct.json()).message).toBe(200);
      const sideKey = direct.request().headers()['idempotency-key'];
      const originalSide = (await direct.json()).revision;
      await expect(page.getByText('已保存计薪归属',{exact:true})).toBeVisible();
      await expect(page.getByText(groupName+' · 100% · 沿用薪资组默认',{exact:true})).toBeVisible();
      await expect(page.getByText(originalSide,{exact:true})).toBeVisible();
      await page.reload();
      await button('按申请号查回归组').press('Enter');
      for (const other of [calendarKey,pending[1]]) {
        await manual(other);
        await expect(page.getByText(/当前查不到本任职的归组回执/)).toBeVisible();
        await expect(button('查看原归组记录')).toHaveCount(0);
      }
      const unchanged=reads;
      await manual(sideKey);
      await expect(button('查看原归组记录')).toBeEnabled();
      await expect(page.getByText(originalSide,{exact:true})).toBeVisible();
      expect(reads).toBe(unchanged);
      await page.goto(url);
      await expect(button('查回 '+pending[0])).toBeVisible();
      await manual(sideKey);
      await expect(page.getByText(/当前查不到本任职的归组回执/)).toBeVisible();
      await expect(button('查回 '+pending[0])).toBeVisible();
      const late = await holdPayrollReply(page,{path:receipts+pending[1],method:'GET'});
      await manual(pending[1]);
      await late.reachedGo();
      await page.evaluate(()=>window.dispatchEvent(new Event('blur')));
      // A different browser operation narrows the assignment right to
      // the secondary post. The original read reached Go before the change.
      expect(side).toMatch(/^[a-f0-9-]{36}$/);
      await withPolicy(page,async(where,mutate)=>{
        try {
          mutate("UPDATE access.subject_grant SET scope_kind='payroll_member',scope_id='"+side+"' WHERE "+where);
          await late.returnToPage();
          await late.returned();
          await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
          await expect(button('查看原归组记录')).toHaveCount(0);
          const [denied] = await Promise.all([
            page.waitForResponse(r=>new URL(r.url()).pathname === receipts+pending[1]), manual(pending[1]),
          ]);
          expect(denied.status()).toBe(404);
          await expect(page.getByText(/当前查不到本任职的归组回执/)).toBeVisible();
          await expect(button('查回 '+pending[0])).toBeVisible();
          await page.goto(second.href);
          await button('按申请号查回归组').press('Enter');
          await manual(sideKey);
          await expect(page.getByText(originalSide,{exact:true})).toBeVisible();
        } finally {
          mutate('DELETE FROM access.subject_grant WHERE '+where);
        }
      },'payroll.assign');
      console.log('归组失答、原号、后继、提交尝试和查号',zoomed,writes,lookups);
      await page.goto(url);
      await button('重新打开计薪归属').press('Enter');
      const priorCount = writes;
      await button('新增归组').press('Enter');
      await page.locator('#from').fill('2027-04-01');
      await form.fill('后继原件');
      await expect(button('保存')).toBeDisabled();
      await form.fill('');
      await expect(button('保存')).toBeDisabled();
      expect(writes).toBe(priorCount);
      // A real request on each tab carries the same head. Release only
      // after both writes have reached the browser boundary, in both orders.
      const peer = await page.context().newPage();
      try {
        let head=latest;
        for (const order of [[0,1],[1,0]]) {
          const tabs=[page,peer], keys=new Set<string>();
          const replies: Array<import('@playwright/test').Route> = [];
          for (const [i,tab] of tabs.entries()) {
            const control=(name:string)=>tab.getByRole('button',{name,exact:true});
            await tab.goto(url);
            await control('重新打开计薪归属').press('Enter');
            await control('更正').press('Enter');
            await tab.locator('#basis').fill('同行两窗 '+order[0]+'-'+i);
            await tab.route('**'+apiPath, async route => { replies[i]=route; },{times:1});
            await control('保存').press('Enter');
            await expect.poll(()=>!!replies[i]).toBe(true);
            expect(replies[i].request().postDataJSON().expectedVersion).toBe(head);
            keys.add(replies[i].request().headers()['idempotency-key']);
          }
          expect(keys.size).toBe(2);
          for (const [j,i] of order.entries()) {
            const route=replies[i];
            const r=await route.fetch();
            expect(r.status()).toBe(j ? 409 : 200);
            if (!j) {
              const result=await r.json();
              expect(result.basis).toBe('同行两窗 '+order[0]+'-'+i);
              head=result.revision;
            }
            await route.fulfill({response:r});
          }
          const read=await request(page,'GET',setupPath+'?assignmentId='+assignment);
          expect(read.status).toBe(200);
          expect(read.body.memberships[0].revision).toBe(head);
          console.log('归组旧头竞争、到达顺序及响应',order.join('/'),200,409);
        }
      } finally {
        await peer.close();
      }

    } finally {
      await zoom?.close();
    }
  });
}

for (const zoom of [false, true]) {
  test('整组核算 328 百人应算名单、冻结与取消' + (zoom ? ' 原生 200%' : ' 1440×900'),
    async ({page}) => rosterMenu328(page, zoom));
}
