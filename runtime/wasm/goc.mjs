// goc.mjs: runs goc WebAssembly programs in a browser or in Node.js,
// with no other package (docs/spec 33 4).
//
//   - A wasm32-unknown-unknown module: instantiate it with the imports its
//     `unsafe @extern("module", "name")` declarations name, call `_start`,
//     then its `unsafe @export` functions; a panic is a trap, after which
//     the message is read from the module (docs/spec 33 2.2).
//   - A wasm32-wasip1 command: run it where there is no WASI (a browser),
//     with arguments, environment variables, standard output and error,
//     clocks, random numbers and sleeping. There is no file system: opening
//     a file fails as if it did not exist.
//
//     import { instantiate, run } from "./goc.mjs";
//     const code = await run(await fetch("prog.wasm"), { args: ["prog", "-v"] });
//
//     const m = await instantiate(bytes, { imports: { env: { report: console.log } } });
//     m.start();
//     m.exports.fib(20);
//
// From the command line (Node.js): node goc.mjs prog.wasm [args...]

const WASI = "wasi_snapshot_preview1";

// WASI 0.1 errno values.
const ESUCCESS = 0;
const EBADF = 8;
const EINVAL = 28;
const ENOENT = 44;
const ENOSYS = 52;
const ESPIPE = 70;

// Exit is thrown by proc_exit: the program ended with this code.
export class Exit extends Error {
  constructor(code) {
    super(`exit status ${code}`);
    this.name = "Exit";
    this.code = code;
  }
}

// Panic is what a wasm32-unknown-unknown module's trap becomes when the
// module recorded a panic message (docs/spec 33 2.2).
export class Panic extends Error {
  constructor(message, cause) {
    super(message, { cause });
    this.name = "Panic";
  }
}

const isNode = typeof process !== "undefined" && process.versions != null && process.versions.node != null;

// A line-at-a-time writer: what a program writes to standard output or
// standard error goes to fn as text, one call per line (and the rest at
// the end).
function lineWriter(fn) {
  const dec = new TextDecoder();
  let pending = "";
  return {
    write(bytes) {
      pending += dec.decode(bytes, { stream: true });
      let i;
      while ((i = pending.indexOf("\n")) >= 0) {
        fn(pending.slice(0, i));
        pending = pending.slice(i + 1);
      }
    },
    flush() {
      pending += dec.decode();
      if (pending !== "") fn(pending);
      pending = "";
    },
  };
}

// The writer of a stream: options.stdout/stderr (a function given the
// bytes), else Node.js's process streams, else the console by lines.
function streamWriter(opt, fd) {
  if (typeof opt === "function") return { write: (b) => opt(b), flush() {} };
  if (isNode) {
    const s = fd === 1 ? process.stdout : process.stderr;
    return { write: (b) => s.write(b), flush() {} };
  }
  return lineWriter(fd === 1 ? console.log : console.error);
}

function nowNs(id) {
  if (id === 0) return BigInt(Date.now()) * 1000000n; // REALTIME
  const t = typeof performance !== "undefined" ? performance.now() : Date.now();
  return BigInt(Math.round(t * 1e6)); // MONOTONIC and the CPU-time clocks
}

// Blocks for ms milliseconds: Atomics.wait where the platform allows it
// (Node.js, workers), else a busy loop (a browser's main thread).
function sleepMs(ms) {
  if (ms <= 0) return;
  try {
    Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
    return;
  } catch {
    // no SharedArrayBuffer, or the main thread of a browser
  }
  const end = Date.now() + ms;
  while (Date.now() < end) {
    // busy wait
  }
}

function fillRandom(view) {
  const c = globalThis.crypto;
  for (let i = 0; i < view.length; i += 65536) {
    c.getRandomValues(view.subarray(i, Math.min(view.length, i + 65536)));
  }
}

