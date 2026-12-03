import { useState } from 'react';
import { Button, MenuItem, Stack } from '@mui/material';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import {
  SettlementPageFrame,
  cents,
  useSettlementCommand,
  useSettlementLocation,
  type Operator,
} from './SettlementForm';
const tax = '/api/v1/tax/assignments/{assignmentId}/assessment',
  contribution = '/api/v1/contribution/assignments/{assignmentId}/assessment';
export function Assessment({ session }: { session: Operator }) {
  const { task, assignmentId, month, revision, invalidOriginal } = useSettlementLocation();
  const taxes = task === 'tax',
    title = taxes ? '税务评估' : '参缴义务';
  const path = { assignmentId },
    query = { month, revision };
  const view = useRead(
    invalidOriginal ? undefined : task + assignmentId + month + (revision ?? ''),
    () => api.GET(taxes ? tax : contribution, { params: { path, query } }).then(unwrap),
    'fresh',
  );
  const entities = useRead(!invalidOriginal && !revision ? task + assignmentId + month : undefined, () =>
    api
      .POST('/api/v1/legal-entities/purpose-candidates', {
        params: { header: { 'X-CSRF-Token': session.csrf } },
        body: { role: taxes ? 'withholding' : 'contribution', from: month + '-01', page: 1 },
      })
      .then(unwrap),
  );
  const [draft, setDraft] = useState<Record<string, string>>(),
    [dirty, setDirty] = useState(false);
  const cmd = useSettlementCommand(session, view.invalidate),
    v = view.data?.record;
  function start() {
    setDraft({
      authorityId: v?.authorityId || '',
      region: v?.region || '',
      evidence: v?.evidence || '',
      basisKind: v?.basisKind || 'SYNTHETIC',
      amount: v ? String(v.amountCents / 100) : '',
      other: v ? String(('grossCents' in v ? v.grossCents : v.employerCents) / 100) : '',
      expectedRevision: v?.revision || '',
    });
  }
  function change(k: string, value: string) {
    setDraft((prev) => ({ ...prev, [k]: value }));
    setDirty(true);
  }
  function cancel() {
    setDraft(undefined);
    setDirty(false);
    requestAnimationFrame(() => document.getElementById('assessment-editor')?.focus());
  }
  return (
    <SettlementPageFrame
      title={title + (revision ? '原件' : '')}
      ready={!!view.data}
      feedback={cmd}
      readError={invalidOriginal ? '无法定位所选原件，请核对修订' : view.error || entities.error}
      dirty={dirty}
      discard={cancel}
      actions={
        view.data &&
        !revision &&
        !draft && (
          <Button id="assessment-editor" variant="contained" onClick={start}>
            {v ? '更正' + title : '登记' + title}
          </Button>
        )
      }
    >
      <ObjectForm>
        <ObjectDetailSection title={month + ' 工资薪金'}>
          {draft ? (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                const common = {
                  authorityId: draft.authorityId,
                  region: draft.region,
                  evidence: draft.evidence,
                  basisKind: draft.basisKind,
                  amount: draft.amount,
                  expectedRevision: draft.expectedRevision,
                };
                if (
                  await cmd.run(
                    JSON.stringify(draft),
                    (header) =>
                      taxes
                        ? api
                            .POST(tax, {
                              params: { path, query, header },
                              body: { ...common, gross: draft.other },
                            })
                            .then(unwrap)
                        : api
                            .POST(contribution, {
                              params: { path, query, header },
                              body: { ...common, employerAmount: draft.other },
                            })
                            .then(unwrap),
                    '已确认' + title,
                  )
                )
                  cancel();
              }}
            >
              <ObjectTextField
                autoFocus
                select
                required
                label={taxes ? '扣缴主体' : '参缴主体'}
                value={draft.authorityId}
                onChange={(e) => change('authorityId', e.target.value)}
              >
                {(entities.data || []).map((e) => (
                  <MenuItem key={e.id} value={e.id}>
                    {e.name}
                  </MenuItem>
                ))}
              </ObjectTextField>
              {Object.entries({
                region: '地区',
                evidence: '核准依据',
                other: taxes ? '评估毛薪（元）' : '单位承担（元）',
                amount: taxes ? '税额（元）' : '个人缴费（元）',
              }).map(([k, label]) => (
                <ObjectTextField
                  required
                  key={k}
                  label={label}
                  value={draft[k]}
                  onChange={(e) => change(k, e.target.value)}
                />
              ))}
              <ObjectTextField
                select
                label="依据性质"
                value={draft.basisKind}
                onChange={(e) => change('basisKind', e.target.value)}
              >
                <MenuItem value="SYNTHETIC">合成样本</MenuItem>
                <MenuItem value="APPROVED">业务核准原件</MenuItem>
              </ObjectTextField>
              <Stack direction="row">
                <Button type="submit" disabled={cmd.busy}>
                  确认保存
                </Button>
                <Button onClick={cancel}>取消编辑</Button>
              </Stack>
            </form>
          ) : v ? (
            <>
              <ObjectDetailField label="责任主体">
                {entities.data?.find((x) => x.id === v.authorityId)?.name || v.authorityId}
              </ObjectDetailField>
              <ObjectDetailField label="地区">{v.region}</ObjectDetailField>
              <ObjectDetailField label="核准依据">
                {v.evidence} · {v.basisKind === 'SYNTHETIC' ? '合成样本' : '业务核准原件'}
              </ObjectDetailField>
              <ObjectDetailField label={taxes ? '适用税额' : '个人缴费'}>
                {cents(v.amountCents)} 元
              </ObjectDetailField>
              <ObjectDetailField label={taxes ? '评估毛薪' : '单位承担'}>
                {cents('grossCents' in v ? v.grossCents : v.employerCents)} 元
              </ObjectDetailField>
              <ObjectDetailField label="确认时刻">{recordedTime(v.recordedAt)}</ObjectDetailField>
              <ObjectDetailField label="确认人">{v.operator}</ObjectDetailField>
              <ObjectDetailField label="确认修订">{v.revision}</ObjectDetailField>
            </>
          ) : (
            view.data && '本期尚无确认依据。'
          )}
        </ObjectDetailSection>
      </ObjectForm>
    </SettlementPageFrame>
  );
}
