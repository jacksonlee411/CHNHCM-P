import { bootstrap, loginName } from './access-manager-support';
import { checkReturn, openRow, reachRow } from './catalog-return';
import { openCatalog } from './catalog-support';
import { database } from './community-list-support.mjs';
import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { request } from './dated-object-support';
import { entry, postAwardFixture } from './compensation214-support';
import { deskRow, payrollMenu } from './payroll225-support';
import { bodyScroll, checkLockedMenus, checkRecordReturn, button, day, interruptReturn, month, nativeTab, focusTab, sample, write } from './payroll043-support';
import { payrollCases, select } from './payroll043-cases';
import { movedPayer } from './payroll-payers043';
import { inputPages, visiblePageFocus } from './payroll-paging043';
import { lookupReturn, parallelReceipts } from './payroll-pending043';

async function inputs(page: Page, admin: Page) {
  const x = await sample(admin);
  const elementId = randomUUID();
  x.allowAssignment();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'EXTRA', name: '当月附加', method: 'FIXED', amount: '100', proration: 'NONE', months: [5] }] });
  const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
  await x.grant('payroll.input.read', fields, []);
  const revoke = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await x.grant('payroll.input.correct', [], fields);
  await x.grant('payroll.input.withdraw', [], []);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  expect((await request(page, 'GET', '/api/v1/payroll/access')).body.read).toBeFalsy();
  const start = async () => {
    await button(page, '新建').press('Enter');
    await expect(page.getByLabel('业务日')).toHaveValue('');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', /当月附加/);
    await page.getByLabel('金额（元）').fill('120');
  };
  const before = x.counts('once_input');
  await button(page, '新建').press('Enter');
  await button(page, '取消').press('Enter');
  await expect(button(page, '新建')).toBeFocused();
  expect(x.counts('once_input')).toEqual(before);
  const originals = [];
  const requests = new Set<string>(), entries = new Set<string>();
  const expected = { directive: 'ADD', value: { amount: '120' }, target: { assignmentId: x.term.assignment,
    calendarId: x.calendar.id, periodId: x.calendar.periodId, elementId, businessAt: day } };
  for (let index = 0; index < 2; index++) {
    await start();
    if (!index) {
      await page.getByLabel('金额（元）').fill('abc');
      await write(page, '送交', 'inputs', 422);
      await expect(page.locator('[role=alert]:focus')).toBeVisible();
      await expect(page.getByLabel('业务日')).toHaveValue(day);
      expect(x.counts('once_input')).toEqual(before);
      await page.getByLabel('金额（元）').fill('120');
    }
    const row = await write(page, '送交', 'inputs');
    expect(row.command).toMatchObject(expected);
    expect(row.result).toMatchObject({ ...expected, operator: x.subject });
    expect(row.key).toBeTruthy();
    expect(row.command.entryKey).toBeTruthy();
    requests.add(row.key);
    entries.add(row.command.entryKey);
    const saved = x.counts('once_input');
    expect(saved).toEqual(before.map(n => n + index + 1));
    await expect(page.getByText(row.result.revision, { exact: true })).toBeFocused();
    await expect(page.getByText(row.result.revision, { exact: true })).toBeVisible();
    const replay = await request(page, 'POST', '/api/v1/payroll/inputs', row.command, row.key);
    expect(replay.status).toBe(200);
    const received = { ...expected, id: row.result.id, revision: row.result.revision, operator: x.subject };
    expect(replay.body).toMatchObject(received);
    const receipt = await request(page, 'GET', '/api/v1/payroll/inputs/receipts/submit/' + row.key);
    expect(receipt.status).toBe(200);
    expect(receipt.body).toMatchObject(received);
    expect(x.counts('once_input')).toEqual(saved);
    console.info('043 双表单重送', row.command.entryKey, row.key, row.result.id, row.result.revision,
      replay.status, receipt.status, before.join('/'), saved.join('/'));
    if (index === 0) {
      const changed = await request(page, 'POST', '/api/v1/payroll/inputs', {
        ...row.command, value: { amount: '121' },
      }, row.key);
      expect(changed.status).toBe(409);
      expect(x.counts('once_input')).toEqual(saved);
    }
    originals.push(row.result);
    await button(page, '返回').press('Enter');
  }
  expect(originals[0].id).not.toBe(originals[1].id);
  expect(originals[0].revision).not.toBe(originals[1].revision);
  expect([entries.size, requests.size]).toEqual([2, 2]);
  expect(x.counts('once_input')).toEqual(before.map(n => n + 2));
  await checkRecordReturn(page, 'original-' + originals[0].id, originals[0].revision, '返回');
  await checkRecordReturn(page, 'original-' + originals[1].id, originals[1].revision);
  async function trial() {
    await deskRow(admin, x.name, x.term.assignment, month);
    return (await write(admin, '执行试算', 'trials')).result;
  }
  const first = await trial();
  const additions = first.lines.filter((line: { resultItem: string }) => line.resultItem === 'EXTRA');
  expect(first.gross).toBe('8240.00');
  expect(additions.map((line: { displayAmount: string }) => line.displayAmount)).toEqual(['120.00', '120.00']);
  const numbers = additions.map((line: { originalLine: number }) => line.originalLine);
  expect(new Set(numbers).size).toBe(2);
  for (const id of [x.instanceId, first.id]) expect(id).toMatch(/^[0-9a-f-]{36}$/);
  const used = database()(`select t.position, i.input_id, t.input_revision from payroll.trial_calculation t
    join payroll.once_input_revision i on i.instance_id=t.instance_id and i.revision=t.input_revision
    where t.instance_id='${x.instanceId}' and t.trial_id='${first.id}' order by t.position`)
    .split('\n').map(row => row.split('|'));
  expect(used.map(([n]) => Number(n))).toEqual(numbers);
  expect(used.map(([, id, revision]) => id + '/' + revision).sort()).toEqual(
    originals.map(row => row.id + '/' + row.revision).sort());
  console.info('043 双表单采用', first.id, ...used.map(row => row.join('/')), first.gross);
  await page.locator('#correct-' + originals[0].id).press('Enter');
  await expect(page.getByLabel('金额（元）')).toHaveValue('120');
  await page.getByLabel('金额（元）').fill('130');
  const correction = await write(page, '送交更正', 'revisions');
  expect(correction.result.previousRevision).toBe(originals[0].revision);
  await checkRecordReturn(page, 'previous-input', originals[0].revision, '返回');
  await checkRecordReturn(page, 'previous-input', originals[0].revision);
  await button(page, '返回').press('Enter');
  await button(admin, '返回工资工作台').press('Enter');
  const current = await trial();
  expect(await admin.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
    .toEqual(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]));
  expect(current.gross).toBe('8250.00');
  const desk = admin.url();
  const compare = admin.locator('#compare-' + first.id);
  await compare.focus();
  await expect(compare).toBeInViewport();
  const top = () => bodyScroll(admin);
  const savedScroll = await top();
  const [comparison] = await Promise.all([
    admin.waitForResponse(r => new URL(r.url()).pathname.endsWith('/comparison')),
    compare.press('Enter'),
  ]);
  expect(await comparison.json()).toMatchObject({ previousTrialId: first.id, currentTrialId: current.id, difference: '10.00' });
  await expect(admin.getByRole('heading', { name: '工资差异', exact: true })).toBeVisible();
  await expect(admin.getByText('10.00 元', { exact: true }).first()).toBeVisible();
  const original = admin.getByRole('link', { name: new RegExp('工资原行 ' + current.id) }).last();
  await original.focus();
  await expect(original).toBeInViewport();
  const line = (await original.innerText()).split('/').pop();
  const pairScroll = await top();
  await original.press('Enter');
  await expect(admin.getByRole('heading', { name: '试算结果' })).toBeVisible();
  const destination = admin.locator('#payroll-line-' + current.id + '-' + line);
  await expect(destination).toBeFocused();
  await expect(destination).toBeInViewport();
  await button(admin, '返回').press('Enter');
  await expect(original).toBeFocused();
  await expect.poll(top).toBe(pairScroll);
  await button(admin, '返回').press('Enter');
  await expect(admin).toHaveURL(desk);
  await expect(compare).toBeFocused();
  await expect.poll(top).toBe(savedScroll);
  await page.locator('#withdraw-' + originals[0].id).press('Enter');
  await expect(page.getByText(/130.*元/)).toBeVisible();
  const withdrawn = await write(page, '撤行', 'withdrawals');
  expect(withdrawn.result).toMatchObject({ withdrawn: true, previousRevision: correction.result.revision });
  await button(page, '返回').press('Enter');
  await start();
  const counts = x.counts('once_input');
  await revoke();
  await write(page, '送交', 'inputs', 403);
  expect(x.counts('once_input')).toEqual(counts);
}

async function quantityOnly(page: Page, admin: Page) {
  const x = await sample(admin);
  const elementId = randomUUID();
  x.allowAssignment();
  await x.register({
    definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'DAYS', name: '一次日额', method: 'PER_UNIT', proration: 'NONE', months: [5],
      unit: 'DAY', rate: '30', quantityKind: 'attendance' }],
  });
  const read = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputRate', 'quantity', 'inputUnit'], []);
  const submit = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputRate', 'quantity', 'inputUnit']);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  await select(page, '任职、工资日历与项目', /一次日额/);
  await page.getByLabel('单价').fill('25.50');
  await page.getByLabel('数量').fill('9');
  await select(page, '单位', /^天$/);
  const first = await write(page, '送交', 'inputs');
  expect(first.command.value).toEqual({ rate: '25.50', units: '9', unit: 'DAY' });
  expect(first.result.value).toEqual({ rate: '25.5', units: '9', unit: 'DAY' });
  await expect(page.getByText(day + ' · 附加 · 单价 25.5 · 9 天', { exact: true })).toBeVisible();
  await expect(page.getByText(first.result.revision, { exact: true })).toBeVisible();
  async function verifyTrial(amount: string, gross: string) {
    const result = await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/trials',
      { periodId: x.calendar.periodId });
    expect(result.gross).toBe(gross);
    expect(result.lines.filter((line: { resultItem: string }) => line.resultItem === 'DAYS')
      .map((line: { displayAmount: string }) => line.displayAmount)).toEqual([amount]);
    console.info('043 试算 量价', result.id, amount, gross);
  }
  await verifyTrial('229.50', '8229.50');
  await submit();
  await x.grant('payroll.input.correct', [], ['quantity']);
  await button(page, '返回').press('Enter');
  const [original] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/inputs/' + first.result.id + '/revisions/' + first.result.revision)),
    page.locator('#correct-' + first.result.id).press('Enter'),
  ]);
  expect((await original.json()).value).toEqual(first.result.value);
  await expect(page.getByLabel('数量')).toHaveValue('9');
  await expect(page.getByLabel('单价')).toHaveValue(first.result.value.rate);
  await expect(button(page, '送交更正')).toBeDisabled();
  await page.getByLabel('数量').fill('10');
  await expect(button(page, '送交更正')).toBeEnabled();
  const narrowed: object[] = [];
  const background = await nativeTab(page);
  try {
    await focusTab(background, page);
    await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'quantity'], []);
    await read();
    page.on('request', r => {
      if (new URL(r.url()).pathname.endsWith('/inputs/target-query') && r.postDataJSON()?.draft?.value) {
        narrowed.push(r.postDataJSON().draft.value);
      }
    });
    const [projected] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/revisions/' + first.result.revision)),
      focusTab(page, background),
    ]);
    expect((await projected.json()).value).toEqual({ units: '9' });
    await expect(page.getByLabel('单价')).toHaveCount(0);
    await expect(page.getByText(/25\.5/)).toHaveCount(0);
    await expect(page.getByText(/9 天/)).toHaveCount(0);
    await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
    await expect(page.getByLabel('数量')).toHaveValue('10');
    await expect(button(page, '送交更正')).toBeEnabled();
    expect(narrowed.length).toBeGreaterThan(0);
  } finally { await background.close(); }
  const corrected = await write(page, '送交更正', 'revisions');
  expect(corrected.command.value).toEqual({ units: '10' });
  expect(corrected.result.value).toEqual({ units: '10' });
  await verifyTrial('255.00', '8255.00');
  await page.getByRole('link', { name: '查看上一修订' }).press('Enter');
  await expect(page.getByText(first.result.revision, { exact: true })).toBeVisible();
  await checkRecordReturn(page, 'current-input', corrected.result.revision, '返回');
  await checkRecordReturn(page, 'current-input', corrected.result.revision);
  await page.getByRole('link', { name: '查看当前修订' }).press('Enter');
  await expect(page.getByText(corrected.result.revision, { exact: true })).toBeVisible();
  for (const value of narrowed) expect(value).toEqual({ units: '10' });
  console.info('043 数量保留', first.result.revision, corrected.result.revision, narrowed.length);
}

