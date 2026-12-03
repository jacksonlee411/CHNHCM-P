import assert from 'node:assert/strict';
import { readFile, readdir, writeFile, access } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from '@playwright/test';
import { stages, pages, catalog, esc, folder, repo, design } from './atlas.mjs';
import { overviewPage } from './overview.mjs';

const coverage = JSON.parse(await readFile(resolve(design, 'coverage.json'), 'utf8'));
const css = await readFile(resolve(design, 'gallery.css'), 'utf8');
const js = await readFile(resolve(design, 'gallery.js'), 'utf8');
const labels = {
  periodAcceptance:'408 制度验收', gapAcceptance:'408 空档复验', writeDuty:'031 办理与保存预期', accessMatrix:'032 职责与现状', accessViews:'033 授权设计样例',
  plan:'212 配置页面', policy:'211 薪酬制度', term:'215 任职核定', original:'216 原件与采用',
  architecture:'220 总体架构', cycle:'222 周期及预算', adopt:'221 工资采用', roadmap:'223 路线图',
  pay:'M10 工资核算',tax:'M11 个税',social:'M12 参缴',benefit:'M13 福利',bank:'M14 支付',cost:'M15 成本',self:'M20 自助',ddd:'领域状态合同'
};
const ids = pages.map(p => p.id);
const allIds = new Set(ids);
assert.deepEqual(ids.slice().sort(), (await readdir(resolve(folder,'screens'))).map(name => name.replace(/\.png$/,'')).sort());
function assertIds(list) { for (const id of list) assert(allIds.has(id), '缺少原型 ' + id); }
for (const j of coverage.journeys) { assertIds(j.pages); assert.equal(new Set(j.pages).size,j.pages.length); }
const targets = JSON.parse(await readFile(resolve(repo,'docs/architecture/target/data/business-modules.json'),'utf8'));
for (const [module, entityMap] of Object.entries(coverage.entities)) {
  const expected = targets.find(m => m.id === module).entities.map(e => e[0]);
  assert.deepEqual(Object.keys(entityMap).sort(),expected.sort(),module + ' 目标对象');
  Object.values(entityMap).forEach(assertIds);
}
const criteriaDocs = [...new Set(['policy','term','cycle','adopt'].map(k => catalog.blueprints[k]))];
const criteria = (await Promise.all(criteriaDocs.map(f => readFile(resolve(repo,f),'utf8'))))
  .flatMap(doc => [...doc.matchAll(/<a id="(m(?:09|10))-ac-(\d{3})"/g)].map(m => m[1].toUpperCase()+'-'+m[2]));
assert.deepEqual(Object.keys(coverage.cases).sort(),criteria.sort());
for (const {pages:list} of Object.values(coverage.cases)) assertIds(list);
assert.deepEqual(coverage.adoption.flatMap(g => g.pages).sort(), ids.slice().sort());
for (const path of Object.values(catalog.blueprints)) await access(resolve(repo,path));
const notes = new Map(coverage.adoption.flatMap(g => g.pages.map(id => [id,g.note])));
const cataloguePages = pages.map(page => {
  const [menu,role,keys] = catalog.routes[page.route];
  const blueprints = [...keys.split(' '), ...(page.blueprints ?? [])].map(k => [labels[k],catalog.blueprints[k]]);
  assert(blueprints.every(([label,path]) => label && path));
  const terms = [page.id,page.title,page.context,role,menu,page.task,...page.references.map(k => {
    const r = catalog.references[k];
    return r.component + ' ' + r.meaning;
  })].join(' ').toLocaleLowerCase();
  return {id:page.id,title:page.title,task:page.task,menu,role,blueprints,refs:page.references,note:notes.get(page.id),terms};
});
const info = new Map(cataloguePages.map(p => [p.id,p]));
const pageCards = stages.map(({title,purpose,pages:list}) => '<section class="chapter"><h2>'+esc(title)+'<small>'+list.length+' 张</small></h2><p>'+esc(purpose)+'</p><div class="cards">'+list.map(p =>
  '<a class="card" data-id="'+p.id+'" href="screens/'+p.id+'.png"><img loading="lazy" width="1440" height="900" alt="" src="screens/'+p.id+'.png"><div class="cap"><strong><span class="id">'+p.id+'</span>'+esc(p.title)+'</strong><small>'+esc(info.get(p.id).role)+'</small></div></a>').join('')+'</div></section>').join('');
