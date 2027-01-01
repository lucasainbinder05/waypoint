# Waypoint

An in-progress LLM gateway written in Go. A client can switch between two simulated providers by changing the model alias. Both providers run in one FastAPI test server. No API keys or paid calls are needed.

## Try it locally

Run `docker compose up --build`, then open another terminal.

```powershell
$body = '{"model":"mock-a","messages":[{"role":"user","content":"hello"}]}'
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8100/v1/chat/completions -ContentType application/json -Body $body
python scripts/smoke.py
```

Change `mock-a` to `mock-b`. The provider changes from alpha to beta. Both return an ID, model, provider, assistant message and optional token total. This endpoint accepts non-streaming text with a custom response schema. Run `docker compose down` when finished.

| Input | Result |
| --- | --- |
| Unknown model | 404 with no provider call |
| Empty content, unknown fields or streaming | 422 |
| /limit | 429 with a five-second retry delay |
| /invalid | 502 for a malformed reply |
| /slow | 504 at the two-second default deadline |

## Development

Use Go 1.24+ and Python 3.12+. Start the FastAPI simulator in one terminal.

```sh
python -m pip install -e ".[dev]"
python -m pytest -q
python -m uvicorn waypoint.main:app --port 9000
```

In a second terminal start the gateway.

```sh
go vet ./...
go test -race ./...
go run ./cmd/gateway
```

The race detector requires a supported platform and C compiler. Use `go test ./...` for a basic local run. With both services up, run `python scripts/smoke.py` to check all seven cases.

## Scope

The [gateway](cmd/gateway) uses a shared HTTP client, request-scoped deadlines, request IDs and a fixed model allowlist. The [test server](src/waypoint/main.py) simulates failures. See [the architecture](docs/architecture.md) and [design decision](docs/decisions/0001-go.md).

This demo is for loopback development. Authentication, real inference, automatic retries, caching and usage accounting remain future work. The storage profile is unused by the gateway.
