"""A directory that holds a package, its own tests (`package lib`) and its
external tests (`package lib_test`): `goc lsp` checks the three as Go
does, the external tests as a package of their own that imports lib.

usage: python3 -I mixed.py <goc>

Prints one line per step; scripts/goc_check.sh compares it with
tests/lsp/mixed.want.
"""

import os
import queue
import sys
import tempfile

# python3 -I leaves the script's directory out of sys.path.
src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "session.py")).read()
ns = {"__name__": "session"}
exec(src[:src.index("\ndef hover_text")], ns)
Server = ns["Server"]

LIB = "package lib\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc sub(a, b int) int {\n\treturn a - b\n}\n"
IN = ('package lib\n\nimport "testing"\n\nfunc TestSub(t *testing.T) {\n'
      '\tif sub(3, 1) != 2 {\n\t\tt.Fatal("sub")\n\t}\n}\n')
EXT = ('package lib_test\n\nimport (\n\t"example.com/m/lib"\n\t"testing"\n)\n\n'
       'func TestAdd(t *testing.T) {\n\tif lib.Add(1, 2) != 3 {\n\t\tt.Fatal("add")\n\t}\n}\n')
EXT_BAD = EXT.replace("lib.Add(1, 2)", "lib.sub(1, 2)")


def settle(s, last, done, quiet=1.0, limit=120.0):
    """Diagnostics until done(last) holds (a loaded machine checks slowly),
    then until none comes for `quiet` seconds: the last per file."""
    import time
    end = time.time() + limit
    while True:
        ok = done(last)
        try:
            m = s.msgs.get(timeout=quiet if ok else max(0.1, end - time.time()))
        except queue.Empty:
            return
        if m is None:
            return
        if m.get("method") == "textDocument/publishDiagnostics":
            last[os.path.basename(m["params"]["uri"])] = [
                d["message"] for d in m["params"]["diagnostics"]]
        if not ok and time.time() > end:
            return


ROOT = ""


def show(step, last):
    for name in sorted(last):
        print("%s: %s: %d" % (step, name, len(last[name])))
        for msg in last[name]:
            print("   ", msg.replace(ROOT, "$ROOT"))


def main():
    goc = sys.argv[1]
    with tempfile.TemporaryDirectory() as d:
        d = os.path.realpath(d)
        global ROOT
        ROOT = d
        os.mkdir(os.path.join(d, "lib"))
        files = {"goc.mod": "module example.com/m\n", "lib/lib.goc": LIB,
                 "lib/lib_test.goc": IN, "lib/ext_test.goc": EXT}
        for name, text in files.items():
            with open(os.path.join(d, name), "w") as f:
                f.write(text)
        uri = lambda name: "file://" + os.path.join(d, name)
        s = Server(goc)
        s.send({"jsonrpc": "2.0", "id": 1, "method": "initialize",
                "params": {"rootUri": "file://" + d, "capabilities": {}}})
        r = s.reply(1)
        print("initialize:", "ok" if isinstance(r, dict) and "result" in r else r)
        s.send({"jsonrpc": "2.0", "method": "initialized", "params": {}})
        last = {}
        for name in ("lib/lib.goc", "lib/lib_test.goc", "lib/ext_test.goc"):
            s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
                    "params": {"textDocument": {"uri": uri(name), "languageId": "goc",
                                                "version": 1, "text": files[name]}}})
        settle(s, last, lambda l: len(l) == 3)
        show("open", last)

        # The external tests see the exported names only.
        s.send({"jsonrpc": "2.0", "method": "textDocument/didChange",
                "params": {"textDocument": {"uri": uri("lib/ext_test.goc"), "version": 2},
                           "contentChanges": [{"text": EXT_BAD}]}})
        settle(s, last, lambda l: len(l["ext_test.goc"]) == 1)
        show("unexported", last)
        s.send({"jsonrpc": "2.0", "method": "textDocument/didChange",
                "params": {"textDocument": {"uri": uri("lib/ext_test.goc"), "version": 3},
                           "contentChanges": [{"text": EXT}]}})
        settle(s, last, lambda l: len(l["ext_test.goc"]) == 0)
        show("fixed", last)

        # References to Add, asked from lib.goc, reach both test packages.
        s.send({"jsonrpc": "2.0", "id": 2, "method": "textDocument/references",
                "params": {"textDocument": {"uri": uri("lib/lib.goc")},
                           "position": {"line": 2, "character": 6},
                           "context": {"includeDeclaration": False}}})
        r = s.reply(2)
        if isinstance(r, dict) and isinstance(r.get("result"), list):
            print("references:", sorted(os.path.basename(x["uri"]) for x in r["result"]))
        else:
            print("references:", r)

        # Hover in the external test file resolves through the import.
        s.send({"jsonrpc": "2.0", "id": 3, "method": "textDocument/hover",
                "params": {"textDocument": {"uri": uri("lib/ext_test.goc")},
                           "position": {"line": 8, "character": 9}}})
        r = s.reply(3)
        v = r.get("result") if isinstance(r, dict) else r
        print("hover:", v["contents"]["value"].replace("\n", " ") if isinstance(v, dict) else v)
        s.proc.stdin.close()


main()
