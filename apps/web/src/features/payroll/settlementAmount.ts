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

// 输入辅助只更换单位。保留符号，范围及可接受的取值由服务端判定。
export function hundredths(text: string, label: string): number {
  const match = /^([+-]?)(\d+)(?:\.(\d{1,2}))?$/.exec(text.trim());
  if (!match) throw Error(label + '请输入整数或至多两位小数');
  const result = Number(match[1] + match[2] + (match[3] ?? '').padEnd(2, '0'));
  if (!Number.isSafeInteger(result)) throw Error(label + '超出可精确输入的范围');
  return result;
}
