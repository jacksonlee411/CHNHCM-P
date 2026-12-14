import { joinedPeriod, ordinaryPeriod, overrideOptions, overridePeriod } from './payroll-sources043';
import { payrollCases } from './payroll043-cases';
import { correctIndividual, currentChoices, changedControls, individualCapabilities, lostOriginal, refreshSelectedAward, restoreWholeMonth } from './payroll-overrides043';

payrollCases([
  ['多份覆盖改号后回焦分别撤金额及量价读', refreshSelectedAward, 'focus'],
  ['覆盖对象过滤翻页、整行消失及恢复', overrideOptions, 'focus'],
  ['月中核定覆盖与仅数量更正', overridePeriod],
  ['月中普通项目覆盖与归组缺口', ordinaryPeriod],
  ['合段原位改额与月初缺归组', joinedPeriod],
  ['多份覆盖按原号辨认及单撤办理方式', individualCapabilities, 'focus'],
  ['多份覆盖整月撤送拒写及恢复首送', restoreWholeMonth, 'focus'],
  ['多份覆盖旧稿拒写、单号先填及恢复', lostOriginal, 'focus'],
  ['多份覆盖同额换号更正及撤去所选原号', correctIndividual, 'focus'],
  ['多份覆盖金额和量价双向换号及迟到', changedControls, 'focus'],
  ['多份覆盖连续编辑与同页撤读恢复', currentChoices, 'focus'],
]);
