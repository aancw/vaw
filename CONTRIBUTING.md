# Contributing

Use Go 1.24 or newer. Before submitting code changes, run:

```sh
go test ./...
go vet ./...
go build ./cmd/vaw
```

For publication or filesystem changes, add regression tests with unique private sentinel strings and scan generated output for them. Keep fixture sources unchanged during builds.

Keep changes within the current roadmap work. Avoid unused packages and dependencies. Document behavior changes and unsupported syntax. Core content and navigation must work without JavaScript. Check root and subpath URLs, desktop and mobile layouts, and failed builds that must preserve existing output.

Do not commit binaries or generated demo output to this repository. The [vaw-wiki repository](https://github.com/aancw/vaw-wiki) holds the sample content and its generated site. Release work must use real pinned artifacts and checksums; never add placeholder integrity values.
