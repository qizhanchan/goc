# tools

`classify_cpp.py` applies the safety rules of `import Cpp` (Spec32.2.2) to every
public function in a C or C++ header and reports how many are safe at each
rule level. It uses the libclang Python bindings that ship with Homebrew's
`llvm@22`.

```bash
SDK=$(xcrun --show-sdk-path)
RD=$(/opt/homebrew/opt/llvm@22/bin/clang -print-resource-dir)
echo '#include <sqlite3.h>' > /tmp/w.h
python3 -I tools/classify_cpp.py sqlite3 sqlite3.h -x c -isysroot $SDK -resource-dir $RD -- /tmp/w.h
```

For C++ headers add `-x c++ -std=c++20 -nostdinc++ -isystem /opt/homebrew/opt/llvm@22/include/c++/v1`
and the library's `-I` path. The second argument filters declarations by
file path (for example `include/rocksdb/` or `onnxruntime_cxx`).

The constructor rule is applied by default. The output also
gives `cumulative_safe_without_ctor_rule`, the number of constructors it
makes unsafe (`ctor_capture`, with examples), and the view-class constructors
it keeps safe (`view_ctors_borrowing_args`).

Inputs used for the published numbers (Homebrew `sqlite`, `rocksdb`,
`onnxruntime`):

| Library | Filter | Headers included |
|---|---|---|
| sqlite3 | `sqlite3.h` | `sqlite3.h`, C |
| RocksDB C API | `rocksdb/c.h` | `rocksdb/c.h`, C |
| RocksDB C++ API | `include/rocksdb/` | `rocksdb/db.h`, `options.h`, `write_batch.h`, `iterator.h`, `comparator.h`, `slice.h`, `status.h`, `table.h`, `cache.h` |
| ONNX Runtime C++ API | `onnxruntime_cxx` | `onnxruntime_cxx_api.h`, with `-I` its directory |

# esgen

Generates `std/database/elasticsearch/esapi` and `.../typed` from
go-elasticsearch and elasticsearch-specification (both Apache-2.0):

```bash
cd tools/esgen
go run ./esapi -src <checkout of go-elasticsearch> -out ../../std/database/elasticsearch/esapi
go run ./typed -schema <elasticsearch-specification>/output/schema/schema.json -version 9.5.0 -out ../../std/database/elasticsearch/typed
```

Use the commit of the specification that the header of go-elasticsearch's
`typedapi` files names (9fcf6a64c550d2e8090c8134867f200b56fd7fc7 for 9.5.0).

`jsonsimd/` has the NEON kernels of `std/encoding/json` in C (`simd.c`), the
script that makes the package's `.S` files from them (`gen.sh`, needs clang
only), and a fuzzer for them (`fuzz.c`). The kernels read and write values
where they lie: strings, `Vec`, maps, optionals, `Box` and `json.Value`. A
change to one of those layouts in the runtime or the compiler has to be made
in `simd.c` too; `TestKernels` in `std/encoding/json` notices.

`bytesimd/` is the same for `std/internal/bytealg`: base64, base32, hex,
searches, and the fields of a CSV record. Both `gen.sh` use `simdgen.sh`.
