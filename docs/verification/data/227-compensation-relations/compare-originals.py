"""在同一旧备份的两个独立恢复副本上，按原业务键逐行核对 CHNHCM-227 的 25 列。"""
import argparse
from dataclasses import dataclass
from decimal import Decimal
import json
import subprocess
import sys


@dataclass(frozen=True)
class Fact:
    table: str
    old_column: str
    keys: str
    current_value: str

    @property
    def name(self):
        return f'{self.table}.{self.old_column}'


# 五列调薪原件在 SQL 中直接从关系列和有序明细重建。
RAISE_KEYS = '(d.instance_id,d.line_id,d.version)=(r.instance_id,r.line_id,r.version)'
OPERATOR = """jsonb_strip_nulls(jsonb_build_object('kind',r.operator_kind,'subjectId',r.operator_subject,
 'identityEvidence',r.operator_evidence))
 || CASE WHEN r.name_provided THEN jsonb_build_object('displayName',r.operator_name) ELSE '{}'::jsonb END
 || CASE WHEN r.login_provided THEN jsonb_build_object('login',r.operator_login) ELSE '{}'::jsonb END"""
FACTS = [
    Fact('compensation.raise_cycle', 'policy', 'instance_id id',
         """jsonb_build_object('name',name,'effectiveDate',effective_date,'fiscalFrom',fiscal_from,
          'fiscalThrough',fiscal_through,'openDate',open_date,'closeDate',close_date)"""),
    Fact('compensation.raise_line', 'basis', 'instance_id cycle_id id assignment_id person_id',
         """jsonb_strip_nulls(jsonb_build_object('baseRevision',base_revision,'monthlyCents',monthly_cents,
          'baseAwardId',base_award_id,'assignmentSource',assignment_source,'issue',issue,'planId',plan_id))"""),
    Fact('compensation.raise_allocation', 'parts', 'instance_id line_id version',
         f"""coalesce((SELECT jsonb_agg(jsonb_build_object('reason',reason,'reference',reference,
          'monthlyCents',monthly_cents) ORDER BY ordinal) FROM compensation.raise_increment d WHERE {RAISE_KEYS}),'[]')"""),
    Fact('compensation.raise_allocation', 'costs', 'instance_id line_id version',
         f"""coalesce((SELECT jsonb_object_agg(reference,cents) FROM compensation.raise_pool_charge d
          WHERE {RAISE_KEYS}),'{{}}')"""),
    Fact('compensation.raise_receipt', 'fact', 'instance_id subject_id request_id',
         """jsonb_strip_nulls(jsonb_build_object('cycleId',cycle_id,'lineId',line_id,'version',allocation_version,
          'awardId',award_id,'revision',revision))"""),
    Fact('configuration.plan_scope_version', 'policy', 'instance_id enterprise_id plan_id version',
         'configuration.plan_scope_original(r)'),
    Fact('configuration.plan_recommendation_revision', 'entries', 'instance_id enterprise_id revision',
         'configuration.recommendation_entries(r)'),
    Fact('compensation.award_revision', 'adoption', 'instance_id award_id revision', 'compensation.award_adoption(r)'),
    Fact('compensation.award_comparison', 'operator_snapshot', 'instance_id assignment_id award_id revision', OPERATOR),
    Fact('compensation.award_delivery', 'envelope', 'instance_id assignment_id purpose version', 'compensation.award_delivery_event(r)'),
    Fact('compensation.allowance_revision', 'fact', 'instance_id id', 'compensation.allowance_decision(r)'),
    Fact('compensation.allowance_outbox', 'envelope', 'instance_id source_id version', 'compensation.allowance_delivery_event(r)'),
    Fact('compensation.bonus_cycle', 'policy', 'instance_id id', 'compensation.bonus_policy(r)'),
    Fact('compensation.bonus_roster', 'basis', 'instance_id line_id version', 'compensation.bonus_roster_basis(r)'),
    Fact('compensation.bonus_grant', 'fact', 'instance_id id', 'compensation.bonus_original_grant(r)'),
    Fact('compensation.bonus_grant_revision', 'fact', 'instance_id id', 'compensation.bonus_revised_grant(r)'),
    Fact('compensation.bonus_receipt', 'fact', 'instance_id subject_id request_id', 'compensation.bonus_command_result(r)'),
]
for object_type, key, event_type in [('grade_rate', 'rate_id', 'GradeRateChanged'), ('plan', 'plan_id', 'CompensationPlanChanged')]:
    base = f'compensation.{object_type}'
    FACTS.extend([
        Fact(base + '_outbox', 'event', f'instance_id {key} version',
             f"""(SELECT jsonb_build_object('type','{event_type}','sourceVersion',v.id,'recordId',v.record_id)
              FROM {base}_version v WHERE (v.instance_id,v.{key},v.id)=(r.instance_id,r.{key},r.version))"""),
        Fact(base + '_version', 'operator', f'instance_id {key} id', OPERATOR),
        Fact(base + '_revision', 'fact', f'instance_id {key} record_id revision', base + '_record(r)'),
        Fact(base + '_receipt', 'result', 'instance_id subject_id submission_id', base + '_result(r)'),
    ])


