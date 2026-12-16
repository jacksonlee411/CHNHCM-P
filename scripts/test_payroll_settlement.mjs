import { readableBasis } from '../apps/web/src/features/payroll/statutoryOriginal.ts';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { amountInput, cents, yuan, hundredths } from '../apps/web/src/features/payroll/settlementAmount.ts';
import { matchesOriginal, receiptMatches } from '../apps/web/src/features/payroll/regularReceipt.ts';
import { regularChannel, regularSubmission } from '../apps/web/src/features/payroll/regularSubmission.ts';
import { regularMenu, regularEntries } from '../apps/web/src/features/payroll/regularMenu.ts';
import { SettlementKeys } from '../apps/web/src/features/payroll/settlementKeys.ts';
import { paymentLineFor, settlementTarget, selectDeskRow, selectSettlement } from '../apps/web/src/features/payroll/settlementTarget.ts';

const common = 'assignment=J1&month=2025-08';
const desk = common + '&period=G1-08';
const parse = query => settlementTarget(new URLSearchParams(query));

test('工作台、任职及原件书签按原目标分流，保留可独立重开的旧号', () => {
  for (const query of [desk, desk + '&task=results&result=R08&candidate=C08',
    desk + '&task=payment&result=R08', desk + '&task=cost&result=R08A',
    ...['attendance', 'absence', 'tax', 'contribution'].flatMap(task =>
      [common + '&task=' + task, desk + '&task=' + task + '&revision=old'])]) {
    const target = parse(query);
    assert.equal(target.invalidTarget, false, query);
    assert.equal(target.invalidOriginal, false, query);
    assert.equal(target.assignmentId, 'J1');
    assert.equal(target.month, '2025-08');
    assert.equal(target.revision, query.includes('revision') ? 'old' : undefined);
  }
});

test('岗期、任务、结果或候选不唯一时不选择第一项，错误修订不转入编辑', () => {
  for (const suffix of ['&assignment=J2','&assignment=J1','&period=G2-08','&month=2025-07',
    '&task=tax&task=contribution','&task=unknown','&result=R08&result=R08A',
    '&candidate=C08&candidate=C08','&candidate=','&result=','&revision=old',
    '&task=tax&candidate=C08','&task=contribution&result=R08','&task=payment','&task=cost']) {
    assert.equal(parse(desk + suffix).invalidTarget, true, suffix);
  }
  for (const query of ['month=2025-08&task=tax', common, 'assignment=J1&task=contribution',
    'assignment=J1&month=2025-13&task=tax', 'assignment=J1&month=8&task=absence']) {
    assert.equal(parse(query).invalidTarget, true, query);
  }
  for (const task of ['attendance', 'absence', 'tax', 'contribution']) {
    for (const suffix of ['revision=', 'revision=%20', 'revision=old&revision=next']) {
      const target = parse(common + '&task=' + task + '&' + suffix);
      assert.equal(target.invalidOriginal, true);
      assert.equal(target.invalidTarget, false);
    }
  }
  assert.equal(parse(common + '&task=attendance&task=tax').invalidWorktimeTarget, true);
});

test('同额倒序付款在原请求内按原行连接，缺失、歧义、异属不挂行', () => {
  const main = { id: 'L1', assignmentId: 'J1', cents: 800000 };
  const side = { id: 'L2', assignmentId: 'J2', cents: 800000 };
  const request = { resultId: 'R08', lines: [side, main] };
  assert.equal(paymentLineFor(request, { lineId: 'L1', resultId: 'R08' }), main);
  assert.equal(paymentLineFor(request, { lineId: 'L2' }), side);
  for (const observation of [{}, { lineId: 'unknown' }, { lineId: 'L1', resultId: 'R08A' }]) {
    assert.equal(paymentLineFor(request, observation), undefined);
  }
  assert.equal(paymentLineFor({ ...request, lines: [main, main] }, { lineId: 'L1' }), undefined);
  assert.equal(paymentLineFor({ resultId: 'R08A', lines: [{ ...main, id: 'L3', cents: 182800 }] },
    { lineId: 'L1' }), undefined);
});

test('同人同额的多版结果须明选，错岗期、失效或重复编号不能回退', () => {
  const a = { id: 'R08', periodId: 'G1-08', month: '2025-08' };
  const b = { ...a, id: 'R08A' };
  const pick = (rows, id) => selectSettlement(rows, id, a.periodId, a.month);
  assert.equal(pick([a], null), a);
  assert.equal(pick([b, a], a.id), a);
  for (const [rows, id] of [[[a, a], a.id], [[a, b], null], [[a, b], 'R07'], [[], null],
    [[{ ...a, month: '2025-07' }], a.id], [[{ ...a, periodId: 'G2-08' }], a.id]]) {
    assert.equal(pick(rows, id), undefined);
  }
});

test('封存重读只认本次已呈现的原号，撤权后须重选，显式原件和新回执另核', () => {
  const a = { id: 'R1', periodId: 'P', month: '2025-08', netCents: 182800 };
  const b = { ...a, id: 'R2' };
  const pick = (rows, shown, requested) => selectDeskRow(rows, requested, shown, a.periodId, a.month);
  assert.equal(pick([a, b]), undefined);
  const first = pick([a]).id;
  assert.equal(first, 'R1');
  for (const rows of [undefined, [], [b], [a, a], [{ ...a, month: '2025-09' }], [{ ...a, periodId: 'B' }]]) {
    assert.equal(pick(rows, first), undefined);
  }
  const fresh = { ...a, netCents: 183400 };
  assert.equal(pick([b, fresh], first), fresh);
  assert.equal(pick([b], null), undefined);
  assert.equal(pick([b, a], null, 'R1'), a);
  assert.equal(pick([a], first, 'R2'), undefined);
  assert.equal(pick([a, b], first, 'R2'), b);
  assert.equal(pick([b]), b);
});

test('零、缺金额及不安全整数分不能混用，最大金额展示与更正不损分', () => {
  assert.equal(yuan(0), '0.00 元');
  assert.equal(yuan(-1), '-0.01 元');
  assert.equal(yuan(1804650), '18,046.50 元');
  assert.equal(yuan(182800), '1,828.00 元');
  assert.equal(amountInput(Number.MAX_SAFE_INTEGER), '90071992547409.91');
  assert.equal(cents(-Number.MAX_SAFE_INTEGER), '-90,071,992,547,409.91');
  for (const omitted of [null, undefined, false, '0', 0.1, NaN, Number.MAX_SAFE_INTEGER + 1]) {
    assert.equal(yuan(omitted), '金额待核');
    assert.equal(amountInput(omitted), '');
  }
});

test('原请求查回核动作、原号、版本及可见归属，公共动作仍按域与对象区分', () => {
  const expected = { kind: 'assessment', action: 'determine', id: 'J1', accountId: 'U1-S',
    assignmentId: 'J1', personId: 'P1', month: '2025-07' };
  const original = { kind: 'assessment', id: 'J1', revision: 'A1' };
  const receipt = { requestId: 'req1', original, action: 'determine' };
  const check = value => receiptMatches('contribution', 'req1', value, expected);
  assert.equal(check(receipt), true);
  assert.equal(check({ ...receipt, personId: 'P1', month: '2025-07' }), true);
  for (const patch of [{ requestId: 'req2' }, { original: null }, { action: 'reassess' }, { action: 'evaluate' },
    { accountId: 'U1-H' }, { personId: 'P2' }, { assignmentId: 'J2' }, { month: '2025-08' },
    ...[{ id: 'J2' }, { revision: '' }, { kind: 'constructor' }].map(value => ({ original: { ...original, ...value } }))]) {
    assert.equal(check({ ...receipt, ...patch }), false);
  }
  assert.equal(receiptMatches('tax', 'req1', receipt), false);
  assert.equal(receiptMatches('payroll', 'req1', { ...receipt, original: { ...original, kind: 'proposal' },
    action: 'create' }), true);
  assert.equal(matchesOriginal(original, { ...original, revision: 'A2' }), false);
  assert.equal(matchesOriginal(original, { ...original }), true);
});

function exerciseSubmission(send, lookup, storage = new Map()) {
  const target = { kind: 'assessment', action: 'evaluate', assignmentId: 'J1' };
  const owner = { instanceId: 'demo', subjectId: 'T' };
  const events = new EventTarget();
  const platform = () => ({ events, storage: {
    getItem(key) { return storage.get(key) ?? null; },
    setItem(key, value) { storage.set(key, value); },
  } });
  const channel = regularChannel('tax', owner, target, platform);
  let visit = 1;
  const ports = {
    domain: 'tax', owner, target, send, lookup,
    current: () => { const issued = visit; return () => visit === issued; },
    changed() {}, definitive: error => error.status === 409,
  };
  return { ...regularSubmission(ports, channel), storage, leave: () => visit++, ports, platform };
}
const approved = requestId => ({ requestId, assignmentId: 'J1', action: 'evaluate',
  original: { kind: 'assessment', id: 'T1', revision: 'T1' } });

