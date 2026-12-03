import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from '../../../../tests/e2e/fixtures';
import { signIn } from '../../../../tests/e2e/hire-fixture';
import { request } from '../../../../tests/e2e/dated-object-support';
import { entry, postAwardFixture, preparePay } from '../../../../tests/e2e/compensation214-support';
import { declarePayer, deskRow, readySingleCalendar, seedAward, twoPosts } from '../../../../tests/e2e/payroll225-support';

const month = '2027-04';

async function basicPay(page: Page, name: string) {
  await signIn(page);
  const sample = await preparePay(page, { name, minimum: '2000', guidance: '8000', deferRateChange: true });
  await seedAward(page, sample.assignment, sample.planId, month + '-01', '8000');
  await postAwardFixture(page, 'payroll/mappings', {
    componentId: sample.componentId, purpose: 'BASE_PAY', item: 'BASIC',
    from: entry, frequency: 'MONTH', factor: 1, expectedRevision: '',
  });
  return sample;
}

async function declareAuthorities(page: Page, employer: string) {
  const path = 'legal-entities/' + employer + '/purposes';
  for (const role of ['withholding', 'contribution']) {
    const existing = await request(page, 'GET', '/api/v1/' + path);
    await postAwardFixture(page, path, {
      expectedVersion: existing.body.version,
      row: { id: randomUUID(), role, kind: 'declaration', from: entry, basis: '核查用合成登记' },
    });
  }
}

function statutorySource(employer: string, tax: boolean, gross = '8000') {
  return {
    authorityId: employer, region: '合成地区', basisKind: 'SYNTHETIC', evidence: '四月首版',
    amount: '0', ...(tax ? { gross } : { employerAmount: '0' }),
  };
}

