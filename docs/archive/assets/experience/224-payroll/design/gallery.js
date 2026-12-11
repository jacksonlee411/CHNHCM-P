const data = JSON.parse(document.querySelector('#atlas').textContent);
const byId = new Map(data.pages.map(p => [p.id, p]));
const $ = selector => document.querySelector(selector);
const dialog = $('#viewer');
const cards = [...document.querySelectorAll('.card')];
let sequence = data.pages.map(p => p.id);
let current = '';
let opener;
const textNode = (tag, value) => Object.assign(document.createElement(tag), {textContent:value});
function makeLink(label, href) {
  const link = textNode('a', label);
  link.href = href;
  return link;
}
function filterCards() {
  const stage = $('#stage').value;
  const path = data.journeys.find(p => p.key === $('#path').value);
  const words = $('#search').value.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  const allowed = new Set(data.pages.filter(p => (!stage || p.id.startsWith(stage)) && words.every(w => p.terms.includes(w))).map(p => p.id));
  sequence = (path ? path.pages : data.pages.map(p => p.id)).filter(id => allowed.has(id));
  const visible = new Set(sequence);
  for (const c of cards) c.hidden = !visible.has(c.dataset.id);
  for (const section of document.querySelectorAll('.chapter')) section.hidden = !section.querySelector('.card:not([hidden])');
  $('#report').textContent = '显示 ' + sequence.length + ' / ' + data.pages.length + ' 张页面原型';
  $('#empty').hidden = sequence.length > 0;
  const box = $('#pathbox');
  box.replaceChildren();
  box.hidden = !path;
  if (path) {
    box.append(textNode('p',path.description));
    for (const id of sequence) {
      const a = makeLink(id + ' ' + byId.get(id).title,'screens/' + id + '.png');
      a.dataset.id = id;
      box.append(a);
    }
  }
}
for (const id of ['#stage','#path','#search']) $(id).addEventListener(id === '#search' ? 'input' : 'change',filterCards);
$('#reset').addEventListener('click',() => {
  for (const id of ['#stage','#path','#search']) $(id).value = '';
  filterCards();
  $('#search').focus();
});
function imageScale(original) {
  $('.imagearea').classList.toggle('original',original);
  $('#scale').setAttribute('aria-pressed',String(original));
  $('#scale').textContent = original ? '适应宽度' : '原图大小';
}
function display(id) {
  const p = byId.get(id);
  if (!p) {
    if (dialog.open) dialog.close();
    current = '';
    return;
  }
  current = id;
  const pos = sequence.indexOf(id);
  $('#prev').disabled = pos <= 0;
  $('#next').disabled = pos < 0 || pos === sequence.length - 1;
  $('#vtitle').textContent = id + '　' + p.title;
  $('#fullimage').src = 'screens/' + id + '.png';
  $('#fullimage').alt = p.title + '。' + p.task;
  $('#png').href = 'screens/' + id + '.png';
  $('#role').textContent = p.role + '　·　' + p.menu;
  $('#task').textContent = p.task;
  $('#note').textContent = p.note;
  $('#refs').replaceChildren(...p.refs.map(key => {
    const r = data.references[key];
    const li = document.createElement('li');
    li.append(r.url ? makeLink(r.component,r.url) : document.createTextNode(r.component));
    li.append('　' + r.meaning + '　·　' + r.source + (r.observed ? ' / ' + r.observed : ''));
    return li;
  }));
  $('#contracts').replaceChildren(...p.blueprints.map(([label,file]) => makeLink(label,'../../../../' + file)));
  imageScale(false);
  if (!dialog.open) {
    dialog.showModal();
    $('#close').focus();
  }
  dialog.scrollTop = 0;
}
function go(id) {
  if (location.hash.slice(1) !== id) location.hash = id;
  else display(id);
}
function step(direction) {
  const index = sequence.indexOf(current);
  if (index >= 0 && sequence[index + direction]) go(sequence[index + direction]);
}
function dismiss() {
  if (!dialog.open) return;
  history.replaceState(null,'',location.pathname + location.search);
  display('');
  const target = opener && !opener.closest('[hidden]') ? opener : cards.find(c => !c.hidden);
  if (target) target.focus({preventScroll:true});
}
document.addEventListener('click',e => {
  const a = e.target.closest('a[data-id]');
  if (!a || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  opener = a;
  go(a.dataset.id);
});
$('#close').addEventListener('click',dismiss);
dialog.addEventListener('cancel',e => { e.preventDefault(); dismiss(); });
$('#prev').addEventListener('click',() => step(-1));
$('#next').addEventListener('click',() => step(1));
$('#scale').addEventListener('click',() => imageScale(!$('.imagearea').classList.contains('original')));
dialog.addEventListener('keydown',e => {
  if (e.ctrlKey || e.metaKey || e.altKey || $('.imagearea').classList.contains('original')) return;
  if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {e.preventDefault();step(e.key === 'ArrowLeft' ? -1 : 1);}
});
window.addEventListener('hashchange',() => display(location.hash.slice(1)));
filterCards();
display(location.hash.slice(1));
