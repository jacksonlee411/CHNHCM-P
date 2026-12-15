// Only format signed integer cents returned by the authority. Splitting the
// digits before adding separators avoids rounding near MAX_SAFE_INTEGER.
export function amountInput(value: number) {
  if (!Number.isSafeInteger(value)) return '';
  const digits = String(Math.abs(value)).padStart(3, '0');
  return (value < 0 ? '-' : '') + digits.slice(0, -2) + '.' + digits.slice(-2);
}

export function cents(value: number) {
  const amount = amountInput(value);
  if (!amount) return '金额待核';
  const [whole, fraction] = amount.split('.');
  return whole.replace(/\B(?=(\d{3})+(?!\d))/g, ',') + '.' + fraction;
}

export function yuan(value: number) {
  return Number.isSafeInteger(value) ? cents(value) + ' 元' : '金额待核';
}
