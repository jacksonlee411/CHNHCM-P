import { expiredSource, lockedSource, ruleSources, sourceDirectory, sourceGap, sourceIdentity, splitSourceRights } from './payroll-sources043';
import { payrollCases } from './payroll043-cases';

payrollCases([
  ['规则来源有无可选目录及无拟日', sourceDirectory],
  ['规则来源辨选、拟日沿用及迟到', ruleSources],
  ['规则来源空档和仅登记头前进', sourceGap],
  ['规则来源同号双用途与原项目重排', sourceIdentity],
  ['规则来源跨组撤权及同日恢复', splitSourceRights, 'focus'],
  ['规则来源过期与两种撤权', expiredSource, 'focus'],
  ['计价方式和来源已展开时撤权及保存', lockedSource, 'focus'],
]);
