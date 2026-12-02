'use strict';
const $ = (selector) => document.querySelector(selector);
const enc = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch],
  );
const person = (id) => people.find((p) => p.id === id);
const grant = (id) => grants.find((g) => g.id === id);
const version = (item) => item.name;
const link = (to, label, cls = '', aria = '') =>
  `<a href="#${enc(to)}"${aria ? ` aria-label="${enc(aria)}"` : ''}${cls ? ` class="${cls}"` : ''}>${enc(label)}</a>`;
const action = (name, label, cls = '') =>
  `<button type="button" data-action="${name}" class="${cls}">${enc(label)}</button>`;
const save = (label = '保存') => `<button type="submit" form="entry" class="primary">${label}</button>`;
const state = (label) =>
  `<span class="state ${label === '待生效' ? 'wait' : ['已停用', '已撤销', '策略已停用'].includes(label) ? 'off' : ''}">${enc(label)}</span>`;
const section = (title, body) => `<section class="section"><h2>${enc(title)}</h2>${body}</section>`;
const facts = (rows) =>
  `<dl>${rows.map(([k, v]) => `<div class="fieldrow"><dt>${enc(k)}</dt><dd>${v}</dd></div>`).join('')}</dl>`;
const sub = (value) => `<span class="sub">${enc(value)}</span>`;
const table = (cols, rows, empty = '没有符合条件的记录') =>
  `<div class="tablewrap"><table><thead><tr>${cols.map((c) => `<th scope="col">${enc(c)}</th>`).join('')}</tr></thead><tbody>${rows.length ? rows.map((cells) => `<tr>${cells.map((cell) => `<td>${cell}</td>`).join('')}</tr>`).join('') : `<tr><td colspan="${cols.length}" class="empty">${enc(empty)}</td></tr>`}</tbody></table></div>`;
const group = (labels, selected) =>
  `<nav class="tabs" aria-label="记录栏目">${labels.map(([r, l]) => `<a href="#${enc(r)}"${r === selected ? ' aria-current="page"' : ''}>${enc(l)}</a>`).join('')}</nav>`;
const summary = (title, copy, cls = '') =>
  `<section class="summary ${cls}"><h2>${enc(title)}</h2><p>${enc(copy)}</p></section>`;
const enabledGrant = (g) => ['生效中', '待生效'].includes(g.status);
const grantRole = (g) => ['已到期', '已撤销'].includes(g.status) ? g.issuedRole : roles[g.role];
const fieldOf = (g) => grantRole(g).field;
const fullId = (id) => `<span class="identifier">${enc(id)}</span>`;
const scopeText = (g) => g.scope + (g.plan ? ` · ${g.plan}` : '');
const grantTitle = (g) => `${roles[g.role].name} · ${g.source}`;
const opt = (v, l, current) =>
  `<option value="${enc(v)}"${v === current ? ' selected' : ''}>${enc(l)}</option>`;
const choices = (name, options, current) =>
  `<div class="choices">${options.map(([v, l]) => `<label><input type="radio" name="${name}" value="${enc(v)}"${v === current ? ' checked' : ''}>${enc(l)}</label>`).join('')}</div>`;
const field = (id, label, body, required = false) =>
  `<div class="form-field"><label for="${id}">${enc(label)}${required ? '<span class="req" aria-hidden="true">*</span>' : ''}</label>${body}</div>`;
const select = (id, options, current, required = true) =>
  `<select id="${id}" name="${id}" ${required ? 'required' : ''}>${options.map(([v, l]) => opt(v, l, current)).join('')}</select>`;
const radios = (label, name, opts, current) =>
  `<fieldset class="form-field"><legend>${enc(label)}</legend>${choices(name, opts, current)}</fieldset>`;
let activeRoute = '',
  draft,
  dirty = false,
  flash = '',
  pendingLeave;
const queries = new Map();
const positions = new Map();
const parentOf = new Map();
const content = $('#content');
const navlinks = $('#navlinks');

function accountTabs(id, current) {
  return group(
    [
      [`grants/${id}`, '业务授予'],
      [`management/${id}`, '管理职责'],
      [`log/${id}`, '变更日志'],
    ],
    current,
  );
}

function page({
  title,
  meta = '',
  mark = 'records',
  initial = '',
  back,
  short,
  actions = '',
  tabs = '',
  body,
}) {
  document.title = `${title} · 安全管理参考原型`;
  const symbol = initial ? enc(initial) : `<i class="shape ${mark}"></i>`;
  $('#record').innerHTML =
    `<div class="identity"><div aria-hidden="true" class="identmark ${initial ? 'person' : ''} ${mark === 'change' ? 'alert' : ''}">${symbol}</div><div class="identity-text"><h1>${enc(title)}</h1>${meta ? `<div class="identity-meta">${meta}</div>` : ''}</div></div>${tabs}`;
  $('#controls').innerHTML =
    `${back ? `<a class="ctrlback" href="#${enc(back[0])}"><span aria-hidden="true">←</span>${enc(back[1])}</a>` : ''}<span class="ctrlname">${enc(short || title)}</span>${actions ? `<div class="ctrl-actions">${actions}</div>` : ''}`;
  $('#pagebody').innerHTML = body;
  $('#notice').textContent = flash;
  $('#notice').hidden = !flash;
  content.setAttribute('aria-label', title);
}

