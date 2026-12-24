import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { useLocation, useNavigate } from 'react-router-dom';
import { ObjectDetailField, ObjectDetailSection, ObjectTextField, RecordPage, recordedTime } from '@chnhcm/ui';
import { api, sessionGuard, unwrap, type Models } from '@chnhcm/api-client';
import { usePageTitle } from '../../shared/navigation';
import { eligibilityName } from './GroupFields';
import { usePayrollRequests } from './usePayrollRequests';

type Membership = Models['PayrollMembership'];
type Receipt = Models['PayrollSetupChange'];
type Saved = { request: string; member: Membership; names: string[] };

export function membershipNames(setup: Models['PayrollSetup'], member: Membership) {
  return member.shares.map(s => {
    const group = setup.groups.find(g => g.revision === s.groupRevision && g.id === s.groupId);
    const eligibility = s.eligibility ? eligibilityName(setup.eligibilityChoices, s.eligibility, member.from)
      || s.eligibility : '沿用薪资组默认';
    return [group?.name || s.groupId, s.percent + '%', eligibility].join(' · ');
  });
}
type View = { request: string; change?: Receipt; member?: Membership; names?: string[] };
export type MembershipFlow = {
  requests: ReturnType<typeof usePayrollRequests>;
  review: (saved?: Saved) => void;
};

export function validMembershipID(value: string) {
  return /^[\da-f]{8}-[\da-f]{4}-[1-5][\da-f]{3}-[89ab][\da-f]{3}-[\da-f]{12}$/.test(value);
}

// Open the normal form or the recovery page once per visit. A storage
// notification may update the list, never initiate a read or close an editor.
export function MembershipVisit({ session, assignment, children }: {
  session: Models['Principal']; assignment: string; children: (flow: MembershipFlow) => ReactNode;
}) {
  const requests = usePayrollRequests(session, `membership/${assignment}`);
  const [mode, setMode] = useState<'loading' | 'choose' | 'form' | 'review'>('loading');
  const [saved, setSaved] = useState<Saved>();
  useLayoutEffect(() => {
    if (mode === 'review') setSaved(undefined);
    if (mode === 'loading') setMode('choose');
    if (mode === 'choose') setMode(requests.pending.length || requests.storageWarning ? 'review' : 'form');
  }, [mode, requests.pending.length, requests.storageWarning]);
  if (mode === 'form') return children({
    requests, review(value) { setSaved(value); setMode('review'); },
  });
  if (mode !== 'review') return null;
  return <MembershipReceipts assignment={assignment} requests={requests} saved={saved}
    open={() => { setSaved(undefined); setMode('form'); }} />;
}

