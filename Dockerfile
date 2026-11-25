# syntax=docker/dockerfile:1

# The first two stages run on the build machine's own platform and Go
# cross-compiles, so a multi-platform build needs no emulation.

# Stage 1: front-end packages.
FROM --platform=$BUILDPLATFORM node:22 AS node
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci

# Stage 2: bundle assets, build a static binary.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=node /src/node_modules ./node_modules
RUN go run ./cmd/assets \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/izba ./cmd/izba
# An empty /data owned by the nonroot user (uid 65532), so a fresh volume is writable.
RUN mkdir /out-data

# Stage 3: runtime. distroless/static has CA certificates for the Anthropic and
# Nominatim HTTPS calls.
FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/izba /izba
COPY --from=build --chown=65532:65532 /out-data /data
ENV DATA_DIR=/data LISTEN_ADDR=:8080
VOLUME /data
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/izba"]
CMD ["serve"]
