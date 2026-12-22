import { api, unwrap, type Models } from '@chnhcm/api-client';

export type Area = 'accounts' | 'roles' | 'grants';
export type View = Models['AccessManagementView'];
export type Definition = Models['AccessDefinition'];
export type Command = Omit<
  Models['AccessManagementCommand'],
  'instanceId' | 'requestId'
>;
export type Grant = Models['AccessManagedGrant'];
export type Session = Models['Principal'];
export const accessPath = '/settings/security';
export const areaNames: Record<Area, string> = {
  accounts: '账号',
  roles: '角色',
  grants: '授权',
};
export const captions: Record<string, string> = {
  account: '账号管理',
  credential: '凭据重置',
  role: '角色',
  policy: '策略管理',
  assign: '业务授权',
  delegate: '管理职责委派',
  scope: '范围策略',
  fields: '字段策略',
  active: '启用',
  disabled: '停用',
  future: '待生效',
  expired: '已到期',
  revoked: '已撤销',
  duty: '本职',
  proxy: '限期代理',
  development: '开发样本',
  migration: '存量迁入',
  bu: '业务单元',
  department: '部门',
  staffingquota: '岗位核编',
  directory: '人员识别', employment: '指定任期职务信息', basepay: '个人基本工资',
  person:'人员', employer:'用人单位', number:'人员编号', arrangement:'任职安排', basis:'任职依据', awardHistory:'核定历史',
  quantity: '工时数量',
  position: '岗位',
  enterprise: '企业',
  compplan: '薪酬计划', graderate: '职级薪标', grade: '职级',
  components: '计划组成项', rates: '薪标关联', minimum: '薪标下限', guidance: '薪标指导额', maximum: '薪标上限',
  percentage: '比例', description: '说明', operator: '经办人', gradeId: '适用职级', currency: '币种',
  frequency: '频率', unit: '单位', precision: '小数位数', form: '金额形式',
  hrservicecatalog: 'HR 服务目录',
  hrserviceobject: '服务归属登记与移交',
  hrservice: 'HR 服务分工',
  hr_service: '按 HR 服务范围',
  serviceAssignment: '服务归属指派与移交',
  serviceRelationship: '服务范围的工作关系',
  serviceContract: '关系合同资料',
  serviceCount: '报告汇总',
  serviceDetail: '报告名单',
  serviceOriginal: '报告原件',
  servicePublication: '报告快照发布',
  serviceExport: '报告导出',
  serviceDownload: '报告下载',
  serviceCatalog: 'HR 服务目录资料',
  serviceResponsibility: '服务归属资料',
  instance: '实例直管',
  additional_job: '按职务兼岗', assignment: '任职办理',
  direct_hire: '按职务直接首聘', registration: '人员登记', hire: '入职',
  document: '主要证件', 'missing.document': '缺少证件提示', 'missing.expiryDate': '证件有效期提示',
  'missing.inspection': '证件核验提示', country: '国家/地区', state: '国家/地区状态', phoneCode: '国际电话区号',
  subjectType: '主体类型', countryRegionId: '国家/地区引用', assignmentpolicy: '任职与占编规则',
  jobfunction: '职类', jobfamily: '职务系列', job: '职务', jobFunctionId: '所属职类', jobFamilyId: '所属职务系列',
  gradeIds: '允许职级',
  code: '编码',
  name: '名称',
  nameEn: '英文名称',
  shortName: '简称',
  managementBuId: '管理业务单元',
  parentDepartmentId: '上级部门',
  departmentPath: '部门路径',
  status: '状态',
  effectiveDate: '生效日期',
  operationType: '业务类型',
  operationReason: '业务原因',
  departmentId: '所属部门',
  quota: '编制额度',
  amount: '工资金额',
  planId: '薪酬计划',
  componentId: '基本工资组成',
  note: '办理说明',
  payroll: '工资核算', rule: '按日用途规则', legalentity: '法律实体', legalpurpose: '主体用途',
  assignment_population:'按部门匹配任职',payroll_attribution:'按计薪归属',payroll_member:'指定计薪任职',payroll_group:'薪资组',
  payroll_source_assignment: '指定来源任职',
  benefit_enrollment_person: '指定福利参与人员',
  payrollRule: '计薪规则',
  inputOperation: '计薪输入处理指令',
  inputTarget: '计薪输入目标',
  inputAmount: '输入金额',
  inputUnit: '输入单位',
  inputRate: '输入单价',
  workDates: '实际日期',
  sourceAudit: '来源经办记录',
  deductionAmount: '福利个人扣费金额',
  tax: '个税扣缴', contribution: '社保公积金',
  tax_principal: '扣缴配置主体', contribution_principal: '参缴配置主体',
  tax_withholding: '扣缴范围 · 指定人员', tax_withholding_all: '扣缴范围 · 范围内全部人员',
  contribution_account: '参缴账户 · 指定人员', contribution_account_all: '参缴账户 · 范围内全部人员',
  taxSetup: '扣缴配置', taxBasis: '个人扣缴资料', taxOpening: '扣缴期初',
  contributionSetup: '参缴配置', contributionBasis: '个人参缴资料',
  contributionEmployerAmount: '参缴单位承担金额',
  employerAmount: '福利单位承担金额',
  enrollmentOption: '福利参与选项',
  enrollmentPeriod: '福利参与期间',
  enrollmentAudit: '福利参与经办记录',
  reason: '原因',
  audit: '办理来源',
  usageState: '占用状态',
  sourceVersion: '来源版本',
  'account.create': '开户',
  'account.reset': '重置凭据',
  'account.enable': '启用账号',
  'account.disable': '停用账号',
  'account.move': '变更管理归属',
  'version.publish': '新增版本',
  'version.disable': '停用版本',
  'grant.issue': '新增授予',
  'grant.revoke': '撤销授予',
  'grant.adopt': '历史授予调整',
  'role.add': '新增生效记录',
  'role.correct': '更正记录',
  'role.delete': '删除记录',
  'mandate.issue': '委派管理职责',
  'mandate.revoke': '撤销管理职责',
  'admin.bootstrap': '首次引导',
  'admin.recover': '恢复管理员',
  'admin.handover': '交接管理员',
  'admin.handover.end': '结束原管理资格',
};
export const label = (value: string) => captions[value] ?? value;
export const fieldName = (field: string) => field === 'scope' ? '计划适用范围' : label(field);
export const managementRightName = (right: string) =>
  right === 'role' ? '角色管理' : label(right);