test('断联已提交只自动查一次，核对同号回执后不再重送', async () => {
  const ids = [];
  const s = exerciseSubmission(async (_, id) => { ids.push(id); throw Error(); },
    async id => { ids.push(id); return approved(id); });
  await s.flow.submit({ proposal: 'R08', amount: 800000 });
  assert.equal(s.flow.saved, true);
  assert.equal(s.flow.attempt, undefined);
  assert.deepEqual(s.channel.read(), []);
  assert.equal((await s.flow.submit({})).kind, 'ignored');
  assert.deepEqual(ids, [ids[0], ids[0]]);
  s.unsubscribe();
});

test('查无回执仍待查，手查与重送互斥，重送严格沿用原键、原载', async () => {
  const sent = [], lookups = [];
  const hold = Promise.withResolvers();
  const s = exerciseSubmission(async (body, id) => {
    sent.push([body, id]);
    if (sent.length === 1) throw Error();
    return approved(id);
  }, async id => {
    lookups.push(id);
    if (lookups.length === 2) await hold.promise;
    throw { status: 404 };
  });
  const command = { proposal: 'R08', amount: 800000 };
  await s.flow.submit(command);
  command.amount = 100;
  const [ref] = s.channel.read();
  assert.equal(s.flow.unknown, true);
  assert.equal(s.flow.saved, false);
  assert.equal(lookups.length, 1);
  const checking = s.check(ref);
  assert.equal((await s.flow.submit(command)).kind, 'ignored');
  assert.equal(await s.check(ref), undefined);
  hold.resolve();
  await assert.rejects(checking);
  assert.equal((await s.flow.submit(command)).kind, 'saved');
  assert.deepEqual(sent, Array(2).fill([{ proposal: 'R08', amount: 800000 }, ref.submissionId]));
  assert.equal(lookups.length, 2);
  s.unsubscribe();
});

test('迟到响应和异属回执不改选，刷新只恢复最小引用，其他身份及域不承接', async () => {
  const hold = Promise.withResolvers();
  const s = exerciseSubmission(async (_, id) => { await hold.promise; return approved(id); },
    async id => ({ ...approved(id), assignmentId: 'J2' }));
  const posted = s.flow.submit({ amount: 800000, proof: 'receipt-1' });
  const [ref] = s.channel.read();
  s.leave();
  s.flow.clearPayload();
  hold.resolve();
  assert.equal((await posted).kind, 'ignored');
  assert.equal(s.flow.saved, false);
  assert.equal(s.flow.attempt, undefined);
  assert.deepEqual(Object.keys(ref).sort(), ['instanceRef', 'subjectRef', 'submissionId']);
  assert.equal(JSON.stringify([...s.storage]).includes('receipt-1'), false);
  assert.equal(JSON.stringify([...s.storage]).includes('800000'), false);
  await assert.rejects(s.check(ref));
  s.unsubscribe();
  const { owner, target } = s.ports;
  for (const [domain, actor] of [['payroll', owner], ['tax', { ...owner, subjectId: 'K' }],
    ['tax', { ...owner, instanceId: 'other' }]]) {
    assert.deepEqual(regularChannel(domain, actor, target, s.platform).read(), []);
  }
  const calls = [];
  const reopened = exerciseSubmission(async () => { throw Error(); },
    async id => { calls.push(id); return approved(id); }, s.storage);
  assert.deepEqual(reopened.channel.read(), [ref]);
  assert.deepEqual(calls, []);
  assert.equal((await reopened.check(ref)).requestId, ref.submissionId);
  assert.equal(reopened.flow.saved, false);
  assert.deepEqual(reopened.channel.read(), []);
  reopened.unsubscribe();
});

test('引用写失败不送出，明确业务冲突不报成功也不自动查回', async () => {
  for (const denied of [true, false]) {
    const storage = new Map();
    if (denied) storage.set = () => { throw Error(); };
    let writes = 0, reads = 0;
    const s = exerciseSubmission(async () => { writes++; throw { status: 409 }; },
      async () => { reads++; throw Error(); }, storage);
    assert.equal((await s.flow.submit({})).kind, 'failed');
    assert.equal(s.flow.saved, false);
    assert.equal(writes, denied ? 0 : 1);
    assert.equal(reads, 0);
    assert.deepEqual(s.channel.read(), []);
    s.unsubscribe();
  }
});

test('可见扣项、当前办理和原件权限分别判断，缺定位不能打开当前头', () => {
  const old = { assignmentId: 'J1', amountCents: 0, revision: 'old', region: '合成地区', evidence: '首版' };
  const visible = { ...old, canReadOriginal: true };
  for (const denied of [old, { amountCents: 0 }, { ...old, canReadOriginal: false },
    { ...visible, revision: '' }, { ...visible, assignmentId: undefined }]) {
    assert.equal(readableBasis(denied), undefined);
  }
  assert.deepEqual(readableBasis(visible), {
    assignment: 'J1', revision: 'old', region: '合成地区', evidence: '首版',
  });
});

test('工资下三域及配置与人员分开，不借另一域、缺键、未交付页或办理权展示', () => {
  const all = Object.keys(regularMenu);
  const access = (...names) => ({ capabilities: Object.fromEntries(names.map(name => [name, { allowed: true }])) });
  const scope = { tax: access('tax.setup.read', 'recognize'), contribution: access('contribution.read') };
  const entries = (area, delivered = all) => regularEntries(scope, delivered, area).map(item => item.label);
  assert.equal(new Set(Object.values(regularMenu).map(item => item.path)).size, all.length);
  assert.deepEqual(entries('工资核算'), []);
  assert.deepEqual(entries('个税扣缴'), ['扣缴义务人登记', '税务规则']);
  assert.deepEqual(entries('参缴'), ['参保与缴存登记', '参缴义务']);
  assert.deepEqual(entries('参缴', ['accounts', 'obligations']), ['参缴义务']);
  scope.tax = access('tax.read');
  scope.contribution = undefined;
  assert.deepEqual(entries('参缴'), []);
  assert.deepEqual(entries('个税扣缴'), ['税收身份', '个税扣除信息', '税务累计账', '税务评估', '所得确认']);
  scope.tax.capabilities['tax.read'].allowed = false;
  assert.deepEqual(entries('个税扣缴'), []);
});

test('旧候选丢包后重读失败不换请求号，其他请求完成不清除此号', async () => {
  const keys = new SettlementKeys();
  const first = await keys.identify('prepare-P1');
  assert.equal(first.retry, false);
  const different = await keys.identify('prepare-P2');
  assert.notEqual(first.key, different.key);
  different.settle();
  const retry = await keys.identify('prepare-P1');
  assert.equal(retry.retry, true);
  assert.equal(retry.key, first.key);
  retry.settle();
  const next = await keys.identify('prepare-P1');
  assert.notEqual(next.key, first.key);
  first.settle();
  assert.equal((await keys.identify('prepare-P1')).key, next.key);
});

test('元、百分数按十进制精确往返，缺值不补零，超精度不舍入', () => {
  for (const n of [0, -1, 20, 100, 101, 155000, Number.MAX_SAFE_INTEGER, Number.MIN_SAFE_INTEGER]) {
    assert.equal(hundredths(amountInput(n), '金额'), n);
  }
  assert.equal(hundredths(' 0.2 ', '比例'), 20);
  assert.equal(hundredths('5', '比例'), 500);
  for (const text of ['', '  ', '1.004', '90071992547409.92', '1e3', '--20', '1.']) {
    assert.throws(() => hundredths(text, '金额'), /金额/);
  }
});

import { sourceChanged, sourceDraft, sourceCommand } from '../apps/web/src/features/payroll/sourceFields.ts';

test('更正保留来源及原修订，删除只传原号，不把字段或期初金额写进删除命令', () => {
  const account = { employerId: 'payer', employerPurposeVersion: 'e1', scheme: 'social', unitBps: 20, region: 'SH', code: 'A', name: '账户' };
  const original = { id: 'a', revision: 'v1', authorityId: 'p', purposeVersion: 'v9', from: '2025-07-01', account };
  const draft = sourceDraft('accounts', original);
  assert.equal(draft.values.unitBps, '0.20');
  draft.values.name = '新账户';
  assert.deepEqual(sourceCommand('accounts', draft, original), {
    action: 'correct', id: 'a', expectedRevision: 'v1', authorityId: 'p', purposeVersion: 'v9',
    from: '2025-07-01', until: undefined, account: { ...account, name: '新账户' },
  });
  assert.deepEqual(sourceCommand('accounts', draft, original, true), { action: 'delete', id: 'a', expectedRevision: 'v1' });
  assert.equal(sourceDraft('accounts').values.from, '1900-01-01');
  assert.equal(sourceDraft('enrollments').values.from, undefined);
  assert.equal(original.account.name, '账户');
});

test('更正只比较实际提交值，未完成金额仍防丢失', () => {
  const original = { id: 'a', revision: 'v1', from: '1900-01-01',
    policy: { monthlyExpenseCents: 500000, brackets: [{ upperCents: 100, rateBps: 300, quickCents: 0 }] } };
  const initial = sourceDraft('taxPolicies', original);
  const draft = structuredClone(initial);
  const changed = () => sourceChanged('taxPolicies', initial, draft, original);
  draft.values.until = '';
  draft.values.monthlyExpenseCents = '5000';
  draft.lines[0].values.rateBps = '3.0';
  assert.equal(changed(), false);
  draft.values.monthlyExpenseCents = '5000.';
  assert.equal(changed(), true);
  draft.values.monthlyExpenseCents = '5000.01';
  assert.equal(changed(), true);
  draft.values.monthlyExpenseCents = '5000.00';
  draft.values.until = '2027-01-01';
  assert.equal(changed(), true);
  draft.values.until = '';
  assert.equal(changed(), false);
  draft.lines[0].values.quickCents = '0.01';
  assert.equal(changed(), true);
});

