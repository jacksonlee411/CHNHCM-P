import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { captureBenefitFailure, interruptBenefitRead } from './benefit-read-retry';
import { openPersonnel } from './app-navigation';
import { database } from './community-list-support.mjs';
import { entry, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { ensureEmployeePolicy, seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { settlementOperators } from './payroll226-operators';
import { reach308 } from './staffing308-support';

// Inspect only the committed, non-replayable reference from a separate connection.
function pendingBenefit(page: Page, key: string) {
  return page.evaluate(
    (key) =>
      new Promise<
        { requestId: string; operation: string; assignmentId?: string; month?: string } | undefined
      >((resolve, reject) => {
        const request = indexedDB.open('chnhcm-benefits');
        request.onerror = () => reject(request.error);
        request.onsuccess = () => {
          const db = request.result;
          const tx = db.transaction('pending');
          const get = tx.objectStore('pending').get(key);
          tx.oncomplete = () => resolve(get.result);
          tx.onabort = () => reject(tx.error);
          db.close();
        };
      }),
    key,
  );
}

// Let the IDB request succeed, then abort just that transaction before commit.
async function abortSlotChange(page: Page, key: string, action: 'add' | 'delete') {
  await page.evaluate(
    ({ key, action }) => {
      const proto = IDBObjectStore.prototype;
      const intercept = (store: IDBObjectStore, request: IDBRequest, target: unknown) => {
        if (store.transaction.db.name !== 'chnhcm-benefits' || target !== key) return;
        request.addEventListener('success', () => store.transaction.abort());
        proto.add = add;
        proto.delete = remove;
      };
      const add = proto.add,
        remove = proto.delete;
      if (action === 'add')
        proto.add = function (value, k) {
          const result = add.call(this, value, k);
          intercept(this, result, k);
          return result;
        };
      else
        proto.delete = function (k) {
          const result = remove.call(this, k);
          intercept(this, result, k);
          return result;
        };
    },
    { key, action },
  );
}

function holdBenefit(page: Page, key: string) {
  return page.evaluateHandle(
    (name) =>
      new Promise<() => void>((ready) => {
        void navigator.locks.request(name, () => new Promise<void>((release) => ready(release)));
      }),
    key,
  );
}

async function quietTab(primary: Page, key: string) {
  const rival = await primary.context().newPage();
  await rival.addInitScript((key) => {
    window.BroadcastChannel = class extends BroadcastChannel {
      constructor(name: string) {
        super(name);
        if (key === name) this.addEventListener('message', (e) => e.stopImmediatePropagation());
      }
    };
  }, key);
  await rival.goto(primary.url());
  return rival;
}

// Queue two actual first submissions at the same origin lock. Suppress only
// the contender's notification so it must consult the committed transaction.
async function raceBenefit(
  primary: Page,
  key: string,
  operation: 'correct_enrollment' | 'withdraw_cost',
  expected: string,
  send: () => Promise<void>,
) {
  const rival = await quietTab(primary, key);
  const seen: { requestId: string; expected: string }[][] = [[], []];
  const watch = (i: number) => (request: import('@playwright/test').Request) => {
    if (request.method() === 'POST' && new URL(request.url()).pathname.endsWith('/actions/' + operation)) {
      const { requestId, expected } = request.postDataJSON();
      seen[i].push({ requestId, expected });
    }
  };
  const first = watch(0);
  primary.on('request', first);
  rival.on('request', watch(1));
  try {
    const other = (name: string) => rival.getByRole('button', { name, exact: true });
    if (operation === 'correct_enrollment') {
      await other('更正期间').click();
      await rival.getByRole('textbox', { name: /开始日期/ }).fill('2027-04-05');
    } else {
      await other('撤回确认').click();
      await expect(other('确定撤回确认')).toBeVisible();
    }
    const gate = await holdBenefit(primary, key);
    try {
      const queued = () =>
        primary.evaluate(
          async (name) => (await navigator.locks.query()).pending?.filter((l) => l.name === name).length,
          key,
        );
      await send();
      await expect.poll(queued).toBe(1);
      if (operation === 'correct_enrollment') {
        await primary.getByRole('button', { name: '返回', exact: true }).press('Enter');
        await expect(primary.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
        await primary.getByRole('button', { name: '继续编辑' }).click();
        await expect(primary.getByRole('dialog')).toHaveCount(0);
      }
      await other(operation === 'correct_enrollment' ? '保存' : '确定撤回确认').press('Enter');
      await expect.poll(queued).toBe(2);
      expect(await pendingBenefit(primary, key)).toBeUndefined();
      expect(seen).toEqual([[], []]);
    } finally {
      await gate.evaluate((release) => release());
      await gate.dispose();
    }
    await expect(other('查回结果')).toBeEnabled();
    await expect.poll(() => seen[0].length).toBe(1);
    const ref = await pendingBenefit(rival, key);
    expect(ref).toMatchObject({ requestId: seen[0][0].requestId, operation });
    expect(await pendingBenefit(primary, key)).toEqual(ref);
    await expect(rival.getByRole('alert').filter({ hasText: seen[0][0].requestId })).toBeVisible();
    expect(seen).toEqual([[{ requestId: seen[0][0].requestId, expected }], []]);
    console.log('321 双页首发', operation, expected, seen[0][0].requestId, '主1 副0');
  } finally {
    primary.off('request', first);
    await rival.close();
  }
}

// Go accepts exactly one real correction. Replace its reply and the two
// lookups independently, then recover the untouched receipt by the same key.
async function recoverCorrection(
  page: Page,
  key: string,
  action: 'correct_enrollment' | 'correct_cost',
  save: () => Promise<void>,
) {
  const cost = action === 'correct_cost';
  const posting = (url: URL) => url.pathname.endsWith('/actions/' + action);
  const receipts = '/receipts/' + action + '/';
  let data!: { id: string; revision: string; previous: string };
  let sends = 0,
    reads = 0;
  const observe = (req: import('@playwright/test').Request) => {
    if (posting(new URL(req.url()))) sends++;
    if (req.method() === 'GET' && req.url().includes(receipts)) reads++;
  };
  page.on('request', observe);
  try {
    await page.route(
      posting,
      async (route) => {
        const response = await route.fetch();
        expect(response.status()).toBe(200);
        data = await response.json();
        const mismatch = cost ? { revision: data.previous, previous: undefined } : { id: randomUUID() };
        await route.fulfill({ response, json: { ...data, ...mismatch } });
      },
      { times: 1 },
    );
    await page.route(
      (url) => url.pathname.includes(receipts) && !url.pathname.endsWith('/resolve'),
      async (route) => {
        const response = await route.fetch();
        expect(response.status()).toBe(200);
        expect(await response.json()).toMatchObject({ id: data.id, revision: data.revision });
        const mismatch = cost ? { id: randomUUID() } : { optionId: randomUUID() };
        await route.fulfill({ response, json: { ...data, ...mismatch } });
      },
      { times: 1 },
    );
    const [request] = await Promise.all([page.waitForRequest((r) => posting(new URL(r.url()))), save()]);
    const body = request.postDataJSON();
    const resolve = page.getByRole('button', { name: '查回结果', exact: true });
    const stillUnknown = async () => {
      await expect(resolve).toBeEnabled();
      await expect(page.locator('#benefit-receipt')).toHaveCount(0);
      await expect(page.getByRole('button', { name: '保存', exact: true })).toBeDisabled();
      expect(await pendingBenefit(page, key)).toEqual({
        operation: action,
        requestId: body.requestId,
        ...(cost && {
          assignmentId: new URL(request.url()).pathname.split('/assignments/')[1].split('/')[0],
          month: '2027-06',
        }),
      });
      expect([sends, reads]).toEqual([1, 1]);
    };
    await stillUnknown();
    expect(data.previous).toBe(body.expected);
    const path = receipts + body.requestId + '/resolve';
    const match = (url: URL) => url.pathname.endsWith(path);
    await page.route(
      match,
      (route) => route.fulfill({ status: 200, json: { ...data, previous: randomUUID() } }),
      { times: 1 },
    );
    const check = () =>
      Promise.all([page.waitForResponse((r) => match(new URL(r.url()))), resolve.press('Enter')]);
    await check();
    await stillUnknown();
    const [original] = await check();
    expect(original.status()).toBe(200);
    expect(await original.json()).toMatchObject({
      id: data.id,
      revision: data.revision,
      previous: body.expected,
    });
    await expect(page.getByRole('alert').filter({ hasText: data.revision })).toBeVisible();
    await expect.poll(() => pendingBenefit(page, key)).toBeUndefined();
    expect([sends, reads]).toEqual([1, 1]);
    console.log('321 错件保号', action, body.requestId, body.expected, data.revision, '首发1 自动1 显式2');
    return { data, body };
  } finally {
    page.off('request', observe);
  }
}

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
  const sideStart = '2027-05-01';
  await ensureEmployeePolicy(admin, 'secondary', sideStart);
  const main = await request(admin, 'GET', '/api/v1/assignments/' + assignment + '?businessAt=' + sideStart);
  expect(main.status).toBe(200);
  const { assignment: side } = await postAwardFixture(
    admin,
    'assignments/' + assignment + '/additional-assignments',
    {
      expectedSourceVersion: main.body.sourceVersion,
      from: sideStart,
      parallel: false,
      job: person.jobId,
      department: person.departmentId,
      notice: '合成福利兼岗',
    },
  );
  const { instanceId } = (await request(admin, 'GET', '/api/v1/session')).body;
  const option = '合成福利' + tag;
  // Direct SQL seeds the option. The concurrent editor uses the real action API.
  // All other participation and cost changes start from the operator's menu.
  const sql = database();
  sql(`INSERT INTO benefits.plan_option(instance_id,id,name,period)
    VALUES ('${instanceId}','${randomUUID()}','${option}',daterange('2027-04-01',NULL,'[)'))`);
  const users = await settlementOperators(
    admin,
    { ...person, assignment, side },
    tag,
    ['personnel'],
    (_, work) => work(),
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
    const keyFor = (id: string, target = 'participation') =>
      ['benefits', instanceId, subject, id, target].join('/');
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
      target?: string,
    ) {
      const enroll = action.startsWith('enrollment.');
      const name = '费用办理' + tag + '-' + ++index;
      const { target: role } = await command('role.add', {
        version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['benefits.' + action] },
        newScope: {
          kind: 'scope',
          name: name + '范围',
          targetKind: enroll ? 'benefit_enrollment_person' : 'payroll_source_assignment',
          targetId: target ?? (enroll ? person.id : assignment),
        },
        newFields: { kind: 'fields', name: name + '字段', readFields, writeFields },
      });
      return (await command('grant.issue', { subject, role, configId: role, source: 'duty' })).target;
    }
    const participation = ['enrollmentOption', 'enrollmentPeriod'],
      amounts = ['deductionAmount', 'employerAmount'];
    const enrollmentRead = await allow('enrollment.read', participation);
    await allow('enrollment.create', [], participation);
    let personalRead = await allow('deduction.read', ['deductionAmount']);
    let dual = await allow('deduction.read', amounts);
    let confirmGrant = await allow('deduction.confirm', [], amounts);
    await allow('deduction.correct', [], ['deductionAmount']);
    const writeBoth = await allow('deduction.correct', [], amounts);
    await allow('deduction.read', amounts, [], side);
    await allow('deduction.confirm', [], amounts, side);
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
    const others: { id: string; name: string; grant: string }[] = [];
    for (let k = 1; k <= 20; k++) {
      const name = '翻页' + tag + '号' + k;
      const other = await postAwardFixture(admin, 'persons', {
        submissionId: randomUUID(),
        name,
      });
      const grant = await allow('enrollment.read', participation, [], other.id);
      others.push({ id: other.id, name, grant });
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
    await search.fill(tag);
    await search.press('Enter');
    await expect(page).toHaveURL(/ref=/);
    const appliedRef = new URL(page.url()).searchParams.get('ref');
    await expect(page.getByText(/第 1 页，共 21 人/)).toBeVisible();
    await search.fill('草稿' + tag);
    await click('下一页');
    await expect(page.getByText(/第 2 页，共 21 人/)).toBeVisible();
    await expect(search).toHaveValue('草稿' + tag);
    await expect(page.getByText(/输入已修改/)).toBeVisible();
    await command('grant.revoke', { subject, id: others[19].grant, revision: 1 });
    await refresh();
    await expect(page.getByText(/第 1 页，共 20 人/)).toBeVisible();
    expect(new URL(page.url()).searchParams.get('ref')).toBe(appliedRef);
    await expect(search).toHaveValue('草稿' + tag);
    await expect(button('下一页')).toBeDisabled();
    await expect(page.getByRole('link', { name: others[19].name, exact: true })).toHaveCount(0);
    console.log('321 授权末页', appliedRef, '21→20 2→1');

    const start = page.getByRole('textbox', { name: /开始日期/ });
    const until = page.getByRole('textbox', { name: /结束日期/ });
    async function checkParticipationHistory() {
      // No post or costs. A different tab can change this person's participation.
      const other = others[0];
      await allow('enrollment.create', [], participation, other.id);
      await allow('enrollment.correct', [], ['enrollmentPeriod'], other.id);
      const deletionGrant = await allow('enrollment.delete', [], [], other.id);
      const otherLink = page.getByRole('link', { name: other.name, exact: true });
      // A previous build left an interrupted request before reaching Go.
      const key = keyFor(other.id);
      const legacy = { requestId: randomUUID(), operation: 'correct_enrollment' };
      await page.evaluate(({ key, legacy }) => localStorage.setItem(key, JSON.stringify(legacy)), {
        key,
        legacy,
      });
      await otherLink.press('Enter');
      await expect(button('查回结果')).toBeEnabled();
      await expect(button('新建参与')).toBeDisabled();
      expect(await pendingBenefit(page, key)).toEqual(legacy);
      expect(await page.evaluate((key) => localStorage.getItem(key), key)).toBeNull();
      // No draft survived the upgrade. A creation cannot answer a correction.
      await page.route(
        '**/receipts/correct_enrollment/' + legacy.requestId + '/resolve',
        (route) =>
          route.fulfill({
            status: 200,
            json: {
              personId: other.id,
              id: randomUUID(),
              revision: randomUUID(),
              deleted: false,
              optionId: randomUUID(),
            },
          }),
        { times: 1 },
      );
      await click('查回结果');
      await expect(page.getByText(/暂时无法确认保存结果/)).toBeVisible();
      await expect(button('新建参与')).toBeDisabled();
      expect(await pendingBenefit(page, key)).toEqual(legacy);
      const finishing = await holdBenefit(page, key);
      try {
        await click('查回结果');
        await expect(page.getByText(/原申请未提交/)).toBeVisible();
        await refresh();
        expect(await pendingBenefit(page, key)).toEqual(legacy);
      } finally {
        await finishing.evaluate((release) => release());
        await finishing.dispose();
      }
      await expect(button('新建参与')).toBeEnabled();
      await expect(button('查回结果')).toHaveCount(0);
      expect(await pendingBenefit(page, key)).toBeUndefined();
      console.log('321 旧引用', legacy.requestId);
      await click('新建参与');
      const temporary = { status: 503, json: { code: 'TEMPORARY', message: '临时读取失败' } };
      const listing = '/api/v1/benefits/people/' + other.id + '/enrollments';
      const retryOptions = await interruptBenefitRead(page, listing + '/options?from=2027-04-01', '临时读取失败');
      await start.fill('2027-04-01');
      await retryOptions(button('重试选项'));
      await page.getByRole('combobox', { name: /福利选项/ }).click();
      await page.getByRole('option', { name: option, exact: true }).click();
      const sent = () => urls.filter((url) => url.endsWith('/enrollments/actions/enroll')).length;
      await abortSlotChange(page, key, 'add');
      await click('保存');
      await expect(page.getByText(/无法更新待确认申请/)).toBeVisible();
      expect(sent()).toBe(0);
      expect(await pendingBenefit(page, key)).toBeUndefined();
      await expect(start).toHaveValue('2027-04-01');
      await abortSlotChange(page, key, 'delete');
      let resumeCommit!: () => void;
      const heldCommit = new Promise<void>((resolve) => {
        resumeCommit = resolve;
      });
      await page.route(
        '**/enrollments/actions/enroll',
        async (route) => {
          const response = await route.fetch();
          await heldCommit;
          await route.fulfill({ response });
        },
        { times: 1 },
      );
      const creating = submit('enroll');
      let publishing: Awaited<ReturnType<typeof holdBenefit>> | undefined;
      try {
        await expect(page.getByRole('status').filter({ hasText: '正在保存…' })).toBeVisible();
        publishing = await holdBenefit(page, key);
        await click('返回');
        await expect(page.getByRole('dialog', { name: '保存结果尚未确认' })).toBeVisible();
      } finally {
        resumeCommit();
      }
      const created = await creating;
      try {
        expect((await pendingBenefit(page, key))?.requestId).toBe(created.body.requestId);
      } finally {
        await publishing.evaluate((release) => release());
        await publishing.dispose();
      }
      await expect(page.getByRole('dialog')).toHaveCount(0);
      await expect(page.getByRole('alert').filter({ hasText: created.data.revision })).toBeFocused();
      await expect(page.getByText(/本地引用清理失败/)).toBeVisible();
      await expect(button('新建参与')).toBeDisabled();
      await expect(button('原申请重试')).toHaveCount(0);
      await expect(button('查回结果')).toHaveCount(0);
      expect(await pendingBenefit(page, key)).toEqual({
        requestId: created.body.requestId,
        operation: 'enroll',
      });
      await click('重试清理');
      await expect(button('新建参与')).toBeEnabled();
      await expect(page.getByRole('alert').filter({ hasText: created.data.revision })).toBeVisible();
      expect(sent()).toBe(1);
      expect(await pendingBenefit(page, key)).toBeUndefined();
      console.log('321 事务中止', created.body.requestId, '登记0 清理后仍1');
      const enrollmentCount = () =>
        sql(
          "SELECT count(*) || '/' || count(q.request_id) FROM benefits.enrollment_revision r " +
            'LEFT JOIN benefits.command_receipt q ON (q.instance_id,q.enrollment_revision)=(r.instance_id,r.revision) ' +
            "WHERE r.enrollment_id='" +
            created.data.id +
            "'",
        );
      expect(enrollmentCount()).toBe('1/1');
      const deleteItem = page.getByRole('menuitem', { name: '删除记录' });
      await click('更多');
      await expect(deleteItem).toBeVisible();
      await command('grant.revoke', { subject, id: deletionGrant, revision: 1 });
      const [changedList] = await Promise.all([
        page.waitForResponse((r) => new URL(r.url()).pathname === listing),
        refresh(),
      ]);
      expect((await changedList.json()).records[0].canDelete).toBeFalsy();
      await expect(button('更正期间')).toBeVisible();
      await expect(deleteItem).toHaveCount(0);
      await expect(button('更多')).toHaveCount(0);
      const deniedDelete = await request(page, 'POST', listing + '/actions/delete_enrollment', {
        requestId: randomUUID(),
        expected: created.data.revision,
        enrollmentId: created.data.id,
        optionId: created.body.optionId,
      });
      expect(deniedDelete.status).toBe(403);
      expect(enrollmentCount()).toBe('1/1');
      await allow('enrollment.delete', [], [], other.id);
      await refresh();
      await click('更多');
      await deleteItem.press('Enter');
      await expect(button('取消')).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(page.getByRole('dialog')).toHaveCount(0);
      expect(enrollmentCount()).toBe('1/1');

      const peer = await page.context().newPage();
      let secondRevision = '';
      try {
        await peer.goto(page.url());
        const editPeriod = peer.getByRole('button', { name: '更正期间' });
        await editPeriod.click();
        await peer.getByRole('textbox', { name: /开始日期/ }).fill('2027-04-02');
        await page.bringToFront();
        await click('更多');
        await deleteItem.press('Enter');
        await expect(button('确定删除记录')).toBeVisible();
        const peerSave = peer.getByRole('button', { name: '保存', exact: true });
        const corrected = await recoverCorrection(peer, key, 'correct_enrollment', () => peerSave.click());
        secondRevision = corrected.data.revision;
        await expect(page.getByText('2027-04-02', { exact: true })).toBeVisible();
        await expect(page.getByRole('dialog')).toHaveCount(0);
        expect(enrollmentCount()).toBe('2/2');

        // The original correction succeeds. Only the response and one lookup are lost.
        await click('新建参与');
        await start.fill('2027-09-03');
        await editPeriod.click();
        await peer.getByRole('textbox', { name: /开始日期/ }).fill('2027-04-03');
        await peer.route(
          '**/actions/correct_enrollment',
          async (route) => {
            const response = await route.fetch();
            expect(response.status()).toBe(200);
            await route.abort();
          },
          { times: 1 },
        );
        let resume!: () => void;
        const held = new Promise<void>((resolve) => (resume = resolve));
        const automatic = peer.waitForRequest((r) => r.url().includes('/receipts/correct_enrollment/'));
        await peer.route(
          '**/receipts/correct_enrollment/*',
          async (r) => {
            await held;
            await r.fulfill(temporary);
          },
          { times: 1 },
        );
        await raceBenefit(peer, key, 'correct_enrollment', secondRevision, () => peerSave.press('Enter'));
        try {
          await automatic;
          await expect(peer.getByRole('status').filter({ hasText: '正在确认保存结果' })).toBeVisible();
          await expect(start).toBeDisabled();
          await click('查回结果');
          await expect(start).toBeEnabled();
        } finally {
          resume();
        }
        await expect(peer.getByRole('button', { name: '取消', exact: true })).toBeEnabled();
        await expect(peer.getByRole('button', { name: '查回结果' })).toHaveCount(0);
        await expect(start).toHaveValue('2027-09-03');
        // Deny just the foreign receipt. The editor's recheck still reaches Go.
        await refresh();
        await page.route(
          '**/receipts/correct_enrollment/*',
          (r) => r.fulfill({ status: 403, json: { code: 'DENIED', message: '原申请不可读' } }),
          { times: 1 },
        );
        await click('查回结果');
        await expect(page.getByRole('alert').filter({ hasText: '原申请不可读' })).toBeVisible();
        await expect(start).toBeEnabled();
        await expect(start).toHaveValue('2027-09-03');
        let finishRead!: () => void;
        const holdRead = new Promise<void>((resolve) => {
          finishRead = resolve;
        });
        await page.route(
          '**/receipts/correct_enrollment/*',
          async (route) => {
            const response = await route.fetch();
            await holdRead;
            await route.fulfill({ response });
          },
          { times: 1 },
        );
        try {
          await click('查回结果');
          await expect(page.getByRole('status').filter({ hasText: '正在查询办理结果' })).toBeVisible();
          await click('返回');
          await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
        } finally {
          finishRead();
        }
        await expect(page.locator('#benefit-receipt')).toHaveCount(1);
        await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
        await button('继续编辑').click();
        await expect(start).toHaveValue('2027-09-03');
        expect(enrollmentCount()).toBe('3/3');
        await click('取消');
        await button('放弃修改').click();
      } finally {
        await peer.close();
      }
      await page.bringToFront();
      await expect(page.getByText('2027-04-03', { exact: true })).toBeVisible();
      await click('更多');
      await deleteItem.press('Enter');
      const removed = await submit('delete_enrollment', '确定删除记录');
      expect(removed.data).toMatchObject({ id: created.data.id, deleted: true });
      expect(enrollmentCount()).toBe('4/4');
      const retryOriginal = await interruptBenefitRead(
        page,
        listing + '/records/' + removed.data.id + '/revisions/' + removed.data.revision,
        '参与原件暂不可用',
      );
      await page.getByRole('link', { name: '查看本次原件' }).press('Enter');
      await expect(page.getByText('参与原件暂不可用')).toBeVisible();
      await expect(page.getByText(removed.data.revision, { exact: true })).toHaveCount(0);
      await expect(page.getByRole('link', { name: '查看前一版' })).toHaveCount(0);
      const original = await retryOriginal(button('重试'));
      expect(await original.json()).toMatchObject({
        personId: other.id,
        id: created.data.id,
        revision: removed.data.revision,
        previous: removed.data.previous,
        deleted: true,
      });
      await expect(page.getByText(removed.data.revision, { exact: true })).toBeVisible();
      await expect(page.getByText('删除记录', { exact: true })).toBeVisible();
      expect(enrollmentCount()).toBe('4/4');
      await click('返回');
      const log = page.getByRole('link', { name: '变更日志' });
      await expect(log).toBeFocused();
      await log.press('Enter');
      for (const revision of [
        removed.data.revision,
        removed.data.previous,
        secondRevision,
        created.data.revision,
      ]) {
        if (revision !== removed.data.revision)
          await page.getByRole('link', { name: '查看前一版' }).press('Enter');
        await expect(page.getByText(revision, { exact: true })).toBeVisible();
      }
      await expect(page.getByRole('link', { name: '查看前一版' })).toHaveCount(0);
      console.log(
        '321 无岗参与',
        created.data.id,
        created.data.revision,
        secondRevision,
        removed.data.previous,
        removed.data.revision,
        enrollmentCount(),
      );
      for (let i = 0; i < 4; i++) await click('返回');
      await expect(log).toBeFocused();
      await click('返回');
      await expect(otherLink).toBeFocused();
    }
    await checkParticipationHistory();
    // Simulate two query failures. Both retries reach Go.
    await page.route('**/api/v1/benefits/people/queries', (r) => r.abort(), { times: 1 });
    await search.fill(person.name);
    await search.press('Enter');
    await expect(button('重试查询')).toBeVisible();
    await search.fill('未应用' + tag);
    // Ignore a refresh of the previous page while the new query is applied.
    let newRef: string | null = null;
    const retryList = await interruptBenefitRead(page, (url) => {
      const ref = url.searchParams.get('ref');
      if (url.pathname !== '/api/v1/benefits/people' || !ref || ref === appliedRef) return false;
      newRef ??= ref;
      return ref === newRef;
    });
    await click('重试查询');
    await expect(page).toHaveURL(
      (url) => !!url.searchParams.get('ref') && url.searchParams.get('ref') !== appliedRef,
    );
    await retryList(button('重试查询'));
    expect(newRef).toBe(new URL(page.url()).searchParams.get('ref'));
    const found = page.getByRole('link', { name: person.name, exact: true });
    await expect(found).toBeVisible();
    await expect(search).toHaveValue('未应用' + tag);
    await page.reload();
    await expect(found).toBeVisible();
    await expect(search).toHaveValue(person.name);
    expect([...urls, decodeURIComponent(page.url())].some((u) => u.includes(tag))).toBe(false);
    await found.press('Enter');
    await click('新建参与');
    await expect(start).toHaveValue('1900-01-01');
    await start.fill('2027-04-01');
    await page.getByRole('combobox', { name: /福利选项/ }).click();
    await page.getByRole('option', { name: option, exact: true }).click();
    await until.fill('2027-03-01');
    await click('保存');
    await expect(until).toHaveAttribute('aria-invalid', 'true');
    await expect(until).toBeFocused();
    await until.fill('');
    // A transport interruption before arrival leaves no success. Confirm
    // non-application explicitly and exercise the rejected delayed request.
    let delayed: { body: any; path: string } | undefined;
    const attempts: string[] = [];
    let reads = 0;
    page.on('request', (r) => {
      if (r.method() === 'GET' && r.url().includes('/enrollments/receipts/enroll/')) reads++;
    });
    await page.route(
      '**/enrollments/actions/enroll',
      (r) => {
        delayed = { body: r.request().postDataJSON(), path: new URL(r.request().url()).pathname };
        attempts.push(delayed.body.requestId);
        return r.abort();
      },
      { times: 2 },
    );
    await click('保存');
    await expect(button('查回结果')).toBeVisible();
    expect(reads).toBe(1);
    await click('原申请重试');
    await expect(button('查回结果')).toBeEnabled();
    expect(attempts).toEqual([attempts[0], attempts[0]]);
    expect(reads).toBe(1);
    await expect(button('保存')).toBeDisabled();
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
    expect(reads).toBe(1);
    console.log('321 同号中断', attempts[0], attempts.length, reads);
    if (!delayed) throw new Error('参与申请未发出');
    const late = await request(page, 'POST', delayed.path, delayed.body);
    expect(late.status).toBe(409);
    expect(late.body.code).toBe('BENEFIT_REQUEST_CLOSED');
    await expect(start).toHaveValue('2027-04-01');
    // The refreshed list can expose the cost link while the local
    // reference is still being retired. Retain the user's next keystroke.
    const entry = page.getByRole('link', { name: '办理费用' });
    const applicationKey = keyFor(person.id);
    let finishingEnrollment: Awaited<ReturnType<typeof holdBenefit>> | undefined;
    await page.route(
      '**/enrollments/actions/enroll',
      async (route) => {
        const response = await route.fetch();
        finishingEnrollment = await holdBenefit(page, applicationKey);
        await route.fulfill({ response });
      },
      { times: 1 },
    );
    const participationPage = page.locator('.object-page');
    let enrolled: Awaited<ReturnType<typeof submit>>;
    try {
      enrolled = await submit('enroll');
      await expect(entry).toHaveAttribute('id', 'costs-' + enrolled.data.id);
      await entry.focus();
      await expect(entry).toBeFocused();
      await expect(participationPage).toHaveAttribute('aria-busy', 'true');
      expect(await pendingBenefit(page, applicationKey)).toMatchObject({ requestId: enrolled.body.requestId });
    } finally {
      if (finishingEnrollment) {
        await finishingEnrollment.evaluate((release) => release());
        await finishingEnrollment.dispose();
      }
    }
    const costKey = keyFor(person.id, enrolled.data.id);
    await expect(participationPage).toHaveAttribute('aria-busy', 'false');
    expect(await pendingBenefit(page, applicationKey)).toBeUndefined();
    await expect(entry).toBeFocused();
    const [enrollmentList] = await Promise.all([
      page.waitForResponse(
        (r) =>
          r.request().method() === 'GET' &&
          new URL(r.url()).pathname === '/api/v1/benefits/people/' + person.id + '/enrollments',
      ),
      page.keyboard.press('Enter'),
    ]);
    expect(enrollmentList.status()).toBe(200);
    await expect(page).toHaveURL(/view=costs/);
    const charges = new URL(page.url()).searchParams;
    expect(charges.get('personId')).toBe(person.id);
    expect(charges.get('enrollmentId')).toBe(enrolled.data.id);
    await expect(page.getByRole('textbox', { name: /业务日期/ })).toBeEditable();
    await page.getByRole('textbox', { name: /业务日期/ }).fill('2027-06-12');
    await page.getByRole('combobox', { name: /任职/ }).click();
    const selectPost = (n: number) =>
      page.getByRole('option', { name: '任职记录 ' + n, exact: true }).click();
    await selectPost(0);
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
    const costRoot =
      '/api/v1/benefits/assignments/' + assignment + '/enrollments/' + enrolled.data.id + '/cost/actions/';
    const snapshot = () =>
      sql(
        "SELECT count(*) || '/' || count(q.request_id) FROM benefits.cost_revision r LEFT JOIN benefits.command_receipt q ON (q.instance_id,q.cost_revision)=(r.instance_id,r.revision) WHERE r.enrollment_id='" +
          enrolled.data.id +
          "'",
      );
    const loseReadDuringOutage = async (confirmed: boolean) => {
      await command('grant.revoke', { subject, id: dual, revision: 1 });
      // Only the auxiliary lookup is simulated. Use the actual cost response.
      const retryPosts = await interruptBenefitRead(
        page,
        '/api/v1/benefits/people/' + person.id + '/enrollments/' + enrolled.data.id + '/posts?day=2027-06-12',
        '任职列表暂不可用',
      );
      const [res] = await Promise.all([
        page.waitForResponse(
          (r) => r.request().method() === 'GET' && r.url().endsWith('/cost?month=2027-06'),
        ),
        refresh(),
      ]);
      expect(res.status()).toBe(200);
      const body = await res.json();
      if (confirmed) {
        expect(body.record.status).toBe('confirmed');
        expect(body.record).not.toHaveProperty('employerCents');
      } else {
        expect(body.canReadEmployer).toBe(false);
      }
      await expect(page.getByText('任职列表暂不可用')).toBeVisible();
      await expect(employer).toHaveCount(0);
      dual = await allow('deduction.read', amounts);
      await retryPosts(button('重试'));
      await expect(button('保存')).toBeDisabled();
      await click('核对后按当前记录办理');
      await expect(employer).toHaveValue(confirmed ? '0.00' : '');
    };
    const verifyBlank = async (
      title: '首次确认' | '再确认',
      personalInput: string,
      unitInput: string,
      prior?: { id: string; revision: string },
    ) => {
      const baseline = prior ? '4/4' : '0/0';
      expect(snapshot()).toBe(baseline);
      const posts = await request(
        page,
        'GET',
        '/api/v1/benefits/people/' + person.id + '/enrollments/' + enrolled.data.id + '/posts?day=2027-06-12',
      );
      expect(posts.status).toBe(200);
      const assignmentSource = posts.body.find(
        (v: { assignmentId: string }) => v.assignmentId === assignment,
      ).assignmentSource;
      const rejected = async () => {
        const result = await request(page, 'POST', costRoot + 'confirm_cost?month=2027-06', {
          requestId: randomUUID(),
          assignmentSource,
          enrollmentRevision: enrolled.data.revision,
          businessAt: '2027-06-12',
          personalAmount: personalInput,
          employerAmount: unitInput,
          ...(prior && { costId: prior.id, expected: prior.revision }),
        });
        expect(result.status).toBe(403);
        expect(snapshot()).toBe(baseline);
      };
      const load = async (status = 200) => {
        const [r] = await Promise.all([
          page.waitForResponse(
            (r) => r.request().method() === 'GET' && r.url().endsWith('/cost?month=2027-06'),
          ),
          refresh(),
        ]);
        expect(r.status()).toBe(status);
        return r.json();
      };
      const rejectedWithAbort = async (reason: string) => {
        await abortSlotChange(page, costKey, 'delete');
        const [read] = await Promise.all([
          page.waitForResponse(
            (r) => r.request().method() === 'GET' && r.url().endsWith('/cost?month=2027-06'),
          ),
          refused('confirm_cost', 403),
        ]);
        expect(read.status()).toBe(200);
        await expect(button('重试清理')).toBeVisible();
        await expect(button('查回结果')).toHaveCount(0);
        await expect(button('保存')).toBeDisabled();
        await expect(personal).toHaveValue(personalInput);
        const held = await pendingBenefit(page, costKey);
        expect(held?.operation).toBe('confirm_cost');
        expect(snapshot()).toBe(baseline);
        await click('重试清理');
        await expect(button('重试清理')).toHaveCount(0);
        await expect(button('保存')).toBeDisabled();
        await expect.poll(() => pendingBenefit(page, costKey)).toBeUndefined();
        console.log('321 拒绝清理中止', title, reason, held?.requestId, baseline);
        return read.json();
      };
      await command('grant.revoke', { subject, id: confirmGrant, revision: 1 });
      expect(await rejectedWithAbort('撤写')).toMatchObject({ canReadEmployer: true, canConfirm: false });
      await expect(personal).toBeDisabled();
      await expect(personal).toHaveValue(personalInput);
      await expect(employer).toHaveValue(unitInput);
      await expect(button('保存')).toBeDisabled();
      await rejected();
      confirmGrant = await allow('deduction.confirm', [], amounts);
      expect(await load()).toMatchObject({ canReadEmployer: true, canConfirm: true });
      await click('核对后按当前记录办理');
      await expect(employer).toHaveValue(unitInput);
      await loseReadDuringOutage(false);
      await expect(personal).toHaveValue(personalInput);
      await employer.fill(unitInput);
      await command('grant.revoke', { subject, id: dual, revision: 1 });
      expect(await rejectedWithAbort('撤单位读')).toMatchObject({
        canReadEmployer: false,
        canConfirm: false,
      });
      await expect(personal).toHaveValue(personalInput);
      await expect(employer).toHaveCount(0);
      await expect(button('保存')).toBeDisabled();
      await rejected();
      dual = await allow('deduction.read', amounts);
      await load();
      await click('核对后按当前记录办理');
      await expect(employer).toHaveValue('');
      await expect(personal).toHaveValue(personalInput);
      await employer.fill(unitInput);
      await command('grant.revoke', { subject, id: dual, revision: 1 });
      await command('grant.revoke', { subject, id: personalRead, revision: 1 });
      await load(403);
      await expect(personal).toHaveCount(0);
      await expect(employer).toHaveCount(0);
      await rejected();
      personalRead = await allow('deduction.read', ['deductionAmount']);
      dual = await allow('deduction.read', amounts);
      await load();
      await expect(button(title)).toBeVisible();
      const choose = async (day: string) => {
        await page.getByRole('textbox', { name: /业务日期/ }).fill(day);
        await page.getByRole('combobox', { name: /任职/ }).click();
        await selectPost(0);
      };
      await choose('2027-05-31');
      await click('首次确认');
      await expect(personal).toHaveValue('');
      await expect(employer).toHaveValue('');
      await expect(button('保存')).toBeDisabled();
      await personal.fill('37');
      await click('取消');
      await expect(page.getByRole('dialog', { name: '尚有未保存修改' })).toBeVisible();
      await button('继续编辑').click();
      await expect(personal).toHaveValue('37');
      await personal.fill('');
      await click('取消');
      await expect(page.getByRole('dialog')).toHaveCount(0);
      await expect(button('首次确认')).toBeVisible();
      await choose('2027-06-12');
      await click(title);
      await expect(personal).toHaveValue('');
      await expect(employer).toHaveValue('');
      await personal.fill(personalInput);
      await employer.fill(unitInput);
      expect(snapshot()).toBe(baseline);
      console.log('321 空表', title, enrolled.data.id, baseline);
    };
    await verifyBlank('首次确认', '0', '80');
    await employer.fill('80.111');
    expect((await refused('confirm_cost', 422)).field).toBe('employerAmount');
    await expect(employer).toHaveAttribute('aria-invalid', 'true');
    await expect(personal).toHaveValue('0');
    await employer.fill('80');
    const first = await submit('confirm_cost');
    await expect(page.getByText('0.00', { exact: true })).toBeVisible();
    await expect(button('撤回确认')).toHaveCount(0);
    await click('更正费用');
    await employer.fill('987.65');
    const postPicker = page.getByRole('combobox', { name: /任职/ });
    await expect(postPicker).toHaveAttribute('aria-disabled', 'true');
    await click('取消');
    await button('放弃修改').click();
    await postPicker.click();
    const [other] = await Promise.all([
      page.waitForResponse(
        (r) => r.url().includes('/assignments/' + side + '/') && r.url().endsWith('/cost?month=2027-06'),
      ),
      selectPost(1),
    ]);
    expect(other.status()).toBe(200);
    const blank = await other.json();
    expect(blank).toMatchObject({ record: null, canReadEmployer: true, canConfirm: true });
    expect(JSON.stringify(blank)).not.toContain(first.data.id);
    await click('首次确认');
    await expect(personal).toHaveValue('');
    await expect(employer).toHaveValue('');
    await personal.fill('13');
    await employer.fill('33');
    expect((await refused('confirm_cost', 409)).code).toBe('BENEFIT_CHANGE');
    await expect(personal).toHaveValue('13');
    await expect(employer).toHaveValue('33');
    expect(snapshot()).toBe('1/1');
    console.log('321 兼岗空表拒办', assignment, side, first.data.id, snapshot());
    await click('取消');
    await button('放弃修改').click();
    await postPicker.click();
    await selectPost(0);
    await click('更正费用');
    await expect(personal).toHaveValue('0.00');
    await expect(employer).toHaveValue('80.00');
    await personal.fill('120.777');
    expect((await refused('correct_cost', 422)).field).toBe('personalAmount');
    await expect(personal).toHaveAttribute('aria-invalid', 'true');
    await expect(personal).toBeFocused();
    await personal.fill('120');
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
    const corrected = await recoverCorrection(page, costKey, 'correct_cost', () => click('保存'));
    expect(corrected.body).not.toHaveProperty('employerAmount');
    expect(corrected.data.id).toBe(first.data.id);
    expect(corrected.body.expected).toBe(intervening.body.revision);
    await allow('deduction.correct', [], amounts);
    await refresh();
    await click('更正费用');
    await personal.fill('121');
    await employer.fill('999.99');
    await loseReadDuringOutage(true);
    await expect(personal).toHaveValue('121');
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
    await raceBenefit(page, costKey, 'withdraw_cost', corrected.data.revision, async () => {
      if (!(await button('确定撤回确认').isVisible())) await click('撤回确认');
      await click('确定撤回确认');
    });
    await expect(button('查回结果')).toBeVisible();
    await expect(page.getByText(/当前无法读取申请结果/)).toBeVisible();
    await expect(button('原申请重试')).toHaveCount(0);
    expect(autoReads).toBe(1);
    const pending = await pendingBenefit(page, costKey);
    expect(pending).toEqual({
      assignmentId: assignment,
      month: '2027-06',
      operation: 'withdraw_cost',
      requestId: committed?.body.requestId,
    });
    expect(await pendingBenefit(page, keyFor(person.id))).toBeUndefined();
    page.once('dialog', (d) => d.accept());
    await page.reload();
    await expect(button('查回结果')).toBeVisible();
    expect(await pendingBenefit(page, costKey)).toEqual(pending);
    expect(autoReads).toBe(1);
    await expect(button('原申请重试')).toHaveCount(0);
    if (!committed) throw new Error('未收到撤回响应');
    const withdrawn = committed;
    await command('grant.revoke', { subject, id: grantWithdraw, revision: 1 });
    await refresh();
    await expect(page.getByText('已撤回', { exact: true })).toBeVisible();
    await expect(button('原申请重试')).toHaveCount(0);
    // Hold a successful explicit lookup across this tab's resolution and
    // next confirmation. No notifications reach the tab with the old reply.
    const lateTab = await quietTab(page, costKey);
    let releaseLookup!: () => void;
    const holdLookup = new Promise<void>((resolve) => {
      releaseLookup = resolve;
    });
    let observed!: (revision: string) => void;
    const priorRevision = new Promise<string>((resolve) => {
      observed = resolve;
    });
    await lateTab.route(
      /\/receipts\/withdraw_cost\/[^/]+\/resolve\?/,
      async (route) => {
        const response = await route.fetch();
        observed((await response.json()).revision);
        await holdLookup;
        await route.fulfill({ response });
      },
      { times: 1 },
    );
    await lateTab.getByRole('button', { name: '查回结果' }).click();
    expect(await priorRevision).toBe(withdrawn.data.revision);
    await page.bringToFront();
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
    dual = await allow('deduction.read', amounts);
    await refresh();
    await click('再确认');
    await expect(personal).toHaveValue('');
    await expect(employer).toHaveValue('');
    await personal.fill('140');
    await employer.fill('0');
    await verifyBlank('再确认', '140', '0', withdrawn.data);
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
      await expect(page.getByRole('status').filter({ hasText: '正在保存' })).toBeVisible();
      releaseLookup();
      await expect(lateTab.getByRole('alert').filter({ hasText: next.body.requestId })).toBeVisible();
      expect(await pendingBenefit(lateTab, costKey)).toEqual({
        operation: 'confirm_cost',
        assignmentId: assignment,
        month: '2027-06',
        requestId: next.body.requestId,
      });
      console.log('321 旧查回保新号', withdrawn.body.requestId, next.body.requestId);
      await lateTab.close();
      await command('grant.revoke', { subject, id: enrollmentRead, revision: 1 });
      const [denied] = await Promise.all([
        page.waitForResponse((r) => new URL(r.url()).pathname.endsWith('/enrollments') && r.status() === 403),
        refresh(),
      ]);
      await denied.finished();
      await expect(employer).toHaveCount(0);
    } finally {
      releaseLookup();
      next.drop();
    }
    await expect(button('查回结果')).toBeVisible();
    await expect(button('原申请重试')).toHaveCount(0);
    // Focus the receipt link while the confirmed request is still being
    // retired. Finishing local cleanup must not take the next keystroke.
    const receiptLink = page.getByRole('link', { name: '查看本次原件' });
    const costPage = page.locator('.object-page');
    const cleanupGate = await holdBenefit(page, costKey);
    try {
      await click('查回结果');
      await receiptLink.focus();
      await expect(receiptLink).toBeFocused();
      await expect(costPage).toHaveAttribute('aria-busy', 'true');
      expect(await pendingBenefit(page, costKey)).toMatchObject({ requestId: next.body.requestId });
    } finally {
      await cleanupGate.evaluate((release) => release());
      await cleanupGate.dispose();
    }
    await expect(costPage).toHaveAttribute('aria-busy', 'false');
    expect(await pendingBenefit(page, costKey)).toBeUndefined();
    await expect(receiptLink).toBeFocused();
    await page.keyboard.press('Enter');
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
    await click('返回');
    await expect(page.getByRole('link', { name: '费用原件' })).toBeFocused();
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
  } catch (error) {
    await captureBenefitFailure(session.page).catch(() => {});
    throw error;
  } finally {
    await session.close();
  }
}