function findBar(title, count, placeholder) {
  const q = queries.get(activeRoute) || '';
  return `<div class="tablebar"><h2>${enc(title)}<small>${count} 条</small></h2><form class="inline-search" id="findform" role="search"><input type="search" aria-label="${enc(placeholder)}" placeholder="${enc(placeholder)}" value="${enc(q)}"><button class="search-button">查询</button>${q ? action('clear', '清除', 'linkbtn') : ''}</form></div>`;
}
function matches(...values) {
  const q = (queries.get(activeRoute) || '').trim().toLowerCase();
  return values.join(' ').toLowerCase().includes(q);
}
function accountsPage(authorization) {
  const title = authorization ? '授权账号目录' : '账号目录';
  const rows = people.filter((p) => matches(p.name, p.id, p.unit));
  page({
    title,
    short: authorization ? '授权' : '账号',
    meta: '华东业务单元',
    actions: authorization ? '' : link('new-account', '新建账号', 'btn primary'),
    body:
      findBar('获管账号', rows.length, '按姓名或登录名查找') +
      table(
        ['显示名', '登录名', '管理归属', '账号状态', authorization ? '当前可见的生效授予' : '操作'],
        rows.map((p) => [
          link(`${authorization ? 'grants' : 'account'}/${p.id}`, p.name, '', p.name + ' · ' + p.id),
          enc(p.id),
          enc(p.unit),
          state('启用'),
          authorization
            ? String(grants.filter((g) => g.owner === p.id && g.status === '生效中').length)
            : link(`grants/${p.id}`, '查看账号授权'),
        ]),
      ),
  });
}
function accountPage(p) {
  page({
    title: p.name,
    initial: p.name.slice(-1),
    short: p.id,
    back: ['accounts', '账号目录'],
    meta: `<span>${enc(p.id)}</span>${state('启用')}`,
    actions: link(`grants/${p.id}`, '查看账号授权', 'btn primary'),
    body: section(
      '账号资料',
      facts([
        ['登录名', enc(p.id)],
        ['显示名', enc(p.name)],
        ['管理归属', enc(p.unit)],
        ['业务授予', `${grants.filter((g) => g.owner === p.id).length} 份`],
      ]),
    ),
  });
}
function newAccount() {
  page({
    title: '新建账号',
    short: '账号',
    back: ['accounts', '账号目录'],
    actions: save() + link('accounts', '取消', 'btn'),
    body: `<form id="entry" autocomplete="off"><div class="form-grid two">${field('login', '登录名', '<input id="login" name="login" required maxlength="32" pattern="(?:[A-Za-z0-9._]|-)+" aria-describedby="login-error"><span id="login-error" class="form-issue"></span>', true)}${field('display', '显示名', '<input id="display" name="display" maxlength="32">')}${field('unit', '管理归属', select('unit', [['华东业务单元', '华东业务单元']], '华东业务单元'), true)}${field('credential', '初始凭据', '<input type="password" id="credential" name="credential" autocomplete="new-password" required>', true)}</div></form>`,
  });
}
function catalogue(kind) {
  const all = kind === 'roles' ? roles : kind === 'scopes' ? scopes : fields;
  const type = kind === 'roles' ? '角色' : kind === 'scopes' ? '范围策略' : '字段策略';
  const rows = Object.entries(all).filter(([, v]) => matches(v.name, v.v, v.module, v.target, v.read));
  const base = kind === 'roles' ? 'role' : kind === 'scopes' ? 'scope' : 'field';
  page({
    title: '角色与策略目录',
    short: '角色',
    meta: '职责定义及可复用的策略',
    actions: kind === 'roles' ? link('new-role', '新建角色', 'btn primary') : '',
    tabs: group(
      [
        ['roles', '角色'],
        ['scopes', '范围策略'],
        ['fields', '字段策略'],
      ],
      kind,
    ),
    body:
      findBar(type, rows.length, '按名称查找') +
      table(
        [
          type + '名称',
          ...(kind === 'roles' ? ['当前配置生效日'] : []),
          kind === 'roles' ? '业务入口' : kind === 'scopes' ? '适用对象' : '可读字段',
          '状态',
        ],
        rows.map(([key, v]) => [
          link(`${base}/${key}`, v.name, '', version(v)),
          ...(kind === 'roles' ? [enc(v.day)] : []),
          enc(v.module || v.target || v.read),
          state(stopped && kind === 'fields' && key === 'pay1' ? '已停用' : '可用'),
        ]),
      ),
  });
}
function rolePage(id, selected) {
  const records = roleRecords[id],
    r = records.find((item) => item.day === selected) || roles[id],
    s = scopes[r.scope],
    f = fields[r.field];
  page({
    title: r.name,
    mark: 'role',
    short: version(r),
    back: parentOf.get(activeRoute) || ['roles', '角色目录'],
    meta: `<span>生效日期　${r.day}</span>${state(r.day > sampleTime.slice(0, 10) ? '待生效' : r.day < roles[id].day ? '历史记录' : r.inactive ? '已停用' : '可用')}`,
    actions:
      r.scope === 'pay'
        ? link('edit-role/' + id, '新增生效记录', 'btn primary') +
          link('correct-role/' + id + '/' + r.day, '更正记录', 'btn') +
          (r.day !== records[0].day ? link('delete-role/' + id + '/' + r.day, '删除记录', 'btn') : '') +
          link('role-impact/' + id, '变更影响', 'btn')
        : '',
    tabs: group(
      [
        [`role/${id}`, '基本资料'],
        [`role-refs/${id}`, '使用情况'],
      ],
      activeRoute,
    ),
    body:
      section(
        '生效日期',
        '<nav class="date-axis" aria-label="生效日期">' +
          records
            .map((row) =>
              link('role/' + id + '/' + row.day, row.day, row.day === r.day ? 'btn primary' : 'btn'),
            )
            .join('') +
          '</nav>',
      ) +
      section(
        '可以办理的工作',
        facts([
          ['业务入口', enc(r.module)],
          ['允许动作', enc(r.actions)],
          ['业务用途', enc(r.purposes.join('、'))],
        ]),
      ) +
      `<div class="columns">${section(
        '责任范围',
        facts([
          ['范围策略', link('scope/' + r.scope, version(s))],
          ['适用对象', enc(s.target)],
          ['授予时确定', enc(s.fields)],
        ]),
      )}${section(
        '字段权限',
        facts([
          ['字段策略', link('field/' + r.field, version(f))],
          ['可读字段', enc(f.read)],
          ['可写字段', enc(f.write)],
        ]),
      )}</div>`,
  });
}
function definitionPage(type, id) {
  const isField = type === 'field',
    d = isField ? fields[id] : scopes[id],
    label = isField ? '字段策略' : '范围策略';
  const refer = type + '-refs/' + id;
  const rows = isField
    ? [
        ['可读字段', enc(d.read)],
        ['可写字段', enc(d.write)],
      ]
    : [
        ['适用对象', enc(d.target)],
        ['授予时确定', enc(d.fields)],
      ];
  page({
    title: d.name,
    short: version(d),
    mark: 'role',
    back: parentOf.get(activeRoute) || [isField ? 'fields' : 'scopes', label + '目录'],
    meta: `<span>${label}</span>${state(isField && id === 'pay1' && stopped ? '已停用' : '可用')}`,
    actions: isField && id === 'pay1' && !stopped ? link('impact', '停用策略', 'btn') : '',
    tabs: group(
      [
        [activeRoute, '基本资料'],
        [refer, '使用情况'],
      ],
      activeRoute,
    ),
    body: section(isField ? '该策略的字段权限' : '该策略的范围', facts(rows)),
  });
}

