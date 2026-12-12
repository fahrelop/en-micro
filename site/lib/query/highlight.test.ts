import { describe, expect, it } from "vitest";
import { andCondition, quote, tokenize } from "./highlight";

const kinds = (q: string, known?: Set<string>) => tokenize(q, known).filter((t) => t.kind !== "space").map((t) => `${t.kind}:${t.text}`);

describe("tokenize", () => {
  it("classifies every part of a query", () => {
    expect(kinds('app="joomla" && (domain=="go.id" || status_code!="404")')).toEqual([
      "field:app", 'op:=', 'string:"joomla"', "logic:&&", "paren:(", "field:domain", "op:==", 'string:"go.id"',
      "logic:||", "field:status_code", "op:!=", 'string:"404"', "paren:)",
    ]);
  });
  it("handles escapes and unterminated strings", () => {
    expect(kinds('server="a\\"b"')).toEqual(["field:server", "op:=", 'string:"a\\"b"']);
    expect(kinds('app="x')).toEqual(["field:app", "op:=", 'error:"x']);
  });
  it("marks unknown fields and stray characters", () => {
    expect(kinds('nope="x" ; app="y"', new Set(["app"]))).toEqual(["unknownField:nope", "op:=", 'string:"x"', "error:;", "field:app", "op:=", 'string:"y"']);
  });
  it("keeps every character, so the overlay lines up with the input", () => {
    const q = '  app = "x"\t&&  ( "y" ) $';
    expect(tokenize(q).map((t) => t.text).join("")).toBe(q);
  });
});

describe("andCondition", () => {
  it("appends, wraps || queries and skips duplicates", () => {
    expect(andCondition("", 'app="x"')).toBe('app="x"');
    expect(andCondition('app="x"', 'status_code="200"')).toBe('app="x" && status_code="200"');
    expect(andCondition('app="x" || app="y"', 'server="nginx"')).toBe('(app="x" || app="y") && server="nginx"');
    expect(andCondition('app="x" && server="nginx"', 'server="nginx"')).toBe('app="x" && server="nginx"');
  });
  it("quotes values", () => {
    expect(quote('a"b\\c')).toBe('"a\\"b\\\\c"');
  });
});
