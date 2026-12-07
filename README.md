# kvstore — a simple persistent key-value store

A small Redis-style key-value database written in Go for the *Build a Database*
project. It reads commands on STDIN, prints replies on STDOUT, and stores every
write in an append-only log (`data.db`) that is replayed on startup.

## Build and run

Requires Go 1.22 or newer.

**Windows (PowerShell):**

```powershell
go build -o kvstore.exe .
.\kvstore.exe
```

**macOS / Linux:**

```bash
go build -o kvstore .
./kvstore
```

When run in a terminal it shows a `> ` prompt. When input is piped in (as the
grader does) it prints only the replies.

```text
> SET name alice
OK
> GET name
alice
> EXIT
```

### Running Gradebot

Download the Gradebot release for your system and put it in the project folder
(the commands below assume it was renamed to `gradebot.exe` / `gradebot`).

**Windows (PowerShell):**

```powershell
go build -o kvstore.exe .
.\gradebot.exe project-1 --dir . --run .\kvstore.exe
```

On Windows the `.\` before `kvstore.exe` is required: Go programs such as
Gradebot will not start a program from the current folder by bare name.

**macOS / Linux:**

```bash
go build -o kvstore .
./gradebot project-1 --dir . --run ./kvstore
```

## Commands

| Command | Reply |
| --- | --- |
| `SET key value` | `OK` |
| `GET key` | the value, or an empty line if missing |
| `DEL key [key ...]` | number of keys removed |
| `EXISTS key [key ...]` | number of keys that exist (`1`/`0` for one key) |
| `MSET k1 v1 [k2 v2 ...]` | `OK` (all pairs written atomically) |
| `MGET k1 [k2 ...]` | one line per key; empty line for missing keys |
| `EXPIRE key seconds` | `1` if the TTL was set, `0` if the key is missing |
| `TTL key` | seconds left, `-1` if no expiry, `-2` if missing/expired |
| `RANGE start end` | keys with `start <= key <= end` in lexicographic order, then `END`. `""` is an open bound |
| `BEGIN` / `COMMIT` / `ABORT` | `OK` |
| `HSET hash field value [field value ...]` | number of new fields |
| `HGET hash field` | the value, or an empty line |
| `HGETALL hash` | field and value on alternating lines |
| `LPUSH key value [...]` / `RPUSH key value [...]` | new list length |
| `LPOP key` / `RPOP key` | the removed element, or an empty line |
| `LRANGE key start stop` | elements, one per line (negative indexes count from the end) |
| `INCR key` / `DECR key` | the new value |
| `FLUSHDB` | `OK` |
| `EXIT` | quits (end of input also quits) |

Commands are case-insensitive. Wrap a value in double quotes to include spaces
(`SET greeting "hello world"`). Errors are printed as a line starting with
`ERR` or `WRONGTYPE`.

## Design

```
main.go                 entry point: opens data.db and starts the CLI
internal/cli            parses commands, turns them into log records, prints replies
internal/db             in-memory store + append-only log + transactions
internal/store          the in-memory data model (strings, hashes, lists, TTLs)
internal/index          hand-written sorted index (no built-in map types)
internal/wal            the append-only log file (data.db)
internal/protocol       tokenizer shared by user input and log records
```

**Index.** `internal/index` is an ordered index built from two parallel slices
kept sorted by key, searched with binary search. No built-in map/dictionary type
is used anywhere. Setting an existing key replaces its value, so the last write
wins. Keeping keys sorted makes `RANGE` a simple ordered scan.

**Persistence.** Each write command becomes one or more log records (for example
`"SET" "name" "alice"`), which are applied to the in-memory store and appended
to `data.db` followed by `fsync` before the reply is printed. Startup replays the
log through the same `Apply` function, so the rebuilt state matches what the
program had before it stopped, even if it was killed without `EXIT`. A torn last
line left by a crash is ignored.

**Expiration.** `EXPIRE` logs an absolute deadline (`EXPIREAT key unix-ms`), so
TTLs survive restarts. Expired keys are removed lazily when they are next read.

**Transactions.** `BEGIN` takes a snapshot of the in-memory store. Writes inside
the transaction are applied in memory (so the transaction reads its own writes)
and buffered. `COMMIT` appends all buffered records to the log in one write;
`ABORT` restores the snapshot and nothing reaches the disk.

## Development

These commands work in PowerShell and in Unix shells:

```powershell
go test ./...     # unit tests + end-to-end test of the binary
go vet ./...      # static checks
gofmt -l .        # lists files that need formatting (no output = all good)
```

On macOS/Linux the `Makefile` also provides `make test`, `make lint` and
`make fmt` (`make` is not installed on Windows by default).

GitHub Actions (`.github/workflows/ci.yml`) checks formatting, runs `go vet` and
`golangci-lint`, and runs the test suite on Linux, Windows and macOS on every push and pull request.
