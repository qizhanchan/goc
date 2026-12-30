#include <unistd.h>

#include <algorithm>
#include <atomic>
#include <cstring>
#include <cstdlib>
#include "llvm_bridge.h"
#include "pcln.h"

#include <memory>
#include <mutex>
#include <optional>
#include <string>
#include <vector>

#include "llvm/Analysis/CGSCCPassManager.h"
#include "llvm/Analysis/LoopAnalysisManager.h"
#include "llvm/Analysis/TargetLibraryInfo.h"
#include "llvm/Analysis/TargetTransformInfo.h"
#include "llvm/AsmParser/Parser.h"
#include "partition.h"

#include "llvm/ADT/DenseSet.h"
#include "llvm/ADT/StringExtras.h"
#include "llvm/Support/BLAKE3.h"
#include "llvm/Support/Format.h"
#include "llvm/Support/Path.h"
#include "llvm/Support/Process.h"
#include "llvm/IR/InstIterator.h"
#include "llvm/IR/Instructions.h"
#include "llvm/IR/LLVMContext.h"
#include "llvm/IR/LegacyPassManager.h"
#include "llvm/IR/Module.h"
#include "llvm/IR/PassManager.h"
#include "llvm/IR/Verifier.h"
#include "llvm/IRReader/IRReader.h"
#include "llvm/Linker/Linker.h"
#include "llvm/Bitcode/BitcodeReader.h"
#include "llvm/Bitcode/BitcodeWriter.h"
#include "llvm/Support/ThreadPool.h"
#include <chrono>
#include "llvm/Transforms/Utils/SplitModule.h"
#include "llvm/MC/TargetRegistry.h"
#include "llvm/Passes/OptimizationLevel.h"
#include "llvm/Passes/PassBuilder.h"
#include "llvm/Transforms/Coroutines/CoroAnnotationElide.h"
#include "llvm/Transforms/Coroutines/CoroCleanup.h"
#include "llvm/Transforms/Coroutines/CoroConditionalWrapper.h"
#include "llvm/Transforms/Coroutines/CoroEarly.h"
#include "llvm/Transforms/Coroutines/CoroSplit.h"
#include "llvm/Transforms/IPO/AlwaysInliner.h"
#include "llvm/Transforms/IPO/GlobalDCE.h"
#include "llvm/Passes/StandardInstrumentations.h"
#include "llvm/Support/CodeGen.h"
#include "llvm/Support/FileSystem.h"
#include "llvm/Support/SourceMgr.h"
#include "llvm/Support/TargetSelect.h"
#include "llvm/ADT/SmallVector.h"
#include "llvm/Support/raw_ostream.h"
#include "llvm/Target/TargetMachine.h"
#include "llvm/Target/TargetOptions.h"
#include "llvm/TargetParser/Host.h"
#include "llvm/TargetParser/Triple.h"
#include "llvm/Transforms/Scalar/InductiveRangeCheckElimination.h"

