import { randomUUID } from 'node:crypto';
import { openPersonnel } from './app-navigation';
import { entry, postAwardFixture } from './compensation214-support';
import { request } from './dated-object-support';
import { expect, test } from './fixtures';
import { seed, signIn } from './hire-fixture';
import { calibrateDesktopWindow, nativeZoomBrowser } from './native-zoom-support';
import { settlementOperators } from './payroll226-operators';

for (const zoomed of [false, true]) {
  test('321 出勤确认与撤回分权、撤权拒办和同量重新确认 ' + (zoomed ? '原生 200%' : '1440×900'),
    async ({ page: admin }, info) => {
      test.setTimeout(180_000);
      await signIn(admin);
      const tag = randomUUID().slice(0, 8);
      const person = await seed(admin, true, entry, { name: '出勤撤回' + tag, arrival: entry });
      const { assignment } = await postAwardFixture(admin, 'hires', {
        person: person.id, employer: person.employerId, department: person.departmentId,
        job: person.jobId, arrival: entry, notice: '合成任职决定',
      });
      const month = '2027-06';
      const root = 'worktime/assignments/' + assignment + '/attendance';
      const path = '/api/v1/' + root + '/withdraw';
      const current = '/api/v1/' + root + '?month=' + month;
      const first = await postAwardFixture(admin, root + '?month=' + month, { days: 22 });
      const users = await settlementOperators(admin, { ...person, assignment }, tag, ['time'], (_, work) => work());
      const width = zoomed ? 1280 : 1440;
      const session = await nativeZoomBrowser(true, width);
      try {
        const page = session.page;
        page.setDefaultTimeout(15_000);
        await signIn(page, users.time!);
        await calibrateDesktopWindow(page, width);
        await session.setZoom(zoomed ? 2 : 1);
        const viewport = await page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]);
        expect(viewport).toEqual(zoomed ? [640, 450, 2] : [1440, 900, 1]);
        const { instanceId, subjectId: subject } = (await request(page, 'GET', '/api/v1/session')).body;
        const command = (operation: string, fields: object) => postAwardFixture(admin, 'access/commands', {
          instanceId, requestId: randomUUID(), operation, ...fields,
        });
        const issue = async (name: string) => {
          const { target: role } = await command('role.add', {
            version: { kind: 'role', name, effectiveOn: '1900-01-01', actions: ['worktime.attendance.withdraw'] },
            newScope: { kind: 'scope', name: name + '范围', targetKind: 'payroll_source_assignment', targetId: assignment },
            newFields: { kind: 'fields', name: name + '字段', readFields: [] },
          });
          return (await command('grant.issue', { subject, role, configId: role, source: 'duty' })).target;
        };
        await openPersonnel(page);
        const search = page.getByRole('textbox', { name: '姓名或人员编号' });
        await search.fill(person.name);
        await search.press('Enter');
        await page.locator('a[data-object-link][href*="/assignments/' + assignment + '"]')
          .filter({ hasText: person.name }).press('Enter');
        const job = page.getByRole('tab', { name: '职务信息', exact: true });
        if (await job.getAttribute('aria-selected') !== 'true') await job.press('Enter');
        await page.getByLabel('办理所属月').fill(month);
        const link = page.getByRole('link', { name: '出勤月结', exact: true });
        await expect(link).toHaveAttribute('href', /[?&]month=2027-06(?:&|$)/);
        await link.press('Enter');
        const button = (name: string) => page.getByRole('button', { name, exact: true });
        const open = button('撤回确认');
        const original = page.getByText(first.revision, { exact: true });
        await expect(original).toBeVisible();
        await expect(button('更正确认')).toBeVisible();
        await expect(open).toHaveCount(0);
        const body = { expectedRevision: first.revision };
        const withdraw = (key: string) => request(page, 'POST', path + '?month=' + month, body, key);
        expect((await withdraw(randomUUID())).status).toBe(403);
        const grant = await issue('撤回本岗出勤' + tag);
        await page.reload();
        const dialog = page.getByRole('dialog', { name: /撤回.*出勤月结确认/ });
        const submit = async () => {
          const [response] = await Promise.all([
            page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST'),
            dialog.getByRole('button', { name: '确认撤回', exact: true }).press('Enter'),
          ]);
          expect(response.request().postDataJSON()).toEqual(body);
          return response;
        };
        await open.press('Enter');
        const cancel = dialog.getByRole('button', { name: '取消', exact: true });
        await expect(cancel).toBeFocused();
        await cancel.press('Enter');
        await expect(open).toBeFocused();
        await open.press('Enter');
        await expect(dialog).toBeVisible();
        await command('grant.revoke', { subject, id: grant, revision: 1 });
        const denied = await submit();
        expect(denied.status()).toBe(403);
        expect(await denied.text()).not.toContain(first.revision);
        await expect(dialog).toBeHidden();
        await expect(original).toBeVisible();
        await expect(open).toHaveCount(0);
        expect((await request(page, 'GET', current)).body).toMatchObject({
          canConfirm: true, canWithdraw: false, record: { revision: first.revision, days: 22 },
        });

        await issue('恢复本岗撤回' + tag);
        await page.reload();
        await open.press('Enter');
        const posted = await submit();
        expect(posted.status(), await posted.text()).toBe(200);
        const withdrawn = await posted.json();
        expect(withdrawn).toMatchObject({ previous: first.revision, status: 'withdrawn' });
        expect(withdrawn.days).toBeUndefined();
        await expect(page.getByText('本期确认已撤回。', { exact: true })).toBeFocused();
        await expect(open).toHaveCount(0);
        await button('重新确认').press('Enter');
        const days = page.getByLabel('实际出勤天数');
        await expect(days).toHaveValue('');
        await days.fill('22');
        const [saved] = await Promise.all([
          page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/' + root && r.request().method() === 'POST'),
          button('确认保存').press('Enter'),
        ]);
        expect(saved.status(), await saved.text()).toBe(200);
        const latest = await saved.json();
        expect(latest).toMatchObject({ status: 'confirmed', previous: withdrawn.revision, days: 22 });
        await expect(page.getByText(latest.revision, { exact: true })).toBeVisible();
        const key = await posted.request().headerValue('Idempotency-Key');
        expect(key).toBeTruthy();
        const replay = await withdraw(key!);
        expect(replay.status).toBe(200);
        expect(replay.body).toEqual(withdrawn);
        expect((await request(page, 'GET', current)).body.record.revision).toBe(latest.revision);
        const prior = page.getByRole('link', { name: '查看前一修订', exact: true });
        await prior.press('Enter');
        await expect(page.getByText(withdrawn.revision, { exact: true })).toBeVisible();
        await expect(button('重新确认')).toHaveCount(0);
        await prior.press('Enter');
        await expect(original).toBeVisible();
        await expect(page.getByText('22 天', { exact: true })).toBeVisible();
        await expect(open).toHaveCount(0);
        await button('返回本次确认').press('Enter');
        await expect(prior).toBeFocused();
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
        await info.attach('出勤月结撤回与重确认', {
          body: JSON.stringify({ viewport, assignment, month, original: first.revision,
            withdrawal: withdrawn.revision, confirmed: latest.revision, denied: denied.status() }),
          contentType: 'application/json',
        });
      } finally {
        await session.close();
      }
    });
}
