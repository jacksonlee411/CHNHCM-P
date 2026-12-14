import { randomUUID } from 'node:crypto';
import type { Request } from '@playwright/test';
import { expect, type Page } from './fixtures';
import { signIn } from './hire-fixture';
import { payrollMenu } from './payroll225-support';
import { button, day, month, sample, write } from './payroll043-support';
import { payrollCases, select } from './payroll043-cases';

// Hold a real request before it reaches Go. In particular, a 200 target
// response and a usable quantity form do not certify all earlier read fields.
function projectionChange(kind: 'quantity' | 'amount', stage: 'targets' | 'draft' | 'control' | 'offline') {
  return async (page: Page, admin: Page) => {
    const x = await sample(admin);
    const measured = kind === 'quantity';
    x.allowAssignment();
    const element = randomUUID();
    await x.register({ definitionId: x.definition.id, action: 'create', from: day, elements: [
      { id: element, code: 'R28', name: '核对投影', method: 'PER_UNIT', proration: 'NONE',
        quantityKind: 'attendance', unit: 'DAY', rate: '30', months: [5] },
    ] });
    const baseFields = ['inputTarget', 'inputOperation'];
    const fields = [...baseFields, ...(measured ? ['inputRate', 'quantity', 'inputUnit'] : ['inputAmount'])];
    const read = (...extra: string[]) => x.grant('payroll.input.read', [...baseFields, ...extra], []);
    const revoke = await x.grant('payroll.input.read', fields, []);
    await x.grant('payroll.input.submit', [], fields.slice(1));
    await x.grant('payroll.input.correct', [], [measured ? 'quantity' : 'inputAmount']);
    await signIn(page, x.login);
    await payrollMenu(page, '一次计薪输入');
    await button(page, '新建').press('Enter');
    await select(page, '所属期', month);
    await page.getByLabel('业务日').fill(day);
    await select(page, '任职、工资日历与项目', /核对投影/);
    const price = page.getByLabel('单价'), count = page.getByLabel('数量'), amount = page.getByLabel('金额（元）');
    if (measured) {
      await price.fill('25.50');
      await count.fill('9');
      await select(page, '单位', /^天$/);
    } else await amount.fill('129');
    const { result: first } = await write(page, '送交', 'inputs');
    const values = measured ? { rate: '25.5', units: '9', unit: 'DAY' } : { amount: '129' };
    expect(first.value).toEqual(values);
    await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
    await button(page, '返回').press('Enter');
    const before = x.counts('once_input');
    const path = '/inputs/' + first.id + '/revisions/' + first.revision;
    const targets = '/inputs/target-query';
    let release!: () => void, held: Request | undefined;
    const barrier = new Promise<void>(resume => { release = resume; });
    const sent: unknown[] = [], previews: unknown[] = [], commands: unknown[] = [];
    const captured = (r: Request) => {
      if (r.method() === 'POST' && new URL(r.url()).pathname.includes('/payroll/inputs')) {
        const body = r.postDataJSON();
        const value = body.draft?.value ?? body.value;
        if (value) {
          sent.push(value);
          if (new URL(r.url()).pathname.endsWith(targets)) previews.push(value);
          else commands.push(value);
        }
      }
    };
    await page.route('**' + targets, async route => {
      const r = route.request(), body = r.postDataJSON();
      const changed = measured ? body.draft?.value?.units === '10' : body.draft?.value?.amount === '130';
      if (!held && body.inputId === first.id && (stage === 'targets' ? !body.draft : changed)) {
        held = r;
        await barrier;
      }
      await route.continue();
    });
    let removeLimited: (() => Promise<unknown>) | undefined;
    try {
      const [exact, current] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname.endsWith(path)),
        page.waitForResponse(r => new URL(r.url()).searchParams.get('inputId') === first.id),
        page.locator('#correct-' + first.id).press('Enter'),
      ]);
      expect(exact.status()).toBe(200);
      expect(current.status()).toBe(200);
      expect(await exact.json()).toMatchObject({ revision: first.revision, value: values });
      expect((await current.json()).items[0]).toMatchObject({ revision: first.revision, value: values });
      if (stage !== 'targets') {
        await expect(measured ? price : amount).toHaveValue(measured ? '25.5' : '129');
        await expect(page.getByText('没有修改内容', { exact: true })).toBeVisible();
        await (measured ? count : amount).fill(measured ? '10' : '130');
      }
      await expect.poll(() => !!held, { timeout: 12000 }).toBe(true);
      const sentBefore = held!.postDataJSON();
      expect(sentBefore.expectedRevision).toBe(first.revision);
      if (stage === 'targets') expect(sentBefore).not.toHaveProperty('draft');
      else expect(sentBefore.draft.value).toEqual(measured ? { rate: '25.5', unit: 'DAY', units: '10' } : { amount: '130' });
      if (stage !== 'control') {
        removeLimited = measured ? await read('quantity') : await read();
        await revoke();
      }
      page.on('request', captured);
      const interrupted: Request[] = [];
      if (stage === 'offline') {
        // Lose only the post-query check and the automatic exact reread.
        // Recovery and all successful projections still come from Go.
        await page.route('**' + path, async route => {
          interrupted.push(route.request());
          await route.abort('internetdisconnected');
        }, { times: 2 });
      }
      let answered = false;
      const received = page.waitForResponse(r => {
        if (r.request() !== held) return false;
        answered = true;
        return true;
      });
      const confirmed = page.waitForRequest(r => answered && r.method() === 'GET' &&
        new URL(r.url()).pathname.endsWith(path));
      release();
      const answer = await received;
      expect(answer.status()).toBe(200);
      const option = (await answer.json()).items.find((r: { elementId: string }) => r.elementId === element);
      expect(option).toBeTruthy();
      let fresh = await confirmed;
      if (stage === 'offline') {
        await expect.poll(() => interrupted.length).toBe(2);
        expect(interrupted[0]).toBe(fresh);
        const retry = button(page, '重新读取');
        await expect(retry).toBeVisible();
        await expect(page.getByText(/25\.5|9 天/)).toHaveCount(0);
        await expect(price).toHaveCount(0);
        await expect(button(page, '送交更正')).toHaveCount(0);
        expect(sent).toEqual([]);
        expect(x.counts('once_input')).toEqual(before);
        const [request] = await Promise.all([
          page.waitForRequest(r => new URL(r.url()).pathname.endsWith(path)), retry.press('Enter'),
        ]);
        fresh = request;
      }
      const exactAgain = (await fresh.response())!;
      expect(exactAgain.status()).toBe(200);
      const projected = await exactAgain.json();
      expect(projected.revision).toBe(first.revision);
      console.info('043 R28', kind, stage, first.id, first.revision, exact.status(), current.status(),
        answer.status(), option.availableForms, option.directives, exactAgain.status(), Object.keys(projected.value ?? {}));
      if (stage === 'control') {
        expect(projected.value).toEqual(values);
        await expect(price).toHaveValue('25.5');
        await expect(page.getByRole('combobox', { name: '单位' })).toHaveText('天');
      } else if (measured) {
        expect(option.availableForms).toEqual(['RATE_UNITS']);
        expect(option.units ?? []).toEqual([]);
        expect(projected.value).toEqual({ units: '9' });
        await expect(price).toHaveCount(0);
        await expect(page.getByRole('combobox', { name: '单位' })).toHaveCount(0);
        await expect(page.getByText(/25\.5|9 天/)).toHaveCount(0);
        if (stage === 'targets') {
          await expect(count).toHaveValue('9');
          await count.fill('10');
        }
        if (stage === 'offline') {
          await expect(page.getByText(/未送交的更正.*10/)).toBeVisible();
          await button(page, '重新读取').press('Enter');
          expect(interrupted).toHaveLength(2);
        }
      } else {
        expect(projected).not.toHaveProperty('value');
        await expect(page.getByText('当前无法继续查看或办理所选输入。')).toBeVisible();
        await expect(amount).toHaveCount(0);
        await expect(button(page, '送交更正')).toHaveCount(0);
        const opener = page.locator('#original-' + first.id);
        await expect(opener).toBeVisible();
        await expect(opener).not.toContainText(/129 元|130 元|0 元/);
        await opener.press('Enter');
        await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
        await expect(page.getByText(/129 元|130 元|0 元/)).toHaveCount(0);
        expect(sent).toEqual([]);
        expect(x.counts('once_input')).toEqual(before);
        return;
      }
    } finally { release(); }
    await expect(count).toHaveValue('10');
    await expect(button(page, '送交更正')).toBeEnabled();
    expect(x.counts('once_input')).toEqual(before);
    expect(commands).toEqual([]);
    if (stage !== 'control') expect(previews).toContainEqual({ units: '10' });
    const updated = await write(page, '送交更正', 'revisions');
    const expected = stage === 'control' ? { units: '10', rate: '25.5', unit: 'DAY' } : { units: '10' };
    expect(updated.command).toMatchObject({ expectedRevision: first.revision });
    expect(updated.command.value).toEqual(expected);
    expect(updated.result).toMatchObject({ id: first.id, previousRevision: first.revision });
    expect(updated.result.value).toEqual(expected);
    expect(updated.result.revision).not.toBe(first.revision);
    await expect(page.getByText(updated.result.revision, { exact: true })).toBeVisible();
    for (const value of sent) {
      if (stage !== 'control') {
        expect(Object.keys(value as object)).toEqual(['units']);
        expect(['9', '10']).toContain((value as { units: string }).units);
      }
    }
    expect(commands).toEqual([expected]);
    expect(x.counts('once_input')).toEqual([before[0], before[1] + 1, before[2] + 1]);
    console.info('043 R28 后继', updated.result.revision, '预览', previews, '更正', commands);
    if (stage !== 'targets') return;

    // R29. A readable unit is useful even if the number of days is not visible.
    let previous = removeLimited!;
    for (const withPrice of [true, false]) {
      const discard = withPrice ? await read('inputRate', 'inputUnit') : await read('inputUnit');
      await previous();
      const [r] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname.endsWith('/revisions/' + updated.result.revision)),
        page.reload(),
      ]);
      expect((await r.json()).value).toEqual(withPrice ? { rate: '25.5', unit: 'DAY' } : { unit: 'DAY' });
      const label = day + ' · 附加 · ' + (withPrice ? '单价 25.5 · ' : '') + '单位 天';
      await expect(page.getByText(label, { exact: true })).toBeVisible();
      await button(page, '返回').press('Enter');
      const record = page.locator('#original-' + first.id);
      await expect(record).toHaveText(label + ' · ' + first.id);
      await record.press('Enter');
      await expect(page.getByText(updated.result.revision, { exact: true })).toBeVisible();
      previous = discard;
    }
    await previous();
  };
}

payrollCases([
  ['量价候选收窄和独立单位', projectionChange('quantity', 'targets')],
  ['量价带稿预览收窄', projectionChange('quantity', 'draft')],
  ['量价撤读后复核中断及恢复', projectionChange('quantity', 'offline')],
  ['金额候选收窄', projectionChange('amount', 'targets')],
  ['金额带稿预览收窄', projectionChange('amount', 'draft')],
  ['量价带稿预览不撤权', projectionChange('quantity', 'control')],
]);