function listGrants(p) {
  const rows = grants
    .filter(
      (g) => g.owner === p.id && matches(grantTitle(g), g.id, g.scope, g.status, g.source, roles[g.role].day),
    )
    .sort(
      (a, b) =>
        ['生效中', '待生效', '已撤销', '策略已停用'].indexOf(a.status) -
        ['生效中', '待生效', '已撤销', '策略已停用'].indexOf(b.status),
    );
  page({
    title: `${p.name}的授权`,
    initial: p.name.slice(-1),
    short: p.id,
    back: parentOf.get(activeRoute) || ['directory', '授权账号目录'],
    meta: `<span>${enc(p.id)}</span><span>账号管理归属　${enc(p.unit)}</span>`,
    tabs: accountTabs(p.id, activeRoute),
    actions: link(`assign/${p.id}`, '授予业务职责', 'btn primary'),
    body:
      findBar('业务授予', rows.length, '查职责、来源或完整授予编号') +
      table(
        ['职责与来源', '业务范围', '开始时间（北京时间）', '到期时间（北京时间）', '状态', '操作'],
        rows.map((g) => [
          link('grant/' + g.id, grantTitle(g)) + sub(roles[g.role].day + ' 起适用'),
          enc(scopeText(g)),
          `<span class="time">${enc(g.start)}</span>`,
          `<span class="time">${enc(g.end)}</span>`,
          state(g.status),
          enabledGrant(g)
            ? link('revoke/' + g.id, g.source === '限时代理' ? '撤销代理' : '撤销本职')
            : link('grant/' + g.id, '查看记录'),
        ]),
        '当前没有可见的业务授予',
      ),
  });
}
function grantDetail(g) {
  const p = person(g.owner),
    r = grantRole(g);
  page({
    title: `${p.name}的${r.name} · ${g.source}`,
    initial: p.name.slice(-1),
    short: p.id,
    back: parentOf.get(activeRoute) || ['grants/' + p.id, '业务授予'],
    meta: `<span>${enc(p.id)}</span><span>配置自 ${r.day} 起适用</span>${state(g.status)}`,
    actions: enabledGrant(g) ? link('revoke/' + g.id, '撤销此份授予', 'btn') : '',
    body:
      `<div class="columns">${section(
        '获授的工作',
        facts([
          ['角色', link('role/' + g.role, version(r))],
          ['本次可办动作', enc(r.purposes.length > 1 ? g.purpose : r.actions)],
          ['办理用途', enc(g.purpose)],
          ['字段策略', link('field/' + r.field, version(fields[r.field]))],
          ['可读字段', enc(fields[r.field].read)],
          ['可写字段', enc(fields[r.field].write)],
        ]),
      )}${section(
        '责任范围与期限',
        facts([
          ['适用对象', enc(scopes[r.scope].target)],
          ['业务范围', enc(scopeText(g))],
          ['授予来源', enc(g.source)],
          ['开始时间', enc(g.start)],
          ['到期时间', enc(g.end)],
        ]),
      )}</div>` +
      section(
        '授予记录',
        facts([['授予编号', fullId(g.id)], ...(g.reason ? [['撤销事由', enc(g.reason)]] : [])]),
      ),
  });
}
function managementPage(p, detail = false) {
  const own = p.id === management.owner;
  if (detail && !own) return missing();
  if (!detail)
    return page({
      title: `${p.name}的授权`,
      initial: p.name.slice(-1),
      short: p.id,
      back: ['directory', '授权账号目录'],
      meta: `<span>${enc(p.id)}</span><span>${enc(p.unit)}</span>`,
      tabs: accountTabs(p.id, activeRoute),
      body:
        `<div class="tablebar"><h2>管理职责<small>${own ? 1 : 0} 份</small></h2></div>` +
        table(
          ['管理职责', '可管理的账号', '到期时间（北京时间）', '状态'],
          own
            ? [
                [
                  link('mandate/' + p.id, management.name),
                  '华东业务单元',
                  management.end,
                  state(stopped ? '策略已停用' : '生效中'),
                ],
              ]
            : [],
          '当前没有可见的管理职责',
        ),
    });
  page({
    title: `${p.name}的调薪授权管理职责`,
    initial: p.name.slice(-1),
    short: p.id,
    back: parentOf.get(activeRoute) || ['management/' + p.id, '管理职责'],
    meta: `<span>${enc(p.id)}</span><span>管理委派</span>${state(stopped ? '策略已停用' : '生效中')}`,
    body:
      section(
        '林岚可以管理哪些账号',
        facts([
          ['账号管理归属', '华东业务单元'],
          ['管理事项', '向经办人授予业务职责'],
        ]),
      ) +
      `<div class="columns">${section(
        '林岚可以授给经办人什么',
        facts([
          ['角色上限', link('role/salary', roles.salary.name)],
          ['可授动作', '调薪、采用基本工资计划'],
          ['最大业务范围', '运营部及下级的任职 · 计划 A（月薪）'],
          ['可授字段', link('field/' + roles.salary.field, fields[roles.salary.field].name)],
        ]),
      )}${section(
        '委派期限',
        facts([
          ['最长代理期限', '7 天'],
          ['委派到期', enc(management.end) + '（北京时间）'],
        ]),
      )}</div>`,
  });
}
function logPage(p) {
  const rows = exampleLog
    .filter((e) => e.owner === p.id)
    .slice()
    .reverse();
  page({
    title: `${p.name}的授权`,
    initial: p.name.slice(-1),
    short: p.id,
    back: ['directory', '授权账号目录'],
    meta: enc(p.id),
    tabs: accountTabs(p.id, activeRoute),
    body:
      `<div class="tablebar"><h2>授权变更</h2></div>` +
      table(
        ['办理时间（北京时间）', '操作者', '操作', '关联授予'],
        rows.map((e) => [
          enc(e.time),
          enc(e.by),
          enc(e.action),
          link('grant/' + e.grant, grantTitle(grant(e.grant))),
        ]),
        '当前没有可见的授权变更',
      ),
  });
}
function revokePage(g) {
  if (!enabledGrant(g)) return grantDetail(g);
  const p = person(g.owner),
    r = grantRole(g);
  // These two original sample records were authored as an overlapping pair in 033.
  const other = g.id === grants[1].id ? grants[0] : g.id === grants[0].id ? grants[1] : null;
  const remains = other?.status === '生效中';
  const consequence = remains
    ? `${p.name}仍可凭${other.source}，为运营部及下级符合条件的任职办理计划 A 调薪${other.source === '限时代理' ? '，至 ' + other.end : '，长期有效'}。`
    : `本次只收回选中的${g.source}授予。${p.name}的其他授予可在业务授予列表逐份核对。`;
  const back = parentOf.get(activeRoute) || ['grants/' + p.id, '业务授予'];
  page({
    title: `撤销${p.name}的${g.source}`,
    mark: 'change',
    short: p.id,
    back,
    meta: `<span>${enc(version(r))}</span><span>${enc(scopeText(g))}</span>`,
    actions:
      action('revoke', '确认撤销' + (g.source === '限时代理' ? '代理' : '本职'), 'danger') +
      link(back[0], '取消', 'btn'),
    body:
      summary('撤销后的办理范围', consequence, 'caution') +
      '<div class="columns compare">' +
      section(
        '本次收回 · ' + g.source,
        facts([
          ['职责与来源', enc(grantTitle(g))],
          ['责任范围', enc(scopeText(g))],
          ['有效期（北京）', enc(g.start + ' 至 ' + g.end)],
          ['授予编号', fullId(g.id)],
        ]),
      ) +
      (remains
        ? section(
            '继续生效 · ' + other.source,
            facts([
              ['职责与来源', enc(grantTitle(other))],
              ['责任范围', enc(scopeText(other))],
              ['有效期（北京）', enc(other.start + ' 至 ' + other.end)],
              ['授予编号', fullId(other.id)],
            ]),
          )
        : '') +
      '</div>' +
      `<div class="form-field"><label for="reason">办理事由（选填）</label><input id="reason" maxlength="120" placeholder="填写本次收回的原因"></div>`,
  });
}
function references(type, id) {
  const prop = (g) => (type === 'role' ? g.role : type === 'field' ? fieldOf(g) : roles[g.role].scope);
  const related = grants
    .filter((g) => prop(g) === id)
    .map((g) => ({
      p: person(g.owner),
      type: '业务授予',
      title: grantTitle(g),
      scope: scopeText(g),
      status: g.status,
      url: 'grant/' + g.id,
      effect:
        g.status === '待生效'
          ? '到开始时间也无法凭此份办理'
          : '不能再凭此份办理' + (roles[g.role].purposes.length > 1 ? g.purpose : roles[g.role].actions),
    }));
  const connected =
    (type === 'role'
      ? management.role
      : type === 'field'
        ? roles[management.role].field
        : roles[management.role].scope) === id;
  if (connected)
    related.push({
      p: person(management.owner),
      type: '管理职责',
      title: management.name,
      scope: '华东获管账号 · 计划 A',
      status: stopped ? '策略已停用' : '生效中',
      url: 'mandate/' + management.owner,
      effect: '失去凭此份委派授出调薪权的资格',
    });
  return related;
}
function referenceTable(rows, impact) {
  const cols = ['账号', '引用类型', '职责与范围', '当前状态', ...(impact ? ['停用后'] : [])];
  return table(
    cols,
    rows.map((row) => [
      enc(row.p.name) + sub(row.p.id),
      enc(row.type),
      (impact ? `<span class="row-name">${enc(row.title)}</span>` : link(row.url, row.title)) +
        sub(row.scope),
      state(row.status),
      ...(impact ? [enc(row.effect)] : []),
    ]),
  );
}
function counts(rows) {
  return `<div class="available-count"><span><strong>${new Set(rows.map((r) => r.p.id)).size}</strong> 个账号</span><span><strong>${rows.filter((r) => r.type === '业务授予').length}</strong> 份业务授予</span><span><strong>${rows.filter((r) => r.type === '管理职责').length}</strong> 份管理职责</span></div>`;
}
function referencesPage(type, id) {
  const d = (type === 'role' ? roles : type === 'scope' ? scopes : fields)[id],
    rows = references(type, id);
  const active = rows.filter((r) => ['生效中', '待生效'].includes(r.status)),
    history = rows.filter((r) => !active.includes(r));
  const base = type + '/' + id,
    label = type === 'role' ? '角色' : type === 'scope' ? '范围策略' : '字段策略';
  page({
    title: d.name,
    mark: 'role',
    short: version(d),
    meta: `<span>${label}</span>${state(type === 'field' && id === 'pay1' && stopped ? '已停用' : '可用')}`,
    back: [base, '策略资料'],
    actions: type === 'field' && id === 'pay1' && !stopped ? link('impact', '停用策略', 'btn') : '',
    tabs: group(
      [
        [base, '基本资料'],
        [activeRoute, '使用情况'],
      ],
      activeRoute,
    ),
    body:
      section('当前可见的有效及待生效引用', counts(active) + referenceTable(active, false)) +
      (history.length
        ? `<details><summary>历史引用（${history.length} 份）</summary>${referenceTable(history, false)}</details>`
        : ''),
  });
}
function impactPage(limited = false) {
  const rows = limited
    ? [
        {
          p: person('lin.sec'),
          type: '管理职责',
          title: management.name,
          scope: '华东获管账号 · 计划 A',
          status: '生效中',
          effect: '失去凭此份委派授出调薪权的资格',
        },
      ]
    : references('field', 'pay1').filter((r) => ['生效中', '待生效'].includes(r.status));
  const title = '停用调薪所需字段';
  const parent = parentOf.get(activeRoute) || ['field-refs/pay1', '使用情况'];
  page({
    title,
    mark: 'change',
    short: '字段策略',
    back: limited ? undefined : parent,
    meta: `<span>共享字段策略</span>${state(stopped && !limited ? '已停用' : '可用')}`,
    actions: limited
      ? '<button type="button" disabled>停用此策略</button>'
      : stopped
        ? link('field-refs/pay1', '查看使用情况', 'btn')
        : action('disable', '确认停用策略', 'danger') + link(parent[0], '取消', 'btn'),
    body: limited
      ? summary('当前管理范围不足以停用此策略', '可以核对本人获准查看的委派。', 'restrict') +
        section('当前可见的引用', referenceTable(rows, true))
      : summary(
          stopped ? '该策略已停用' : `停用后，${rows.length} 份记录将失去此策略提供的权限`,
          stopped
            ? '原授予和历史变更仍可在使用情况中查回。'
            : '已经办理的工资业务保留原记录。其他字段策略按各自的配置办理。',
          'caution',
        ) + section('停用会影响的记录', counts(rows) + referenceTable(rows, true)),
  });
}