def query(command, database, sql):
    reply = subprocess.run([*command, '-XAtq', '-v', 'ON_ERROR_STOP=1', '-d', database],
                           input=sql, text=True, stdout=subprocess.PIPE, check=True)
    return reply.stdout.splitlines()


def read_snapshot(command, database, before):
    # Each connection sees a single frozen snapshot even if another user reads the same restored copy.
    statements = ['BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;', "SET LOCAL DateStyle='ISO, YMD';"]
    for f in FACTS:
        keys = ','.join('r.' + key for key in f.keys.split())
        def select(value):
            return f"SELECT jsonb_build_array('{f.name}',{keys},{value}) FROM {f.table} r ORDER BY {keys};"
        if before:
            statements.extend([
                f"SELECT to_regclass('{f.table}') IS NOT NULL AS has_table, EXISTS(SELECT FROM pg_attribute "
                f"WHERE attrelid=to_regclass('{f.table}') AND attname='{f.old_column}' AND NOT attisdropped) AS has_old \\gset",
                r'\if :has_old', select('r.' + f.old_column), r'\elif :has_table', select(f.current_value), r'\endif',
            ])
        else:
            statements.append(select(f.current_value))
    statements.append('COMMIT;')
    result = {f.name: {} for f in FACTS}
    for line in query(command, database, '\n'.join(statements)):
        name, *keys, value = json.loads(line, parse_float=Decimal)
        identity = tuple(keys)
        if identity in result[name]:
            raise RuntimeError(f'{name} 的原业务键重复')
        result[name][identity] = value
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('before', help='升级前的恢复库或 libpq service 名称')
    parser.add_argument('after', help='升级完毕的独立恢复库或 libpq service 名称')
    parser.add_argument('--container', help='有 psql 的本地 PostgreSQL 容器')
    parser.add_argument('--user', help='两份恢复库的只读账号')
    args = parser.parse_args()
    command = ['docker', 'exec', '-i', args.container, 'psql'] if args.container else ['psql']
    if args.user:
        command.extend(['-U', args.user])
    old = read_snapshot(command, args.before, True)
    new = read_snapshot(command, args.after, False)
    totals = {}
    missing_value = object()
    for name, rows in old.items():
        updated = new[name]
        differences = sum(rows.get(key, missing_value) != updated.get(key, missing_value) for key in rows.keys() | updated.keys())
        totals[name] = {'old_rows': len(rows), 'new_rows': len(updated), 'different_keys': differences}
    print(json.dumps(totals, indent=2, ensure_ascii=False))
    if not any(old.values()) or any(entry['different_keys'] for entry in totals.values()):
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
