import { useEffect, useId, useRef, useState } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Divider, Stack, Typography } from '@mui/material';
import { sessionGuard, type Models } from '@chnhcm/api-client';
import { useRead } from '../../shared/useRead';
import { yuan } from './settlementAmount';

type Statement = Models['BonusStatementResult'];
type ReadStatement = () => Promise<Statement>;

export function BonusStatementButton({ disabled, read }: { disabled: boolean; read: ReadStatement }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button disabled={disabled} onClick={() => setOpen(true)}>核对单发依据</Button>
      {open && <StatementDialog read={read} close={() => setOpen(false)} />}
    </>
  );
}

function StatementDialog({ read, close }: { read: ReadStatement; close: () => void }) {
  const title = useId();
  const { data, error, refresh } = useRead('statement', read, 'fresh');
  const facts = data?.facts;
  const [exporting, setExporting] = useState(false);
  const [notice, setNotice] = useState('');
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  async function download() {
    if (!data || exporting) return;
    const current = sessionGuard();
    setExporting(true);
    setNotice('');
    try {
      const checked = await read();
      if (!current() || !mounted.current) return;
      if (data.digest !== checked.digest) {
        setNotice('工资或授予依据已变化，请核对更新后的清单。');
        refresh();
        return;
      }
      const url = URL.createObjectURL(new Blob([JSON.stringify(checked)], { type: 'application/json' }));
      const link = document.createElement('a');
      link.href = url;
      link.download = '单发核对清单-' + checked.facts.month + '.json';
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch {
      if (current() && mounted.current) {
        setNotice('未能下载清单，请重新核对。');
        refresh();
      }
    } finally {
      if (mounted.current) setExporting(false);
    }
  }
  useEffect(() => {
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') refresh();
    }, 30000);
    return () => window.clearInterval(id);
  }, [refresh]);
  return (
    <Dialog open onClose={close} aria-labelledby={title} fullWidth maxWidth="sm">
      <DialogTitle id={title}>核对单发依据</DialogTitle>
      <DialogContent dividers sx={{ overflowWrap: 'anywhere' }}>
        {notice && <Alert severity="warning">{notice}</Alert>}
        {error ? <Alert severity="error">{error}</Alert> : !facts ? (
          <Typography role="status">正在核对工资和原授予…</Typography>
        ) : (
          <Stack spacing={2}>
            <Typography variant="h6">{facts.month} 应发合计 {yuan(facts.grossCents)}</Typography>
            <Earnings title="本次工资" lines={facts.after} segments={facts.segments} />
            {facts.before?.length && (
              <Earnings title="原工资" lines={facts.before} segments={facts.previousSegments} />
            )}
            <Divider />
            <Typography>扣缴地区 {facts.withholding.region}　参缴地区 {facts.contribution.region}</Typography>
            <details>
              <summary>核对号和原件</summary>
              <Typography>清单摘要 {data.digest}</Typography>
              <Typography>工资期 {facts.period}</Typography>
              {facts.previous && <Typography>原工资 {facts.previous}</Typography>}
              {facts.taxHead && <Typography>税务评估 {facts.taxHead}</Typography>}
              {facts.contributionHead && <Typography>参缴义务 {facts.contributionHead}</Typography>}
              {facts.taxOriginal && <Typography>税务核定书 {facts.taxOriginal}</Typography>}
              {facts.contributionOriginal && <Typography>缴费核定书 {facts.contributionOriginal}</Typography>}
            </details>
          </Stack>
        )}
      </DialogContent>
      <DialogActions>
        <Button disabled={!facts || !!error || exporting} onClick={() => void download()}>下载核对清单</Button>
        <Button disabled={exporting} onClick={refresh}>重新核对</Button>
        <Button onClick={close}>关闭</Button>
      </DialogActions>
    </Dialog>
  );
}

function Earnings({ title, lines, segments }: {
  title: string;
  lines?: Models['BonusEarning'][];
  segments?: Models['BonusSegment'][];
}) {
  return (
    <Stack spacing={1}>
      <Typography variant="subtitle1">{title}</Typography>
      {lines?.map((line, index) => (
        <Stack key={index}>
          <Typography>
            雇用记录 {segments?.find(s => s.assignment === line.assignment)?.recordNumber} ·
            {' '}{line.grant ? '奖金' : line.item} {yuan(line.cents)}{line.withdrawn && '（撤回）'}
          </Typography>
          {line.grant && <Typography variant="body2">授予 {line.grant} · 第 {line.version} 版</Typography>}
        </Stack>
      ))}
    </Stack>
  );
}
