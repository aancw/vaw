import DOMPurify from "dompurify";
import katex from "katex";
import mermaid from "mermaid";
import { cleanDiagramSource, isSafeSVGStyle, isSafeSVGValue } from "./diagram-security.ts";

const MAX_DIAGRAM_BYTES = 48 * 1024;
const MAX_DIAGRAMS = 40;
const MAX_MATH_BYTES = 16 * 1024;
let initialized = false;

export function sanitizeSVG(svg: string): DocumentFragment | null {
  const purified = DOMPurify.sanitize(svg, {
    USE_PROFILES: { svg: true, svgFilters: false },
    FORBID_TAGS: ["foreignObject", "script", "iframe", "object", "embed"],
    FORBID_ATTR: ["href", "xlink:href"],
    RETURN_DOM_FRAGMENT: true,
  }) as DocumentFragment;
  for (const element of [...purified.querySelectorAll("*")]) {
    if (element.localName.toLowerCase() === "foreignobject") { element.remove(); continue; }
    for (const attribute of [...element.attributes]) {
      if (/^on/i.test(attribute.name) || !isSafeSVGValue(attribute.value)) element.removeAttribute(attribute.name);
    }
    if (element.localName.toLowerCase() === "style") {
      const css = element.textContent ?? "";
      if (!isSafeSVGStyle(css)) element.remove();
    }
  }
  const root = purified.firstElementChild;
  return root?.localName.toLowerCase() === "svg" ? purified : null;
}

function sanitizeMath(html: string): string {
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true, mathMl: true, svg: true },
    FORBID_TAGS: ["script", "iframe", "object", "embed"],
    FORBID_ATTR: ["onerror", "onclick", "onload"],
  });
}

export async function init(root: ParentNode, mermaidEnabled: boolean, mathEnabled: boolean): Promise<void> {
  const diagrams = mermaidEnabled ? [...root.querySelectorAll<HTMLElement>("pre.mermaid[data-diagram='mermaid']")].slice(0, MAX_DIAGRAMS) : [];
  const expressions = mathEnabled ? [...root.querySelectorAll<HTMLElement>(".math[data-math]")].slice(0, 200) : [];
  if (diagrams.length > 0 && !initialized) {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      secure: ["securityLevel", "startOnLoad", "secure", "maxTextSize", "maxEdges"],
      maxTextSize: MAX_DIAGRAM_BYTES,
      maxEdges: 200,
      htmlLabels: false,
      theme: "default",
    });
    initialized = true;
  }
  let index = 0;
  for (const node of diagrams) {
    const code = node.querySelector("code");
    const source = cleanDiagramSource(code?.textContent ?? node.textContent ?? "");
    if (!source || new TextEncoder().encode(source).length > MAX_DIAGRAM_BYTES) {
      node.classList.add("diagram-error"); node.setAttribute("role", "note"); continue;
    }
    try {
      const id = `vaw-mermaid-${++index}`;
      const result = await mermaid.render(id, source);
      const fragment = sanitizeSVG(result.svg);
      if (!fragment) throw new Error("diagram sanitizer rejected the SVG");
      const container = document.createElement("figure"); container.className = "diagram-output";
      container.append(fragment);
      (node.closest(".code-wrap") ?? node).replaceWith(container);
    } catch {
      node.classList.add("diagram-error"); node.setAttribute("role", "note");
      const message = document.createElement("span"); message.textContent = "Diagram could not be rendered. Source follows.";
      node.prepend(message);
    }
  }
  for (const node of expressions) {
    const source = node.textContent ?? "";
    if (new TextEncoder().encode(source).length > MAX_MATH_BYTES) { node.classList.add("math-error"); continue; }
    try {
      const displayMode = node.dataset.math === "display";
      const html = katex.renderToString(source, { displayMode, throwOnError: false, trust: false, strict: "warn", output: "htmlAndMathml", maxExpand: 1000, maxSize: 10 });
      const safe = sanitizeMath(html);
      const output = document.createElement(displayMode ? "div" : "span");
      output.className = displayMode ? "math-rendered math-display" : "math-rendered math-inline";
      output.innerHTML = safe;
      node.replaceWith(output);
    } catch {
      node.classList.add("math-error");
    }
  }
}

(window as any).VawDiagrams = { init };