namespace {

// GOC_LLVM_TIMES=1 prints how long each step of compile_impl took.
struct PhaseTimer {
  bool on = std::getenv("GOC_LLVM_TIMES") != nullptr;
  std::chrono::steady_clock::time_point t = std::chrono::steady_clock::now();
  void mark(const char* what) {
    if (!on) return;
    auto now = std::chrono::steady_clock::now();
    std::fprintf(stderr, "goc llvm: %-10s %8.2f s\n", what,
                 std::chrono::duration<double>(now - t).count());
    t = now;
  }
};

thread_local std::string g_last_err;
thread_local std::string g_last_str;

void init_llvm_once() {
  static std::once_flag once;
  std::call_once(once, []() {
    llvm::InitializeAllTargets();
    llvm::InitializeAllTargetMCs();
    llvm::InitializeAllAsmPrinters();
    llvm::InitializeAllAsmParsers();
    llvm::InitializeAllDisassemblers();  // goc.pcln finds the calls (pcln.cpp)
  });
}

const char* set_err(std::string msg) {
  g_last_err = std::move(msg);
  return g_last_err.c_str();
}

std::string resolve_triple(const char* target_triple) {
  if (target_triple != nullptr && target_triple[0] != '\0') {
    return std::string(target_triple);
  }
  // The host triple names the running OS (arm64-apple-darwin25.x), which
  // would stamp objects with that minimum version. Use the deployment target
  // that the macOS link (compiler/link.goc) and the runtime are built for.
  llvm::Triple triple(llvm::sys::getDefaultTargetTriple());
  if (triple.isOSDarwin() && triple.isMacOSX()) {
    triple.setOSName(triple.getArch() == llvm::Triple::x86_64
                         ? "macosx10.15.0"
                         : "macosx11.0.0");
  }
  return triple.str();
}

std::unique_ptr<llvm::TargetMachine> create_target_machine(
    const std::string& triple_str, int32_t opt_level, std::string& err) {
  llvm::Triple triple(triple_str);
  const llvm::Target* target = llvm::TargetRegistry::lookupTarget(triple, err);
  if (!target) {
    return nullptr;
  }

  llvm::TargetOptions opt;
  // Bare metal: a section per function and per variable, so the link's
  // --gc-sections drops what nothing reaches. At -O0 nothing else removes
  // a dead helper, and its calls into runtime parts the bare runtime does
  // not have (goc_err_retain, goc_atomic_i64_load) failed the link.
  // WebAssembly: likewise, so wasm-ld's --gc-sections drops what nothing
  // reaches (docs/spec 33 2.4).
  if (triple.getOS() == llvm::Triple::UnknownOS || triple.isWasm()) {
    opt.FunctionSections = true;
    opt.DataSections = true;
  }
  // WebAssembly is static too: PIC there is Emscripten's dynamic linking
  // (imports of __memory_base and __table_base), which no target uses.
  auto reloc_model = std::optional<llvm::Reloc::Model>(
      triple.getOS() == llvm::Triple::UnknownOS || triple.isWasm()
          ? llvm::Reloc::Static
          : llvm::Reloc::PIC_);
  auto code_opt = llvm::CodeGenOptLevel::Default;
  if (opt_level <= 0) {
    code_opt = llvm::CodeGenOptLevel::None;
  } else if (opt_level >= 3) {
    code_opt = llvm::CodeGenOptLevel::Aggressive;
  } else if (opt_level == 2) {
    code_opt = llvm::CodeGenOptLevel::Default;
  } else {
    code_opt = llvm::CodeGenOptLevel::Less;
  }

  std::string cpu = "generic";
  std::string features;
  if (triple.getArch() == llvm::Triple::aarch64 && triple.isOSDarwin()) {
    cpu = "apple-m1";
  }
  // Cortex-M: the core the triple's architecture names, not "generic"
  // (05 P2-5), so the scheduling model and features match the chip.
  if (triple.getArch() == llvm::Triple::thumb && triple.getOS() == llvm::Triple::UnknownOS) {
    llvm::StringRef arch = triple.getArchName();
    if (arch.starts_with("thumbv6m")) {
      cpu = "cortex-m0";
    } else if (arch.starts_with("thumbv7em")) {
      cpu = "cortex-m4";
    } else if (arch.starts_with("thumbv7m")) {
      cpu = "cortex-m3";
    } else if (arch.starts_with("thumbv8m.main")) {
      cpu = "cortex-m33";
    } else if (arch.starts_with("thumbv8m.base")) {
      cpu = "cortex-m23";
    }
  }

  std::unique_ptr<llvm::TargetMachine> tm(target->createTargetMachine(
      triple, cpu, features, opt, reloc_model, std::nullopt, code_opt));
  if (!tm) {
    err = "failed to create TargetMachine for " + triple_str;
  }
  return tm;
}

void apply_frame_pointer_policy(llvm::Module& mod, const llvm::Triple& triple) {
  // Omit leaf frame pointer on arm64 (return address is in lr),
  // keep all frame pointers on x86-64 for stack unwinding & profiling.
  // Bare-metal Cortex-M has no unwinder or profiler that walks frame
  // pointers: r7 stays a general register (05 P2-5).
  const char* fp_val =
      (triple.getArch() == llvm::Triple::aarch64 ||
       triple.getArch() == llvm::Triple::aarch64_be)
          ? "non-leaf"
      : (triple.getArch() == llvm::Triple::thumb && triple.getOS() == llvm::Triple::UnknownOS)
          ? "none"
      // WebAssembly has no frame-pointer register: a frame pointer is one
      // more local and a __stack_pointer write for nothing.
      : triple.isWasm()
          ? "none"
          : "all";
  for (llvm::Function& fn : mod) {
    if (fn.isDeclaration()) {
      continue;
    }
    if (!fn.hasFnAttribute("frame-pointer")) {
      fn.addFnAttr("frame-pointer", fp_val);
    }
    // A tail call would drop the caller's frame: a traceback or profile
    // would show its callee called from one level up (Spec34.1.1).
    // Frame pointers are kept where there is a walker to read them.
    if (std::strcmp(fp_val, "none") != 0 && !fn.hasFnAttribute("disable-tail-calls")) {
      fn.addFnAttr("disable-tail-calls", "true");
    }
  }
}

// Links the C wrapper bitcode that goc names in `; goc-link-bitcode: <path>`
// comment lines into `mod`, so `static inline` header functions can inline
// into goc code (their `gocw_*` wrappers are otherwise a call into an
// archive). Per-function CPU attributes from clang are dropped so the inliner
// sees the same target as the goc functions. A file that cannot be read or
// linked is skipped: the wrapper archive on the link line still defines it.
// With only_stateless, a file whose code keeps variables of its own is left
// to the wrapper archive: each partition linking it would get its own.
void link_wrapper_bitcode(llvm::Module& mod, const char* ir_text, bool only_stateless = false) {
  static const char kTag[] = "; goc-link-bitcode: ";
  const char* p = ir_text;
  while (p && *p == ';') {
    const char* eol = std::strchr(p, '\n');
    std::string line = eol ? std::string(p, eol) : std::string(p);
    p = eol ? eol + 1 : nullptr;
    // IR written with CRLF line ends: the path ends before the \r.
    if (!line.empty() && line.back() == '\r') line.pop_back();
    if (line.compare(0, sizeof(kTag) - 1, kTag) != 0) continue;
    std::string path = line.substr(sizeof(kTag) - 1);
    llvm::SMDiagnostic diag;
    std::unique_ptr<llvm::Module> other =
        llvm::parseIRFile(path, diag, mod.getContext());
    if (!other) continue;
    if (only_stateless && std::any_of(other->global_begin(), other->global_end(), [](const llvm::GlobalVariable& g) {
          return !g.isDeclaration() && !g.isConstant();
        })) {
      continue;
    }
    other->setTargetTriple(mod.getTargetTriple());
    other->setDataLayout(mod.getDataLayout());
    other->setModuleIdentifier("goc-wrappers");
    other->setSourceFileName("goc-wrappers");
    for (llvm::Function& fn : *other) {
      fn.removeFnAttr("target-cpu");
      fn.removeFnAttr("target-features");
      fn.removeFnAttr("tune-cpu");
    }
    // Clang's module flags (PIC level, uwtable, ...) may differ from ours;
    // ours win.
    if (llvm::NamedMDNode* flags = other->getModuleFlagsMetadata()) {
      other->eraseNamedMetadata(flags);
    }
    if (llvm::NamedMDNode* ident = other->getNamedMetadata("llvm.ident")) {
      other->eraseNamedMetadata(ident);
    }
    std::vector<std::string> defined;
    for (llvm::Function& fn : *other) {
      if (!fn.isDeclaration() && !fn.hasLocalLinkage()) {
        defined.push_back(fn.getName().str());
      }
    }
    if (llvm::Linker::linkModules(mod, std::move(other),
                                  llvm::Linker::Flags::LinkOnlyNeeded)) {
      continue;
    }
    // The wrapper archive is still on the link line (and pulled in whole if
    // any of its symbols is needed), so the linked copies stay private to
    // this object rather than clash with it.
    for (const std::string& name : defined) {
      llvm::Function* fn = mod.getFunction(name);
      if (fn && !fn->isDeclaration()) {
        fn->setLinkage(llvm::GlobalValue::InternalLinkage);
        fn->setComdat(nullptr);
      }
    }
  }
}

void run_opt_pipeline(llvm::Module& mod, llvm::TargetMachine* tm,
                      int32_t opt_level) {
  // Async functions (Spec27) are LLVM coroutines: even unoptimized,
  // the coroutine passes must split them, which the O0 pipeline does.
  bool has_coro = mod.getFunction("llvm.coro.id") != nullptr;
  if (opt_level <= 0 && !has_coro) {
    return;
  }

  llvm::LoopAnalysisManager lam;
  llvm::FunctionAnalysisManager fam;
  llvm::CGSCCAnalysisManager cgam;
  llvm::ModuleAnalysisManager mam;

  llvm::PipelineTuningOptions pto;
  pto.LoopVectorization = opt_level >= 2;
  pto.SLPVectorization = opt_level >= 2;
  pto.LoopUnrolling = opt_level >= 2;
  pto.LoopInterleaving = opt_level >= 2;

  llvm::PassInstrumentationCallbacks pic;
  llvm::StandardInstrumentations si(mod.getContext(), false);
  si.registerCallbacks(pic);

  llvm::PassBuilder pb(tm, pto, std::nullopt, &pic);

  fam.registerPass([&] { return tm->getTargetIRAnalysis(); });
  llvm::TargetLibraryInfoImpl tlii(llvm::Triple(mod.getTargetTriple()));
  fam.registerPass([&] { return llvm::TargetLibraryAnalysis(tlii); });

  pb.registerModuleAnalyses(mam);
  pb.registerCGSCCAnalyses(cgam);
  pb.registerFunctionAnalyses(fam);
  pb.registerLoopAnalyses(lam);
  pb.crossRegisterProxies(lam, fam, cgam, mam);

  // IRCE passes eliminate bounds checks in hot loops.
  if (opt_level >= 2) {
    pb.registerScalarOptimizerLateEPCallback(
        [](llvm::FunctionPassManager& fpm, llvm::OptimizationLevel) {
          fpm.addPass(llvm::IRCEPass());
        });
    pb.registerVectorizerStartEPCallback(
        [](llvm::FunctionPassManager& fpm, llvm::OptimizationLevel) {
          fpm.addPass(llvm::IRCEPass());
          fpm.addPass(llvm::IRCEPass());
        });
  }

  if (opt_level <= 0) {
    // The O0 pipeline, with the coroutine passes spelled out so that a
    // directly awaited named async function gets its frame in the caller's
    // frame even unoptimized (docs/spec 27 3.4, 3.5: such an await does not
    // allocate). CoroAnnotationElide rewrites each coro_elide_safe call of a
    // split callee to its .noalloc variant before the caller is split.
    llvm::ModulePassManager mpm0;
    mpm0.addPass(llvm::AlwaysInlinerPass(/*InsertLifetimeIntrinsics=*/false));
    llvm::ModulePassManager coro;
    coro.addPass(llvm::CoroEarlyPass());
    llvm::CGSCCPassManager cg;
    cg.addPass(llvm::CoroSplitPass(/*OptimizeFrame=*/false));
    cg.addPass(llvm::CoroAnnotationElidePass());
    coro.addPass(llvm::createModuleToPostOrderCGSCCPassAdaptor(std::move(cg)));
    coro.addPass(llvm::CoroCleanupPass());
    // As LLVM's own O0 pipeline: drop what nothing reaches, among it
    // coroutines no one calls, which CoroSplit leaves unsplit.
    coro.addPass(llvm::GlobalDCEPass());
    mpm0.addPass(llvm::CoroConditionalWrapper(std::move(coro)));
    mpm0.run(mod, mam);
    return;
  }

  llvm::OptimizationLevel level = llvm::OptimizationLevel::O2;
  if (opt_level == 1) {
    level = llvm::OptimizationLevel::O1;
  } else if (opt_level >= 3) {
    level = llvm::OptimizationLevel::O3;
  }

  llvm::ModulePassManager mpm = pb.buildPerModuleDefaultPipeline(level);
  mpm.run(mod, mam);
}

// call_type_mismatches lists the direct calls whose function type is not
// the callee's ("" when there are none).
std::string call_type_mismatches(llvm::Module& mod) {
  std::string out;
  int n = 0;
  for (llvm::Function& fn : mod) {
    for (llvm::Instruction& inst : llvm::instructions(fn)) {
      auto* cb = llvm::dyn_cast<llvm::CallBase>(&inst);
      if (!cb) continue;
      auto* callee = llvm::dyn_cast<llvm::Function>(cb->getCalledOperand()->stripPointerCasts());
      if (!callee || callee->getFunctionType() == cb->getFunctionType()) continue;
      if (++n > 20) continue;
      std::string a, b;
      llvm::raw_string_ostream as(a), bs(b);
      callee->getFunctionType()->print(as);
      cb->getFunctionType()->print(bs);
      out += "  in " + fn.getName().str() + ": @" + callee->getName().str() + " is " + as.str() +
             ", called as " + bs.str() + "\n";
    }
  }
  return out;
}

// codegen_partitions compiles the optimized mod to objects. A large module
// is split (SplitModule) into partitions compiled on threads, each in a
// context of its own from the partition's bitcode, as LLVM's LTO does: code
// generation is about a third of a large build and needs no cross-function
// view (CT1). The count depends on the module only, never on the machine,
// so a build is the same everywhere (selfhost compares stage binaries);
// GOC_CODEGEN_PARTS overrides it.
std::string codegen_partitions(llvm::Module& mod, llvm::TargetMachine* tm, const std::string& triple_str,
                               int32_t opt_level, std::vector<llvm::SmallVector<char, 0>>& out) {
  // About 60k instructions a partition (a goc-ui test binary has ~500k
  // after optimization); below two partitions' worth, one.
  uint64_t ninst = 0;
  for (llvm::Function& f : mod) {
    if (!f.isDeclaration()) ninst += f.getInstructionCount();
  }
  unsigned parts = static_cast<unsigned>(ninst / 60000);
  if (parts > 8) parts = 8;
  if (const char* env = std::getenv("GOC_CODEGEN_PARTS")) {
    parts = static_cast<unsigned>(std::atoi(env));
  }
  if (parts <= 1 || llvm::Triple(triple_str).isWasm()) {
    out.resize(1);
    llvm::raw_svector_ostream os(out[0]);
    llvm::legacy::PassManager pass;
    if (tm->addPassesToEmitFile(pass, os, nullptr, llvm::CodeGenFileType::ObjectFile)) {
      return "TargetMachine cannot emit object file for " + triple_str;
    }
    pass.run(mod);
    return "";
  }
  std::vector<llvm::SmallVector<char, 0>> bcs;
  llvm::SplitModule(
      mod, parts,
      [&](std::unique_ptr<llvm::Module> part) {
        bcs.emplace_back();
        llvm::raw_svector_ostream os(bcs.back());
        llvm::WriteBitcodeToFile(*part, os);
      },
      /*PreserveLocals=*/false);
  out.resize(bcs.size());
  std::vector<std::string> errs(bcs.size());
  std::vector<std::unique_ptr<llvm::TargetMachine>> tms;
  for (size_t i = 0; i < bcs.size(); ++i) {
    std::string e;
    tms.push_back(create_target_machine(triple_str, opt_level, e));
    if (!tms.back()) return e;
  }
  {
    llvm::DefaultThreadPool pool(llvm::hardware_concurrency(static_cast<unsigned>(bcs.size())));
    for (size_t i = 0; i < bcs.size(); ++i) {
      pool.async([&, i] {
        llvm::LLVMContext ctx;
        auto m = llvm::parseBitcodeFile(
            llvm::MemoryBufferRef(llvm::StringRef(bcs[i].data(), bcs[i].size()), "goc-part"), ctx);
        if (!m) {
          errs[i] = "reading partition " + std::to_string(i) + ": " + llvm::toString(m.takeError());
          return;
        }
        llvm::raw_svector_ostream os(out[i]);
        llvm::legacy::PassManager pass;
        if (tms[i]->addPassesToEmitFile(pass, os, nullptr, llvm::CodeGenFileType::ObjectFile)) {
          errs[i] = "TargetMachine cannot emit object file for " + triple_str;
          return;
        }
        pass.run(**m);
      });
    }
    pool.wait();
  }
  for (const std::string& e : errs) {
    if (!e.empty()) return e;
  }
  return "";
}

// ---- Partitioned builds (partition.h) ----

// GOC_BRIDGE_DIGEST names this bridge and its LLVM (scripts/build_cabi.sh):
// what it compiled is not taken for what another one would.
#ifndef GOC_BRIDGE_DIGEST
#define GOC_BRIDGE_DIGEST "unknown"
#endif

// BuildCache keeps the object and location table of each partition compiled,
// under a hash of everything they were made from, as go build does: in
// $GOCCACHE/build, else ~/.cache/goc/build (beside goc-clang's cache).
// GOC_NO_CACHE=1 does without.
class BuildCache {
 public:
  BuildCache() {
    if (std::getenv("GOC_NO_CACHE") != nullptr) return;
    llvm::SmallString<256> d;
    const char* env = std::getenv("GOCCACHE");
    const char* home = std::getenv("HOME");
    if (env && *env) {
      d = env;
    } else if (home && *home) {
      d = home;
      llvm::sys::path::append(d, ".cache", "goc");
    } else {
      return;
    }
    llvm::sys::path::append(d, "build");
    if (!llvm::sys::path::is_absolute(d) && llvm::sys::fs::make_absolute(d)) return;
    // Others must not be able to put objects here.
    if (llvm::sys::fs::create_directories(d, true, llvm::sys::fs::owner_all)) return;
    llvm::sys::fs::file_status st;
    if (llvm::sys::fs::status(d, st) || st.type() != llvm::sys::fs::file_type::directory_file ||
        st.getUser() != ::getuid() ||
        (st.permissions() & (llvm::sys::fs::group_write | llvm::sys::fs::others_write))) {
      return;
    }
    dir_ = std::string(d);
  }

