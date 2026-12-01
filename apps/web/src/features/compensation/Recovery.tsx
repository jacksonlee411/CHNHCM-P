import { awardChannel, recoverAward } from './basePay';
import { Link, useLocation } from 'react-router-dom';
import { useEffect, useState } from 'react';
import { Alert, Button, Stack } from '@mui/material';
import { api, sessionGuard, unwrap } from '@chnhcm/api-client';
import { ownedReference, type Pending, type Outcome, type SubmissionChannel } from '../../shared/dated/submission';
import { useSessionRecovery } from '../../shared/sessionRecovery';
import { message, useRead } from '../../shared/useRead';
import { planChannel, planPath, planTitle, resolvePlan } from './plans';
import { rateChannel, ratePath, rateTitle, resolveRate, type Principal } from './rates';

export function ConfigurationReceipt({kind, submission, objectId, back}: {
  kind: 'rate' | 'plan'; submission: string; objectId: string; back: string;
}) {
  const endpoint = kind === 'rate' ? '/api/v1/compensation/grade-rate-receipts/{submissionId}' : '/api/v1/compensation/plan-receipts/{submissionId}';
  const read = useRead(JSON.stringify([kind, submission, objectId]), () => api.GET(endpoint, {
    params: {path: {submissionId: submission}},
  }).then(unwrap), 'fresh');
  const r = read.data;
  if (read.error) return <Alert severity="warning">{read.error}</Alert>;
  if (!r || r.objectId !== objectId || !r.openOriginal || !r.originalSource) return null;
  const path = (kind === 'rate' ? ratePath : planPath) + '/' + objectId + '?';
  const original = new URLSearchParams({back, sourceVersion: r.originalSource, tab: 'history'});
  if (r.recordId) original.set('selectedRecordId', r.recordId);
  if (r.deleted) original.set('side','before');
  const applicable = r.applicable;
  return <Stack direction="row" spacing={2}>
    <Link to={path + original}>{r.deleted ? '查看被删原件' : '查看当次保存原件'}</Link>
    {applicable?.open && <Link to={path + new URLSearchParams({back, sourceVersion: applicable.sourceVersion,
      selectedRecordId: applicable.recordId, tab: 'history'})}>查看删除后原日适用的记录</Link>}
  </Stack>;
}

export function CompensationRecovery({ session, kind }: { session: Principal; kind: 'award' | 'rate' | 'plan' }) {
  if (kind === 'award')
    return (
      <ReceiptNotice session={session} channel={awardChannel} title="个人基本工资" resolveReceipt={recoverAward} />
    );
  return (
    <ReceiptNotice
      session={session}
      channel={kind === 'rate' ? rateChannel : planChannel}
      title={kind === 'rate' ? rateTitle : planTitle}
      objectPath={kind === 'rate' ? ratePath : planPath}
      resolveReceipt={kind === 'rate' ? resolveRate : resolvePlan}
    />
  );
}
function ReceiptNotice<R extends Outcome & { message?: string; objectId?: string; recordId?: string; deleted?: boolean; applicable?: { recordId: string }; openOriginal?: boolean; originalSource?: string }>({
  session,
  channel,
  title, objectPath,
  resolveReceipt,
}: {
  session: Principal;
  channel: SubmissionChannel<string, R>;
  title: string;
  objectPath?: string;
  resolveReceipt: (session: Principal, ref: Pending) => Promise<R>;
}) {
  const [pending, setPending] = useState<Pending[]>([]);
  const [notice, setNotice] = useState('');
  const [receiptLink, setReceiptLink] = useState('');
  const location = useLocation();
  const blocked = useSessionRecovery();
  useEffect(() => {
    const update = () => {
      try {
        setPending(channel.read().filter((ref) => ownedReference(ref, session)));
      } catch {
        setNotice('暂时无法读取保存进度');
      }
    };
    update();
    return channel.watch(update);
  }, [session.instanceId, session.subjectId, channel]);
  const resolve = async (ref: Pending) => {
    if (blocked || !channel.lock(ref)) return;
    const current = sessionGuard();
    try {
      const r = await resolveReceipt(session, ref);
      if (!current()) return;
      channel.forget(ref);
      if (!channel.publish(ref, r)) {
        if (objectPath && r.objectId) {
          const query = new URLSearchParams({receipt: ref.submissionId, back: location.pathname === objectPath ? location.pathname + location.search : objectPath});
          if (r.openOriginal && r.originalSource) {
            query.set('sourceVersion', r.originalSource);
            if (r.deleted) query.set('side', 'before');
          }
          const selected = r.recordId;
          if (selected) query.set('selectedRecordId', selected);
          setReceiptLink(objectPath + '/' + r.objectId + '?' + query);
        } else { setReceiptLink(''); }
        setNotice(
          r.message ??
            {
              accepted: '原提交已保存',
              no_change: '资料没有变化',
              rejected: '原提交被拒绝',
              not_applied: '原提交未执行',
              pending: '正在确认原提交',
            }[r.outcome],
        );
      }
    } catch (err) {
      if (current()) setNotice(message(err));
    } finally {
      channel.unlock(ref);
    }
  };
  return (
    <Stack spacing={1}>
      {pending.map((ref) => (
        <Alert
          severity="warning"
          key={ref.submissionId}
          action={
            <Button disabled={blocked || channel.busy(ref)} onClick={() => void resolve(ref)}>
              查看保存结果
            </Button>
          }
        >
          {title}有一笔保存结果尚未确认。
        </Alert>
      ))}
      {notice && (
        <Alert severity="info" onClose={() => setNotice('')}>
          {notice} {receiptLink && <Link to={receiptLink}>打开当次保存结果</Link>}
        </Alert>
      )}
    </Stack>
  );
}
