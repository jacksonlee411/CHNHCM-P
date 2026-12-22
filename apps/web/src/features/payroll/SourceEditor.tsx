import { PayrollRecordPage } from './PayrollRecordPage';
import { useLayoutEffect, useRef, useState, type InvalidEvent } from 'react';
import { Alert, Button, Typography } from '@mui/material';
import { ObjectDetailSection, ObjectForm, ObjectTextField, UnsavedChangesDialog } from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { message } from '../../shared/useRead';
import { useVerifiedPicks } from './regularReads';
import { RecoveredSource } from './SourceRecovery';
import { useRegularCommand } from './useRegularCommand';
import { sourceChanged, sourceCommand, sourceDraft } from './sourceFields';
import { type SourcePage, type Source, type SourceCommand, type SourceRef, saveSource, sources } from './sourceRequests';
import { type Picks, canCreateSource, choiceValues, stages } from './sourceSelection';
import { RegularSelection } from './RegularSelection';
import { waitForFocus } from './sourceLocation';
import { SourceValues } from './SourceValues';

export type Edit = { action: Source['action']; original?: Source };
type Props = {
  session: Models['Principal'];
  page: SourcePage;
  title: string;
  edit: Edit;
  enrollment?: SourceRef;
  paused?: boolean;
  permitted: boolean | undefined;
  invalidate: () => void;
  cancel: () => void;
  saved: (ref: SourceRef, replacedParent: boolean) => void;
};

