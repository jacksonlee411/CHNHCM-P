import type { Source, SourceCommand, SourcePage } from './sourceRequests';
import { amountInput, hundredths } from './settlementAmount.ts';

type Options = Record<string, string>;
export type InputType = 'day' | 'money' | 'rate' | 'year' | 'month' | 'text' | 'reference' | Options;
export type Fields = [string, string, InputType?][];
const place = { SH: '上海' };
export const insurance: Record<string, string> = { pension: '养老保险', medical: '医疗保险', unemployment: '失业保险', injury: '工伤保险', housing: '住房公积金' };
const publication: Fields = [['reference', '文件编号'], ['published', '发布日期', 'day']];
export const sourceFields: Record<SourcePage, Fields> = {
  definitions: [
    ['code', '指标代码'], ['name', '指标名称'], ['dimension', '累计维度', { person: '人员', assignment: '任职' }],
    ['currency', '币种', { CNY: '人民币' }], ['stage', '累计阶段', { gross: '应发', personal: '个人扣减', tax: '个人所得税', net: '净薪' }],
  ],
  accounts: [
    ['employerId', '用人单位', 'reference'], ['employerPurposeVersion', '用人单位用途版本', 'reference'], ['region', '参缴地', place], ['scheme', '账户类别', { social: '社会保险', housing: '住房公积金' }],
    ['code', '账户代码'], ['name', '账户名称'], ['unitBps', '单位比例', 'rate'],
  ],
  contributionPolicies: [
    ['region', '参缴地', place], ['kind', '险种或缴存项目', insurance], ...publication,
    ['lowerCents', '基数下限', 'money'], ['upperCents', '基数上限', 'money'],
    ['employeeBps', '个人比例', 'rate'], ['employerBps', '单位比例', 'rate'],
  ],
  enrollments: [
    ['accountId', '经办账户', 'reference'], ['accountVersion', '账户修订', 'reference'],
    ['personId', '人员', 'reference'], ['assignmentId', '任职', 'reference'], ['assignmentSource', '任职版本', 'reference'],
    ['kind', '险种或缴存项目', insurance], ['eligibility', '参缴资格', { enrolled: '参缴', exempt: '免缴' }],
    ['incomeSource', '收入来源记录', 'reference'], ['incomeYear', '收入年度（2024 上年月均、2025 调入首月）', 'year'], ['declaredCents', '申报基数', 'money'],
  ],
  proofs: [
    ['enrollmentId', '参缴登记', 'reference'], ['enrollmentVersion', '登记修订', 'reference'],
    ['origin', '证明来源'], ['eventId', '原事件号'], ['lineId', '原行号'], ['sourceVersion', '来源版本'],
    ['status', '缴费状态', { paid: '已缴', unpaid: '未缴' }], ['businessDay', '业务日', 'day'], ['amountCents', '实际缴费', 'money'],
  ],
  registrations: [['region', '税区', place], ['registrationNo', '扣缴登记号']],
  taxPolicies: [['region', '税区', place], ...publication, ['monthlyExpenseCents', '每月减除费用', 'money']],
  identities: [
    ['assignmentId', '任职', 'reference'], ['registrationRevision', '扣缴登记修订', 'reference'],
    ['residence', '税收身份', { resident: '居民个人' }], ['expenseMethod', '费用减除方式', { monthly: '按月' }], ['evidence', '身份依据'],
    ['housingAverage2024Cents', '调入首月公积金扣除用的 2024 年月均工资', 'money'],
    ['housingProof2024', '月均工资证明号及版本'],
  ],
  deductions: [
    ['category', '扣除类别'], ['item', '扣除项目'], ['beneficiary', '受益人'], ['proofId', '证明号'],
    ['proofRevision', '证明修订'], ['shareBps', '分摊比例', 'rate'], ['monthlyCents', '月扣除额', 'money'],
  ],
  openings: [['origin', '期初来源'], ['noPrior', '以前月份是否有发生额', { true: '无', false: '有' }]],
};

export const memberFields: Fields = [['member', '累计成员', { GROSS: '毛薪', PERSONAL: '个人扣减', TAX: '个人所得税', NET: '净额' }], ['sign', '方向', { '1': '加', '-1': '减' }]];
export const bracketFields: Fields = [
  ['upperCents', '应纳税所得额上限', 'money'], ['rateBps', '税率', 'rate'], ['quickCents', '速算扣除数', 'money'],
];
export const monthFields: Fields = [
  ['month', '所得月', 'month'], ['sourceLine', '来源行号'], ['employed', '当月是否任职', { true: '是', false: '否' }],
  ['incomeCents', '收入', 'money'], ['exemptCents', '免税收入', 'money'], ['expensesCents', '减除费用', 'money'],
  ['specialCents', '专项扣除', 'money'], ['additionalCents', '专项附加扣除', 'money'], ['otherCents', '其他扣除', 'money'],
  ['reliefCents', '减免税额', 'money'], ['withheldCents', '已预扣税额', 'money'],
];
export const useFields: Fields = [['revision', '扣除信息修订'], ['amountCents', '扣除金额', 'money'], ['shareBps', '分摊比例', 'rate']];
export type Values = Record<string, string>;
export type Line = { values: Values; uses: Values[] };
export type SourceDraft = { values: Values; lines: Line[] };

