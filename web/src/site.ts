type SearchModule = { init(dialog: HTMLDialogElement, input: HTMLInputElement, results: HTMLElement, status: HTMLElement, indexURL: string, fuzzy: boolean, basePath: string): void; prefetch(indexURL: string, basePath: string): void; showRecents(results: HTMLElement, status: HTMLElement): void };
type GraphModule = { init(root: HTMLElement, dataURL: string, basePath: string): Promise<void> };
type DiagramModule = { init(root: ParentNode, mermaidEnabled: boolean, mathEnabled: boolean): Promise<void> };
declare global {
  interface Window {
    VawSearch?: SearchModule;
    VawGraph?: GraphModule;
    VawDiagrams?: DiagramModule;
  }
}

export {};

const root = document.documentElement;
const body = document.body;
root.classList.add("js");

function storageGet(key: string): string | null {
  try { return localStorage.getItem(key); } catch { return null; }
}
function storageSet(key: string, value: string): void {
  try { localStorage.setItem(key, value); } catch { /* Per-page behavior still works without storage. */ }
}
function loadScript<T>(url: string, globalName: string): Promise<T> {
  const existing = document.querySelector<HTMLScriptElement>(`script[data-vaw-module="${globalName}"]`);
  if (existing) {
    if ((window as any)[globalName]) return Promise.resolve((window as any)[globalName] as T);
    return new Promise((resolve, reject) => { existing.addEventListener("load", () => resolve((window as any)[globalName] as T), { once: true }); existing.addEventListener("error", () => reject(new Error("module failed to load")), { once: true }); });
  }
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = url;
    script.defer = true;
    script.dataset.vawModule = globalName;
    script.onload = () => resolve((window as any)[globalName] as T);
    script.onerror = () => reject(new Error("module failed to load"));
    document.head.append(script);
  });
}

const configuredTheme = root.dataset.theme ?? "system";
const preferredTheme = storageGet("vaw-theme");
root.dataset.theme = preferredTheme === "light" || preferredTheme === "dark"
  ? preferredTheme
  : configuredTheme === "light" || configuredTheme === "dark"
    ? configuredTheme
    : matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
document.querySelector<HTMLButtonElement>(".theme-toggle")?.addEventListener("click", () => {
  root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
  storageSet("vaw-theme", root.dataset.theme);
  document.dispatchEvent(new Event("vaw:themechange"));
  const button = document.querySelector<HTMLButtonElement>(".theme-toggle");
  if (button) {
    const next = root.dataset.theme === "dark" ? "light" : "dark";
    button.setAttribute("aria-label", `Switch to ${next} theme`);
    button.title = `Switch to ${next} theme`;
    const icon = button.querySelector<HTMLElement>("[aria-hidden]");
    if (icon) icon.textContent = root.dataset.theme === "dark" ? "☼" : "☾";
  }
});
const themeButton = document.querySelector<HTMLButtonElement>(".theme-toggle");
if (themeButton) {
  const next = root.dataset.theme === "dark" ? "light" : "dark";
  themeButton.setAttribute("aria-label", `Switch to ${next} theme`);
  themeButton.title = `Switch to ${next} theme`;
  const icon = themeButton.querySelector<HTMLElement>("[aria-hidden]");
  if (icon) icon.textContent = root.dataset.theme === "dark" ? "☼" : "☾";
}

