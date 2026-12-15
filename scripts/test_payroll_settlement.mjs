import { test } from 'node:test';
import assert from 'node:assert/strict';
import { amountInput, cents, yuan } from '../apps/web/src/features/payroll/settlementAmount.ts';
import { paymentLineFor, settlementTarget, selectSettlement } from '../apps/web/src/features/payroll/settlementTarget.ts';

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
