#!/usr/bin/env bun
/**
 * logq — filter NDJSON logs.
 *
 *   logq 'level:error AND service:"api gateway"' < app.ndjson     print matching lines
 *   logq --count 'latency>250ms' < app.ndjson                       count matching lines
 *   logq --explain '-path:/health* status>=500'                     canonical form of a query
 *   logq --why 'QUERY' < one-record.ndjson                          node-by-node evaluation for each line
 *   logq --count-by FIELD 'QUERY' < app.ndjson                      top values of FIELD among matching lines
 *   logq --summary FIELD 'QUERY' < app.ndjson                       min/percentiles/max of a numeric FIELD
 *   logq --since 15m [--until 5m] 'QUERY' < app.ndjson              only lines whose `ts` is in the window
 *   logq saved add NAME 'QUERY' [--tag T]...                        save a search (in $LOGQ_SAVED or ./.logq-saved.json)
 *   logq saved show NAME | saved list [--tag T] | saved rm NAME
 *   logq saved run NAME < app.ndjson
 */
import type { Node } from "./ast.ts";
import { QuerySyntaxError } from "./errors.ts";
import { compile } from "./eval.ts";
import { format } from "./format.ts";
import { parse } from "./parser.ts";
import { SavedSearchError, SavedStore } from "./saved.ts";
import { countBy, formatSummary, summarize } from "./stats.ts";
import { inWindow, makeWindow, TimeWindowError, type TimeWindow } from "./timewindow.ts";
import { renderWhy, why } from "./why.ts";

export interface Io {
  stdin: () => Promise<string>;
  out: (s: string) => void;
  err: (s: string) => void;
  env: Record<string, string | undefined>;
}

function parseLines(input: string, io: Io): Record<string, unknown>[] {
  const out: Record<string, unknown>[] = [];
  input.split("\n").forEach((line, i) => {
    if (!line.trim()) return;
    try {
      out.push(JSON.parse(line));
    } catch {
      io.err(`logq: line ${i + 1}: not JSON, skipped`);
    }
  });
  return out;
}

function filter(q: Node, input: string, io: Io, countOnly: boolean, w: TimeWindow = {}): number {
  const m = compile(q);
  const match = (r: Record<string, unknown>) => inWindow(r, w) && m(r);
  let n = 0;
  let lineNo = 0;
  for (const line of input.split("\n")) {
    lineNo++;
    if (!line.trim()) continue;
    let rec: Record<string, unknown>;
    try {
      rec = JSON.parse(line);
    } catch {
      io.err(`logq: line ${lineNo}: not JSON, skipped`);
      continue;
    }
    if (match(rec)) {
      n++;
      if (!countOnly) io.out(line);
    }
  }
  if (countOnly) io.out(String(n));
  return n;
}

export async function main(argv: string[], io: Io): Promise<number> {
  try {
    const store = () => new SavedStore(io.env.LOGQ_SAVED ?? ".logq-saved.json");
    if (argv[0] === "saved") {
      const [, sub, name, query] = argv;
      const tags = argv.flatMap((a, i) => (argv[i - 1] === "--tag" ? [a] : []));
      switch (sub) {
        case "add":
          io.out(store().save(name, query, { tags }).query);
          return 0;
        case "show": {
          const s = store().get(name);
          if (!s) throw new SavedSearchError(`no saved search '${name}'`);
          io.out(`${s.name}: ${s.query}`);
          return 0;
        }
        case "list":
          for (const s of store().list(tags[0])) io.out(`${s.name}\t${s.query}`);
          return 0;
        case "rm":
          return store().remove(name) ? 0 : 1;
        case "run":
          return filter(store().load(name), await io.stdin(), io, false) > 0 ? 0 : 1;
        default:
          io.err("usage: logq saved add|show|list|rm|run");
          return 2;
      }
    }
    const flag = (name: string) => argv.includes(name);
    const valueOf = (name: string) => {
      const i = argv.indexOf(name);
      return i >= 0 ? argv[i + 1] : undefined;
    };
    const countBy_ = valueOf("--count-by");
    const summary = valueOf("--summary");
    const window = makeWindow(valueOf("--since"), valueOf("--until"));
    const valued = new Set(["--count-by", "--summary", "--since", "--until"]);
    const rest = argv.filter((a, i) => !a.startsWith("--") && !valued.has(argv[i - 1]));
    if (rest.length !== 1) {
      io.err("usage: logq [--count|--explain|--why|--count-by F|--summary F] QUERY");
      return 2;
    }
    const q = parse(rest[0]);
    if (flag("--explain")) {
      io.out(format(q));
      return 0;
    }
    if (flag("--why") || countBy_ || summary) {
      const recs = parseLines(await io.stdin(), io);
      const matching = recs.filter(compile(q));
      if (flag("--why")) for (const r of recs) io.out(renderWhy(why(q, r)));
      if (countBy_) for (const [k, n] of countBy(matching, countBy_)) io.out(`${n}\t${k}`);
      if (summary) {
        const s = summarize(matching, summary);
        io.out(s ? formatSummary(summary, s) : `${summary}: no numeric values`);
      }
      return 0;
    }
    const countOnly = flag("--count");
    return filter(q, await io.stdin(), io, countOnly, window) > 0 || countOnly ? 0 : 1;
  } catch (e) {
    if (e instanceof QuerySyntaxError || e instanceof SavedSearchError || e instanceof TimeWindowError) {
      io.err(`logq: ${e.message}`);
      return 2;
    }
    throw e;
  }
}

if (import.meta.main) {
  const code = await main(process.argv.slice(2), {
    stdin: () => Bun.stdin.text(),
    out: (s) => console.log(s),
    err: (s) => console.error(s),
    env: process.env,
  });
  process.exit(code);
}
