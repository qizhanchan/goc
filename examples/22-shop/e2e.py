"""End-to-end test of the shop API (run by run.sh): every endpoint, the
validation, the cache-aside reads, and the stock rules under concurrency.
Uses only the Python standard library.

    python3 -I e2e.py http://127.0.0.1:18080
"""
import json
import sys
import threading
import urllib.request
import urllib.error

BASE = sys.argv[1].rstrip("/")
failures = 0
checks = 0


def call(method, path, body=None, raw=None):
    data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if data is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            text = r.read().decode()
            return r.status, (json.loads(text) if text and r.headers.get("Content-Type", "").startswith("application/json") else text), r.headers
    except urllib.error.HTTPError as e:
        text = e.read().decode()
        try:
            return e.code, json.loads(text), e.headers
        except ValueError:
            return e.code, text, e.headers


def check(name, cond, detail=""):
    global failures, checks
    checks += 1
    if not cond:
        failures += 1
        print("FAIL", name, detail)


def expect(name, got, want_status):
    check(name, got[0] == want_status, "status %s, want %s: %r" % (got[0], want_status, got[1]))
    return got[1]


# health and routing
expect("health", call("GET", "/health"), 200)
expect("unknown path", call("GET", "/nope"), 404)
expect("bad method", call("PATCH", "/products"), 405)
expect("bad id", call("GET", "/products/abc"), 400)
expect("zero id", call("GET", "/products/0"), 400)

# products: create, validate
p = expect("create product", call("POST", "/products", {"name": "Keyboard", "price_cents": 4999, "stock": 10}), 201)
pid = p["id"]
check("product fields", p["name"] == "Keyboard" and p["price_cents"] == 4999 and p["stock"] == 10, p)
expect("invalid JSON", call("POST", "/products", raw=b"{not json"), 400)
expect("empty name", call("POST", "/products", {"name": "", "price_cents": 1, "stock": 1}), 422)
expect("negative price", call("POST", "/products", {"name": "x", "price_cents": -1, "stock": 1}), 422)
expect("negative stock", call("POST", "/products", {"name": "x", "price_cents": 1, "stock": -5}), 422)
expect("long name", call("POST", "/products", {"name": "x" * 201, "price_cents": 1, "stock": 1}), 422)
# a value that would break naive SQL is stored as data
tricky = "Bob's \"quoted\" '; DROP TABLE products; --"
t = expect("tricky name", call("POST", "/products", {"name": tricky, "price_cents": 100, "stock": 1}), 201)
check("tricky name round-trips", t["name"] == tricky, t)

# point read: miss, then hit
s1, b1, h1 = call("GET", "/products/%d" % pid)
check("product miss", s1 == 200 and h1.get("X-Cache") == "MISS", (s1, h1.get("X-Cache")))
s2, b2, h2 = call("GET", "/products/%d" % pid)
check("product hit", s2 == 200 and h2.get("X-Cache") == "HIT" and b2 == b1, (s2, h2.get("X-Cache")))
expect("missing product", call("GET", "/products/999999"), 404)

# update invalidates the cache
u = expect("update product", call("PUT", "/products/%d" % pid, {"name": "Keyboard Pro", "price_cents": 5999, "stock": 10}), 200)
check("updated fields", u["name"] == "Keyboard Pro" and u["price_cents"] == 5999, u)
s3, b3, h3 = call("GET", "/products/%d" % pid)
check("read after update", s3 == 200 and h3.get("X-Cache") == "MISS" and b3["name"] == "Keyboard Pro", (s3, h3.get("X-Cache"), b3))
expect("update missing", call("PUT", "/products/999999", {"name": "x", "price_cents": 1, "stock": 1}), 404)
expect("update invalid", call("PUT", "/products/%d" % pid, {"name": "", "price_cents": 1, "stock": 1}), 422)

# list and paging
lst = expect("list products", call("GET", "/products?limit=1"), 200)
check("list limit", isinstance(lst, list) and len(lst) == 1, lst)
expect("bad limit", call("GET", "/products?limit=1000"), 400)