async function restoredCorrection(page: Page, admin: Page, changeForm = false) {
  const x = await sample(admin);
  x.allowAssignment();
  const elementId = randomUUID();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'RESTORE', name: '还原餐补', method: 'PER_UNIT',
      proration: 'NONE', unit: 'DAY', rate: '30', quantityKind: 'attendance', months: [5] }] });
  const fields = ['inputTarget', 'inputOperation', 'inputAmount', 'inputRate', 'quantity', 'inputUnit'];
  const read = (visible = fields) => x.grant('payroll.input.read', visible, []);
  let revoke = await read();
  await x.grant('payroll.input.submit', [], fields.slice(1));
  const stop = await x.grant('payroll.input.correct', [], fields);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  const endpoint = '/api/v1/payroll/inputs';
  const writes: string[] = [];
  page.on('request', r => {
    const path = new URL(r.url()).pathname;
    if (r.method() === 'POST' && path.startsWith(endpoint) && !path.endsWith('/target-query')) writes.push(path);
  });
  const when = page.getByLabel('业务日'), amount = page.getByLabel('金额（元）');
  const rate = page.getByLabel('单价'), count = page.getByLabel('数量');
  const save = button(page, '送交更正'), cancel = button(page, '取消');
  const choose = () => select(page, '任职、工资日历与项目', /还原餐补/);
  for (const measured of changeForm ? [true, false] : [false, true]) {
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await when.fill(day);
    await choose();
    if (measured) {
      await select(page, '录入方式', '单价和数量');
      await rate.fill('25.5');
      await count.fill('8');
      await select(page, '单位', /^天$/);
    } else await amount.fill('120');
    const { result } = await write(page, '送交', 'inputs');
    const original = measured ? { rate: '25.5', units: '8', unit: 'DAY' } : { amount: '120' };
    expect(result).toMatchObject({ target: { businessAt: day, elementId }, directive: 'ADD', value: original });
    await button(page, '返回').press('Enter');
    const before = x.counts('once_input');
    const opener = page.locator('#correct-' + result.id);
    await opener.press('Enter');
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
    if (changeForm) {
      const form = measured ? '金额' : '单价和数量';
      const edited = measured ? amount : rate;
      await select(page, '录入方式', form);
      await edited.fill('173');
      if (!measured) {
        await count.fill('9');
        await select(page, '单位', /^天$/);
      }
      await expect(save).toBeEnabled();
      const sent: unknown[] = [];
      const capture = (r: import('@playwright/test').Request) => {
        if (new URL(r.url()).pathname === endpoint + '/target-query' && r.postDataJSON().draft)
          sent.push(r.postDataJSON().draft);
      };
      const next = () => page.waitForRequest(r => {
        if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
        const args = r.postDataJSON();
        return !args.draft && args.businessAt === day && args.directive === 'ADD';
      });
      const tab = await nativeTab(page);
      try {
        await focusTab(tab, page);
        if (!measured) await stop();
        const limited = await read(fields.filter(key => key !== (measured ? 'inputAmount' : 'inputRate')));
        await revoke();
        page.on('request', capture);
        const [req] = await Promise.all([next(), focusTab(page, tab)]);
        const answer = await req.response();
        expect(answer?.status()).toBe(200);
        const row = (await answer!.json()).items.find((r: { elementId: string }) => r.elementId === elementId);
        await expect(page.getByText(result.revision, { exact: true })).toBeVisible();
        console.info('043 原位换方式后收窄', result.id, result.revision, elementId, form, row.availableForms, before.join('/'));
        await expect(page.locator('body')).not.toContainText(/单价 173\b|173 元/);
        await expect(page.getByText('原录入方式已不可用，请重新选择。', { exact: true })).toBeVisible();
        expect(req.postDataJSON()).toMatchObject({ inputId: result.id, expectedRevision: result.revision });
        expect(row.availableForms).toEqual([measured ? 'RATE_UNITS' : 'AMOUNT']);
        await expect(page.getByText(day + ' · 附加 · ' + (measured ? '单价 25.5 · 8 天' : '120 元'),
          { exact: true })).toBeVisible();
        await focusTab(tab, page);
        revoke = await read();
        await limited();
        if (!measured) await x.grant('payroll.input.correct', [], fields);
        await focusTab(page, tab);
        await expect(page.getByText(result.revision, { exact: true })).toBeVisible();
        const picker = page.getByRole('combobox', { name: '任职、工资日历与项目' });
        await expect(picker).not.toContainText(elementId);
        await choose();
        if (!measured) await select(page, '录入方式', form);
        await expect(edited).toHaveValue('');
        expect(JSON.stringify(sent)).not.toContain('173');
        expect(writes).toEqual(measured ? [endpoint] : [endpoint, endpoint]);
        expect(x.counts('once_input')).toEqual(before);
        console.info('043 原位重选不复活', result.id, form, before.join('/'));
      } finally {
        page.off('request', capture);
        await tab.close();
      }
      await cancel.press('Enter');
      await button(page, '放弃修改').press('Enter');
      await expect(opener).toBeVisible();
      continue;
    }
    const date = async (businessAt: string) => {
      const [options] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === endpoint + '/target-query' &&
          r.request().postDataJSON().inputId === result.id && !r.request().postDataJSON().draft &&
          r.request().postDataJSON().businessAt === businessAt),
        when.fill(businessAt),
      ]);
      expect(options.status()).toBe(200);
      expect((await options.json()).items).toContainEqual(expect.objectContaining({ elementId, businessAt }));
    };
    // Confirm an actual change is protected before putting the original fields back.
    if (!measured) {
      await date(month + '-02');
      await choose();
    } else await count.fill('9');
    await expect(save).toBeEnabled();
    await cancel.press('Enter');
    await expect(button(page, '放弃修改')).toBeVisible();
    await button(page, '继续编辑').press('Enter');
    if (!measured) {
      await date(day);
      await expect(amount).toHaveCount(0);
    } else {
      await select(page, '录入方式', '金额');
      await expect(amount).toHaveValue('');
      await select(page, '录入方式', '单价和数量');
      await expect(rate).toHaveValue('');
      await expect(count).toHaveValue('');
      await select(page, '单位', /^天$/);
      await count.fill('8');
    }
    const [preview] = await Promise.all([
      page.waitForResponse(r => {
        if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
        const q = r.request().postDataJSON();
        return q.inputId === result.id && q.businessAt === day &&
          (measured ? q.draft?.value?.rate === '25.5' : q.draft?.value?.amount === '120');
      }),
      measured ? rate.fill('25.5') : choose(),
    ]);
    expect(preview.status()).toBe(200);
    expect(preview.request().postDataJSON()).toMatchObject({ expectedRevision: result.revision, draft: { value: original } });
    const option = (await preview.json()).items.find((row: { elementId: string }) => row.elementId === elementId);
    expect(option).toMatchObject({ businessAt: day, elementId });
    expect(option.changedFields ?? []).toEqual([]);
    await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
    await expect(save).toBeDisabled();
    await cancel.press('Enter');
    await expect(opener).toBeFocused();
    await expect(opener).toBeInViewport();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    expect(writes).toEqual(measured ? [endpoint, endpoint] : [endpoint]);
    expect(x.counts('once_input')).toEqual(before);
    console.info('043 更正还原', measured ? '量价' : '金额', result.id, result.revision, before.join('/'));
  }
}

