'use strict';

const catalog = JSON.parse(document.getElementById('catalog').textContent);
const byId = new Map(catalog.plates.map(plate => [plate.id, plate]));
const paths = new Map(catalog.journeys.map(path => [path.key, path]));
const $ = id => document.getElementById(id);
const viewer = $('viewer');
const plan = '../../../../archive/plans/033-access-management-prototype-design.md';
const searchIndex = new Map(catalog.plates.map(plate => {
  const group = catalog.groups[plate.group];
  const words = [plate.group, plate.id, plate.title, plate.note, group.area, group.role,
    group.menu, group.task, group.keywords, ...group.reviews.map(code => catalog.records[code].title)];
  return [plate.id, words.join(' ').toLocaleLowerCase()];
}));

let filters = {};
let sequence = [];
let current;
let opener;

function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function link(text, href) {
  const a = element('a', text);
  a.href = href;
  return a;
}

function fragment(values) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(values)) {
    if (value) params.set(key, value);
  }
  return params.size ? '#' + params : location.pathname + location.search;
}

function navigate(values, state = null, push = false) {
  if (push) history.pushState(state, '', fragment(values));
  else history.replaceState(state, '', fragment(values));
  sync();
}

function reviewCodes(plate) {
  return [...catalog.groups[plate.group].reviews, ...(catalog.shared[plate.id] || [])];
}

function recordDetails(code, showPlatesLink = true) {
  const record = catalog.records[code];
  const details = element('details');
  const summary = element('summary', code + '　' + record.title);
  const text = element('div', '', 'record-text');
  // The builder escapes the source text before emitting paragraph and table markup.
  text.innerHTML = record.html;
  const links = element('nav', '', 'record-links');
  if (showPlatesLink) links.append(link('本轮原型图', fragment({review: code})));
  links.append(link('033 计划原文', plan + '#review-' + code));
  details.append(summary, links, text);
  return details;
}

function kind(plate) {
  if (plate.group === '09b') return '原型与实测差异';
  const area = catalog.groups[plate.group].area;
  if (area === '规划与系统') return '规划设计';
  if (area === '业务用权示例' || area === '受控运维') return area;
  if (plate.id.startsWith('04c-role-adjustment')) return '规划样例';
  return '管理原型';
}

function matchesRecord(plate, code) {
  return plate.group === code || (catalog.shared[plate.id] || []).includes(code);
}

function card(plate, step) {
  const group = catalog.groups[plate.group];
  const a = link('', fragment({...filters, image: plate.id}));
  a.className = 'plate';
  a.dataset.image = plate.id;
  const img = element('img');
  Object.assign(img, {src: plate.file, width: 1440, height: 900, loading: 'lazy', alt: ''});
  const cap = element('div', '', 'caption');
  cap.append(element('small', '图 ' + plate.group + '　·　' + (step || group.role)), element('strong', plate.title));
  a.append(img, cap);
  return a;
}

function chapter(title, plates, steps) {
  const section = element('section', '', 'chapter');
  const heading = element('h2', title);
  heading.append(element('small', plates.length + ' 张'));
  const cards = element('div', '', 'cards');
  for (const plate of plates) cards.append(card(plate, steps?.get(plate.id)));
  section.append(heading, cards);
  return section;
}

