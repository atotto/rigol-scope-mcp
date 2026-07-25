package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/rigol-scope-mcp/internal/analysis"
	"github.com/atotto/rigol-scope-mcp/internal/scope"
	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

const doNotCallConcurrently = " Do not call concurrently with any other rigol tool."

func registerTools(s *mcpserver.MCPServer, sc *scope.Scope, cfg Config) {
	// --- screenshot ---
	s.AddTool(
		mcp.NewTool("screenshot",
			mcp.WithDescription("Capture a screenshot of the oscilloscope display. "+
				"Returns the image and the absolute path where the PNG was saved."+doNotCallConcurrently),
		),
		screenshotHandler(sc, cfg.ScreenshotDir),
	)

	// --- idn ---
	s.AddTool(
		mcp.NewTool("idn",
			mcp.WithDescription("Identify the instrument and report connection details. "+
				"Always returns the connection block followed by the *IDN? string. "+
				"Call this first to verify connectivity."+doNotCallConcurrently),
		),
		idnHandler(sc),
	)

	// --- get_scope_state ---
	s.AddTool(
		mcp.NewTool("get_scope_state",
			mcp.WithDescription("Return a snapshot of the scope's current configuration: "+
				"active channels (scale, offset, coupling, probe), timebase, and trigger."+doNotCallConcurrently),
		),
		getScopeStateHandler(sc),
	)

	// --- set_channel ---
	s.AddTool(
		mcp.NewTool("set_channel",
			mcp.WithDescription("Configure a channel. Only specified parameters are changed. "+
				"Disable the math display before calling this tool while FFT is selected."+doNotCallConcurrently),
			mcp.WithString("channel",
				mcp.Required(),
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
				mcp.Description("Channel to configure"),
			),
			mcp.WithBoolean("display", mcp.Description("Turn channel on/off")),
			mcp.WithNumber("scale_v_div", mcp.Description("Vertical scale in V/div; valid range depends on model and probe ratio")),
			mcp.WithNumber("offset_v", mcp.Description("Vertical offset in volts")),
			mcp.WithString("coupling",
				mcp.Enum("AC", "DC", "GND"),
				mcp.Description("Input coupling"),
			),
			mcp.WithNumber("probe", mcp.Description("Probe attenuation ratio (e.g. 1, 10, 100)")),
		),
		setChannelHandler(sc),
	)

	// --- set_timebase ---
	s.AddTool(
		mcp.NewTool("set_timebase",
			mcp.WithDescription("Set the horizontal timebase. Disable the math display before calling this tool while FFT is selected."+doNotCallConcurrently),
			mcp.WithNumber("scale_s_div", mcp.Description("Time per division in seconds")),
			mcp.WithNumber("offset_s", mcp.Description("Trigger offset in seconds")),
		),
		setTimebaseHandler(sc),
	)

	// --- set_trigger ---
	s.AddTool(
		mcp.NewTool("set_trigger",
			mcp.WithDescription("Configure edge trigger. Disable the math display before calling this tool while FFT is selected."+doNotCallConcurrently),
			mcp.WithString("source", mcp.Description("Trigger source, e.g. CHAN1")),
			mcp.WithString("slope",
				mcp.Enum("POS", "NEG", "RFAL"),
				mcp.Description("Edge slope: POS=rising, NEG=falling, RFAL=either"),
			),
			mcp.WithNumber("level", mcp.Description("Trigger level in volts")),
		),
		setTriggerHandler(sc),
	)

	// --- measure ---
	s.AddTool(
		mcp.NewTool("measure",
			mcp.WithDescription("Query a single-source built-in measurement on a channel. "+
				"Invalid or unavailable readings are returned as an explicit 'invalid (...)' value."+doNotCallConcurrently),
			mcp.WithString("channel",
				mcp.Required(),
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
			),
			mcp.WithString("item",
				mcp.Required(),
				mcp.Description("Measurement item (e.g. FREQUENCY, VPP, VRMS)"),
			),
		),
		measureHandler(sc),
	)

	// --- measure_between ---
	s.AddTool(
		mcp.NewTool("measure_between",
			mcp.WithDescription("Query a two-source delay or phase measurement between two channels. "+
				"Invalid or unavailable readings are returned as an explicit 'invalid (...)' value."+doNotCallConcurrently),
			mcp.WithString("source1",
				mcp.Required(),
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
				mcp.Description("Reference channel"),
			),
			mcp.WithString("source2",
				mcp.Required(),
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
				mcp.Description("Measured channel"),
			),
			mcp.WithString("item",
				mcp.Required(),
				mcp.Enum("RDELAY", "FDELAY", "RPHASE", "FPHASE",
					"RRDELAY", "RFDELAY", "FRDELAY", "FFDELAY",
					"RRPHASE", "RFPHASE", "FRPHASE", "FFPHASE"),
			),
		),
		measureBetweenHandler(sc),
	)

	// --- get_waveform ---
	s.AddTool(
		mcp.NewTool("get_waveform",
			mcp.WithDescription("Download and analyse the current waveform for a channel. "+
				"Returns plain-text analysis by default, or raw time/voltage JSON with raw_data=true."+doNotCallConcurrently),
			mcp.WithString("channel",
				mcp.Required(),
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
			),
			mcp.WithBoolean("raw_data",
				mcp.Description("Return raw time/voltage JSON arrays instead of text analysis (default false)"),
			),
		),
		getWaveformHandler(sc),
	)

	// --- set_cursors ---
	s.AddTool(
		mcp.NewTool("set_cursors",
			mcp.WithDescription("Set cursor mode and/or X positions. Invalid or unavailable readouts are returned "+
				"as an explicit 'invalid (...)' value."+doNotCallConcurrently),
			mcp.WithString("mode",
				mcp.Enum("OFF", "MANUAL", "TRACK"),
				mcp.Description("Cursor mode"),
			),
			mcp.WithNumber("ax", mcp.Description("Cursor A X position in seconds")),
			mcp.WithNumber("bx", mcp.Description("Cursor B X position in seconds")),
		),
		setCursorsHandler(sc),
	)

	// --- get_cursor_values ---
	s.AddTool(
		mcp.NewTool("get_cursor_values",
			mcp.WithDescription("Read current cursor mode and all cursor readouts. Invalid or unavailable readouts "+
				"are returned as an explicit 'invalid (...)' value."+doNotCallConcurrently),
		),
		getCursorValuesHandler(sc),
	)

	// --- check_error ---
	s.AddTool(
		mcp.NewTool("check_error",
			mcp.WithDescription("Query the SCPI error queue. Returns the error if present, or 'No error' if clear."+doNotCallConcurrently),
		),
		checkErrorHandler(sc),
	)

	// --- run / stop / single ---
	for _, name := range []string{"run", "stop", "single"} {
		n := name // capture loop variable
		desc := map[string]string{
			"run":    "Start continuous acquisition.",
			"stop":   "Stop acquisition and freeze the display.",
			"single": "Arm the scope for a single acquisition; stops automatically after one trigger event.",
		}[n]
		s.AddTool(
			mcp.NewTool(n, mcp.WithDescription(desc+doNotCallConcurrently)),
			runStopSingleHandler(sc, n),
		)
	}

	// --- autoscale ---
	s.AddTool(
		mcp.NewTool("autoscale",
			mcp.WithDescription("Run the scope's auto-setup (timebase, vertical scale, trigger)."+doNotCallConcurrently),
		),
		autoscaleHandler(sc),
	)

	// --- set_math ---
	s.AddTool(
		mcp.NewTool("set_math",
			mcp.WithDescription("Configure the math operation channel. Only specified parameters are changed. "+
				"To put CH1 in FFT mode: operator=FFT, fft_source=CHAN1, display=true. "+
				"To zoom the spectrum: set fft_hscale (span, Hz) and fft_hcenter (center, Hz). "+
				"On DS1000Z, calls that change display return only the requested display value because immediate state readback can hang the instrument."+doNotCallConcurrently),
			mcp.WithBoolean("display", mcp.Description("Turn the math waveform display on/off")),
			mcp.WithString("operator",
				mcp.Enum("ADD", "SUBT", "MULT", "DIV", "AND", "OR", "XOR", "NOT",
					"FFT", "INTG", "DIFF", "SQRT", "LOG", "LN", "EXP", "ABS", "FILT"),
				mcp.Description("Math operator. Algebraic: ADD/SUBT/MULT/DIV; Spectrum: FFT; "+
					"Logic: AND/OR/XOR/NOT; Functional: INTG/DIFF/SQRT/LOG/LN/EXP/ABS; Filter: FILT"),
			),
			mcp.WithString("source1",
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
				mcp.Description("Source A for algebraic/functional operations (:MATH:SOUR1)"),
			),
			mcp.WithString("source2",
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
				mcp.Description("Source B for algebraic operations (:MATH:SOUR2)"),
			),
			mcp.WithString("fft_source",
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4"),
				mcp.Description("FFT source channel (:MATH:FFT:SOUR)"),
			),
			mcp.WithString("fft_window",
				mcp.Enum("RECT", "BLAC", "HANN", "HAMM", "FLAT", "TRI"),
				mcp.Description("FFT window function"),
			),
			mcp.WithString("fft_unit",
				mcp.Enum("VRMS", "DB"),
				mcp.Description("FFT vertical unit"),
			),
			mcp.WithBoolean("fft_split",
				mcp.Description("FFT half-screen display: true=split (time+frequency), false=full-screen"),
			),
			mcp.WithString("fft_mode",
				mcp.Enum("TRACE", "MEMORY"),
				mcp.Description("FFT data source: TRACE=on-screen waveform, MEMORY=memory waveform"),
			),
			mcp.WithNumber("fft_hscale",
				mcp.Description("FFT frequency span / horizontal scale in Hz (:MATH:FFT:HSCale). "+
					"DS1000Z snaps to 1/1000..1/20 of the FFT sample rate; DHO/MHO accept 10Hz..2GHz."),
			),
			mcp.WithNumber("fft_hcenter",
				mcp.Description("FFT center frequency in Hz (:MATH:FFT:HCENter). Setting fft_hscale (span) "+
					"and fft_hcenter (center) zooms into a frequency region. On DHO/MHO span and center are interdependent."),
			),
		),
		setMathHandler(sc),
	)

	// --- set_acquire ---
	s.AddTool(
		mcp.NewTool("set_acquire",
			mcp.WithDescription("Configure the acquisition system. Only specified parameters are changed. "+
				"Use AVERAGES with averages=N to reduce noise, HRES to smooth, PEAK to catch glitches; "+
				"set memory_depth=AUTO unless you need a specific point count."+doNotCallConcurrently),
			mcp.WithString("type",
				mcp.Enum("NORMAL", "AVERAGES", "PEAK", "HRES"),
				mcp.Description("Acquisition mode: NORMAL, AVERAGES (averaging), PEAK (peak detect), HRES (high resolution)"),
			),
			mcp.WithNumber("averages",
				mcp.Description("Number of averages (power of two, >=2); applies when type=AVERAGES"),
			),
			mcp.WithString("memory_depth",
				mcp.Description("Memory depth: AUTO or a point count (e.g. 12000, 1M). Valid range depends on model and active channel count."),
			),
			mcp.WithNumber("bits",
				mcp.Description("ADC resolution in bits (MHO/DHO only; e.g. 14 or 16). Only valid in high-resolution mode, so "+
					"setting bits switches acquisition to HRES. Rejected on models with a fixed-resolution ADC (e.g. DS1000Z)."),
			),
		),
		setAcquireHandler(sc),
	)

	// --- measure_statistics ---
	s.AddTool(
		mcp.NewTool("measure_statistics",
			mcp.WithDescription("Enable the statistics function for a measurement item and return its "+
				"current/maximum/minimum/average/deviation. Invalid or unavailable values are returned as "+
				"an explicit 'invalid (...)' value. "+
				"current is available immediately; max/min/average/deviation accumulate over acquisitions, so "+
				"with the scope running, call this repeatedly (or after a dwell) to let them populate. Use source2 "+
				"only for two-source delay/phase items."+doNotCallConcurrently),
			mcp.WithString("item",
				mcp.Required(),
				mcp.Description("Measurement item (e.g. VPP, FREQUENCY, RDELAY)"),
			),
			mcp.WithString("source1",
				mcp.Required(),
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4", "MATH"),
				mcp.Description("Primary source channel"),
			),
			mcp.WithString("source2",
				mcp.Enum("CHAN1", "CHAN2", "CHAN3", "CHAN4", "MATH"),
				mcp.Description("Second source channel (required only for two-source items)"),
			),
			mcp.WithBoolean("reset",
				mcp.Description("Clear statistics history first so the result reflects only new acquisitions (default false)"),
			),
		),
		measureStatisticsHandler(sc),
	)

	// --- send_raw (opt-in) ---
	if cfg.EnableSendRaw {
		s.AddTool(
			mcp.NewTool("send_raw",
				mcp.WithDescription("Send an arbitrary SCPI command. "+
					"Queries (ending with '?') return the response string; "+
					"writes return empty string and auto-check the error queue."+doNotCallConcurrently),
				mcp.WithString("command",
					mcp.Required(),
					mcp.Description("SCPI command, e.g. ':CHAN1:SCAL?' or ':CHAN1:DISP ON'"),
				),
			),
			sendRawHandler(sc),
		)
	}
}

