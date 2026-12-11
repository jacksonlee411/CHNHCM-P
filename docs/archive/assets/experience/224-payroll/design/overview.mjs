import { esc } from './atlas.mjs';

const lanes = [
  {name:'制度与核定',role:'薪酬管理员 · 人事经办人',color:'sage',cells:[
    ['职级薪标与计划','定义月薪带、年定额和组成项','A02 · A05'],
    ['任职定薪与待遇','按人或按任职核给，确定发薪任职','B02 · B29 · D40'],
    ['个人核定与下发','日常定薪、调薪和周期奖金共用个人决定','B08 · E10 · D03']]},
  {name:'周期与激励',role:'周期管理员 · 分配经理',color:'sand',cells:[
    ['资格与名单','按资格日建册，名单换版保留原行','E02 · E03 · E04'],
    ['建议与分配预算','采用原奖金目标，按拨付口径计算增资','E05 · E16 · E27'],
    ['工作表到个人授予','预占转正式，查回奖金或后继月薪','E23 · E14 · E30']]},
  {name:'工资配置',role:'工资配置管理员',color:'aqua',cells:[
    ['工资项目与处理列表','设置收入、扣减、换算、规则顺序','C04 · C05 · C13'],
    ['建立共享对应','按组成项和用途配置生效期间','C06 · C07'],
    ['归组与工资日历','主岗与兼岗分别选组，各用本组日历','C03 · C25 · C26']]},
  {name:'工资核算',role:'工资核算员 · 员工',color:'aqua',cells:[
    ['采用与试算','取原核定、确认工时及完整日历','D01 · D03 · D06'],
    ['归集与封存','核对各任职、税和已采用的个人缴费','D10 · D11 · D24'],
    ['发布与追溯','逐项认定差额，发布替代工资单','D14 · D29 · D39']]},
  {name:'法定与福利',role:'税务 · 参缴 · 福利经办人',color:'sand',cells:[
    ['个税扣缴','政策与所得 → 评估 → 确认、申报及缴税','F03 · F04 · F07'],
    ['社保与公积金','核对应缴、实扣，按原实缴分配退款','F12 · F14 · F29'],
    ['企业福利','选项与参保 → 待遇 → 供应商费用及结算','F15 · F17 · F18']]},
  {name:'履行与入账',role:'支付经办人 · 财务经办人',color:'sage',cells:[
    ['净应付与付款指令','工资封存产生来源，资金按用途领取','G03 · G04'],
    ['逐行资金回执','处理部分、未知、退回并对账','G05 · G06 · G08'],
    ['人工成本与会计','依原成本分摊、过账、关账及更正','G09 · G11 · G13']]}
];
export function overviewPage() {
  return '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>薪酬与工资业务全图</title><style>' +
    '*{box-sizing:border-box}body{margin:0;width:1440px;height:900px;background:#f7f9f7;color:#193d3c;font:16px Inter,"Noto Sans CJK SC",sans-serif}header{height:157px;background:#104c49;color:white;padding:26px 56px}.top{font-size:15px;color:#bbe2d7}h1{font-size:40px;font-weight:600;letter-spacing:.055em;margin:6px 0}header p{margin:0;color:#e3f2ef;font-size:17px}main{padding:20px 48px}.lane{display:grid;grid-template-columns:207px repeat(3,minmax(0,1fr));margin-bottom:10px;border:1px solid #cddbd7;border-radius:7px;overflow:hidden;background:white;height:99px}.lane h2{font-size:20px;font-weight:650;margin:0 0 5px}.lane aside{padding:17px 18px;background:#e1eee6}.lane.sand aside{background:#f2eadb;color:#714e2c}.lane.aqua aside{background:#d6eceb;color:#105451}.lane aside span{font-size:12px}.cell{padding:10px 19px;position:relative;border-left:1px solid #dde5df}.cell strong,.cell span,.cell small{display:block}.cell strong{font-size:19px;font-weight:650}.cell span{font-size:14px;color:#475e5d;margin-top:3px}.cell small{font-size:12px;color:#557971;margin-top:4px;letter-spacing:.06em}footer{border-top:1px solid #cfddd7;margin:3px 49px 0;padding-top:12px;display:flex;justify-content:space-between;color:#48665f;font-size:14px}</style><body>' +
    '<header><div class="top">CHNHCM　/　薪酬与工资　/　设计图册 224</div><h1>薪酬与工资业务全图</h1><p>从制度和工资规则出发，沿个人决定查到工资、资金与会计原件。</p></header><main>' +
    lanes.map(l=>'<div class="lane '+ l.color +'"><aside><h2>'+esc(l.name)+'</h2><span>'+esc(l.role)+'</span></aside>'+l.cells.map(([title,detail,ids])=>'<div class="cell"><strong>'+esc(title)+'</strong><span>'+esc(detail)+'</span><small>'+esc(ids)+'</small></div>').join('')+'</div>').join('') +
    '</main><footer><span>周期授予进入个人核定。工资取用法定事实，税务、参缴、银行和财务各自保存原回执。</span><span>图号对应逐页原型</span></footer></body></html>';
}