function renderList() {
  const {area, path, review, q} = filters;
  if ($('query').value !== q) $('query').value = q;
  $('journey').value = path;
  $('record').value = review;
  for (const button of $('areas').children) {
    button.setAttribute('aria-pressed', String(button.dataset.area === area));
  }
  const journey = paths.get(path);
  const words = q.toLocaleLowerCase().trim().split(/\s+/).filter(Boolean);
  const candidates = journey ? journey.steps.map(([id]) => byId.get(id)) : catalog.plates;
  const plates = candidates.filter(p =>
    (!area || catalog.groups[p.group].area === area) &&
    (!review || matchesRecord(p, review)) &&
    words.every(word => searchIndex.get(p.id).includes(word)));
  sequence = plates.map(p => p.id);
  const total = catalog.plates.length;
  const managementCount = Object.values(catalog.records).filter(r => r.management).length;
  $('report').textContent = '显示 ' + plates.length + ' / ' + total + ' 张原型图' +
    (!area && !path && !review && !q ? '　·　' + managementCount + ' 条管理复核记录' : '');
  const context = $('context');
  context.replaceChildren();
  if (journey) {
    const panel = element('div', '', 'context-panel');
    panel.append(element('p', journey.description));
    if (path === 'revoke-proxy') panel.append(link('另一种办理选择 · 先换到 V2 再撤销', fragment({path: 'adopt-then-revoke'})));
    if (path === 'onboarding') panel.append(link('查角色如何发布', fragment({review: '04b'})),
      link('查范围策略', fragment({review: '06'})), link('查字段策略', fragment({review: '07b'})));
    context.append(panel);
  } else if (review) {
    const panel = element('div', '', 'context-panel');
    panel.append(recordDetails(review, false));
    context.append(panel);
  }
  const grid = $('grid');
  grid.replaceChildren();
  if (!plates.length) {
    grid.append(element('p', '没有符合条件的原型图。请更换关键词或清除筛选。', 'empty'));
  } else if (journey || review) {
    grid.append(chapter(journey?.title || catalog.records[review].title, plates, journey && new Map(journey.steps)));
  } else {
    for (const name of catalog.areas) {
      const matches = plates.filter(p => catalog.groups[p.group].area === name);
      if (matches.length) grid.append(chapter(name, matches));
    }
    // Keyboard paging follows the same area and card order the reader sees.
    sequence = Array.from(grid.querySelectorAll('.plate'), a => a.dataset.image);
  }
}

function picture(plate, image, caption) {
  image.src = plate.file;
  image.alt = plate.title;
  const a = link('单独打开原图', plate.file);
  a.target = '_blank';
  a.rel = 'noopener';
  caption.replaceChildren('图 ' + plate.group + '　' + plate.title, a);
}

function setScale(original) {
  $('images').classList.toggle('original', original);
  $('scale').textContent = original ? '适应宽度' : '原图大小';
  $('scale').setAttribute('aria-pressed', String(original));
}

function compare() {
  const peer = byId.get($('compare').value);
  $('peer-figure').hidden = !peer;
  $('images').classList.toggle('compare', Boolean(peer));
  if (peer) picture(peer, $('peer-image'), $('peer-caption'));
  else $('peer-image').removeAttribute('src');
  $('viewer-note').hidden = Boolean(peer) || !current.note;
  $('primary-note').textContent = current.note;
  $('primary-note').hidden = !peer || !current.note;
  $('peer-note').textContent = peer?.note || '';
  $('peer-note').hidden = !peer?.note;
}

function show(plate) {
  current = plate;
  const group = catalog.groups[plate.group];
  const index = sequence.indexOf(plate.id);
  $('prev').disabled = index <= 0;
  $('next').disabled = index < 0 || index + 1 >= sequence.length;
  $('position').textContent = index < 0 ? '单图' : (index + 1) + ' / ' + sequence.length;
  $('viewer-code').textContent = '图 ' + plate.group + '　·　' + kind(plate);
  $('viewer-title').textContent = plate.title;
  $('viewer-role').textContent = group.role;
  $('viewer-menu').textContent = group.menu;
  $('viewer-task').textContent = group.task;
  $('viewer-note').textContent = plate.note;
  $('viewer-note').hidden = !plate.note;
  const path = paths.get(filters.path);
  const step = path?.steps.find(([id]) => id === plate.id);
  $('viewer-route').hidden = !step;
  $('viewer-route').textContent = step ? path.title + '　/　' + step[1] : '';
  picture(plate, $('full-image'), $('primary-caption'));
  const siblings = catalog.plates.filter(p => p.group === plate.group && p.id !== plate.id);
  const select = $('compare');
  select.replaceChildren(new Option('选择另一种状态', ''));
  for (const peer of siblings) select.add(new Option(peer.title, peer.id));
  $('compare-label').hidden = !siblings.length;
  compare();
  setScale(false);
  const sources = $('sources');
  sources.replaceChildren();
  const codes = reviewCodes(plate);
  if (codes.length) {
    sources.append(element('h3', '033 逐项复核记录'));
    for (const code of codes) sources.append(recordDetails(code));
  } else {
    sources.append(link('033 业务用权样例', plan + '#business-examples'),
      document.createTextNode('　'), link('032 职责与范围矩阵', '../../032-cross-module-responsibility-scope-matrix.md#x03-duty-matrix'));
  }
  if (!viewer.open) {
    viewer.showModal();
    $('close').focus({preventScroll: true});
  }
  viewer.scrollTop = 0;
}

