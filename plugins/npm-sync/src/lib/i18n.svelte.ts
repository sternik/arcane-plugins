export type Lang = "pl" | "en";

export function detectLanguage(): Lang {
  try {
    const parent = (window as any).arcane?.document ?? window.parent?.document;
    const code = String(parent?.documentElement?.lang || document.documentElement.lang || navigator.language || "en").toLowerCase();
    return code.startsWith("pl") ? "pl" : "en";
  } catch {
    return (navigator.language || "en").toLowerCase().startsWith("pl") ? "pl" : "en";
  }
}

// The page reads Arcane's <html lang> so the plugin follows the interface language.
export const i18n = $state<{ lang: Lang }>({ lang: detectLanguage() });

export function t(polish: string, english: string): string {
  return i18n.lang === "pl" ? polish : english;
}

// observeParentLanguage calls onChange when Arcane changes the interface language.
export function observeLanguage(onChange: (lang: Lang) => void): () => void {
  let observer: MutationObserver | undefined;
  try {
    const parent = (window as any).arcane?.document ?? window.parent?.document;
    const root = parent?.documentElement;
    if (root) {
      observer = new MutationObserver(() => {
        const next = detectLanguage();
        if (next !== i18n.lang) {
          i18n.lang = next;
          onChange(next);
        }
      });
      observer.observe(root, { attributes: true, attributeFilter: ["lang"] });
    }
  } catch {
    /* parent document is not readable */
  }
  return () => observer?.disconnect();
}