function startDraft() {
  return {
    role: stopped ? 'dept' : 'salary',
    purpose: '工资办理',
    dept: '运营部',
    level: '含下级部门',
    plan: '计划 A（月薪）',
    source: '本职',
    startMode: 'now',
    endMode: 'long',
    startAt: '2026-12-05 09:00:00',
    endAt: '2026-12-07 18:00:00',
  };
}
function grantForm(p) {
  draft ||= startDraft();
  const r = roles[draft.role],
    f = fields[r.field],
    s = scopes[r.scope];
  const roleOptions = Object.entries(roles)
    .filter(([, v]) => v.available && (!stopped || v.field !== 'pay1'))
    .map(([k, v]) => [k, version(v)]);
  const purpose =
    r.purposes.length === 1
      ? facts([['业务用途', enc(r.purposes[0])]])
      : field(
          'purpose',
          '本次办理用途',
          select('purpose', [['', '请选择办理用途'], ...r.purposes.map((v) => [v, v])], draft.purpose) +
            '<span id="purpose-error" class="form-issue" role="alert"></span>',
          true,
        );
  const fixed = `<div class="inherited"><h3>角色允许的工作</h3>${facts([
    ['允许动作', enc(r.actions)],
    ['可读字段', enc(f.read)],
    ['可写字段', enc(f.write)],
  ])}${purpose}</div>`;
  const scopeControls =
    r.scope === 'pay'
      ? `<div class="form-grid">${field(
          'dept',
          '负责部门',
          select(
            'dept',
            [
              ['运营部', '运营部'],
              ['人力资源部', '人力资源部'],
            ],
            draft.dept,
          ),
          true,
        )}${radios(
          '部门层级',
          'level',
          [
            ['仅本部门', '仅本部门'],
            ['含下级部门', '含下级部门'],
          ],
          draft.level,
        )}${field(
          'plan',
          '准用计划',
          select(
            'plan',
            [
              ['计划 A（月薪）', '计划 A（月薪）'],
              ['计划 B（年薪）', '计划 B（年薪）'],
            ],
            draft.plan,
          ),
          true,
        )}</div>`
      : facts([
          ['业务目标', '华东业务单元'],
          [
            '适用对象',
            enc(
              draft.purpose === '选择管理业务单元'
                ? '获准选择的业务单元'
                : draft.purpose === '查看部门'
                  ? '华东业务单元内的部门'
                  : '依所选办理用途确定',
            ),
          ],
        ]);
  const dateControl = (name, label) =>
    field(
      name,
      label,
      `<input id="${name}" name="${name}" type="text" required placeholder="YYYY-MM-DD HH:mm:ss" pattern="[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01]) ([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]" title="YYYY-MM-DD HH:mm:ss" value="${enc(draft[name])}"><span id="${name}-error" class="form-issue" role="alert"></span>`,
      true,
    );
  const timing = `<div class="form-grid">${radios(
    '授予来源',
    'source',
    [
      ['本职', '本职'],
      ['限时代理', '限时代理'],
    ],
    draft.source,
  )}
    ${radios(
      '开始时间（北京时间）',
      'startMode',
      [
        ['now', '保存时生效'],
        ['scheduled', '指定时间'],
      ],
      draft.startMode,
    )}
    ${
      draft.source === '限时代理'
        ? dateControl('endAt', '代理到期（北京时间）')
        : radios(
            '到期时间（北京时间）',
            'endMode',
            [
              ['long', '长期'],
              ['dated', '指定时间'],
            ],
            draft.endMode,
          )
    }
    ${draft.startMode === 'scheduled' ? dateControl('startAt', '指定开始时刻') : ''}${draft.source === '本职' && draft.endMode === 'dated' ? dateControl('endAt', '指定到期时刻') : ''}</div>`;
  page({
    title: `授予${p.name}业务职责`,
    initial: p.name.slice(-1),
    short: p.id,
    back: ['grants/' + p.id, '业务授予'],
    meta: `<span>接收账号　${enc(p.id)}</span><span>账号管理归属　${enc(p.unit)}</span>`,
    actions: save() + link('grants/' + p.id, '取消', 'btn'),
    body: `<form id="entry">${section('办理职责', `<div class="role-strip"><div>${field('role', '角色', select('role', roleOptions, draft.role), true)}${action('source', '查看角色与策略', 'linkbtn')}</div>${fixed}</div>`)}
    ${section('本次责任范围', `<p class="caption definition-line">范围策略　${enc(version(s))}　 ·　字段策略　${enc(version(f))}</p>${scopeControls}`)}${section('来源与期限', timing)}</form>`,
  });
}

