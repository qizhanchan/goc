// The pprof protobuf encoder (Spec34.9.1), included by rt_prof.cpp inside
// an anonymous namespace on every target. The includer defines
// realtime_ns() and, after this, pc_info(pc): the function and image a
// code address lies in (on WebAssembly only its number).

// ---- Minimal pprof protobuf writer ------------------------------------------

class Proto {
 public:
  std::string buf;

  void varint(uint64_t v) {
    while (v >= 0x80) {
      buf.push_back(static_cast<char>((v & 0x7f) | 0x80));
      v >>= 7;
    }
    buf.push_back(static_cast<char>(v));
  }
  void tag(uint32_t field, uint32_t wire) { varint((uint64_t(field) << 3) | wire); }
  void u64(uint32_t field, uint64_t v) {
    if (v == 0) return;
    tag(field, 0);
    varint(v);
  }
  void i64(uint32_t field, int64_t v) {
    if (v == 0) return;
    tag(field, 0);
    varint(static_cast<uint64_t>(v));
  }
  void bytes(uint32_t field, const std::string& s) {
    tag(field, 2);
    varint(s.size());
    buf.append(s);
  }
  void str(uint32_t field, const std::string& s) { bytes(field, s); }
};

// A profile location's function and image (Spec34.9.1): the goc name
// from the shared symbolizer, the link name as the system name, and the
// image the pc lies in, so a frame in a system library is never put down
// to the executable's last symbol.
struct PcInfo {
  std::string name;
  std::string system_name;
  std::string image;
  uintptr_t image_lo = 0, image_hi = 0;
  bool main_image = false;
  // From goc.pcln (Spec34.2): the frames at this pc, innermost first,
  // with file and line; empty when the table does not cover it.
  struct Frame {
    std::string name, file;
    int64_t line;
  };
  std::vector<Frame> frames;
};

static PcInfo pc_info(uintptr_t pc);

struct PprofSample {
  std::vector<uintptr_t> pcs;
  std::vector<int64_t> values;
  std::vector<std::pair<std::string, std::string>> labels;
  bool locs = false;  // pcs are goc_caller_loc records (the tasks, await profiles)
};

// A location record (an await site) as a profile location.
static PcInfo loc_pc_info(uintptr_t p) {
  PcInfo r;
  const auto* l = reinterpret_cast<const goc_caller_loc*>(p);
  r.name = r.system_name = l->func ? l->func : "";
  r.frames.push_back(PcInfo::Frame{r.name, l->file ? l->file : "", l->line});
  return r;
}