test('期初切回无发生额不发送隐藏月份，新建清空可选值恢复初态', () => {
  const original = { id: 'b', revision: 'v2', opening: { origin: '原表', noPrior: true, months: [] } };
  const initial = sourceDraft('openings', original);
  const draft = structuredClone(initial);
  draft.values.noPrior = 'false';
  draft.values.throughMonth = '2025-07';
  draft.lines.push({ values: {}, uses: [] });
  assert.equal(sourceChanged('openings', initial, draft, original), true);
  draft.values.noPrior = 'true';
  assert.equal(sourceChanged('openings', initial, draft, original), false);
  const empty = sourceDraft('registrations');
  const filled = structuredClone(empty);
  filled.values.until = '';
  assert.equal(sourceChanged('registrations', empty, filled), false);
  filled.values.from = '';
  assert.equal(sourceChanged('registrations', empty, filled), true);
});

test('按月往返税务期初，明确无前额与缺失金额分开，保留扣除使用修订', () => {
  const opening = {
    origin: '期初清单', noPrior: false, throughMonth: '2025-06',
    months: [{ month: '2025-06', sourceLine: 'L1', employed: false, incomeCents: 10001,
      exemptCents: 0, expensesCents: 0, specialCents: 0, additionalCents: 100, otherCents: 0, reliefCents: 0, withheldCents: 0,
      uses: [{ revision: 'D1', amountCents: 100, shareBps: 5000 }] }],
  };
  const original = { id: 't', revision: 'v1', scopeId: 's', personId: 'p', from: '2025-01-01', opening };
  const draft = sourceDraft('openings', original);
  assert.deepEqual(sourceCommand('openings', draft, original).opening, opening);
  draft.lines[0].values.withheldCents = '';
  assert.throws(() => sourceCommand('openings', draft, original), /已预扣税额/);
  draft.values.noPrior = 'true';
  assert.deepEqual(sourceCommand('openings', draft, original).opening, { origin: '期初清单', noPrior: true, months: [] });
});

import { sourceLocation } from '../apps/web/src/features/payroll/sourceLocation.ts';

test('来源原件仅传定位号，返回保留原日期、历史及页码，拒绝缺修订和歧义原号', () => {
  const ref = { id: crypto.randomUUID(), revision: crypto.randomUUID() };
  const list = 'businessAt=2025-08-01&history=1&page=2';
  const link = sourceLocation(new URLSearchParams(list)).original(ref);
  const detail = sourceLocation(new URLSearchParams(link));
  assert.deepEqual(detail.ref, ref);
  assert.equal(detail.list.toString(), list);
  const scoped = list + '&enrollment=' + ref.id + '&enrollmentVersion=' + ref.revision;
  assert.equal(sourceLocation(new URLSearchParams(scoped)).invalid, true);
  const proof = sourceLocation(new URLSearchParams(scoped), true);
  assert.deepEqual(proof.enrollment, ref);
  assert.equal(sourceLocation(new URLSearchParams(proof.original(ref)), true).list.toString(), scoped);
  for (const bad of [list + '&enrollment=' + ref.id, scoped + '&enrollment=' + ref.id, scoped + '0'])
    assert.equal(sourceLocation(new URLSearchParams(bad), true).invalid, true);
  for (const bad of [list + '&id=' + ref.id, list + '&revision=' + ref.revision, link + '&id=' + ref.id,
    link + '&page=1', link + '&unknown=1', link + '&history=0', 'id=x&revision=y', 'page=2.5']) {
    const result = sourceLocation(new URLSearchParams(bad));
    assert.equal(result.invalid, true);
    assert.equal(result.ref, undefined);
  }
});

import { checkAccount } from '../apps/web/src/features/payroll/contributionTarget.ts';

test('单账户查询核原月、人员、每一行及指定原件，禁止在同人其他账户和月份中命中', () => {
  const selected = { accountId: '社保', personId: '甲', month: '2025-08' };
  const original = { id: '养老', revision: 'V1' };
  const item = { ...original, accountId: '社保', assignmentId: 'J1' };
  const view = { ...selected, items: [item] };
  assert.equal(checkAccount(view, selected, original), view);
  for (const changed of [{ accountId: '公积金' }, { personId: '乙' }, { month: '2025-07' },
    { items: [item, { ...item, accountId: '公积金' }] }, { items: [] },
    { items: [{ ...item, revision: 'V2' }] }, { items: [{ ...item, id: '医疗' }] }]) {
    assert.throws(() => checkAccount({ ...view, ...changed }, selected, original), /核对/);
  }
});

test('参缴扣收只在单件按前件次序读取，省略、空组、承继、反向和整件错链分别验证', () => {
  const id = () => crypto.randomUUID();
  const selected = { accountId: id(), personId: id(), month: '2025-08' };
  const item = { kind: 'pension', accountId: selected.accountId, id: id(), revision: id(), assignmentId: id() };
  const one = { ...selected, items: [item] };
  const lines = ['pension', 'medical', 'unemployment', 'injury', 'housing'].map((kind, i) => ({
    kind, obligationId: i ? id() : item.id, revision: i ? id() : item.revision, assignmentId: item.assignmentId,
    allocationId: i === 3 ? undefined : id(), carried: false,
    deltaCents: [80000, 20000, 5000, 0, 50000][i], monthCents: [80000, 20000, 5000, 0, 50000][i],
  }));
  const head = { eventId: id(), assessmentRevision: id(), lines, status: 'valid', reversal: false,
    deltaCents: 155000, monthCents: 155000 };
  const next = { ...head, eventId: id(), previousEventId: head.eventId, deltaCents: 0,
    lines: lines.map(row => ({ ...row, deltaCents: 0, carried: !!row.allocationId })) };
  const reversal = { ...next, eventId: id(), previousEventId: next.eventId, reversal: true };
  for (const view of [one, { ...one, payrollCollections: [] },
    { ...one, payrollCollections: [head, { ...next, status: 'invalid' }, reversal] }]) {
    assert.equal(checkAccount(view, selected, item), view);
    if ('payrollCollections' in view) assert.throws(() => checkAccount(view, selected));
  }
  for (const payrollCollections of [null, {}, [next], [head, head], [head, reversal], [head, next, next],
    ...[{ status: 'pending' }, { status: undefined }, { assessmentRevision: '' }, { reversal: 0 },
      { deltaCents: 0.5 }, { lines: lines.slice(1) }, { lines: [...lines.slice(1), lines[1]] },
      { lines: [{ ...lines[0], kind: 'housing' }, ...lines.slice(1)] },
      { lines: [{ ...lines[0], obligationId: id() }, ...lines.slice(1)] },
      { lines: [{ ...lines[0], assignmentId: '' }, ...lines.slice(1)] }].map(change => [head, { ...next, ...change }])])
    assert.throws(() => checkAccount({ ...one, payrollCollections }, selected, item));
  for (const items of [[item, item], [{ ...item, assignmentId: undefined }]])
    assert.throws(() => checkAccount({ ...one, items }, selected, item));
});

import { originalPayment } from '../apps/web/src/features/payroll/settlementTarget.ts';

test('按同一结果和原请求查支付行，等额、倒序、撤回与其他请求不能串行', () => {
  const j1 = { id: 'J1', cents: 1000 }, j2 = { id: 'J2', cents: 1000 };
  const request = { id: 'Q1', resultId: 'R07', lines: [j2, j1] };
  const bank = { resultId: 'R07', records: [request] };
  const select = b => originalPayment(b, 'R07', 'Q1', 'J1');
  assert.equal(select(bank).line, j1);
  assert.equal(select(bank).request, request);
  for (const records of [[{ ...request, id: 'Q2' }], [request, request], [{ ...request, resultId: 'R08' }],
    [{ ...request, lines: [j2] }], [{ ...request, lines: [j1, j1] }]]) {
    assert.equal(select({ ...bank, records }), undefined);
  }
  assert.equal(select({ ...bank, resultId: 'R08A' }), undefined);
});

import { canCreateSource, changePick, choiceValues, stages } from '../apps/web/src/features/payroll/sourceSelection.ts';