const menuButton = document.querySelector<HTMLButtonElement>(".menu-toggle");
const explorer = document.querySelector<HTMLElement>(".explorer");
const mobileLayout = matchMedia("(max-width: 860px)");
const explorerHeading = explorer?.querySelector<HTMLElement>(".panel-heading");
const collapseKey = "vaw-explorer-collapsed";
let collapseButton: HTMLButtonElement | undefined;
if (explorerHeading && explorer) {
  collapseButton = document.createElement("button");
  collapseButton.type = "button";
  collapseButton.className = "explorer-collapse";
  collapseButton.setAttribute("aria-controls", "explorer");
  collapseButton.addEventListener("click", () => {
    const collapsed = !body.classList.contains("explorer-collapsed");
    body.classList.toggle("explorer-collapsed", collapsed);
    storageSet(collapseKey, String(collapsed));
    syncExplorer();
  });
  explorerHeading.append(collapseButton);
  if (storageGet(collapseKey) === "true" && !mobileLayout.matches) body.classList.add("explorer-collapsed");
}
const folderKey = "vaw-folder-state";
function storedFolderStates(): Record<string, boolean> {
  try {
    const parsed = JSON.parse(storageGet(folderKey) ?? "{}");
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed as Record<string, boolean> : {};
  } catch { return {}; }
}
const folders = storedFolderStates();
document.querySelectorAll<HTMLDetailsElement>(".file-tree details[data-folder-key]").forEach(folder => {
  const key = folder.dataset.folderKey;
  if (key && typeof folders[key] === "boolean") folder.open = folders[key];
  folder.addEventListener("toggle", () => {
    if (!key) return;
    folders[key] = folder.open;
    storageSet(folderKey, JSON.stringify(folders));
  });
});
function syncExplorer(): void {
  const hadFocus = !!explorer?.contains(document.activeElement);
  if (!mobileLayout.matches) body.classList.remove("drawer-open");
  const open = mobileLayout.matches && body.classList.contains("drawer-open");
  if (explorer) explorer.inert = mobileLayout.matches && !open;
  menuButton?.setAttribute("aria-expanded", String(open));
  menuButton?.setAttribute("aria-label", open ? "Close note explorer" : "Open note explorer");
  const collapsed = !mobileLayout.matches && body.classList.contains("explorer-collapsed");
  if (collapseButton) {
    collapseButton.hidden = mobileLayout.matches;
    collapseButton.setAttribute("aria-expanded", String(!collapsed));
    collapseButton.setAttribute("aria-label", collapsed ? "Expand note explorer" : "Collapse note explorer");
    collapseButton.title = collapsed ? "Expand explorer" : "Collapse explorer";
    collapseButton.textContent = "☰";
  }
  if (mobileLayout.matches && !open && hadFocus) menuButton?.focus();
}
function closeExplorer(): void {
  const hadFocus = !!explorer?.contains(document.activeElement);
  body.classList.remove("drawer-open");
  syncExplorer();
  if (hadFocus) menuButton?.focus();
}
syncExplorer();
mobileLayout.addEventListener("change", () => {
  // Never carry an open drawer across a breakpoint transition.
  body.classList.remove("drawer-open");
  syncExplorer();
});
menuButton?.addEventListener("click", () => {
  body.classList.toggle("drawer-open", !body.classList.contains("drawer-open"));
  syncExplorer();
});
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && body.classList.contains("drawer-open")) closeExplorer();
});
document.addEventListener("pointerdown", event => {
  if (body.classList.contains("drawer-open") && explorer && !explorer.contains(event.target as Node) && !menuButton?.contains(event.target as Node)) closeExplorer();
});
document.querySelectorAll(".explorer a").forEach(link => link.addEventListener("click", closeExplorer));

const searchButton = document.querySelector<HTMLButtonElement>(".search-open");
const searchDialog = document.querySelector<HTMLDialogElement>("#search-dialog");
const searchInput = document.querySelector<HTMLInputElement>("#search-input");
const searchResults = document.querySelector<HTMLElement>("#search-results");
const searchStatus = document.querySelector<HTMLElement>("#search-status");
searchDialog?.addEventListener("keydown", event => {
  if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    searchDialog.close();
    searchButton?.focus();
  }
}, { capture: true });
searchDialog?.addEventListener("click", event => {
  if (event.target !== searchDialog) return;
  const bounds = searchDialog.getBoundingClientRect();
  if (event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom) {
    searchDialog.close();
    searchButton?.focus();
  }
});
let searchLoad: Promise<SearchModule> | undefined;
async function loadSearchModule(): Promise<SearchModule> {
  if (!searchLoad) {
    const script = body.dataset.searchScript;
    if (!script) throw new Error("search script unavailable");
    searchLoad = loadScript<SearchModule>(script, "VawSearch");
  }
  return searchLoad;
}
async function warmSearch(): Promise<void> {
  try {
    const module = await loadSearchModule();
    module.prefetch(body.dataset.searchIndex ?? "", body.dataset.basePath ?? "/");
  } catch { /* Prefetch is best-effort; opening search reports failures. */ }
}
async function openSearch(): Promise<void> {
  if (!searchDialog || !searchInput || !searchResults || !searchStatus) return;
  if (!searchDialog.open) searchDialog.showModal();
  try {
    const module = await loadSearchModule();
    module.init(searchDialog, searchInput, searchResults, searchStatus, body.dataset.searchIndex ?? "", body.dataset.searchFuzzy === "true", body.dataset.basePath ?? "/");
    // init is a no-op after the first open, so show the saved history again.
    if (searchInput.value.trim() === "") { searchResults.replaceChildren(); module.showRecents(searchResults, searchStatus); }
  } catch { searchLoad = undefined; searchStatus.textContent = "Search could not be loaded. Try again after refreshing this page."; }
}
// Warm the module on hover/focus so the first search has no wait. The
// promise is shared with openSearch, so this costs nothing extra.
searchButton?.addEventListener("pointerenter", () => { void warmSearch(); });
searchButton?.addEventListener("focus", () => { void warmSearch(); });
searchButton?.addEventListener("click", () => void openSearch());
document.addEventListener("keydown", event => {
  if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return;
  const target = event.target as HTMLElement | null;
  if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.tagName === "SELECT" || target.isContentEditable)) return;
  if (event.key.toLowerCase() === "k") { event.preventDefault(); void openSearch(); return; }
  const targets: Record<string, string | undefined> = {
    "1": body.dataset.browseUrl,
    "2": body.dataset.graphPageUrl,
    "3": body.dataset.tagsUrl,
  };
  const url = targets[event.key];
  if (url && !(event.key === "3" && !document.querySelector(".site-links a[href*='tags'], .mobile-site-links a[href*='tags'], .mobile-standalone-links a[href*='tags']"))) { event.preventDefault(); location.assign(url); }
});

