import type { Models } from '@chnhcm/api-client';

type Item = Models['ContributionItem'];
type View = Models['ContributionView'];
type Account = { accountId: string; personId: string; month: string };
export function checkAccount(view: View, selected: Account, original?: Pick<Item, 'id' | 'revision'>) {
  if (view.accountId !== selected.accountId || view.personId !== selected.personId || view.month !== selected.month ||
      !Array.isArray(view.items) || view.items.some(item => !item.id || !item.revision || item.accountId !== selected.accountId) ||
      (original && !view.items.some(item => item.id === original.id && item.revision === original.revision))) {
    throw Error('未能核对人员、账户、原月和参缴义务，请重新选择。');
  }
  return view;
}
