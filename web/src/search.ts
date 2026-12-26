type SearchDoc = { title: string; url: string; aliases: string[]; headings: string[]; tags: string[]; path: string; content: string };
type SearchManifest = { version: number; shards: string[]; count: number };
type Match = { doc: SearchDoc; score: number; excerpt: string };
let indexPromise: Promise<SearchDoc[]> | undefined;
const RECENT_KEY = "vaw-search-recents";
const MAX_RECENTS = 5;
function loadRecents(): string[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? "[]");
    return Array.isArray(parsed) ? parsed.filter((value): value is string => typeof value === "string" && value.length > 0).slice(0, MAX_RECENTS) : [];
  } catch { return []; }
}
function saveRecent(query: string): void {
  const trimmed = query.trim();
  if (!trimmed) return;
  const recents = [trimmed, ...loadRecents().filter(value => value.toLocaleLowerCase() !== trimmed.toLocaleLowerCase())].slice(0, MAX_RECENTS);
  try { localStorage.setItem(RECENT_KEY, JSON.stringify(recents)); } catch { /* Recents are best-effort. */ }
}

const normalize = (value: string): string => value.normalize("NFKD").replace(/[\u0300-\u036f]/g, "").toLocaleLowerCase().trim();
function publicURL(value: string, basePath: string): string | null {
  try {
    const url = new URL(value, location.href);
    if (url.origin !== location.origin || !url.pathname.startsWith(basePath)) return null;
    return url.href;
  } catch { return null; }
}
function normalizeDoc(value: unknown, basePath: string): SearchDoc | null {
  if (!value || typeof value !== "object") return null;
  const row = value as Record<string, unknown>;
  if (typeof row.title !== "string" || typeof row.url !== "string" || typeof row.path !== "string") return null;
  const url = publicURL(row.url, basePath);
  if (!url) return null;
  const strings = (field: unknown): string[] => Array.isArray(field) ? field.filter((item): item is string => typeof item === "string") : [];
  return {
    title: row.title, url, path: row.path,
    aliases: strings(row.aliases), headings: strings(row.headings), tags: strings(row.tags),
    content: typeof row.content === "string" ? row.content : "",
  };
}
async function loadIndex(indexURL: string, basePath: string): Promise<SearchDoc[]> {
  if (indexPromise) return indexPromise;
  indexPromise = (async () => {
    const safeIndexURL = publicURL(indexURL, basePath);
    if (!safeIndexURL) throw new Error("invalid search index URL");
    const response = await fetch(safeIndexURL, { headers: { Accept: "application/json" } });
    if (!response.ok) throw new Error("search index unavailable");
    const manifest = await response.json() as SearchManifest;
    if (!Array.isArray(manifest.shards) || manifest.shards.length > 512 || !Number.isInteger(manifest.count) || manifest.count < 0 || manifest.count > 1_000_000) throw new Error("invalid search manifest");
    const shards: SearchDoc[][] = [];
    for (let offset = 0; offset < manifest.shards.length; offset += 4) {
      const batch = manifest.shards.slice(offset, offset + 4);
      const results = await Promise.all(batch.map(async url => {
        const safeShardURL = publicURL(url, basePath);
        if (!safeShardURL) throw new Error("invalid search shard URL");
        const shardResponse = await fetch(safeShardURL, { headers: { Accept: "application/json" } });
        if (!shardResponse.ok) throw new Error("search shard unavailable");
        const data = await shardResponse.json() as unknown[];
        if (!Array.isArray(data)) throw new Error("invalid search shard");
        return data.map(row => normalizeDoc(row, basePath)).filter((row): row is SearchDoc => row !== null);
      }));
      shards.push(...results);
    }
    const documents = shards.flat();
    if (documents.length !== manifest.count) throw new Error("search index count does not match its manifest");
    return documents;
  })();
  try { return await indexPromise; } catch (error) { indexPromise = undefined; throw error; }
}

