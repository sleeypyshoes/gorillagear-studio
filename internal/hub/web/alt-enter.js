/** Alt+Enter turns full screen on and off, wherever the page is and whatever has the focus. It comes before the page's other keys
    and presses nothing: not the button that has the focus, nor a new line where something is typed. */
export function altEnter(full) {
  addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || !e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    if (!e.repeat) full();
  }, true);
}
