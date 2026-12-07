// Asks for the page's first data while the page's script still loads; src/lib/preload.ts takes the answer. The
// storage key and the header are those of src/lib/session.store.ts.
;(() => {
  const secret = localStorage.getItem("lo_session")
  if (secret === null) {
    return
  }

  window.loPreload = fetch(`/api/preload?path=${encodeURIComponent(location.pathname)}`, {
    headers: { "X-Lo-Session": secret },
  })
    .then((res) => (res.ok ? res.text() : null))
    .catch(() => null)
})()
