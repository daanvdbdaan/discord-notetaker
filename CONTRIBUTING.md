# Contributing

Bug reports, language reports and pull requests are welcome. For a large change, open an issue first so we can agree on the direction.

## Build and test

You need Go 1.26 and a C compiler.

```bash
go test ./...
go build ./cmd/discord-notetaker
```

To build the Windows package and the skill, use Linux or WSL with `cmake`, `zip`, `python3` and `mingw-w64`:

```bash
scripts/package-windows.sh   # writes to dist/
```

On Mac and Linux the bot should run from source if `whisper` (whisper.cpp's `whisper-cli` under that name) and `ffmpeg` are on your PATH. Nobody has tested this yet. Copy `.env.example` to `.env` next to the program.

Set `TRANSCRIBER_TYPE=mock` to try the connection without Whisper.

## Where things are

| Folder | Contents |
|---|---|
| `cmd/discord-notetaker` | Start-up and settings |
| `internal/shared` | One background bot for all copies of the program |
| `internal/bot` | Discord connection, following, messages |
| `internal/audio`, `internal/pipeline` | From voice packets to pieces of speech |
| `pkg/transcriber` | Whisper |
| `internal/session` | Transcripts, in memory and on disk |
| `internal/mcp` | The tools that Claude calls |
| `skill` | Instructions for Claude |
| `windows` | Installer |
| `third_party` | A dependency with one fix |

## Pull requests

- Run `gofmt -s -w cmd internal pkg`, `go vet ./...` and `go test -race ./...`.
- Add a test for behaviour you change.
- Test voice changes in a real call and say so. The automated tests install the package on Windows and let Whisper hear a spoken sentence, but do not connect to Discord.
- Never commit a token, a `.env` file or a real transcript.

## Release

Update `CHANGELOG.md`, then publish a release on GitHub with a new tag such as `v0.1.0`, or push that tag. GitHub Actions tests and builds the package, installs it on Windows and adds the files to the release only if everything passes.