document.querySelectorAll<HTMLElement>(".graph-stage[data-graph-url]").forEach(stage => {
  const load = () => {
    const script = body.dataset.graphScript;
    if (!script) return;
    const status = stage.querySelector<HTMLElement>(".graph-status"); if (status) status.textContent = "Loading graph…";
    void loadScript<GraphModule>(script, "VawGraph").then(module => module.init(stage, stage.dataset.graphUrl ?? "", body.dataset.basePath ?? "/")).catch(error => {
      console.error("vaw: global graph failed to initialize", error);
      if (status) status.textContent = "The graph could not be loaded.";
    });
  };
  if ("IntersectionObserver" in window) new IntersectionObserver((entries, observer) => { if (entries.some(entry => entry.isIntersecting)) { observer.disconnect(); load(); } }).observe(stage);
  else load();
});
document.querySelectorAll<HTMLElement>(".local-graph[data-graph-url]").forEach(stage => {
  const load = () => {
    const script = body.dataset.graphScript;
    if (!script) return;
    const status = stage.querySelector<HTMLElement>(".graph-status"); if (status) status.textContent = "Loading graph…";
    void loadScript<GraphModule>(script, "VawGraph").then(module => module.init(stage, stage.dataset.graphUrl ?? "", body.dataset.basePath ?? "/")).catch(error => {
      console.error("vaw: local graph failed to initialize", error);
      if (status) status.textContent = "The local graph could not be loaded.";
    });
  };
  if ("IntersectionObserver" in window) new IntersectionObserver((entries, observer) => { if (entries.some(entry => entry.isIntersecting)) { observer.disconnect(); load(); } }).observe(stage);
  else load();
});

const graphDialog = document.querySelector<HTMLDialogElement>("#graph-dialog");
const popupStage = graphDialog?.querySelector<HTMLElement>(".graph-popup-stage");
let popupLoad: Promise<void> | undefined;
let graphTrigger: HTMLElement | undefined;
document.querySelectorAll<HTMLButtonElement>(".graph-popup-open").forEach(button => {
  button.addEventListener("click", () => {
    if (!graphDialog || !popupStage) return;
    graphTrigger = button;
    graphDialog.showModal();
    if (popupLoad) return;
    const script = body.dataset.graphScript;
    const status = popupStage.querySelector<HTMLElement>(".graph-status");
    if (!script) return;
    if (status) status.textContent = "Loading graph…";
    popupLoad = loadScript<GraphModule>(script, "VawGraph")
      .then(module => module.init(popupStage, popupStage.dataset.graphUrl ?? "", body.dataset.basePath ?? "/"))
      .catch(error => {
        console.error("vaw: graph popup failed to initialize", error);
        popupLoad = undefined;
        if (status) status.textContent = "The graph could not be loaded. Close and reopen to retry.";
      });
  });
});
graphDialog?.addEventListener("close", () => graphTrigger?.focus());

const mermaidEnabled = body.dataset.mermaid === "true";
const mathEnabled = body.dataset.math === "true";
if (mermaidEnabled && document.querySelector("pre.mermaid[data-diagram='mermaid']") || mathEnabled && document.querySelector(".math[data-math]")) {
  const script = body.dataset.diagramScript;
  if (script) void loadScript<DiagramModule>(script, "VawDiagrams").then(module => module.init(document, mermaidEnabled, mathEnabled)).catch(() => {
    document.querySelectorAll<HTMLElement>(".diagram-error").forEach(node => node.textContent = "Diagram rendering is unavailable; source text follows.");
  });
}