function display(data: object, fields: Fields): Values {
  return Object.fromEntries(fields.flatMap(([name,, type]) => {
    const raw = Object.hasOwn(data, name) ? Reflect.get(data, name) : undefined;
    return raw == null ? [] : [[name, type === 'money' || type === 'rate' ? amountInput(raw) : String(raw)]];
  }));
}

export const sourceNames = {
  definitions: 'balanceDefinition', accounts: 'account', contributionPolicies: 'policy', enrollments: 'enrollment', proofs: 'proof',
  registrations: 'registration', taxPolicies: 'policy', identities: 'identity', deductions: 'deduction', openings: 'opening',
} as const;
const scopeFields: Fields = [
  ['from', '生效日'], ['until', '失效日'], ['authorityId', '责任主体'], ['purposeVersion', '用途版本'],
  ['scopeId', '扣缴范围'], ['personId', '人员'],
];

export function sourceDraft(page: SourcePage, source?: Source): SourceDraft {
  const kind = sourceNames[page];
  if (!source) return {
    values: ['accounts', 'registrations', 'definitions'].includes(page)
      ? { from: '1900-01-01' } : {},
    lines: [],
  };
  if (page === 'definitions' && 'members' in source) return {
    values: { ...display(source, scopeFields), ...display(source, sourceFields.definitions) },
    lines: source.members.map(member => ({ values: display(member, memberFields), uses: [] })),
  };
  const detail = Reflect.get(source, kind);
  const values = { ...display(source, scopeFields), ...display(detail ?? {}, sourceFields[page]) };
  if (page === 'openings' && 'opening' in source && source.opening) {
    values.throughMonth = source.opening.throughMonth ?? '';
    return { values, lines: source.opening.months.map(m => ({
      values: display(m, monthFields), uses: (m.uses ?? []).map(u => display(u, useFields)),
    })) };
  }
  if (page === 'taxPolicies' && 'policy' in source && source.policy && 'brackets' in source.policy) {
    return { values, lines: source.policy.brackets.map(b => ({ values: display(b, bracketFields), uses: [] })) };
  }
  return { values, lines: [] };
}

function serialize(values: Values, fields: Fields) {
  return Object.fromEntries(fields.map(([key, label, type]) => {
    const text = values[key]?.trim() ?? '';
    if (type === 'money' || type === 'rate') return [key, hundredths(text, label)];
    if (type === 'year') {
      if (!/^\d{4}$/.test(text)) throw Error(label + '请输入四位年份');
      return [key, Number(text)];
    }
    if (key === 'employed' || key === 'noPrior') {
      if (text !== 'true' && text !== 'false') throw Error('请选择' + label);
      return [key, text === 'true'];
    }
    return [key, text];
  }));
}

// 已有记录按实际发送的内容比较。未完成的数字、选择等仍保留离开保护。
export function sourceChanged(page: SourcePage, initial: SourceDraft, draft: SourceDraft, source?: Source) {
  if (initial === draft) return false;
  if (!source) return draft.lines.length > 0 || Object.entries(draft.values).some(
    ([key, value]) => value !== (initial.values[key] ?? ''));
  try {
    return JSON.stringify(sourceCommand(page, initial, source)) !== JSON.stringify(sourceCommand(page, draft, source));
  } catch {
    return JSON.stringify(initial) !== JSON.stringify(draft);
  }
}

export function sourceCommand(page: SourcePage, draft: SourceDraft, source?: Source, remove = false): SourceCommand {
  const { values, lines } = draft;
  const ref = source ? { id: source.id, expectedRevision: source.revision } : {};
  if (remove) {
    if (!source) throw Error('请先选择需要删除的记录');
    return { ...ref, action: 'delete' };
  }
  if (page === 'definitions') return {
    ...ref, action: source ? 'correct' : 'create', from: values.from, until: values.until || undefined,
    code: values.code, name: values.name, dimension: values.dimension, currency: values.currency, stage: values.stage,
    members: lines.map(({ values: row }) => {
      if (row.sign !== '1' && row.sign !== '-1') throw Error('请选择成员方向');
      return { member: row.member, sign: Number(row.sign) };
    }),
  };
  const fields = sourceFields[page].filter(([key]) =>
    (key !== 'housingAverage2024Cents' && key !== 'housingProof2024') || values[key]?.trim());
  const detail = serialize(values, fields);
  if (page === 'enrollments') {
    delete detail.incomeSource;
    if (source && 'enrollment' in source && source.enrollment?.incomeSource)
      detail.incomeSource = source.enrollment.incomeSource;
  }
  if (page === 'taxPolicies') detail.brackets = lines.map(l => serialize(l.values, bracketFields));
  if (page === 'openings') {
    detail.months = detail.noPrior ? [] : lines.map(l => ({
      ...serialize(l.values, monthFields), uses: l.uses.map(u => serialize(u, useFields)),
    }));
    if (!detail.noPrior) detail.throughMonth = values.throughMonth;
  }
  const personal = ['identities', 'deductions', 'openings'].includes(page);
  return {
    ...ref, action: source ? 'correct' : 'create',
    from: values.from, until: values.until || undefined,
    authorityId: values.authorityId || undefined,
    purposeVersion: values.purposeVersion || undefined,
    ...(personal && { scopeId: values.scopeId, personId: values.personId }),
    [sourceNames[page]]: detail,
  };
}
