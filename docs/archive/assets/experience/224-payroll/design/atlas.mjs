import { readFile } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

export const design = dirname(fileURLToPath(import.meta.url));
export const folder = resolve(design, '..');
export const repo = resolve(folder, '../../../..');
export const catalog = JSON.parse(await readFile(resolve(design, 'catalog.json'), 'utf8'));
export const stages = await Promise.all(catalog.stages.map(async ([file, title, purpose]) => ({
  file, title, purpose, pages: JSON.parse(await readFile(resolve(design, file + '.json'), 'utf8'))
})));
export const pages = stages.flatMap(stage => stage.pages);
export const esc = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;')
  .replaceAll('>', '&gt;').replaceAll('"', '&quot;');
const css = await readFile(resolve(design, 'screen.css'), 'utf8');
const dates = JSON.parse(await readFile(resolve(design, 'dates.json'), 'utf8'));

function button(label, primary) {
  const disabled = label.startsWith('!');
  return '<button class="btn' + (primary ? ' primary' : '') + '"' + (disabled ? ' disabled' : '') + '>' + esc(disabled ? label.slice(1) : label) + '</button>';
}

function field([label, value, type, options]) {
  let control = '<output>' + esc(value) + '</output>';
  if (type === 's') {
    control = '<select class="editor" aria-label="' + esc(label) + '">' +
      [...new Set([value,...(options || [])])].map(v => '<option>' + esc(v) + '</option>').join('') + '</select>';
  } else if (type) {
    control = '<input class="editor ' + (type === 'd' ? 'datefield' : '') + '"' +
      (type === 'e' ? ' aria-invalid="true"' : '') + ' aria-label="' + esc(label) + '" value="' + esc(value) + '">';
  }
  return '<label class="field"><span class="label">' + esc(label) + '</span>' + control + '</label>';
}

function section(block, page) {
  if (block.type === 'notice') return '<aside class="notice ' + esc(block.kind) + '"><span class="symbol">' + (block.kind === 'warn' ? '!' : 'i') + '</span>' + esc(block.text) + '</aside>';
  if (block.type === 'metrics') return '<div class="metrics">' + block.items.map(([label,value]) => '<div class="metric"><span>' + esc(label) + '</span><b>' + esc(value) + '</b></div>').join('') + '</div>';
  if (block.type === 'steps') return '<div class="steps">' + block.steps.map(([state,label]) => '<div class="step ' + (state === '当前' ? 'current' : state === '完成' ? 'done' : '') + '"><i class="stepmark"></i>' + esc(label) + '<small>' + esc(state) + '</small></div>').join('') + '</div>';
  if (block.type === 'dialog') return '<div class="backdrop"><article class="dialogbox" role="dialog"><h2>' + esc(block.title) + '</h2><p>' + esc(block.text) + '</p>' + (block.fields ? '<div class="fields">' + block.fields.map(field).join('') + '</div>' : '') + '<div class="actions">' + block.actions.map((a,i) => button(a, i === block.actions.length-1)).join('') + '</div></article></div>';
  let body;
  if (block.type === 'fields') body = '<div class="fields">' + block.fields.map(field).join('') + '</div>';
  else if (block.type === 'table') {
    const numeric = block.columns.map((_, i) => block.rows.every(row => /^[+−-]?[\d,]+\.\d{2,}(?: 元)?$/.test(row[i])));
    const nameIndex = block.columns.indexOf('姓名');
    const cells = (row,rowIndex) => row.map((v,i) => {
      const edit = block.inputs?.[i];
      if (edit && (!edit.rows || edit.rows.includes(rowIndex))) {
        const label = esc(edit.label + ' · ' + row[0]);
        const choices = edit.optionsByRow?.[rowIndex] ?? edit.options;
        if (choices) {
          const options = [...new Set([v, ...choices])].map(value => '<option>' + esc(value) + '</option>');
          return '<td><select class="editor table-editor" aria-label="' + label + '">' + options.join('') + '</select></td>';
        }
        return '<td><input class="editor table-editor" aria-label="' + label + '" value="' + esc(v) + '"></td>';
      }
      const link = block.columns[i] === '可办动作' || (['list','sheet'].includes(page.layout) && i === Math.max(nameIndex, 0));
      const cls = numeric[i] ? 'numeric' : link ? 'rowlink' : /待补|缺少|待确认|未查明/.test(v) ? 'attn' : '';
      return '<td class="' + cls + '">' + esc(v) + '</td>';
    }).join('');
    const choose = block.selectRow !== undefined;
    body = '<div class="gridscroll" tabindex="0"><table><thead><tr>' + (choose ? '<th>选择</th>' : '') + block.columns.map((v,i) => '<th class="' + (numeric[i] ? 'numeric' : '') + '">' + esc(v) + '</th>').join('') + '</tr></thead><tbody>' + block.rows.map((row,index) => '<tr>' + (choose ? '<td><input type="radio" name="' + esc(block.title) + '" aria-label="选择 ' + esc(row[0]) + '"' + (index===block.selectRow ? ' checked' : '') + '></td>' : '') + cells(row,index) + '</tr>').join('') + '</tbody></table></div>';
    if (!page.listTools && ['D01','B01'].includes(page.id)) body += '<div class="pager">每页 20 条　　1–' + block.rows.length + ' / ' + block.rows.length + '　 <button disabled aria-label="上一页">‹</button><button disabled aria-label="下一页">›</button></div>';
  } else throw Error('未知区块 ' + block.type);
  const commands = (block.commands || []).map(a => button(a,false)).join('');
  return '<section class="section"><h2>' + esc(block.title) + (commands ? '<span class="sectionactions">' + commands + '</span>' : '') + '</h2>' + body + '</section>';
}

