import { useState } from 'react';
import { Autocomplete, Button, MenuItem, TextField } from '@mui/material';
import { ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { dimensionNames, scopeCandidates, type NamedChoice, type ScopeChoice } from './plans';

export type ScopeDraft = { mode: '' | 'ENTERPRISE' | 'SELECTED'; choices: NamedChoice[]; groups?: string[] };

function ScopePicker({
  dimension,
  businessAt,
  exclude,
  groupIndex,
  value,
  onChange,
}: {
  businessAt: string;
  dimension: ScopeChoice['dimension'];
  exclude: boolean;
  groupIndex?: number;
  value: NamedChoice[];
  onChange: (v: NamedChoice[]) => void;
}) {
  const [search, setSearch] = useState('');
  const list = useRead(JSON.stringify([dimension, search,businessAt]), () => scopeCandidates(dimension, search,businessAt), 'fresh');
  const label = (exclude ? '排除' : '适用') + dimensionNames[dimension];
  const id = 'plan-scope-' + dimension + (exclude ? '-exclude' : groupIndex ? '-group-' + groupIndex : '');
  const options = (list.data ?? []).map((r) => ({ ...r, dimension, exclude }));
  return (
    <ObjectDetailField inputId={id} label={label}>
      <Autocomplete<NamedChoice, true>
        multiple
        id={id}
        options={options}
        value={value}
        filterOptions={(items) => items}
        filterSelectedOptions
        loading={!list.data && !list.error}
        loadingText="正在查询"
        noOptionsText="没有符合条件的对象"
        getOptionKey={(v) => v.id}
        renderOption={({ key, ...props }, v) => (
          <li key={key} {...props}>
            {[
              v.code,
              v.name,
              v.effectiveDate && '自 ' + v.effectiveDate + ' 起',
              v.endExclusive && '至 ' + v.endExclusive + ' 前',
            ]
              .filter(Boolean)
              .join(' ')}
          </li>
        )}
        getOptionLabel={(v) => [v.code, v.name].filter(Boolean).join(' ')}
        isOptionEqualToValue={(a, b) => a.id === b.id}
        onChange={(_, v) => onChange(v)}
        onInputChange={(_, v, why) => {
          if (why === 'input' || why === 'clear') setSearch(v);
        }}
        renderInput={(p) => <TextField {...p} variant="standard" error={!!list.error} helperText={list.error} />}
      />
    </ObjectDetailField>
  );
}
export function PlanScopeEditor({
  dimensions,
  businessAt,
  value,
  onChange,
  error,
}: {
  dimensions: ScopeChoice['dimension'][];
  businessAt: string;
  value: ScopeDraft;
  onChange: (v: ScopeDraft) => void;
  error?: string;
}) {
  const recorded = [...new Set(value.choices.filter(c=>!c.exclude).map(c=>c.group || ''))];
  const groups = value.groups ?? (recorded.length ? recorded : ['']);
  const rename = (i:number,name:string) => onChange({...value,groups:groups.map((g,n)=>n===i?name:g),
    choices:value.choices.map(c=>!c.exclude && (c.group || '')===groups[i]?{...c,group:name}:c)});
  const picker = (dimension:ScopeChoice['dimension'], exclude:boolean, group='', index?:number) => {
    const matches = (c:NamedChoice) => c.dimension === dimension && !!c.exclude === exclude && (exclude || (c.group || '') === group);
    return <ScopePicker key={dimension} businessAt={businessAt} dimension={dimension} exclude={exclude} groupIndex={index}
      value={value.choices.filter(matches)} onChange={items=>onChange({...value,choices:[...value.choices.filter(c=>!matches(c)),...items.map(c=>({...c,group:exclude?undefined:group}))]})}/>;
  };
  return (
    <div className="object-detail-columns">
      <ObjectTextField
        id="plan-scope"
        select
        required
        label="适用方式"
        value={value.mode}
        error={!!error}
        helperText={error}
        onChange={(e) => onChange({ ...value, mode: e.target.value as ScopeDraft['mode'] })}
      >
        <MenuItem value="ENTERPRISE">企业通用</MenuItem>
        {(dimensions.length > 0 || value.mode === 'SELECTED') && <MenuItem value="SELECTED">指定范围</MenuItem>}
      </ObjectTextField>
      {value.mode === 'SELECTED' && <>
        {groups.map((group,i)=><fieldset key={i}><legend>{group || '允许组'}</legend>
          <ObjectTextField label="允许组名称" value={group} onChange={e=>rename(i,e.target.value)} />
          {dimensions.map(d=>picker(d,false,group,i))}
          {groups.length>1 && <Button onClick={()=>onChange({...value,groups:groups.filter((_,n)=>i!==n),
            choices:value.choices.filter(c=>c.exclude || (c.group || '')!==group)})}>移除允许组</Button>}
        </fieldset>)}
        <Button onClick={()=>{let i=groups.length+1;while(groups.includes('允许组 '+i)) i++;
          onChange({...value,groups:[...groups,'允许组 '+i]});}}>添加允许组</Button>
        <fieldset><legend>全局排除</legend>{dimensions.map(d=>picker(d,true))}</fieldset>
      </>}
    </div>
  );
}
