import { blankUnit, loseSelectedTarget, manualUnits, measuredPay, staleUnit, unitDates } from './payroll-units043';
import { payrollCases } from './payroll043-cases';

payrollCases([
  ['手工单位原值、切换还原与真实后继', manualUnits],
  ['量价更正跨组单撤所选目标', loseSelectedTarget],
  ['附加及覆盖旧单位拒写与显式重选', staleUnit],
  ['核定量价覆盖、失配拒算和原号重演', measuredPay, 'zoom-admin'],
  ['规则纯空白单位实送拒写与新键成功', blankUnit],
  ['单位跨日模板及十五十六日候选', unitDates],
]);
