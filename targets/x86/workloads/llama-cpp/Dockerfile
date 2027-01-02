# llama.cpp for an x86 node, the release and patch the Xavier runs (workloads/llama-cpp), with CUDA 13.5.
# scripts/build-workloads gives the shared CUDA base (targets/x86/workloads/cuda-base).
ARG BASE
FROM nvidia/cuda:13.5.1-devel-ubuntu26.04@sha256:4fcaea0ce0bf767a67ba2f7cb6be1f667692d8c90fbb68279fff2597ce305f62 AS build

ARG LLAMA_VERSION=v1.3.0

RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential cmake git ninja-build \
 && rm -rf /var/lib/apt/lists/*

RUN git clone --depth 1 -b "$LLAMA_VERSION" https://github.com/ggml-org/llama.cpp /opt/llama.cpp
WORKDIR /opt/llama.cpp
# Turing is sm_75, which v1.3.0 doesn't compile for without it either.
COPY patai.patch /opt/patai.patch
RUN git apply --verbose /opt/patai.patch

# Every NVIDIA GPU from Turing on, compiled ahead so no start waits for it. The CPU half is built for each level of
# x86-64 and the best one is loaded at the start, with the GPU half, from the folder the programs are in.
RUN cmake -B build -G Ninja -DCMAKE_BUILD_TYPE=Release \
      -DGGML_CUDA=ON -DCMAKE_CUDA_ARCHITECTURES="75-real;80-real;86-real;89-real;90-real;120a-real" \
      -DGGML_NATIVE=OFF -DGGML_BACKEND_DL=ON -DGGML_CPU_ALL_VARIANTS=ON \
      -DCMAKE_BUILD_WITH_INSTALL_RPATH=ON -DCMAKE_INSTALL_RPATH='$ORIGIN' \
      -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_CURL=OFF \
 && cmake --build build --target llama-server llama-cli llama-bench ggml-cuda $(ninja -C build -t targets all | sed -n 's/^\(ggml-cpu-[a-z0-9_]*\): phony$/\1/p') \
 && mkdir -p /out \
 && cp build/bin/llama-server build/bin/llama-cli build/bin/llama-bench /out/ \
 && cp -P build/bin/*.so* /out/ \
 && strip --strip-unneeded /out/* \
 && test -e /out/libggml-cuda.so && test "$(ls /out/libggml-cpu-*.so | wc -l)" -gt 5

FROM ${BASE}
COPY --from=build /out/ /opt/llama.cpp/
RUN ln -s /opt/llama.cpp/llama-server /opt/llama.cpp/llama-cli /opt/llama.cpp/llama-bench /usr/local/bin/
WORKDIR /models
ENTRYPOINT ["/usr/local/bin/llama-server"]
LABEL org.opencontainers.image.source=https://github.com/patrickwasp/patai_node_xavier
