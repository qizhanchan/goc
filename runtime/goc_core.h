// The core layer of the goc runtime, for bare-metal
// targets: what the language itself needs, without a heap, threads, system
// calls or a C library. Only the compiler's freestanding headers are used.
// `goc.h` includes this instead of everything else when GOC_CORE is
// defined, which the driver does for a target with no OS.

#ifndef GOC_RT_GOC_CORE_H_
#define GOC_RT_GOC_CORE_H_

#include <stddef.h>
#include <stdint.h>

// Carbon's `str` is C++'s `std::string_view` (a pointer and an `i64`
// length). A bare-metal build has no C++ standard library (-nostdinc++), so
// the core layer declares the class itself, with Carbon's layout, which is
// also libc++'s on 64-bit targets.
namespace std {
template <class C>
struct char_traits;
template <>
struct char_traits<char> {};
template <class C, class Traits = char_traits<C>>
class basic_string_view {
 public:
  constexpr basic_string_view() = default;
  constexpr basic_string_view(const C* data, int64_t size)
      : data_(data), size_(size) {}
  constexpr auto data() const -> const C* { return data_; }
  constexpr auto size() const -> int64_t { return size_; }
  constexpr auto operator[](int64_t i) const -> C { return data_[i]; }

 private:
  const C* data_ = nullptr;
  int64_t size_ = 0;
};
using string_view = basic_string_view<char>;
}  // namespace std

namespace goc {

// Go's `int`: the target's pointer size, as the compiler's `int` is (32 bits
// on Cortex-M). C's `int` there, which Carbon sees as `i32`.
#if __SIZEOF_POINTER__ == 4
using int_t = int;
#else
using int_t = int64_t;
#endif

// A string on bare metal is a view of bytes that live as long as the program
// (literals): there's no heap to own copies.
using string = std::string_view;

inline auto len(std::string_view s) -> int_t {
  return static_cast<int_t>(s.size());
}

// A panic on bare metal stops the program: there's no unwinder and nowhere
// to print.
[[noreturn]] inline void panic(const char* /*message*/) { __builtin_trap(); }

inline void bounds_check(int_t i, int_t n) {
  if (__builtin_expect(static_cast<uintptr_t>(i) >= static_cast<uintptr_t>(n),
                       0)) {
    __builtin_trap();
  }
}

inline void slice_check(int_t lo, int_t hi, int_t cap) {
  if (lo < 0 || hi < lo || hi > cap) {
    __builtin_trap();
  }
}

// A zero value to read when an operand is missing, and to start a variable
// from (`var r Ring`). Constant-initialized for plain types; the bare-metal
// build has no thread-safe statics, which need a C++ ABI library.
template <class T>
auto zero_value() -> const T& {
  static const T zero{};
  return zero;
}
template <class T>
auto make_default() -> T {
  return T{};
}

// `[N]T`: Go's array, as in the hosted runtime: `N` elements inline,
// copied as a value, bounds-checked. (No slicing yet: the core layer has no
// slice type.)
template <class T, int_t N>
class FixedArray {
 public:
  using elem = T;
  FixedArray() = default;
  template <class... A>
  explicit FixedArray(A... a) : v_{static_cast<T>(a)...} {
    static_assert(sizeof...(A) > 0 && sizeof...(A) <= N,
                  "too many elements for the array");
  }

  auto len() const -> int_t { return N; }
  auto operator[](int_t i) -> T& {
    bounds_check(i, N);
    return v_[i];
  }
  auto operator[](int_t i) const -> const T& {
    bounds_check(i, N);
    return v_[i];
  }
  auto data() -> T* { return v_; }
  auto data() const -> const T* { return v_; }

 private:
  T v_[N > 0 ? N : 1]{};
};

template <class T, int_t N>
auto len(const FixedArray<T, N>& /*a*/) -> int_t {
  return N;
}

// `range` loops: `for i := range_start(x); range_more(x, i); i =
// range_next(i)`, with `at(x, i)` the element's copy.
template <class T>
struct Elem {
  T v;
};
template <class T, int_t N>
auto at(const FixedArray<T, N>& c, int_t i) -> Elem<T> {
  return {c[i]};
}
template <class C>
auto range_start(const C& /*c*/) -> int_t {
  return 0;
}
template <class C>
auto range_more(const C& c, int_t i) -> bool {
  return i < len(c);
}
inline auto range_next(int_t i) -> int_t { return i + 1; }
template <class C>
auto range_key(const C& /*c*/, int_t i) -> int_t {
  return i;
}

// Every struct gets a `goc_visit` method for compile-time reflection
// (encoding/json, fmt); the core layer has neither, so visiting does nothing.
class FieldVisitor {};
template <class Name, class Tag, class T>
auto visit_field(FieldVisitor* /*v*/, const Name& /*name*/, const Tag& /*tag*/,
                 T* /*p*/) -> void {}

// `mmio.Reg[T]`: a memory-mapped device register. Reads and
// writes are volatile accesses, which is the only way the hardware sees
// them; making a register from an address is unsafe, as in Rust
// (`&*(addr as *const T)`): the caller vouches that the address is one.
namespace mmio {

template <class T>
class Reg {
 public:
  Reg() = default;
  explicit Reg(uintptr_t addr) : addr_(addr) {}

