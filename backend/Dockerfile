# syntax=docker/dockerfile:1

FROM golang:1.24-bookworm AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -o server ./cmd/server


FROM debian:bookworm-slim

# ffmpeg: images, video, audio. libreoffice-writer + poppler-utils: documents.
# libarchive-tools (bsdtar): archives. fonts: metric-compatible with MS Office,
# plus Chinese, Japanese, Korean and Indian scripts, which would show as boxes.
# pdf2docx: PDF to Word, which LibreOffice does badly.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates ffmpeg libreoffice-writer poppler-utils libarchive-tools python3-venv \
        fonts-liberation2 fonts-crosextra-carlito fonts-crosextra-caladea fonts-dejavu-core \
        fonts-droid-fallback fonts-nanum fonts-indic \
    && rm -rf /var/lib/apt/lists/* \
    && python3 -m venv /opt/pdf2docx \
    && /opt/pdf2docx/bin/pip install --no-cache-dir pdf2docx==0.5.13 pymupdf==2.3 \
    && ln -s /opt/pdf2docx/bin/pdf2docx /usr/local/bin/pdf2docx \
    && useradd --create-home --uid 1000 app

WORKDIR /app

COPY --from=builder /app/server /app/server

USER app

# The server has a fraction of one CPU, so extra threads only cost memory.
# Without a UTF-8 locale, bsdtar fails on file names like "résumé.txt".
ENV PORT=8000 GIN_MODE=release OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1 LANG=C.UTF-8
EXPOSE 8000

CMD ["/app/server"]
