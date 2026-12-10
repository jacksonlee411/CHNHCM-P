import { randomUUID } from 'node:crypto';
import { writeFile } from 'node:fs/promises';
import { expect, test, type Page } from './fixtures';
import { request } from './dated-object-support';
import { ensureEmployeePolicy, seed, signIn } from './hire-fixture';
import {
  calibrateDesktopWindow,
  captureDesktopWindow,
  nativeZoomBrowser,
} from './native-zoom-support';

test.describe.configure({ timeout: 210_000 });
test.use({ actionTimeout: 15_000 });
type Unit = {
  id: string;
  name: string;
  code: string;
  recordId: string;
  revision: string;
  sourceVersion: string;
};
type Scope = { area: Unit; subarea?: Unit; includeSubareas?: boolean };

async function prepare(admin: Page, steward: Page) {
  const suffix = randomUUID().slice(0, 7);
  const { instanceId } = (await request(admin, 'GET', '/api/v1/session')).body;
  const enterprise = (
    await request(admin, 'GET', '/api/v1/access/roles')
  ).body.targets.find((x: { kind: string }) => x.kind === 'enterprise').id;
  async function command(operation: string, body: object) {
    const r = await request(admin, 'POST', '/api/v1/access/commands', {
      operation,
      instanceId,
      requestId: randomUUID(),
      ...body,
    });
    expect(r.status, operation + ' · ' + (r.body.message ?? '')).toBe(200);
    return r.body.target as string;
  }
  async function role(
    title: string,
    kind: string,
    targetId: string,
    field: string | string[],
    write: boolean,
    actions: string[],
  ) {
    const name = title + suffix;
    return command('role.add', {
      version: { kind: 'role', name, effectiveOn: '1900-01-01', actions },
      newScope: {
        kind: 'scope',
        name: name + '范围',
        targetKind: kind,
        targetId,
      },
      newFields: {
        kind: 'fields',
        name: name + '字段',
        readFields: Array.isArray(field) ? field : [field],
        writeFields: write ? (Array.isArray(field) ? field : [field]) : [],
      },
    });
  }
  const grant = (subject: string, id: string, hrService?: Scope) =>
    command('grant.issue', {
      source: 'duty',
      subject,
      role: id,
      configId: id,
      hrService,
    });
  const sourceLogin = 'report-source-' + suffix;
  const sourceID = await command('account.create', {
    login: sourceLogin,
    owner: instanceId,
    password: 'admin1234567',
  });
  await signIn(steward, sourceLogin);
  for (const [label, act, write] of [
    ['查目录', 'hrservicecatalog.read', false],
    ['办目录', 'hrservicecatalog.maintain', true],
  ] as const)
    await grant(
      sourceID,
      await role(label, 'enterprise', enterprise, 'serviceCatalog', write, [
        act,
      ]),
    );
  async function catalog(
    code: string,
    name: string,
    parentId?: string,
  ): Promise<Unit> {
    const r = await request(
      steward,
      'POST',
      '/api/v1/hr-management-catalog/' + (parentId ? 'subareas' : 'areas'),
      {
        requestId: randomUUID(),
        action: 'create',
        effectiveDate: '1900-01-01',
        code: code + suffix,
        name,
        parentId,
      },
    );
    expect(r.status, r.body.message).toBe(200);
    return {
      id: r.body.id,
      sourceVersion: r.body.sourceVersion,
      recordId: r.body.recordId,
      revision: r.body.revision,
      code: code + suffix,
      name,
    };
  }
  const east = await catalog('E', '华东' + suffix),
    child = await catalog('S', '上海' + suffix, east.id),
    tree = { area: east, includeSubareas: true };
  await grant(
    sourceID,
    await role(
      '办原对象',
      'enterprise',
      enterprise,
      'serviceAssignment',
      true,
      ['hrserviceobject.register', 'hrserviceobject.transfer'],
    ),
  );
  await grant(
    sourceID,
    await role(
      '办服务移交',
      'hr_service',
      instanceId,
      'serviceAssignment',
      true,
      ['hrservice.assign', 'hrservice.transfer.out', 'hrservice.transfer.in'],
    ),
    tree,
  );
  await grant(
    sourceID,
    await role(
      '查服务来源',
      'hr_service',
      instanceId,
      'serviceResponsibility',
      false,
      [
        'hrservice.relationship.service.read',
        'hrservice.assignment.service.read',
      ],
    ),
    tree,
  );
  const sample = await seed(admin, true, '2026-01-01', {
    arrival: '2026-12-01',
    name: '报告林禾' + suffix,
  });
  const hired = await request(
    admin,
    'POST',
    '/api/v1/hires',
    {
      person: sample.id,
      employer: sample.employerId,
      department: sample.departmentId,
      job: sample.jobId,
      arrival: '2026-12-01',
      bu: sample.buId,
      notice: '报告合成首任',
    },
    randomUUID(),
  );
  expect(hired.status, hired.body.message).toBe(200);
  const primary = hired.body.assignment as string,
    employment = hired.body.employment as string;
  await ensureEmployeePolicy(admin, 'secondary', '2026-12-03');
  const head = (
    await request(
      admin,
      'GET',
      '/api/v1/assignments/' + primary + '?businessAt=2026-12-03',
    )
  ).body.sourceVersion;
  const added = await request(
    admin,
    'POST',
    '/api/v1/assignments/' + primary + '/additional-assignments',
    {
      expectedSourceVersion: head,
      from: '2026-12-03',
      parallel: false,
      department: sample.departmentId,
      job: sample.jobId,
      notice: '报告兼岗',
    },
    randomUUID(),
  );
  expect(added.status, added.body.message).toBe(200);
  const term = added.body.assignment as string;
  const path = '/api/v1/employments/' + employment + '/hr-service';
  async function save(assignmentId: string, scope: Scope) {
    const view = await request(
      steward,
      'GET',
      path + '?assignmentId=' + assignmentId,
    );
    expect(view.status, view.body.message).toBe(200);
    const cmd = {
      operation: assignmentId ? 'transfer' : 'assign',
      objectVersion: view.body.objectVersion,
      employmentVersion: view.body.employmentVersion,
      termVersion: view.body.termVersion,
      from: assignmentId ? '2028-05-01' : '2026-12-01',
      assignmentId: assignmentId || undefined,
      lastDay: assignmentId ? '2028-05-31' : undefined,
      areaId: east.id,
      areaRevision: east.revision,
      areaSource: east.sourceVersion,
      subareaId: scope.subarea?.id,
      subareaRevision: scope.subarea?.revision,
      subareaSource: scope.subarea?.sourceVersion,
    };
    const r = await request(steward, 'POST', path, cmd, randomUUID());
    expect(r.status, r.body.message).toBe(200);
    return r.body.revision as string;
  }
  const baseRevision = await save('', { area: east }),
    childRevision = await save(term, { area: east, subarea: child });
  const user = 'report-' + suffix;
  const who = await command('account.create', {
    login: user,
    owner: instanceId,
    password: 'admin1234567',
  });
  const granted: Record<string, string> = {};
  let directSummaryRole: string | undefined;
  let hasIndependentDatedDuty = false;
  for (const [label, field, write, actions] of [
    [
      '按日汇总',
      'serviceCount',
      false,
      ['hrservice.report.summary', 'hrservice.report.bydate'],
    ],
    ['名单', 'serviceDetail', false, ['hrservice.report.detail']],
    ['发布', 'servicePublication', true, ['hrservice.report.publish']],
    ['原件', 'serviceOriginal', false, ['hrservice.report.original']],
    ['导出', 'serviceExport', false, ['hrservice.report.export']],
    ['下载', 'serviceDownload', false, ['hrservice.report.download']],
  ] as [string, string, boolean, string[]][])
    granted[label] = await grant(
      who,
      await role(label, 'hr_service', instanceId, field, write, actions),
      tree,
    );
  return {
    user,
    sample,
    east,
    term,
    primary,
    baseRevision,
    childRevision,
    keepDatedRoster: async () => {
      if (!hasIndependentDatedDuty) {
        await grant(
          who,
          await role(
            '独立按日',
            'hr_service',
            instanceId,
            'serviceCount',
            false,
            ['hrservice.report.bydate'],
          ),
          tree,
        );
        hasIndependentDatedDuty = true;
      }
      await command('grant.revoke', {
        subject: who,
        id: granted['按日汇总'],
        revision: 1,
      });
    },
    restoreDatedSummary: async () => {
      granted['按日汇总'] = await grant(
        who,
        await role(
          '重授按日汇总',
          'hr_service',
          instanceId,
          'serviceCount',
          false,
          ['hrservice.report.summary', 'hrservice.report.bydate'],
        ),
        tree,
      );
    },
    useCombinedSummary: async () => {
      const both = await role(
        '整棵复合职责',
        'hr_service',
        instanceId,
        ['serviceCount', 'serviceDetail'],
        false,
        [
          'hrservice.report.summary',
          'hrservice.report.detail',
          'hrservice.report.bydate',
        ],
      );
      await command('grant.revoke', {
        subject: who,
        id: granted['按日汇总'],
        revision: 1,
      });
      granted['按日汇总'] = await grant(who, both, tree);
    },
    useSummaryAlone: async () => {
      const counts = await role(
        '恢复汇总职责',
        'hr_service',
        instanceId,
        'serviceCount',
        false,
        ['hrservice.report.summary', 'hrservice.report.bydate'],
      );
      await command('grant.revoke', {
        subject: who,
        id: granted['按日汇总'],
        revision: 1,
      });
      granted['按日汇总'] = await grant(who, counts, tree);
    },
    addDirectSummary: async () => {
      directSummaryRole ??= await role(
        '本级汇总补授',
        'hr_service',
        instanceId,
        'serviceCount',
        false,
        ['hrservice.report.summary'],
      );
      granted['本级汇总'] = await grant(who, directSummaryRole, { area: east });
    },
    addDirectDetail: async () => {
      const id = await role(
        '本级名单补授',
        'hr_service',
        instanceId,
        'serviceDetail',
        false,
        ['hrservice.report.detail'],
      );
      granted['本级名单'] = await grant(who, id, { area: east });
    },
    addUnrelatedDuty: async () =>
      grant(
        who,
        await role(
          '目录查询补授',
          'enterprise',
          enterprise,
          'serviceCatalog',
          false,
          ['hrservicecatalog.read'],
        ),
      ),
    revoke: (name: string) =>
      command('grant.revoke', { subject: who, id: granted[name], revision: 1 }),
  };
}

