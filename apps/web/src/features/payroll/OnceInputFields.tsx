import { useLayoutEffect, useRef } from 'react';
import { Button, MenuItem, Stack } from '@mui/material';
import { Link } from 'react-router-dom';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField as Field, recordedTime } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { rememberDetailOpener } from '../../shared/navigation';

type Input = Models['OnceInput'];
type Option = Models['OnceInputTargetOption'];
type Override = Models['OnceInputOverrideOption'];
const purposes = { BASE_PAY: '基本工资', RECURRING_ALLOWANCE: '个人津贴', ORDINARY: '常规实例' };

function individual(row: Option, key: string): Override | undefined {
  const matches = row.overrideOptions?.filter(entry => entry.overrideTarget === key);
  return matches?.length === 1 ? matches[0] : undefined;
}

export function overrideLabel(row: Option, key: string) {
  const item = individual(row, key);
  return item ? `${purposes[item.purpose]} · ${item.from} 至 ${item.until}（不含） · ${key}` : key;
}

// The common forms on a multi-target row do not authorize any individual award.
export function overrideForms(row: Option | undefined, key: string) {
  if (!key || !row?.overrideTargets?.includes(key)) return;
  if (row.overrideTargets.length === 1) return row;
  return individual(row, key);
}
export const directives = { ADD: '附加', OVERRIDE: '覆盖', ZERO: '本实例按零计算', STOP: '停止处理' };
export type Directive = keyof typeof directives;
export const sameTarget = (a: Input['target'], b: NonNullable<Input['target']>) => a?.assignmentId === b.assignmentId &&
  a.periodId === b.periodId && a.calendarId === b.calendarId && a.elementId === b.elementId && a.businessAt === b.businessAt;

export function unitName(unit: string, showCode = false) {
  if (unit === 'DAY') return showCode ? '天（DAY）' : '天';
  return '「' + unit + '」' + (unit.trim() ? '' : '（空白字符）');
}
export function valueSummary(v: Input['value']) {
  return [v?.amount && v.amount + ' 元', v?.rate && '单价 ' + v.rate,
    v?.units ? v.units + (v.unit ? ' ' + unitName(v.unit) : '') :
      v?.unit && '单位 ' + unitName(v.unit)].filter(Boolean).join(' · ');
}
export function inputSummary(row: Input) {
  return [row.target?.businessAt, row.directive && directives[row.directive], valueSummary(row.value),
    row.withdrawn && '已撤行'].filter(Boolean).join(' · ');
}

export function OriginalInput({ row, result, rulePath }: { row: Input; result?: boolean; rulePath?: string }) {
  const t = row.target;
  const { unitProgramId: program, unitProgramRevision: revision } = row;
  return <ObjectDetailSection title={row.withdrawn ? '已撤行' : '输入原件'}>
    <ObjectDetailField label="输入单号">{row.id}</ObjectDetailField>
    <ObjectDetailField label="修订号">{result ? <span id="payroll-result" tabIndex={-1}>{row.revision}</span> : row.revision}</ObjectDetailField>
    {t?.assignmentId && <>
      <ObjectDetailField label="任职">{t.assignmentId}</ObjectDetailField>
      <ObjectDetailField label="所属期">{t.periodId}</ObjectDetailField>
      <ObjectDetailField label="工资日历">{t.calendarId}</ObjectDetailField>
      <ObjectDetailField label="项目">{t.elementId}</ObjectDetailField>
    </>}
    {inputSummary(row) && <ObjectDetailField label="输入内容">
      <span style={{ whiteSpace: 'pre-wrap' }}>{inputSummary(row)}</span>
    </ObjectDetailField>}
    {row.overrideTarget && <ObjectDetailField label="覆盖对象">{row.overrideTarget}</ObjectDetailField>}
    {program && revision && <>
      <ObjectDetailField label="受理规则号">{program}</ObjectDetailField>
      <ObjectDetailField label="受理规则修订">{revision}</ObjectDetailField>
      {result && rulePath && <Link id="input-rule" onClick={rememberDetailOpener}
        state={{ ruleBack: true, fromInput: true }}
        to={rulePath + '?' + new URLSearchParams({ program, revision })}>查看受理规则原件</Link>}
    </>}
    {row.stopUntil && <ObjectDetailField label="停止至该日前">{row.stopUntil}</ObjectDetailField>}
    {row.operator && <ObjectDetailField label="办理人">{row.operator}</ObjectDetailField>}
    {row.recordedAt && <ObjectDetailField label="记录时间"><time dateTime={row.recordedAt}>{recordedTime(row.recordedAt)}</time></ObjectDetailField>}
  </ObjectDetailSection>;
}

