"""Drives every `goc lsp` feature over tests/lsp/features and prints one
compact line per answer; scripts/goc_check.sh compares it with
tests/lsp/features.want.

usage: python3 -I features.py <goc> <dir>    (dir: tests/lsp/features)

Positions are written `line:col`, 1-based, col in UTF-16 code units (the
fixture has Chinese text, so byte and UTF-16 columns differ).
"""

import json
import os
import queue
import subprocess
import sys
import threading

TIMEOUT = 60


def frame(msg):
    body = json.dumps(msg).encode()
    return b"Content-Length: %d\r\n\r\n" % len(body) + body


class Server:
    def __init__(self, goc, root):
        # A check slowed down by a loaded machine is still waited for
        # (session.py's STALE_ENV).
        self.proc = subprocess.Popen([goc, "lsp"], stdin=subprocess.PIPE,
                                     stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                     env=dict(os.environ, GOC_LSP_STALE_MS="10000"))
        self.msgs = queue.Queue()
        self.diags = {}
        self.next_id = 100
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self):
        out = self.proc.stdout
        while True:
            head = b""
            while not head.endswith(b"\r\n\r\n"):
                c = out.read(1)
                if not c:
                    self.msgs.put(None)
                    return
                head += c
            n = 0
            for line in head.split(b"\r\n"):
                if line.lower().startswith(b"content-length:"):
                    n = int(line.split(b":")[1])
            self.msgs.put(json.loads(out.read(n)))

    def send(self, msg):
        self.proc.stdin.write(frame(msg))
        self.proc.stdin.flush()

    def request(self, method, params):
        self.next_id += 1
        i = self.next_id
        self.send({"jsonrpc": "2.0", "id": i, "method": method, "params": params})
        while True:
            try:
                m = self.msgs.get(timeout=TIMEOUT)
            except queue.Empty:
                return "TIMEOUT"
            if m is None:
                return "EOF"
            if m.get("method") == "textDocument/publishDiagnostics":
                self.diags[os.path.basename(m["params"]["uri"])] = m["params"]["diagnostics"]
                continue
            if m.get("id") == i:
                if "error" in m:
                    return {"error": m["error"]["message"]}
                return m.get("result")

    def notify(self, method, params):
        self.send({"jsonrpc": "2.0", "method": method, "params": params})


def pos(p):
    return "%d:%d" % (p["line"] + 1, p["character"] + 1)


def rng(r):
    return pos(r["start"]) + "-" + pos(r["end"])


def loc(l):
    return os.path.basename(l["uri"]) + ":" + rng(l["range"])