// Playwright forces all Chromium targets to stay focused. Release that override
// so switching native pages sends a real window blur and focus to the application.
async function useNativeFocus(page: Page) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Emulation.setFocusEmulationEnabled', { enabled: true });
  await cdp.send('Emulation.setFocusEmulationEnabled', { enabled: false });
}
async function foreground(target: Page, previous: Page) {
  await target.bringToFront();
  await expect
    .poll(() => target.evaluate(() => document.hasFocus()))
    .toBe(true);
  await expect
    .poll(() => previous.evaluate(() => document.hasFocus()))
    .toBe(false);
}
async function select(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: new RegExp('^' + label) }).click();
  await page.getByRole('option', { name: option, exact: true }).press('Enter');
}
for (const factor of [1, 2]) {
  test(
    '039 从报表菜单查两岗一人并读回原快照 ' + factor * 100 + '%',
    async ({ page: admin }) => {
      await signIn(admin);
      const sourceContext = await admin
        .context()
        .browser()!
        .newContext({ baseURL: new URL(admin.url()).origin });
      const steward = await sourceContext.newPage();
      const data = await prepare(admin, steward).finally(() =>
          sourceContext.close(),
        ),
        width = factor === 1 ? 1440 : 1280;
      const browser = await nativeZoomBrowser(true, width);
      const page = browser.page;
      page.setDefaultTimeout(12_000);
      const reportDay = page.getByRole('textbox', { name: /^报告日期/ });
      const reportTraffic: { method: string; route: string; status: number }[] =
        [];
      page.on('response', (v) => {
        const path = new URL(v.url()).pathname;
        if (path.startsWith('/api/v1/reports/hr-service'))
          reportTraffic.push({
            method: v.request().method(),
            route: path,
            status: v.status(),
          });
      });
      try {
        await useNativeFocus(page);
        await page.bringToFront();
        await signIn(page, data.user);
        await calibrateDesktopWindow(page, width);
        await browser.setZoom(factor);
        await expect
          .poll(() =>
            page.evaluate(() => [innerWidth, innerHeight, devicePixelRatio]),
          )
          .toEqual([width / factor, 900 / factor, factor]);
        if (factor === 2) {
          await page
            .getByRole('button', { name: '打开导航', exact: true })
            .press('Enter');
          const drawer = page.locator('#navigation-drawer');
          await drawer
            .getByRole('button', { name: '报表', exact: true })
            .press('Enter');
          await drawer
            .getByRole('button', { name: 'HR 服务归属', exact: true })
            .press('Enter');
        } else {
          await page
            .getByRole('button', { name: '切换应用', exact: true })
            .press('Enter');
          await page
            .getByRole('menuitem', { name: '报表', exact: true })
            .press('Enter');
        }
        await expect(
          page.getByRole('heading', { name: 'HR 服务归属', level: 1 }),
        ).toBeVisible();
        await reportDay.fill('2028-05-01');
        await select(page, '统计方式', '按报告日服务范围');
        await page.getByLabel('人员编号或姓名').fill(data.sample.name);
        await select(page, '服务归属', '仅上层本级');
        await page.getByLabel('上层范围名称或原号').fill(data.east.name);
        const query = page.getByRole('button', { name: '查询汇总' });
        const liveURL = page.url();
        async function withdrawLiveView(
          other: Page,
          view: 'summary' | 'detail',
          revoke: () => Promise<unknown>,
        ) {
          await useNativeFocus(other);
          await other.goto(liveURL);
          await select(other, '统计方式', '按报告日服务范围');
          await other
            .getByRole('textbox', { name: /^报告日期/ })
            .fill('2028-05-31');
          const person = other.getByLabel('人员编号或姓名');
          await person.fill(data.sample.name);
          const route = view === 'summary' ? '/query' : '/members';
          const response = other.waitForResponse(
            (r) =>
              r.request().method() === 'POST' &&
              new URL(r.url()).pathname ===
                '/api/v1/reports/hr-service' + route,
          );
          await other
            .getByRole('button', {
              name: view === 'summary' ? '查询汇总' : '查看任职名单',
            })
            .press('Enter');
          expect((await response).status()).toBe(200);
          await expect
            .poll(() => other.evaluate(() => history.state?.usr?.view))
            .toBe(view);
          await foreground(page, other);
          await revoke();
          const requests: string[] = [];
          other.on('request', (r) => {
            if (
              r.method() === 'POST' &&
              /\/reports\/hr-service\/(query|members)$/.test(
                new URL(r.url()).pathname,
              )
            )
              requests.push(r.url());
          });
          await foreground(other, page);
          await expect(person).toHaveValue('');
          await expect
            .poll(() =>
              other.evaluate(() => [
                history.state?.usr?.view ?? '',
                history.state?.usr?.reportFilter?.person ?? '',
              ]),
            )
            .toEqual(['', '']);
          await expect(
            other.getByRole('button', {
              name: view === 'summary' ? '查看任职名单' : '查询汇总',
            }),
          ).toBeVisible();
          expect(requests).toEqual([]);
          await foreground(page, other);
        }

        await query.press('Enter');
        await expect(
          page.getByText('1 份任职，1 人', { exact: true }),
        ).toBeVisible();
        await reportDay.fill('2028-06-01');
        await query.press('Enter');
        await expect(
          page.getByText('2 份任职，1 人', { exact: true }),
        ).toBeVisible();
        await reportDay.fill('2028-05-31');
        await select(page, '服务归属', '上层及子范围');
        await query.press('Enter');
        await expect(
          page.getByText('2 份任职，1 人', { exact: true }),
        ).toBeVisible();
        if (factor === 1) {
          const elsewhere = await page.context().newPage();
          await useNativeFocus(elsewhere);
          await foreground(elsewhere, page);
          await data.addUnrelatedDuty();
          await foreground(page, elsewhere);
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(
            data.sample.name,
          );
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          const noMatch = data.sample.name + '无匹配';
          await page.getByLabel('人员编号或姓名').fill(noMatch);
          await query.press('Enter');
          await expect(
            page.getByText('0 份任职，0 人', { exact: true }),
          ).toBeVisible();
          await foreground(elsewhere, page);
          await data.addDirectDetail();
          await foreground(page, elsewhere);
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(noMatch);
          await expect(
            page.getByText('0 份任职，0 人', { exact: true }),
          ).toBeVisible();
          await data.addDirectSummary();
          await select(page, '服务归属', '全部获权范围');
          await page.getByLabel('人员编号或姓名').fill(data.sample.name);
          await query.press('Enter');
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          await foreground(elsewhere, page);
          await data.revoke('本级汇总');
          await foreground(page, elsewhere);
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(
            data.sample.name,
          );
          await expect(page.getByLabel('上层范围名称或原号')).toHaveCount(0);
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          await foreground(elsewhere, page);
          await data.useCombinedSummary();
          await data.addDirectSummary();
          await foreground(page, elsewhere);
          await page.getByLabel('人员编号或姓名').fill(noMatch);
          await query.press('Enter');
          await expect(
            page.getByText('0 份任职，0 人', { exact: true }),
          ).toBeVisible();
          await foreground(elsewhere, page);
          await data.revoke('本级汇总');
          await foreground(page, elsewhere);
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(noMatch);
          await expect(
            page.getByText('0 份任职，0 人', { exact: true }),
          ).toBeVisible();
          await expect
            .poll(() =>
              page.evaluate(() => history.state?.usr?.reportFilter?.person),
            )
            .toBe(noMatch);
          await data.addDirectSummary();
          await select(page, '服务归属', '仅上层本级');
          await page.getByLabel('上层范围名称或原号').fill(data.east.name);
          await page.getByLabel('人员编号或姓名').fill(noMatch);
          await query.press('Enter');
          await expect(
            page.getByText('0 份任职，0 人', { exact: true }),
          ).toBeVisible();
          await foreground(elsewhere, page);
          await data.revoke('本级汇总');
          await foreground(page, elsewhere);
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(noMatch);
          await expect(page.getByLabel('上层范围名称或原号')).toHaveValue(
            data.east.name,
          );
          await expect(
            page.getByText('0 份任职，0 人', { exact: true }),
          ).toBeVisible();
          await select(page, '服务归属', '上层及子范围');
          await data.useSummaryAlone();
          await data.revoke('本级名单');
          await page.getByLabel('人员编号或姓名').fill(data.sample.name);
          await reportDay.fill('2028-05-');
          await foreground(elsewhere, page);
          await foreground(page, elsewhere);
          await expect(reportDay).toHaveValue('2028-05-');
          await expect(
            page.getByRole('button', { name: '发布快照' }),
          ).toBeDisabled();
          await expect(
            page.getByRole('button', { name: '查看任职名单' }),
          ).toBeDisabled();
          await reportDay.fill('2028-02-31');
          await expect(
            page.getByRole('alert').filter({ hasText: '请填写有效的报告日期' }),
          ).toBeVisible();
          await reportDay.fill('2028-05-31');
          await query.press('Enter');
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          await elsewhere.close();
        }
        const published: { requestId: string; snapshotId: string }[] = [];
        const publishing = '**/api/v1/reports/hr-service/snapshots';
        if (factor === 1) {
          // The first write commits. The one automatic receipt read is also interrupted.
          await reportDay.fill('2028-05-30');
          await expect(
            page.getByRole('button', { name: '发布快照' }),
          ).toBeEnabled();
          let publicationPosts = 0;
          page.on('request', (req) => {
            if (
              req.method() === 'POST' &&
              new URL(req.url()).pathname.endsWith('/hr-service/snapshots')
            )
              publicationPosts++;
          });
          await page.route(
            '**/hr-service/requests/*',
            (route) => route.abort('failed'),
            { times: 1 },
          );
          await page.route(
            publishing,
            async (route) => {
              const committed = await route.fetch();
              expect(committed.status()).toBe(200);
              published.push(await committed.json());
              await route.abort('failed');
            },
            { times: 1 },
          );
          await page.getByRole('button', { name: '发布快照' }).press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '暂时无法确认保存结果' }),
          ).toBeVisible();
          await reportDay.fill('2028-05-31');
          await page.getByRole('button', { name: '发布快照' }).press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '请先查看上次保存结果' }),
          ).toBeVisible();
          expect(publicationPosts).toBe(1);
          await page.reload();
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(
            data.sample.name,
          );
          await page
            .getByRole('button', { name: '查看上次保存结果' })
            .press('Enter');
          await expect(
            page.getByText('快照已发布。', { exact: false }),
          ).toContainText(published[0].snapshotId);
          expect(publicationPosts).toBe(1);
          await reportDay.fill('2028-05-31');
        }
        // With the confirmation endpoint available, a lost success is recovered automatically.
        if (factor === 1) {
          await page.route(
            publishing,
            async (route) => {
              const response = await route.fetch();
              expect(response.status()).toBe(200);
              published.push(await response.json());
              await route.abort('failed');
            },
            { times: 1 },
          );
        }
        const posting = page.waitForResponse((r) => {
          const path = new URL(r.url()).pathname;
          return factor === 1
            ? path.includes('/reports/hr-service/requests/') &&
                r.status() === 200
            : path === '/api/v1/reports/hr-service/snapshots' &&
                r.request().method() === 'POST';
        });
        await page.getByRole('button', { name: '发布快照' }).press('Enter');
        const publication = await posting;
        expect(publication.status()).toBe(200);
        const publishedAgain = await publication.json();
        if (factor === 1) {
          expect(publishedAgain).toEqual(published[1]);
          expect(publishedAgain.snapshotId).not.toBe(published[0].snapshotId);
          expect(publishedAgain.requestId).not.toBe(published[0].requestId);
        }
        const originalEvidence = test
          .info()
          .outputPath('report-originals.json');
        await writeFile(
          originalEvidence,
          JSON.stringify(
            {
              factor,
              reportDay: '2028-05-31',
              snapshot: publishedAgain.snapshotId,
              request: publishedAgain.requestId,
              primary: data.primary,
              term: data.term,
              base: data.baseRevision,
              exception: data.childRevision,
            },
            null,
            2,
          ),
        );
        await test.info().attach('实际报告', {
          path: originalEvidence,
          contentType: 'application/json',
        });
        await page.getByRole('button', { name: '打开快照' }).press('Enter');
        await expect(
          page.getByRole('heading', { level: 1, name: '报告快照' }),
        ).toBeVisible();
        await expect(
          page.getByText('2 份任职，1 人', { exact: true }),
        ).toBeVisible();
        await page.getByRole('button', { name: '查看快照名单' }).press('Enter');
        await expect(
          page.getByRole('link', { name: data.primary }),
        ).toBeVisible();
        await expect
          .poll(() =>
            page.evaluate(
              () => document.documentElement.scrollWidth <= innerWidth + 1,
            ),
          )
          .toBe(true);
        const reportImage = test.info().outputPath('report-snapshot.png');
        await captureDesktopWindow(page, reportImage, width, 900);
        await test.info().attach('报告快照及任职名单', {
          path: reportImage,
          contentType: 'image/png',
        });
        await page.getByRole('link', { name: data.term }).press('Enter');
        await expect(
          page.getByRole('heading', { level: 1, name: '报告任职原件' }),
        ).toBeVisible();
        await page.getByText('查看来源依据', { exact: true }).press('Enter');
        const revision = page
          .getByText('归属修订', { exact: true })
          .locator('..')
          .getByRole('definition');
        await expect(revision).toBeVisible();
        await expect(revision).toHaveText(data.childRevision);
        await page.getByRole('button', { name: '返回报告快照' }).press('Enter');
        await expect(
          page.getByText('2 份任职，1 人', { exact: true }),
        ).toBeVisible();
        await expect(page.getByRole('link', { name: data.term })).toBeFocused();
        await page.getByRole('link', { name: data.primary }).press('Enter');
        await expect(
          page.getByRole('heading', { level: 1, name: '报告任职原件' }),
        ).toBeVisible();
        await page.goBack();
        await expect(
          page.getByRole('link', { name: data.primary }),
        ).toBeFocused();
        const snapshotURL = page.url();
        await page.getByRole('button', { name: '返回报告查询' }).press('Enter');
        await expect(page.getByLabel('人员编号或姓名')).toHaveValue(
          data.sample.name,
        );
        await expect(reportDay).toHaveValue('2028-05-31');
        await expect(
          page.getByRole('button', { name: '打开快照' }),
        ).toBeFocused();
        await page.getByRole('button', { name: '打开快照' }).press('Enter');
        if (factor === 1) {
          const snapshotPath = '/api/v1' + new URL(snapshotURL).pathname;
          await page.route('**' + snapshotPath, (route) =>
            route.fulfill({
              status: 503,
              contentType: 'application/json',
              body: JSON.stringify({
                code: 'UNAVAILABLE',
                message: '汇总暂时无法读取',
              }),
            }),
          );
          await page.reload();
          await expect(
            page.getByRole('alert').filter({ hasText: '汇总暂时无法读取' }),
          ).toBeVisible();
          await page
            .getByRole('button', { name: '查看快照名单' })
            .press('Enter');
          await expect(
            page.getByRole('link', { name: data.term }),
          ).toBeVisible();
          await expect(
            page.getByRole('button', { name: '生成导出文件' }),
          ).toBeVisible();
          await page.unroute('**' + snapshotPath);
          await page.getByRole('button', { name: '重试' }).press('Enter');
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          const exported: { exportId: string; requestId: string }[] = [];
          const exportPath =
            '/api/v1' + new URL(snapshotURL).pathname + '/exports';
          // The command never reaches Go and the first confirmation is also unavailable.
          await page.route(
            '**' + exportPath,
            (route) => route.abort('failed'),
            { times: 1 },
          );
          await page.route(
            '**/hr-service/export-requests/*',
            (route) => route.abort('failed'),
            { times: 1 },
          );
          await page.getByLabel('导出用途').fill('未送达后清空的用途');
          await page
            .getByRole('button', { name: '生成导出文件' })
            .press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '暂时无法确认保存结果' }),
          ).toBeVisible();
          await page.reload();
          await expect(page.getByLabel('导出用途')).toHaveValue('');
          await page
            .getByRole('button', { name: '查看上次保存结果' })
            .press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '已确认为未提交' }),
          ).toBeVisible();
          await expect(
            page.getByRole('button', { name: '查看上次保存结果' }),
          ).toHaveCount(0);
          await page.route(
            '**' + exportPath,
            async (route) => {
              const response = await route.fetch();
              expect(response.status()).toBe(200);
              exported.push(await response.json());
              await route.abort('failed');
            },
            { times: 1 },
          );
          await page.route(
            '**/hr-service/export-requests/*',
            (route) => route.abort('failed'),
            { times: 1 },
          );
          await page.getByLabel('导出用途').fill('按实际任期复核');
          await page
            .getByRole('button', { name: '生成导出文件' })
            .press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '暂时无法确认保存结果' }),
          ).toBeVisible();
          await page.getByLabel('导出用途').fill('另一用途');
          await page
            .getByRole('button', { name: '生成导出文件' })
            .press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '请先查看上次保存结果' }),
          ).toBeVisible();
          await page.reload();
          await page.getByLabel('导出用途').fill('按实际任期复核');
          const posting = page.waitForResponse(
            (r) =>
              new URL(r.url()).pathname === exportPath &&
              r.request().method() === 'POST',
          );
          await page
            .getByRole('button', { name: '生成导出文件' })
            .press('Enter');
          expect(await (await posting).json()).toEqual(exported[0]);
          const downloadLink = page.getByRole('link', { name: '打开下载' });
          await downloadLink.press('Enter');
          await page
            .getByRole('button', { name: '返回报告快照' })
            .press('Enter');
          await expect(downloadLink).toBeFocused();
          await downloadLink.press('Enter');
          await expect(
            page.getByRole('heading', { level: 1, name: '下载报告' }),
          ).toBeVisible();
          await page.goBack();
          await expect(downloadLink).toBeFocused();

          await page
            .getByRole('button', { name: '查看快照名单' })
            .press('Enter');
          await expect(
            page.getByRole('link', { name: data.term }),
          ).toBeVisible();
          const next = await page.context().newPage();
          await withdrawLiveView(next, 'detail', () => data.revoke('名单'));
          await expect(page.getByRole('link', { name: data.term })).toHaveCount(
            0,
          );
          await expect(
            page.getByRole('button', { name: '查看快照名单' }),
          ).toHaveCount(0);
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          await next.close();

          // Only the saved export response is lost. Later the clerk retains download rights.
          await page.route(
            '**' + exportPath,
            async (route) => {
              const response = await route.fetch();
              expect(response.status()).toBe(200);
              exported.push(await response.json());
              await route.abort('failed');
            },
            { times: 1 },
          );
          await page.route(
            '**/hr-service/export-requests/*',
            (route) => route.abort('failed'),
            { times: 1 },
          );
          await page.getByLabel('导出用途').fill('下载原件核对');
          await page
            .getByRole('button', { name: '生成导出文件' })
            .press('Enter');
          await expect(
            page.getByRole('alert').filter({ hasText: '暂时无法确认保存结果' }),
          ).toBeVisible();
          await data.revoke('导出');
          await page.reload();
          await expect(
            page.getByRole('button', { name: '生成导出文件' }),
          ).toHaveCount(0);
          await page
            .getByRole('button', { name: '返回报告查询' })
            .press('Enter');
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue(
            data.sample.name,
          );
          await expect(page.getByLabel('上层范围名称或原号')).toHaveValue(
            data.east.name,
          );
          await select(page, '查回方式', '导出请求号');
          await expect(
            page.getByRole('textbox', { name: /^导出请求号/ }),
          ).toHaveValue(exported[1].requestId);
          await page.getByRole('button', { name: '查回原件' }).press('Enter');
          await expect(page).toHaveURL((u) =>
            u.pathname.endsWith('/exports/' + exported[1].exportId),
          );
          const originalFile = page.waitForEvent('download');
          await page.getByRole('button', { name: '下载 CSV' }).press('Enter');
          expect((await originalFile).suggestedFilename()).toBe(
            'HR服务归属.csv',
          );
          await page
            .getByRole('button', { name: '返回报告查询' })
            .press('Enter');
          await select(page, '统计方式', '按报告日服务范围');
          await page.getByLabel('人员编号或姓名').fill(data.sample.name);
          await select(page, '服务归属', '上层及子范围');
          await page.getByLabel('上层范围名称或原号').fill(data.east.name);
          await page.context().clearCookies();
          await page.getByRole('button', { name: '查询汇总' }).press('Enter');
          await expect(page.getByLabel('登录名')).toBeVisible();
          expect(
            await page.evaluate(() => history.state?.usr?.reportFilter),
          ).toBeUndefined();
          await page.reload();
          await signIn(page, data.user);
          await page
            .getByRole('button', { name: '切换应用', exact: true })
            .press('Enter');
          await page
            .getByRole('menuitem', { name: '报表', exact: true })
            .press('Enter');
          await expect(page.getByLabel('人员编号或姓名')).toHaveValue('');
          await select(page, '统计方式', '按报告日服务范围');
          await page.getByLabel('人员编号或姓名').fill(data.sample.name);
          await select(page, '服务归属', '上层及子范围');
          await page.getByLabel('上层范围名称或原号').fill(data.east.name);
          await reportDay.fill('2028-05-');
          const other = await page.context().newPage();
          await useNativeFocus(other);
          await foreground(other, page);
          for (const duty of ['按日汇总', '发布', '原件'])
            await data.revoke(duty);
          await foreground(page, other);
          await expect(page.getByLabel('人员编号或姓名')).toHaveCount(0);
          await expect(page.getByLabel('上层范围名称或原号')).toHaveCount(0);
          await expect
            .poll(() =>
              page.evaluate(() => {
                const f = history.state?.usr?.reportFilter;
                return [f?.person ?? '', f?.area ?? ''];
              }),
            )
            .toEqual(['', '']);
          await select(page, '查回方式', '导出请求号');
          await expect(
            page.getByRole('textbox', { name: /^导出请求号/ }),
          ).toHaveValue(exported[1].requestId);
          await other.close();
        } else {
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();
          const other = await page.context().newPage();
          await useNativeFocus(other);
          await foreground(other, page);
          const snapshotPath = '/api/v1' + new URL(snapshotURL).pathname;
          const contextPath = '/api/v1/reports/hr-service/context';
          const datedContextURL = (url: URL) =>
            url.pathname === contextPath &&
            url.searchParams.get('reportDay') === '2028-05-31';
          // The saved page asks for this context only after getting the snapshot.
          // All date-specific rechecks wait until the real grant change commits.
          let withdrawal: Promise<void> | undefined;
          await page.route(datedContextURL, async (route) => {
            await (withdrawal ??= data.keepDatedRoster());
            await route.fulfill({ response: await route.fetch() });
          });
          const originalRead = page.waitForResponse(
            (r) => new URL(r.url()).pathname === snapshotPath && r.ok(),
          );
          const datedContext = page.waitForResponse(
            (r) =>
              withdrawal !== undefined && datedContextURL(new URL(r.url())),
          );
          await foreground(page, other);
          expect((await originalRead).status()).toBe(200);
          const afterWithdrawal = await datedContext;
          expect(afterWithdrawal.status()).toBe(200);
          expect((await afterWithdrawal.json()).bydate).toMatchObject({
            summary: false,
            original: true,
            detail: true,
          });
          await expect(
            page.getByRole('button', { name: '查看快照名单' }),
          ).toBeVisible();
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toHaveCount(0);
          await expect(
            page.getByText('人员 ' + data.sample.name, { exact: true }),
          ).toHaveCount(0);
          await expect(
            page.getByText('当前职责不允许读取这份报告的汇总。'),
          ).toBeVisible();
          await page.getByRole('button', { name: '查看快照名单' }).press('Enter');
          await expect(
            page.getByText('报告日期 2028-05-31', { exact: true }),
          ).toBeVisible();
          await page.unroute(datedContextURL);
          await data.restoreDatedSummary();
          await page.reload();
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toBeVisible();

          // Roster and original duties retain a snapshot's report date independently of summary.
          await other.close();
          const liveOther = await page.context().newPage();
          await withdrawLiveView(liveOther, 'summary', data.keepDatedRoster);
          await liveOther.close();
          await page.reload();
          await expect(
            page.getByText('2 份任职，1 人', { exact: true }),
          ).toHaveCount(0);
          await page
            .getByRole('button', { name: '查看快照名单' })
            .press('Enter');
          await expect(
            page.getByText('报告日期 2028-05-31', { exact: true }),
          ).toBeVisible();
          await page.getByRole('link', { name: data.primary }).press('Enter');
          await expect(
            page.getByRole('heading', { name: '报告任职原件' }),
          ).toBeVisible();
          await expect(
            page.getByText('报告日期 2028-05-31', { exact: true }),
          ).toBeVisible();
        }
      } catch (error) {
        if (!page.isClosed()) {
          const state = await page.evaluate(() => ({
            path: location.pathname,
            visibility: document.visibilityState,
            heading: document.querySelector('main h1')?.textContent,
            fields: [...document.querySelectorAll('main label')].map(
              (label) => label.textContent,
            ),
          }));
          await test.info().attach('报告页面定位', {
            contentType: 'application/json',
            body: JSON.stringify(state),
          });
        }
        throw error;
      } finally {
        await test.info().attach('报告请求状态', {
          contentType: 'application/json',
          body: JSON.stringify(reportTraffic),
        });
        try {
          await browser.setZoom(1);
        } finally {
          await browser.close();
        }
      }
    },
  );
}
