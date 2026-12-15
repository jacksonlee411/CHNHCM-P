import { useState } from 'react';
import { Alert, Autocomplete, Button, MenuItem, TextField } from '@mui/material';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField } from '@chnhcm/ui';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { CalendarExclusions, type useCalendarExclusions } from './CalendarExclusions';
import { BindingTarget } from '../readiness/RulesPages';
import { useRead } from '../../shared/useRead';

export type GroupInput = Models['PayrollGroupInput'];
export type CalendarInput = Models['PayrollCalendarInput'];
export type MembershipInput = Models['PayrollMembershipInput'];
type Group = Models['PayrollGroup'];
type EligibilityChoices = Models['PayrollSetup']['eligibilityChoices'];

function eligibilityOnDate(choice: EligibilityChoices[number], day: string) {
  return (!choice.from || choice.from <= day) && (!choice.until || day < choice.until);
}

export function eligibilityName(choices: EligibilityChoices, id: string, day: string) {
  const records = choices.filter((v) => v.id === id);
  return (records.find((v) => eligibilityOnDate(v, day))
    ?? records.filter((v) => !v.from || v.from <= day).at(-1)
    ?? records[0])?.name;
}

function eligibilityOptions(choices: EligibilityChoices, day: string, selected?: string) {
  const active = choices.filter((v) => eligibilityOnDate(v, day));
  if (selected && !active.some((v) => v.id === selected)) {
    const name = eligibilityName(choices, selected, day);
    if (name) active.push({ id: selected, name });
  }
  return active.map((v) => (
    <MenuItem key={v.id} value={v.id}>{v.name}</MenuItem>
  ));
}

export function AssignmentPicker({
  csrf,
  day,
  setDay,
  select,
}: {
  csrf: string;
  day: string;
  setDay: (v: string) => void;
  select: (row: Models['EmployeeAssignmentRow']) => void;
}) {
  const [search, setSearch] = useState('');
  const matches = useRead(day && search.trim() ? JSON.stringify([day, search]) : undefined, async () => {
    const params = { header: { 'X-CSRF-Token': csrf } };
    const { ref } = unwrap(
      await api.POST('/api/v1/persons/queries', { params, body: { keyword: search.trim() } }),
    );
    return unwrap(
      await api.POST('/api/v1/assignments/query', {
        params,
        body: { businessAt: day, ref, page: 1, pageSize: 100 },
      }),
    ).rows;
  });
  return (
    <ObjectDetailSection title="选择任职">
      <ObjectTextField
        label="任职查询日期"
        type="date"
        value={day}
        onChange={(e) => setDay(e.target.value)}
      />
      <Autocomplete
        options={matches.data || []}
        filterOptions={(v) => v}
        value={null}
        onInputChange={(_, v, reason) => {
          if (reason === 'input' || reason === 'clear') setSearch(v);
        }}
        isOptionEqualToValue={(a, b) => a.id === b.id}
        onChange={(_, row) => {
          if (row) select(row);
        }}
        getOptionLabel={(r) =>
          r.name +
          ' · ' +
          r.number +
          ' · ' +
          r.recordNumber +
          ' 号' +
          (r.primaryJob ? '主岗' : '兼岗') +
          ' · ' +
          r.jobName
        }
        renderInput={(input) => <TextField {...input} label="姓名或人员编号" />}
        noOptionsText={matches.error || '输入姓名或人员编号查找任职'}
      />
    </ObjectDetailSection>
  );
}