function returnToCard() {
  const target = opener?.isConnected ? opener : document.querySelector('.plate[data-image="' + current.id + '"]');
  viewer.close();
  if (target) target.focus();
  else $('query').focus();
  current = undefined;
  opener = undefined;
}

function sync() {
  const params = new URLSearchParams(location.hash.slice(1));
  const nextFilters = {
    area: catalog.areas.includes(params.get('area')) ? params.get('area') : '',
    path: paths.has(params.get('path')) ? params.get('path') : '',
    review: Object.hasOwn(catalog.records, params.get('review')) ? params.get('review') : '',
    q: params.get('q') || '',
  };
  if (Object.keys(nextFilters).some(key => nextFilters[key] !== filters[key])) {
    filters = nextFilters;
    renderList();
  }
  const plate = byId.get(params.get('image'));
  if (plate) show(plate);
  else if (viewer.open) returnToCard();
}

function step(direction) {
  const index = sequence.indexOf(current?.id);
  const id = index >= 0 && sequence[index + direction];
  if (id) navigate({...filters, image: id}, history.state);
}

function closeViewer() {
  if (history.state?.fromGallery) history.back();
  else navigate(filters);
}

for (const name of ['', ...catalog.areas]) {
  const button = element('button', name || '全部原型');
  button.type = 'button';
  button.dataset.area = name;
  button.addEventListener('click', () => navigate({area: name}));
  $('areas').append(button);
}
for (const path of paths.values()) $('journey').add(new Option(path.title, path.key));
for (const management of [true, false]) {
  const options = element('optgroup');
  options.label = management ? '权限管理与受控运维' : '业务用权示例';
  for (const [code, record] of Object.entries(catalog.records).sort(([a], [b]) => a.localeCompare(b, 'en'))) {
    if (record.management === management) options.append(new Option(code + '　' + record.title, code));
  }
  $('record').append(options);
}
$('query').addEventListener('input', event => navigate({...filters, q: event.target.value}));
$('journey').addEventListener('change', event => navigate({path: event.target.value}));
$('record').addEventListener('change', event => navigate({review: event.target.value}));
$('reset').addEventListener('click', () => { navigate({}); $('query').focus(); });
$('compare').addEventListener('change', compare);
$('scale').addEventListener('click', () => setScale($('scale').getAttribute('aria-pressed') !== 'true'));
$('prev').addEventListener('click', () => step(-1));
$('next').addEventListener('click', () => step(1));
$('close').addEventListener('click', closeViewer);
viewer.addEventListener('cancel', event => { event.preventDefault(); closeViewer(); });
viewer.addEventListener('keydown', event => {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || event.target.closest('select, .image-area, details')) return;
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
    event.preventDefault();
    step(event.key === 'ArrowRight' ? 1 : -1);
  }
});
document.addEventListener('click', event => {
  const a = event.target.closest('a[data-image]');
  if (!a || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  opener = a;
  // The overview is available even when the current list is filtered.
  const context = a.classList.contains('map') && !sequence.includes(a.dataset.image) ? {} : filters;
  navigate({...context, image: a.dataset.image}, {fromGallery: true}, true);
});
window.addEventListener('hashchange', sync);
sync();
