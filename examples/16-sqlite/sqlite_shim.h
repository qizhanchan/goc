// Typed constants for sqlite's C macros and null arguments, which
// `import Cpp` cannot import (a macro with a cast, a null function pointer).
#pragma once
#include <sqlite3.h>

static const sqlite3_destructor_type kSqliteTransient = SQLITE_TRANSIENT;
static const char** const kSqliteNoTail = 0;
static inline int prepare(sqlite3* db, const char* sql, sqlite3_stmt** stmt) {
  return sqlite3_prepare_v2(db, sql, -1, stmt, kSqliteNoTail);
}
typedef int (*sqlite_exec_callback)(void*, int, char**, char**);
static const sqlite_exec_callback kNoCallback = 0;
static void* const kNoArg = 0;
// signed: plain char is unsigned on arm64 Linux, and main.goc says int8.
static signed char** const kNoErrmsg = 0;
