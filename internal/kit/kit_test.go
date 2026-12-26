package kit

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// The tests' own program is the runner, as the hub's is.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Option {
		if Run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func me() []string { return []string{os.Args[0], Option} }

// host talks to a runner the way Multicam does.
type host struct {
	t   *testing.T
	in  *io.PipeWriter
	out *bufio.Scanner
}

func start(t *testing.T, code string) *host {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() { Run(inR, outW); outW.Close() }()
	t.Cleanup(func() { inW.Close(); outR.Close() })
	h := &host{t, inW, bufio.NewScanner(outR)}
	h.out.Buffer(nil, maxLine)
	h.tell(map[string]any{"code": code})
	return h
}

func (h *host) tell(m map[string]any) {
	line, _ := json.Marshal(m)
	go h.in.Write(append(line, '\n'))
	time.Sleep(5 * time.Millisecond) // keeps them in order
}

func (h *host) until(say string) map[string]any {
	h.t.Helper()
	for h.out.Scan() {
		var m map[string]any
		json.Unmarshal(h.out.Bytes(), &m)
		if m["say"] == say {
			return m
		}
		if m["say"] == "failed" {
			h.t.Fatalf("waiting for %s: %v", say, m["error"])
		}
	}
	h.t.Fatalf("it ended before %s", say)
	return nil
}

func TestTalksToTheDeviceThroughTheHost(t *testing.T) {
	h := start(t, `kit({
		async connect() {
			const a = await link.http({path: '/state', json: {pin: device.options.pin}});
			device.show({name: a.json().name, status: a.status});
			link.onData((b) => device.show({got: b.length + ':' + b[1] + ':' + text(b)}));
			await link.send([1, 255]);
		},
		async set(key, value) { if (key === 'bad') throw new Error('no ' + value); device.keep({key}); },
	})`)
	h.tell(map[string]any{"do": "connect", "options": map[string]any{"pin": "12"}})
	if can := h.until("can")["can"]; len(can.([]any)) != 2 {
		t.Error(can)
	}
	a := h.until("ask")
	body, _ := base64.StdEncoding.DecodeString(a["body"].(string))
	if a["what"] != "http" || a["method"] != "POST" || a["path"] != "/state" || string(body) != `{"pin":"12"}` {
		t.Errorf("%v %s", a, body)
	}
	h.tell(map[string]any{"do": "answer", "id": a["id"], "status": 200, "headers": map[string]string{}, "body": base64.StdEncoding.EncodeToString([]byte(`{"name":"Rail"}`))})
	if v := h.until("values")["values"].(map[string]any); v["name"] != "Rail" || v["status"] != 200.0 {
		t.Error(v)
	}
	s := h.until("ask")
	if s["what"] != "send" || s["body"] != "Af8=" {
		t.Error(s)
	}
	h.tell(map[string]any{"do": "answer", "id": s["id"]})
	h.until("ready")
	h.tell(map[string]any{"do": "data", "body": base64.StdEncoding.EncodeToString([]byte("hey"))})
	if v := h.until("values")["values"].(map[string]any); v["got"] != "3:101:hey" {
		t.Error(v)
	}
	h.tell(map[string]any{"do": "set", "id": 7, "key": "x", "value": 1})
	if k := h.until("keep")["value"].(map[string]any); k["key"] != "x" {
		t.Error(k)
	}
	if d := h.until("done"); d["id"] != 7.0 || d["error"] != nil {
		t.Error(d)
	}
	h.tell(map[string]any{"do": "set", "id": 8, "key": "bad", "value": "way"})
	if d := h.until("done"); d["error"] != "no way" {
		t.Error(d)
	}
}

func TestHasNothingOfTheComputer(t *testing.T) {
	h := start(t, `kit({connect() { device.show({found: ['require', 'process', 'fetch', 'XMLHttpRequest', 'WebSocket', 'Deno', 'os', 'fs', 'load', 'read', 'open'].filter((n) => n in globalThis).join()}); }})`)
	h.tell(map[string]any{"do": "connect"})
	if v := h.until("values")["values"].(map[string]any); v["found"] != "" {
		t.Error(v)
	}
}

func TestOneThatGoesWrongIsStopped(t *testing.T) {
	for name, c := range map[string][2]string{
		"no code":            {"  ", "no code"},
		"a mistake":          {"kit({\n connect( {\n})", "mistake"},
		"throws":             {"\nnope();", "nope"},
		"says which line":    {"\n\nnope();", "line 3"},
		"never calls kit":    {"let a = 1;", "never calls kit()"},
		"calls it twice":     {"kit({connect(){}}); kit({connect(){}})", "once"},
		"unknown function":   {"kit({connect(){}, format(){}})", "doesn't know format"},
		"bad control":        {"kit({connect(){ device.controls([{key: 'a', type: 'dial', label: 'A'}]) }})", "needs a type"},
		"uses the link":      {"kit({async connect(){ await link.send('x') }})", "try-out"},
		"never ends":         {"kit({connect(){ for (;;) {} }})", "stuck"},
		"never ends quietly": {"kit({async connect(){ for (;;) await null }})", "stuck"},
		"too much memory":    {"kit({connect(){ const a = []; for (;;) a.push('x'.repeat(1e6) + a.length) }})", "memory"},
		"moves, can't stop":  {"kit({connect(){}, move(){}})", "stop()"},
		"moves nowhere":      {"kit({connect(){}, move(){}, stop(){}})", "device.axes"},
		"too many messages":  {"kit({connect(){ for (;;) device.note('x') }})", "messages"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, err := Try(me(), c[0])
			if err == nil {
				s.Close()
			}
			if err == nil || !strings.Contains(err.Error(), c[1]) {
				t.Errorf("got %v", err)
			}
		})
	}
}

func TestTryingOne(t *testing.T) {
	s, err := Try(me(), `let on = false; kit({
		connect() { device.controls([{key: 'speed', type: 'range', label: 'Speed', min: 0, max: 10, value: 3}]); device.battery(80); },
		set(key, value) { device.show({[key]: value}); },
		async record(yes) { await sleep(20); device.recording(yes); },
	})`)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if st := s.State(); st.Status != "ready" || st.Values["speed"] != 3.0 || *st.Battery != 80 || strings.Join(st.Can, " ") != "connect set record" {
		t.Errorf("%+v", st)
	}
	if err := s.Do("set", map[string]any{"key": "speed", "value": 7}); err != nil || s.State().Values["speed"] != 7.0 {
		t.Error(err, s.State().Values)
	}
	if err := s.Do("record", map[string]any{"on": true}); err != nil || !s.State().Recording {
		t.Error(err)
	}
	if s.Do("stop", nil) == nil || s.Do("code", nil) == nil {
		t.Error("did what it can't")
	}
}

func TestEndsWithItsHost(t *testing.T) {
	in, w := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Run(in, io.Discard) }()
	io.WriteString(w, `{"code":"kit({connect(){ setInterval(() => {}, 5) }})"}`+"\n"+`{"do":"connect"}`+"\n")
	w.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("it went on alone")
	}
}
