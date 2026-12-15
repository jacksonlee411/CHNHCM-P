import { useRef, useState, type ReactNode } from 'react';
import { Alert, Button } from '@mui/material';
import { ObjectForm } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { SettlementPageFrame, type Operator } from './SettlementForm';
import { PendingActions } from './PendingActions';
import { useRegularCommand } from './useRegularCommand';
import { AssessmentReceipt } from './AssessmentDisplay';
import { recordAssessment, type AssessmentCommand } from './assessmentCommands';
import type { AssessmentScope } from './assessmentModel';

export type AssessmentProps = {
  session: Operator; scope: AssessmentScope; title: string; ready: boolean; error?: string;
  retry: () => void; finish: () => void;
};
type Props = AssessmentProps & {
  action: 'evaluate' | 'determine' | 'reassess'; body?: AssessmentCommand; personId?: string;
  dirty: boolean; paused: boolean; children: ReactNode;
};
export function AssessmentForm({ session, scope, action, title, ready, error, retry, finish,
  body, personId, dirty, paused, children }: Props) {
  const taxes = action === 'evaluate';
  const label = taxes ? '评估个税' : action === 'reassess' ? '重核参缴义务' : '核定参缴义务';
  const sent = useRef<AssessmentCommand | undefined>(undefined);
  const [receipt, save] = useState<Models['CommandReceipt']>();
  const command = useRegularCommand<AssessmentCommand>({
    session, domain: taxes ? 'tax' : 'contribution',
    target: { kind: 'assessment', action, assignmentId: scope.assignmentId, month: scope.month,
      id: taxes ? undefined : scope.assignmentId },
    permitted: !ready || paused ? undefined : !!body, invalidate: retry, saved: save,
    send: (request, id) => recordAssessment(scope, personId, session.csrf, request, id),
  });
  const locked = command.busy || !!command.pending.length;
  function submit() {
    if (receipt || locked || !ready || paused || !body) return;
    sent.current = body;
    void command.submit(body);
  }
  return <SettlementPageFrame title={title} ready={ready || !!error} dirty={!receipt && dirty}
    feedback={{ busy: command.busy, notice: '', error: '' }} pending={locked} discard={finish}
    readError={error} actions={<>
      {error && <Button onClick={retry}>重新读取</Button>}
      {receipt ? <Button onClick={finish}>返回当前办理</Button> : <>
        {!locked && ready && body && !paused && <Button variant="contained" onClick={submit}>{label}</Button>}
        <Button type="reset" form="assessment-form" disabled={command.busy}>取消编辑</Button>
      </>}
    </>}>
    <form id="assessment-form" onSubmit={e => { e.preventDefault(); submit(); }}>
      {ready && !receipt && <>
        <PendingActions command={command} allowed={!!body && !paused} label={label} />
        {command.recovered && <AssessmentReceipt receipt={command.recovered} />}
        {!locked && <ObjectForm>{children}</ObjectForm>}
      </>}
    </form>
    {ready && receipt && <AssessmentReceipt receipt={receipt} target={scope} body={sent.current} />}
    {receipt && !ready && <Alert severity="info">原请求已有回执，正在核对原件。</Alert>}
  </SettlementPageFrame>;
}
