import { adoptedAfterReceipt, noTrialReceipt, onlyUnit, quantityMismatch, receiptRights, refreshedMeasure, revokeOverrideAmount, simulatedUnits, splitRead } from './payroll-receipts043';
import { payrollCases } from './payroll043-cases';

payrollCases([
  ['同版并读原件单撤单价再恢复', splitRead('exact'), 'focus'],
  ['同版并读现头单撤单价再恢复', splitRead('list'), 'focus'],
  ['带稿前原件明拒后快速复权', splitRead('denied')],
  ['原位覆盖仅撤拟填金额不再带稿', revokeOverrideAmount, 'focus'],
  ['未试算量价受理原版、键盘返回和原键重送', noTrialReceipt],
  ['量价受理首版与试算第三版及直接撤行', adoptedAfterReceipt, 'zoom-admin'],
  ['量价受理号对逐项撤读、恢复和标题回焦', receiptRights, 'focus'],
  ['仅改单位置换、隐藏价量及单撤许可', onlyUnit],
  ['预览换单位及价量撤读先后恢复', refreshedMeasure, 'focus'],
  ['仅数量失配拒写与无值更正', quantityMismatch],
  ['合成展示历史空白单位与不完整号对', simulatedUnits],
]);