static std::string encode_pprof(
    const std::vector<std::pair<std::string, std::string>>& value_types,
    const std::vector<PprofSample>& samples,
    int64_t duration_ns = 0,
    const std::string& period_type = "",
    const std::string& period_unit = "",
    int64_t period = 0) {
  std::vector<std::string> strtab;
  std::unordered_map<std::string, int64_t> strmap;
  auto intern = [&](const std::string& s) -> int64_t {
    auto it = strmap.find(s);
    if (it != strmap.end()) return it->second;
    int64_t id = static_cast<int64_t>(strtab.size());
    strtab.push_back(s);
    strmap[s] = id;
    return id;
  };
  intern("");

  std::unordered_map<uintptr_t, uint64_t> loc_ids;
  std::unordered_map<uintptr_t, PcInfo> loc_info;
  std::unordered_map<std::string, uint64_t> fn_ids;
  std::unordered_map<std::string, std::string> fn_system;
  std::unordered_map<std::string, uint64_t> map_ids;
  std::vector<PcInfo> maps;  // one per image, in id order
  Proto out;

  for (const auto& vt : value_types) {
    Proto m;
    m.i64(1, intern(vt.first));
    m.i64(2, intern(vt.second));
    out.bytes(1, m.buf);
  }

  for (const auto& s : samples) {
    Proto sm;
    for (uintptr_t pc : s.pcs) {
      uint64_t lid = 0;
      auto it = loc_ids.find(pc);
      if (it != loc_ids.end()) {
        lid = it->second;
      } else {
        lid = static_cast<uint64_t>(loc_ids.size() + 1);
        loc_ids[pc] = lid;
        PcInfo info = s.locs ? loc_pc_info(pc) : pc_info(pc);
        if (info.frames.empty()) info.frames.push_back(PcInfo::Frame{info.name, "", 0});
        // A function is a name in a file: the key holds both.
        for (const auto& fr : info.frames) {
          std::string key = fr.name + '\0' + fr.file;
          if (fn_ids.find(key) == fn_ids.end()) {
            fn_ids[key] = static_cast<uint64_t>(fn_ids.size() + 1);
            // The physical function's link name; inlined ones have none.
            fn_system[key] = &fr == &info.frames.back() ? info.system_name : fr.name;
          }
        }
        if (!info.image.empty() && map_ids.find(info.image) == map_ids.end()) {
          map_ids[info.image] = static_cast<uint64_t>(maps.size() + 1);
          maps.push_back(info);
        }
        loc_info[pc] = std::move(info);
      }
      sm.u64(1, lid);
    }
    for (int64_t v : s.values) {
      // Sample.value is positional: a zero must still be written.
      sm.tag(2, 0);
      sm.varint(static_cast<uint64_t>(v));
    }
    for (const auto& kv : s.labels) {
      Proto lm;
      lm.i64(1, intern(kv.first));
      lm.i64(2, intern(kv.second));
      sm.bytes(3, lm.buf);
    }
    out.bytes(2, sm.buf);
  }

  // pprof takes the first mapping as the main binary: the executable goes
  // first whatever image the first sample's leaf was in.
  std::stable_partition(maps.begin(), maps.end(),
                        [](const PcInfo& m) { return m.main_image; });
  for (size_t i = 0; i < maps.size(); ++i) map_ids[maps[i].image] = static_cast<uint64_t>(i + 1);
  for (size_t i = 0; i < maps.size(); ++i) {
    Proto mm;
    mm.u64(1, static_cast<uint64_t>(i + 1));
    mm.u64(2, static_cast<uint64_t>(maps[i].image_lo));
    mm.u64(3, static_cast<uint64_t>(maps[i].image_hi));
    mm.u64(4, 0);
    mm.i64(5, intern(maps[i].image));
    mm.tag(7, 0);
    mm.varint(1);  // has_functions: pprof need not symbolize again
    out.bytes(3, mm.buf);
  }

  for (const auto& kv : loc_ids) {
    const PcInfo& info = loc_info[kv.first];
    Proto lm;
    lm.u64(1, kv.second);
    if (!info.image.empty()) lm.u64(2, map_ids[info.image]);
    lm.u64(3, static_cast<uint64_t>(kv.first));
    // Location.line: innermost first, as pprof expects for inlined calls.
    for (const auto& fr : info.frames) {
      Proto line;
      line.u64(1, fn_ids[fr.name + '\0' + fr.file]);
      if (fr.line > 0) line.i64(2, fr.line);
      lm.bytes(4, line.buf);
    }
    out.bytes(4, lm.buf);
  }

  for (const auto& kv : fn_ids) {
    size_t z = kv.first.find('\0');
    std::string name = kv.first.substr(0, z);
    std::string file = z == std::string::npos ? std::string() : kv.first.substr(z + 1);
    Proto fm;
    fm.u64(1, kv.second);
    fm.i64(2, intern(name));
    fm.i64(3, intern(fn_system[kv.first]));
    if (!file.empty()) fm.i64(4, intern(file));
    out.bytes(5, fm.buf);
  }

  // Interned before the string table is written, or their ids point past
  // its end.
  Proto pt;
  if (!period_type.empty()) {
    pt.i64(1, intern(period_type));
    pt.i64(2, intern(period_unit));
  }

  for (const auto& s : strtab) {
    out.str(6, s);
  }

  out.i64(9, realtime_ns());
  if (duration_ns > 0) out.i64(10, duration_ns);
  if (!period_type.empty()) {
    out.bytes(11, pt.buf);
    out.i64(12, period);
  }
  return out.buf;
}

// Waits (or suspensions) by stack: count and nanoseconds.
struct ContProf {
  std::mutex mu;
  std::map<std::vector<uintptr_t>, std::pair<int64_t, int64_t>> sites;  // count, ns
  std::atomic<bool> on{false};
};

// first: the count's name ("contentions", "suspensions").
std::string cont_encode(ContProf& p, bool locs = false, const char* first = "contentions") {
  std::vector<PprofSample> samples;
  {
    std::lock_guard<std::mutex> lk(p.mu);
    for (const auto& kv : p.sites) {
      PprofSample ps;
      ps.pcs = kv.first;
      ps.values = {kv.second.first, kv.second.second};
      ps.locs = locs;
      samples.push_back(std::move(ps));
    }
  }
  return encode_pprof({{first, "count"}, {"delay", "nanoseconds"}}, samples);
}