  bool on() const { return !dir_.empty(); }

  std::string path(const std::string& key, const char* ext) const {
    llvm::SmallString<256> p(dir_);
    llvm::sys::path::append(p, key.substr(0, 2), key + ext);
    return std::string(p);
  }

  // The file, touched when it was last used over an hour ago (trim goes by
  // age); null when it is not there.
  std::unique_ptr<llvm::MemoryBuffer> get(const std::string& file) const {
    auto buf = llvm::MemoryBuffer::getFile(file, /*IsText=*/false, /*RequiresNullTerminator=*/false);
    if (!buf) return nullptr;
    llvm::sys::fs::file_status st;
    auto now = std::chrono::system_clock::now();
    if (!llvm::sys::fs::status(file, st) && now - st.getLastModificationTime() > std::chrono::hours(1)) {
      int fd;
      if (!llvm::sys::fs::openFileForReadWrite(file, fd, llvm::sys::fs::CD_OpenExisting, llvm::sys::fs::OF_None)) {
        (void)llvm::sys::fs::setLastAccessAndModificationTime(fd, now);
        llvm::sys::Process::SafelyCloseFileDescriptor(fd);
      }
    }
    return std::move(*buf);
  }

  // Written under another name first: a reader sees all of it or nothing.
  bool put(const std::string& file, llvm::StringRef data) const {
    if (llvm::sys::fs::create_directories(llvm::sys::path::parent_path(file))) return false;
    int fd;
    llvm::SmallString<256> tmp;
    if (llvm::sys::fs::createUniqueFile(file + ".tmp-%%%%%%%%", fd, tmp)) return false;
    llvm::raw_fd_ostream os(fd, /*shouldClose=*/true);
    os << data;
    os.close();
    if (os.has_error()) {
      os.clear_error();
      llvm::sys::fs::remove(tmp);
      return false;
    }
    if (llvm::sys::fs::rename(tmp, file)) {
      llvm::sys::fs::remove(tmp);
      return false;
    }
    return true;
  }

