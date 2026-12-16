import { useReportSessionBoundary } from '../features/reports/reportSession';
import { HRServiceReport, SavedHRReport } from '../features/reports/HRServiceReport';
import { reportEntry, reportPath, reportTitle } from '../features/reports/hrServiceApi';
import { HRManagementRecovery } from '../features/organization/HRManagementRecovery';
import { HRManagementList, HRManagementRecord } from '../features/organization/HRManagementCatalog';
import { hrCatalogContext, hrCatalogItems } from '../features/organization/hrManagementApi';
import { RaiseCreate, RaiseSheet, raisePath } from '../features/compensation/RaiseCycles';
import { BonusList, BonusSheet, bonusTitle, bonusPath } from '../features/compensation/BonusCycles';
import { SharedMappings, mappingItem } from '../features/payroll/SharedMappings';
import { Definitions } from '../features/payroll/Definitions';
import { GroupSetup, setupItems } from '../features/payroll/GroupSetup';
import { RegularWorkspaces } from '../features/payroll/regularReads';
import { regularRoutes, useRegularNavigation } from '../features/payroll/RegularNavigation';
import { WageOperations } from "../features/payroll/Settlements";
import { settlementPath } from "../features/payroll/SettlementForm";
import { Benefits, benefitsPath } from '../features/benefits/Benefits';
import { PersonalCosts, personalCostsPath } from '../features/benefits/PersonalCosts';
import { SourceRoute } from '../shared/dated/SourceRoute';
import { CatalogList, CatalogDetail, catalogPath, catalogTitle } from '../features/object-catalog/Catalog';
import { TrialComparison, comparisonPath } from '../features/payroll/TrialComparison';
import { CalculationRules, ruleMenu } from '../features/payroll/CalculationRules';
import { OnceInputs, inputAccess, inputMenu } from '../features/payroll/OnceInputs';
import { Workbench, payrollAccess, payrollPath, payrollTitle } from '../features/payroll/Workbench';
import { RateList } from '../features/compensation/RateList';
import { RateDetailPage } from '../features/compensation/RateDetail';
import {PlanRecommendations, recommendationItem} from '../features/compensation/PlanRecommendations';
import { PlanList } from '../features/compensation/PlanList';
import { PlanDetailPage } from '../features/compensation/PlanDetail';
import { planTitle, planPath } from '../features/compensation/plans';
import { CompensationRecovery } from '../features/compensation/Recovery';
import { menuAccess as compensationAccess, ratePath, rateTitle } from '../features/compensation/rates';
import {useLegacyOfferQuery, offerPath} from '../features/recruiting/OfferQuery';
import {OfferList, OfferDetail, offerAccess} from '../features/recruiting/Offers';
import { AssignmentPolicyPage, PurposePage, policyPath } from '../features/readiness/RulesPages';
import { SecondaryAssignmentPage } from '../features/hire/SecondaryAssignmentPage';
import { AssignmentPage } from '../features/hire/AssignmentPage';
import {EmploymentRegister,registerPath} from '../features/hire/EmploymentRegister';
import {HRServicePage,RelationshipContractPage} from '../features/hire/HRServicePages';
import {RegisterActionPage} from '../features/hire/RegisterActionPage';
import { HirePage } from "../features/hire/HirePage";
import { AddressTypes } from '../features/personnel/AddressTypes';
import { PersonList } from '../features/personnel/List';
import { PersonDetail } from "../features/personnel/Detail";
import { JobLogOriginalRoute } from '../features/personnel/JobLogOriginalRoute';
import { PersonRecovery } from "../features/personnel/Submission";
import * as person from "../features/personnel/api";
import { StaffingList } from '../features/staffing/List';
import { PositionReplenishment } from '../features/staffing/Replenishment';
import { StaffingDetail } from '../features/staffing/Detail';
import { HierarchyPage, hierarchyPath } from '../features/staffing/Hierarchy';
import { StaffingRecovery } from '../features/staffing/useSubmission';
import { kinds as staffingKinds, paths as staffingPaths } from '../features/staffing/api';
import { LegalEntityList, NewLegalEntity, LegalEntityDetail, LegalEntityRecovery, LEGAL_ENTITY_PATH } from '../features/organization/LegalEntities';
import { LocationList, NewLocation, LocationDetail, LocationRecovery, LOCATION_PATH } from '../features/organization/Locations';
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Alert,
  Button,
  Paper,
  Stack,
  TextField,
  Typography,
  useMediaQuery,
} from "@mui/material";
import { Link, Navigate, Route, Routes, useNavigate, useLocation } from "react-router-dom";
import { AppShell, AppNavigation, type NavigationApp } from "@chnhcm/ui";
import { api, ApiError, unwrap, sessionChanged, sessionChangeStarted, sessionGuard, isCurrentSessionResponse, type Models } from "@chnhcm/api-client";
import {
  BusinessUnitList,
  BusinessUnitDetail,
  NewBusinessUnit,
  Recovery,
  BU_PATH,
} from "../features/organization/BusinessUnits";

