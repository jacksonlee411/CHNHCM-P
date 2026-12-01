import { useState, type ReactNode } from 'react';
import { Box } from '@mui/material';
import { focusObjectField } from './ObjectForm';

/** Editing tabs belong to one draft. Only view navigation changes the route. */
export function useObjectTabs(routeTab: string, editing: boolean, navigate: (tab: string) => void, retainedTab = routeTab) {
  const [draftTab, setDraftTab] = useState(retainedTab);
  const tab = editing ? draftTab : routeTab;
  const select = (value: string) => editing ? setDraftTab(value) : navigate(value);
  const fieldTab = (id: string) => document.getElementById(id)?.closest<HTMLElement>('[data-object-tab]')?.dataset.objectTab;
  const focusField = (id: string, fallbackId: string) => {
    const targetTab = fieldTab(id);
    if (targetTab) select(targetTab);
    focusObjectField(id, fallbackId);
  };
  return { tab, select, start: setDraftTab, fieldTab, focusField };
}

/** Keep panel contents mounted so local disclosure/input state survives tab changes. */
export function ObjectTabPanel({ prefix, value, selected, children, tabbed = true }: {
  prefix: string; value: string; selected: string; children: ReactNode; tabbed?: boolean;
}) {
  return <Box role={tabbed ? 'tabpanel' : undefined} id={tabbed ? `${prefix}-${value}-panel` : undefined}
    aria-labelledby={tabbed ? `${prefix}-${value}-tab` : undefined} data-object-tab={value} hidden={value !== selected}>
    {children}
  </Box>;
}

/** Current-authority views mount only the selected content, keeping each tab's named panel available. */
export function ObjectViewPanels({ prefix, values, selected, children }: {
  prefix: string; values: string[]; selected: string; children: ReactNode;
}) {
  if (values.length < 2) return <>{children}</>;
  return <>{values.map(value => (
    <ObjectTabPanel key={value} prefix={prefix} value={value} selected={selected}>
      {value === selected ? children : null}
    </ObjectTabPanel>
  ))}</>;
}