const copyEnabled = body.dataset.copyCode === "true";
if (copyEnabled) document.querySelectorAll<HTMLPreElement>(".prose pre").forEach(pre => {
  const code = pre.querySelector("code");
  if (!code) return;
  const wrapper = document.createElement("div");
  wrapper.className = "code-wrap";
  pre.before(wrapper);
  wrapper.append(pre);
  const label = pre.dataset.lang || code.className.match(/(?:^|\s)language-([\w+#.-]+)/)?.[1];
  const toolbar = document.createElement("div");
  toolbar.className = "code-toolbar";
  if (label) { const lang = document.createElement("span"); lang.className = "code-language"; lang.textContent = label; toolbar.append(lang); }
  const button = document.createElement("button");
  button.type = "button"; button.className = "copy-code"; button.textContent = "Copy"; button.title = "Copy code"; button.setAttribute("aria-label", "Copy code to clipboard");
  button.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(code.innerText); button.textContent = "Copied"; }
    catch { button.textContent = "Unavailable"; }
    window.setTimeout(() => { button.textContent = "Copy"; }, 1600);
  });
  toolbar.append(button); wrapper.prepend(toolbar);
});

const scaleKey = "vaw-reading-scale";
const initialScale = Number(storageGet(scaleKey));
let readingScale = Number.isFinite(initialScale) && initialScale >= .9 && initialScale <= 1.25 ? initialScale : 1;
body.style.setProperty("--reading-scale", String(readingScale));
document.querySelector<HTMLButtonElement>("[data-reading-scale='down']")?.addEventListener("click", () => {
  readingScale = Math.max(.9, Math.round((readingScale - .05) * 100) / 100);
  body.style.setProperty("--reading-scale", String(readingScale)); storageSet(scaleKey, String(readingScale));
});
document.querySelector<HTMLButtonElement>("[data-reading-scale='up']")?.addEventListener("click", () => {
  readingScale = Math.min(1.25, Math.round((readingScale + .05) * 100) / 100);
  body.style.setProperty("--reading-scale", String(readingScale)); storageSet(scaleKey, String(readingScale));
});
const wrapKey = "vaw-wrap-code";
if (storageGet(wrapKey) === "true") body.classList.add("wrap-code");
document.querySelector<HTMLButtonElement>(".wrap-code-toggle")?.addEventListener("click", event => {
  const button = event.currentTarget as HTMLButtonElement;
  body.classList.toggle("wrap-code");
  const enabled = body.classList.contains("wrap-code");
  button.setAttribute("aria-pressed", String(enabled)); storageSet(wrapKey, String(enabled));
});
const wrapButton = document.querySelector<HTMLButtonElement>(".wrap-code-toggle");
if (wrapButton) wrapButton.setAttribute("aria-pressed", String(body.classList.contains("wrap-code")));

const readerButton = document.querySelector<HTMLButtonElement>(".reader-mode-toggle");
const readerKey = "vaw-reader-mode";
function syncReaderMode(enabled: boolean): void {
  // Reader mode is only available on articles; directory navigation stays visible.
  body.classList.toggle("reader-mode", enabled && !!readerButton);
  readerButton?.setAttribute("aria-pressed", String(enabled));
  if (enabled) closeExplorer();
}
syncReaderMode(storageGet(readerKey) === "true");
readerButton?.addEventListener("click", () => {
  const enabled = !body.classList.contains("reader-mode");
  syncReaderMode(enabled);
  storageSet(readerKey, String(enabled));
});

const tocLinks = [...document.querySelectorAll<HTMLAnchorElement>(".toc a[href^='#']")];
if (tocLinks.length && "IntersectionObserver" in window) {
  const headings = tocLinks.map(link => document.getElementById(decodeURIComponent(link.hash.slice(1)))).filter((node): node is HTMLElement => !!node);
  const update = (id: string) => tocLinks.forEach(link => {
    const active = link.hash.slice(1) === id;
    if (active) link.setAttribute("aria-current", "location"); else link.removeAttribute("aria-current");
  });
  const observer = new IntersectionObserver(entries => {
    const visible = entries.filter(entry => entry.isIntersecting).sort((a,b) => a.boundingClientRect.top - b.boundingClientRect.top);
    if (visible[0]?.target instanceof HTMLElement) update(visible[0].target.id);
  }, { rootMargin: "-15% 0px -72% 0px" });
  headings.forEach(heading => observer.observe(heading));
}

