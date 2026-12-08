import type { Models } from '@chnhcm/api-client';
import { ObjectDetailField } from '@chnhcm/ui';
import { Link } from 'react-router-dom';
import { rememberDetailOpener } from '../../shared/navigation';
import { adoptedOfferURL } from '../hire/jobLinks';
import { money, moneyUnit } from './rates';

export function quoteMoney(amount: string, currency: string, frequency: string, signed = false) {
  const sign = signed && !amount.startsWith('-') && /[1-9]/.test(amount) ? '+' : '';
  return sign + money(amount) + ' ' + (moneyUnit(currency, frequency) || currency + '/' + frequency);
}

export function AwardOfferFacts({ offer, returnTo }: { offer: Models['AwardOffer']; returnTo?: string }) {
  const { quote, confirmation, source } = offer;
  return (
    <>
      <ObjectDetailField label="已接受录用报价">
        {quote ? quoteMoney(quote.amount, quote.currency, quote.frequency) : '该接受修订未登记结构化报价'}
      </ObjectDetailField>
      {returnTo && (
        <ObjectDetailField label="录用原件">
          <Link id="award-accepted-offer" to={adoptedOfferURL(source.offerId, source.acceptedRevision, returnTo)}
            state={{fromAward: true}} onClick={rememberDetailOpener}>查看接受时的录用</Link>
        </ObjectDetailField>
      )}
      {returnTo && confirmation && (
        <>
          {confirmation.difference && quote && (
            <ObjectDetailField label="核定与报价差额">{quoteMoney(confirmation.difference, quote.currency, quote.frequency, true)}</ObjectDetailField>
          )}
          <ObjectDetailField label="差异确认人">{confirmation.operator}</ObjectDetailField>
          <ObjectDetailField label="差异确认理由">{confirmation.reason}</ObjectDetailField>
        </>
      )}
    </>
  );
}
