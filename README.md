# go-otel-microservices

A production-grade Go microservices reference implementation with full OpenTelemetry observability built-in. Demonstrates API Gateway patterns, distributed tracing with Jaeger, gRPC service-to-service communication, PostgreSQL with GORM, Redis caching, and Docker Compose orchestration.

> Inspired by real-world patterns from operating microservices fleets at scale.

---

## Architecture

```
                    ┌─────────────────┐
                    │   API Gateway   │  ← Rate limiting, auth, routing
                    └────────┬────────┘
                             │ HTTP/gRPC
          ┌──────────────────┼──────────────────┐
          │                  │                   │
   ┌──────▼──────┐   ┌───────▼──────┐   ┌───────▼──────┐
   │  Order Svc  │   │ Product Svc  │   │  User Svc    │
   │  (port 8081)│   │  (port 8082) │   │  (port 8083) │
   └──────┬──────┘   └───────┬──────┘   └───────┬──────┘
          │                  │                   │
   ┌──────▼──────────────────▼───────────────────▼──────┐
   │              PostgreSQL  |  Redis                    │
   └───────────────────────────────────────────────────-─┘
          │
   ┌──────▼──────┐
   │  Jaeger UI  │  ← Distributed traces (port 16686)
   └─────────────┘
```

---

## Features

- **API Gateway** — centralized routing, JWT auth, rate limiting, TLS termination
- **Distributed Tracing** — OpenTelemetry SDK + Jaeger exporter across all services
- **gRPC** — typed service-to-service communication with Protobuf contracts
- **Structured logging** — zerolog with trace ID correlation
- **Health checks** — `/health/live` and `/health/ready` on every service
- **Graceful shutdown** — SIGTERM/SIGINT handling with drain timeout
- **Docker Compose** — one-command local stack

---

## Quick start

```bash
git clone https://github.com/tenet07/go-otel-microservices
cd go-otel-microservices
docker compose up --build
```

Services available at:
| Service      | URL                          |
|--------------|------------------------------|
| API Gateway  | http://localhost:8080        |
| Order Svc    | http://localhost:8081        |
| Product Svc  | http://localhost:8082        |
| User Svc     | http://localhost:8083        |
| Jaeger UI    | http://localhost:16686       |
| Prometheus   | http://localhost:9090        |
| Grafana      | http://localhost:3000        |

---

## OpenTelemetry setup

Every service initializes the OTel SDK on startup:

```go
// internal/telemetry/tracer.go
func InitTracer(serviceName string) (func(), error) {
    exporter, err := jaeger.New(jaeger.WithCollectorEndpoint(
        jaeger.WithEndpoint(os.Getenv("JAEGER_ENDPOINT")),
    ))
    if err != nil {
        return nil, err
    }

    tp := trace.NewTracerProvider(
        trace.WithBatcher(exporter),
        trace.WithResource(resource.NewWithAttributes(
            semconv.SchemaURL,
            semconv.ServiceNameKey.String(serviceName),
            semconv.ServiceVersionKey.String(version.Version),
        )),
        trace.WithSampler(trace.AlwaysSample()),
    )

    otel.SetTracerProvider(tp)
    otel.SetTextMapPropagator(propagation.TraceContext{})

    return func() { _ = tp.Shutdown(context.Background()) }, nil
}
```

Middleware automatically propagates trace context on every HTTP and gRPC call:

```go
// Inbound HTTP — extract trace context from headers
router.Use(otelhttp.NewMiddleware(serviceName))

// Outbound gRPC — inject trace context into metadata
conn, _ := grpc.Dial(target, grpc.WithUnaryInterceptor(otelgrpc.UnaryClientInterceptor()))
```

---

## Rate limiting (API Gateway)

Token-bucket rate limiter per client IP, backed by Redis:

```go
// internal/gateway/ratelimit.go
func RateLimitMiddleware(store *redis.Client, rps int) gin.HandlerFunc {
    return func(c *gin.Context) {
        key := fmt.Sprintf("rl:%s", c.ClientIP())
        allowed, err := store.Eval(ctx, luaScript, []string{key}, rps, 1).Bool()
        if err != nil || !allowed {
            c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
            return
        }
        c.Next()
    }
}
```

---

## Project structure

```
go-otel-microservices/
├── internal/
│   ├── gateway/          # API Gateway (routing, auth, rate limiting)
│   ├── orders/           # Order service (HTTP + gRPC server)
│   ├── products/         # Product service
│   ├── users/            # User service
│   └── telemetry/        # OTel SDK bootstrap shared across services
├── proto/                # Protobuf definitions
├── deployments/
│   ├── docker-compose.yml
│   └── otel-collector-config.yaml
└── Makefile
```

---

## Makefile targets

```bash
make build        # build all services
make test         # run unit + integration tests
make proto        # regenerate Protobuf stubs
make lint         # golangci-lint
make docker-up    # docker compose up --build
make docker-down  # docker compose down -v
```

---

## License

Apache 2.0
