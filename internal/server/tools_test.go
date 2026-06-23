package server

import (
	"context"
	"testing"

	"github.com/atotto/rigol-scope-mcp/internal/scope"
	"github.com/mark3labs/mcp-go/mcp"
)

type fakeMathScope struct {
	applyResult scope.MathApplyResult
	setConfig   scope.MathConfig
	state       map[string]any
	stateCalls  int
}

func (f *fakeMathScope) SetMath(cfg scope.MathConfig) (scope.MathApplyResult, error) {
	f.setConfig = cfg
	return f.applyResult, nil
}

func (f *fakeMathScope) GetScopeState() (map[string]any, error) {
	f.stateCalls++
	return f.state, nil
}

func TestSetMathHandlerSkipsUnsafeReadback(t *testing.T) {
	fake := &fakeMathScope{
		applyResult: scope.MathApplyResult{ReadbackSafe: false},
		state:       map[string]any{"math": map[string]string{"display": "stale"}},
	}
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"display": false}

	result, err := setMathHandler(fake)(context.Background(), req)
	if err != nil {
		t.Fatalf("setMathHandler: %v", err)
	}
	if fake.stateCalls != 0 {
		t.Fatalf("GetScopeState calls = %d, want 0", fake.stateCalls)
	}
	if fake.setConfig.Display == nil || *fake.setConfig.Display {
		t.Fatalf("SetMath display = %v, want false", fake.setConfig.Display)
	}
	if len(result.Content) != 1 {
		t.Fatalf("content length = %d, want 1", len(result.Content))
	}
	content, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content type = %T, want mcp.TextContent", result.Content[0])
	}
	if got, want := content.Text, "{\n  \"display\": \"0\"\n}"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestSetMathHandlerKeepsSafeReadback(t *testing.T) {
	fake := &fakeMathScope{
		applyResult: scope.MathApplyResult{ReadbackSafe: true},
		state:       map[string]any{"math": map[string]string{"display": "1", "operator": "FFT"}},
	}
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{"display": true}

	result, err := setMathHandler(fake)(context.Background(), req)
	if err != nil {
		t.Fatalf("setMathHandler: %v", err)
	}
	if fake.stateCalls != 1 {
		t.Fatalf("GetScopeState calls = %d, want 1", fake.stateCalls)
	}
	if len(result.Content) != 1 {
		t.Fatalf("content length = %d, want 1", len(result.Content))
	}
}
