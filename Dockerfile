# syntax=docker/dockerfile:1
# Build stages run on the builder's own platform; Go cross-compiles.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
RUN npm install -g pnpm@10.28.0
COPY web/package.json web/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/pnpm pnpm install --frozen-lockfile --store-dir /pnpm
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /open-mdm ./cmd/open-mdm

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /open-mdm /open-mdm
ENV MDM_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/open-mdm"]
