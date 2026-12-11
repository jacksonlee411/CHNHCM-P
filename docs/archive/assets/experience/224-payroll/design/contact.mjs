import { chromium } from '@playwright/test';
import { pathToFileURL } from 'node:url';
import { resolve } from 'node:path';
import { stages, folder, esc } from './atlas.mjs';

const [letter, destination] = process.argv.slice(2);
const stage = stages.find(s=>s.pages[0].id[0]===letter);
if (!stage || !destination) throw Error('用法：node contact.mjs 阶段 输出.png');
const browser=await chromium.launch();
try {
  const page=await browser.newPage({viewport:{width:1680,height:900},deviceScaleFactor:1,locale:'zh-CN'});
  await page.goto(pathToFileURL(resolve(folder,'index.html')).href);
  const tiles=stage.pages.map(p=>'<figure><figcaption>'+p.id+'　'+esc(p.title)+'</figcaption><img src="screens/'+p.id+'.png"></figure>').join('');
  await page.setContent('<!doctype html><meta charset="utf-8"><style>*{box-sizing:border-box}body{margin:0;background:#dce7e2;font:15px "Noto Sans CJK SC",sans-serif;color:#173e3a}h1{font-size:21px;margin:0;padding:10px 15px}main{display:grid;grid-template-columns:repeat(4,1fr);gap:5px}figure{margin:0;background:#fff}figcaption{padding:5px 9px}img{display:block;width:100%;height:auto}</style><h1>'+esc(stage.title)+'　·　'+stage.pages.length+' 张原型</h1><main>'+tiles+'</main>');
  await page.locator('img').evaluateAll(images=>Promise.all(images.map(i=>i.decode())));
  await page.locator('body').screenshot({path:destination});
} finally {await browser.close();}
