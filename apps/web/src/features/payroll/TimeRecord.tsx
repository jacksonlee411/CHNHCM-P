import { useRef, useState } from 'react';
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
  const { assignmentId, month, revision, task, invalidOriginal } = useSettlementLocation(),
    [params] = useSearchParams();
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
        view.data?.canConfirm &&
        !revision &&
        !draft && (
          <Button
            ref={opener}
            variant="contained"
            onClick={() =>
              setDraft({
                days: record ? String(record.days) : '',
                dates: (record?.dates || []).join('\n'),
                expected: record?.revision || '',
              })
            }
          >
            {record ? '更正确认' : '登记并确认'}
          </Button>
        )
      }
    >
      <ObjectForm>
        <ObjectDetailSection title="本期确认">
          <ObjectDetailField label="任职原号">{assignmentId}</ObjectDetailField>
          <ObjectDetailField label="所属月">{month}</ObjectDetailField>
          {draft ? (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                const body = {
                  days: Number(draft.days),
                  dates: draft.dates.trim() ? draft.dates.trim().split(/[\s,，]+/) : [],
                  expectedRevision: draft.expected,
                };
                if (
                  await cmd.run(
                    path + JSON.stringify(body),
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
                value={draft.days}
                onChange={(e) => update('days', e.target.value)}
                slotProps={{ htmlInput: { min: 0, max: 31, step: 1 } }}
              />
              <ObjectTextField
                label="实际日期"
                multiline
                value={draft.dates}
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
              <ObjectDetailField label={task === 'absence' ? '无薪缺勤天数' : '实际出勤天数'}>
                {record.days} 天
              </ObjectDetailField>
              {!!record.dates?.length && (
                <ObjectDetailField label="实际日期">{record.dates.join('、')}</ObjectDetailField>
              )}
              <ObjectDetailField label="确认人">{record.operator}</ObjectDetailField>
              <ObjectDetailField label="确认时间">{recordedTime(record.recordedAt)}</ObjectDetailField>
              <ObjectDetailField label="确认修订">{record.revision}</ObjectDetailField>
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
