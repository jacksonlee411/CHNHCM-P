import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import { readFile, writeFile } from 'node:fs/promises';
import { chromium, expect } from '@playwright/test';
import { nativeZoomBrowser } from '../../../../tests/e2e/native-zoom-support.ts';

const prototype = new URL('../../../specs/m09/prototype/compensation-configuration.html', import.meta.url);
const html = await readFile(prototype);
const scenarios = [], errors = [];
const browser = await chromium.launch();
const link = (p,name) => p.locator('main').getByRole('link',{name,exact:true});
const button = (p,name) => p.getByRole('button',{name,exact:true});
const field = (p,name) => p.getByLabel(name,{exact:true});
const fact = (p,name) => p.locator('dt').getByText(name,{exact:true}).locator('..').locator('dd');
const item = (p,name) => p.locator('.composition').filter({has:p.getByRole('heading',{name,exact:true})});
async function menu(p,selector,name) {
  await p.locator(selector+' summary').click();
  await p.locator(selector).getByRole('link',{name,exact:true}).click();
}
async function watch(p) {
  p.on('pageerror',e=>errors.push(e.message));
  await p.goto(prototype.href);
}
async function deletionLog(p,ref) {
  await link(p,'变更日志').click();
  const row=p.getByRole('row').filter({hasText:'删除记录'});
  for (const expected of [ref,'周宁','2026-12-02 10:24:00']) await expect(row).toContainText(expected);
  await row.getByRole('link',{name:'查看被删原件'}).click();
  await expect(fact(p,'所选原件')).toHaveText(ref);
}
async function denyMissingBase(p) {
  await item(p,'基本工资').getByRole('button',{name:'移除此项'}).click();
  const base=field(p,'基准项');
  await expect(base).toHaveValue('');
  await expect(base).toHaveAttribute('aria-invalid','true');
  await expect(item(p,'目标绩效奖金').getByRole('alert')).toContainText('同一计划');
  await button(p,'保存计划').press('Enter');
  await expect(base).toBeFocused();
  await expect(p.locator('h1')).toHaveText('更正计划记录');
  await expect(field(p,'目标比例（%）')).toHaveValue('12.50');
}
try {
  const p=await browser.newPage({viewport:{width:1440,height:900}});
  await watch(p);
  await menu(p,'.samples','七月上限误录');
  await link(p,'删除记录').click();
  await expect(p.locator('main')).toContainText('16,500.00');
  await link(p,'取消').click();
  await link(p,'更正记录').click();
  await field(p,'上限').fill('16,000.00');
  await link(p,'查看保存结果样例').click();
  await link(p,'删除记录').press('Enter');
  await expect(p.locator('main')).toContainText('2027-07-01 · 修订 2');
  await link(p,'取消').click();
  await expect(link(p,'删除记录')).toBeFocused();
  await link(p,'删除记录').click();
  await link(p,'确认删除').click();
  await expect(p.locator('main')).toContainText('2027-01-01 版本接管');
  await deletionLog(p,'2027-07-01 · 修订 2');
  await expect(fact(p,'上限')).toHaveText('16,000.00');
  await link(p,'返回变更日志').click();
  await expect(link(p,'查看被删原件')).toBeFocused();
  await link(p,'查看新增时原件').click();
  await expect(fact(p,'上限')).toHaveText('16,500.00');
  await link(p,'返回变更日志').click();
  await link(p,'返回基本资料').click();
  await expect(fact(p,'上限')).toHaveText('15,000.00');
  await link(p,'返回列表').click();
  await link(p,'P5 月薪标准').click();
  await deletionLog(p,'2027-07-01 · 修订 2');
  scenarios.push('七月更正后删除修订 2，原日接管，列表再进日志分别查回 16,500 和 16,000');
  await menu(p,'#settings','薪酬计划');
  await link(p,'管理人员年薪计划').click();
  await link(p,'P5 · 年薪定额').click();
  await link(p,'更正记录').click();
  await field(p,'制度适用末日').fill('2027-12-31');
  await link(p,'查看保存结果样例').click();
  await link(p,'新增记录').click();
  await link(p,'查看保存结果样例').click();
  await link(p,'2027-01-01').click();
  await expect(link(p,'删除记录')).toHaveCount(0);
  await link(p,'2028-04-01').click();
  await link(p,'删除记录').click();
  await link(p,'取消').click();
  await expect(link(p,'删除记录')).toBeFocused();
  await link(p,'删除记录').click();
  await link(p,'确认删除').click();
  await expect(fact(p,'原日适用结果')).toContainText('该日没有适用版本，前版适用至 2027-12-31');
  await expect(link(p,'查看原日适用版本')).toHaveCount(0);
  await deletionLog(p,'2028-04-01 · 修订 1');
  await expect(fact(p,'定额')).toHaveText('180,000.00');
  scenarios.push('从管理计划进入年标，首条受保护，删除四月后继保留前版末日与真实空档');

  await menu(p,'.samples','删除十月计划 · 前版已到期');
  await link(p,'删除记录').click();
  await link(p,'确认删除').click();
  await link(p,'返回列表').click();
  await link(p,'专业人员月薪计划').click();
  await expect(fact(p,'原日适用结果')).toContainText('2027-08-31');
  await deletionLog(p,'2027-10-01 · 修订 1');
  await expect(fact(p,'计划编码')).toHaveText('PRO-M');
  await expect(fact(p,'排除成员')).toHaveText('外派未归、借调转出');
  await expect(fact(p,'适用对象')).toHaveText('甲公司 · 专业系列 · P5');
  await expect(p.getByRole('row').filter({hasText:'ALLOW'})).toContainText('350.00 元/月');
  await expect(p.getByRole('row').filter({hasText:'ALLOW'})).toContainText('津贴补贴');
  await expect(p.getByRole('row').filter({hasText:'BASIC'})).toContainText('元/月');
  await link(p,'2027-07-01 · 修订 1 · 查看薪带原件').click();
  await expect(fact(p,'上限')).toHaveText('16,000.00');
  await link(p,'返回计划原件').click();
  await expect(link(p,'2027-07-01 · 修订 1 · 查看薪带原件')).toBeFocused();
  await link(p,'返回变更日志').click();
  await expect(link(p,'查看被删原件')).toBeFocused();
  scenarios.push('十月误增计划删除后，由原日空档、日志、整版原件查到七月 BASIC 原薪带和 ALLOW');

  await menu(p,'#settings','薪酬计划');
  await link(p,'专业人员月薪计划').click();
  await link(p,'更正记录').click();
  await button(p,'移除借调转出').press('Enter');
  p.once('dialog',d=>d.accept());
  await link(p,'取消').click();
  await expect(link(p,'更正记录')).toBeFocused();
  await expect(fact(p,'排除成员')).toHaveText('外派未归、借调转出');
  await link(p,'更正记录').click();
  await button(p,'移除借调转出').click();
  await button(p,'保存计划').click();
  await expect(fact(p,'排除成员')).toHaveText('外派未归');
  await expect(fact(p,'项编码')).toHaveText(['BASIC','ALLOW']);
  await expect(fact(p,'金额')).toHaveText('300.00');
  await link(p,'查看办理前的整版计划').click();
  await expect(fact(p,'排除成员')).toHaveText('外派未归、借调转出');
  await expect(fact(p,'项编码')).toHaveText(['BASIC','ALLOW']);
  await link(p,'返回保存结果').click();
  await expect(link(p,'查看办理前的整版计划')).toBeFocused();
  await link(p,'返回列表').click();
  await link(p,'专业人员月薪计划').click();
  await expect(fact(p,'排除成员')).toHaveText('外派未归');
  scenarios.push('只移除一个排除成员，取消恢复两项，保存后保留另一成员、两项组成及办理前原范围');

  await menu(p,'#settings','薪酬计划');
  await link(p,'管理人员年薪计划').click();
  await link(p,'更正记录').click();
  await denyMissingBase(p);
  await button(p,'添加固定额组成项').click();
  const added=item(p,'新增组成项');
  await field(added,'名称').fill('固定年薪');
  await field(added,'项编码').fill('FIX');
  await field(added,'金额').fill('180000.00');
  await field(p,'基准项').selectOption({label:'FIX · 固定年薪'});
  await expect(p.getByRole('alert')).toHaveCount(0);
  await button(p,'保存计划').click();
  await expect(fact(p,'基准项')).toHaveText('FIX · 固定年薪');
  await expect(fact(p,'项编码')).toHaveText(['BONUS','FIX']);
  await link(p,'查看办理前的整版计划').click();
  await expect(fact(p,'基准项')).toHaveText('BASIC · 基本工资');
  scenarios.push('保留 BONUS 而移除 BASIC 时阻断保存，改选 FIX 后保存实际基准，原件仍指 BASIC');

  await menu(p,'.samples','管理人员年薪计划');
  await link(p,'更正记录').click();
  await button(p,'添加固定额组成项').click();
  const fixed=item(p,'新增组成项');
  await field(fixed,'名称').fill('固定年薪');
  await field(fixed,'项编码').fill('FIX');
  await field(fixed,'金额').fill('180000.00');
  await denyMissingBase(p);
  await item(p,'目标绩效奖金').getByRole('button',{name:'移除此项'}).click();
  await button(p,'保存计划').click();
  await expect(fact(p,'项编码')).toHaveText('FIX');
  await menu(p,'.samples','管理人员年薪计划');
  await link(p,'更正记录').click();
  await item(p,'基本工资').getByRole('button',{name:'移除此项'}).click();
  await item(p,'目标绩效奖金').getByRole('button',{name:'移除此项'}).click();
  await button(p,'保存计划').click();
  await expect(p.getByRole('alert')).toContainText('至少需要一项薪酬组成');
  await expect(button(p,'添加固定额组成项')).toBeFocused();
  p.once('dialog',d=>d.accept());
  await link(p,'取消').click();
  scenarios.push('移除已失去基准的奖金后可保存仍有固定额项的计划，整版删空时保留草稿');

  await menu(p,'.samples','计划跨过三月薪标空档');
  const grades=field(p,'职级及引用标准');
  for (const [i,grade] of ['P5 · 月薪薪带','P4 · 月薪薪带'].entries()) await expect(grades.nth(i)).toHaveValue(grade);
  await button(p,'保存计划').click();
  await expect(p.getByRole('alert')).toContainText('BASIC / P5 从 2027-03-01 至 2027-03-31');
  await expect(grades.first()).toBeFocused();
  await expect(grades.nth(1)).toHaveValue('P4 · 月薪薪带');
  await expect(field(p,'制度适用末日')).toHaveValue('2027-06-30');
  await field(p,'制度适用末日').fill('2027-02-28');
  await button(p,'保存计划').click();
  await expect(fact(p,'制度适用末日')).toHaveText('2027-02-28');
  await expect(fact(p,'职级及引用标准')).toHaveText(['P5 · 月薪薪带','P4 · 月薪薪带']);
  await menu(p,'.samples','计划跨过三月薪标空档');
  await link(p,'查看三月无缝续版样例').click();
  await button(p,'保存计划').click();
  await expect(fact(p,'制度适用末日')).toHaveText('2027-06-30');
  await expect(fact(p,'职级及引用标准')).toHaveText(['P5 · 月薪薪带','P4 · 月薪薪带']);
  scenarios.push('计划首日均覆盖，P5 三月断档时保留 P4 与草稿。缩短至二月或三月无缝换版可保存');

  for (const role of ['薪酬只读','仅有职级目录权']) {
    await menu(p,'.samples',role);
    for (const route of ['delete-corrected','delete-corrected-archived','delete-annual-log','delete-plan-logstandard','professional-saved','management-before']) {
      await p.goto(prototype.href+'#'+route);
      await expect(p.locator('h1')).toHaveText('资料不可用');
      await expect(p.locator('main')).not.toContainText(/16,000|180,000|350\.00|周宁|借调转出/);
    }
  }
  scenarios.push('两种受限角色直接打开删除、日志、历史及曾经生成的试填地址均按现权隔离');
} finally { await browser.close(); }