export function SourceEditor({ session, page, title, edit, enrollment, permitted, invalidate, cancel, saved, paused }: Props) {
  const { domain, kind } = sources[page];
  const { action, original } = edit;
  const removing = action === 'delete';
  const creating = action === 'create';
  const [initial] = useState(() => sourceDraft(page, original));
  const [draft, change] = useState(initial);
  const [picks, pick] = useState<Picks>({});
  const [failure, fail] = useState('');
  const heading = useRef<HTMLHeadingElement>(null);
  const focus = useRef<ReturnType<typeof waitForFocus> | undefined>(undefined);
  const alert = useRef<HTMLDivElement>(null);
  const done = useRef(false);
  const checked = useVerifiedPicks(domain, picks, permitted);
  const chosen = checked.data?.enrollment;
  const matches = !enrollment || (chosen?.id === enrollment.id && chosen.revision === enrollment.revision);
  const revisable = action === 'correct' && (page === 'enrollments' || page === 'proofs');
  const reselecting = revisable && Object.keys(picks).length > 0;
  const selected = choiceValues(checked.data ?? {});
  // Corrections retain the same declared person, registration and authority.
  // Submit just the verified references. Authorization remains on the service.
  const same = page === 'enrollments'
    ? selected.accountId === initial.values.accountId && selected.personId === initial.values.personId &&
      selected.assignmentId === initial.values.assignmentId && !!selected.assignmentSource && !!selected.accountVersion
    : selected.enrollmentId === initial.values.enrollmentId && !!selected.enrollmentVersion;
  const ready = creating ? !!checked.data && matches && canCreateSource(page, checked.data)
    : !reselecting || (!!checked.data && same);
  const revision: Record<string, string> | undefined = reselecting && ready
    ? page === 'enrollments'
      ? { assignmentSource: selected.assignmentSource, accountVersion: selected.accountVersion }
      : { enrollmentVersion: selected.enrollmentVersion }
    : undefined;
  const revised = revision ? { ...draft, values: { ...draft.values, ...revision } } : draft;
  const actionable = checked.unavailable ? false : !permitted || !creating ? permitted : !checked.data ? undefined : ready;
  const contentChanged = draft.lines.length > 0 || Object.entries(draft.values).some(
    ([key, value]) => !['from', 'until'].includes(key) && value !== (initial.values[key] ?? ''));
  const changed = sourceChanged(page, initial, revised, original) || ((creating || !ready) && Object.keys(picks).length > 0);
  const command = useRegularCommand<SourceCommand>({
    session, domain, target: { action, kind, id: original?.id }, permitted: actionable,
    invalidate, send: (body, requestId) => saveSource(page, session.csrf, body, requestId),
    saved(receipt) {
      done.current = true;
      saved(receipt.original, !!enrollment && !!revision && revision.enrollmentVersion !== enrollment.revision);
    },
  });
  const locked = command.pending.length > 0 || command.busy;
  const exit = useDraftExit(changed || locked, () => done.current, () => { done.current = true; });
  const error = failure || command.error;
  useLayoutEffect(() => { heading.current?.focus(); }, []);
  useLayoutEffect(() => () => focus.current?.release(), []);
  useLayoutEffect(() => {
    if (!error) return;
    focus.current?.focus(alert.current);
    focus.current?.release();
  }, [error]);
  useLayoutEffect(() => {
    if (!checked.unavailable) return;
    if (creating) change(initial);
    pick({});
    fail('原选择已变化或不再可用，请重新选择。');
  }, [checked.unavailable, initial, creating]);

  function switchObject(next: Picks, from = draft.values.from) {
    if (locked) return;
    if (revisable) {
      fail('');
      pick(next);
      return;
    }
    const reset = () => {
      done.current = false;
      fail('');
      change({ values: { from, until: draft.values.until ?? '' }, lines: [] });
      pick(next);
    };
    if (contentChanged) exit.request(reset);
    else reset();
  }

  function invalid(event: InvalidEvent<HTMLFormElement>) {
    const field = event.target;
    if (!(field instanceof HTMLInputElement)) return;
    const group = field.closest<HTMLElement>('[data-source-field]');
    if (!group || !(field.validity.valueMissing || (field.validity.patternMismatch && !field.value.trim()))) return;
    event.preventDefault();
    if (event.currentTarget.querySelector('input:invalid') !== field) return;
    focus.current?.release();
    focus.current = undefined;
    const select = group.querySelector<HTMLElement>('[role="combobox"]');
    fail((select ? '请选择' : '请填写') + group.dataset.sourceField + '。');
    const target = select ?? field;
    target.focus({ preventScroll: true });
    target.scrollIntoView({ block: 'nearest' });
  }

  function submit(form: HTMLFormElement) {
    if (!permitted || !ready || locked || (!removing && !changed)) return;
    focus.current?.release();
    const missingLine = form.querySelector<HTMLButtonElement>('[data-add-line]');
    if (missingLine) {
      focus.current = undefined;
      fail('请添加' + missingLine.dataset.addLine + '。');
      missingLine.focus();
      return;
    }
    focus.current = waitForFocus();
    fail('');
    try {
      const payload = creating ? { ...draft, values: { ...draft.values, ...selected } } : revised;
      void command.submit(sourceCommand(page, payload, original, removing));
    } catch (e) {
      fail(message(e));
      alert.current?.focus();
    }
  }

  const name = { create: '新建', correct: '更正', delete: '删除' }[action] + title;
  return <PayrollRecordPage bodyLabel={name + '正文'} busy={command.busy} ready={!!permitted}
    identity={<Typography component="h1" ref={heading} tabIndex={-1} className="record-control-name">{name}</Typography>}
    actions={<>
      {permitted && ready && !locked && <Button variant="contained" color={removing ? 'error' : 'primary'}
        type="submit" form="source-editor" disabled={!removing && !changed}>{removing ? '确认删除' : '保存'}</Button>}
      <Button onClick={() => exit.request(cancel)}>取消{removing ? '删除' : '编辑'}</Button>
    </>}
    notices={<>
      {paused && <Alert severity="warning" action={<Button onClick={invalidate}>重新读取</Button>}>暂时无法核对当前记录。</Alert>}
      {error && <Alert severity="error" ref={alert} tabIndex={-1}>{error}</Alert>}
      {permitted && command.pending.map(ref => <Alert severity="warning" key={ref.submissionId}
        action={<Button disabled={command.busy} onClick={() => void command.check(ref)}>查看保存结果</Button>}>
        保存结果尚未确认。原请求 {ref.submissionId}
      </Alert>)}
      {actionable && command.retry && <Button disabled={command.busy} onClick={() => void command.resend()}>按原请求重送</Button>}
      {permitted && command.recovered && <RecoveredSource page={page} result={command.recovered.original} />}
      {permitted && checked.error && <Alert severity="warning" action={<>
        <Button onClick={checked.invalidate}>重新核对</Button>
        {!locked && <Button onClick={() => switchObject({})}>重新选择</Button>}
      </>}>{checked.error}</Alert>}
    </>}>
    {permitted && checked.data && !locked && <form id="source-editor" onInvalidCapture={invalid} onSubmit={e => { e.preventDefault(); submit(e.currentTarget); }}>
      <fieldset disabled={locked} style={{ margin: 0, padding: 0, border: 0, minWidth: 0 }}>
        <ObjectForm>
          <ObjectDetailSection title="适用期间">
            <ObjectTextField label="生效日" type="date" required value={draft.values.from ?? ''} disabled={removing}
              onChange={e => {
                if (creating && stages[page].length) switchObject({}, e.target.value);
                else {
                  if (revisable) pick({});
                  change({ ...draft, values: { ...draft.values, from: e.target.value } });
                }
              }} />
            <ObjectTextField label="失效日（不含）" type="date" value={draft.values.until ?? ''} disabled={removing}
              onChange={e => change({ ...draft, values: { ...draft.values, until: e.target.value } })} />
          </ObjectDetailSection>
          {creating && stages[page].length > 0 && <ObjectDetailSection title="选择办理对象">
            <RegularSelection order={stages[page]} domain={domain} picks={checked.data} change={switchObject} day={draft.values.from ?? ''} />
            {!ready && stages[page].every(([key]) => picks[key]) && <Alert severity="info">{matches ? '当前选择暂不可办理。' : '请选择原参缴登记及对应修订。'}</Alert>}
          </ObjectDetailSection>}
          {revisable && <ObjectDetailSection title={page === 'proofs' ? '更新原参缴登记的修订' : '更新原任职和账户的版本'}>
            <RegularSelection order={stages[page]} domain={domain} picks={checked.data} change={switchObject} day={draft.values.from ?? ''} />
            {reselecting && <Button onClick={() => switchObject({})}>保留原版本</Button>}
            {reselecting && !ready && stages[page].every(([key]) => picks[key]) &&
              <Alert severity="info">{page === 'proofs' ? '请选择原参缴登记。' : '请选择原账户、人员和任职。'}</Alert>}
          </ObjectDetailSection>}
          {(ready || revisable) && <SourceValues page={page} draft={revised} change={removing ? undefined : next => {
            fail('');
            // Keep original references in the editable draft. Clearing the
            // verified selection must restore them without losing other edits.
            if (revision) {
              const values = { ...next.values };
              for (const key of Object.keys(revision)) values[key] = initial.values[key];
              change({ ...next, values });
            } else change(next);
          }} />}
        </ObjectForm>
      </fieldset>
    </form>}
    <UnsavedChangesDialog {...exit.dialog} pending={locked} />
  </PayrollRecordPage>;
}