  // Once a day, removes what no build used for five days (as go does).
  void trim() const {
    auto now = std::chrono::system_clock::now();
    llvm::SmallString<256> stamp(dir_);
    llvm::sys::path::append(stamp, "trim.txt");
    llvm::sys::fs::file_status st;
    if (!llvm::sys::fs::status(stamp, st) && now - st.getLastModificationTime() < std::chrono::hours(24)) return;
    if (!put(std::string(stamp), "goc build cache: when it was last trimmed\n")) return;
    static const char* d = "0123456789abcdef";
    for (int i = 0; i < 256; ++i) {
      llvm::SmallString<256> sub(dir_);
      llvm::sys::path::append(sub, std::string{d[i >> 4], d[i & 15]});
      std::error_code ec;
      for (llvm::sys::fs::directory_iterator it(sub, ec), end; it != end && !ec; it.increment(ec)) {
        if (!llvm::sys::fs::status(it->path(), st) &&
            now - st.getLastModificationTime() > std::chrono::hours(5 * 24)) {
          llvm::sys::fs::remove(it->path());
        }
      }
    }
  }

 private:
  std::string dir_;
};

std::string hex_digest(llvm::BLAKE3& h) {
  auto sum = h.final<20>();
  return llvm::toHex(llvm::ArrayRef<uint8_t>(sum), /*LowerCase=*/true);
}

// The key of a partition's object: its text, the options, this bridge, and
// the wrapper bitcode the text names.
std::string partition_key(const std::string& text, int32_t opt_level, const std::string& triple) {
  llvm::BLAKE3 h;
  h.update(llvm::StringRef("goc partition 1 " GOC_BRIDGE_DIGEST " " LLVM_VERSION_STRING "\n"));
  h.update(llvm::StringRef(triple + " O" + std::to_string(opt_level) + "\n"));
  static const char kTag[] = "; goc-link-bitcode: ";
  llvm::StringRef rest = text;
  while (rest.starts_with(kTag)) {
    llvm::StringRef line;
    std::tie(line, rest) = rest.split('\n');
    if (auto buf = llvm::MemoryBuffer::getFile(line.drop_front(sizeof(kTag) - 1))) h.update((*buf)->getBuffer());
  }
  h.update(text);
  return hex_digest(h);
}

std::string compile_partition(const std::string& text, int32_t opt_level, const std::string& triple_str,
                              llvm::SmallVector<char, 0>* obj, std::string* table) {
  llvm::LLVMContext ctx;
  llvm::SMDiagnostic diag;
  std::unique_ptr<llvm::Module> mod = llvm::parseAssemblyString(text, diag, ctx);
  if (!mod) {
    std::string msg;
    llvm::raw_string_ostream os(msg);
    diag.print("goc", os);
    return msg;
  }
  std::string err;
  auto tm = create_target_machine(triple_str, opt_level, err);
  if (!tm) return err;
  llvm::Triple triple(triple_str);
  mod->setTargetTriple(triple);
  mod->setDataLayout(tm->createDataLayout());
  link_wrapper_bitcode(*mod, text.c_str(), /*only_stateless=*/true);
  apply_frame_pointer_policy(*mod, triple);
  {
    std::string msg;
    llvm::raw_string_ostream os(msg);
    if (llvm::verifyModule(*mod, &os)) return "LLVM IR verification failed:\n" + msg;
  }
  run_opt_pipeline(*mod, tm.get(), opt_level);
  if (opt_level <= 0) {
    // The O0 pipeline runs only for coroutines; the bodies brought along for
    // inlining are not code of this partition.
    for (llvm::Function& f : *mod) {
      if (f.hasAvailableExternallyLinkage()) f.deleteBody();
    }
  }
  std::vector<std::string> names = goc_pcln::externalize_functions(*mod);
  llvm::raw_svector_ostream os(*obj);
  llvm::legacy::PassManager pass;
  if (tm->addPassesToEmitFile(pass, os, nullptr, llvm::CodeGenFileType::ObjectFile)) {
    return "TargetMachine cannot emit object file for " + triple_str;
  }
  pass.run(*mod);
  return goc_pcln::extract(*mod, tm.get(), llvm::StringRef(obj->data(), obj->size()), names, table);
}

std::string write_file(const std::string& path, llvm::StringRef data) {
  std::error_code ec;
  llvm::raw_fd_ostream os(path, ec, llvm::sys::fs::OF_None);
  if (ec) return "could not open output file " + path + ": " + ec.message();
  os << data;
  os.close();
  if (os.has_error()) {
    std::string msg = os.error().message();
    os.clear_error();
    return "failed writing " + path + ": " + msg;
  }
  return "";
}

// The operands of !goc.pcln.files, read from the text.
std::vector<std::pair<std::string, std::string>> text_display_files(llvm::StringRef ir) {
  std::vector<std::pair<std::string, std::string>> out;
  size_t at = ir.find("\n!goc.pcln.files = !{");
  if (at == llvm::StringRef::npos) return out;
  llvm::StringRef list = ir.substr(at + 1);
  list = list.substr(0, list.find('\n'));
  // The pairs alone, as a module of their own.
  std::string text = list.str() + "\n";
  llvm::DenseSet<unsigned> want;
  llvm::StringRef ids = list.split('{').second;
  while (!ids.empty()) {
    llvm::StringRef one;
    std::tie(one, ids) = ids.split(',');
    unsigned n;
    if (!one.trim(" !}").getAsInteger(10, n)) want.insert(n);
  }
  size_t left = want.size();
  for (size_t p = ir.find("\n!"); p != llvm::StringRef::npos && left > 0; p = ir.find("\n!", p + 1)) {
    llvm::StringRef line = ir.substr(p + 1);
    unsigned n;
    if (line.drop_front(1).split(' ').first.getAsInteger(10, n) || !want.count(n)) continue;
    text += line.substr(0, line.find('\n') + 1);
    --left;
  }
  llvm::LLVMContext ctx;
  llvm::SMDiagnostic diag;
  if (auto mod = llvm::parseAssemblyString(text, diag, ctx)) out = goc_pcln::display_files(*mod);
  return out;
}

// compile_partitioned compiles ir as partitions, taking from the cache what
// it holds. The first object is written to out_path; the paths of the others
// go to <out_path>.objs, one a line. handled says whether ir was one it can split.
std::string compile_partitioned(llvm::StringRef ir, int32_t opt_level, const std::string& triple_str,
                                const char* out_path, const char* pcln_path, PhaseTimer& timer, bool* handled) {
  *handled = false;
  goc_part::Plan plan;
  std::vector<goc_part::Partition>& parts = plan.parts;
  // -O 3 optimizes the program as one.
  // GOC_PARTITIONS=1 splits even a small program: how the tests reach this.
  const char* env = std::getenv("GOC_PARTITIONS");
  const goc_part::Mode mode = env && std::strcmp(env, "1") == 0 ? goc_part::Mode::kSplit
                              : opt_level >= 3                   ? goc_part::Mode::kWhole
                                                                 : goc_part::Mode::kAuto;
  if (!goc_part::split(ir, mode, &plan)) return "";
  *handled = true;
  timer.mark("split");
  if (const char* dir = std::getenv("GOC_PARTITION_DUMP")) {
    for (size_t i = 0; i < parts.size(); ++i) {
      write_file(std::string(dir) + "/" + std::to_string(i) + ".ll", "; " + parts[i].name + "\n" + plan.text(i));
    }
  }
  BuildCache cache;
  const size_t n = parts.size();
  std::vector<std::string> errs(n), objs(n), tables(n);
  std::vector<size_t> order(n);
  for (size_t i = 0; i < n; ++i) order[i] = i;
  // The largest first, so that none is left running alone at the end.
  std::stable_sort(order.begin(), order.end(),
                   [&](size_t a, size_t b) { return parts[a].size > parts[b].size; });
  std::atomic<unsigned> hits{0};
  const bool verbose = std::getenv("GOC_LLVM_TIMES") != nullptr;
  {
    llvm::DefaultThreadPool pool(llvm::hardware_concurrency());
    for (size_t i : order) {
      pool.async([&, i] {
        const std::string text = plan.text(i);
        std::string key;
        if (cache.on()) {
          key = partition_key(text, opt_level, triple_str);
          objs[i] = cache.path(key, ".o");
          auto table = cache.get(cache.path(key, ".pcln"));
          if (table && cache.get(objs[i])) {
            tables[i] = table->getBuffer().str();
            ++hits;
            return;
          }
        }
        auto t0 = std::chrono::steady_clock::now();
        llvm::SmallVector<char, 0> obj;
        errs[i] = compile_partition(text, opt_level, triple_str, &obj, &tables[i]);
        if (!errs[i].empty()) return;
        llvm::StringRef data(obj.data(), obj.size());
        // The table last: with it, the pair is complete.
        if (!cache.on() || !cache.put(objs[i], data) || !cache.put(cache.path(key, ".pcln"), tables[i])) {
          objs[i] = std::string(out_path) + "." + std::to_string(i) + ".o";  // not goc_llvm_compile_ir_pcln_goc's .part<k>.o
          errs[i] = write_file(objs[i], data);
        }
        if (verbose) {
          double s = std::chrono::duration<double>(std::chrono::steady_clock::now() - t0).count();
          std::string line;
          llvm::raw_string_ostream(line) << llvm::format("goc llvm:   %6.2f s %7zu KB  ", s, text.size() >> 10)
                                         << parts[i].name << "\n";
          std::fputs(line.c_str(), stderr);
        }
      });
    }
    pool.wait();
  }
  timer.mark(("parts " + std::to_string(n - hits) + "/" + std::to_string(n)).c_str());
  for (size_t i = 0; i < n; ++i) {
    if (!errs[i].empty()) return "(" + parts[i].name + ") " + errs[i];
  }
  std::string list;
  std::vector<llvm::StringRef> refs;
  for (size_t i = 0; i < n; ++i) {
    if (i > 0) list += objs[i] + "\n";
    refs.push_back(tables[i]);
  }
  std::string err;
  if (auto first = llvm::MemoryBuffer::getFile(objs[0], false, false)) {
    err = write_file(out_path, (*first)->getBuffer());
  } else {
    err = "reading " + objs[0] + ": " + first.getError().message();
  }
  if (err.empty()) err = write_file(std::string(out_path) + ".objs", list);
  if (!err.empty()) return err;
  llvm::LLVMContext ctx;
  llvm::Module mod("goc", ctx);
  auto tm = create_target_machine(triple_str, opt_level, err);
  if (!tm) return err;
  mod.setTargetTriple(llvm::Triple(triple_str));
  mod.setDataLayout(tm->createDataLayout());
  auto shown = text_display_files(ir);
  // The partitions have the paths as shown already (partition.cpp).
  for (size_t i = 0, k = shown.size(); i < k; ++i) shown.emplace_back(shown[i].second, shown[i].second);
  err = goc_pcln::merge(mod, tm.get(), refs, shown, pcln_path);
  timer.mark("pcln");
  if (cache.on()) cache.trim();
  return err;
}

// What compile_impl writes: an object file, the optimized IR, or the
// target's assembly (`goc build -S`, docs/spec 33 3.1).
enum class EmitKind { Object, IR, Assembly };

const char* compile_impl(const char* ir_text, int32_t opt_level,
                         const char* target_triple, const char* out_path,
                         EmitKind kind, const char* pcln_path = nullptr, bool parts = false) {
  init_llvm_once();
  if (!ir_text || !out_path) {
    return set_err("null input or output path");
  }

  PhaseTimer timer;
  if (const char* dump = std::getenv("GOC_LLVM_DUMP_IR")) {
    std::error_code dec;
    llvm::raw_fd_ostream d(dump, dec, llvm::sys::fs::OF_None);
    if (!dec) d << ir_text;
  }
  // A full debug build keeps its types and variables together.
  const char* parts_env = std::getenv("GOC_PARTITIONS");
  if (parts && pcln_path && *pcln_path && !(parts_env && std::strcmp(parts_env, "0") == 0) &&
      std::strstr(ir_text, "emissionKind: FullDebug") == nullptr) {
    bool handled = false;
    std::string err = compile_partitioned(ir_text, opt_level, resolve_triple(target_triple), out_path, pcln_path,
                                          timer, &handled);
    if (handled) return set_err(std::move(err));
  }

  llvm::LLVMContext ctx;
  llvm::SMDiagnostic sm_err;
  std::unique_ptr<llvm::Module> mod =
      llvm::parseAssemblyString(ir_text, sm_err, ctx);
  timer.mark("parse");
  if (!mod) {
    std::string msg;
    llvm::raw_string_ostream os(msg);
    sm_err.print("goc", os);
    return set_err(std::move(msg));
  }

  std::string triple_str = resolve_triple(target_triple);
  std::string tm_err;
  auto tm = create_target_machine(triple_str, opt_level, tm_err);
  if (!tm) {
    return set_err(std::move(tm_err));
  }

  llvm::Triple triple(triple_str);
  mod->setTargetTriple(triple);
  mod->setDataLayout(tm->createDataLayout());

  link_wrapper_bitcode(*mod, ir_text);
  apply_frame_pointer_policy(*mod, triple);

  // On WebAssembly a call whose type differs from the function's is a trap
  // (the backend replaces it with `unreachable`), not a call that happens
  // to work as on a 64-bit host: it is the compiler's bug, so say which
  // (docs/spec 33 1.1).
  if (triple.isWasm()) {
    std::string bad = call_type_mismatches(*mod);
    if (!bad.empty()) {
      return set_err("call type differs from the callee's (a goc bug):\n" + bad);
    }
  }

  {
    std::string verify_err;
    llvm::raw_string_ostream os(verify_err);
    if (llvm::verifyModule(*mod, &os)) {
      return set_err("LLVM IR verification failed:\n" + verify_err);
    }
  }

  timer.mark("verify");
  run_opt_pipeline(*mod, tm.get(), opt_level);
  timer.mark("optimize");

  if (kind == EmitKind::Object && pcln_path && *pcln_path) {
    // The object in memory first: goc.pcln is built from its line tables
    // (Spec34.2, pcln.cpp).
    std::vector<std::string> names = goc_pcln::externalize_functions(*mod);
    std::vector<llvm::SmallVector<char, 0>> objbufs;
    std::string cgerr = codegen_partitions(*mod, tm.get(), triple_str, opt_level, objbufs);
    if (!cgerr.empty()) return set_err(std::move(cgerr));
    timer.mark(("codegen/" + std::to_string(objbufs.size())).c_str());
    // Partition 0 is out_path; partition k, out_path.part<k>.o, which the
    // driver links too (target.goc).
    std::vector<llvm::StringRef> objrefs;
    for (size_t k = 0; k < objbufs.size(); ++k) {
      std::string path = k == 0 ? std::string(out_path)
                                : std::string(out_path) + ".part" + std::to_string(k) + ".o";
      std::error_code oec;
      llvm::raw_fd_ostream odest(path, oec, llvm::sys::fs::OF_None);
      if (oec) {
        return set_err("could not open output file " + path + ": " + oec.message());
      }
      odest.write(objbufs[k].data(), objbufs[k].size());
      odest.flush();
      if (odest.has_error()) {
        std::string em = odest.error().message();
        odest.clear_error();
        return set_err("failed writing object output: " + em);
      }
      objrefs.push_back(llvm::StringRef(objbufs[k].data(), objbufs[k].size()));
    }
    std::string perr = goc_pcln::build(*mod, tm.get(), objrefs, names, pcln_path);
    if (!perr.empty()) return set_err(std::move(perr));
    timer.mark("pcln");
    return "";
  }

  std::error_code ec;
  llvm::raw_fd_ostream dest(out_path, ec, llvm::sys::fs::OF_None);
  if (ec) {
    return set_err("could not open output file " + std::string(out_path) +
                   ": " + ec.message());
  }

  if (kind == EmitKind::IR) {
    mod->print(dest, nullptr);
    dest.flush();
    if (dest.has_error()) {
      std::string em = dest.error().message();
      dest.clear_error();
      return set_err("failed writing IR output: " + em);
    }
    return "";
  }

  llvm::legacy::PassManager pass;
  const bool asm_out = kind == EmitKind::Assembly;
  if (tm->addPassesToEmitFile(pass, dest, nullptr,
                              asm_out ? llvm::CodeGenFileType::AssemblyFile
                                      : llvm::CodeGenFileType::ObjectFile)) {
    return set_err(std::string("TargetMachine cannot emit ") +
                   (asm_out ? "assembly" : "object file") + " for " + triple_str);
  }
  pass.run(*mod);
  dest.flush();
  if (dest.has_error()) {
    std::string em = dest.error().message();
    dest.clear_error();
    return set_err("failed writing object output: " + em);
  }
  return "";
}

}  // namespace