function inputReturn(cancel: boolean) {
  return async (page: Page, admin: Page) => {
    const x = await sample(admin);
    x.allowAssignment();
    await x.register({ definitionId: x.definition.id, action: 'create', from: day,
      elements: [{ id: randomUUID(), code: 'RET', name: '返回补贴', method: 'FIXED', amount: '80', proration: 'NONE' }] });
    const otherMonth = '2027-05';
    await postAwardFixture(admin, 'payroll/member-calendars', { groupId: x.group.id, month: otherMonth, payDate: '' });
    const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
    const revoke = await x.grant('payroll.input.read', fields, []);
    await x.grant('payroll.input.submit', [], fields.slice(1));
    await x.grant('payroll.input.correct', [], fields);
    await signIn(page, x.login);
    await payrollMenu(page, '一次计薪输入');
    await button(page, '新建').press('Enter');
    await select(page, '所属期', otherMonth);
    await page.getByLabel('业务日').fill(otherMonth + '-01');
    await select(page, '任职、工资日历与项目', '返回补贴');
    await page.getByLabel('金额（元）').fill('238');
    const other = await write(page, '送交', 'inputs');
    const otherLink = page.locator('#original-' + other.result.id);
    await button(page, '返回').press('Enter');
    await expect(otherLink).toBeVisible();
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', '返回补贴');
    const amount = page.getByLabel('金额（元）');
    await amount.fill('137');
    const { result } = await write(page, '送交', 'inputs');
    await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    await button(page, '返回').press('Enter');
    const counts = x.counts('once_input');
    const path = '/api/v1/payroll/inputs';
    const period = x.calendar.periodId;
    const query = (url: URL) => url.pathname === path && url.searchParams.get('periodId') === period;
    const filter = page.getByRole('combobox', { name: '所属期' });
    const apply = async () => {
      await select(page, '所属期', month);
      await expect(page).toHaveURL(url => url.searchParams.get('periodId') === period);
      await expect(opener).toBeVisible();
      await expect(otherLink).toHaveCount(0);
    };
    const link = page.locator('#original-' + result.id);
    const opener = cancel ? page.locator('#correct-' + result.id) : link;
    const open = async () => {
      await opener.press('Enter');
      if (cancel) await expect(amount).toHaveValue('137');
      else await expect(page.locator('#payroll-result')).toHaveText(result.revision);
    };
    const back = () => button(page, cancel ? '取消' : '返回').press('Enter');
    if (!cancel) {
      await page.getByText('凭输入单号查当前修订', { exact: true }).press('Enter');
      await page.getByLabel('输入单号').fill(result.id);
      await button(page, '查询').press('Enter');
      await button(page, '新建').press('Enter');
      await expect(page.locator('#input-title')).toBeFocused();
      await expect(page.getByLabel('业务日')).toBeVisible();
      await button(page, '取消').press('Enter');
      await expect(button(page, '新建')).toBeFocused();
      await expect(link).toBeVisible();
      await expect(otherLink).toHaveCount(0);
      await button(page, '返回输入列表').press('Enter');
      await expect(otherLink).toBeVisible();
      expect(x.counts('once_input')).toEqual(counts);
    }
    await apply();
    const applied = page.url();
    const fail = async () => {
      await open();
      const failed = await interruptReturn(page, query, back);
      await expect(page).toHaveURL(applied);
      await expect(filter).toContainText(month);
      await expect(link).toHaveCount(0);
      await expect(page.getByText('暂无输入记录')).toHaveCount(0);
      await expect(button(page, '新建')).not.toBeFocused();
      return failed;
    };
    const first = await fail();
    const restored = await first.recover();
    expect((await restored.json()).items).toContainEqual(expect.objectContaining({ id: result.id, revision: result.revision }));
    await expect(opener).toBeFocused();
    await expect(opener).toBeInViewport();
    if (!cancel) {
      await open();
      const blocked = await interruptReturn(page, u => u.pathname === path + '/access', () => page.goBack(), '重试');
      await expect(link).toHaveCount(0);
      await blocked.recover();
      await expect(page).toHaveURL(applied);
      await expect(link).toBeFocused();
    }
    async function delayed(url: string, trigger: () => Promise<void>, move: boolean, change = false) {
      let resume!: () => void;
      const wait = new Promise<void>(resolve => { resume = resolve; });
      let fetched = false;
      await page.route(url, async route => {
        const reply = await route.fetch();
        expect(reply.status()).toBe(200);
        expect(await reply.json()).toMatchObject({ total: 1, items: [{ id: result.id, revision: result.revision }] });
        fetched = true;
        await wait;
        await route.fulfill({ response: reply });
      }, { times: 1 });
      const late = page.waitForResponse(r => r.url() === url);
      try {
        await trigger();
        await expect.poll(() => fetched).toBe(true);
        await expect(opener).toHaveCount(0);
        await expect(button(page, '新建')).not.toBeFocused();
        if (change) {
          await select(page, '所属期', '全部');
          await expect(page).toHaveURL(url => !url.searchParams.has('periodId'));
          await expect(link).toBeVisible();
          await expect(otherLink).toBeVisible();
        }
        if (move) await button(page, '新建').focus();
      } finally { resume(); }
      expect((await late).status()).toBe(200);
      await expect(opener).toBeVisible();
      await page.evaluate(() => new Promise<void>(done => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
      await expect(move ? button(page, '新建') : opener).toBeFocused();
      expect(new URL(page.url()).searchParams.get('periodId')).toBe(change ? null : period);
      await expect(otherLink).toHaveCount(change ? 1 : 0);
      if (change) await apply();
    }
    if (cancel) {
      await button(page, '新建').press('Enter');
      await button(page, '取消').press('Enter');
      await expect(opener).toBeVisible();
      await expect(button(page, '新建')).toBeFocused();
      for (const move of [false, true]) {
        await open();
        await delayed(first.url, back, move);
        console.info('043 取消后首次读取迟到', result.id, move ? '主动移焦' : '回更正');
      }
    }
    for (const change of [false, true]) {
      const failed = await fail();
      await delayed(failed.url, () => failed.retry.press('Enter'), true, change);
    }
    const missing = await fail();
    await x.grant('payroll.input.read', ['inputAmount'], []);
    await revoke();
    const empty = await missing.recover();
    expect(await empty.json()).toMatchObject({ items: [], total: 0 });
    await expect(page).toHaveURL(applied);
    await expect(page.getByText('暂无输入记录')).toBeVisible();
    await expect(link).toHaveCount(0);
    await expect(page.locator('#input-title')).toBeFocused();
    expect(x.counts('once_input')).toEqual(counts);
    console.info('043 原筛选回程', cancel, period, result.id, result.revision, other.result.id, counts.join('/'));
  };
}

async function inputModes(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: randomUUID(), code: 'FLEX', name: '两种录入', method: 'PER_UNIT', proration: 'NONE',
      unit: 'DAY', rate: '30', quantityKind: 'attendance', months: [5] }] });
  const fields = ['inputTarget', 'inputOperation', 'inputAmount', 'inputRate', 'quantity', 'inputUnit'];
  const revoke = await x.grant('payroll.input.read', fields, []);
  await x.grant('payroll.input.submit', [], fields.slice(1));
  await x.grant('payroll.input.correct', [], fields);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  await select(page, '任职、工资日历与项目', /两种录入/);
  const amount = page.getByLabel('金额（元）');
  await amount.fill('125');
  await select(page, '录入方式', '单价和数量');
  await expect(amount).toHaveCount(0);
  await page.getByLabel('单价').fill('25.50');
  await page.getByLabel('数量').fill('8');
  await select(page, '单位', /^天$/);
  await select(page, '录入方式', '金额');
  await expect(amount).toHaveValue('');
  await expect(page.getByLabel('单价')).toHaveCount(0);
  await amount.fill('129');
  const before = x.counts('once_input');
  let release!: () => void, arrived = false;
  const wait = new Promise<void>(r => { release = r; });
  await page.route('**/api/v1/payroll/inputs', async route => {
    const saved = await route.fetch();
    expect(saved.status()).toBe(200);
    arrived = true;
    await wait;
    await route.fulfill({ response: saved });
  }, { times: 1 });
  const writing = write(page, '送交', 'inputs');
  try {
    await expect.poll(() => arrived, { timeout: 12000 }).toBe(true);
    await checkLockedMenus(page, '#input-command', '计薪指令', '附加');
    await expect(amount).toHaveValue('129');
    await page.goBack();
    await expect(page.getByRole('dialog', { name: '保存结果尚未确认' })).toBeVisible();
    await expect(button(page, '放弃修改')).toHaveCount(0);
    await button(page, '留在此页').press('Enter');
  } finally { release(); }
  const saved = await writing;
  expect(saved.command.value).toEqual({ amount: '129' });
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  await button(page, '返回').press('Enter');
  await button(page, '新建').press('Enter');
  await page.goForward();
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  await page.goBack();
  await expect(button(page, '新建')).toBeVisible();
  const link = page.locator('#original-' + saved.result.id);
  await expect(link).toContainText('129');
  const correction = page.locator('#correct-' + saved.result.id);
  await correction.press('Enter');
  await expect(amount).toHaveValue('129');
  let resumeList!: () => void, refreshed = false;
  const pendingList = new Promise<void>(resolve => { resumeList = resolve; });
  await page.route('**/payroll/inputs?**', async route => {
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    refreshed = true;
    await pendingList;
    await route.fulfill({ response });
  }, { times: 1 });
  try {
    await button(page, '取消').press('Enter');
    await expect.poll(() => refreshed, { timeout: 12000 }).toBe(true);
    await expect(correction).toHaveCount(0);
    await expect(page.locator('#input-title')).not.toBeFocused();
  } finally { resumeList(); }
  await expect(correction).toBeFocused();
  await expect(correction).toBeInViewport();
  expect(x.counts('once_input')).toEqual(before.map(n => n + 1));

  // Keep interception enabled while one-shot handlers complete out of order.
  await page.route('**/payroll/inputs**', route => route.continue());
  async function delayedRead(mode: 'edit' | 'detail', changeRights: () => Promise<void>) {
    let fetched = false, waiting = false, deliver!: () => void, dispatch!: () => void;
    const delayed = new Promise<void>(resolve => { deliver = resolve; });
    const held = new Promise<void>(resolve => { dispatch = resolve; });
    const path = '/inputs/' + saved.result.id + '/revisions/' + saved.result.revision;
    let receivedOld = false;
    page.on('response', r => { if (new URL(r.url()).pathname.endsWith(path)) receivedOld = true; });
    await page.route('**' + path, async route => {
      const original = await route.fetch();
      expect(original.status()).toBe(200);
      expect((await original.json()).value.amount).toBe('129');
      fetched = true;
      await delayed;
      await route.fulfill({ response: original });
    }, { times: 1 });
    await page.route('**/inputs?inputId=' + saved.result.id, async route => {
      waiting = true;
      await held;
      await route.continue();
    }, { times: 1 });
    try {
      await (mode === 'edit' ? page.locator('#correct-' + saved.result.id) : link).press('Enter');
      await expect.poll(() => fetched && waiting, { timeout: 12000 }).toBe(true);
      await changeRights();
      const head = page.waitForResponse(r => new URL(r.url()).searchParams.get('inputId') === saved.result.id);
      dispatch();
      const received = await head;
      if (mode === 'edit') {
        expect(received.status()).toBe(200);
        const current = (await received.json()).items[0];
        expect(current.revision).toBe(saved.result.revision);
        expect(current.value?.amount).toBeUndefined();
      } else {
        expect(received.status()).toBe(403);
        await expect(page.getByRole('alert').first()).toBeVisible();
      }
      await expect(page.getByText(/129 元/)).toHaveCount(0);
      await expect(amount).toHaveCount(0);
      expect(receivedOld).toBe(false);
      console.info('043 暂缓原件', mode, saved.result.revision, '实撤后当前', received.status(), '待放旧包');
      const old = page.waitForResponse(r => new URL(r.url()).pathname.endsWith(path));
      deliver();
      const delivered = await old;
      expect(delivered.status()).toBe(200);
      expect((await delivered.json()).value.amount).toBe('129');
      console.info('043 浏览器实收旧包', mode, saved.result.revision, delivered.status());
    } finally { dispatch(); deliver(); }
    await page.waitForLoadState('networkidle');
    await expect(amount).toHaveCount(0);
    await expect(page.getByText(/129 元/)).toHaveCount(0);
    console.info('043 迟到原件', mode, saved.result.revision, '无旧额');
  }
  const sentAmounts: unknown[] = [];
  page.on('request', r => {
    if (r.method() === 'POST' && new URL(r.url()).pathname.includes('/payroll/inputs')) {
      const body = r.postDataJSON();
      for (const value of [body?.value, body?.draft?.value]) {
        if (value?.amount != null) sentAmounts.push(value.amount);
      }
    }
  });
  let limited!: () => Promise<unknown>;
  await delayedRead('edit', async () => {
    await revoke();
    limited = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation'], []);
  });
  await expect(page.getByText('当前无法继续查看或办理所选输入。')).toBeVisible();
  await expect(link).toBeVisible();
  await expect(link).not.toContainText('129 元');
  const [limitedRead] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/revisions/' + saved.result.revision)),
    link.press('Enter'),
  ]);
  expect((await limitedRead.json()).value?.amount).toBeUndefined();
  await expect(page.getByText(saved.result.revision, { exact: true })).toBeVisible();
  await expect(page.getByText(/129 元/)).toHaveCount(0);
  await button(page, '返回').press('Enter');
  await expect(link).toBeVisible();
  expect(sentAmounts).toEqual([]);
  await limited();
  const restore = await x.grant('payroll.input.read', fields, []);
  await page.reload();
  await expect(link).toContainText('129');
  await delayedRead('detail', async () => { await restore(); });
  await expect(page.getByText(saved.result.revision, { exact: true })).toHaveCount(0);
  await button(page, '返回').press('Enter');
  await expect(link).toHaveCount(0);
  expect(sentAmounts).toEqual([]);
  expect(x.counts('once_input')).toEqual(before.map(n => n + 1));
}

async function duplicateCalendars(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  const id = randomUUID();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id, code: 'SHARED', name: '共用项目', method: 'FIXED', amount: '100', proration: 'NONE' }] });
  const name = '月薪组' + x.code;
  const other = await postAwardFixture(admin, 'payroll/groups', {
    code: 'H' + x.code, name, employerId: x.term.employerId, definitionId: x.definition.id,
    from: entry, basis: 'CALENDAR', payDay: 10,
  });
  const second = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: other.id, month, payDate: '' });
  expect(second.id).not.toBe(x.calendar.id);
  await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/membership', {
    from: day, expectedVersion: x.membership.revision, basis: '同名薪资组',
    shares: [{ groupId: x.group.id, percent: '50' }, { groupId: other.id, percent: '50' }],
  });
  for (const group of [x.group, other]) {
    await x.grant('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], [], undefined, group);
    await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount'], undefined, group);
  }
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  const menu = page.getByRole('combobox', { name: '任职、工资日历与项目' });
  await menu.click();
  for (const calendar of [x.calendar, second]) {
    const row = page.getByRole('option', { name: new RegExp(calendar.id) });
    await expect(row).toContainText(name);
    await expect(row).toContainText(id);
  }
  await page.getByRole('option', { name: new RegExp(second.id) }).press('Enter');
  await expect(menu).toContainText(second.id);
  await page.getByLabel('金额（元）').fill('120');
  const saved = await write(page, '送交', 'inputs');
  for (const record of [saved.command, saved.result]) {
    expect(record.target).toMatchObject({ assignmentId: x.term.assignment, calendarId: second.id, elementId: id });
  }
  await expect(page.getByText(second.id, { exact: true })).toBeVisible();
  console.info('043 同名日历', x.calendar.id, second.id, saved.result.revision);
}

