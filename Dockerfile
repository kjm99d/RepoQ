# Run `cd web && npm run build` first; this Dockerfile assumes web/dist exists.

ARG VERSION=dev

# Stage 1: build
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION
RUN go build -tags embed -ldflags "-s -w -X repoq/api.Version=${VERSION}" -o /out/repoq .

# Stage 2: runtime
FROM gcr.io/distroless/static:nonroot
COPY --from=builder /out/repoq /repoq
EXPOSE 8080
ENTRYPOINT ["/repoq"]
