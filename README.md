# GoMorph

A full-stack file conversion platform built with Go and React. Upload files in one format, convert them to another, and download the result. Supports images, videos, audio, documents, and archives.

## Tech Stack

**Backend:** Go, Gin, GORM, PostgreSQL, Redis, S3-compatible storage  
**Frontend:** React, TypeScript, Vite, Tailwind CSS, shadcn/ui  
**Infrastructure:** Docker Compose, FFmpeg, LibreOffice, Poppler, libarchive

## Features

- User authentication (register, login, JWT-based sessions)
- Drag-and-drop file upload with format validation
- Asynchronous conversion via a Redis job queue and background workers
- File storage on S3 or Backblaze B2 with presigned download URLs, deleted after 24 hours
- Conversion history with stats and filtering
- Supports 26 formats across 5 categories:
  - **Image:** png, jpg, webp, gif, svg (input only), pdf (output only)
  - **Video:** mp4, avi, mov, mkv, webm
  - **Audio:** mp3, wav, flac, aac, ogg
  - **Document:** pdf, docx, txt, rtf, odt
  - **Archive:** zip, 7z, tar, tar.gz, rar and gz (input only)

## Screenshots

**Landing Page**

![Landing Page](docs/screenshots/landing-page.png)

![Landing Page - Scrolled](docs/screenshots/landing-page-scroll.png)

**Signup**

![Signup](docs/screenshots/signup-window.png)

**Conversion Workspace**

![Conversion Workspace](docs/screenshots/conversion-workspace.png)

**Conversion History**

![Conversion History](docs/screenshots/conversion-history.png)



## Project Structure

```
goMorph/
├── backend/
│   ├── cmd/server/          # Entry point
│   ├── internal/
│   │   ├── config/          # Environment config loader
│   │   ├── database/        # PostgreSQL connection and migrations
│   │   ├── handlers/        # HTTP handlers (auth, upload, download, history)
│   │   ├── middleware/       # JWT auth middleware
│   │   ├── models/          # GORM models (User, Job, ConversionHistory)
│   │   ├── routes/          # Gin router setup
│   │   ├── services/        # Business logic (auth, jobs, conversion)
│   │   ├── storage/         # S3 operations
│   │   └── worker/          # Background job processor
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── components/      # UI components (dashboard, auth, layout)
│   │   ├── contexts/        # Auth context provider
│   │   ├── lib/             # API client and utilities
│   │   └── pages/           # Route pages
│   └── package.json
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

This starts PostgreSQL, Redis and the backend on `http://localhost:8000`. The backend runs in Docker because it needs FFmpeg, LibreOffice, Poppler and bsdtar.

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

## API Endpoints

| Method | Endpoint             | Description                  | Auth |
|--------|----------------------|------------------------------|------|
| POST   | /api/auth/register   | Register a new user          | No   |
| POST   | /api/auth/login      | Login and receive JWT        | No   |
| GET    | /api/auth/profile    | Get current user profile     | Yes  |
| POST   | /api/upload          | Upload file for conversion   | Yes  |
| GET    | /api/jobs            | List user's conversion jobs  | Yes  |
| GET    | /api/jobs/:id        | Get specific job status      | Yes  |
| GET    | /api/download/:id    | Get presigned download URL   | Yes  |
| GET    | /api/history         | Get conversion history       | Yes  |
| GET    | /api/history/stats   | Get conversion statistics    | Yes  |
| DELETE | /api/history/:id     | Delete a history entry       | Yes  |
| GET    | /health              | Health check                 | No   |

## License

MIT