test('获权选择逐级失效，参缴声明与雇主分开，拒绝缺少明确动作的首办', () => {
  const make = (kind, id) => ({ kind, id, sourceVersion: id + '-v', capabilities: { create: { allowed: true } } });
  const principal = make('principal', '责任主体'), employer = make('employer', '用人单位');
  assert.equal(canCreateSource('accounts', { principal }), false);
  assert.equal(canCreateSource('accounts', { principal, employer }), true);
  assert.equal(canCreateSource('accounts', { principal: { ...principal, capabilities: {} }, employer }), false);
  const account = choiceValues({ principal, employer });
  assert.equal(account.employerId, employer.id);
  assert.equal(account.authorityId, principal.id);
  assert.equal(account.purposeVersion, principal.sourceVersion);
  assert.equal(account.employerPurposeVersion, employer.sourceVersion);
  const same = { ...employer, id: principal.id };
  assert.equal(choiceValues({ principal, employer: same }).employerPurposeVersion, employer.sourceVersion);
  assert.equal(canCreateSource('accounts', { principal, employer: { ...same, sourceVersion: undefined } }), false);
  const picks = {
    account: { ...make('account', '社保'), revision: 'v1', authorityId: 'A' },
    person: make('person', '甲'), assignment: { ...make('assignment', '主岗'), personId: '甲', accountId: '社保' },
  };
  assert.equal(canCreateSource('enrollments', { ...picks, person: make('person', '乙') }), false);
  assert.equal(canCreateSource('enrollments', { ...picks, account: { ...picks.account, revision: undefined } }), false);
  assert.equal(canCreateSource('enrollments', picks), true);
  assert.deepEqual(changePick(stages.enrollments, picks, 'account', make('account', '公积金')), { account: make('account', '公积金') });
  assert.deepEqual(changePick(stages.enrollments, picks, 'person', make('person', '乙')), { account: picks.account, person: make('person', '乙') });
  assert.deepEqual(changePick(stages.enrollments, picks, 'person', employer), { account: picks.account });
  assert.equal(canCreateSource('openings', { withholding: make('withholding', '税'), person: picks.person }), false);
});

test('法定政策、交易、期初不套首次主数据默认日，更正不回填已缺失的原日期', () => {
  for (const page of ['taxPolicies','contributionPolicies','enrollments','identities','proofs','openings','deductions']) {
    assert.equal(sourceDraft(page).values.from, undefined, page);
  }
  for (const page of ['accounts', 'registrations']) {
    assert.equal(sourceDraft(page).values.from, '1900-01-01');
    assert.equal(sourceDraft(page, { id: 'old', revision: 'v1' }).values.from, undefined);
  }
});

test('人工参缴申报首次不送收入源号，更正只能沿用原件返回的号，保留申报值和所属任职', () => {
  const enrollment = {
    personId: 'P1', accountId: 'S', accountVersion: 'S1', assignmentId: 'J1', assignmentSource: 'J1a',
    incomeYear: 2024, declaredCents: 740000, kind: 'injury', eligibility: 'enrolled',
  };
  const source = { id: 'Z', revision: 'V', authorityId: 'T', from: '2025-07-01', until: '2025-09-01', enrollment };
  const form = sourceDraft('enrollments', source);
  form.values.incomeSource = 'other';
  const created = sourceCommand('enrollments', form);
  assert.deepEqual(created.enrollment, enrollment);
  assert.equal(Object.hasOwn(created.enrollment, 'incomeSource'), false);
  const historical = { ...source, enrollment: { ...enrollment, incomeSource: 'V' } };
  const update = sourceDraft('enrollments', historical);
  update.values.declaredCents = '7460';
  update.values.incomeSource = 'other';
  assert.deepEqual(sourceCommand('enrollments', update, historical).enrollment,
    { ...historical.enrollment, declaredCents: 746000 });
});

import { trialGroups, chosenTrials, checkProposal, proposalMember } from '../apps/web/src/features/payroll/proposalModel.ts';

test('同一人整期多岗按岗明选完整试算，不能借首岗、重复或跨人期替代，追加保留前件', () => {
  const group = { personId: 'p1', periodId: 'm8', assignmentId: 'j1' };
  const trial = (assignmentId, id) => ({ assignmentId, id, personId: 'p1', periodId: 'm8', sourceVersion: 'm8', kind: 'trial' });
  const rows = [trial('j2', 'c'), trial('j1', 'b'), trial('j1', 'a')];
  const grouped = trialGroups(rows, group);
  assert.deepEqual(chosenTrials(grouped, { j1: 'b', j2: 'c' }), [rows[0], rows[1]]);
  for (const pick of [{}, { j1: 'b' }, { j1: 'c', j2: 'b' }, { j1: 'a', j2: 'c', j3: 'd' }])
    assert.equal(chosenTrials(grouped, pick), undefined);
  for (const bad of [[], [rows[0]], [...rows, rows[1]], [{ ...rows[0], personId: 'p2' }, rows[1]],
    [{...rows[0], sourceVersion: 'm7'}, rows[1]], [{...rows[0], periodId: 'm8-other'}, rows[1]]]) assert.equal(trialGroups(bad, group), undefined);
  const body = { periodId: 'm8', plannedPaymentDate: '2025-08-29', plannedOrder: 2,
    trialIds: ['b','c'], previousResultId: 'R08', additionalInputIds: ['A1'] };
  const proposal = { ...group, ...body, id: 'R08A', revision: 'rev', trialIds: ['c','b'] };
  assert.equal(checkProposal(body, proposal, group), proposal);
  for (const wrong of [{ previousResultId: 'R07' }, { trialIds: ['b','b'] }, { personId: 'p2' }, { additionalInputIds: [] }])
    assert.throws(() => checkProposal(body, { ...proposal, ...wrong }, group), /原试算/);
});
test('原月工资跨月发放沿用所属期，回执不得串到同月另一日历', () => {
  const body = { periodId: 'G1-07', plannedPaymentDate: '2025-08-05', plannedOrder: 1, trialIds: ['T1','T2'] };
  const group = { assignmentId: 'J1', periodId: 'G1-07', personId: 'P1' };
  const original = { ...body, ...group, id: 'proposal', revision: 'v1' };
  assert.equal(checkProposal(body, original, group), original);
  assert.throws(() => checkProposal(body, { ...original, periodId: 'G2-07' }, group));
  const target = { ...group, kind: 'candidate', action: 'prepare', proposalId: 'proposal', proposalRevision: 'v1' };
  const receipt = { requestId: 'k', action: 'prepare', original: { kind: 'candidate', id: 'C', revision: 'C' },
    periodId: 'G1-07', proposalId: 'proposal', proposalRevision: 'v1' };
  assert.equal(receiptMatches('payroll', 'k', receipt, target), true);
  for (const mismatch of [{ periodId: 'G2-07' }, { proposalId: 'other' }, { proposalRevision: 'v2' }, { assignmentId: 'J2' }])
    assert.equal(receiptMatches('payroll', 'k', { ...receipt, ...mismatch }, target), false);
  assert.equal(receiptMatches('payroll', 'k', { ...receipt, action: 'propose', original: { ...receipt.original, kind: 'incomeProposal' } }), false);
});

test('工资累计指标方向和成员随原修订整体更正，不继承工资读或期初权显示指标办理', () => {
  const original = { id: 'B', revision: 'v1', code: 'GROSS', name: '应发', currency: 'CNY',
    dimension: 'assignment', stage: 'gross', from: '2025-07-01', members: [{ member: 'base', sign: 1 }, { member: 'absence', sign: -1 }] };
  const draft = sourceDraft('definitions', original);
  draft.values.name = '应发合计';
  const { revision, ...saved } = original;
  assert.deepEqual(sourceCommand('definitions', draft, original), {
    ...saved, action: 'correct', expectedRevision: revision, name: '应发合计', until: undefined,
  });
  draft.lines[1].values.sign = '';
  assert.throws(() => sourceCommand('definitions', draft, original), /方向/);
  const access = { payroll: { capabilities: { 'payroll.read': { allowed: true }, 'payroll.accumulator.opening': { allowed: true } } } };
  assert.deepEqual(regularEntries(access, ['definitions','balances'], '工资核算'), []);
  access.payroll.capabilities['payroll.accumulator.read'] = { allowed: true };
  assert.deepEqual(regularEntries(access, ['definitions','balances'], '工资核算').map(v => v.label), ['工资累计']);
});


test('准备候选只带所选拟发修订和独立评估成员号，换期换稿、换岗和仅修订号均不可沿用', () => {
  const v = { id: 'P', revision: 'P-1', periodId: 'M7', assignmentId: 'J', personId: 'p1' };
  const selected = { id: 'T-1', kind: 'assessment', revision: 'v', memberId: 'm1', periodId: 'M7',
    proposalId: 'P', proposalRevision: 'P-1', assignmentId: 'J', personId: 'p1' };
  assert.deepEqual(proposalMember(selected, v), { periodId: 'M7', proposalId: 'P', proposalRevision: 'P-1',
    assessmentRevision: 'T-1', memberId: 'm1' });
  for (const mismatch of [{ memberId: undefined }, { memberId: '' }, { id: '' }, { kind: 'proposal' }, { personId: 'p2' },
    { periodId: 'M8' }, { proposalRevision: 'P-2' }, { assignmentId: 'K' }, { proposalId: 'Q' }])
    assert.equal(proposalMember({ ...selected, ...mismatch }, v), undefined);
});

import { initialLines, openingCommand, checkedOpening } from '../apps/web/src/features/payroll/openingModel.ts';

