import assert from "node:assert/strict";
import test from "node:test";
import { cleanDiagramSource, isSafeSVGStyle, isSafeSVGValue } from "../src/diagram-security.ts";

test("Mermaid directives and frontmatter config are removed before parsing", () => {
  const source = `---\nconfig:\n  securityLevel: loose\n---\n%%{init: {"securityLevel":"loose"}}%%\ngraph TD\nA-->B`;
  assert.equal(cleanDiagramSource(source), "graph TD\nA-->B");
});

test("SVG values allow local fragments but reject external and active URLs", () => {
  assert.equal(isSafeSVGValue("url(#local-filter)"), true);
  assert.equal(isSafeSVGValue("url(https://attacker.test/image.svg#x)"), false);
  assert.equal(isSafeSVGValue("url(data:image/svg+xml;base64,PHN2Zz4=)"), false);
  assert.equal(isSafeSVGValue("javascript:alert(1)"), false);
  assert.equal(isSafeSVGValue("#314b3b"), true);
});

test("SVG style rejects imports and oversized declarations", () => {
  assert.equal(isSafeSVGStyle(".node{fill:#314b3b}"), true);
  assert.equal(isSafeSVGStyle("@import url(https://attacker.test/a.css);"), false);
  assert.equal(isSafeSVGStyle(".node{fill:url(https://attacker.test/a.svg#x)}"), false);
  assert.equal(isSafeSVGStyle("x".repeat(16 * 1024 + 1)), false);
});
