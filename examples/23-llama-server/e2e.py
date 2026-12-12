#!/usr/bin/env python3
"""End-to-end checks of llama-server's Responses API (run.sh starts it).

    python3 e2e.py http://127.0.0.1:8080

Uses only the standard library. Generation runs at temperature 0, so the
checks hold for any chat model; they look at the protocol, not the words.
"""
import json
import sys
import threading
import time
import urllib.error
import urllib.request

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8080"
failed = 0


def check(name, ok, detail=""):
    global failed
    print(("ok    " if ok else "FAIL  ") + name + ("" if ok else "  " + str(detail)[:300]))
    if not ok:
        failed += 1


def request(method, path, body=None):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(BASE + path, data=data, method=method,
                                 headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=300) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()


def events(body):
    """Server-sent events: (event, data) pairs."""
    out = []
    for block in body.split("\n\n"):
        if not block.strip():
            continue
        ev, data = None, None
        for line in block.split("\n"):
            if line.startswith("event: "):
                ev = line[len("event: "):]
            elif line.startswith("data: "):
                data = json.loads(line[len("data: "):])
        out.append((ev, data))
    return out


status, body = request("GET", "/health")
check("GET /health", status == 200 and json.loads(body) == {"status": "ok"}, body)

status, body = request("GET", "/v1/models")
models = json.loads(body)
check("GET /v1/models", status == 200 and models["object"] == "list" and len(models["data"]) == 1, body)
model = models["data"][0]["id"]

# A plain request: a string input.
status, body = request("POST", "/v1/responses", {
    "model": model, "input": "Reply with one short sentence: what is goc? /no_think",
    "temperature": 0, "max_output_tokens": 600})
r = json.loads(body)
msgs = [o for o in r.get("output", []) if o["type"] == "message"]
check("POST /v1/responses: a response object", status == 200 and r["object"] == "response" and r["id"].startswith("resp_"), body)
check("  status completed", r.get("status") == "completed", r.get("status"))
check("  one assistant message with output_text",
      len(msgs) == 1 and msgs[0]["role"] == "assistant" and msgs[0]["content"][0]["type"] == "output_text"
      and msgs[0]["content"][0]["text"] != "", r.get("output"))
u = r.get("usage") or {}
check("  usage adds up", u.get("input_tokens", 0) > 0 and u.get("output_tokens", 0) > 0
      and u["total_tokens"] == u["input_tokens"] + u["output_tokens"], u)

# A conversation: instructions and a list of messages with content parts.
status, body = request("POST", "/v1/responses", {
    "model": model, "instructions": "Answer with a single word.",
    "input": [{"role": "user", "content": [{"type": "input_text", "text": "Name a primary color. /no_think"}]}],
    "temperature": 0, "max_output_tokens": 300})
r = json.loads(body)
check("conversation input", status == 200 and r["status"] == "completed", body[:300])

# The token limit: an incomplete response.
status, body = request("POST", "/v1/responses", {
    "model": model, "input": "Write a long story about a robot. /no_think", "temperature": 0, "max_output_tokens": 5})
r = json.loads(body)
check("max_output_tokens: incomplete", status == 200 and r["status"] == "incomplete"
      and r["incomplete_details"] == {"reason": "max_output_tokens"} and r["usage"]["output_tokens"] == 5, body[:300])

# Streaming: the events, in order, and the text they carry.
req = urllib.request.Request(BASE + "/v1/responses", method="POST", data=json.dumps({
    "model": model, "input": "Count from 1 to 10, comma separated. /no_think",
    "temperature": 0, "max_output_tokens": 300, "stream": True}).encode())
with urllib.request.urlopen(req, timeout=300) as resp:
    ctype = resp.headers.get("Content-Type")
    evs = events(resp.read().decode())
names = [e for e, _ in evs]
check("stream: text/event-stream", ctype == "text/event-stream", ctype)
check("stream: starts with created, in_progress", names[:2] == ["response.created", "response.in_progress"], names[:3])
check("stream: ends with completed", names[-1] == "response.completed", names[-1:])
check("stream: sequence numbers count up", [d["sequence_number"] for _, d in evs] == list(range(len(evs))))
check("stream: every event names its type", all(e == d["type"] for e, d in evs))
deltas = "".join(d["delta"] for e, d in evs if e == "response.output_text.delta")
done = [d["text"] for e, d in evs if e == "response.output_text.done"]
final = evs[-1][1]["response"]
ftext = [o for o in final["output"] if o["type"] == "message"][0]["content"][0]["text"]
check("stream: the deltas make the text", len(done) == 1 and deltas.strip() == done[0] == ftext, (deltas, done))
check("stream: the text counts to 10", "10" in ftext, ftext)

# Errors are 400s with an OpenAI-style error object.
for name, body in [("bad JSON", None), ("empty input", {"input": ""}),
                   ("unknown role", {"input": [{"role": "tool", "content": "x"}]}),
                   ("too long", {"input": "hi", "max_output_tokens": 10 ** 7})]:
    raw = b"{bad" if body is None else json.dumps(body).encode()
    req = urllib.request.Request(BASE + "/v1/responses", data=raw, method="POST")
    try:
        urllib.request.urlopen(req, timeout=60)
        check("error: " + name, False, "accepted")
    except urllib.error.HTTPError as e:
        err = json.loads(e.read().decode()).get("error", {})
        check("error: " + name, e.code == 400 and err.get("type") == "invalid_request_error" and err.get("message"), err)

# Two requests at once take turns, and /health answers meanwhile.
results = {}


def gen(key):
    t0 = time.time()
    s, b = request("POST", "/v1/responses", {"model": model, "input": "List the numbers 1 to 40. /no_think",
                                            "temperature": 0, "max_output_tokens": 200})
    results[key] = (s, json.loads(b), time.time() - t0)


threads = [threading.Thread(target=gen, args=(k,)) for k in "ab"]
for t in threads:
    t.start()
time.sleep(0.2)
t0 = time.time()
hs, _ = request("GET", "/health")
health = time.time() - t0
for t in threads:
    t.join()
ta, tb = results["a"][2], results["b"][2]
check("concurrent: both complete with the same text",
      results["a"][1]["output"][-1]["content"][0]["text"] == results["b"][1]["output"][-1]["content"][0]["text"])
check("concurrent: /health answers during generation (%.2fs, generations %.2fs, %.2fs)" % (health, ta, tb),
      hs == 200 and health < min(ta, tb) / 2)

print("e2e:", "ok" if failed == 0 else "%d FAILED" % failed)
sys.exit(1 if failed else 0)