  auto Read() const -> T { return *reinterpret_cast<volatile T*>(addr_); }
  auto Write(T v) const -> void { *reinterpret_cast<volatile T*>(addr_) = v; }
  // Sets the bits of `mask` (a read, then a write: not atomic).
  auto Set(T mask) const -> void { Write(Read() | mask); }
  auto Clear(T mask) const -> void { Write(Read() & ~mask); }
  // The register `n` bytes after this one. Unsafe: an arbitrary offset can
  // reach any physical address, so the caller vouches for the register layout.
  [[clang::annotate("goc_unsafe")]] auto Offset(int_t n) const -> Reg {
    return Reg(addr_ + static_cast<uintptr_t>(n));
  }
  auto Addr() const -> uintptr_t { return addr_; }

 private:
  uintptr_t addr_ = 0;
};

// `unsafe(mmio.At[uint32](0x40004000))`.
template <class T>
[[clang::annotate("goc_unsafe")]] auto At(uintptr_t addr) -> Reg<T> {
  return Reg<T>(addr);
}

}  // namespace mmio

// `sync/atomic`'s types, on the compiler's atomic builtins rather than
// `std::atomic`: the same API as the hosted runtime's, for data an
// interrupt handler shares with the main program (`var ticks
// atomic.Uint32`). 64-bit ones only where the processor has them (Cortex-M3
// doesn't).
namespace atomic {

template <class V>
class Value {
 public:
  Value() = default;
  Value(const Value& other) : v_(other.Load()) {}
  auto operator=(const Value& other) -> Value& {
    Store(other.Load());
    return *this;
  }

