import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import { readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from '@playwright/test';
import { nativeZoomBrowser } from '../../../../../tests/e2e/native-zoom-support.ts';
import * as current from './atlas.mjs';

const [stage, output] = process.argv.slice(2);
assert(/^[A-G]$/.test(stage), '用法：node review-stage.mjs A [结果文件]');
const { design, folder, repo } = current;
const baseline = process.env.ATLAS_DESIGN_BASELINE;
const { pages, screen } = baseline ? await import(pathToFileURL(resolve(baseline,'atlas.mjs'))) : current;
const original = baseline && JSON.parse(await readFile(resolve(repo,'docs/verification/data/224-payroll-prototype-rounds/initial.json'),'utf8'));
const criteria = JSON.parse(await readFile(resolve(design,'checkpoints.json'),'utf8'))[stage];
const designs = pages.filter(p=>p.id.startsWith(stage));
const timestamp = new Date().toISOString();
const results = [];
const hash = data => createHash('sha256').update(data).digest('hex');
const server = createServer((_,res) => {res.setHeader('Content-Type','text/html;charset=utf-8');res.end('<!doctype html><title>原型视口</title>');});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
let browser, native;
try {
  browser = await chromium.launch();
  const normal = await browser.newPage({viewport:{width:1440,height:900},deviceScaleFactor:1,locale:'zh-CN'});
  native = await nativeZoomBrowser();
  const zoom = native.page;
  await zoom.goto('http://127.0.0.1:'+server.address().port);
  await native.setZoom(2);
  for (const id of [...new Set([...Object.keys(criteria),...designs.map(p=>p.id)])].sort()) {
    const p = designs.find(x=>x.id===id), c = criteria[id], row = {id,checks:0,issues:[]};
    results.push(row);
    const check = (ok,message) => {row.checks++; if(!ok) row.issues.push(message);};
    check(Boolean(p),'缺少单独的页面或状态图');
    check(Boolean(c),'缺少逐图业务预期');
    if (!p || !c) continue;
    const html = screen(p);
    await normal.setContent(html);
    await normal.evaluate(()=>document.fonts.ready);
    const dom = await normal.evaluate(()=>{
      const vals = [...document.querySelectorAll('input,select,textarea')].map(e=>e.value);
      const buttons = [...document.querySelectorAll('button')].map(e=>({label:e.textContent.trim(),disabled:e.disabled}));
      const fields = [...document.querySelectorAll('input,textarea,select')].filter(e=>!e.disabled && !e.readOnly).map(e=>e.getAttribute('aria-label'));
      const choices = Object.fromEntries([...document.querySelectorAll('select')].map(el => [
        el.getAttribute('aria-label'), [...el.options].map(option => option.value)
      ]));
      const rows = [...document.querySelectorAll('tbody tr')].map(r=>[...r.cells].map(td=>td.innerText+' '+[...td.querySelectorAll('input,select')].map(e=>e.value).join(' ')).join(' / '));
      const nodes = [...document.querySelectorAll('.heading,.tabs,.dateaxis,.querybar,.section,.notice,.metrics,.steps,.dialogbox')];
      const outside = nodes.filter(e=>{const r=e.getBoundingClientRect();return r.bottom>900.5 || r.right>1440.5 || r.left<-.5;}).map(e=>e.tagName);
      const dates = [...document.querySelectorAll('.dateaxis button')].map(b=>b.textContent);
      const selectedDate = document.querySelector('.dateaxis [aria-current="date"]')?.textContent;
      return {text:document.body.innerText+'\n'+vals.join('\n'),buttons,fields,choices,rows,dates,selectedDate,outside,role:document.querySelector('.user').innerText};
    });
    for (const want of c.visible??[]) check(dom.text.includes(want),'画面缺少「'+want+'」');
    for (const want of c.absent??[]) check(!dom.text.includes(want),'画面误示「'+want+'」');
    for (const want of c.actions??[]) check(dom.buttons.some(b=>b.label===want&&!b.disabled),'缺可用动作「'+want+'」');
    for (const want of c.blocked??[]) check(dom.buttons.some(b=>b.label===want&&b.disabled),'应阻断动作「'+want+'」');
    for (const want of c.editable??[]) check(dom.fields.includes(want),'缺可编辑控件「'+want+'」');
    for (const want of c.readonly??[]) check(!dom.fields.includes(want),'应锁定「'+want+'」');
    for (const [label, allowed] of Object.entries(c.choices ?? {})) {
      check(JSON.stringify(dom.choices[label]) === JSON.stringify(allowed), '获权候选不符「'+label+'」');
    }
    for (const parts of c.rows??[]) check(dom.rows.some(r=>parts.every(v=>r.includes(v))),'同一行应含 '+parts.join(' / '));
    if (c.dates) check(JSON.stringify(dom.dates)===JSON.stringify(c.dates),'个人日期轴不符 '+dom.dates.join(','));
    if (c.selectedDate) check(dom.selectedDate===c.selectedDate,'选定的核定日期应为 '+c.selectedDate);
    if (c.role) check(c.role===dom.role,'角色应为「'+c.role+'」');
    check(!dom.outside.length,'桌面区域越界 '+dom.outside.join(','));
    const pngHash = hash(await normal.screenshot({animations:'disabled'}));
    const deliveredHash = original ? original.pages[id] : await readFile(resolve(folder,'screens',id+'.png')).then(hash,()=>null);
    check(deliveredHash===pngHash,'实际画面与交付 PNG 不一致');
    row.pngSHA256 = pngHash;
    await zoom.setContent(html);
    await zoom.evaluate(()=>document.fonts.ready);
    const dimensions=await zoom.evaluate(()=>[innerWidth,innerHeight,devicePixelRatio,document.documentElement.scrollWidth]);
    check(dimensions.join(',')==='640,450,2,640','200% 原生视口或横向宽度异常 '+dimensions.join(','));
    const modal = zoom.locator('.dialogbox');
    if (await modal.count()) {
      const buttons=modal.getByRole('button');
      await buttons.first().focus();
      for(let i=1;i<await buttons.count();i++) await zoom.keyboard.press('Tab');
      const reachable=await buttons.last().evaluate(e=>{
        const r=e.getBoundingClientRect();return document.activeElement===e && r.top>=0 && r.bottom<=innerHeight;
      });
      check(reachable,'200% 弹窗末个动作不可经键盘到达');
    } else {
      const main=zoom.locator('main');
      await main.focus();
      await zoom.keyboard.press('End');
      await zoom.waitForFunction(()=>{const m=document.querySelector('main');return m.scrollHeight-m.clientHeight-m.scrollTop<3;},null,{timeout:1000}).catch(()=>{});
      const size=await main.evaluate(m=>({viewport:m.clientHeight,scroll:m.scrollTop,remaining:m.scrollHeight-m.scrollTop-m.clientHeight}));
      check(size.viewport>45 && size.remaining<3,'200% 键盘 End 未到正文末项 '+JSON.stringify(size));
      row.zoomScroll = Math.round(size.scroll);
    }
  }
} finally {
  try {if (native) await native.close();if (browser) await browser.close();}
  finally {await new Promise(done=>server.close(done));}
}
const rep={stage,version:baseline?'initial':'working-drawing',recordedUTC:timestamp,viewport:[1440,900],native200:[640,450,2],pages:results.length,checks:results.reduce((n,r)=>n+r.checks,0),issues:results.reduce((n,r)=>n+r.issues.length,0),results};
if(output) await writeFile(output,JSON.stringify(rep,null,2)+'\n');
for(const r of results) if(r.issues.length)console.log(r.id+' '+r.issues.join(' | '));
console.log(stage+' · '+rep.pages+' 幅设计预期 · '+rep.checks+' 项逐图检查 · '+rep.issues+' 项不符');
if(rep.issues)process.exitCode=1;
