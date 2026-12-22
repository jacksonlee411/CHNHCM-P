import { PayrollScopeDetail, payrollScopeSummary } from './PayrollScopeFields';
import { HRServiceOriginal, hrServiceSummary } from './HRServiceScopeFields';
import { PayScopeDetail, payScopeSummary } from './PayScopeFields';
import { Fragment, useEffect, useState } from 'react';
import {
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Tab,
  Tabs,
  TablePagination,
} from '@mui/material';
import { Link } from 'react-router-dom';
import {
  ObjectDetailField,
  ObjectDetailSection,
  SearchControl,
  StatusChip,
  recordedTime,
} from '@chnhcm/ui';
import { rememberDetailOpener } from '../../shared/navigation';
import { useRead } from '../personnel/api';
import {
  fieldName,
  accessPath,
  read,
  label,
  targetName, scopeName,
  managementRightName,
  version,
  versionName,
  type Command,
  type Grant,
  type View,
} from './management';

export type Change = (values: Record<string, string>, focusId?: string) => void;
type Open = (command: Command) => void;
const panels: Record<string, string> = {
  grants: '业务授予',
  diagnosis: '实际查阅权限',
  mandates: '管理职责',
  events: '变更日志',
};
export const grantState = (state: string) =>
  state === 'active'
    ? '生效中'
    : state === 'disabled'
      ? '当前配置不可用'
      : label(state);
function displayedRole(v: View, role: string, configId: string | undefined, archived: boolean) {
  const exact = configId ?? (archived ? role : undefined);
  return v.roleRecords?.find(record => record.id === exact) ?? version(v, 'role', role);
}
export const revokeGrantLabel = (g?: Grant) =>
  g?.denied ? '移除此条拒绝' : '撤销此份授予';
const term = (g: Grant) =>
  (g.from ? recordedTime(g.from) : '原始起点未登记') +
  ' 至 ' +
  (g.until ? recordedTime(g.until) : '长期');
