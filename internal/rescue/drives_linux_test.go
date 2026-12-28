package rescue

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyWhatCanBeUnpluggedIsOffered(t *testing.T) {
	dir := t.TempDir()
	write := func(path, s string) {
		path = filepath.Join(dir, path)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(s+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	disk := func(name, removable, partition, size string) {
		write("sys/"+name+"/removable", removable)
		write("sys/"+name+"/size", size)
		if partition != "" {
			write("sys/"+name+"/"+partition+"/partition", "1")
			write("sys/"+name+"/"+partition+"/size", size)
		}
	}
	disk("mmcblk0", "0", "mmcblk0p2", "60000000") // what the Pi runs from
	disk("sda", "1", "sda1", "625000000")
	disk("sdb", "1", "", "250000000") // a card with nothing readable on it
	disk("sdc", "1", "", "0")         // a reader with no card in it
	disk("sdd", "1", "sdd1", "60000000")
	write("mounts", "/dev/mmcblk0p2 / ext4 rw 0 0\n/dev/sda1 /media/pi/SONY\\040A7 exfat rw 0 0\n/dev/sdd1 / ext4 rw 0 0")
	got := drivesIn(filepath.Join(dir, "sys"), filepath.Join(dir, "mounts"))
	want := []Drive{{ID: "sda1", Name: "SONY A7", Place: "/media/pi/SONY A7", Size: 320_000_000_000, Opens: true}, {ID: "sdb", Size: 128_000_000_000}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("%+v", got)
	}
}
