// A narrow C ABI over the ONNX Runtime C++ API.
#ifndef GOC_ONNX_SHIM_H_
#define GOC_ONNX_SHIM_H_

#ifdef __cplusplus
extern "C" {
#endif

typedef struct GocOnnxSession GocOnnxSession;

// Runs the model on a rows x cols float input and writes rows*out_cols scores.
// Returns 0, or 1 with goc_onnx_error() set.
int goc_onnx_run(const char* model, const float* input, int rows, int in_cols,
                int out_cols, float* output);
const char* goc_onnx_error(void);

// Reusable sessions for benchmarks (`bench/onnx`, `bench/resnet`).
GocOnnxSession* goc_onnx_session_bytes(const void* model,
                                     unsigned long len, int threads);
GocOnnxSession* goc_onnx_session_path(const char* path, int threads);
int goc_onnx_session_run2(GocOnnxSession* session, const float* input, int rows,
                         int in_cols, int out_cols, const char* in_name,
                         const char* out_name, float* output);
int goc_onnx_session_run4(GocOnnxSession* session, const float* input, int d0,
                         int d1, int d2, int d3, int out_count,
                         const char* in_name, const char* out_name,
                         float* output);
void goc_onnx_session_free(GocOnnxSession* session);

#ifdef __cplusplus
}
#endif

#endif
