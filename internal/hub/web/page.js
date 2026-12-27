// Small helpers for drawing the page.

const entity = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
export const esc = (text) => String(text ?? '').replace(/[&<>"']/g, (c) => entity[c]);

/** Goes to an address that Studio gave because it couldn't open it in a window: another of its pages, or a folder in an iPhone's Files app. */
export function visit(url) {
  if (!/^(http:\/\/|\/(?!\/)|shareddocuments:\/\/\/)/.test(url)) throw new Error('That address wasn’t understood.');
  location.assign(url);
}

// Changes the page to match html and leaves everything else alone, so typing,
// focus and moving parts survive an update.
export function draw(el, html) {
  const next = document.createElement(el.tagName);
  next.innerHTML = html;
  children(el, next);
}

function children(from, to) {
  const wanted = [...to.childNodes];
  wanted.forEach((node, i) => {
    const old = from.childNodes[i];
    if (!old) from.append(node);
    else if (old.nodeType !== node.nodeType || old.nodeName !== node.nodeName || old.id !== node.id) old.replaceWith(node);
    else if (node.nodeType === Node.TEXT_NODE) { if (old.data !== node.data) old.data = node.data; } else same(old, node);
  });
  while (from.childNodes.length > wanted.length) from.lastChild.remove();
}

function same(old, node) {
  if (old.id === 'frames') { old.hidden = node.hidden; return; } // sections.js fills it, and a frame that is moved starts again
  if (old.id === 'trykit') return; // kit.js fills it
  for (const { name } of [...old.attributes]) if (!node.hasAttribute(name)) old.removeAttribute(name);
  for (const { name, value } of node.attributes) if (old.getAttribute(name) !== value) old.setAttribute(name, value);
  const picked = old.value;
  children(old, node);
  // A menu someone has touched ignores its options' "selected", so set it here.
  if (old.nodeName === 'SELECT') old.value = old === document.activeElement || old.id.startsWith('region-') ? picked : node.value;
}
