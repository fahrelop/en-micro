// Tokenizer for syntax highlighting in the query bar. It mirrors the Go lexer
// in internal/query (the server stays the judge of validity): field names,
// operators, quoted values, && / ||, parentheses, and anything else as error.

export type TokenKind = "space" | "field" | "unknownField" | "op" | "string" | "logic" | "paren" | "error";
export type Token = { kind: TokenKind; text: string; start: number };

const identRe = /[A-Za-z0-9_.]/;

export function tokenize(q: string, knownFields?: ReadonlySet<string>): Token[] {
  const out: Token[] = [];
  let i = 0;
  while (i < q.length) {
    const c = q[i];
    const start = i;
    if (c === " " || c === "\t" || c === "\n") {
      while (i < q.length && /\s/.test(q[i])) i++;
      out.push({ kind: "space", text: q.slice(start, i), start });
    } else if (c === "(" || c === ")") {
      i++;
      out.push({ kind: "paren", text: c, start });
    } else if (q.startsWith("&&", i) || q.startsWith("||", i)) {
      i += 2;
      out.push({ kind: "logic", text: q.slice(start, i), start });
    } else if (q.startsWith("==", i) || q.startsWith("!=", i)) {
      i += 2;
      out.push({ kind: "op", text: q.slice(start, i), start });
    } else if (c === "=") {
      i++;
      out.push({ kind: "op", text: c, start });
    } else if (c === '"') {
      i++;
      let closed = false;
      while (i < q.length) {
        if (q[i] === "\\" && (q[i + 1] === '"' || q[i + 1] === "\\")) {
          i += 2;
          continue;
        }
        if (q[i] === '"') {
          closed = true;
          i++;
          break;
        }
        i++;
      }
      out.push({ kind: closed ? "string" : "error", text: q.slice(start, i), start });
    } else if (identRe.test(c)) {
      while (i < q.length && identRe.test(q[i])) i++;
      const text = q.slice(start, i);
      const unknown = knownFields && knownFields.size > 0 && !knownFields.has(text.toLowerCase());
      out.push({ kind: unknown ? "unknownField" : "field", text, start });
    } else {
      i++;
      out.push({ kind: "error", text: c, start });
    }
  }
  return out;
}

/** Appends a condition with &&, wrapping an existing || query in parentheses. */
export function andCondition(q: string, cond: string): string {
  const t = q.trim();
  if (!t) return cond;
  if (t.includes(cond)) return t;
  const hasOr = tokenize(t).some((tok) => tok.kind === "logic" && tok.text === "||");
  return `${hasOr ? `(${t})` : t} && ${cond}`;
}

/** Quotes a value for the query language. */
export function quote(v: string): string {
  return `"${v.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
}
