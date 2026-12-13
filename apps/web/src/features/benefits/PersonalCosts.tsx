import { Alert, Button, Typography } from '@mui/material';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { api, unwrap, type Models } from '@chnhcm/api-client';
import { HistoryNotice, ObjectDetailField, ObjectDetailSection, ObjectForm, RecordPage, recordedTime } from '@chnhcm/ui';
import { invalidIdentifier } from '../../shared/dated/SourceRoute';
import { rememberDetailOpener, useDetailOpener, usePageTitle } from '../../shared/navigation';
import { useRead } from '../../shared/useRead';
import { path as peoplePath } from '../personnel/api';
import { cents } from '../payroll/SettlementForm';

type Cost = Models['BenefitPersonalCostSource'];
export const personalCostsPath = peoplePath + '/benefits/personal-costs';
export function personalCostsLink(assignmentId: string, month: string, original?: { costId: string; revision: string }) {
  const params = new URLSearchParams({ assignmentId, month, view: 'current' });
  if (original) {
    params.set('view', 'original');
    params.set('costId', original.costId);
    params.set('revision', original.revision);
  }
  return personalCostsPath + '?' + params;
}

// Requiring an explicit view prevents an incomplete original from loading the current list.
function selection(params: URLSearchParams) {
  const original = params.get('view') === 'original';
  const keys = original ? ['assignmentId', 'month', 'view', 'costId', 'revision'] : ['assignmentId', 'month', 'view'];
  if (params.size !== keys.length || keys.some(key => params.getAll(key).length !== 1) ||
    (!original && params.get('view') !== 'current') ||
    ['assignmentId', 'costId', 'revision'].some(key => invalidIdentifier(params, key))) return;
  const month = params.get('month')!;
  if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(month)) return;
  return {
    assignmentId: params.get('assignmentId')!, month,
    original: original ? { costId: params.get('costId')!, revision: params.get('revision')! } : undefined,
  };
}

async function readCosts({ assignmentId, month, original }: NonNullable<ReturnType<typeof selection>>): Promise<Cost[]> {
  const query = { month };
  if (original) {
    const record = unwrap(await api.GET('/api/v1/benefits/assignments/{assignmentId}/personal-costs/{costId}/revisions/{revision}', {
      params: { path: { assignmentId, ...original }, query },
    }));
    return [record];
  }
  return unwrap(await api.GET('/api/v1/benefits/assignments/{assignmentId}/personal-costs', {
    params: { path: { assignmentId }, query },
  })).records;
}

export function PersonalCosts() {
  const [params] = useSearchParams();
  const route = useLocation();
  const navigate = useNavigate();
  const target = selection(params);
  const original = target?.original;
  const title = original ? '福利个人费用原件' : '福利个人费用';
  usePageTitle(title);
  const view = useRead(target ? JSON.stringify(target) : undefined, () => readCosts(target!), 'fresh');
  const error = !target ? '费用链接无效，请从职务信息重新选择任职和所属月。' : view.error;
  const ready = !!view.data || !!error;
  useDetailOpener(ready, 'personal-cost-title');
  const from = route.state?.costReturn;
  const current = target && personalCostsLink(target.assignmentId, target.month);
  const depth = route.state?.listDepth;
  const notice = original && current && view.data && (
    <HistoryNotice label="返回当月费用" onReturn={() => depth ? navigate(-depth) : navigate(current)} />
  );
  return (
    <RecordPage
      identity={<Typography component="h1" id="personal-cost-title" tabIndex={-1} className="record-control-name">{title}</Typography>}
      navigation={from === 'list' && notice ? null : from ? (
        <Button onClick={() => navigate(-1)}>
          {from === 'assignment' ? '返回职务信息' : from === 'list' ? '返回当月费用' : '返回上一份原件'}
        </Button>
      ) : <Button component={Link} to={peoplePath}>返回人员</Button>}
      actions={null}
      bodyLabel={title + '正文'} ready={ready} busy={!ready}
      notices={error ? <Alert severity="error" action={target && <Button onClick={view.invalidate}>重试</Button>}>{error}</Alert> : notice}
    >
      {!ready && <Typography role="status">正在读取个人费用…</Typography>}
      {target && view.data && (
        <ObjectForm active={false}>
          <ObjectDetailSection title={target.month + ' 个人费用'}>
            <ObjectDetailField label="任职号">{target.assignmentId}</ObjectDetailField>
            {view.data.length === 0 && <Typography>本月暂无个人费用记录。</Typography>}
          </ObjectDetailSection>
          {view.data.map(cost => (
            <ObjectDetailSection key={cost.id} title={'费用号 ' + cost.id}>
              <ObjectDetailField label="费用业务日">{cost.businessAt}</ObjectDetailField>
              <ObjectDetailField label="状态">{cost.status === 'withdrawn' ? '已撤回' : '已确认'}</ObjectDetailField>
              {cost.status === 'confirmed' && cost.personalCents != null && cost.currency &&
                <ObjectDetailField label="个人金额">{cents(cost.personalCents)} 元</ObjectDetailField>}
              {cost.recordedAt && <ObjectDetailField label="办理时间">{recordedTime(cost.recordedAt)}</ObjectDetailField>}
              <ObjectDetailField label="修订">{cost.revision}</ObjectDetailField>
              {(!original || cost.previous) && (
                <ObjectDetailField label="费用原件">
                  <Link id={'personal-cost-' + cost.id} onClick={rememberDetailOpener}
                    state={{ costReturn: original ? 'original' : 'list', listDepth: original ? (depth && depth + 1) : 1 }}
                    to={personalCostsLink(cost.assignmentId, cost.month, { costId: cost.id, revision: original ? cost.previous! : cost.revision })}>
                    {original ? '查看前一版' : '查看原件'}
                  </Link>
                </ObjectDetailField>
              )}
            </ObjectDetailSection>
          ))}
        </ObjectForm>
      )}
    </RecordPage>
  );
}
