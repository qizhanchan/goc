"""What `goc lsp` answers while packages are being checked, over a module of
two packages written to a temporary directory (compiler/lsp_sched.goc);
scripts/goc_check.sh compares the output with tests/lsp/sched.want.

usage: python3 -I sched.py <goc>
"""

import os
import sys
import tempfile

# python3 -I leaves the script's directory out of sys.path.
src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "session.py")).read()
ns = {"__name__": "session"}
exec(src[:src.index("\ndef hover_text")], ns)
Server, TIMEOUT = ns["Server"], ns["TIMEOUT"]

LIB = "package lib\n\nfunc Twice(x int) int {\n\treturn x * 2\n}\n\nfunc Half(x int) int {\n\treturn x / 2\n}\n"
MAIN = 'package main\n\nimport (\n\t"example.com/m/lib"\n\t"fmt"\n)\n\nfunc main() {\n\tfmt.Println(lib.Twice(2), lib.Half(4))\n}\n'


def main():
    goc = sys.argv[1]
    with tempfile.TemporaryDirectory() as d:
        run(goc, os.path.realpath(d))
    with tempfile.TemporaryDirectory() as d:
        run_refs(goc, os.path.realpath(d))
    with tempfile.TemporaryDirectory() as d:
        run_slow(goc, os.path.realpath(d))
    with tempfile.TemporaryDirectory() as d:
        run_work(goc, os.path.realpath(d))


