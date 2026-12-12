// ONNX Runtime's C++ API and the benchmark's model and input, in one header:
// headers imported separately don't see each other's declarations.
#ifndef GOC_BENCH_RESNET_ORT_H_
#define GOC_BENCH_RESNET_ORT_H_

#include <cstddef>
#include <cstdlib>
#include <string>

#include "onnxruntime_cxx_api.h"

namespace bench {
// ResNet-50 v1 from the ONNX model zoo (github.com/onnx/models,
// validated/vision/classification/resnet/model/resnet50-v1-7.onnx):
// $GOC_RESNET_MODEL, or ~/goc/models/resnet50-v1-7.onnx.
inline auto model_path() -> const char* {
  static std::string path = [] {
    if (const char* p = std::getenv("GOC_RESNET_MODEL")) {
      return std::string(p);
    }
    const char* home = std::getenv("HOME");
    return std::string(home ? home : ".") + "/goc/models/resnet50-v1-7.onnx";
  }();
  return path.c_str();
}

// The input both versions use: a 1x3x224x224 image, the same pixels each
// time, normalized as the model expects (about zero mean, unit spread).
constexpr long input_len = 3 * 224 * 224;
inline auto input_pixel(long i) -> float {
  return static_cast<float>((i * 7919) % 255) / 64.0f - 2.0f;
}
}  // namespace bench

#endif  // GOC_BENCH_RESNET_ORT_H_
