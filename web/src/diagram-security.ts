const unsafeCSS = /@import|expression\s*\(|javascript\s*:|data\s*:/i;
const externalURL = /(?:https?:|file:|javascript:|data:|\/\/)/i;

export function cleanDiagramSource(source: string): string {
  let cleaned = source.replace(/%%\{[\s\S]*?\}%%/g, "");
  cleaned = cleaned.replace(/^\s*---\s*\r?\n[\s\S]*?\r?\n---\s*\r?\n/, "");
  return cleaned.trim();
}

export function isSafeSVGValue(value: string): boolean {
  if (externalURL.test(value) || unsafeCSS.test(value)) return false;
  const references = value.match(/url\s*\([^)]*\)/gi) ?? [];
  return references.every(reference => /^url\s*\(\s*['"]?#[-\w:.]+['"]?\s*\)$/i.test(reference));
}

export function isSafeSVGStyle(css: string): boolean {
  return css.length <= 16 * 1024 && isSafeSVGValue(css);
}
