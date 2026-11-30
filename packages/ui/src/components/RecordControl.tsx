import type { ReactNode } from 'react';
import { Box } from '@mui/material';
import './record-control.css';

type RecordControls = { identity: ReactNode; actions: ReactNode; navigation?: ReactNode };

export function RecordControl({ identity, actions, navigation, className = '' }: RecordControls & { className?: string }) {
  return <Box className={`record-control ${className}`}>
    <Box className="record-control-main">
      <Box className="record-control-identity">{identity}</Box>
      <Box className="record-control-actions">{actions}</Box>
      <Box className="record-control-navigation">{navigation}</Box>
    </Box>
  </Box>;
}

export function RecordPage({ identity, actions, navigation, bodyLabel, ready, busy, notices, children }: RecordControls & {
  bodyLabel: string;
  ready?: boolean;
  busy?: boolean;
  notices?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="standard-page object-page" aria-busy={busy}>
      <RecordControl identity={identity} actions={actions} navigation={navigation} />
      {notices}
      <div className="page-scroll" data-page-scroll data-page-scroll-ready={ready} tabIndex={0} role="region" aria-label={bodyLabel}>
        {children}
      </div>
    </div>
  );
}