namespace {
// ABI-compatible mirror of the runtime's GocString, so the self-hosted
// compiler can call the bridge through an @extern declaration instead of
// importing C++ headers.
struct GocStringAbi {
  void* owner;
  const uint8_t* data;
  int64_t len;
};

// The goc runtime (libgoc_rt.a) defines these strongly.  The stage-0
// runtime that links the seed compiler does not, so these weak fallbacks give
// it an owner-less heap copy that is never freed: no dangling pointer into
// the bridge's buffers, at the cost of a small leak in the seed only.
// scripts/goc_check.sh fails if a self-hosted goc ends up with these weak
// fallbacks instead of the runtime's.
extern "C" {
__attribute__((weak)) void goc_str_from_bytes(const uint8_t* data, int64_t len,
                                             GocStringAbi* out) {
  out->owner = nullptr;
  out->len = len > 0 ? len : 0;
  out->data = nullptr;
  if (out->len > 0) {
    uint8_t* copy = static_cast<uint8_t*>(std::malloc(static_cast<size_t>(out->len)));
    if (!copy) std::abort();
    std::memcpy(copy, data, static_cast<size_t>(out->len));
    out->data = copy;
  }
}
__attribute__((weak)) void goc_str_release(const GocStringAbi*) {}
}

void fill_goc_string(GocStringAbi* out, const std::string& s) {
  if (!out) return;
  goc_str_release(out);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()),
                    static_cast<int64_t>(s.size()), out);
}

