import type { Models } from '@chnhcm/api-client';
import type { Principal } from './api';

export type LogPosition = {
  query: Omit<Models['UnifiedHistoryQuery'], 'mode' | 'assignmentId'>;
  focus: string;
  top: number;
  left: number;
  href: string;
  enteredFrom?: string;
};

let positionOwner = '';
const visits = new Map<string, LogPosition>();

export function logPositions(session: Principal) {
  const owner = JSON.stringify([session.instanceId, session.subjectId, session.csrf]);
  if (owner !== positionOwner) {
    visits.clear();
    positionOwner = owner;
  }
  if (visits.size > 150) {
    const oldest = visits.keys().next().value;
    if (oldest) visits.delete(oldest);
  }
  return visits;
}
