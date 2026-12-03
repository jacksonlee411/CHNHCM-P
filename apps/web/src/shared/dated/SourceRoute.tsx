import type { ReactNode } from 'react';
import { Alert, Button } from '@mui/material';
import { Link, useSearchParams } from 'react-router-dom';

const sourceKeys = ['source', 'sourceVersion', 'structureVersion', 'ruleVersion', 'adoptedRef', 'award', 'awardRevision', 'allowanceId', 'allowanceRevision'] as const;
type SourceKey = typeof sourceKeys[number];
const identifier = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

export function invalidIdentifier(params: URLSearchParams, key: string) {
  const values = params.getAll(key);
  return values.length > 1 || values.length === 1 && !identifier.test(values[0]);
}

// Validate each object's address before mounting a page that can read or edit current facts.
export function SourceRoute({ allow, children }: { allow: readonly SourceKey[]; children: ReactNode }) {
  const [params] = useSearchParams();
  const invalidSource = sourceKeys.some(key => params.has(key) && (!allow.includes(key) || invalidIdentifier(params, key)));
  const hasAward = params.has('award') || params.has('awardRevision');
  const invalidAward = hasAward && (!params.has('award') || !params.has('awardRevision') ||
    params.get('tab') !== 'pay' || params.has('sourceVersion') || params.has('adoptedRef'));
  const hasAllowance = params.has('allowanceId') || params.has('allowanceRevision');
  const invalidAllowance = hasAllowance && (!params.has('allowanceId') || !params.has('allowanceRevision') ||
    params.get('tab') !== 'pay' || hasAward || params.has('sourceVersion') || params.has('adoptedRef'));
  const conflictingSources = params.has('sourceVersion') && params.has('structureVersion');
  if (invalidSource || invalidAward || invalidAllowance || conflictingSources ||
      invalidIdentifier(params, 'selectedRecordId') || invalidIdentifier(params, 'selectedAwardId')) {
    return <Alert severity="warning" action={<Button component={Link} to="/">返回应用首页</Button>}>
      资料链接无效，请从列表重新选择记录。
    </Alert>;
  }
  return children;
}
