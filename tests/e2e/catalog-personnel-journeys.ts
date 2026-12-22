import { declareAuthorities, restoreAssessment } from './payroll-history-support';
import { randomUUID } from 'node:crypto';
import { expect, test, type Page } from './fixtures';
import { catalog, openCatalog } from './catalog-support';
import { openPersonnel } from './app-navigation';
import { seed, issueAppointment } from './hire-fixture';
import { preparePay, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { seedAward } from './payroll225-support';
import { reach308, seed308 } from './staffing308-support';
import { seedPosition } from './staffing312-support';

const heading = (page: Page, name: string) => page.getByRole('heading', { name, exact: true });
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const link = (page: Page, name: string) => page.getByRole('link', { name, exact: true });

async function follow(page: Page, key: string, name: string, steps: string[], person: string) {
  await test.step(key + ' · ' + ['人员', '人员', ...steps].join(' → '), async () => {
    await openCatalog(page);
    const search = page.getByRole('textbox', { name: '查询对象名称' });
    await search.fill(name);
    await search.press('Enter');
    const row = page.getByRole('grid').getByRole('link', { name, exact: true });
    await expect(row).toHaveAttribute('href', new RegExp(catalog + '/' + key + '\\?'));
    await row.press('Enter');
    await expect(heading(page, name)).toBeVisible();
    const overview = page.locator('section').filter({ has: heading(page, '业务概览') });
    await expect(overview.getByText(['人员', '人员', ...steps].join(' → '), { exact: true })).toBeVisible();
    await expect(link(page, '前往办理入口')).toHaveAttribute('href', '/personnel/employees');
    // Follow the published menu literally, including the personnel application.
    await openPersonnel(page);
    await expect(page).toHaveURL(/\/personnel\/employees$/);
    const people = page.getByRole('textbox', { name: '姓名或人员编号' });
    await people.fill(person);
    await people.press('Enter');
    const target = page.getByRole('grid').locator('a[data-object-link]').filter({ hasText: person });
    await expect(target).toHaveCount(1);
    await target.press('Enter');
    await expect(heading(page, person)).toBeVisible();
  });
}

async function tab(page: Page, name: string) {
  const target = page.getByRole('tab', { name, exact: true });
  await target.click();
  await expect(target).toHaveAttribute('aria-selected', 'true');
}

export async function personalProfilePaths(page: Page) {
  const sample = await seed(page);
  await follow(page, 'person', '人员档案', [], sample.name);
  for (const [key, name, section] of [
    ['document', '身份证件', '身份证件'],
    ['address', '个人地址', '地址'],
    ['contact', '联系方式', '联系方式'],
    ['relative', '家庭成员与紧急联系人', '家庭成员与紧急联系人'],
    ['education', '教育经历', '教育经历'],
    ['credential', '专业技术与资格证书', '专业技术职称、职业资格与技能等级证书'],
    ['bank', '人员银行账户', '银行账户'],
  ]) {
    await follow(page, key, name, ['个人资料', section], sample.name);
    await tab(page, '个人资料');
    await reach308(page, heading(page, section));
    await expect(heading(page, section)).toBeInViewport();
  }
}

export async function staffingPaths(page: Page) {
  const arrival = '2026-06-01';
  const sample = await seed(page, true, arrival, { arrival });
  const decision = await issueAppointment(page, sample, true, arrival);
  await follow(page, 'appoint', '任用决定原单', ['办理入职', '拟任安排', '任用依据'], sample.name);
  await link(page, '办理入职').click();
  await expect(heading(page, '拟任安排')).toBeVisible();
  await page.getByRole('combobox', { name: '任用依据' }).click();
  await page.getByRole('option', { name: decision.number }).click();
  await expect(button(page, '保存')).toBeEnabled();
  const saved = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/hires' && r.request().method() === 'POST');
  await button(page, '保存').click();
  const hire = await saved;
  expect(hire.status()).toBe(200);
  const { assignment, employment } = await hire.json();
  await expect(heading(page, '本人办理历史')).toBeVisible();

  for (const [key, name, label] of [
    ['employment', '工作关系', '工作关系'], ['appointrow', '任用名单人员行', '名单行'],
  ]) {
    await follow(page, key, name, ['本人办理历史', '查看原办理', label], sample.name);
    await link(page, '本人办理历史').click();
    await button(page, '查看原办理').click();
    await expect(page.getByText('工作关系 ' + employment, { exact: true })).toBeVisible();
    await expect(page.getByText('名单行 ' + decision.line + '，修订 ' + decision.version, { exact: true })).toBeVisible();
  }

  await follow(page, 'assignment', '任职', ['职务信息'], sample.name);
  await tab(page, '职务信息');
  await expect(heading(page, '任职安排')).toBeVisible();
  await follow(page, 'contract', '工作关系合同', ['职务信息', '工作关系合同'], sample.name);
  await tab(page, '职务信息');
  await expect(heading(page, '工作关系合同')).toBeVisible();
  await button(page, '订立合同').click();
  const number = '目录合同-' + randomUUID().slice(0, 8);
  await page.getByLabel(/^合同编号/).fill(number);
  await button(page, '保存合同').press('Enter');
  await expect(button(page, number)).toHaveAttribute('aria-pressed', 'true');

  const family = await seed308(page, 'jobfamily');
  const position = await seedPosition(page, 'position', family.id);
  const day = '2026-06-15';
  const policies = await request(page, 'GET', '/api/v1/assignment-policies');
  expect(policies.status).toBe(200);
  const transfer = policies.body.rows.find((r: {category: string; purpose: string; from: string; until?: string}) =>
    r.category === 'Employee' && r.purpose === 'transfer' && r.from <= day && (!r.until || day < r.until));
  if (!transfer) {
    await postAwardFixture(page, 'assignment-policies', { expectedVersion: policies.body.version,
      row: { id: randomUUID(), category: 'Employee', purpose: 'transfer', mode: 'PositionCounted', from: day, until: '2026-06-16' } });
  }
  await postAwardFixture(page, 'staffing-quotas', { positionId: position.id, effectiveDate: day, quota: 1, reason: '合成岗位核编' });
  const dispatch = await postAwardFixture(page, 'appointment-decisions', {
    source: randomUUID(), number: '合成派岗' + sample.name, roster: false,
    rows: [{ person: sample.id, employer: { id: sample.employerId, name: sample.employer },
      position: { id: position.id, name: position.name }, arrival: day }],
  });
  const proof = await postAwardFixture(page, 'assignments/' + assignment + '/duty-observations', {
    dispatch, issuer: '目录合成考勤室', number, from: day, lastDay: day, observedThrough: day,
  });
  await follow(page, 'observation', '核实的出勤原件',
    ['职务信息', '新增记录', '办理类型', '补录实际履职', '实际履职岗位', '引用已有资料'], sample.name);
  await tab(page, '职务信息');
  await button(page, '新增记录').click();
  await page.getByRole('combobox', { name: /办理类型/ }).click();
  await page.getByRole('option', { name: '补录实际履职' }).click();
  const date = page.getByRole('textbox', { name: /^实际履职开始日/ });
  await date.fill(day);
  await date.press('Tab');
  await expect(page.getByRole('combobox', { name: '引用已有资料' })).toHaveCount(0);
  await page.getByRole('combobox', { name: /实际履职岗位/ }).fill(position.name);
  await page.getByRole('option', { name: position.name, exact: true }).click();
  await page.getByRole('combobox', { name: '引用已有资料' }).click();
  await page.getByRole('option', { name: '目录合成考勤室 · ' + number, exact: true }).click();
  await expect(page.getByText(proof.version, { exact: true })).toBeVisible();
  await button(page, '取消').click();
  await page.getByRole('dialog').getByRole('button', { name: /放弃/ }).click();
}

export async function payAndTimePaths(page: Page) {
  const sample = await preparePay(page, { deferRateChange: true, name: '目录薪酬' + randomUUID().slice(0, 8) });
  const { award } = await seedAward(page, sample.assignment, sample.planId, '2026-11-01', '12000');
  for (const [key, name, section] of [
    ['award', '个人基本工资核定', '个人基本工资'],
    ['payDelivery', '基本工资核定下发', '个人基本工资'],
    ['personalAllowance', '个人待遇核给', '个人待遇'],
  ]) {
    await follow(page, key, name, ['薪酬', section], sample.name);
    await tab(page, '薪酬');
    if (section === '个人待遇') await link(page, section).click();
    await expect(heading(page, section)).toBeVisible();
    if (section === '个人基本工资') await expect(page.getByText(/^12,000(?:\.00)? 元\/月$/)).toBeVisible();
    if (key === 'payDelivery') {
      await tab(page, '变更日志');
      const log = page.getByRole('table', { name: '变更日志' });
      const original = log.getByRole('row').filter({ hasText: '首次定薪' }).getByRole('link', { name: '查看当次资料' });
      await original.press('Enter');
      await expect(heading(page, '首次定薪原件')).toBeVisible();
      const source = new URL(page.url()).searchParams;
      expect([source.get('award'), source.get('awardRevision')]).toEqual([award.awardId, award.revision]);
    }

  }
  for (const [key, name, label, title] of [
    ['attendanceMonth', '任职出勤月结', '出勤月结', '出勤月结'],
    ['unpaidAbsence', '已确认无薪缺勤', '无薪缺勤', '已确认无薪缺勤'],
  ]) {
    await follow(page, key, name, ['职务信息', '工时与税费', label], sample.name);
    await tab(page, '职务信息');
    await expect(heading(page, '工时与税费')).toBeVisible();
    await page.getByLabel('办理所属月').fill('2026-11');
    await link(page, label).press('Enter');
    await expect(heading(page, title)).toBeVisible();
    await expect(button(page, '登记并确认')).toBeEnabled();
    const params = new URL(page.url()).searchParams;
    expect([params.get('assignment'), params.get('month')]).toEqual([sample.assignment, '2026-11']);
  }
  await declareAuthorities(page, sample.employerId);
  for (const [key, name, label, kind] of [
    ['taxAssessment', '个税计算结果', '税务评估', 'tax'],
    ['contributionObligation', '参缴义务', '参缴义务', 'contribution'],
  ] as const) {
    // Today's catalog targets the responsible module. Legacy records remain
    // reachable from the original personnel panel, with no creation rights.
    await page.goto(catalog + '/' + key);
    await expect(heading(page, name)).toBeVisible();
    await expect(link(page, '前往办理入口')).toHaveCount(0);
    const record = await restoreAssessment(page, sample, '2027-04', kind, '12000');
    await follow(page, 'attendanceMonth', '任职出勤月结', ['职务信息', '工时与税费', '出勤月结'], sample.name);
    await tab(page, '职务信息');
    await page.getByLabel('办理所属月').fill('2027-04');
    await expect(link(page, label)).toHaveAttribute('href', new RegExp('assignment=' + sample.assignment + '&month=2027-04&task=' + kind + '$'));
    const [read] = await Promise.all([
      page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + kind + '/assignments/' + sample.assignment + '/assessment'),
      link(page, label).press('Enter'),
    ]);
    expect(new URL(read.url()).searchParams.get('month')).toBe('2027-04');
    expect(read.status()).toBe(200);
    expect((await read.json()).record?.revision).toBe(record.revision);
    await expect(heading(page, label)).toBeVisible();
    await expect(page.getByText(record.revision, { exact: true })).toBeVisible();
    await expect(button(page, '登记' + label)).toHaveCount(0);
    await expect(button(page, '更正' + label)).toHaveCount(0);
    const params = new URL(page.url()).searchParams;
    expect([params.get('assignment'), params.get('month')]).toEqual([sample.assignment, '2027-04']);
    await button(page, '返回任职资料').press('Enter');
    await expect(page.getByLabel('办理所属月')).toHaveValue('2027-04');
    // The return target is rendered only after the new access request.
    // Never focus it from the test: restoration is part of the journey.
    await expect(link(page, label)).toBeVisible({ timeout: 12_000 });
    await expect(link(page, label)).toBeFocused();
  }
}
