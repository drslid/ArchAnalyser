# ArchAnalyser image: web interface (Node), static binary (Go), runtime without shell or package manager.
#   docker build --build-arg VERSION=1.0.0 -t archanalyser:1.0.0 .

FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/archanalyser ./cmd/archanalyser \
 && mkdir -p /out/data

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/archanalyser /usr/local/bin/archanalyser
COPY --from=build --chown=65532:65532 /out/data /data
ENV ARCHANALYSER_ADDR=:8080 \
    ARCHANALYSER_DATA=/data
VOLUME ["/data"]
EXPOSE 8080
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD ["/usr/local/bin/archanalyser", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/archanalyser"]
CMD ["serve"]
