// Package mcp speaks the Model Context Protocol over HTTP: the way Claude and
// other AI software ask a program what it can do, and have it done. It answers
// both the 2026-07-28 version, where every request stands alone, and the older
// ones that begin with a handshake. It keeps nothing between requests.
package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
)

const (
	modern  = "2026-07-28"
	maxBody = 1 << 20
	meta    = "io.modelcontextprotocol/"
)

// legacy are the versions with a handshake, newest first.
var legacy = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Tool is one thing an AI can ask for.
type Tool struct {
	Name        string
	Title       string
	Description string
	Input       map[string]any // the properties of its arguments, as JSON Schema
	Required    []string
	Reads       bool // it changes nothing
	Risky       bool // it can't simply be undone
	Do          func(ctx context.Context, args json.RawMessage) (any, error)
}

// Pictures is a tool's answer that is more than words.
type Pictures struct {
	Text   any // as any other answer
	Images []Image
}

// Image is one picture, such as a JPEG. Name says what it is of, just before it.
type Image struct {
	Name, Type string
	Data       []byte
}

// Refusal is an error in words the AI may pass on. Any other error is kept back.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// Server is what one caller gets to see.
type Server struct {
	Name, Title, Version, Instructions string
	Tools                              []Tool
	Log                                func(error) // for errors that are kept back
}

type message struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
	status  int
}

type object = map[string]any

// ServeHTTP answers one message. Who is asking has been checked by then.
func (s Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Only POST", http.StatusMethodNotAllowed)
		return
	}
	var m message
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		reply(w, nil, nil, &failure{Code: -32600, Message: "Too large", status: http.StatusRequestEntityTooLarge})
		return
	}
	if json.Unmarshal(data, &m) != nil {
		reply(w, nil, nil, &failure{Code: -32700, Message: "Not one JSON-RPC message", status: http.StatusBadRequest})
		return
	}
	if m.Version != "2.0" || m.Method == "" {
		reply(w, m.ID, nil, &failure{Code: -32600, Message: "Not a JSON-RPC request", status: http.StatusBadRequest})
		return
	}
	if len(m.ID) == 0 || bytes.Equal(m.ID, []byte("null")) {
		w.WriteHeader(http.StatusAccepted) // a notification: nothing here waits for one
		return
	}
	isModern, bad := era(r, m)
	if bad != nil {
		reply(w, m.ID, nil, bad)
		return
	}
	result, bad := s.answer(r.Context(), m)
	if bad != nil && !isModern {
		bad.status = http.StatusOK // the older versions keep these for the transport itself
	}
	if bad == nil && isModern {
		result["resultType"] = "complete"
		result["_meta"] = object{meta + "serverInfo": s.info()}
	}
	reply(w, m.ID, result, bad)
}

func reply(w http.ResponseWriter, id json.RawMessage, result object, bad *failure) {
	w.Header().Set("Content-Type", "application/json")
	out := object{"jsonrpc": "2.0", "id": id}
	if bad != nil {
		out["error"] = bad
		if bad.status != 0 {
			w.WriteHeader(bad.status)
		}
	} else {
		out["result"] = result
	}
	json.NewEncoder(w).Encode(out)
}

