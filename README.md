# rigol-scope-mcp

rigol-scope-mcp lets MCP clients such as Claude and Codex control a Rigol oscilloscope over a LAN.

You can use natural language to change settings, take measurements, download waveforms, and capture screenshots. rigol-scope-mcp detects the oscilloscope family and uses the correct SCPI commands for it.

![Oscilloscope showing an FFT](docs/example.png)

*CH1 and its FFT shown in split-screen mode with `set_math`.*

## Features

- Set channels, timebase, edge trigger, and acquisition mode
- Run, stop, use single acquisition, or autoscale
- Measure voltage, frequency, period, rise time, phase, and more
- Read measurement statistics such as minimum, maximum, average, and standard deviation
- Download waveform data and read cursor values
- Capture screenshots
- Configure math operations, FFT, and filters

## Supported oscilloscopes

| Family | Tested model | Notes |
|---|---|---|
| DS1000Z / MSO1000Z | DS1054Z | 8-bit models |
| DHO / MHO | MHO900 Series | DHO and MHO use the same SCPI command set |

Other DHO800/900/1000/4000 and MHO900/MHO98/MHO984 models should also work, but they have not all been tested.

Only LAN connections are supported. USB and USBTMC are not supported.

## Quick start

### 1. Connect the oscilloscope to your network

On the oscilloscope, open **Utility > IO Setting > LAN** and find its IP address. The SCPI server normally listens on port `5555`.

This example uses `192.168.1.123`:

```bash
echo "*IDN?" | nc -q1 192.168.1.123 5555
```

If the connection works, the oscilloscope returns its model information:

```text
RIGOL TECHNOLOGIES,DS1054Z,DS1ZA123456789,00.04.04.SP4
```

### 2. Install rigol-scope-mcp

Download the archive for your operating system and CPU architecture from the
[latest GitHub release](https://github.com/atotto/rigol-scope-mcp/releases/latest).
Release archives are named `rigol-scope-mcp_<version>_<os>_<arch>`. Linux and
macOS releases use `.tar.gz`; Windows releases use `.zip` and contain
`rigol-scope-mcp.exe`.

Each release includes `checksums.txt` so you can verify the downloaded archive's
SHA-256 checksum before extracting it. Extract the archive and move the binary to
a directory on your `PATH`, or use its full path in your MCP client configuration.

Debian and Ubuntu users can instead download the `amd64` or `arm64` `.deb`
package and install it with:

```bash
sudo apt install ./rigol-scope-mcp_<version>_<arch>.deb
```

The package installs the binary as `/usr/local/bin/rigol-scope-mcp`. Remove it
with `sudo apt remove rigol-scope-mcp`.

Alternatively, install with Go 1.26.4 or newer:

```bash
go install github.com/atotto/rigol-scope-mcp@latest
```

Or build from source:

```bash
git clone https://github.com/atotto/rigol-scope-mcp
cd rigol-scope-mcp
go build -o rigol-scope-mcp .
```

### 3. Add it to your MCP client

Replace `/path/to/rigol-scope-mcp` with the path to the installed binary.

#### Claude Desktop or Claude Code

Add this to `.mcp.json`:

```json
{
  "mcpServers": {
    "rigol": {
      "command": "/path/to/rigol-scope-mcp",
      "env": {
        "RIGOL_IP": "192.168.1.123"
      }
    }
  }
}
```

#### Codex

Add this to `.codex/config.toml`:

```toml
[mcp_servers.rigol]
command = "/path/to/rigol-scope-mcp"
env = { RIGOL_IP = "192.168.1.123" }
```

To start the server by itself:

```bash
RIGOL_IP=192.168.1.123 ./rigol-scope-mcp
```

## MCP tools

| Task | Tools |
|---|---|
| Connection and state | `idn`, `get_scope_state`, `check_error` |
| Acquisition control | `run`, `stop`, `single`, `autoscale` |
| Settings | `set_channel`, `set_timebase`, `set_trigger`, `set_acquire`, `set_math` |
| Measurements | `measure`, `measure_between`, `measure_statistics`, `get_waveform` |
| Cursors | `set_cursors`, `get_cursor_values` |
| Images | `screenshot` |
| Direct SCPI access | `send_raw` (disabled by default) |

Your MCP client receives the full description and arguments for each tool.

## Configuration

| Variable | Default | Description |
|---|---|---|
| `RIGOL_IP` | Required | IP address of the oscilloscope |
| `RIGOL_SCREENSHOT_DIR` | `screenshots/` | Directory for saved screenshots |
| `RIGOL_ENABLE_SEND_RAW` | Not set | Set to any non-empty value to enable `send_raw` |

You can also put these values in a `.env` file in the working directory:

```dotenv
RIGOL_IP=192.168.1.123
```

## Important notes

### Changing settings while FFT is shown

On a DS1000Z, changing channel, timebase, or trigger settings while FFT is shown can make the SCPI connection stop responding. rigol-scope-mcp blocks these changes.

Use this order instead:

1. Call `stop`.
2. Turn off math with `set_math` and `display=false`.
3. Change the channel, timebase, or trigger settings.
4. Turn the math display on again.
5. Call `run`.

On DS1000Z, math display changes are sent without an immediate error or state query because the query following `:MATH:DISPlay ON/OFF` can make port 5555 stop responding. For those calls, `set_math` returns only the requested display value.

### Direct SCPI commands

The `send_raw` tool can send any SCPI command. A wrong command may leave the oscilloscope in a bad state, so this tool is disabled by default. Set `RIGOL_ENABLE_SEND_RAW` to a non-empty value to enable it.

## Current limits

- Waveform downloads use only the on-screen buffer in NORM mode.
- Waveforms contain up to 1,200 points on DS1000Z and 1,000 points on DHO/MHO.
- Only edge trigger settings are supported.
- Protocol decoding, digital channels, pass/fail tests, and reference waveforms are not supported.
- There are no dedicated tools for DHO/MHO Bode plots, AFG, DVM, or histograms.

## Connection behavior

rigol-scope-mcp connects directly to port `5555` over raw TCP. It does not need VISA or another instrument driver.

It reuses one TCP connection and sends SCPI commands one at a time. Read operations are retried after temporary connection errors. Setting changes are not retried because their result may be unknown after a connection error.

## Development

Tests do not need a connected oscilloscope:

```bash
go test ./...
```

Build the binary:

```bash
go build .
```

## License

[MIT License](LICENSE)
