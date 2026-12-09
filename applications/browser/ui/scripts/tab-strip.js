export function hostOf(url) {
  try { return new URL(url).host.replace(/^www\./, ''); } catch { return url; }
}

function tabIcon(page) {
  if (page.favicon) {
    const image = document.createElement('img');
    image.src = page.favicon;
    image.alt = '';
    image.onerror = () => image.replaceWith(tabIcon({}));
    return image;
  }
  const dot = document.createElement('span');
  dot.className = 'dot';
  dot.innerHTML = '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/></svg>';
  return dot;
}

export function createTabStrip(list, select, closeTab) {
  const tabRows = new Map();

  function createTabRow(id) {
    const row = document.createElement('div');
    const tab = document.createElement('button');
    tab.type = 'button';
    tab.role = 'tab';
    tab.className = 'title';
    tab.onclick = () => select(id);

    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'icon close';
    close.innerHTML = '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>';
    close.onclick = () => closeTab(id);
    row.append(tabIcon({}), tab, close);
    return { row, tab, close, favicon: '' };
  }

  return function renderTabs(pages, active) {
    const current = new Set(pages.map(page => page.id));
    for (const [id, { row }] of tabRows) {
      if (current.has(id)) continue;
      row.remove();
      tabRows.delete(id);
    }
    // Keep buttons mounted during focus changes and tab updates. Replacing a
    // pressed button before pointerup prevents the browser from firing click.
    let next = list.firstElementChild;
    for (const page of pages) {
      let entry = tabRows.get(page.id);
      if (!entry) {
        entry = createTabRow(page.id);
        tabRows.set(page.id, entry);
      }
      const { row, tab, close } = entry;
      const selected = page.id === active;
      row.className = selected ? 'tab active' : 'tab';
      tab.ariaSelected = String(selected);
      const title = page.url === 'about:blank' ? 'New tab' : page.title || hostOf(page.url);
      if (tab.textContent !== title) {
        tab.textContent = title;
        tab.title = title;
        close.ariaLabel = 'Close ' + title;
      }
      const favicon = page.favicon || '';
      if (entry.favicon !== favicon) {
        entry.favicon = favicon;
        row.firstElementChild.replaceWith(tabIcon(page));
      }
      if (row !== next) list.insertBefore(row, next);
      next = row.nextElementSibling;
    }
  };
}