const payload = JSON.stringify({pages:cataloguePages,references:catalog.references,journeys:coverage.journeys}).replaceAll('<','\\u003c');
const index = '<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>薪酬与工资全流程原型图册</title><style>'+css+'</style></head><body><header><div class="mast"><strong>CHNHCM　／　产品设计</strong><nav><a href="payroll-atlas.pdf">完整 PDF</a><a href="../../../specs/m09/224-compensation-payroll-prototypes.md">设计依据与覆盖表</a></nav></div><div class="hero"><div><h1>薪酬与工资<br>全流程原型图册</h1><p>沿菜单查每个角色如何办理，或选一条业务路径，从上游决定追到工资和履行原件。</p><div class="herolinks"><a href="overview.png">打开业务全图</a><a href="../../../specs/m09/224-compensation-payroll-prototypes.md#hr-configuration">薪酬设置与日常办理</a><a href="../../../verification/224-payroll-policy-access.md">本版修订与复验</a><a data-id="C21" href="screens/C21.png">查看工资配置覆盖检查</a></div></div><a class="map" href="overview.png"><img src="overview.png" width="1440" height="900" alt="打开薪酬与工资业务全图"></a></div></header><main><div class="filters"><label class="search">查找原型<input id="search" type="search" placeholder="图号、任务、角色、菜单或组件"></label><label>业务部分<select id="stage"><option value="">全部七个部分</option>'+stages.map(s => '<option value="'+s.pages[0].id[0]+'">'+esc(s.title)+'</option>').join('')+'</select></label><label>按业务路径走查<select id="path"><option value="">全部页面</option>'+coverage.journeys.map(j => '<option value="'+j.key+'">'+esc(j.title)+'</option>').join('')+'</select></label><button id="reset">清除条件</button></div><div id="report" class="report" role="status"></div><div class="pathbox" id="pathbox" hidden></div><p id="empty" hidden>没有符合当前条件的原型。可更改关键词或清除条件。</p>'+pageCards+'<footer>设计稿 224　·　'+pages.length+' 张页面原型　·　按图号可与 PDF、逐页索引和合同对读</footer></main><dialog id="viewer" class="viewer" aria-labelledby="vtitle"><div class="viewerhead"><h2 id="vtitle"></h2><div class="vtools"><button id="prev">上一张</button><button id="next">下一张</button><button id="scale" aria-pressed="false">原图大小</button><a id="png" target="_blank" rel="noopener">打开 PNG</a><button id="close" autofocus>关闭</button></div></div><div class="imagearea" tabindex="0"><img id="fullimage" width="1440" height="900" alt=""></div><div class="vbody"><p id="role"></p><p id="task"></p><h3>行业页面与手册</h3><ul id="refs"></ul><p id="note"></p><h3>项目合同</h3><nav id="contracts"></nav></div></dialog><script type="application/json" id="atlas">'+payload+'</script><script>'+js+'</script></body></html>';
await writeFile(resolve(folder,'index.html'),index);
if (process.argv.includes('--index-only')) {
  console.log('已按当前办理路径生成离线图册入口');
  process.exit(0);
}
const browser = await chromium.launch();
try {
  const tab = await browser.newPage({viewport:{width:1440,height:900},deviceScaleFactor:1,locale:'zh-CN'});
  await tab.setContent(overviewPage());
  await tab.evaluate(() => document.fonts.ready);
  assert(await tab.locator('footer').evaluate(e => e.getBoundingClientRect().bottom <= 900),'业务全图超高');
  await tab.screenshot({path:resolve(folder,'overview.png')});
  // The local file origin allows the print layout to load the same PNGs as the offline gallery.
  await tab.goto(pathToFileURL(resolve(folder,'index.html')).href);
  const toc = stages.map((s,i) => {
    const first = s.pages[0].id;
    return '<tr><td><a href="#'+first+'">'+first[0]+'　'+esc(s.title)+'</a></td><td>'+esc(s.purpose)+'</td><td>'+s.pages.length+'</td><td>'+(3+stages.slice(0,i).reduce((sum,x)=>sum+x.pages.length,0))+'</td></tr>';
  }).join('');
  const paper = '<!doctype html><meta charset="utf-8"><html lang="zh-CN"><title>薪酬与工资全流程原型图册</title><style>@page{size:1440px 1000px;margin:0}*{box-sizing:border-box}body{margin:0;color:#203e3b;font:16px/1.4 "Noto Sans CJK SC",sans-serif;-webkit-print-color-adjust:exact;print-color-adjust:exact}.plate{height:998px;width:1440px;break-after:page;overflow:hidden}.plate:last-child{break-after:auto}.plate img{display:block;width:1440px;height:900px}.meta{height:96px;border-top:1px solid #cedbd5;padding:8px 34px;background:#f4f7f3}.meta h1{font-size:19px;margin:0 0 2px}.meta p{font-size:14px;margin:2px 0;color:#426055}.folio{float:right;font-size:13px}.toc{padding:34px 60px;background:#f8faf6}.toc h1{font-size:44px;margin:0 0 18px}.toc h2{font-size:22px}.toc a{color:#12635b}.toc table{border-collapse:collapse;width:100%;font-size:18px;background:white}.toc :is(th,td){text-align:left;border-bottom:1px solid #d3ded5;padding:8px 12px}.toc ol{columns:2;column-gap:50px}.toc li{break-inside:avoid;margin-bottom:5px}</style><body><article class="plate"><img src="overview.png"><div class="meta"><h1>薪酬与工资全流程原型图册</h1><p>CHNHCM-224　·　桌面页面与状态设计稿　·　'+pages.length+' 张页面原型　·　首页为业务全图</p></div></article><article class="plate toc"><h1>目录</h1><p>按职责查看七个业务部分，或沿业务路径从首图走查。每张图下方列出办理角色、任务及参照组件。</p><table><thead><tr><th>业务部分</th><th>范围</th><th>图数</th><th>起始页</th></tr></thead><tbody>'+toc+'</tbody></table><h2>业务路径</h2><ol>'+coverage.journeys.map(j=>'<li><a href="#'+j.pages[0]+'">'+esc(j.title)+'</a><br><small>'+j.pages.join(' → ')+'</small></li>').join('')+'</ol></article>'+pages.map((p,i)=>{
    const item=info.get(p.id);
    return '<article class="plate" id="'+p.id+'"><img src="screens/'+p.id+'.png"><div class="meta"><span class="folio">'+(i+3)+' / '+(pages.length+2)+'</span><h1>'+p.id+'　'+esc(p.title)+'</h1><p>'+esc(item.role)+'　·　'+esc(item.task)+'</p><p>'+p.references.map(k=>esc(catalog.references[k].component)).join('　/　')+'</p></div></article>';
  }).join('')+'</body></html>';
  await tab.setContent(paper, {waitUntil:'load',timeout:120000});
  await tab.evaluate(async () => {
    await document.fonts.ready;
    for (const img of document.images) {
      if (!img.complete || img.naturalWidth !== 1440 || img.naturalHeight !== 900) throw Error('打印原图未载入 ' + img.src);
    }
  });
  const clipped = await tab.locator('.plate').evaluateAll(sheets => sheets.flatMap((sheet,i) => {
    const bottom = sheet.getBoundingClientRect().bottom;
    const last = sheet.querySelector('.meta p:last-child') ?? sheet.querySelector('ol li:last-child');
    return !last || last.getBoundingClientRect().bottom > bottom + 1 ? [i + 1] : [];
  }));
  assert.deepEqual(clipped, [], '打印稿的目录或图注超出本页');
  const pdf = await tab.pdf({path:resolve(folder,'payroll-atlas.pdf'),preferCSSPageSize:true,printBackground:true,outline:true,timeout:120000});
  const count = (pdf.toString('latin1').match(/\/Type\s*\/Page\b/g)||[]).length;
  assert.equal(count,pages.length+2,'PDF 页数');
  console.log(pages.length+' 张原型、1 张业务全图、'+count+' 页 PDF、'+criteria.length+' 项场景、'+Object.values(coverage.entities).reduce((n,m)=>n+Object.keys(m).length,0)+' 组目标对象、'+coverage.journeys.length+' 条路径');
} finally { await browser.close(); }
