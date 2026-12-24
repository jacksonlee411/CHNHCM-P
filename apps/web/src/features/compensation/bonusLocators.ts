// The worksheet owns one session slot per operator, cycle and line.
// A successful response retires only its own locator. Keep prior single
// records readable, including those written before action was stored.
export type BonusLocator = { key: string; signature: string; action?: string };

export function bonusRequests(name: string) {
  const raw = sessionStorage.getItem(name);
  const saved: unknown = raw === null ? [] : JSON.parse(raw);
  const rows: BonusLocator[] = Array.isArray(saved) ? saved : [saved];
  if (rows.some(row => !row || typeof row.key !== 'string' || !row.key ||
      typeof row.signature !== 'string' || !row.signature ||
      row.action !== undefined && typeof row.action !== 'string') ||
      new Set(rows.map(row => row.key)).size !== rows.length)
    throw Error('无法核对待查申请，请保留本页记录。');
  return rows;
}

export function storeBonusRequests(name: string, rows: BonusLocator[]) {
  const value = rows.length ? JSON.stringify(rows.length === 1 ? rows[0] : rows) : null;
  try {
    if (value === null) sessionStorage.removeItem(name);
    else sessionStorage.setItem(name, value);
    if (sessionStorage.getItem(name) === value) return;
  } catch { /* Do not issue a command with an unconfirmed locator. */ }
  throw Error('无法保存待查申请，请检查浏览器存储。');
}

export function retireBonusRequest(name: string, prior: BonusLocator) {
  const rows = bonusRequests(name);
  storeBonusRequests(name, rows.filter(item => item.key !== prior.key || item.signature !== prior.signature));
}