function MembershipReceipts({ assignment, requests, saved, open }: {
  assignment: string; requests: MembershipFlow['requests']; saved?: Saved; open: () => void;
}) {
  usePageTitle('计薪归属');
  const location = useLocation(), navigate = useNavigate();
  const [result, show] = useState<View | undefined>(saved);
  const [error, report] = useState('');
  const [busy, waiting] = useState(false);
  const [number, remember] = useState(saved?.request || '');
  const head = useRef<HTMLHeadingElement>(null);
  const feedback = useRef<HTMLDivElement>(null);
  const generation = useRef(0), active = useRef(false);
  const { pending, storageWarning, retryStorage, clearLocator } = requests;
  useLayoutEffect(() => {
    head.current?.focus();
    function hide() {
      generation.current++;
      active.current = false;
      show(undefined);
      report('');
      waiting(false);
    }
    function visibility() { if (document.visibilityState !== 'visible') hide(); }
    function restored(event: PageTransitionEvent) { if (event.persisted) hide(); }
    window.addEventListener('pageshow', restored);
    window.addEventListener('blur', hide);
    window.addEventListener('pagehide', hide);
    document.addEventListener('visibilitychange', visibility);
    return () => {
      generation.current++;
      window.removeEventListener('pageshow', restored);
      window.removeEventListener('blur', hide);
      window.removeEventListener('pagehide', hide);
      document.removeEventListener('visibilitychange', visibility);
    };
  }, []);
  useLayoutEffect(() => {
    if (error || result?.change) feedback.current?.focus();
  }, [error, result]);

  // The receipt endpoint is keyed by the original number and the signed-in
  // operator. Reading it must not refresh payroll setup, even on failure.
  async function check(request: string, original?: Receipt) {
    if (active.current) return;
    const issued = ++generation.current;
    const current = () => issued === generation.current;
    active.current = true;
    remember(request);
    waiting(true);
    report('');
    show(undefined);
    try {
      const same = sessionGuard();
      if (!validMembershipID(request)) throw Error();
      if (!original) {
        const change = unwrap(await api.GET('/api/v1/payroll/setup-receipts/{id}', {
          params: { path: { id: request } },
        }));
        if (!current() || !same()) return;
        if (change.operation !== 'membership' || change.target !== assignment ||
            !validMembershipID(change.revision) || !Number.isFinite(Date.parse(change.recordedAt))) throw Error();
        clearLocator(request);
        show({ request, change });
        return;
      }
      const setup = unwrap(await api.GET('/api/v1/payroll/setup', {
        params: { query: { assignmentId: assignment } },
      }));
      if (!current() || !same()) return;
      const member = setup.memberships.find(row => row.assignmentId === assignment && row.revision === original.revision);
      if (!member || !setup.changes.some(c => c.operation === 'membership' && c.target === assignment &&
          c.revision === original.revision)) throw Error();
      const names = membershipNames(setup, member);
      show({ request, member, change: original, names });
    } catch {
      if (current()) report(original ? '当前无法查看这份归组记录，请重新查回。'
        : '当前查不到本任职的归组回执。请保留申请号，稍后再查。');
    } finally {
      if (current()) {
        active.current = false;
        waiting(false);
      }
    }
  }

  return <RecordPage identity={<Typography component="h1" className="record-control-name" ref={head} tabIndex={-1}>
    计薪归属</Typography>} bodyLabel="计薪归属正文" ready busy={busy}
    navigation={location.state?.payrollReturn ? <Button onClick={() => navigate(-1)}>返回原任职</Button> :
      <Button onClick={() => navigate('/payroll/config/memberships')}>改选任职</Button>}
    actions={<Button disabled={busy} onClick={open}>重新打开计薪归属</Button>}>
    <Stack spacing={2} sx={{ p: 2, maxWidth: 1260, mx: 'auto', overflowWrap: 'anywhere' }}>
      {storageWarning && <Alert severity="warning">{storageWarning}<Button onClick={retryStorage}>重试</Button></Alert>}
      {pending.map(id => <Alert key={id} severity="warning">
        归组办理结果待确认。<Button disabled={busy} onClick={() => void check(id)}>查回 {id}</Button>
      </Alert>)}
      <form onSubmit={event => { event.preventDefault(); void check(number.trim()); }}>
        <ObjectTextField label="归组申请号" required value={number} disabled={busy}
          onChange={e => { remember(e.target.value); show(undefined); report(''); }} />
        <Button type="submit" disabled={busy}>查回归组回执</Button>
      </form>
      {error && <Alert severity="warning" tabIndex={-1} ref={feedback}>{error}</Alert>}
      {result && <div ref={feedback} role="status" tabIndex={-1}>
        <ObjectDetailSection title={result.change ? '计薪归属办理回执' : '已保存计薪归属'}>
          <ObjectDetailField label="申请号">{result.request}</ObjectDetailField>
          <ObjectDetailField label="办理事项">计薪归属</ObjectDetailField>
          <ObjectDetailField label="任职号">{assignment}</ObjectDetailField>
          <ObjectDetailField label="原修订">{result.member?.revision || result.change?.revision}</ObjectDetailField>
          {result.change && <ObjectDetailField label="办理时间">{recordedTime(result.change.recordedAt)}</ObjectDetailField>}
          {result.change && !result.member &&
            <Button onClick={() => void check(result.request, result.change)}>查看原归组记录</Button>}
          {result.member && <>
            <ObjectDetailField label="生效日期">{result.member.from}</ObjectDetailField>
            {result.member.shares.map((s, i) =>
              <ObjectDetailField key={s.groupId} label="薪资组与分配">{result.names?.[i]}</ObjectDetailField>)}
            <ObjectDetailField label="归组依据">{result.member.basis}</ObjectDetailField>
          </>}
        </ObjectDetailSection>
      </div>}
    </Stack>
  </RecordPage>;
}