const server=createServer((_,res)=>{res.setHeader('Content-Type','text/html;charset=utf-8');res.end(html);});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
let native;
try {
  native=await nativeZoomBrowser();
  const p=native.page;
  p.on('pageerror',e=>errors.push(e.message));
  await p.goto('http://127.0.0.1:'+server.address().port);
  await native.setZoom(2);
  await menu(p,'.samples','计划跨过三月薪标空档');
  await button(p,'保存计划').press('Enter');
  await expect(field(p,'职级及引用标准').first()).toBeFocused();
  await expect(field(p,'职级及引用标准').first()).toBeInViewport();
  await p.keyboard.press('Tab');
  await expect(item(p,'基本工资').getByRole('button',{name:'移除此职级'}).first()).toBeFocused();
  assert.deepEqual(await p.evaluate(()=>[innerWidth,innerHeight,devicePixelRatio]),[640,450,2]);
  assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  scenarios.push('原生 200% 从保存以键盘定位 P5 的断档反馈，Tab 可继续办理，无页面横向溢出');
} finally {
  try { if (native) await native.close(); } finally { await new Promise(done=>server.close(done)); }
}
assert.deepEqual(errors,[]);
if (process.argv[2]) await writeFile(process.argv[2],JSON.stringify({
  prototypeSHA256:createHash('sha256').update(html).digest('hex'),desktop:[1440,900,1],native200:[640,450,2],scenarios,errors
},null,2)+'\n');
console.log('维护对齐通过 '+scenarios.length+' 组交互复验。');
