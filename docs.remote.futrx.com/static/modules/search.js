const escapeHtml = (value) => String(value)
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;");

// Match a specific section before a passing mention in a long reference page.
export const searchDocs = (index, query) => {
  const phrase = query.trim().toLowerCase().replace(/\?$/, "");
  if (!phrase) return [];
  const terms = phrase.split(/\s+/).filter(term => !/^(a|an|the|to|do|how|i|in|my)$/.test(term));
  if (!terms.length) return [];
  const score = (text) => {
    const value = text.toLowerCase();
    if (value === phrase) return 100;
    if (value.startsWith(phrase)) return 90;
    if (value.includes(phrase)) return 80;
    const words = value.split(/[^a-z0-9._-]+/);
    const matched = terms.filter(term => words.some(word => word.startsWith(term))).length;
    return matched === terms.length ? 55 : 25 * matched / terms.length;
  };

  return index.map(entry => {
    const title = score(entry.title);
    const section = entry.headings.reduce((best, item) => {
      const value = score(item.text || item);
      return value > best.score ? { ...item, score: value } : best;
    }, { score: 0 });
    const text = (entry.title + " " + entry.content).toLowerCase();
    const coverage = terms.filter(term => text.includes(term)).length / terms.length;
    const guide = /^\/(?:user-guide|overview)\//.test(entry.url);
    const weight = Math.max(title * 1.15, section.score) + coverage * 20 + (guide ? 10 : 0);
    const jump = section.id && section.score >= 55 && section.score > title;
    return {
      ...entry,
      score: coverage || title || section.score ? weight : 0,
      url: jump ? entry.url + "#" + section.id : entry.url,
      title: jump ? section.text : entry.title,
      description: jump ? entry.title : entry.description,
    };
  }).filter(result => result.score > 0)
    .sort((left, right) => right.score - left.score)
    .slice(0, 8);
};

class DocumentationSearch {
  #activeResult = 0;
  #dialog;
  #index;
  #input;
  #results;

  constructor() {
    this.#dialog = document.querySelector("[data-search-dialog]");
    this.#input = document.querySelector("[data-search-input]");
    this.#results = document.querySelector("[data-search-results]");
  }

  initialize() {
    if (!this.#dialog || !this.#input || !this.#results) return;

    const trigger = document.querySelector("[data-search-open]");
    const shortcut = trigger?.querySelector("kbd");
    if (shortcut && !/Mac|iPhone|iPad/.test(navigator.platform)) shortcut.textContent = "Ctrl K";
    trigger?.addEventListener("click", () => this.#open());
    document.querySelector("[data-search-close]")?.addEventListener("click", () => this.#close());
    this.#dialog.addEventListener("click", (event) => {
      if (event.target === this.#dialog) this.#close();
    });
    this.#input.addEventListener("input", () => this.#renderResults());
    this.#input.addEventListener("keydown", (event) => this.#handleResultNavigation(event));
    document.addEventListener("keydown", (event) => this.#handleShortcut(event));
  }

  async #loadIndex() {
    if (!this.#index) {
      this.#index = fetch("/search-index.json").then(response => {
        if (!response.ok) throw new Error("Search is unavailable");
        return response.json();
      }).catch(() => {
        this.#index = null;
        this.#results.innerHTML = "<p>Search couldn’t load. Check your connection and try again.</p>";
        return null;
      });
    }
    return this.#index;
  }

  async #open() {
    if (!this.#dialog.open) this.#dialog.showModal();
    this.#input.focus();
    await this.#loadIndex();
  }

  #close() {
    this.#dialog.close();
  }

  #handleShortcut(event) {
    if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "k") return;
    event.preventDefault();
    this.#open();
  }

  #handleResultNavigation(event) {
    const items = [...this.#results.querySelectorAll(".search-result")];
    if (!items.length) return;

    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const direction = event.key === "ArrowDown" ? 1 : -1;
      this.#activeResult = (this.#activeResult + direction + items.length) % items.length;
      items.forEach((item, index) => item.classList.toggle("is-active", index === this.#activeResult));
      items[this.#activeResult].scrollIntoView({ block: "nearest" });
    }

    if (event.key === "Enter") {
      event.preventDefault();
      items[this.#activeResult].click();
    }
  }

  async #renderResults() {
    const rawQuery = this.#input.value.trim();
    const query = rawQuery.toLowerCase();

    if (!query) {
      this.#results.innerHTML = "<p>Start typing to search all documentation.</p>";
      return;
    }

    const index = await this.#loadIndex();
    if (!index || rawQuery !== this.#input.value.trim()) return;
    const matches = searchDocs(index, query);

    this.#activeResult = 0;
    this.#results.innerHTML = matches.length
      ? matches.map((entry, index) => this.#resultTemplate(entry, index)).join("")
      : `<div class="search-empty"><strong>No results for “${escapeHtml(rawQuery)}”</strong><span>Try a broader word or phrase.</span></div>`;
  }

  #resultTemplate(entry, index) {
    const activeClass = index === 0 ? " is-active" : "";
    return `<a class="search-result${activeClass}" href="${escapeHtml(entry.url)}"><strong>${escapeHtml(entry.title)}</strong><span>${escapeHtml(entry.description)}</span></a>`;
  }
}

export const initializeSearch = () => {
  new DocumentationSearch().initialize();
};