export function GroupFields({
  value,
  update,
  csrf,
  definitions,
  choices,
}: {
  choices: EligibilityChoices;
  definitions: Models['PayrollDefinition'][];
  value: GroupInput;
  update: (v: GroupInput) => void;
  csrf: string;
}) {
  const [search, setSearch] = useState('');
  const entities = useRead(
    value.from ? JSON.stringify([value.from, search, value.bu, value.location]) : undefined,
    () =>
      api
        .POST('/api/v1/legal-entities/purpose-candidates', {
          params: { header: { 'X-CSRF-Token': csrf } },
          body: {
            role: 'payroll',
            from: value.from,
            page: 1,
            search,
            bu: value.bu || undefined,
            location: value.location || undefined,
          },
        })
        .then(unwrap),
  );
  return (
    <ObjectDetailSection title="薪资组资料">
      <ObjectTextField
        id="from"
        label="生效日期"
        type="date"
        required
        value={value.from}
        onChange={(e) => update({ ...value, from: e.target.value })}
      />
      <ObjectTextField
        id="code"
        label="薪资组编号"
        required
        disabled={!!value.id}
        value={value.code}
        onChange={(e) => update({ ...value, code: e.target.value })}
      />
      <ObjectTextField
        id="name"
        label="薪资组名称"
        required
        value={value.name}
        onChange={(e) => update({ ...value, name: e.target.value })}
      />
      <BindingTarget optional kind="bu" value={value.bu || ''} choose={bu => update({...value,bu,employerId:''})}/>
      <BindingTarget optional kind="location" value={value.location || ''} choose={location => update({...value,location,employerId:''})}/>
      <ObjectDetailField label="薪资责任主体" inputId="employerId" required>
        <Autocomplete
          id="employerId"
          options={entities.data || []}
          filterOptions={(v) => v}
          value={entities.data?.find((e) => e.id === value.employerId) || null}
          getOptionLabel={(v) => v.name}
          isOptionEqualToValue={(a, b) => a.id === b.id}
          onInputChange={(_, v, reason) => {
            if (reason === 'input' || reason === 'clear') setSearch(v);
          }}
          onChange={(_, v) => update({ ...value, employerId: v?.id || '' })}
          noOptionsText={entities.error || '此生效日没有可用的薪资责任主体'}
          renderInput={(params) => <TextField {...params} required />}
        />
      </ObjectDetailField>
      <ObjectTextField
        id="definitionId"
        select
        label="工资定义"
        value={value.definitionId || ''}
        onChange={(e) => update({ ...value, definitionId: e.target.value })}
      >
        <MenuItem value="">境内常规月薪 · 默认定义</MenuItem>
        {definitions
          .filter(
            (d, i, all) =>
              d.from <= value.from &&
              all.findIndex((v) => v.id === d.id && v.from === d.from) === i &&
              !d.delete,
          )
          .sort((a, b) => b.from.localeCompare(a.from))
          .filter((d, i, all) => all.findIndex((v) => v.id === d.id) === i)
          .map((d) => (
            <MenuItem key={d.id} value={d.id}>
              {d.code} · {d.name}
            </MenuItem>
          ))}
      </ObjectTextField>
      <ObjectTextField
        id="eligibility"
        label="默认项目资格组"
        select
        value={value.eligibility || 'REGULAR'}
        onChange={(e) => update({ ...value, eligibility: e.target.value })}
      >
        {eligibilityOptions(choices, value.from, value.eligibility)}
      </ObjectTextField>
      <ObjectTextField
        id="basis"
        select
        label="部分期间折算"
        value={value.basis}
        onChange={(e) => update({ ...value, basis: e.target.value })}
      >
        <MenuItem value="CALENDAR">自然日</MenuItem>
        <MenuItem value="WEEKDAYS">工作日（周一至周五）</MenuItem>
      </ObjectTextField>
      <ObjectTextField
        id="payDay"
        type="number"
        required
        label="次月计划支付日（日）"
        value={value.payDay || ''}
        onChange={(e) => update({ ...value, payDay: Number(e.target.value) })}
      />
    </ObjectDetailSection>
  );
}

