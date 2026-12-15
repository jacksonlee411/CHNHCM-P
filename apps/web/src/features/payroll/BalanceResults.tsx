import { useLayoutEffect, useState } from 'react';
import { Alert, Button, Stack, Typography } from '@mui/material';
import { api, unwrap } from '@chnhcm/api-client';
import { ObjectDetailSection, ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { useRead } from '../../shared/useRead';
import { yuan } from './settlementAmount';

import { type ForecastSource, type BalanceSearch, forecastQuery, matchesForecast } from './forecastModel';
import { ForecastResults } from './ForecastResults';

export function BalanceResults({ personId, payerId, assignmentId, month, paused, source, onUnavailable }: {
  personId: string; payerId: string; assignmentId?: string; month: string; paused?: boolean; source?: ForecastSource; onUnavailable?: () => void;
}) {
  const [from, setFrom] = useState(month);
  const [through, setThrough] = useState(month);
  const [code, setCode] = useState('');
  const [sequence, setSequence] = useState('');
  const [problem, setProblem] = useState('');
  const [query, apply] = useState<BalanceSearch>();
  function edit(set: (value: string) => void, value: string) {
    if (source) apply(undefined);
    setProblem('');
    set(value);
  }
  const view = useRead(!paused && query ? JSON.stringify([query, source]) : undefined, async () => {
    if (!query) throw Error('请先选择期间');
    if (source) {
      const { throughSequence: _, ...range } = query;
      const result = unwrap(await api.GET('/api/v1/payroll/balances', {
        params: { query: { ...range, ...forecastQuery(source) } },
      }));
      if (!matchesForecast(result, query, source)) throw Error('无法核对预测依据、指标或期间，请重新查询。');
      return result;
    }
    const result = unwrap(await api.GET('/api/v1/payroll/balances', { params: { query } }));
    if (result.forecast || result.personId !== personId || result.payerId !== payerId ||
        result.fromMonth !== query.fromMonth || result.toMonth !== query.toMonth ||
        (query.throughSequence != null && query.throughSequence !== result.throughSequence) ||
        !Number.isSafeInteger(result.throughSequence) || !Array.isArray(result.lines) ||
        result.lines.some(line => (assignmentId && line.assignmentId !== assignmentId) || line.month < query.fromMonth || line.month > query.toMonth ||
          (query.code && line.code !== query.code) || !Number.isSafeInteger(line.throughSequence) || line.throughSequence > result.throughSequence) ||
        result.totals?.some(total => (assignmentId && total.assignmentId !== assignmentId) || (query.code && total.code !== query.code))) {
      throw Error('无法核对工资累计的人员、期间或来源，请重新查询。');
    }
    return result;
  }, 'fresh');
  const result = view.data;
  useLayoutEffect(() => {
    if (source && [401, 403, 404, 409].includes(view.status ?? 0)) onUnavailable?.();
  }, [view.status]);

  function search() {
    const value = sequence.trim();
    if (source && (!/^\d{4}-(0[1-9]|1[0-2])$/.test(from) || from > month)) {
      setProblem('起始月应为 YYYY-MM，不能晚于依据所属月。');
      return;
    }
    if (value && (!/^[1-9]\d*$/.test(value) || !Number.isSafeInteger(Number(value)))) {
      setProblem('请输入可准确表示的账序。');
      return;
    }
    setProblem('');
    apply({ personId, payerId, fromMonth: from, toMonth: through, assignmentId,
      code: code.trim() || undefined, throughSequence: value ? Number(value) : undefined });
    view.invalidate();
  }

  if (paused) return null;
  return <>
    <form onSubmit={e => { e.preventDefault(); search(); }}>
      <ObjectDetailSection title="查询区间">
        <ObjectTextField label="起始月" value={from} placeholder="YYYY-MM" required onChange={e => edit(setFrom, e.target.value)} />
        {source ? <ObjectDetailField label="截至月">{month}</ObjectDetailField> :
          <ObjectTextField label="截至月" value={through} placeholder="YYYY-MM" required onChange={e => setThrough(e.target.value)} />}
        <ObjectTextField label="指标代码" value={code} onChange={e => edit(setCode, e.target.value)} />
        {!source && <ObjectTextField label="截至账序" value={sequence} onChange={e => setSequence(e.target.value)} />}
        <Button type="submit">{source ? '查询累计预测' : '查询累计'}</Button>
      </ObjectDetailSection>
    </form>
    {problem && <Alert severity="error">{problem}</Alert>}
    {view.error && <Alert severity="error" action={<Button onClick={view.invalidate}>重新读取</Button>}>{view.error}</Alert>}
    {result && <ObjectDetailSection title={result.fromMonth + ' 至 ' + result.toMonth}>
      {query && (query.fromMonth !== from || query.toMonth !== through || (query.code ?? '') !== code.trim() ||
        String(query.throughSequence ?? '') !== sequence.trim()) && <Typography role="status">查询条件有改动，下方仍是上次查询结果。</Typography>}
      {query && !query.code && <ObjectDetailField label="已查询指标">全部获权指标</ObjectDetailField>}
      {query?.code && <ObjectDetailField label="已查询指标">{query.code}</ObjectDetailField>}
      {query?.assignmentId && <ObjectDetailField label="已查询任职">{query.assignmentId}</ObjectDetailField>}
      <ObjectDetailField label="截至账序">{result.throughSequence}</ObjectDetailField>
      {result.forecast && <ForecastResults value={result.forecast} />}
      {source && <Typography component="h2">已入账记录</Typography>}
      <ObjectDetailField label="入账状态">{result.posted ? '已入账' : '未入账'}</ObjectDetailField>
      {!result.complete && <Alert severity="warning">所选期间资料不完整，仅显示可核实的记录。</Alert>}
      {!source && result.totals?.map(total => (
        <ObjectDetailField key={JSON.stringify([total.code, total.assignmentId])}
          label={total.code + (total.assignmentId ? ' · 任职 ' + total.assignmentId : ' · 人员')}>
          {yuan(total.amountCents)}{(!total.complete || !result.complete) ? '（期间资料不完整）' : '（合计）'}
        </ObjectDetailField>
      ))}
      {!result.lines.length && <Typography role="status">没有可查看的累计行。</Typography>}
      {result.lines.map(line =>
        <Stack key={JSON.stringify([line.definitionRevision, line.sourceId, line.sourceLine, line.throughSequence, line.member, line.assignmentId])}>
          <ObjectDetailField label={line.month + ' · ' + line.code}>{yuan(line.amountCents)}</ObjectDetailField>
          {line.assignmentId && <ObjectDetailField label="任职">{line.assignmentId}</ObjectDetailField>}
          <details>
            <summary>查看累计依据</summary>
            <ObjectDetailField label="成员">{line.member}</ObjectDetailField>
            <ObjectDetailField label="指标修订">{line.definitionRevision}</ObjectDetailField>
            {line.sourceKind && <ObjectDetailField label="入账来源">
              {({ seal: '封存', reverse: '反向', opening: '期初', correct: '更正' })[line.sourceKind]}
            </ObjectDetailField>}
            {line.batchId && <ObjectDetailField label="批次号">{line.batchId}</ObjectDetailField>}
            <ObjectDetailField label="来源记录">{line.sourceId}</ObjectDetailField>
            <ObjectDetailField label="来源行">{line.sourceLine}</ObjectDetailField>
            <ObjectDetailField label="账序">{line.throughSequence}</ObjectDetailField>
          </details>
        </Stack>)}
    </ObjectDetailSection>}
  </>;
}
