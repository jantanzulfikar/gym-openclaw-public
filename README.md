# Gym Check-in

Monorepo frontend dan backend untuk gym BJJ, Muay Thai, dan Boxing.

## Stack

- Frontend: React + Vite
- Backend: Go REST API
- Database: PostgreSQL
- Password member: bcrypt hash di database
- Admin auth: bearer token sederhana dari backend

## Struktur

- `backend/` - API Go
- `backend/migrations/` - PostgreSQL migrations yang dijalankan otomatis saat backend start
- `frontend/` - UI React
- `docker-compose.yml` - Postgres + backend + frontend + Caddy

## Jalankan dengan Docker

```bash
cp .env.example .env
docker compose up
```

HTTP aktif: http://spaceboxprojets.duckdns.org
HTTPS permanen: https://spaceboxprojets.duckdns.org
Backend health: https://spaceboxprojets.duckdns.org/api/health

Konfigurasi Caddy untuk HTTPS permanen via Let's Encrypt sudah disiapkan di
`Caddyfile` dan `docker-compose.yml`. Jalankan `sudo ./enable-permanent-https.sh`
untuk mengaktifkannya.

Default admin:

- username: `admin`
- password: `change-me`

Ganti `ADMIN_PASSWORD` dan `JWT_SECRET` di `.env` sebelum dipakai beneran.

## Database migrations

Backend otomatis menjalankan file SQL di `backend/migrations/` saat startup dan
mencatat versi yang sudah diterapkan di tabel `schema_migrations`.

Untuk deploy Docker, migration ikut dicopy ke image backend dan dibaca dari
`/migrations`.

## API ringkas

- `POST /api/admin/login`
- `POST /api/admin/members`
- `GET /api/admin/members`
- `POST /api/checkins`
- `GET /api/admin/checkins`

## Google Sheets

Isi `SHEETS_WEBHOOK_URL` dengan Google Apps Script Web App URL jika mau backend sync otomatis setelah insert member/check-in.
