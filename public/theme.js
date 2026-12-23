// Run before the first paint even when the browser ignores blocking="render" on modules.
try {
  if (localStorage.getItem('cairn.theme') === 'dark') {
    document.documentElement.classList.add('night')
    document.querySelector('meta[name=theme-color]')?.setAttribute('content', '#171a29')
  }
} catch {
  // Storage may be disabled.
}
