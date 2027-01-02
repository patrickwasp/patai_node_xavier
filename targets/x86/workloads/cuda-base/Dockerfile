# The CUDA runtime the GPU services share on an x86 node, as workloads/cuda-base is the Xavier's: Ubuntu 26.04, and of
# CUDA 13.5 only the runtime and cuBLAS. The NVIDIA runtime mounts the driver and libcuda from the OS.
FROM nvidia/cuda:13.5.1-devel-ubuntu26.04@sha256:4fcaea0ce0bf767a67ba2f7cb6be1f667692d8c90fbb68279fff2597ce305f62 AS cuda

FROM ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd
COPY --from=cuda /usr/local/cuda/lib64/libcudart.so.13 /usr/local/cuda/lib64/libcublas.so.13 \
     /usr/local/cuda/lib64/libcublasLt.so.13 /usr/local/cuda/lib64/
RUN apt-get update \
 && apt-get install -y --no-install-recommends libgomp1 \
 && rm -rf /var/lib/apt/lists/* \
 && echo /usr/local/cuda/lib64 > /etc/ld.so.conf.d/cuda.conf \
 && ldconfig
# What the NVIDIA runtime looks for before it mounts anything. utility is nvidia-smi.
ENV NVIDIA_VISIBLE_DEVICES=all NVIDIA_DRIVER_CAPABILITIES=compute,utility
LABEL org.opencontainers.image.source=https://github.com/patrickwasp/patai_node_xavier
