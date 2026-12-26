// WebDAV GETs must reach the origin even if the provider allows caching.
const nativeFetch = window.fetch.bind(window);
window.fetch = (resource, options) => {
  if (options?.headers?.has?.("Authorization"))
    options = { ...options, cache: "no-store" };
  return nativeFetch(resource, options);
};
let db, releaseLock;
const channel =
  typeof BroadcastChannel === "function" ? new BroadcastChannel("due-1") : null;
channel?.addEventListener("message", () => window.dueRefresh?.());
const openDB = () =>
  new Promise((resolve, reject) => {
    if (db) return resolve(db);
    const req = indexedDB.open("due", 1);
    req.onupgradeneeded = () => req.result.createObjectStore("journal");
    req.onerror = req.onblocked = () =>
      reject(Error("请检查存储权限，或关闭其他旧标签后重试"));
    req.onsuccess = () => {
      db = req.result;
      db.onversionchange = () => {
        db.close();
        db = null;
        window.dueFailure?.("数据库已升级，请重新打开");
      };
      resolve(db);
    };
  });
async function journal(mode, update) {
  const d = await openDB();
  return new Promise((resolve, reject) => {
    const tx = d.transaction("journal", mode),
      store = tx.objectStore("journal");
    let result;
    tx.oncomplete = () => resolve(result);
    tx.onabort = () => reject(Error("写入失败，请检查空间或重新打开"));
    update(
      store,
      (v) => (result = v),
      (err) => {
        reject(Error(err));
        tx.abort();
      },
    );
  });
}
const ops = {
  read: () =>
    journal(
      "readonly",
      (s, done) =>
        (s.get("state").onsuccess = (e) => done(e.target.result?.raw || "")),
    ),
  async save(raw, revision, token) {
    await journal("readwrite", (s, done, fail) => {
      const old = s.get("state"),
        lock = s.get("lease");
      lock.onsuccess = () => {
        if ((old.result?.rev || 0) !== revision)
          return fail("本机数据已变化，请重新核对后保存");
        if (
          token &&
          (lock.result?.id !== token || lock.result.until < Date.now())
        )
          return fail("同步锁已失效，请重试");
        s.put({ rev: revision + 1, raw }, "state");
      };
    });
    channel?.postMessage(1);
    if (revision === 1)
      navigator.storage
        ?.persist?.()
        .then((ok) => {
          if (!ok) window.dueFailure?.("浏览器可能回收本机数据，请定期导出");
        })
        .catch(() => {});
  },
  async lock(id) {
    if (navigator.locks)
      return new Promise((ok, no) =>
        navigator.locks
          .request("due-sync", { ifAvailable: true }, (lock) => {
            if (!lock) return no(Error("另一标签正在同步"));
            return new Promise((end) => {
              releaseLock = end;
              ok("");
            });
          })
          .catch(no),
      );
    await journal(
      "readwrite",
      (s, done, fail) =>
        (s.get("lease").onsuccess = (e) => {
          const l = e.target.result;
          if (l && l.until > Date.now()) return fail("另一标签正在同步");
          s.put({ id, until: Date.now() + 180000 }, "lease");
        }),
    );
    return id;
  },
  async unlock(id) {
    if (releaseLock) {
      releaseLock();
      releaseLock = null;
    } else
      await journal(
        "readwrite",
        (s) =>
          (s.get("lease").onsuccess = (e) => {
            if (e.target.result?.id === id) s.delete("lease");
          }),
      );
  },
  async pick() {
    const f = await new Promise((resolve) => {
      const input = document.createElement("input");
      input.type = "file";
      input.accept = ".due,.json";
      input.oncancel = () => resolve();
      input.onchange = () => resolve(input.files[0]);
      input.click();
    });
    if (!f) return "";
    if (f.size > 33554432) throw Error("文件超过 32 MiB");
    return new TextDecoder("utf-8", { fatal: true }).decode(
      await f.arrayBuffer(),
    );
  },
  async export(name, raw) {
    const a = document.createElement("a");
    a.download = name;
    a.href = URL.createObjectURL(new Blob([raw]));
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 30000);
    return "已触发下载，请确认文件已保存";
  },
  async cache() {
    if (!navigator.serviceWorker)
      throw Error("当前来源无法离线缓存，请使用 HTTPS");
    const reg = await navigator.serviceWorker.register("sw.js");
    reg.onupdatefound = () => {
      const w = reg.installing;
      w.onstatechange = () => {
        if (w.state === "installed" && navigator.serviceWorker.controller)
          window.dueFailure?.("更新已准备，关闭所有标签后重开生效");
      };
    };
    await Promise.race([
      navigator.serviceWorker.ready,
      new Promise((_, no) =>
        setTimeout(() => no(Error("缓存未完成，联网后请重试")), 30000),
      ),
    ]);
    return "已可离线打开";
  },
};
window.dueCall = (cb, op, ...args) =>
  ops[op](...args).then(
    (v) => cb(v || "", ""),
    (e) => cb("", e.message),
  );
window.dueDay = () => {
  const d = new Date();
  return [
    d.getFullYear(),
    String(d.getMonth() + 1).padStart(2, "0"),
    String(d.getDate()).padStart(2, "0"),
  ].join("-");
};
document.addEventListener("visibilitychange", () =>
  window.dueActive?.(!document.hidden),
);
for (const ev of ["online", "offline"])
  window.addEventListener(ev, () => window.dueActive?.(!document.hidden));
