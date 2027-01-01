FROM golang:1.27-alpine AS build
WORKDIR /app
COPY go.mod .
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -o /gateway ./cmd/gateway

FROM python:3.12-slim AS mock
WORKDIR /app
COPY pyproject.toml .
COPY src ./src
RUN python -m pip install --no-cache-dir .
USER 10001
CMD ["python", "-m", "uvicorn", "waypoint.main:app", "--host", "0.0.0.0", "--port", "9000"]

FROM scratch AS gateway
COPY --from=build /gateway /gateway
USER 10001
ENTRYPOINT ["/gateway"]
