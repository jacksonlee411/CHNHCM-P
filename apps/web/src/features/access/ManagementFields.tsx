import { PayrollScopeFields, emptyPayrollScope } from './PayrollScopeFields';
import { HRServiceScopeFields } from './HRServiceScopeFields';
import {PayScopeFields,emptyPayScope} from './PayScopeFields';
import StatutoryFields from './StatutoryFields';
import QueryTargetPicker from './QueryTargetPicker';
import {
  Box,
  Checkbox,
  FormControlLabel,
  Stack,
  Typography,
} from '@mui/material';
import { DateField, ObjectDetailField, ObjectTextField, recordedTime } from '@chnhcm/ui';
import {
  fieldName,
  label,
  targetName, scopeName, isStatutory, statutoryKinds,
  managementRightName,
  versionName,
  version,
  availableGrantBinding,
  isSelectionScope,
  isPinnedSource,
  isPaySourceScope,
  benefitEnrollmentScope,
  type View,
  type Command,
  type Definition,
} from './management';
import { useId, useState } from 'react';

type Choice = { id: string; name: string };
export function Pick({
  title,
  value,
  options,
  change,
  required = false,
}: {
  title: string;
  value?: string;
  options: Choice[];
  change: (v: string) => void;
  required?: boolean;
}) {
  const id = useId();
  return (
    <ObjectDetailField label={title} inputId={id} required={required}>
      <select
        className="access-select"
        id={id}
        required={required}
        value={value ?? ''}
        onChange={(e) => change(e.target.value)}
      >
        <option value="">请选择</option>
        {options.map((o) => (
          <option key={o.id} value={o.id}>
            {o.name}
          </option>
        ))}
      </select>
    </ObjectDetailField>
  );
}
function CheckList({
  title,
  values = [],
  options,
  change,
  group,
}: {
  group?: string;
  title: string;
  values?: string[];
  options: Choice[];
  change: (v: string[]) => void;
}) {
  return (
    <fieldset className="access-checklist">
      <legend>{title}</legend>
      <div className="security-check-options">
        {options.map((o) => (
          <FormControlLabel
            key={o.id}
            label={o.name}
            control={
              <Checkbox
                size="small"
                slotProps={{
                  input: {
                    'aria-label': group ? group + ' · ' + o.name : o.name,
                  },
                }}
                checked={values.includes(o.id)}
                onChange={(e) =>
                  change(
                    e.target.checked
                      ? [...values, o.id]
                      : values.filter((x) => x !== o.id),
                  )
                }
              />
            }
          />
        ))}
      </div>
    </fieldset>
  );
}
export function versionOptions(
  v: View,
  kind: string,
  right: string,
  definition?: string,
) {
  return (v.versions ?? [])
    .filter(
      (d) =>
        d.kind === kind &&
        !d.disabled &&
        d.id &&
        d.options?.includes(right) &&
        (d.kind !== 'role' || !['assign', 'delegate'].includes(right) ||
          (version(v, 'scope', d.scope)?.targetKind !== 'hr_service' && !isPinnedSource(version(v, 'scope', d.scope)?.targetKind, d)) || availableGrantBinding(v, d, right)) &&
        (!definition || d.definitionId === definition),
    )
    .map((d) => ({ id: d.id!, name: versionName(d) }));
}
const choices = (ids: string[], name = label) => ids.map((id) => ({ id, name: name(id) }));
function TargetField({
  csrf,
  view,
  d,
  change,
}: {
  view: View;
  csrf: string;
  d: Definition;
  change: (v: Definition) => void;
}) {
  const sourceScope = 'payroll_source_assignment';
  const selectEnrollmentPerson = d.targetKind === benefitEnrollmentScope;
  const additional = d.targetKind === 'additional_job';
  const direct = d.targetKind === 'direct_hire';
  const hireOptions = (kind: string) => (view.targets ?? []).filter(t => t.kind === kind)
    .map(t => ({id: t.id, name: targetName(view, t.id, kind)}));
  const selectPerson = d.targetKind === 'person' || selectEnrollmentPerson;
  const selectAssignment = d.targetKind === sourceScope;
  const targets = (view.targets ?? []).filter(t => !isStatutory(t.kind) && !['person', sourceScope, benefitEnrollmentScope, 'direct_hire', 'additional_job'].includes(t.kind));
  const personSearch = selectEnrollmentPerson ? 'benefit-enrollment-person-search' : 'person-search';
  const optionId = (kind?: string, id?: string) => {
    if (isSelectionScope(kind)) return kind;
    if (isPaySourceScope(kind)) return kind + '/' + id;
    return id;
  };
  return (<>
    <Pick title="业务目标" required value={isStatutory(d.targetKind) ? d.targetKind : additional ? 'additional-job' : direct ? 'direct-hire' : selectPerson ? personSearch : selectAssignment ? 'source-assignment-search' : optionId(d.targetKind, d.targetId)}
      options={[...targets.map(t => ({
        id: optionId(t.kind, t.id)!, name: isSelectionScope(t.kind) || t.kind === 'instance' ? t.name : label(t.kind) + ' · ' + targetName(view, t.id, t.kind),
      })), ...(targets.some(t => t.kind === 'instance') ? [{id:'direct-hire', name:label('direct_hire')}, {id:'additional-job', name:label('additional_job')}, ...choices(Object.keys(statutoryKinds))] : []),
      {id: 'person-search', name: '指定人员'}, {id: 'benefit-enrollment-person-search', name: label(benefitEnrollmentScope)},
      {id: 'source-assignment-search', name: label(sourceScope)}]}
      change={id => {
        const target = targets.find(t => optionId(t.kind, t.id) === id);
        const searchKinds: Record<string, string> = {
          'person-search': 'person', 'direct-hire': 'direct_hire', 'additional-job': 'additional_job',
          'benefit-enrollment-person-search': benefitEnrollmentScope,
          'source-assignment-search': sourceScope,
        };
        const kind = isStatutory(id) ? id : searchKinds[id] ?? target?.kind;
        change({...d, targetId: target?.id, targetKind: kind, statutoryAt: undefined, statutoryPersonId: undefined, hirePersonId: undefined, hireEmployerId: undefined, hireDepartmentId: undefined});
      }}/>
    {isStatutory(d.targetKind) && <StatutoryFields key={d.targetKind} csrf={csrf} d={d} view={view} kind={d.targetKind} change={change}/>}
    {(direct || additional) && <>
      <QueryTargetPicker key={d.targetKind} role="person-scope" value={d.hirePersonId} title={additional ? "兼岗人员" : "首聘人员"}
        selectedLabel={d.hirePersonId ? targetName(view, d.hirePersonId, 'person') : undefined}
        change={p => change({...d, hirePersonId: p?.id})}/>
      <Pick title="用人单位" required value={d.hireEmployerId} options={hireOptions('employer')}
        change={hireEmployerId => change({...d, hireEmployerId})}/>
      <Pick title={additional ? "兼岗授权部门" : "首聘部门"} required value={d.hireDepartmentId} options={hireOptions('department')}
        change={hireDepartmentId => change({...d, hireDepartmentId})}/>
    </>}
    {selectPerson && <QueryTargetPicker key={personSearch}
      role={selectEnrollmentPerson ? 'benefit-enrollment-person-scope' : 'person-scope'} value={d.targetId}
      title={selectEnrollmentPerson ? '福利参与人员' : '范围内人员'}
      selectedLabel={selectEnrollmentPerson && d.targetId ? targetName(view, d.targetId, benefitEnrollmentScope) : undefined}
      change={p => change({...d, targetKind: d.targetKind, targetId: p?.id})}/>}
    {selectAssignment && <QueryTargetPicker role="payroll-source-assignment-scope" value={d.targetId} title="来源任职"
      selectedLabel={d.targetId ? targetName(view, d.targetId, sourceScope) : undefined}
      change={p => change({...d, targetKind:sourceScope,targetId:p?.id})}/>}
  </>);
}
function FieldPolicy({
  view,
  d,
  change,
}: {
  view: View;
  d: Definition;
  change: (v: Definition) => void;
}) {
  return (
    <>
      <CheckList
        title="可读字段"
        values={d.readFields}
        options={choices(view.readFields ?? [], fieldName)}
        change={(readFields) => change({ ...d, readFields })}
      />
      <CheckList
        title="可写字段"
        values={d.writeFields}
        options={choices(view.writeFields ?? [], fieldName)}
        change={(writeFields) => change({ ...d, writeFields })}
      />
    </>
  );
}
function PolicyChoice({
  csrf,
  kind,
  v,
  d,
  set,
}: {
  csrf: string;
  kind: 'scope' | 'fields';
  v: View;
  d: Command;
  set: (d: Command) => void;
}) {
  const key = kind === 'scope' ? 'newScope' : 'newFields',
    newPolicy = d[key],
    name = label(kind),
    role = d.version!;
  const choices = versionOptions(v, kind, 'role');
  if (v.rights?.includes('policy'))
    choices.unshift({ id: 'new', name: '新建' + name });
  const update = (p: Definition | undefined, ref?: string) =>
    set({ ...d, [key]: p, version: { ...role, [kind]: ref } });
  return (
    <>
      <Pick
        title={name}
        value={newPolicy ? 'new' : role[kind]}
        options={choices}
        required
        change={(id) =>
          id === 'new'
            ? update({ kind, name: role.name + name })
            : update(undefined, id)
        }
      />
      {newPolicy && (
        <>
          <ObjectTextField
            required
            label={name + '名称'}
            value={newPolicy.name}
            onChange={(e) => update({ ...newPolicy, name: e.target.value })}
          />
          {kind === 'scope' ? (
            <TargetField csrf={csrf} view={v} d={newPolicy} change={(p) => update(p)} />
          ) : (
            <FieldPolicy view={v} d={newPolicy} change={(p) => update(p)} />
          )}
        </>
      )}
    </>
  );
}
function MomentInput({
  title,
  value,
  change,
  required = false,
}: {
  title: string;
  value?: string;
  change: (v: string | undefined) => void;
  required?: boolean;
}) {
  const text = value ? recordedTime(value).slice(0, 19).replace(' ', 'T') : '';
  return (
    <ObjectTextField
      label={title + '（北京时间）'}
      type="datetime-local"
      required={required}
      slotProps={{ htmlInput: { step: 1 } }}
      value={text}
      onChange={(e) => {
        const t = e.target.value;
        change(t ? (t.length === 16 ? t + ':00' : t) + '+08:00' : undefined);
      }}
    />
  );
}
export function ManagementFields({
  csrf,
  refreshRole,
  v,
  d,
  set,
}: {
  v: View;
  d: Command;
  set: (d: Command) => void;
  csrf: string;
  refreshRole: () => void;
}) {
  const patch = (part: Partial<Command>) => set({ ...d, ...part });
  const op = d.operation;
  const ownerOptions = (right: string) =>
    (v.owners ?? [])
      .filter((t) => t.options?.includes(right))
      .map((t) => ({ id: t.id, name: targetName(v, t.id) }));
  if (op.startsWith('account.'))
    return (
      <>
        {op === 'account.create' && (
          <>
            <ObjectTextField
              label="登录名"
              required
              value={d.login ?? ''}
              autoComplete="off"
              onChange={(e) => patch({ login: e.target.value })}
            />
            <ObjectTextField
              label="显示名"
              value={d.displayName ?? ''}
              onChange={(e) => patch({ displayName: e.target.value })}
            />
          </>
        )}
        {(op === 'account.create' || op === 'account.move') && (
          <Pick
            title="管理归属"
            required
            options={ownerOptions('account')}
            value={d.owner}
            change={(owner) => patch({ owner })}
          />
        )}
        {(op === 'account.create' || op === 'account.reset') && (
          <ObjectTextField
            type="password"
            autoComplete="new-password"
            label={op === 'account.create' ? '初始凭据' : '新凭据'}
            required
            value={d.password ?? ''}
            onChange={(e) => patch({ password: e.target.value })}
          />
        )}
        {op === 'account.disable' && (
          <Typography>停用后，此账号的全部会话将结束。</Typography>
        )}
      </>
    );
  if (op === 'role.delete') return <ObjectDetailField label="删除的生效记录">{d.version?.effectiveOn}</ObjectDetailField>;
  if ((op === 'version.publish' || op === 'role.add' || op === 'role.correct') && d.version) {
    const def = d.version,
      change = (version: Definition) => patch({ version });
    return (
      <>
        {def.kind === 'role' && <>
          <DateField label="生效日期" required value={def.effectiveOn ?? ''} onChange={(e) => change({...def,effectiveOn:e.target.value})} />
          <Pick title="角色状态" value={def.inactive ? 'off' : 'on'} options={[{id:'on',name:'启用'},{id:'off',name:'停用'}]} change={(state)=>change({...def,inactive:state==='off'})}/>
        </>}
        <ObjectTextField
          label={label(def.kind) + '名称'}
          required
          value={def.name}
          onChange={(e) => change({ ...def, name: e.target.value })}
        />
        {def.kind === 'scope' ? (
          <TargetField csrf={csrf} view={v} d={def} change={change} />
        ) : def.kind === 'fields' ? (
          <FieldPolicy view={v} d={def} change={change} />
        ) : (
          <>
            <div className="object-detail-columns security-policy-fields">
              <div>
                <PolicyChoice csrf={csrf} kind="scope" v={v} d={d} set={set} />
              </div>
              <div>
                <PolicyChoice csrf={csrf} kind="fields" v={v} d={d} set={set} />
              </div>
            </div>
            <h2 className="object-section-title">业务动作</h2>
            {Array.from(new Set(v.actions?.map((a) => a.menu))).map((menu) => (
              <CheckList
                key={menu}
                group={menu}
                title={menu}
                values={def.actions}
                options={(v.actions ?? [])
                  .filter((a) => a.menu === menu)
                  .map((a) => ({ id: a.key, name: a.name }))}
                change={(actions) => change({ ...def, actions })}
              />
            ))}
            <details>
              <summary>查看对应 API</summary>
              {(v.actions ?? [])
                .filter((a) => def.actions?.includes(a.key))
                .map((a) => (
                  <div key={a.key}>
                    {a.name} · {a.api}
                  </div>
                ))}
            </details>
          </>
        )}
      </>
    );
  }
  if (op === 'version.disable') return <></>;
  const mandate = op === 'mandate.issue';
  if (mandate || op === 'grant.issue') {
    const l=d.limit, bound=mandate ? l : d, right=mandate?'delegate':'assign';
    const selected=version(v,'role',bound?.role);
    const population = version(v, 'scope', bound?.scope)?.targetKind === 'assignment_population';
    const chooseRole=(id:string)=>{
      const role=version(v,'role',id);
      const kind = version(v,'scope',role?.scope)?.targetKind;
      const attributed = kind === 'payroll_attribution';
      const population = kind === 'assignment_population';
      const binding={hrService:undefined, attribution:attributed?emptyPayrollScope():undefined, configId:role?.payDuty || isSelectionScope(kind) || isPinnedSource(kind, role) ? role?.configId : undefined,payScope: role?.payDuty || population ? emptyPayScope(population) : undefined,role:id,scope:role?.scope ?? '',fields:role?.fields ?? ''};
      if(mandate && l) patch({limit:{...l,...binding}});
      else patch({...binding,purpose:undefined,queryTarget:undefined,targetVersion:undefined,
        ...(kind === 'additional_job' ? {source:'duty'} : {})});
    };
    const purposes = Array.from(
      new Set(selected?.actions?.map((a) => a.split('.')[0])),
    );
    return (
      <>
        <div className="grant-form-columns">
          <section>
            <h3>{mandate ? '委派内容' : '授予内容'}</h3>
            {mandate && l && (
              <>
                <Pick
                  title="获管账号归属"
                  required
                  value={l.owner}
                  options={ownerOptions('delegate')}
                  change={(owner) => patch({ limit: { ...l, owner } })}
                />
                <CheckList
                  title="可办理的管理事项"
                  values={l.rights}
                  options={(v.rights ?? []).map((id) => ({
                    id,
                    name: managementRightName(id),
                  }))}
                  change={(rights) => patch({ limit: { ...l, rights } })}
                />
              </>
            )}
            <Pick
              title={mandate ? '可委派业务的角色上限' : '角色'}
              required
              value={bound?.role}
              options={versionOptions(v,'role',right)}
              change={chooseRole}
            />
        {d.subject && bound?.role && version(v,'scope',bound.scope)?.targetKind === 'hr_service' &&
          <HRServiceScopeFields key={bound.configId ?? bound.role} csrf={csrf} selection={bound.hrService} refreshRole={refreshRole}
            binding={{subject:d.subject,role:bound.role,configId:bound.configId,scope:bound.scope,fields:bound.fields,...(mandate?{owner:l?.owner,until:l?.until,rights:l?.rights,maxProxyDays:l?.maxProxyDays}:{source:d.source,from:d.from,until:d.until})}}
            change={hrService=>mandate && l ? patch({limit:{...l,hrService}}) : patch({hrService})}/>}
        {bound?.attribution && d.subject && bound?.role && <PayrollScopeFields key={bound.role} csrf={csrf} scope={bound.attribution}
          binding={{subject:d.subject,role:bound.role,configId:bound.configId,scope:bound.scope,fields:bound.fields,...(mandate?{owner:l?.owner,until:l?.until,rights:l?.rights,maxProxyDays:l?.maxProxyDays}:{source:d.source,from:d.from,until:d.until})}}
          change={attribution=>mandate&&l?patch({limit:{...l,attribution}}):patch({attribution})}/>}
        {(selected?.payDuty || population) && d.subject && bound?.role && <PayScopeFields key={bound.role} csrf={csrf} scope={bound.payScope ?? emptyPayScope(population)}
          binding={{subject:d.subject,role:bound.role,configId:bound.configId,scope:bound.scope,fields:bound.fields,...(mandate?{owner:l?.owner,until:l?.until,rights:l?.rights,maxProxyDays:l?.maxProxyDays}:{source:d.source,from:d.from,until:d.until})}}
          change={payScope=>mandate&&l?patch({limit:{...l,payScope}}):patch({payScope})}/>}
            {selected && (
              <>
                <ObjectDetailField label="范围策略">{version(v,'scope',bound?.scope)?.name}</ObjectDetailField>
                <ObjectDetailField label="业务目标">
                  {scopeName(v, version(v, 'scope', bound?.scope))}
                </ObjectDetailField>
                <ObjectDetailField label="字段策略">{version(v,'fields',bound?.fields)?.name}</ObjectDetailField>
                {!population && !selected.payDuty && op === 'grant.issue' && purposes.length === 1 && ['directory','employment','basepay'].includes(purposes[0]) && d.role && d.scope && d.fields && (
                  <QueryTargetPicker key={[d.role,d.scope,d.fields].join('/')} subject={d.subject} role={d.role} scope={d.scope} fields={d.fields}
                    title={purposes[0] === 'directory' ? '被查询人员' : '指定任期'} value={d.queryTarget}
                    change={t => patch({queryTarget:t?.id,targetVersion:t?.version})} />
                )}
                <ObjectDetailField label="可读字段">
                  {version(v, 'fields', bound?.fields)
                    ?.readFields?.map(fieldName)
                    .join('、') || '无'}
                </ObjectDetailField>
                <ObjectDetailField label="可写字段">
                  {version(v, 'fields', bound?.fields)
                    ?.writeFields?.map(fieldName)
                    .join('、') || '无'}
                </ObjectDetailField>
              </>
            )}
            {selected && (
              <ObjectDetailField label="业务动作">
                {selected.actionNames?.join('、') || '原动作名称未登记'}
              </ObjectDetailField>
            )}
          </section>
          <section>
            <h3>{mandate ? '委派期限' : '来源与期限'}</h3>
            {mandate && l ? (
              <>
                <ObjectTextField
                  label="代理期限上限（天，0 为无上限）"
                  type="number"
                  value={l.maxProxyDays}
                  onChange={(e) =>
                    patch({
                      limit: { ...l, maxProxyDays: Number(e.target.value) },
                    })
                  }
                />
                <MomentInput
                  title="管理职责到期"
                  value={l.until}
                  change={(until) => patch({ limit: { ...l, until } })}
                />
              </>
            ) : (
              (
                <>
                  {purposes.length > 1 ? (
                    <Pick
                      title="用途"
                      required
                      options={choices(purposes)}
                      value={d.purpose}
                      change={(purpose) => patch({ purpose })}
                    />
                  ) : (
                    purposes.length === 1 && (
                      <ObjectDetailField label="用途">
                        {label(purposes[0])}
                      </ObjectDetailField>
                    )
                  )}
                  <Pick
                    title="授予来源"
                    value={d.source}
                    required
                    options={choices(version(v, 'scope', bound?.scope)?.targetKind === 'additional_job' ? ['duty'] : ['duty', 'proxy'])}
                    change={(source) => patch({ source })}
                  />
                  <MomentInput
                    title="开始，留空即生效"
                    value={d.from}
                    change={(from) => patch({ from })}
                  />
                  <MomentInput
                    title={
                      d.source === 'proxy' ? '代理到期' : '到期，留空为长期'
                    }
                    value={d.until}
                    required={d.source === 'proxy'}
                    change={(until) => patch({ until })}
                  />
                </>
              )
            )}
            {d.source === 'proxy' && !!v.proxyDays && (
              <p>本次可选职责的代理期限上限 {v.proxyDays} 天</p>
            )}
          </section>
        </div>
      </>
    );
  }
  return (
    <Box>
      <ObjectTextField
        label="办理事由（选填）"
        value={d.reason ?? ''}
        onChange={(e) => patch({ reason: e.target.value })}
      />
    </Box>
  );
}
