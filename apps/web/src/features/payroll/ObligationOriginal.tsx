import { PayrollRecordPage } from './PayrollRecordPage';
import { Alert, Button, Typography } from '@mui/material';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { ObjectForm } from '@chnhcm/ui';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { usePageTitle } from '../../shared/navigation';
import { useOriginalRead } from './regularReads';
import { checkAccount } from './contributionTarget';
import { ContributionItems } from './ContributionItems';
import { EvidenceContext, useOriginalVisit, useEvidenceFallback } from './EvidenceReturn';

export function ObligationOriginal({ session }: { session: Models['Principal'] }) {
  const visit = useOriginalVisit(session);
  return <EvidenceContext.Provider value={visit}><Original /></EvidenceContext.Provider>;
}

function Original() {
  usePageTitle('参缴义务原件');
  const { search, state, key } = useLocation();
  const navigate = useNavigate();
  const params = new URLSearchParams(search);
  const [id, revision, accountId, personId, month] = ['item', 'revision', 'accountId', 'personId', 'month']
    .map(field => params.getAll(field).length === 1 ? params.get(field)! : '');
  const valid = [...params].length === 5 && /^\d{4}-(0[1-9]|1[0-2])$/.test(month) &&
    [id, revision, accountId, personId].every(v => /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i.test(v));
  const view = useOriginalRead('contribution', valid ? key + search : undefined, async () => {
    const data = unwrap(await api.GET('/api/v1/contribution/accounts/{accountId}/obligations/{id}', {
      params: { path: { accountId, id }, query: { personId, month, revision } },
    }));
    const checked = checkAccount(data, { accountId, month, personId }, { id, revision });
    const items = checked.items.filter(row => row.id === id && row.revision === revision);
    if (items.length !== 1) throw Error('无法定位唯一的义务原件。');
    return { ...checked, items };
  });
  const error = !valid ? '无法定位所选义务原件。' : view.error;
  useEvidenceFallback(!!view.data || !!error, !!error);
  return <PayrollRecordPage bodyLabel="参缴义务原件正文" ready={!!view.data || !!error}
    identity={<Typography component="h1" tabIndex={-1} className="record-control-name">参缴义务原件</Typography>}
    navigation={state?.fromObligations ? <Button onClick={() => navigate(-1)}>返回参缴义务</Button> :
      <Button component={Link} to="/contribution/obligations">返回参缴义务</Button>}
    actions={valid && error && <Button onClick={view.invalidate}>重新读取</Button>}
    notices={error && <Alert severity="warning" tabIndex={-1}>{error}</Alert>}>
    {view.data && <ObjectForm><ContributionItems view={view.data} original /></ObjectForm>}
  </PayrollRecordPage>;
}
