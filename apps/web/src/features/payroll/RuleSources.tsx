import { MenuItem, Typography } from '@mui/material';
import { ObjectDetailField, ObjectTextField as Field } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';

type Preview = Models['PayrollCalculationRuleActionPreview'];
type Element = Models['PayrollCalculationElement'];

// A component may have more than one purpose during this interval. Keep the
// server's labels and ordering together on the single value the command takes.
export function sourceChoices(components: Preview['sourceComponents'], prior?: Element[], inserting = false) {
  if (!components) return;
  const labels = new Map<string, string[]>();
  for (const item of components) {
    const uses = labels.get(item.id) ?? [];
    const purpose = item.purpose === 'BASE_PAY' ? '基本工资' : '周期津贴';
    uses.push([item.planCode, item.code, item.name, purpose].join(' · '));
    labels.set(item.id, uses);
  }
  const names = new Map<string, number>();
  for (const uses of labels.values()) {
    const label = uses.join(' / ');
    names.set(label, (names.get(label) ?? 0) + 1);
  }
  const options = Array.from(labels, ([id, uses]) => {
    const label = uses.join(' / ');
    return { id, label: names.get(label) === 1 ? label : label + ' · ' + id };
  });
  function retained(element: Element) {
    const saved = prior?.find(row => row.id === element.id && row.method === 'ADOPTED_AMOUNT')?.sourceComponentId;
    return saved && !labels.has(saved) ? saved : undefined;
  }
  function selected(element: Element) {
    const source = element.sourceComponentId;
    return source && (labels.has(source) || retained(element) === source) ? source : '';
  }
  return { options, retained, selected, inserting };
}
export type RuleChoices = ReturnType<typeof sourceChoices>;

export function RuleSource({ item, choices, change, readable, disabled }: {
  item: Element; choices?: RuleChoices; disabled?: boolean; change?: (source: string) => void; readable?: Element[];
}) {
  if (!change || !choices) {
    // A readable template does not authorize a June-only selection. During
    // revalidation, expose only a pair confirmed on the currently read row.
    const original = change ? readable?.find(row => row.id === item.id) : item;
    return original?.sourceComponentId && original.sourceComponentId === item.sourceComponentId
      ? <ObjectDetailField label="来源组成项号">{original.sourceComponentId}</ObjectDetailField>
      : null;
  }
  const retained = choices.retained(item), selected = choices.selected(item);
  return <>
    {!choices.options.length && <Typography role="status">本次没有可选的来源组成项</Typography>}
    {item.sourceComponentId && !selected && <Typography role="status">请重新选择本次适用的来源组成项。</Typography>}
    {retained && <Typography>原来源已不供新选，仅可在本项目沿用。</Typography>}
    <Field required select label="来源组成项" value={selected} disabled={disabled || !retained && !choices.options.length}
      onChange={event => change(event.target.value)}>
      {retained && <MenuItem value={retained}>
        {choices.inserting ? '沿用拟生效日原来源' : '保留原来源'} · {retained}
      </MenuItem>}
      {choices.options.map(option => <MenuItem value={option.id} key={option.id}>{option.label}</MenuItem>)}
    </Field>
  </>;
}