test('月中改组名后，从第二段工资打开当时的归组原件', async ({ page }) => {
  const name = '分段原件样员';
  const sample = await basicPay(page, name);
  await declarePayer(page, sample.employerId);
  const groupBody = {
    code: 'F' + randomUUID().slice(0, 7), name: '上半月工资组', employerId: sample.employerId,
    from: entry, basis: 'CALENDAR', payDay: 10,
  };
  const group = await postAwardFixture(page, 'payroll/groups', groupBody);
  await postAwardFixture(page, 'payroll/assignments/' + sample.assignment + '/membership', {
    from: entry, basis: '任用通知', shares: [{ groupId: group.id, percent: '100' }],
  });
  await postAwardFixture(page, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  await postAwardFixture(page, 'payroll/groups', {
    ...groupBody, id: group.id, expectedVersion: group.revision, from: '2027-04-16', name: '下半月工资组',
  });
  await deskRow(page, name, sample.assignment, month);
  const response = page.waitForResponse(r => r.request().method() === 'POST' && r.url().endsWith('/trials'));
  await page.getByRole('button', { name: '执行试算', exact: true }).click();
  const trial = await (await response).json();
  expect(trial.lines.map((l: { member: { group: { name: string } } }) => l.member.group.name))
    .toEqual(['上半月工资组', '下半月工资组']);
  const originals = page.getByRole('link', { name: '查看归组原件', exact: true });
  await expect(originals).toHaveCount(2);
  await originals.nth(1).click();
  await expect(page.getByRole('heading', { name: '计薪归属原件' })).toBeVisible();
  const observed = await page.getByText(/^(上半月|下半月)工资组$/).innerText();
  console.log('第二段归组原件', trial.id, trial.lines[1].from, observed);
  expect(observed).toBe('下半月工资组');
});

test('封存书签的工资期与文字月份不一致时，不能以五月名义确认四月工资', async ({ page }) => {
  const name = '所属期核查样员';
  const sample = await basicPay(page, name);
  await readySingleCalendar(page, sample, month, true);
  await declareAuthorities(page, sample.employerId);
  for (const kind of ['tax', 'contribution']) {
    const inputs = statutorySource(sample.employerId, kind === 'tax');
    await postAwardFixture(page, kind + '/assignments/' + sample.assignment + '/assessment?month=' + month, inputs);
  }
  await deskRow(page, name, sample.assignment, month);
  await page.getByRole('link', { name: '工资封存与更正', exact: true }).click();
  const prepare = page.getByRole('button', { name: '准备正式封存', exact: true });
  await expect(prepare).toBeEnabled();
  const bookmark = new URL(page.url());
  const period = bookmark.searchParams.get('period');
  expect(bookmark.searchParams.get('month')).toBe(month);
  const desk = '/api/v1/payroll/assignments/' + sample.assignment + '/settlement?periodId=' + period;
  const [correct] = await Promise.all([
    page.waitForResponse(r => r.url().endsWith('/settlement/prepare')), prepare.click(),
  ]);
  expect(correct.status(), await correct.text()).toBe(200);
  const control = await correct.json();
  expect(control.month).toBe(month);
  const [cancelled] = await Promise.all([
    page.waitForResponse(r => r.url().endsWith('/settlement/cancel')),
    page.getByRole('button', { name: '取消候选', exact: true }).click(),
  ]);
  expect(cancelled.status(), await cancelled.text()).toBe(200);
  const before = (await request(page, 'GET', desk)).body;
  expect(before.candidates.map((c: { id: string; state: string }) => [c.id, c.state])).toEqual([[control.id, 'CANCELLED']]);
  expect(before.results || []).toHaveLength(0);
  bookmark.searchParams.set('month', '2027-05');
  await page.goto(bookmark.href);
  const heading = page.getByRole('heading', { name: /办理依据/ });
  await expect(heading.or(page.getByRole('alert')).first()).toBeVisible();
  const wrongMonth = (await heading.allTextContents()).some(t => t.includes('2027-05'));
  const responses: number[] = [];
  if (wrongMonth && await prepare.isVisible() && await prepare.isEnabled()) {
    const [prepared] = await Promise.all([
      page.waitForResponse(r => r.url().endsWith('/settlement/prepare')),
      prepare.click(),
    ]);
    responses.push(prepared.status());
    if (prepared.ok()) {
      const confirm = page.getByRole('button', { name: '确认封存', exact: true });
      await expect(confirm).toBeVisible();
      const [confirmed] = await Promise.all([page.waitForResponse(r => r.url().endsWith('/settlement/confirm')), confirm.click()]);
      responses.push(confirmed.status());
    }
  }
  const view = (await request(page, 'GET', desk)).body;
  const added = view.candidates.filter((c: { id: string }) => c.id !== control.id);
  const results = view.results || [];
  console.log('冲突书签', JSON.stringify({
    period, wrongMonth, responses, candidates: added.map((v: { month: string }) => v.month),
    results: results.map((v: { id: string; month: string }) => [v.id, v.month]),
  }));
  expect({ added: added.length, sealed: results.length }).toEqual({ added: 0, sealed: 0 });
});

test('工时和税费原件的准确修订、确认时刻与残缺书签', async ({ page }) => {
  const name = '来源核查样员';
  const sample = await basicPay(page, name);
  await readySingleCalendar(page, sample, month, true);
  await declareAuthorities(page, sample.employerId);
  await deskRow(page, name, sample.assignment, month);
  await page.getByRole('link', { name: '工资封存与更正', exact: true }).click();
  const settlement = page.url();
  for (const [kind, title] of [['absence', '无薪缺勤'], ['attendance', '出勤月结'], ['tax', '税务评估'], ['contribution', '参缴义务']]) {
    await page.goto(settlement);
    const source = page.getByRole('link', { name: title, exact: true });
    await expect(source).toBeVisible();
    const bookmark = new URL((await source.getAttribute('href'))!, page.url());
    const isWorktime = kind === 'attendance' || kind === 'absence';
    const path = (isWorktime ? 'worktime' : kind) + '/assignments/' + sample.assignment +
      (isWorktime ? '/' + kind : '/assessment') + '?month=' + month;
    const firstDay = kind === 'absence' ? '2027-04-08' : '2027-04-05';
    const inputs = isWorktime ? { days: 1, dates: [firstDay] } : statutorySource(sample.employerId, kind === 'tax');
    const first = await postAwardFixture(page, path, inputs);
    const current = await postAwardFixture(page, path, {
      ...inputs, expectedRevision: first.revision,
      ...(isWorktime ? { days: 2, dates: [firstDay, kind === 'absence' ? '2027-04-09' : '2027-04-06'] } : { evidence: '四月更正版' }),
    });
    const api = '/api/v1/' + path;
    const original = (await request(page, 'GET', api + '&revision=' + first.revision)).body.record;
    expect(original.revision).toBe(first.revision);
    bookmark.searchParams.set('revision', first.revision);
    await page.goto(bookmark.href);
    await expect(page.getByText(first.revision, { exact: true })).toBeVisible();
    const edit = page.getByRole('button', { name: /^更正/ });
    await expect(edit).toHaveCount(0);
    if (!isWorktime) {
      console.log('依据确认时刻', kind, first.revision, original.recordedAt ?? null);
      expect.soft(original.recordedAt, title + '原件应能查到确认时刻').toBeTruthy();
    }
    for (const values of [[''], [first.revision, current.revision]]) {
      bookmark.searchParams.delete('revision');
      for (const value of values) bookmark.searchParams.append('revision', value);
      const revisionQuery = values.map(value => '&revision=' + value).join('');
      const direct = await request(page, 'GET', api + revisionQuery);
      await page.goto(bookmark.href);
      const oldText = page.getByText(first.revision, { exact: true });
      const newText = page.getByText(current.revision, { exact: true });
      await expect(oldText.or(newText).or(page.getByRole('alert')).first()).toBeVisible();
      const rendered = { old: await oldText.isVisible(), current: await newText.isVisible(), edit: await edit.isVisible() };
      console.log('原件书签', kind, values.length === 1 ? '空' : '重复', direct.status, rendered);
      expect.soft([400, 404, 422], title + '应拒绝歧义修订').toContain(direct.status);
      expect.soft(rendered, title + '应停止显示具体原件及办理动作').toEqual({ old: false, current: false, edit: false });
    }
    expect((await request(page, 'GET', api)).body.record.revision).toBe(current.revision);
  }
});

test('两份任职同额时按到账回执行和次月凭证行查回原任职', async ({ page }) => {
  await signIn(page);
  const name = '双岗逐行核查';
  const sample = await twoPosts(page, { name, sideStart: '2027-04-01', sideAmount: '8000' });
  const group = await postAwardFixture(page, 'payroll/groups', {
    code: 'W' + randomUUID().slice(0, 7), name: '双岗月薪', employerId: sample.employerId,
    from: entry, basis: 'CALENDAR', payDay: 10,
  });
  for (const assignment of [sample.assignment, sample.side]) {
    await postAwardFixture(page, 'payroll/assignments/' + assignment + '/membership', {
      from: month + '-01', basis: '双岗任用通知', shares: [{ groupId: group.id, percent: '100' }],
    });
  }
  const calendar = await postAwardFixture(page, 'payroll/member-calendars', { groupId: group.id, month, payDate: '' });
  await declareAuthorities(page, sample.employerId);
  for (const kind of ['tax', 'contribution']) {
    const inputs = statutorySource(sample.employerId, kind === 'tax', '16000');
    await postAwardFixture(page, kind + '/assignments/' + sample.assignment + '/assessment?month=' + month, inputs);
  }
  const settlement = 'payroll/assignments/' + sample.assignment + '/settlement';
  const candidate = await postAwardFixture(page, settlement + '/prepare', { periodId: calendar.periodId });
  const seal = await postAwardFixture(page, settlement + '/confirm', { periodId: calendar.periodId, candidateId: candidate.id });
  const payment = 'payment/results/' + seal.id;
  const bank = await postAwardFixture(page, payment, { action: 'prepare' });
  expect(bank.lines.map((l: { cents: number }) => l.cents)).toEqual([800000, 800000]);
  const receipts: { reference: string; id: string; assignmentId: string }[] = [];
  for (const line of bank.lines) {
    const ref = 'F-' + randomUUID().slice(0, 8);
    receipts.push({ reference: ref, id: line.id, assignmentId: line.assignmentId });
    await postAwardFixture(page, payment, { action: 'credit', requestId: bank.id, lineId: line.id, amount: '100', reference: ref });
  }
  const journalPath = 'cost/results/' + seal.id;
  await postAwardFixture(page, journalPath, { action: 'open', postingMonth: '2027-05' });
  const voucher = await postAwardFixture(page, journalPath, { action: 'prepare', postingMonth: '2027-05' });
  expect([voucher.businessMonth, voucher.postingMonth]).toEqual(['2027-04', '2027-05']);
  expect(voucher.entries.map((line: { assignmentId: string }) => line.assignmentId).sort()).toEqual([sample.assignment, sample.side].sort());
  expect(voucher.entries.map((line: { deltaCents: number }) => line.deltaCents)).toEqual([800000, 800000]);

  await deskRow(page, name, sample.assignment, month);
  await page.getByRole('link', { name: '工资封存与更正', exact: true }).click();
  await page.getByRole('link', { name: '付款与到账', exact: true }).click();
  const api = (await request(page, 'GET', '/api/v1/' + payment)).body.records[0];
  for (const { reference, id, assignmentId } of receipts) {
    expect(api.history.find((o: { reference?: string }) => o.reference === reference).lineId).toBe(id);
    const row = page.locator('.object-detail-field').filter({ hasText: reference });
    await expect(row).toBeVisible();
    const label = await row.innerText();
    const anchors = await row.getByRole('link').evaluateAll(links => links.map(link => (link as HTMLAnchorElement).href));
    const evidence = [label, ...anchors].join(' ');
    const postLabel = assignmentId === sample.assignment ? '主岗' : '兼岗';
    console.log('部分到账', JSON.stringify({ reference, id, assignmentId, label, anchors }));
    expect.soft([id, assignmentId, postLabel].some(value => evidence.includes(value)),
      '两笔同额回执应能各自对应付款行或实际任职').toBe(true);
  }
  await page.getByRole('button', { name: '返回工资封存与更正' }).click();
  await page.getByRole('link', { name: '成本与过账', exact: true }).click();
  await expect(page.getByText(voucher.id, { exact: true })).toBeVisible();
  const rows = page.locator('.object-detail-field').filter({ has: page.getByText('BASIC', { exact: true }) });
  await expect(rows).toHaveCount(2);
  const labels = await rows.allInnerTexts();
  const destinations = await rows.evaluateAll(fields =>
    fields.map(field => Array.from(field.querySelectorAll('a[href]'), a => (a as HTMLAnchorElement).href).join(' ')));
  console.log('凭证行', JSON.stringify({
    id: voucher.id, businessMonth: voucher.businessMonth, postingMonth: voucher.postingMonth, labels, destinations,
  }));
  expect(new Set(labels.map((label, i) => label + destinations[i])).size, '两行应能区分实际任职或凭证原行').toBe(2);
});