function editDistance(a: string, b: string, bound: number): number {
  if (Math.abs(a.length - b.length) > bound) return bound + 1;
  let previous = Array.from({ length: b.length + 1 }, (_, i) => i);
  for (let i = 1; i <= a.length; i++) {
    const row = [i]; let minimum = i;
    for (let j = 1; j <= b.length; j++) {
      const value = Math.min(row[j - 1] + 1, previous[j] + 1, previous[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1));
      row[j] = value; minimum = Math.min(minimum, value);
    }
    if (minimum > bound) return bound + 1;
    previous = row;
  }
  return previous[b.length];
}
function score(doc: SearchDoc, query: string, fuzzy: boolean): number {
  const title = normalize(doc.title);
  const aliases = doc.aliases.map(normalize);
  const headings = doc.headings.map(normalize);
  const tags = doc.tags.map(normalize);
  const path = normalize(doc.path);
  const content = normalize(doc.content);
  if (title === query) return 1400;
  if (title.startsWith(query)) return 1200;
  if (aliases.some(alias => alias === query)) return 1100;
  if (aliases.some(alias => alias.startsWith(query))) return 1000;
  if (headings.some(heading => heading.startsWith(query))) return 750;
  if (tags.some(tag => tag.startsWith(query))) return 620;
  if (path.startsWith(query)) return 560;
  if (title.includes(query)) return 500;
  if (aliases.some(alias => alias.includes(query))) return 460;
  if (headings.some(heading => heading.includes(query))) return 380;
  if (content.includes(query)) return 220;
  if (fuzzy && query.length >= 3) {
    const bound = query.length > 7 ? 2 : 1;
    const candidates = [title, ...aliases, ...headings].flatMap(value => value.split(/\s+/));
    if (candidates.some(word => editDistance(query, word, bound) <= bound)) return 140;
  }
  return 0;
}
function excerptFor(doc: SearchDoc, query: string): string {
  const text = doc.content || doc.headings.join(" · ") || doc.path;
  const at = normalize(text).indexOf(query);
  if (at < 0) return text.slice(0, 180);
  const start = Math.max(0, at - 72), end = Math.min(text.length, at + query.length + 110);
  return `${start ? "…" : ""}${text.slice(start, end)}${end < text.length ? "…" : ""}`;
}
function appendHighlight(parent: HTMLElement, text: string, query: string): void {
  const folded = normalize(text), needle = normalize(query);
  const at = folded.indexOf(needle);
  if (!needle || at < 0) { parent.textContent = text; return; }
  parent.append(document.createTextNode(text.slice(0, at)));
  const mark = document.createElement("mark"); mark.textContent = text.slice(at, at + needle.length); parent.append(mark);
  parent.append(document.createTextNode(text.slice(at + needle.length)));
}
function renderResult(doc: SearchDoc, query: string, excerpt: string, index: number): HTMLLIElement {
  const item = document.createElement("li"); item.role = "option"; item.setAttribute("aria-selected", "false"); item.id = `search-result-${index}`; item.className = "search-result"; item.dataset.url = doc.url;
  const title = document.createElement("strong"); appendHighlight(title, doc.title, query);
  const path = document.createElement("span"); path.className = "search-path";
  const folder = doc.path.replace(/\\/g, "/").split("/").slice(0, -1).filter(Boolean).join(" / ");
  path.textContent = folder || "Notes";
  const context = document.createElement("span"); context.className = "search-excerpt"; appendHighlight(context, excerpt, query);
  const tags = document.createElement("span"); tags.className = "search-tags"; tags.textContent = doc.tags.slice(0, 4).map(tag => `#${tag}`).join(" ");
  item.append(title, path, context); if (tags.textContent) item.append(tags);
  return item;
}

