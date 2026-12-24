import { developmentRemount } from './payroll-receipt-support';
import { execFileSync } from 'node:child_process';
import { checkReturn as checkCatalogReturn, openRow as openCatalogRow } from './catalog-return';
import { randomUUID } from 'node:crypto';
import { request } from './dated-object-support';
import { bootstrap, login as securityLogin, loginName, requireTemporaryProfile } from './access-manager-support';
import { channel327 } from './payroll-channel327-support';
import { regular045, use045 } from './payroll045-support';
import { nativeTab, focusTab } from './payroll043-support';
import { postAwardFixture } from './compensation214-support';
import { database } from './community-list-support.mjs';
import type { Request, Route, TestInfo } from '@playwright/test';
import { writeFile } from 'node:fs/promises';
import { expect as baseExpect, test, type Page } from './fixtures';
import { signIn as login } from './hire-fixture';
import { deskRow, payrollMenu } from './payroll225-support';
import { select as chooseOption } from './payroll043-cases';
import { calibrateDesktopWindow, captureDesktopWindow, nativeZoomBrowser, native200Test } from './native-zoom-support';
import { catalog, openCatalog } from './catalog-support';

// A single choice can refresh several dependent originals in series.
const expect = baseExpect.configure({ timeout: 30_000 });
const link = (page: Page, name: string) => page.getByRole('link', { name, exact: true });
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });

// 045 uses F's synthetic enterprise and M09 setup, then exercises normal
// operator menus and real reads/writes. It is separate from the R07 dual-post
// case and from first initialization without fixture permissions.
async function regularMenu045(page: Page, group: '参缴' | '个税扣缴', label: string) {
  const drawer = button(page, '打开导航');
  if (await page.evaluate(() => innerWidth < 900)) await expect(drawer).toBeVisible();
  if (await drawer.isVisible()) {
    await drawer.click();
    const nav = page.locator('#navigation-drawer');
    for (const name of ['工资', group]) {
      const item = nav.getByRole('button', { name, exact: true });
      if (await item.getAttribute('aria-expanded') !== 'true') await item.click();
    }
    await nav.getByRole('button', { name: label, exact: true }).press('Enter');
  } else {
    if (!await button(page, group).isVisible()) {
      await button(page, '切换应用').click();
      await page.getByRole('menuitem', { name: '工资', exact: true }).click();
    }
    await button(page, group).click();
    const item = page.getByRole('menuitem', { name: label, exact: true });
    // Switching applications may have already opened this list. Its title
    // and loaded rows belong to the previous visit until navigation commits.
    if ((label === '税收身份' || label === '参保与缴存登记') && await item.getAttribute('aria-current') === 'page') {
      const list = page.getByRole('region', { name: label + '正文', exact: true });
      await expect(list).toHaveAttribute('data-page-scroll-ready', 'true');
      const entry = () => page.evaluate(() => window.history.state?.key);
      const previous = await entry();
      const path = '/api/v1' + new URL(page.url()).pathname;
      const [read] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === path),
        item.press('Enter'),
      ]);
      expect(read.status()).toBe(200);
      await expect.poll(entry).not.toBe(previous);
    } else {
      await item.press('Enter');
    }
  }
  await expect(page.getByRole('heading', { name: label, exact: true })).toBeVisible();
}

type FirstPay = Awaited<ReturnType<typeof regular045>>;
type Evidence = Record<string, string>;
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

// A period is shared across workers. Compare only this person's wages, this
// assignment's trial, and this operator's receipts within this instance.
function preparationFacts(s: FirstPay, e: Evidence, instance: string, subject: string) {
  const sql = database();
  const { personId, assignmentId, periodId } = s;
  for (const id of [instance, subject, personId, assignmentId, periodId, e.trial, e.proposal, e.proposalRevision,
    e.contribution, e.assessment, e.member, e['建立拟发清单'], e['执行试算'], e.prepare]) expect(id).toMatch(uuid);
  const tenant = "instance_id='" + instance + "'";
  const period = tenant + " AND period_id='" + periodId + "'";
  const person = period + " AND person_id='" + personId + "'";
  const post = period + " AND assignment_id='" + assignmentId + "'";
  const actor = tenant + " AND subject_id='" + subject + "'";
  const key = "request_id='" + e.prepare + "'";
  const plan = "request_id='" + e['建立拟发清单'] + "'";
  const settlement = "payroll.settlement_receipt WHERE " + actor;
  const regular = "payroll.regular_receipt WHERE " + actor;
  const snapshot = () => {
    const fields = {
      candidates: 'payroll.settlement_candidate WHERE ' + person,
      sealed: 'payroll.sealed_result WHERE ' + person,
      trials: 'payroll.trial WHERE ' + post,
      prepared: settlement + ' AND ' + key,
      otherSettlement: settlement + ' AND NOT ' + key,
      proposals: 'payroll.income_proposal WHERE ' + person,
      proposalReceipt: regular + ' AND ' + plan + " AND original_id='" + e.proposal + "' AND revision='" + e.proposalRevision + "'",
      otherRegular: regular + ' AND NOT ' + plan,
      usedTrial: 'payroll.income_trial WHERE ' + tenant + " AND assignment_id='" + assignmentId +
        "' AND proposal_id='" + e.proposal + "' AND trial_id='" + e.trial + "'",
      originalTrial: 'payroll.trial WHERE ' + post + " AND id='" + e.trial + "' AND subject_id='" + subject +
        "' AND request_id='" + e['执行试算'] + "'",
    };
    return JSON.parse(sql('SELECT json_build_object(' + Object.entries(fields)
      .map(([name, from]) => "'" + name + "', (SELECT count(*) FROM " + from + ')').join(',') + ')'));
  };
  const before = snapshot();
  expect(before).toMatchObject({ prepared: 0, proposalReceipt: 1, originalTrial: 1, usedTrial: 1 });
  const stages: Record<string, unknown> = { before };
  return (stage: string) => {
    expect(e.candidate).toMatch(uuid);
    const after = snapshot();
    expect(after, stage).toEqual({ ...before, candidates: before.candidates + 1, prepared: 1 });
    const candidate = "'" + e.candidate + "'";
    const facts = sql('SELECT (SELECT count(*) FROM ' + settlement + ' AND ' + key +
      ' AND candidate_response=' + candidate + " AND response_state='PENDING')," +
      '(SELECT count(*) FROM payroll.settlement_candidate WHERE ' + person + ' AND id=' + candidate + '),' +
      '(SELECT count(*) FROM payroll.regular_candidate WHERE ' + tenant + ' AND candidate_id=' + candidate +
      " AND proposal_id='" + e.proposal + "' AND proposal_revision='" + e.proposalRevision + "' AND tax_revision='" +
      e.assessment + "' AND tax_member='" + e.member + "' AND contribution_revision='" + e.contribution + "')," +
      '(SELECT count(*) FROM payroll.candidate_cancellation WHERE ' + tenant + ' AND id=' + candidate + ')');
    expect(facts, stage + ' 回执、原候选、采用关系和取消').toBe('1|1|1|0');
    stages[stage] = { ...after, facts };
    return stages;
  };
}

function deniedWage(reply: { status: number; body: unknown }, status: 403 | 404) {
  expect(reply.status).toBe(status);
  // No result fields, nested detail, integer cents or business IDs, even on errors.
  expect(reply.body).toEqual(status === 403
    ? { code: 'M10_FORBIDDEN', message: '当前权限不能查看或办理此项工资业务' }
    : { code: 'M10_UNAVAILABLE', message: '所选工资资料不可用' });
}

function periodRead(url: URL, desk: string, periodId: string, passive: boolean) {
  const query = url.searchParams;
  return url.pathname === desk && query.get('periodId') === periodId &&
    (passive ? query.size === 2 && query.get('passive') === 'true' : query.size === 1);
}

