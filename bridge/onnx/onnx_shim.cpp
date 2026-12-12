#include "onnx_shim.h"

#include <onnxruntime_cxx_api.h>

#include <array>
#include <string>
#include <vector>

namespace {
thread_local std::string g_error;

int set_error(const char* msg) noexcept {
  try {
    g_error = msg ? msg : "unknown onnx error";
  } catch (...) {
  }
  return 1;
}

int fail(const std::exception& e) noexcept {
  return set_error(e.what());
}

Ort::Env& shared_env() {
  static Ort::Env env(ORT_LOGGING_LEVEL_WARNING, "goc");
  return env;
}

bool checked_mul(size_t a, size_t b, size_t* out) {
  return !__builtin_mul_overflow(a, b, out);
}

int copy_float_output(Ort::Value& out_val, size_t out_count, float* output) {
  if (!out_val.IsTensor()) return set_error("onnx output is not a tensor");
  auto info = out_val.GetTensorTypeAndShapeInfo();
  if (info.GetElementType() != ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT)
    return set_error("onnx output tensor element type is not float32");
  if (info.GetElementCount() < out_count)
    return set_error("onnx output tensor smaller than requested out_count");
  const float* got = out_val.GetTensorData<float>();
  if (!got) return set_error("onnx output tensor data is null");
  for (size_t i = 0; i < out_count; i++) output[i] = got[i];
  return 0;
}
}  // namespace

struct GocOnnxSession {
  Ort::Session session;
  GocOnnxSession(Ort::Env& env, const void* data, size_t len, int threads)
      : session(env, data, len, make_options(threads)) {}
  GocOnnxSession(Ort::Env& env, const char* path, int threads)
      : session(env, path, make_options(threads)) {}
  static Ort::SessionOptions make_options(int threads) {
    Ort::SessionOptions o;
    if (threads > 0) o.SetIntraOpNumThreads(threads);
    return o;
  }
};

