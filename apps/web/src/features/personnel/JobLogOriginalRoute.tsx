import { invalidIdentifier } from '../../shared/dated/SourceRoute';
import type { ReactNode } from 'react';
import { Alert, Box, Button, Typography } from '@mui/material';
import PersonIcon from '@mui/icons-material/Person';
import { useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { HistoryNotice, ObjectDetailIdentity, ObjectDetailSheet } from '@chnhcm/ui';
import { usePageTitle } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { OriginalEvidence } from '../hire/JobInformation';

export function JobLogOriginalRoute({ session, children }: { session: Models['Principal']; children: ReactNode }) {
  const { id, assignment } = useParams();
  const [params] = useSearchParams();
  const action = params.get('logAction'), revision = params.get('logRevision');
  if (invalidIdentifier(params,'logRevision') || invalidIdentifier(params,'logAction') ||
      revision && (!action || params.get('tab')!=='history' || params.has('source') || params.has('sourceVersion')))
    return <Alert severity="warning">办理原件链接无效，请从变更日志重新选择。</Alert>;
  if (!id || params.get('tab') !== 'history' || !action || !revision || params.has('source') || params.has('sourceVersion')) {
    return children;
  }
  return <JobOriginal person={id} assignment={assignment || params.get('assignment')} action={action} revision={revision} session={session} />;
}

function JobOriginal({ person, assignment, action, revision, session }: {
  person: string; assignment: string | null; action: string; revision: string; session: Models['Principal'];
}) {
  usePageTitle('职务办理原件');
  const route = useLocation(), navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const original = useRead(JSON.stringify([session.csrf, person, assignment, action, revision]), async () => {
    const value = unwrap(await api.GET('/api/v1/employment-actions/{id}', {
      params: { path: { id: action }, query: { adoptedRef: revision } },
    }));
    if (value.action.person !== person || value.action.id !== action || value.action.revision !== revision ||
        (assignment && value.action.assignment !== assignment && !value.relation?.terms.some(term => term.assignment === assignment))) {
      throw new Error('所选办理原件不可用');
    }
    return value;
  }, 'fresh');
  const fromLog = !!route.state?.logVisit;
  function goBack() {
    if (fromLog) {
      navigate(-1);
      return;
    }
    const next = new URLSearchParams(params);
    next.delete('logAction');
    next.delete('logRevision');
    setParams(next, { replace: true });
  }
  return (
    <Box className="standard-page object-page">
      <HistoryNotice label={fromLog ? '返回变更日志' : '返回人员详情'} onReturn={goBack} />
      <Box className="page-scroll" data-page-scroll role="region" aria-label="职务办理原件" tabIndex={0}>
        {original.error ? (
          <Alert severity="error" action={<Button onClick={original.refresh}>重试</Button>}>{original.error}</Alert>
        ) : original.data ? (
          <ObjectDetailSheet identity={<ObjectDetailIdentity icon={<PersonIcon />} title={original.data.personName || '职务办理原件'} summary={original.data.personNumber} />}>
            <OriginalEvidence original={original.data} />
          </ObjectDetailSheet>
        ) : <Typography role="status">正在读取办理原件…</Typography>}
      </Box>
    </Box>
  );
}