// --- individual handlers ---

func screenshotHandler(sc *scope.Scope, screenshotDir string) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		png, err := sc.ScreenshotPNG()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		dir := screenshotDir
		if dir == "" {
			dir = "screenshots"
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("create screenshot dir: %v", err)), nil
		}
		filename := filepath.Join(dir, fmt.Sprintf("screenshot_%s.png",
			time.Now().Format("20060102_150405_000000")))
		absPath, _ := filepath.Abs(filename)
		if err := os.WriteFile(filename, png, 0o644); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("save screenshot: %v", err)), nil
		}

		b64 := base64.StdEncoding.EncodeToString(png)
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				mcp.NewTextContent(fmt.Sprintf("Saved: %s", absPath)),
				mcp.NewImageContent(b64, "image/png"),
			},
		}, nil
	}
}

func idnHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		info := sc.ConnectionInfo()
		var diagLines []string
		for _, k := range []string{"transport", "RIGOL_IP", "lan_target", "session", "driver"} {
			if v, ok := info[k]; ok {
				diagLines = append(diagLines, fmt.Sprintf("  %-18s: %s", k, v))
			}
		}
		diag := strings.Join(diagLines, "\n")

		idn, err := sc.Idn()
		if err != nil {
			return mcp.NewToolResultText(fmt.Sprintf(
				"Connection:\n%s\n\n*IDN? query FAILED: %v\n\n"+
					"The connection details above show what the server was attempting "+
					"when the query failed — check that RIGOL_IP matches how the scope is actually connected.",
				diag, err)), nil
		}
		// Refresh info after Idn() (driver is now known).
		info = sc.ConnectionInfo()
		diagLines = nil
		for _, k := range []string{"transport", "RIGOL_IP", "lan_target", "session", "driver"} {
			if v, ok := info[k]; ok {
				diagLines = append(diagLines, fmt.Sprintf("  %-18s: %s", k, v))
			}
		}
		diag = strings.Join(diagLines, "\n")
		return mcp.NewToolResultText(fmt.Sprintf("Connection:\n%s\n\nIDN: %s", diag, idn)), nil
	}
}

func getScopeStateHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		state, err := sc.GetScopeState()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(state, "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func setChannelHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		channel := mcp.ParseString(req, "channel", "")
		if channel == "" {
			return mcp.NewToolResultError("channel is required"), nil
		}
		var display *bool
		var scale, offset, probe *float64
		var coupling *string

		if v, ok := req.GetArguments()["display"]; ok && v != nil {
			b := mcp.ParseBoolean(req, "display", false)
			display = &b
		}
		if v, ok := req.GetArguments()["scale_v_div"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "scale_v_div", 0)
			scale = &f
		}
		if v, ok := req.GetArguments()["offset_v"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "offset_v", 0)
			offset = &f
		}
		if v, ok := req.GetArguments()["probe"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "probe", 0)
			probe = &f
		}
		if v, ok := req.GetArguments()["coupling"]; ok && v != nil {
			c := mcp.ParseString(req, "coupling", "")
			if err := validateEnum(c, "coupling", []string{"AC", "DC", "GND"}); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			coupling = &c
		}

		if err := sc.SetChannel(channel, display, scale, offset, probe, coupling); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		state, err := sc.GetScopeState()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		chState := state["channels"].(map[string]map[string]string)[strings.ToUpper(channel)]
		b, _ := json.MarshalIndent(chState, "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

type mathScope interface {
	SetMath(scope.MathConfig) (scope.MathApplyResult, error)
	GetScopeState() (map[string]any, error)
}

func setMathHandler(sc mathScope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var cfg scope.MathConfig
		args := req.GetArguments()

		if v, ok := args["display"]; ok && v != nil {
			b := mcp.ParseBoolean(req, "display", false)
			cfg.Display = &b
		}
		if v, ok := args["fft_split"]; ok && v != nil {
			b := mcp.ParseBoolean(req, "fft_split", false)
			cfg.FFTSplit = &b
		}
		if v, ok := args["fft_hscale"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "fft_hscale", 0)
			cfg.FFTHScale = &f
		}
		if v, ok := args["fft_hcenter"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "fft_hcenter", 0)
			cfg.FFTHCenter = &f
		}

		// String enum parameters: name -> (destination, allowed values).
		strParams := []struct {
			name    string
			dst     **string
			allowed []string
		}{
			{"operator", &cfg.Operator, []string{"ADD", "SUBT", "MULT", "DIV", "AND", "OR", "XOR", "NOT", "FFT", "INTG", "DIFF", "SQRT", "LOG", "LN", "EXP", "ABS", "FILT"}},
			{"source1", &cfg.Source1, []string{"CHAN1", "CHAN2", "CHAN3", "CHAN4"}},
			{"source2", &cfg.Source2, []string{"CHAN1", "CHAN2", "CHAN3", "CHAN4"}},
			{"fft_source", &cfg.FFTSource, []string{"CHAN1", "CHAN2", "CHAN3", "CHAN4"}},
			{"fft_window", &cfg.FFTWindow, []string{"RECT", "BLAC", "HANN", "HAMM", "FLAT", "TRI"}},
			{"fft_unit", &cfg.FFTUnit, []string{"VRMS", "DB"}},
			{"fft_mode", &cfg.FFTMode, []string{"TRACE", "MEMORY"}},
		}
		for _, p := range strParams {
			if v, ok := args[p.name]; ok && v != nil {
				val := mcp.ParseString(req, p.name, "")
				if err := validateEnum(val, p.name, p.allowed); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
				*p.dst = &val
			}
		}

		applyResult, err := sc.SetMath(cfg)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if !applyResult.ReadbackSafe {
			display := "0"
			if cfg.Display != nil && *cfg.Display {
				display = "1"
			}
			b, _ := json.MarshalIndent(map[string]string{"display": display}, "", "  ")
			return mcp.NewToolResultText(string(b)), nil
		}
		state, err := sc.GetScopeState()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(state["math"], "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func setAcquireHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var cfg scope.AcquireConfig
		args := req.GetArguments()

		if v, ok := args["type"]; ok && v != nil {
			t := mcp.ParseString(req, "type", "")
			if err := validateEnum(t, "type", []string{"NORMAL", "AVERAGES", "PEAK", "HRES"}); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			cfg.Type = &t
		}
		if v, ok := args["averages"]; ok && v != nil {
			n := int(mcp.ParseFloat64(req, "averages", 0))
			cfg.Averages = &n
		}
		if v, ok := args["memory_depth"]; ok && v != nil {
			d := mcp.ParseString(req, "memory_depth", "")
			cfg.MemoryDepth = &d
		}
		if v, ok := args["bits"]; ok && v != nil {
			b := int(mcp.ParseFloat64(req, "bits", 0))
			cfg.Bits = &b
		}

		if err := sc.SetAcquire(cfg); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		state, err := sc.GetScopeState()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(state["acquire"], "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func measureStatisticsHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		item := mcp.ParseString(req, "item", "")
		source1 := mcp.ParseString(req, "source1", "")
		if item == "" || source1 == "" {
			return mcp.NewToolResultError("item and source1 are required"), nil
		}
		sources := []string{source1}
		if v, ok := req.GetArguments()["source2"]; ok && v != nil {
			if source2 := mcp.ParseString(req, "source2", ""); source2 != "" {
				sources = append(sources, source2)
			}
		}
		reset := mcp.ParseBoolean(req, "reset", false)

		values, err := sc.MeasureStatistics(item, sources, reset)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(values, "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func setTimebaseHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var scale, offset *float64
		if v, ok := req.GetArguments()["scale_s_div"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "scale_s_div", 0)
			scale = &f
		}
		if v, ok := req.GetArguments()["offset_s"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "offset_s", 0)
			offset = &f
		}
		if err := sc.SetTimebase(scale, offset); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		state, err := sc.GetScopeState()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(state["timebase"], "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func setTriggerHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var source, slope *string
		var level *float64
		if v, ok := req.GetArguments()["source"]; ok && v != nil {
			src := mcp.ParseString(req, "source", "")
			source = &src
		}
		if v, ok := req.GetArguments()["slope"]; ok && v != nil {
			sl := mcp.ParseString(req, "slope", "")
			if err := validateEnum(sl, "slope", []string{"POS", "NEG", "RFAL"}); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			slope = &sl
		}
		if v, ok := req.GetArguments()["level"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "level", 0)
			level = &f
		}
		if err := sc.SetTrigger(source, slope, level); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		state, err := sc.GetScopeState()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(state["trigger"], "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func measureHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		channel := mcp.ParseString(req, "channel", "")
		item := mcp.ParseString(req, "item", "")
		if channel == "" || item == "" {
			return mcp.NewToolResultError("channel and item are required"), nil
		}
		value, err := sc.Measure(channel, item)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("%s on %s: %s", strings.ToUpper(item), strings.ToUpper(channel), value)), nil
	}
}

func measureBetweenHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		source1 := mcp.ParseString(req, "source1", "")
		source2 := mcp.ParseString(req, "source2", "")
		item := mcp.ParseString(req, "item", "")
		if source1 == "" || source2 == "" || item == "" {
			return mcp.NewToolResultError("source1, source2, and item are required"), nil
		}
		value, err := sc.MeasureBetween(source1, source2, item)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("%s from %s to %s: %s",
			strings.ToUpper(item), strings.ToUpper(source1), strings.ToUpper(source2), value)), nil
	}
}

func getWaveformHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		channel := mcp.ParseString(req, "channel", "")
		if channel == "" {
			return mcp.NewToolResultError("channel is required"), nil
		}
		rawData := mcp.ParseBoolean(req, "raw_data", false)

		data, err := sc.GetWaveform(channel)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if rawData {
			b, _ := json.Marshal(data)
			return mcp.NewToolResultText(string(b)), nil
		}
		return mcp.NewToolResultText(analysis.DescribeWaveform(data)), nil
	}
}

func setCursorsHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		mode := mcp.ParseString(req, "mode", "")
		var ax, bx *float64
		if v, ok := req.GetArguments()["ax"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "ax", 0)
			ax = &f
		}
		if v, ok := req.GetArguments()["bx"]; ok && v != nil {
			f := mcp.ParseFloat64(req, "bx", 0)
			bx = &f
		}

		if mode != "" {
			if err := validateEnum(strings.ToUpper(mode), "mode", []string{"OFF", "MANUAL", "TRACK"}); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if err := sc.SetCursorMode(mode); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		} else {
			// Read the current mode to decide whether to set positions.
			m, err := sc.GetCursorMode()
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			mode = m
		}

		if strings.ToUpper(mode) != "OFF" && (ax != nil || bx != nil) {
			if err := sc.SetCursorPositions(mode, ax, bx); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}

		values, err := sc.GetCursorValues()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var lines []string
		for k, v := range values {
			lines = append(lines, fmt.Sprintf("%s: %s", k, v))
		}
		return mcp.NewToolResultText(strings.Join(lines, "\n")), nil
	}
}

func getCursorValuesHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		values, err := sc.GetCursorValues()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var lines []string
		for k, v := range values {
			lines = append(lines, fmt.Sprintf("%s: %s", k, v))
		}
		return mcp.NewToolResultText(strings.Join(lines, "\n")), nil
	}
}

func checkErrorHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		msg, err := sc.CheckError()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if msg == "" {
			msg = "No error"
		}
		return mcp.NewToolResultText(msg), nil
	}
}

func runStopSingleHandler(sc *scope.Scope, name string) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var status string
		var err error
		switch name {
		case "run":
			status, err = sc.Run()
		case "stop":
			status, err = sc.Stop()
		case "single":
			status, err = sc.Single()
		}
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("trigger status: %s", status)), nil
	}
}

func autoscaleHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		state, err := sc.Autoscale()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		b, _ := json.MarshalIndent(state, "", "  ")
		return mcp.NewToolResultText(string(b)), nil
	}
}

func sendRawHandler(sc *scope.Scope) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		command := mcp.ParseString(req, "command", "")
		if command == "" {
			return mcp.NewToolResultError("command is required"), nil
		}
		resp, err := sc.SendRaw(command)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if resp == "" {
			resp = "(no response)"
		}
		return mcp.NewToolResultText(resp), nil
	}
}

// validateEnum checks that value is one of the allowed enum values.
func validateEnum(value, field string, allowed []string) error {
	up := strings.ToUpper(value)
	for _, a := range allowed {
		if up == a {
			return nil
		}
	}
	return fmt.Errorf("invalid %s %q: must be one of %s", field, value, strings.Join(allowed, ", "))
}
