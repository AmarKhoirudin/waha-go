# WAHA-Go — WhatsApp HTTP API (GOWS Engine)

Implementasi sistem **WAHA (WhatsApp HTTP API)** yang lengkap dan kompatibel, dibangun dengan **Go + [`whatsmeow`](https://github.com/tulir/whatsmeow)** dan **Pure-Go SQLite** (`CGO_ENABLED=0`) — tanpa browser Chromium, hemat RAM (~20–40 MB), satu binary tunggal, mendukung **Multi-Session**, **Web Dashboard**, **Swagger UI / OpenAPI 3**, **Webhook Engine (HMAC-SHA512 + Retry)**, dan **Real-Time WebSocket**.

Cocok dijalankan di **Docker**, **VPS Linux**, maupun **Termux (Android)** + PM2 / Cloudflare Tunnel.

---

## Fitur Utama

- **Multi-Session Engine (`GOWS`)**: Kelola banyak nomor WhatsApp sekaligus dalam satu server, masing-masing dengan database SQLite & konfigurasi webhook/proxy terisolasi.
- **Autentikasi QR Code & Phone Pairing Code**:
  - Scan QR (`GET /api/{session}/auth/qr` mendukung PNG binary, Base64 JSON, raw string, dan QR ASCII di terminal).
  - Login dengan **8-digit Pairing Code** (`POST /api/{session}/auth/request-code`) tanpa kamera.
- **REST API Kompatibel WAHA**:
  - **Sessions**: `GET/POST /api/sessions`, `GET/PUT/DELETE /api/sessions/{session}`, `start`, `stop`, `restart`, `logout`, `me`.
  - **Messaging**: `/api/sendText` (`POST` & `GET`), `/api/sendImage`, `/api/sendFile`, `/api/sendVideo` (termasuk video note `asNote`), `/api/sendVoice`, `/api/sendLocation`, `/api/sendContactVcard`, `/api/sendPoll`, `/api/sendLinkCustomPreview`, `/api/forwardMessage`, `/api/sendSeen`, `/api/startTyping`, `/api/stopTyping`, `/api/reaction`, `/api/star`.
  - **Chats**: List chats, riwayat pesan, edit pesan, hapus/revoke pesan, archive/unarchive, pin/unpin, unread, mute/unmute, foto profil chat.
  - **Contacts**: List semua kontak, cek nomor terdaftar WhatsApp (`check-exists`), about/bio, foto profil, block/unblock.
  - **Groups**: List grup, buat grup, info grup, invite link & revoke, join via link, leave, ubah subject/deskripsi/foto, tambah/hapus/promote/demote anggota, setting `info-admin-only` & `messages-admin-only`.
  - **Profile, Presence, Status (Stories), Channels (Newsletters), Calls**: Ubah nama/about, set online/offline/typing, kirim Status teks/gambar/video, kelola Channel, tolak panggilan masuk.
  - **Media Auto-Download**: Media pesan masuk otomatis diunduh dan disajikan via `/api/files/{session}/{filename}`.
- **Web Dashboard Terintegrasi (`/dashboard`)**:
  - Kelola multi-session real-time, modal Scan QR otomatis & Pairing Code, editor konfigurasi Webhook & Metadata, **Message & API Tester** (+ generator cURL), **Real-Time Event Monitor**, **Webhook Delivery Logs**, dan **Chats & Groups Explorer**.
- **Swagger UI Interaktif (`/`)**: Dokumentasi OpenAPI 3.0.3 (`/openapi.json`) dengan tombol Authorize `X-Api-Key`.
- **Webhook Engine & WebSocket (`/ws`)**:
  - Format envelope JSON identik WAHA (`id`, `timestamp`, `event`, `session`, `metadata`, `me`, `payload`, `engine`, `environment`).
  - Signature **HMAC-SHA512** (`X-Webhook-Hmac`, `X-Webhook-Hmac-Algorithm: sha512`, `X-Webhook-Request-Id`, `X-Webhook-Timestamp`), custom headers, dan auto-retry (`exponential`, `linear`, `constant`).
  - WebSocket live stream: `ws://localhost:3000/ws?session=*&events=message&events=session.status`.
- **Keamanan**:
  - API Key (`WHATSAPP_API_KEY`) mendukung teks biasa atau `sha512:<hex>` via header `X-Api-Key`.
  - Basic Auth untuk Dashboard (`WAHA_DASHBOARD_USERNAME` / `WAHA_DASHBOARD_PASSWORD`) dan Swagger.

---

## Cara Menjalankan

### 1. Docker / Docker Compose (Rekomendasi VPS)

```bash
cp .env.example .env
# Edit .env (disarankan isi WHATSAPP_API_KEY & WAHA_DASHBOARD_PASSWORD)
docker compose up -d --build
```

Akses:
- **Dashboard**: `http://localhost:3000/dashboard` (default login: `waha` / `waha`)
- **Swagger UI**: `http://localhost:3000/`
- **Health Check**: `http://localhost:3000/health`

### 2. Build Binary Langsung (Linux / macOS / Termux)

Karena memakai pure-Go SQLite (`modernc.org/sqlite`), binary dapat dikompilasi **tanpa CGO (`CGO_ENABLED=0`)**:

```bash
cp .env.example .env
CGO_ENABLED=0 go build -ldflags="-s -w" -o waha ./cmd/waha
./waha
```

### 3. Background dengan PM2 (VPS / Termux)

```bash
CGO_ENABLED=0 go build -ldflags="-s -w" -o waha ./cmd/waha
pm2 start ecosystem.config.js
pm2 logs waha-go
```

---

## Contoh Pemakaian API

### 1. Buat & Jalankan Session Baru dengan Webhook

```bash
curl -X POST "http://localhost:3000/api/sessions" \
  -H "Content-Type: application/json" \
  -H "X-Api-Key: YOUR_API_KEY" \
  -d '{
    "name": "default",
    "start": true,
    "config": {
      "metadata": { "tenant": "toko-a" },
      "webhooks": [
        {
          "url": "https://webhook.site/your-id",
          "events": ["message", "session.status", "message.ack"],
          "hmac": { "key": "rahasia-hmac" },
          "retries": { "attempts": 3, "delaySeconds": 2, "policy": "exponential" }
        }
      ]
    }
  }'
```

### 2. Ambil QR Code atau Request Pairing Code

```bash
# Simpan QR code sebagai gambar PNG
curl "http://localhost:3000/api/default/auth/qr" -H "X-Api-Key: YOUR_API_KEY" -o qr.png

# Atau login tanpa kamera menggunakan Pairing Code 8 digit
curl -X POST "http://localhost:3000/api/default/auth/request-code" \
  -H "Content-Type: application/json" \
  -H "X-Api-Key: YOUR_API_KEY" \
  -d '{"phoneNumber": "6281234567890"}'
```

### 3. Kirim Pesan Teks, Gambar, Dokumen, dan Poll

```bash
# Kirim teks
curl -X POST "http://localhost:3000/api/sendText" \
  -H "Content-Type: application/json" \
  -H "X-Api-Key: YOUR_API_KEY" \
  -d '{
    "session": "default",
    "chatId": "6281234567890@c.us",
    "text": "Halo dari WAHA-Go!"
  }'

# Kirim gambar dari URL
curl -X POST "http://localhost:3000/api/sendImage" \
  -H "Content-Type: application/json" \
  -H "X-Api-Key: YOUR_API_KEY" \
  -d '{
    "session": "default",
    "chatId": "6281234567890@c.us",
    "caption": "Promo hari ini",
    "file": { "url": "https://picsum.photos/600/400.jpg", "filename": "promo.jpg" }
  }'

# Kirim Poll
curl -X POST "http://localhost:3000/api/sendPoll" \
  -H "Content-Type: application/json" \
  -H "X-Api-Key: YOUR_API_KEY" \
  -d '{
    "session": "default",
    "chatId": "6281234567890@c.us",
    "poll": { "name": "Pilih jadwal meeting:", "options": ["Pagi", "Siang", "Malam"], "multipleAnswers": false }
  }'
```

---

## Struktur Project

```text
waha-go/
├── cmd/waha/main.go             # Entrypoint, .env loader, graceful shutdown
├── internal/
│   ├── config/config.go         # Konfigurasi environment variabel WAHA
│   ├── models/models.go         # DTO REST API & struktur payload Webhook WAHA
│   ├── store/store.go           # SQLite store (sessions, chats, messages, webhook_logs)
│   ├── webhook/dispatcher.go    # Webhook engine (HMAC-SHA512, custom headers, retries)
│   ├── ws/hub.go                # Real-time WebSocket event hub (/ws)
│   ├── engine/                  # Multi-session whatsmeow engine (GOWS)
│   │   ├── manager.go
│   │   ├── session.go
│   │   ├── messaging.go
│   │   ├── entities.go
│   │   └── jid.go
│   ├── api/                     # HTTP server, auth middleware, route dispatcher, Swagger
│   └── web/                     # Embedded WAHA Dashboard UI (//go:embed)
├── Dockerfile
├── docker-compose.yml
├── ecosystem.config.js
└── .env.example
```

---

## Menjalankan Unit Test

```bash
go test -v ./...
```
