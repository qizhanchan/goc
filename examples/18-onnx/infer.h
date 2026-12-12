// One step of ONNX Runtime's C++ API that goc does not call directly
// yet: a run returns a `std::vector<Ort::Value>` and tensors are made by
// the `Ort::Value::CreateTensor<T>` templates.  The environment, session,
// options and memory info are made by main.goc itself.
#pragma once
#include <onnxruntime_cxx_api.h>

#include <cstdint>
#include <cstring>

namespace infer {

// Runs `session` on one float tensor (`data`, shaped by `shape`) named
// `in_name`, and copies up to `out_count` floats of the output `out_name`
// to `out`.  Returns the output's element count, or -1 when it is not a
// float tensor.  ONNX Runtime reports errors as exceptions, which the
// goc wrapper turns into a panic.
inline int64_t Run(Ort::Session& session, const Ort::MemoryInfo& mem, const char* in_name,
                   const char* out_name, const float* data, size_t count, const int64_t* shape,
                   size_t rank, float* out, size_t out_count) {
  Ort::Value x = Ort::Value::CreateTensor<float>(mem, const_cast<float*>(data), count, shape, rank);
  Ort::RunOptions ro;
  std::vector<Ort::Value> ys = session.Run(ro, &in_name, &x, 1, &out_name, 1);
  if (ys.empty() || !ys[0].IsTensor()) return -1;
  Ort::TensorTypeAndShapeInfo info = ys[0].GetTensorTypeAndShapeInfo();
  if (info.GetElementType() != ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT) return -1;
  size_t n = info.GetElementCount();
  size_t m = n < out_count ? n : out_count;
  // memcpy with a null pointer is undefined even for zero bytes (an empty
  // tensor, or an empty goc slice).
  const float* src = m > 0 ? ys[0].GetTensorData<float>() : nullptr;
  if (m > 0 && src != nullptr && out != nullptr) std::memcpy(out, src, sizeof(float) * m);
  return static_cast<int64_t>(n);
}

}  // namespace infer
