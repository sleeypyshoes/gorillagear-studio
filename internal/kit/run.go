// Package kit runs the plug-ins that control cameras, lights, sliders and other devices.
//
// The code of such a plug-in runs in a program of its own (this one, started with --kit-run), in a JavaScript engine that has
// nothing: no files, no network, no Bluetooth, no other programs. All it can do is send messages to whoever started it. Multicam
// is that, and does what is asked only with the one device the person chose, in the way they agreed to. One that hangs, or takes
// too much memory, ends itself and nothing else.
package kit

import (
	"bufio"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

const (
	maxLine   = 8 << 20
	maxCode   = 1 << 20
	maxBytes  = 1 << 20         // in one message to or from the device
	stuck     = 3 * time.Second // one turn of the code may take this long
	memory    = 160 << 20       // what the whole program may use
	maxTimers = 200             //
	perSecond = 400             // messages to the host
	minWait   = 5 * time.Millisecond
)

//go:embed prelude.js
var prelude string

type runner struct {
	vm     *goja.Runtime
	handle goja.Callable
	turns  chan func()
	out    *bufio.Writer
	outMu  sync.Mutex
	ended  chan error
	once   sync.Once

	timers map[int64]*time.Timer
	timer  int64

	second time.Time
	said   int
}

// Run is the whole of --kit-run: messages in, one JSON object to a line, and messages out. The first holds the code.
func Run(in io.Reader, out io.Writer) error {
	debug.SetMemoryLimit(memory / 2)
	r := &runner{vm: goja.New(), turns: make(chan func(), 64), out: bufio.NewWriter(out), ended: make(chan error, 1), timers: map[int64]*time.Timer{}}
	r.vm.SetMaxCallStackSize(2000)
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 0, 64<<10), maxLine)
	if !lines.Scan() {
		return errors.New("nothing to run")
	}
	var first struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(lines.Bytes(), &first) != nil {
		return errors.New("the first message must hold the code")
	}
	go r.watchMemory()
	if err := r.load(first.Code); err != nil {
		r.fail(err)
		return err
	}
	go func() {
		for lines.Scan() {
			message := lines.Text()
			select {
			case r.turns <- func() { r.call(message) }:
			case <-r.ended:
				return
			}
		}
		r.end(nil) // the host has gone, and nothing goes on without it
	}()
	for {
		select {
		case turn := <-r.turns:
			if err := r.guarded(turn); err != nil {
				r.fail(err)
				return err
			}
		case err := <-r.ended:
			if err != nil {
				r.fail(err)
			}
			return err
		}
	}
}

func (r *runner) end(err error) { r.once.Do(func() { r.ended <- err; close(r.ended) }) }

func (r *runner) fail(err error) {
	line, _ := json.Marshal(map[string]string{"say": "failed", "error": err.Error()})
	r.write(string(line))
}

func (r *runner) write(line string) {
	r.outMu.Lock()
	defer r.outMu.Unlock()
	r.out.WriteString(line)
	r.out.WriteByte('\n')
	if r.out.Flush() != nil {
		r.end(errors.New("nobody is listening"))
	}
}

func (r *runner) watchMemory() {
	for range time.Tick(250 * time.Millisecond) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		if m.HeapAlloc > memory {
			err := errors.New("it used too much memory")
			r.vm.Interrupt(err)
			r.end(err)
			return
		}
	}
}

// guarded runs one turn of the code, and stops one that never ends.
func (r *runner) guarded(turn func()) (err error) {
	watch := time.AfterFunc(stuck, func() { r.vm.Interrupt(errors.New("it got stuck: one step took longer than 3 seconds")) })
	defer watch.Stop()
	// A search pattern that never ends can't be interrupted, but the program can end
	hung := time.AfterFunc(2*stuck, func() { os.Exit(3) })
	defer hung.Stop()
	defer func() {
		if p := recover(); p != nil {
			if e, ok := p.(error); ok {
				err = readable(e)
			} else {
				err = fmt.Errorf("%v", p)
			}
		}
	}()
	turn()
	return nil
}

func (r *runner) call(message string) {
	if _, err := r.handle(goja.Undefined(), r.vm.ToValue(message)); err != nil {
		panic(err)
	}
}