std::string goc_arg_string(const GocStringAbi* s) {
  if (!s || !s->data || s->len <= 0) return std::string();
  return std::string(reinterpret_cast<const char*>(s->data),
                     static_cast<size_t>(s->len));
}
}  // namespace

extern "C" {

void goc_llvm_compile_ir_goc(const GocStringAbi* ir, int32_t opt_level,
                           const GocStringAbi* triple, const GocStringAbi* out,
                           GocStringAbi* err) {
  std::string irs = goc_arg_string(ir);
  std::string ts = goc_arg_string(triple);
  std::string outs = goc_arg_string(out);
  const char* e = goc_llvm_compile_ir(irs.c_str(), opt_level, ts.c_str(), outs.c_str());
  std::string err_copy = (e && *e) ? std::string(e) : std::string();
  fill_goc_string(err, err_copy);
}

void goc_llvm_compile_ir_pcln_goc(const GocStringAbi* ir, int32_t opt_level,
                                const GocStringAbi* triple, const GocStringAbi* out,
                                const GocStringAbi* pcln_out, GocStringAbi* err) {
  std::string irs = goc_arg_string(ir);
  std::string ts = goc_arg_string(triple);
  std::string outs = goc_arg_string(out);
  std::string ps = goc_arg_string(pcln_out);
  const char* e = compile_impl(irs.c_str(), opt_level, ts.c_str(), outs.c_str(),
                               EmitKind::Object, ps.c_str());
  std::string err_copy = (e && *e) ? std::string(e) : std::string();
  fill_goc_string(err, err_copy);
}

// Like goc_llvm_compile_ir_pcln_goc, and may leave more objects to link, whose
// paths are the lines of <out>.objs: compiled in parts, those it has seen
// before from the build cache (partition.h). A name of its own, since the
// seed compiler of a bootstrap knows only the one above.
void goc_llvm_compile_ir_parts_goc(const GocStringAbi* ir, int32_t opt_level,
                                const GocStringAbi* triple, const GocStringAbi* out,
                                const GocStringAbi* pcln_out, GocStringAbi* err) {
  std::string irs = goc_arg_string(ir);
  std::string ts = goc_arg_string(triple);
  std::string outs = goc_arg_string(out);
  std::string ps = goc_arg_string(pcln_out);
  const char* e = compile_impl(irs.c_str(), opt_level, ts.c_str(), outs.c_str(),
                               EmitKind::Object, ps.c_str(), true);
  std::string err_copy = (e && *e) ? std::string(e) : std::string();
  fill_goc_string(err, err_copy);
}

void goc_llvm_emit_asm_goc(const GocStringAbi* ir, int32_t opt_level,
                         const GocStringAbi* triple, const GocStringAbi* out,
                         GocStringAbi* err) {
  std::string irs = goc_arg_string(ir);
  std::string ts = goc_arg_string(triple);
  std::string outs = goc_arg_string(out);
  const char* e = goc_llvm_emit_asm(irs.c_str(), opt_level, ts.c_str(), outs.c_str());
  std::string err_copy = (e && *e) ? std::string(e) : std::string();
  fill_goc_string(err, err_copy);
}

void goc_llvm_optimize_ir_goc(const GocStringAbi* ir, int32_t opt_level,
                            const GocStringAbi* triple, const GocStringAbi* out,
                            GocStringAbi* err) {
  std::string irs = goc_arg_string(ir);
  std::string ts = goc_arg_string(triple);
  std::string outs = goc_arg_string(out);
  const char* e = goc_llvm_optimize_ir(irs.c_str(), opt_level, ts.c_str(), outs.c_str());
  std::string err_copy = (e && *e) ? std::string(e) : std::string();
  fill_goc_string(err, err_copy);
}

void goc_llvm_default_triple_goc(GocStringAbi* out) {
  init_llvm_once();
  std::string t = llvm::sys::getDefaultTargetTriple();
  fill_goc_string(out, t);
}

}  // extern "C"

