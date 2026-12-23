import { randomUUID } from 'node:crypto';
import { expect, type Page } from './fixtures';
import { request } from './dated-object-support';
import { database } from './community-list-support.mjs';

export type Duty = 'personnel' | 'time' | 'tax' | 'payroll' | 'bank' | 'cost' | 'sealer' | 'publisher';
type Post = { id: string; name: string; assignment: string; side?: string };
export type IssuedGrant = { subject: string; grant: string; actions: string[]; targetId: string; binding?: Binding };
type Binding = { role: string; scope: string; fields: string };
type Keep = <T>(key: string, work: () => Promise<T>) => Promise<T>;
const labels: Record<Duty, string> = {
  personnel: '任职查询员',
  time: '工时经办人',
  tax: '税费经办人',
  payroll: '核算及工资单发布人',
  sealer: '按组封存员',
  publisher: '独立工资单发布员',
  bank: '资金经办人',
  cost: '成本会计',
};
export async function settlementOperators(
  manager: Page,
  post: Post,
  tag: string,
  duties: Duty[],
  keep: Keep,
  issued?: (duty: Duty, item: IssuedGrant) => void,
  splitSealing = false,
) {
  const session = (await request(manager, 'GET', '/api/v1/session')).body;
  const enterprise = database()('SELECT enterprise_id::text FROM organization.enterprise LIMIT 1');
  const command = async (body: object, key = randomUUID()) => {
    const r = await request(manager, 'POST', '/api/v1/access/commands', {
      ...body,
      instanceId: session.instanceId,
      requestId: key,
    });
    expect(r.status, r.body.message).toBe(200);
    return r.body.target as string;
  };
  const bindings = new Map<string, Binding>();
  const scopes = new Map<string, { actions: string[]; targetId: string }>();
  async function role(
    actions: string[],
    readFields: string[],
    targetKind = 'enterprise',
    targetId = enterprise,
  ) {
    const key = actions.join('-') + targetKind + targetId;
    if (bindings.has(key)) return bindings.get(key)!;
    const binding = await keep('binding-' + key, async () => {
      const name = '226 ' + actions.join('/') + ' ' + tag;
      const id = await command({
        operation: 'role.add',
        version: { kind: 'role', name, actions, effectiveOn: '1900-01-01' },
        newScope: { kind: 'scope', name: '226 ' + tag + ' 范围', targetKind, targetId },
        newFields: { kind: 'fields', name: '226 ' + tag + ' 字段', readFields },
      });
      const detail = await request(manager, 'GET', '/api/v1/access/roles?object=' + id);
      expect(detail.status, detail.body.message).toBe(200);
      const v = detail.body.versions.find((v: { id: string }) => v.id === id);
      return {
        role: id, scope: v.scope as string, fields: v.fields as string,
        ...(targetKind === 'payroll_source_assignment' ? { configId: v.configId } : {}),
      };
    });
    bindings.set(key, binding);
    scopes.set(binding.role, { actions, targetId });
    return binding;
  }
  const accounts: Partial<Record<Duty, string>> = {};
  for (const duty of duties) {
    const login = duty + '226-' + tag;
    const subject = await keep('account-' + login, () =>
      command({
        operation: 'account.create',
        owner: session.instanceId,
        login,
        displayName: labels[duty],
        password: 'admin1234567',
      }),
    );
    accounts[duty] = login;
    async function give(binding: Binding, target?: string) {
      const grant = await keep('grant-' + subject + '-' + binding.role + '-' + (target || ''), async () => {
        const body = { operation: 'grant.issue', source: 'duty', subject, ...binding };
        if (!target) return command(body);
        const found = await request(
          manager,
          'GET',
          '/api/v1/access/query-targets?' + new URLSearchParams({ subject, ...binding, q: post.name }),
        );
        expect(found.status, found.body.message).toBe(200);
        const selected = found.body.rows.find((v: { id: string }) => v.id === target);
        expect(selected, '识别合成任职 ' + target).toBeTruthy();
        return command({ ...body, queryTarget: target, targetVersion: selected.version });
      });
      if (issued) {
        const scope = scopes.get(binding.role)!;
        issued(duty, { subject, grant, binding, actions: scope.actions, targetId: target ?? scope.targetId });
      }
    }
    const wage = ['payroll', 'bank', 'cost', 'sealer', 'publisher'].includes(duty);
    await give(await role(['directory.read'], ['name', 'number']), post.id);
    for (const id of [post.assignment, post.side].filter((id): id is string => !!id)) {
      await give(await role(['employment.read', 'employment.directory'], ['arrangement', 'basis']), id);
      if (!wage) continue;
      await give(await role(['basepay.read', 'basepay.history'], ['amount', 'awardHistory']), id);
      await give(await role(['payroll.read'], ['amount'], 'payroll_member', id));
      if (duty === 'payroll' || duty === 'sealer') await give(await role(['payroll.run'], [], 'payroll_member', id));
    }
    if (['tax', 'payroll', 'sealer'].includes(duty)) {
      await give(await role(['legalpurpose.check'], ['rule']));
      await give(await role(['legalentity.read'], ['name']));
    }
    // Issue assignment-specific source reads and group duties separately.
    if (duty === 'personnel' || duty === 'sealer' || duty === 'publisher') continue;
    const actions = {
      time: ['worktime.attendance', 'worktime.absence'],
      tax: ['tax.assess'],
      payroll: ['payroll.seal', 'payroll.publish'],
      bank: ['payment.reconcile'],
      cost: ['cost.post'],
    };
    if (splitSealing && duty === 'payroll') {
      for (const action of actions.payroll) await give(await role([action], ['amount']));
    } else await give(await role(actions[duty], duty === 'time' ? ['quantity'] : ['amount']));
    if (duty === 'time') {
      // The operator on the confirmation receipt requires a separate audit read for this post.
      await give(await role(['worktime.attendance.read'], ['quantity', 'sourceAudit'], 'payroll_source_assignment', post.assignment));
    }
    if (duty === 'tax') await give(await role(['contribution.assess'], ['amount']));
  }
  return accounts;
}
