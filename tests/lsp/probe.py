"""Asks `goc lsp` for hovers in a file and prints each reply's text.

usage: python3 -I probe.py <goc> <file> <line>:<col>...
(lines and columns 1-based, as an editor shows them)
"""

import json
import os
import subprocess
import sys


def frame(msg):
    body = json.dumps(msg).encode()
    return b"Content-Length: %d\r\n\r\n" % len(body) + body


def read_messages(data):
    out = []
    while data:
        head, _, rest = data.partition(b"\r\n\r\n")
        length = int(head.split(b":")[1])
        out.append(json.loads(rest[:length]))
        data = rest[length:]
    return out


def main():
    goc, path = sys.argv[1], os.path.abspath(sys.argv[2])
    positions = [tuple(int(n) - 1 for n in p.split(":")) for p in sys.argv[3:]]
    uri = "file://" + path
    with open(path) as f:
        text = f.read()
    msgs = [
        {"jsonrpc": "2.0", "id": 0, "method": "initialize",
         "params": {"capabilities": {}}},
        {"jsonrpc": "2.0", "method": "initialized", "params": {}},
        {"jsonrpc": "2.0", "method": "textDocument/didOpen",
         "params": {"textDocument": {"uri": uri, "languageId": "goc",
                                     "version": 1, "text": text}}},
    ]
    for i, (line, col) in enumerate(positions):
        msgs.append({"jsonrpc": "2.0", "id": i + 1,
                     "method": "textDocument/hover",
                     "params": {"textDocument": {"uri": uri},
                                "position": {"line": line,
                                             "character": col}}})
    msgs.append({"jsonrpc": "2.0", "id": len(positions) + 1,
                 "method": "shutdown"})
    msgs.append({"jsonrpc": "2.0", "method": "exit"})
    proc = subprocess.run([goc, "lsp"],
                          input=b"".join(frame(m) for m in msgs),
                          capture_output=True, timeout=120)
    replies = {m["id"]: m for m in read_messages(proc.stdout) if "id" in m}
    for i, (line, col) in enumerate(positions):
        result = replies.get(i + 1, {}).get("result") or {}
        value = result.get("contents", {}).get("value", "")
        value = value.removeprefix("```go\n").removesuffix("\n```")
        print("%d:%d: %s" % (line + 1, col + 1, value.replace("\n", " ")))


main()
