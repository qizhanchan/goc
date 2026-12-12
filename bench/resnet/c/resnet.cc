// The C++ version of resnet_test.goc: the same model, input and calls through
// ONNX Runtime's C++ API, built with clang++ -O2.
#include <onnxruntime_cxx_api.h>

#include <vector>

extern "C" {
#include "../../cbench.h"
}
#include "../ort.h"

// Made once and never destroyed: destroying them at exit, after ONNX
// Runtime's own statics are gone, aborts.
static Ort::Env* env;
static Ort::Session* session;
static Ort::Value* input;
static std::vector<float>* pixels;
static int64_t shape[4] = {1, 3, 224, 224};
static Ort::Session* session4;      // four intra-op threads
static std::vector<float>* batch;   // four copies of the image
static int64_t batch_shape[4] = {4, 3, 224, 224};

static void setup(void) {
  env = new Ort::Env(ORT_LOGGING_LEVEL_WARNING, "bench");
  Ort::SessionOptions options;
  options.SetIntraOpNumThreads(1);
  session = new Ort::Session(*env, bench::model_path(), options);
  pixels = new std::vector<float>(bench::input_len);
  for (long i = 0; i < bench::input_len; i++) {
    (*pixels)[i] = bench::input_pixel(i);
  }
  auto mem = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
  input = new Ort::Value(Ort::Value::CreateTensor<float>(
      mem, pixels->data(), pixels->size(), shape, 4));
  Ort::SessionOptions options4;
  options4.SetIntraOpNumThreads(4);
  session4 = new Ort::Session(*env, bench::model_path(), options4);
  batch = new std::vector<float>();
  for (int k = 0; k < 4; k++) batch->insert(batch->end(), pixels->begin(), pixels->end());
}

// Like the goc versions (bridge/onnx): a tensor per Run, scores copied out.
static float run_copy(Ort::Session* s, std::vector<float>* in, int64_t* shp,
                      float* out, size_t n) {
  const char* in_names[] = {"data"};
  const char* out_names[] = {"resnetv17_dense0_fwd"};
  auto mem = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
  Ort::Value t = Ort::Value::CreateTensor<float>(mem, in->data(), in->size(), shp, 4);
  auto results = s->Run(Ort::RunOptions{nullptr}, in_names, &t, 1, out_names, 1);
  const float* got = results[0].GetTensorData<float>();
  for (size_t i = 0; i < n; i++) out[i] = got[i];
  return out[0];
}

static void BenchmarkBatch4(long n) {
  static float out[4000];
  float s = 0;
  for (long i = 0; i < n; i++) {
    run_copy(session, batch, batch_shape, out, 4000);
    s += out[3000];
  }
  bench_sink = s;
}

static void BenchmarkThreads4(long n) {
  static float out[1000];
  float s = 0;
  for (long i = 0; i < n; i++) s += run_copy(session4, pixels, shape, out, 1000);
  bench_sink = s;
}

static void BenchmarkRun(long n) {
  const char* in_names[] = {"data"};
  const char* out_names[] = {"resnetv17_dense0_fwd"};
  Ort::RunOptions ro;
  float s = 0;
  for (long i = 0; i < n; i++) {
    auto results = session->Run(ro, in_names, input, 1, out_names, 1);
    s += results[0].GetTensorData<float>()[0];
  }
  bench_sink = s;
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkRun", BenchmarkRun},
                       {"BenchmarkBatch4", BenchmarkBatch4},
                       {"BenchmarkThreads4", BenchmarkThreads4}};
  return bench_main(argc, argv, benches, 3, setup);
}