def run(goc, d):
    files = {"goc.mod": "module example.com/m\n", "main.goc": MAIN, "lib/lib.goc": LIB}
    os.mkdir(os.path.join(d, "lib"))
    for n, t in files.items():
        with open(os.path.join(d, n), "w") as f:
            f.write(t)
    uri = {n: "file://" + os.path.join(d, n) for n in files}
    s = Server(goc)
    ids = [0]

    def note(method, params):
        s.send({"jsonrpc": "2.0", "method": method, "params": params})

    def ask(method, name, text, find, **more):
        i = text.index(find)
        ids[0] += 1
        p = {"textDocument": {"uri": uri[name]},
             "position": {"line": text.count("\n", 0, i), "character": i - text.rfind("\n", 0, i) - 1}}
        p.update(more)
        s.send({"jsonrpc": "2.0", "id": ids[0], "method": method, "params": p})
        return ids[0]

    def until(id):
        """The reply to a request, and the diagnostics shown before it."""
        diags = []
        while True:
            m = s.msgs.get(timeout=TIMEOUT)
            if m is None:
                return "EOF", diags
            if m.get("method") == "textDocument/publishDiagnostics":
                diags.append((os.path.basename(m["params"]["uri"]), len(m["params"]["diagnostics"])))
            elif m.get("id") == id and "method" not in m:
                return m.get("result", m.get("error")), diags

    def loc(r):
        return r if not isinstance(r, dict) or "uri" not in r else \
            "%s:%d" % (os.path.relpath(r["uri"][7:], d), r["range"]["start"]["line"] + 1)

    def did_open(name, text):
        note("textDocument/didOpen", {"textDocument": {"uri": uri[name], "languageId": "goc", "version": 1, "text": text}})

    def change(name, version, text):
        note("textDocument/didChange", {"textDocument": {"uri": uri[name], "version": version}, "contentChanges": [{"text": text}]})

    s.send({"jsonrpc": "2.0", "id": "init", "method": "initialize", "params": {
        "rootUri": "file://" + d, "capabilities": {"workspace": {"didChangeWatchedFiles": {"dynamicRegistration": True}}}}})
    s.reply("init")
    note("initialized", {})
    print("registers:", s.notification("client/registerCapability")["params"]["registrations"][0]["method"])
    s.send({"jsonrpc": "2.0", "id": "goc-watch", "result": None})  # not a request: no answer

    did_open("main.goc", MAIN)
    r, dg = until(ask("textDocument/definition", "main.goc", MAIN, "Twice"))
    print("definition, package not checked yet:", loc(r), "diagnostics before it:", dg)

    # After an edit: at once, from the last index, the lines moved.
    edited = MAIN.replace("func main", "// a note\n\nfunc main")
    change("main.goc", 2, edited)
    r, dg = until(ask("textDocument/definition", "main.goc", edited, "Half"))
    print("definition right after an edit:", loc(r), "diagnostics before it:", dg)
    # On the edited line the index does not know the name: checked first.
    called = edited.replace("lib.Half(4)", "lib.Half(lib.Twice(4))")
    change("main.goc", 3, called)
    r, dg = until(ask("textDocument/definition", "main.goc", called, "Twice(4"))
    print("definition on an edited line:", loc(r), "diagnostics before it:", dg)

    # A dependency's file, through the index of the package importing it.
    did_open("lib/lib.goc", LIB)
    r, dg = until(ask("textDocument/definition", "lib/lib.goc", LIB, "x * 2"))
    print("definition in a package just opened:", loc(r))

    # An unsaved edit of a dependency reaches the importer.
    moved = "// moved\n" + LIB.replace("func Half", "func Third")
    change("lib/lib.goc", 2, moved)
    r, dg = until(ask("textDocument/hover", "main.goc", called, "Twice(2"))
    print("after the dependency lost Half, the importer:", dg)
    r, dg = until(ask("textDocument/definition", "main.goc", called, "Twice(2"))
    print("definition in the moved dependency:", loc(r))

    # References reach the packages that import this one.
    r, _ = until(ask("textDocument/references", "lib/lib.goc", moved, "Twice", context={"includeDeclaration": True}))
    print("references across packages:", " ".join(sorted(loc(x) for x in r)))
    # The importers found are remembered until a .goc file changes: a new
    # one appears in the next answer.
    os.mkdir(os.path.join(d, "use"))
    with open(os.path.join(d, "use", "use.goc"), "w") as f:
        f.write('package use\n\nimport "example.com/m/lib"\n\nfunc Four() int {\n\treturn lib.Twice(2)\n}\n')
    note("workspace/didChangeWatchedFiles", {"changes": [{"uri": "file://" + os.path.join(d, "use", "use.goc"), "type": 1}]})
    r, _ = until(ask("textDocument/references", "lib/lib.goc", moved, "Twice", context={"includeDeclaration": True}))
    print("references after a new importer:", " ".join(sorted(loc(x) for x in r)))
    # The root is walked once, on a thread of its own; a file in a
    # directory it did not see is found from the change reported.
    ids[0] += 1
    s.send({"jsonrpc": "2.0", "id": ids[0], "method": "workspace/symbol", "params": {"query": "Four"}})
    r, _ = until(ids[0])
    print("workspace/symbol in a new directory:", " ".join(x["name"] + "@" + loc(x["location"]) for x in r))

    # A change on disk nobody reported, found at the next save.
    with open(os.path.join(d, "extra.goc"), "w") as f:
        f.write("package main\n\nfunc extra() int { return 1 }\n")
    uses = called.replace("lib.Twice(2)", "extra()")
    change("main.goc", 4, uses)
    note("textDocument/didSave", {"textDocument": {"uri": uri["main.goc"]}})
    r, _ = until(ask("textDocument/definition", "main.goc", uses, "extra()"))
    print("definition in a new file:", loc(r))

    # A request given up while its package is checked is answered so.
    change("main.goc", 5, uses + "\n")
    i = ask("textDocument/hover", "main.goc", uses, "extra()")
    note("$/cancelRequest", {"id": i})
    r, _ = until(i)
    print("cancelled:", r["code"] if "code" in r else r)

    # The session ends after the requests before it.
    change("main.goc", 6, uses)
    i = ask("textDocument/hover", "main.goc", uses, "extra()")
    s.send({"jsonrpc": "2.0", "id": "bye", "method": "shutdown"})
    note("exit", None)
    r, _ = until(i)
    print("hover before shutdown:", "extra" in str(r))
    print("shutdown:", until("bye")[0], "exit status:", s.proc.wait(timeout=TIMEOUT))


