# im-alter

A command-line tool for switching input sources by ID or alias.

> [!IMPORTANT]
> Currently supports macOS only.

## Installation

Download a pre-built binary from the [releases page](https://github.com/rin2yh/im-alter/releases).

Or install it with [mise](https://mise.jdx.dev/):

```sh
mise use -g github:rin2yh/im-alter
```

## Usage

```text
im-alter {ALIAS|INPUT_SOURCE_ID}
```

### macOS

Enable the input source in macOS before selecting it.

Use an alias:

```sh
im-alter abc
```

| Alias | Input source |
| --- | --- |
| `abc` | ABC |
| `hiragana` | Japanese Romaji |
| `us` | U.S. |

Or pass the full input source ID:

```sh
im-alter com.apple.keylayout.ABC
```

## License

[MIT](./LICENSE).
