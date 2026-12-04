import type { Models } from '@chnhcm/api-client';

type ObjectType = Models['BusinessObjectType'];
type FieldKey = Exclude<keyof ObjectType, 'name' | 'aliases' | 'testCases'> | 'caseFiles' | 'caseNames';
type Field = { key: FieldKey; label: string; width: number };
type ColumnGroup = { key: string; label: string; fields: Field[]; compact: FieldKey[] };

export const groups: ColumnGroup[] = [
  {
    key: 'overview', label: '业务概览', compact: ['module', 'model', 'roles', 'menu'],
    fields: [
      { key: 'module', label: '所属模块', width: 88 },
      { key: 'model', label: '对象类别', width: 140 },
      { key: 'menu', label: '正常办理入口', width: 250 },
      { key: 'unit', label: '维护单位', width: 155 },
      { key: 'roles', label: '维护和使用角色', width: 240 },
    ],
  },
  {
    key: 'maintenance', label: '办理与历史', compact: ['identity', 'dates', 'lifecycle'],
    fields: [
      { key: 'key', label: '类型键', width: 100 },
      { key: 'parent', label: '父对象', width: 110 },
      { key: 'identity', label: '身份与管理范围', width: 180 },
      { key: 'entrySummary', label: '已知入口摘要', width: 225 },
      { key: 'dates', label: '日期与详情读法', width: 210 },
      { key: 'lifecycle', label: '生命周期、更正与原件', width: 260 },
    ],
  },
  {
    key: 'sources', label: '合同与实现', compact: ['contract', 'pageSource', 'serverSource'],
    fields: [
      { key: 'contract', label: '业务合同', width: 250 },
      { key: 'pageSource', label: '页面实现', width: 245 },
      { key: 'serverSource', label: '服务端实现', width: 270 },
    ],
  },
  {
    key: 'checks', label: '验证与复核', compact: ['selection', 'verifiedScope', 'reviewConditions'],
    fields: [
      { key: 'selection', label: '样本或选行条件', width: 156 },
      { key: 'verifiedScope', label: '验证范围', width: 158 },
      { key: 'reviewConditions', label: '复核条件', width: 170 },
      { key: 'evidence', label: '已有验收', width: 192 },
      { key: 'caseNames', label: '相关隔离用例', width: 210 },
      { key: 'caseFiles', label: '可重跑用例定位', width: 212 },
    ],
  },
];

const allColumns: ColumnGroup = {
  key: 'all', label: '全部列', fields: groups.flatMap((group) => group.fields),
  compact: ['module', 'model', 'unit', 'roles', 'verifiedScope'],
};
export const views = [...groups, allColumns];
export function columnView(value: string | null) {
  return views.find((view) => view.key === value) ?? groups[0];
}

export function fieldValues(row: ObjectType, field: FieldKey, parentName?: string): string[] {
  switch (field) {
    case 'parent':
      return parentName ? [parentName] : [];
    case 'caseNames':
      return [...new Set(row.testCases.map((test) => test.name))];
    case 'caseFiles':
      return [...new Set(row.testCases.map((test) => test.file))];
    case 'evidence':
      return row.evidence;
    default:
      return [row[field]];
  }
}
