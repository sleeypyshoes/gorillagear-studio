package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func server() Server {
	return Server{Name: "test", Title: "Test", Version: "1", Instructions: "Hello", Tools: []Tool{
		{Name: "greet", Title: "Greet", Reads: true, Input: map[string]any{"name": map[string]any{"type": "string"}}, Required: []string{"name"},
			Do: func(_ context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					Name string `json:"name"`
				}
				if err := Args(raw, &a); err != nil {
					return nil, err
				}
				if a.Name == "" {
					return nil, errors.New("secret detail")
				}
				return map[string]string{"said": "Hello <" + a.Name + ">"}, nil
			}}}}
}

func send(t *testing.T, method, body string, head ...string) (int, string) {
	t.Helper()
	r := httptest.NewRequest(method, "/mcp", strings.NewReader(body))
	for i := 0; i+1 < len(head); i += 2 {
		r.Header.Set(head[i], head[i+1])
	}
	w := httptest.NewRecorder()
	server().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func has(t *testing.T, name string, code int, body string, wantCode int, want ...string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("%s: %d, not %d: %s", name, code, wantCode, body)
	}
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("%s: no %s in %s", name, w, body)
		}
	}
}

func TestOlderClients(t *testing.T) {
	code, body := send(t, "POST", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`)
	has(t, "initialize", code, body, 200, `"protocolVersion":"2025-06-18"`, `"instructions":"Hello"`, `"id":1`)
	code, body = send(t, "POST", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	has(t, "a version nobody has", code, body, 200, `"protocolVersion":"2025-11-25"`)
	code, body = send(t, "POST", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, "Mcp-Protocol-Version", "2025-06-18")
	has(t, "notification", code, body, 202)
	code, body = send(t, "POST", `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`, "Mcp-Protocol-Version", "2025-06-18")
	has(t, "list", code, body, 200, `"name":"greet"`, `"readOnlyHint":true`, `"required":["name"]`, `"id":"a"`)
	if strings.Contains(body, "resultType") {
		t.Error("an older client got a newer field")
	}
	code, body = send(t, "POST", `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`)
	has(t, "unknown method", code, body, 200, `-32601`)
}

func TestCalling(t *testing.T) {
	call := func(params string) (int, string) {
		return send(t, "POST", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}`)
	}
	code, body := call(`{"name":"greet","arguments":{"name":"Sam"}}`)
	has(t, "call", code, body, 200, `Hello \u003cSam\u003e`, `"isError":false`)
	code, body = call(`{"name":"greet","arguments":{"nmae":"Sam"}}`)
	has(t, "wrong argument", code, body, 200, `"isError":true`, "nmae")
	code, body = call(`{"name":"greet"}`)
	has(t, "an error inside", code, body, 200, `"isError":true`, "Something went wrong")
	if strings.Contains(body, "secret") {
		t.Error("an inside error got out")
	}
	code, body = call(`{"name":"nope"}`)
	has(t, "unknown tool", code, body, 200, "-32602")
}

func TestNewerClients(t *testing.T) {
	const m = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`
	discover := `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + m + `}}`
	code, body := send(t, "POST", discover, "Mcp-Protocol-Version", modern, "Mcp-Method", "server/discover")
	has(t, "discover", code, body, 200, `"supportedVersions":["2026-07-28"`, `"resultType":"complete"`, `"ttlMs":0`, "serverInfo")
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"greet","arguments":{"name":"Sam"},` + m + `}}`
	for name, given := range map[string]string{"plain": "greet", "encoded": "=?base64?Z3JlZXQ=?="} {
		code, body = send(t, "POST", call, "Mcp-Protocol-Version", modern, "Mcp-Method", "tools/call", "Mcp-Name", given)
		has(t, name, code, body, 200, "Hello")
	}
	for name, head := range map[string][]string{
		"no headers":   {},
		"wrong name":   {"Mcp-Protocol-Version", modern, "Mcp-Method", "tools/call", "Mcp-Name", "other"},
		"wrong method": {"Mcp-Protocol-Version", modern, "Mcp-Method", "tools/list", "Mcp-Name", "greet"},
	} {
		code, body = send(t, "POST", call, head...)
		has(t, name, code, body, 400, "-32020")
	}
	code, body = send(t, "POST", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "Mcp-Protocol-Version", "2031-01-01")
	has(t, "from the future", code, body, 400, "-32022", `"requested":"2031-01-01"`)
	code, body = send(t, "POST", strings.Replace(discover, "server/discover", "nope", 1), "Mcp-Protocol-Version", modern, "Mcp-Method", "nope")
	has(t, "unknown method", code, body, http.StatusNotFound, "-32601")
}

func TestNotAMessage(t *testing.T) {
	code, body := send(t, "GET", "")
	has(t, "get", code, body, 405)
	code, body = send(t, "POST", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)
	has(t, "several at once", code, body, 400, "-32700")
	code, body = send(t, "POST", `{"id":1,"method":"ping"}`)
	has(t, "not JSON-RPC", code, body, 400, "-32600")
	code, body = send(t, "POST", `{"jsonrpc":"2.0","id":1,"method":"ping","params":"`+strings.Repeat("a", maxBody)+`"}`)
	has(t, "too large", code, body, 413)
}