  auto Load() const -> V { return __atomic_load_n(&v_, __ATOMIC_SEQ_CST); }
  auto Store(V v) const -> void { __atomic_store_n(&v_, v, __ATOMIC_SEQ_CST); }
  auto Swap(V v) const -> V {
    return __atomic_exchange_n(&v_, v, __ATOMIC_SEQ_CST);
  }
  auto CompareAndSwap(V old_v, V new_v) const -> bool {
    return __atomic_compare_exchange_n(&v_, &old_v, new_v, false,
                                       __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
  }

 protected:
  mutable V v_{};
};

template <class V>
class Int : public Value<V> {
 public:
  using Value<V>::Value;
  // Returns the new value, as Go's `Add` does.
  auto Add(V delta) const -> V {
    return __atomic_add_fetch(&this->v_, delta, __ATOMIC_SEQ_CST);
  }
};

using Int32 = Int<int32_t>;
using Uint32 = Int<uint32_t>;
using Bool = Value<bool>;
#if __GCC_ATOMIC_LLONG_LOCK_FREE == 2
using Int64 = Int<int64_t>;
using Uint64 = Int<uint64_t>;
#endif

}  // namespace atomic

// The processor, for what a program can't say in goc: waiting for an
// interrupt, masking interrupts.
namespace cpu {

inline auto WaitForInterrupt() -> void {
#if defined(__arm__) || defined(__riscv)
  // A memory clobber: what an interrupt handler wrote is read again after.
  __asm__ volatile("wfi" ::: "memory");
#endif
}

inline auto DisableInterrupts() -> void {
#if defined(__arm__)
  __asm__ volatile("cpsid i" ::: "memory");
#endif
}

inline auto EnableInterrupts() -> void {
#if defined(__arm__)
  __asm__ volatile("cpsie i" ::: "memory");
#endif
}

}  // namespace cpu

// Semihosting (Arm's interface for a debugger or emulator to serve the
// program): how a program under QEMU ends with an exit status.
namespace semihost {

[[noreturn]] inline auto Exit(int32_t code) -> void {
#if defined(__arm__)
  // SYS_EXIT_EXTENDED: the reason (ApplicationExit) and the status.
  uint32_t block[2] = {0x20026, static_cast<uint32_t>(code)};
  register uint32_t r0 __asm__("r0") = 0x20;
  register uint32_t* r1 __asm__("r1") = block;
  __asm__ volatile("bkpt 0xab" : "+r"(r0) : "r"(r1) : "memory");
#endif
  for (;;) {
    cpu::WaitForInterrupt();
  }
}

}  // namespace semihost

}  // namespace goc

// What the compiler's own code calls: integer division by zero panics.
// Not `inline`: only the compiler's lowered code calls it, so C++ wouldn't
// emit an inline one. Weak, for a program of several packages.
extern "C" [[noreturn, gnu::cold, gnu::weak, gnu::used]] void
goc_panic_divide() {
  __builtin_trap();
}

// A static with a destructor registers it to run at exit; a bare-metal
// program doesn't exit that way, so nothing is registered and statics are
// never destroyed (as in Rust, whose statics aren't).
extern "C" {
[[gnu::weak]] inline void* __dso_handle = nullptr;
[[gnu::weak]] inline int __cxa_atexit(void (*/*fn*/)(void*), void* /*arg*/,
                                      void* /*dso*/) {
  return 0;
}
}

// The Cortex-M start-up (as Rust's cortex-m-rt): the vector table, and a
// reset handler that sets up memory, runs `main` and exits. The linker
// script gives the symbols for the stack and the data and bss sections.
// An exception handler is a function with C name `<Name>_Handler`: goc's
// `@interrupt(SysTick)` defines `SysTick_Handler`; the ones a program
// doesn't define stop it. A program's linker script gives its memory and
// includes cortex_m.ld, which has the rest.
#if defined(__arm__) && defined(__ARM_ARCH_PROFILE) && \
    __ARM_ARCH_PROFILE == 'M'
extern "C" {
// Linker-script symbols are addresses, not objects: arrays of unknown
// bound, so the copy loops compare addresses (as integers) instead of
// pointers into distinct scalar objects, which C++ leaves undefined.
extern uint32_t _stack_top[];
extern uint32_t _sidata[];
extern uint32_t _sdata[];
extern uint32_t _edata[];
extern uint32_t _sbss[];
extern uint32_t _ebss[];
typedef void (*goc_init_fn_t)();
extern goc_init_fn_t __init_array_start[];
extern goc_init_fn_t __init_array_end[];
// The program's `func main()`, which goc emits as C's
// `int main(int argc, char** argv)`.
int goc_main(int, char**) __asm__("main");

[[gnu::used]] inline void goc_default_handler() { __builtin_trap(); }

[[noreturn]] [[gnu::used]] inline void Reset_Handler() {
  {
    volatile uint32_t* src = _sidata;
    volatile uint32_t* dst = _sdata;
    for (uintptr_t n = (reinterpret_cast<uintptr_t>(_edata) - reinterpret_cast<uintptr_t>(_sdata)) / 4; n > 0; n--)
      *dst++ = *src++;
    dst = _sbss;
    for (uintptr_t n = (reinterpret_cast<uintptr_t>(_ebss) - reinterpret_cast<uintptr_t>(_sbss)) / 4; n > 0; n--)
      *dst++ = 0;
  }
  for (goc_init_fn_t* fn = __init_array_start; fn < __init_array_end; ++fn) {
    (*fn)();
  }
  static char* goc_argv[] = {nullptr};
  int status = goc_main(0, goc_argv);
#ifndef GOC_NO_SEMIHOSTING
  goc::semihost::Exit(status);
#else
  (void)status;
  for (;;) {
    goc::cpu::WaitForInterrupt();
  }
#endif
}

// The handlers: a program's `@interrupt` functions, or the default that
// stops it, which the linker script provides for the rest (cortex_m.ld, as
// Rust's cortex-m-rt does in its link.x).
void NMI_Handler();
void HardFault_Handler();
void MemManage_Handler();
void BusFault_Handler();
void UsageFault_Handler();
void SVCall_Handler();
void DebugMonitor_Handler();
void PendSV_Handler();
void SysTick_Handler();

typedef void (*goc_vector_t)();
[[gnu::used, gnu::section(".isr_vector")]] inline const goc_vector_t
    goc_vectors[16] = {
        reinterpret_cast<goc_vector_t>(_stack_top),
        reinterpret_cast<goc_vector_t>(Reset_Handler),
        NMI_Handler,
        HardFault_Handler,
        MemManage_Handler,
        BusFault_Handler,
        UsageFault_Handler,
        nullptr,
        nullptr,
        nullptr,
        nullptr,
        SVCall_Handler,
        DebugMonitor_Handler,
        nullptr,
        PendSV_Handler,
        SysTick_Handler,
};
}  // extern "C"
#endif

#endif  // GOC_RT_GOC_CORE_H_