async function payCatalog(page: Page, admin: Page) {
  bootstrap();
  const x = await sample(admin);
  const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  const manager = await context.newPage();
  const undo: (() => Promise<unknown>)[] = [];
  try {
    await signIn(manager, loginName);
    for (const [action, fields] of [
      ['payroll.rule.read', ['payrollRule']], ['payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount']],
    ] as const) {
      undo.push(await x.grant(action, [...fields], [], x.subjectId, x.group, manager));
    }
    await signIn(page);
    await openCatalog(page);
    const query = page.getByRole('textbox', { name: '查询对象名称' });
    const item = (key: string) => page.locator('a[data-object-link][href*="/' + key + '?"]');
    const cases = [
      ['payCalculation', '计薪规则', '工资计算规则'], ['payProcessing', '处理列表', '处理清单'],
      ['payRounding', '取整规则', '舍入规则'], ['payGeneration', '生成控制', '生成条件'],
      ['payProration', '期间分摊', '分段计算规则'], ['oncePayInput', '一次计薪输入', '一次性（实际输入）'],
    ];
    const entry = page.getByRole('link', { name: '前往办理入口' });
    await button(page, '办理与历史').press('Enter');
    const rows: { key: string }[] = await (await page.request.get('/api/v1/object-catalog')).json();
    await expect(page).toHaveURL(url => url.searchParams.get('view') === 'maintenance');
    const number = Math.floor(rows.findIndex(r => r.key === 'payRounding') / 20) + 1;
    expect(number).toBeGreaterThan(1);
    for (let i = 2; i <= number; i++) {
      await button(page, '下一页').click();
      await expect(page).toHaveURL(url => url.searchParams.get('page') === String(i));
      await expect(page.getByRole('status').filter({
        hasText: `${(i - 1) * 20 + 1}–${Math.min(i * 20, rows.length)} / ${rows.length}`,
      })).toBeVisible();
    }
    const scrolled = await reachRow(page, '取整规则');
    await scrolled.focus();
    const before = await openRow(scrolled);
    await entry.press('Enter');
    await expect(page.getByRole('heading', { name: '计薪规则', level: 1 })).toBeVisible();
    await page.goBack();
    await expect(entry).toBeFocused();
    await page.getByRole('link', { name: '返回目录' }).press('Enter');
    await expect(page).toHaveURL(url => url.searchParams.get('page') === String(number));
    await checkReturn(page, scrolled, before);
    await button(page, '列筛选…').click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('combobox', { name: '列', exact: true }).click();
    await page.getByRole('option', { name: '所属模块', exact: true }).click();
    await dialog.getByRole('combobox', { name: '值', exact: true }).click();
    await page.getByRole('option', { name: 'M10', exact: true }).click();
    await dialog.getByRole('button', { name: '应用', exact: true }).click();
    for (const [key, name, alias] of cases) {
      for (const nameOrAlias of [name, alias]) {
        await query.fill(nameOrAlias);
        await query.press('Enter');
        await expect(item(key)).toHaveText(name);
        await expect(page).toHaveURL(url => Array.from(url.searchParams.values()).includes(nameOrAlias));
      }
      await item(key).press('Enter');
      const input = key === 'oncePayInput';
      await expect(entry).toHaveAttribute('href', input ? '/payroll/inputs' : '/payroll/config/rules');
      await entry.press('Enter');
      await expect(page.getByRole('heading', { level: 1, name: input ? '一次计薪输入' : '计薪规则', exact: true })).toBeVisible();
      await page.goBack();
      await expect(entry).toBeFocused();
      await page.getByRole('link', { name: '返回目录' }).press('Enter');
      await expect(item(key)).toBeFocused();
      await expect(query).toHaveValue(alias);
      await expect(page.getByRole('button', { name: '所属模块：M10' })).toBeVisible();
      await expect(button(page, '办理与历史')).toHaveAttribute('aria-pressed', 'true');
    }
    for (const word of ['工资输入', 'PayrollInput']) {
      await query.fill(word);
      await query.press('Enter');
      await expect(page).toHaveURL(url => url.searchParams.get('q') === word);
      if (word === '工资输入') await expect(item('payAdoption')).toHaveText('工资输入采用');
      else await expect(page.getByText('没有匹配的业务对象')).toBeVisible();
      await expect(item('oncePayInput')).toHaveCount(0);
    }
    for (const [key, word] of [['payGroup', '工资组'], ['payCalendar', '工资组成员日历'],
      ['oncePayInput', '一次性(实际输入)'], ['oncePayInput', '一次性 (实际输入)'],
      ['oncePayInput', '实际输入 (按日历)'], ['oncePayInput', '实际输入（按日历）'], ['payProration', '分段']]) {
      await query.fill(word);
      await query.press('Enter');
      await expect(page).toHaveURL(url => url.searchParams.get('q') === word);
      await expect(item(key)).toBeVisible();
    }
    await undo.pop()!();
    const detailOf = async (key: string) => (await request(page, 'GET', '/api/v1/object-catalog/' + key)).body;
    expect(await detailOf('oncePayInput')).not.toHaveProperty('entryPath');
    expect((await detailOf('payCalculation')).entryPath).toBe('/payroll/config/rules');
    await undo.pop()!();
    for (const [key] of cases) {
      const detail = await request(page, 'GET', '/api/v1/object-catalog/' + key);
      expect(detail.status).toBe(200);
      expect(detail.body).not.toHaveProperty('entryPath');
      expect(detail.body).not.toHaveProperty('entryUnavailable');
    }
    await item('payProration').press('Enter');
    await expect(page.getByRole('heading', { level: 1, name: '期间分摊' })).toBeVisible();
    await expect(entry).toHaveCount(0);
  } finally {
    try { for (const revoke of undo) await revoke(); } finally { await context.close(); }
  }
}

async function amountWithoutTarget(page: Page, admin: Page) {
  const x = await sample(admin);
  x.allowAssignment();
  const item = { id: randomUUID(), code: 'AMT', name: '目标读对照', method: 'FIXED', amount: '80', proration: 'NONE' };
  await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements: [item] });
  const revokeAmount = await x.grant('payroll.input.read', ['inputAmount'], []);
  const revokeFields = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation'], []);
  const revokeWrite = await x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  await select(page, '任职、工资日历与项目', item.name);
  await page.getByLabel('金额（元）').fill('126');
  const { result } = await write(page, '送交', 'inputs');
  await expect(page.locator('#payroll-result')).toHaveText(result.revision);
  const counts = x.counts('once_input');
  await revokeWrite();
  await revokeFields();
  // Reenter through the menu with just inputAmount. No payroll or rule grant.
  await page.goto('/');
  const path = '/api/v1/payroll/inputs', id = result.id;
  const original = page.locator('#original-' + id);
  const totals: number[] = [];
  const single = { inputId: id }, period = { periodId: x.calendar.periodId };
  const scoped = { ...period, assignmentId: x.term.assignment };
  const revisionPath = path + '/' + id + '/revisions/' + result.revision;
  const projection = (row: Record<string, unknown>, target: boolean, amount: boolean) => {
    expect(row).toMatchObject({ id, revision: result.revision });
    for (const field of ['directive', 'operator', 'overrideTarget', 'stopUntil']) expect(row).not.toHaveProperty(field);
    if (target) {
      expect(row.target).toEqual({ ...scoped, calendarId: x.calendar.id, elementId: item.id, businessAt: day });
      expect(row.calendarRevision).toBe(result.calendarRevision);
    } else {
      expect(row).not.toHaveProperty('target');
      expect(row).not.toHaveProperty('calendarRevision');
    }
    if (amount) expect(row.value).toEqual({ amount: '126' });
    else expect(row).not.toHaveProperty('value');
  };
  const openOriginal = async (target: boolean, amount: boolean) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === revisionPath),
      original.press('Enter'),
    ]);
    expect(response.status()).toBe(200);
    projection(await response.json(), target, amount);
    await expect(page.locator('#payroll-result')).toHaveText(result.revision);
  };
  const rows = async (query: Record<string, string>, open: () => Promise<unknown>, target: boolean, amount: boolean) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        if (r.request().method() !== 'GET' || url.pathname !== path) return false;
        return ['inputId', 'periodId', 'assignmentId', 'calendarId', 'elementId'].every(name =>
          url.searchParams.get(name) === (query[name] ?? null));
      }),
      open(),
    ]);
    expect(response.status()).toBe(200);
    const data = await response.json();
    const visible = !query.periodId || target;
    expect(data.total).toBe(visible ? 1 : 0);
    expect(data.items).toHaveLength(data.total);
    totals.push(data.total);
    if (visible) {
      projection(data.items[0], target, amount);
      await expect(original).toBeVisible();
      await expect(original).toHaveText([target && day, amount && '126 元', id].filter(Boolean).join(' · '));
    } else {
      await expect(page.getByText('暂无输入记录')).toBeVisible();
      await expect(original).toHaveCount(0);
      await expect(page.getByText(/126 元|共 \d+ 条/)).toHaveCount(0);
    }
    for (const action of ['新建', '更正', '撤行']) await expect(button(page, action)).toHaveCount(0);
  };
  await rows({}, () => payrollMenu(page, '一次计薪输入'), false, true);
  async function byId() {
    await page.getByText('凭输入单号查当前修订', { exact: true }).press('Enter');
    await page.getByLabel('输入单号').fill(id);
    await rows(single, () => button(page, '查询').press('Enter'), false, true);
    await openOriginal(false, true);
    await expect(page.getByText('126 元', { exact: true })).toBeVisible();
    for (const t of [day, item.id, x.term.assignment, x.calendar.id, x.calendar.periodId, '覆盖对象']) {
      await expect(page.getByText(t, { exact: true })).toHaveCount(0);
    }
    await button(page, '返回').press('Enter');
    await expect(original).toBeFocused();
    await expect(original).toBeInViewport();
  }
  await byId();
  // Grant the independent desk read; this must not make the input target readable.
  x.allowSalaryHistory();
  await x.grant('payroll.read', ['amount'], []);
  await page.goto('/');
  await deskRow(page, x.name, x.term.assignment, month);
  await rows(scoped, () => page.locator('#workbench-inputs').press('Enter'), false, true);
  const grantTarget = () => x.grant('payroll.input.read', ['inputTarget'], []);
  const remove = await grantTarget();
  await rows(scoped, () => page.reload(), true, true);
  await remove();
  await rows(scoped, () => page.reload(), false, true);
  await rows(period, () => button(page, '清除任职和日历筛选').press('Enter'), false, true);
  await rows({}, () => select(page, '所属期', '全部'), false, true);
  await byId();
  const removeAgain = await grantTarget();
  await rows(single, () => page.reload(), true, true);
  await revokeAmount();
  await rows(single, () => page.reload(), true, false);
  await openOriginal(true, false);
  await expect(page.getByText(x.term.assignment, { exact: true })).toBeVisible();
  await expect(page.getByText(/126 元/)).toHaveCount(0);
  await removeAgain();
  const exact = await request(page, 'GET', revisionPath);
  expect(exact.status).toBe(404);
  await page.reload();
  await expect(page.getByText('当前无法查看一次计薪输入。', { exact: true })).toBeVisible();
  await expect(page.getByText(result.revision, { exact: true })).toHaveCount(0);
  await expect(page.getByText(/126 元/)).toHaveCount(0);
  expect(x.counts('once_input')).toEqual(counts);
  console.info('043 金额与目标分权', id, result.revision, totals.join('/'), exact.status, counts.join('/'));
}