# References over more importers than there are checker threads, through
# test files (the package's own and an importer's that imports it only in
# its tests), after an edit (importers read as they were, their lines
# mapped), rename, and implementations in other packages.
RLIB = ("package lib\n\ntype Shape interface {\n\tArea() int\n}\n\n"
        "func Twice(x int) int {\n\treturn helper(x) * 2\n}\n\nfunc helper(x int) int {\n\treturn x\n}\n")
RLIB_TEST = ('package lib\n\nimport "testing"\n\nfunc TestTwice(t *testing.T) {\n'
             '\tif Twice(helper(1)) != 2 {\n\t\tt.Fatal("no")\n\t}\n}\n')


def importer(name):
    return ('package %s\n\nimport "example.com/r/lib"\n\ntype Sq%s struct{ N int }\n\n'
            'func (q *const Sq%s) Area() int {\n\treturn lib.Twice(q.N)\n}\n') % (name, name, name)


def run_refs(goc, d):
    files = {"goc.mod": "module example.com/r\n", "lib/lib.goc": RLIB, "lib/lib_test.goc": RLIB_TEST,
             "t/t.goc": "package t\n\nfunc One() int { return 1 }\n",
             "t/t_test.goc": 'package t\n\nimport (\n\t"example.com/r/lib"\n\t"testing"\n)\n\n'
                             'func TestT(t *testing.T) {\n\t_ = lib.Twice(One())\n}\n'}
    for n in ("a1", "a2", "a3", "a4"):
        files[n + "/" + n + ".goc"] = importer(n)
    files["u/u.goc"] = "package u\n\nfunc Eight() int {\n\treturn lib.Twice(4)\n}\n"
    for n, t in files.items():
        os.makedirs(os.path.dirname(os.path.join(d, n)), exist_ok=True)
        with open(os.path.join(d, n), "w") as f:
            f.write(t)
    uri = "file://" + os.path.join(d, "lib/lib.goc")
    published = set()
    s = Server(goc)
    ids = [0]

    def ask(method, text, find, **more):
        i = text.index(find)
        ids[0] += 1
        p = {"textDocument": {"uri": uri},
             "position": {"line": text.count("\n", 0, i), "character": i - text.rfind("\n", 0, i) - 1}}
        p.update(more)
        s.send({"jsonrpc": "2.0", "id": ids[0], "method": method, "params": p})
        while True:
            r = s.msgs.get(timeout=TIMEOUT)
            if r.get("method") == "textDocument/publishDiagnostics":
                published.add(os.path.relpath(r["params"]["uri"][7:], d))
            elif r.get("id") == ids[0] and "method" not in r:
                return r.get("result", r.get("error"))

    def locs(r):
        return " ".join(sorted("%s:%d" % (os.path.relpath(x["uri"][7:], d), x["range"]["start"]["line"] + 1) for x in r))

    s.send({"jsonrpc": "2.0", "id": "init", "method": "initialize", "params": {"rootUri": "file://" + d,
                                                                             "capabilities": {"window": {"workDoneProgress": True}}}})
    s.reply("init")
    s.send({"jsonrpc": "2.0", "method": "initialized", "params": {}})
    # The walk of the root for workspace symbols is shown as progress.
    seen = []
    while len(seen) < 3:
        m = s.msgs.get(timeout=TIMEOUT)
        if m.get("method") == "window/workDoneProgress/create":
            seen.append("create")
            s.send({"jsonrpc": "2.0", "id": m["id"], "result": None})
        elif m.get("method") == "$/progress":
            v = m["params"]["value"]
            seen.append(v["kind"] + (" " + v["title"] if "title" in v else ""))
    print("progress:", " | ".join(seen))
    s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
            "params": {"textDocument": {"uri": uri, "languageId": "goc", "version": 1, "text": RLIB}}})
    ctx = {"context": {"includeDeclaration": False}}
    print("references of Twice:", locs(ask("textDocument/references", RLIB, "Twice", **ctx)))
    print("references of helper:", locs(ask("textDocument/references", RLIB, "helper(x int", **ctx)))
    print("implementations of Shape:", locs(ask("textDocument/implementation", RLIB, "Shape")))
    # Two lines above Twice: the importers are not checked again first.
    moved = "// one\n// two\n" + RLIB
    s.send({"jsonrpc": "2.0", "method": "textDocument/didChange",
            "params": {"textDocument": {"uri": uri, "version": 2}, "contentChanges": [{"text": moved}]}})
    print("references after an edit:", locs(ask("textDocument/references", moved, "Twice", **ctx)))
    r = ask("textDocument/rename", moved, "Twice", newName="Double")
    print("rename Twice:", " ".join(sorted("%s=%d" % (os.path.relpath(u[7:], d), len(e)) for u, e in r["changes"].items())))
    # Importers checked for references show no diagnostics: none sent.
    print("diagnostics sent for:", " ".join(sorted(published)))
    # A package of the module used without its import.
    uu = "file://" + os.path.join(d, "u/u.goc")
    s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
            "params": {"textDocument": {"uri": uu, "languageId": "goc", "version": 1, "text": files["u/u.goc"]}}})
    while True:
        m = s.notification("textDocument/publishDiagnostics")
        if m["params"]["uri"] == uu:
            break
    dg = m["params"]["diagnostics"]
    ids[0] += 1
    s.send({"jsonrpc": "2.0", "id": ids[0], "method": "textDocument/codeAction", "params": {
        "textDocument": {"uri": uu}, "range": dg[0]["range"], "context": {"diagnostics": dg}}})
    r = s.reply(ids[0])["result"]
    print("code actions for lib:", " | ".join(a["title"] for a in r))
    s.proc.kill()


