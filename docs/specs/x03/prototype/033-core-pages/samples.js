// Illustrative records for this offline, disposable design review.
let sampleTime = '2026-12-02 10:00:00';
const people = [
  { id: 'wang.hr', name: '小王', unit: '华东业务单元' },
  { id: 'xu.hr', name: '徐宁', unit: '华东业务单元' },
  { id: 'lin.sec', name: '林岚', unit: '华东业务单元' },
  { id: 'zhou.hr', name: '周原', unit: '华东业务单元' },
  { id: 'wang.ops.east', name: '小王', unit: '华东业务单元' },
  { id: 'chen.hr', name: '小陈', unit: '华东业务单元' },
];
const scopes = {
  pay: { name: '任职责任范围', target: '任职', fields: '负责部门、是否含下级、准用计划' },
  org: { name: '华东组织名录范围', target: '组织', fields: '华东业务单元' },
};
const fields = {
  pay1: {
    name: '调薪所需字段',
    read: '个人基本工资金额、调薪原因',
    write: '个人基本工资金额、调薪原因',
  },
  pay2: {
    name: '调薪字段（含计划组成）',
    read: '个人基本工资金额、调薪原因、本笔采用的计划和组成',
    write: '个人基本工资金额、调薪原因',
  },
  name1: { name: '名录识别字段', read: '编码、名称', write: '未授予可写字段' },
};
const roles = {
  salary: {
    definition: 'salary',
    name: '基本工资调薪',
    module: '人员名录 › 薪酬',
    actions: '调薪、采用基本工资计划',
    purposes: ['工资办理'],
    scope: 'pay',
    field: 'pay1',
  },
  dept: {
    name: '部门名录查阅',
    module: '部门 › 部门名录',
    actions: '查看部门',
    purposes: ['查看部门'],
    scope: 'org',
    field: 'name1',
  },
  org: {
    name: '组织名录查阅',
    module: '设置 › 组织配置',
    actions: '查看部门、选择管理业务单元',
    purposes: ['查看部门', '选择管理业务单元'],
    scope: 'org',
    field: 'name1',
  },
};
fields.limited = { name: '工资金额维护字段', read: fields.pay2.read, write: '个人基本工资金额' };
const roleRecords = Object.fromEntries(
  Object.entries(roles).map(([id, r]) => [id, [{ ...r, day: '2026-12-01' }]]),
);
roleRecords.salary.push(
  { ...roles.salary, day: '2026-12-05', field: 'pay2' },
  { ...roles.salary, day: '2026-12-10', field: 'limited' },
);
let stopped = false;
function applyExampleTime() {
  const day = sampleTime.slice(0, 10);
  for (const [id, records] of Object.entries(roleRecords)) {
    const current = records.filter((row) => row.day <= day).at(-1);
    roles[id] = { ...(current || records[0]), available: !!current && !current.inactive };
  }
  for (const g of grants) {
    if (g.status === '已撤销') continue;
    g.status =
      g.end !== '长期' && g.end <= sampleTime
        ? '已到期'
        : g.start > sampleTime
          ? '待生效'
          : !roles[g.role]?.available
            ? '角色停用'
            : stopped && roles[g.role].field === 'pay1'
              ? '策略已停用'
              : '生效中';
  }
}
const grants = [
  {
    id: '097bb83d-a0ee-463e-a163-d5fd67c51001',
    owner: 'wang.hr',
    role: 'salary',
    source: '本职',
    purpose: '工资办理',
    scope: '运营部及下级',
    plan: '计划 A（月薪）',
    start: '2026-12-01 09:00:00',
    end: '长期',
    status: '生效中',
  },
  {
    id: 'a38d0214-72b9-4c42-8907-71e21ccbf220',
    owner: 'wang.hr',
    role: 'salary',
    source: '限时代理',
    purpose: '工资办理',
    scope: '运营部及下级',
    plan: '计划 A（月薪）',
    start: '2026-12-01 09:00:00',
    end: '2026-12-07 18:00:00',
    status: '生效中',
  },
  {
    id: '6632b5cc-2d6d-4e6f-8d4e-201859096313',
    owner: 'wang.hr',
    role: 'dept',
    source: '本职',
    purpose: '查看部门',
    scope: '华东业务单元',
    plan: '',
    start: '2026-12-10 09:00:00',
    end: '长期',
    status: '待生效',
  },
  {
    id: 'fec361de-6603-4e64-a073-7b5ab82d5a30',
    owner: 'zhou.hr',
    role: 'salary',
    source: '本职',
    purpose: '工资办理',
    scope: '运营部',
    plan: '计划 A（月薪）',
    start: '2026-12-05 09:00:00',
    end: '长期',
    status: '待生效',
  },
  {
    id: 'd895a833-a4c4-44ab-bfae-e7a8b92cc640',
    owner: 'chen.hr',
    role: 'salary',
    source: '本职',
    purpose: '工资办理',
    scope: '运营部',
    plan: '计划 A（月薪）',
    start: '2026-11-01 09:00:00',
    end: '长期',
    status: '已撤销',
  },
];
grants.push({ ...grants[0], owner: 'xu.hr', id: 'cd71b4ae-ed43-49ca-b7b2-47e225400005' });
for (const grant of grants) {
  const original = roleRecords[grant.role].filter((record) => record.day <= grant.start.slice(0, 10)).at(-1) ?? roleRecords[grant.role][0];
  grant.issuedRole = { ...original };
}
applyExampleTime();
const management = { owner: 'lin.sec', role: 'salary', name: '华东调薪授权管理', end: '2026-12-31 18:00:00' };
const exampleLog = [
  {
    owner: 'wang.hr',
    role: 'salary',
    grant: grants[0].id,
    time: grants[0].start,
    action: '授予本职',
    by: '陈瑜',
  },
  {
    owner: 'wang.hr',
    role: 'salary',
    grant: grants[1].id,
    time: grants[1].start,
    action: '授予限时代理',
    by: '陈瑜',
  },
];