async function inputGroups(page: Page, admin: Page, retarget = false, extraRows = 0) {
  const x = await sample(admin);
  x.allowAssignment();
  const other = await x.define('B' + x.tag);
  const elementId = randomUUID(), otherElement = randomUUID();
  await x.register({ definitionId: x.definition.id, action: 'create', from: day,
    elements: [{ id: elementId, code: 'DAY', name: '输入核权', method: 'FIXED', amount: '100', proration: 'NONE' },
      ...Array.from({ length: extraRows }, (_, i) => ({ id: randomUUID(), code: 'EXTRA' + i, name: '翻页' + i,
        method: 'FIXED', amount: '110', proration: 'NONE' }))] });
  const fields = ['inputTarget', 'inputOperation', 'inputAmount'];
  const calendar = await postAwardFixture(admin, 'payroll/member-calendars', { groupId: other.group.id, month, payDate: '' });
  await postAwardFixture(admin, 'payroll/assignments/' + x.term.assignment + '/membership', {
    from: day, expectedVersion: x.membership.revision, basis: '合成两组分摊',
    shares: [{ groupId: x.group.id, percent: '50' }, { groupId: other.group.id, percent: '50' }],
  });
  await x.register({ definitionId: other.definition.id, action: 'create', from: day,
    elements: [{ id: otherElement, code: 'OTHER', name: '另一组输入', method: 'FIXED', amount: '101', proration: 'NONE' }],
  }, other.group);
  const readOther = () => x.grant('payroll.input.read', fields, [], undefined, other.group);
  const removeOther = await readOther();
  const submitOther = () => x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount'], undefined, other.group);
  const removeOtherWrite = await submitOther();
  const read = () => x.grant('payroll.input.read', fields, []);
  const removeA = await read();
  const submit = () => x.grant('payroll.input.submit', [], ['inputOperation', 'inputAmount']);
  const removeWrite = await submit();
  const correctA = () => x.grant('payroll.input.correct', [], retarget ? fields : ['inputAmount']);
  const stopCorrection = await correctA();
  if (retarget) await x.grant('payroll.input.correct', [], fields, undefined, other.group);
  await x.grant('payroll.input.withdraw', [], []);
  await signIn(page, x.login);
  await payrollMenu(page, '一次计薪输入');
  async function draft(amount: string) {
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', /输入核权/);
    await page.getByLabel('金额（元）').fill(amount);
  }
  return { x, fields, elementId, otherElement, calendar, readOther, removeOther, read, removeA, submit, removeWrite,
    submitOther, removeOtherWrite, draft, correctA, stopCorrection, other };
}

async function sameAmountTarget(page: Page, admin: Page) {
  const { x, draft, elementId, otherElement, calendar, stopCorrection, removeOther } = await inputGroups(page, admin, true);
  await draft('142');
  const { result } = await write(page, '送交', 'inputs');
  expect(result).toMatchObject({ target: { elementId, businessAt: day }, value: { amount: '142' } });
  const counts = x.counts('once_input');
  await button(page, '返回').press('Enter');
  const open = page.locator('#correct-' + result.id);
  await open.press('Enter');
  await select(page, '任职、工资日历与项目', '另一组输入');
  await expect(page.getByLabel('金额（元）')).toHaveValue('142');
  await expect(button(page, '送交更正')).toBeEnabled();
  await stopCorrection();
  const denied = await write(page, '送交更正', 'revisions', 403);
  expect(denied.command).toMatchObject({ expectedRevision: result.revision, value: { amount: '142' },
    target: { assignmentId: x.term.assignment, calendarId: calendar.id, elementId: otherElement, businessAt: day } });
  const detail = page.getByText(/^拟计薪目标 · /);
  const summary = page.getByText(/^未送交的更正 · /);
  await expect(summary).toContainText('142 元');
  for (const ref of [x.term.assignment, calendar.id, otherElement]) await expect(detail).toContainText(ref);
  await expect(detail).not.toContainText(elementId);
  const original = page.getByText(elementId, { exact: true });
  await expect(original).toBeVisible();
  const tab = await nativeTab(page);
  try {
    await focusTab(tab, page);
    await removeOther();
    const [narrowed] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/inputs/target-query') &&
        r.request().postDataJSON().pageSize === 100), focusTab(page, tab),
    ]);
    expect(narrowed.status()).toBe(200);
    expect((await narrowed.json()).items).not.toContainEqual(expect.objectContaining({ elementId: otherElement }));
    await expect(page.getByText(/所选计薪目标已不可用/)).toBeVisible();
    await expect(original).toBeVisible();
    await expect(detail).toHaveCount(0);
    await expect(summary).toHaveCount(0);
    await expect(page.getByText(otherElement, { exact: false })).toHaveCount(0);
    expect(x.counts('once_input')).toEqual(counts);
    console.info('043 同日同额改指', result.id, result.revision, elementId, calendar.id, otherElement, denied.key, counts.join('/'));
  } finally { await tab.close(); }
}

function lostProposedAmount(stopped: boolean) {
  return async (page: Page, admin: Page) => {
    const { x, draft, calendar, elementId, otherElement, other, removeOther, readOther, stopCorrection, correctA } =
      await inputGroups(page, admin, true);
    const endpoint = '/api/v1/payroll/inputs';
    await draft('142');
    const { result } = await write(page, '送交', 'inputs');
    expect(result).toMatchObject({ target: { elementId }, value: { amount: '142' } });
    await button(page, '返回').press('Enter');
    await page.locator('#correct-' + result.id).press('Enter');
    const picker = '任职、工资日历与项目';
    const amount = page.getByLabel('金额（元）');
    const save = button(page, '送交更正');
    const original = page.getByText(day + ' · 附加 · 142 元', { exact: true });
    const revision = page.getByText(result.revision, { exact: true });
    await expect(revision).toBeVisible();
    await select(page, picker, '另一组输入');
    await amount.fill('173');
    await expect(save).toBeEnabled();
    const before = x.counts('once_input');
    const values: string[] = [], writes: string[] = [];
    const observe = (r: import('@playwright/test').Request) => {
      if (r.method() !== 'POST') return;
      const path = new URL(r.url()).pathname;
      if (path === endpoint + '/' + result.id + '/revisions') writes.push(r.postDataJSON().value.amount);
      if (path === endpoint + '/target-query' && r.postDataJSON().draft?.value?.amount) {
        values.push(r.postDataJSON().draft.value.amount);
      }
    };
    const next = (size: number) => page.waitForRequest(r => {
      if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
      const q = r.postDataJSON();
      return !q.draft && q.pageSize === size && q.businessAt === day && q.directive === 'ADD';
    });
    async function readSecond(request: Awaited<ReturnType<typeof next>>) {
      const response = await request.response();
      expect(response?.status()).toBe(200);
      const body = await response!.json();
      expect(body.items).toHaveLength(2);
      const row = body.items.find((item: { elementId: string }) => item.elementId === otherElement);
      expect(row).toMatchObject({
        elementId: otherElement, assignmentId: x.term.assignment, businessAt: day,
        calendarId: calendar.id, calendarRevision: calendar.revision, periodId: x.calendar.periodId,
      });
      return row;
    }
    const binding = { inputId: result.id, expectedRevision: result.revision };
    page.on('request', observe);
    const tab = await nativeTab(page);
    let stoppedRead: { query: unknown; forms?: string[] } | undefined;
    try {
      await focusTab(page, tab);
      await expect(save).toBeEnabled();
      if (stopped) {
        await stopCorrection();
        const [request, refused] = await Promise.all([next(100), write(page, '送交更正', 'revisions', 403)]);
        expect(refused.command).toMatchObject({ expectedRevision: result.revision,
          target: { elementId: otherElement }, value: { amount: '173' } });
        const visible = await readSecond(request);
        await expect(page.getByText(/未送交的更正.*173 元/)).toBeVisible();
        await expect(save).toHaveCount(0);
        await expect(original).toBeVisible();
        expect(x.counts('once_input')).toEqual(before);
        console.info('043 只撤更正写', result.id, result.revision, request.postDataJSON().inputId, visible.availableForms);
        stoppedRead = { query: request.postDataJSON(), forms: visible.availableForms };
      }
      await focusTab(tab, page);
      const revokeLimited = await x.grant('payroll.input.read', ['inputTarget', 'inputOperation'], [], undefined, other.group);
      await removeOther();
      values.length = 0;
      const [limited] = await Promise.all([next(stopped ? 100 : 20), focusTab(page, tab)]);
      const row = await readSecond(limited);
      await expect(original).toBeVisible();
      await expect(revision).toBeVisible();
      await expect(amount).toHaveCount(0);
      console.info('043 乙仅撤金额读', stopped, result.id, result.revision, otherElement, row.calendarRevision,
        limited.postDataJSON().inputId, row.availableForms, before.join('/'));
      await expect(page.locator('body')).not.toContainText('173 元');
      await expect(page.getByText('原录入方式已不可用，请重新选择。', { exact: true })).toBeVisible();
      if (stopped) {
        // Keep the original failing value check above, even on the old build.
        expect(stoppedRead?.query).toMatchObject({ ...binding, search: x.term.assignment, pageSize: 100 });
        expect(stoppedRead?.query).not.toHaveProperty('draft');
        expect(stoppedRead?.forms).toContain('AMOUNT');
      }
      expect(limited.postDataJSON()).toMatchObject({ ...binding, search: x.term.assignment });
      expect(limited.postDataJSON()).not.toHaveProperty('draft');
      expect(row.availableForms ?? []).not.toContain('AMOUNT');
      expect(values).not.toContain('173');
      await focusTab(tab, page);
      await readOther();
      await revokeLimited();
      if (stopped) await correctA();
      if (stopped) {
        await focusTab(page, tab);
        await expect(original).toBeVisible();
        await expect(button(page, '重新读取')).toBeEnabled();
      }
      const [restored] = await Promise.all([next(20), stopped
        ? button(page, '重新读取').press('Enter') : focusTab(page, tab)]);
      const again = await readSecond(restored);
      expect(restored.postDataJSON()).toMatchObject(binding);
      expect(again.availableForms).toContain('AMOUNT');
      await expect(amount).toHaveCount(0);
      await select(page, picker, '另一组输入');
      await expect(amount).toHaveValue('');
      await expect(original).toBeVisible();
      await amount.fill('181');
      await expect(save).toBeEnabled();
      expect(values).not.toContain('173');
      expect(values).toContain('181');
      expect(writes).toEqual(stopped ? ['173'] : []);
      expect(x.counts('once_input')).toEqual(before);
      console.info('043 乙复权重填', stopped, result.id, result.revision, otherElement, values.join('/'), writes.length);
    } finally {
      page.off('request', observe);
      await tab.close();
    }
  };
}

