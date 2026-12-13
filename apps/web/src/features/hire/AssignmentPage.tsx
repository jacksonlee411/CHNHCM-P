import { useEffect, useState } from 'react';
import { Alert, Box, Button, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import {
  ObjectForm,
  EffectiveDates,
  ObjectDetailField,
  ObjectDetailIdentity,
  ObjectDetailSection,
  ObjectDetailSheet,
  ObjectTabPanel,
  RecordBackButton,
  RecordControl,
  RecordPager,
} from '@chnhcm/ui';
import * as person from '../personnel/api';
import { usePageTitle, rememberDetailOpener, useDetailOpener } from '../../shared/navigation';
import { employment } from './HirePage';
import { contractRelationships } from './HRServicePages';
import PersonIcon from '@mui/icons-material/Person';
import { logPositions } from '../personnel/historyVisits';
import { PersonChangeLog } from '../personnel/ChangeLog';
import { PersonTabs } from '../personnel/PersonTabs';
import { payAccess } from '../compensation/basePay';
import { AssignmentSettlementTasks } from '../payroll/AssignmentSettlementTasks';
import { payrollAccess, payrollPath } from '../payroll/Workbench';
import { BasePayPanel } from '../compensation/BasePayPanel';
import { JobInformation, type JobPageMode } from './JobInformation';
import { currentJobReturn, employmentHistoryReturn, personnelReturn, profileReturn } from './jobLinks';

const payrollOpener = 'assignment-payroll-trial';

export function AssignmentPage({ session }: { session: Models['Principal'] }) {
  const { id = '', assignment = '' } = useParams(),
    [params] = useSearchParams();
  return (
    <AssignmentDetail
      key={session.instanceId+session.subjectId+assignment}
      id={id}
      assignment={assignment}
      day={params.get('assignmentDay') ?? ''}
      session={session}
    />
  );
}
function AssignmentDetail({
  id,
  assignment,
  day,
  session,
}: {
  id: string;
  assignment: string;
  day: string;
  session: Models['Principal'];
}) {

  const navigate = useNavigate(), route=useLocation();
  const [actionSlot, setActionSlot] = useState<HTMLSpanElement | null>(null);
  const [payTimelineSlot, setPayTimelineSlot] = useState<HTMLDivElement | null>(null);
  const [historySlot, setHistorySlot] = useState<HTMLDivElement | null>(null);
  const [pageMode, setPageMode] = useState<JobPageMode>('browse');
  const [params, setParams] = useSearchParams();
  const pay = params.get('tab') === 'pay' && !params.has('sourceVersion');
  const log = params.get('tab') === 'history' && !params.has('sourceVersion');
  const tab = log ? 'history' : pay ? 'pay' : 'job';
  usePageTitle(log ? '变更日志' : pay ? '薪酬' : '职务信息');
  const payrollSourceBack = pay && route.state?.payrollSource === true && (
    <Button onClick={() => navigate(-1)}>
      {route.state.returnLabel === '返回工资工作台' ? '返回工资工作台' : '返回工资试算'}
    </Button>
  );
  const source = params.get('sourceVersion') || undefined;
  const view = person.useRead(JSON.stringify([assignment, day, source]), async () =>
    unwrap(
      await api.GET('/api/v1/assignments/{id}', {
        params: { path: { id: assignment }, query: { businessAt: day || undefined, sourceVersion: source } },
      }),
    ),
  );
  const data = view.data?.person === id ? view.data : undefined;
  // Keep the save feedback during an exact-day reload, without rendering the
  // full detail once the current query returns a denial or a different person.
  const showJobDetail = !!data || view.key === undefined;
  const historyRequested = !!source || params.has('adoptedRef');
  const missingHistory = !showJobDetail && historyRequested;
  const returningToAvailableAssignment = route.state?.returningToAvailableAssignment === true;
  function returnFromMissingHistory() {
    const target = currentJobReturn(params, id, assignment);
    const options = { state: { ...route.state, focusJobOriginal: true, returningToAvailableAssignment: true } };
    view.invalidate();
    if (target.path) navigate(target.path + '?' + target.params, options);
    else setParams(target.params, options);
  }
  const returnFromHistory = missingHistory
    ? <Button onClick={returnFromMissingHistory}>返回当前职务信息</Button>
    : undefined;
  const checkArrangement = !historyRequested && (!params.has('action') || returningToAvailableAssignment) &&
    !data && [403, 404].includes(view.status || 0);
  const history = person.useRead(checkArrangement || (data && !source && tab === 'job') ? id : undefined, () => employment(id));
  const supportedTerm = checkArrangement ? history.data?.terms.find(t => t.assignment === assignment && t.currentArrangement) : undefined;
  const supportedDay = supportedTerm?.currentArrangement?.day;
  const adjustReturnedDay = returningToAvailableAssignment && !!supportedDay &&
    (params.has('action') || (!!day && day !== supportedDay));
  useEffect(() => {
    if (!adjustReturnedDay || !supportedDay) return;
    // This navigation was explicitly requested, and the server confirmed the
    // same term is visible today. Do not substitute today's facts on a history URL.
    const next = new URLSearchParams(params);
    next.delete('action');
    next.set('assignmentDay', supportedDay);
    setParams(next, { replace: true, state: { ...route.state, returningToAvailableAssignment: false } });
  }, [adjustReturnedDay, supportedDay, params, route.state, setParams]);
  const limitedTerm = !adjustReturnedDay && (!day || day === supportedDay) ? supportedTerm : undefined;
  const arrangement = limitedTerm?.currentArrangement;
  const relationships = person.useRead(arrangement && tab === 'job' ? id : undefined, () => contractRelationships(id));
  const serviceOwner = relationships.data?.find(r => r.serviceTerms?.some(t => t.assignmentId === assignment));
  const visible = !!data || !!arrangement;
  const payAccessDay = day || undefined;
  const payRight = person.useRead(visible && !source ? JSON.stringify([assignment, payAccessDay, session.subjectId]) : undefined, () => payAccess(assignment, payAccessDay));
  const profile = person.useRead(data?.primaryJob ? id : undefined, () => person.profile(id));
  const access = person.useRead(data && !source ? JSON.stringify([id, assignment]) : undefined, () => person.changeAccess(session, id, assignment));
  const showPayrollShortcut = !!data && tab === 'job' && pageMode === 'browse' && !historyRequested &&
    (!day || data.effectiveDates?.includes(day));
  // The menu grant is not a grant for this term or period. The workbench checks
  // the actual payroll attribution, including for group-scoped readers.
  const payrollEntry = person.useRead(showPayrollShortcut ? route.key : undefined, payrollAccess, 'fresh');
  const returningFromPayroll = window.history.state?.detailOpener === payrollOpener;
  const returningFromCosts = window.history.state?.detailOpener === 'assignment-personal-costs';
  const [settlementReady, setSettlementReady] = useState<string>();
  const jobReturnReady = !!history.data && (!arrangement || !!(relationships.data || relationships.error));
  // Payroll returns to the current record or its link, not to the auxiliary
  // employment history, which can be slow or independently unavailable.
  const returnReady = returningFromPayroll
    ? !showPayrollShortcut || !!payrollEntry.data || !!payrollEntry.error
    : tab !== 'job' || jobReturnReady;
  useDetailOpener(visible && returnReady && pageMode === 'browse',
    returningFromPayroll ? 'assignment-record-identity' : undefined);
  const otherTerms = history.data?.terms.filter((t) => t.assignment !== assignment);
  const listed = params.get('from') === 'directory',
    query = person.parse(params);
  const anchor = params.get('selected') || assignment;
  const navigation = person.useRead(listed ? anchor + person.directoryParams(params) : undefined, () =>
    person.directory(session, params, anchor),
  );
  const nav = navigation.data?.navigation;
  async function move(direction: 'previous' | 'next') {
    const entry = location.href;
    try {
      const fresh = await person.directory(session, params, anchor);
      if (location.href !== entry) return;
      const position = fresh.navigation,
        target = position?.[direction];
      if (!position || !target) {
        navigation.refresh();
        return;
      }
      const next = person.directoryParams(params);
      next.set(
        'page',
        String(Math.ceil((position.position + (direction === 'previous' ? -1 : 1)) / query.pageSize)),
      );
      navigate(person.directoryTarget(next, target.person, target.assignment));
    } catch {
      if (location.href === entry) navigation.refresh();
    }
  }
  const backQuery = person.directoryParams(params);
  const returnAction = params.get('returnAction');
  const registerQuery = new URLSearchParams(params);
  for (const key of ['returnAction', 'returnTo', 'assignmentDay', 'action', 'sourceVersion', 'sourceEntry'])
    registerQuery.delete(key);
  if (params.get('action') !== returnAction) registerQuery.delete('adoptedRef');
  const originalReturn = personnelReturn(params.get('returnTo'));
  const registerOrigin =
    originalReturn && originalReturn.split('?')[0] === '/personnel/actions/' + returnAction
      ? originalReturn
      : undefined;
  const historyOrigin = employmentHistoryReturn(params.get('returnTo'), id);
  const back = returnAction
    ? registerOrigin || '/personnel/actions/' + returnAction + '?' + registerQuery
    : historyOrigin || profileReturn(params.get('returnTo'), id) || (listed ? person.path + '?' + backQuery : person.path + '/' + id + '?' + backQuery);
  const personQuery = person.directoryParams(params);
  if (listed) personQuery.set('from', 'directory');
  personQuery.set('assignment', assignment);
  const selectedDay = day || data?.businessAt;
  if (selectedDay) personQuery.set('assignmentDay', selectedDay);
  const path = person.path + '/' + id;
  const secondary = new URLSearchParams(params);
  if (selectedDay) secondary.set('assignmentDay', selectedDay);
  const legacy = new URLSearchParams(params);
  legacy.set('view', 'history');
  const sourceAssignment = personnelReturn(path + '/assignments/' + assignment + '?' + params);
  if (sourceAssignment) legacy.set('returnTo', sourceAssignment);
  const browsing = tab === 'job' && pageMode === 'browse' && !source;
  const showRelatedTabs = (tab !== 'job' || pageMode !== 'history') && !source;
  const dates = data?.effectiveDates || [];
  const hasPay = !!payRight.data?.available;
  const hasHistory = !!access.data?.length;
  const tabs = showRelatedTabs && (!!profile.data || hasPay || hasHistory);
  const jobQuery = new URLSearchParams(params);
  for (const key of ['tab','payDay','selectedAwardId','award','awardRevision','payFocus','returnLog','logAction','logRevision']) jobQuery.delete(key);
  const payQuery = new URLSearchParams(jobQuery);
  payQuery.set('tab', 'pay');
  const logQuery = new URLSearchParams(jobQuery);
  logQuery.set('tab', 'history');
  useEffect(() => {
    if (!log) return;
    if (checkArrangement && !history.data && !history.error) return;
    if (arrangement) {
      navigate(route.pathname + '?' + jobQuery, {replace: true, state: {focusPersonTab: 'job'}});
      return;
    }
    if ([403,404].includes(view.status || 0) || (view.data && !data)) {
      navigate(person.path + '?' + person.directoryParams(params, assignment), { replace: true });
      return;
    }
    if (!access.data || hasHistory) return;
    const previous=route.state?.enteredFrom;
    if (previous==='pay' && !payRight.data && !payRight.error || previous==='profile' && !profile.data && !profile.error) return;
    const fallback=previous==='pay' && hasPay ? 'pay' : previous==='profile' && profile.data ? 'profile' : 'job';
    const target=fallback==='profile' ? path+'?'+personQuery : route.pathname+'?'+(fallback==='pay'?payQuery:jobQuery);
    navigate(target,{replace:true,state:{focusPersonTab:fallback}});
  }, [log, checkArrangement, arrangement, history.data, history.error, access.data, hasHistory, data, view.status, view.data, hasPay, payRight.data, payRight.error, profile.data, profile.error, route.key]);
  useEffect(() => {
    if (!tabs && visible && route.state?.focusPersonTab===tab) {
      const heading=document.querySelector<HTMLElement>('.object-page h1');
      if(heading){heading.tabIndex=-1;heading.focus()}
    }
  },[tabs,visible,tab,route.key,route.state]);
  const waitingForTabs = showRelatedTabs && data?.primaryJob && !profile.data && !profile.error;
  // A concurrent date adjustment may remove the node that opened a draft.
  // Keep its authorized conflict comparison visible until the user closes it.
  const explicitUnavailable = tab === 'job' && pageMode === 'browse' && !!data && !!day && !source && !dates.includes(day);
  return (
    <Box className="standard-page object-page">
      <RecordControl
        identity={
          <>
            <RecordBackButton
              component={Link}
              to={back}
              state={{ restoreChildLink: true }}
              label={
                returnAction
                  ? '返回办理明细'
                  : historyOrigin
                    ? '返回办理历史'
                    : listed
                      ? '返回人员'
                      : '返回本人'
              }
            />
            <span id="assignment-record-identity" tabIndex={-1}>
              {data?.name ?? arrangement?.name} {data?.number ?? arrangement?.number}
            </span>
          </>
        }
        navigation={
          visible &&
          nav && (
            <RecordPager
              previous={!!nav.previous}
              next={!!nav.next}
              counter={{ position: nav.position, count: navigation.data!.total }}
              onChange={move}
            />
          )
        }
        actions={
          <Stack direction="row" flexWrap="wrap" gap={1}>
            <span ref={setActionSlot} hidden={explicitUnavailable} />
            {browsing && !explicitUnavailable && (data?.canAddSecondary || data?.canAddParallel) && (
              <Button id="assignment-additional" onClick={rememberDetailOpener} component={Link} to={path + '/assignments/' + assignment + '/additional?' + secondary}>
                新增兼岗
              </Button>
            )}
            {browsing && data && !explicitUnavailable && !!history.data?.actions.length && (
              <Button id="assignment-history" onClick={rememberDetailOpener} state={{detailParent:'assignment-history'}} component={Link} to={path + '/employment?' + legacy}>
                本人办理历史
              </Button>
            )}
          </Stack>
        }
      />
      <div ref={setHistorySlot} style={{ display: 'contents' }} />
      <Box className="page-scroll" data-page-scroll role="region" aria-label="任职详情"
        data-page-scroll-ready={!returningFromCosts || !!view.error || (!!view.data && !data) || explicitUnavailable ||
          (settlementReady === route.key && (!!history.data || !!history.error))} tabIndex={0}>
        {view.error && !arrangement && (!checkArrangement || history.data || history.error) && (
          <Alert severity="error" action={<Stack direction="row" gap={1}>
            {returnFromHistory}
            {payrollSourceBack}
            <Button onClick={history.error && checkArrangement ? history.refresh : view.refresh}>重试</Button>
          </Stack>}>
            {(checkArrangement && history.error) || view.error}
          </Alert>
        )}
        {view.data && !data && <Alert severity="error" action={returnFromHistory}>所选任职不可用</Alert>}
        {explicitUnavailable && <Alert severity="info">所选生效节点不可用</Alert>}
        <div hidden={!visible || explicitUnavailable}>
          <ObjectDetailSheet
            identity={
              data ? (
                <ObjectDetailIdentity
                  icon={<PersonIcon />}
                  title={data.name}
                  summary={[
                    data.number,
                    `${data.recordNumber} 号${data.primaryJob ? '主岗' : '兼岗'}`,
                    data.employerName,
                    data.relationship === 'Employee' ? '员工关系' : data.relationship,
                    data.from + ' 起',
                    data.futureTerm ? '尚未生效' : '',
                    data.relationshipPrimary && !data.primaryJob ? '本工作关系主任职' : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                />
              ) : arrangement && limitedTerm && (
                <ObjectDetailIdentity icon={<PersonIcon />} title={arrangement.name}
                  summary={[arrangement.number, limitedTerm.recordNumber + ' 号' + (limitedTerm.recordNumber === 0 ? '主岗' : '兼岗')].join(' · ')} />
              )
            }
            tabs={
              (tabs || waitingForTabs) && (
                <Box sx={{ visibility: waitingForTabs ? 'hidden' : 'visible' }}>
                  <PersonTabs
                    selected={tab}
                    targets={{
                      profile: profile.data ? path + '?' + personQuery : undefined,
                      job: location.pathname + '?' + jobQuery,
                      pay: hasPay ? location.pathname + '?' + payQuery : undefined,
                      history: hasHistory ? route.pathname + '?' + logQuery : undefined,
                    }}
                  />
                </Box>
              )
            }
            timeline={
              pay ? <div ref={setPayTimelineSlot} /> : browsing &&
              dates.length > 0 && (
                <EffectiveDates
                  dates={dates}
                  selected={selectedDay}
                  onSelect={(value) => {
                    setParams((previous) => {
                      const next = new URLSearchParams(previous);
                      next.set('assignmentDay', value);
                      for (const key of ['action', 'sourceVersion', 'adoptedRef', 'sourceEntry'])
                        next.delete(key);
                      return next;
                    });
                  }}
                />
              )
            }
          >
            {browsing && data && !!otherTerms?.length && (
              <Stack direction="row" alignItems="center" flexWrap="wrap">
                <Typography>其他任职</Typography>
                {otherTerms.map((term) => {
                  const next = person.directoryParams(params);
                  if (listed) next.set('from', 'directory');
                  return (
                    <Button
                      component={Link}
                      key={term.assignment}
                      to={path + '/assignments/' + term.assignment + '?' + next}
                    >
                      {term.recordNumber} 号{term.recordNumber === 0 ? '主岗' : '兼岗'} · {term.employerName}{' '}
                      · {term.from} 起{term.until ? '，' + term.until + ' 起不在任' : ''}
                    </Button>
                  );
                })}
              </Stack>
            )}
            <Box
              hidden={tab !== 'job'}
              role={tabs ? 'tabpanel' : undefined}
              id="person-job-panel"
              aria-labelledby={tabs ? 'person-job-tab' : undefined}
            >
              {tab === 'job' && <ObjectForm>
                {arrangement && <ObjectDetailSection title="任职安排">
                  <ObjectDetailField label="部门">{arrangement.department}</ObjectDetailField>
                  <ObjectDetailField label="职务">{arrangement.job}</ObjectDetailField>
                  {serviceOwner && <Button id="assignment-hr-service" onClick={rememberDetailOpener} component={Link}
                    to={path + '/relationships/' + serviceOwner.employmentId + '/service?assignmentId=' + assignment + '&businessAt=' + arrangement.day}
                    state={{returnSearch:route.search,detailParent:'assignment-hr-service'}}>任期 HR 服务归属</Button>}
                </ObjectDetailSection>}
                {showJobDetail && <JobInformation
                  enabled={!!data}
                  current={{ ...view, data }}
                  assignment={assignment}
                  day={day || data?.businessAt || ''}
                  session={session}
                  actionSlot={data ? actionSlot : null}
                  historySlot={data ? historySlot : null}
                  onModeChange={setPageMode}
                  onSave={view.refresh}
                />}
                {showPayrollShortcut && payrollEntry.data?.read && (
                  <ObjectDetailSection title="工资试算">
                    <Link id={payrollOpener} onClick={rememberDetailOpener}
                      to={payrollPath + '?' + new URLSearchParams({ assignment })}
                      state={{ payrollAssignment: assignment }}>
                      查看本期工资试算
                    </Link>
                  </ObjectDetailSection>
                )}
                {browsing && data && <AssignmentSettlementTasks assignmentId={assignment} day={data.businessAt} onReady={setSettlementReady} />}
              </ObjectForm>}
            </Box>
            {hasPay && <ObjectTabPanel prefix="person" value="pay" selected={tab}>{pay && <BasePayPanel assignment={assignment} session={session} host={actionSlot} timelineHost={payTimelineSlot} onDenied={payRight.refresh}/>}</ObjectTabPanel>}
            {pay && payRight.error && <Alert severity="error" action={<Stack direction="row" gap={1}>
              {payrollSourceBack}<Button onClick={payRight.refresh}>重试</Button>
            </Stack>}>{payRight.error}</Alert>}
            {pay && payRight.data && !hasPay && <Alert severity="info" action={payrollSourceBack}>所选任职的薪酬不可用</Alert>}
            {tabs && (
              <ObjectTabPanel prefix="person" value="profile" selected={tab}>
                {null}
              </ObjectTabPanel>
            )}
            {access.error && <Alert severity="error" action={<Button onClick={access.refresh}>重试</Button>}>{access.error}</Alert>}
            {tabs && hasHistory && (
              <ObjectTabPanel prefix="person" value="history" selected={tab}>
                {log && <PersonChangeLog key={route.key} id={id} assignment={assignment} session={session} params={params} positions={logPositions(session)} returning={!!route.state?.logVisit} recheckProfile={access.refresh}/>}
              </ObjectTabPanel>
            )}
          </ObjectDetailSheet>
        </div>
      </Box>
    </Box>
  );
}
