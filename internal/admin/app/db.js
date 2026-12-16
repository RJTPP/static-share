// Keeps what the owner is filling in, photos too, in this browser until it is published.

const open = new Promise((resolve) => {
  const request = indexedDB.open("static-share", 1);
  request.onupgradeneeded = () => request.result.createObjectStore("drafts");
  request.onsuccess = () => resolve(request.result);
  request.onerror = () => resolve(null); // a private window may not have it
});

// run gives what was asked for once it is really stored, and throws when it is not.
async function run(mode, work) {
  const db = await open;
  if (!db) throw new Error("this browser keeps nothing");
  return new Promise((resolve, reject) => {
    const change = db.transaction("drafts", mode);
    const request = work(change.objectStore("drafts"));
    change.oncomplete = () => resolve(request.result);
    change.onabort = change.onerror = () => reject(change.error || new Error("not stored"));
    change.commit?.(); // also when the page is being closed
  });
}

export const saved = (key) => run("readonly", (drafts) => drafts.get(key)).catch(() => undefined);
// save returns whether the draft is safe.
export const save = (key, draft) => run("readwrite", (drafts) => drafts.put(draft, key)).then(() => true, () => false);
export const drop = (key) => run("readwrite", (drafts) => drafts.delete(key)).catch(() => {});
