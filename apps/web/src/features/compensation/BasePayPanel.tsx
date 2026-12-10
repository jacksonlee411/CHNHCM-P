import { periodLabel } from './rates';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import {
  Alert,
  Button,
  Stack,
  IconButton, Menu, MenuItem,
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
import MoreVertIcon from '@mui/icons-material/MoreVert';
import type { Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { awardLabels, awardOriginal, payDetail, paySelection, payMoney, type Award } from './basePay';
import { PayBasisFacts } from './BasePayFacts';
import { AwardOfferFacts } from './AwardOfferFacts';
import { logPositions } from '../personnel/historyVisits';
import { AllowancePanel } from './AllowancePanel';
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
  const route = useLocation(), navigate = useNavigate();
  const visit = route.key;
  const [menu, setMenu] = useState<HTMLElement | null>(null);
  const selectedAwardId = params.get('selectedAwardId') || undefined;
  const originalId = params.get('award') ?? '';
  const rev = params.get('awardRevision') ?? '';
  const choose = params.get('chooseAward') === '1';
  const legacyDay = !originalId && !selectedAwardId ? params.get('payDay') : null;
  const invalidDay = legacyDay !== null && (!/^\d{4}-\d{2}-\d{2}$/.test(legacyDay) || params.getAll('payDay').length !== 1);
  const view = useRead(!originalId && !choose && legacyDay === null ? JSON.stringify([session.subjectId, assignment, selectedAwardId, visit]) : undefined,
    () => payDetail(assignment, selectedAwardId), 'fresh');
  const data = view.data;
  const needsSelection = choose || legacyDay !== null || !!selectedAwardId && view.status === 404;
  const selection = useRead(!originalId && needsSelection && !invalidDay ? JSON.stringify([assignment,visit,legacyDay]) : undefined,
    () => paySelection(assignment,legacyDay ?? undefined),'fresh');
  const original = useRead(originalId && rev ? JSON.stringify([assignment, originalId, rev, visit]) : undefined,
    async () => {
      const award = await awardOriginal(originalId, rev);
      if (award.assignmentId !== assignment || award.awardId !== originalId || award.revision !== rev) throw new Error('所选核定原件不可用');
      return award;
    }, 'fresh');
  const [edit, setEdit] = useState<{
    action: string;
    award?: Award;
    visit: string;
    detail: Models['PayTimeline'];
  }>();
  const [notice, setNotice] = useState('');
  const opener = useRef<string>('');
  useEffect(() => {
    const resolved = selection.data?.resolvedAwardId;
    if (!legacyDay || !resolved) return;
    setParams(previous => {
      if (previous.has('selectedAwardId') || previous.get('payDay')!==legacyDay) return previous;
      const next=new URLSearchParams(previous);
      next.delete('payDay'); next.set('selectedAwardId',resolved);
      return next;
    },{replace:true});
  },[legacyDay,selection.data,setParams]);
  useEffect(() => {
    if (view.status === 403 || view.status === 404) {
      setEdit(undefined);
      onDenied();
    }
  }, [view.status]);
  useEffect(() => {
    if (edit && (edit.visit !== visit || (data && !data.actions.includes(edit.action)))) setEdit(undefined);
  }, [edit, visit, data]);
  const sourceFocus = params.get('payFocus');
  const seenFocus = useRef('');
  useEffect(() => {
    if (!sourceFocus || !(originalId ? original.data : data)) return;
    const key = location.href;
    if (seenFocus.current === key) return;
    const link = sourceFocus.startsWith('pay-basis-') ? document.getElementById(sourceFocus) : null;
    if (link) {
      link.focus();
      seenFocus.current = key;
    }
  }, [sourceFocus, originalId, data, original.data]);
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
    if (!data) return;
    opener.current = el.id;
    setNotice('');
    setEdit({ action, award, visit, detail: data });
  };
  if (invalidDay) return <Alert severity="error">工资核定日期无效，请从人员名录重新选择。</Alert>;
  if (needsSelection && !originalId && !selection.error && !selection.data) return <Typography role="status">正在读取可选核定…</Typography>;
  if (needsSelection && !originalId) return <Stack spacing={1}>
    <Alert severity="info">请重新选择工资核定。</Alert>
    {selection.error && <Alert severity="error" action={<Button onClick={selection.refresh}>重试</Button>}>{selection.error}</Alert>}
    {selection.data?.dates.map(node => <Button key={node.awardId} onClick={() => setQueryParams({selectedAwardId:node.awardId,chooseAward:undefined,payDay:undefined})}>{node.effectiveDate}</Button>)}
    {selection.data?.dates.length === 0 && <span>当前没有可选核定。</span>}
  </Stack>;
  if (view.error) return <Alert severity="error" action={<Button onClick={view.refresh}>重试</Button>}>{view.error}</Alert>;
  const editing = edit?.visit === visit ? edit : undefined;
  if (editing && (!data || data.actions.includes(editing.action)))
    return (
      <BasePayEditor
        key={visit + editing.action + (editing.award?.revision ?? '')}
        session={session}
        detail={data ?? editing.detail}
        checking={!data}
        action={editing.action}
        award={editing.award}
        initialDay={editing.award?.effectiveDate ?? ''}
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
          opener.current = 'pay-more';
          setNotice('已保存');
          const dates = data?.dates ?? [];
          const index = dates.findIndex((node) => node.awardId === receipt.award.awardId);
          const adjacent = index >= 0 ? dates[index - 1] ?? dates[index + 1] : undefined;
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
    function salarySource(value: string | undefined, ref: Models['AwardRevisionRef'] | undefined, label: string) {
      if (!ref || ref.revision === rev) return value;
      const next = new URLSearchParams(params);
      next.set('award', ref.awardId);
      next.set('awardRevision', ref.revision);
      next.delete('payFocus');
      return <Link to={route.pathname+'?'+next} aria-label={label+' · '+value}
        state={{logVisit:route.state?.logVisit, comparisonParent:true}}>{value}</Link>;
    }
    return (
      <>
        <HistoryNotice
          label={route.state?.raiseSource ? '返回调薪工作表' : route.state?.payrollSource ? route.state.returnLabel || '返回工资试算' : route.state?.comparisonParent ? '返回核定原件' : params.has('returnLog') ? '返回变更日志' : '返回工资核定'}
          onReturn={() => {
            if (route.state?.raiseSource) {
              const line = route.state.raiseLine;
              navigate('/compensation/bonus-cycles/raises/' + route.state.raiseSource + '?' + new URLSearchParams({ line }), {
                replace: true,
                state: { detailReturn: 'raise-award-' + line },
              });
              return;
            }
            if (route.state?.comparisonParent || route.state?.payrollSource) { navigate(-1); return; }
            if (params.has('returnLog')) {
              const saved=logPositions(session).get(route.state?.logVisit);
              if (saved && sourceFocus) navigate(saved.href,{replace:true,state:{logVisit:route.state.logVisit,enteredFrom:saved.enteredFrom}});
              else if (route.state?.logVisit) navigate(-1);
              else setQueryParams({tab:'history',award:undefined,awardRevision:undefined,returnLog:undefined});
              return;
            }
            setQueryParams({
              award: undefined, awardRevision: undefined, payFocus: undefined,
              selectedAwardId: record ? selectedAwardId ?? originalId : undefined,
              chooseAward: record ? undefined : '1', payDay: undefined,
            });
            setFocusTarget('pay-more');
          }}
        />
        {original.error && <Alert severity="error">{original.error}</Alert>}
        {record && (
          <>
            <ObjectDetailSection title={awardLabels[record.action] + '原件'}>
              <ObjectDetailField label="生效日期">{record.effectiveDate}</ObjectDetailField>
              <ObjectDetailField label="个人基本工资">{payMoney(record)}</ObjectDetailField>
              {record.offer && <AwardOfferFacts offer={record.offer} returnTo={route.pathname + route.search} />}
              {record.offerSourceIssue && <Typography>{record.offerSourceIssue}</Typography>}
              {record.fullTimeFactor && <ObjectDetailField label="已采用全职报价">{record.fullTimeAmount} 元/月 × {record.fullTimeFactor}</ObjectDetailField>}
              {record.comparison && <ObjectDetailField label="办理前后工资">{salarySource(record.comparison.before,record.comparison.beforeOriginal,'查看办理前的工资原件')} → {salarySource(record.comparison.after,record.comparison.afterOriginal,'查看办理后的工资原件')}</ObjectDetailField>}
              {record.reason && <ObjectDetailField label="业务原因">{record.reason}</ObjectDetailField>}
              {record.note && <ObjectDetailField label="本次缘由">{record.note}</ObjectDetailField>}
              <ObjectDetailField label="记录时刻">
                <time dateTime={record.recordedAt}>{recordedTime(record.recordedAt)}</time>
              </ObjectDetailField>
              {record.operator && <ObjectDetailField label={record.operatorIdentified ? "办理人" : "操作者标识"}>{record.operator}</ObjectDetailField>}
            </ObjectDetailSection>
            {record.basis && (
              <PayBasisFacts basis={record.basis} title="核定时依据" day={record.effectiveDate} original />
            )}
          </>
        )}
      </>
    );
  }
  if (!data) return <Typography role="status">正在读取个人基本工资…</Typography>;
  if (params.has('allowances') || params.has('allowanceId')) return <AllowancePanel key={assignment} assignment={assignment} session={session}/>;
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
            <Button onClick={view.invalidate}>刷新工资</Button>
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
            {data.current && data.actions.some(a => a === 'CORRECT' || a === 'WITHDRAW') && <>
              <IconButton id="pay-more" aria-label={'更多操作 · '+data.current.effectiveDate} aria-haspopup="menu" aria-expanded={!!menu} onClick={e => setMenu(e.currentTarget)}><MoreVertIcon /></IconButton>
              <Menu anchorEl={menu} open={!!menu} onClose={() => setMenu(null)}>
                {['CORRECT','WITHDRAW'].filter(a => data.actions.includes(a)).map(a => <MenuItem key={a} onClick={() => {
                  if (menu && data.current) start(a, menu, data.current);
                  setMenu(null);
                }}>{a === 'CORRECT' ? '更正本次核定' : '撤去本次核定'}</MenuItem>)}
              </Menu>
            </>}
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
          <ObjectDetailField label="生效期间">
            {periodLabel(data.from, data.endInclusive)}{data.future && '（尚未生效）'}
          </ObjectDetailField>
        </ObjectDetailSection>
      )}
      {data.message && <Typography>{data.message}</Typography>}
      {data.canReadAllowances && (
        <Button component={Link} to={'?' + new URLSearchParams({ ...Object.fromEntries(params), allowances: '1' })} state={{ benefitFrom: true }}>
          个人待遇
        </Button>
      )}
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
    </ObjectForm>
  );
}
