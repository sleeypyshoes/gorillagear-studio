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
    else if (old.nodeType !== node.nodeType || old.nodeName !== node.nodeName || old.id !== node.id) other(from, old, node, wanted.slice(i + 1));
    else if (node.nodeType === Node.TEXT_NODE) { if (old.data !== node.data) old.data = node.data; } else same(old, node);
  });
  while (from.childNodes.length > wanted.length) from.lastChild.remove();
}

// Something else is wanted here. What has a name and is wanted further on, or is further on already, stays as it is: a frame in it would start again.
function other(from, old, node, next) {
  if (old.id && next.some((n) => n.id === old.id)) { old.before(node); return; }
  const kept = node.id && [...from.children].find((n) => n.id === node.id && n.nodeName === node.nodeName && old.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING);
  if (!kept) { old.replaceWith(node); return; }
  while (kept.previousSibling && old.isConnected) kept.previousSibling.remove();
  same(kept, node);
}

function same(old, node) {
  if (old.id === 'frames') { old.hidden = node.hidden; return; } // sections.js fills it, and a frame that is moved starts again
  if (old.id === 'setframes') return; // part-settings.js fills it
  if (old.id === 'trykit') return; // kit.js fills it
  for (const { name } of [...old.attributes]) if (!node.hasAttribute(name)) old.removeAttribute(name);
  for (const { name, value } of node.attributes) if (old.getAttribute(name) !== value) old.setAttribute(name, value);
  const picked = old.value;
  children(old, node);
  // A menu someone has touched ignores its options' "selected", so set it here.
  if (old.nodeName === 'SELECT') old.value = old === document.activeElement || old.id.startsWith('region-') ? picked : node.value;
}