extern "C" {

const char* goc_llvm_compile_ir(const char* ir_text, int32_t opt_level,
                               const char* target_triple,
                               const char* out_obj_path) {
  return compile_impl(ir_text, opt_level, target_triple, out_obj_path, EmitKind::Object);
}

const char* goc_llvm_compile_ir_pcln(const char* ir_text, int32_t opt_level,
                                    const char* target_triple,
                                    const char* out_obj_path,
                                    const char* out_pcln_path) {
  return compile_impl(ir_text, opt_level, target_triple, out_obj_path, EmitKind::Object,
                      out_pcln_path);
}

const char* goc_llvm_emit_asm(const char* ir_text, int32_t opt_level,
                             const char* target_triple,
                             const char* out_asm_path) {
  return compile_impl(ir_text, opt_level, target_triple, out_asm_path, EmitKind::Assembly);
}

const char* goc_llvm_optimize_ir(const char* ir_text, int32_t opt_level,
                                const char* target_triple,
                                const char* out_ir_path) {
  return compile_impl(ir_text, opt_level, target_triple, out_ir_path, EmitKind::IR);
}

const char* goc_llvm_default_triple(void) {
  init_llvm_once();
  g_last_str = llvm::sys::getDefaultTargetTriple();
  return g_last_str.c_str();
}

const char* goc_llvm_datalayout(const char* target_triple) {
  init_llvm_once();
  std::string triple_str = resolve_triple(target_triple);
  std::string err;
  auto tm = create_target_machine(triple_str, 2, err);
  if (!tm) {
    g_last_str.clear();
    return g_last_str.c_str();
  }
  g_last_str = tm->createDataLayout().getStringRepresentation();
  return g_last_str.c_str();
}

}  // extern "C"
