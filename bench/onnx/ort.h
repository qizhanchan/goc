// ONNX Runtime's C++ API and the benchmark's model, in one header: headers
// imported separately don't see each other's declarations.
#ifndef GOC_BENCH_ONNX_ORT_H_
#define GOC_BENCH_ONNX_ORT_H_

#include <cstddef>

#include "model.h"
#include "onnxruntime_cxx_api.h"

namespace bench {
inline auto model_data() -> const void* { return mlp_onnx; }
inline auto model_size() -> size_t { return sizeof(mlp_onnx); }
}  // namespace bench

#endif  // GOC_BENCH_ONNX_ORT_H_
