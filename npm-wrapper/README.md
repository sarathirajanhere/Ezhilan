# Ezhilan npm wrapper

This directory contains the npm package `@sarathirajanhere/ezhilan` that wraps the
Go-based Ezhilan agent harness for global installation via `npm install -g`.

## Architecture

```
User runs:  npm install -g @sarathirajanhere/ezhilan
                     │
                     ▼
      npm postinstall runs download-client.js
                     │
                     ▼
      Downloads prebuilt Go binary from GitHub Releases
                     │
                     ▼
      Places binary in node_modules/.bin/ezhilan
                     │
                     ▼
      User runs:  ezhilan setup && ezhilan run
```

## Why npm wrapper?

- `npm install -g` is the familiar global install pattern users expect
- The Go source code stays in this repo (can be public or private)
- Only the **compiled binary** is distributed via npm postinstall
- The binary can be stripped (`-ldflags="-s -w"`) to slow reverse engineering

## Release process

1. Tag a release in this repo: `git tag v1.0.0 && git push origin v1.0.0`
2. Build stripped binaries for all platforms:
   ```bash
   GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -o ezhilan-linux-amd64 ./cmd/ezhilan
   GOOS=darwin  GOARCH=amd64 go build -ldflags="-s -w" -o ezhilan-darwin-amd64 ./cmd/ezhilan
   GOOS=darwin  GOARCH=arm64 go build -ldflags="-s -w" -o ezhilan-darwin-arm64 ./cmd/ezhilan
   GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o ezhilan-windows-amd64.exe ./cmd/ezhilan
   ```
3. Create a GitHub Release and upload all binaries as assets
4. Update `VERSION` in `npm-wrapper/scripts/download-client.js`
5. Publish the npm wrapper (from `npm-wrapper/` directory):
   ```bash
   cd npm-wrapper
   npm publish --access public
   ```
6. Users install: `npm install -g @sarathirajanhere/ezhilan`

## Security note

Distributing a compiled binary means it **can** be reverse-engineered. The npm
wrapper does not prevent this — it only delivers the install experience. To truly
protect the agent logic, move the core loop to a server-side API and ship only a
thin client.