function missing() {
  page({
    title: '找不到这份示例记录',
    short: '安全管理',
    back: ['directory', '授权账号目录'],
    body: '<p>请从目录选择当前示例中的账号或角色。</p>',
  });
}
function render() {
  const [view, id] = activeRoute.split('/');
  const p = person(id),
    g = grant(id);
  const limited = view === 'restricted';
  $('.operator').innerHTML = limited
    ? '<span>孙悦</span><span class="oprole">职责委派管理员</span>'
    : '<span>陈瑜</span><span class="oprole">安全管理员</span>';
  $('#navtoggle').disabled = limited;
  if (view === 'accounts' || view === 'directory') return accountsPage(view === 'directory');
  if (view === 'new-account') return newAccount();
  if (view === 'new-role' || (['edit-role', 'correct-role'].includes(view) && roles[id]?.scope === 'pay'))
    return roleEditor(id);
  if (view === 'account' && p) return accountPage(p);
  if (['roles', 'scopes', 'fields'].includes(view)) return catalogue(view);
  if (view === 'role' && Object.hasOwn(roles, id)) return rolePage(id, activeRoute.split('/')[2]);
  if (view === 'delete-role' && roleRecords[id]) {
    const day = activeRoute.split('/')[2];
    const index = roleRecords[id].findIndex((r) => r.day === day);
    if (index < 1) return rolePage(id);
    const prior = roleRecords[id][index - 1];
    return page({
      title: '删除生效记录',
      short: roles[id].name,
      mark: 'role',
      back: ['role/' + id + '/' + day, '角色资料'],
      actions:
        action('delete-role', '确定删除', 'btn primary') + link('role/' + id + '/' + day, '取消', 'btn'),
      body: section(
        '删除的记录',
        facts([
          ['角色', enc(roles[id].name)],
          ['生效日期', day],
          ['删除后适用的记录', prior.day],
        ]),
      ),
    });
  }
  if (view === 'role-impact' && roles[id]) return roleImpact(id);
  if ((view === 'field' && Object.hasOwn(fields, id)) || (view === 'scope' && Object.hasOwn(scopes, id)))
    return definitionPage(view, id);
  for (const [t, defs] of [
    ['role', roles],
    ['scope', scopes],
    ['field', fields],
  ]) {
    if (view === t + '-refs' && Object.hasOwn(defs, id)) return referencesPage(t, id);
  }
  if (view === 'grants' && p) return listGrants(p);
  if (view === 'assign' && p) return grantForm(p);
  if (view === 'grant' && g) return grantDetail(g);
  if (view === 'revoke' && g) return revokePage(g);
  if ((view === 'management' || view === 'mandate') && p) return managementPage(p, view === 'mandate');
  if (view === 'log' && p) return logPage(p);
  if (view === 'impact' || limited) return impactPage(limited);
  missing();
}
function toggleMenu(open) {
  navlinks.hidden = !open;
  $('#navtoggle').setAttribute('aria-expanded', String(open));
}
function go(
  next,
  { message = '', focus = '', replace = false, fromHistory = false, returning = false } = {},
) {
  const old = activeRoute;
  const target = document.activeElement?.closest('a[href^="#"]');
  positions.set(old, { scroll: content.scrollTop, window: scrollY, href: target?.getAttribute('href') });
  if (!returning && old && old !== next) {
    const [src] = old.split('/'),
      [dst] = next.split('/');
    if (
      (['grant', 'mandate'].includes(dst) &&
        ['grants', 'management', 'role-refs', 'field-refs', 'scope-refs', 'log'].includes(src)) ||
      (dst === 'revoke' && ['grant', 'grants'].includes(src)) ||
      (['field', 'scope'].includes(dst) && ['role', 'grant', 'mandate'].includes(src)) ||
      (dst === 'grants' && ['account', 'directory', 'accounts'].includes(src)) ||
      (dst === 'role' && ['grant', 'mandate'].includes(src)) ||
      (dst === 'impact' && ['field', 'field-refs'].includes(src))
    ) {
      const labels = {
        grants: '业务授予',
        grant: '授予明细',
        management: '管理职责',
        role: '角色',
        mandate: '管理职责',
        account: '账号资料',
        accounts: '账号目录',
        directory: '授权账号目录',
        field: '策略资料',
        log: '变更日志',
      };
      parentOf.set(next, [old, labels[src] || '使用情况']);
    }
  }
  activeRoute = next;
  if (!fromHistory && location.hash.slice(1) !== next)
    history[replace ? 'replaceState' : 'pushState'](null, '', '#' + next);
  dirty = false;
  draft = null;
  flash = message;
  toggleMenu(false);
  render();
  const oldPosition = returning || fromHistory ? positions.get(next) : null;
  content.scrollTop = oldPosition?.scroll || 0;
  window.scrollTo(0, oldPosition?.window || 0);
  const href = focus ? '#' + focus : oldPosition?.href;
  const focusEl = href
    ? [...$('#pagebody').querySelectorAll('a'), ...$('#controls').querySelectorAll('a')].find(
        (a) => a.getAttribute('href') === href,
      )
    : null;
  if (old) (focusEl || content).focus({ preventScroll: !focus });
}
function leave(next) {
  if (!dirty) {
    next();
    return;
  }
  pendingLeave = next;
  $('#discard').showModal();
}
$('#discard').addEventListener('close', () => {
  const next = pendingLeave;
  pendingLeave = null;
  if ($('#discard').returnValue === 'leave' && next) {
    dirty = false;
    next();
  }
  $('#discard').returnValue = '';
});
$('#navtoggle').addEventListener('click', () => {
  toggleMenu(navlinks.hidden);
  if (!navlinks.hidden) navlinks.querySelector('a').focus();
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && !navlinks.hidden) {
    toggleMenu(false);
    $('#navtoggle').focus();
  }
});
document.addEventListener('click', (e) => {
  if (!e.target.closest('.menubox')) toggleMenu(false);
  const a = e.target.closest('a[href]');
  if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  const href = a.getAttribute('href');
  if (href === '#content') {
    e.preventDefault();
    content.focus();
    return;
  }
  if (href === 'index.html' && dirty) {
    e.preventDefault();
    leave(() => location.assign(href));
    return;
  }
  if (!href.startsWith('#')) return;
  e.preventDefault();
  const next = href.slice(1);
  if (next === activeRoute) return;
  leave(() => go(next, { returning: a.matches('.ctrlback') || a.textContent === '取消' }));
});
window.addEventListener('popstate', () => {
  const next = location.hash.slice(1) || 'directory';
  if (dirty) {
    history.pushState(null, '', '#' + activeRoute);
    leave(() => go(next, { replace: true, returning: true }));
  } else go(next, { fromHistory: true, returning: true });
});
window.addEventListener('beforeunload', (e) => {
  if (dirty) {
    e.preventDefault();
    e.returnValue = '';
  }
});