test('期初更正提交整批原值与新业务批号，不能串人期、替换原行或按展示顺序对账', () => {
  const party = { month: '2025-06', payerId: 'T1', personId: 'A' };
  const batch = { ...party, id: 'B1', action: 'opening', sourceId: 'S1', throughSequence: 1, lines: [
    { sourceLine: 'L1', definitionRevision: 'v1', assignmentId: 'J1', amountCents: 30, member: 'GROSS' },
    { sourceLine: 'L2', definitionRevision: 'v1', assignmentId: 'J2', amountCents: 30, member: 'GROSS' },
  ] };
  const inputs = initialLines(batch);
  inputs[1].amount = '32.12';
  const body = openingCommand(party, 'S2', inputs, batch);
  assert.equal(body.previous, 'B1');
  assert.equal(body.sourceId, 'S2');
  assert.equal(body.action, 'correct');
  assert.deepEqual(body.lines, [batch.lines[0], { ...batch.lines[1], amountCents: 3212 }]);
  const saved = { ...body, id: 'B2', throughSequence: 2, lines: [...body.lines].reverse() };
  assert.equal(checkedOpening(saved, body), saved);
  for (const mismatch of [{ month: '2025-07' }, { payerId: 'T2' }, { personId: 'B' }]) {
    assert.throws(() => openingCommand({ ...party, ...mismatch }, 'S2', inputs, batch));
    assert.throws(() => checkedOpening({ ...saved, ...mismatch }, body));
  }
  for (const mismatch of [{ previous: 'B0' }, { sourceId: 'S1' }, { lines: batch.lines },
    { lines: [body.lines[1], body.lines[1]] }, { lines: [body.lines[0]] }])
    assert.throws(() => checkedOpening({ ...saved, ...mismatch }, body));
  const row = { definition: { id: 'D', revision: 'v1', kind: 'definition' }, sourceLine: 'A', amount: '-0.23', member: 'NET' };
  assert.equal(openingCommand(party, 'S3', [row]).lines[0].amountCents, -23);
  assert.throws(() => openingCommand(party, 'S3', [{ ...row, assignment: { kind: 'assignment', personId: 'B' } }]));
});

test('拟发及准备书签须有唯一任职、工资期、所属月，不接其他凭据或跨账选项', () => {
  for (const task of ['proposal', 'prepare']) {
    const check = query => settlementTarget(new URLSearchParams('task=' + task + '&' + query)).invalidTarget;
    assert.equal(check(desk), false);
    for (const bad of [common, 'period=m', desk + '&revision=x', desk + '&result=r', desk + '&month=2025-08',
      desk + '&period=m', desk + '&candidate=c', desk + '&proposalId=p']) assert.equal(check(bad), true);
  }
});

import { openingChanged, checkedBatch } from '../apps/web/src/features/payroll/openingModel.ts';

test('期初登记、更正与重读分清期初批、业务号和账序，选回同一来源不算改变', () => {
  const party = { payerId: 'T', personId: 'P', month: '2025-01' };
  const original = { ...party, id: 'batch', sourceId: 'external', action: 'correct', previous: 'old', throughSequence: 58,
    lines: [{ member: 'GROSS', sourceLine: '1', definitionRevision: 'V1', assignmentId: 'J1', amountCents: 4200 }] };
  const row = { ...initialLines(original)[0], assignmentId: undefined, definitionRevision: undefined,
    definition: { kind: 'definition', id: 'D', revision: 'V1', label: '新名称' },
    assignment: { kind: 'assignment', id: 'J1', personId: 'P' }, amount: '42' };
  assert.equal(openingChanged(party, 'external', [row], original), false);
  assert.equal(openingChanged(party, 'external', [{ ...row, amount: '42.1' }], original), true);
  assert.equal(openingChanged(party, 'external', [{ ...row, assignment: undefined }], original), true);
  assert.equal(openingChanged(party, 'external', [{ ...row, definition: undefined }], original), true);
  const receipt = { ...party, requestId: 'K', action: 'correct', original: { kind: 'openingBalance', id: 'batch', revision: 'batch' } };
  assert.equal(checkedBatch(original, 'batch', party, receipt), original);
  for (const mismatch of [{ ...receipt, action: 'opening' }, { ...receipt, personId: 'P2' },
    { ...receipt, original: { ...receipt.original, revision: 'old' } }])
    assert.throws(() => checkedBatch(original, 'batch', party, mismatch));
  assert.equal(receiptMatches('payroll', 'K', receipt), true);
  assert.equal(receiptMatches('payroll', 'K', { ...receipt, original: { ...receipt.original, revision: 'old' } }), false);
  assert.throws(() => checkedBatch({ ...original, throughSequence: Number('9007199254740993') }, 'batch'));
});

import { matchesRecognition } from '../apps/web/src/features/payroll/regularReceipt.ts';

test('按所得确认回执重读时同一控制号不能串成员、修订、确认号或工资结果', () => {
  const row = { memberId: 'M', commitmentId: 'C', revision: 'V', resultId: 'R', recognitionId: 'N' };
  const expected = { ...row, id: 'N' };
  assert.equal(matchesRecognition(row, expected), true);
  for (const property of Object.keys(row))
    assert.equal(matchesRecognition({ ...row, [property]: 'other' }, expected), false);
  assert.equal(matchesRecognition({ ...row, recognitionPreview: { memberId: 'M2' } }, expected), false);
  assert.equal(matchesRecognition(row, { id: 'N', revision: 'V', resultId: 'R1' }), false);
});

import { taxInputs, checkedTax, determineInputs, checkedObligation, matchesAssessmentAttempt } from '../apps/web/src/features/payroll/assessmentModel.ts';

test('税务评估使用拟发原版与获权账序，错人、串范围和不安全账序不得采用', () => {
  const proposal = { kind: 'proposal', assignmentId: 'J', personId: 'P', accountId: 'A', id: 'R', revision: 'R1' };
  const openingRevision = '26f0fb43-1d70-4e08-802c-deeb08d9bed0';
  const ledger = { kind: 'ledger', id: 'L', revision: openingRevision }, account = { kind: 'withholding', id: 'A' }, person = { kind: 'person', id: 'P' };
  const balance = { id: 'L', personId: 'P', scopeId: 'A', openingRevision, throughSequence: 1 };
  const body = taxInputs('J', proposal, ledger, account, person, balance);
  assert.deepEqual(body, { proposalId: 'R', proposalRevision: 'R1', ledgerId: 'L', expectedVersion: 1, openingRevision });
  assert.throws(() => taxInputs('J', proposal, { ...ledger, revision: 'X' }, account, person, { ...balance, openingRevision: 'X' }));
  assert.throws(() => taxInputs('J', proposal, { ...ledger, revision: undefined }, account, person, balance));
  for (const bad of [{ personId: 'other' }, { scopeId: 'B' }, { id: 'other' }, { throughSequence: 2 ** 60 },
    { throughSequence: 0 }, { throughSequence: -1 }, { openingRevision: 'd0058dc8-aa44-4303-99fe-a92c0c3a3c08' }, { openingRevision: undefined }])
    assert.throws(() => taxInputs('J', proposal, ledger, account, person, { ...balance, ...bad }));
  const result = { revision: 'T1', assignmentId: 'J', memberId: 'M', proposalId: 'R', proposalRevision: 'R1', ledgerVersion: 1 };
  const scope = { assignmentId: 'J', month: '2025-07', revision: 'T1' };
  assert.equal(checkedTax(result, scope, body), result);
  for (const change of [{ assignmentId: 'K' }, { revision: 'T2' }, { proposalRevision: 'R2' },
    { memberId: '' }, { ledgerVersion: 2 }]) assert.throws(() => checkedTax({ ...result, ...change }, scope, body));
});

test('参缴核定只提交承担任职、原月、登记修订和重核前版，旧岗与单账串件拒绝', () => {
  const scope = { assignmentId: 'J', month: '2025-07', revision: 'S1' };
  const row = { id: 'A', revision: 'A1', kind: 'enrollment', accountId: 'social', assignmentId: 'J', personId: 'P' };
  const other = { ...row, id: 'H', revision: 'H1', accountId: 'housing' };
  assert.deepEqual(determineInputs(scope, 'P', [row, other]), { assignmentId: 'J', month: '2025-07',
    enrollmentRevisions: ['A1', 'H1'], expectedRevision: 'S1' });
  for (const change of [{ personId: 'other' }, { assignmentId: 'K' }, { revision: 'A1' }, { accountId: '' }])
    assert.throws(() => determineInputs(scope, 'P', [row, { ...other, ...change }]));
  const data = { month: scope.month, personId: 'P', revision: 'S1', items: [row, other] };
  assert.equal(checkedObligation(data, scope, 'P'), data);
  assert.throws(() => checkedObligation({ ...data, payrollCollections: [] }, scope, 'P'));
  for (const change of [{ month: '2025-08' }, { personId: 'other' }, { revision: 'S2' }, { accountId: 'social' }])
    assert.throws(() => checkedObligation({ ...data, ...change }, scope, 'P'));
});

test('核定回执和登记逐笔核对，原岗位、旧汇总和错登记不能替代新修订', () => {
  const scope = { assignmentId: 'J', month: '2025-08' };
  const request = { ...scope, expectedRevision: 'S1', enrollmentRevisions: ['X1','Y1'] };
  const line = { id: 'D', revision: 'X', accountId: 'A', enrollmentVersion: 'X1', assignmentId: 'J' };
  const current = { personId: 'P', month: scope.month, revision: 'S2', items: [line] };
  assert.equal(checkedObligation(current, scope, 'P', request), current);
  for (const change of [{ revision: 'S1' }, { personId: 'R' }, { items: [{ ...line, enrollmentVersion: 'X2' }] }])
    assert.throws(() => checkedObligation({ ...current, ...change }, scope, 'P', request));
  const wrong = { requestId: 'k', action: 'reassess', assignmentId: 'K',
    original: { kind: 'assessment', id: 'J', revision: 'V' } };
  assert.equal(receiptMatches('contribution', 'k', wrong), false);
});

