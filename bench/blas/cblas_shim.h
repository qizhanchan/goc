// CBLAS from Accelerate on macOS, OpenBLAS (or another CBLAS) elsewhere.
#ifndef GOC_BENCH_CBLAS_SHIM_H_
#define GOC_BENCH_CBLAS_SHIM_H_
#if defined(__APPLE__)
#include <vecLib/cblas.h>
#else
#include <cblas.h>
#endif
#endif
