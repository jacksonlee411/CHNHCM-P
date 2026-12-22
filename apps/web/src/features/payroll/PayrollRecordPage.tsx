import type { ComponentProps } from 'react';
import { Stack } from '@mui/material';
import { RecordPage } from '@chnhcm/ui';

// Keep new payroll inquiries and editors aligned with the settlement body.
export function PayrollRecordPage({ children, ...page }: ComponentProps<typeof RecordPage>) {
  return <RecordPage {...page}>
    <Stack spacing={2} sx={{ p: 2, mx: 'auto', maxWidth: 1260, overflowWrap: 'anywhere' }}>
      {children}
    </Stack>
  </RecordPage>;
}
