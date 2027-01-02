# Speech to text for an x86 node, the releases the Xavier runs (workloads/speech-to-text): Cactus's engine for Whistle on
# the CPU, whisper.cpp for Whisper with CUDA 13.5, patai-transcribe in front, and an FFmpeg of its own that only turns a
# recording into WAV. scripts/build-workloads gives the shared CUDA base (targets/x86/workloads/cuda-base).
ARG BASE
FROM nvidia/cuda:13.5.1-devel-ubuntu26.04@sha256:4fcaea0ce0bf767a67ba2f7cb6be1f667692d8c90fbb68279fff2597ce305f62 AS tools

RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential ca-certificates cmake curl git nasm ninja-build xz-utils \
 && rm -rf /var/lib/apt/lists/*

FROM tools AS whisper
ARG WHISPER_VERSION=v1.9.5
RUN git clone --depth 1 -b "$WHISPER_VERSION" https://github.com/ggml-org/whisper.cpp /opt/whisper.cpp
WORKDIR /opt/whisper.cpp
# Every NVIDIA GPU from Turing on, compiled ahead so no start waits for it. The CPU half is built for each level of
# x86-64 and the best one is loaded at the start, with the GPU half, from the folder the programs are in.
RUN cmake -B build -G Ninja -DCMAKE_BUILD_TYPE=Release \
      -DGGML_CUDA=ON -DCMAKE_CUDA_ARCHITECTURES="75-real;80-real;86-real;89-real;90-real;120a-real" \
      -DGGML_NATIVE=OFF -DGGML_BACKEND_DL=ON -DGGML_CPU_ALL_VARIANTS=ON \
      -DCMAKE_BUILD_WITH_INSTALL_RPATH=ON -DCMAKE_INSTALL_RPATH='$ORIGIN' \
      -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=ON -DWHISPER_BUILD_SERVER=ON \
 && cmake --build build --target whisper-server whisper-cli whisper-bench ggml-cuda $(ninja -C build -t targets all | sed -n 's/^\(ggml-cpu-[a-z0-9_]*\): phony$/\1/p') \
 && mkdir -p /out \
 && cp build/bin/whisper-server build/bin/whisper-cli build/bin/whisper-bench /out/ \
 && find build -name '*.so*' -not -path '*/CMakeFiles/*' -exec cp -P {} /out/ \; \
 && strip --strip-unneeded /out/* \
 && test -e /out/libggml-cuda.so && test "$(ls /out/libggml-cpu-*.so | wc -l)" -gt 5

# The server hands each recording to `ffmpeg` for WAV at 16 kHz. Browsers record Opus in WebM (Chrome) or Ogg
# (Firefox), and AAC in MP4 (Safari), and an API's caller may send any. Only those, MP3, FLAC and WAV: a few MB, LGPL,
# against Ubuntu's 200 MB with every codec.
FROM tools AS ffmpeg
ARG FFMPEG_VERSION=9.0.2
ARG FFMPEG_SHA256=8c3850283eb25fa026482078a04051e0be17347b09ef81a0849bec15a96e002e
RUN curl -fsSL -o /ffmpeg.tar.xz "https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz" \
 && echo "${FFMPEG_SHA256}  /ffmpeg.tar.xz" | sha256sum -c - \
 && mkdir /opt/ffmpeg && tar -xJf /ffmpeg.tar.xz -C /opt/ffmpeg --strip-components=1
WORKDIR /opt/ffmpeg
RUN ./configure --disable-everything --disable-autodetect --disable-network --disable-doc --disable-debug \
      --disable-ffplay --disable-ffprobe --disable-avdevice --disable-swscale \
      --enable-protocol=file \
      --enable-demuxer=matroska,ogg,mov,wav,mp3,flac,aac \
      --enable-parser=opus,vorbis,aac,mpegaudio,flac \
      --enable-decoder=opus,vorbis,aac,mp3,flac,pcm_s16le,pcm_s24le,pcm_s32le,pcm_f32le,pcm_u8,pcm_alaw,pcm_mulaw \
      --enable-filter=abuffer,abuffersink,aformat,anull,aresample \
      --enable-encoder=pcm_s16le --enable-muxer=wav \
 && make -j"$(nproc)" ffmpeg \
 && mkdir -p /out/bin && cp ffmpeg /out/bin/ && strip --strip-unneeded /out/bin/ffmpeg

# Cactus's engine as Cactus builds it for Linux on x86-64, from source commit 89a1c50 of github.com/cactus-compute/cactus,
# checked against its release's manifest. It runs on the CPU.
FROM tools AS cactus
ARG CACTUS_VERSION=4.1.0
ARG CACTUS_SHA256=d3fabf298fed9da8db319c90fbce62c898930699d87c0468b20262860b337098
RUN curl -fsSL -o /cactus \
      "https://huggingface.co/Cactus-Compute/cactus/resolve/569a10bb4f0e87331abcf874903c0e5139d38aae/releases/${CACTUS_VERSION}/linux-x86_64/cactus" \
 && echo "${CACTUS_SHA256}  /cactus" | sha256sum -c - \
 && chmod 755 /cactus

FROM golang:1.26-alpine@sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308 AS server
WORKDIR /src
COPY patai-transcribe/ .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w' -o /out/patai-transcribe .

FROM ${BASE}
COPY --from=whisper /out/ /opt/whisper.cpp/
COPY --from=ffmpeg /out/bin/ /usr/local/bin/
COPY --from=cactus /cactus /usr/local/bin/cactus
COPY --from=server /out/patai-transcribe /usr/local/bin/patai-transcribe
RUN ln -s /opt/whisper.cpp/whisper-server /opt/whisper.cpp/whisper-cli /opt/whisper.cpp/whisper-bench /usr/local/bin/
WORKDIR /models
ENTRYPOINT ["/usr/local/bin/patai-transcribe"]
LABEL org.opencontainers.image.source=https://github.com/patrickwasp/patai_node_xavier
