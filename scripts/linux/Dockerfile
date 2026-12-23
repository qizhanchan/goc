# The Linux image goc is built and checked in, for x86-64 and arm64: what
# scripts/linux/ci_deps.sh installs on the CI's runners, and Go, which the
# checks compare goc with. It holds no goc: scripts/linux/test.sh builds the
# image, sends the working tree in and runs the checks.
#
#   docker build -t goc-linux scripts/linux       (or podman build)
FROM docker.io/library/ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl gnupg \
      build-essential pkg-config xz-utils python3 git time perl procps file \
      libsqlite3-dev libopenblas-dev zlib1g-dev libzstd-dev libxml2-dev \
 && curl -fsSL https://apt.llvm.org/llvm-snapshot.gpg.key | gpg --dearmor -o /usr/share/keyrings/llvm.gpg \
 && echo "deb [signed-by=/usr/share/keyrings/llvm.gpg] http://apt.llvm.org/noble/ llvm-toolchain-noble-22 main" > /etc/apt/sources.list.d/llvm.list \
 && apt-get update && apt-get install -y --no-install-recommends \
      clang-22 lld-22 llvm-22 llvm-22-dev libclang-22-dev libclang-rt-22-dev libc++-22-dev libc++abi-22-dev \
 && rm -rf /var/lib/apt/lists/*

# std/go.mod needs a newer Go than Ubuntu's. Sums: https://go.dev/dl/
ARG GO_VERSION=1.27.5
ARG GO_SHA256_AMD64=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
ARG GO_SHA256_ARM64=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
RUN arch=$(dpkg --print-architecture) \
 && case "$arch" in amd64) sum=$GO_SHA256_AMD64 ;; arm64) sum=$GO_SHA256_ARM64 ;; *) echo "no Go for $arch" >&2; exit 1 ;; esac \
 && curl -fsSL -o /tmp/go.tar.gz "https://go.dev/dl/go$GO_VERSION.linux-$arch.tar.gz" \
 && echo "$sum  /tmp/go.tar.gz" | sha256sum -c - \
 && tar -C /usr/local -xzf /tmp/go.tar.gz && rm /tmp/go.tar.gz

ENV GOC_LLVM_DIR=/usr/lib/llvm-22 LANG=C.UTF-8 GOTOOLCHAIN=local \
    PATH=/usr/lib/llvm-22/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
# Not root, as on the CI: root may read and write what tests expect it cannot.
# /run/syslog is where log/syslog finds the logger in_container.sh starts.
RUN useradd -m goc && mkdir /work && chown goc /work && ln -s /tmp/syslog.sock /run/syslog
USER goc
WORKDIR /work
