export type Reference = { requestId: string; target: string };
type Change = { action: 'claim' | 'release'; ref: Reference; current: () => boolean };
const store = 'pending';

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('chnhcm-worktime-withdrawals', 1);
    let blocked = false;
    request.onblocked = () => {
      blocked = true;
      reject(new Error('撤回进度存储不可用'));
    };
    request.onerror = () => reject(request.error);
    request.onupgradeneeded = () => request.result.createObjectStore(store);
    request.onsuccess = () => {
      if (blocked) request.result.close();
      else resolve(request.result);
    };
  });
}

// The transaction, not a per-tab cache or the arrival of a notification,
// decides ownership. Never authorize a POST on the strength of add.onsuccess.
export async function withdrawalSlot(key: string, change?: Change) {
  const db = await open();
  try {
    return await new Promise<{ prior?: Reference; changed: boolean }>((resolve, reject) => {
      const tx = db.transaction(store, change ? 'readwrite' : 'readonly');
      const entries = tx.objectStore(store);
      const read = entries.getAll(key, 1);
      let prior: Reference | undefined;
      let changed = false;
      tx.onabort = () => reject(tx.error ?? new Error('撤回进度存储失败'));
      tx.oncomplete = () => resolve({ prior, changed });
      read.onsuccess = () => {
        if (read.result.length) {
          const value = read.result[0];
          if (typeof value?.requestId !== 'string' ||
              !/^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/.test(value.requestId) ||
              typeof value.target !== 'string' || !/^[a-f0-9]{64}$/.test(value.target)) {
            tx.abort();
            return;
          }
          prior = { requestId: value.requestId, target: value.target };
        }
        if (!change?.current()) return;
        const { requestId, target } = change.ref;
        if (change.action === 'claim' && !prior) {
          entries.add({ requestId, target }, key);
          changed = true;
        } else if (change.action === 'release' && prior?.requestId === requestId && prior.target === target) {
          entries.delete(key);
          changed = true;
        }
      };
    });
  } finally {
    db.close();
  }
}