extern "C" {

int goc_onnx_run(const char* model, const float* input, int rows, int in_cols,
                int out_cols, float* output) {
  g_error.clear();
  if (!model || !input || !output) return set_error("null argument to goc_onnx_run");
  if (rows <= 0 || in_cols <= 0 || out_cols <= 0)
    return set_error("non-positive dimensions in goc_onnx_run");
  size_t count = 0, out_count = 0;
  if (!checked_mul(static_cast<size_t>(rows), static_cast<size_t>(in_cols), &count) ||
      !checked_mul(static_cast<size_t>(rows), static_cast<size_t>(out_cols), &out_count))
    return set_error("dimension overflow in goc_onnx_run");
  try {
    Ort::SessionOptions options;
    Ort::Session session(shared_env(), model, options);
    Ort::MemoryInfo mem =
        Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
    std::array<int64_t, 2> shape{static_cast<int64_t>(rows),
                                 static_cast<int64_t>(in_cols)};
    Ort::Value tensor = Ort::Value::CreateTensor<float>(
        mem, const_cast<float*>(input), count, shape.data(), shape.size());
    const char* in_names[] = {"x"};
    const char* out_names[] = {"y"};
    auto results = session.Run(Ort::RunOptions{nullptr}, in_names, &tensor, 1,
                               out_names, 1);
    if (results.empty()) return set_error("onnx run returned no outputs");
    return copy_float_output(results[0], out_count, output);
  } catch (const std::exception& e) {
    return fail(e);
  } catch (...) {
    return set_error("unknown C++ exception in goc_onnx_run");
  }
}

const char* goc_onnx_error(void) { return g_error.c_str(); }

GocOnnxSession* goc_onnx_session_bytes(const void* model,
                                     unsigned long len, int threads) {
  g_error.clear();
  if (!model || len == 0) {
    set_error("invalid model buffer in goc_onnx_session_bytes");
    return nullptr;
  }
  try {
    return new GocOnnxSession(shared_env(), model, len, threads);
  } catch (const std::exception& e) {
    fail(e);
    return nullptr;
  } catch (...) {
    set_error("unknown C++ exception in goc_onnx_session_bytes");
    return nullptr;
  }
}

GocOnnxSession* goc_onnx_session_path(const char* path, int threads) {
  g_error.clear();
  if (!path) {
    set_error("null path in goc_onnx_session_path");
    return nullptr;
  }
  try {
    return new GocOnnxSession(shared_env(), path, threads);
  } catch (const std::exception& e) {
    fail(e);
    return nullptr;
  } catch (...) {
    set_error("unknown C++ exception in goc_onnx_session_path");
    return nullptr;
  }
}

void goc_onnx_session_free(GocOnnxSession* session) {
  try {
    delete session;
  } catch (...) {
  }
}

int goc_onnx_session_run2(GocOnnxSession* session, const float* input, int rows,
                         int in_cols, int out_cols, const char* in_name,
                         const char* out_name, float* output) {
  g_error.clear();
  if (!session || !input || !output || !in_name || !out_name)
    return set_error("null argument to goc_onnx_session_run2");
  if (rows <= 0 || in_cols <= 0 || out_cols <= 0)
    return set_error("non-positive dimensions in goc_onnx_session_run2");
  size_t count = 0, out_count = 0;
  if (!checked_mul(static_cast<size_t>(rows), static_cast<size_t>(in_cols), &count) ||
      !checked_mul(static_cast<size_t>(rows), static_cast<size_t>(out_cols), &out_count))
    return set_error("dimension overflow in goc_onnx_session_run2");
  try {
    Ort::MemoryInfo mem =
        Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
    std::array<int64_t, 2> shape{rows, in_cols};
    Ort::Value tensor = Ort::Value::CreateTensor<float>(
        mem, const_cast<float*>(input), count, shape.data(), shape.size());
    const char* ins[] = {in_name};
    const char* outs[] = {out_name};
    auto results = session->session.Run(Ort::RunOptions{nullptr}, ins, &tensor, 1,
                                        outs, 1);
    if (results.empty()) return set_error("onnx run returned no outputs");
    return copy_float_output(results[0], out_count, output);
  } catch (const std::exception& e) {
    return fail(e);
  } catch (...) {
    return set_error("unknown C++ exception in goc_onnx_session_run2");
  }
}

int goc_onnx_session_run4(GocOnnxSession* session, const float* input, int d0,
                         int d1, int d2, int d3, int out_count,
                         const char* in_name, const char* out_name,
                         float* output) {
  g_error.clear();
  if (!session || !input || !output || !in_name || !out_name)
    return set_error("null argument to goc_onnx_session_run4");
  if (d0 <= 0 || d1 <= 0 || d2 <= 0 || d3 <= 0 || out_count <= 0)
    return set_error("non-positive dimensions in goc_onnx_session_run4");
  size_t c01 = 0, c23 = 0, count = 0;
  if (!checked_mul(static_cast<size_t>(d0), static_cast<size_t>(d1), &c01) ||
      !checked_mul(static_cast<size_t>(d2), static_cast<size_t>(d3), &c23) ||
      !checked_mul(c01, c23, &count))
    return set_error("dimension overflow in goc_onnx_session_run4");
  try {
    Ort::MemoryInfo mem =
        Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
    std::array<int64_t, 4> shape{d0, d1, d2, d3};
    Ort::Value tensor = Ort::Value::CreateTensor<float>(
        mem, const_cast<float*>(input), count, shape.data(), shape.size());
    const char* ins[] = {in_name};
    const char* outs[] = {out_name};
    auto results = session->session.Run(Ort::RunOptions{nullptr}, ins, &tensor, 1,
                                        outs, 1);
    if (results.empty()) return set_error("onnx run returned no outputs");
    return copy_float_output(results[0], static_cast<size_t>(out_count), output);
  } catch (const std::exception& e) {
    return fail(e);
  } catch (...) {
    return set_error("unknown C++ exception in goc_onnx_session_run4");
  }
}

}  // extern "C"