// A workspace denial alone can render the alert before the period read resolves.
async function deniedDesk(page: Page, desk: string, periodId: string, act: () => Promise<unknown>, passive = false) {
  const [response] = await Promise.all([
    page.waitForResponse(r => r.request().method() === 'GET' && periodRead(new URL(r.url()), desk, periodId, passive)),
    act(),
  ]);
  deniedWage({ status: response.status(), body: await response.json() }, 403);
  await page.evaluate(() => new Promise<void>(resolve =>
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  await expect(page.locator('#settlement-read-error')).toBeVisible();
  await expect(link(page, '准备正式封存')).toHaveCount(0);
  await expect(button(page, '准备正式封存')).toHaveCount(0);
  return response.status();
}

async function observeWithdrawal(page: Page, sensitive: string[]) {
  const back = button(page, '返回工资封存与更正');
  await back.focus();
  await expect(back).toBeFocused();
  await expect(back).toBeInViewport();
  return back.evaluateHandle((owner, values) => {
    const failures = new Set<string>();
    const inspect = (node: Node) => {
      const content = node instanceof Element ? node.outerHTML : node.textContent || '';
      if (values.some(value => content.includes(value))) failures.add('原号或金额');
      if (/已保存候选|生成待确认工资|按原请求重试|查看保存结果|查看工资原件|确认封存|更换拟发清单/.test(content))
        failures.add('结果、链接或操作');
    };
    const focus = () => { if (document.activeElement !== owner) failures.add('焦点'); };
    const observe = (records: MutationRecord[]) => {
      for (const record of records) {
        record.addedNodes.forEach(inspect);
        if (record.oldValue && values.some(v => record.oldValue!.includes(v))) failures.add('迟到原值');
      }
      inspect(document.body);
      focus();
    };
    const observer = new MutationObserver(observe);
    document.addEventListener('focusin', focus, true);
    observer.observe(document.body, { subtree: true, childList: true, characterDataOldValue: true, attributeOldValue: true });
    observe([]);
    return () => {
      observe(observer.takeRecords());
      observer.disconnect();
      document.removeEventListener('focusin', focus, true);
      return [...failures];
    };
  }, sensitive);
}

async function prepareOnce(page: Page, manager: Page, s: FirstPay, evidence: Evidence, info: TestInfo,
  width: number, late: boolean, capture: (id: string) => Promise<void>) {
  const { assignmentId, periodId, personId } = s;
  const desk = '/api/v1/payroll/assignments/' + assignmentId + '/settlement';
  const target = desk + '/prepare';
  const receipts = '/api/v1/payroll/command-receipts/';
  const { instanceId, subjectId } = (await request(page, 'GET', '/api/v1/session')).body;
  const reads = s.grants.payroll.filter(g => g.actions.includes('payroll.read') && g.targetId === assignmentId);
  expect(reads).toHaveLength(1);
  expect(reads[0].subject).toBe(subjectId);
  evidence.payrollSubject = subjectId;
  const command = { periodId, proposalId: evidence.proposal, proposalRevision: evidence.proposalRevision,
    assessmentRevision: evidence.assessment, memberId: evidence.member };
  const timeline: string[] = [];
  const sent = (req: Request) => {
    const url = new URL(req.url());
    if (req.method() === 'POST' && url.pathname.endsWith('/settlement/prepare'))
      timeline.push('POST ' + url.pathname + url.search + ' ' + req.headers()['idempotency-key']);
    if (url.pathname.startsWith(receipts)) timeline.push(req.method() + ' ' + url.pathname + url.search);
  };
  page.on('request', sent);
  const first = Promise.withResolvers<void>();
  const arrived = Promise.withResolvers<Request>();
  const release = Promise.withResolvers<void>();
  const delivered = Promise.withResolvers<{ error?: unknown }>();
  let snapshot: ReturnType<typeof preparationFacts>;
  let attempts = 0;
  const prepare = (url: URL) => url.pathname === target;
  const query = (url: URL) => url.pathname.startsWith(receipts);
  const send = async (route: Route) => {
    const req = route.request();
    const attempt = ++attempts;
    try {
      expect(req.method()).toBe('POST');
      expect(req.postDataJSON()).toEqual(command);
      const key = req.headers()['idempotency-key'];
      if (attempt === 1) {
        evidence.prepare = key;
        snapshot = preparationFacts(s, evidence, instanceId, subjectId);
      } else {
        expect(late && attempt === 2).toBe(true);
        expect(key).toBe(evidence.prepare);
      }
      const upstream = await route.fetch({ maxRedirects: 0 });
      expect(upstream.status()).toBe(200);
      const value = await upstream.json();
      expect(value).toMatchObject({ personId, periodId, state: 'PENDING',
        regular: { proposalId: evidence.proposal, proposalRevision: evidence.proposalRevision } });
      if (attempt === 1) {
        evidence.candidate = value.id;
        snapshot('committed');
        await route.abort('failed');
        first.resolve();
      } else {
        expect(value.id).toBe(evidence.candidate);
        snapshot('replayed');
        arrived.resolve(req);
        await release.promise;
        try {
          await route.fulfill({ response: upstream });
          delivered.resolve({});
        } catch (error) {
          delivered.resolve({ error });
          await route.abort('failed').catch(() => {});
        }
      }
    } catch (error) {
      if (attempt === 1) first.reject(error);
      else if (attempt === 2 && late) arrived.reject(error);
      else throw error;
      await route.abort('failed').catch(() => {});
    }
  };
  await page.route(prepare, send);
  await page.route(query, route => route.fulfill({ status: 503, json: { message: '暂不可查' } }), { times: 1 });
  const back = button(page, '返回工资封存与更正');
  const failure = page.locator('#settlement-read-error');
  const frames = () => page.evaluate(() => new Promise<void>(resolve =>
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  let other: Page | undefined;
  try {
    await button(page, '生成待确认工资').press('Enter');
    await first.promise;
    const post = 'POST ' + target + ' ' + evidence.prepare;
    const receipt = receipts + evidence.prepare;
    const get = 'GET ' + receipt;
    await expect(page.getByText('保存结果尚未确认，请按原请求查看。')).toBeVisible();
    await expect(button(page, '查看保存结果')).toBeEnabled();
    expect(timeline).toEqual([post, get]);
    if (!late) {
      const [read] = await Promise.all([
        page.waitForResponse(r => new URL(r.url()).pathname === receipt && r.request().method() === 'GET'),
        button(page, '查看保存结果').press('Enter'),
      ]);
      expect(read.status()).toBe(200);
      expect(await read.json()).toMatchObject({ requestId: evidence.prepare, action: 'prepare',
        original: { kind: 'candidate', id: evidence.candidate, revision: evidence.candidate } });
      await expect(page.getByText('已保存候选 · ' + evidence.candidate)).toBeVisible();
      expect(timeline).toEqual(await developmentRemount(page) ? [post, get, get, get] : [post, get, get]);
      evidence.verifiedPreparation = JSON.stringify(snapshot!('recovered'));
      evidence.recovery = JSON.stringify(timeline);
      return;
    }

    const retry = button(page, '按原请求重试准备正式封存');
    await back.press('Enter');
    await button(page, '留在此页').press('Enter');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(retry).toBeEnabled();
    await capture('准备待查');
    await retry.press('Enter');
    const held = await arrived.promise;
    expect(timeline).toEqual([post, get, post]);
    other = await nativeTab(page);
    await focusTab(other, page);
    const revokeRequest = randomUUID();
    await postAwardFixture(manager, 'access/commands', {
      instanceId, requestId: revokeRequest, operation: 'grant.revoke', subject: subjectId, id: reads[0].grant, revision: 1,
    });
    const [denied] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/payroll/workspace' &&
        r.request().method() === 'GET' && r.status() === 403),
      focusTab(page, other),
    ]);
    const sensitive = [personId, evidence.trial, evidence.prepare, evidence.candidate, evidence.proposal,
      evidence.proposalRevision, evidence.assessment, evidence.member, evidence.contribution, '8,000.00', '1,550.00', '6,450.00', '0.00 元'];
    deniedWage({ status: denied.status(), body: await denied.json() }, 403);
    await expect(failure).toBeVisible();
    deniedWage(await request(page, 'GET', desk + '?periodId=' + periodId), 403);
    const detector = await observeWithdrawal(page, sensitive);
    const finished = Promise.withResolvers<{ failed?: string }>();
    const onFinished = (req: Request) => { if (req === held) finished.resolve({}); };
    const onFailed = (req: Request) => {
      if (req === held) finished.resolve({ failed: req.failure()?.errorText || '准备响应未送达' });
    };
    page.on('requestfinished', onFinished);
    page.on('requestfailed', onFailed);
    try {
      release.resolve();
      const delivery = await delivered.promise;
      if ('error' in delivery) throw delivery.error;
      expect(await finished.promise).toEqual({});
      expect((await held.response())?.status()).toBe(200);
    } finally {
      page.off('requestfinished', onFinished);
      page.off('requestfailed', onFailed);
    }
    await frames();
    await expect(failure).toBeVisible();
    await expect(back).toBeFocused();
    await expect(retry).toHaveCount(0);
    await expect(link(page, '查看工资原件')).toHaveCount(0);
    await capture('撤读后迟到准备');
    snapshot!('withdrawn');
    expect(timeline).toEqual([post, get, post]);
    // The denial probes must reach the server, outside the fault injection.
    await page.unroute(prepare, send);
    const hidden = await request(page, 'GET', receipt);
    deniedWage(hidden, 404);
    const refused = await request(page, 'POST', target, command, evidence.prepare);
    deniedWage(refused, 403);
    const stages = snapshot!('refused');
    await frames();
    expect(await detector.evaluate(stop => stop())).toEqual([]);
    await expect(back).toBeFocused();
    await page.keyboard.press('Enter');
    const returned = await deniedDesk(page, desk, periodId, () => button(page, '离开此页').press('Enter'));
    await expect(page.getByRole('heading', { level: 1, name: '工资封存与更正', exact: true })).toBeVisible();
    await expect(page).toHaveURL(url => url.searchParams.get('assignment') === assignmentId &&
      url.searchParams.get('period') === periodId && url.searchParams.get('task') !== 'prepare');
    for (const id of sensitive) await expect(page.getByText(id, { exact: false })).toHaveCount(0);
    expect(timeline).toEqual([post, get, post, get, post]);
    const path = info.outputPath('040-prepare-replay-' + width + '.json');
    await writeFile(path, JSON.stringify({ ...evidence, instanceId, subjectId, personId, revokeRequest, command, stages,
      pageRequests: timeline.slice(0, 3), probes: timeline.slice(3), workspace: denied.status(),
      receipt: hidden.status, retry: refused.status, returned, viewport: await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]) }),
    { mode: 0o600 });
    await info.attach('040 原号准备重送与撤读', { path, contentType: 'application/json' });
  } finally {
    release.resolve();
    page.off('request', sent);
    await page.unroute(prepare, send);
    await other?.close();
  }
}


function netMenuTools(page: Page, evidence: Evidence, info: TestInfo, width: number, label: string) {
  const select = async (label: string, text: string) => {
    const results = page.getByRole('group', { name: label + '查询结果', exact: true });
    const row = results.getByRole('button').filter({ hasText: text });
    await expect(row).toHaveCount(1);
    await row.press('Enter');
  };
  const section = (name: string) => page.getByRole('heading', { name, exact: true })
    .locator('xpath=ancestor::section[1]');
  const field = (name: string, root = page.locator('.object-page')) => root.locator('.object-detail-field')
    .filter({ has: page.getByText(name, { exact: true }) }).locator('.object-field-value');
  const post = async (task: string, path: string) => {
    await expect(button(page, task)).toBeEnabled();
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/' + path),
      button(page, task).press('Enter'),
    ]);
    expect(response.status(), task).toBe(200);
    const key = response.request().headers()['idempotency-key'];
    expect(key).toMatch(/^[a-f0-9-]{36}$/);
    evidence[task] = key;
    return { result: await response.json(), sent: response.request().postDataJSON() };
  };
  const capture = async (id: string) => {
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
    const file = info.outputPath(id + '-' + width + '.png');
    await captureDesktopWindow(page, file, width, 900);
    await info.attach(label + ' ' + id, { path: file, contentType: 'image/png' });
  };
  return { select, section, field, post, capture };
}