export function GrantTabs({ v, change }: { v: View; change: Change }) {
  if ((v.panels?.length ?? 0) < 2) return null;
  return (
    <Tabs
      aria-label="账号授权栏目"
      value={v.panel}
      onChange={(_, tab: string) =>
        change(
          {
            tab,
            personQuery: '',
            inquiryKind: '',
            checkTarget: '',
            gp: '',
            logField: '',
            logValue: '',
            grant: '',
            inspect: '',
            eventFor: '',
            eventOrigin: '',
            originEvent: '',
            eventPage: '',
          },
          'grant-' + tab + '-tab',
        )
      }
      variant="scrollable"
      scrollButtons="auto"
    >
      {v.panels?.map((tab) => (
        <Tab
          key={tab}
          value={tab}
          id={'grant-' + tab + '-tab'}
          aria-controls={'grant-' + tab + '-panel'}
          label={panels[tab]}
        />
      ))}
    </Tabs>
  );
}
function GrantScope({ v, g }: { v: View; g: Grant }) {
  if (g.hrService) return hrServiceSummary(g.hrService);
  if (g.attribution) return payrollScopeSummary(g.attribution);
  if (g.payScope) {
    const summary = payScopeSummary(g.payScope);
    return g.payScope.planMode === 'none' ? '按部门匹配任职 · ' + summary : summary;
  }
  const scope = version(v, 'scope', g.scope);
  const boundary = scopeName(v, scope);
  if (g.targetLabel && (g.purpose === 'basepay' || g.purpose === 'employment')) {
    return <>
      指定任职 · {g.targetLabel}
      {scope?.targetKind && !['enterprise', 'instance'].includes(scope.targetKind) && <div>适用范围 · {boundary}</div>}
    </>;
  }
  return <>{boundary}{g.targetLabel && <div>{g.targetLabel}</div>}</>;
}
export function GrantFacts({
  v,
  g,
  compact = false,
}: {
  v: View;
  g: Grant;
  compact?: boolean;
}) {
  const r = displayedRole(v, g.role, g.configId, g.state === 'revoked' || g.state === 'expired'),
    s = version(v, 'scope', g.scope),
    f = version(v, 'fields', g.fields);
  return (
    <div className="grant-facts">
      <ObjectDetailField label="角色">
        {r && versionName(r)}
      </ObjectDetailField>
      <ObjectDetailField label="业务范围">
        <GrantScope v={v} g={g} />
      </ObjectDetailField>
      <ObjectDetailField label="授权效果">{g.denied ? '显式拒绝' : '允许'}</ObjectDetailField>
      <ObjectDetailField label="授予来源">{label(g.source)}</ObjectDetailField>
      <ObjectDetailField label="有效期（北京时间）">
        {term(g)}
      </ObjectDetailField>
      <ObjectDetailField label="授予状态">
        <StatusChip
          label={grantState(g.state)}
          color={g.state === 'active' ? 'success' : 'default'}
        />
      </ObjectDetailField>
      <ObjectDetailField label="授予编号">{g.id}</ObjectDetailField>
      {g.denied && <ObjectDetailField label="拒绝读取的字段">
        {g.readFields?.map(fieldName).join('、') || '全部名录字段'}
      </ObjectDetailField>}
      {g.attribution && <PayrollScopeDetail scope={g.attribution}/>}
      {g.hrService && !compact && <HRServiceOriginal selection={g.hrService}/>}
      {g.payScope && <PayScopeDetail scope={g.payScope}/>}
      {!compact && (
        <>
          <ObjectDetailField label={g.state === 'expired' || g.state === 'revoked' ? '授予时采用的策略' : '适用的范围和字段策略'}>
            {[s, f].map((d) => d && versionName(d)).join(' / ')}
          </ObjectDetailField>
          <ObjectDetailField label="用途">{label(g.purpose)}</ObjectDetailField>
          <ObjectDetailField label="业务动作">
            {g.actionNames?.join('、') || (g.state === 'disabled' ? '适用的角色不含这项职责' : '原动作名称未登记')}
          </ObjectDetailField>
          <details>
            <summary>动作来源</summary>
            {g.actions?.join('、')}
          </details>
          {!g.denied && <ObjectDetailField label="可读字段">
            {g.readFields?.map(fieldName).join('、') || '无'}
          </ObjectDetailField>}
          <ObjectDetailField label="可写字段">
            {g.writeFields?.map(fieldName).join('、') || '无'}
          </ObjectDetailField>
        </>
      )}
    </div>
  );
}
export function WorkspacePager({
  v,
  params,
  change,
  unit = '条数',
}: {
  v: View;
  params: URLSearchParams;
  change: Change;
  unit?: string;
}) {
  return (
    <TablePagination
      className="grant-pager"
      component="div"
      count={v.total}
      page={v.page ?? 0}
      rowsPerPage={Number(params.get('gs')) || 20}
      rowsPerPageOptions={[20, 50, 100]}
      slotProps={{
        select: { SelectDisplayProps: { id: 'security-page-size' } },
        displayedRows: {
          id: 'security-page-count',
          tabIndex: -1,
          role: 'status',
        },
        actions: {
          previousButton: { id: 'security-page-prev' },
          nextButton: { id: 'security-page-next' },
        },
      }}
      labelRowsPerPage={'每页' + unit}
      labelDisplayedRows={({ from, to, count }) =>
        from + '–' + to + ' / ' + count
      }
      getItemAriaLabel={(type) =>
        ({
          next: '下一页',
          previous: '上一页',
          first: '第一页',
          last: '最后一页',
        })[type]
      }
      onPageChange={(event, page) =>
        change({ gp: String(page), grant: '' }, event?.currentTarget.id)
      }
      onRowsPerPageChange={(e) =>
        change({ gs: e.target.value, gp: '', grant: '' }, 'security-page-size')
      }
    />
  );
}
export function GrantQuery({
  params,
  change,
  v,
}: {
  params: URLSearchParams;
  change: Change;
  v: View;
}) {
  const applied = params.get('gq') ?? '',
    state = params.get('gstate') ?? '',
    source = params.get('gsource') ?? '',
    ver = params.get('gversion') ?? '';
  const [input, setInput] = useState(applied),
    [filter, setFilter] = useState(false),
    [s, S] = useState(''),
    [o, O] = useState(''),
    [d, D] = useState('');
  useEffect(() => setInput(applied), [applied]);
  const subject = v.accounts?.[0]?.id;
  const options = useRead(
    filter && subject ? 'grant-filters-' + subject : undefined,
    () =>
      read('grants', {
        subject: subject!,
        choices: 'filters',
        panel: 'grants',
      }),
    'fresh',
  );
  const open = () => {
    S(state);
    O(source);
    D(ver);
    setFilter(true);
  };
  return (
    <>
      <div className="grant-query" id="grant-query" role="search" aria-label="业务授予查询" tabIndex={-1}>
        <SearchControl
          label="搜索角色或业务范围"
          value={input}
          onChange={setInput}
          onSearch={() => change({ gq: input, gp: '', grant: '' }, 'grant-query')}
        />
        <Button onClick={open}>筛选授予</Button>
        <WorkspacePager v={v} params={params} change={change} />
      </div>
      {(state || source || ver) && (
        <Button size="small" onClick={open}>
          {[
            state && grantState(state),
            source && label(source),
            ver && '指定版本',
          ]
            .filter(Boolean)
            .join(' · ')}
        </Button>
      )}
      <Dialog
        open={filter}
        onClose={() => setFilter(false)}
        fullWidth
        maxWidth="xs"
        aria-labelledby="grant-filter-title"
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            change({
              gq: input,
              gstate: s,
              gsource: o,
              gversion: d,
              grant: '',
              gp: '',
            });
            setFilter(false);
          }}
        >
          <DialogTitle id="grant-filter-title">筛选授予</DialogTitle>
          <DialogContent className="grant-filter-dialog">
            <label>
              授予状态{' '}
              <select autoFocus value={s} onChange={(e) => S(e.target.value)}>
                <option value="">全部</option>
                {['active', 'future', 'expired', 'revoked', 'disabled'].map(
                  (x) => (
                    <option key={x} value={x}>
                      {grantState(x)}
                    </option>
                  ),
                )}
              </select>
            </label>
            <label>
              授予来源{' '}
              <select value={o} onChange={(e) => O(e.target.value)}>
                <option value="">全部</option>
                {['duty', 'proxy', 'migration', 'development'].map((x) => (
                  <option key={x} value={x}>
                    {label(x)}
                  </option>
                ))}
              </select>
            </label>
            <label>
              角色或策略版本{' '}
              {options.error && <span role="alert">{options.error}</span>}
              <select value={d} onChange={(e) => D(e.target.value)}>
                <option value="">全部</option>
                {options.data?.versions?.map((x) => (
                  <option key={x.kind + x.id} value={x.id}>
                    {label(x.kind)} · {versionName(x)}
                  </option>
                ))}
              </select>
            </label>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setFilter(false)}>取消</Button>
            <Button type="submit" variant="contained">
              应用
            </Button>
          </DialogActions>
        </form>
      </Dialog>
    </>
  );
}
export function AccessInquiry({ v, params, change }: {
  v: View;
  params: URLSearchParams;
  change: Change;
}) {
  const query = params.get('personQuery') ?? '';
  const kind = params.get('inquiryKind') || 'employment';
  const directory = kind === 'directory';
  const [selected, setSelected] = useState(kind);
  const [input, setInput] = useState(query);
  useEffect(() => setInput(query), [query]);
  const run = (choice: string) => change({
    inquiryKind: choice,
    checkTarget: '',
    personQuery: input.trim(),
    gp: '',
  }, 'inquiry-query');
  // The URL can change before the router commits its next render. Retire
  // the old search and its targets in the select event itself. The next
  // completed read mounts a fresh form keyed by its subject type.
  if (selected !== kind) return <p role="status">正在切换查阅内容…</p>;
  const label = (row: NonNullable<View['inquiry']>[number]) => [
    row.name, row.number, ...(!directory ? [
      row.record ? '兼岗 ' + row.record : '主岗', row.departmentName, row.from,
    ] : []),
  ].filter(Boolean).join(' · ');
  if (v.diagnosis && v.inquiry?.[0]) {
    const item = v.inquiry[0];
    return (
      <>
        <p>{label(item)}</p>
        <p role="status" tabIndex={-1} id="inquiry-result">{v.diagnosis}</p>
        <Button onClick={() => change({checkTarget: ''}, 'inquiry-' + item.id)}>
          返回查询结果
        </Button>
      </>
    );
  }
  return (
    <>
      <div className="grant-query" id="inquiry-query" role="search" aria-label="查阅权限查询" tabIndex={-1}>
        <label>查阅内容
          <select aria-label="查阅内容" value={selected} onChange={e => {
            setSelected(e.target.value);
            run(e.target.value);
          }}>
            <option value="employment">指定任职</option>
            <option value="basepay">基本工资金额</option>
            <option value="basepay-history">基本工资历史</option>
            <option value="directory">姓名和人员编号</option>
          </select>
        </label>
        <SearchControl
          label="搜索姓名或人员编号"
          value={input}
          onChange={setInput}
          onSearch={() => run(selected)}
        />
        {query && <TablePagination
          component="div" className="grant-pager" count={v.total} page={v.page ?? 0}
          rowsPerPage={20} rowsPerPageOptions={[20]}
          labelDisplayedRows={({from, to, count}) => from + '–' + to + '，共 ' + count + ' 条'}
          getItemAriaLabel={type => type === 'next' ? '下一页' : '上一页'}
          onPageChange={(_, page) => change({gp: String(page)}, 'inquiry-query')}
        />}
      </div>
      {!query && <p>输入姓名或人员编号，选择要核对的{directory ? '人员' : '任职'}。</p>}
      {query && !v.inquiry?.length && <p role="status">没有符合条件的记录</p>}
      {v.inquiry?.map(item => (
        <p key={item.id}>
          <Button id={'inquiry-' + item.id} onClick={() => change({checkTarget: item.id}, 'inquiry-result')}>
            {label(item)}
          </Button>
        </p>
      ))}
    </>
  );
}

