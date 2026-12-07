import { describe, expect, test } from "bun:test";
import { evaluate, getField } from "../src/eval.ts";
import { parse } from "../src/parser.ts";

const rec = {
  ts: "2027-04-01T10:00:00Z",
  level: "ERROR",
  service: "api gateway",
  msg: "upstream timeout after 30s",
  latency: 1250,
  duration: "1.5s",
  http: { status: 504, path: "/api/v2/orders", method: "POST" },
  tags: ["edge", "eu-west"],
  path: "C:\\inetpub\\logs\\w3svc1.log",
  "k8s.pod": "gw-7f9c",
};

const m = (q: string, r: Record<string, unknown> = rec) => evaluate(parse(q), r);

describe("evaluate", () => {
  test("loose match is case-insensitive and glob-aware", () => {
    expect(m("level:error")).toBe(true);
    expect(m("level:warn")).toBe(false);
    expect(m("http.path:/api/*/orders")).toBe(true);
    expect(m("http.path:/api/v?/orders")).toBe(true);
    expect(m('http.path:"/api/*/orders"')).toBe(false); // quoted = literal
    expect(m("tags:eu-*")).toBe(true);
  });

  test("strict equality", () => {
    expect(m("level=ERROR")).toBe(true);
    expect(m("level=error")).toBe(false);
    expect(m("level!=error")).toBe(true);
    expect(m("missing!=x")).toBe(false);
  });

  test("numbers and durations", () => {
    expect(m("latency>1s")).toBe(true);
    expect(m("latency>=1250")).toBe(true);
    expect(m("latency<1250")).toBe(false);
    expect(m("duration>1s AND duration<2s")).toBe(true);
    expect(m("http.status:504")).toBe(true);
    expect(m("http.status>=500 http.status<600")).toBe(true);
    expect(m("level>1")).toBe(false);
  });

  test("free text searches msg/message", () => {
    expect(m("timeout")).toBe(true);
    expect(m('"after 30s"')).toBe(true);
    expect(m("upstr*30")).toBe(true);
    expect(m("gateway")).toBe(false); // service is not a text field
  });

  test("boolean structure and exists", () => {
    expect(m("level:error AND NOT http.method:GET")).toBe(true);
    expect(m("-http.status:504 OR service:api*")).toBe(true);
    expect(m("trace_id:*")).toBe(false);
    expect(m("http.status:* k8s.pod:gw-*")).toBe(true);
  });

  test("windows paths with single backslashes", () => {
    expect(m('path:"C:\\inetpub\\logs\\w3svc1.log"')).toBe(true);
    expect(m("path:C*w3svc1.log")).toBe(true);
  });

  test("getField prefers literal dotted keys", () => {
    expect(getField(rec, "k8s.pod")).toBe("gw-7f9c");
    expect(getField(rec, "http.status")).toBe(504);
    expect(getField(rec, "http.nope.deeper")).toBeUndefined();
  });
});