export function CalendarFields({
  exclusions,
  value,
  update,
  groups,
  editing,
}: {
  exclusions: ReturnType<typeof useCalendarExclusions>;
  editing: boolean;
  value: CalendarInput;
  update: (v: CalendarInput) => void;
  groups: Group[];
}) {
  return (
    <>
    <ObjectDetailSection title="本组常规工资日历">
      <ObjectTextField
        id="groupId"
        select
        required
        label="薪资组"
        value={value.groupId}
        disabled={editing}
        onChange={(e) => update({ ...value, groupId: e.target.value })}
      >
        {groups.map((g) => (
          <MenuItem key={g.id} value={g.id}>
            {g.name} · {g.code}
          </MenuItem>
        ))}
      </ObjectTextField>
      <ObjectTextField
        id="month"
        required
        label="工资月份"
        type="month"
        value={value.month}
        disabled={editing}
        onChange={(e) => update({ ...value, month: e.target.value })}
        slotProps={{ inputLabel: { shrink: true } }}
      />
      <ObjectTextField
        id="payDate"
        label="计划支付日"
        type="date"
        value={value.payDate}
        helperText={value.payDate ? undefined : '留空采用本组的次月发薪日'}
        onChange={(e) => update({ ...value, payDate: e.target.value })}
      />
      <ObjectTextField
        id="adjustment"
        label="本期支付日调整依据"
        value={value.adjustment || ''}
        onChange={(e) => update({ ...value, adjustment: e.target.value })}
      />
    </ObjectDetailSection>
    {value.groupId && value.month && <CalendarExclusions context={exclusions}
      update={excludedElements => update({ ...value, excludedElements })} />}
    </>
  );
}

export function MembershipFields({
  value,
  update,
  groups,
  choices,
  prior,
}: {
  choices: EligibilityChoices;
  prior?: Models['PayrollSetup']['memberships'][number];
  value: MembershipInput;
  update: (v: MembershipInput) => void;
  groups: Group[];
}) {
  const sameShares = prior?.shares.length === value.shares.length && value.shares.every((s) =>
    prior.shares.some((p) => p.groupId === s.groupId && Number(p.percent) === Number(s.percent)));
  const carryBasis = prior && (prior.from === value.from || sameShares);
  return (
    <ObjectDetailSection title="任职计薪分配">
      <ObjectTextField
        id="from"
        label="归组生效日期"
        type="date"
        required
        value={value.from}
        onChange={(e) => update({ ...value, from: e.target.value })}
      />
      {value.shares.map((s, i) => {
        const setShare = (entry: typeof s) =>
          update({ ...value, shares: value.shares.map((v, n) => (n === i ? entry : v)) });
        return (
          <div key={i}>
            <ObjectTextField
              id={i === 0 ? 'shares' : 'share-' + i}
              label="薪资组"
              select
              required
              value={s.groupId}
              onChange={(e) => setShare({ groupId: e.target.value, percent: s.percent, eligibility: 'INHERIT' })}
            >
              {groups.map((g) => (
                <MenuItem key={g.id} value={g.id}>
                  {g.name} · {g.employerName}
                </MenuItem>
              ))}
            </ObjectTextField>
            <ObjectTextField
              id={i === 0 ? 'percent' : 'percent-' + i}
              label="本任职分配（%）"
              required
              value={s.percent}
              onChange={(e) => setShare({ ...s, percent: e.target.value })}
            />
            <ObjectTextField
              id={'share-eligibility-' + i}
              label="实际项目资格组"
              select
              value={s.eligibility || 'INHERIT'}
              onChange={(e) => setShare({ ...s, eligibility: e.target.value })}
            >
              <MenuItem value="INHERIT">沿用薪资组默认</MenuItem>
              {eligibilityOptions(choices, value.from, s.eligibility)}
            </ObjectTextField>
            {value.shares.length > 1 && (
              <Button onClick={() => update({ ...value, shares: value.shares.filter((_, n) => n !== i) })}>
                移除此项分配
              </Button>
            )}
          </div>
        );
      })}
      <Button onClick={() => update({ ...value, shares: [...value.shares, { groupId: '', percent: '', eligibility: 'INHERIT' }] })}>
        增加分配
      </Button>
      <ObjectTextField
        id="basis"
        label="归组依据"
        required={!carryBasis}
        placeholder={carryBasis ? prior.basis : undefined}
        value={value.basis || ''}
        onChange={(e) => update({ ...value, basis: e.target.value })}
      />
      {!groups.length && <Alert severity="info">请先维护适用的薪资组。</Alert>}
    </ObjectDetailSection>
  );
}
