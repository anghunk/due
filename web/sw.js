const paths = assets.map((x) => new URL(x, self.registration.scope).href);
self.oninstall = (e) =>
  e.waitUntil(
    (async () => {
      const cache = await caches.open(version);
      await Promise.all(
        paths.map(async (url) => {
          const response = await fetch(url, {
            cache: "reload",
            redirect: "error",
          });
          if (!response.ok) throw Error("下载失败");
          const digest = await crypto.subtle.digest(
            "SHA-256",
            await response.clone().arrayBuffer(),
          );
          const hex = Array.from(new Uint8Array(digest), (n) =>
            n.toString(16).padStart(2, "0"),
          ).join("");
          if (hex !== hashes[new URL(url).pathname.split("/").pop()])
            throw Error("版本不匹配");
          await cache.put(url, response);
        }),
      );
    })(),
  );
self.onactivate = (e) =>
  e.waitUntil(
    (async () => {
      await self.clients.claim();
      for (const k of await caches.keys())
        if (/^due-[a-f0-9]{16}$/.test(k) && k !== version)
          await caches.delete(k);
    })(),
  );
self.onfetch = (e) => {
  if (e.request.method !== "GET" || e.request.headers.has("Authorization"))
    return;
  const request = new URL(e.request.url);
  request.hash = "";
  if (request.origin !== location.origin) return;
  const url =
    request.pathname === new URL(self.registration.scope).pathname
      ? new URL("index.html", self.registration.scope).href
      : request.href;
  if (paths.includes(url))
    e.respondWith(
      caches
        .open(version)
        .then(async (c) => (await c.match(url)) || fetch(e.request)),
    );
};
