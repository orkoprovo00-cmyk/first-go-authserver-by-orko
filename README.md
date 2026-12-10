# projectsbyorko.dpdns.org — Bare-Metal Pocket Data Center

A self-hosted, zero-cloud-bill web application and custom authentication backend running natively on an Android smartphone via Termux, exposed securely to the public internet through a Cloudflare Tunnel.

## Architecture Overview

```
[ Public Internet ]
        │
        ▼ (HTTPS / TLS Termination & WAF)
[ Cloudflare Edge ]
        │
        ▼ (Outbound Encrypted Tunnel via Jio 5G)
[ Termux / Android ARM64 Host ]
   ├── cloudflared (Reverse Tunnel Client)
   └── Go HTTP Server (:8080)
         ├── ReadDB Pool  (Concurrent WAL Readers)
         └── WriteDB Pool (Serialized Single Writer)
               └── SQLite 3 (WAL Mode — users.db)

```

## Hardware & Host Environment

Instead of paying for virtualized cloud instances with strict RAM caps and burstable CPU throttling, this server runs directly on local mobile silicon:

* **Compute:** 8-Core ARM64 SoC

* **Memory:** 12 GB LPDDR4X RAM (keeps Linux page cache and SQLite indexes in memory)

* **Storage:** 256 GB UFS 2.2 Flash (no moving parts; sequential append-friendly)

* **Network:** Jio 5G + `cloudflared` outbound tunnel (bypasses carrier CGNAT without port forwarding)

* **Power & Uptime:** Wall-powered overnight with `termux-wake-lock` active to prevent kernel deep sleep

## Tech Stack & Backend Design

* **Language:** Go (`net/http`, `database/sql`)

* **Database:** SQLite 3 configured with `journal_mode=WAL`

  * **Connection Splitting:** Dedicated `ReadDB` and `WriteDB` (`SetMaxOpenConns(1)`) pools prevent `SQLITE_BUSY` write contention while serving concurrent read goroutines.

  * **Graceful Shutdown:** Deferred `ReadDB.Close()` and `WriteDB.Close()` ensure clean WAL checkpoints on exit.

* **Authentication & Security:**

  * Password hashing via `bcrypt`

  * SMS OTP verification workflow

  * Public `/robots.txt` routing and custom `/about` & `/signin` endpoints

* **Tunneling & Edge:** Cloudflare Tunnel (`cloudflared`) routing `projectsbyorko.dpdns.org` directly to `localhost:8080`

## Quick Start (Termux)

### 1. Acquire Wake Lock & Start Tunnel

```
termux-wake-lock
cloudflared tunnel run <tunnel-name> &

```

### 2. Run the Go Backend

```
go run main.go

```

*(Or compile a static binary for lower memory overhead: `go build -o pocket-server main.go && ./pocket-server`)*

### 3. Manual WAL Checkpoint (Optional Backup Prep)

Before copying `users.db` for standalone backups, merge `-wal` frames into the main database file:

```
PRAGMA wal_checkpoint(TRUNCATE);

```

## Operational Notes

* **Thermal Management:** Keep the host device on a hard, flat surface during extended charging and wake-lock sessions for passive heat dissipation.

* **Database Hygiene:** Never commit or share raw `users.db`, `users.db-wal`, or `users.db-shm` files, as WAL frames retain historical page snapshots until truncated.

* **Release Wake Lock When Idle:** Run `termux-wake-unlock` when 24/7 uptime is not needed to restore normal Android deep-sleep battery savings.

*Built and maintained in Balurghat, West Bengal — zero AWS bills, 100% sovereign pocket hardware.*