export function BusinessGrants({
  v,
  params,
  change,
  open,
}: {
  v: View;
  params: URLSearchParams;
  change: Change;
  open: Open;
}) {
  const selected = params.get('grant'),
    inspect = params.get('inspect') === '1',
    rows = v.grants ?? [];
  const operations = (g: Grant) => (
    <>
      {g.canRevoke && (
        <Button
          size="small"
          id={'revoke-' + g.id}
          onClick={() =>
            open({
              operation: 'grant.revoke',
              id: g.id,
              subject: g.subject,
              revision: g.revision,
            })
          }
        >
          {revokeGrantLabel(g)}
        </Button>
      )}
    </>
  );
  const href = (id: string) => {
    const next = new URLSearchParams(params);
    next.set('grant', id);
    next.set('inspect', '1');
    return '?' + next;
  };
  const canAct = rows.some((g) => g.canRevoke);
  const g = rows.find((row) => row.id === selected);
  if (inspect && g)
    return (
      <ObjectDetailSection>
        <h2
          tabIndex={-1}
          id="grant-detail-heading"
          className="object-section-title"
        >
          授予明细
        </h2>
        <Button
          onClick={() =>
            change(
              params.get('eventOrigin') === '1'
                ? {
                    tab: 'events',
                    grant: '',
                    inspect: '',
                    eventOrigin: '',
                    gp: params.get('eventPage') ?? '',
                  }
                : { inspect: '' },
              params.get('eventOrigin') === '1' ? undefined : 'detail-' + g.id,
            )
          }
        >
          {params.get('eventOrigin') === '1' ? '返回变更日志' : '返回业务授予'}
        </Button>
        {operations(g)}
        <GrantFacts v={v} g={g} />
        {g.explanation && (
          <details>
            <summary>这份授予如何适用</summary>
            <p>{g.explanation}</p>
            {g.diagnosis?.map(line => <p key={line}>{line}</p>)}
          </details>
        )}
        <Button
          onClick={() =>
            change({
              tab: 'events',
              eventFor: g.id,
              logField: '',
              logValue: '',
              originEvent: '',
              grant: '',
              inspect: '',
              gp: '',
            })
          }
        >
          查看该份变更
        </Button>
      </ObjectDetailSection>
    );
  return (
    <>
      <GrantQuery params={params} change={change} v={v} />
      {rows.length ? (
        <table className="grant-table business-grants">
          <colgroup>
            <col />
            <col style={{ width: '20%' }} />
            <col style={{ width: '10%' }} />
            <col style={{ width: '24%' }} />
            <col style={{ width: '12%' }} />
            {canAct && <col style={{ width: '13%' }} />}
          </colgroup>
          <thead>
            <tr>
              {[
                '角色',
                '业务范围',
                '来源',
                '有效期（北京时间）',
                '授予状态',
                ...(canAct ? ['操作'] : []),
              ].map((h) => (
                <th scope="col" key={h}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((g) => {
              const r = displayedRole(v, g.role, g.configId, g.state === 'revoked' || g.state === 'expired');
              return (
                <tr
                  key={g.id}
                  className="access-grant"
                  id={'row-' + g.id}
                  tabIndex={-1}
                  data-selected={g.id === selected}
                >
                  <td data-title="角色">
                    <Link
                      className="object-name-link"
                      id={'detail-' + g.id}
                      onClick={rememberDetailOpener}
                      to={href(g.id)}
                    >
                      {r ? versionName(r) : '原角色'}
                    </Link>
                    {g.denied && <strong>显式拒绝</strong>}
                    {g.distinguish && <small>授予编号 {g.id}</small>}
                  </td>
                  <td data-title="业务范围">
                    <GrantScope v={v} g={g} />
                  </td>
                  <td data-title="来源">{label(g.source)}</td>
                  <td data-title="有效期">{term(g)}</td>
                  <td data-title="授予状态">
                    <StatusChip
                      label={grantState(g.state)}
                      color={
                        g.state === 'active'
                          ? 'success'
                          : g.state === 'future'
                            ? 'info'
                            : 'default'
                      }
                    />
                  </td>
                  {canAct && <td data-title="操作">{operations(g)}</td>}
                </tr>
              );
            })}
          </tbody>
        </table>
      ) : (
        <p>没有符合条件的业务授予</p>
      )}
    </>
  );
}
export function MandateFacts({
  v,
  m,
}: {
  v: View;
  m: NonNullable<View['mandates']>[number];
}) {
  const l = m.limit;
  return (
    <div className="grant-facts">
      <ObjectDetailField label="管理职责">
        {l.rights.map(managementRightName).join('、')}
      </ObjectDetailField>
      <ObjectDetailField label="管理归属">
        {targetName(v, l.owner)}
      </ObjectDetailField>
      {(['role', 'scope', 'fields'] as const).map((k) => {
        const d = k === 'role' ? displayedRole(v, l.role, l.configId, m.revoked || m.state === 'revoked' || m.state === 'expired') : version(v, k, l[k]);
        return (
          d && (
            <ObjectDetailField key={k} label={label(k)}>
              {versionName(d)}
            </ObjectDetailField>
          )
        );
      })}
      {l.attribution && <PayrollScopeDetail scope={l.attribution}/>}
      {l.hrService && <><ObjectDetailField label="HR 服务范围">{hrServiceSummary(l.hrService)}</ObjectDetailField>
        <HRServiceOriginal selection={l.hrService}/></>}
      {l.payScope && <PayScopeDetail scope={l.payScope}/>}
      {m.issuedAt && <ObjectDetailField label="委派生效时刻"><time dateTime={m.issuedAt}>{recordedTime(m.issuedAt)}</time></ObjectDetailField>}
      <ObjectDetailField label="职责到期">
        {l.until ? recordedTime(l.until) : '长期'}
      </ObjectDetailField>
      <ObjectDetailField label="代理期限上限">
        {l.maxProxyDays ? l.maxProxyDays + ' 天' : '无限制'}
      </ObjectDetailField>
      <ObjectDetailField label="委派编号">{m.id}</ObjectDetailField>
    </div>
  );
}
export function Mandates({
  v,
  selected,
  change,
  open,
}: {
  v: View;
  selected: string | null;
  change: Change;
  open: Open;
}) {
  if (!v.mandates?.length) return <p role="status">暂无可见管理职责</p>;
  return (
    <table className="grant-table">
      <thead>
        <tr>
          {['管理职责', '管理归属', '职责到期', '状态', '操作'].map((col) => (
            <th scope="col" key={col}>
              {col}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {v.mandates.map((m) => (
          <Fragment key={m.id}>
            <tr
              id={'row-' + m.id}
              className="access-grant"
              tabIndex={-1}
              data-selected={selected === m.id}
            >
              <td data-title="管理职责">
                {m.limit.rights.map(managementRightName).join('、')}
              </td>
              <td data-title="管理归属">{targetName(v, m.limit.owner)}</td>
              <td data-title="职责到期">
                {m.limit.until ? recordedTime(m.limit.until) : '长期'}
              </td>
              <td data-title="状态">
                <StatusChip
                  label={m.state ? grantState(m.state) : '未登记'}
                  color={m.state === 'active' ? 'success' : 'default'}
                />
              </td>
              <td data-title="操作">
                <Button
                  size="small"
                  aria-expanded={selected === m.id}
                  aria-controls={'mandate-' + m.id}
                  id={'mandate-details-' + m.id}
                  onClick={event => {
                    rememberDetailOpener(event);
                    change({grant: selected === m.id ? '' : m.id}, 'mandate-details-' + m.id);
                  }}
                >
                  职责明细
                </Button>
                {m.canRevoke && (
                  <Button
                    size="small"
                    id={'mandate-revoke-' + m.id}
                    onClick={() =>
                      open({
                        operation: 'mandate.revoke',
                        subject: v.accounts?.[0]?.id,
                        id: m.id,
                      })
                    }
                  >
                    撤销管理职责
                  </Button>
                )}
              </td>
            </tr>
            {selected === m.id && (
              <tr>
                <td
                  colSpan={5}
                  className="security-mandate-facts"
                  id={'mandate-' + m.id}
                >
                  <MandateFacts v={v} m={m} />
                </td>
              </tr>
            )}
          </Fragment>
        ))}
      </tbody>
    </table>
  );
}
export function VersionReferences({
  v,
  params,
  change,
  returnTo,
  confirm = false,
}: {
  v: View;
  params: URLSearchParams;
  change: Change;
  returnTo: string;
  confirm?: boolean;
}) {
  const impact = v.impact;
  if (!impact) return null;
  return (
    <ObjectDetailSection
      title={confirm ? '停用影响' : '引用此版本的授予与管理职责'}
    >
      <p>
        可见影响涉及 {impact.accounts} 个账号、{impact.grants} 份业务授予、
        {impact.mandates} 份管理职责。
      </p>
      {!impact.token &&
        !v.versions?.find((x) => x.id === returnTo)?.disabled && (
          <p>当前权限不足以停用此版本。</p>
        )}
      <WorkspacePager v={v} change={change} params={params} />
      {impact.references?.length ? (
        <table className="grant-table">
          <thead>
            <tr>
              <th scope="col">账号</th>
              <th scope="col">引用类型</th>
              <th scope="col">业务内容</th>
              <th scope="col">状态</th>
            </tr>
          </thead>
          <tbody>
            {impact.references.map((r) => (
              <tr key={r.id}>
                <td data-title="账号">
                  {confirm ? (
                    r.account
                  ) : (
                    <Link
                      id={'ref-' + r.id}
                      to={
                        accessPath +
                        '/grants/' +
                        r.subject +
                        '?' +
                        new URLSearchParams({
                          tab: r.kind === 'mandate' ? 'mandates' : 'grants',
                          grant: r.id,
                          inspect: r.kind === 'grant' ? '1' : '',
                          fromVersion: returnTo,
                          returnQuery: params.toString(),
                        })
                      }
                    >
                      {r.account}
                    </Link>
                  )}
                </td>
                <td data-title="引用类型">
                  {r.kind === 'mandate' ? '管理职责' : '业务授予'}
                </td>
                <td data-title="业务内容">{r.summary}</td>
                <td data-title="状态">{grantState(r.state)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <p>没有可见引用</p>
      )}
    </ObjectDetailSection>
  );
}
