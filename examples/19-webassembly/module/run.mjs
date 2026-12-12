// The host of examples/19-webassembly/module: what a web page's script would do, run here by
// Node.js (`//goc:runner node ./run.mjs`, the module's path last).
import { readFile } from "node:fs/promises";
import { instantiate, Panic } from "../../../runtime/wasm/goc.mjs";

const names = ["steps(27)", "longest Collatz sequence"];
const m = await instantiate(await readFile(process.argv[2]), {
  imports: {
    env: {
      report: (what, v) => console.log(`report ${names[what]}: ${v}`),
      now_ms: () => performance.now(),
    },
  },
});
m.start(); // package initialization and main
console.log("collatz(10000) =", m.call("collatz", 10000));
console.log("fib(90) =", m.call("fib", 90)); // an int64 is a BigInt
console.log("sum_to(1000) =", m.call("sum_to", 1000), typeof m.call("sum_to", 3)); // an int is a number
console.log("checksum(8) =", m.call("checksum", 8));
try {
  m.call("checksum", 9);
} catch (e) {
  console.log(e instanceof Panic ? `panic caught by the host: ${e.message}` : `unexpected: ${e}`);
}
