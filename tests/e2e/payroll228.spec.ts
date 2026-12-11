import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { openPay, postAwardFixture, preparePay, grantPay, entry } from './compensation214-support';
import { deskRow, payrollMenu, readySingleCalendar, seedAward } from './payroll225-support';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';

type Employee = { name: string; assignment: string };
const april = '2027-04-01',
  may = '2027-05-01';

async function colleague(page: Page, setup: Awaited<ReturnType<typeof preparePay>>, name: string) {
  const person = await postAwardFixture(page, 'persons', {
    submissionId: randomUUID(),
    name,
    primaryDocument: { kind: 'passport', number: 'SYN-' + randomUUID().slice(0, 8) },
  });
  const hire = await postAwardFixture(page, 'hires', {
    person: person.id,
    employer: setup.employerId,
    department: setup.departmentId,
    job: setup.jobId,
    arrival: entry,
    notice: '同岗同酬资格样本',
  });
  const root = 'assignments/' + hire.assignment;
  const term = await request(page, 'GET', '/api/v1/' + root + '?businessAt=' + entry);
  await postAwardFixture(page, root + '/grade-records', {
    expectedSourceVersion: term.body.sourceVersion,
    businessDate: entry,
    grade: setup.gradeId,
    notice: '同一职级',
  });
  const session = (await request(page, 'GET', '/api/v1/session')).body;
  grantPay(session.instanceId, session.subjectId, hire.assignment, [
    'read',
    'history',
    'first',
    'adjust',
    'correct',
    'withdraw',
    'use',
  ]);
  return { name, assignment: hire.assignment as string };
}

async function selectOption(page: Page, label: string, name: string) {
  await page.getByRole('combobox', { name: new RegExp('^' + label) }).click();
  await page.getByRole('option', { name, exact: true }).click();
}

async function saveFromForm(page: Page, path: string) {
  const [response] = await Promise.all([
    page.waitForResponse((r) => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith(path)),
    page.getByRole('button', { name: '保存', exact: true }).press('Enter'),
  ]);
  expect(response.status(), await response.text()).toBe(200);
  return response.json();
}

