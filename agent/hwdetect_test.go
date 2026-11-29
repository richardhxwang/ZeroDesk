//go:build unix

package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// fakeAsound gives the test a sound card that can record.
func fakeAsound(t *testing.T) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pcm")
	writeFile(t, p, "00-00: ALC257 Analog : ALC257 Analog : playback 1 : capture 1\n")
	old := asoundPCM
	asoundPCM = p
	t.Cleanup(func() { asoundPCM = old })
}

// A PC with a capture device but without arecord cannot record: the window
// must not be offered, and starting says why.
func TestMicrophoneNeedsArecord(t *testing.T) {
	asGeneric(t)
	fakeAsound(t)
	fakeBin(t, nil)
	t.Setenv("HOME", t.TempDir())
	s := &server{fbPath: filepath.Join(t.TempDir(), "fb0"), keys: newKeyInjector("tca8418")}
	if s.capabilities().Capabilities["microphone"] {
		t.Fatal("microphone offered without arecord")
	}
	if err := (&recorder{}).start(); !errors.Is(err, errNoArecord) {
		t.Fatalf("start = %v, want errNoArecord", err)
	}
	if ents, _ := os.ReadDir(recordingsDir()); len(ents) != 0 {
		t.Fatalf("recording files left: %v", ents)
	}

	fakeBin(t, map[string]string{"arecord": "exit 0"})
	if !s.capabilities().Capabilities["microphone"] {
		t.Fatal("microphone not offered with arecord and a capture device")
	}
	if dev, err := microphone(); err != nil || dev != "plughw:0,0" {
		t.Fatalf("microphone = %q, %v", dev, err)
	}
}

// fakeV4L2 builds /sys/class/video4linux with one node bound to driver.
func fakeV4L2(t *testing.T, name, driver string) {
	t.Helper()
	root := t.TempDir()
	drv := filepath.Join(root, "drivers", driver)
	if err := os.MkdirAll(drv, 0o755); err != nil {
		t.Fatal(err)
	}
	node := filepath.Join(root, "class", "video0")
	writeFile(t, filepath.Join(node, "name"), name+"\n")
	writeFile(t, filepath.Join(node, "index"), "0\n")
	if err := os.MkdirAll(filepath.Join(node, "device"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(drv, filepath.Join(node, "device", "driver")); err != nil {
		t.Fatal(err)
	}
	old := camV4L2Dir
	camV4L2Dir = filepath.Join(root, "class")
	t.Cleanup(func() { camV4L2Dir = old })
}

func camStateSource(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	stop := hwCamera(mux)
	t.Cleanup(stop)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/state", nil))
	var st camState
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	return st.Source
}

// A PC with only a USB webcam lists the app and starts on that webcam, not on
// the Raspberry Pi CSI path it does not have.
func TestCameraUSBOnlyPC(t *testing.T) {
	asGeneric(t)
	t.Setenv("HOME", t.TempDir())
	fakeV4L2(t, "Integrated Camera", "uvcvideo")
	fakeBin(t, map[string]string{"ffmpeg": "exit 0"})
	if !requirementMet("camera") {
		t.Fatal("camera requirement unmet with a UVC camera and ffmpeg")
	}
	if src := camStateSource(t); src != "usb" {
		t.Fatalf("camera starts on %q, want usb", src)
	}
	// without ffmpeg the USB camera cannot be driven
	fakeBin(t, nil)
	if requirementMet("camera") {
		t.Fatal("camera requirement met without ffmpeg")
	}
}

// Video nodes that are not cameras (codecs, ISPs) do not make a camera.
func TestCameraIgnoresNonCameraNodes(t *testing.T) {
	asGeneric(t)
	fakeV4L2(t, "bcm2835-codec-decode", "bcm2835-codec")
	fakeBin(t, map[string]string{"ffmpeg": "exit 0", "rpicam-vid": "exit 0", "rpicam-still": "exit 0"})
	if requirementMet("camera") {
		t.Fatal("a codec node counted as a camera")
	}
}

func TestCameraCSIOnPi(t *testing.T) {
	asGeneric(t)
	t.Setenv("HOME", t.TempDir())
	fakeV4L2(t, "rp1-cfe", "rp1-cfe")
	fakeBin(t, map[string]string{"rpicam-vid": "exit 0", "rpicam-still": "exit 0"})
	if !requirementMet("camera") {
		t.Fatal("CSI camera with rpicam-apps not detected")
	}
	if src := camStateSource(t); src != "csi" {
		t.Fatalf("camera starts on %q, want csi", src)
	}
}
