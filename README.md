# GoMorph

GoMorph is a free web app that converts documents, images, video, audio and archives between 26 formats. No account is needed.

**Live:** [go-morph.vercel.app](https://go-morph.vercel.app)

**Demo:** see it in action in 47 seconds.

[![Watch the 47-second GoMorph demo on YouTube](docs/screenshots/demo-video.jpg)](https://youtu.be/qVWs0IuOmYQ)

## Features

- **No account needed.** A guest session starts with the first conversion and allows 10 files a day.
- **Optional accounts** with higher limits and a lasting history. Files converted as a guest move into the new account.
- **Conversion history** with file names, status filters, statistics, downloads and deletion.
- **Asynchronous processing** through a Redis job queue and background workers.
- **Private, short-lived files** on S3-compatible storage, downloaded through presigned URLs and deleted after 24 hours.
- **Usage limits:** 30 MB per file, 60 seconds per video, and rate limits on new guest sessions.

## Supported formats

| Category | Input and output | Input only | Output only |
|----------|------------------|------------|-------------|
| Document | pdf, docx, txt, rtf, odt | | |
| Image | png, jpg, webp, gif | svg | pdf |
| Video | mp4, avi, mov, mkv, webm | | |
| Audio | mp3, wav, flac, aac, ogg | | |
| Archive | zip, 7z, tar, tar.gz | rar, gz | |

## Tech stack

- **Backend:** Go, Gin, GORM, PostgreSQL, Redis, S3-compatible storage
- **Conversion tools:** FFmpeg, LibreOffice, pdf2docx, Poppler, libarchive
- **Frontend:** React, TypeScript, Vite, Tailwind CSS

## Architecture

```mermaid
flowchart TB
    Browser["React app"] -->|upload, job status| API["Go API"]
    Browser -->|"download (presigned URL)"| Files[("S3 storage")]
    API -->|original file| Files
    API -->|job record| DB[("PostgreSQL")]
    API -->|job ID| Queue[("Redis queue")]
    Queue -->|next job| Worker["Background workers"]
    Worker <-->|original in, copy out| Files
    Worker -->|status, history| DB
```

The API and the workers run in one Go process. An upload is stored, recorded as a job and queued, so the request returns without waiting for the conversion. The browser then checks the job's status until the copy is ready.

- **PostgreSQL is the source of truth; Redis only holds job IDs.** If Redis loses its data, the queue is rebuilt from the job records.
- **A crash doesn't lose a job.** A worker renews a lease on its job every 20 seconds. If the server dies, another one takes the job over once the lease is two minutes old. A job gets at most two attempts, so a file that crashes the server isn't retried forever.
- **Deploys don't waste work.** On shutdown, a running job goes back to the queue without using up an attempt.
- **Files stay private.** Downloads go straight from storage through URLs that expire after an hour, and only for the session that owns the job. Stored files are deleted after 24 hours.

## Project structure

```
goMorph/
├── backend/
│   ├── cmd/server/          # Entry point
│   ├── internal/
│   │   ├── config/          # Environment config loader
│   │   ├── database/        # PostgreSQL connection and migrations
│   │   ├── handlers/        # HTTP handlers (auth, guests, upload, download, history)
│   │   ├── middleware/      # JWT auth and rate limits
│   │   ├── models/          # GORM models (User, Job, ConversionHistory)
│   │   ├── routes/          # Gin router setup
│   │   ├── services/        # Business logic (auth, guests, jobs, conversion)
│   │   ├── storage/         # S3 operations
│   │   └── worker/          # Background job processor and cleanup
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── components/
│   │   │   ├── auth/        # Sign-in and sign-up dialog
│   │   │   ├── convert/     # The converter
│   │   │   ├── layout/      # Navigation and footer
│   │   │   └── zine/        # Shared UI components
│   │   ├── contexts/        # Session (guest or account)
│   │   ├── lib/             # API client, formats and helpers
│   │   └── pages/           # Home, history and 404
│   └── package.json
├── docs/screenshots/        # Demo card, and the original design in before/
└── docker-compose.yml       # Backend, PostgreSQL and Redis
```

## Prerequisites

- Node.js 18+
- Docker and Docker Compose
- An AWS S3 bucket, or one on an S3-compatible service such as Backblaze B2

## Setup

### 1. Clone the repository

```bash
git clone https://github.com/AR10129/GoMorph.git
cd GoMorph
```

### 2. Configure environment variables

Create `backend/.env`:

```
JWT_SECRET=<your-secret-key>
AWS_REGION=<your-region>
AWS_ACCESS_KEY_ID=<your-access-key>
AWS_SECRET_ACCESS_KEY=<your-secret-key>
AWS_S3_BUCKET=<your-bucket-name>
# Only for S3-compatible services. For Backblaze B2, use the bucket's endpoint,
# with the region it contains (here AWS_REGION=us-west-004):
# AWS_ENDPOINT_URL_S3=https://s3.us-west-004.backblazeb2.com
MAX_FILE_SIZE_MB=30
WORKER_CONCURRENCY=2
MAX_VIDEO_SECONDS=60 # longest video that can be converted, 0 for no limit
FILE_RETENTION_HOURS=24
ALLOWED_ORIGINS=http://localhost:8080,http://localhost:5173
```

Create `frontend/.env`:

```
VITE_API_BASE_URL=http://localhost:8000/api
```

### 3. Run the backend

```bash
docker compose up -d --build
```

This starts PostgreSQL, Redis and the backend on `http://localhost:8000`. The backend runs in Docker because it needs FFmpeg, LibreOffice, pdf2docx, Poppler and bsdtar.

### 4. Run the frontend

```bash
cd frontend
npm install
npm run dev
```

The app opens at `http://localhost:8080`.

## Running the tests

```bash
cd backend && go test ./...
cd frontend && npm test
```

The guest-account tests need a PostgreSQL database they can write to. They are skipped unless one is given:

```bash
cd backend
TEST_DATABASE_URL="postgresql://user:password@localhost:5432/gomorph_test?sslmode=disable" go test ./internal/services -run Guest
```

The conversion tests are skipped when the conversion tools aren't installed. To run them in the backend image (from Bash):

```bash
cd backend
CGO_ENABLED=0 GOOS=linux go test -c -o conversion.test ./internal/services
docker build -t gomorph-backend .
docker run --rm -w /tmp -v "$PWD/conversion.test:/conversion.test" gomorph-backend /conversion.test
```

## Deployment

- **Frontend:** Vercel, with `frontend` as the root directory and `VITE_API_BASE_URL=https://<backend-host>/api`
- **Backend:** Render, configured by `render.yaml`
- **Database:** Neon (PostgreSQL)
- **Queue:** Render Key Value (Redis-compatible)
- **Files:** Backblaze B2

Run a single backend instance. Two may overlap briefly during a deploy: a server only takes over a running job once the other has stopped renewing it for two minutes.

## API endpoints

"Session" means a bearer token from either an account or a guest.

| Method | Endpoint             | Description                                  | Auth    |
|--------|----------------------|----------------------------------------------|---------|
| POST   | /api/auth/register   | Register a new user                          | No      |
| POST   | /api/auth/login      | Log in; `guest_token` moves a guest's files  | No      |
| POST   | /api/auth/guest      | Start a guest session                        | No      |
| GET    | /api/auth/profile    | Get the current profile                      | Session |
| POST   | /api/upload          | Upload a file for conversion                 | Session |
| GET    | /api/jobs            | List conversion jobs                         | Session |
| GET    | /api/jobs/:id        | Get a job's status                           | Session |
| GET    | /api/download/:id    | Get a presigned download URL                 | Session |
| GET    | /api/history         | Get conversion history, with file names      | Session |
| GET    | /api/history/stats   | Get conversion statistics                    | Session |
| DELETE | /api/history/:id     | Delete a history entry                       | Session |
| GET    | /health              | Health check                                 | No      |

## License

[MIT](LICENSE)
