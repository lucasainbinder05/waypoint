# Request lifecycle

1. Go serves concurrent HTTP requests on 127.0.0.1:8100. Each chat request gets a unique X-Request-ID.
2. The handler accepts a model alias and 1–32 messages. It rejects custom URLs, unsupported roles and streaming.
3. A fixed map selects alpha or beta. An adapter translates public messages to provider turns and makes one HTTP call with the caller's context and a timeout.
4. The Python service returns a simulated reply or a controlled failure. The gateway validates the response, maps errors and returns a common schema. Logs include provider, status, request ID and elapsed time, excluding prompt text.

The local defaults are MOCK_URL=http://127.0.0.1:9000, PROVIDER_TIMEOUT=2s and LISTEN_ADDR=127.0.0.1:8100. Docker Compose sets the internal hostnames and publishes only the loopback gateway.
