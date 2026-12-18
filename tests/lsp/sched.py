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


main()