export function screen(page) {
  const [menu, role] = catalog.routes[page.route], route = menu.split(' / ');
  const tabs = page.tabs.map(t => '<button class="tab' + (t.startsWith('*') ? ' active' : '') + '">' + esc(t.replace(/^\*/,'')) + '</button>').join('');
  const axisLabel = ['term','termRead'].includes(page.route) ? '生效日期' : '生效记录';
  const axis = dates[page.id] ? '<nav class="dateaxis" aria-label="'+axisLabel+'"><span>'+axisLabel+'</span>' + dates[page.id].map(d => '<button' + (d.startsWith('*') ? ' aria-current="date"' : '') + '>' + esc(d.replace(/^\*/,'')) + '</button>').join('') + '</nav>' : '';
  const filter = page.layout === 'list' && page.sections[0].type === 'fields' ? page.sections[0] : null;
  const query = filter ? '<div class="querybar">' + filter.fields.map(field).join('') + '</div>' : '';
  const header = '<header class="appbar"><span class="switch" aria-label="切换应用"></span><span class="appname">' + esc(route[0]) + '</span><span class="appmenu">' + esc(route[1] || route[0]) + '　⌄</span><span class="user">' + esc(role) + '</span><span class="logout">退出</span></header>';
  const heading = '<div class="heading"><div><h1>' + esc(page.title) + '</h1><div class="context">' + esc(page.context) + '</div></div><div class="actions">' + page.actions.map((a,i) => button(a,i===0)).join('') + '</div></div>';
  let controls = '<nav class="crumb">' + route.map(esc).join('<span class="chev">›</span>') + '</nav>' + heading + '<div class="tabs">' + tabs + '</div>' + axis + query;
  if (page.listTools) {
    const list = page.listTools;
    const count = page.sections.find(b=>b.type==='table')?.rows.length || 0;
    const pagination = list.total === false ? '' : '<div class="pager">每页 20 条　' + (count ? '1–' + count : '0') + ' / ' + count + '　<button disabled aria-label="上一页">‹</button><button disabled aria-label="下一页">›</button></div>';
    controls = '<div class="listtop"><div class="listtitle"><h1>' + esc(page.title) + '</h1>' + page.actions.filter(a=>a!=='查询').map(a=>button(a,false)).join('') + '</div><div class="listquery">' + (list.fields || []).map(field).join('') + button('查询',false) + '</div>' + pagination + '</div>' +
      (list.summary ? '<div class="criteria">' + esc(list.summary) + '　' + button('清除条件',false) + '</div>' : '');
  }
  const cls=[page.layout, page.compact ? 'compact' : '',page.listTools ? 'directory' : ''].join(' ');
  return '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>' + esc(page.title) + '</title><style>' + css + '</style><body class="' + esc(cls) + '">' + header + '<div class="control"><div class="controlin">' + controls + '</div></div><main class="content" tabindex="0"><div class="blocks">' + page.sections.filter(b => b !== filter).map(b => section(b,page)).join('') + '</div></main></body></html>';
}
