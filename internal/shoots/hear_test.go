package shoots

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The test's own program stands in for PiPrompter's: what it says is in HEARS.
func TestMain(m *testing.M) {
	if said, ok := os.LookupEnv("HEARS"); ok {
		fmt.Println(said)
		if os.Getenv("STAYS") != "" {
			time.Sleep(time.Minute)
		}
		return
	}
	os.Exit(m.Run())
}

func TestHearing(t *testing.T) {
	h := &Hearing{Dir: t.TempDir()}
	file := filepath.Join(t.TempDir(), "voice.wav")
	os.WriteFile(file, []byte("sound"), 0o644)
	self := []string{os.Args[0]}
	listen := func(says string) {
		t.Helper()
		t.Setenv("HEARS", says)
		done, err := h.Listen(self, file)
		if err != nil {
			t.Fatal(err)
		}
		<-done
	}

	listen("not json\n{\"seconds\":9}\n{\"words\":[[\"hello\",1,2,1],[\" \",2,3,1],[7,8]]}")
	if _, ok := h.Heard(file); ok {
		t.Error("half a file was kept")
	}
	if h.Wrong(file) == "" || h.Wrong(file) != "" {
		t.Error("what went wrong is said once")
	}
	listen("{\"words\":[[\"hello\",1,2,1],[\" \",2,3,1],[7,8]]}\n{\"done\":true}")
	lines, ok := h.Heard(file)
	if !ok || len(lines) != 1 || lines[0].Text != "hello" || lines[0].End != 2 || !lines[0].Heard || h.Wrong(file) != "" {
		t.Error(lines, ok)
	}
	os.WriteFile(file, []byte("another sound"), 0o644)
	if _, ok := h.Heard(file); ok {
		t.Error("the file has changed since")
	}
	if _, err := h.Listen(self, file+" gone"); err == nil {
		t.Error("a file that isn't there")
	}
}

func TestHearingIsStoppedWithStudio(t *testing.T) {
	h := &Hearing{Dir: t.TempDir()}
	file, other := filepath.Join(h.Dir, "a.wav"), filepath.Join(h.Dir, "b.wav")
	os.WriteFile(file, nil, 0o644)
	os.WriteFile(other, nil, 0o644)
	t.Setenv("HEARS", `{"seconds":100,"at":25}`)
	t.Setenv("STAYS", "1")
	done, err := h.Listen([]string{os.Args[0]}, file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Listen([]string{os.Args[0]}, other); err != ErrHearing {
		t.Error("two at once:", err)
	}
	for i := 0; ; i++ {
		if name, part := h.Now(); name == file && part == 0.25 {
			break
		} else if i > 500 {
			t.Fatal(name, part)
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.Close()
	select {
	case <-done:
	default:
		t.Error("it is still listening")
	}
}
