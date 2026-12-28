// Web pages that open apart from Studio. Studio's own window is an Edge or Chrome window, which would open them in itself: from
// there they go to the browser that this machine opens links with. A page in a browser opens them as any page does.
let send = null;

const open = async (url) => {
  try { await send('/api/link', { url }); } catch { window.open(url, '_blank', 'noopener'); }
};

/** Whether links go to the person's own browser, which the parts in frames are told too. */
export const linksOut = () => !!send;

/** Once, in Studio's own window on the machine it is on. */
export function sendLinksOut(call) {
  if (send) return;
  send = call;
  document.addEventListener('click', (e) => {
    const a = e.target.closest?.('a[target=_blank]');
    if (!a || e.defaultPrevented || !/^https?:$/.test(a.protocol)) return;
    e.preventDefault();
    open(a.href);
  });
  addEventListener('message', (e) => { // one of the parts, whose links are the same (in-studio.js)
    if (e.data?.type !== 'studio-link' || !/^https?:\/\//.test(e.data.url)) return;
    const frame = [...document.querySelectorAll('iframe[name=studio]')].find((f) => f.contentWindow === e.source);
    if (frame && new URL(frame.src).origin === e.origin) open(e.data.url);
  });
}