test('税务原号与版本不符时，自动查回和离页后手查均保留待查引用', async () => {
  const broken = id => ({ ...approved(id), original: { kind: 'assessment', id: 'T2', revision: 'T1' } });
  const s = exerciseSubmission(async () => { throw Error(); }, async id => broken(id));
  await s.flow.submit({ proposalId: 'R' });
  const [pending] = s.channel.read();
  assert.ok(pending);
  const later = exerciseSubmission(async () => { throw Error(); }, async id => broken(id), s.storage);
  await assert.rejects(later.check(pending));
  assert.deepEqual(later.channel.read(), [pending]);
  later.ports.lookup = async id => approved(id);
  assert.deepEqual(await later.check(pending), approved(pending.submissionId));
  assert.deepEqual(later.channel.read(), []);
});

test('本次核定、评估的错人、旧汇总版和错清单必须在清除原请求前拦截', async () => {
  const previous = { expectedRevision: 'S1', assignmentId: 'J', month: '2025-08' };
  const old = { action: 'reassess', original: { id: 'J', revision: 'S1' } };
  assert.equal(matchesAssessmentAttempt(old, 'P', previous), false);
  const request = { ledgerId: 'L', proposalId: 'R', proposalRevision: 'V' };
  for (const wrong of [{ personId: 'Q' }, { proposalId: 'R2' }, { proposalRevision: 'V2' }]) {
    let patch = wrong;
    const s = exerciseSubmission(async () => { throw Error(); }, async id => ({ ...approved(id), ...patch }));
    const command = regularSubmission({ ...s.ports,
      matchesAttempt: value => matchesAssessmentAttempt(value, 'P', request) }, s.channel);
    await command.flow.submit(request);
    const [pending] = command.channel.read();
    assert.ok(pending);
    await assert.rejects(command.check(pending));
    assert.deepEqual(command.channel.read(), [pending]);
    patch = { ...request, personId: 'P' };
    assert.equal((await command.check(pending)).original.id, 'T1');
    assert.deepEqual(command.channel.read(), []);
  }
});

import { candidateSource, forecastChoices, forecastQuery, matchesForecast, forecastLocation, forecastTarget } from '../apps/web/src/features/payroll/forecastModel.ts';

function forecastCase() {
  const uuid = () => crypto.randomUUID();
  const [assignmentId, periodId, personId, payerId, proposalId, proposalRevision, candidateId, definitionId, definitionRevision] =
    Array.from({ length: 9 }, uuid);
  const source = { assignmentId, periodId, personId, month: '2025-08', proposalId, proposalRevision, candidateId };
  const query = { personId, payerId, fromMonth: '2025-07', toMonth: source.month };
  const row = { definitionId, definitionRevision, code: 'NET', stage: 'net', dimension: 'assignment', assignmentId,
    reached: true, postedCents: 1600000, postedMissingMonths: [], currentCents: 0, projectedCents: 1600000, projectedMissingMonths: [] };
  const forecast = { mode: 'candidate', condition: 'awaitingSeal', candidateId, proposalId, proposalRevision, rows: [row] };
  const lines = ['2025-07', '2025-08'].map((month, index) => ({
    month, code: row.code, definitionRevision, assignmentId, sourceId: uuid(), member: 'NET',
    sourceLine: uuid(), amountCents: 800000, throughSequence: index + 1,
  }));
  const view = { ...query, posted: true, complete: true, throughSequence: 2, lines, forecast };
  return { source, query, row, forecast, view };
}

test('预测逐件给入口，同一人两个原号、仅缺封存和旧件不串用能力', () => {
  const { source } = forecastCase();
  const { assignmentId, periodId, month, proposalId, proposalRevision, personId, candidateId } = source;
  const scope = { assignmentId, periodId, month };
  const regular = { proposalId, proposalRevision, capabilities: { forecast: { allowed: true } } };
  const row = { personId, month, periodId, id: candidateId, state: 'PENDING', regular, canConfirm: false, canCancel: false };
  assert.deepEqual(candidateSource(row, scope), source);
  for (const capabilities of [{}, undefined, { forecast: { allowed: false } }, { forecast: { allowed: 'true' } }]) {
    assert.equal(candidateSource({ ...row, id: crypto.randomUUID(), canConfirm: true, canCancel: true,
      regular: { ...regular, capabilities } }, scope), undefined);
  }
  for (const change of [{ month: '2025-07' }, { periodId: crypto.randomUUID() }, { state: 'CONFIRMED' }, { state: 'CANCELLED' },
    { bonusOnly: true }, { regular: undefined }, { id: '' }]) assert.equal(candidateSource({ ...row, ...change }, scope), undefined);
  assert.deepEqual(forecastQuery(source), { candidateId });
  assert.deepEqual(forecastQuery({ ...source, candidateId: undefined }), { proposalId, proposalRevision });
  assert.throws(() => forecastQuery({ ...source, proposalRevision: '' }));
});

test('清单明选按同日同序原号及修订核对，缺岗、无权、重复或分页错位整页拒收', () => {
  const { source } = forecastCase();
  const day = '2025-08-29';
  const row = { kind: 'forecastProposal', assignmentId: source.assignmentId, periodId: source.periodId, personId: source.personId,
    id: source.proposalId, revision: source.proposalRevision, plannedPaymentDate: day, recordedAt: '2025-08-29T08:13:00Z',
    plannedOrder: 2, capabilities: { forecast: { allowed: true } } };
  const read = (second, page = 2) => forecastChoices({ items: [row, second], page, hasMore: false }, source, day, 2);
  const other = { ...row, id: crypto.randomUUID(), revision: crypto.randomUUID() };
  assert.deepEqual(read(other).items, [row, other]);
  assert.throws(() => read(other, 1));
  assert.throws(() => read(row));
  for (const edit of [{ revision: undefined }, { assignmentId: undefined }, { periodId: crypto.randomUUID() },
    { plannedOrder: Number.MAX_SAFE_INTEGER + 1 }, { capabilities: {} }, { plannedPaymentDate: '2025-08-28' },
    { recordedAt: '' }, { personId: '' }, { kind: 'proposal' }]) assert.throws(() => read({ ...other, ...edit }));
});

test('预测有据零、未到节点、无分录、跨月覆盖和同码不同指标分别核对', () => {
  const { view, forecast, row, source, query } = forecastCase();
  const distinct = { ...row, definitionId: crypto.randomUUID(), definitionRevision: crypto.randomUUID() };
  const read = (rows, q = {}) => matchesForecast({ ...view, forecast: { ...forecast, rows } }, { ...query, ...q }, source);
  assert.ok(read([row, distinct]));
  for (const patch of [{ posted: false }, { lines: [] }, { posted: false, throughSequence: 0, lines: [] },
    { lines: view.lines.map(line => ({ ...line, assignmentId: crypto.randomUUID() })) }])
    assert.equal(matchesForecast({ ...view, ...patch }, query, source), false);
  assert.equal(read([{ ...row, postedMissingMonths: ['2025-07'], projectedMissingMonths: [] }]), false);
  const julyOnly = { ...row, postedCents: 800000, projectedCents: 800000, postedMissingMonths: ['2025-08'], projectedMissingMonths: [] };
  const july = { ...view, complete: false, lines: view.lines.slice(0, 1) };
  assert.equal(read([julyOnly]), false);
  assert.equal(matchesForecast(july, query, source), false);
  assert.ok(matchesForecast({ ...july, forecast: { ...forecast, rows: [julyOnly] } }, query, source));
  assert.ok(matchesForecast({ ...view, lines: view.lines.map(line => ({ ...line, code: 'OLD_NET',
    definitionRevision: crypto.randomUUID() })) }, query, source));
  const noMonths = { ...row, postedMissingMonths: ['2025-07', '2025-08'], projectedMissingMonths: ['2025-07'] };
  assert.equal(read([noMonths]), false);
  const empty = { ...noMonths, postedCents: undefined, projectedCents: 0 };
  assert.equal(read([empty]), false);
  assert.ok(matchesForecast({ ...view, posted: false, complete: false, throughSequence: 0,
    lines: [], forecast: { ...forecast, rows: [empty] } }, query, source));
  assert.equal(read([{ ...row, postedCents: undefined }]), false);
  assert.ok(read([row], { assignmentId: source.assignmentId }));
  const { currentCents, projectedCents, projectedMissingMonths, ...posted } = row;
  const absent = { ...posted, reached: false, unavailableReason: 'noMember', stage: 'gross' };
  assert.ok(read([absent]));
  assert.equal(read([{ ...absent, currentCents: 0 }]), false);
  const proposal = { ...source, candidateId: undefined };
  const early = rows => matchesForecast({ ...view, forecast: { ...forecast, candidateId: undefined, mode: 'proposal',
    condition: 'awaitingAssessment', rows } }, query, proposal);
  assert.ok(early([{ ...posted, reached: false, unavailableReason: 'notReached' }]));
  assert.ok(early([absent]));
  assert.equal(early([row]), false);
  assert.equal(early([{ ...absent, stage: 'tax' }]), false);
  assert.equal(read([row, row]), false);
  for (const patch of [{ currentCents: undefined }, { currentCents: Number.MAX_SAFE_INTEGER + 1 }, { postedCents: 1.1 },
    { projectedMissingMonths: ['2025-08', '2025-07'] }, { postedMissingMonths: ['2025-06'] }, { dimension: 'person' },
    { assignmentId: undefined }, { definitionRevision: '' }, { stage: 'unknown' }, { unavailableReason: 'notReached' }])
    assert.equal(read([row, { ...distinct, ...patch }]), false);
  for (const change of [{ assignmentId: crypto.randomUUID() }, { payerId: crypto.randomUUID() }, { code: 'TAX' },
    { throughSequence: 2 }, { toMonth: '2025-09' }, { personId: crypto.randomUUID() }]) assert.equal(read([row], change), false);
  for (const change of [{ mode: 'proposal' }, { condition: 'awaitingAssessment' }, { candidateId: crypto.randomUUID() },
    { proposalRevision: crypto.randomUUID() }, { proposalId: crypto.randomUUID() }, { rows: undefined }])
    assert.equal(matchesForecast({ ...view, forecast: { ...forecast, ...change } }, query, source), false);
});

