# stable-diffusion.cpp for an x86 node, the release the Xavier runs (workloads/sd-cpp), with CUDA 13.5.
# scripts/build-workloads gives the shared CUDA base (targets/x86/workloads/cuda-base).
ARG BASE
FROM nvidia/cuda:13.5.1-devel-ubuntu26.04@sha256:4fcaea0ce0bf767a67ba2f7cb6be1f667692d8c90fbb68279fff2597ce305f62 AS build

ARG SDCPP_VERSION=master-1091-b9d7176

RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential cmake git ninja-build \
 && rm -rf /var/lib/apt/lists/*

# Only the ggml submodule, as for the Xavier, so every node makes the same picture from a seed.
RUN git clone --depth 1 -b "$SDCPP_VERSION" https://github.com/leejet/stable-diffusion.cpp /opt/sd.cpp \
 && git -C /opt/sd.cpp submodule update --init --depth 1 ggml
WORKDIR /opt/sd.cpp

# Turing is before sm_80 too, where CUDA has no __float22bfloat162_rn (workloads/sd-cpp/Dockerfile).
RUN sed -i 's/__float22bfloat162_rn(make_float2(\(swiglu([^)]*)\), \(swiglu([^)]*)\)))/CUDABFloat162{__float2bfloat16(\1), __float2bfloat16(\2)}/' \
      src/core/cuda/bf16.cu \
 && ! grep -q __float22bfloat162_rn src/core/cuda/bf16.cu

# Every NVIDIA GPU from Turing on, compiled ahead so no start waits for it. The CPU half is built for each level of
# x86-64 and the best one is loaded at the start, with the GPU half, from the folder the programs are in.
RUN cmake -B build -G Ninja -DCMAKE_BUILD_TYPE=Release \
      -DSD_CUDA=ON -DCMAKE_CUDA_ARCHITECTURES="75-real;80-real;86-real;89-real;90-real;120a-real" -DSD_CUDA_CUTLASS_PATH= \
      -DSD_WEBP=OFF -DSD_WEBM=OFF -DSD_SERVER_BUILD_FRONTEND=OFF \
      -DGGML_NATIVE=OFF -DGGML_BACKEND_DL=ON -DGGML_CPU_ALL_VARIANTS=ON -DSD_BUILD_SHARED_GGML_LIB=ON \
      -DCMAKE_BUILD_WITH_INSTALL_RPATH=ON -DCMAKE_INSTALL_RPATH='$ORIGIN' \
 && cmake --build build --target sd-cli sd-server ggml-cuda $(ninja -C build -t targets all | sed -n 's/^\(ggml-cpu-[a-z0-9_]*\): phony$/\1/p') \
 && mkdir -p /out \
 && cp build/bin/sd-cli build/bin/sd-server /out/ \
 && find build -name '*.so*' -not -path '*/CMakeFiles/*' -exec cp -P {} /out/ \; \
 && strip --strip-unneeded /out/* \
 && test -e /out/libggml-cuda.so && test "$(ls /out/libggml-cpu-*.so | wc -l)" -gt 5

FROM ${BASE}
COPY --from=build /out/ /opt/sd.cpp/
RUN ln -s /opt/sd.cpp/sd-server /opt/sd.cpp/sd-cli /usr/local/bin/
WORKDIR /models
ENTRYPOINT ["/usr/local/bin/sd-server"]
LABEL org.opencontainers.image.source=https://github.com/patrickwasp/patai_node_xavier
