// A C-style API behind a C++ wrapper, as ONNX Runtime's: `Handle` owns a
// `RawHandle` (it can't be copied) and converts to the C pointer.
#include <cstddef>

struct RawHandle {
  int scale;
};

struct Handle {
  explicit Handle(int scale) : raw{scale} {}
  Handle(const Handle&) = delete;
  Handle(Handle&&) = default;
  operator const RawHandle*() const { return &raw; }
  RawHandle raw;
};

// Takes the C handle and a buffer as pointer and length.
inline long scaled_sum(const RawHandle* h, const int* data, size_t n) {
  long sum = 0;
  for (size_t i = 0; i < n; ++i) {
    sum += data[i];
  }
  return sum * h->scale;
}

// Takes a pointer to the wrapper itself.
inline int scale_of(const Handle* h) { return h->raw.scale; }

// Names passed as C strings.
inline size_t total_len(const char* const* names, size_t n) {
  size_t len = 0;
  for (size_t i = 0; i < n; ++i) {
    for (const char* p = names[i]; *p; ++p) {
      ++len;
    }
  }
  return len;
}

// A function template called with an explicit template argument.
template <typename T>
T twice(T x) {
  return x + x;
}
