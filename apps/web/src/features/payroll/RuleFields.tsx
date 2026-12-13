import { Button, MenuItem, Stack, Typography } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField as Field } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { RuleSource, type RuleChoices } from './RuleSources';
import { unitName } from './OnceInputFields';

type Element = Models['PayrollCalculationElement'];
type Rounding = Models['PayrollCalculationRounding'];
export type RuleContents = { elements: Element[]; roundingRules: Rounding[] };
const removed = (items: { id: string }[], id?: string) => !!id && !items.some(item => item.id === id);
// A removed choice must still be visible until the author replaces it.
// Leave order, cycles and processing constraints to the service.
export const hasRemovedChoice = ({ elements, roundingRules }: RuleContents) =>
  elements.some(row => removed(roundingRules, row.roundingId) ||
    row.bases?.some(base => removed(elements, base.elementId)));
export const newElement = (): Element => ({
  id: crypto.randomUUID(), name: '', code: '', method: 'FIXED', proration: 'NONE',
});
const methods = { FIXED: '固定金额', PER_UNIT: '按确认数量', PERCENTAGE: '按比例', BANDED: '分档单价', ADOPTED_AMOUNT: '采用已核金额' };
const directions = { HALF_UP: '四舍五入', TOWARD_ZERO: '向零取整', AWAY_FROM_ZERO: '远离零取整' };
const stages = { FULL_VALUE: '完整期金额', COVERED_VALUE: '分摊后金额' };
const scopes = { FULL_PERIOD: '完整期', COVERED: '已覆盖期间' };
const quantities = { attendance: '出勤天数', absence: '无薪缺勤天数' };
const options = (choices: Record<string, string>) =>
  Object.entries(choices).map(([key, text]) => <MenuItem key={key} value={key}>{text}</MenuItem>);
const replace = <T,>(list: T[], index: number, item: T) => list.map((old, i) => i === index ? item : old);
const without = <T,>(list: T[], index: number) => list.filter((_, i) => i !== index);
const measuresDays = (method: Element['method']) => method === 'PER_UNIT' || method === 'BANDED';

