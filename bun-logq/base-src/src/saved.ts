import { existsSync, readFileSync, writeFileSync } from "node:fs";
import type { Node } from "./ast.ts";
import { format } from "./format.ts";
import { parse } from "./parser.ts";

/** A saved search. `query` is stored in canonical form (see format.ts). */
export interface SavedSearch {
  name: string;
  query: string;
  createdAt: string;
  tags?: string[];
}

const NAME_RE = /^[a-z0-9][a-z0-9_-]{0,62}$/;

export class SavedSearchError extends Error {}

/** Saved searches persisted as one JSON file. */
export class SavedStore {
  private items = new Map<string, SavedSearch>();

  constructor(private readonly path?: string) {
    if (path && existsSync(path)) {
      const data = JSON.parse(readFileSync(path, "utf8")) as { searches?: SavedSearch[] };
      for (const s of data.searches ?? []) this.items.set(s.name, s);
    }
  }

  /** Validate, canonicalise and store a query under `name`. Returns the stored entry. */
  save(name: string, query: string, opts: { tags?: string[]; overwrite?: boolean; now?: Date } = {}): SavedSearch {
    if (!NAME_RE.test(name)) throw new SavedSearchError(`invalid name '${name}'`);
    if (this.items.has(name) && !opts.overwrite) throw new SavedSearchError(`'${name}' already exists`);
    const canonical = format(parse(query));
    const entry: SavedSearch = { name, query: canonical, createdAt: (opts.now ?? new Date()).toISOString() };
    if (opts.tags?.length) entry.tags = [...new Set(opts.tags)].sort();
    this.items.set(name, entry);
    this.flush();
    return entry;
  }

  get(name: string): SavedSearch | undefined {
    return this.items.get(name);
  }

  /** The parsed query of a saved search. */
  load(name: string): Node {
    const s = this.items.get(name);
    if (!s) throw new SavedSearchError(`no saved search '${name}'`);
    return parse(s.query);
  }

  remove(name: string): boolean {
    const ok = this.items.delete(name);
    if (ok) this.flush();
    return ok;
  }

  list(tag?: string): SavedSearch[] {
    return [...this.items.values()].filter((s) => !tag || s.tags?.includes(tag)).sort((a, b) => a.name.localeCompare(b.name));
  }

  private flush(): void {
    if (!this.path) return;
    writeFileSync(this.path, JSON.stringify({ searches: this.list() }, null, 2) + "\n");
  }
}
