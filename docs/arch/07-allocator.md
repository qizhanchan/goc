# The small-object allocator

Why `goc_alloc` and `goc_free` work as they do for objects of 4 KB and less, and
what was tried and dropped. The code is `runtime/cabi/rt_alloc.inc`, whose
comments describe the data structures.

## What it promises

1. **Memory follows the live objects**, not the number of threads or of size
   classes.
2. **A program does nothing for it.** `runtime.ReleaseMemory()` only gives back
   earlier what is kept for speed.
3. **The fast paths stay as they are**: no lock, no atomic operation, and no
   thread of the runtime's own.
4. **macOS and Linux behave alike**, and every limit is written down here.

A change that breaks one of these needs a better reason than one program's
numbers.

## How it works

Each thread allocates from pages of 64 KB that are its own, one size class to a
page, 48 classes. Allocating and freeing on the owner touch only its data. An
object freed by another thread goes onto its page's atomic list, which the owner
takes back when it runs out of room.

| Kept | Limit | Given back |
|---|---|---|
| Free pages, for any thread | 32 MB a process | beyond the limit, at once; the rest by `ReleaseMemory` |
| A running thread's current pages | one for each class it has used | when it has slept for a second, or exits |
| A page with a live object in it | none | when its last object goes; before that, the system pages in it that hold none, when its thread sleeps or by `ReleaseMemory` |

## Threads that sleep

A thread that used every class once holds 48 pages, of which it has touched 16 KB
each on macOS: 768 KB for perhaps a few hundred bytes of objects. A browser page
with 200 threads, nearly all asleep in a thread pool, held 60 to 110 MB that way.

`goc_futex_wait` is where nearly every wait in goc ends up: queues, wait groups,
sleeps. A thread that has been in it for a second, and has neither allocated nor
freed anything meanwhile, is idle: it takes back what others freed into its
pages, returns its empty pages to the system, and of the others the parts that
hold nothing, and sleeps on. The workers of the thread pool do the same.

- **No other thread touches its heap**, so there is nothing new to synchronise.
- **The second counts from the last allocation or free**, not from the start of
  the wait. Waits share 256 condition variables, so in a busy program a sleeping
  thread is woken again and again for somebody else; counted anew each time, the
  second would never be over. The wait itself still returns on every wake-up: a
  word may have changed and changed back.
- **A thread that works at least once a second pays one read of the clock** for
  each wait. With 100 ms in place of the second, a database asked something every
  150 ms spent 3 to 6% more instructions on each query.
- **One that sleeps longer pays once per sleep**: another wake-up, and the page
  faults when it goes on. The same database asked something every 1.2 s: 4 to 8%
  more, 3 to 5 million instructions a query.

## Pages with few live objects

One live object keeps its page of 64 KB. What the page has besides goes back to
the system by system pages (16 KB on Apple silicon, 4 KB on Linux): those that
hold no live object, and not the first, where the page's header is.

- **Only where a thread sleeps, and in `ReleaseMemory`** (`page_punch`). It walks
  the page's free list, which allocating and freeing must not pay for: they are
  the same instructions as before.
- **The objects of a hole leave the free list**, whose links lie in the free
  objects themselves. They come back a system page at a time when the rest of the
  page is used up, on the slow path (`page_fill`), before another page is taken.
- **A page that has not changed since is not looked at again.**

200 MB allocated in sizes of 16 to 3,600 bytes, most freed again, in runs of 1 to
64 objects; then `ReleaseMemory`:

| Kept | Live | Footprint before | With the empty pages back | With the holes too |
|---|---|---|---|---|
| 20% | 40 MB | 228 MB | 226 MB | **203 MB** |
| 10% | 20 MB | 229 MB | 212 MB | **172 MB** |
| 5% | 10 MB | 219 MB | 186 MB | **138 MB** |
| 2% | 4 MB | 174 MB | 141 MB | **92 MB** |

It takes about 10 ms for those 200 MB (1 ms before), and 0.4 ms or less when
called again. With 16 KB system pages and four of them to a page, what is left is
mostly pages in which every quarter has something.

## Measured

200 threads that each allocated 480 objects of all sizes, then sleep:

| | All objects freed | One in 40 kept |
|---|---|---|
| Before | 160 MB | 161 MB |
| Threads that sleep give pages back | **4.5 MB** | **27 MB** |
| Small first pages (below) | 97 MB | 100 MB |
| Both | 17 MB | 30 MB |

The rest is one machine (Apple silicon, 16 KB system pages), old against new:

| Program | Before | After |
|---|---|---|
| goc-browser on bbc.com, seven processes: small-object memory | 305 MB (156 in use) | 227 MB (155 in use) |
| goc-browser on a YouTube video, three processes, two runs | 337, 381 MB | 290, 305 MB |
| goc-leap, instructions a query, back to back | | -0.4 to 0.0% |
| goc-leap, one query every 150 ms | | -1.1 to +0.3% |
| `goc -check compiler`, instructions (with 100 ms) | 10.42 G | 10.43 G |
| Allocator loops on one thread, time | | within 1% below or above, or faster |
| Starting and ending a thread that allocates 200 objects | 53.0 ms for 4000 | 52.8 ms, 6% more instructions |

What a whole browser takes varies by 50 to 150 MB from one load to the next, so
its totals do not show the difference reliably; these are counts of the pages,
taken with every thread stopped.

## Tried and dropped

- **Small first pages.** A thread's first four pages of a class were 4 KB, in a
  part of the address range of their own. It looked like the cure for the cause.
  But freeing then has to tell two kinds of page apart, 3% more instructions on
  every allocation and free, and it saved far less than giving pages back. With
  both, small pages held in common made the result worse, not better.
- **Another thread trimming those that sleep.** It needs a handshake with a thread
  that may wake at any moment, and a program that asks for it.
- **Preferring full pages when allocating.** A browser page's main thread holds 9
  to 18 MB more than it uses in total, so there is little to win for work on the
  allocation path. (The unused parts of partly used pages do go back, off that
  path: above.)

## Left to do

- **The 32 MB** are a constant. They should follow what the program uses and
  shrink with time, with no thread for it: the slow paths and the idle threads
  can do it.
- **Other waits.** A thread asleep in the event loop (`goc_ev_wait`), in a system
  call or in C keeps its pages.
- **Objects freed into the pages of a thread that already sleeps** stay until it
  wakes.
- **Thread caches over shared pages**, as in tcmalloc, would bound what a running
  thread holds as well. It is another allocator, worth it only if programs with
  many busy threads turn out to need it.
