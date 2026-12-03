import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import { readFile, writeFile } from 'node:fs/promises';
import { chromium, expect } from '@playwright/test';
import { nativeZoomBrowser } from '../../../../tests/e2e/native-zoom-support.ts';

const prototype = new URL('../../../specs/m09/prototype/compensation-configuration.html', import.meta.url);
const html = await readFile(prototype);
const scenarios = [];
const errors = [];
const adminRoutes = new Set(['plans']);
const browser = await chromium.launch();
const link = (p, name) => p.getByRole('link', { name, exact: true });
const field = (p, name) => p.getByLabel(name, { exact: true });
async function choose(p, menu, name) {
  await p.locator(menu + ' summary').click();
  await p.locator(menu).getByRole('link', { name, exact: true }).click();
}
async function expectNoReason(p) {
  await expect(p.locator('.field').filter({hasText:/办理原因|变更原因/})).toHaveCount(0);
}
try {
  const p = await browser.newPage({ viewport: { width: 1440, height: 900 }, locale:'zh-CN' });
  p.on('pageerror', e => errors.push(e.message));
  p.on('request', r => { if (!r.url().startsWith('file:')) errors.push(r.url()); });
  await p.goto(prototype.href);
  await expect(p.getByRole('row').filter({hasText:'MGT-Y'}).getByRole('cell',{name:'适用',exact:true})).toBeVisible();
  await link(p,'新建').click();
  await expect(field(p,'生效日期')).toHaveValue('1900-01-01');
  await expect(field(p,'制度适用末日')).toHaveValue('');
  await expectNoReason(p);
  await field(p,'制度适用末日').fill('2027-01-09');
  p.once('dialog', d=>d.dismiss());
  await link(p,'取消').click();
  await expect(field(p,'制度适用末日')).toHaveValue('2027-01-09');
  p.once('dialog', d=>d.accept());
  await link(p,'取消').click();
  await expect(link(p,'新建')).toBeFocused();
  scenarios.push('新计划的默认起日、可选末日、无通用原因及放弃或保留草稿');

  await choose(p,'#settings','职级薪酬标准');
  await link(p,'新建').click();
  await expectNoReason(p);
  await expect(field(p,'制度适用末日')).toHaveValue('');
  await field(p,'标准形式').focus();
  await field(p,'标准形式').selectOption('定额');
  await field(p,'金额').fill('0');
  await field(p,'标准形式').focus();
  p.once('dialog', d=>d.dismiss());
  await field(p,'标准形式').selectOption('薪带');
  await expect(field(p,'金额')).toHaveValue('0');
  p.once('dialog', d=>d.accept());
  await field(p,'标准形式').selectOption('薪带');
  for (const name of ['下限','指导值','上限']) await expect(field(p,name)).toBeVisible();
  await expect(field(p,'金额')).toHaveCount(0);
  await link(p,'取消').click();
  scenarios.push('去除办理原因后定额和薪带可双向切换，显式零受离开保护');

  await choose(p,'#settings','薪酬计划');
  await link(p,'管理人员年薪计划').click();
  await expect(p.locator('main')).toContainText('2027-01-01 至 2027-12-31');
  await link(p,'更正记录').click();
  await expect(field(p,'制度适用末日')).toHaveValue('2027-12-31');
  await link(p,'取消').click();
  await link(p,'P5 · 年薪定额').click();
  await link(p,'更正记录').click();
  await expect(field(p,'生效日期')).toBeEditable();
  await field(p,'制度适用末日').fill('2027-12-31');
  await link(p,'查看保存结果样例').click();
  await expect(p.locator('main')).toContainText('2027-01-01 至 2027-12-31');
  await link(p,'更正记录').click();
  await expect(field(p,'制度适用末日')).toHaveValue('2027-12-31');
  await link(p,'取消').click();
  await link(p,'新增记录').click();
  await expect(field(p,'生效日期')).toHaveValue('2028-04-01');
  await expect(field(p,'制度适用末日')).toHaveValue('');
  await link(p,'查看保存结果样例').click();
  await expect(p.getByRole('row').filter({hasText:'2028-01-01 至 2028-03-31'})).toContainText('没有适用版本');
  await link(p,'查看 2028-01-01 的适用标准').click();
  await expect(p.locator('main')).toContainText('该日没有适用版本');
  await link(p,'返回原计划').click();
  await expect(link(p,'P5 · 年薪定额')).toBeFocused();
  scenarios.push('从管理年薪计划核对引用末日，到年标更正同一末日、新增独立后继、查询空档并返回原计划');

  await choose(p,'#settings','职级薪酬标准');
  await link(p,'P5 月薪标准').click();
  await expect(link(p,'删除记录')).toHaveCount(0);
  await link(p,'更正记录').click();
  await field(p,'制度适用末日').fill('2027-06-30');
  await link(p,'查看保存结果样例').click();
  await expect(p.getByRole('alert')).toContainText('仍有薪酬计划');
  await expect(p.locator('main')).not.toContainText(/OPS-M|PRO-M|运营人员月薪计划/);
  await expect(field(p,'制度适用末日')).toHaveValue('2027-06-30');
  scenarios.push('薪标缩期遭拒时显示统一反馈和输入，首条无删除入口');

  for (const kind of ['rate','plan']) {
    const isRate = kind==='rate';
    const target = isRate?'七月薪标':'十月计划';
    for (const gap of [false,true]) {
      if (gap) {
        await choose(p,'.samples','删除'+target+' · 前版已到期');
        if (isRate) {
          await link(p,'2027-01-01').click();
          await expect(p.getByText('制度适用末日',{exact:true}).locator('..')).toContainText('2027-06-30');
          await link(p,'2027-07-01').click();
        } else {
          await link(p,'P5 · 月薪薪带').click();
          await link(p,'删除记录').click();
          await expect(p.locator('main')).toContainText('2027-01-01 版本接管');
          await link(p,'取消').click();
          await link(p,'返回专业人员月薪计划').click();
          await expect(link(p,'P5 · 月薪薪带')).toBeFocused();
        }
      } else if (isRate) {
        await choose(p,'#settings','职级薪酬标准');
        await link(p,'P5 月薪标准').click();
        await link(p,'新增记录').click();
        await link(p,'查看保存结果样例').click();
      } else {
        await choose(p,'#settings','薪酬计划');
        await link(p,'专业人员月薪计划').click();
        await expect(link(p,'删除记录')).toHaveCount(0);
        await link(p,'新增记录').click();
        await link(p,'查看保存结果样例').click();
      }
      await link(p,'删除记录').click();
      const outcome = gap ? '该日没有适用版本' : '2027-01-01 版本接管';
      await expect(p.locator('main')).toContainText(outcome);
      await link(p,'取消').click();
      await expect(link(p,'删除记录')).toBeFocused();
      await link(p,'删除记录').press('Enter');
      await link(p,'确认删除').press('Enter');
      await expect(p.locator('main')).toContainText(outcome);
      await expect(p.locator('main')).toContainText((isRate?'2027-07-01':'2027-10-01')+' · 修订 1');
      await link(p,'查看被删原件').click();
      await expect(p.locator('.strip')).toContainText('只读历史');
      await expect(p.locator('main')).toContainText(isRate?'16,000.00':'350.00 元/月');
      await link(p,'返回删除结果').click();
      await expect(link(p,'查看被删原件')).toBeFocused();
      if (gap) await expect(link(p,'查看原日适用版本')).toHaveCount(0);
      else {
        await link(p,'查看原日适用版本').click();
        await expect(p.locator('main')).toContainText(isRate?'15,000.00':'300.00 元/月');
        await link(p,'返回删除结果').click();
      }
      scenarios.push(target+'删除的预览、取消、回执、原件及'+(gap?'前版自身到期':'原日接管'));
    }
  }
  await choose(p,'.samples','薪酬只读');
  await p.goto(prototype.href+'#annual-ended');
  await expect(p.locator('main')).toContainText('2027-12-31');
  await expect(link(p,'更正记录')).toHaveCount(0);
  for (const hash of ['#delete-plan-receipt','#delete-rate-original','#annual-renew','#rate-blocked']) {
    await p.goto(prototype.href+hash);
    await expect(p.locator('h1')).toHaveText('资料不可用');
    await expect(p.locator('main')).not.toContainText(/16,000|180,000|350\.00/);
  }
  scenarios.push('只读用户可查制度期间，维护、被删原件和本人回执旧链接按角色限制');

  const admin = await browser.newPage({ viewport: {width:1440,height:900} });
  admin.on('pageerror', e=>errors.push(e.message));
  for (const route of adminRoutes) {
    await admin.goto(prototype.href+'#'+route);
    await expect(admin.locator('main')).toHaveAttribute('data-route',route);
    assert.notEqual(await admin.locator('h1').innerText(),'资料不可用',route);
    const targets = await admin.locator('a[href^="#"]').evaluateAll(links=>links.map(a=>a.hash.slice(1)));
    for (const target of targets) {
      if (!['reader','unavailable'].includes(target)) adminRoutes.add(target);
    }
  }
} finally { await browser.close(); }

