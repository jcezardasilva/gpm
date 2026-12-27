// gpm-probe lists connected game controllers and, with -watch, prints
// connect/disconnect events. With -steam it prints the Steam mapping GPM
// would write for each HID controller (read-only). Diagnostic tool; no GUI.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"gpm/internal/devices"
	"gpm/internal/hid"
	"gpm/internal/profiles"
	"gpm/internal/steam"
	"gpm/internal/tester"
)

// steamPreview prints, without writing anything, the SDL line GPM would
// store in Steam for each HID controller, using its saved GPM profile.
func steamPreview(list []devices.Device) {
	store, err := profiles.Open(filepath.Join(os.Getenv("APPDATA"), "GPM", "profiles.json"))
	if err != nil {
		fmt.Println("profiles:", err)
		return
	}
	dir, dirErr := steam.FindDir()
	fmt.Println("== steam dir:", dir, dirErr, "running:", steam.RunningPID() != 0)
	for _, d := range list {
		if d.API != devices.APIHID {
			continue
		}
		l, err := hid.ReadLayout(d.ID)
		if err != nil {
			fmt.Println(d.Name, "layout:", err)
			continue
		}
		fmt.Printf("-- %s  buttons=%v axes=%v hat=%v\n", d.Name, l.Buttons, l.Axes, l.Hat)
		p, found := store.Resolve(d.ProfileKey(), d.ModelKey())
		fmt.Printf("   profile found=%v map=%v invertY=%v\n", found, p.ButtonMap, p.InvertY)
		vid, _ := strconv.ParseUint(d.VID, 16, 16)
		pid, _ := strconv.ParseUint(d.PID, 16, 16)
		m, err := steam.BuildMapping(steam.Controller{VID: uint16(vid), PID: uint16(pid), Name: d.Name,
			Buttons: l.Buttons, Axes: l.Axes, Hat: l.Hat}, p.ButtonMap, p.InvertY)
		if err != nil {
			fmt.Println("   mapping:", err)
			continue
		}
		fmt.Println("   line:", m.Line)
		fmt.Println("   warnings:", m.Warnings)
		if dir != "" {
			cur, ok := steam.ReadBinding(dir, m.GUID)
			fmt.Println("   in steam now:", ok, cur)
		}
	}
}

func readLive(d devices.Device, dur time.Duration) {
	fmt.Printf("reading %s for %s — move sticks / press buttons\n", d.Name, dur)
	sink := tester.Sink{
		OnState: func(s tester.State) { fmt.Printf("buttons=%v hat=%d axes=%v\n", s.Buttons, s.Hat, round(s.Axes)) },
		OnError: func(err error) { fmt.Println("error:", err) },
	}
	var sess *tester.Session
	var err error
	if d.API == devices.APIXInput {
		sess, err = tester.StartXInput(d.ID, -1, sink)
	} else {
		sess, err = tester.StartHID(d.ID, sink)
	}
	if err != nil {
		fmt.Println("start:", err)
		return
	}
	time.Sleep(dur)
	sess.Stop()
	fmt.Println("stopped cleanly")
}

func round(m map[string]float64) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = fmt.Sprintf("%.2f", v)
	}
	return out
}

func main() {
	watch := flag.Bool("watch", false, "keep running and print changes")
	read := flag.Duration("read", 0, "read live input from the first controller for this long (e.g. 5s)")
	steamFlag := flag.Bool("steam", false, "print the Steam mapping GPM would write (read-only)")
	flag.Parse()

	list, err := devices.Enumerate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "enumerate:", err)
		os.Exit(1)
	}
	print("present", list)
	if *steamFlag {
		steamPreview(list)
	}
	if *read > 0 && len(list) > 0 {
		readLive(list[0], *read)
	}
	if !*watch {
		return
	}

	w := devices.NewWatcher(func(ch devices.Change) {
		print("connected", ch.Added)
		print("disconnected", ch.Removed)
	})
	if err := w.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "watch:", err)
		os.Exit(1)
	}
	defer w.Stop()
	fmt.Println("watching… connect or disconnect a controller (Ctrl+C to quit)")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
}

func print(label string, list []devices.Device) {
	if len(list) == 0 && label != "present" {
		return
	}
	fmt.Printf("== %s (%d)\n", label, len(list))
	for _, d := range list {
		b, _ := json.MarshalIndent(struct {
			devices.Device
			Key string `json:"profileKey"`
		}{d, d.ProfileKey()}, "", "  ")
		fmt.Println(string(b))
	}
}
