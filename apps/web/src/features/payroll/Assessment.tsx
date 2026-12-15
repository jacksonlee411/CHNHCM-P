import { amountInput, yuan } from './settlementAmount';
import { useLayoutEffect, useRef, useState } from 'react';
import { Button, MenuItem, Stack } from '@mui/material';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, ObjectTextField, recordedTime } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import {
  SettlementPageFrame,
  useSettlementCommand,
  useSettlementLocation,
  type Operator,
} from './SettlementForm';
const tax = '/api/v1/tax/assignments/{assignmentId}/assessment',
  contribution = '/api/v1/contribution/assignments/{assignmentId}/assessment';
export function Assessment({ session }: { session: Operator }) {
  const { task, assignmentId, month, revision, invalidOriginal } = useSettlementLocation();
  const taxes = task === 'tax',
    title = taxes ? '税务评估' : '参缴义务',
    regionLabel = taxes ? '税区' : '参缴地';
  const path = { assignmentId },
    query = { month, revision };
  const view = useRead(
    invalidOriginal ? undefined : JSON.stringify([task, assignmentId, month, revision]),
    () => api.GET(taxes ? tax : contribution, { params: { path, query } }).then(unwrap),
    'fresh',
  );
  const record = view.data?.record;
  const mismatch = !!view.data && (!!record && record.month !== month ||
    !!revision && (record?.revision !== revision || record.assignmentId !== assignmentId));
  const v = mismatch ? undefined : record;
  const entities = useRead(view.data && !revision && !mismatch ? JSON.stringify([task, assignmentId, month]) : undefined, () =>
    api
      .POST('/api/v1/legal-entities/purpose-candidates', {
        params: { header: { 'X-CSRF-Token': session.csrf } },
        body: { role: taxes ? 'withholding' : 'contribution', from: month + '-01', page: 1 },
      })
      .then(unwrap), 'fresh',
  );
  const [draft, setDraft] = useState<Record<string, string>>(),
    initial = useRef<Record<string, string>>({}),
    opener = useRef<HTMLButtonElement>(null);
  const opening = useRef(false);
  useLayoutEffect(() => { opening.current = false; }, [draft]);
  const cmd = useSettlementCommand(session, view.invalidate, view);
  const denied = [view.status, entities.status].some(status => status && [401, 403, 404].includes(status));
  const other = v && ('grossCents' in v ? v.grossCents : v.employerCents);
  const exactAmounts = !v || (Number.isSafeInteger(v.amountCents) && Number.isSafeInteger(other));
  const dirty = !!draft && Object.keys(draft).some(key => draft[key] !== initial.current[key]);
  useLayoutEffect(() => {
    if (denied || mismatch || !exactAmounts) {
      initial.current = {};
      setDraft(undefined);
    }
  }, [denied, mismatch, exactAmounts]);
  function start() {
    opening.current = true;
    cmd.clearFeedback();
    initial.current = {
      authorityId: v?.authorityId || '',
      region: v?.region || '',
      evidence: v?.evidence || '',
      basisKind: v?.basisKind || 'SYNTHETIC',
      amount: v ? amountInput(v.amountCents) : '',
      other: other != null ? amountInput(other) : '',
      expectedRevision: v?.revision || '',
    };
    setDraft(initial.current);
  }
  function change(k: string, value: string) {
    setDraft(prev => prev && { ...prev, [k]: value });
  }
  function cancel() {
    setDraft(undefined);
    initial.current = {};
    requestAnimationFrame(() => {
      if (document.activeElement === document.body) opener.current?.focus();
    });
  }
  return (
    <SettlementPageFrame
      title={title + (revision ? '原件' : '')}
      ready={!!view.data}
      feedback={cmd}
      readError={invalidOriginal || mismatch ? '无法定位所选原件，请核对修订' : view.error || entities.error}
      dirty={dirty}
      discard={cancel}
      actions={
        view.data && !mismatch && !denied &&
        !revision && !!entities.data && exactAmounts &&
        !draft && (
          <Button ref={opener} id="assessment-editor" variant="contained" onClick={start}>
            {v ? '更正' + title : '登记' + title}
          </Button>
        )
      }
    >
      <ObjectForm>
        <ObjectDetailSection title={month + ' 工资薪金'}>
          {draft && view.data && entities.data && !denied && !mismatch && exactAmounts ? (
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
                  await cmd.run<unknown>(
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
                disabled={cmd.busy}
                autoFocus={opening.current}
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
                region: taxes ? '扣缴地区（税区）' : '参缴地区（参缴地）',
                evidence: '核准依据',
                other: taxes ? '评估毛薪（元）' : '单位承担（元）',
                amount: taxes ? '税额（元）' : '个人缴费（元）',
              }).map(([k, label]) => (
                <ObjectTextField
                disabled={cmd.busy}
                  required
                  key={k}
                  label={label}
                  value={draft[k]}
                  onChange={(e) => change(k, e.target.value)}
                />
              ))}
              <ObjectTextField
                disabled={cmd.busy}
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
                <Button disabled={cmd.busy} type="reset">取消编辑</Button>
              </Stack>
            </form>
          ) : v ? (
            <>
              <ObjectDetailField label="责任主体">
                {entities.data?.find((x) => x.id === v.authorityId)?.name || v.authorityId}
              </ObjectDetailField>
              <ObjectDetailField label={regionLabel}>{v.region}</ObjectDetailField>
              <ObjectDetailField label="核准依据">
                {v.evidence} · {v.basisKind === 'SYNTHETIC' ? '合成样本' : '业务核准原件'}
              </ObjectDetailField>
              <ObjectDetailField label={taxes ? '适用税额' : '个人应缴'}>
                {yuan(v.amountCents)}
              </ObjectDetailField>
              {other != null && (
                <ObjectDetailField label={taxes ? '评估毛薪' : '单位承担'}>{yuan(other)}</ObjectDetailField>
              )}
              <ObjectDetailField label="确认时刻">{recordedTime(v.recordedAt)}</ObjectDetailField>
              <ObjectDetailField label="确认人">{v.operator}</ObjectDetailField>
              <ObjectDetailField label="确认修订">{v.revision}</ObjectDetailField>
            </>
          ) : (
            view.data && !mismatch && !revision && '本期尚无确认依据。'
          )}
        </ObjectDetailSection>
      </ObjectForm>
    </SettlementPageFrame>
  );
}
