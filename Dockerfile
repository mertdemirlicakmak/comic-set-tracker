# syntax=docker/dockerfile:1

# Multi-arch by cross-compilation, not emulation. The two builder stages are
# pinned to $BUILDPLATFORM so they run natively on whatever CI or a laptop is;
# only the tiny final stage is the target architecture. Building the Node and
# Go stages under QEMU instead would turn a 40-second build into minutes for
# byte-identical output.
#
# Nothing in the target-platform stage executes — it is a FROM and a COPY — so
# this needs no QEMU at all. Do not "fix" the build by adding it.

# --- Stage 1: build the SPA -------------------------------------------------
# JavaScript is architecture-independent; this stage's output is the same
# whatever it is built on.
FROM --platform=$BUILDPLATFORM node:22 AS web
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- Stage 2: build the Go binary with the SPA embedded ---------------------
FROM --platform=$BUILDPLATFORM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Overwrite the committed placeholder with the real Vite build so embed.FS
# picks it up.
COPY --from=web /app/dist/ internal/webui/dist/
# Supplied by buildx from the requested --platform. CGO stays off, which is
# what makes cross-compiling a plain GOARCH switch rather than a toolchain
# problem.
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -o /out/server ./cmd/server

# --- Stage 3: minimal runtime -----------------------------------------------
FROM gcr.io/distroless/static-debian12
COPY --from=build /out/server /server
EXPOSE 8080
ENTRYPOINT ["/server"]