async function lostInputTarget(page: Page, admin: Page) {
  const { x, elementId, otherElement, calendar, readOther, removeOther, read, removeA, submit, removeWrite, draft,
    submitOther, removeOtherWrite } =
    await inputGroups(page, admin, true);
  const endpoint = '/api/v1/payroll/inputs';
  const target = '任职、工资日历与项目';
  const picker = page.getByRole('combobox', { name: target });
  const amount = page.getByLabel('金额（元）');
  const filter = page.getByLabel('查找任职、日历或项目');
  const before = x.counts('once_input');
  const calls: string[] = [];
  page.on('request', r => {
    const path = new URL(r.url()).pathname;
    if (r.method() === 'POST' && (path === endpoint || path.endsWith('/revisions'))) calls.push(path);
  });
  const query = (search: string, inputId?: string, size = 20) => page.waitForResponse(r => {
    if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
    const body = r.request().postDataJSON();
    return body.pageSize === size && !body.draft && body.inputId === inputId && body.search === search;
  });
  function targets(rows: { elementId: string }[], ids: string[]) {
    expect(rows.map(row => row.elementId).sort()).toEqual([...ids].sort());
    for (const id of ids) {
      const current = id === elementId ? x.calendar : calendar;
      expect(rows).toContainEqual(expect.objectContaining({ assignmentId: x.term.assignment, periodId: x.calendar.periodId,
        businessAt: day, calendarId: current.id, calendarRevision: current.revision, elementId: id }));
    }
  }
  async function verifySelection(ids: string[], original?: { id: string; revision: string }) {
    const checked = await query(x.term.assignment, original?.id, 100);
    expect(checked.request().postDataJSON().expectedRevision).toBe(original?.revision);
    expect(checked.status()).toBe(200);
    const body = await checked.json();
    expect(body.page).toBe(1);
    expect(body.total).toBe(ids.length);
    targets(body.items, ids);
  }
  async function refocus(change: () => Promise<unknown>, ids: string[], inputId?: string) {
    const search = await filter.inputValue();
    const other = await nativeTab(page);
    try {
      await focusTab(other, page);
      await change();
      const [result] = await Promise.all([query(search, inputId), focusTab(page, other)]);
      expect(result.status()).toBe(200);
      const { items: rows, total, page: current } = await result.json();
      expect(current).toBe(1);
      expect(total).toBe(ids.length);
      targets(rows, ids);
      await expect(picker).toBeVisible();
      return rows;
    } finally { await other.close(); }
  }
  async function requireNewChoice(name: string, key: string, action: string) {
    await expect(picker).not.toContainText(key);
    await expect(amount).toHaveCount(0);
    await expect(button(page, action)).toBeDisabled();
    await select(page, target, name);
    await expect(picker).toContainText(key);
    await expect(amount).toHaveValue('');
  }
  const cleared = page.getByText('所选计薪目标已不可用，请重新选择。', { exact: true });
  const both = [elementId, otherElement];
  await draft('153');
  await refocus(removeA, [otherElement]);
  await expect(amount).toHaveCount(0);
  await expect(picker).not.toContainText(elementId);
  let removeRestored!: () => Promise<unknown>;
  await refocus(async () => { removeRestored = await read(); }, both);
  await expect(picker).toBeVisible();
  console.info('043 恢复后原选择', elementId, await picker.textContent(), await amount.count() ? await amount.inputValue() : '无金额框');
  await expect(cleared).toBeVisible();
  await requireNewChoice('输入核权', elementId, '送交');
  await amount.fill('156');
  await Promise.all([query('另一组输入'), verifySelection(both), filter.fill('另一组输入')]);
  const offPage = await nativeTab(page);
  try {
    await focusTab(offPage, page);
    await removeRestored();
    await Promise.all([query('另一组输入'), verifySelection([otherElement]), focusTab(page, offPage)]);
    await expect(cleared).toBeVisible();
    await expect(filter).toHaveValue('另一组输入');
    await expect(page.getByLabel('业务日')).toHaveValue(day);
    await expect(page.getByRole('combobox', { name: '所属期' })).toContainText(month);
    await expect(amount).toHaveCount(0);
    await expect(button(page, '送交')).toBeDisabled();
    console.info('043 筛选中撤原目标保留日期', elementId, otherElement, day);
    await focusTab(offPage, page);
    await read();
    await Promise.all([query('另一组输入'), focusTab(page, offPage)]);
  } finally { await offPage.close(); }
  await Promise.all([query(''), filter.fill('')]);
  await requireNewChoice('输入核权', elementId, '送交');
  await amount.fill('154');
  await Promise.all([query('另一组输入'), verifySelection(both), filter.fill('另一组输入')]);
  await expect(amount).toHaveCount(0);
  await Promise.all([query(''), filter.fill('')]);
  await expect(amount).toHaveValue('154');
  await picker.press('Enter');
  await expect(page.getByRole('listbox')).toBeVisible();
  const restricted = await refocus(removeWrite, both);
  await expect(page.getByRole('listbox')).toHaveCount(0);
  expect(restricted).toContainEqual(expect.objectContaining({ elementId, directives: [] }));
  await expect(button(page, '送交')).toBeDisabled();
  let revokeAgain!: () => Promise<unknown>;
  await refocus(async () => { revokeAgain = await submit(); }, both);
  await expect(amount).toHaveValue('154');
  // No group can submit now. The selected target is still readable and
  // the open directive popup must close without changing the amount.
  const directive = page.getByRole('combobox', { name: '计薪指令' });
  await directive.press('Enter');
  await expect(page.getByRole('listbox')).toBeVisible();
  const tab = await nativeTab(page);
  try {
    await focusTab(tab, page);
    await revokeAgain();
    await removeOtherWrite();
    await Promise.all([verifySelection(both), focusTab(page, tab)]);
    await expect(page.getByRole('listbox')).toHaveCount(0);
    await expect(directive).toHaveCount(0);
    await expect(button(page, '送交')).toHaveCount(0);
    const draftAmount = page.getByText('154 元', { exact: true });
    await expect(draftAmount).toBeVisible();
    await draftAmount.click();
    await page.keyboard.press('ArrowDown');
    await expect(draftAmount).toBeVisible();
    await focusTab(tab, page);
    await submit();
    await submitOther();
    await Promise.all([query(''), focusTab(page, tab)]);
    await expect(directive).toHaveText('附加');
    await expect(amount).toHaveValue('154');
  } finally { await tab.close(); }
  expect(x.counts('once_input')).toEqual(before);
  expect(calls).toEqual([]);
  await amount.fill('142');
  const { result } = await write(page, '送交', 'inputs');
  expect(result).toMatchObject({ target: { elementId }, value: { amount: '142' } });
  const saved = before.map(n => n + 1);
  expect(x.counts('once_input')).toEqual(saved);
  await button(page, '返回').press('Enter');
  await page.locator('#correct-' + result.id).press('Enter');
  const source = page.getByText(result.revision, { exact: true });
  await expect(source).toBeVisible();
  await select(page, target, '另一组输入');
  await amount.fill('173');
  await expect(button(page, '送交更正')).toBeEnabled();
  // Lose the independent read in transit. A retry still finds the second
  // target, so the edited amount must survive this filtered view.
  const path = '**/inputs/target-query';
  const interrupt = async (route: import('@playwright/test').Route) => {
    if (route.request().postDataJSON().pageSize !== 100) return route.continue();
    const actual = await route.fetch();
    expect(actual.status()).toBe(200);
    expect((await actual.json()).items).toContainEqual(expect.objectContaining({ elementId: otherElement }));
    await route.abort('failed');
  };
  await page.route(path, interrupt);
  try {
    const [interrupted] = await Promise.all([
      page.waitForEvent('requestfailed', r => new URL(r.url()).pathname === endpoint + '/target-query' &&
        r.postDataJSON().pageSize === 100),
      filter.fill('输入核权'),
    ]);
    expect(interrupted.postDataJSON()).toMatchObject({ inputId: result.id, expectedRevision: result.revision });
    expect(interrupted.postDataJSON().search).toBe(x.term.assignment);
    await expect(page.getByText('暂时无法核对原计薪目标。', { exact: true })).toBeVisible();
    await expect(button(page, '送交更正')).toBeDisabled();
    await expect(amount).toHaveCount(0);
    await expect(source).toBeVisible();
  } finally { await page.unroute(path, interrupt); }
  await Promise.all([verifySelection(both, result), button(page, '重新核对').press('Enter')]);
  await expect(button(page, '重新核对')).toHaveCount(0);
  await Promise.all([query('输入', result.id), filter.fill('输入')]);
  await expect(amount).toHaveValue('173');
  await Promise.all([verifySelection([elementId], result), refocus(removeOther, [elementId], result.id)]);
  await expect(cleared).toBeVisible();
  await expect(source).toBeVisible();
  await expect(amount).toHaveCount(0);
  let withdraw!: () => Promise<unknown>;
  const restoreOther = async () => { withdraw = await readOther(); };
  await refocus(restoreOther, both, result.id);
  await requireNewChoice('另一组输入', otherElement, '送交更正');
  await expect(source).toBeVisible();
  // Hold the actual independent target read after loss of B. Choosing A
  // directly or changing date must not transfer the still-unverified draft.
  for (const changeDate of [false, true]) {
    await amount.fill(changeDate ? '175' : '174');
    await expect(button(page, '送交更正')).toBeEnabled();
    let release!: () => void, held: import('@playwright/test').Request | undefined;
    const wait = new Promise<void>(resolve => { release = resolve; });
    const handle = async (route: import('@playwright/test').Route) => {
      const req = route.request();
      if (req.postDataJSON().pageSize !== 100) return route.continue();
      expect(req.postDataJSON()).toMatchObject({ inputId: result.id, expectedRevision: result.revision,
        search: x.term.assignment, businessAt: day });
      expect(req.postDataJSON()).not.toHaveProperty('draft');
      const actual = await route.fetch();
      expect(actual.status()).toBe(200);
      expect((await actual.json()).items).toMatchObject([{ elementId }]);
      held = req;
      await wait;
      await route.fulfill({ response: actual });
    };
    await page.route(path, handle);
    try {
      await refocus(withdraw, [elementId], result.id);
      await expect.poll(() => !!held).toBe(true);
      if (changeDate) {
        const nextDay = '2027-04-02';
        const [next] = await Promise.all([
          page.waitForResponse(r => {
            if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
            const q = r.request().postDataJSON();
            return q.inputId === result.id && q.expectedRevision === result.revision && !q.draft &&
              q.pageSize === 20 && q.businessAt === nextDay;
          }),
          page.getByLabel('业务日').fill(nextDay),
        ]);
        expect(next.status()).toBe(200);
        expect((await next.json()).items).toMatchObject([{ businessAt: nextDay, elementId }]);
      }
      const exact = endpoint + '/' + result.id + '/revisions/' + result.revision;
      const recheck = () => page.waitForResponse(r => new URL(r.url()).pathname === exact);
      let picked = false;
      const [fresh, afterPick] = await Promise.all([
        page.waitForResponse(r => {
          if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
          const q = r.request().postDataJSON();
          if (!q.draft || q.expectedRevision !== result.revision || q.pageSize !== 20) return false;
          picked = true;
          return true;
        }),
        page.waitForResponse(r => picked && new URL(r.url()).pathname === exact),
        requireNewChoice('输入核权', elementId, '送交更正'),
      ]);
      expect(fresh.status()).toBe(200);
      expect((await afterPick.json()).revision).toBe(result.revision);
      const delivery = page.waitForResponse(r => r.request() === held);
      const lateRead = recheck();
      release();
      const delivered = await delivery;
      expect(delivered.status()).toBe(200);
      expect((await delivered.json()).items).toMatchObject([{ businessAt: day, elementId }]);
      expect(await (await lateRead).json()).toMatchObject({ id: result.id, revision: result.revision, value: { amount: '142' } });
      await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
      await expect(page.getByLabel('业务日')).toHaveValue(changeDate ? '2027-04-02' : day);
      await expect(picker).toContainText(elementId);
      await expect(amount).toHaveValue('');
      await expect(source).toBeVisible();
    } finally {
      release();
      await page.unroute(path, handle);
    }
    if (!changeDate) {
      await refocus(restoreOther, both, result.id);
      await select(page, target, '另一组输入');
    }
  }
  expect(calls).toEqual([endpoint]);
  expect(x.counts('once_input')).toEqual(saved);
  console.info('043 主动撤读', elementId, otherElement, result.id, result.revision, before.join('/'), saved.join('/'));
}

