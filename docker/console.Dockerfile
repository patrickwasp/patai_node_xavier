# The console (docs/console.md): the pages built with Node (console/web, SvelteKit to static files, each with a
# Brotli and a gzip copy) and embedded in static Go binaries for the node. There's no Node or Go on a node.
# `docker run` prints the install tree as a tar, for scripts/build-product, as docker/rauc.Dockerfile does. Images
# are pinned; go.sum and pnpm-lock.yaml pin the rest.
FROM node:26-alpine@sha256:86e5f875d14818ce8131f24a3e8936c20694140045b8f03b645e60534852424e AS web
RUN npm install -g pnpm@12.28.0
COPY console/web/ /web/
WORKDIR /web
RUN pnpm install --frozen-lockfile && pnpm test && pnpm check && pnpm build

FROM golang:1.26-alpine@sha256:a2012b4a1d1f9f7e9f44e0d39b805a901e856b1dd80b4e6ee4338db547050308
# The node's: arm64 or amd64.
ARG TARGET_ARCH=arm64
COPY console/ /src/
# The recipes, apps and kinds of node, for the tests that they match the console.
COPY workloads/ /workloads/
COPY apps/ /apps/
COPY targets/ /targets/
COPY --from=web /web/build/ /src/internal/web/dist/
WORKDIR /src
ENV CGO_ENABLED=0
RUN go test ./... \
 && GOOS=linux GOARCH=$TARGET_ARCH go build -trimpath -ldflags='-s -w' -o /out/usr/local/sbin/ ./cmd/... \
 && install -D -m 644 STATE_FORMAT /out/usr/share/patai/state-format \
 && go run ./cmd/patai-formats declared /workloads > /out/usr/share/patai/data-formats.json
CMD ["tar", "-C", "/out", "-cf", "-", "."]
