"""Drives `goc lsp` the way an editor does: over pipes, one request at a
time, waiting for each reply with standard input still open (a server that
leaves its replies in a stdio buffer hangs here, Round 3 01#2).

usage: python3 -I session.py <goc> <dir>    (dir: tests/lsp/session)

Prints one line per step; scripts/goc_check.sh compares it with
tests/lsp/session.want.
"""

import json
import os
import queue
import subprocess
import sys
import threading

TIMEOUT = 30


def frame(msg):
    body = json.dumps(msg).encode()
    return b"Content-Length: %d\r\n\r\n" % len(body) + body


# A check slowed down by a loaded machine (the checks run side by side)
# is still waited for: the server answers from its last index only after
# GOC_LSP_STALE_MS (150 by default). sched.py's run_slow tests that path
# with the default.
STALE_ENV = dict(os.environ, GOC_LSP_STALE_MS="10000")


class Server:
    def __init__(self, goc, env=STALE_ENV):
        self.proc = subprocess.Popen([goc, "lsp"], stdin=subprocess.PIPE,
                                     stdout=subprocess.PIPE,
                                     stderr=subprocess.PIPE, env=env)
        self.msgs = queue.Queue()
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

    def send_raw(self, data):
        self.proc.stdin.write(data)
        self.proc.stdin.flush()

    def send(self, msg):
        self.send_raw(frame(msg))

    def reply(self, id):
        """The reply to request `id` (notifications in between are skipped)."""
        while True:
            try:
                m = self.msgs.get(timeout=TIMEOUT)
            except queue.Empty:
                return "TIMEOUT"
            if m is None:
                return "EOF"
            if m.get("id") == id and "method" not in m:
                return m

    def notification(self, method):
        while True:
            try:
                m = self.msgs.get(timeout=TIMEOUT)
            except queue.Empty:
                return "TIMEOUT"
            if m is None:
                return "EOF"
            if m.get("method") == method:
                return m


def hover_text(r):
    if not isinstance(r, dict):
        return r
    if "error" in r:
        return "error %d" % r["error"]["code"]
    res = r.get("result")
    if res is None:
        return "null"
    v = res["contents"]["value"]
    return v.removeprefix("```go\n").removesuffix("\n```").replace("\n", " ")


def main():
    goc, d = sys.argv[1], os.path.abspath(sys.argv[2])
    main_path = os.path.join(d, "main.goc")
    extra_path = os.path.join(d, "extra.goc")  # never saved: overlay only
    with open(main_path) as f:
        text = f.read()
    # A non-canonical, percent-encoded URI for main.goc: `/./` and %6D for m.
    main_uri = "file://" + d + "/./%6Dain.goc"
    extra_uri = "file://" + extra_path

    s = Server(goc)
    s.send({"jsonrpc": "2.0", "id": 1, "method": "initialize",
            "params": {"capabilities": {}}})
    r = s.reply(1)
    print("initialize:", "ok" if isinstance(r, dict) and "result" in r else r)
    s.send({"jsonrpc": "2.0", "method": "initialized", "params": {}})

    s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
            "params": {"textDocument": {
                "uri": extra_uri, "languageId": "goc", "version": 1,
                "text": "package main\n\nfunc helper() int64 {\n\treturn 1\n}\n"}}})
    s.notification("textDocument/publishDiagnostics")
    s.send({"jsonrpc": "2.0", "method": "textDocument/didOpen",
            "params": {"textDocument": {
                "uri": main_uri, "languageId": "goc", "version": 1,
                "text": text}}})
    diag = s.notification("textDocument/publishDiagnostics")
    if isinstance(diag, dict):
        print("diagnostics:", len(diag["params"]["diagnostics"]))
    else:
        print("diagnostics:", diag)

    def hover(id, line, col, uri=main_uri):
        s.send({"jsonrpc": "2.0", "id": id, "method": "textDocument/hover",
                "params": {"textDocument": {"uri": uri},
                           "position": {"line": line, "character": col}}})
        return hover_text(s.reply(id))

    # Lines and columns 0-based, as LSP sends them.
    print("hover true (string id):", hover("h-true", 7, 7))
    print("hover local const:", hover(3, 9, 14))
    print("hover @extern func:", hover(4, 8, 7))
    print("hover overlay-only func:", hover(5, 10, 7))
    print("hover negative position:", hover(6, -1, -5))
    print("hover past end of line:", hover(7, 0, 400))
    # Selected names: a field and a method.
    print("hover field selector:", hover("h-field", 22, 10))
    print("hover method selector:", hover("h-method", 22, 16))

    s.send({"jsonrpc": "2.0", "id": 8, "method": "textDocument/definition",
            "params": {"textDocument": {"uri": main_uri},
                       "position": {"line": 10, "character": 7}}})
    r = s.reply(8)
    if isinstance(r, dict) and isinstance(r.get("result"), dict):
        print("definition overlay-only func:",
              r["result"]["uri"] == "file://" + extra_path,
              r["result"]["range"]["start"])
    else:
        print("definition overlay-only func:", r)

    # A type name in a parameter's type: not an expression.
    print("hover type name:", hover("h-type", 21, 11))
    s.send({"jsonrpc": "2.0", "id": "d-type", "method": "textDocument/definition",
            "params": {"textDocument": {"uri": main_uri},
                       "position": {"line": 21, "character": 11}}})
    r = s.reply("d-type")
    if isinstance(r, dict) and isinstance(r.get("result"), dict):
        print("definition type name:",
              r["result"]["uri"] == "file://" + main_path,
              r["result"]["range"]["start"])
    else:
        print("definition type name:", r)

    # A request whose params do not decode still gets an answer.
    s.send({"jsonrpc": "2.0", "id": 9, "method": "textDocument/hover",
            "params": [1, 2]})
    print("bad params:", hover_text(s.reply(9)))

    s.send({"jsonrpc": "2.0", "id": 10, "method": "shutdown"})
    print("shutdown:", "ok" if isinstance(s.reply(10), dict) else "no reply")
    s.send({"jsonrpc": "2.0", "method": "exit"})
    try:
        print("exit status:", s.proc.wait(timeout=TIMEOUT))
    except subprocess.TimeoutExpired:
        s.proc.kill()
        print("exit status: TIMEOUT")

    # An absurd Content-Length ends the session instead of buffering it.
    s = Server(goc)
    s.send_raw(b"Content-Length: 99999999999\r\n\r\n{")
    try:
        code = s.proc.wait(timeout=TIMEOUT)
        print("huge Content-Length: exits", code == 0,
              b"over the limit" in s.proc.stderr.read())
    except subprocess.TimeoutExpired:
        s.proc.kill()
        print("huge Content-Length: TIMEOUT")


main()