export const pages = (rights: string[] = []) =>
  (Object.keys(areaNames) as Area[]).filter((area) =>
    ({
      accounts: ['account', 'credential'],
      roles: ['role', 'policy'],
      grants: ['assign', 'delegate'],
    })[area].some((r) => rights.includes(r)),
  );
export const isPaySourceScope = (kind?: string) => kind === 'compplan' || kind === 'graderate' || kind === 'grade';
export const benefitEnrollmentScope = 'benefit_enrollment_person';
export const statutoryKinds = {
  tax_principal: 'tax_principal', contribution_principal: 'contribution_principal',
  tax_withholding: 'tax_withholding', tax_withholding_all: 'tax_withholding',
  contribution_account: 'contribution_account', contribution_account_all: 'contribution_account',
} as const;
export const isStatutory = (kind?: string): kind is keyof typeof statutoryKinds =>
  !!kind && Object.prototype.hasOwnProperty.call(statutoryKinds, kind);
export const isPinnedSource = (kind?: string, role?: Definition) =>
  isStatutory(kind) || kind === 'instance' || kind === 'direct_hire' || kind === 'additional_job' || role?.actions?.some(a => a === 'registration.register' || a === 'hire.check') ||
  kind === 'payroll_source_assignment' || kind === benefitEnrollmentScope || isPaySourceScope(kind) ||
  (kind === 'enterprise' && role?.actions?.some(action => action.startsWith('benefits.deduction.')));
export const isSelectionScope = (kind?: string) =>
  kind === 'assignment_population' || kind === 'payroll_attribution' || kind === 'hr_service';
export const targetName = (v: View, id: string, kind?: string) =>
  [...(kind ? [] : v.owners ?? []), ...(v.targets ?? []), ...(v.owners ?? [])]
    .filter((t) => t.id === id && (kind ? t.kind === kind : !isSelectionScope(t.kind)))
    .map((t) => [t.code, t.name].filter(Boolean).join(' · '))[0] ||
  (isStatutory(kind) ? '原税费目标当前不可用' : kind === 'direct_hire' ? '原首聘范围当前不可用' :
   kind === 'additional_job' ? '原兼岗范围当前不可用' :
    kind === 'person' && !id ? '原人员范围当前不可用' : id ? '原范围 ' + id : '待指定归属');
export function scopeName(v: View, d?: Definition) {
  const kind = d?.targetKind;
  const target = targetName(v, (isStatutory(kind) ? d?.id : d?.targetId) ?? '', kind);
  if (!isStatutory(kind)) return target;
  const person = d?.statutoryPersonId;
  const name = v.targets?.find(t => t.kind === 'person' && t.id === person);
  const specified = kind === 'tax_withholding' || kind === 'contribution_account';
  return [label(kind), target, specified ? (name ? [name.code, name.name].filter(Boolean).join(' · ') : '原人员当前不可用') : '', d?.statutoryAt].filter(Boolean).join(' · ');
}
export const versionName = (v: Definition) => v.kind === 'role' ? v.name : v.name + ' · V' + v.number;
export const version = (v: View, kind: string, id?: string) =>
  v.versions?.find((d) => d.id === id && d.kind === kind);
export function availableGrantBinding(v: View, role: Definition, right: string) {
  const policies = [role, version(v, 'scope', role.scope), version(v, 'fields', role.fields)];
  return policies.every(p => p && !p.disabled && p.options?.includes(right));
}
export const read = (
  area: Area | 'context',
  query: Record<string, string | number> = {},
) =>
  api
    .GET('/api/v1/access/{area}', { params: { path: { area }, query } })
    .then(unwrap);
const receipt = (r: Models['AccessManagementResult']) => ({
  ...r,
  submissionId: r.requestId,
  outcome:
    r.operation === 'submission.closed'
      ? ('not_applied' as const)
      : ('accepted' as const),
});
export const send = (s: Session, d: Command, id: string) =>
  api
    .POST('/api/v1/access/commands', {
      params: { header: { 'X-CSRF-Token': s.csrf } },
      body: { ...d, instanceId: s.instanceId, requestId: id },
    })
    .then(unwrap)
    .then(receipt);
export const resolve = (s: Session, id: string) =>
  api
    .POST('/api/v1/access/submissions/{id}/resolve', {
      params: { path: { id }, header: { 'X-CSRF-Token': s.csrf } },
    })
    .then(unwrap)
    .then(receipt);

export const previewManagement = (s: Session, d: Command) =>
  api.POST('/api/v1/access/preview', {
    params: { header: { 'X-CSRF-Token': s.csrf } },
    body: { ...d, instanceId: s.instanceId, requestId: crypto.randomUUID() },
  }).then(unwrap);