# A package whose check takes long (a quarter of a million lines): what
# is under the cursor is answered from the last index once it has waited
# lspStaleAfter, before the check ends (no diagnostics come first).
def run_slow(goc, d):
    body = ["package main\n\nimport \"fmt\"\n"]
    for i in range(30000):
        body.append("func f%d(x int) int {\n\ty := x + %d\n\tif y > 3 {\n\t\treturn y * 2\n\t}\n\treturn y\n}\n" % (i, i))
    body.append("func main() {\n\tfmt.Println(f1(2))\n}\n")
    text = "\n".join(body)
    with open(os.path.join(d, "goc.mod"), "w") as f:
        f.write("module example.com/slow\n")
    with open(os.path.join(d, "main.goc"), "w") as f:
        f.write(text)
    uri = "file://" + os.path.join(d, "main.goc")
    env = {k: v for k, v in os.environ.items() if k != "GOC_LSP_STALE_MS"}
    s = Server(goc, env)
    s.send({"jsonrpc": "2.0", "id": "init", "method": "initialize", "params": {"rootUri": "file://" + d, "capabilities": {}}})
    s.reply("init")
    s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
            "params": {"textDocument": {"uri": uri, "languageId": "goc", "version": 1, "text": text}}})
    s.notification("textDocument/publishDiagnostics")
    i = text.index("f1(2)")
    pos = {"line": text.count("\n", 0, i), "character": i - text.rfind("\n", 0, i) - 1}
    for n, method in enumerate(("textDocument/hover", "textDocument/completion", "textDocument/definition")):
        s.send({"jsonrpc": "2.0", "method": "textDocument/didChange", "params": {
            "textDocument": {"uri": uri, "version": 2 + n}, "contentChanges": [{"text": text + "\n" * (n + 1)}]}})
        s.send({"jsonrpc": "2.0", "id": n, "method": method,
                "params": {"textDocument": {"uri": uri}, "position": dict(pos, character=pos["character"] + (2 if n == 1 else 0))}})
        diags = 0
        while True:
            m = s.msgs.get(timeout=TIMEOUT)
            if m.get("method") == "textDocument/publishDiagnostics":
                diags += 1
            elif m.get("id") == n:
                break
        r = m.get("result")
        what = (r["contents"]["value"].split("\n")[1] if n == 0 else
                "f1 in items: %s" % any(x["label"] == "f1" for x in r["items"]) if n == 1 else
                "line %d" % (r["range"]["start"]["line"] + 1))
        print("%s during a long check: %s; diagnostics before it: %d" % (method.split("/")[1], what, diags))
    s.proc.kill()


