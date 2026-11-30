import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { useSearchParams } from 'react-router-dom';
import {
  Alert,
  Button,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import {
  ObjectDetailSection,
  ObjectDetailField,
  EffectiveDates,
  ObjectForm,
  HistoryNotice,
  recordedTime,
} from '@chnhcm/ui';
import type { Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { awardLabels, awardOriginal, payDetail, payMoney, type Award } from './basePay';
import { PayBasisFacts } from './BasePayFacts';
import { BasePayEditor } from './BasePayEditor';

export function BasePayPanel({
  assignment,
  timelineHost,
  session,
  host,
  onDenied,
}: {
  assignment: string;
  timelineHost: HTMLElement | null;
  session: Models['Principal'];
  host: HTMLElement | null;
  onDenied: () => void;
}) {
  const [params, setParams] = useSearchParams();
  const selectedAwardId = params.get('selectedAwardId') || undefined;
  const originalId = params.get('award') ?? '';
  const rev = params.get('awardRevision') ?? '';
  const timelineSelection = originalId && rev ? undefined : selectedAwardId;
  const view = useRead(JSON.stringify([session.subjectId, assignment, timelineSelection]), () =>
    payDetail(assignment, timelineSelection),
  );
  const data = view.data;
  const original = useRead(
    data && originalId && rev ? JSON.stringify([assignment, originalId, rev]) : undefined,
    () => awardOriginal(originalId, rev),
    'fresh',
  );
  const [edit, setEdit] = useState<{ action: string; award?: Award }>();
  const [notice, setNotice] = useState('');
  const opener = useRef<string>('');
  // Previously handed-off bookmarks can identify an exact decision date.
  const legacyDay = params.get('payDay');
  useEffect(() => {
    if (!data || !legacyDay) return;
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      next.delete('payDay');
      const match = data.dates.find((node) => node.effectiveDate === legacyDay);
      if (!selectedAwardId && match) next.set('selectedAwardId', match.awardId);
      return next;
    }, { replace: true });
  }, [data, legacyDay, selectedAwardId, setParams]);
  useEffect(() => {
    if (view.status === 403 || view.status === 404) {
      setEdit(undefined);
      onDenied();
    }
  }, [view.status]);
  const sourceFocus = params.get('payFocus');
  const seenFocus = useRef('');
  useEffect(() => {
    if (!sourceFocus || !data) return;
    const key = location.href;
    if (seenFocus.current === key) return;
    const link = sourceFocus.startsWith('pay-basis-') ? document.getElementById(sourceFocus) : null;
    if (link) {
      link.focus();
      seenFocus.current = key;
    }
  }, [sourceFocus, data, original.data]);
  const setQueryParams = (change: Record<string, string | undefined>) =>
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      for (const [k, v] of Object.entries(change)) {
        if (v) next.set(k, v);
        else next.delete(k);
      }
      return next;
    });
  const [focusTarget, setFocusTarget] = useState('');
  useLayoutEffect(() => {
    if (!focusTarget || edit || originalId || !data) return;
    const target = document.getElementById(focusTarget);
    if (target) {
      target.focus();
      setFocusTarget('');
    }
  }, [focusTarget, edit, originalId, data]);
  const focus = () => setFocusTarget(opener.current);
  const focusDate = useRef(false);
  useLayoutEffect(() => {
    if (!focusDate.current || !data || !timelineHost) return;
    timelineHost.querySelector<HTMLElement>('[aria-current="date"]')?.focus({ preventScroll: true });
    focusDate.current = false;
  }, [data, timelineHost]);
  const start = (action: string, el: HTMLElement, award?: Award) => {
    opener.current = el.id;
    setNotice('');
    setEdit({ action, award });
  };
  if (view.error)
    return (
      <Alert severity="error" action={
        selectedAwardId && view.status === 404 ? (
          <Button onClick={() => setQueryParams({
            selectedAwardId: undefined, award: undefined, awardRevision: undefined, payFocus: undefined,
          })}>返回工资核定</Button>
        ) : <Button onClick={view.refresh}>重试</Button>
      }>
        {view.error}
      </Alert>
    );
  if (!data) return <Typography role="status">正在读取个人基本工资…</Typography>;
  if (edit && data.actions.includes(edit.action))
    return (
      <BasePayEditor
        key={edit.action + (edit.award?.revision ?? '')}
        session={session}
        detail={data}
        action={edit.action}
        award={edit.award}
        initialDay={edit.award?.effectiveDate ?? ''}
        host={host}
        onDenied={() => {
          setEdit(undefined);
          view.invalidate();
          onDenied();
        }}
        onReload={view.refresh}
        onCancel={() => {
          setEdit(undefined);
          focus();
        }}
        onSaved={(receipt) => {
          setEdit(undefined);
          opener.current = 'award-' + receipt.award.revision;
          setNotice('已保存 · 申请号 ' + receipt.submissionId);
          const index = data.dates.findIndex((node) => node.awardId === receipt.award.awardId);
          const adjacent = index >= 0 ? data.dates[index - 1] ?? data.dates[index + 1] : undefined;
          setQueryParams({
            selectedAwardId: receipt.award.action === 'WITHDRAW' ? adjacent?.awardId : receipt.award.awardId,
            award: undefined, awardRevision: undefined, payFocus: undefined,
          });
          view.invalidate();
          focus();
        }}
      />
    );
  if (originalId && rev) {
    const record = original.data?.assignmentId === assignment ? original.data : undefined;
    return (
      <>
        <HistoryNotice
          label="返回核定记录"
          onReturn={() => {
            setQueryParams({
              award: undefined, awardRevision: undefined, payFocus: undefined,
              selectedAwardId: data.dates.some((node) => node.awardId === selectedAwardId) ? selectedAwardId : undefined,
            });
            setFocusTarget('award-' + rev);
          }}
        />
        {original.error && <Alert severity="error">{original.error}</Alert>}
        {record && (
          <>
            <ObjectDetailSection title={awardLabels[record.action] + '原件'}>
              <ObjectDetailField label="生效日期">{record.effectiveDate}</ObjectDetailField>
              <ObjectDetailField label="个人基本工资">{payMoney(record)}</ObjectDetailField>
              {record.reason && <ObjectDetailField label="业务原因">{record.reason}</ObjectDetailField>}
              {record.note && <ObjectDetailField label="本次缘由">{record.note}</ObjectDetailField>}
              <ObjectDetailField label="记录时刻">
                <time dateTime={record.recordedAt}>{recordedTime(record.recordedAt)}</time>
              </ObjectDetailField>
              {record.operator && <ObjectDetailField label="办理人">{record.operator}</ObjectDetailField>}
            </ObjectDetailSection>
            {record.basis && (
              <PayBasisFacts basis={record.basis} title="核定时依据" day={record.effectiveDate} original />
            )}
          </>
        )}
      </>
    );
  }
  return (
    <ObjectForm>
      {notice && (
        <Alert severity="success" onClose={() => setNotice('')}>
          {notice}
        </Alert>
      )}
      {host &&
        createPortal(
          <>
            {['FIRST', 'ADJUST']
              .filter((a) => data.actions.includes(a))
              .map((a) => (
                <Button
                  id={'pay-action-' + a}
                  key={a}
                  variant="contained"
                  onClick={(e) => start(a, e.currentTarget)}
                >
                  {awardLabels[a]}
                </Button>
              ))}
          </>,
          host,
        )}
      {timelineHost && data.dates.length > 0 && createPortal(
        <EffectiveDates
          dates={data.dates.map((node) => node.effectiveDate)}
          selected={data.current?.effectiveDate}
          onSelect={(day) => {
            const node = data.dates.find((item) => item.effectiveDate === day);
            if (node && node.awardId !== data.current?.awardId) {
              focusDate.current = true;
              setQueryParams({ selectedAwardId: node.awardId, payFocus: undefined });
            }
          }}
        />,
        timelineHost,
      )}
      {data.current && data.from && (
        <ObjectDetailSection title="个人基本工资">
          <ObjectDetailField label="个人基本工资">{payMoney(data.current)}</ObjectDetailField>
          <ObjectDetailField label="工资期间">
            {periodLabel(data.from, data.endInclusive)}{data.future && '（尚未生效）'}
          </ObjectDetailField>
        </ObjectDetailSection>
      )}
      {data.message && <Typography>{data.message}</Typography>}
      {data.policyPeriods.length > 0 && (
        <ObjectDetailSection title="适用制度">
          <Stack spacing={2}>
            {data.policyPeriods.map((part) => (
              <section key={part.from} aria-label={periodLabel(part.from, part.endInclusive)}>
                <Typography component="h3" variant="subtitle2">{periodLabel(part.from, part.endInclusive)}</Typography>
                {part.basis
                  ? <PayBasisFacts basis={part.basis} day={part.from} selectedAwardId={data.current?.awardId} />
                  : <Typography>该期间没有可确认的适用制度</Typography>}
                {part.rateUnavailable && <Typography>该期间没有适用薪标</Typography>}
              </section>
            ))}
          </Stack>
        </ObjectDetailSection>
      )}
      {data.items.length > 0 && (
        <ObjectDetailSection title="按日核定记录">
          <TableContainer>
            <Table size="small" aria-label="按日核定记录">
              <TableHead>
                <TableRow>
                  {['生效日期', '办理', '个人基本工资', '操作'].map((h) => (
                    <TableCell key={h}>{h}</TableCell>
                  ))}
                </TableRow>
              </TableHead>
              <TableBody>
                {data.items.map((r) => (
                  <TableRow key={r.revision}>
                    <TableCell>{r.effectiveDate}</TableCell>
                    <TableCell>{awardLabels[r.action]}</TableCell>
                    <TableCell>{payMoney(r)}</TableCell>
                    <TableCell>
                      <Button
                        id={'award-' + r.revision}
                        onClick={() =>
                          setQueryParams({ selectedAwardId: data.current?.awardId, award: r.awardId, awardRevision: r.revision, payFocus: undefined })
                        }
                      >
                        查看原件
                      </Button>
                      {r.current &&
                        ['CORRECT', 'WITHDRAW']
                          .filter((a) => data.actions.includes(a))
                          .map((a) => (
                            <Button
                              id={'pay-action-' + a + '-' + r.revision}
                              key={a}
                              onClick={(e) => start(a, e.currentTarget, r)}
                            >
                              {awardLabels[a]}
                            </Button>
                          ))}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
        </ObjectDetailSection>
      )}
    </ObjectForm>
  );
}

function periodLabel(from: string, end?: string) {
  if (!end) return from + ' 起';
  return from === end ? from : from + ' 至 ' + end;
}