for (const zoomed of [false, true]) {
  test(
    '228 同组逐人项目资格和前期原采用 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: initial }) => {
      test.setTimeout(480000);
      const zoom = zoomed ? await nativeZoomBrowser(true) : undefined,
        page = zoom?.page || initial;
      try {
        await signIn(page);
        page.setDefaultTimeout(17000);
        const suffix = randomUUID().slice(0, 6);
        const alice = await preparePay(page, {
          name: '321 资格甲' + suffix,
          deferRateChange: true,
          minimum: '2000',
          guidance: '8000',
        });
        const bob = await colleague(page, alice, '321 资格乙' + suffix),
          chen = await colleague(page, alice, '321 资格丙' + suffix);
        const group = await readySingleCalendar(page, alice, '2027-04', true);
        await postAwardFixture(page, 'payroll/member-calendars', {
          groupId: group.id,
          month: '2027-05',
          payDate: '',
        });
        for (const employee of [bob, chen]) {
          await postAwardFixture(page, 'payroll/assignments/' + employee.assignment + '/membership', {
            from: entry,
            basis: '聘用通知',
            shares: [{ groupId: group.id, percent: '100' }],
          });
        }
        const planName = '同组固定津贴' + suffix;
        const items = [
          ['交通补助' + suffix, '300'],
          ['值班补助' + suffix, '120'],
        ].map(([name, amount], i) => ({
          id: randomUUID(),
          code: 'E' + i,
          name,
          amount,
          nature: 'ALLOWANCE',
          method: 'FIXED',
          frequency: 'MONTH',
          currency: 'CNY',
          unit: 'PER_MONTH',
          precision: 2,
          entitlement: 'ASSIGNMENT',
        }));
        const plan = await postAwardFixture(page, 'compensation/plans', {
          action: 'CREATE',
          code: 'E' + suffix,
          effectiveDate: entry,
          changes: { name: planName, scope: { mode: 'ENTERPRISE' }, components: items },
        });
        for (const component of [alice.componentId, ...items.map((i) => i.id)]) {
          const basic = component === alice.componentId;
          await postAwardFixture(page, 'payroll/mappings', {
            componentId: component,
            purpose: basic ? 'BASE_PAY' : 'RECURRING_ALLOWANCE',
            item: basic ? 'BASIC' : 'ALLOWANCE',
            from: entry,
            frequency: 'MONTH',
            factor: 1,
            expectedRevision: '',
          });
        }
        if (zoom) {
          await calibrateDesktopWindow(page);
          await zoom.setZoom(2);
        } else await page.setViewportSize({ width: 1440, height: 900 });
        for (const employee of [alice, bob, chen]) {
          await openPay(page, employee);
          await page.getByRole('link', { name: '个人待遇', exact: true }).press('Enter');
          await page.locator('#benefit-day').fill(april);
          if (employee === chen) {
            await expect(page.getByText('尚无个人待遇核给')).toBeVisible();
          } else {
            for (const item of items) {
              await page.getByRole('button', { name: '核给待遇' }).press('Enter');
              await selectOption(page, '计划及待遇', planName + ' · ' + item.name);
              await page.locator('#benefit-amount').fill(item.amount);
              await saveFromForm(page, '/allowances');
              await expect(page.locator('#benefit-from')).toHaveCount(0);
            }
          }
          await seedAward(page, employee.assignment, alice.planId, april, '8000');
        }

        const run = async (employee: Employee, month: string, amount: string, why: string) => {
          await deskRow(page, employee.name, employee.assignment, month);
          const [response, reloaded] = await Promise.all([
            page.waitForResponse(
              (r) => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/trials'),
            ),
            page.waitForResponse(r => {
              const url = new URL(r.url());
              return r.request().method() === 'GET' && /^\/api\/v1\/payroll\/trials\/[a-f\d-]+$/.test(url.pathname) &&
                url.searchParams.get('actions') === 'true';
            }),
            page.getByRole('button', { name: '执行试算', exact: true }).press('Enter'),
          ]);
          expect(response.status(), await response.text()).toBe(200);
          const trial = await response.json();
          expect(reloaded.status()).toBe(200);
          expect(await reloaded.json()).toMatchObject({ id: trial.id, assignmentId: employee.assignment, gross: trial.gross });
          await expect(page.getByRole('heading', { name: '试算结果' })).toBeFocused();
          await expect(page.getByText(amount + ' 元', { exact: true }).first()).toBeVisible();
          await page.getByText('查看试算采用的项目资格', { exact: true }).press('Enter');
          await expect(page.getByText(items[0].name + ' · ' + why, { exact: true })).toBeVisible();
          return { url: page.url(), trial };
        };
        const originalA = await run(alice, '2027-04', '8,420.00', '可计入');
        const originalB = await run(bob, '2027-04', '8,420.00', '可计入');
        await deskRow(page, bob.name, bob.assignment, '2027-05');
        await page.getByRole('link', { name: '计薪归属', exact: true }).press('Enter');
        await page.getByRole('button', { name: '新增归组', exact: true }).press('Enter');
        await page.locator('#from').fill(may);
        await selectOption(page, '实际项目资格组', '常规（除' + items[0].name + '）');
        await expect(page.getByLabel('归组依据')).not.toHaveAttribute('required', '');
        await saveFromForm(page, '/membership');
        const currentA = await run(alice, '2027-05', '8,420.00', '可计入');
        const excluded = await run(bob, '2027-05', '8,120.00', '资格组排除');
        await expect(page.getByText(items[1].name + ' · 可计入', { exact: true })).toBeVisible();
        const selected = page.getByText(items[0].name + ' · 资格组排除', { exact: true }).locator('..');
        const link = selected.getByRole('link', { name: '查看本项分配原件' });
        const source = excluded.trial.eligibility.find((row: { componentId: string }) => row.componentId === items[0].id);
        const [decision] = await Promise.all([
          page.waitForResponse(response => response.request().method() === 'GET' &&
            new URL(response.url()).pathname === '/api/v1/compensation/allowances/' + source.awardId + '/revisions/' + source.revision,
          { timeout: 30_000 }),
          link.press('Enter'),
        ]);
        expect(decision.status()).toBe(200);
        expect(await decision.json()).toMatchObject({
          allowanceId: source.awardId, revision: source.revision, payAssignment: bob.assignment,
        });
        await expect(page.getByRole('heading', { name: '个人待遇原件' })).toBeVisible();
        await page.getByRole('button', { name: '返回工资工作台' }).press('Enter');
        await expect(page).toHaveURL(excluded.url);
        await expect(link).toBeFocused();
        const absent = await run(chen, '2027-05', '8,000.00', '本期本任职无可采用分配');
        // Starting from the April desk must still load the May rule when the
        // intended effective date crosses that independent membership record.
        await deskRow(page, bob.name, bob.assignment, '2027-04');
        await page.getByRole('link', { name: '计薪归属', exact: true }).press('Enter');
        await page.getByRole('button', { name: '新增归组', exact: true }).press('Enter');
        const picker = page.getByRole('combobox', { name: '实际项目资格组' });
        await page.locator('#from').fill(april);
        await expect(picker).toHaveText('沿用薪资组默认');
        await page.locator('#from').fill('2027-06-01');
        await expect(picker).toHaveText('常规（除' + items[0].name + '）');
        const june = await saveFromForm(page, '/membership');
        expect(june.shares[0].eligibility).toBe('EXCEPT:' + items[0].id);
        for (const original of [originalA, originalB]) {
          const [loaded] = await Promise.all([
            page.waitForResponse(response => {
              const url = new URL(response.url());
              return response.request().method() === 'GET' && url.pathname === '/api/v1/payroll/trials/' + original.trial.id &&
                url.searchParams.get('actions') === 'true' && url.searchParams.get('passive') !== 'true';
            }, { timeout: 30_000 }),
            page.goto(original.url),
          ]);
          expect(loaded.status()).toBe(200);
          expect(await loaded.json()).toMatchObject({
            id: original.trial.id, assignmentId: original.trial.assignmentId, periodId: original.trial.periodId,
            gross: '8420.00', eligibility: original.trial.eligibility,
          });
          await expect(page.getByText('8,420.00 元', { exact: true }).first()).toBeVisible();
          const proof = original.trial.eligibility.find(
            (r: { componentId: string }) => r.componentId === items[0].id,
          );
          await page.getByText('查看试算采用的项目资格', { exact: true }).press('Enter');
          await expect(page.getByText(proof.adoptionId, { exact: true }).first()).toBeVisible();
        }
        await postAwardFixture(page, 'compensation/plans/' + plan.objectId, {
          action: 'ADD', recordId: plan.recordId, expectedVersion: plan.sourceVersion, expectedRevision: plan.revision,
          effectiveDate: '2027-06-01', changes: { components: [{ ...items[0], nature: 'BASIC', entitlement: '' }, items[1]] },
        });
        await payrollMenu(page, '工资项目对应');
        const choice = ('E' + suffix).toUpperCase() + ' · E0 · ' + items[0].name + ' · ';
        await selectOption(page, '薪酬组成项', choice + '持续津贴');
        await page.getByText('变更日志', { exact: true }).press('Enter');
        const originalMapping = originalA.trial.eligibility.find((row: { componentId: string }) => row.componentId === items[0].id).mappingRevision;
        await expect(page.locator('details p').filter({ hasText: originalMapping })).toBeVisible();
        await selectOption(page, '薪酬组成项', choice + '基本工资');
        await expect(page.getByText('尚无适用规则', { exact: true })).toBeVisible();
        await page.getByRole('button', { name: '新增生效记录', exact: true }).press('Enter');
        await expect(page.locator('#mapping-from')).toHaveValue('1900-01-01');
        const baseMapping = await saveFromForm(page, '/mappings');
        await expect(page.getByText('已保存', { exact: true })).toBeVisible();
        await page.getByText('变更日志', { exact: true }).press('Enter');
        await expect(page.locator('details p').filter({ hasText: baseMapping.revision })).toBeVisible();
        await expect(page.locator('details p').filter({ hasText: originalMapping })).toHaveCount(0);
        console.log(
          '228 资格原件',
          JSON.stringify({
            zoom: zoomed ? 200 : 100,
            group: group.id,
            april: [originalA.trial.id, originalB.trial.id],
            may: [currentA.trial.id, excluded.trial.id, absent.trial.id],
          }),
        );
      } finally {
        await zoom?.close();
      }
    },
  );
}
