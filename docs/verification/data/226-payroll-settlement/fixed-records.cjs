// Capture the original owners' HTTP receipts and desktop bookmarks around an upgrade.
const { chromium, expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const { createHash } = require('node:crypto');
const { resolve } = require('node:path');
const [stage, work] = process.argv.slice(2);
if (!['before','after'].includes(stage) || !work || resolve(work).startsWith(process.cwd()+'/')) throw Error('请选择仓外私有备份目录');
const file = resolve(work,'old-payroll-http.json');
const origin = 'http://127.0.0.1:4380';
const con=JSON.parse(execFileSync('python3',['scripts/local-bu.py','connection'],{encoding:'utf8'}));
if(con.profile!=='default' || con.webOrigin!==origin || con.project!=='chnhcm-bu-b788c5a1e515')throw Error('请核实 C 树固定实例');
execFileSync('python3',['scripts/local-bu.py','verify','--origin',origin],{stdio:'ignore'});
const sql = "SELECT json_agg(json_build_object('owner',p.login,'id',t.id,'assignment',t.assignment_id,'period',t.period_id,'request',t.request_id,'gross',t.result->>'gross') ORDER BY t.id) FROM payroll.trial t JOIN access.principal p ON (p.instance_id,p.principal_id)=(t.instance_id,t.subject_id)";
const prior = stage==='after' ? JSON.parse(fs.readFileSync(file)) : null;
const rows=prior?.rows ?? JSON.parse(execFileSync('docker',['exec',con.project+'-postgres-1','psql','-XAtq','-U','postgres','-d','chnhcm','-c',sql],{encoding:'utf8'}));
function stable(v){ return v && typeof v==='object' ? Array.isArray(v)?v.map(stable):Object.fromEntries(Object.keys(v).sort().map(k=>[k,stable(v[k])])) : v; }
const digest = v=>createHash('sha256').update(JSON.stringify(stable(v))).digest('hex');
(async()=>{
 const browser=await chromium.launch(),digests={};
 try{
  for(const owner of new Set(rows.map(r=>r.owner))){
   const ctx=await browser.newContext({baseURL:origin,viewport:{width:1440,height:900}});
   try{
    const page=await ctx.newPage();
    await page.goto('/');
    await page.getByLabel('登录名').fill(owner);
    await page.getByLabel('密码').fill('admin1234567');
    await page.getByRole('button',{name:'登录',exact:true}).click();
    await page.getByRole('button',{name:'退出'}).waitFor();
    for(const row of rows.filter(r=>r.owner===owner)){
      const get=async path=>{
        const response=await page.request.get('/api/v1/payroll/'+path);
        expect(response.status(),path).toBe(200);
        return response.json();
      };
      const t=await get('trials/'+row.id), receipt=await get('trial-receipts/'+row.request);
      expect(t.id).toBe(row.id);expect(t.gross).toBe(row.gross);expect(receipt.id).toBe(t.id);
      // Current eligibility can change. Immutable lines, amounts and original links must agree.
      const facts=v=>({id:v.id,gross:v.gross,lines:v.lines,calendar:v.calendar,request:v.submissionId});
      expect(facts(t)).toEqual(facts(receipt));digests[row.id]=digest(facts(t));
      await page.goto('/payroll/workbench?'+new URLSearchParams({period:row.period,assignment:row.assignment,trial:row.id}));
      await expect(page.getByRole('heading',{name:'试算结果'})).toBeVisible({timeout:25000});
      await expect(page.getByText(Number(t.gross).toLocaleString('en-US',{minimumFractionDigits:2})+' 元',{exact:true}).first()).toBeVisible();
    }
   } finally {await ctx.close();}
  }
  if(prior)expect(digests).toEqual(prior.digests);
  else fs.writeFileSync(file,JSON.stringify({rows,digests}),{flag:'wx',mode:0o600});
  console.log(JSON.stringify({stage,origin,bookmarks:rows.length,receipts:rows.length,digest:digest(digests)}));
 }finally{await browser.close();}
})().catch(e=>{console.error(e.message);process.exitCode=1;});