// wasiImports is the WASI 0.1 subset of the file's header comment. Every
// other WASI function returns ENOSYS.
function wasiImports(state) {
  const enc = new TextEncoder();
  const args = state.args.map((a) => enc.encode(a + "\0"));
  const env = Object.entries(state.env).map(([k, v]) => enc.encode(`${k}=${v}\0`));
  const mem = () => new DataView(state.memory.buffer);
  const bytes = () => new Uint8Array(state.memory.buffer);

  const strings = (list) => ({
    sizes(countPtr, sizePtr) {
      const m = mem();
      m.setUint32(countPtr, list.length, true);
      m.setUint32(sizePtr, list.reduce((n, s) => n + s.length, 0), true);
      return ESUCCESS;
    },
    get(ptrsPtr, bufPtr) {
      const m = mem();
      const b = bytes();
      for (const s of list) {
        m.setUint32(ptrsPtr, bufPtr, true);
        ptrsPtr += 4;
        b.set(s, bufPtr);
        bufPtr += s.length;
      }
      return ESUCCESS;
    },
  });
  const argv = strings(args);
  const envv = strings(env);

  const isStd = (fd) => fd >= 0 && fd <= 2;

  const fns = {
    args_sizes_get: argv.sizes,
    args_get: argv.get,
    environ_sizes_get: envv.sizes,
    environ_get: envv.get,

    clock_res_get(id, resPtr) {
      mem().setBigUint64(resPtr, 1000n, true);
      return ESUCCESS;
    },
    clock_time_get(id, _precision, outPtr) {
      mem().setBigUint64(outPtr, nowNs(id), true);
      return ESUCCESS;
    },

    random_get(ptr, len) {
      fillRandom(new Uint8Array(state.memory.buffer, ptr, len));
      return ESUCCESS;
    },

    fd_write(fd, iovs, iovsLen, nPtr) {
      if (fd !== 1 && fd !== 2) return EBADF;
      const m = mem();
      let n = 0;
      for (let i = 0; i < iovsLen; i++) {
        const p = m.getUint32(iovs + 8 * i, true);
        const l = m.getUint32(iovs + 8 * i + 4, true);
        if (l > 0) (fd === 1 ? state.stdout : state.stderr).write(new Uint8Array(state.memory.buffer, p, l).slice());
        n += l;
      }
      m.setUint32(nPtr, n, true);
      return ESUCCESS;
    },
    fd_read(fd, _iovs, _iovsLen, nPtr) {
      if (fd !== 0) return EBADF;
      mem().setUint32(nPtr, 0, true); // standard input is empty
      return ESUCCESS;
    },
    fd_pread: () => ESPIPE,
    fd_pwrite: () => ESPIPE,
    fd_seek: (fd) => (isStd(fd) ? ESPIPE : EBADF),
    fd_tell: (fd) => (isStd(fd) ? ESPIPE : EBADF),
    fd_close: (fd) => (isStd(fd) ? ESUCCESS : EBADF),
    fd_sync: (fd) => (isStd(fd) ? ESUCCESS : EBADF),
    fd_datasync: (fd) => (isStd(fd) ? ESUCCESS : EBADF),
    fd_fdstat_get(fd, ptr) {
      if (!isStd(fd)) return EBADF;
      const m = mem();
      m.setUint8(ptr, 2); // character device
      m.setUint16(ptr + 2, 0, true);
      m.setBigUint64(ptr + 8, 0xffffffffffffffffn, true);
      m.setBigUint64(ptr + 16, 0xffffffffffffffffn, true);
      return ESUCCESS;
    },
    fd_fdstat_set_flags: (fd) => (isStd(fd) ? ESUCCESS : EBADF),
    fd_filestat_get(fd, ptr) {
      if (!isStd(fd)) return EBADF;
      new Uint8Array(state.memory.buffer, ptr, 64).fill(0);
      mem().setUint8(ptr + 16, 2); // character device
      return ESUCCESS;
    },
    fd_prestat_get: () => EBADF, // no preopened directories
    fd_prestat_dir_name: () => EBADF,
    fd_readdir: () => EBADF,
    path_open: () => ENOENT,
    path_filestat_get: () => ENOENT,
    path_create_directory: () => ENOENT,
    path_unlink_file: () => ENOENT,
    path_remove_directory: () => ENOENT,
    path_readlink: () => ENOENT,
    path_rename: () => ENOENT,

    poll_oneoff(inPtr, outPtr, nsubs, nPtr) {
      // Subscriptions are 48 bytes, events 32 (wasi_snapshot_preview1).
      const m = mem();
      if (nsubs === 0) return EINVAL;
      let n = 0;
      const event = (sub, type, err) => {
        const e = outPtr + 32 * n++;
        new Uint8Array(state.memory.buffer, e, 32).fill(0);
        m.setBigUint64(e, m.getBigUint64(sub, true), true);
        m.setUint16(e + 8, err, true);
        m.setUint8(e + 10, type);
      };
      // Standard streams are always ready: standard input is at its end.
      for (let i = 0; i < nsubs; i++) {
        const sub = inPtr + 48 * i;
        const tag = m.getUint8(sub + 8);
        if (tag !== 0) event(sub, tag, isStd(m.getUint32(sub + 16, true)) ? ESUCCESS : EBADF);
      }
      if (n === 0) {
        // Only clocks: sleep until the first one, then report those due.
        let wake = null;
        const due = [];
        for (let i = 0; i < nsubs; i++) {
          const sub = inPtr + 48 * i;
          const id = m.getUint32(sub + 16, true);
          let t = m.getBigUint64(sub + 24, true);
          const abs = (m.getUint16(sub + 40, true) & 1) !== 0;
          if (abs) t -= nowNs(id);
          due.push([sub, t]);
          if (wake === null || t < wake) wake = t;
        }
        sleepMs(Number(wake > 0n ? wake : 0n) / 1e6);
        for (const [sub, t] of due) if (t <= wake) event(sub, 0, ESUCCESS);
      }
      m.setUint32(nPtr, n, true);
      return ESUCCESS;
    },

    sched_yield: () => ESUCCESS,
    proc_raise: () => ENOSYS,
    proc_exit(code) {
      throw new Exit(code);
    },
  };
  return new Proxy(fns, {
    get: (t, k) => (k in t ? t[k] : () => ENOSYS),
  });
}