function focusPageControl(control: HTMLElement | null) {
  if (!control) return;
  control.focus();
  // A changed list URL resets the scroll area when the rows become ready,
  // after layout effects. Reveal the control only if it still owns focus.
  requestAnimationFrame(() => {
    if (document.activeElement === control) control.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  });
}

// Keep the intent outside the keyed record page. A fresh read can unmount
// its opener, but must never keep the old result count or move focus back
// from a field the user has entered since the page turn.
export function usePayrollPager(page: number, result: { page: number; total: number } | undefined,
  change: (n: number) => void, title: string, failed: boolean, active = true) {
  const turn = useRef<{ to: number; direction: number } | undefined>(undefined);
  const back = useRef<HTMLButtonElement>(null), next = useRef<HTMLButtonElement>(null);
  const status = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const wanted = turn.current;
    if (!wanted) return;
    const opener = wanted.direction > 0 ? next.current : back.current;
    const current = document.activeElement;
    if (wanted.to !== page || (current !== document.body && current !== opener)) {
      turn.current = undefined;
      return;
    }
    if (!active) {
      turn.current = undefined;
      focusPageControl(document.getElementById(title));
      return;
    }
    if (!result && !failed) {
      if (current !== opener) opener?.focus();
      return;
    }
    turn.current = undefined;
    const control = failed ? document.getElementById('payroll-read-error')
      : opener && !opener.disabled && result && result.total > 20 ? opener
      : result && result.total > 20 ? status.current : null;
    focusPageControl(control ?? document.getElementById(title));
  });
  const waiting = !result && !failed && turn.current?.to === page;
  if (!active || !waiting && (!result || result.total <= 20)) return null;
  function move(direction: number) {
    if (!result || failed) return;
    const to = result.page + direction;
    turn.current = { to, direction };
    change(to);
  }
  return <Stack direction="row" alignItems="center" aria-busy={waiting}>
    <Button ref={back} disabled={!!result && result.page <= 1} aria-disabled={waiting || undefined}
      onClick={() => move(-1)}>上一页</Button>
    <span role="status" tabIndex={-1} ref={status}>{result
      ? '第 ' + result.page + ' 页 · 共 ' + result.total + ' 条' : '正在读取第 ' + page + ' 页…'}</span>
    <Button ref={next} disabled={!!result && result.page * 20 >= result.total} aria-disabled={waiting || undefined}
      onClick={() => move(1)}>下一页</Button>
  </Stack>;
}

type Value = Models['OnceInputValue'];
export const measuredValue = (value?: Value) =>
  value?.rate != null || value?.units != null || value?.unit != null;
export type Form = NonNullable<Option['valueForms']>[number];
export function InputValues({ option, form, value, original, update, disabled }: {
  disabled: boolean; option: Option; form?: Form; value: Value; original?: Value; update: (form: Form, value: Value) => void;
}) {
  const forms = option.valueForms ?? [];
  const measured = measuredValue(original);
  const rateVisible = !measured || original?.rate != null;
  const unitsVisible = !measured || original?.units != null;
  if (!forms.length) return null;
  return <>
    {(forms.length > 1 || !form) && <Field select disabled={disabled} label="录入方式" required value={form ?? ''}
        onChange={e => update(e.target.value as Form, {})}>
      {forms.map(f => <MenuItem key={f} value={f}>{f === 'AMOUNT' ? '金额' : '单价和数量'}</MenuItem>)}
    </Field>}
    {form === 'AMOUNT' && <Field label="金额（元）" required value={value.amount ?? ''}
      onChange={e => update(form, { amount: e.target.value })} />}
    {form === 'RATE_UNITS' && <>
      {rateVisible && <Field label="单价" required value={value.rate ?? ''} onChange={e => update(form, { ...value, rate: e.target.value })} />}
      {unitsVisible && <Field label="数量" required value={value.units ?? ''} onChange={e => update(form, { ...value, units: e.target.value })} />}
      {!!option.units?.length && <Field label="单位" select required disabled={disabled} value={option.units.includes(value.unit ?? '') ? value.unit : ''}
        helperText={!option.units.includes(value.unit ?? '') ? '请选择本次适用的单位。' : undefined}
        onChange={e => update(form, { ...value, unit: e.target.value })}>
        {option.units?.map(u => <MenuItem key={u} value={u}><span style={{ whiteSpace: 'pre-wrap' }}>{unitName(u)}</span></MenuItem>)}
      </Field>}
    </>}
  </>;
}
