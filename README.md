## Prerequisites
* Docker Desktop (or Docker Engine + Compose)

## How to Run
1. **Start Infrastructure:**
   ```bash
   docker compose up -d --build

## after 30 seconds
    docker compose --profile tools run k6

# view dashboard
    Open http://localhost:3000