const server = createServer((_,res)=>{res.setHeader('Content-Type','text/html;charset=utf-8');res.end(html);});
await new Promise(done=>server.listen(0,'127.0.0.1',done));
let native;
try {
  native = await nativeZoomBrowser();
  const p = native.page;
  p.on('pageerror',e=>errors.push(e.message));
  await p.goto('http://127.0.0.1:'+server.address().port+'/');
  await native.setZoom(2);
  await choose(p,'.samples','年标到期与后续版本');
  await field(p,'制度适用末日').focus();
  await p.keyboard.press('Tab');
  await expect(field(p,'金额')).toBeFocused();
  await p.keyboard.press('Shift+Tab');
  await expect(field(p,'制度适用末日')).toBeFocused();
  await choose(p,'.samples','删除七月薪标 · 前版已到期');
  await link(p,'删除记录').press('Enter');
  await link(p,'确认删除').focus();
  await expect(link(p,'确认删除')).toBeInViewport();
  await p.keyboard.press('Enter');
  await expect(p.locator('main')).toContainText('该日没有适用版本');
  assert.deepEqual(await p.evaluate(()=>[innerWidth,innerHeight,devicePixelRatio]),[640,450,2]);
  assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  scenarios.push('原生 200% 表单末项、Tab 与 Shift+Tab、键盘确认删除和结果');
} finally {
  try { if(native) await native.close(); }
  finally { await new Promise(done=>server.close(done)); }
}
assert.deepEqual(errors,[]);
if(process.argv[2]) await writeFile(process.argv[2],JSON.stringify({
  prototypeSHA256:createHash('sha256').update(html).digest('hex'),desktop:[1440,900,1],native200:[640,450,2],
  adminRoutes:adminRoutes.size,scenarios,errors
},null,2)+'\n');
console.log('212 可点击原型通过 '+scenarios.length+' 组走查，'+adminRoutes.size+' 个管理员页面及来路组合可达。');
