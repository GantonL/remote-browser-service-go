# remote-browser-service-go
Generate PDFs in a remote headless Chromium (Go + chromedp). Drop-in rewrite of the Deno `remote-browser-service`.

## Run
```bash
go run ./cmd/server        # needs Chrome/Chromium installed
go test -race ./...
docker build -t rbs-go . && docker run -p 3001:3001 rbs-go
```

## API
| Method | Path | Description |
|---|---|---|
| GET | `/health` | 200 |
| GET | `/load` | `{percentage, status, message, queue}` |
| POST | `/load/prepare` | Warm up browser if idle |
| POST | `/load/reset` | Kill browser |
| POST | `/pdf` | 202, renders in background, posts multipart result to `webhook.url` |

`POST /pdf` body: `{ url, containerClass?, options?: PuppeteerPDFOptions, webhook?: { url, customPayload? } }`.
Webhook gets `file` (document.pdf) + `customPayload` fields + `success` (and `errorCode`, `errorMessage` on failure).

## Env
| Var | Default |
|---|---|
| `PORT` | 3000 |
| `BROWSER_IDLE_DEBOUNCE_TIME` (ms) | 60000 |
| `MAX_PAGES` | 10 |
| `CHROME_PATH` / `PUPPETEER_EXECUTABLE_PATH` | auto |
| `WEBHOOK_ORIGIN` | `Origin` header for webhooks. Else `http://$RAILWAY_PRIVATE_DOMAIN:$PORT` if set, else the webhook URL's origin |
| `PDF_JOB_TIMEOUT` (ms) | 120000 |
| `WEBHOOK_TIMEOUT` (ms) | 30000 |
| `WEBHOOK_RETRIES` | 3 |
