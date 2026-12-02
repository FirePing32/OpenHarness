// Marks apps/ as its own (empty) Go module so `go test ./...` and `go vet ./...`
// at the repo root skip the JavaScript workspaces and their node_modules.
module openharness/apps

go 1.26