document.querySelectorAll<HTMLElement>(".archive-list").forEach(archive => {
  const list = archive.querySelector<HTMLUListElement>(".tag-index, .archive-items");
  if (!list) return;
  const tags = list.classList.contains("tag-index");
  const items = [...list.querySelectorAll<HTMLElement>(":scope > li")];
  const storageKey = `vaw-archive-${location.pathname}`;
  type ArchiveState = { query: string; sort: string; folder: string; tag: string };
  const loadState = (): ArchiveState => {
    try {
      const parsed: unknown = JSON.parse(localStorage.getItem(storageKey) ?? "null");
      if (parsed && typeof parsed === "object") {
        const record = parsed as Record<string, unknown>;
        return {
          query: typeof record.query === "string" ? record.query : "",
          sort: typeof record.sort === "string" ? record.sort : "name",
          folder: typeof record.folder === "string" ? record.folder : "",
          tag: typeof record.tag === "string" ? record.tag : "",
        };
      }
    } catch { /* ignore corrupt state */ }
    return { query: "", sort: "name", folder: "", tag: "" };
  };
  const saveState = (): void => {
    try {
      localStorage.setItem(storageKey, JSON.stringify({
        query: input.value,
        sort: sort.value,
        folder: folderFilter?.value ?? "",
        tag: tagFilter?.value ?? "",
      }));
    } catch { /* Storage is best-effort. */ }
  };
  const controls = document.createElement("div");
  controls.className = "archive-controls";
  if (tags) controls.classList.add("tag-controls");
  const filterLabel = document.createElement("label");
  filterLabel.append(document.createTextNode(tags ? "Search tags" : "Filter this page"));
  const input = document.createElement("input");
  input.type = "search";
  input.autocomplete = "off";
  input.placeholder = tags ? "Search tags" : "Filter notes on this page";
  filterLabel.append(input);
  const sortLabel = document.createElement("label");
  sortLabel.append(document.createTextNode(tags ? "Sort tags" : "Sort notes"));
  const sort = document.createElement("select");
  const nameOption = new Option("Alphabetical", "name");
  sort.add(nameOption);
  if (tags) sort.add(new Option("Most notes", "count"));
  sortLabel.append(sort);
  controls.append(filterLabel);
  if (sort.options.length > 1) controls.append(sortLabel);
  let folderFilter: HTMLSelectElement | undefined;
  let tagFilter: HTMLSelectElement | undefined;
  if (!tags) {
    const folders = [...new Set(items.map(item => item.dataset.folder || ""))].sort((a, b) => a.localeCompare(b));
    const tagNames = [...new Set(items.flatMap(item => (item.dataset.tags || "").split("|").filter(Boolean)))].sort((a, b) => a.localeCompare(b));
    if (folders.length > 1) {
      const label = document.createElement("label"); label.textContent = "Folder";
      folderFilter = document.createElement("select"); folderFilter.add(new Option("All folders", ""));
      for (const folder of folders) if (folder) folderFilter.add(new Option(folder, folder));
      label.append(folderFilter); controls.append(label);
    }
    if (tagNames.length > 1) {
      const label = document.createElement("label"); label.textContent = "Tag";
      tagFilter = document.createElement("select"); tagFilter.add(new Option("All tags", ""));
      for (const tag of tagNames) tagFilter.add(new Option(`#${tag}`, tag));
      label.append(tagFilter); controls.append(label);
    }
  }
  const count = document.createElement("p");
  count.className = "archive-count";
  count.setAttribute("role", "status");
  count.setAttribute("aria-live", "polite");
  const description = archive.querySelector<HTMLElement>(".archive-description");
  // Keep pagination context on multi-page archives, with one count on a single page.
  if (description && !archive.querySelector(".pagination")) description.hidden = true;
  const clear = document.createElement("button");
  clear.type = "button";
  clear.className = "archive-clear";
  clear.textContent = "Clear filters";
  controls.append(clear);
  const empty = document.createElement("p");
  empty.className = "empty-state archive-empty";
  empty.hidden = true;
  empty.textContent = tags ? "No tags match your search." : "No notes match your filter on this page.";
  list.before(controls, count);
  list.after(empty);
  const titleOf = (item: HTMLElement) => item.querySelector("a")?.textContent?.trim().toLocaleLowerCase() ?? "";
  const countOf = (item: HTMLElement) => Number(item.querySelector("span")?.textContent?.match(/\d+/)?.[0] ?? 0);
  const update = () => {
    const query = input.value.trim().toLocaleLowerCase();
    const matching = items.filter(item => titleOf(item).includes(query)
      && (!folderFilter?.value || item.dataset.folder === folderFilter.value)
      && (!tagFilter?.value || (item.dataset.tags || "").split("|").includes(tagFilter.value)));
    const ordered = [...matching].sort((a, b) => sort.value === "count" && tags
      ? countOf(b) - countOf(a) || titleOf(a).localeCompare(titleOf(b))
      : titleOf(a).localeCompare(titleOf(b)));
    ordered.forEach(item => list.append(item));
    items.forEach(item => { item.hidden = !matching.includes(item); });
    count.textContent = tags
      ? `${matching.length} ${matching.length === 1 ? "tag" : "tags"}`
      : `${matching.length} ${matching.length === 1 ? "note" : "notes"} on this page`;
    empty.hidden = matching.length > 0;
    clear.hidden = !query && !folderFilter?.value && !tagFilter?.value;
    saveState();
  };
  const saved = loadState();
  input.value = saved.query;
  if ([...sort.options].some(option => option.value === saved.sort)) sort.value = saved.sort;
  if (folderFilter && [...folderFilter.options].some(option => option.value === saved.folder)) folderFilter.value = saved.folder;
  if (tagFilter && [...tagFilter.options].some(option => option.value === saved.tag)) tagFilter.value = saved.tag;
  input.addEventListener("input", update);
  sort.addEventListener("change", update);
  folderFilter?.addEventListener("change", update);
  tagFilter?.addEventListener("change", update);
  clear.addEventListener("click", () => {
    input.value = "";
    if (folderFilter) folderFilter.value = "";
    if (tagFilter) tagFilter.value = "";
    sort.value = "name";
    try { localStorage.removeItem(storageKey); } catch { /* ignore */ }
    update();
    input.focus();
  });
  update();
});