export function init(dialog: HTMLDialogElement, input: HTMLInputElement, results: HTMLElement, status: HTMLElement, indexURL: string, fuzzy: boolean, basePath: string): void {
  if (dialog.dataset.searchReady === "true") return;
  dialog.dataset.searchReady = "true";
  let docsPromise: Promise<SearchDoc[]> | undefined;
  let timer = 0;
  let selected = -1;
  let request = 0;
  const render = async (): Promise<void> => {
    const currentRequest = ++request;
    const query = normalize(input.value);
    results.replaceChildren(); selected = -1; input.removeAttribute("aria-activedescendant");
    if (!query) { status.textContent = "Search published notes by title, heading, tag, or content."; showRecents(); return; }
    status.textContent = "Loading the local search index…";
	    let pending: Promise<SearchDoc[]>;
	    try { pending = docsPromise ??= loadIndex(indexURL, basePath); }
	    catch { docsPromise = undefined; if (currentRequest === request && dialog.open) status.textContent = "Search index unavailable. Check the generated site files."; return; }
    let docs: SearchDoc[];
	    try { docs = await pending; }
	    catch { docsPromise = undefined; if (currentRequest === request && dialog.open) status.textContent = "Search index unavailable. Check the generated site files."; return; }
    if (currentRequest !== request || !dialog.open) return;
    const matches = docs.map(doc => ({ doc, score: score(doc, query, fuzzy), excerpt: excerptFor(doc, query) }))
      .filter(match => match.score > 0).sort((a,b) => b.score - a.score || a.doc.title.localeCompare(b.doc.title));
    matches.slice(0, 30).forEach((match, i) => results.append(renderResult(match.doc, query, match.excerpt, i)));
    status.textContent = matches.length ? `${matches.length} result${matches.length === 1 ? "" : "s"}${matches.length > 30 ? "; showing the first 30" : ""}. Use arrow keys to move and Enter to open.` : "No matching notes. Try a title, tag, or another term.";
  };
  input.addEventListener("input", () => { window.clearTimeout(timer); timer = window.setTimeout(() => void render(), 90); });

  function showRecents(): void {
    renderRecents(results, status);
  }
  input.addEventListener("keydown", event => {
    if (event.key !== "Escape" || !dialog.open) return;
    // Search inputs use Escape to clear their value by default. Close the dialog
    // explicitly so the first Escape behaves consistently with the visible hint.
    event.preventDefault();
    event.stopPropagation();
    dialog.close();
  });
  input.addEventListener("keydown", event => {
    const items = [...results.querySelectorAll<HTMLLIElement>(".search-result")];
    if (event.key === "ArrowDown" && items.length) { event.preventDefault(); selected = Math.min(items.length - 1, selected + 1); input.setAttribute("aria-activedescendant", items[selected].id); items.forEach((item, i) => { const active = i === selected; item.classList.toggle("selected", active); item.setAttribute("aria-selected", String(active)); }); items[selected].scrollIntoView({ block: "nearest" }); }
    else if (event.key === "ArrowUp" && items.length) { event.preventDefault(); selected = Math.max(0, selected - 1); input.setAttribute("aria-activedescendant", items[selected].id); items.forEach((item, i) => { const active = i === selected; item.classList.toggle("selected", active); item.setAttribute("aria-selected", String(active)); }); items[selected].scrollIntoView({ block: "nearest" }); }
    else if (event.key === "Enter" && items.length) { event.preventDefault(); saveRecent(input.value); const url = items[Math.max(0, selected)]?.dataset.url; if (url) location.assign(url); }
  });
  results.addEventListener("click", event => {
    const recent = (event.target as Element | null)?.closest<HTMLLIElement>(".search-recent");
    if (recent?.dataset.query) {
      input.value = recent.dataset.query;
      input.focus();
      void render();
      return;
    }
    const item = (event.target as Element | null)?.closest<HTMLLIElement>(".search-result");
    if (item?.dataset.url) { saveRecent(input.value); location.assign(item.dataset.url); }
  });
  dialog.addEventListener("close", () => { ++request; window.clearTimeout(timer); input.value = ""; results.replaceChildren(); status.textContent = ""; input.removeAttribute("aria-activedescendant"); document.querySelector<HTMLButtonElement>(".search-open")?.focus(); });
  void render();
}

export function prefetch(indexURL: string, basePath: string): void {
  void loadIndex(indexURL, basePath).catch(() => undefined);
}

export function renderRecents(results: HTMLElement, status: HTMLElement): void {
  const recents = loadRecents();
  if (!recents.length) return;
  const heading = document.createElement("li");
  heading.className = "search-recents-heading";
  heading.textContent = "Recent searches";
  results.append(heading);
  recents.forEach((recent, i) => {
    const item = document.createElement("li");
    item.role = "option";
    item.setAttribute("aria-selected", "false");
    item.id = `search-recent-${i}`;
    item.className = "search-result search-recent";
    item.dataset.query = recent;
    const title = document.createElement("strong");
    title.textContent = recent;
    item.append(title);
    results.append(item);
  });
  status.textContent = `${recents.length} recent search${recents.length === 1 ? "" : "es"}. Type to search, or pick a recent search.`;
}

(window as any).VawSearch = { init, prefetch, showRecents: renderRecents };
