import { Alert, Button, Stack, Typography } from '@mui/material';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectDetailField, ObjectDetailSection, ObjectForm, RecordPage } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { rememberDetailOpener, usePageTitle } from '../../shared/navigation';
import { interruptedRead, usePayrollReturn } from './usePayrollRequests';
import { TrialFacts } from './TrialFacts';
import { inputMenu } from './OnceInputs';

const labels = { PAIRED: '对应原行', ADDED: '新增', REMOVED: '移除', UNMATCHED: '无法对应' };
export const comparisonPath = '/payroll/trial-originals';

function ComparedLine({ line, side }: { line: Models['ComparedPayrollLine']; side: string }) {
  const key = side + '-' + line.trialId + '-' + line.originalLine;
  return <Stack spacing={0.5} sx={{ overflowWrap: 'anywhere' }}>
    <Typography>{side} · {line.resultItemName}（{line.resultItem}） · {line.displayAmount} 元</Typography>
    <Link id={key} replace={false} onClick={rememberDetailOpener} to={comparisonPath}
      state={{ original: line.trialId, originalLine: line.originalLine,
        detailReturn: 'payroll-line-' + line.trialId + '-' + line.originalLine }}>
      工资原行 {line.trialId}/{line.originalLine}
    </Link>
    {line.adoptionId && <ObjectDetailField label="采用号">{line.adoptionId}</ObjectDetailField>}
    {line.inputId && line.inputRevision && <Link id={key + '-input'} onClick={rememberDetailOpener}
      state={{ inputBack: true, fromComparison: true }}
      to={inputMenu.path + '?' + new URLSearchParams({ id: line.inputId, revision: line.inputRevision })}>
      输入原件 {line.inputId} · {line.inputRevision}
    </Link>}
  </Stack>;
}

export function TrialComparison() {
  const { key, state } = useLocation();
  const navigate = useNavigate();
  const previousTrialId = state?.before, id = state?.current, original = state?.original;
  const comparison = useRead(id && previousTrialId ? key : undefined, () =>
    api.GET('/api/v1/payroll/trials/{id}/comparison', {
      params: { path: { id }, query: { previousTrialId } },
    }).then(unwrap), 'fresh');
  const read = useRead(original ? key : undefined, () =>
    api.GET('/api/v1/payroll/trials/{id}', { params: { path: { id: original } } }).then(unwrap), 'fresh');
  const value = comparison.data;
  const pair = value && 'rows' in value ? value : undefined;
  const trial = value && 'lines' in value ? value : read.data;
  // A trial can remain readable after access to its assignment history
  // changes. Ask for the selected side only, including a one-sided result.
  const salarySource = trial?.assignmentId && trial.periodId &&
    trial.lines.some(line => !line.bonus && line.awardId && line.revision)
    ? { assignment: trial.assignmentId, period: trial.periodId } : undefined;
  const history = useRead(salarySource ? JSON.stringify([key, trial?.id, salarySource]) : undefined, () =>
    api.GET('/api/v1/payroll/workbench', { params: { query: salarySource } }).then(unwrap), 'fresh');
  const matching = salarySource && history.data?.period === salarySource.period
    ? history.data.terms.filter(row => row.assignmentId === salarySource.assignment) : [];
  const salaryHistory = salarySource && !history.data && !history.error
    ? null : matching.length === 1 && matching[0].history === true;
  const returningToSource = window.history.state?.detailOpener?.endsWith('-source');
  const waitingForSource = returningToSource && salaryHistory === null;
  const title = pair ? '工资差异' : '工资试算';
  const error = comparison.error || read.error;
  usePageTitle(title);
  const ready = !!pair || !!trial && !waitingForSource || !!error;
  const interrupted = [comparison, read, history].find(interruptedRead);
  usePayrollReturn(ready, 'trial-original-title', !!interrupted);
  return <RecordPage key={key} bodyLabel={title + '正文'} ready={ready}
    identity={<Typography component="h1" id="trial-original-title" tabIndex={-1} className="record-control-name">{title}</Typography>}
    navigation={original || id && previousTrialId
      ? <Button onClick={() => navigate(-1)}>返回</Button>
      : <Button component={Link} to="/payroll/workbench">返回工资工作台</Button>} actions={null}>
    <ObjectForm>
      {interrupted ? <Alert id="payroll-read-error" tabIndex={-1} severity="error"
        action={<Button onClick={interrupted.invalidate}>重新读取</Button>}>
        {interrupted === history ? '无法读取历次工资核定的查看权限。' : original ? '无法读取工资原行。' : '无法读取工资差异。'}{interrupted.error}
      </Alert> : (error || !original && !(id && previousTrialId)) && <Alert severity="warning">所选试算暂时不可用</Alert>}
      {trial && !waitingForSource && <TrialFacts value={trial} onSourceDenied={original ? read.invalidate : comparison.invalidate}
        showOriginal deferFocus={!!interrupted} salaryHistory={salaryHistory} history={false} backFromMembership={() => navigate(-1)}
        canCancel={false} cancel={() => {}} />}
      {pair && <>
        <ObjectDetailSection title="试算原件">
          <ObjectDetailField label="原试算">{pair.previousTrialId}</ObjectDetailField>
          <ObjectDetailField label="本次试算">{pair.currentTrialId}</ObjectDetailField>
          {pair.difference != null && <ObjectDetailField label="合计差额">{pair.difference} 元</ObjectDetailField>}
        </ObjectDetailSection>
        {pair.rows.map((item, index) => <ObjectDetailSection title={labels[item.change]} key={index}>
          {item.before && <ComparedLine line={item.before} side="原试算" />}
          {item.current && <ComparedLine line={item.current} side="本次试算" />}
          {item.difference != null && <ObjectDetailField label="差额">{item.difference} 元</ObjectDetailField>}
        </ObjectDetailSection>)}
      </>}
    </ObjectForm>
  </RecordPage>;
}