const previewCache = new Map<string, { title: string; excerpt: string }>();
let previewTimer = 0;
let previewAbort: AbortController | undefined;
let activeLink: HTMLAnchorElement | undefined;
let tooltip: HTMLElement | undefined;
let tooltipTimer = 0;
const previewEnabled = body.dataset.linkPreview === "true";
function clearPreview(): void {
  window.clearTimeout(previewTimer); previewAbort?.abort(); previewAbort = undefined;
  if (activeLink) activeLink.removeAttribute("aria-describedby");
  tooltip?.remove(); tooltip = undefined; activeLink = undefined;
}
function positionTooltip(anchor: HTMLAnchorElement, node: HTMLElement): void {
  const box = anchor.getBoundingClientRect();
  const width = Math.min(320, window.innerWidth - 24);
  node.style.width = `${width}px`;
  const height = node.offsetHeight;
  const left = Math.max(12, Math.min(box.left, window.innerWidth - width - 12));
  const top = box.bottom + height + 12 < window.innerHeight ? box.bottom + 8 : Math.max(12, box.top - height - 8);
  node.style.left = `${left}px`; node.style.top = `${top}px`;
}
async function showPreview(anchor: HTMLAnchorElement): Promise<void> {
  const target = anchor.dataset.noteUrl;
  if (!target) return;
  activeLink = anchor;
  let url: URL;
  try { url = new URL(target, location.href); } catch { return; }
  if (url.origin !== location.origin || !url.pathname.startsWith(body.dataset.basePath ?? "/")) return;
  const route = url.pathname.endsWith("/") ? url.pathname : `${url.pathname}/`;
  const previewURL = new URL(`${route}preview.json`, location.origin);
  const key = previewURL.pathname;
  let data = previewCache.get(key);
  if (!data) {
    previewAbort = new AbortController();
    try {
      const response = await fetch(previewURL, { signal: previewAbort.signal, headers: { Accept: "application/json" } });
      if (!response.ok) return;
      const candidate = await response.json() as { title?: unknown; excerpt?: unknown };
      if (typeof candidate.title !== "string" || typeof candidate.excerpt !== "string") return;
      data = { title: candidate.title, excerpt: candidate.excerpt };
      previewCache.set(key, data);
      if (previewCache.size > 80) previewCache.delete(previewCache.keys().next().value ?? key);
    } catch { return; }
  }
  if (activeLink !== anchor) return;
  const card = document.createElement("div"); card.className = "link-preview"; card.role = "tooltip";
  const title = document.createElement("strong"); title.textContent = data.title;
  const excerpt = document.createElement("p"); excerpt.textContent = data.excerpt;
  card.append(title, excerpt); document.body.append(card); tooltip = card;
  anchor.setAttribute("aria-describedby", "link-preview-tooltip"); card.id = "link-preview-tooltip";
  positionTooltip(anchor, card);
  card.addEventListener("pointerenter", () => window.clearTimeout(tooltipTimer));
  card.addEventListener("pointerleave", () => { tooltipTimer = window.setTimeout(clearPreview, 140); });
}
if (previewEnabled) {
  document.addEventListener("pointerover", event => {
    const anchor = (event.target as Element | null)?.closest<HTMLAnchorElement>("a[data-note-url]");
    if (!anchor) return;
    clearPreview(); activeLink = anchor; previewTimer = window.setTimeout(() => void showPreview(anchor), 220);
  });
  document.addEventListener("pointerout", event => {
    const anchor = (event.target as Element | null)?.closest<HTMLAnchorElement>("a[data-note-url]");
    if (anchor && !anchor.contains(event.relatedTarget as Node | null)) tooltipTimer = window.setTimeout(clearPreview, 140);
  });
  document.addEventListener("focusin", event => {
    const anchor = (event.target as Element | null)?.closest<HTMLAnchorElement>("a[data-note-url]");
    if (anchor) { clearPreview(); activeLink = anchor; previewTimer = window.setTimeout(() => void showPreview(anchor), 350); }
  });
  document.addEventListener("focusout", event => {
    const anchor = (event.target as Element | null)?.closest<HTMLAnchorElement>("a[data-note-url]");
    if (anchor && !anchor.contains(event.relatedTarget as Node | null)) tooltipTimer = window.setTimeout(clearPreview, 140);
  });
  document.addEventListener("keydown", event => { if (event.key === "Escape") clearPreview(); });
}