# A goc.work that appears, breaks and is repaired: the packages open are
# checked again, and references and completion reach its other modules.
def run_work(goc, d):
    main_go = 'package main\n\nimport "example.com/lib"\n\nfunc main() {\n\t_ = lib.Twice(2)\n}\n'
    lib = "package lib\n\nfunc Twice(x int) int {\n\treturn x * 2\n}\n"
    files = {"app/goc.mod": "module example.com/app\n", "app/main.goc": main_go,
             "lib/goc.mod": "module example.com/lib\n", "lib/lib.goc": lib}
    for n, t in files.items():
        os.makedirs(os.path.dirname(os.path.join(d, n)), exist_ok=True)
        with open(os.path.join(d, n), "w") as f:
            f.write(t)
    uri = "file://" + os.path.join(d, "app/main.goc")
    s = Server(goc, {k: v for k, v in os.environ.items() if k != "GOCWORK"})
    s.send({"jsonrpc": "2.0", "id": "init", "method": "initialize", "params": {"rootUri": "file://" + d, "capabilities": {}}})
    s.reply("init")

    def diags():
        m = s.notification("textDocument/publishDiagnostics")
        return [x["message"].replace(d + "/", "") for x in m["params"]["diagnostics"]]

    def work(text, kind):
        with open(os.path.join(d, "goc.work"), "w") as f:
            f.write(text)
        s.send({"jsonrpc": "2.0", "method": "workspace/didChangeWatchedFiles",
                "params": {"changes": [{"uri": "file://" + os.path.join(d, "goc.work"), "type": kind}]}})
        return diags()

    def ask(id, method, text, find, name, **more):
        i = text.index(find)
        p = {"textDocument": {"uri": "file://" + os.path.join(d, name)},
             "position": {"line": text.count("\n", 0, i), "character": i - text.rfind("\n", 0, i) - 1}}
        p.update(more)
        s.send({"jsonrpc": "2.0", "id": id, "method": method, "params": p})
        return s.reply(id)["result"]

    s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
            "params": {"textDocument": {"uri": uri, "languageId": "goc", "version": 1, "text": main_go}}})
    print("without goc.work:", diags())
    print("goc.work appears:", work("use (\n\t./app\n\t./lib\n)\n", 1))
    r = ask(1, "textDocument/definition", main_go, "Twice", "app/main.goc")
    print("definition in another module:", os.path.relpath(r["uri"][7:], d))
    r = ask(2, "textDocument/references", main_go, "Twice", "app/main.goc", context={"includeDeclaration": True})
    print("references:", " ".join(sorted(os.path.relpath(x["uri"][7:], d) for x in r)))
    print("goc.work breaks:", work("use ./app\nuses ./lib\n", 2))
    print("goc.work repaired:", work("use ./app\nuse ./lib\n", 2))
    typed = main_go.replace("example.com/lib", "example.com/l")
    s.send({"jsonrpc": "2.0", "method": "textDocument/didChange",
            "params": {"textDocument": {"uri": uri, "version": 2}, "contentChanges": [{"text": typed}]}})
    r = ask(3, "textDocument/completion", typed, "\"\n\nfunc", "app/main.goc")
    print("import completion:", " ".join(x["label"] for x in r["items"] if x["label"].startswith("example.com/")))
    s.proc.kill()


main()
