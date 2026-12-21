# syntax=docker/dockerfile:1

FROM golang:1.24-bookworm AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -o server ./cmd/server


FROM debian:bookworm-slim

# ffmpeg: images, video, audio. libreoffice-writer + poppler-utils: documents.
# libarchive-tools (bsdtar): archives. fonts: metric-compatible with MS Office.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates ffmpeg libreoffice-writer poppler-utils libarchive-tools \
        fonts-liberation2 fonts-crosextra-carlito fonts-crosextra-caladea fonts-dejavu-core \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --create-home --uid 1000 app

WORKDIR /app

COPY --from=builder /app/server /app/server

USER app

ENV PORT=8000 GIN_MODE=release
EXPOSE 8000

CMD ["/app/server"]
