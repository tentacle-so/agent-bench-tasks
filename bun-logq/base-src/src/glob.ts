/**
 * Glob patterns for unquoted values: `*` matches any run of characters (also empty), `?` exactly one character.
 * Everything else, backslashes included, is literal. Matching is case-insensitive and anchored.
 */
const cache = new Map<string, RegExp>();

export function hasWildcard(s: string): boolean {
  return s.includes("*") || s.includes("?");
}

export function globToRegExp(pattern: string): RegExp {
  let re = cache.get(pattern);
  if (re) return re;
  let src = "^";
  for (const ch of pattern) {
    if (ch === "*") src += "[\\s\\S]*";
    else if (ch === "?") src += "[\\s\\S]";
    else src += ch.replace(/[.+^${}()|[\]\\/-]/g, "\\$&");
  }
  re = new RegExp(src + "$", "i");
  if (cache.size > 500) cache.clear();
  cache.set(pattern, re);
  return re;
}

export function globMatch(pattern: string, s: string): boolean {
  return globToRegExp(pattern).test(s);
}