async function firstPayMenu(page: Page, manager: Page, info: TestInfo, width: number, late: boolean) {
  const name = '原岗经办' + randomUUID().slice(0, 7);
  const s = await regular045(manager, page, name);
  const { assignmentId, periodId, plannedPaymentDate, month } = s;
  expect([month, plannedPaymentDate, s.accounts.length, s.enrollmentRevisions.length]).toEqual(['2025-07', '2025-07-25', 2, 5]);
  const evidence: Record<string, string> = { assignmentId, periodId, opening: s.openingRevision, ledger: s.ledgerId };
  const { select, section, field, post, capture } = netMenuTools(page, evidence, info, width, '040 上海单岗');
  const day = month + '-01';
  const choosePerson = async (tax: boolean) => {
    await select(tax ? '扣缴范围' : '经办账户', tax ? s.scopeId : '社保');
    await select('人员', name);
  };
  await regularMenu045(page, '参缴', '参缴义务');
  await page.getByLabel(/^业务日期/).fill(day);
  await choosePerson(false);
  await select('任职', assignmentId);
  await link(page, '查看任职参缴义务').press('Enter');
  await button(page, '选择参缴登记').press('Enter');
  await choosePerson(false);
  await select('承担任职', assignmentId);
  const due = [['养老保险', '800.00'], ['医疗保险', '200.00'], ['失业保险', '50.00'], ['工伤保险', '0.00'], ['住房公积金', '500.00']];
  for (const [kind] of due.slice(0, 4)) await select('参缴登记', kind);
  await button(page, '追加其他账户的登记').press('Enter');
  await select('其他经办账户', '公积金');
  await select('参缴登记', '住房公积金');
  const obligation = await post('核定参缴义务', 'contribution/assignments/' + assignmentId + '/assessment');
  expect(obligation.sent.enrollmentRevisions).toEqual(s.enrollmentRevisions);
  evidence.contribution = obligation.result.revision;
  await expect(field('核定修订')).toHaveText(evidence.contribution);
  for (const [i, [kind, amount]] of due.entries()) {
    const item = section(kind);
    await expect(field('经办账户', item)).toHaveText(s.accounts[i === 4 ? 1 : 0]);
    await expect(field('个人义务', item)).toHaveText(amount + ' 元');
    await expect(field('核定时工资已扣', item)).toHaveText('0.00 元');
    await expect(field('承担任职', item)).toHaveText(assignmentId);
  }
  const contributionUrl = new URL(page.url());
  contributionUrl.searchParams.set('revision', evidence.contribution);
  await capture('参缴义务');
  await use045(page, s.logins.payroll);
  await deskRow(page, name, assignmentId, month);
  const base = 'payroll/assignments/' + assignmentId;
  const trial = await post('执行试算', base + '/trials');
  expect(trial.sent.periodId).toBe(periodId);
  evidence.trial = trial.result.id;
  await expect(page).toHaveURL(url => url.searchParams.get('trial') === evidence.trial);
  await expect(page.getByRole('heading', { name: '试算结果', exact: true })).toBeFocused({ timeout: 35_000 });
  await link(page, '拟发清单').press('Enter');
  await page.getByLabel(/^拟发日/).fill(plannedPaymentDate);
  await page.getByLabel(/^拟发顺序/).fill('1');
  await page.getByLabel('原试算').selectOption(evidence.trial);
  const plan = await post('建立拟发清单', base + '/income-proposals');
  expect(plan.sent.trialIds).toEqual([evidence.trial]);
  expect(plan.sent.plannedOrder).toBe(1);
  evidence.proposal = plan.result.id;
  evidence.proposalRevision = plan.result.revision;
  await expect(field('清单号')).toHaveText(evidence.proposal);
  await expect(field('应发')).toHaveText('8,000.00 元');
  await expect(field('个人拟扣')).toHaveText('1,550.00 元');
  await capture('拟发清单');
  await use045(page, s.logins.tax);
  await regularMenu045(page, '个税扣缴', '税务评估');
  await page.getByLabel(/^业务日期/).fill(day);
  await choosePerson(true);
  await select('任职', assignmentId);
  await link(page, '查看任职税务评估').press('Enter');
  await button(page, '按拟发清单评估').press('Enter');
  await page.getByLabel(/^拟发日/).fill(plannedPaymentDate);
  await choosePerson(true);
  await select('税务累计账', s.ledgerId);
  await select('拟发清单', evidence.proposal);
  const tax = await post('评估个税', 'tax/assignments/' + assignmentId + '/assessment');
  expect(tax.sent).toMatchObject({ ledgerId: s.ledgerId, expectedVersion: 1, openingRevision: s.openingRevision,
    proposalId: evidence.proposal, proposalRevision: evidence.proposalRevision });
  evidence.assessment = tax.result.revision;
  evidence.member = tax.result.memberId;
  await expect(field('评估修订')).toHaveText(evidence.assessment);
  await expect(field('本次税额')).toHaveText('0.00 元');
  await page.getByText('拟发与累计依据', { exact: true }).press('Enter');
  await expect(field('所得成员')).toHaveText(evidence.member);
  await expect(field('拟发修订')).toHaveText(evidence.proposalRevision);
  const taxUrl = new URL(page.url());
  taxUrl.searchParams.set('revision', evidence.assessment);
  await capture('评估原件');
  await use045(page, s.logins.payroll);
  await deskRow(page, name, assignmentId, month);
  await link(page, '工资封存与更正').press('Enter');
  await link(page, '准备正式封存').press('Enter');
  await page.getByLabel(/^业务日期/).fill(plannedPaymentDate);
  await select('拟发清单', evidence.proposal);
  await select('评估修订', evidence.assessment);
  await expect(field('所得成员')).toHaveText(evidence.member);
  await prepareOnce(page, manager, s, evidence, info, width, late, capture);
  if (late) return;
  await link(page, '查看工资原件').press('Enter');
  await expect(page).toHaveURL(url => url.searchParams.get('candidate') === evidence.candidate);
  await expect(field('个人拟扣', section('本次变动'))).toHaveText('1,550.00 元');
  await expect(field('净薪', section('本次变动'))).toHaveText('6,450.00 元');
  const sealed = await post('确认封存', base + '/settlement/confirm');
  expect(sealed.sent.candidateId).toBe(evidence.candidate);
  evidence.result = sealed.result.id;
  await expect(page.getByText('已确认封存 · ' + evidence.result)).toBeVisible();
  await link(page, '查看工资原件').press('Enter');
  await expect(field('封存原号')).toHaveText(evidence.result);
  for (const part of ['本次变动', '全月合计']) {
    for (const [label, amount] of [['应发', '8,000.00'], ['个人实扣', '1,550.00'], ['个人所得税', '0.00'], ['净薪', '6,450.00']])
      await expect(field(label, section(part))).toHaveText(amount + ' 元');
  }
  await page.getByText('拟发与扣缴依据', { exact: true }).press('Enter');
  await expect(field('拟发修订')).toHaveText(evidence.proposalRevision);
  await expect(field('评估修订')).toHaveCount(0);
  await capture('封存原件');
  const sql = database();
  const { instanceId } = (await request(manager, 'GET', '/api/v1/session')).body;
  const operator = (await request(page, 'GET', '/api/v1/session')).body;
  expect(operator).toMatchObject({ instanceId, subjectId: evidence.payrollSubject });
  for (const id of [instanceId, s.personId, assignmentId, periodId, evidence.payrollSubject, evidence.prepare, evidence['确认封存']])
    expect(id).toMatch(uuid);
  const condition = " WHERE instance_id='" + instanceId + "' AND period_id='" + periodId + "'";
  const counts = () => sql("SELECT (SELECT count(*) FROM payroll.settlement_candidate" + condition +
    " AND person_id='" + s.personId + "'),(SELECT count(*) FROM payroll.sealed_result" + condition +
    " AND person_id='" + s.personId + "'),(SELECT count(*) FROM payroll.trial" + condition +
    " AND assignment_id='" + assignmentId + "'),(SELECT count(*) FROM payroll.settlement_receipt WHERE instance_id='" +
    instanceId + "' AND subject_id='" + evidence.payrollSubject + "' AND request_id IN ('" + evidence.prepare + "','" + evidence['确认封存'] + "'))");
  expect(counts()).toBe('1|1|1|2');
  const revoke = async (role: 'tax' | 'social' | 'payroll', action: string, account?: string) => {
    const grants = s.grants[role].filter(g => g.actions.includes(action) && (!account || account === g.targetId));
    expect(grants.length).toBe(1);
    const [{ subject, grant }] = grants;
    await postAwardFixture(manager, 'access/commands', {
      instanceId, requestId: randomUUID(), operation: 'grant.revoke', subject, id: grant, revision: 1,
    });
  };
  // Hold a real successful read. Revoke in a second context, then restore
  // the tab and check the now-denied request before releasing the old bytes.
  const desk = '/api/v1/' + base + '/settlement';
  const held = Promise.withResolvers<void>(), release = Promise.withResolvers<void>();
  const finished: Promise<unknown>[] = [];
  const frames = () => page.evaluate(() => new Promise<void>(resolve =>
    requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
  let holding = true;
  const holdDesk = (url: URL) => periodRead(url, desk, periodId, true);
  await page.route(holdDesk, async route => {
    if (!holding || route.request().method() !== 'GET') return route.fallback();
    const exact = route.request();
    finished.push(page.waitForEvent('requestfinished', req => req === exact));
    try {
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      expect(await response.text()).toContain(evidence.result);
      held.resolve();
      await release.promise;
      await route.fulfill({ response });
    } catch (error) { held.reject(error); throw error; }
  });
  const other = await nativeTab(page);
  try {
    await focusTab(other, page);
    await Promise.all([
      page.waitForRequest(req => req.method() === 'GET' && holdDesk(new URL(req.url())), { timeout: 30_000 }),
      focusTab(page, other),
    ]);
    await held.promise;
    await frames();
    await focusTab(other, page);
    holding = false;
    await revoke('payroll', 'payroll.read', assignmentId);
    evidence.denied = String(await deniedDesk(page, desk, periodId, () => focusTab(page, other), true));
  } finally { release.resolve(); await other.close(); }
  expect(finished.length).toBeGreaterThan(0);
  await Promise.all(finished);
  await page.unroute(holdDesk);
  await frames();
  await expect(page.locator('#settlement-read-error')).toBeVisible();
  await expect(link(page, '准备正式封存')).toHaveCount(0);
  await expect(button(page, '准备正式封存')).toHaveCount(0);
  for (const id of [evidence.candidate, evidence.proposal, evidence.result, '8,000.00 元', '1,550.00 元', '0.00 元', '6,450.00 元'])
    await expect(page.getByText(id, { exact: false })).toHaveCount(0);
  await deniedDesk(page, desk, periodId, () => page.reload());
  await expect(field('封存原号')).toHaveCount(0);
  const oldReceipt = await request(page, 'GET', '/api/v1/payroll/command-receipts/' + evidence.prepare);
  deniedWage(oldReceipt, 404);
  const retry = await request(page, 'POST', desk + '/prepare', {
    periodId, proposalId: evidence.proposal, proposalRevision: evidence.proposalRevision,
    assessmentRevision: evidence.assessment, memberId: evidence.member,
  }, evidence.prepare);
  deniedWage(retry, 403);
  evidence.replay = String(retry.status);
  evidence.counts = counts();
  expect(evidence.counts).toBe('1|1|1|2');
  await use045(page, s.logins.tax);
  await page.goto(taxUrl.href);
  await expect(field('评估修订')).toHaveText(evidence.assessment);
  await revoke('tax', 'tax.evaluate');
  await page.reload();
  await expect(field('评估修订')).toHaveText(evidence.assessment);
  const sameAssessment = await request(page, 'POST', '/api/v1/tax/assignments/' + assignmentId + '/assessment?month=' + month,
    tax.sent, evidence['评估个税']);
  expect([403, 404]).toContain(sameAssessment.status);
  async function deniedRevision(domain: 'tax' | 'contribution', revision: string, sensitive: string[]) {
    const [response] = await Promise.all([
      page.waitForResponse(r => {
        const url = new URL(r.url());
        return r.request().method() === 'GET' && url.pathname === '/api/v1/' + domain + '/assignments/' + assignmentId + '/assessment' &&
          url.searchParams.get('month') === month && url.searchParams.get('revision') === revision;
      }),
      page.reload(),
    ]);
    expect([403, 404]).toContain(response.status());
    const reply = await response.text();
    await expect(page.locator('#settlement-read-error')).toBeVisible();
    for (const value of [revision, ...sensitive]) {
      expect(reply).not.toContain(value);
      await expect(page.getByText(value, { exact: false })).toHaveCount(0);
    }
    await expect(page.locator('.object-detail-field')).toHaveCount(0);
  }
  await revoke('tax', 'tax.read');
  await deniedRevision('tax', evidence.assessment, [evidence.member, evidence.proposalRevision, '0.00 元']);
  await use045(page, s.logins.social);
  await page.goto(contributionUrl.href);
  await expect(field('核定修订')).toHaveText(evidence.contribution);
  // Only for the version with the U2 projection. The operator has both accounts here.
  const pension = obligation.result.items.find((line: { kind: string }) => line.kind === 'pension');
  const root = '/api/v1/contribution/accounts/' + s.accounts[0] + '/obligations/';
  const openPension = async (socialOnly: boolean) => {
    const originals: string[] = [], extra: string[] = [];
    const track = (req: import('@playwright/test').Request) => {
      const url = new URL(req.url()), path = url.pathname;
      if (!path.startsWith('/api/v1/contribution/')) return;
      if (req.method() !== 'GET') extra.push(req.method() + ' ' + path);
      else if (/\/obligations\//.test(path)) originals.push(req.url());
      if (socialOnly && (path.includes(s.accounts[1]) || url.searchParams.getAll('accountId').includes(s.accounts[1]))) extra.push(path);
    };
    page.on('request', track);
    const choices = page.waitForResponse(r => {
      const u = new URL(r.url());
      return u.pathname === '/api/v1/contribution/choices' && u.searchParams.get('purpose') === 'account' &&
        u.searchParams.get('businessAt') === day;
    });
    await regularMenu045(page, '参缴', '参缴义务');
    await page.getByLabel(/^业务日期/).fill(day);
    const list = await choices;
    expect(list.status()).toBe(200);
    const accounts = await list.json();
    expect(accounts.hasMore).toBe(false);
    expect(accounts.items.map((a: { id: string }) => a.id).sort()).toEqual(socialOnly ? [s.accounts[0]] : [...s.accounts].sort());
    const available = page.getByRole('group', { name: '经办账户查询结果', exact: true });
    await expect(available.getByRole('button')).toHaveCount(socialOnly ? 1 : 2);
    await expect(available.getByRole('button').filter({ hasText: '公积金' })).toHaveCount(socialOnly ? 0 : 1);
    await choosePerson(false);
    const row = section('养老保险');
    await expect(field('当前工资已扣', row)).toHaveText('800.00 元');
    await expect(field('承担任职', row)).toHaveText(assignmentId);
    const open = row.getByRole('link', { name: '查看义务原件', exact: true });
    const [response] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === root + pension.id && r.request().method() === 'GET'),
      open.press('Enter'),
    ]);
    const params = new URL(response.url()).searchParams;
    expect(params.size).toBe(4);
    expect(Object.fromEntries(params)).toEqual({ personId: s.personId, month, revision: pension.revision, includePayrollCollections: 'true' });
    expect(response.status()).toBe(200);
    await expect(field('义务修订').filter({ visible: true })).toHaveText(pension.revision);
    await expect(field('核定时工资已扣')).toHaveText('0.00 元');
    const finish = async () => {
      await button(page, '返回参缴义务').press('Enter');
      await expect(open).toBeFocused();
      for (const [kind, amount] of due.slice(0, 4)) {
        const line = section(kind);
        await expect(field('承担任职', line)).toHaveText(assignmentId);
        await expect(field('个人义务', line)).toHaveText(amount + ' 元');
      }
      await expect(page.getByRole('heading', { name: '住房公积金', exact: true })).toHaveCount(0);
      await frames();
      page.off('request', track);
      expect(originals).toEqual([response.url()]);
      expect(extra).toEqual([]);
    };
    return { finish, data: await response.json() };
  };
  const both = await openPension(false);
  expect(both.data.payrollCollections).toHaveLength(1);
  const [event] = both.data.payrollCollections;
  expect(event).toMatchObject({ assessmentRevision: evidence.contribution, status: 'valid', reversal: false,
    deltaCents: 155000, monthCents: 155000 });
  expect(event.previousEventId).toBeUndefined();
  evidence.collection = event.eventId;
  expect(evidence.collection).toMatch(/^[a-f0-9-]{36}$/);
  await expect(field('该次实扣').filter({ visible: true })).toHaveText('1,550.00 元');
  await expect(field('该次后全月实扣').filter({ visible: true })).toHaveText('1,550.00 元');
  await page.locator('details > summary').filter({ hasText: '查看第 1 次扣收依据' }).press('Enter');
  const breakdown = page.locator('details').filter({ hasText: '查看第 1 次扣收依据' });
  await expect(field('扣收事件号', breakdown)).toHaveText(evidence.collection);
  await expect(field('该次核定修订', breakdown)).toHaveText(evidence.contribution);
  expect(event.lines).toHaveLength(5);
  const allocations = new Set<string>();
  for (const [index, kind] of ['pension', 'medical', 'unemployment', 'injury', 'housing'].entries()) {
    const [title, amount] = due[index];
    const actual = event.lines.filter((line: { kind: string }) => line.kind === kind);
    const source = obligation.result.items.filter((line: { kind: string }) => line.kind === kind);
    expect(actual).toHaveLength(1);
    expect(source).toHaveLength(1);
    const [line] = actual;
    const part = breakdown.getByRole('heading', { name: title, exact: true }).locator('..');
    expect(line).toMatchObject({ assignmentId, obligationId: source[0].id, revision: source[0].revision, carried: false,
      deltaCents: [80000, 20000, 5000, 0, 50000][index], monthCents: [80000, 20000, 5000, 0, 50000][index] });
    await expect(field('义务修订', part)).toHaveText(source[0].revision);
    await expect(field('义务原号', part)).toHaveText(source[0].id);
    await expect(field('承担任职', part)).toHaveText(assignmentId);
    await expect(field('该次实扣', part)).toHaveText(amount + ' 元');
    await expect(field('该次后全月实扣', part)).toHaveText(amount + ' 元');
    expect(line.originalAllocationId).toBeUndefined();
    await expect(field('冲回所指分配号', part)).toHaveCount(0);
    if (kind === 'injury') {
      expect(line.allocationId).toBeUndefined();
      await expect(field('分配号', part)).toHaveCount(0);
    } else {
      expect(line.allocationId).toMatch(/^[a-f0-9-]{36}$/);
      allocations.add(line.allocationId);
      await expect(field('分配号', part)).toHaveText(line.allocationId);
      evidence['allocation-' + kind] = line.allocationId;
    }
  }
  expect(allocations.size).toBe(4);
  await capture('参缴实扣历史');
  await both.finish();
  await page.goto(contributionUrl.href);
  await expect(field('核定修订')).toHaveText(evidence.contribution);
  await revoke('social', 'contribution.read', s.accounts[1]);
  await deniedRevision('contribution', evidence.contribution, [...s.accounts, ...s.enrollmentRevisions, '500.00 元', '800.00 元']);
  const retained = await request(page, 'GET', '/api/v1/contribution/accounts/' + s.accounts[0] + '/obligations?' +
    new URLSearchParams({ personId: s.personId, month }));
  expect(retained.status).toBe(200);
  expect(retained.body.items).toHaveLength(4);
  for (const [index, kind] of ['pension', 'medical', 'unemployment', 'injury'].entries()) {
    const pick = (item: { kind: string }) => item.kind === kind;
    const before = obligation.result.items.filter(pick);
    expect(before).toHaveLength(1);
    const [{ id, revision }] = before;
    expect(id).toMatch(/^[a-f0-9-]{36}$/);
    expect(revision).toMatch(/^[a-f0-9-]{36}$/);
    expect(retained.body.items.filter(pick)).toMatchObject([{
      id, revision, kind, accountId: s.accounts[0], enrollmentVersion: s.enrollmentRevisions[index],
      employeeCents: [80000, 20000, 5000, 0][index],
    }]);
  }
  expect(JSON.stringify(retained.body)).not.toContain(s.accounts[1]);
  const single = await openPension(true);
  expect(single.data).not.toHaveProperty('payrollCollections');
  await expect(page.getByText(/工资实扣历史|尚无工资实扣|分配号|扣收依据/)).toHaveCount(0);
  for (const value of [s.accounts[1], evidence.collection, ...allocations]) {
    expect(JSON.stringify(single.data)).not.toContain(value);
    await expect(page.getByText(value, { exact: true })).toHaveCount(0);
  }
  await capture('单撤公积金保留社保原件');
  await single.finish();
  const control = async () => {
    await use045(page, s.logins.income);
    await regularMenu045(page, '个税扣缴', '所得确认');
    await page.getByLabel(/^业务日期/).fill(day);
    await choosePerson(true);
    const [read] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'GET' &&
        /^\/api\/v1\/tax\/commitments\/[0-9a-f-]{36}$/.test(new URL(r.url()).pathname)),
      select('所得确认控制记录', plannedPaymentDate),
    ]);
    expect(read.status()).toBe(200);
    const detail = await read.json();
    expect(detail).toMatchObject({ resultId: evidence.result, memberId: evidence.member,
      revision: evidence.assessment, status: 'pending' });
    await expect(field('工资结果')).toHaveText(evidence.result);
    return detail;
  };
  const pendingIncome = await control();
  expect(pendingIncome.commitmentId).toMatch(uuid);
  evidence.promise = pendingIncome.commitmentId;
  await expect(button(page, '确认所得')).toHaveCount(0);
  // The bank operator owns a separate session. Reuse the exact sealed
  // result but never the payroll operator's earlier read or credentials.
  await use045(page, s.logins.bank);
  await deskRow(page, name, assignmentId, month);
  await link(page, '工资封存与更正').press('Enter');
  await expect(field('封存原号')).toHaveText(evidence.result);
  await link(page, '付款与到账').press('Enter');
  const paymentPath = 'payment/results/' + evidence.result;
  const bankPath = '/api/v1/' + paymentPath;
  await button(page, '建立付款请求').press('Enter');
  const prepared = await post('建立付款请求', paymentPath);
  expect(prepared.sent).toEqual({ action: 'prepare' });
  expect(prepared.result.resultId).toBe(evidence.result);
  expect(prepared.result.lines).toHaveLength(1);
  const [line] = prepared.result.lines;
  expect(line).toMatchObject({ assignmentId, cents: 645000, creditedCents: 0 });
  evidence.payment = prepared.result.id;
  evidence.line = line.id;
  for (const id of [evidence.payment, evidence.line]) expect(id).toMatch(/^[a-f0-9-]{36}$/);
  const byPayment = " WHERE instance_id='" + instanceId + "' AND attempt_id='" + evidence.payment + "'";
  const paymentRows = () => sql('SELECT ' + ['channel_reply', 'observation', 'command_receipt'].map(table =>
    '(SELECT count(*) FROM payment.' + table + byPayment + ')').join(','));
  expect(paymentRows()).toBe('0|0|1');
  const credit = '登记逐笔到账';
  await button(page, credit).press('Enter');
  const statement = await channel327(page, instanceId, {
    ID: evidence.promise, Revision: evidence.assessment, Result: evidence.result, Person: s.personId, Period: periodId, Authority: s.authorityId,
  }, evidence.payment, [{ Line: evidence.line, Assignment: assignmentId, Payer: s.authorityId }], 'single');
  const { reference } = statement;
  expect(statement.day).toBe(plannedPaymentDate);
  expect(statement.amount).toBe(645000);
  await page.getByLabel(/^渠道回执号/).fill(reference);
  const amount = page.getByLabel(/^本次到账金额/);
  await amount.fill('6450.01');
  const [refused] = await Promise.all([
    page.waitForResponse(res => new URL(res.url()).pathname === bankPath && res.request().method() === 'POST'),
    button(page, credit).press('Enter'),
  ]);
  expect(refused.status()).toBe(409);
  expect((await refused.json()).code).toBe('M14_PAYMENT');
  evidence.overLimit = refused.request().headers()['idempotency-key'];
  expect(evidence.overLimit).toMatch(/^[a-f0-9-]{36}$/);
  expect(refused.request().postDataJSON()).toEqual({ action: 'credit', requestId: evidence.payment,
    lineId: evidence.line, reference, amount: '6450.01' });
  await expect(page.getByText('已确认到账超过原付款行')).toBeVisible();
  await expect(amount).toHaveValue('6450.01');
  await expect(button(page, credit)).toBeEnabled();
  expect(paymentRows()).toBe('0|0|1');
  evidence.paymentOriginal = statement.credit();
  const lostCredit = Promise.withResolvers<void>();
  const creditPosts: string[] = [];
  const bankRoute = (url: URL) => url.pathname === bankPath;
  await page.route(bankRoute, async route => {
    if (route.request().method() !== 'POST') return route.fallback();
    const request = route.request();
    creditPosts.push(request.headers()['idempotency-key']);
    try {
      expect(request.postDataJSON()).toEqual({ action: 'credit', requestId: evidence.payment,
        lineId: evidence.line, reference, amount: '6450.00' });
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      evidence.credit = creditPosts[0];
      expect(evidence.credit).not.toBe(evidence.overLimit);
      expect(paymentRows()).toBe('1|1|2');
      await route.abort('failed');
      lostCredit.resolve();
    } catch (error) {
      lostCredit.reject(error);
      await route.abort('failed');
    }
  });
  const [matched] = await Promise.all([
    page.waitForResponse(res => new URL(res.url()).pathname.startsWith(bankPath + '/command-receipts/')),
    lostCredit.promise,
    (async () => { await amount.fill('6450.00'); await button(page, credit).press('Enter'); })(),
  ]);
  const receiptPath = bankPath + '/command-receipts/' + evidence.credit;
  expect(matched.request().method()).toBe('GET');
  expect(new URL(matched.url()).pathname).toBe(receiptPath);
  expect(new URL(matched.url()).search).toBe('');
  expect(matched.status()).toBe(200);
  const located = { commandId: evidence.credit, resultId: evidence.result, requestId: evidence.payment, lineId: evidence.line };
  expect(await matched.json()).toEqual(located);
  await expect(field('原付款请求')).toHaveText(evidence.payment);
  await expect(field('银行状态')).toHaveText('已全部到账');
  await expect(field('逐行核销')).toContainText(evidence.line);
  await expect(field('逐行核销')).toContainText('已到账 6,450.00 元');
  const again = await request(page, 'GET', receiptPath);
  expect(again.status).toBe(200);
  expect(again.body).toEqual(located);
  expect(creditPosts).toEqual([evidence.credit]);
  evidence.bankCounts = paymentRows();
  expect(evidence.bankCounts).toBe('1|1|2');
  await capture('付款查回');
  await page.unroute(bankRoute);
  const query = '查询原付款请求';
  await button(page, query).press('Enter');
  const observed = await post(query, paymentPath);
  expect(observed.result).toMatchObject({ id: evidence.payment, status: 'CREDITED' });
  await expect(field('逐笔到账')).toContainText(statement.event);
  await expect(field('逐笔到账')).toContainText(plannedPaymentDate);
  evidence.incomeOriginal = await statement.income();
  expect(statement.credit()).toBe(evidence.paymentOriginal);
  const ready = await control();
  expect(ready.commitmentId).toEqual(evidence.promise);
  expect(ready.recognitionPreview).toMatchObject({ status: 'ready', grossCents: 800000, personalCents: 155000,
    taxCents: 0, netCents: 645000, incomeDate: plannedPaymentDate });
  expect(ready.recognitionPreview.paymentEventId).toBeUndefined();
  await expect(page.getByRole('link', { name: /^查看原付款行/ })).toHaveCount(0);
  const income = await post('确认所得', 'tax/commitments/' + evidence.promise + '/recognitions');
  expect(income.result).toMatchObject({ commitmentId: evidence.promise, memberId: evidence.member,
    revision: evidence.assessment, resultId: evidence.result });
  evidence.recognition = income.result.recognitionId;
  expect(evidence.recognition).toMatch(uuid);
  await expect(field('所得确认号')).toHaveText(evidence.recognition);
  await expect(field('所得日')).toHaveText(plannedPaymentDate);
  await capture('实际所得确认原件');
  await use045(page, s.logins.cost);
  await deskRow(page, name, assignmentId, month);
  await link(page, '工资封存与更正').press('Enter');
  await expect(field('封存原号')).toHaveText(evidence.result);
  await link(page, '成本与过账').press('Enter');
  const cost = 'cost/results/' + evidence.result;
  for (const task of ['开放会计期', '生成成本凭证']) {
    await button(page, task).press('Enter');
    await expect(page.getByLabel(/^会计期间/)).toHaveValue(month);
    const { result } = await post(task, cost);
    if (task === '生成成本凭证') {
      evidence.journal = result.id;
      await expect(field('凭证号')).toHaveText(result.id);
      expect(result.entries.every((v: { assignmentId: string }) => v.assignmentId === assignmentId)).toBe(true);
      expect(result.entries.map((v: { deltaCents: number }) => v.deltaCents).sort()).toEqual([307000, 800000]);
      expect(result.entries).toContainEqual(expect.objectContaining({
        item: 'EMPLOYER_CONTRIBUTION', payerId: s.authorityId, deltaCents: 307000,
      }));
    }
  }
  const gl = 'GL-' + randomUUID();
  await button(page, '登记过账回执').press('Enter');
  await page.getByLabel(/^渠道回执号/).fill(gl);
  const posted = await post('登记过账回执', cost);
  expect(posted.result).toMatchObject({ id: evidence.journal, receipt: gl });
  await expect(field('总账过账')).toContainText(gl);
  await capture('总账过账');
  await button(page, '关闭会计期').press('Enter');
  await post('关闭会计期', cost);
  console.log('上海单岗封存、实付、所得确认、成本过账', evidence.result, evidence.payment, evidence.recognition, evidence.journal);
  const file = info.outputPath('040-first-net-' + width + '.json');
  await writeFile(file, JSON.stringify(evidence), { mode: 0o600 });
  await info.attach('040 上海单岗原件', { path: file, contentType: 'application/json' });
}