test('预测链接支持复制及新标签，混件、重复条件、账序或残缺定位均不重入', () => {
  const { source } = forecastCase();
  const plan = { ...source, candidateId: undefined };
  for (const ticket of [{ source }, { source: plan, day: '2025-08-29', page: 2, order: 1 }]) {
    const url = new URL(forecastLocation(ticket), 'http://localhost');
    assert.deepEqual(forecastTarget(url.search), ticket);
    for (const tail of ['&period=' + source.periodId, '&candidate=' + source.candidateId, '&page=2', '&throughSequence=1'])
      assert.equal(forecastTarget(url.search + tail), undefined);
    for (const key of url.searchParams.keys()) {
      const q = new URLSearchParams(url.search);
      q.delete(key);
      assert.equal(forecastTarget('?' + q), undefined);
    }
  }
  assert.equal(parse(desk + '&task=proposal&list=1').invalidTarget, false);
  for (const tail of ['&task=prepare&list=1', '&task=proposal&list=0', '&task=proposal&list=1&list=1', '&list=1'])
    assert.equal(parse(desk + tail).invalidTarget, true);
});

import { matchesLedger } from '../apps/web/src/features/payroll/ledgerModel.ts';

function ledgerFixture() {
  const amounts = (incomeCents, expensesCents, specialCents, withheldCents) => ({
    incomeCents, expensesCents, specialCents, additionalCents: 0, withheldCents,
    exemptCents: 0, otherCents: 0, reliefCents: 0,
  });
  const [id, scopeId, personId, openingRevision] = Array.from({ length: 4 }, () => crypto.randomUUID());
  const identity = { id, scopeId, personId, year: '2025' };
  const entry = (sequence, incomeDate, incomeOrder, current, cumulative) => ({
    sequence, recognitionId: crypto.randomUUID(), commitmentId: crypto.randomUUID(),
    assessmentRevision: crypto.randomUUID(), recordedAt: '2025-12-31T16:00:00.654321Z',
    incomeDate, incomeOrder, current, cumulative,
  });
  const first = entry(2, '2025-07-25', 1, amounts(2000000, 500000, 155000, 40350),
    amounts(6800000, 3500000, 1085000, 66450));
  const second = entry(3, '2025-08-25', 1, amounts(2000000, 500000, 155000, 40350),
    amounts(8800000, 4000000, 1240000, 106800));
  const third = entry(4, '2025-08-29', 1, amounts(200000, 0, 0, 17200),
    amounts(9000000, 4000000, 1240000, 124000));
  const openingTotals = amounts(4800000, 3000000, 930000, 26100);
  return {
    query: { ...identity, opening: openingRevision },
    value: { ...identity, openingRevision, openingTotals, status: 'confirmed', entries: [first, second, third],
      throughSequence: 4, incomeDate: third.incomeDate, ...third.cumulative },
  };
}

test('税账以原期初和原确认序列为准，指定前缀不见后件和待确认状态', () => {
  const { query, value } = ledgerFixture();
  assert.ok(matchesLedger(value, query));
  const { incomeDate, ...base } = value;
  const opening = { ...base, ...value.openingTotals, entries: [], throughSequence: 1 };
  assert.ok(matchesLedger(opening, { ...query, throughSequence: 1 }));
  assert.equal(matchesLedger({ ...opening, incomeDate }, query), false);
  const first = value.entries[0];
  const old = { ...value, ...first.cumulative, incomeDate: first.incomeDate, entries: [first], throughSequence: 2 };
  const q = { ...query, throughSequence: 2 };
  assert.ok(matchesLedger(old, q));
  assert.ok(matchesLedger({ ...old, status: 'invalid' }, q));
  assert.ok(matchesLedger({ ...old, status: 'pending' }, query));
  assert.equal(matchesLedger({ ...old, status: 'pending' }, q), false);
  assert.equal(matchesLedger({ ...old, incomeDate }, q), false);
  for (const change of [{ throughSequence: 3 }, { personId: crypto.randomUUID() }, { id: crypto.randomUUID() },
    { scopeId: crypto.randomUUID() }, { year: '2026' }, { opening: undefined }, { opening: crypto.randomUUID() }]) {
    assert.equal(matchesLedger(old, { ...q, ...change }), false);
  }
});

test('税账同日异序和跨年记账均可读，拒绝断序、串件、无效时刻和捏造的日期', () => {
  const { query, value } = ledgerFixture();
  const [a, b, c] = value.entries;
  const withMiddle = change => ({ ...value, entries: [a, { ...b, ...change }, c] });
  assert.ok(matchesLedger(withMiddle({ incomeDate: a.incomeDate, incomeOrder: 3 }), query));
  for (const change of [{ incomeDate: a.incomeDate }, { incomeOrder: 0 }, { sequence: 2 }, { sequence: 7 },
    { incomeDate: '2025-02-29' }, { incomeDate: '2024-12-31' }, { incomeDate: '2025-09-01' },
    { recognitionId: a.recognitionId }, { commitmentId: c.commitmentId }, { assessmentRevision: a.assessmentRevision },
    { recognitionId: 'x' }, { recordedAt: '2025-08-29' }, { recordedAt: '2025-02-29T00:00:00Z' },
    { recordedAt: '2025-08-29T24:00:00Z' }, { recordedAt: undefined }]) {
    assert.equal(matchesLedger(withMiddle(change), query), false, JSON.stringify(change));
  }
  for (const change of [{ status: 'other' }, { entries: [a, c] }, { entries: undefined }, { entries: [a, null, c] }])
    assert.equal(matchesLedger({ ...value, ...change }, query), false);
});

test('期初、逐笔和累计八项分额均必需，零不缺省，实际预扣不被理论税替代', () => {
  const { query, value } = ledgerFixture();
  const end = value.entries[2];
  end.current.withheldCents = 0;
  end.current.additionalCents = end.cumulative.additionalCents = value.additionalCents = 300000;
  value.withheldCents = end.cumulative.withheldCents = 106800;
  assert.ok(matchesLedger(value, query));
  assert.equal(matchesLedger({ ...value, withheldCents: 103800 }, query), false);
  for (const key of Object.keys(value.openingTotals)) {
    for (const amounts of [value, value.openingTotals, value.entries[0].current, value.entries[0].cumulative]) {
      const original = amounts[key];
      for (const missing of [undefined, null, '0', 1.5, 2 ** 53]) {
        amounts[key] = missing;
        assert.equal(matchesLedger(value, query), false, key);
      }
      amounts[key] = original;
    }
    assert.equal(matchesLedger({ ...value, [key]: value[key] + 1 }, query), false);
  }
});

test('付款待查只保留本次命令及原件标识，同付款方与同额不替代原行', async () => {
  const { paymentReference, paymentRecorded, storedPayment } =
    await import('../apps/web/src/features/payroll/paymentAttempt.ts');
  const [resultId, commandId, requestId, lineId, other] = Array.from({ length: 5 }, () => crypto.randomUUID());
  const command = { action: 'credit', requestId, lineId, amount: '17.23', reference: '渠道甲' };
  const ref = paymentReference(resultId, commandId, command);
  const serialized = JSON.stringify(ref);
  assert.deepEqual(JSON.parse(serialized), { action: 'credit', resultId, commandId, requestId, lineId });
  assert.deepEqual(storedPayment(resultId, serialized), ref);
  assert.throws(() => storedPayment(other, serialized));
  const result = { id: requestId, resultId, lines: [{ id: other }, { id: lineId }] };
  assert.equal(paymentRecorded(ref, result), true);
  for (const diff of [{ id: other }, { resultId: other }, { lines: [{ id: other }] }, { lines: [{ id: lineId }, { id: lineId }] }])
    assert.equal(paymentRecorded(ref, { ...result, ...diff }), false);
  assert.equal(storedPayment(resultId, JSON.stringify({ ...ref, conflict: true })).conflict, true);
  for (const action of ['unknown', 'query', 'accepted']) {
    const item = paymentReference(resultId, commandId, { action, requestId });
    assert.equal(paymentRecorded(item, result), true);
    assert.throws(() => paymentReference(resultId, commandId, { ...command, action }));
  }
  assert.equal(paymentRecorded(paymentReference(resultId, commandId, { action: 'prepare' }), result), true);
  for (const action of ['return', 'prepare', 'post']) assert.throws(() => paymentReference(resultId, commandId, { ...command, action }));
});

