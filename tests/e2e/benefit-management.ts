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

export async function checkBenefitManagement(admin: Page, zoomed: boolean) {
  await signIn(admin);
  await expect(admin.getByRole('heading', { name: '业务单元', exact: true })).toBeVisible();
  const tag = randomUUID().slice(0, 8);
  const person = await seed(admin, true, entry, { name: '费用办理' + tag, arrival: entry });
  const { assignment } = await postAwardFixture(admin, 'hires', {
    person: person.id,
    employer: person.employerId,
    department: person.departmentId,
    job: person.jobId,
    arrival: entry,
    notice: '合成福利经办任职',
  });
  const { instanceId } = (await request(admin, 'GET', '/api/v1/session')).body;
  const option = '合成福利' + tag;
  // Only the plan option is seeded. Participation and every cost revision
  // must originate in a signed-in operator's ordinary menu.
  const sql = database();
  sql(`INSERT INTO benefits.plan_option(instance_id,id,name,period)
    VALUES ('${instanceId}','${randomUUID()}','${option}',daterange('2027-04-01',NULL,'[)'))`);
  const users = await settlementOperators(admin, { ...person, assignment }, tag, ['personnel'], (_, work) =>
    work(),
  );
  const width = zoomed ? 1280 : 1440;
  const session = await nativeZoomBrowser(true, width);
  try {
    const page = session.page;
    page.setDefaultTimeout(15_000);
    await signIn(page, users.personnel!);
    await calibrateDesktopWindow(page, width);
    await session.setZoom(zoomed ? 2 : 1);
    const subject = (await (await page.request.get('/api/v1/session')).json()).subjectId;
    const command = (operation: string, fields: object) =>
      postAwardFixture(admin, 'access/commands', {
        operation,
        instanceId,
        requestId: randomUUID(),
        ...fields,
      });
    let index = 0;
    async function allow(action: string, readFields: string[] = [], writeFields: string[] = []) {
      const enroll = action.startsWith('enrollment.');
      const name = '费用办理' + tag + '-' + ++index;
      const { target: role } = await command('role.add', {
        version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['benefits.' + action] },
        newScope: {
          kind: 'scope',
          name: name + '范围',
          targetKind: enroll ? 'benefit_enrollment_person' : 'payroll_source_assignment',
          targetId: enroll ? person.id : assignment,
        },
        newFields: { kind: 'fields', name: name + '字段', readFields, writeFields },
      });
      return (await command('grant.issue', { subject, role, configId: role, source: 'duty' })).target;
    }
    const participation = ['enrollmentOption', 'enrollmentPeriod'],
      amounts = ['deductionAmount', 'employerAmount'];
    const enrollmentRead = await allow('enrollment.read', participation);
    await allow('enrollment.create', [], participation);
    await allow('deduction.read', ['deductionAmount']);
    const dual = await allow('deduction.read', amounts);
    await allow('deduction.confirm', [], amounts);
    await allow('deduction.correct', [], ['deductionAmount']);
    await allow('deduction.correct', [], amounts);
    expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio])).toEqual(
      zoomed ? [640, 450, 2] : [1440, 900, 1],
    );
    const button = (name: string) => page.getByRole('button', { name, exact: true });
    const click = async (name: string) => {
      await reach308(page, button(name));
      await button(name).press('Enter');
    };
    const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')));
    const submit = async (action: string, save = '保存') => {
      const [response] = await Promise.all([
        page.waitForResponse(
          (r) => r.request().method() === 'POST' && new URL(r.url()).pathname.endsWith('/actions/' + action),
        ),
        click(save),
      ]);
      const data = await response.json();
      expect(response.status(), data.message).toBe(200);
      await expect(page.getByRole('alert').filter({ hasText: data.revision })).toBeVisible();
      return { data, body: response.request().postDataJSON() };
    };
    await openPersonnel(page);
    if (zoomed) await button('打开导航').click();
    await button('福利参与').click();
    const search = page.getByRole('textbox', { name: '姓名或人员编号' });
    await search.fill(person.name);
    await search.press('Enter');
    await page.getByRole('link', { name: person.name, exact: true }).press('Enter');
    await click('新建参与');
    const start = page.getByRole('textbox', { name: /开始日期/ });
    await expect(start).toHaveValue('1900-01-01');
    await start.fill('2027-04-01');
    await page.getByRole('combobox', { name: /福利选项/ }).click();
    await page.getByRole('option', { name: option, exact: true }).click();
    await submit('enroll');
    await page.getByRole('link', { name: '办理费用' }).press('Enter');
    await page.getByRole('textbox', { name: /业务日期/ }).fill('2027-06-12');
    await page.getByRole('combobox', { name: /任职/ }).click();
    await page.getByRole('option', { name: /任职记录/ }).click();
    const personal = page.getByRole('textbox', { name: /个人金额/ }),
      employer = page.getByRole('textbox', { name: /单位金额/ });
    await click('首次确认');
    await personal.fill('0');
    await personal.press('Tab');
    await expect(employer).toBeFocused();
    await employer.fill('80');
    const first = await submit('confirm_cost');
    await expect(page.getByText('0.00', { exact: true })).toBeVisible();
    await expect(button('撤回确认')).toHaveCount(0);
    await click('更正费用');
    await expect(personal).toHaveValue('0.00');
    await expect(employer).toHaveValue('80.00');
    await personal.fill('120');
    const corrected = await submit('correct_cost');
    expect(corrected.body).not.toHaveProperty('employerAmount');
    expect(corrected.data.id).toBe(first.data.id);
    await click('更正费用');
    await employer.fill('999.99');
    const grantWithdraw = await allow('deduction.withdraw');
    await command('grant.revoke', { subject, id: dual, revision: 1 });
    await refresh();
    await expect(button('撤回确认')).toBeVisible();
    await expect(employer).toHaveCount(0);
    await expect(page.getByText('80.00', { exact: true })).toHaveCount(0);
    await click('撤回确认');
    await expect(button('取消')).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(button('确定撤回确认')).toBeFocused();
    await page.keyboard.press('Shift+Tab');
    await expect(button('取消')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(button('撤回确认')).toBeFocused();
    await click('撤回确认');
    // Drop only the response to a real committed withdrawal. After a focus
    // refresh the revoked action must not preclude an independent lookup.
    let committed: { data: any; body: any } | undefined;
    const lost = /\/cost\/actions\/withdraw_cost\?/;
    await page.route(
      lost,
      async (route) => {
        const response = await route.fetch();
        committed = { data: await response.json(), body: route.request().postDataJSON() };
        await route.abort();
      },
      { times: 1 },
    );
    await click('确定撤回确认');
    await expect(button('查回结果')).toBeVisible();
    if (!committed) throw new Error('未收到撤回响应');
    const withdrawn = committed;
    await command('grant.revoke', { subject, id: grantWithdraw, revision: 1 });
    await refresh();
    await expect(page.getByText('已撤回', { exact: true })).toBeVisible();
    await expect(button('原申请重试')).toHaveCount(0);
    await click('查回结果');
    await expect(page.getByRole('alert').filter({ hasText: withdrawn.data.revision })).toBeVisible();
    expect(Object.keys(withdrawn.body).sort()).toEqual(['costId', 'expected', 'requestId']);
    expect(withdrawn.data).toMatchObject({ id: first.data.id, status: 'withdrawn' });
    await expect(button('再确认')).toHaveCount(0);
    await page.getByRole('link', { name: '费用原件' }).press('Enter');
    await page.getByRole('link', { name: '查看前一版' }).press('Enter');
    await expect(page.getByText(corrected.data.revision, { exact: true })).toBeVisible();
    await expect(page.getByText('120.00', { exact: true })).toBeVisible();
    await expect(page.getByText('80.00', { exact: true })).toHaveCount(0);
    await click('返回');
    await expect(page.getByText(withdrawn.data.revision, { exact: true })).toBeVisible();
    await click('返回');
    await expect(page.getByRole('link', { name: '费用原件' })).toBeFocused();
    await allow('deduction.read', amounts);
    await refresh();
    await click('再确认');
    await expect(personal).toHaveValue('');
    await expect(employer).toHaveValue('');
    await personal.fill('140');
    await employer.fill('0');
    // Hold a real dual-amount success response across a permission refresh.
    // The assignment receipt remains independently readable. Its old form
    // must never return as a retryable request.
    type Captured = { data: any; body: any; drop: () => void };
    let notify!: (value: Captured) => void;
    const confirmed = new Promise<Captured>((resolve) => {
      notify = resolve;
    });
    await page.route(
      /\/cost\/actions\/confirm_cost\?/,
      async (route) => {
        const response = await route.fetch();
        const data = await response.json();
        await new Promise<void>((drop) => notify({ data, body: route.request().postDataJSON(), drop }));
        await route.abort();
      },
      { times: 1 },
    );
    await click('保存');
    const next = await confirmed;
    try {
      await command('grant.revoke', { subject, id: enrollmentRead, revision: 1 });
      const [denied] = await Promise.all([
        page.waitForResponse((r) => new URL(r.url()).pathname.endsWith('/enrollments') && r.status() === 403),
        refresh(),
      ]);
      await denied.finished();
      await expect(employer).toHaveCount(0);
    } finally {
      next.drop();
    }
    await expect(button('查回结果')).toBeVisible();
    await expect(button('原申请重试')).toHaveCount(0);
    await click('查回结果');
    await page.getByRole('link', { name: '查看本次原件' }).press('Enter');
    await expect(page.getByText(next.data.revision, { exact: true })).toBeVisible();
    await expect(page.getByText('0.00', { exact: true })).toBeVisible();
    expect(next.body).toMatchObject({ costId: first.data.id, expected: withdrawn.data.revision });
    expect(next.data.id).toBe(first.data.id);
    await expect(page.getByText('140.00', { exact: true })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    expect(sql("SELECT count(*) FROM benefits.cost_revision WHERE cost_id='" + first.data.id + "'")).toBe('4');
    console.log(
      '321 福利办理',
      first.data.id,
      [first, corrected, withdrawn, next].map((item) => item.data.revision),
    );
  } finally {
    await session.close();
  }
}
