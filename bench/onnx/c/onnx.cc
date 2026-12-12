// The C++ version of onnx_test.goc: the same model, input and calls through
// ONNX Runtime's C++ API, built with clang++ -O2.
#include <onnxruntime_cxx_api.h>

#include <vector>

extern "C" {
#include "../../cbench.h"
}
#include "../model.h"

// Made once and never destroyed: destroying them at exit, after ONNX
// Runtime's own statics are gone, aborts.
static Ort::Env* env;
static Ort::Session* session;
static float inputs[12] = {1, 2, 3, 4, -1, 0.5f, 0, 2, 0, 0, 0, 0};
static int64_t shape[2] = {3, 4};

static void setup(void) {
  env = new Ort::Env(ORT_LOGGING_LEVEL_WARNING, "bench");
  Ort::SessionOptions options;
  options.SetIntraOpNumThreads(1);
  session = new Ort::Session(*env, mlp_onnx, sizeof(mlp_onnx), options);
}

// Each iteration does what bridge/onnx's goc_onnx_session_run2 does for the
// goc version: wrap the input in a fresh tensor, run, check the output and
// copy it out. (Reusing one tensor across runs, as an earlier version of this
// file did, measured less work than the goc side does.)
static void BenchmarkRun(long n) {
  const char* in_names[] = {"x"};
  const char* out_names[] = {"y"};
  float out[9];
  float s = 0;
  for (long i = 0; i < n; i++) {
    auto mem = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
    Ort::Value tensor =
        Ort::Value::CreateTensor<float>(mem, inputs, 12, shape, 2);
    auto results = session->Run(Ort::RunOptions{nullptr}, in_names, &tensor, 1,
                                out_names, 1);
    if (results.empty() || !results[0].IsTensor()) return;
    auto info = results[0].GetTensorTypeAndShapeInfo();
    if (info.GetElementType() != ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT ||
        info.GetElementCount() < 9)
      return;
    const float* got = results[0].GetTensorData<float>();
    for (int k = 0; k < 9; k++) out[k] = got[k];
    s += out[0];
  }
  bench_sink = s;
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkRun", BenchmarkRun}};
  return bench_main(argc, argv, benches, 1, setup);
}
