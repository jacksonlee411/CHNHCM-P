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
  // Direct SQL seeds the option. The concurrent editor uses the real action API.
  // All other participation and cost changes start from the operator's menu.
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
    async function allow(
      action: string,
      readFields: string[] = [],
      writeFields: string[] = [],
      target = person.id,
    ) {
      const enroll = action.startsWith('enrollment.');
      const name = '费用办理' + tag + '-' + ++index;
      const { target: role } = await command('role.add', {
        version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['benefits.' + action] },
        newScope: {
          kind: 'scope',
          name: name + '范围',
          targetKind: enroll ? 'benefit_enrollment_person' : 'payroll_source_assignment',
          targetId: enroll ? target : assignment,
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
    const confirmGrant = await allow('deduction.confirm', [], amounts);
    await allow('deduction.correct', [], ['deductionAmount']);
    const writeBoth = await allow('deduction.correct', [], amounts);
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
    // Supply a real second authorized page without granting broad M01 access.
    for (let k = 1; k <= 20; k++) {
      const other = await postAwardFixture(admin, 'persons', {
        submissionId: randomUUID(),
        name: '翻页' + tag + '号' + k,
      });
      await allow('enrollment.read', participation, [], other.id);
    }
    const urls: string[] = [];
    page.on('request', (r) => {
      if (r.url().includes('/benefits')) urls.push(decodeURIComponent(r.url()));
    });
    await openPersonnel(page);
    if (zoomed) await button('打开导航').click();
    await button('福利参与').click();
    const search = page.getByRole('textbox', { name: '姓名或人员编号' });
    await expect(button('下一页')).toBeEnabled();
    await search.fill('草稿' + tag);
    await click('下一页');
    await expect(page.getByText(/第 2 页，共 21 人/)).toBeVisible();
    await expect(search).toHaveValue('草稿' + tag);
    await expect(page.getByText(/输入已修改/)).toBeVisible();
    // Only these two transient failures are simulated. Both retries reach Go.
    await page.route('**/api/v1/benefits/people/queries', (r) => r.abort(), { times: 1 });
    await search.fill(person.name);
    await search.press('Enter');
    await expect(button('重试查询')).toBeVisible();
    await search.fill('未应用' + tag);
    await page.route(/\/benefits\/people\?[^/]*ref=/, (r) => r.abort(), { times: 1 });
    await click('重试查询');
    await expect(page).toHaveURL(/ref=/);
    await click('重试查询');
    const found = page.getByRole('link', { name: person.name, exact: true });
    await expect(found).toBeVisible();
    await expect(search).toHaveValue('未应用' + tag);
    await page.reload();
    await expect(found).toBeVisible();
    await expect(search).toHaveValue(person.name);
    expect([...urls, decodeURIComponent(page.url())].some((u) => u.includes(tag))).toBe(false);
    await found.press('Enter');
    await click('新建参与');
    const start = page.getByRole('textbox', { name: /开始日期/ });
    await expect(start).toHaveValue('1900-01-01');
    await start.fill('2027-04-01');
    await page.getByRole('combobox', { name: /福利选项/ }).click();
    await page.getByRole('option', { name: option, exact: true }).click();
    const until = page.getByRole('textbox', { name: /结束日期/ });
    await until.fill('2027-03-01');
    await click('保存');
    await expect(until).toHaveAttribute('aria-invalid', 'true');
    await until.fill('');
    // A transport interruption before arrival leaves no success. Confirm
    // non-application explicitly and exercise the rejected delayed request.
    let delayed: { body: any; path: string } | undefined;
    await page.route(
      '**/enrollments/actions/enroll',
      (r) => {
        delayed = { body: r.request().postDataJSON(), path: new URL(r.request().url()).pathname };
        return r.abort();
      },
      { times: 1 },
    );
    await click('保存');
    await expect(button('查回结果')).toBeVisible();
    // A malformed resolve response cannot unlock the form or lose the reference.
    for (const invalid of [{ notApplied: false }, {}, null]) {
      await page.route(
        '**/enrollments/receipts/enroll/*/resolve',
        (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(invalid) }),
        { times: 1 },
      );
      await click('查回结果');
      await expect(button('查回结果')).toBeEnabled();
      await expect(button('保存')).toBeDisabled();
    }
    await click('查回结果');
    await expect(page.getByText(/原申请未提交/)).toBeVisible();
    if (!delayed) throw new Error('参与申请未发出');
    const late = await request(page, 'POST', delayed.path, delayed.body);
    expect(late.status).toBe(409);
    expect(late.body.code).toBe('BENEFIT_REQUEST_CLOSED');
    await expect(start).toHaveValue('2027-04-01');
    const enrolled = await submit('enroll');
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
    const refused = async (op: string, status: number) => {
      const [res] = await Promise.all([
        page.waitForResponse(
          (r) => r.url().includes('/actions/' + op + '?') && r.request().method() === 'POST',
        ),
        click('保存'),
      ]);
      const body = await res.json();
      expect(res.status(), body.message).toBe(status);
      return body;
    };
    await command('grant.revoke', { subject, id: confirmGrant, revision: 1 });
    await refresh();
    await expect(personal).toBeDisabled();
    await expect(personal).toHaveValue('0');
    await expect(employer).toHaveValue('80');
    await allow('deduction.confirm', [], amounts);
    await refresh();
    await click('核对后按当前记录办理');
    await employer.fill('80.111');
    expect((await refused('confirm_cost', 422)).field).toBe('employerAmount');
    await expect(employer).toHaveAttribute('aria-invalid', 'true');
    await expect(personal).toHaveValue('0');
    await employer.fill('80');
    const first = await submit('confirm_cost');
    await expect(page.getByText('0.00', { exact: true })).toBeVisible();
    await expect(button('撤回确认')).toHaveCount(0);
    await click('更正费用');
    await expect(personal).toHaveValue('0.00');
    await expect(employer).toHaveValue('80.00');
    await personal.fill('120.777');
    expect((await refused('correct_cost', 422)).field).toBe('personalAmount');
    await expect(personal).toHaveAttribute('aria-invalid', 'true');
    await personal.fill('120');
    const costRoot =
      '/api/v1/benefits/assignments/' + assignment + '/enrollments/' + enrolled.data.id + '/cost/actions/';
    const intervening = await request(page, 'POST', costRoot + 'correct_cost?month=2027-06', {
      ...first.body,
      expected: first.data.revision,
      costId: first.data.id,
      requestId: randomUUID(),
      employerAmount: '0',
    });
    expect(intervening.status).toBe(200);
    expect(intervening.body.employerCents).toBe(0);
    await refused('correct_cost', 409);
    await expect(page.getByText('资料已变化，请重新核对。')).toBeVisible();
    await expect(personal).toHaveValue('120');
    await expect(employer).toHaveValue('80.00');
    await click('核对后按当前记录办理');
    await expect(employer).toHaveValue('0.00');
    await employer.fill('');
    expect((await refused('correct_cost', 422)).field).toBe('employerAmount');
    await expect(employer).toHaveAttribute('aria-invalid', 'true');
    await employer.fill('999.99');
    await command('grant.revoke', { subject, id: writeBoth, revision: 1 });
    await refresh();
    await expect(button('保存')).toBeDisabled();
    await click('放弃单位金额修改，按当前记录核对');
    await expect(personal).toHaveValue('120');
    await expect(employer).toHaveCount(0);
    const corrected = await submit('correct_cost');
    expect(corrected.body).not.toHaveProperty('employerAmount');
    expect(corrected.data.id).toBe(first.data.id);
    expect(corrected.body.expected).toBe(intervening.body.revision);
    await allow('deduction.correct', [], amounts);
    await refresh();
    await click('更正费用');
    await personal.fill('121');
    await employer.fill('999.99');
    const grantWithdraw = await allow('deduction.withdraw');
    await command('grant.revoke', { subject, id: dual, revision: 1 });
    await refresh();
    await expect(personal).toHaveValue('121');
    await expect(employer).toHaveCount(0);
    await expect(page.getByText(/999\.99/)).toHaveCount(0);
    await click('核对后按当前记录办理');
    await expect(personal).toHaveValue('121');
    await personal.fill('120.00');
    await click('取消');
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
    let autoReads = 0;
    const readWithdrawal = /\/cost\/receipts\/withdraw_cost\/[^/]+\?/;
    page.on('request', (r) => {
      if (r.method() === 'GET' && readWithdrawal.test(r.url())) autoReads++;
    });
    // Simulate an unavailable M04 target independently of the lost response.
    await page.route(
      readWithdrawal,
      (r) => r.fulfill({ status: 404, json: { code: 'ASSIGNMENT_UNAVAILABLE', message: '任职不可用' } }),
      { times: 1 },
    );
    await click('确定撤回确认');
    await expect(button('查回结果')).toBeVisible();
    await expect(page.getByText(/当前无法读取申请结果/)).toBeVisible();
    await expect(button('原申请重试')).toHaveCount(0);
    expect(autoReads).toBe(1);
    const pending = await page.evaluate(() =>
      Object.entries(localStorage)
        .filter(([key]) => key.startsWith('benefits/'))
        .map(([, v]) => Object.keys(JSON.parse(v)).sort()),
    );
    expect(pending).toEqual([['assignmentId', 'month', 'operation', 'requestId']]);
    page.once('dialog', (d) => d.accept());
    await page.reload();
    await expect(button('查回结果')).toBeVisible();
    expect(autoReads).toBe(1);
    await expect(button('原申请重试')).toHaveCount(0);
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
    expect(sql("SELECT count(*) FROM benefits.cost_revision WHERE cost_id='" + first.data.id + "'")).toBe(
      '5',
    );
    // Retroactively remove the complete charged month through the real M04 API.
    // Navigate from the normal personnel menu with a freshly authorized role.
    await allow('enrollment.read', participation);
    const assignmentPath = 'assignments/' + assignment;
    const prior = await request(admin, 'GET', '/api/v1/' + assignmentPath + '?businessAt=2027-05-31');
    expect(prior.status).toBe(200);
    await postAwardFixture(admin, assignmentPath + '/leave', {
      date: '2027-05-31',
      meaning: 'last-active',
      notice: '合成追溯退出',
      expectedSourceVersion: prior.body.sourceVersion,
    });
    await openPersonnel(page);
    if (zoomed) await button('打开导航').click();
    await button('福利参与').click();
    await search.fill(person.name);
    await search.press('Enter');
    await found.press('Enter');
    await page.getByRole('link', { name: '办理费用' }).press('Enter');
    await page.getByRole('textbox', { name: /业务日期/ }).fill('2027-06-12');
    await page.getByRole('combobox', { name: /任职/ }).click();
    await page.getByRole('option', { name: /原任职/ }).click();
    await expect(page.getByText('140.00', { exact: true })).toBeVisible();
    await expect(button('更正费用')).toHaveCount(0);
    await expect(button('撤回确认')).toHaveCount(0);
    const rejected = await request(page, 'POST', costRoot + 'withdraw_cost?month=2027-06', {
      requestId: randomUUID(),
      costId: first.data.id,
      expected: next.data.revision,
    });
    expect(rejected.status).toBe(403);
    const counts = () =>
      sql(
        "SELECT count(*) || '/' || count(q.request_id) FROM benefits.cost_revision r LEFT JOIN benefits.command_receipt q ON q.instance_id=r.instance_id AND q.cost_revision=r.revision WHERE r.cost_id='" +
          first.data.id +
          "'",
      );
    expect(counts()).toBe('5/5');
    await allow('deduction.withdraw');
    await refresh();
    await click('撤回确认');
    const retro = await submit('withdraw_cost', '确定撤回确认');
    expect(retro.data).toMatchObject({
      id: first.data.id,
      status: 'withdrawn',
      previous: next.data.revision,
    });
    await expect(page.getByText('已撤回', { exact: true })).toBeVisible();
    await expect(button('再确认')).toHaveCount(0);
    expect(counts()).toBe('6/6');
    console.log('321 追溯撤回', first.data.id, retro.data.revision, retro.body.requestId, counts());
    console.log(
      '321 福利办理',
      first.data.id,
      [first, { data: intervening.body }, corrected, withdrawn, next].map((item) => item.data.revision),
    );
  } finally {
    await session.close();
  }
}