async function lostCorrectionSource(page: Page, admin: Page) {
  const { x, removeA, read, draft, elementId, otherElement } = await inputGroups(page, admin, true);
  const endpoint = '/api/v1/payroll/inputs';
  const path = '**/inputs/target-query';
  const before = x.counts('once_input');
  const writes: string[] = [];
  page.on('request', r => {
    const url = new URL(r.url()).pathname;
    if (r.method() === 'POST' && url.startsWith(endpoint) && !url.endsWith('/target-query')) writes.push(url);
  });
  await draft('142');
  const { result } = await write(page, '送交', 'inputs');
  expect(result).toMatchObject({ target: { elementId }, value: { amount: '142' } });
  await button(page, '返回').press('Enter');
  const saved = before.map(n => n + 1);
  const exact = endpoint + '/' + result.id + '/revisions/' + result.revision;
  const source = page.getByText(result.revision, { exact: true });
  const first = page.locator('#original-' + result.id);
  const edit = button(page, '送交更正');
  const amount = page.getByLabel('金额（元）');
  let revoke = removeA;
  for (const loss of ['read', 'amount']) {
    await expect(first).toContainText('142');
    await page.locator('#correct-' + result.id).press('Enter');
    await expect(source).toBeVisible();
    await select(page, '任职、工资日历与项目', '另一组输入');
    await amount.fill('173');
    await expect(edit).toBeEnabled();
    const scoped = (r: import('@playwright/test').Request) => new URL(r.url()).pathname === endpoint + '/target-query' &&
      r.postDataJSON().pageSize === 100;
    const interrupt = async (route: import('@playwright/test').Route) => {
      if (!scoped(route.request())) return route.continue();
      expect((await route.fetch()).status()).toBe(200);
      await route.abort('failed');
    };
    await page.route(path, interrupt);
    try {
      await Promise.all([
        page.waitForEvent('requestfailed', scoped),
        page.getByLabel('查找任职、日历或项目').fill('输入核权'),
      ]);
      await expect(button(page, '重新核对')).toBeVisible();
      await expect(source).toBeVisible();
      await expect(amount).toHaveCount(0);
    } finally { await page.unroute(path, interrupt); }
    await revoke();
    if (loss === 'amount') await x.grant('payroll.input.read', ['inputTarget', 'inputOperation'], []);
    const access = await request(page, 'GET', endpoint + '/access');
    expect(access.body).toMatchObject({ read: true, submit: true });
    const [checked, original] = await Promise.all([
      page.waitForResponse(r => scoped(r.request())),
      loss === 'amount' ? page.waitForResponse(r => new URL(r.url()).pathname === exact) : undefined,
      button(page, '重新核对').press('Enter'),
    ]);
    const command = checked.request().postDataJSON();
    expect(command).toMatchObject({ inputId: result.id, expectedRevision: result.revision,
      periodId: x.calendar.periodId, businessAt: day, directive: 'ADD', search: x.term.assignment });
    expect(command).not.toHaveProperty('draft');
    if (loss === 'read') {
      expect(checked.status()).toBe(404);
      expect(await checked.json()).toEqual({ code: 'M10_UNAVAILABLE', message: '所选工资资料不可用' });
    } else {
      expect(checked.status()).toBe(200);
      expect((await checked.json()).items).toContainEqual(expect.objectContaining({ elementId: otherElement }));
      expect(original?.status()).toBe(200);
      const row = await original!.json();
      expect(row).toMatchObject({ id: result.id, revision: result.revision, target: { elementId } });
      expect(row.value?.amount).toBeUndefined();
    }
    console.info('043 精查原件收窄', loss, result.id, result.revision, checked.status(), original?.status(), await source.count());
    await expect(page.getByText('当前无法继续查看或办理所选输入。', { exact: true })).toBeVisible();
    await expect(edit).toHaveCount(0);
    await expect(amount).toHaveCount(0);
    for (const value of ['142 元', '173 元']) await expect(page.locator('body')).not.toContainText(value);
    await expect(button(page, '新建')).toBeVisible();
    if (loss === 'read') {
      await expect(page.getByText('暂无输入记录')).toBeVisible();
      for (const key of [result.id, result.revision]) expect(await page.locator('body').innerHTML()).not.toContain(key);
      revoke = await read();
      await page.reload();
    } else {
      await expect(first).toBeVisible();
      await expect(first).not.toContainText('142 元');
    }
    expect(writes).toEqual([endpoint]);
    expect(x.counts('once_input')).toEqual(saved);
  }
  console.info('043 精查撤原件读与金额', result.id, result.revision, writes.length, saved.join('/'));
}

async function advancedCorrection(page: Page, admin: Page) {
  const { x, elementId, otherElement } = await inputGroups(page, admin, true, 20);
  const endpoint = '/api/v1/payroll/inputs';
  const target = '任职、工资日历与项目';
  const picker = page.getByRole('combobox', { name: target });
  const amount = page.getByLabel('金额（元）');
  const filter = page.getByLabel('查找任职、日历或项目');
  const before = x.counts('once_input');
  const edit = button(page, '送交更正');
  const writes: string[] = [];
  page.on('request', r => {
    const url = new URL(r.url()).pathname;
    if (r.method() === 'POST' && url.startsWith(endpoint) && !url.endsWith('/target-query')) writes.push(url);
  });
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  await filter.fill('另一组输入');
  await select(page, target, '另一组输入');
  await amount.fill('145');
  const { result } = await write(page, '送交', 'inputs');
  expect(result).toMatchObject({ target: { elementId: otherElement }, value: { amount: '145' } });
  await button(page, '返回').press('Enter');
  const after = before.map(n => n + 1);
  expect(x.counts('once_input')).toEqual(after);
  const correction = (r: import('@playwright/test').Request, size: number, number = 1) => {
    if (new URL(r.url()).pathname !== endpoint + '/target-query') return false;
    const q = r.postDataJSON();
    return q.inputId === result.id && q.expectedRevision === result.revision && !q.draft &&
      q.pageSize === size && q.page === number;
  };
  const [first] = await Promise.all([
    page.waitForResponse(r => correction(r.request(), 20)),
    page.locator('#correct-' + result.id).press('Enter'),
  ]);
  const list = await first.json();
  expect(list.total).toBe(22);
  expect(list.items).toHaveLength(20);
  expect(list.items).toContainEqual(expect.objectContaining({ elementId }));
  await select(page, target, '输入核权');
  await amount.fill('178');
  await expect(edit).toBeEnabled();
  const [second, lookup] = await Promise.all([
    page.waitForResponse(r => correction(r.request(), 20, 2)),
    page.waitForResponse(r => correction(r.request(), 100)),
    button(page, '下一页').press('Enter'),
  ]);
  const next = await second.json();
  expect(next).toMatchObject({ page: 2, total: 22 });
  expect(next.items).toHaveLength(2);
  expect(next.items).not.toContainEqual(expect.objectContaining({ elementId }));
  const full = await lookup.json();
  expect(full.total).toBe(22);
  expect(full.items).toContainEqual(expect.objectContaining({ elementId, calendarId: x.calendar.id }));
  await visiblePageFocus(page.getByText('第 2 页 · 共 22 条', { exact: true }));
  await expect(amount).toHaveCount(0);
  await button(page, '上一页').press('Enter');
  await expect(picker).toContainText(elementId);
  await visiblePageFocus(page.getByText('第 1 页 · 共 22 条', { exact: true }));
  await expect(amount).toHaveValue('178');
  await expect(edit).toBeEnabled();
  const path = '**/inputs/target-query';
  const interrupt = async (route: import('@playwright/test').Route) => {
    if (!correction(route.request(), 100)) return route.continue();
    expect((await route.fetch()).status()).toBe(200);
    await route.abort('failed');
  };
  await page.route(path, interrupt);
  try {
    await Promise.all([
      page.waitForEvent('requestfailed', req => correction(req, 100)),
      filter.fill('另一组输入'),
    ]);
    await expect(button(page, '重新核对')).toBeVisible();
    await expect(amount).toHaveCount(0);
    await expect(edit).toBeDisabled();
  } finally { await page.unroute(path, interrupt); }
  expect(x.counts('once_input')).toEqual(after);
  const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  let current: string;
  try {
    const another = await context.newPage();
    await signIn(another, x.login);
    const changed = await request(another, 'POST', endpoint + '/' + result.id + '/revisions', {
      expectedRevision: result.revision, target: result.target, directive: 'ADD', value: { amount: '185' },
    }, randomUUID());
    expect(changed.status).toBe(200);
    expect(changed.body).toMatchObject({ id: result.id, previousRevision: result.revision, value: { amount: '185' } });
    current = changed.body.revision;
    expect(current).not.toBe(result.revision);
  } finally { await context.close(); }
  const updated = [after[0], after[1] + 1, after[2] + 1];
  expect(x.counts('once_input')).toEqual(updated);
  const [conflict, head] = await Promise.all([
    page.waitForResponse(r => correction(r.request(), 100)),
    page.waitForResponse(r => {
      const url = new URL(r.url());
      return url.pathname === endpoint && url.searchParams.get('inputId') === result.id;
    }),
    button(page, '重新核对').press('Enter'),
  ]);
  expect(conflict.status()).toBe(409);
  expect(await conflict.json()).toEqual({ code: 'M10_CONFLICT', message: '一次计薪输入的当前版已变化，请重新读取' });
  expect(head.status()).toBe(200);
  expect((await head.json()).items).toMatchObject([{ id: result.id, revision: current, value: { amount: '185' } }]);
  await expect(page.getByText('当前修订已变化，请核对后再办理。', { exact: true })).toBeVisible();
  await expect(page.getByText(current, { exact: true })).toBeVisible();
  await expect(edit).toHaveCount(0);
  expect(writes).toEqual([endpoint]);
  expect(x.counts('once_input')).toEqual(updated);
  console.info('043 反向改指与翻页', result.id, result.revision, current, full.total, conflict.status(), updated.join('/'));
}