# orders: create takes stock in a transaction
o = expect("create order", call("POST", "/orders", {"product_id": pid, "quantity": 3}), 201)
oid = o["id"]
check("order fields", o["status"] == "pending" and o["total_cents"] == 3 * 5999 and o["quantity"] == 3, o)
check("stock taken", call("GET", "/products/%d" % pid)[1]["stock"] == 7)
expect("too many", call("POST", "/orders", {"product_id": pid, "quantity": 8}), 409)
expect("no product", call("POST", "/orders", {"product_id": 999999, "quantity": 1}), 404)
expect("zero quantity", call("POST", "/orders", {"product_id": pid, "quantity": 0}), 422)

# order point read: miss, hit; status moves
so1, _, ho1 = call("GET", "/orders/%d" % oid)
so2, _, ho2 = call("GET", "/orders/%d" % oid)
check("order miss then hit", so1 == 200 and so2 == 200 and ho1.get("X-Cache") == "MISS" and ho2.get("X-Cache") == "HIT", (ho1.get("X-Cache"), ho2.get("X-Cache")))
expect("pay", call("PUT", "/orders/%d" % oid, {"status": "paid"}), 200)
check("status after pay (cache dropped)", call("GET", "/orders/%d" % oid)[1]["status"] == "paid")
expect("pay twice", call("PUT", "/orders/%d" % oid, {"status": "paid"}), 409)
expect("bad status", call("PUT", "/orders/%d" % oid, {"status": "lost"}), 422)
expect("ship", call("PUT", "/orders/%d" % oid, {"status": "shipped"}), 200)
expect("delete shipped", call("DELETE", "/orders/%d" % oid), 409)
expect("delete product with orders", call("DELETE", "/products/%d" % pid), 409)

# cancelling gives stock back; deleting a pending order too
o2 = expect("order 2", call("POST", "/orders", {"product_id": pid, "quantity": 2}), 201)
check("stock 5", call("GET", "/products/%d" % pid)[1]["stock"] == 5)
expect("cancel", call("PUT", "/orders/%d" % o2["id"], {"status": "cancelled"}), 200)
check("stock back to 7", call("GET", "/products/%d" % pid)[1]["stock"] == 7)
o3 = expect("order 3", call("POST", "/orders", {"product_id": pid, "quantity": 1}), 201)
expect("delete pending order", call("DELETE", "/orders/%d" % o3["id"]), 204)
check("stock still 7", call("GET", "/products/%d" % pid)[1]["stock"] == 7)
expect("deleted order is gone", call("GET", "/orders/%d" % o3["id"]), 404)
lo = expect("list orders", call("GET", "/orders?limit=100"), 200)
check("orders listed", isinstance(lo, list) and len(lo) >= 2, lo)

# concurrency: 40 clients each order 1 of a product with stock 25; exactly
# 25 succeed and the stock ends at 0 (the transaction locks the row).
c = expect("contended product", call("POST", "/products", {"name": "Limited", "price_cents": 1000, "stock": 25}), 201)
results = []
lock = threading.Lock()


def buy():
    st = call("POST", "/orders", {"product_id": c["id"], "quantity": 1})[0]
    with lock:
        results.append(st)


ts = [threading.Thread(target=buy) for _ in range(40)]
for th in ts:
    th.start()
for th in ts:
    th.join()
check("25 orders succeed", results.count(201) == 25, sorted(results))
check("15 are refused", results.count(409) == 15, sorted(results))
check("stock is 0", call("GET", "/products/%d" % c["id"])[1]["stock"] == 0)

# delete a product without orders
d = expect("product to delete", call("POST", "/products", {"name": "Temp", "price_cents": 1, "stock": 1}), 201)
call("GET", "/products/%d" % d["id"])  # cached now
expect("delete product", call("DELETE", "/products/%d" % d["id"]), 204)
expect("deleted product is gone (cache dropped)", call("GET", "/products/%d" % d["id"]), 404)
expect("delete again", call("DELETE", "/products/%d" % d["id"]), 404)

print("e2e: %d checks, %d failed" % (checks, failures))
sys.exit(1 if failures else 0)