for (const width of [1440, 1280]) for (const late of [false, true]) {
  const scenario = late ? '准备重送迟到与撤读' : '上海单岗菜单首笔净薪';
  test('045 实口 040 ' + scenario + ' ' + (width === 1440 ? '1440×900' : '原生 200%'), async ({ page: manager }, info) => {
    test.setTimeout(900_000);
    const browser = await nativeZoomBrowser(true, width);
    try {
      const { page } = browser;
      await page.goto('/');
      await calibrateDesktopWindow(page, width);
      await browser.setZoom(width === 1440 ? 1 : 2);
      expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual(width === 1440 ? [1440, 900, 1] : [640, 450, 2]);
      try {
        await firstPayMenu(page, manager, info, width, late);
      } catch (error) {
        const path = info.outputPath('办理失败-' + width + '.png');
        await captureDesktopWindow(page, path, width, 900);
        await info.attach('040 经办窗口', { path, contentType: 'image/png' });
        throw error;
      }
    } finally { await browser.close(); }
  });
}
async function payrollCatalog(page: Page) {
  // 25 distinct routes, each with a return to the same catalog row and permission changes.
  test.setTimeout(1_200_000);
  page.setDefaultTimeout(25_000);
  bootstrap();
  await securityLogin(page, loginName);
  const { instanceId, subjectId: originalAdmin } = (await request(page, 'GET', '/api/v1/session')).body;
  const context = () => page.context().browser()!.newContext({ baseURL: new URL(page.url()).origin });
  const setup = await context(), operator = await context(), grants = await context();
  try {
    const ordinary = await operator.newPage();
    const sample = await regular045(await setup.newPage(), ordinary, '目录经办' + randomUUID().slice(0, 7));
    const manager = await grants.newPage();
    await securityLogin(manager, 'admin');
    // The initialized administrator cannot receive these restricted duties.
    // Use a real operator and appoint them only for each read. The temporary
    // instance must get its original administrator back before any grant edit.
    const subjectId = sample.grants.payroll[0].subject;
    const handover = (expectedAdmin: string, login: string) => {
      requireTemporaryProfile();
      execFileSync('python3', ['scripts/local-bu.py', 'access-admin'], {
        input: JSON.stringify({ operation: 'handover', requestId: randomUUID(),
          operator: '目录隔离验收', reason: '按当前业务权限核对目录入口', expectedAdmin, login }),
        stdio: ['pipe', 'pipe', 'pipe'],
      });
    };
    const inspect = async (run: () => Promise<void>) => {
      handover(originalAdmin, sample.logins.payroll);
      try {
        await page.bringToFront();
        await use045(page, sample.logins.payroll);
        await run();
      } finally {
        handover(subjectId, loginName);
      }
    };
    const command = async (operation: string, body: object) => {
      const reply = await request(manager, 'POST', '/api/v1/access/commands', {
        operation, instanceId, requestId: randomUUID(), ...body,
      });
      expect(reply.status, operation + ': ' + reply.body.message).toBe(200);
      return reply.body.target as string;
    };
    const issued = new Map<string, string>();
    const day = sample.month + '-01';
    const grant = async (action: string, field: string, targetKind: string, targetId: string, personal = false) => {
      const payroll = targetKind === 'payroll_attribution';
      const name = action + ' ' + randomUUID().slice(0, 8);
      const role = await command('role.add', {
        version: { kind: 'role', name, actions: [action], effectiveOn: '1900-01-01' },
        newScope: { kind: 'scope', name, targetKind, targetId, ...payroll ? {} : { statutoryAt: day },
          ...personal ? { statutoryPersonId: sample.personId } : {} },
        newFields: { kind: 'fields', name, readFields: [field] },
      });
      issued.set(action, await command('grant.issue', {
        subject: subjectId, source: 'duty', role, configId: role,
        ...payroll ? { attribution: { payer: { id: sample.authorityId },
          definition: { id: sample.group.definitionId }, groups: [{ id: sample.group.id }] } } : {},
      }));
    };
    const check = async (key: string, href?: string) => {
      const result = await request(page, 'GET', '/api/v1/object-catalog/' + key);
      expect(result.status, key).toBe(200);
      expect(result.body.entryUnavailable, key).toBeUndefined();
      expect(result.body.entryPath, key).toBe(href);
    };
    const revoke = async (action: string) => {
      await command('grant.revoke', { subject: subjectId, id: issued.get(action), revision: 1 });
      issued.delete(action);
    };
    for (const item of ['balanceDefinition', 'taxPolicy', 'taxAssessment', 'agencyAccount', 'contributionProof'])
      await check(item);
    try {
      await grant('payroll.accumulator.read', 'amount', 'payroll_attribution', instanceId);
      await grant('tax.setup.read', 'taxSetup', 'tax_principal', sample.authorityId);
      await grant('contribution.setup.read', 'contributionSetup', 'contribution_principal', sample.authorityId);
      await inspect(async () => {
        await check('taxPolicy', '/tax/policies');
        await check('taxLedger');
        await check('agencyAccount', '/contribution/accounts');
        await check('contributionObligation');
      });
      await grant('tax.read', 'taxBasis', 'tax_withholding', sample.scopeId, true);
      await grant('contribution.read', 'contributionBasis', 'contribution_account', sample.accounts[0], true);
      await inspect(async () => {
        await page.reload();
        await openCatalog(page);
        const query = page.getByRole('textbox', { name: '查询对象名称' });
        const link = page.getByRole('link', { name: '前往办理入口' });
        for (const [key, term, name, href, title] of [
          ['balanceDefinition', '累计指标定义', '累计指标定义', '/payroll/config/balance-definitions', '累计指标定义'],
          ['payrollOpening', '工资期初', '工资累计期初', '/payroll/balances', '工资累计'],
          ['payrollOpeningLine', '工资累计期初行', '工资累计期初行', '/payroll/balances', '工资累计'],
          ['payrollBalance', '工资累计', '工资累计', '/payroll/balances', '工资累计'],
          ['payrollBalanceEntry', '工资累计流水', '工资累计流水', '/payroll/balances', '工资累计'],
          ['incomeProposal', '拟发清单', '拟发清单', '/payroll/workbench', '工资工作台'],
          ['contributionDeduction', '工资参缴实扣', '工资参缴实扣', '/payroll/workbench', '工资工作台'],
          ['withholdingRegistration', '扣缴义务人登记', '扣缴义务人登记', '/tax/registrations', '扣缴义务人登记'],
          ['taxPolicy', '税务规则', '税务规则', '/tax/policies', '税务规则'],
          ['taxIdentity', '税收身份', '税收身份', '/tax/identities', '税收身份'],
          ['taxDeduction', '个税扣除信息', '个税扣除信息', '/tax/deductions', '个税扣除信息'],
          ['taxLedgerEntry', '税务累计流水', '税务累计流水', '/tax/ledgers', '税务累计账'],
          ['taxOpening', '个税期初', '税务期初', '/tax/ledgers', '税务累计账'],
          ['taxOpeningLine', '税务期初行', '税务期初行', '/tax/ledgers', '税务累计账'],
          ['taxLedger', '税务累计账', '税务累计账', '/tax/ledgers', '税务累计账'],
          ['taxAssessment', '适用税务评估', '个税计算结果', '/tax/assessments', '税务评估'],
          ['taxCommitment', '工资税务承诺', '所得确认控制记录', '/tax/commitments', '所得确认'],
          ['incomeItemPlan', '所得成员明细', '所得明细处理计划', '/tax/commitments', '所得确认'],
          ['incomeRecognition', '所得确认', '所得确认', '/tax/commitments', '所得确认'],
          ['agencyAccount', '经办账户', '社保公积金经办账户', '/contribution/accounts', '经办账户'],
          ['contributionPolicy', '参缴规则', '参缴规则', '/contribution/policies', '参缴规则'],
          ['contributionProof', '缴费证明', '个人缴付证明', '/contribution/enrollments', '参保与缴存登记'],
          ['contributionEnrollment', '参保与缴存登记', '参保与缴存登记', '/contribution/enrollments', '参保与缴存登记'],
          ['contributionObligation', '参缴义务', '参缴义务', '/contribution/obligations', '参缴义务'],
          ['obligationVersion', '应缴义务版本', '应缴义务版本', '/contribution/obligations', '参缴义务'],
        ]) {
          const denied = await ordinary.request.get('/api/v1/object-catalog/' + key);
          expect(denied.status(), key).toBe(403);
          await check(key, href);
          await query.fill(term);
          await query.press('Enter');
          await expect(page).toHaveURL(url => url.searchParams.get('q') === term);
          const row = page.locator('a[data-object-link][href^="' + catalog + '/' + key + '?"]');
          await expect(row).toHaveText(name);
          const before = await openCatalogRow(row);
          await expect(link).toHaveAttribute('href', href);
          await link.press('Enter');
          await expect(page.getByRole('heading', { level: 1, name: title, exact: true })).toBeVisible();
          await page.goBack();
          await expect(link).toBeFocused();
          await page.getByRole('link', { name: '返回目录' }).press('Enter');
          await checkCatalogReturn(page, row, before);
          await expect(query).toHaveValue(term);
        }
      });
      await revoke('tax.read');
      await inspect(async () => {
        await check('taxLedger');
        await check('taxPolicy', '/tax/policies');
        await check('contributionObligation', '/contribution/obligations');
      });
      await revoke('contribution.setup.read');
      await inspect(async () => {
        await check('agencyAccount');
        await check('contributionProof', '/contribution/enrollments');
        await page.goto(catalog + '/taxAssessment');
        await expect(page.getByRole('heading', { level: 1, name: '个税计算结果' })).toBeVisible();
        await expect(page.getByRole('link', { name: '前往办理入口' })).toHaveCount(0);
      });
    } finally {
      for (const action of issued.keys()) await revoke(action);
    }
    await inspect(async () => {
      await check('payrollBalance');
      await check('taxPolicy');
      await check('contributionProof');
    });
  } finally {
    await Promise.all([setup.close(), operator.close(), grants.close()]);
  }
}