import { GeoAreaList, GeoAreaDetail, GeoAreaRecovery, GEOAREA_PATH } from '../features/organization/GeoAreas';
import { EnterpriseEntry, EnterpriseDetail, EnterpriseRecovery, ENTERPRISE_PATH } from '../features/organization/Enterprise';
import { CountryList, CountryDetail, CountryRecovery, COUNTRY_PATH } from '../features/organization/Countries';
import { DepartmentList, NewDepartment, DepartmentDetail, DepartmentRecovery, DEPARTMENT_PATH } from '../features/organization/Departments';

import { SessionRecoveryContext } from '../shared/sessionRecovery';

import { usePageScrollRestoration } from '../shared/navigation';

import {QuotaList} from '../features/staffing/QuotaList';
import {QuotaDepartment} from '../features/staffing/QuotaDepartment';
import {QuotaDetail} from '../features/staffing/QuotaDetail';
import {SecurityManagement} from '../features/access/SecurityManagement';
import {accessPath,areaNames,read as readAccess,pages as securityPages,type Area} from '../features/access/management';
import {QuotaRecovery} from '../features/staffing/QuotaRecovery';
import {quotaPath} from '../features/staffing/quotaApi';

const departmentApp: NavigationApp = { id: "departments", label: "部门", path: DEPARTMENT_PATH, sections: [] };
const baseSettingsApp: NavigationApp = { id: "settings", label: "设置", sections: [
  { label: "组织配置", items: [{ label: "业务单元", path: BU_PATH }, { label: "企业", path: ENTERPRISE_PATH }, { label: "法律实体", path: LEGAL_ENTITY_PATH }, { label: "地点", path: LOCATION_PATH }] },
  { label: "职务配置", items: [{ label: "职类", path: staffingPaths.jobfunction }, { label: "职务系列", path: staffingPaths.jobfamily }, { label: "职务", path: staffingPaths.job }, { label: "职级", path: staffingPaths.grade }, { label: "职级阶梯", path: staffingPaths.gradeladder }, { label: "岗位", path: staffingPaths.position }, { label: "部门编制分配", path: quotaPath }, {label:"任职与占编规则",path:policyPath}] },
  { label: "基础资料", items: [{ label: "国家/地区", path: COUNTRY_PATH }, { label: "行政区划", path: GEOAREA_PATH }] },
] };