// readable is an error in words, with the line of the plug-in's own code.
func readable(err error) error {
	var stopped *goja.InterruptedError
	if errors.As(err, &stopped) {
		if why, ok := stopped.Value().(error); ok {
			return why
		}
	}
	var thrown *goja.Exception
	if errors.As(err, &thrown) {
		text := thrown.Value().String()
		for _, f := range thrown.Stack() {
			if f.SrcName() == codeName {
				return fmt.Errorf("%s (line %d)", text, f.Position().Line)
			}
		}
		return errors.New(text)
	}
	return errors.New(strings.TrimPrefix(err.Error(), "SyntaxError: "))
}

// Option is what the hub's program is started with to be the runner, and nothing more.
const Option = "--kit-run"

const codeName = "kit.js"

// Check reads the code without running it.
func Check(code string) error {
	if strings.TrimSpace(code) == "" {
		return errors.New("there is no code in it")
	}
	if len(code) > maxCode {
		return errors.New("its code is larger than 1 MB")
	}
	if _, err := goja.Compile(codeName, code, false); err != nil {
		return fmt.Errorf("its code has a mistake: %w", readable(err))
	}
	return nil
}

func (r *runner) load(code string) error {
	if err := Check(code); err != nil {
		return err
	}
	return r.guarded(func() {
		wrap, err := r.vm.RunScript("prelude.js", prelude)
		if err != nil {
			panic(err)
		}
		make, _ := goja.AssertFunction(wrap)
		text := r.vm.ToValue(func(b64 string) string { return string(decoded(b64)) }).(*goja.Object)
		text.Set("bytes", func(b64 string) goja.Value {
			made, err := r.vm.New(r.vm.Get("Uint8Array"), r.vm.ToValue(r.vm.NewArrayBuffer(decoded(b64))))
			if err != nil {
				panic(err)
			}
			return made
		})
		handle, err := make(goja.Undefined(), r.vm.ToValue(r.emit), r.vm.ToValue(r.later), r.vm.ToValue(r.cancel), text, r.vm.ToValue(r.toBytes))
		if err != nil {
			panic(err)
		}
		r.handle, _ = goja.AssertFunction(handle)
		if _, err := r.vm.RunScript(codeName, code); err != nil {
			panic(err)
		}
	})
}

func decoded(b64 string) []byte {
	data, _ := base64.StdEncoding.DecodeString(b64)
	return data
}

// toBytes takes words, a list of numbers or a typed array, and gives them as base64.
func (r *runner) toBytes(v goja.Value) string {
	var data []byte
	switch x := v.Export().(type) {
	case string:
		data = []byte(x)
	case []byte:
		data = x
	case goja.ArrayBuffer:
		data = x.Bytes()
	default:
		if goja.IsUndefined(v) || goja.IsNull(v) {
			break
		}
		o, n := v.ToObject(r.vm), int64(0)
		if l := o.Get("length"); l != nil {
			n = l.ToInteger()
		}
		if n > maxBytes {
			panic(r.vm.NewTypeError("that is more than 1 MB"))
		}
		for i := range n {
			b := o.Get(fmt.Sprint(i))
			if b == nil {
				panic(r.vm.NewTypeError("send words, a list of numbers from 0 to 255, or a Uint8Array"))
			}
			data = append(data, byte(b.ToInteger()))
		}
	}
	if len(data) > maxBytes {
		panic(r.vm.NewTypeError("that is more than 1 MB"))
	}
	return base64.StdEncoding.EncodeToString(data)
}

func (r *runner) emit(line string) {
	if now := time.Now(); now.Sub(r.second) > time.Second {
		r.second, r.said = now, 0
	}
	if r.said++; r.said > perSecond {
		panic(errors.New("it sent more than 400 messages in a second"))
	}
	r.write(line)
}

func (r *runner) later(fn goja.Callable, ms int64, again bool) int64 {
	if len(r.timers) >= maxTimers {
		panic(r.vm.NewTypeError("too many timers"))
	}
	wait := max(time.Duration(min(ms, 1<<31))*time.Millisecond, minWait)
	r.timer++
	id := r.timer
	var fire func()
	fire = func() {
		turn := func() {
			t, on := r.timers[id]
			if !on {
				return
			}
			if again {
				t.Reset(wait)
			} else {
				delete(r.timers, id)
			}
			if _, err := fn(goja.Undefined()); err != nil {
				panic(err)
			}
		}
		select {
		case r.turns <- turn:
		case <-r.ended:
		}
	}
	r.timers[id] = time.AfterFunc(wait, fire)
	return id
}

func (r *runner) cancel(id int64) {
	if t, on := r.timers[id]; on {
		t.Stop()
		delete(r.timers, id)
	}
}
