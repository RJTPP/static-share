// Keeps what the owner is filling in, photos too, in this browser until it is published.

const open = new Promise((resolve) => {
  const request = indexedDB.open("static-share", 1);
  request.onupgradeneeded = () => request.result.createObjectStore("drafts");
  request.onsuccess = () => resolve(request.result);
  request.onerror = () => resolve(null); // a private window may not have it
});

async function run(mode, work) {
  const db = await open;
  if (!db) return undefined;
  return new Promise((resolve) => {
    const request = work(db.transaction("drafts", mode).objectStore("drafts"));
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => resolve(undefined);
  });
}

export const saved = (key) => run("readonly", (drafts) => drafts.get(key));
export const save = (key, draft) => run("readwrite", (drafts) => drafts.put(draft, key));
export const drop = (key) => run("readwrite", (drafts) => drafts.delete(key));