export function RuleFields({ contents, update, choices, readable, manualUnits, disabled = false }: {
  contents: RuleContents; choices?: RuleChoices; readable?: Element[];
  manualUnits?: ReadonlyMap<string, string>; disabled?: boolean;
  update?: (next: RuleContents, manualUnits?: ReadonlyMap<string, string>) => void;
}) {
  const { elements, roundingRules } = contents;
  const roundingText = (r: Rounding) => [r.name, stages[r.stage], directions[r.direction],
    Number.isNaN(r.places) ? '小数位未填' : '保留 ' + r.places + ' 位小数'].join(' · ');
  const labels = roundingRules.map(roundingText);
  const duplicates = new Set(labels.filter((label, index) => labels.indexOf(label) !== index));
  const roundingLabels = new Map(roundingRules.map((r, i) => [r.id,
    duplicates.has(labels[i]) ? labels[i] + ' · ' + r.id : labels[i]]));
  const setElements = (items: Element[], units = manualUnits) => update?.({ ...contents, elements: items }, units);
  const setRounding = (items: Rounding[]) => update?.({ ...contents, roundingRules: items });
  const move = (i: number, j: number) => {
    const next = [...elements];
    [next[i], next[j]] = [next[j], next[i]];
    setElements(next);
  };
  return <>
    <ObjectDetailSection title="取整规则">
      {roundingRules.map((r, i) => {
        const patch = (change: Partial<Rounding>) => setRounding(replace(roundingRules, i, { ...r, ...change }));
        return update ? <Stack key={r.id} spacing={1}>
          {duplicates.has(labels[i]) && <ObjectDetailField label="取整规则号">{r.id}</ObjectDetailField>}
          <Field required label="取整规则名称" value={r.name} onChange={e => patch({ name: e.target.value })} />
          <Field select disabled={disabled} label="取整环节" value={r.stage} onChange={e => patch({ stage: e.target.value as Rounding['stage'] })}>{options(stages)}</Field>
          <Field select disabled={disabled} label="取整方法" value={r.direction} onChange={e => patch({ direction: e.target.value as Rounding['direction'] })}>{options(directions)}</Field>
          <Field required type="number" label="保留小数位" value={Number.isNaN(r.places) ? '' : r.places}
            onChange={e => patch({ places: e.target.value === '' ? NaN : Number(e.target.value) })} />
          <Button onClick={() => setRounding(without(roundingRules, i))}>移除取整规则</Button>
        </Stack> : <ObjectDetailField key={r.id} label={duplicates.has(labels[i]) ? r.name + ' · ' + r.id : r.name}>{stages[r.stage]} · {directions[r.direction]} · 保留 {r.places} 位小数</ObjectDetailField>;
      })}
      {update && <Button onClick={() => setRounding([...roundingRules, {
        id: crypto.randomUUID(), name: '', direction: 'HALF_UP', stage: 'COVERED_VALUE', places: 2,
      }])}>添加取整规则</Button>}
      {!update && !roundingRules.length && <Typography>未指定取整规则</Typography>}
    </ObjectDetailSection>
    {elements.map((item, i) => {
      const change = (next: Element) => setElements(replace(elements, i, next));
      const patch = (fields: Partial<Element>) => change({ ...item, ...fields });
      const { id, code, name, method, proration, minimum, maximum, roundingId, months, bases = [], bands = [] } = item;
      const switchMethod = (next: Element['method']) => {
        // A confirmation's DAY is not a manual choice. Only the active
        // method's fields belong in the draft sent to Go.
        const units = new Map(manualUnits);
        if (!measuresDays(method)) {
          if (item.unit) units.set(id, item.unit);
          else units.delete(id);
        }
        const element: Element = {
          id, code, name, method: next, months,
          proration: measuresDays(next) ? 'NONE' : proration,
          ...(next !== 'ADOPTED_AMOUNT' && { minimum, maximum, roundingId }),
        };
        if (!measuresDays(next)) {
          element.unit = units.get(id);
          units.delete(id);
        } else if (measuresDays(method)) {
          element.quantityKind = item.quantityKind;
          element.unit = item.unit;
        }
        setElements(replace(elements, i, element), units);
      };
      const amount = (key: 'amount' | 'rate' | 'percent' | 'minimum' | 'maximum', label: string, required = true) =>
        update ? <Field label={label} value={item[key] ?? ''} required={required}
          onChange={e => patch({ [key]: e.target.value || undefined })} />
          : item[key] != null && <ObjectDetailField label={label}>{item[key]}</ObjectDetailField>;
      return <ObjectDetailSection title={'处理列表 · 第 ' + (i + 1) + ' 项'} key={id}>
        {update ? <>
          <Stack direction="row" flexWrap="wrap">
            <Button disabled={i === 0} onClick={() => move(i, i - 1)}>上移</Button>
            <Button disabled={i === elements.length - 1} onClick={() => move(i, i + 1)}>下移</Button>
            <Button onClick={() => {
              const units = new Map(manualUnits);
              units.delete(id);
              setElements(without(elements, i), units);
            }}>移除项目</Button>
          </Stack>
          <Field label="项目编号" required value={code} onChange={e => patch({ code: e.target.value })} />
          <Field label="项目名称" required value={name} onChange={e => patch({ name: e.target.value })} />
          <Field select disabled={disabled} label="计价方式" value={method}
            onChange={e => switchMethod(e.target.value as Element['method'])}>{options(methods)}</Field>
        </> : <ObjectDetailField label={name}>{code} · {methods[method]}</ObjectDetailField>}
        {method === 'FIXED' && amount('amount', '固定金额（元）')}
        {method === 'ADOPTED_AMOUNT' && <RuleSource disabled={disabled} item={item} choices={choices} readable={readable}
          change={update && (sourceComponentId => patch({ sourceComponentId }))} />}
        {!measuresDays(method) && (update
          ? <Field label="一次输入单位" helperText="按单价和数量录入时使用，例如天的代码为 DAY"
            value={item.unit ?? ''} onChange={e => patch({ unit: e.target.value || undefined })} />
          : <ObjectDetailField label="一次输入单位">{!item.unit ? '未设置'
            : <span style={{ whiteSpace: 'pre-wrap' }}>{unitName(item.unit, true)}</span>}
          </ObjectDetailField>)}
        {measuresDays(method) && (update
          ? <Field required select disabled={disabled} label="确认数量" value={item.quantityKind ?? ''}
            onChange={e => patch({ quantityKind: e.target.value as Element['quantityKind'], unit: 'DAY' })}>{options(quantities)}</Field>
          : item.quantityKind && <ObjectDetailField label="确认数量">{quantities[item.quantityKind]}</ObjectDetailField>)}
        {method === 'PER_UNIT' && amount('rate', '单价（元／天）')}
        {method === 'BANDED' && <>
          {bands.map((band, n) => {
            const editBand = (key: keyof typeof band, value: string) =>
              patch({ bands: replace(bands, n, { ...band, [key]: value || undefined }) });
            return update ? <Stack key={n}>
              <Field required label="起始数量" value={band.from ?? ''} onChange={e => editBand('from', e.target.value)} />
              <Field label="截止数量（不含）" value={band.until ?? ''} onChange={e => editBand('until', e.target.value)} />
              <Field required label="分档单价" value={band.rate ?? ''} onChange={e => editBand('rate', e.target.value)} />
              <Button onClick={() => patch({ bands: without(bands, n) })}>移除分档</Button>
            </Stack> : <ObjectDetailField label={'第 ' + (n + 1) + ' 档'} key={n}>{band.from} 起
              {band.until && '，小于 ' + band.until} · 单价 {band.rate}</ObjectDetailField>;
          })}
          {update && <Button onClick={() => patch({ bands: [...bands, { from: '', rate: '' }] })}>添加分档</Button>}
        </>}
        {method === 'PERCENTAGE' && <>
          {amount('percent', '比例（%）')}
          {bases.map((base, n) => {
            const editBase = (change: Partial<typeof base>) => patch({ bases: replace(bases, n, { ...base, ...change }) });
            const missing = removed(elements, base.elementId);
            return update ? <Stack key={n}>
              <Field required select disabled={disabled} label="基准项目" value={base.elementId}
                error={missing} helperText={missing && '基准项目已移除，请重新选择或移除这项基准。'}
                onChange={e => editBase({ elementId: e.target.value })}>
                {missing && <MenuItem disabled value={base.elementId}>已移除 · {base.elementId}</MenuItem>}
                {elements.map(v => <MenuItem value={v.id} key={v.id}>{v.code} · {v.name}</MenuItem>)}
              </Field>
              <Field select disabled={disabled} label="基准范围" value={base.scope} onChange={e => editBase({ scope: e.target.value as typeof base.scope })}>{options(scopes)}</Field>
              <Button onClick={() => patch({ bases: without(bases, n) })}>移除基准</Button>
            </Stack> : <ObjectDetailField key={n} label="基准项目">{elements.find(v => v.id === base.elementId)?.code} · {scopes[base.scope]}</ObjectDetailField>;
          })}
          {update && <Button onClick={() => patch({ bases: [...bases, { elementId: '', scope: 'FULL_PERIOD' }] })}>添加基准</Button>}
        </>}
        {method !== 'ADOPTED_AMOUNT' && <>
          {amount('minimum', '下限（元）', false)}
          {amount('maximum', '上限（元）', false)}
        </>}
        {update ? <>
          {!measuresDays(method) && <Field select disabled={disabled} label="期间分摊" value={proration} onChange={e => patch({ proration: e.target.value as Element['proration'] })}>
            <MenuItem value="NONE">不分摊</MenuItem><MenuItem value="CALENDAR">按工资日历</MenuItem>
          </Field>}
          {method !== 'ADOPTED_AMOUNT' && <Field select disabled={disabled} label="取整规则" value={roundingId ?? ''}
            error={removed(roundingRules, roundingId)}
            helperText={removed(roundingRules, roundingId) && '取整规则已移除，请重新选择或选「不指定」。'}
            onChange={e => patch({ roundingId: e.target.value || undefined })}>
            <MenuItem value="">不指定</MenuItem>
            {removed(roundingRules, roundingId) && <MenuItem disabled value={roundingId}>已移除 · {roundingId}</MenuItem>}
            {roundingRules.map(r => <MenuItem key={r.id} value={r.id}>{roundingLabels.get(r.id)}</MenuItem>)}
          </Field>}
          <Field select disabled={disabled} label="生成控制 · 适用月份" value={months ?? []}
            slotProps={{ select: { multiple: true } }}
            onChange={e => patch({ months: Array.from(e.target.value, Number) })}>
            {Array.from({ length: 12 }, (_, n) => <MenuItem value={n + 1} key={n}>{n + 1} 月</MenuItem>)}
          </Field>
        </> : <>
          <ObjectDetailField label="期间分摊">{proration === 'CALENDAR' ? '按工资日历' : '不分摊'}</ObjectDetailField>
          {roundingId && <ObjectDetailField label="取整规则">{roundingLabels.get(roundingId)}</ObjectDetailField>}
          <ObjectDetailField label="生成条件">{months?.length ? months.join('、') + ' 月' : '所有月份'}</ObjectDetailField>
        </>}
      </ObjectDetailSection>;
    })}
    {update && <Button onClick={() => setElements([...elements, newElement()])}>添加项目</Button>}
  </>;
}