function takeDraft() {
  const form = $('#entry');
  if (form && draft) Object.assign(draft, Object.fromEntries(new FormData(form)));
}
document.addEventListener(
  'invalid',
  (e) => {
    if (e.target.id === 'purpose') {
      $('#purpose-error').textContent = '请选择本次授予的办理用途。';
      e.target.setAttribute('aria-describedby', 'purpose-error');
      e.target.setAttribute('aria-invalid', 'true');
    }
  },
  true,
);
document.addEventListener('input', (e) => {
  if (e.target.closest('#entry') || e.target.id === 'reason') dirty = true;
  if (e.target.id === 'startAt' || e.target.id === 'endAt') {
    e.target.removeAttribute('aria-invalid');
    $('#' + e.target.id + '-error').textContent = '';
  }
  if (e.target.id === 'login') {
    e.target.setCustomValidity('');
    e.target.removeAttribute('aria-invalid');
    $('#login-error').textContent = '';
  }
  if (e.target.name === 'display' || e.target.name === 'credential') e.target.setCustomValidity('');
});
document.addEventListener('change', (e) => {
  if (e.target.id === 'fieldPolicy') {
    const f = fields[e.target.value];
    $('#policy-fields').innerHTML = facts([
      ['可读字段', enc(f.read)],
      ['可写字段', enc(f.write)],
    ]);
  }
  if (!activeRoute.startsWith('assign/') || !e.target.closest('#entry')) return;
  takeDraft();
  const { name, value } = e.target;
  if (name === 'role') draft.purpose = roles[value].purposes.length === 1 ? roles[value].purposes[0] : '';
  if (!['role', 'purpose', 'startMode', 'endMode', 'source', 'startAt'].includes(name)) return;
  grantForm(person(activeRoute.split('/')[1]));
  const controls = Array.from($('#entry').elements).filter((el) => el.name === name);
  (controls.find((el) => el.type === 'radio' && el.value === value) || controls[0])?.focus({
    preventScroll: true,
  });
});
document.addEventListener('submit', (e) => {
  if (e.target.id === 'findform') {
    e.preventDefault();
    queries.set(activeRoute, e.target.querySelector('input').value.trim());
    render();
    $('#findform input').focus();
    return;
  }
  if (e.target.id !== 'entry') return;
  e.preventDefault();
  if (
    activeRoute === 'new-role' ||
    activeRoute.startsWith('edit-role/') ||
    activeRoute.startsWith('correct-role/')
  ) {
    saveRole(e.target);
    return;
  }
  if (activeRoute === 'new-account') {
    const form = e.target,
      login = form.elements.login,
      id = login.value.trim(),
      display = form.elements.display.value.trim();
    if (people.some((p) => p.id.toLowerCase() === id.toLowerCase())) {
      const msg = '此登录名已使用，请更换登录名。';
      $('#login-error').textContent = msg;
      login.setCustomValidity(msg);
      login.setAttribute('aria-invalid', 'true');
      login.focus();
      return;
    }
    people.push({ id, name: display || id, unit: form.elements.unit.value });
    go('account/' + id, { message: '账号已开立。当前业务授予为 0 份。' });
    return;
  }
  takeDraft();
  const p = person(activeRoute.split('/')[1]),
    r = roles[draft.role];
  const start = draft.startMode === 'now' ? sampleTime : draft.startAt;
  const end = draft.source === '本职' && draft.endMode === 'long' ? '长期' : draft.endAt;
  if (start < sampleTime || (end !== '长期' && end <= start)) {
    const id = start < sampleTime ? 'startAt' : 'endAt';
    $('#' + id + '-error').textContent =
      id === 'startAt' ? '开始时刻须在示例当前时刻或之后。' : '到期时刻须晚于开始时刻。';
    $('#' + id).setAttribute('aria-invalid', 'true');
    $('#' + id).focus();
    return;
  }
  const g = {
    id: crypto.randomUUID(),
    owner: p.id,
    role: draft.role,
    source: draft.source,
    purpose: draft.purpose,
    scope: r.scope === 'org' ? '华东业务单元' : draft.dept + (draft.level === '含下级部门' ? '及下级' : ''),
    plan: r.scope === 'org' ? '' : draft.plan,
    start,
    end,
    status: start === sampleTime ? '生效中' : '待生效',
  };
  g.issuedRole = { ...roles[g.role] };
  grants.push(g);
  exampleLog.push({
    owner: p.id,
    grant: g.id,
    role: g.role,
    time: sampleTime,
    action: '授予' + g.source,
    by: '陈瑜',
  });
  parentOf.set('grant/' + g.id, ['grants/' + p.id, '业务授予']);
  go('grant/' + g.id, { message: '已保存此份业务授予。' });
});
document.addEventListener('click', (e) => {
  const button = e.target.closest('[data-action]');
  if (!button) return;
  switch (button.dataset.action) {
    case 'source': {
      const r = roles[draft.role],
        s = scopes[r.scope],
        f = fields[r.field];
      $('#source-details').innerHTML = facts([
        ['角色', enc(version(r))],
        ['范围策略', enc(version(s))],
        ['适用对象', enc(s.target)],
        ['字段策略', enc(version(f))],
        ['可读字段', enc(f.read)],
        ['可写字段', enc(f.write)],
      ]);
      $('#source-view').showModal();
      break;
    }
    case 'clear':
      queries.delete(activeRoute);
      render();
      $('#findform input')?.focus();
      break;
    case 'revoke': {
      const g = grant(activeRoute.split('/')[1]);
      if (!g || !enabledGrant(g)) return;
      g.status = '已撤销';
      g.reason = $('#reason').value.trim();
      exampleLog.push({
        owner: g.owner,
        grant: g.id,
        role: g.role,
        time: sampleTime,
        action: '撤销' + g.source,
        by: '陈瑜',
      });
      go('grants/' + g.owner, {
        message: `已撤销${person(g.owner).name}的${g.source}授予。`,
        focus: 'grant/' + g.id,
        returning: true,
      });
      break;
    }
    case 'delete-role': {
      const [, id, day] = activeRoute.split('/');
      const records = roleRecords[id],
        index = records?.findIndex((row) => row.day === day);
      if (!records || index < 1) return;
      const previous = records[index - 1].day;
      records.splice(index, 1);
      applyExampleTime();
      go('role/' + id + '/' + previous, { message: '已删除所选生效记录。' });
      break;
    }
    case 'disable': {
      if (activeRoute !== 'impact' || stopped) return;
      stopped = true;
      for (const g of grants.filter((g) => fieldOf(g) === 'pay1' && enabledGrant(g))) g.status = '策略已停用';
      go('field-refs/pay1', { message: '调薪所需字段已停用。受影响的记录可在历史引用中查回。' });
      break;
    }
  }
});

