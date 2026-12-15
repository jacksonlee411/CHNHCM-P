import { useRef, type ReactNode } from 'react';
import { Button } from '@mui/material';
import { ObjectForm } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { SettlementPageFrame, type Operator } from './SettlementForm';
import { PendingActions } from './PendingActions';
import { useRegularCommand } from './useRegularCommand';
import { matchesAssessmentAttempt } from './assessmentModel';
import { recordAssessment, type AssessmentCommand } from './assessmentCommands';
import type { AssessmentScope } from './assessmentModel';

export type AssessmentProps = {
  session: Operator; scope: AssessmentScope; title: string; ready: boolean; error?: string;
  inspect: (id: string) => { current: () => boolean; done: () => void };
  restored: (receipt: Models['CommandReceipt']) => void;
  history?: ReactNode;
  saved: (completion: Completion) => void;
  retry: () => void; finish: () => void;
};
export type Completion = { restored?: boolean; receipt: Models['CommandReceipt']; body?: AssessmentCommand; personId?: string };
type Props = AssessmentProps & {
  action: 'evaluate' | 'determine' | 'reassess'; body?: AssessmentCommand; personId?: string;
  rejected?: () => void;
  dirty: boolean; paused: boolean; children: ReactNode;
};
export function AssessmentForm({ session, scope, action, title, ready, error, retry, finish, saved, restored, history, inspect,
  body, personId, dirty, paused, rejected, children }: Props) {
  const taxes = action === 'evaluate';
  const label = taxes ? '评估个税' : action === 'reassess' ? '重核参缴义务' : '核定参缴义务';
  const sent = useRef<Omit<Completion, 'receipt'>>({});
  const command = useRegularCommand<AssessmentCommand>({
    session, domain: taxes ? 'tax' : 'contribution',
    target: { kind: 'assessment', action, assignmentId: scope.assignmentId, month: scope.month,
      id: taxes ? undefined : scope.assignmentId },
    permitted: !ready || paused ? undefined : !!body, invalidate: retry, rejected, saved: receipt => saved({ receipt, ...sent.current }),
    matchesAttempt: receipt => matchesAssessmentAttempt(receipt, sent.current.personId, sent.current.body),
    restored, inspect,
    send: (request, id) => recordAssessment(scope, sent.current.personId, session.csrf, request, id),
  });
  const locked = command.busy || !!command.pending.length;
  function submit() {
    if (locked || !ready || paused || !body) return;
    sent.current = { body, personId };
    void command.submit(body);
  }
  return <SettlementPageFrame title={title} ready={ready || !!error || !!history} dirty={dirty}
    feedback={{ busy: command.busy, notice: '', error: '' }} pending={locked} discard={finish}
    readError={history ? undefined : error} actions={<>
      {error && !history && <Button onClick={retry}>重新读取</Button>}
        {!history && !locked && ready && body && !paused && <Button variant="contained" onClick={submit}>{label}</Button>}
        {!history && <Button type="reset" form="assessment-form" disabled={command.busy}>取消编辑</Button>}
    </>}>
    {history}
    <form id="assessment-form" onSubmit={e => { e.preventDefault(); submit(); }}>
      {ready && !history && <>
        <PendingActions command={command} allowed={!!body && !paused} label={label} />
        {!locked && <ObjectForm>{children}</ObjectForm>}
      </>}
    </form>
  </SettlementPageFrame>;
}
