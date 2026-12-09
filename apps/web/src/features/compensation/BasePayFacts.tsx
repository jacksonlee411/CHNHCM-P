import { Link, useLocation } from 'react-router-dom';
import { ObjectDetailSection, ObjectDetailField } from '@chnhcm/ui';
import type { Basis } from './basePay';
import { money, ratePath } from './rates';
import { planPath } from './plans';

export function PayServiceFact({ service, original }: { service: NonNullable<Basis['hrService']>; original: boolean }) {
  return (
    <ObjectDetailField label="实际 HR 服务归属">
        {[service.areaName,service.subareaName].filter(Boolean).join(' / ') || '未登记'}
        {original && <details><summary>归属原件</summary>
          <p>{service.sourceKind === 'assignment' ? '任期例外' : service.sourceKind === 'employment' ? '工作关系' : '未登记'} · 自 {service.from} 起{service.until && '，至 '+service.until+' 前'}</p>
          {service.revision && <p>归属修订 {service.revision}</p>}
          {service.areaRevision && <p>范围目录修订 {service.areaRevision}</p>}
          {service.subareaRevision && <p>子范围目录修订 {service.subareaRevision}</p>}
        </details>}
      </ObjectDetailField>
  );
}

export function PayBasisFacts({
  basis,
  title,
  day,
  original = false,
  selectedAwardId,
}: {
  basis: Basis;
  title?: string;
  selectedAwardId?: string;
  day: string;
  original?: boolean;
}) {
  const origin=useLocation();
  const link = (
    path: string,
    id: string | undefined,
    source: string | undefined,
    record: string | undefined,
    text: string,
  ) => {
    if (!id || !text) return text;
    const query = new URLSearchParams();
    if (original && source) query.set('sourceVersion', source);
    else if (path === planPath) query.set('referenceDate', day);
    else if (record) query.set('selectedRecordId', record);
    else query.set('referenceDate',day);
    const back = new URLSearchParams(location.search);
    const focusId = ['pay-basis', path === planPath ? 'plan' : 'rate', id, day].join('-');
    if (selectedAwardId) back.set('selectedAwardId', selectedAwardId);
    back.set('payFocus', focusId);
    query.set('back', location.pathname + '?' + back);
    return (
      <Link state={origin.state?.logVisit ? {logVisit:origin.state.logVisit} : undefined} id={focusId} to={path + '/' + id + '?' + query}>
        {text}
      </Link>
    );
  };
  const fields = (
    <>
      {(basis.planName || basis.planCode) && (
        <ObjectDetailField label="薪酬计划">
          {link(
            planPath,
            basis.planId,
            basis.planSource,
            basis.planRecord,
            [basis.planCode, basis.planName].filter(Boolean).join(' · '),
          )}
        </ObjectDetailField>
      )}
      {basis.grade && <ObjectDetailField label="实际职级">{basis.grade}</ObjectDetailField>}
      {basis.hrService && <PayServiceFact service={basis.hrService} original={original} />}
      {basis.componentName && <ObjectDetailField label="基本工资项">{basis.componentName}</ObjectDetailField>}
      {basis.fixed && (
        <ObjectDetailField label="职级年定额">
          {link(ratePath, basis.rateId, basis.rateSource, basis.rateRecord, money(basis.fixed) + ' 元/年')}
        </ObjectDetailField>
      )}
      {basis.targets?.map((target, i) => (
        <ObjectDetailField key={i} label={target.name + '（制度参考）'}>
          {target.percentage}% · {money(target.amount)} 元/年
        </ObjectDetailField>
      ))}
      {(basis.minimum || basis.maximum) && (
        <ObjectDetailField label="月薪带">
          {link(
            ratePath,
            basis.rateId,
            basis.rateSource,
            basis.rateRecord,
            [basis.minimum && money(basis.minimum), basis.maximum && money(basis.maximum)]
              .filter(Boolean)
              .join(' – ') + ' 元/月',
          )}
        </ObjectDetailField>
      )}
      {basis.guidance && <ObjectDetailField label="指导值">{money(basis.guidance)} 元/月</ObjectDetailField>}
      {basis.allowances?.map((a, i) => (
        <ObjectDetailField key={i} label={a.name + '（计划参考）'}>
          {money(a.amount)} 元/月
        </ObjectDetailField>
      ))}
    </>
  );
  return title ? <ObjectDetailSection title={title}>{fields}</ObjectDetailSection> : fields;
}