test('045 实口 040 目录逐项按权办理及返回 1440×900', async ({ page }) => payrollCatalog(page));
native200Test('045 实口 040 目录逐项按权办理及返回 原生 200%', async ({ page }) => payrollCatalog(page));

// A separate synthetic payroll month checks the source editors without
// changing the recorded four-calendar comparison or its independent amounts.
async function sourceMenus326(page: Page, manager: Page, info: TestInfo, width: number) {
  page.setDefaultTimeout(25_000);
  manager.setDefaultTimeout(25_000);
  const name = '修订核对' + randomUUID().slice(0, 6);
  const s = await regular045(manager, page, name);
  const day = s.month + '-01';
  const byLabel = (label: string) => page.getByLabel(new RegExp('^' + label));
  async function findDay() {
    const results = page.getByRole('region', { name: /^(税收身份|参保与缴存登记)正文$/ });
    await expect(results).toHaveAttribute('data-page-scroll-ready', 'true');
    const date = byLabel('查询日期');
    await date.click();
    await expect(date).toBeFocused();
    await date.fill(day);
    await expect(date).toHaveValue(day);
    const query = button(page, '查询');
    await query.focus();
    await expect(query).toBeFocused();
    await expect(date).toHaveValue(day);
    await query.press('Enter');
    await expect(page).toHaveURL(/businessAt=2025-07-01/);
  }
  async function choose(label: string, text: string) {
    const group = page.getByRole('group', { name: label + '查询结果', exact: true });
    const option = group.getByRole('button').filter({ hasText: text });
    await expect(option).toHaveCount(1);
    await option.press('Enter');
  }
  async function selectSource(label: string, value: string) {
    await choose('经办账户', '社保');
    await choose('人员', name);
    await choose(label, value);
  }
  const shown = (label: string) => page.locator('.object-detail-field')
    .filter({ has: page.getByText(label, { exact: true }) }).locator('.object-field-value');
  async function capture(id: string) {
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
    const file = info.outputPath('326-' + id + '-' + width + '.png');
    await captureDesktopWindow(page, file, width, 900);
    await info.attach('326 ' + id, { path: file, contentType: 'image/png' });
  }
  async function save(path: string) {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/' + path),
      button(page, '保存').press('Enter'),
    ]);
    const body = await response.json();
    expect(response.status(), body.code ?? body.message).toBe(200);
    const sent = response.request().postDataJSON();
    expect(sent.action).toBe('correct');
    expect(body.previous).toBe(sent.expectedRevision);
    await expect(page).toHaveURL(new RegExp('revision=' + body.revision));
    await expect(button(page, '更正记录')).toBeVisible();
    return { sent, body };
  }
  await use045(page, s.logins.tax);
  await regularMenu045(page, '个税扣缴', '税收身份');
  await findDay();
  await page.getByRole('link').filter({ hasText: s.personId }).press('Enter');
  await expect(shown('身份依据')).toHaveText('合成身份');
  await expect(button(page, '更正记录')).toHaveCount(0);
  const identityURL = page.url();
  await use045(page, await s.identityCorrector());
  await regularMenu045(page, '个税扣缴', '税收身份');
  await findDay();
  await page.getByRole('link').filter({ hasText: s.personId }).press('Enter');
  await expect(page).toHaveURL(identityURL);
  await button(page, '更正记录').press('Enter');
  const average = byLabel('调入首月公积金扣除用的 2024 年月均工资');
  const proof = byLabel('月均工资证明号及版本');
  await average.fill('10000.00');
  await expect(proof).toHaveJSProperty('required', true);
  await button(page, '保存').press('Enter');
  await expect(proof).toBeFocused();
  await proof.fill('合成证明 2024 年第 1 版');
  await capture('税收身份');
  const tax = await save('tax/identities');
  expect(tax.sent.identity).toMatchObject({ housingAverage2024Cents: 1000000, housingProof2024: '合成证明 2024 年第 1 版' });
  await expect(shown('调入首月公积金扣除用的 2024 年月均工资')).toHaveText('10000.00元');
  await expect(shown('月均工资证明号及版本')).toHaveText('合成证明 2024 年第 1 版');

  // Republish the same post. The employee and original registration
  // stay the same. No historical registration or proof is mutated.
  await use045(manager, 'admin');
  // A location registration republishes just this assignment without
  // changing the employee transfer policy shared by other cases.
  const moved = '2025-08-11';
  const countries = await request(manager, 'GET', '/api/v1/country-regions?q=CN');
  const cn = countries.body.items.find((r: { code: string }) => r.code === 'CN');
  const areas = await request(manager, 'GET', '/api/v1/geo-areas?q=310115');
  expect(areas.status, areas.body.message).toBe(200);
  const pudong = areas.body.items.find((r: { code: string }) => r.code === '310115');
  expect(pudong).toBeDefined();
  const suffix = randomUUID().slice(0, 7);
  const location = await request(manager, 'POST', '/api/v1/locations', {
    code: 'LP' + suffix, name: '参缴工作地点' + suffix, countryRegionId: cn.id,
    geoAreaId: pudong.id, addressLine: '合成地址', effectiveDate: moved, operationType: 'CREATE', operationReason: 'NEW_LOCATION',
  }, randomUUID());
  expect(location.status, location.body.message).toBe(201);
  const path = '/api/v1/assignments/' + s.assignmentId + '?businessAt=' + moved;
  const previous = (await request(manager, 'GET', path)).body.sourceVersion;
  await postAwardFixture(manager, 'assignments/' + s.assignmentId + '/location-changes', {
    expectedSourceVersion: previous, businessDate: moved, location: location.body.locationId,
  });
  const fresh = (await request(manager, 'GET', path)).body.sourceVersion;
  expect(fresh).toMatch(uuid);
  expect(fresh).not.toBe(previous);
  await use045(page, s.logins.social);
  await regularMenu045(page, '参缴', '参保与缴存登记');
  await findDay();
  await page.locator('a[href*="revision=' + s.enrollmentRevisions[0] + '"]').press('Enter');
  await expect(link(page, '参缴证明')).toHaveAttribute('href', new RegExp('enrollmentVersion=' + s.enrollmentRevisions[0]));
  const returnURL = page.url();
  await link(page, '参缴证明').press('Enter');
  await page.getByRole('link').filter({ hasText: 'pension' }).press('Enter');
  await expect(button(page, '更正记录')).toBeVisible();
  const receipt = new URL(page.url()).searchParams;
  expect(receipt.get('enrollmentVersion')).toBe(s.enrollmentRevisions[0]);
  const prior = await request(page, 'GET', '/api/v1/contribution/proofs/' + receipt.get('id') + '?revision=' + receipt.get('revision'));
  expect(prior.status).toBe(200);
  const proofPage = page;
  page = await proofPage.context().newPage();
  await page.goto(new URL('/', proofPage.url()).href);
  await regularMenu045(page, '参缴', '参保与缴存登记');
  await findDay();
  await page.locator('a[href*="revision=' + s.enrollmentRevisions[0] + '"]').press('Enter');
  await button(page, '更正记录').press('Enter');
  await expect(shown('任职版本')).toHaveText(previous);
  await selectSource('任职', s.assignmentId);
  await expect(shown('任职版本')).toHaveText(fresh);
  const declared = byLabel('申报基数');
  await declared.fill('10200.00');
  await button(page, '保留原版本').press('Enter');
  await expect(shown('任职版本')).toHaveText(previous);
  await expect(declared).toHaveValue('10200.00');
  await declared.fill('10000.00');
  await selectSource('任职', s.assignmentId);
  await expect(shown('任职版本')).toHaveText(fresh);
  await capture('参缴登记');
  const enrollment = await save('contribution/enrollments');
  expect(enrollment.sent.enrollment).toMatchObject({ assignmentId: s.assignmentId, assignmentSource: fresh, declaredCents: 1000000 });
  await page.close();
  page = proofPage;
  await page.bringToFront();
  const old = prior.body;
  const unchanged = await request(page, 'POST', '/api/v1/contribution/proofs', {
    action: 'correct', id: old.id, expectedRevision: old.revision, authorityId: old.authorityId,
    from: old.from, until: old.until, proof: { ...old.proof, enrollmentVersion: enrollment.body.revision },
  }, randomUUID());
  expect(unchanged.status).toBe(409);
  expect(unchanged.body.code).toBe('CONTRIBUTION_CHANGED');
  await button(page, '更正记录').press('Enter');
  await expect(shown('登记修订')).toHaveText(s.enrollmentRevisions[0]);
  await selectSource('参缴登记', '养老保险');
  await expect(shown('登记修订')).toHaveText(enrollment.body.revision);
  const sourceVersion = randomUUID();
  await byLabel('来源版本').fill(sourceVersion);
  await capture('参缴证明');
  const evidence = await save('contribution/proofs');
  expect(evidence.sent.proof).toMatchObject({ sourceVersion, eventId: old.proof.eventId, lineId: old.proof.lineId,
    enrollmentId: enrollment.body.id, enrollmentVersion: enrollment.body.revision });
  expect(new URL(page.url()).searchParams.has('enrollmentVersion')).toBe(false);
  await expect(shown('登记修订')).toHaveText(enrollment.body.revision);
  await button(page, '返回参保与缴存登记').press('Enter');
  await expect(page).toHaveURL(returnURL);
  await expect(shown('任职版本')).toHaveText(previous);
  await link(page, '返回列表').press('Enter');
  await expect(byLabel('查询日期')).toHaveValue(day);
}

