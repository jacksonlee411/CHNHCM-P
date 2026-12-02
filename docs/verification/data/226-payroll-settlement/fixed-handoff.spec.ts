import { expect, test, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { existsSync, readFileSync, writeFileSync, renameSync } from 'node:fs';
import { isAbsolute, join, relative } from 'node:path';
import { localConnection, verifyLocalTarget } from '../../../../scripts/local-runtime.mjs';
import { request } from '../../../../tests/e2e/dated-object-support';
import { database } from '../../../../tests/e2e/community-list-support.mjs';
import { signIn } from '../../../../tests/e2e/hire-fixture';
import { deskRow } from '../../../../tests/e2e/payroll225-support';
import { settlementOperators, type Duty } from '../../../../tests/e2e/payroll226-operators';

const entity = '3a444665-e801-497f-a629-fef8a4d3d987';
const shen = {
  name: '津贴样本沈青',
  id: 'c91ba062-ea0d-43a7-90ae-3c284e0a5fcb',
  assignment: 'c86b6201-3193-4964-b2cb-f395c7bc1092',
  side: 'e403b929-b2df-4834-93e2-c1f75677adb9',
};
const xu = {
  name: '许澄',
  id: 'cacc3015-4286-4b29-b9c1-8c0566a25376',
  assignment: '5ed49b4c-9640-499a-86e4-132c3ffcdd8f',
  side: '1f757a42-9fd7-4dbe-8e7a-a0d8aec4721d',
  plan: 'b03dd195-c621-4eb5-a61f-64932063be29',
};
const lin = {
  name: '林禾',
  id: 'cc51e3b6-ca2d-4171-9d47-c305f63bc19b',
  assignment: '93013d32-e806-4a92-9f93-16b30306bb84',
  plan: 'b3faf691-a13b-454d-993f-e687329d7d06',
  allowance: 'edecf6d5-5cbf-4cc8-9eae-d5ee861004ca',
  component: '7b21da13-b776-41c1-8b18-956a9f659683',
};
const month = '2028-04',
  from = month + '-01',
  june = '0de7c227-0f95-47f3-a70c-e907b741a950';
const mainGroup = '7555b531-15c9-4daf-8fd3-5f80fba89a6b';

test('C 树原址从签收人员办理并查回 226 三个分项', async ({ browser, page }) => {
  const conn = localConnection();
  expect([conn.profile, conn.project, conn.webOrigin]).toEqual([
    'default',
    'chnhcm-bu-b788c5a1e515',
    'http://127.0.0.1:4380',
  ]);
  verifyLocalTarget();
  const dir = process.env.CHNHCM_HANDOFF_STATE || '';
  expect(isAbsolute(dir) && relative(process.cwd(), dir).startsWith('..')).toBe(true);
  const file = join(dir, '226-handoff.json');
  const data: Record<string, any> = existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : {};
  function save() {
    writeFileSync(file + '.tmp', JSON.stringify(data, null, 2), { mode: 0o600 });
    renameSync(file + '.tmp', file);
  }
  function id(key: string) {
    const k = 'request-' + key;
    if (!data[k]) {
      data[k] = randomUUID();
      save();
    }
    return data[k] as string;
  }
  async function keep<T>(k: string, work: () => Promise<T>): Promise<T> {
    if (!(k in data)) {
      const value = await work();
      data[k] = value;
      save();
    }
    return data[k];
  }
  async function get(p: Page, path: string, headers?: Record<string, string>) {
    const r = await request(p, 'GET', '/api/v1/' + path, undefined, undefined, headers);
    expect(r.status, path + ' ' + r.body.message).toBe(200);
    return r.body;
  }
  async function post(
    p: Page,
    key: string,
    path: string,
    body: object,
    status = 200,
    headers?: Record<string, string>,
  ) {
    return keep(key, async () => {
      const r = await request(p, 'POST', '/api/v1/' + path, body, id(key), headers);
      expect(r.status, path + ' ' + JSON.stringify(r.body)).toBe(status);
      return r.body;
    });
  }
  const actors = new Map<string, Page>();
  async function actor(login: string) {
    if (!actors.has(login)) {
      const ctx = await browser.newContext({
        baseURL: conn.webOrigin,
        viewport: { width: 1440, height: 900 },
      });
      const p = await ctx.newPage();
      if (login === 'prep226-c') {
        await p.goto('/');
        await p.getByLabel('登录名').fill(login);
        await p.getByLabel('密码').fill(readFileSync(join(dir, '226-preparer'), 'utf8'));
        await p.getByRole('button', { name: '登录', exact: true }).click();
        await expect(p.getByRole('button', { name: '退出', exact: true })).toBeVisible();
      } else await signIn(p, login);
      actors.set(login, p);
    }
    return actors.get(login)!;
  }
  await signIn(page);
  const duties: Duty[] = ['time', 'tax', 'payroll', 'bank', 'cost'];
  try {
    for (const person of [shen, xu, lin]) await settlementOperators(page, person, 'c', duties, keep);
    const time = await actor('time226-c'),
      tax = await actor('tax226-c'),
      wage = await actor('payroll226-c');
    const bank = await actor('bank226-c'),
      cost = await actor('cost226-c'),
      setup = await actor('payroll225-c');
    const work = (who: string, kind: string, m: string) =>
      'worktime/assignments/' + who + '/' + kind + '?month=' + m;
    const quantity = await post(time, 'shen22', work(shen.assignment, 'attendance', '2027-06'), { days: 22 });
    const trial = await post(wage, 'shenTrial', 'payroll/assignments/' + shen.assignment + '/trials', {
      periodId: june,
    });
    const meal = trial.lines.find((l: any) => l.frequency === 'DAY');
    expect(meal).toMatchObject({
      exact: '561',
      revision: '7835b0ca-6729-41c6-af84-03711bf2498c',
      time: { revision: quantity.revision },
    });
    await deskRow(wage, shen.name, shen.assignment, '2027-06');
    await wage.goto(
      '/payroll/workbench?' +
        new URLSearchParams({ period: june, assignment: shen.assignment, trial: trial.id }),
    );
    await wage.getByRole('link', { name: '查看数量原件' }).press('Enter');
    await expect(wage.getByText(quantity.revision, { exact: true })).toBeVisible();
    await wage.getByRole('button', { name: '返回工资试算' }).press('Enter');
    await wage.getByRole('link', { name: '查看单价原件' }).press('Enter');
    await expect(wage.getByRole('heading', { name: '个人待遇原件' })).toBeVisible();
    await expect(wage.getByText(/25\.50/).first()).toBeVisible();

    // Provision the additional payer with a time-limited legal-entity operator.
    const second = await keep('second-entity', async () => {
      const legal = await actor('prep226-c');
      const cn = (await get(legal, 'country-regions?q=CN')).items.find((v: any) => v.code === 'CN');
      return post(
        legal,
        'create-second',
        'legal-entities',
        {
          code: 'C226-EAST',
          name: '江南合成第二付款单位',
          countryRegionId: cn.id,
          subjectType: 'legal_person',
          registrationType: '合成登记证',
          registrationNumber: 'CN-226-EAST',
          establishingOrganization: '江南合成企业',
          operationType: 'CREATE',
          operationReason: 'NEW_LEGAL_ENTITY',
        },
        201,
      );
    });
    for (const [authority, role] of [
      [second.legalEntityId, 'payroll'],
      [entity, 'withholding'],
      [entity, 'contribution'],
    ]) {
      await keep('purpose-' + role, async () => {
        const legal = await actor('prep226-c'),
          path = 'legal-entities/' + authority + '/purposes';
        const cur = await get(legal, path);
        return post(legal, 'write-purpose-' + role, path, {
          expectedVersion: cur.version,
          row: { id: id('row-' + role), role, kind: 'declaration', from, basis: '226 华东合成履职通知' },
        });
      });
    }
    const sideGroup = await post(setup, 'side-group', 'payroll/groups', {
      code: 'C226-EAST',
      name: '江南第二主体月薪',
      employerId: second.legalEntityId,
      from,
      basis: 'CALENDAR',
      payDay: 15,
    });
    await post(setup, 'side-member', 'payroll/assignments/' + xu.side + '/membership', {
      from,
      expectedVersion: '3a492e63-4744-4f8a-891c-6e1c2fbe4015',
      basis: '226 新期兼岗付款通知',
      shares: [{ groupId: sideGroup.id, percent: '100' }],
    });
    const calendar = (key: string, groupId: string) =>
      post(setup, key, 'payroll/member-calendars', { groupId, month, payDate: '' });
    const period = (await calendar('main-cal', mainGroup)).periodId;
    await calendar('side-cal', sideGroup.id);
    async function award(key: string, assignment: string, plan: string, date: string, amount: string) {
      return keep(key, async () => {
        const path = 'compensation/assignments/' + assignment + '/base-pay';
        const operator = assignment === xu.side ? await actor('prep226-c') : page;
        const v = await get(operator, path + '/context?businessAt=' + date + '&planId=' + plan, {
          'X-Base-Pay-Format': '4',
        });
        return post(
          operator,
          key + '-write',
          path,
          {
            action: 'ADJUST',
            effectiveDate: date,
            expectedVersion: v.version,
            planId: plan,
            componentId: v.selectedBasis.componentId,
            basisToken: v.selectedBasis.token,
            amount,
            reason: '226 国内合成工资决定',
          },
          200,
          { 'X-Base-Pay-Format': '4' },
        );
      });
    }
    await award('xu-rate', xu.side, xu.plan, from, '2000');
    async function assessment(key: string, assignment: string, kind: string, amount: string, gross: string) {
      return keep(key, async () => {
        const path = kind + '/assignments/' + assignment + '/assessment?month=' + month;
        const prior = (await get(tax, path)).record;
        return post(tax, key + '-write', path, {
          authorityId: entity,
          region: '上海合成样本',
          evidence: 'CN-SIM-226 ' + key,
          basisKind: 'SYNTHETIC',
          amount,
          expectedRevision: prior?.revision,
          ...(kind === 'tax' ? { gross } : { employerAmount: '0' }),
        });
      });
    }
    async function seal(key: string, assignment: string) {
      const root = 'payroll/assignments/' + assignment + '/settlement/';
      const candidate = await post(wage, key + '-candidate', root + 'prepare', { periodId: period });
      return post(wage, key, root + 'confirm', { periodId: period, candidateId: candidate.id });
    }
    const publish = (key: string, result: any) =>
      post(wage, key, 'payroll/results/' + result.id + '/publish', {});
    const payment = (key: string, result: any, body: object) =>
      post(bank, key, 'payment/results/' + result.id, body);
    const journal = (key: string, result: any, body: object) =>
      post(cost, key, 'cost/results/' + result.id, body);
    await assessment('xu-tax', xu.assignment, 'tax', '0', '10000');
    await assessment('xu-contrib', xu.assignment, 'contribution', '1000', '');
    const dual = await seal('xu-dual', xu.assignment);
    expect(dual.netCents).toBe(900000);
    expect(dual.net.map((n: any) => n.cents).sort()).toEqual([200000, 700000]);
    expect(new Set(dual.net.map((n: any) => n.payerId)).size).toBe(2);
    const payslip = await publish('xu-slip', dual);
    const attempt = await payment('xu-bank', dual, { action: 'prepare' });
    await payment('xu-accepted', dual, {
      action: 'accepted',
      requestId: attempt.id,
      reference: 'CN-SIM-226-XU-ACK',
    });
    await payment('xu-unknown', dual, { action: 'unknown', requestId: attempt.id });
    const side = attempt.lines.find((n: any) => n.cents === 200000);
    await payment('xu-credit', dual, {
      action: 'credit',
      requestId: attempt.id,
      lineId: side.id,
      amount: '2000',
      reference: 'CN-SIM-226-XU-SIDE',
    });
    const partial = await payment('xu-query', dual, { action: 'query', requestId: attempt.id });
    expect(partial.status).toBe('PARTIAL');
    expect(partial.lines.map((l: any) => l.creditedCents).sort()).toEqual([0, 200000]);
    await deskRow(bank, xu.name, xu.assignment, month);
    await bank.getByRole('link', { name: '工资封存与更正' }).press('Enter');
    await bank.getByRole('link', { name: '付款与到账' }).press('Enter');
    await expect(bank.getByText('部分到账', { exact: true }).first()).toBeVisible();

    const linGroup = await post(setup, 'lin-group', 'payroll/groups', {
      code: 'C226-LIN',
      name: '林禾四月合成月薪',
      employerId: entity,
      from,
      basis: 'CALENDAR',
      payDay: 10,
    });
    await keep('lin-member', async () => {
      return post(setup, 'lin-member-write', 'payroll/assignments/' + lin.assignment + '/membership', {
        from,
        expectedVersion: 'c642514a-2f6a-459b-808b-d7303975b210',
        basis: '226 合成任职及计薪通知',
        shares: [{ groupId: linGroup.id, percent: '100' }],
      });
    });
    await calendar('lin-cal', linGroup.id);
    await award('lin-base', lin.assignment, lin.plan, from, '3000');
    async function allowance(key: string, amount: string, expected: string) {
      return keep(key, async () => {
        const path = 'compensation/assignments/' + lin.assignment + '/allowances';
        const v = await get(page, path + '?businessAt=' + from);
        const choice = v.choices.find((v: any) => v.componentId === lin.component && v.planId === lin.plan);
        return post(page, key + '-write', path, {
          from,
          mode: 'FIXED',
          amount,
          allowanceId: lin.allowance,
          expectedVersion: expected,
          componentId: lin.component,
          planId: lin.plan,
          planRevision: choice.planRevision,
          payAssignment: lin.assignment,
        });
      });
    }
    const linAllowance = await allowance('lin-allow', '7600', '01abc643-c1ec-4e07-9796-23501fe77278');
    async function abs(key: string, count: number, previous?: any) {
      const absence = await post(time, key, work(lin.assignment, 'absence', month), {
        days: count,
        dates: Array.from({ length: count }, (_, i) => month + '-' + String(i + 1).padStart(2, '0')),
        expectedRevision: previous?.absence.revision,
      });
      const total = await post(time, key + '-coverage', work(lin.assignment, 'attendance', month), {
        days: 20,
        expectedRevision: previous?.total.revision,
      });
      expect(total.absenceCoverage).toBe(absence.revision);
      return { absence, total };
    }
    const six = await abs('lin-six', 6);
    await assessment('lin-tax-original', lin.assignment, 'tax', '0', '10000');
    await assessment('lin-contrib', lin.assignment, 'contribution', '0', '');
    const base = await seal('lin-original', lin.assignment);
    expect(base.grossCents).toBe(1000000);
    const firstSlip = await publish('lin-slip1', base);
    const originalBank = await payment('lin-payment', base, { action: 'prepare' });
    await payment('lin-accepted', base, {
      action: 'accepted',
      requestId: originalBank.id,
      reference: 'CN-SIM-226-LIN-ACK',
    });
    expect(
      (
        await payment('lin-paid', base, {
          action: 'credit',
          requestId: originalBank.id,
          lineId: originalBank.lines[0].id,
          amount: '10000',
          reference: 'CN-SIM-226-LIN-CREDIT',
        })
      ).status,
    ).toBe('CREDITED');
    const one = await abs('lin-one', 1, six);
    await assessment('lin-tax-second', lin.assignment, 'tax', '0', '10500');
    const first = await seal('lin-first-change', lin.assignment);
    expect(first).toMatchObject({ previous: base.id, grossDeltaCents: 50000 });
    await abs('lin-three', 3, one);
    await assessment('lin-tax-third', lin.assignment, 'tax', '0', '10300');
    const last = await seal('lin-second-change', lin.assignment);
    expect(last).toMatchObject({ previous: first.id, grossDeltaCents: -20000 });
    const nextSlip = await publish('lin-slip2', last);
    expect(nextSlip.replaces).toBe(firstSlip.id);
    await journal('open-apr', last, { action: 'open', postingMonth: month });
    const oldJournal = await journal('apr-voucher', last, { action: 'prepare', postingMonth: month });
    await journal('apr-posted', last, {
      action: 'post',
      journalId: oldJournal.id,
      reference: 'CN-SIM-226-GL-APR',
    });
    await journal('close-apr', last, { action: 'close', postingMonth: month });
    await award('lin-base-adjust', lin.assignment, lin.plan, month + '-16', '3400');
    await allowance('lin-allow-adjust', '7400', linAllowance.revision);
    const equal = await seal('lin-equal', lin.assignment);
    expect(equal).toMatchObject({ netCents: 1030000, netDeltaCents: 0 });
    const replacement = await publish('lin-slip3', equal);
    expect(replacement.replaces).toBe(nextSlip.id);
    expect(
      (
        await request(
          bank,
          'POST',
          '/api/v1/payment/results/' + equal.id,
          { action: 'prepare' },
          id('no-payment'),
        )
      ).status,
    ).toBe(409);
    await journal('open-may', equal, { action: 'open', postingMonth: '2028-05' });
    const changed = await journal('may-voucher', equal, { action: 'prepare', postingMonth: '2028-05' });
    const posted = await journal('may-posted', equal, {
      action: 'post',
      journalId: changed.id,
      reference: 'CN-SIM-226-GL-MAY',
    });
    expect(posted.entries.map((e: any) => e.deltaCents).sort()).toEqual([-20000, 20000]);
    expect(posted.entries.every((e: any) => e.previousJournal === oldJournal.id && e.previousLine)).toBe(
      true,
    );
    await deskRow(cost, lin.name, lin.assignment, month);
    await cost.getByRole('link', { name: '工资封存与更正' }).press('Enter');
    await cost.getByRole('link', { name: '成本与过账' }).press('Enter');
    await expect(cost.getByText(/CN-SIM-226-GL-MAY/)).toBeVisible();
    // Read the delivered objects again. A resumed run must verify durable facts even if its
    // original posting responses have already been saved in the private handoff directory.
    const oldMeal = await get(wage, 'payroll/trials/' + trial.id);
    expect(oldMeal.lines.find((l: any) => l.frequency === 'DAY')).toMatchObject({
      exact: '561',
      revision: meal.revision,
      time: { revision: quantity.revision },
    });
    const readWage = (assignment: string) =>
      get(wage, 'payroll/assignments/' + assignment + '/settlement?periodId=' + period);
    const dualView = await readWage(xu.assignment);
    expect(dualView.results.find((r: any) => r.id === dual.id)).toMatchObject({
      grossCents: 1000000,
      netCents: 900000,
    });
    const correctionView = await readWage(lin.assignment);
    expect(
      [base, first, last, equal].map(
        (r) => correctionView.results.find((v: any) => v.id === r.id)?.grossCents,
      ),
    ).toEqual([1000000, 1050000, 1030000, 1030000]);
    expect(correctionView.slips.find((s: any) => s.id === replacement.id)?.replaces).toBe(nextSlip.id);
    const bankView = (await get(bank, 'payment/results/' + dual.id)).records;
    expect(bankView.find((a: any) => a.id === attempt.id)).toMatchObject({
      status: 'PARTIAL',
      channel: 'LOCAL_TEST',
    });
    const ledger = (await get(cost, 'cost/results/' + equal.id)).records;
    expect(ledger.find((j: any) => j.id === posted.id)).toMatchObject({
      receipt: 'CN-SIM-226-GL-MAY',
      entries: posted.entries,
    });
    const sql = database();
    const counts = (result: string) => {
      expect(result).toMatch(/^[a-f0-9-]{36}$/);
      return sql(
        'SELECT json_build_array(' +
          ['payroll.sealed_result', 'tax.commitment', 'contribution.deduction', 'payroll.payable']
            .map(
              (table, i) =>
                '(SELECT count(*) FROM ' +
                table +
                ' WHERE ' +
                (i === 0 ? 'id' : 'result_id') +
                "='" +
                result +
                "')",
            )
            .join(',') +
          ')',
      );
    };
    expect(JSON.parse(counts(dual.id))).toEqual([1, 1, 1, 2]);
    expect(JSON.parse(counts(equal.id))).toEqual([1, 1, 1, 0]);
    expect(sql("SELECT count(*) FROM payment.attempt WHERE result_id='" + equal.id + "'")).toBe('0');
    console.log(
      JSON.stringify({
        origin: conn.webOrigin,
        meal: { trial: trial.id, quantity: quantity.revision, price: meal.revision, amount: meal.exact },
        dual: { period, result: dual.id, payslip: payslip.id, bank: attempt.id, status: partial.status },
        corrections: {
          source: six.absence.revision,
          original: base.id,
          first: first.id,
          second: last.id,
          equal: equal.id,
          payslip: replacement.id,
          originalJournal: oldJournal.id,
          journal: posted.id,
          receipt: posted.receipt,
        },
      }),
    );
  } finally {
    for (const p of actors.values()) await p.context().close();
  }
});
