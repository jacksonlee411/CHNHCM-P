import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { seed, signIn } from './hire-fixture';
import { grantPay, postAwardFixture } from './compensation214-support';
import { seed308 } from './staffing308-support';
import { addSecondaryPost, seedAward } from './payroll225-support';
import { settlementOperators, type IssuedGrant } from './payroll226-operators';
const month = '2025-07';
const day = month + '-01';
const year = Number(month.slice(0, 4));

async function call(page: Page, path: string, input?: object, key?: string) {
  const response = await request(page, input ? 'POST' : 'GET', '/api/v1/' + path, input, key ?? (input ? randomUUID() : undefined));
  expect(response.status, path + ' ' + (response.body.message ?? '')).toBe(200);
  return response.body;
}

export async function use045(page: Page, login: string) {
  await page.context().clearCookies();
  await signIn(page, login);
}

async function regularPost(page: Page, name: string, tag: string, dual: boolean) {
  await signIn(page);
  const arrival = '2024-01-01';
  const code = 'P' + tag;
  const grade = await seed308(page, 'grade', undefined, { code, date: arrival });
  const sample = await seed(page, true, arrival, { name, gradeId: grade.id, arrival, setupFrom: arrival });
  const purposePath = 'legal-entities/' + sample.employerId + '/purposes';
  for (const role of ['payroll', 'contribution', 'withholding']) {
    const old = await call(page, purposePath);
    await call(page, purposePath, {
      expectedVersion: old.version, row: { id: randomUUID(), role, kind: 'declaration', from: arrival, basis: '合成登记' }
    });
  }
  const { assignment } = await call(page, 'hires', {
    person: sample.id, employer: sample.employerId, department: sample.departmentId, job: sample.jobId, arrival, notice: '合成任职'
  });
  const root = 'assignments/' + assignment;
  const term = await call(page, root + '?businessAt=' + arrival);
  await call(page, root + '/grade-records', { expectedSourceVersion: term.sourceVersion, businessDate: arrival, grade: grade.id, notice: '合成职级' });
  const rate = await call(page, 'compensation/grade-rates', {
    action: 'CREATE', gradeId: grade.id, currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH', effectiveDate: arrival, changes: { form: 'RANGE', minimum: '2000', maximum: '15000', guidance: '8000' }
  });
  const basic = {
    id: randomUUID(), code: 'BASIC', name: '基本工资', nature: 'BASIC', method: 'GRADE_RATE', currency: 'CNY', frequency: 'MONTH', unit: 'PER_MONTH', precision: 2, rates: [{ gradeId: grade.id, rateId: rate.objectId }]
  };
  const plan = await call(page, 'compensation/plans', {
    action: 'CREATE', code, effectiveDate: arrival, changes: { name: '月薪' + code, scope: { mode: 'ENTERPRISE' }, components: [basic] }
  });
  const who = await call(page, 'session');
  grantPay(who.instanceId, who.subjectId, assignment, ['read', 'history', 'first', 'use']);
  const side = dual ? await addSecondaryPost(page, { ...sample, assignment }, day, grade.id) : undefined;
  await seedAward(page, assignment, plan.objectId, day, dual ? '12000' : '8000');
  if (side) await seedAward(page, side, plan.objectId, day, '8000');
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: basic.id, purpose: 'BASE_PAY', item: 'BASIC', from: arrival, frequency: 'MONTH', factor: 1, expectedRevision: ''
  });
  return { ...sample, assignment, side };
}
// The manager and actor must be separate browser contexts in the same temporary instance.
// All new tax and contribution facts go through the public commands of the assigned duty.

