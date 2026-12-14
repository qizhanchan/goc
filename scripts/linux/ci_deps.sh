#!/bin/sh
# Installs LLVM 22 and the libraries goc's checks use on the CI's Ubuntu
# 24.04 runners (.github/workflows/ci.yml), and points the later steps at
# LLVM through $GITHUB_ENV and $GITHUB_PATH.
set -e
sudo apt-get update
sudo apt-get install -y --no-install-recommends \
  ca-certificates curl gnupg lsb-release \
  build-essential pkg-config xz-utils python3 \
  libsqlite3-dev libopenblas-dev zlib1g-dev libzstd-dev libxml2-dev
curl -fsSL https://apt.llvm.org/llvm-snapshot.gpg.key | sudo gpg --dearmor -o /usr/share/keyrings/llvm.gpg
echo "deb [signed-by=/usr/share/keyrings/llvm.gpg] http://apt.llvm.org/noble/ llvm-toolchain-noble-22 main" |
  sudo tee /etc/apt/sources.list.d/llvm.list
sudo apt-get update
sudo apt-get install -y --no-install-recommends \
  clang-22 lld-22 llvm-22 llvm-22-dev libclang-22-dev libclang-rt-22-dev libc++-22-dev libc++abi-22-dev
echo "GOC_LLVM_DIR=/usr/lib/llvm-22" >>"$GITHUB_ENV"
echo "/usr/lib/llvm-22/bin" >>"$GITHUB_PATH"