export function App() {
  useReportSessionBoundary();
  usePageScrollRestoration();
  const navigate = useNavigate();
  const location = useLocation();
  const departmentPage = location.pathname === DEPARTMENT_PATH || location.pathname.startsWith(`${DEPARTMENT_PATH}/`);
  const onRegister=location.pathname===registerPath || location.pathname.startsWith(registerPath+"/");
  const onOffer=location.pathname===offerPath||location.pathname.startsWith(offerPath+"/");
  const onBenefits = location.pathname === benefitsPath;
  const personPage =onBenefits || onOffer ||onRegister ||  location.pathname === person.path || location.pathname.startsWith(person.path + "/");
  const desktop = useMediaQuery("(min-width:900px)");
  const [session, setSession] = useState<Models["Principal"] | null>(null);
  const restoringOffer = useLegacyOfferQuery(session);
  const personAccess = person.useRead(session ? session.instanceId + session.subjectId : undefined, person.entry);
  const benefitAccess = person.useRead(session ? session.instanceId + session.subjectId : undefined, async () => unwrap(await api.GET('/api/v1/benefits/access')), 'fresh');
  const registerAccess=person.useRead(session ? session.instanceId+session.subjectId : undefined,async()=>unwrap(await api.GET('/api/v1/employment-actions/context')));
  const recruiting=person.useRead(session?session.instanceId+session.subjectId:undefined,()=>offerAccess());
  const securityPage = location.pathname.startsWith(accessPath + '/');
  const securitySection = securityPage ? location.pathname : location.pathname.startsWith('/settings') ? 'settings' : 'applications';
  const security = person.useRead(session ? session.instanceId + session.subjectId + securitySection : undefined, () => readAccess('context'), 'fresh');
  const secureItems = securityPages(security.data?.rights).map(area => ({label:areaNames[area], path:accessPath+'/'+area}));
  const payroll = person.useRead(session ? session.instanceId+session.subjectId : undefined,payrollAccess);
  const inputRights = person.useRead(session ? session.instanceId+session.subjectId : undefined, inputAccess);
  const regular = useRegularNavigation(session ?? null, location.pathname, location.key);
  const payrollItems = [
    ...regular.entries('工资核算'),
    ...(payroll.data?.read ? [{ label: payrollTitle, path: payrollPath }] : []),
    ...(inputRights.data?.read || inputRights.data?.submit ? [inputMenu] : []),
  ];
  const payrollSetup = [...regular.entries('工资配置'), ...(payroll.data?.ruleRead ? [ruleMenu] : []), ...((payroll.data?.group || payroll.data?.configure) ? [setupItems[0]] : []), ...(payroll.data?.calendar ? [setupItems[1]] : []), ...(payroll.data?.assign ? [setupItems[2]] : []), ...(payroll.data?.configure ? [mappingItem] : [])];
  const payrollApp:NavigationApp={id:"payroll",label:"工资",sections:[...(payrollItems.length?[{label:"工资核算",items:payrollItems}]:[]),...(payrollSetup.length?[{label:"工资配置",items:payrollSetup}]:[]),...regular.sections]};
  const compensation = person.useRead(session ? session.instanceId + session.subjectId : undefined, compensationAccess);
  const compensationItems = [...(compensation.data?.plans ? [{label:planTitle, path:planPath}] : []),
    ...(compensation.data?.gradeRates ? [{label:rateTitle, path:ratePath}] : []), ...(compensation.data?.recommendations ? [recommendationItem] : [])];
  const compensationSection = compensationItems.length ? [{label:'薪酬配置', items:compensationItems}] : [];
  const compensationPage = location.pathname.startsWith('/settings/compensation/');
  const canRegister=!!registerAccess.data?.canList;
  const canArchive=!!(personAccess.data?.canRead||personAccess.data?.canRegister);
  const sections:NavigationApp['sections']=[];
  if(canArchive)sections.push({label:'人员',direct:true,items:[{label:'人员',path:person.path}]});
  if (benefitAccess.data?.enrollmentRead) sections.push({label:'福利参与',direct:true,items:[{label:'福利参与',path:benefitsPath}]});
  if(canRegister)sections.push({label:'人事事务',items:[{label:'办理记录',path:registerPath}]});
  if(recruiting.data?.canRead)sections.push({label:'招聘',items:[{label:'招聘录用',path:offerPath}]});
  const personnelApp:NavigationApp={id:'personnel',label:'人员',path:sections.length?undefined:person.path,sections};
  const onAddressTypes = location.pathname === person.addressTypePath || location.pathname.startsWith(person.addressTypePath + '/');
  const reportPage = location.pathname === reportPath || location.pathname.startsWith(reportPath + '/');
  const reports = person.useRead(session ? session.instanceId+session.subjectId+securitySection : undefined,()=>reportEntry(),'fresh');
  const reportApp: NavigationApp = {id:'reports',label:'报表',sections:[{label:reportTitle,direct:true,items:[{label:reportTitle,path:reportPath}]}]};
  const hrCatalog = person.useRead(session ? session.instanceId+session.subjectId+securitySection : undefined,hrCatalogContext,'fresh');
  const activeHRCatalog = hrCatalogItems.find(item=>location.pathname===item.path||location.pathname.startsWith(item.path+'/'));
  const settingsSections = baseSettingsApp.sections.map(section => section.label === '组织配置' && hrCatalog.data?.canRead
    ? {...section, items: [...section.items, ...hrCatalogItems.map(({label,path})=>({label,path}))]} : section);
  if (personAccess.data?.canReadAddressTypes) {
    settingsSections.push({label: '人员配置', items: [{label: '地址类型', path: person.addressTypePath}]});
  }
  settingsSections.push(...compensationSection);
  if (secureItems.length) settingsSections.push({label:'安全管理', items:secureItems});
  const catalogPage = location.pathname === catalogPath || location.pathname.startsWith(catalogPath + "/");
  // A user can operate the directory or start an input immediately after menu selection.
  // Commit its route before a control from the previous page can consume that input.
  const openMenu = (path: string) => navigate(path, { flushSync: path === catalogPath || catalogPage || path === inputMenu.path });
  if (security.data?.canReadObjectCatalog) settingsSections.push({label:catalogTitle, direct:true, items:[{label:catalogTitle,path:catalogPath}]});
  const settingsApp: NavigationApp = {...baseSettingsApp, sections: settingsSections};
  const payrollConfig=[...setupItems,mappingItem,ruleMenu].some(v=>v.path===location.pathname) || location.pathname==='/payroll/config/groups/definitions';
  const payrollPage = !!regular.active || location.pathname===comparisonPath || location.pathname===inputMenu.path || location.pathname===payrollPath || location.pathname===settlementPath || payrollConfig;
  const bonusPage = location.pathname === bonusPath || location.pathname.startsWith(bonusPath + '/');
  const bonusApp: NavigationApp = {id:'compensation',label:'薪酬管理',sections:[{label:bonusTitle,direct:true,items:[{label:bonusTitle,path:bonusPath}]}]};
  const activeApp = reportPage ? reportApp : bonusPage ? bonusApp : payrollPage ? payrollApp : personPage ? personnelApp : departmentPage ? departmentApp : settingsApp;
  const activeSection = reportPage ? reportTitle : bonusPage ? bonusTitle : catalogPage ? catalogTitle : regular.active ? regular.active.area : payrollConfig ? "工资配置" : payrollPage ? "工资核算" : securityPage ? '安全管理' : compensationPage ? '薪酬配置' : onAddressTypes ? '人员配置' : onOffer ? '招聘' : onRegister ? '人事事务' : onBenefits ? '福利参与' : personPage ? '人员' : location.pathname.startsWith("/settings/staffing/") ? "职务配置" : departmentPage ? undefined : (location.pathname.startsWith(GEOAREA_PATH) || location.pathname.startsWith(COUNTRY_PATH)) ? "基础资料" : "组织配置";
  const apps = sections.length ? [departmentApp, personnelApp, settingsApp] : [departmentApp, settingsApp];
  if(reports.data&&[reports.data.daily,reports.data.bydate].some(rights=>Object.values(rights).some(Boolean)))apps.splice(apps.length-1,0,reportApp);
  if(compensation.data?.bonus || compensation.data?.raise) apps.splice(apps.length-1,0,bonusApp);
  if(payrollApp.sections.length)apps.splice(apps.length-1,0,payrollApp);
  useEffect(() => {
    if (!session) document.title = "登录 · CHNHCM";
    else if (!reportPage && !hrCatalogItems.some(item => location.pathname === item.path || location.pathname.startsWith(item.path + '/')) && !catalogPage && !bonusPage && !payrollPage && !securityPage && !onAddressTypes && !personPage && !compensationPage && !location.pathname.startsWith("/settings/staffing/") && !location.pathname.startsWith(LEGAL_ENTITY_PATH) && !location.pathname.startsWith(LOCATION_PATH) && !location.pathname.startsWith(BU_PATH) && !location.pathname.startsWith(DEPARTMENT_PATH) && !location.pathname.startsWith(COUNTRY_PATH) && !location.pathname.startsWith(GEOAREA_PATH) && !location.pathname.startsWith(ENTERPRISE_PATH) && location.pathname !== "/") document.title = "页面不存在 · CHNHCM";
  }, [session, location.pathname]);
  const sessionRef = useRef(session); sessionRef.current = session;
  const [loading, setLoading] = useState(true);
  const [login, setLogin] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [sessionError, setSessionError] = useState("");
  const refreshEpoch = useRef(0);
  const exiting = useRef<(() => boolean) | undefined>(undefined);
  const refresh = useCallback(async () => {
    const same = sessionGuard(), own = ++refreshEpoch.current;
    const current = () => own === refreshEpoch.current && same();
    setLoading(true);
    try {
      const result = await api.GET("/api/v1/session");
      if (current()) {
        const principal = unwrap(result);
        const previous = sessionRef.current;
        if (previous && (previous.instanceId !== principal.instanceId || previous.subjectId !== principal.subjectId)) sessionChanged();
        setSession(principal);
        setSessionError("");
        setLoading(false);
      }
    } catch {
      if (current()) setSessionError("暂时无法确认登录状态，请重试。");
    } finally {
      if (current()) setLoading(false);
    }
  }, []);
  useEffect(() => {
    void refresh();
    const lost = () => {
      // A protected read may observe logout before DELETE returns. Its 401
      // invalidates the pending response, so complete this tab's notification
      // now. Ordinary expirations must not start a loop between tabs.
      sessionChanged(exiting.current?.() === true);
      setSession(null);
      setSessionError("");
      setLoading(false);
    };
    const changedElsewhere = () => {
      setSession(null);
      setError('');
      void refresh();
    };
    window.addEventListener("chnhcm-auth-lost", lost);
    const validationFailed = () => { void refresh(); };
    window.addEventListener("chnhcm-request-validation-failed", validationFailed);
    window.addEventListener('chnhcm-session-changed-elsewhere', changedElsewhere);
    return () => {
      window.removeEventListener("chnhcm-auth-lost", lost);
      window.removeEventListener("chnhcm-request-validation-failed", validationFailed);
      window.removeEventListener('chnhcm-session-changed-elsewhere', changedElsewhere);
    };
  }, [refresh]);
  const enter = async (event: React.FormEvent) => {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      const principal = unwrap(
        await api.POST("/api/v1/session/login", {
          body: { login, password },
        }),
      );
      sessionChanged(true);
      setSession(principal);
      setPassword("");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "登录失败");
    } finally {
      setLoading(false);
    }
  };
  const performExit = async () => {
    if (!session) return;
    // Stop current async consumers when the authorized logout starts, even if
    // its response is delayed. The existing draft-exit gate runs before this.
    // The same invalidation boundary applies to other tabs sharing the cookie.
    sessionChangeStarted();
    const current = sessionGuard();
    exiting.current = current;
    setError("");
    try {
      const result = await api.DELETE("/api/v1/session", {
        params: { header: { "X-CSRF-Token": session.csrf } },
      });
      if (!isCurrentSessionResponse(result.response)) return;
      if (result.response.ok || result.response.status === 401) {
        sessionChanged(true);
        setSession(null);
      } else setError("退出未完成，请重试");
    } catch {
      if (current()) setError("退出结果尚未确认，请重试");
    } finally {
      if (exiting.current === current) exiting.current = undefined;
    }
  };
  const exit = () => {
    if (
      window.dispatchEvent(
        new CustomEvent("chnhcm-before-logout", {
          cancelable: true,
          detail: { proceed: () => void performExit() },
        }),
      )
    )
      void performExit();
  };
  const invalidHierarchyLink = new URLSearchParams(location.search).has('purpose');
  const missingPage = (
    <Stack spacing={2}>
      <Typography component="h1">页面不存在</Typography>
      <Button component={Link} to={BU_PATH}>返回业务单元</Button>
    </Stack>
  );
  return (
    <SessionRecoveryContext.Provider value={Boolean(session && (loading || sessionError))}>
    <AppShell
      navigation={session ? <AppNavigation sectionsPending={activeApp.id === settingsApp.id && security.key === undefined} onOpen={() => { personAccess.refresh(); benefitAccess.refresh(); security.refresh(); payroll.refresh(); inputRights.refresh(); regular.refresh(); }} apps={apps} activeApp={activeApp} activeSection={activeSection} activePath={reportPage?reportPath:activeHRCatalog?activeHRCatalog.path:bonusPage?bonusPath:catalogPage?catalogPath:payrollPage?(regular.active?.path ?? location.pathname):securityPage?accessPath+'/'+location.pathname.split('/')[3]:onAddressTypes?person.addressTypePath:compensationPage?(location.pathname===recommendationItem.path?recommendationItem.path:location.pathname.startsWith(planPath)?planPath:ratePath):onOffer?offerPath:onRegister?registerPath:onBenefits?benefitsPath:personPage?person.path:location.pathname===policyPath?policyPath:location.pathname.startsWith(quotaPath)?quotaPath:location.pathname===hierarchyPath||location.pathname.startsWith(staffingPaths.position)?staffingPaths.position:location.pathname.startsWith(staffingPaths.gradeladder)?staffingPaths.gradeladder:location.pathname.startsWith(staffingPaths.grade)?staffingPaths.grade:location.pathname.startsWith(staffingPaths.jobfunction)?staffingPaths.jobfunction:location.pathname.startsWith(staffingPaths.jobfamily)?staffingPaths.jobfamily:location.pathname.startsWith(staffingPaths.job)?staffingPaths.job:location.pathname.startsWith(LEGAL_ENTITY_PATH)?LEGAL_ENTITY_PATH:location.pathname.startsWith(ENTERPRISE_PATH)?ENTERPRISE_PATH:location.pathname.startsWith(LOCATION_PATH)?LOCATION_PATH:location.pathname.startsWith(GEOAREA_PATH)?GEOAREA_PATH:location.pathname.startsWith(COUNTRY_PATH) ? COUNTRY_PATH : departmentPage ? DEPARTMENT_PATH : BU_PATH} desktop={desktop} go={openMenu} /> : undefined}
      account={session && <><Typography className="app-account-name">{session.login}</Typography><Button color="inherit" onClick={() => void exit()}>退出</Button></>}
      notices={session && <>{regular.notices}<HRManagementRecovery key={session.instanceId+session.subjectId} session={session}/>{loading && <Alert severity="info">正在恢复登录状态…</Alert>}{sessionError && <Alert severity="error" action={<Button disabled={loading} onClick={() => void refresh()}>重试</Button>}>{sessionError}</Alert>}{error && <Alert severity="error">{error}</Alert>}<CompensationRecovery key={"award"+session.instanceId+session.subjectId} session={session} kind="award"/><CompensationRecovery key={"rate"+session.instanceId+session.subjectId} session={session} kind="rate"/><CompensationRecovery key={"plan"+session.instanceId+session.subjectId} session={session} kind="plan"/><QuotaRecovery key={session.instanceId+session.subjectId} session={session}/><StaffingRecovery session={session}/><Recovery key={`recovery:${session.instanceId}:${session.subjectId}`} session={session} /><GeoAreaRecovery key={`geoarea-recovery:${session.instanceId}:${session.subjectId}`} session={session} /><LegalEntityRecovery key={`legalentity-recovery:${session.instanceId}:${session.subjectId}`} session={session} /><EnterpriseRecovery key={`enterprise-recovery:${session.instanceId}:${session.subjectId}`} session={session} /><LocationRecovery key={`location-recovery:${session.instanceId}:${session.subjectId}`} session={session} /><CountryRecovery key={`country-recovery:${session.instanceId}:${session.subjectId}`} session={session} /><PersonRecovery key={`person-recovery:${session.instanceId}:${session.subjectId}`} session={session} /><DepartmentRecovery key={`department-recovery:${session.instanceId}:${session.subjectId}`} session={session} /></>}
    >
      {sessionError && !session ? (
        <Alert
          severity="error"
          action={<Button disabled={loading} onClick={() => void refresh()}>重试</Button>}
        >
          {sessionError}
        </Alert>
      ) : !session ? (
        <Paper
          variant="outlined"
          className="login-panel"
        >
          <Stack component="form" spacing={2} onSubmit={enter}>
            <Typography component="h1" variant="h5">
              登录
            </Typography>
            <TextField
              label="登录名"
              autoComplete="username"
              value={login}
              onChange={(e) => setLogin(e.target.value)}
              required
            />
            <TextField
              label="密码"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
            {error && <Alert severity="error">{error}</Alert>}
            <Button type="submit" variant="contained" disabled={loading}>
              {loading ? "正在验证…" : "登录"}
            </Button>
          </Stack>
        </Paper>
      ) : (
        <RegularWorkspaces.Provider value={regular.workspaces}>
          <Routes key={`routes:${session.instanceId}:${session.subjectId}`}>
            {(Object.keys(areaNames) as Area[]).map(area=><Route key={area} path={accessPath+'/'+area+'/:id?'} element={<SecurityManagement area={area} session={session}/>}/>)}
            <Route path={reportPath} element={<HRServiceReport session={session} key={session.instanceId+session.subjectId}/>}/>
            <Route path={reportPath+'/snapshots/:id'} element={<SavedHRReport session={session} key={session.instanceId+session.subjectId+location.pathname}/>}/>
            <Route path={reportPath+'/snapshots/:id/members/:assignmentId'} element={<SavedHRReport session={session} key={session.instanceId+session.subjectId+location.pathname}/>}/>
            <Route path={reportPath+'/exports/:id'} element={<SavedHRReport session={session} file key={session.instanceId+session.subjectId+location.pathname}/>}/>
            <Route path="/payroll/config/groups/definitions" element={<Definitions key={session.instanceId+session.subjectId} session={session}/>}/>
            <Route path={mappingItem.path} element={<SharedMappings key={session.instanceId+session.subjectId} session={session}/>}/>
            {setupItems.map(item=><Route key={item.path} path={item.path} element={<GroupSetup key={item.path+session.instanceId+session.subjectId} session={session}/>} />)}
            <Route path={settlementPath} element={<WageOperations key={session.instanceId+session.subjectId} session={session}/>}/>
            <Route path={benefitsPath} element={<Benefits key={session.instanceId+session.subjectId+(new URLSearchParams(location.search).has("view") ? location.key : "people")} session={session}/>}/>
            <Route path={personalCostsPath} element={<PersonalCosts key={session.instanceId+session.subjectId+location.key}/>}/>
            <Route path={catalogPath} element={<CatalogList session={session}/>}/>
            <Route path={catalogPath+'/:key'} element={<CatalogDetail session={session}/>}/>
            <Route path={raisePath+'/new'} element={<RaiseCreate key={session.instanceId+session.subjectId} session={session} allowed={!!compensation.data?.raiseManage}/>}/>
            <Route path={raisePath+'/:id'} element={<RaiseSheet key={session.instanceId+session.subjectId+location.pathname} session={session}/>}/>
            <Route path={bonusPath} element={<BonusList canRead={!!compensation.data?.bonus} canRaise={!!compensation.data?.raise} canCreateRaise={!!compensation.data?.raiseManage} key={session.instanceId+session.subjectId+'list'} session={session} canManage={!!compensation.data?.bonusManage}/>}/>
            <Route path={bonusPath+'/new'} element={<BonusList key={session.instanceId+session.subjectId+'new'} creating session={session} canManage={!!compensation.data?.bonusManage}/>}/>
            <Route path={bonusPath+'/:id'} element={<BonusSheet key={session.instanceId+session.subjectId+location.pathname} session={session}/>}/>
            {/* Comparison and its original lines share a path. Each visit restores its own opener. */}
            <Route path={comparisonPath} element={<TrialComparison key={session.instanceId+session.subjectId+location.key} />} />
            <Route path={ruleMenu.path} element={<CalculationRules key={session.instanceId+session.subjectId} session={session} navigateQuery={url => void navigate(url, { flushSync: true })} />} />
            <Route path={inputMenu.path} element={<OnceInputs key={session.instanceId+session.subjectId} session={session} navigateQuery={(search, options) => void navigate({ pathname: inputMenu.path, search }, { ...options, flushSync: true })} />} />
            {regularRoutes(session, regular.workspaces.tax)}
            <Route path={payrollPath} element={<Workbench key={session.instanceId+session.subjectId} session={session} />} />
            <Route path={recommendationItem.path} element={<PlanRecommendations session={session}/>}/>
            <Route path={planPath} element={<PlanList session={session}/>}/>
            <Route path={planPath + '/new'} element={<SourceRoute allow={[]}><PlanDetailPage key="new-plan" creating session={session}/></SourceRoute>}/>
            <Route path={planPath + '/:id'} element={<SourceRoute allow={['sourceVersion']}><PlanDetailPage key={location.pathname} session={session}/></SourceRoute>}/>
            <Route path={ratePath} element={<RateList session={session}/>}/>
            <Route path={ratePath + '/new'} element={<SourceRoute allow={[]}><RateDetailPage key="new-rate" creating session={session}/></SourceRoute>}/>
            <Route path={ratePath + '/:id'} element={<SourceRoute allow={['sourceVersion']}><RateDetailPage key={location.pathname} session={session}/></SourceRoute>}/>
            <Route path={offerPath} element={restoringOffer ?? <OfferList session={session}/>}/>
            <Route path={offerPath+'/new'} element={restoringOffer ?? <SourceRoute allow={[]}><OfferDetail key={location.pathname+location.search} creating session={session}/></SourceRoute>}/>
            <Route path={offerPath+'/:id'} element={restoringOffer ?? <SourceRoute allow={['sourceVersion']}><OfferDetail key={location.pathname} session={session}/></SourceRoute>}/>
            <Route path={registerPath} element={<EmploymentRegister session={session}/>}/>
            <Route path={registerPath+'/:actionId'} element={<SourceRoute allow={['sourceVersion','adoptedRef']}><RegisterActionPage key={location.pathname} session={session}/></SourceRoute>}/>
            <Route path={registerPath+'/:actionId/cancel'} element={<SourceRoute allow={['sourceVersion','adoptedRef']}><RegisterActionPage key={location.pathname} session={session} cancel/></SourceRoute>}/>
            <Route path={person.path+"/:id/assignments/:assignment/additional"} element={<SecondaryAssignmentPage key={location.pathname} session={session}/>}/>
            <Route path={person.path+"/:id/assignments/:assignment"} element={<SourceRoute allow={["sourceVersion","adoptedRef","award","awardRevision","allowanceId","allowanceRevision"]}><JobLogOriginalRoute session={session}><AssignmentPage session={session}/></JobLogOriginalRoute></SourceRoute>}/>
            <Route path={person.path} element={<PersonList session={session} />}/>
            <Route path={person.path+"/new"} element={<PersonDetail session={session} creating />}/>
            <Route path={person.path+"/:id/employment"} element={<HirePage session={session}/>}/>
            <Route path={person.path+"/:id/relationships/:employment/contracts"} element={<RelationshipContractPage session={session}/>}/>
            <Route path={person.path+"/:id/relationships/:employment/service"} element={<HRServicePage session={session}/>}/>
            <Route path={person.path+"/:id"} element={<SourceRoute allow={["source"]}><JobLogOriginalRoute session={session}><PersonDetail session={session}/></JobLogOriginalRoute></SourceRoute>}/>
            <Route path={staffingPaths.position+'/:id/replenishment'} element={<SourceRoute allow={[]}><PositionReplenishment session={session}/></SourceRoute>}/><Route path={quotaPath} element={<QuotaList/>}/><Route path={quotaPath+'/departments/:id'} element={<SourceRoute allow={['sourceVersion']}><QuotaDepartment session={session} navigateDateSearch={search => void navigate({ pathname: location.pathname, search }, { flushSync: true })}/></SourceRoute>}/><Route path={staffingPaths.position+'/:id/quota'} element={<SourceRoute allow={['sourceVersion']}><QuotaDetail session={session}/></SourceRoute>}/>
            <Route path={hierarchyPath} element={invalidHierarchyLink ? missingPage : <SourceRoute allow={['sourceVersion']}><HierarchyPage session={session}/></SourceRoute>}/>
            {staffingKinds.map(kind=><Route key={kind} path={staffingPaths[kind]} element={<StaffingList key={kind} kind={kind} session={session}/>}/>)}
            {staffingKinds.map(kind=><Route key={`${kind}-new`} path={`${staffingPaths[kind]}/new`} element={<StaffingDetail key={`${kind}-new`} kind={kind} session={session} creating/>}/>)}
            {staffingKinds.map(kind=><Route key={`${kind}-detail`} path={`${staffingPaths[kind]}/:id`} element={kind === "position" && invalidHierarchyLink ? missingPage : <SourceRoute allow={kind === "position" ? ["sourceVersion","structureVersion"] : ["sourceVersion"]}><StaffingDetail key={kind} kind={kind} session={session}/></SourceRoute>}/>)}
            <Route path="/" element={<Navigate to={BU_PATH} replace />} />
            <Route path={person.addressTypePath + "/:typeId?"} element={<AddressTypes key={session.instanceId+session.subjectId} session={session}/>} />
            {hrCatalogItems.map(menu=><Route key={menu.kind} path={menu.path} element={<HRManagementList key={menu.kind} menu={menu} session={session}/>}/>)}
            {hrCatalogItems.map(menu=><Route key={menu.kind+'-record'} path={menu.path+'/:id'} element={<SourceRoute allow={['sourceVersion']}><HRManagementRecord key={location.pathname+location.search} menu={menu} session={session}/></SourceRoute>}/>)}
            <Route path={BU_PATH} element={<BusinessUnitList />} />
            <Route path={GEOAREA_PATH} element={<GeoAreaList />} /><Route path={`${GEOAREA_PATH}/:id`} element={<GeoAreaDetail session={session} />} /><Route path={ENTERPRISE_PATH} element={<EnterpriseEntry />} /><Route path={`${ENTERPRISE_PATH}/:id`} element={<EnterpriseDetail session={session} />} /><Route path={COUNTRY_PATH} element={<CountryList />} />
            <Route path={`${COUNTRY_PATH}/:id`} element={<CountryDetail session={session} />} />
            <Route path={policyPath} element={<SourceRoute allow={['ruleVersion']}><AssignmentPolicyPage session={session}/></SourceRoute>}/><Route path={`${LEGAL_ENTITY_PATH}/:id/purposes`} element={<SourceRoute allow={['ruleVersion']}><PurposePage session={session}/></SourceRoute>}/><Route path={LEGAL_ENTITY_PATH} element={<LegalEntityList/>}/><Route path={`${LEGAL_ENTITY_PATH}/new`} element={<NewLegalEntity session={session}/>}/><Route path={`${LEGAL_ENTITY_PATH}/:id`} element={<LegalEntityDetail session={session}/>}/><Route path={LOCATION_PATH} element={<LocationList/>}/><Route path={`${LOCATION_PATH}/new`} element={<NewLocation session={session}/>}/><Route path={`${LOCATION_PATH}/:id`} element={<LocationDetail session={session}/>}/><Route path={DEPARTMENT_PATH} element={<DepartmentList />} />
            <Route path={`${DEPARTMENT_PATH}/new`} element={<NewDepartment session={session} />} />
            <Route path={`${DEPARTMENT_PATH}/:id`} element={<DepartmentDetail session={session} />} />
            <Route
              path={`${BU_PATH}/new`}
              element={<NewBusinessUnit session={session} />}
            />
            <Route path={`${BU_PATH}/:id`} element={<BusinessUnitDetail session={session} />} />
            <Route path="*" element={missingPage}/>
          </Routes>
        </RegularWorkspaces.Provider>
      )}
    </AppShell>
    </SessionRecoveryContext.Provider>
  );
}
