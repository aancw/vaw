---
title: Working with Go
publish: true
tags: [go, development]
---

Keep builds repeatable and errors visible. A small command sequence is often enough.

## Validate the change

```bash
go test ./...
go vet ./...
go build -trimpath -o bin/vaw ./cmd/vaw
```

## Handle errors at the boundary

```go
func run() error {
    data, err := os.ReadFile("vaw.yaml")
    if err != nil {
        return fmt.Errorf("read configuration: %w", err)
    }
    return validate(data)
}
```

## Follow the evidence

When a build works locally but fails in CI, compare the inputs and environment before changing the code. The same principle applies to [[Network Diagnostics|network diagnostics]].
