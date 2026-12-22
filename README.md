# GoMorph

**Swap any file for another one.** GoMorph converts documents, images, video, audio and archives. Drop a file in, pick a format, download the copy. No sign-up needed.

**Live:** [go-morph.vercel.app](https://go-morph.vercel.app)

![GoMorph home page](docs/screenshots/landing.jpg)

> **Renovated.** GoMorph started out as a dark, glossy app with 3D shapes that you had to sign up for before converting anything. It has since been rebuilt as a photocopied zine that converts straight from the home page. [See how it used to look ↓](#before-the-makeover)

## The look

GoMorph is styled like a xerox zine: grey photocopy paper, black ink and a single red-orange. Headings are pasted together from cut-out letters, sheets are taped onto the page, and finished files get a rubber stamp.

| The converter | Signing up |
|---|---|
| ![Converter with a PDF ready to become a DOCX](docs/screenshots/converter.png) | ![Sign-up dialog](docs/screenshots/signup.png) |

| What it converts | On a phone |
|---|---|
| ![Supported formats](docs/screenshots/formats.png) | ![Home page on a phone](docs/screenshots/mobile.jpg) |

The styling stays out of the way of the parts you use: buttons, form fields and messages are plain and high-contrast. It works with a keyboard and screen readers, and it respects reduced motion.

## Features

- **Convert without an account.** A guest session starts on your first conversion. Guests can convert 10 files a day.
- **Accounts are optional.** Sign up for more conversions and a lasting history. Files you converted as a guest move into your new account.
- **History** with file names, downloads and stats, filtered by status. Deleting asks for confirmation.
- **Asynchronous conversion** through a Redis job queue and background workers.
- **Private, short-lived files** on S3-compatible storage, downloaded through presigned URLs and deleted after 24 hours.
- **Limits that keep it running free:** 30 MB a file, videos up to 60 seconds, and rate limits on new guest sessions.
- **26 formats** across 5 categories:
  - **Image:** png, jpg, webp, gif, svg (input only), pdf (output only)
  - **Video:** mp4, avi, mov, mkv, webm
  - **Audio:** mp3, wav, flac, aac, ogg
  - **Document:** pdf, docx, txt, rtf, odt
  - **Archive:** zip, 7z, tar, tar.gz, rar and gz (input only)

## Tech stack

- **Backend:** Go, Gin, GORM, PostgreSQL, Redis, S3-compatible storage
- **Conversion tools:** FFmpeg, LibreOffice, pdf2docx, Poppler, libarchive
- **Frontend:** React, TypeScript, Vite, Tailwind CSS. No component or animation library: the dialog, drag-and-drop and animations use the browser's own features.
- **Fonts:** Rubik Mono One, Instrument Serif, Courier Prime (self-hosted through Fontsource)

The frontend ships about 64 KB of JavaScript and 6 KB of CSS, gzipped.

## Before the makeover

The first GoMorph was a dark purple app with orange and teal accents and floating 3D shapes made with three.js. It used a full shadcn/ui component kit, plus framer-motion and gsap for animation. You had to create an account before you could convert a file.

| | Then | Now |
|---|---|---|
| Look | Dark purple, gradients, 3D shapes | Photocopied zine on grey paper |
| Converting | Sign up first | Straight from the home page |
| Frontend packages | 55 | 8 |
| Conversion history | Formats only | File names, downloads, delete confirmation |
| Phone | Long page, cut-off history table | Converter near the top, history as cards |

<details>
<summary><b>Screenshots of the old GoMorph</b></summary>

**Landing page**

![Old landing page](docs/screenshots/before/landing-page.png)

![Old landing page, scrolled](docs/screenshots/before/landing-page-scroll.png)

**Sign-up**

![Old sign-up window](docs/screenshots/before/signup-window.png)

**Conversion workspace**

![Old conversion workspace](docs/screenshots/before/conversion-workspace.png)

**Conversion history**

![Old conversion history](docs/screenshots/before/conversion-history.png)

</details>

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
│   │   │   └── zine/        # Cut-out headings, taped sheets, stamps
│   │   ├── contexts/        # Session (guest or account)
│   │   ├── lib/             # API client, formats and helpers
│   │   └── pages/           # Home, history and 404
│   └── package.json
├── docs/screenshots/        # Current screenshots, and the old ones in before/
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

MIT