// Relative timestamps keep metadata compact without changing the server-rendered fallback.
for (const time of document.querySelectorAll<HTMLTimeElement>("time[data-relative]")) {
  const prefix = time.dataset.relative ?? "";
  const stamp = Date.parse(time.getAttribute("datetime") ?? time.textContent ?? "");
  if (!Number.isFinite(stamp)) continue;
  const days = Math.floor((Date.now() - stamp) / 86_400_000);
  let phrase: string;
  if (days <= 0) phrase = "today";
  else if (days === 1) phrase = "yesterday";
  else if (days < 7) phrase = `${days} days ago`;
  else if (days < 30) phrase = `${Math.floor(days / 7)} weeks ago`;
  else if (days < 365) phrase = `${Math.floor(days / 30)} months ago`;
  else phrase = `${Math.floor(days / 365)} years ago`;
  time.textContent = prefix ? `${prefix} ${phrase}` : phrase;
  time.title = new Date(stamp).toLocaleDateString();
}

// Reveal the active note without letting a stored folder state hide it.
const activeNote = explorer?.querySelector<HTMLElement>(".note-link[aria-current='page']");
if (activeNote && explorer) {
  for (let node = activeNote.parentElement; node && node !== explorer; node = node.parentElement) {
    if (node instanceof HTMLDetailsElement) node.open = true;
  }
  const revealActiveNote = () => {
    if (!explorer.isConnected || mobileLayout.matches || body.classList.contains("explorer-collapsed")) return;
    const panel = explorer.getBoundingClientRect(), item = activeNote.getBoundingClientRect();
    if (item.top < panel.top || item.bottom > panel.bottom) explorer.scrollTop += item.top - panel.top - explorer.clientHeight / 2;
  };
  requestAnimationFrame(revealActiveNote);
  window.addEventListener("load", revealActiveNote, { once: true });
}

for (const folder of document.querySelectorAll<HTMLDetailsElement>(".breadcrumb-folder")) {
  const summary = folder.querySelector<HTMLElement>("summary");
  let suppressFocusOpen = false;
  folder.addEventListener("pointerenter", event => {
    if (event.pointerType !== "touch") folder.open = true;
  });
  folder.addEventListener("pointerleave", event => {
    if (event.pointerType !== "touch" && !folder.contains(document.activeElement)) folder.open = false;
  });
  folder.addEventListener("focusin", () => {
    if (!suppressFocusOpen) folder.open = true;
  });
  folder.addEventListener("focusout", event => {
    if (!folder.contains(event.relatedTarget as Node | null) && !folder.matches(":hover")) folder.open = false;
  });
  summary?.addEventListener("click", event => {
    if (event.detail > 0) {
      event.preventDefault();
      folder.open = true;
    }
  });
  folder.addEventListener("keydown", event => {
    if (event.key === "Escape" && folder.open) {
      folder.open = false;
      suppressFocusOpen = true;
      summary?.focus();
      suppressFocusOpen = false;
    }
  });
}
document.addEventListener("pointerdown", event => {
  for (const folder of document.querySelectorAll<HTMLDetailsElement>(".breadcrumb-folder[open]")) {
    if (!folder.contains(event.target as Node)) folder.open = false;
  }
});