export async function regular045(manager: Page, actor: Page, name: string, dual = false) {
  const until = dual ? '2025-09-01' : '2025-08-01';
  const tag = randomUUID().slice(0, 7);
  const post = await regularPost(manager, name, tag, dual);
  const { id: personId, assignment: assignmentId, employerId: authorityId } = post;
  const definitionId = dual ? (await call(manager, 'payroll/definitions', {
    code: 'P' + tag, name: '本例月薪' + tag, frequency: 'MONTH', currency: 'CNY', runType: 'REGULAR', from: '1900-01-01',
  })).id : undefined;
  const group = await call(manager, 'payroll/groups', { definitionId, code: 'R' + tag, name: '常规工资 ' + tag, employerId: authorityId, from: day, basis: 'CALENDAR', payDay: 25 });
  const path = 'payroll/assignments/' + assignmentId;
  await call(manager, path + '/membership', { from: day, basis: '合成聘任通知', shares: [{ groupId: group.id, percent: '100' }] });
  const calendar = await call(manager, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  await call(manager, path + '/recover', {});
  const groups = [group], calendars = [calendar];
  const element = randomUUID();
  if (post.side) {
    const sidePath = 'payroll/assignments/' + post.side;
    const sideGroup = await call(manager, 'payroll/groups', { definitionId, code: 'S' + tag, name: '兼岗工资 ' + tag,
      employerId: authorityId, from: day, basis: 'CALENDAR', payDay: 25 });
    groups.push(sideGroup);
    await call(manager, sidePath + '/membership', { from: day, basis: '兼岗聘任', shares: [{ groupId: sideGroup.id, percent: '100' }] });
    for (const period of [month, '2025-08']) {
      for (const g of groups) {
        if (period !== month || g !== group) calendars.push(await call(manager, 'payroll/member-calendars',
          { groupId: g.id, month: period, payDate: '' }));
      }
    }
    await call(manager, sidePath + '/recover', {});
  }
  // Keep the exact management receipts in memory for targeted revocation.
  const grants: Record<'payroll' | 'bank' | 'cost' | 'social' | 'tax' | 'income', IssuedGrant[]> = {
    payroll: [], bank: [], cost: [], social: [], tax: [], income: [],
  };
  const publisher: IssuedGrant[] = [];
  const duties = await settlementOperators(
    manager, post, tag, dual ? ['payroll', 'bank', 'cost', 'publisher'] : ['payroll', 'bank', 'cost'], async (_key, work) => work(),
    (duty, item) => {
      if (duty === 'payroll' || duty === 'bank' || duty === 'cost') grants[duty].push(item);
      if (duty === 'publisher') publisher.push(item);
    }, dual,
  );
  const { instanceId } = await call(manager, 'session');
  const admin = async (body: object) => (await call(manager, 'access/commands', { ...body, instanceId, requestId: randomUUID() })).target as string;
  async function authorizeRules() {
    const subject = grants.payroll[0].subject;
    const issue = async (action: string, readFields: string[], writeFields: string[], scope: typeof group) => {
      const role = await admin({
        operation: 'role.add', version: { kind: 'role', name: action + '-' + randomUUID(), effectiveOn: '1900-01-01', actions: [action] },
        newScope: { kind: 'scope', name: '本组计薪归属', targetKind: 'payroll_attribution', targetId: instanceId },
        newFields: { kind: 'fields', name: '本组计薪字段', readFields, writeFields },
      });
      await admin({ operation: 'grant.issue', subject, source: 'duty', role, configId: role,
        attribution: { payer: { id: authorityId }, definition: { id: scope.definitionId }, groups: [{ id: scope.id }] } });
    };
    for (const g of groups) {
      await issue('payroll.accumulator.read', ['amount'], [], g);
      await issue('payroll.rule.read', ['payrollRule'], [], g);
      await issue('payroll.rule.maintain', [], ['payrollRule'], g);
    }
    await issue('payroll.input.read', ['inputTarget', 'inputOperation', 'inputAmount'], [], group);
    await issue('payroll.input.submit', [], ['inputOperation', 'inputAmount'], group);
    await use045(actor, duties.payroll!);
    await call(actor, 'payroll/rules', { action: 'create', definitionId: group.definitionId, from: '2025-08-01',
      elements: [{ id: element, code: 'ADD08', name: '八月独立定额', method: 'FIXED', proration: 'NONE', amount: '2000', months: [12] }] });
  }
  if (dual) {
    const publish = grants.payroll.find(g => g.actions.includes('payroll.publish'))!;
    expect(publish.actions).toEqual(['payroll.publish']);
    const subject = publisher[0].subject;
    expect(subject).not.toBe(publish.subject);
    await admin({ operation: 'grant.revoke', subject: publish.subject, id: publish.grant, revision: 1 });
    const grant = await admin({ operation: 'grant.issue', source: 'duty', subject, ...publish.binding });
    grants.payroll.splice(grants.payroll.indexOf(publish), 1);
    publisher.push({ ...publish, subject, grant });
    await authorizeRules();
  }
  async function create(code: 'tax' | 'social' | 'income', label: string, login = code + '045-' + tag) {
    const subject = await admin({ operation: 'account.create', owner: instanceId, login, displayName: label, password: 'admin1234567' });
    return { code, login, subject };
  }
  const tax = await create('tax', '个税经办人');
  const social = await create('social', '参缴经办人');
  const income = await create('income', '所得确认人');
  async function grant(who: Awaited<ReturnType<typeof create>>, targetKind: string, targetId: string, action: string, readFields: string[] = [], writeFields: string[] = []) {
    const personal = ['contribution_account', 'tax_withholding'].includes(targetKind);
    const role = await admin({
      operation: 'role.add',
      version: { kind: 'role', name: action + ' ' + tag, effectiveOn: '1900-01-01', actions: [action] },
      newScope: {
        kind: 'scope', name: '范围 ' + tag, targetKind, targetId, statutoryAt: day, ...(personal ? { statutoryPersonId: personId } : {})
      },
      newFields: { kind: 'fields', name: '字段 ' + tag, readFields, writeFields }
    });
    const grant = await admin({ operation: 'grant.issue', subject: who.subject, source: 'duty', role, configId: role });
    grants[who.code].push({ subject: who.subject, grant, actions: [action], targetId });
  }
  async function pick(domain: string, purpose: string, id: string, extra: Record<string, string> = {}) {
    const query = new URLSearchParams({ purpose, businessAt: day, ...extra });
    const list = await call(actor, domain + '/choices?' + query);
    const item = list.items.find((v: {
      id: string;
    }) => v.id === id);
    expect(item, '缺少获权选择 ' + domain + ' ' + purpose).toBeTruthy();
    return item.sourceVersion as string;
  }
  await grant(social, 'contribution_principal', authorityId, 'contribution.setup.read', ['contributionSetup']);
  await grant(social, 'contribution_principal', authorityId, 'contribution.setup', [], ['contributionSetup']);
  await use045(actor, social.login);
  const purposeVersion = await pick('contribution', 'principal', authorityId);
  const employerPurposeVersion = await pick('contribution', 'employer', authorityId);
  const enrollmentRevisions: string[] = [];
  const accounts: string[] = [];
  const socialFact = (kind: string, value: object, master = false) => call(actor, 'contribution/' + kind, {
    action: 'create', authorityId, from: day, until, ...(master ? { purposeVersion } : {}), ...value,
  });
  for (const scheme of ['social', 'housing']) {
    const housing = scheme === 'housing';
    const account = await socialFact('accounts', {
      account: {
        employerId: authorityId, employerPurposeVersion, region: 'SH', scheme, code: (housing ? 'H' : 'S') + tag, name: housing ? '公积金' : '社保', unitBps: housing ? 500 : 20
      }
    }, true);
    accounts.push(account.id);
    await grant(social, 'contribution_account', account.id, 'contribution.read', ['contributionBasis', 'contributionEmployerAmount']);
    await grant(social, 'contribution_account', account.id, 'contribution.enroll', [], ['contributionBasis']);
    await grant(social, 'contribution_account', account.id, 'contribution.determine');
    const assignmentSource = await pick('contribution', 'assignment', assignmentId, { accountId: account.id, personId, assignmentId });
    for (const [kind, employeeBps, employerBps] of [
      ['pension', 800, 1600], ['medical', 200, 900], ['unemployment', 50, 50], ['injury', 0, 20], ['housing', 500, 500]
    ] as const) {
      if ((kind === 'housing') !== housing)
        continue;
      await socialFact('policies', {
        policy: {
          kind, region: 'SH', published: day, reference: '合成参数 ' + kind, lowerCents: housing ? 269000 : 738400, upperCents: 3692100, employeeBps, employerBps
        }
      }, true);
      const enrollment = await socialFact('enrollments', {
        enrollment: {
          accountId: account.id, accountVersion: account.revision, personId, assignmentId, assignmentSource, kind, eligibility: 'enrolled', incomeYear: year - 1, declaredCents: 1000000
        }
      });
      enrollmentRevisions.push(enrollment.revision);
      if (employeeBps) for (const paid of dual ? [month, '2025-08'] : [month])
        await socialFact('proofs', {
          from: paid + '-01', until: paid === month ? '2025-08-01' : '2025-09-01',
          proof: {
            enrollmentId: enrollment.id, enrollmentVersion: enrollment.revision, origin: 'synthetic', eventId: randomUUID(), lineId: kind, sourceVersion: randomUUID(), status: 'paid', businessDay: paid + '-23', amountCents: employeeBps * 100
          }
        });
    }
  }
  await grant(tax, 'tax_principal', authorityId, 'tax.setup.read', ['taxSetup']);
  await grant(tax, 'tax_principal', authorityId, 'tax.setup', [], ['taxSetup']);
  await use045(actor, tax.login);
  const taxVersion = await pick('tax', 'principal', authorityId);
  const taxFact = (kind: string, value: object, master = false) => call(actor, 'tax/' + kind, {
    action: 'create', authorityId, from: year + '-01-01', until: (year + 1) + '-01-01', ...(master ? { purposeVersion: taxVersion } : {}), ...value,
  });
  const registration = await taxFact('registrations', { registration: { region: 'SH', registrationNo: 'T' + tag } }, true);
  const { scopeId } = registration;
  async function identityCorrector() {
    const operator = await create('tax', '扣缴身份更正经办人', 'correct045-' + tag);
    await grant(operator, 'tax_withholding', scopeId, 'tax.read', ['taxBasis']);
    await grant(operator, 'tax_withholding', scopeId, 'tax.correct', [], ['taxBasis']);
    return operator.login;
  }
  for (const who of [tax, income])
    await grant(who, 'tax_withholding', scopeId, 'tax.read', ['taxBasis']);
  await grant(tax, 'tax_withholding', scopeId, 'tax.identity', [], ['taxBasis']);
  await grant(tax, 'tax_withholding', scopeId, 'tax.opening', [], ['taxOpening']);
  await grant(tax, 'tax_withholding', scopeId, 'tax.evaluate');
  await grant(income, 'tax_withholding', scopeId, 'tax.recognize');
  await taxFact('identities', {
    scopeId, personId, identity: {
      assignmentId, registrationRevision: registration.revision, residence: 'resident', expenseMethod: 'monthly', evidence: '合成身份'
    }
  });
  const brackets = [
    [3600000, 300, 0], [14400000, 1000, 252000], [30000000, 2000, 1692000], [42000000, 2500, 3192000], [66000000, 3000, 5292000], [96000000, 3500, 8592000], [0, 4500, 18192000]
  ].map(([upperCents, rateBps, quickCents]) => ({ upperCents, rateBps, quickCents }));
  await taxFact('policies', {
    scopeId, policy: { region: 'SH', published: year + '-01-01', reference: '合成税率', monthlyExpenseCents: 500000, brackets }
  }, true);
  await taxFact('deductions', {
    scopeId, personId, deduction: {
      category: 'none', item: 'none', beneficiary: personId, proofId: 'NONE', proofRevision: '1', shareBps: 10000, monthlyCents: 0
    }
  });
  const opening = await taxFact('opening-balances', { scopeId, personId, opening: dual ? {
    origin: 'TAX06-' + tag, noPrior: false, throughMonth: '2025-06',
    months: Array.from({ length: 6 }, (_, i) => ({
      month: '2025-0' + (i + 1), sourceLine: String(i + 1), employed: true, incomeCents: 800000, exemptCents: 0,
      expensesCents: 500000, specialCents: 155000, additionalCents: 0, otherCents: 0, reliefCents: 0, withheldCents: 4350,
    })),
  } : { origin: 'FIRST-' + tag, noPrior: true, months: [] } });
  await use045(actor, social.login);
  return {
    post, personId, authorityId, assignmentId, periodId: calendar.periodId, group, month, plannedPaymentDate: month + '-25', enrollmentRevisions, accounts, scopeId, ledgerId: opening.ledgerId, openingRevision: opening.revision,
    grants, identityCorrector, calendars, groups, element, instanceId, publisher, publisherLogin: duties.publisher,
    logins: {
      payroll: duties.payroll!, bank: duties.bank!, cost: duties.cost!, tax: tax.login, social: social.login, income: income.login
    }
  };
}
