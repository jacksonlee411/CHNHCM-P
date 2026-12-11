import type { Models } from '@chnhcm/api-client';

type PayrollLine = Models['PayrollLine'];

export function originalNumber(line: PayrollLine, index: number) {
  return 'originalLine' in line && typeof line.originalLine === 'number' ? line.originalLine : index + 1;
}

export function resultName(line: PayrollLine) {
  if ('resultItemName' in line && typeof line.resultItemName === 'string') return line.resultItemName;
  return line.resultItem === 'ABSENCE' || line.time?.kind === 'absence' ? '无薪缺勤' : line.bonus?.name || line.allowance?.name || '基本工资';
}