test('付款查回按原命令、结果、原请求与逐笔行核对，归属冲突和串号不销号', async () => {
  const { paymentReference, matchesPaymentReceipt, matchesPaymentTarget, storedPayment } =
    await import('../apps/web/src/features/payroll/paymentAttempt.ts');
  const [resultId, commandId, requestId, lineId, periodId, other] = Array.from({ length: 6 }, () => crypto.randomUUID());
  const receipt = { resultId, commandId, requestId };
  const month = '2025-07';
  const row = { id: requestId, resultId, lines: [{ id: other }, { id: lineId }] };
  const desk = { resultId, month, periodId, records: [row] };
  for (const action of ['prepare', 'unknown', 'query', 'accepted', 'credit']) {
    const command = { action, ...(action !== 'prepare' && { requestId }), ...(action === 'credit' && { lineId }) };
    const ref = paymentReference(resultId, commandId, command);
    const hit = { ...receipt, ...(action === 'credit' && { lineId }) };
    assert.equal(matchesPaymentReceipt(ref, hit), true);
    for (const diff of [{ commandId: other }, { resultId: other }, { requestId: 'x' }, { lineId: other }])
      assert.equal(matchesPaymentReceipt(ref, { ...hit, ...diff }), false);
    if (action !== 'prepare') assert.equal(matchesPaymentReceipt(ref, { ...hit, requestId: other }), false);
    if (action === 'credit') assert.equal(matchesPaymentReceipt(ref, receipt), false);
    const target = action === 'prepare' ? { ...desk, records: [] } : desk;
    assert.equal(matchesPaymentTarget(ref, target, periodId, month), true);
    const conflict = storedPayment(resultId, JSON.stringify({ ...ref, conflict: true }));
    assert.equal(matchesPaymentReceipt(conflict, hit), false);
    assert.equal(matchesPaymentTarget(conflict, target, periodId, month), false);
    for (const diff of [{ resultId: other }, { periodId: other }, { month: '2025-08' }, { records: [row, row] },
      { records: [{ ...row, id: other }] }])
      assert.equal(matchesPaymentTarget(ref, { ...target, ...diff }, periodId, month), false);
    assert.throws(() => storedPayment(resultId, JSON.stringify({ ...ref, conflict: 'false' })));
  }
});

test('初次明确业务拒绝可更正，重用和未明后再拒都须保留原号', async () => {
  const { paymentDisposition } = await import('../apps/web/src/features/payroll/paymentAttempt.ts');
  for (const retry of [false, true]) {
    const classify = (code, status = 409) => paymentDisposition({ status, code }, retry);
    assert.equal(classify('M14_PAYMENT'), retry ? 'unknown' : 'rejected');
    assert.equal(classify('COMMAND_REUSE'), 'conflict');
    assert.equal(classify('SERVICE_ERROR'), 'unknown');
    assert.equal(classify('M14_PAYMENT', 503), 'unknown');
    assert.equal(classify('SERVICE_ERROR', 404), 'unknown');
  }
});

test('付款发送前预留核对标记，存储已满仍可锁住同号冲突，重开不销号', async () => {
  const { PaymentStore, paymentReference, matchesPaymentReceipt } =
    await import('../apps/web/src/features/payroll/paymentAttempt.ts');
  const [resultId, commandId, requestId, lineId] = Array.from({ length: 4 }, () => crypto.randomUUID());
  const ref = paymentReference(resultId, commandId, { action: 'credit', requestId, lineId });
  const saved = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  const values = new Map();
  let quota = 0;
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: {
    getItem: key => values.get(key) ?? null,
    removeItem: key => values.delete(key),
    setItem(key, value) {
      if (--quota < 0) throw Error('容量已满');
      values.set(key, value);
    },
  } });
  try {
    const storage = new PaymentStore('case', resultId);
    for (const n of [0, 1]) {
      quota = n;
      assert.throws(() => storage.save(ref));
      assert.equal(values.size, 0);
    }
    quota = 2;
    storage.save(ref);
    assert.deepEqual(storage.read(), ref);
    assert.throws(() => storage.save(ref));
    storage.conflict(ref);
    const reopened = new PaymentStore('case', resultId);
    assert.equal(reopened.read().conflict, true);
    assert.equal(matchesPaymentReceipt(reopened.read(), { resultId, commandId, requestId, lineId }), false);
    assert.throws(() => reopened.remove(ref));
    assert.equal(reopened.read().commandId, commandId);
  } finally {
    if (saved) Object.defineProperty(globalThis, 'localStorage', saved);
    else delete globalThis.localStorage;
  }
});

import { currentTaxAccess } from '../apps/web/src/features/payroll/assessmentAccess.ts';

test('同岗月另选清单仅接受当前查询的专用决定，原件查看与评估权独立', () => {
  const selection = { status: 409, code: 'M11_ASSESSMENT_SELECTION' };
  for (const read of [true, false, undefined, 'true']) for (const evaluate of [true, false, undefined, 1]) {
    const rights = { 'tax.read': { allowed: read }, 'tax.evaluate': { allowed: evaluate } };
    const both = read === true && evaluate === true;
    assert.deepEqual(currentTaxAccess(true, rights, selection), { selection: read === true, evaluate: both });
    for (const data of [{ record: null }, { evaluated: {} }])
      assert.deepEqual(currentTaxAccess(true, rights, { data }), { selection: false, evaluate: both });
    for (const result of [{}, { status: 409 }, { status: 409, code: 'M11_PENDING' },
      { status: 409, code: 'M11_NO_EMPLOYMENT' }, ...[400, 401, 403, 404, 503].map(status => ({ ...selection, status }))])
      assert.deepEqual(currentTaxAccess(true, rights, result), { selection: false, evaluate: false });
    assert.deepEqual(currentTaxAccess(false, rights, selection), { selection: false, evaluate: false });
  }
  assert.deepEqual(currentTaxAccess(true, undefined, selection), { selection: false, evaluate: false });
});

import { matchesLegacyAssessment, legacyReadOnly } from '../apps/web/src/features/payroll/assessmentAccess.ts';

test('旧税和参缴按人月读当前承担任职，指定修订始终核原岗原号', () => {
  const scope = { assignmentId: crypto.randomUUID(), month: '2025-07' };
  const original = { ...scope, revision: crypto.randomUUID() };
  for (const taxes of [true, false]) {
    const record = { ...original, personId: crypto.randomUUID(), amountCents: 0,
      ...(taxes ? { grossCents: 800000 } : { employerCents: 0 }) };
    const other = { ...record, assignmentId: crypto.randomUUID() };
    assert.ok(matchesLegacyAssessment(taxes, record, scope));
    assert.ok(matchesLegacyAssessment(taxes, record, original));
    assert.ok(matchesLegacyAssessment(taxes, other, scope));
    assert.ok(!matchesLegacyAssessment(taxes, other, original));
    assert.ok(!matchesLegacyAssessment(taxes, record, { ...original, revision: crypto.randomUUID() }));
    assert.ok(!matchesLegacyAssessment(!taxes, record, scope));
    const nil = '00000000-0000-0000-0000-000000000000';
    for (const invalid of [{ personId: nil }, { assignmentId: nil }, { revision: nil },
      { month: '2025-08' }, { assignmentId: '' }, { assignmentId: null },
      { personId: '' }, { revision: ' ' }, { amountCents: undefined }, { grossCents: 1, employerCents: 1 }])
      assert.ok(!matchesLegacyAssessment(taxes, { ...other, ...invalid }, scope));
  }
});

test('旧件只读只认非空获权记录和确定的工作区结果，未知失败不回退', () => {
  const tax = { status: 403, code: 'M11_ACCESS' };
  const contribution = { status: 404, code: 'CONTRIBUTION_UNAVAILABLE' };
  for (const taxes of [true, false]) {
    const domain = taxes ? 'tax' : 'contribution';
    const denied = taxes ? tax : contribution;
    const setup = allowed => ({ data: { capabilities: {
      [domain + '.setup.read']: { allowed: true }, [domain + '.read']: { allowed },
    } } });
    for (const workspace of [denied, setup(false)]) {
      assert.equal(legacyReadOnly(taxes, {}, workspace), true);
      for (const empty of [null, undefined]) assert.equal(legacyReadOnly(taxes, empty, workspace), false);
    }
    for (const workspace of [{}, { data: {} }, setup(undefined), setup('false'), setup(true),
      { ...denied, code: 'ACCESS_DENIED' }, { ...denied, status: 401 }, { ...denied, status: 503 },
      taxes ? contribution : tax]) assert.equal(legacyReadOnly(taxes, {}, workspace), false);
  }
});