function roleImpact(id) {
  const r = roles[id],
    records = roleRecords[id],
    rows = references('role', id).filter((row) => ['生效中', '待生效', '角色停用'].includes(row.status));
  page({
    title: r.name + '的变更影响',
    short: r.name,
    mark: 'role',
    back: ['role/' + id, '角色资料'],
    body:
      '<div class="role-impact-sheet">' +
      section(
        '生效日期与字段变化',
        table(
          ['生效日期', '可读字段', '可写字段'],
          records.map((v) => [v.day, enc(fields[v.field].read), enc(fields[v.field].write)]),
        ),
      ) +
      section(
        '跟随角色调整的已有授权',
        counts(rows) +
          table(
            ['账号', '授予来源或管理职责', '责任范围', '当前状态'],
            rows.map((row) => [
              link(row.url, row.p.name + ' · ' + row.p.id),
              enc(row.title),
              enc(row.scope),
              state(row.status),
            ]),
          ),
      ) +
      '</div>',
  });
}
document.querySelector('#demo-time').addEventListener('change', (e) => {
  sampleTime = e.target.value;
  applyExampleTime();
  render();
});
function roleEditor(baseId) {
  const fixing = activeRoute.startsWith('correct-role/');
  const base = fixing
      ? roleRecords[baseId].find((r) => r.day === activeRoute.split('/')[2])
      : baseId
        ? roles[baseId]
        : null,
    title = base ? (fixing ? '更正记录' : '新增生效记录') : '新建角色';
  const back = base ? ['role/' + baseId, '角色资料'] : ['roles', '角色目录'];
  const defaults = (base?.actions || '').split('、');
  const available = ['首次定薪', '调薪', '采用基本工资计划', '更正', '撤去', '核定历史'];
  const mode = base ? base.name : '角色资料';
  const policyOptions = Object.entries(fields)
    .filter(([k]) => ['pay1', 'pay2', 'limited'].includes(k) && !(stopped && k === 'pay1'))
    .map(([k, v]) => [k, version(v)]);
  const selected = policyOptions.some(([k]) => k === base?.field) ? base.field : policyOptions[0][0];
  page({
    title: base ? (fixing ? `更正${base.name}记录` : `调整${base.name}权限`) : title,
    short: title,
    mark: 'role',
    back,
    meta: mode,
    actions: save('保存') + link(back[0], '取消', 'btn'),
    body: `<form id="entry">${section(
      '生效日期',
      `<div class="form-grid two">${field('roleDate', '自该日起适用', `<input type="date" id="roleDate" name="roleDate" required value="${fixing ? base.day : base ? '' : '1900-01-01'}">`, true)}${field(
        'roleState',
        '角色状态',
        select(
          'roleState',
          [
            ['active', '启用'],
            ['inactive', '停用'],
          ],
          base?.inactive ? 'inactive' : 'active',
        ),
      )}</div><span id="date-error" role="alert" class="form-issue"></span>`,
    )}${section('角色资料', `<div class="form-grid two">${field('roleName', '角色名称', `<input id="roleName" name="roleName" required maxlength="40" value="${enc(base?.name || '')}">`, true)}${field('module', '业务入口', '<input id="module" readonly value="人员名录 › 薪酬">')}</div>`)}
      ${section('允许办理的工作', `<fieldset class="actionset"><legend>薪酬业务动作</legend>${available.map((a) => `<label><input type="checkbox" name="action" value="${enc(a)}" ${defaults.includes(a) ? 'checked' : ''}> ${enc(a)}</label>`).join('')}</fieldset><p class="form-issue" id="action-error" role="alert"></p>`)}
      ${section(
        '采用的策略',
        `<div class="form-grid two">${field('scopePolicy', '范围策略', select('scopePolicy', [['pay', version(scopes.pay)]], 'pay'), true)}${field('fieldPolicy', '字段策略', select('fieldPolicy', policyOptions, selected), true)}</div><div class="readbox" id="policy-fields">${facts(
          [
            ['可读字段', enc(fields[selected].read)],
            ['可写字段', enc(fields[selected].write)],
          ],
        )}</div>`,
      )}</form>`,
  });
}
function saveRole(form) {
  const d = new FormData(form),
    actions = d.getAll('action'),
    name = d.get('roleName').trim();
  if (!name) {
    form.elements.roleName.focus();
    return;
  }
  if (!actions.length) {
    $('#action-error').textContent = '请选择至少一项业务动作。';
    form.querySelector('[name=action]').focus();
    return;
  }
  const [, source, originalDay] = activeRoute.split('/'),
    key = source || crypto.randomUUID(),
    day = d.get('roleDate');
  const records = (roleRecords[key] ||= []);
  if (records.some((row) => row.day === day && row.day !== originalDay)) {
    $('#date-error').textContent = '该生效日期已有记录，请更正原记录。';
    form.elements.roleDate.focus();
    return;
  }
  const index = records.findIndex((row) => row.day === originalDay);
  if (
    index >= 0 &&
    ((index > 0 && day < records[index - 1].day) ||
      (index + 1 < records.length && day > records[index + 1].day))
  ) {
    $('#date-error').textContent = '生效日期须在相邻记录之间。';
    form.elements.roleDate.focus();
    return;
  }
  const next = {
    name,
    day,
    inactive: d.get('roleState') === 'inactive',
    module: '人员名录 › 薪酬',
    actions: actions.join('、'),
    purposes: ['工资办理'],
    scope: d.get('scopePolicy'),
    field: d.get('fieldPolicy'),
  };
  if (index >= 0) records.splice(index, 1);
  records.push(next);
  records.sort((a, b) => a.day.localeCompare(b.day));
  applyExampleTime();
  go('role/' + key + '/' + day, { message: '生效记录已保存。已有授权自该日自动采用。' });
}

go(location.hash.slice(1) || 'directory', { replace: true });
