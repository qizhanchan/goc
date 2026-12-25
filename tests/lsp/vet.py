"""goc vet's findings in `goc lsp`: the token checks and the typed ones on an
open file, with the check as the code, and //goc:nolint honoured; an edit
brings the findings of the new text. scripts/goc_check.sh compares the
output with tests/lsp/vet.want.

usage: python3 -I vet.py <goc>
"""

import os
import sys
import tempfile

# python3 -I leaves the script's directory out of sys.path.
src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "session.py")).read()
ns = {"__name__": "session"}
exec(src[:src.index("\ndef hover_text")], ns)
Server = ns["Server"]

TEXT = """package main

import "fmt"

type Job struct{ err ?error }

func scale(move n int) int { return n }

func main() {
	x := 1
	x = x
	s := "a"
	t := move s //goc:nolint redundantmove the last use
	//goc:nolint assign nothing here
	fmt.Println(x, t, scale(2), Job{}.err == nil)
}
"""


def main():
    with tempfile.TemporaryDirectory() as d:
        path = os.path.join(os.path.realpath(d), "main.goc")
        with open(path, "w") as f:
            f.write(TEXT)
        uri = "file://" + path
        s = Server(sys.argv[1])
        s.send({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"capabilities": {}}})
        s.reply(1)
        s.send({"jsonrpc": "2.0", "method": "initialized", "params": {}})
        s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": {
            "textDocument": {"uri": uri, "languageId": "goc", "version": 1, "text": TEXT}}})
        show("open", s.notification("textDocument/publishDiagnostics"))
        text = TEXT.replace("move n", "n").replace("?error", "error").replace("\tx = x\n", "")
        text = text.replace("\t//goc:nolint assign nothing here\n", "")
        s.send({"jsonrpc": "2.0", "method": "textDocument/didChange", "params": {
            "textDocument": {"uri": uri, "version": 2}, "contentChanges": [{"text": text}]}})
        show("fixed", s.notification("textDocument/publishDiagnostics"))
        s.send({"jsonrpc": "2.0", "id": 2, "method": "shutdown"})
        s.reply(2)
        s.send({"jsonrpc": "2.0", "method": "exit"})


def show(what, m):
    if not isinstance(m, dict):
        print(what, m)
        return
    ds = m["params"]["diagnostics"]
    print("%s: %d" % (what, len(ds)))
    for x in ds:
        r = x["range"]
        print("  %d:%d-%d:%d severity %d %s [%s] %s" % (
            r["start"]["line"] + 1, r["start"]["character"] + 1, r["end"]["line"] + 1, r["end"]["character"] + 1,
            x["severity"], x["source"], x.get("code"), x["message"][:60]))


main()
