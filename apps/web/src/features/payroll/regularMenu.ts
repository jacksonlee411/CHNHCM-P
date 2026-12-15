import type { Models } from '@chnhcm/api-client';
import type { PayDomain } from './regularReceipt';

export type RegularArea = '工资核算' | '工资配置' | '个税扣缴' | '参缴';

function section(domain: PayDomain, area: RegularArea, capability: string) {
  return (label: string, path: string) => ({
    domain, area, capability, label, path: '/' + domain + '/' + path,
  });
}

const taxSetup = section('tax', '个税扣缴', 'tax.setup.read');
const tax = section('tax', '个税扣缴', 'tax.read');
const contributionSetup = section('contribution', '参缴', 'contribution.setup.read');
const contribution = section('contribution', '参缴', 'contribution.read');

export const regularMenu = {
  balances: section('payroll', '工资核算', 'payroll.accumulator.read')('工资累计', 'balances'),
  definitions: section('payroll', '工资配置', 'payroll.accumulator.read')('累计指标定义', 'config/balance-definitions'),
  registrations: taxSetup('扣缴义务人登记', 'registrations'),
  taxPolicies: taxSetup('税务规则', 'policies'),
  identities: tax('税收身份', 'identities'),
  deductions: tax('个税扣除信息', 'deductions'),
  ledgers: tax('税务累计账', 'ledgers'),
  assessments: tax('税务评估', 'assessments'),
  commitments: tax('所得确认', 'commitments'),
  accounts: contributionSetup('经办账户', 'accounts'),
  contributionPolicies: contributionSetup('参缴规则', 'policies'),
  enrollments: contribution('参保与缴存登记', 'enrollments'),
  obligations: contribution('参缴义务', 'obligations'),
};

export type RegularPage = keyof typeof regularMenu;
export type RegularAccess = Partial<Record<PayDomain, Models['RegularWorkspace']>>;

// A menu entry requires both a working page in this build and the specific
// service's current navigation grant. Neither grants a business action.
export function regularEntries(
  access: RegularAccess,
  implemented: readonly RegularPage[],
  area: RegularArea,
) {
  return implemented.map(page => regularMenu[page])
    .filter(item => item.area === area && access[item.domain]?.capabilities?.[item.capability]?.allowed === true)
    .map(({ label, path }) => ({ label, path }));
}