async function inputRights(page: Page, admin: Page) {
  const { x, fields, elementId, otherElement, calendar, read, removeA, submit, removeWrite, draft } = await inputGroups(page, admin);
  await draft('151');
  await select(page, '任职、工资日历与项目', /另一组输入/);
  await expect(page.getByLabel('金额（元）')).toHaveValue('');
  await select(page, '任职、工资日历与项目', /输入核权/);
  await page.getByLabel('金额（元）').fill('142');
  const endpoint = '/api/v1/payroll/inputs';
  const target = { periodId: x.calendar.periodId, businessAt: day, assignmentId: x.term.assignment,
    calendarId: x.calendar.id, elementId };
  const original = { target, directive: 'ADD', value: { amount: '142' } };
  const uuid = /^[0-9a-f-]{36}$/;
  for (const id of [x.instanceId, target.assignmentId]) expect(id).toMatch(uuid);
  const noPay = () => {
    const db = database();
    const where = `instance_id='${x.instanceId}' AND assignment_id='${target.assignmentId}'`;
    const adoptions = (table: string) => `SELECT count(*) FROM payroll.${table} t JOIN payroll.once_input_revision r
      ON (t.instance_id,t.input_revision)=(r.instance_id,r.revision)
      WHERE r.instance_id='${x.instanceId}' AND r.assignment_id='${target.assignmentId}'`;
    expect(db(`SELECT (SELECT count(*) FROM payroll.trial WHERE ${where}),
      (${adoptions('trial_calculation')}),(${adoptions('trial_calculation_decision')})`).trim()).toBe('0|0|0');
  };
  noPay();
  const before = x.counts('once_input');
  const first = await write(page, '送交', 'inputs');
  const { id, revision } = first.result;
  for (const key of [first.key, first.command.entryKey, id, revision]) expect(key).toMatch(uuid);
  expect(first.command).toMatchObject(original);
  const received = { ...original, id, revision, operator: x.subject };
  expect(first.result).toMatchObject(received);
  const count = before.map(n => n + 1);
  const unchanged = () => expect(x.counts('once_input')).toEqual(count);
  unchanged();
  const receipt = (key: string) => endpoint + '/receipts/submit/' + key;
  const changed = { ...first.command, value: { amount: '143' } };
  const failures = {
    M10_FORBIDDEN: '当前权限不能查看或办理此项工资业务',
    M10_UNAVAILABLE: '所选工资资料不可用',
    M10_CONFLICT: '同一申请号已用于不同的计薪输入内容',
  };
  function refused(body: unknown, code: keyof typeof failures) {
    expect(body).toEqual({ code, message: failures[code] });
  }
  // Repeating a POST must reauthorize the original group. Looking up the
  // clerk's successful request only requires current read permission.
  async function rejectedReplay(stage: string) {
    const another = randomUUID();
    for (const [key, body] of [[first.key, first.command], [another, first.command], [first.key, changed]] as const) {
      const replay = await request(page, 'POST', endpoint, body, key);
      expect(replay.status).toBe(403);
      refused(replay.body, 'M10_FORBIDDEN');
      unchanged();
    }
    const lookup = await request(page, 'GET', receipt(another));
    expect(lookup.status).toBe(404);
    refused(lookup.body, 'M10_UNAVAILABLE');
    unchanged();
    noPay();
    console.info('043 单笔拒写', stage, first.key, another, id, revision, count.join('/'));
  }
  async function readFirst(expected: number[]) {
    const result = await request(page, 'GET', receipt(first.key));
    expect(result.status).toBe(200);
    expect(result.body).toMatchObject(received);
    expect(x.counts('once_input')).toEqual(expected);
  }
  async function rejectDraft() {
    const denied = await write(page, '送交', 'inputs', 403);
    refused(denied.result, 'M10_FORBIDDEN');
    expect(denied.command).toMatchObject({ target, directive: 'ADD', value: { amount: '153' } });
    for (const key of [denied.command.entryKey, denied.key]) expect(key).toMatch(uuid);
    expect(denied.command.entryKey).not.toBe(first.command.entryKey);
    expect(denied.key).not.toBe(first.key);
    unchanged();
    return denied;
  }
  await button(page, '返回').press('Enter');
  await draft('153');
  await removeWrite();
  const noWrite = await rejectDraft();
  await expect(page.getByText('153 元', { exact: true })).toBeVisible();
  const access = await request(page, 'GET', endpoint + '/access');
  expect(access.status).toBe(200);
  expect(access.body).toMatchObject({ read: true, submit: true });
  const options = await request(page, 'POST', endpoint + '/target-query', {
    periodId: target.periodId, businessAt: day, directive: 'ADD', search: target.assignmentId,
  });
  expect(options.status).toBe(200);
  expect(options.body.items).toHaveLength(2);
  const selected = options.body.items.find((row: { elementId: string }) => row.elementId === elementId);
  expect(selected).toMatchObject({ ...target, calendarRevision: x.calendar.revision, directives: [] });
  expect(selected).not.toHaveProperty('valueForms');
  expect(options.body.items).toContainEqual(expect.objectContaining({ ...target, calendarId: calendar.id,
    calendarRevision: calendar.revision, elementId: otherElement, directives: ['ADD'], valueForms: ['AMOUNT'] }));
  await rejectedReplay('撤送交');
  await readFirst(count);
  await submit();
  const mismatch = await request(page, 'POST', endpoint, changed, first.key);
  expect(mismatch.status).toBe(409);
  refused(mismatch.body, 'M10_CONFLICT');
  unchanged();
  const accepted = await request(page, 'POST', endpoint, first.command, first.key);
  expect(accepted.status).toBe(200);
  expect(accepted.body).toMatchObject(received);
  unchanged();
  await readFirst(count);
  noPay();
  console.info('043 原组复权', first.command.entryKey, first.key, id, revision, before.join('/'), count.join('/'));
  await button(page, '重新核对').press('Enter');
  await expect(page.getByLabel('金额（元）')).toHaveValue('153');
  await removeA();
  const noRead = await rejectDraft();
  expect(noRead.command.entryKey).toBe(noWrite.command.entryKey);
  expect(noRead.key).not.toBe(noWrite.key);
  await rejectedReplay('撤读');
  await expect(page.getByText('当前无法读取所选计薪目标，请重新选择输入记录。')).toBeVisible();
  await expect(page.getByText('153 元', { exact: true })).toHaveCount(0);
  await expect(page.getByLabel('金额（元）')).toHaveCount(0);
  expect((await request(page, 'GET', '/api/v1/payroll/inputs/access')).body.read).toBe(true);
  expect(x.counts('once_input')).toEqual(count);
  await button(page, '新建').press('Enter');
  await select(page, '所属期', month);
  await page.getByLabel('业务日').fill(day);
  await select(page, '任职、工资日历与项目', /另一组输入/);
  await expect(page.getByLabel('金额（元）')).toHaveValue('');
  await button(page, '取消').press('Enter');
  await button(page, '放弃修改').press('Enter');
  const revokeAgain = await read();
  await page.reload();
  const link = page.locator('#original-' + first.result.id);
  await expect(link).toContainText('142');
  await revokeAgain();
  const [denied] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/revisions/' + first.result.revision)),
    page.locator('#correct-' + first.result.id).press('Enter'),
  ]);
  expect(denied.status()).toBe(404);
  await expect(page.getByText('暂无输入记录')).toBeVisible();
  await expect(link).toHaveCount(0);
  const removeReceipt = await read();
  await page.reload();
  await expect(link).toContainText('142');
  async function menuReceipt() {
    await page.getByText('凭请求号查回', { exact: true }).press('Enter');
    await page.getByRole('textbox', { name: '请求号' }).fill(first.key);
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === receipt(first.key)),
      button(page, '查回').press('Enter'),
    ]);
    unchanged();
    return response;
  }
  await removeReceipt();
  const missing = await menuReceipt();
  expect(missing.status()).toBe(404);
  refused(await missing.json(), 'M10_UNAVAILABLE');
  await expect(page.getByText('暂无输入记录')).toBeVisible();
  await expect(link).toHaveCount(0);
  await expect(page.getByText('暂时无法查回，请保留请求号。')).toBeVisible();
  for (const key of [id, revision, '142 元']) await expect(page.locator('body')).not.toContainText(key);
  await read();
  await page.reload();
  const found = await menuReceipt();
  expect(found.status()).toBe(200);
  expect(await found.json()).toMatchObject(received);
  await expect(page.locator('#payroll-result')).toHaveText(revision);
  await expect(page.locator('#payroll-result')).toBeVisible();
  await expect(page.getByText(day + ' · 附加 · 142 元', { exact: true })).toBeVisible();
  expect(x.counts('once_input')).toEqual(count);
  await button(page, '返回').press('Enter');
  await page.route('**/inputs/' + first.result.id + '/revisions/' + first.result.revision, async route => {
    expect((await route.fetch()).ok()).toBe(true);
    await route.abort('failed');
  }, { times: 1 });
  await page.locator('#correct-' + first.result.id).press('Enter');
  await button(page, '重新读取').press('Enter');
  await expect(page.getByLabel('金额（元）')).toHaveValue('142');
  await page.getByLabel('金额（元）').fill('167');
  await expect(button(page, '送交更正')).toBeEnabled();
  const login = 'correct-' + x.tag;
  const { target: otherUser } = await x.command('account.create', {
    login, displayName: '输入更正' + x.tag, owner: x.instanceId, password: 'admin1234567',
  });
  x.allowAssignment(otherUser);
  await x.grant('payroll.input.read', fields, [], otherUser);
  await x.grant('payroll.input.correct', [], ['inputAmount'], otherUser);
  const context = await admin.context().browser()!.newContext({ baseURL: new URL(admin.url()).origin });
  const winner = { id, target, directive: 'ADD', operator: otherUser, previousRevision: revision, value: { amount: '168' } };
  let winningRevision = '';
  try {
    const writer = await context.newPage();
    await signIn(writer, login);
    const readOriginal = await request(writer, 'GET', endpoint + '/' + id + '/revisions/' + revision);
    expect(readOriginal.status).toBe(200);
    expect(readOriginal.body).toMatchObject(received);
    unchanged();
    const foreign = await request(writer, 'GET', receipt(first.key));
    expect(foreign.status).toBe(404);
    refused(foreign.body, 'M10_UNAVAILABLE');
    unchanged();
    const concurrent = await request(writer, 'POST', '/api/v1/payroll/inputs/' + first.result.id + '/revisions', {
      expectedRevision: first.result.revision, target: first.result.target, directive: 'ADD', value: { amount: '168' },
    }, randomUUID());
    expect(concurrent.status).toBe(200);
    winningRevision = concurrent.body.revision;
    expect(winningRevision).toMatch(uuid);
    expect(winningRevision).not.toBe(revision);
    expect(concurrent.body).toMatchObject(winner);
  } finally { await context.close(); }
  const after = x.counts('once_input');
  expect(after).toEqual([count[0], count[1] + 1, count[2] + 1]);
  const conflict = await write(page, '送交更正', 'inputs/' + id + '/revisions', 409);
  expect(conflict.command).toMatchObject({ expectedRevision: revision, target, directive: 'ADD', value: { amount: '167' } });
  expect(conflict.result).toEqual({ code: 'M10_CONFLICT', message: '一次计薪输入的当前版已变化，请重新读取' });
  await expect(page.getByText(/未送交的更正.*167/)).toBeVisible();
  await expect(page.getByText(winningRevision, { exact: true })).toBeVisible();
  expect(x.counts('once_input')).toEqual(after);
  const head = await request(page, 'GET', endpoint + '?inputId=' + id);
  expect(head.status).toBe(200);
  expect(head.body.items).toMatchObject([{ ...winner, revision: winningRevision }]);
  expect(x.counts('once_input')).toEqual(after);
  await readFirst(after);
  noPay();
  console.info('043 现头与本人首版', id, winningRevision, first.key, revision, after.join('/'));
}

payrollCases([
  ['输入记录与目标分页中断恢复及撤读', inputPages],
  ['同日同额改指只撤更正和单撤拟改目标读', sameAmountTarget, 'focus'],
  ['输入手录单号和待查返回本次入口', lookupReturn('input')],
  ['一次输入双页待查号', parallelReceipts('input'), 'focus-zoom-admin'],
  ['筛选输入从原件回程时读取中断和改筛选', inputReturn(false)],
  ['筛选输入取消更正回程时读取中断和改筛选', inputReturn(true)],
  ['更正改日重选和量价逆序还原', restoredCorrection],
  ['原位切换金额与量价后单撤拟改字段', (page, admin) => restoredCorrection(page, admin, true), 'focus'],
  ['金额与量价切换及保存中离开', inputModes],
  ['量价输入与仅数量更正', quantityOnly, 'focus'],
  ['一次输入、原件及工资差异', inputs, 'zoom-admin'],
  ['同名组日历辨选', duplicateCalendars],
  ['目录与菜单现权', payCatalog],
  ['输入多组撤权及查回', inputRights],
  ['甲改乙仅撤拟改金额再恢复', lostProposedAmount(false), 'focus'],
  ['甲改乙实拒后仅撤拟改金额再恢复', lostProposedAmount(true), 'focus'],
  ['附加与更正改组后主动撤读', lostInputTarget, 'focus'],
  ['更正目标精查重试时撤原件或金额读', lostCorrectionSource],
  ['更正反向改组翻页和精查时现头变化', advancedCorrection],
  ['只读金额与工作台目标筛选', amountWithoutTarget],
  ['期中换付款主体后撤行与本人回执', (page, admin) => movedPayer(page, admin, 'withdraw')],
  ['期中换付款主体后缩段与本人回执', (page, admin) => movedPayer(page, admin, 'correct')],
  ['期中换付款主体后按原值重新受理', (page, admin) => movedPayer(page, admin, 'reaccept')],
]);
