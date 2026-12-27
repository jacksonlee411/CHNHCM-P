import {chromium,expect} from '@playwright/test';
import {readFileSync} from 'node:fs';
const config=JSON.parse(readFileSync(0,'utf8'));
const origin=process.argv[2];
const browser=await chromium.launch({headless:true});
const page=await browser.newPage({viewport:{width:1440,height:900}});
page.setDefaultTimeout(35000);
const getButton=name=>page.getByRole('button',{name,exact:true});
const press=async locator=>locator.press('Enter');
const item=name=>page.getByRole('menuitem',{name,exact:true});
const save=()=>press(page.locator('button[type=submit][form=security-command-form]'));
const meet=async()=>expect((await page.request.post(new URL(config.cutoff,origin).href,{timeout:360000})).status()).toBe(204);
const response=()=>page.waitForResponse(r=>r.url().endsWith('/api/v1/access/commands')&&r.request().postDataJSON()?.operation==='grant.revoke');
let stage='登录';
try{
 await page.goto(origin);
 await page.getByLabel('登录名').fill('security');
 await page.getByLabel('密码').fill(config.password);
 await press(getButton('登录'));
 await expect(getButton('切换应用')).toBeVisible({timeout:30000});
 stage='打开授权';
 if(!new URL(page.url()).pathname.startsWith('/settings/')){
  await press(getButton('切换应用'));
  await press(item('设置'));
  await expect(page.getByRole('heading',{name:'业务单元',exact:true,level:1})).toBeVisible({timeout:20000});
 }
 await press(getButton('安全管理'));
 await press(item('授权'));
 stage='定位工资封存权限';
 await page.getByLabel('搜索登录名或显示名').fill('statutory331');
 await press(getButton('查询'));
 const user=page.getByRole('link',{name:'statutory331',exact:true});
 await press(user);
 const role=page.getByLabel('搜索角色或业务范围',{exact:true});
 await expect(role).toBeVisible();
 console.log('业务授予首屏',await page.locator('#security-page-count').allTextContents());
 await role.fill('工资封存');
 await press(page.getByRole('search',{name:'业务授予查询'}).getByRole('button',{name:'查询',exact:true}));
 const grant=page.getByRole('row').filter({hasText:'工资封存'}).filter({hasText:'本职'});
 const undo=grant.getByRole('button',{name:'撤销此份授予'});
 await expect(grant).toContainText('生效中',{timeout:30000});
 await press(undo);
 const closed=page.waitForResponse(r=>r.url().includes('/access/submissions/')&&r.url().endsWith('/resolve'),{timeout:50000});
 stage='保存撤权';
 const first=response();
 await meet();
 await save();
 const r=await first;
 expect(r.status()).toBe(503);
 const old=r.request().postDataJSON().requestId;
 console.log('经办人所在批正在封存，授权菜单首次撤销返回',r.status());
 const a=await closed;
 stage='确认原提交';
 console.log('查回原提交返回',a.status());
 expect(a.status()).toBe(200);
 expect(a.url().includes(old)).toBeTruthy();
 await expect(page.getByText('原提交未办理。',{exact:true})).toBeVisible({timeout:15000});
 console.log('原请求已关闭，页面提示原提交未办理');
 await meet();
 stage='封存完成后核对原授权';
 const retry=page.getByRole('alert').getByRole('button',{name:'重试',exact:true});
 await expect(grant.or(retry)).toBeVisible({timeout:30000});
 if(await retry.isVisible()){
   console.log('授权列表在封存等待中未刷新，按页内重试');
   await press(retry);
 }
 await expect(grant).toContainText('生效中',{timeout:15000});
 console.log('授权菜单查见原授予仍生效');
 stage='封存完成后重新发起撤权';
 await press(undo);
 const next=response();
 await save();
 const b=await next;
 expect(b.status()).toBe(200);
 expect(b.request().postDataJSON().requestId).not.toBe(old);
 await expect(grant).toContainText('已撤销',{timeout:20000});
 console.log('授权菜单重新提交，使用新号，授予已撤销');
}catch(e){
 console.log('授权菜单停止于',stage);
 console.log('授予分页',await page.locator('#security-page-count').allTextContents());

 console.log(e.name);
 process.exitCode=1;
}finally{await browser.close()}