async function compile(source) {
  if (source instanceof WebAssembly.Module) return source;
  if (typeof Response !== "undefined" && source instanceof Response) {
    return WebAssembly.compile(await source.arrayBuffer());
  }
  if (source && typeof source.then === "function") return compile(await source);
  return WebAssembly.compile(source);
}

// instantiate compiles and instantiates a goc module. options:
//   imports  the host's functions, by module name (docs/spec 33 3.4)
//   args     the program's arguments, the program name first (WASI)
//   env      environment variables, an object (WASI)
//   stdout   a function given each chunk of standard output (bytes)
//   stderr   the same for standard error
export async function instantiate(source, options = {}) {
  const module = await compile(source);
  const wasi = WebAssembly.Module.imports(module).some((i) => i.module === WASI);
  const state = {
    memory: null,
    args: options.args ?? ["main"],
    env: options.env ?? {},
    stdout: streamWriter(options.stdout, 1),
    stderr: streamWriter(options.stderr, 2),
  };
  const imports = { ...(options.imports ?? {}) };
  if (wasi) imports[WASI] = wasiImports(state);
  const instance = await WebAssembly.instantiate(module, imports);
  state.memory = instance.exports.memory;
  return new GocModule(instance, wasi, state);
}

export class GocModule {
  constructor(instance, wasi, state) {
    this.instance = instance;
    this.exports = instance.exports;
    this.wasi = wasi;
    this.state = state;
  }

  get memory() {
    return this.exports.memory;
  }

  // panicMessage is the message a wasm32-unknown-unknown module recorded
  // before it trapped, or null.
  panicMessage() {
    const x = this.exports;
    if (typeof x.goc_panic_message !== "function") return null;
    const n = x.goc_panic_message_len();
    if (n <= 0) return null;
    return new TextDecoder().decode(new Uint8Array(x.memory.buffer, x.goc_panic_message(), n));
  }

  // call calls an export; a trap after a panic becomes a Panic.
  call(name, ...args) {
    try {
      return this.exports[name](...args);
    } catch (e) {
      const msg = e instanceof WebAssembly.RuntimeError ? this.panicMessage() : null;
      if (msg !== null) throw new Panic(msg, e);
      throw e;
    } finally {
      this.state.stdout.flush();
      this.state.stderr.flush();
    }
  }

  // start runs `_start`: package initialization and main. For a WASI
  // command it returns the exit code; a module without WASI returns 0 (and
  // can be called through its exports afterwards).
  start() {
    try {
      this.call("_start");
      return 0;
    } catch (e) {
      if (e instanceof Exit) return e.code;
      throw e;
    }
  }
}

// run instantiates a program and runs it; it returns the exit code.
export async function run(source, options = {}) {
  return (await instantiate(source, options)).start();
}

// node goc.mjs prog.wasm [args...]
if (isNode && process.argv[1] && import.meta.url === (await import("node:url")).pathToFileURL(process.argv[1]).href) {
  const { readFile } = await import("node:fs/promises");
  const [file, ...rest] = process.argv.slice(2);
  if (!file) {
    console.error("usage: node goc.mjs prog.wasm [args...]");
    process.exit(2);
  }
  try {
    const code = await run(await readFile(file), { args: [file, ...rest], env: { ...process.env } });
    process.exitCode = code;
  } catch (e) {
    if (e instanceof Panic) {
      console.error("panic: " + e.message);
      process.exitCode = 2;
    } else {
      throw e;
    }
  }
}
