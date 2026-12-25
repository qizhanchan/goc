"""Opens main.goc of a directory in `goc lsp` and prints its diagnostics.

usage: lsp_nofetch.py GOC DIR  (scripts/mod_get_check.sh)
"""
import json
import os
import subprocess
import sys

goc, d = sys.argv[1], sys.argv[2]
path = os.path.join(d, "main.goc")
uri = "file://" + path
p = subprocess.Popen([goc, "lsp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)


def send(method, params, id=None):
    m = {"jsonrpc": "2.0", "method": method, "params": params}
    if id is not None:
        m["id"] = id
    b = json.dumps(m).encode()
    p.stdin.write(b"Content-Length: %d\r\n\r\n" % len(b) + b)
    p.stdin.flush()


def recv():
    n = 0
    while True:
        line = p.stdout.readline().strip()
        if not line:
            break
        if line.lower().startswith(b"content-length:"):
            n = int(line.split(b":")[1])
    if n == 0:
        sys.exit("goc lsp ended")
    return json.loads(p.stdout.read(n))


send("initialize", {"processId": None, "rootUri": "file://" + d, "capabilities": {}}, 1)
while recv().get("id") != 1:
    pass
send("initialized", {})
send("textDocument/didOpen", {"textDocument": {"uri": uri, "languageId": "goc", "version": 1, "text": open(path).read()}})
while True:
    m = recv()
    if m.get("method") == "textDocument/publishDiagnostics" and m["params"]["diagnostics"]:
        for x in m["params"]["diagnostics"]:
            print(x["message"])
        break
p.kill()
