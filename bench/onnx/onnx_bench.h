// The benchmark's view of bridge/onnx: the shim's C ABI plus the demo model,
// which lives here rather than in the public libgoc_onnx.a (05 P2).
#ifndef GOC_BENCH_ONNX_H_
#define GOC_BENCH_ONNX_H_

#include "../../bridge/onnx/onnx_shim.h"
#include "model.h"

static inline const void* goc_onnx_bench_model_data(void) { return mlp_onnx; }
static inline unsigned long goc_onnx_bench_model_size(void) { return sizeof(mlp_onnx); }

#endif