def main():
    goc, d = sys.argv[1], os.path.abspath(sys.argv[2])
    files = {}
    for name in ("shapes.goc", "util.goc"):
        with open(os.path.join(d, name), encoding="utf-8") as f:
            files[name] = f.read()
    uri = {n: "file://" + os.path.join(d, n) for n in files}

    def at(name, text, nth=0, delta=0):
        """The LSP position of the nth occurrence of text in a file."""
        src = files[name]
        i = -1
        for _ in range(nth + 1):
            i = src.index(text, i + 1)
        i += delta
        line = src.count("\n", 0, i)
        col16 = len(src[src.rfind("\n", 0, i) + 1:i].encode("utf-16-le")) // 2
        return {"textDocument": {"uri": uri[name]}, "position": {"line": line, "character": col16}}

    s = Server(goc, d)
    r = s.request("initialize", {"rootUri": "file://" + d, "capabilities": {
        "textDocument": {"completion": {"completionItem": {"snippetSupport": True}}}}})
    caps = r["capabilities"]
    print("initialize:", caps["positionEncoding"], "sync", caps["textDocumentSync"]["change"],
          "providers", len([k for k in caps if k.endswith("Provider")]))
    s.notify("initialized", {})
    for n in files:
        s.notify("textDocument/didOpen", {"textDocument": {"uri": uri[n], "languageId": "goc", "version": 1, "text": files[n]}})

    def hover(name, text, nth=0, delta=0):
        h = s.request("textDocument/hover", at(name, text, nth, delta))
        if not isinstance(h, dict):
            return h
        return h["contents"]["value"].replace("```go\n", "").replace("\n```", "").replace("\n", " | ")

    def locs(res):
        if res is None:
            return "null"
        if isinstance(res, dict):
            if "error" in res:
                return "error: " + res["error"]
            return loc(res)
        return " ".join(sorted(loc(l) for l in res))

    # Hover and definition, on lines with Chinese text before the name.
    print("hover describe call:", hover("shapes.goc", "describe(&r"))
    print("hover Rect type:", hover("shapes.goc", "Rect{W"))
    print("hover strings pkg:", hover("shapes.goc", "strings.ToUpper"))
    print("hover ToUpper:", hover("shapes.goc", "ToUpper"))
    print("hover field W:", hover("shapes.goc", "W: 2"))
    print("hover variant:", hover("shapes.goc", "Red\n\t_", delta=0))
    print("hover pick T arg:", hover("shapes.goc", "pick(1"))
    print("hover generic body a:", hover("shapes.goc", "return a", delta=7))
    print("definition describe:", locs(s.request("textDocument/definition", at("shapes.goc", "describe(&r"))))
    print("definition Limit from util:", locs(s.request("textDocument/definition", at("util.goc", "Limit"))))
    print("definition strings qualifier:", locs(s.request("textDocument/definition", at("shapes.goc", "strings.ToUpper"))))
    print("definition after 中文:", locs(s.request("textDocument/definition", at("shapes.goc", "up, k"))))
    print("typeDefinition r:", locs(s.request("textDocument/typeDefinition", at("shapes.goc", "r := Rect"))))
    print("implementation Shape:", locs(s.request("textDocument/implementation", at("shapes.goc", "Shape interface"))))
    print("implementation Rect:", locs(s.request("textDocument/implementation", at("shapes.goc", "Rect struct"))))
    print("implementation Shape.Area:", locs(s.request("textDocument/implementation", at("shapes.goc", "Area() int\n"))))

    # References, highlight, rename.
    ctx = {"includeDeclaration": True}
    p = at("shapes.goc", "Limit = 10")
    p["context"] = ctx
    print("references Limit:", locs(s.request("textDocument/references", p)))
    p = at("util.goc", "double(x")
    p["context"] = {"includeDeclaration": False}
    print("references double (no decl):", locs(s.request("textDocument/references", p)))
    hl = s.request("textDocument/documentHighlight", at("shapes.goc", "n := s"))
    print("highlight n:", " ".join(rng(h["range"]) + "/" + str(h["kind"]) for h in hl))
    pr = s.request("textDocument/prepareRename", at("shapes.goc", "msg :="))
    print("prepareRename msg:", rng(pr["range"]), pr["placeholder"])
    print("prepareRename Sprint (std):", s.request("textDocument/prepareRename", at("shapes.goc", "Sprint")))
    p = at("util.goc", "double(x")
    p["newName"] = "twice"
    ren = s.request("textDocument/rename", p)
    print("rename double:", " ".join("%s:%s" % (os.path.basename(u), ",".join(rng(e["range"]) for e in es))
                                     for u, es in sorted(ren["changes"].items())))
    p = at("shapes.goc", "n := s")
    p["newName"] = "label"
    print("rename n to label (taken):", s.request("textDocument/rename", p))
    p["newName"] = "func"
    print("rename to keyword:", s.request("textDocument/rename", p))

    # Symbols.
    ds = s.request("textDocument/documentSymbol", {"textDocument": {"uri": uri["shapes.goc"]}})
    print("documentSymbol:", " ".join("%s(%d)[%s]" % (x["name"], x["kind"], ",".join(c["name"] for c in x.get("children", []))) for x in ds))
    ws = s.request("workspace/symbol", {"query": "dbl"})
    print("workspace/symbol dbl:", " ".join(x["name"] + "@" + loc(x["location"]) for x in ws))

    # Semantic tokens: decoded back to (line:col len type mods) for one line.
    st = s.request("textDocument/semanticTokens/full", {"textDocument": {"uri": uri["shapes.goc"]}})
    data = st["data"]
    line = col = 0
    toks = []
    for k in range(0, len(data), 5):
        dl, dc, ln, ty, md = data[k:k + 5]
        line += dl
        col = dc if dl else col + dc
        toks.append((line + 1, col + 1, ln, ty, md))
    print("semanticTokens count:", len(toks))
    msg_line = files["shapes.goc"][:files["shapes.goc"].index("msg := describe")].count("\n") + 1
    print("semanticTokens msg line:", " ".join("%d:%d/%d/t%d/m%d" % t for t in toks if t[0] == msg_line))
    zh_line = files["shapes.goc"][:files["shapes.goc"].index("\"中文\"")].count("\n") + 1
    print("semanticTokens 中文 line:", " ".join("%d:%d/%d/t%d/m%d" % t for t in toks if t[0] == zh_line))

    # Inlay hints.
    ih = s.request("textDocument/inlayHint", {"textDocument": {"uri": uri["shapes.goc"]},
                                               "range": {"start": {"line": 0, "character": 0}, "end": {"line": 999, "character": 0}}})
    print("inlayHints:", " ".join(pos(h["position"]) + "=" + h["label"] for h in sorted(ih, key=lambda h: (h["position"]["line"], h["position"]["character"]))))

    # Completion: members of a value, of a package, and names in scope.
    # Edit main: type `r.` on a new line (the buffer no longer checks).
    src = files["shapes.goc"]
    i = src.index("\tfmt.Println(\"中文\"")
    line = src.count("\n", 0, i)
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["shapes.goc"], "version": 2},
                                        "contentChanges": [{"range": {"start": {"line": line, "character": 0}, "end": {"line": line, "character": 0}},
                                                            "text": "\tr.\n\tstrings.Has\n\tde\n\tif {\n"}]})
    comp = s.request("textDocument/completion", {"textDocument": {"uri": uri["shapes.goc"]}, "position": {"line": line, "character": 3}})
    print("completion r.:", " ".join(sorted(i["label"] for i in comp["items"])))
    comp = s.request("textDocument/completion", {"textDocument": {"uri": uri["shapes.goc"]}, "position": {"line": line + 1, "character": 12}})
    print("completion strings.Has:", " ".join(sorted(i["label"] for i in comp["items"])))
    comp = s.request("textDocument/completion", {"textDocument": {"uri": uri["shapes.goc"]}, "position": {"line": line + 2, "character": 3}})
    print("completion de:", " ".join(sorted(i["label"] for i in comp["items"])))
    # While the buffer does not check, hover and definition still answer.
    print("hover describe (broken buffer):", hover("shapes.goc", "describe(&r"))
    print("diagnostics (broken buffer):", " ".join(rng(x["range"]) + " " + x["message"][:40] for x in s.diags.get("shapes.goc", [])))
    # Back to the original text.
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["shapes.goc"], "version": 3},
                                        "contentChanges": [{"text": files["shapes.goc"]}]})
    print("hover describe (fixed):", hover("shapes.goc", "describe(&r"))
    print("diagnostics (fixed):", len(s.diags.get("shapes.goc", [])))

    # Completion in context: an import path, a function as a snippet over
    # the word typed, a subsequence, the fields of a struct literal not
    # given yet, values of the type an argument takes first, and members
    # of a package not imported (choosing one adds the import).
    edited = files["shapes.goc"].replace('\t"strings"\n', '\t"strings"\n\t"strc\n', 1).replace(
        '\tfmt.Println("中文"',
        '\tdesc\n\tdscr\n\tr2 := Rect{W: 1, }\n\t_ = describe(&r, )\n\tstrconv.Ito\n\tfmt.Println("中文"', 1)
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["shapes.goc"], "version": 4},
                                        "contentChanges": [{"text": edited}]})

    def complete(marker, delta):
        i = edited.index(marker) + delta
        p = {"line": edited.count("\n", 0, i), "character": len(edited[edited.rfind("\n", 0, i) + 1:i].encode("utf-16-le")) // 2}
        c = s.request("textDocument/completion", {"textDocument": {"uri": uri["shapes.goc"]}, "position": p})
        return sorted(c["items"], key=lambda x: x.get("sortText", x["label"]))

    def edit(it):
        e = it["textEdit"]
        return "%s %s-%s %r" % (it["label"], pos(e["range"]["start"]), pos(e["range"]["end"]), e["newText"])

    items = complete('"strc', 5)
    print("completion import path:", " ".join(i["label"] for i in items[:3]), "|", edit(items[0]))
    items = complete("\tdesc\n", 5)
    print("completion snippet:", edit(items[0]), "format", items[0].get("insertTextFormat"))
    items = complete("\tdscr\n", 5)
    print("completion subsequence:", items[0]["label"])
    items = complete("Rect{W: 1, }", 11)
    print("completion literal fields:", " ".join(i["label"] for i in items if i["kind"] == 5), "|", items[0]["textEdit"]["newText"])
    items = complete("describe(&r, )", 13)
    print("completion argument of type string:", " ".join(i["label"] for i in items[:3]))
    items = complete("strconv.Ito", 11)
    print("completion package not imported:", " ".join(i["label"] for i in items),
          "| adds", " ".join(e["newText"].strip() for e in items[0].get("additionalTextEdits", [])))
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["shapes.goc"], "version": 5},
                                        "contentChanges": [{"text": files["shapes.goc"]}]})

    # Signature help inside describe(&r, |"长方形").
    sh = s.request("textDocument/signatureHelp", at("shapes.goc", "\"长方形\")"))
    sig = sh["signatures"][0]
    print("signatureHelp:", sig["label"], [sig["label"][p["label"][0]:p["label"][1]] if isinstance(p["label"], list) else p["label"] for p in sig["parameters"]], "active", sh["activeParameter"])

    # Code actions: an undefined name close to a declared one, a missing import.
    bad = files["util.goc"].replace("return x * 2", "return xx * 2 + len(sort.Ints)")
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 2}, "contentChanges": [{"text": bad}]})
    s.request("textDocument/hover", at("util.goc", "double(x"))
    dg = s.diags.get("util.goc", [])
    print("diagnostics util:", " | ".join(rng(x["range"]) + " " + x["message"] for x in dg))
    acts = s.request("textDocument/codeAction", {"textDocument": {"uri": uri["util.goc"]}, "range": dg[0]["range"] if dg else {},
                                                 "context": {"diagnostics": dg}})
    print("codeActions:", " | ".join(a["title"] for a in acts))
    acts = s.request("textDocument/codeAction", {"textDocument": {"uri": uri["util.goc"]}, "range": dg[0]["range"] if dg else {},
                                                 "context": {"diagnostics": dg, "only": ["source.organizeImports"]}})
    print("codeActions only organizeImports:", " | ".join(a["title"] + " " + a["kind"] for a in acts))
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 3}, "contentChanges": [{"text": files["util.goc"]}]})

    def apply(text, edits):
        """The text with LSP edits applied (UTF-16 columns)."""
        lines = text.split("\n")
        def off(p):
            ln = lines[p["line"]]
            return sum(len(l) + 1 for l in lines[:p["line"]]) + len(ln.encode("utf-16-le")[:p["character"] * 2].decode("utf-16-le"))
        for e in sorted(edits, key=lambda e: off(e["range"]["start"]), reverse=True):
            text = text[:off(e["range"]["start"])] + e["newText"] + text[off(e["range"]["end"]):]
        return text

    # A switch on an enum that misses a variant: its case added, or a
    # default. An unused import dropped by organizing imports.
    sw = files["util.goc"].replace("package main\n", 'package main\n\nimport "strings"\n', 1) + \
        "\nfunc colorName(c Color) string {\n\tswitch c {\n\tcase Red:\n\t\treturn \"red\"\n\t}\n\treturn \"\"\n}\n"
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 4}, "contentChanges": [{"text": sw}]})
    s.request("textDocument/hover", at("util.goc", "double(x"))
    dg = [x for x in s.diags.get("util.goc", []) if "enum" in x["message"]]
    print("diagnostics enum switch:", " | ".join(rng(x["range"]) + " " + x["message"] for x in dg))
    acts = s.request("textDocument/codeAction", {"textDocument": {"uri": uri["util.goc"]}, "range": dg[0]["range"],
                                                 "context": {"diagnostics": dg}})
    for a in acts:
        if a["kind"].startswith("refactor"):
            continue
        if a["kind"] == "quickfix":
            body = apply(sw, a["edit"]["changes"][uri["util.goc"]])
            print("codeAction %s:" % a["title"], json.dumps(body[body.index("\tswitch"):body.index("\treturn \"\"")]))
        else:
            body = apply(sw, a["edit"]["changes"][uri["util.goc"]])
            print("codeAction %s:" % a["title"], json.dumps(body[:body.index("func double")]))
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 5}, "contentChanges": [{"text": files["util.goc"]}]})

    # Formatting a badly indented copy.
    ugly = files["util.goc"].replace("\treturn x * 2", "      return x*2")
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 6}, "contentChanges": [{"text": ugly}]})
    fm = s.request("textDocument/formatting", {"textDocument": {"uri": uri["util.goc"]}, "options": {"tabSize": 4, "insertSpaces": False}})
    print("formatting:", " ".join(rng(e["range"]) + "=" + json.dumps(e["newText"]) for e in fm))
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 7}, "contentChanges": [{"text": files["util.goc"]}]})

    # Extend selection from the 3 in `return double(Limit) + double(3)`.
    sr = s.request("textDocument/selectionRange", {"textDocument": {"uri": uri["util.goc"]}, "positions": [at("util.goc", "3)")["position"]]})
    chain = []
    node = sr[0]
    while node:
        chain.append(rng(node["range"]))
        node = node.get("parent")
    print("selectionRange:", " ".join(chain))
    # Extract `double(Limit) + double(3)`; fill `Rect{}`.
    src = files["util.goc"]
    i = src.index("double(Limit)")
    j = src.index("double(3)") + len("double(3)")
    p0 = {"line": src.count("\n", 0, i), "character": i - src.rfind("\n", 0, i) - 1}
    p1 = {"line": src.count("\n", 0, j), "character": j - src.rfind("\n", 0, j) - 1}
    acts = s.request("textDocument/codeAction", {"textDocument": {"uri": uri["util.goc"]}, "range": {"start": p0, "end": p1},
                                                 "context": {"diagnostics": [], "only": ["refactor"]}})
    for a in acts:
        print("codeAction %s:" % a["title"], json.dumps(apply(src, a["edit"]["changes"][uri["util.goc"]]).split("func useDouble")[1]))
    fill = src + "\nfunc zero() Rect {\n\treturn Rect{}\n}\n"
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 8}, "contentChanges": [{"text": fill}]})
    i = fill.index("Rect{}") + 5
    p0 = {"line": fill.count("\n", 0, i), "character": i - fill.rfind("\n", 0, i) - 1}
    acts = s.request("textDocument/codeAction", {"textDocument": {"uri": uri["util.goc"]}, "range": {"start": p0, "end": p0},
                                                 "context": {"diagnostics": [], "only": ["refactor.rewrite"]}})
    for a in acts:
        print("codeAction %s:" % a["title"], json.dumps(apply(fill, a["edit"]["changes"][uri["util.goc"]]).split("func zero")[1]))
    s.notify("textDocument/didChange", {"textDocument": {"uri": uri["util.goc"], "version": 9}, "contentChanges": [{"text": files["util.goc"]}]})
    print("completionItem/resolve:", s.request("completionItem/resolve", {"label": "double", "kind": 3}))

    # Call hierarchy of double, type hierarchy of Rect.
    items = s.request("textDocument/prepareCallHierarchy", at("util.goc", "double(x"))
    print("prepareCallHierarchy:", items[0]["name"], rng(items[0]["selectionRange"]))
    inc = s.request("callHierarchy/incomingCalls", {"item": items[0]})
    print("incomingCalls:", " ".join(c["from"]["name"] + "@" + ",".join(rng(r) for r in c["fromRanges"]) for c in inc))
    items = s.request("textDocument/prepareCallHierarchy", at("util.goc", "useDouble"))
    out = s.request("callHierarchy/outgoingCalls", {"item": items[0]})
    print("outgoingCalls useDouble:", " ".join(c["to"]["name"] + "x" + str(len(c["fromRanges"])) for c in out))
    items = s.request("textDocument/prepareCallHierarchy", at("shapes.goc", "main()"))
    out = s.request("callHierarchy/outgoingCalls", {"item": items[0]})
    print("outgoingCalls main:", " ".join(sorted(c["to"]["name"] for c in out)))
    ti = s.request("textDocument/prepareTypeHierarchy", at("shapes.goc", "Rect struct"))
    sup = s.request("typeHierarchy/supertypes", {"item": ti[0]})
    print("supertypes Rect:", " ".join(x["name"] for x in sup))
    ti = s.request("textDocument/prepareTypeHierarchy", at("shapes.goc", "Shape interface"))
    sub = s.request("typeHierarchy/subtypes", {"item": ti[0]})
    print("subtypes Shape:", " ".join(x["name"] for x in sub))

    print("shutdown:", s.request("shutdown", None))
    s.notify("exit", None)
    try:
        print("exit status:", s.proc.wait(timeout=TIMEOUT))
    except subprocess.TimeoutExpired:
        s.proc.kill()
        print("exit status: TIMEOUT")


main()
