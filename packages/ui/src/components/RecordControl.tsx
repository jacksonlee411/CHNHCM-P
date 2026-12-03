import type { ReactNode } from 'react';
import { Box } from '@mui/material';
import './record-control.css';

type RecordControls = { identity: ReactNode; actions: ReactNode; navigation?: ReactNode };

export function RecordControl({ identity, actions, navigation, className = '', actionsFirst = false }: RecordControls & { className?: string; actionsFirst?: boolean }) {
  const actionGroup = <Box className="record-control-actions">{actions}</Box>;
  return <Box className={`record-control ${className}`}>
    <Box className="record-control-main">
      {actionsFirst && actionGroup}
      <Box className="record-control-identity">{identity}</Box>
      {!actionsFirst && actionGroup}
      <Box className="record-control-navigation">{navigation}</Box>
    </Box>
  </Box>;
}

export function RecordPage({ identity, actions, navigation, bodyLabel, ready, busy, notices, children, formActionsAfterBody = false }: RecordControls & {
  bodyLabel: string;
  ready?: boolean;
  busy?: boolean;
  notices?: ReactNode;
  children: ReactNode;
  formActionsAfterBody?: boolean;
}) {
  const controls = <RecordControl identity={identity} actions={actions} navigation={navigation}
    actionsFirst={formActionsAfterBody} className={formActionsAfterBody ? 'record-control-after-form' : ''} />;
  return (
    <div className="standard-page object-page" aria-busy={busy}>
      {!formActionsAfterBody && controls}
      {notices}
      <div className="page-scroll" data-page-scroll data-page-scroll-ready={ready} tabIndex={0} role="region" aria-label={bodyLabel}>
        {children}
      </div>
      {formActionsAfterBody && controls}
    </div>
  );
}