for (const width of [1440, 1280]) {
  test('045 实口 326 税收身份和参缴原件更正 ' + (width === 1440 ? '1440×900' : '原生 200%'), async ({ page: manager }, info) => {
    test.setTimeout(600_000);
    const desktop = await nativeZoomBrowser(true, width);
    try {
      await desktop.page.goto('/');
      await calibrateDesktopWindow(desktop.page, width);
      await desktop.setZoom(width === 1440 ? 1 : 2);
      expect(await desktop.page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual(width === 1440 ? [1440, 900, 1] : [640, 450, 2]);
      await sourceMenus326(desktop.page, manager, info, width);
    } finally {
      await desktop.close();
    }
  });
}

// A confirmed result must be discoverable without a second write.
// Recheck the original action separately from authorization to read wages.
async function checkProposalRights327(page: Page, manager: Page, s: Awaited<ReturnType<typeof regular045>>,
  e: Evidence, path: string) {
  const grant = s.grants.payroll.find(g => g.actions.includes('payroll.run') && g.targetId === s.assignmentId)!;
  expect(grant.actions).toEqual(['payroll.run']);
  const issue = async (body: object) => {
    const r = await request(manager, 'POST', '/api/v1/access/commands', {
      ...body, instanceId: s.instanceId, requestId: randomUUID(), subject: grant.subject,
    });
    expect(r.status, r.body.message).toBe(200);
    return r.body.target as string;
  };
  const db = database();
  const activity = () => db("SELECT string_agg(last_seen_at::text, ',' ORDER BY created_at) FROM access.session " +
    "WHERE revoked_at IS NULL AND instance_id='" + s.instanceId + "' AND principal_id='" + grant.subject + "'");
  const receipt = () => page.waitForResponse(r => r.url().endsWith('/command-receipts/' + e['建立拟发清单']));
  const record = page.locator('[data-forecast-area]').filter({ hasText: e.proposal });
  const forecast = button(page, '查找本清单的累计预测');
  await expect(record).toBeVisible();
  await expect(forecast).toBeEnabled();
  const pulls: string[] = [];
  let submissions = 0;
  const watch = (req: Request) => {
    const u = new URL(req.url());
    if (req.method() === 'POST' && u.pathname === '/api/v1/' + path) submissions++;
    if (req.method() === 'GET' && u.pathname.endsWith('/income-proposals/' + e.proposal))
      pulls.push(u.searchParams.get('passive') || '');
  };
  page.on('request', watch);
  try {
    await page.evaluate(() => window.dispatchEvent(new Event('blur')));
    await expect(record).toHaveCount(0);
    await issue({ operation: 'grant.revoke', id: grant.grant, revision: 1 });
    try {
      const [denied] = await Promise.all([receipt(), page.evaluate(() => window.dispatchEvent(new Event('focus')))]);
      expect(denied.status()).toBe(404);
      await expect(button(page, '重读原件')).toBeEnabled();
      await expect(record).toHaveCount(0);
      await expect(forecast).toHaveCount(0);
      expect(pulls).toEqual([]);
    } finally {
      grant.grant = await issue({ operation: 'grant.issue', source: 'duty', ...grant.binding });
    }
    const before = activity();
    expect(before.length).toBeGreaterThan(0);
    const [allowed] = await Promise.all([receipt(), button(page, '重读原件').press('Enter')]);
    expect(allowed.status()).toBe(200);
    await expect(record).toBeVisible();
    await expect(forecast).toBeEnabled();
    expect(pulls).toEqual(['true']);
    expect(submissions).toBe(0);
    expect(activity() === before).toBe(true);
    console.log('327 单撤原岗核算权，拟发回执 404、原件和预测隐藏，复权查回原号，无重发无续期');
  } finally {
    page.off('request', watch);
  }
}

async function lostConfirmation327(page: Page, manager: Page, s: Awaited<ReturnType<typeof regular045>>,
  e: Evidence, path: string) {
  const post = '/api/v1/' + path;
  const action = '确认封存';
  const db = database();
  const [seal] = s.grants.payroll.filter(g => g.actions.includes('payroll.seal'));
  expect(seal.actions).toEqual(['payroll.seal']);
  const activity = () => db("SELECT string_agg(last_seen_at::text, ',' ORDER BY created_at) FROM access.session " +
    "WHERE revoked_at IS NULL AND instance_id='" + s.instanceId + "' AND principal_id='" + seal.subject + "'");
  const command = async (body: object) => {
    const response = await request(manager, 'POST', '/api/v1/access/commands',
      { ...body, instanceId: s.instanceId, requestId: randomUUID(), subject: seal.subject });
    expect(response.status, response.body.message).toBe(200);
    return response.body.target as string;
  };
  let writes = 0, key = '', after = '';
  const proposal: string[] = [], desk: string[] = [], receipts: string[] = [],timeline:string[]=[];
  const see = (req: Request) => {
    const u = new URL(req.url());
    if (req.method()==='POST' && u.pathname===post) writes++;
    if (!key || req.method()!=='GET') return;
    if (u.pathname.endsWith('/command-receipts/'+key)) { receipts.push(key); timeline.push('回执'); }
    if (u.pathname.endsWith('/income-proposals/'+e.proposal)) {proposal.push(u.searchParams.get('passive') || '');timeline.push('拟发');}
    if (u.pathname.endsWith('/settlement')) {desk.push(u.searchParams.get('passive') || '');timeline.push('工资');}
  };
  const arrived = Promise.withResolvers<{sent: Record<string,string>; result: {id: string}}>();
  const lose = async (route: Route) => {
    try {
      const req = route.request();
      key = req.headers()['idempotency-key'];
      const real = await route.fetch({ maxRedirects: 0 });
      expect(real.status()).toBe(200);
      const result = await real.json();
      expect(result).toMatchObject({candidateId:e.candidate, state:'SEALED',personId:s.personId});
      after = activity();
      expect(after.length).toBeGreaterThan(0);
      await route.abort('failed');
      arrived.resolve({ sent:req.postDataJSON(),result });
    } catch (error) {
      arrived.reject(error);
      await route.abort('failed').catch(()=>{});
    }
  };
  const match = (url: URL) => url.pathname === post;
  page.on('request',see);
  await page.route(match,lose);
  try {
    await button(page,action).press('Enter');
    const value = await arrived.promise;
    e[action]=key;
    const saved = page.getByText('已确认封存 · '+value.result.id);
    await expect(saved).toBeVisible();
    expect(writes).toBe(1);
    // The receipt and its proposal are verified once on this visible
    // visit. The refresh and the original each read their own desk.
    // A subsequent visit must recheck the action (see revocation below).
    console.log('327 常规确认失答请求顺序',timeline.join('/'));
    const dev = await developmentRemount(page);
    const firstReceipts = dev ? [key, key] : [key];
    expect(timeline).toEqual(dev
      ? ['回执','拟发','工资','工资','回执','工资']
      : ['回执','拟发','工资','工资']);
    expect(receipts).toEqual(firstReceipts);
    expect(proposal).toEqual(['true']);
    expect(desk).toEqual(dev ? ['true','true','true'] : ['true','true']);
    expect(activity()===after).toBe(true);
    console.log('327 常规确认失答，提交、查回、拟发、被动工资单，活动未变',writes,receipts.length,proposal.length,desk.length);
    const receipt = () => page.waitForResponse(r=>r.url().endsWith('/command-receipts/'+key));
    await page.evaluate(()=>window.dispatchEvent(new Event('blur')));
    await expect(saved).toHaveCount(0);
    await command({operation:'grant.revoke',id:seal.grant,revision:1});
    try {
      const [denied] = await Promise.all([receipt(),page.evaluate(()=>window.dispatchEvent(new Event('focus')))]);
      expect(denied.status()).toBe(404);
      await expect(button(page,'重读原件')).toBeEnabled();
      await expect(saved).toHaveCount(0);
      await expect(link(page,'查看工资原件')).toHaveCount(0);
    } finally {
      seal.grant = await command({ operation:'grant.issue', source:'duty', ...seal.binding });
    }
    // Shell focus can issue its own, unrelated active reads. Isolate
    // the explicit receipt retry from that navigation.
    const beforeRecheck = activity();
    const [visible] = await Promise.all([receipt(),button(page,'重读原件').press('Enter')]);
    expect(visible.status()).toBe(200);
    await expect(saved).toBeVisible();
    expect(writes).toBe(1);
    expect(activity()===beforeRecheck).toBe(true);
    // A focus refresh remounts the panel. The explicit retry only updates it.
    expect(receipts).toEqual([...firstReceipts, ...firstReceipts, key]);
    console.log('327 同页单撤封存权查不到，恢复重读原号，无重发、无续期',receipts.length);
    return value;
  } finally {
    page.off('request',see);
    await page.unroute(match,lose);
  }
}

async function twoMonths327(page: Page, manager: Page, info: TestInfo, width: number) {
  page.setDefaultTimeout(35_000);
  manager.setDefaultTimeout(35_000);
  const name = '两岗办理' + randomUUID().slice(0, 7);
  const s = await regular045(manager, page, name, true);
  const { assignmentId, authorityId, personId, instanceId, calendars, post: { side } } = s;
  if (!side) throw Error('缺少兼岗');
  expect(new Set(s.groups.map(g => g.id)).size).toBe(2);
  expect(new Set(calendars.map(c => c.id)).size).toBe(4);
  expect(s.accounts).toHaveLength(2);
  const results: Evidence[] = [];
  let net = 0;
  for (const [index, sample] of (['R07', 'R08', 'R08A'] as const).entries()) {
    const extra = sample === 'R08A';
    if (extra) page.on('response', r => {
      const url = new URL(r.url());
      if (url.pathname.endsWith('/settlement') && r.request().method() === 'GET' && r.status() === 503) {
        void r.json().then(body => {
          const timing = r.request().timing();
          const code = String(body?.code ?? body?.error?.code ?? '');
          console.log('327 八月候选未取到', /^[A-Za-z0-9_]{1,60}$/.test(code) ? code : '未给码', timing.responseStart, timing.responseEnd);
        }).catch(() => console.log('327 未取得错误码'));
      }
      if (url.pathname.startsWith('/api/v1/') && (r.request().method() === 'POST' || url.pathname.endsWith('/settlement')))
        console.log('327 八月追加', r.request().method(), url.pathname.split('/').pop(), r.status());
    });
    const month = index ? '2025-08' : '2025-07';
    const day = month + '-01', paid = month + (extra ? '-29' : '-25');
    const calendar = calendars[index ? 2 : 0];
    const periodId = calendar.periodId;
    expect(calendars[index ? 3 : 1].periodId).toBe(periodId);
    const e: Evidence = { sample, month, assignmentId, side, periodId, opening: s.openingRevision, ledger: s.ledgerId };
    const { post, select, capture, field, section } = netMenuTools(page, e, info, width, '327 双岗 ' + sample);
    const pick = async () => {
      await select('扣缴范围', s.scopeId);
      await select('人员', name);
    };
    if (!extra) {
      await use045(page, s.logins.social);
      await regularMenu045(page, '参缴', '参缴义务');
      await page.getByLabel(/^业务日期/).fill(day);
      const person = async () => {
        await select('经办账户', '社保');
        await select('人员', name);
      };
      await person();
      await select('任职', assignmentId);
      await link(page, '查看任职参缴义务').press('Enter');
      await button(page, '选择参缴登记').press('Enter');
      await person();
      await select('承担任职', assignmentId);
      for (const kind of ['养老保险', '医疗保险', '失业保险', '工伤保险']) await select('参缴登记', kind);
      await button(page, '追加其他账户的登记').press('Enter');
      await select('其他经办账户', '公积金');
      await select('参缴登记', '住房公积金');
      const obligation = await post('核定参缴义务', 'contribution/assignments/' + assignmentId + '/assessment');
      expect(obligation.sent.enrollmentRevisions).toEqual(s.enrollmentRevisions);
      e.contribution = obligation.result.revision;
      await expect(field('核定修订')).toHaveText(e.contribution);
      await capture(sample + '-两账户义务');
    } else e.contribution = results[1].contribution;
    await use045(page, s.logins.payroll);
    if (extra) {
      await payrollMenu(page, '一次计薪输入');
      await button(page, '新建').press('Enter');
      await chooseOption(page, '所属期', month);
      await page.getByLabel('业务日').fill('2025-08-28');
      await chooseOption(page, '任职、工资日历与项目', /八月独立定额/);
      await page.getByLabel('金额（元）').fill('2000');
      const add = await post('送交', 'payroll/inputs');
      expect(add.sent).toMatchObject({ directive: 'ADD', value: { amount: '2000' },
        target: { assignmentId, calendarId: calendar.id, periodId, elementId: s.element, businessAt: '2025-08-28' } });
      e.addition = add.result.id;
    }
    const base = 'payroll/assignments/' + assignmentId;
    for (const id of [side, assignmentId]) {
      await deskRow(page, name, id, month);
      const trial = await post('执行试算', 'payroll/assignments/' + id + '/trials');
      expect(trial.sent.periodId).toBe(periodId);
      e[id] = trial.result.id;
      e['试算-' + id] = e['执行试算'];
      await expect(page).toHaveURL(url => url.searchParams.get('trial') === e[id]);
      // The trial URL changes before the result is read and focused.
      // Wait for that keyboard handoff before opening the next task.
      await expect(page.getByRole('heading', { name: '试算结果', exact: true })).toBeFocused({ timeout: 35_000 });
    }
    await link(page, '拟发清单').press('Enter');
    await page.getByLabel(/^拟发日/).fill(paid);
    await page.getByLabel(/^拟发顺序/).fill('1');
    if (extra) await page.getByLabel('追加所依据的封存结果').selectOption(results[1].result);
    for (const id of [assignmentId, side])
      await section('任职 ' + id).getByLabel('原试算').selectOption(e[id]);
    if (extra) await page.getByRole('checkbox', { name: /^追加输入/ }).press('Space');
    const proposal = await post('建立拟发清单', base + '/income-proposals');
    expect([...proposal.sent.trialIds].sort()).toEqual([e[assignmentId], e[side]].sort());
    if (extra) expect(proposal.sent).toMatchObject({ previousResultId: results[1].result, additionalInputIds: [e.addition] });
    e.proposal = proposal.result.id;
    await expect(field('清单号')).toHaveText(e.proposal);
    await expect(field('应发')).toHaveText(extra ? '2,000.00 元' : '20,000.00 元');
    await expect(field('个人拟扣')).toHaveText(extra ? '0.00 元' : '1,550.00 元');
    if (index === 0) await checkProposalRights327(page, manager, s, e, base + '/income-proposals');
    await use045(page, s.logins.tax);
    await regularMenu045(page, '个税扣缴', '税务评估');
    await page.getByLabel(/^业务日期/).fill(day);
    await pick();
    await select('任职', assignmentId);
    await link(page, '查看任职税务评估').press('Enter');
    await button(page, '按拟发清单评估').press('Enter');
    await page.getByLabel(/^拟发日/).fill(paid);
    await pick();
    await select('税务累计账', s.ledgerId);
    await select('拟发清单', e.proposal);
    const assessment = await post('评估个税', 'tax/assignments/' + assignmentId + '/assessment');
    expect(assessment.sent).toMatchObject({ ledgerId: s.ledgerId, openingRevision: s.openingRevision,
      expectedVersion: index + 1, proposalId: e.proposal, proposalRevision: proposal.result.revision });
    e.assessment = assessment.result.revision;
    e.member = assessment.result.memberId;
    await expect(field('本次税额')).toHaveText(extra ? '172.00 元' : '403.50 元');
    await use045(page, s.logins.payroll);
    const wages = async () => {
      await deskRow(page, name, assignmentId, month);
      await link(page, '工资封存与更正').press('Enter');
    };
    const prepare = async () => {
      await wages();
      await link(page, '准备正式封存').press('Enter');
      await page.getByLabel(/^业务日期/).fill(paid);
      await select('拟发清单', e.proposal);
      await select('评估修订', e.assessment);
      const draft = await post('生成待确认工资', base + '/settlement/prepare');
      e.candidate = draft.result.id;
      await expect(page.getByText('已保存候选 · ' + e.candidate)).toBeVisible();
      await link(page, '查看工资原件').press('Enter');
      await expect(page).toHaveURL(u => u.searchParams.get('candidate') === e.candidate);
    };
    await prepare();
    if (!index) {
      e.firstPrepare = e['生成待确认工资'];
      e.firstCandidate = e.candidate;
      const cancelled = await post('取消候选', base + '/settlement/cancel');
      expect(cancelled.sent).toMatchObject({ periodId, candidateId: e.firstCandidate });
      expect(cancelled.result).toMatchObject({ id: e.firstCandidate, state: 'CANCELLED' });
      await expect(page.getByText('已取消候选 · ' + e.firstCandidate)).toBeVisible();
      await expect(button(page, '确认封存')).toHaveCount(0);
      await prepare();
      expect(e.firstCandidate).not.toBe(e.candidate);
      expect(e.firstPrepare).not.toBe(e['生成待确认工资']);
      console.log('327 七月取消重办', e.firstCandidate, e.candidate);
    }
    const sealed = index ? await post('确认封存', base + '/settlement/confirm')
      : await lostConfirmation327(page, manager, s, e, base + '/settlement/confirm');
    expect(sealed.sent.candidateId).toBe(e.candidate);
    e.result = sealed.result.id;
    await expect(page.getByText('已确认封存 · ' + e.result)).toBeVisible();
    await link(page, '查看工资原件').press('Enter');
    await expect(field('封存原号')).toHaveText(e.result);
    const change = section('本次变动'), total = section('全月合计');
    await expect(field('个人实扣', change)).toHaveText(extra ? '0.00 元' : '1,550.00 元');
    await expect(field('净薪', change)).toHaveText(extra ? '1,828.00 元' : '18,046.50 元');
    await expect(field('个人实扣', total)).toHaveText('1,550.00 元');
    await expect(field('净薪', total)).toHaveText(extra ? '19,874.50 元' : '18,046.50 元');
    await capture(sample + '-封存');
    console.log('327 双岗封存', sample, e.result, e.member);
    if (!index) {
      await expect(button(page, '发布工资单')).toHaveCount(0);
      await use045(page, s.publisherLogin!);
      await wages();
      await page.locator('#result-choice').selectOption(e.result);
      await expect(field('封存原号')).toHaveText(e.result);
      await expect(link(page, '准备正式封存')).toHaveCount(0);
      const publish = 'payroll/results/' + e.result + '/publish';
      const issued = await post('发布工资单', publish);
      expect(issued.result.operator).toBe(s.publisherLogin);
      const replay = await request(page, 'POST', '/api/v1/' + publish, issued.sent, e['发布工资单']);
      expect(replay.status, replay.body.message).toBe(200);
      expect(replay.body).toEqual(issued.result);
      e.slip = issued.result.id;
      expect(e.slip).toMatch(/^[a-f0-9-]{36}$/);
      expect(issued.result.resultId).toBe(e.result);
      expect(issued.result.replaces).toBeUndefined();
      await expect(field('已发布工资单')).toContainText(e.slip);
      const expectResultLink = () => {
        const params = new URL(page.url()).searchParams;
        expect(params.getAll('assignment')).toEqual([assignmentId]);
        expect(params.getAll('period')).toEqual([periodId]);
        expect(params.getAll('month')).toEqual([month]);
        expect(params.getAll('result')).toEqual([e.result]);
      };
      expectResultLink();
      const saved = page.url();
      for (const job of [assignmentId, side]) {
        const trial = page.locator('#wage-trial-' + e.result + '-' + e[job]);
        const details = section('已确认工资').getByText('项目明细及采用原件', { exact: true });
        if (!await trial.isVisible()) await details.press('Enter');
        const path = '/payroll/workbench?' + new URLSearchParams({ period: periodId, assignment: job, trial: e[job] });
        await expect(trial).toHaveAttribute('href', path);
        const [original] = await Promise.all([
          page.waitForResponse(r => r.request().method() === 'GET' &&
            new URL(r.url()).pathname === '/api/v1/payroll/trials/' + e[job]),
          trial.press('Enter'),
        ]);
        expect(original.status()).toBe(200);
        expect(await original.json()).toMatchObject({ id: e[job], assignmentId: job, periodId,
          gross: job === side ? '8000.00' : '12000.00' });
        await expect(page).toHaveURL(new URL(path, saved).href);
        const facts = section('试算结果');
        await expect(field('工资期', facts)).toContainText(month);
        await expect(field('基本工资试算毛薪', facts)).toHaveText(job === side ? '8,000.00 元' : '12,000.00 元');
        await button(page, '返回工资封存与更正').press('Enter');
        await expect(trial).toBeFocused();
        await expect(trial).toBeInViewport();
        expectResultLink();
        expect(await trial.evaluate(link => {
          const r = link.getBoundingClientRect();
          return document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2) === link;
        })).toBe(true);
        const originals = page.locator('[id^="wage-trial-' + e.result + '-"]');
        await expect(originals).toHaveCount(2);
        const gap = await originals.evaluateAll(links => {
          const [a, b] = links.map(link => link.getBoundingClientRect());
          return Math.max(b.left - a.right, b.top - a.bottom);
        });
        expect(gap).toBeGreaterThanOrEqual(8);
        await expect(field('已发布工资单')).toContainText(e.slip);
        await expect(field('封存原号')).toHaveText(e.result);
        console.log('327 工资单原试算已核对', job, e[job], periodId);
      }
      await capture('R07-工资单原件');
      const read = s.publisher.find(g => g.targetId === assignmentId && g.actions.includes('payroll.read'))!;
      const revoke = await request(manager, 'POST', '/api/v1/access/commands', {
        operation: 'grant.revoke', instanceId, requestId: randomUUID(), subject: read.subject, id: read.grant, revision: 1,
      });
      expect(revoke.status, revoke.body.message).toBe(200);
      const [denied] = await Promise.all([
        page.waitForResponse(r => {
          const url = new URL(r.url());
          return r.request().method() === 'GET' && url.pathname === '/api/v1/' + base + '/settlement' &&
            url.searchParams.getAll('periodId').length === 1 && url.searchParams.get('periodId') === periodId;
        }),
        page.goto(saved),
      ]);
      expect([403, 404]).toContain(denied.status());
      await expect(button(page, '重新读取')).toBeEnabled();
      const message = await denied.text();
      for (const value of [e.slip, e.result, e[assignmentId], e[side], '18,046.50', '1,550.00']) {
        expect(message).not.toContain(value);
        await expect(page.locator('body')).not.toContainText(value);
      }
      expect(message).not.toMatch(/grossCents|netCents|1804650|155000|payslip/i);
      await expect(link(page, '准备正式封存')).toHaveCount(0);
      await expect(button(page, '发布工资单')).toHaveCount(0);
      console.log('327 首张工资单原件返回、撤读', e.slip, denied.status());
    }

    const control = async () => {
      await use045(page, s.logins.income);
      await regularMenu045(page, '个税扣缴', '所得确认');
      await page.getByLabel(/^业务日期/).fill(day);
      await pick();
      const [read] = await Promise.all([
        page.waitForResponse(r => r.request().method() === 'GET' &&
          /^\/api\/v1\/tax\/commitments\/[0-9a-f-]{36}$/.test(new URL(r.url()).pathname)),
        select('所得确认控制记录', paid),
      ]);
      expect(read.status()).toBe(200);
      const detail = await read.json();
      expect(detail).toMatchObject({ resultId: e.result, memberId: e.member, revision: e.assessment, status: 'pending' });
      await expect(field('工资结果')).toHaveText(e.result);
      return detail;
    };
    e.promise = (await control()).commitmentId;
    await expect(button(page, '确认所得')).toHaveCount(0);
    await use045(page, s.logins.bank);
    await wages();
    if (extra) await page.getByLabel(/^选择确认记录/).selectOption(e.result);
    await expect(field('封存原号')).toHaveText(e.result);
    await link(page, '付款与到账').press('Enter');
    const path = 'payment/results/' + e.result;
    await button(page, '建立付款请求').press('Enter');
    const { result: payment } = await post('建立付款请求', path);
    e.payment = payment.id;
    const jobs = extra ? [assignmentId] : [assignmentId, side];
    expect(payment.lines).toHaveLength(jobs.length);
    const targets = jobs.map((Assignment, pos) => {
      const row = payment.lines.find((v: { assignmentId: string }) => v.assignmentId === Assignment);
      expect(row).toMatchObject({ payerId: authorityId, cents: extra ? 182800 : pos ? 800000 : 1004650, creditedCents: 0 });
      return { Line: row.id, Assignment, Payer: authorityId };
    });
    const original = await channel327(page, instanceId, {
      ID: e.promise, Revision: e.assessment, Result: e.result, Person: personId, Period: periodId, Authority: authorityId,
    }, e.payment, targets, sample);
    expect(original.day).toBe(paid);
    e.bank = original.credit();
    for (const line of original.lines) {
      await button(page, '登记逐笔到账').press('Enter');
      if (!extra) await chooseOption(page, '付款行', new RegExp(line.Line));
      await page.getByLabel(/^渠道回执号/).fill(line.Reference);
      await page.getByLabel(/^本次到账金额/).fill((line.Cents / 100).toFixed(2));
      const credit = await post('登记逐笔到账', path);
      expect(credit.sent).toMatchObject({ lineId: line.Line, requestId: e.payment, reference: line.Reference });
      e['到账-' + line.Line] = e['登记逐笔到账'];
    }
    await button(page, '查询原付款请求').press('Enter');
    const observed = await post('查询原付款请求', path);
    expect(observed.result).toMatchObject({ id: e.payment, status: 'CREDITED' });
    await expect(field('逐笔到账').first()).toContainText(original.event);
    for (const row of observed.result.lines) {
      expect(row.creditedCents).toBe(row.cents);
      net += row.creditedCents;
    }
    e.income = await original.income();
    const ready = await control();
    expect(ready.commitmentId).toBe(e.promise);
    expect(ready.recognitionPreview).toMatchObject({ status: 'ready', grossCents: extra ? 200000 : 2000000,
      personalCents: extra ? 0 : 155000, taxCents: extra ? 17200 : 40350, netCents: extra ? 182800 : 1804650, incomeDate: paid });
    const income = await post('确认所得', 'tax/commitments/' + e.promise + '/recognitions');
    expect(income.result).toMatchObject({ commitmentId: e.promise, memberId: e.member, revision: e.assessment, resultId: e.result });
    e.recognition = income.result.recognitionId;
    await expect(field('所得确认号')).toHaveText(e.recognition);
    await capture(sample + '-所得');
    await use045(page, s.logins.cost);
    await wages();
    if (extra) await page.getByLabel(/^选择确认记录/).selectOption(e.result);
    await expect(field('封存原号')).toHaveText(e.result);
    await link(page, '成本与过账').press('Enter');
    const cost = 'cost/results/' + e.result;
    if (!extra) {
      await button(page, '开放会计期').press('Enter');
      await post('开放会计期', cost);
    }
    await button(page, '生成成本凭证').press('Enter');
    const { result: journal } = await post('生成成本凭证', cost);
    e.journal = journal.id;
    await expect(field('凭证号')).toHaveText(e.journal);
    const expected = extra ? [200000] : [307000, 800000, 1200000];
    expect(journal.entries.map((r: { deltaCents: number }) => r.deltaCents).sort((a: number, b: number) => a - b)).toEqual(expected);
    for (const row of journal.entries) {
      expect(row.assignmentId).toBe(row.deltaCents === 800000 ? side : assignmentId);
      expect(row.payerId).toBe(authorityId);
      expect(row.item === 'EMPLOYER_CONTRIBUTION').toBe(row.deltaCents === 307000);
    }
    await button(page, '登记过账回执').press('Enter');
    const gl = 'GL-' + randomUUID();
    await page.getByLabel(/^渠道回执号/).fill(gl);
    const posted = await post('登记过账回执', cost);
    expect(posted.result).toMatchObject({ id: e.journal, receipt: gl });
    await expect(field('总账过账')).toContainText(gl);
    if (sample !== 'R08') {
      await button(page, '关闭会计期').press('Enter');
      await post('关闭会计期', cost);
    }
    results.push(e);
    console.log('327 双岗实付、所得、过账', sample, e.payment, e.recognition, e.journal, net);
    await info.attach('327 双岗原号 ' + sample, { body: JSON.stringify(e), contentType: 'application/json' });
  }
  expect(net).toBe(3792100);
  expect(new Set(results.map(e => e.result)).size).toBe(3);
}

for (const width of [1440, 1280]) {
  test('045 实口 327 双岗两月及追加 ' + (width === 1440 ? '1440×900' : '原生 200%'), async ({ page: manager }, info) => {
    test.setTimeout(1_800_000);
    const browser = await nativeZoomBrowser(true, width);
    try {
      const { page } = browser;
      await page.goto('/');
      await calibrateDesktopWindow(page, width);
      await browser.setZoom(width === 1440 ? 1 : 2);
      expect(await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]))
        .toEqual(width === 1440 ? [1440, 900, 1] : [640, 450, 2]);
      try {
        await twoMonths327(page, manager, info, width);
      } catch (error) {
        const path = info.outputPath('双岗办理失败-' + width + '.png');
        await captureDesktopWindow(page, path, width, 900);
        await info.attach('327 经办窗口', { path, contentType: 'image/png' });
        throw error;
      }
    } finally { await browser.close(); }
  });
}
