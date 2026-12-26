import { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { api, type Models, unwrap } from '@chnhcm/api-client';
import { UnsavedChangesDialog } from '@chnhcm/ui';
import { useDraftExit } from '../../shared/dated/useDraftExit';
import { useRead } from '../../shared/useRead';

type Selection = Models['PayrollGroupSelection'];
type Roster = Models['PayrollGroupRoster'];

export function EvaluationPicker({
  roster,
  close,
  start,
}: {
  roster: Roster;
  close: () => void;
  start: (items: Selection[]) => void;
}) {
  const [page, setPage] = useState(1);
  const [chosen, setChosen] = useState<Record<string, Selection>>({});
  const done = useRef(false);
  const entries = Object.values(chosen);
  const exit = useDraftExit(
    entries.length > 0,
    () => done.current,
    () => {
      done.current = true;
    },
  );
  const cancel = () => exit.request(close);
  const { periodId, groupId, payerId, current } = roster;
  const proof = roster.impact?.proof;
  const result = useRead(JSON.stringify([current, proof, page]), () =>
    api
      .GET('/api/v1/payroll/group-runs', {
        params: {
          query: {
            periodId,
            groupId,
            payerId,
            page,
            evaluations: true,
            checkChanges: !!proof,
            retryPerson: roster.impact?.retryPerson,
            passive: true,
          },
        },
      })
      .then(unwrap),
  );
  const data =
    result.data?.current === current &&
    (proof
      ? result.data?.impact?.proof === proof && result.data.task?.step === roster.task?.step
      : result.data?.canStart)
      ? result.data
      : undefined;
  useEffect(() => {
    if (result.error || (result.data && !data)) {
      setChosen({});
      return;
    }
    if (!data) return;
    const timer = window.setTimeout(result.refresh, 10000);
    return () => clearTimeout(timer);
  }, [data, result.error, result.data, result.refresh]);
  const items = data?.members.filter((m) => m.evaluations?.length);
  const stale = !!data?.members.some(
    (m) =>
      chosen[m.personId] &&
      !m.evaluations?.some((e) => e.assessmentRevision === chosen[m.personId].assessmentRevision),
  );
  const pick = (person: string, value?: Selection) => {
    setChosen((old) => {
      const next = { ...old };
      if (value) next[person] = value;
      else delete next[person];
      return next;
    });
  };
  return (
    <>
      <Dialog open onClose={cancel} fullWidth maxWidth="md" aria-labelledby="choose-payroll-evaluations">
        <DialogTitle id="choose-payroll-evaluations">选用已有扣缴评估</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2}>
            <Typography>
              已选 {entries.length} 人。
              {proof ? '仅重算已核对的受影响人员。' : '其余人员按本期资料重新核算。'}
            </Typography>
            {result.error ? (
              <Alert severity="error">{result.error}</Alert>
            ) : !result.data ? (
              <Typography>正在查询本期评估…</Typography>
            ) : !data ? (
              <Alert severity="warning">名单或办理权限已变动，请返回核对。</Alert>
            ) : (
              <>
                {stale && <Alert severity="warning">有评估已失效，请清除或重选。</Alert>}
                {items?.length === 0 && <Typography>本页人员没有可沿用的评估。</Typography>}
                {data.members.map((m) => {
                  const id = m.personId,
                    options = m.evaluations || [],
                    selected = chosen[id];
                  if (!options.length && !selected) return null;
                  const value = options.some((e) => e.assessmentRevision === selected?.assessmentRevision)
                    ? selected?.assessmentRevision || ''
                    : '';
                  return (
                    <Stack key={id} spacing={1}>
                      <TextField
                        select
                        fullWidth
                        label={[m.number, m.name].filter(Boolean).join(' ') || '本期评估'}
                        value={value}
                        onChange={(e) =>
                          pick(
                            id,
                            options.find((v) => v.assessmentRevision === e.target.value),
                          )
                        }
                      >
                        <MenuItem value="">按本期重新核算</MenuItem>
                        {options.map((v) => (
                          <MenuItem
                            key={v.assessmentRevision}
                            value={v.assessmentRevision}
                            sx={{ whiteSpace: 'normal', overflowWrap: 'anywhere' }}
                          >
                            拟发 {v.proposalId}　评估 {v.assessmentRevision}
                          </MenuItem>
                        ))}
                      </TextField>
                      {selected && (
                        <Button sx={{ alignSelf: 'flex-start' }} onClick={() => pick(id)}>
                          清除此人选择
                        </Button>
                      )}
                    </Stack>
                  );
                })}
                <Stack direction="row" spacing={1} alignItems="center">
                  <Button disabled={page <= 1} onClick={() => setPage(page - 1)}>
                    上一页
                  </Button>
                  <Typography>第 {page} 页</Typography>
                  <Button disabled={page * 20 >= data.visible} onClick={() => setPage(page + 1)}>
                    下一页
                  </Button>
                </Stack>
              </>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={cancel}>取消</Button>
          <Button
            variant="contained"
            disabled={!entries.length || stale || !data}
            onClick={() => {
              done.current = true;
              start(entries);
            }}
          >
            选用并开始核算
          </Button>
        </DialogActions>
      </Dialog>
      <UnsavedChangesDialog {...exit.dialog} />
    </>
  );
}
