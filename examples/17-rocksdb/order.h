// A rocksdb::Comparator whose order a goc struct gives (`@implements`):
// it overrides `Cmp`; the name and the key-shortening hooks, which take
// C++ pointers, are here.
#pragma once
#include <rocksdb/comparator.h>
#include <rocksdb/db.h>

namespace order {

class KeyOrder : public rocksdb::Comparator {
 public:
  virtual int Cmp(const rocksdb::Slice& a, const rocksdb::Slice& b) const = 0;

  int Compare(const rocksdb::Slice& a, const rocksdb::Slice& b) const override {
    return Cmp(a, b);
  }
  const char* Name() const override { return "goc.KeyOrder"; }
  // Not shortening keys is always correct.
  void FindShortestSeparator(std::string*, const rocksdb::Slice&) const override {}
  void FindShortSuccessor(std::string*) const override {}
};

// A C++ pointer is a raw pointer on the goc side, a reference a borrow
// for the call (docs/spec 32 2.2): these take references where RocksDB
// takes pointers, and own the iterator RocksDB hands out.

// Copies into a std::string the caller holds (libstdc++'s std::string
// cannot come back to goc by value: it points into itself).
inline void SliceString(const rocksdb::Slice& s, std::string& out) { out.assign(s.data(), s.size()); }
inline void StatusString(const rocksdb::Status& s, std::string& out) { out = s.ToString(); }

inline rocksdb::Status Open(const rocksdb::Options& o, const std::string& path, std::unique_ptr<rocksdb::DB>& db) {
  return rocksdb::DB::Open(o, path, &db);
}
inline rocksdb::Status Get(rocksdb::DB& db, const rocksdb::ReadOptions& ro, const rocksdb::Slice& key, std::string& value) {
  return db.Get(ro, key, &value);
}
inline rocksdb::Status Write(rocksdb::DB& db, const rocksdb::WriteOptions& wo, rocksdb::WriteBatch& batch) {
  return db.Write(wo, &batch);
}
inline std::unique_ptr<rocksdb::Iterator> Iterate(rocksdb::DB& db, const rocksdb::ReadOptions& ro) {
  return std::unique_ptr<rocksdb::Iterator>(db.NewIterator(ro));
}

}  // namespace order
