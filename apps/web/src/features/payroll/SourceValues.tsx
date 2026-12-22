import { Fragment } from 'react';
import { Button, MenuItem, Stack } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField } from '@chnhcm/ui';
import { memberFields, bracketFields, monthFields, sourceFields, useFields, type Fields, type Line, type SourceDraft, type Values } from './sourceFields';
import type { SourcePage } from './sourceRequests';

type ValueProps = { row?: string; fields: Fields; values: Values; change?: (values: Values) => void };
function Inputs({ fields, values, change, row }: ValueProps) {
  return fields.map(([key, label, type]) => {
    const value = values[key] ?? '';
    const unit = type === 'money' ? '元' : type === 'rate' ? '%' : '';
    const options = typeof type === 'object' ? type : undefined;
    if (!change || type === 'reference') {
      return !value ? null : <ObjectDetailField key={key} label={label}>
        {options && Object.hasOwn(options, value) ? options[value] : value + unit}
      </ObjectDetailField>;
    }
    const evidence = key === 'housingAverage2024Cents' || key === 'housingProof2024';
    const required = !evidence || !!(values.housingAverage2024Cents?.trim() || values.housingProof2024?.trim());
    const title = unit ? label + '（' + unit + '）' : label;
    return <ObjectTextField key={key} label={title} required={required}
      data-source-field={row ? row + '的' + title : title}
      slotProps={options || type === 'day' ? undefined : { htmlInput: { pattern: '.*\\S.*' } }}
      type={type === 'day' ? 'date' : 'text'} value={value} select={!!options}
      placeholder={type === 'month' ? 'YYYY-MM' : undefined}
      onChange={event => change({ ...values, [key]: event.target.value })}>
      {options && Object.entries(options).map(([id, name]) => <MenuItem key={id} value={id} disabled={key === 'eligibility' && id === 'exempt'}>{name}</MenuItem>)}
    </ObjectTextField>;
  });
}

type Props = { page: SourcePage; draft: SourceDraft; change?: (draft: SourceDraft) => void };
export function SourceValues({ page, draft: { values, lines }, change }: Props) {
  const opening = page === 'openings';
  const definition = page === 'definitions';
  const nested = definition || page === 'taxPolicies' || (opening && values.noPrior === 'false');
  const lineName = definition ? '成员' : opening ? '所得月' : '税率档次';
  const setLines = (rows: Line[]) => change?.({ values, lines: rows });
  const replace = (index: number, row: Line) => setLines(lines.map((l, i) => i === index ? row : l));
  return <>
    <ObjectDetailSection title="登记内容">
      <Inputs values={values} fields={[
        ...sourceFields[page],
        ...((opening && nested) ? [['throughMonth', '截至月份', 'month']] as Fields : []),
      ]} change={change && (v => change({ lines, values: v }))} />
    </ObjectDetailSection>
    {nested && <>
      {lines.map((row, i) => <Fragment key={i}>
        <ObjectDetailSection title={lineName + ' ' + (i + 1)}>
          <Inputs row={'第 ' + (i + 1) + ' 个' + lineName} fields={definition ? memberFields : opening ? monthFields : bracketFields} values={row.values}
            change={change && (v => replace(i, { ...row, values: v }))} />
          {row.uses.map((use, j) => <Fragment key={j}>
            <Inputs row={'第 ' + (i + 1) + ' 个所得月第 ' + (j + 1) + ' 条扣除明细'} fields={useFields} values={use}
              change={change && (v => replace(i, { ...row, uses: row.uses.map((u, k) => k === j ? v : u) }))} />
            {change && <Button onClick={() => replace(i, { ...row, uses: row.uses.filter((_, k) => k !== j) })}>移除扣除明细 {j + 1}</Button>}
          </Fragment>)}
          {change && <Stack direction="row" flexWrap="wrap">
            {opening && <Button onClick={() => replace(i, { ...row, uses: [...row.uses, {}] })}>添加扣除明细</Button>}
            <Button onClick={() => setLines(lines.filter((_, k) => k !== i))}>移除{lineName} {i + 1}</Button>
          </Stack>}
        </ObjectDetailSection>
      </Fragment>)}
      {change && <Button data-add-line={!lines.length ? lineName : undefined}
        onClick={() => setLines([...lines, { values: {}, uses: [] }])}>添加{lineName}</Button>}
    </>}
  </>;
}
