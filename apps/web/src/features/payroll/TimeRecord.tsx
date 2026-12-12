import { useEffect, useRef, useState } from 'react';
import { Button, Stack, Typography } from '@mui/material';
import { Link, useSearchParams } from 'react-router-dom';
import { api, unwrap } from '@chnhcm/api-client';
import {
  ObjectForm,
  ObjectTextField,
  ObjectDetailField,
  ObjectDetailSection,
  recordedTime,
} from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { rememberDetailOpener, useDetailOpener } from '../../shared/navigation';
import {
  SettlementPageFrame,
  useSettlementCommand,
  useSettlementLocation,
  type Operator,
} from './SettlementForm';

const attendance = '/api/v1/worktime/assignments/{assignmentId}/attendance';
const absence = '/api/v1/worktime/assignments/{assignmentId}/absence';
export function TimeRecord({ session }: { session: Operator }) {
  const selection = useSettlementLocation();
  const key = JSON.stringify([session.subjectId, selection.assignmentId, selection.month, selection.task, selection.revision, selection.invalidOriginal]);
  return <TimeRecordContent key={key} session={session} selection={selection} />;
}

function TimeRecordContent({ session, selection }: { session: Operator; selection: ReturnType<typeof useSettlementLocation> }) {
  const { assignmentId, month, revision, task, invalidOriginal } = selection;
  const [params] = useSearchParams();
  const path = task === 'absence' ? absence : attendance,
    title = task === 'absence' ? '已确认无薪缺勤' : '出勤月结';
  const view = useRead(
    invalidOriginal ? undefined : session.subjectId + path + assignmentId + month + (revision || ''),
    () => api.GET(path, { params: { path: { assignmentId }, query: { month, revision } } }).then(unwrap),
    'fresh',
  );
  const cmd = useSettlementCommand(session, view.invalidate),
    record = view.data?.record;
  const [draft, setDraft] = useState<{ days: string; dates: string; expected: string } | null>(null),
    [dirty, setDirty] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  useDetailOpener(!!view.data);
  const canConfirm = view.data?.canConfirm === true;
  const activeDraft = canConfirm ? draft : null;
  useEffect(() => {
    if ((view.data && !view.data.canConfirm) || [401, 403, 404].includes(view.status ?? 0)) {
      setDraft(null);
      setDirty(false);
    }
  }, [view.data, view.status]);
  function cancel() {
    setDraft(null);
    setDirty(false);
    requestAnimationFrame(() => opener.current?.focus());
  }
  function update(field: 'days' | 'dates', value: string) {
    if (draft) {
      setDraft({ ...draft, [field]: value });
      setDirty(true);
    }
  }
  const setOriginal = (rev: string, kind: string) => {
    const next = new URLSearchParams(params);
    next.set('revision', rev);
    next.set('task', kind);
    return '?' + next;
  };
  return (
    <SettlementPageFrame
      title={title + (revision ? '原件' : '')}
      ready={!!view.data}
      readError={invalidOriginal ? '无法定位所选原件，请核对修订' : view.error}
      feedback={cmd}
      dirty={dirty}
      discard={() => {
        setDraft(null);
        setDirty(false);
      }}
      actions={
        canConfirm &&
        !revision &&
        !draft && (
          <Button
            ref={opener}
            variant="contained"
            onClick={() =>
              setDraft({
                days: record?.days === undefined ? '' : String(record.days),
                dates: (record?.dates || []).join('\n'),
                expected: record?.revision || '',
              })
            }
          >
            {record?.status === 'withdrawn' ? '重新确认' : record ? '更正确认' : '登记并确认'}
          </Button>
        )
      }
    >
      <ObjectForm>
        <ObjectDetailSection title={revision ? '确认原件' : '本期确认'}>
          <ObjectDetailField label="任职原号">{assignmentId}</ObjectDetailField>
          <ObjectDetailField label="所属月">{month}</ObjectDetailField>
          {activeDraft ? (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                const body = {
                  days: Number(activeDraft.days),
                  dates: activeDraft.dates.trim() ? activeDraft.dates.trim().split(/[\s,，]+/) : [],
                  expectedRevision: activeDraft.expected,
                };
                if (
                  await cmd.run(
                    JSON.stringify([path, assignmentId, month, body]),
                    (header) =>
                      api
                        .POST(path, { params: { path: { assignmentId }, query: { month }, header }, body })
                        .then(unwrap),
                    '已保存确认修订',
                  )
                )
                  cancel();
              }}
            >
              <ObjectTextField
                autoFocus
                type="number"
                label={task === 'absence' ? '无薪缺勤天数' : '实际出勤天数'}
                required
                value={activeDraft.days}
                onChange={(e) => update('days', e.target.value)}
                slotProps={{ htmlInput: { min: 0, max: 31, step: 1 } }}
              />
              <ObjectTextField
                label="实际日期"
                multiline
                value={activeDraft.dates}
                helperText={
                  task === 'absence'
                    ? '逐日填写 YYYY-MM-DD。'
                    : '月中变价或计薪归属发生变化时逐日填写 YYYY-MM-DD。'
                }
                onChange={(e) => update('dates', e.target.value)}
              />
              <Stack direction="row">
                <Button type="submit" disabled={cmd.busy}>
                  确认保存
                </Button>
                <Button disabled={cmd.busy} onClick={cancel}>
                  取消编辑
                </Button>
              </Stack>
            </form>
          ) : record ? (
            <>
              {record.status === 'withdrawn' && <Typography>本期确认已撤回。</Typography>}
              {record.days !== undefined && (
                <ObjectDetailField label={task === 'absence' ? '无薪缺勤天数' : '实际出勤天数'}>
                  {record.days} 天
                </ObjectDetailField>
              )}
              {!!record.dates?.length && (
                <ObjectDetailField label="实际日期">{record.dates.join('、')}</ObjectDetailField>
              )}
              {record.operator && <ObjectDetailField label="办理人">{record.operator}</ObjectDetailField>}
              {record.recordedAt && <ObjectDetailField label="办理时间">{recordedTime(record.recordedAt)}</ObjectDetailField>}
              <ObjectDetailField label="修订号">{record.revision}</ObjectDetailField>
              {record.previous && (
                <Link
                  id="prior-time"
                  onClick={rememberDetailOpener}
                  to={setOriginal(record.previous, task)}
                  state={{ fromPayroll: true, returnLabel: '返回本次确认' }}
                >
                  查看前一修订
                </Link>
              )}
              {record.absenceCoverage && (
                <Link
                  id="absence-cover"
                  onClick={rememberDetailOpener}
                  to={setOriginal(record.absenceCoverage, 'absence')}
                  state={{ fromPayroll: true, returnLabel: '返回出勤月结' }}
                >
                  查看覆盖的缺勤原件
                </Link>
              )}
            </>
          ) : (
            view.data && <Typography>本期尚无确认记录。</Typography>
          )}
        </ObjectDetailSection>
      </ObjectForm>
    </SettlementPageFrame>
  );
}