const readingMenuButton = document.querySelector<HTMLButtonElement>(".reading-menu-trigger");
const readingTools = document.querySelector<HTMLElement>("#reading-tools");
function positionReadingTools(): void {
  if (!readingTools?.matches(":popover-open") || !readingMenuButton) return;
  const anchor = readingMenuButton.getBoundingClientRect();
  const panel = readingTools.getBoundingClientRect();
  const edge = 12;
  const left = Math.max(edge, Math.min(anchor.right - panel.width, window.innerWidth - panel.width - edge));
  let top = anchor.bottom + 8;
  if (top + panel.height > window.innerHeight - edge) top = Math.max(edge, anchor.top - panel.height - 8);
  readingTools.style.left = `${left}px`;
  readingTools.style.top = `${top}px`;
}
readingMenuButton?.addEventListener("click", () => {
  if (!readingTools) return;
  if (readingTools.matches(":popover-open")) readingTools.hidePopover();
  else {
    readingTools.showPopover();
    positionReadingTools();
  }
});
readingTools?.addEventListener("toggle", event => {
  const open = (event as ToggleEvent).newState === "open";
  readingMenuButton?.setAttribute("aria-expanded", String(open));
});
readingTools?.addEventListener("keydown", event => {
  if (event.key === "Escape") {
    readingTools.hidePopover();
    readingMenuButton?.focus();
  }
});
window.addEventListener("resize", positionReadingTools);
window.addEventListener("scroll", positionReadingTools, true);

// Right-align table columns whose body cells are overwhelmingly numeric.
for (const table of document.querySelectorAll<HTMLTableElement>(".prose table")) {
  if (!table.parentElement?.classList.contains("table-scroll")) {
    const scroll = document.createElement("div");
    scroll.className = "table-scroll";
    table.parentNode?.insertBefore(scroll, table);
    scroll.append(table);
  }
  const rows = [...table.rows];
  const body = rows.slice(1);
  if (!body.length) continue;
  const columns = Math.max(...rows.map(row => row.cells.length));
  for (let column = 0; column < columns; column++) {
    const cells = body.map(row => row.cells[column]).filter((cell): cell is HTMLTableCellElement => Boolean(cell));
    if (!cells.length) continue;
    const numeric = cells.filter(cell => /^[-−]?\s?[$€£¥]?\d[\d.,\s]*%?$/.test(cell.textContent?.trim() ?? ""));
    if (numeric.length / cells.length >= .8) cells.forEach(cell => cell.classList.add("numeric"));
  }
}

// External links get a quiet marker so a context switch is visible before the click.
for (const link of document.querySelectorAll<HTMLAnchorElement>(".prose a[href]")) {
  const href = link.getAttribute("href");
  if (!href || href.startsWith("#")) continue;
  let url: URL;
  try { url = new URL(href, location.href); } catch { continue; }
  if ((url.protocol !== "http:" && url.protocol !== "https:") || url.origin === location.origin) continue;
  link.classList.add("external-link");
  const rel = new Set((link.getAttribute("rel") ?? "").split(/\s+/).filter(Boolean));
  rel.add("noopener");
  link.setAttribute("rel", [...rel].join(" "));
}

// A thin top-bar bar reports reading position without taking vertical space.
const progressBar = document.querySelector<HTMLElement>("[data-reading-progress]");
if (progressBar) {
  let progressFrame = 0;
  const updateProgress = () => {
    progressFrame = 0;
    const doc = document.documentElement;
    const distance = doc.scrollHeight - doc.clientHeight;
    const ratio = distance > 0 ? Math.min(1, Math.max(0, window.scrollY / distance)) : 0;
    progressBar.style.transform = `scaleX(${ratio})`;
  };
  const queueProgress = () => { if (!progressFrame) progressFrame = requestAnimationFrame(updateProgress); };
  window.addEventListener("scroll", queueProgress, { passive: true });
  window.addEventListener("resize", queueProgress);
  updateProgress();
}
