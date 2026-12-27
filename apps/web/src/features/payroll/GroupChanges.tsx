import {
  Alert,
  Box,
  Button,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material';
import { Link } from 'react-router-dom';
import type { Models } from '@chnhcm/api-client';
import { rememberDetailOpener } from '../../shared/navigation';
import { cents } from './settlementAmount';
import { comparisonPath } from './TrialComparison';

type Member = Models['PayrollRosterPerson'];
type Amounts = Models['PayrollGroupAmounts'];
const reasonNames: Record<string, string> = {
  ORIGINAL: '原批计薪依据需复核',
  ROSTER: '任职及计薪归属',
  WAGES: '工资待遇',
  ELIGIBILITY: '津贴适用资格',
  TIME: '假勤及工时',
  BENEFIT: '福利',
  PROGRAM: '计算规则',
  RULE: '工资项目对应关系',
  INPUT: '一次性输入',
  TAX: '个税依据',
  CONTRIBUTION: '参缴依据',
  PRIOR: '前次正式结果',
  NEW: '本期新增',
  TRIAL: '原试算已取消',
  SELECTION: '重新选择评估',
  RETRY: '重核待补项',
};
const display = (causes: string[]) => causes.map((key) => reasonNames[key] || '计薪依据').join('、');
export function ChangeReason({ member }: { member: Member }) {
  return member.causes?.length ? (
    <Typography variant="body2" color="warning.main">
      需重算 · {display(member.causes)}
    </Typography>
  ) : null;
}
const items: [keyof Amounts, string][] = [
  ['grossCents', '应发'],
  ['personalCents', '个人扣款'],
  ['taxCents', '个税'],
  ['netCents', '实发'],
];
export function Difference({ member }: { member: Member }) {
  const difference = member.difference;
  const current = member.outcome;
  if (!difference || !current) return null;
  const { before, delta, pairs, reasons } = difference;
  return (
    <Box component="section" sx={{ mt: 2 }}>
      <Typography component="h3" variant="h6">
        与上次核算的差异
      </Typography>
      <Stack gap={1}>
        <Typography>重算依据　{display(reasons)}</Typography>
        {before.issue && <Alert severity="info">上次待补　{before.issue}</Alert>}
        {current.issue && <Alert severity="warning">本次待补　{current.issue}</Alert>}
        {(before.amounts || current.amounts) && (
          <Box sx={{ overflowX: 'auto' }}>
            <Table size="small" aria-label="重算前后金额（元）">
              <TableHead>
                <TableRow>
                  <TableCell>项目（元）</TableCell>
                  <TableCell align="right">上次</TableCell>
                  <TableCell align="right">本次</TableCell>
                  <TableCell align="right">差额</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {items.map(([key, name]) => (
                  <TableRow key={key}>
                    <TableCell component="th" scope="row">
                      {name}
                    </TableCell>
                    <TableCell align="right">
                      {before.amounts ? cents(before.amounts[key]) : '待补'}
                    </TableCell>
                    <TableCell align="right">
                      {current.amounts ? cents(current.amounts[key]) : '待补'}
                    </TableCell>
                    <TableCell align="right">{delta ? cents(delta[key]) : '无法对比'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Box>
        )}
        {pairs?.map((pair) => {
          const record = member.segments.find((p) => p.assignmentId === pair.assignmentId)?.recordNumber;
          return (
            <Button
              key={pair.assignmentId}
              component={Link}
              id={'change-' + pair.previousTrialId}
              onClick={rememberDetailOpener}
              to={comparisonPath}
              state={{ before: pair.previousTrialId, current: pair.currentTrialId }}
              sx={{ alignSelf: 'flex-start' }}
            >
              {record == null ? '任职' : record === 0 ? '主岗' : '兼岗 ' + record} · 比较工资项目和采用依据
            </Button>
          );
        })}
        <details>
          <summary>上次采用的原件</summary>
          <div>上次核算号 {before.attempt}</div>
          {before.amounts && (
            <>
              <div>拟发修订 {before.proposalRevision}</div>
              <div>扣缴评估 {before.assessmentRevision}</div>
              <div>参缴义务 {before.contributionRevision}</div>
            </>
          )}
        </details>
      </Stack>
    </Box>
  );
}