// era says whether this is a request that stands alone. Its headers then have
// to say the same as its body, because something on the way may have gone by them.
func era(r *http.Request, m message) (bool, *failure) {
	var p struct {
		Name string                     `json:"name"`
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	json.Unmarshal(m.Params, &p)
	said, header := "", r.Header.Get("Mcp-Protocol-Version")
	json.Unmarshal(p.Meta[meta+"protocolVersion"], &said)
	if said == "" && (header == "" || slices.Contains(legacy, header)) {
		return false, nil
	}
	if version := said; version != modern {
		if version == "" {
			version = header
		}
		if version != modern {
			return true, &failure{Code: -32022, Message: "Unsupported protocol version", status: http.StatusBadRequest,
				Data: object{"supported": append([]string{modern}, legacy...), "requested": version}}
		}
	}
	mismatch := func(name string) (bool, *failure) {
		return true, &failure{Code: -32020, Message: "Header mismatch: " + name, status: http.StatusBadRequest}
	}
	switch {
	case header != said:
		return mismatch("MCP-Protocol-Version")
	case r.Header.Get("Mcp-Method") != m.Method:
		return mismatch("Mcp-Method")
	case m.Method == "tools/call" && plain(r.Header.Get("Mcp-Name")) != p.Name:
		return mismatch("Mcp-Name")
	}
	return true, nil
}

// plain undoes the way a header carries a name that isn't plain letters.
func plain(value string) string {
	if inside, ok := strings.CutPrefix(value, "=?base64?"); ok {
		if inside, ok = strings.CutSuffix(inside, "?="); ok {
			if data, err := base64.StdEncoding.DecodeString(inside); err == nil {
				return string(data)
			}
		}
	}
	return value
}

func (s Server) info() object {
	return object{"name": s.Name, "title": s.Title, "version": s.Version}
}

func (s Server) answer(ctx context.Context, m message) (object, *failure) {
	can := object{"tools": object{}}
	switch m.Method {
	case "initialize":
		var p struct {
			Version string `json:"protocolVersion"`
		}
		json.Unmarshal(m.Params, &p)
		if !slices.Contains(legacy, p.Version) {
			p.Version = legacy[0]
		}
		return object{"protocolVersion": p.Version, "capabilities": can, "serverInfo": s.info(), "instructions": s.Instructions}, nil
	case "ping":
		return object{}, nil
	case "server/discover":
		return object{"supportedVersions": append([]string{modern}, legacy...), "capabilities": can, "instructions": s.Instructions,
			"ttlMs": 0, "cacheScope": "private"}, nil
	case "tools/list":
		list := []object{}
		for _, t := range s.Tools {
			list = append(list, t.Describe())
		}
		return object{"tools": list, "ttlMs": 0, "cacheScope": "private"}, nil
	case "tools/call":
		return s.call(ctx, m.Params)
	}
	return nil, &failure{Code: -32601, Message: "Method not found", status: http.StatusNotFound}
}

// Describe is the tool as the list of them has it.
func (t Tool) Describe() map[string]any {
	schema := object{"type": "object", "properties": object{}, "additionalProperties": false}
	if t.Input != nil {
		schema["properties"] = t.Input
	}
	if len(t.Required) > 0 {
		schema["required"] = t.Required
	}
	return object{"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": schema,
		"annotations": object{"title": t.Title, "readOnlyHint": t.Reads, "destructiveHint": t.Risky, "openWorldHint": false}}
}

func (s Server) call(ctx context.Context, params json.RawMessage) (object, *failure) {
	var p struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"arguments"`
	}
	json.Unmarshal(params, &p)
	i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
	if i < 0 {
		return nil, &failure{Code: -32602, Message: "Unknown tool", status: http.StatusBadRequest}
	}
	if len(p.Args) == 0 || bytes.Equal(p.Args, []byte("null")) {
		p.Args = json.RawMessage("{}")
	}
	said, err := s.Tools[i].Do(ctx, p.Args)
	if err != nil {
		var known Refusal
		if !errors.As(err, &known) {
			if s.Log != nil {
				s.Log(err)
			}
			known = "Something went wrong."
		}
		return object{"content": []object{{"type": "text", "text": known.Error()}}, "isError": true}, nil
	}
	var images []Image
	if p, ok := said.(Pictures); ok {
		said, images = p.Text, p.Images
	}
	var text strings.Builder
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false) // it is read as text, and < is shorter than \u003c
	if err := enc.Encode(said); err != nil {
		return nil, &failure{Code: -32603, Message: "Something went wrong"}
	}
	content := []object{{"type": "text", "text": strings.TrimSpace(text.String())}}
	for _, i := range images {
		content = append(content, object{"type": "text", "text": i.Name}, object{"type": "image", "mimeType": i.Type, "data": base64.StdEncoding.EncodeToString(i.Data)})
	}
	return object{"content": content, "isError": false}, nil
}

// Args reads a tool's arguments, and refuses one it doesn't know.
func Args(raw json.RawMessage, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return Refusal("Those arguments weren't understood: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}
