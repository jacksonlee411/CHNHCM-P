import { useState } from 'react';
import { Alert, Autocomplete, Button, TextField, Typography } from '@mui/material';
import { ObjectDetailField, ObjectTextField } from '@chnhcm/ui';
import { api, unwrap } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { dimensionNames, scopeCandidates, type ScopeChoice } from './plans';

type Dimension = ScopeChoice['dimension'];
type Option = { id: string; name: string; code?: string };
function Fact({
  dimension,
  day,
  value,
  change,
}: {
  day: string;
  dimension: Dimension;
  value: Option | null;
  change: (v: Option | null) => void;
}) {
  const [q, setQ] = useState('');
  const data = useRead(JSON.stringify([dimension, q,day]), () => scopeCandidates(dimension, q,day));
  const id = 'check-plan-' + dimension;
  return (
    <ObjectDetailField inputId={id} label={dimensionNames[dimension]}>
      <Autocomplete
        id={id}
        options={data.data || []}
        value={value}
        filterOptions={(v) => v}
        isOptionEqualToValue={(a, b) => a.id === b.id}
        onInputChange={(_, v, why) => {
          if (why === 'input' || why === 'clear') setQ(v);
        }}
        getOptionLabel={(v) => [v.code, v.name].filter(Boolean).join(' · ')}
        onChange={(_, v) => change(v)}
        noOptionsText={data.error || '没有符合条件的对象'}
        renderInput={(p) => <TextField {...p} variant="standard" />}
      />
    </ObjectDetailField>
  );
}
export function PlanEligibility({ id, from }: { id: string; from: string }) {
  const [open, setOpen] = useState(false),
    [day, setDay] = useState(from),
    [facts, setFacts] = useState<Partial<Record<Dimension, Option | null>>>({});
  const input = {
    businessAt: day,
    hrServiceAreaId: facts.hrServiceArea?.id,
    hrServiceSubareaId: facts.hrServiceSubarea?.id,
    legalEntityId: facts.legalEntity?.id,
    jobFamilyId: facts.jobFamily?.id,
    gradeId: facts.grade?.id,
  };
  const decision = useRead(
    open && day ? JSON.stringify([id, input]) : undefined,
    () =>
      api
        .GET('/api/v1/compensation/plans/{id}/applicability', { params: { path: { id }, query: input } })
        .then(unwrap),
    'fresh',
  );
  const v = decision.data;
  return (
    <>
      <Button aria-expanded={open} onClick={() => setOpen(!open)}>
        核对资格
      </Button>
      {open && (
        <section aria-label="核对资格">
          <ObjectTextField
            label="资格核对日期"
            type="date"
            value={day}
            onChange={(e) => {setDay(e.target.value); setFacts({})}}
          />
          {(Object.keys(dimensionNames) as Dimension[]).filter(d => !d.startsWith("hrService") || v?.usesHRService || facts.hrServiceArea || facts.hrServiceSubarea).map((d) => (
            <Fact
              day={day}
              key={d}
              dimension={d}
              value={facts[d] || null}
              change={(x) => setFacts(prev => {
                const updated = {...prev, [d]: x};
                if (x && d === 'hrServiceArea') updated.hrServiceSubarea = null;
                if (x && d === 'hrServiceSubarea') updated.hrServiceArea = null;
                return updated;
              })}
            />
          ))}
          {decision.error && <Alert severity="error">{decision.error}</Alert>}
          {v && (
            <Typography role="status">
              {v.status === 'ELIGIBLE' ? '符合资格' : v.status === 'NEEDS_INFO' ? '资料待补' : '不符合资格'}
              {v.matchedGroups?.length ? ' · 命中 ' + v.matchedGroups.join('、') : ''}
              {v.exclusion ? ' · 排除 ' + v.exclusion.name : ''}
              {v.missing?.length
                ? ' · 缺少 ' + v.missing.map((d) => dimensionNames[d as Dimension] || d).join('、')
                : ''}
            </Typography>
          )}
        </section>
      )}
    </>
  );
}
