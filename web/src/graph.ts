import { forceCenter, forceCollide, forceLink, forceManyBody, forceSimulation, forceX, forceY } from "d3-force";
import "pixi.js/unsafe-eval";
import { Application, Container, Graphics, Text } from "pixi.js";

type GraphNode = { id: number; label: string; url: string; tags: string[]; folder: string; kind: "note" | "tag"; tag: string };
type GraphEdge = { from: number; to: number };
type GraphData = { nodes: GraphNode[]; edges: GraphEdge[]; truncated?: boolean; total?: number };
type PositionedNode = GraphNode & { x: number; y: number; vx: number; vy: number; fx?: number | null; fy?: number | null; degree: number; index?: number };

function publicURL(value: string, basePath: string): string | null {
  try {
    const url = new URL(value, location.href);
    if (url.origin !== location.origin || !url.pathname.startsWith(basePath)) return null;
    return url.href;
  } catch { return null; }
}

export async function init(root: HTMLElement, dataURL: string, basePath: string): Promise<void> {
  const canvas = root.querySelector<HTMLCanvasElement>("canvas.graph-canvas");
  const status = root.querySelector<HTMLElement>(".graph-status");
  if (!canvas || !status) return;
  const safeDataURL = publicURL(dataURL, basePath);
  if (!safeDataURL) throw new Error("invalid graph data URL");
  const response = await fetch(safeDataURL, { headers: { Accept: "application/json" } });
  if (!response.ok) throw new Error("graph data unavailable");
  const raw = await response.json() as { nodes?: unknown; edges?: unknown; truncated?: unknown; total?: unknown };
  if (!Array.isArray(raw.nodes) || !Array.isArray(raw.edges) || raw.nodes.length > 10000 || raw.edges.length > 100000) throw new Error("invalid graph data");
  const graphNodes: GraphNode[] = raw.nodes.map(value => {
    if (!value || typeof value !== "object") throw new Error("invalid graph node");
    const row = value as Record<string, unknown>;
    const url = typeof row.url === "string" ? publicURL(row.url, basePath) : null;
    if (!Number.isInteger(row.id) || typeof row.label !== "string" || typeof row.folder !== "string" && row.folder !== undefined || !url) throw new Error("invalid graph node");
    const kind = row.kind === "tag" ? "tag" : "note";
    return { id: row.id as number, label: row.label, url, folder: typeof row.folder === "string" ? row.folder : "", tags: Array.isArray(row.tags) ? row.tags.filter((tag): tag is string => typeof tag === "string") : [], kind, tag: typeof row.tag === "string" ? row.tag : "" };
  });
  const ids = new Set(graphNodes.map(node => node.id));
  if (ids.size !== graphNodes.length) throw new Error("duplicate graph node id");
  const edges: GraphEdge[] = raw.edges.map(value => {
    if (!value || typeof value !== "object") throw new Error("invalid graph edge");
    const row = value as Record<string, unknown>;
    if (!Number.isInteger(row.from) || !Number.isInteger(row.to) || !ids.has(row.from as number) || !ids.has(row.to as number)) throw new Error("invalid graph edge");
    return { from: row.from as number, to: row.to as number };
  });
  const data: GraphData = { nodes: graphNodes, edges, truncated: raw.truncated === true, total: typeof raw.total === "number" ? raw.total : undefined };
  if (data.nodes.length > 1400 || data.edges.length > 12000) throw new Error("graph exceeds the interactive rendering limit");
  const app = new Application();
  await app.init({ canvas, preference: "canvas", backgroundAlpha: 0, antialias: true, autoDensity: true, resolution: Math.min(2, window.devicePixelRatio || 1), width: canvas.clientWidth || 640, height: canvas.clientHeight || 420 });
  const graphCanvas = app.canvas;
  const graphStatus = status;
  const fitLocalGraph = root.classList.contains("local-graph");
  graphCanvas.tabIndex = 0;
  graphCanvas.setAttribute("aria-label", "Interactive graph of published notes. Use arrow keys to move between connected notes and Enter to open one.");
  const world = new Container(); app.stage.addChild(world);
  const edgeLayer = new Graphics(); const nodeLayer = new Graphics();
  // Labels live outside the zoomed world so they keep a constant screen size.
  const labelLayer = new Container(); world.addChild(edgeLayer, nodeLayer); app.stage.addChild(labelLayer);
  // Resolve CSS colors (including color-mix and owner overrides) for the canvas renderer.
  function themeColor(token: string, fallback: number): number {
    const sample = document.createElement("canvas"); sample.width = sample.height = 1;
    const context = sample.getContext("2d");
    if (!context) return fallback;
    context.fillStyle = getComputedStyle(document.documentElement).getPropertyValue(token).trim();
    context.fillRect(0, 0, 1, 1);
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data;
    return (r << 16) | (g << 8) | b;
  }
  let graphAccent = themeColor("--accent", 0x2856c5);
  let graphMuted = themeColor("--muted", 0x526174);
  document.addEventListener("vaw:themechange", () => {
    graphAccent = themeColor("--accent", 0x2856c5);
    graphMuted = themeColor("--muted", 0x526174);
    const color = getComputedStyle(document.documentElement).getPropertyValue("--text").trim() || "#202733";
    for (const child of labelLayer.children) (child as Text).style.fill = color;
  });

  const degree = new Map<number, number>();
  for (const edge of data.edges) { degree.set(edge.from, (degree.get(edge.from) ?? 0) + 1); degree.set(edge.to, (degree.get(edge.to) ?? 0) + 1); }
  let width = 0, height = 0, scale = 1, panX = 0, panY = 0, selected = -1;
  let autoFit = true, fitTicks = 0;
  let dragging = false, moved = false, startX = 0, startY = 0, hovered = -1, draggedNode: PositionedNode | undefined;
  let nodes: PositionedNode[] = [];
  let simulation: ReturnType<typeof forceSimulation<PositionedNode>> | undefined;
  const controls = root.closest<HTMLElement>(".graph-page") ?? root;
  const search = controls.querySelector<HTMLInputElement>("[data-graph-search]");
  const tag = controls.querySelector<HTMLSelectElement>("[data-graph-tag]");
  const folder = controls.querySelector<HTMLSelectElement>("[data-graph-folder]");
  const selectedInfo = root.querySelector<HTMLElement>("[data-graph-selected]");
  const openButton = root.querySelector<HTMLAnchorElement>("[data-graph-open]");
  const inspector = root.querySelector<HTMLElement>("[data-graph-inspector]");
  const idToNode = new Map<number, PositionedNode>();

  function renderInspector(node: PositionedNode | undefined): void {
    if (!inspector) return;
    inspector.replaceChildren();
    inspector.hidden = !node;
    if (!node) return;
    const heading = document.createElement("h2"); heading.textContent = node.label;
    const close = document.createElement("button"); close.type = "button"; close.className = "graph-inspector-close"; close.textContent = "Close";
    close.setAttribute("aria-label", "Close note inspector"); close.addEventListener("click", () => select(undefined));
    const header = document.createElement("div"); header.className = "graph-inspector-header"; header.append(heading, close);
    inspector.append(header);
    if (node.kind === "tag") { const kind = document.createElement("p"); kind.className = "graph-inspector-meta"; kind.textContent = "Tag"; inspector.append(kind); }
    else if (node.folder) { const folder = document.createElement("p"); folder.className = "graph-inspector-meta"; folder.textContent = node.folder; inspector.append(folder); }
    if (node.tags.length) { const tags = document.createElement("p"); tags.className = "graph-inspector-meta"; tags.textContent = node.tags.map(tag => `#${tag}`).join("  "); inspector.append(tags); }
    const open = document.createElement("a"); open.className = "graph-inspector-open"; open.href = node.url; open.textContent = node.kind === "tag" ? "Open tag →" : "Open note →"; inspector.append(open);
    const connections: { label: string; ids: number[] }[] = node.kind === "tag"
      ? [{ label: "Notes with this tag", ids: [...new Set(data.edges.filter(edge => edge.to === node.id).map(edge => edge.from))] }]
      : [
        { label: "Links to this note", ids: [...new Set(data.edges.filter(edge => edge.to === node.id).map(edge => edge.from))] },
        { label: "Links from this note", ids: [...new Set(data.edges.filter(edge => edge.from === node.id).map(edge => edge.to))] },
      ];
    for (const { label, ids } of connections) {
      const section = document.createElement("section");
      const title = document.createElement("h3"); title.textContent = `${label} · ${ids.length}`; section.append(title);
      if (ids.length) {
        const list = document.createElement("ul");
        for (const id of ids.slice(0, 20)) {
          const target = idToNode.get(id); if (!target) continue;
          const item = document.createElement("li"); const link = document.createElement("a"); link.href = target.url; link.textContent = target.label; item.append(link); list.append(item);
        }
        section.append(list);
        if (ids.length > 20) { const more = document.createElement("p"); more.className = "graph-inspector-meta"; more.textContent = `${ids.length - 20} more connections`; section.append(more); }
      } else { const empty = document.createElement("p"); empty.className = "graph-inspector-meta"; empty.textContent = "None"; section.append(empty); }
      inspector.append(section);
    }
  }

  function resize(): void {
    const bounds = graphCanvas.getBoundingClientRect();
    if (bounds.width <= 0 || bounds.height <= 0) return;
    width = bounds.width; height = bounds.height;
    app.renderer.resize(width, height);
    idToNode.clear();
    const radius = Math.min(width, height) * .36;
    nodes = data.nodes.map((node, index) => {
      const angle = index * 2.399963229728653;
      const distance = radius * Math.sqrt((index + .5) / Math.max(1, data.nodes.length));
      const result: PositionedNode = { ...node, x: width / 2 + Math.cos(angle) * distance, y: height / 2 + Math.sin(angle) * distance, vx: 0, vy: 0, degree: degree.get(node.id) ?? 0 };
      idToNode.set(node.id, result); return result;
    });
    const links = data.edges.map(edge => ({ source: edge.from, target: edge.to }));
    simulation?.stop();
    simulation = forceSimulation(nodes)
      .velocityDecay(.24)
      .force("link", forceLink<PositionedNode, { source: number | PositionedNode; target: number | PositionedNode }>(links)
        .id(node => node.id)
        .distance(Math.min(132, Math.max(54, Math.sqrt(width * height / Math.max(1, nodes.length)) * 1.12)))
        .strength(.32))
      .force("charge", forceManyBody().strength(-Math.min(280, Math.max(62, width * height / Math.max(1, nodes.length) * .2))))
      .force("center", forceCenter(width / 2, height / 2).strength(.035))
      .force("x", forceX(width / 2).strength(.008))
      .force("y", forceY(height / 2).strength(.008))
      .force("collision", forceCollide<PositionedNode>(node => fitLocalGraph ? 16 : Math.min(17, 6 + Math.sqrt(node.degree))).strength(.9).iterations(3))
      .alpha(1).alphaDecay(matchMedia("(prefers-reduced-motion: reduce)").matches ? 1 : .024)
      .on("tick", () => { if (!fitLocalGraph && autoFit && ++fitTicks % 8 === 0) fitToView(); })
      .on("end", () => { if (!fitLocalGraph && autoFit) fitToView(); draw(); });
    if (!fitLocalGraph && autoFit) fitToView();
    draw();
  }
  function fitToView(): void {
    if (!nodes.length || width <= 0 || height <= 0 || fitLocalGraph) return;
    const scope = hasActiveFilter() ? nodes.filter(isVisible) : nodes;
    if (!scope.length) return;
    const minX = Math.min(...scope.map(node => node.x - 16));
    const maxX = Math.max(...scope.map(node => node.x + 16));
    const minY = Math.min(...scope.map(node => node.y - 16));
    const maxY = Math.max(...scope.map(node => node.y + 16));
    const boundsWidth = Math.max(1, maxX - minX), boundsHeight = Math.max(1, maxY - minY);
    // Compact canvases reveal labels on selection; reserving a full title here
    // otherwise shrinks a mobile graph to a tiny cluster.
    const labelWidth = width < 520 ? 24 : Math.min(36, Math.max(...scope.map(node => node.label.length))) * 6.2;
    // Do not clamp the lower bound to a fraction of the original scale: large
    // vaults need the whole graph zoomed out to remain visible.
    scale = Math.max(.02, Math.min(1.9, (width - 56 - labelWidth) / boundsWidth, (height - 56) / boundsHeight));
    panX = (width - boundsWidth * scale - labelWidth) / 2 - minX * scale;
    panY = (height - boundsHeight * scale) / 2 - minY * scale;
  }
  function hasActiveFilter(): boolean {
    return Boolean(search?.value.trim() || tag?.value || folder?.value);
  }
  function matchesTag(node: PositionedNode, value: string): boolean {
    if (!value) return true;
    if (node.kind === "tag") return node.tag.toLocaleLowerCase() === value.toLocaleLowerCase();
    return node.tags.some(nodeTag => nodeTag.toLocaleLowerCase() === value.toLocaleLowerCase());
  }
  function isVisible(node: PositionedNode): boolean {
    const query = search?.value.trim().toLocaleLowerCase() ?? "";
    return (!query || node.label.toLocaleLowerCase().includes(query)) && matchesTag(node, tag?.value ?? "") && (!folder?.value || node.folder === folder.value);
  }
  // Place labels without overlapping each other or leaving the canvas. The local
  // graph is narrow, so labels sit under the node and are clamped into the panel.
  function placeLabels(placements: { label: Text; node: PositionedNode; radius: number }[]): void {
    const boxes: Array<{ left: number; right: number; top: number; bottom: number }> = [];
    placements.sort((a, b) => Number(b.node.id === selected || b.node.id === hovered) - Number(a.node.id === selected || a.node.id === hovered) || a.node.y - b.node.y);
    for (const { label, node, radius } of placements) {
      const nx = node.x * viewScale + viewX, ny = node.y * viewScale + viewY;
      const w = Math.ceil(label.width), h = Math.ceil(label.height) || 12;
      label.anchor.set(fitLocalGraph ? .5 : 0, .5);
      const offset = radius * viewScale + (fitLocalGraph ? 3 : 4);
      let x = fitLocalGraph ? nx : nx + offset;
      let y = fitLocalGraph ? ny + offset + h / 2 : ny;
      let placed = false;
      for (let attempt = 0; attempt < 4; attempt++) {
        x = fitLocalGraph ? Math.min(Math.max(x, w / 2 + 2), width - w / 2 - 2) : Math.max(2, Math.min(x, width - w - 2));
        const left = x - (fitLocalGraph ? w / 2 : 0), top = y - h / 2;
        if (top < 2 || top + h > height - 2) { y += h + 2; continue; }
        const box = { left, right: left + w, top, bottom: top + h };
        if (boxes.some(other => box.left < other.right + 1 && box.right > other.left - 1 && box.top < other.bottom + 1 && box.bottom > other.top - 1)) { y += h + 2; continue; }
        boxes.push(box); placed = true; break;
      }
      label.position.set(x, y);
      label.visible = placed;
    }
  }
  let frame = 0;
  let viewScale = 1, viewX = 0, viewY = 0;
  function draw(): void {
    if (width <= 0 || height <= 0) return;
    if (++frame % 2) return;
    viewScale = scale; viewX = panX; viewY = panY;
    if (fitLocalGraph && nodes.length) {
      const minX = Math.min(...nodes.map(node => node.x - 12)), maxX = Math.max(...nodes.map(node => node.x + 20));
      const minY = Math.min(...nodes.map(node => node.y - 12)), maxY = Math.max(...nodes.map(node => node.y + 12));
      const bw = Math.max(1, maxX - minX), bh = Math.max(1, maxY - minY);
      viewScale *= Math.min(1, Math.max(.02, (width - 24) / bw), Math.max(.02, (height - 40) / bh));
      viewX = (width - bw * viewScale) / 2 - minX * viewScale + panX;
      viewY = (height - bh * viewScale - 18) / 2 - minY * viewScale + panY;
    }
    world.position.set(viewX, viewY); world.scale.set(viewScale);
    edgeLayer.clear(); nodeLayer.clear();
    const visible = new Set(nodes.filter(isVisible).map(node => node.id));
    const adjacent = new Set<number>();
    if (selected >= 0) for (const edge of data.edges) { if (edge.from === selected) adjacent.add(edge.to); if (edge.to === selected) adjacent.add(edge.from); }
    for (const edge of data.edges) {
      if (!visible.has(edge.from) || !visible.has(edge.to)) continue;
      const a = idToNode.get(edge.from), b = idToNode.get(edge.to); if (!a || !b) continue;
      const highlighted = selected < 0 || edge.from === selected || edge.to === selected || edge.from === hovered || edge.to === hovered;
      edgeLayer.moveTo(a.x, a.y).lineTo(b.x, b.y).stroke({ color: graphMuted, alpha: highlighted ? .55 : .14, width: 1.2 / Math.max(viewScale, .02) });
    }
    const neededLabels = new Set<number>();
    for (const node of nodes) {
      if (!visible.has(node.id)) continue;
      const isTag = node.kind === "tag";
      const active = (selected < 0 && hovered < 0) || node.id === selected || node.id === hovered || adjacent.has(node.id);
      const radius = isTag ? Math.max(5 / Math.max(viewScale, .25), 8) : Math.max(3.5 / Math.max(viewScale, .25), Math.min(11, 3.4 + Math.sqrt(node.degree) * .9)) + (node.id === hovered ? 2 : 0);
      const color = isTag || node.id === selected || node.id === hovered ? graphAccent : graphMuted;
      nodeLayer.circle(node.x, node.y, radius).fill({ color, alpha: isTag ? (active ? .95 : .3) : (active ? 1 : .25) });
      // A tag filter is a reading mode: the clustered nodes would flood the
      // canvas with titles, so names stay hidden until a node is pointed at.
      // The mini local graph is also compact, so its labels appear on hover.
      const showLabel = fitLocalGraph
        ? node.id === hovered
        : node.id === selected || node.id === hovered || !tag?.value && (
          isTag || node.degree >= 4 || width >= 520 && data.nodes.length < 90 || Boolean(search?.value.trim() || folder?.value)
        );
      if (showLabel) neededLabels.add(node.id);
    }
    const placements: { label: Text; node: PositionedNode; radius: number }[] = [];
    for (const child of [...labelLayer.children]) {
      const label = child as Text;
      const id = Number(label.label);
      const node = idToNode.get(id);
      if (!node || !visible.has(id) || !neededLabels.has(id)) { labelLayer.removeChild(label); label.destroy(); continue; }
      const radius = Math.max(3.5 / Math.max(viewScale, .25), Math.min(11, 3.4 + Math.sqrt(node.degree) * .9)) + (node.id === hovered ? 2 : 0);
      label.alpha = node.id === selected || node.id === hovered ? 1 : .88;
      const size = node.id === selected || node.id === hovered ? 12 : 11;
      if (label.style.fontSize !== size) label.style.fontSize = size;
      placements.push({ label, node, radius });
    }
    for (const node of nodes) {
      if (!visible.has(node.id) || !neededLabels.has(node.id) || labelLayer.children.some(label => Number((label as Text).label) === node.id)) continue;
      const labelText = node.label.length > 36 ? `${node.label.slice(0, 35)}…` : node.label;
      const label = new Text({ text: labelText, style: { fontFamily: "system-ui, sans-serif", fontSize: node.id === selected || node.id === hovered ? 12 : 11, fill: getComputedStyle(document.documentElement).getPropertyValue("--text").trim() || "#202733" } });
      const radius = Math.max(3.5 / Math.max(viewScale, .25), Math.min(11, 3.4 + Math.sqrt(node.degree) * .9));
      label.label = String(node.id); labelLayer.addChild(label);
      placements.push({ label, node, radius });
    }
    placeLabels(placements);
    const noteNodes = data.nodes.filter(node => node.kind !== "tag");
    const visibleNotes = noteNodes.filter(node => visible.has(node.id)).length;
    const visibleTags = visible.size - visibleNotes;
    const totalTags = data.nodes.length - noteNodes.length;
    const links = data.edges.filter(edge => visible.has(edge.from) && visible.has(edge.to)).length;
    graphStatus.textContent = `${visibleNotes}/${noteNodes.length} notes${totalTags ? ` · ${visibleTags}/${totalTags} tags` : ""} · ${links} ${links === 1 ? "link" : "links"}${data.truncated && data.total ? ` · showing top ${noteNodes.length} of ${data.total} notes` : data.truncated ? " · showing the configured node limit" : ""}`;
  }
  app.ticker.add(draw);
  function select(node: PositionedNode | undefined): void {
    if (!node) { selected = -1; if (selectedInfo) selectedInfo.textContent = fitLocalGraph ? "" : "Select a node to inspect its connections."; if (openButton) openButton.hidden = true; renderInspector(undefined); draw(); return; }
    selected = node.id;
    if (selectedInfo) {
      const incoming = data.edges.filter(edge => edge.to === node.id).length;
      const outgoing = data.edges.filter(edge => edge.from === node.id).length;
      const details = node.kind === "tag" ? [] : [node.folder, node.tags.length ? `#${node.tags.join(" #")}` : ""].filter(Boolean);
      const connection = node.kind === "tag" ? `${incoming} notes` : `${incoming} incoming · ${outgoing} outgoing`;
      selectedInfo.textContent = `${node.label} · ${connection}${details.length ? ` · ${details.join(" · ")}` : ""}`;
    }
    if (openButton) { openButton.href = node.url; openButton.textContent = node.kind === "tag" ? "Open tag" : "Open note"; openButton.hidden = false; }
    renderInspector(node);
    draw();
  }
  function fillSelect(select: HTMLSelectElement | null, values: string[], label: string): void {
    if (!select) return;
    for (const value of values) { const option = document.createElement("option"); option.value = value; option.textContent = value; select.append(option); }
    select.setAttribute("aria-label", label);
  }
  fillSelect(tag, [...new Set(data.nodes.flatMap(node => node.tags))].sort((a,b) => a.localeCompare(b)), "Filter graph by tag");
  fillSelect(folder, [...new Set(data.nodes.map(node => node.folder).filter(Boolean))].sort((a,b) => a.localeCompare(b)), "Filter graph by folder");
  const refitFiltered = () => { autoFit = true; simulation?.alpha(.35).restart(); fitToView(); draw(); };
  search?.addEventListener("input", refitFiltered); tag?.addEventListener("change", refitFiltered); folder?.addEventListener("change", refitFiltered);
  controls.querySelector<HTMLButtonElement>("[data-graph-zoom='in']")?.addEventListener("click", () => { autoFit = false; scale = Math.min(3, scale * 1.2); draw(); });
  controls.querySelector<HTMLButtonElement>("[data-graph-zoom='out']")?.addEventListener("click", () => { autoFit = false; scale /= 1.2; draw(); });
  controls.querySelector<HTMLButtonElement>("[data-graph-reset]")?.addEventListener("click", () => { autoFit = true; simulation?.alpha(.8).restart(); fitToView(); select(undefined); });
  graphCanvas.addEventListener("pointerdown", event => {
    autoFit = false;
    const bounds = graphCanvas.getBoundingClientRect();
    const x = (event.clientX - bounds.left - viewX) / viewScale, y = (event.clientY - bounds.top - viewY) / viewScale;
    draggedNode = nodes.filter(isVisible).reduce<PositionedNode | undefined>((best, node) => Math.hypot(node.x - x, node.y - y) < Math.min(22 / viewScale, best ? Math.hypot(best.x - x, best.y - y) : Infinity) ? node : best, undefined);
    dragging = true; moved = false; startX = event.clientX; startY = event.clientY; graphCanvas.setPointerCapture(event.pointerId);
    if (draggedNode) { draggedNode.fx = draggedNode.x; draggedNode.fy = draggedNode.y; simulation?.alphaTarget(.22).restart(); }
  });
  graphCanvas.addEventListener("pointermove", event => {
    if (!dragging) {
      const bounds = graphCanvas.getBoundingClientRect();
      const x = (event.clientX - bounds.left - viewX) / viewScale, y = (event.clientY - bounds.top - viewY) / viewScale;
      const nearest = nodes.filter(isVisible).reduce<PositionedNode | undefined>((best, node) => Math.hypot(node.x - x, node.y - y) < Math.min(20 / viewScale, best ? Math.hypot(best.x - x, best.y - y) : Infinity) ? node : best, undefined);
      const next = nearest?.id ?? -1;
      if (next !== hovered) { hovered = next; graphCanvas.style.cursor = hovered >= 0 ? "pointer" : "grab"; draw(); }
      return;
    }
    const dx = event.clientX - startX, dy = event.clientY - startY;
    if (Math.abs(dx) + Math.abs(dy) > 3) moved = true;
    if (draggedNode) {
      draggedNode.fx = (event.clientX - graphCanvas.getBoundingClientRect().left - viewX) / viewScale;
      draggedNode.fy = (event.clientY - graphCanvas.getBoundingClientRect().top - viewY) / viewScale;
      simulation?.alpha(.18).restart();
    } else { panX += dx; panY += dy; }
    startX = event.clientX; startY = event.clientY; draw();
  });
  const stopDrag = (event: PointerEvent) => { if (!dragging) return; dragging = false; if (draggedNode) { draggedNode.fx = null; draggedNode.fy = null; draggedNode = undefined; simulation?.alphaTarget(0).alpha(.35).restart(); } if (graphCanvas.hasPointerCapture(event.pointerId)) graphCanvas.releasePointerCapture(event.pointerId); };
  graphCanvas.addEventListener("pointerup", stopDrag); graphCanvas.addEventListener("pointercancel", stopDrag);
  graphCanvas.addEventListener("click", event => {
    if (moved) { moved = false; return; }
    const bounds = graphCanvas.getBoundingClientRect();
    const x = (event.clientX - bounds.left - viewX) / viewScale, y = (event.clientY - bounds.top - viewY) / viewScale;
    let nearest: PositionedNode | undefined, best = 22 / viewScale;
    for (const node of nodes) if (isVisible(node)) { const distance = Math.hypot(node.x - x, node.y - y); if (distance < best) { best = distance; nearest = node; } }
    select(nearest);
  });
  graphCanvas.addEventListener("wheel", event => {
    event.preventDefault(); autoFit = false; const bounds = graphCanvas.getBoundingClientRect();
    const px = event.clientX - bounds.left, py = event.clientY - bounds.top;
    const next = Math.min(3, scale * (event.deltaY < 0 ? 1.12 : .89));
    panX = px - (px - panX) * next / scale; panY = py - (py - panY) * next / scale; scale = next; draw();
  }, { passive: false });
  new ResizeObserver(resize).observe(graphCanvas.parentElement ?? graphCanvas);
  resize();
  const currentURL = root.dataset.currentUrl || document.body.dataset.currentUrl;
  if (currentURL) select(nodes.find(node => node.url === publicURL(currentURL, basePath)));
  if (data.nodes.length === 0) graphStatus.textContent = "No published notes are available in this graph.";
  graphCanvas.addEventListener("keydown", event => {
    if (event.key === "Escape") { select(undefined); return; }
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Enter"].includes(event.key)) return;
    if (event.key === "Enter") {
      const node = nodes.find(item => item.id === selected);
      if (node) location.assign(node.url);
      return;
    }
    event.preventDefault();
    const candidates = nodes.filter(isVisible);
    if (!candidates.length) return;
    const current = candidates.find(node => node.id === selected);
    if (!current) { select(candidates[0]); return; }
    const neighbors = data.edges.filter(edge => edge.from === current.id || edge.to === current.id)
      .map(edge => nodes.find(node => node.id === (edge.from === current.id ? edge.to : edge.from)))
      .filter((node): node is PositionedNode => !!node && isVisible(node));
    const direction = { x: event.key === "ArrowLeft" ? -1 : event.key === "ArrowRight" ? 1 : 0, y: event.key === "ArrowUp" ? -1 : event.key === "ArrowDown" ? 1 : 0 };
    const directional = (neighbors.length ? neighbors : candidates).map(node => {
      const dx = node.x - current.x, dy = node.y - current.y;
      const forward = dx * direction.x + dy * direction.y;
      const cross = Math.abs(dx * direction.y - dy * direction.x);
      return { node, score: forward > 0 ? Math.hypot(dx, dy) + cross * 1.8 : Infinity };
    }).filter(item => Number.isFinite(item.score)).sort((a, b) => a.score - b.score);
    const next = directional[0]?.node;
    if (next) select(next);
  });
}

(window as any).VawGraph = { init };
