package main

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCPUModel(t *testing.T) {
	x86 := "processor\t: 0\nvendor_id\t: GenuineIntel\nmodel name\t: Intel(R) Xeon(R)  CPU E5-2680 v4 @ 2.40GHz\n\nprocessor\t: 1\nmodel name\t: Intel(R) Xeon(R)  CPU E5-2680 v4 @ 2.40GHz\n"
	if got := cpuModel(x86); got != "Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz" {
		t.Errorf("x86: %q", got)
	}
	arm := "processor\t: 0\nBogoMIPS\t: 108.00\nCPU part\t: 0xd03\n\nHardware\t: BCM2835\nModel\t\t: Raspberry Pi Zero 2 W Rev 1.0\n"
	if got := cpuModel(arm); got != "Raspberry Pi Zero 2 W Rev 1.0" {
		t.Errorf("arm: %q", got)
	}
	if got := cpuModel(""); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestMachineModelAndBattery(t *testing.T) {
	root := t.TempDir()
	write := func(p, v string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sys/class/dmi/id/sys_vendor", "LENOVO\n")
	write("sys/class/dmi/id/product_name", "ThinkPad X1\n")
	if got := machineModel(root); got != "LENOVO ThinkPad X1" {
		t.Errorf("dmi: %q", got)
	}
	write("sys/firmware/devicetree/base/model", "Raspberry Pi Compute Module 0\x00")
	if got := machineModel(root); got != "Raspberry Pi Compute Module 0" {
		t.Errorf("device tree: %q", got)
	}

	// the charger comes first in the listing; the battery is still found
	ps := filepath.Join(root, "ps")
	write("ps/AC/type", "Mains\n")
	write("ps/BAT0/type", "Battery\n")
	write("ps/BAT0/capacity", "81\n")
	if got := firstBattery(ps); got != filepath.Join(ps, "BAT0")+"/" {
		t.Errorf("battery: %q", got)
	}
	if got := firstBattery(filepath.Join(root, "none")); got != "" {
		t.Errorf("no power supplies: %q", got)
	}
}

func TestUsableAddrsIncludesIPv6(t *testing.T) {
	ip := net.ParseIP
	got := usableAddrs([]ifaceIP{
		{"eth0", ip("2001:db8::10")},
		{"eth0", ip("fe80::1")},
		{"wlan0", ip("192.168.1.5")},
		{"wg0", ip("fd00::2")},
		{"eth0", ip("ff02::1")},
	})
	want := []ifaceAddr{{"wlan0", "192.168.1.5"}, {"eth0", "2001:db8::10"}, {"wg0", "fd00::2"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("addrs = %v, want %v", got, want)
	}
	// an IPv6-only machine is reachable, not offline
	if got := usableAddrs([]ifaceIP{{"eth0", ip("2001:db8::10")}}); len(got) != 1 {
		t.Fatalf("IPv6-only addrs = %v", got)
	}
	if got := usableAddrs(nil); got == nil {
		t.Fatal("no addresses must be [], not null")
	}
}

// A machine reached over link-local IPv6 only is connected: its hardware
// interface is listed with that address; a virtual one with nothing else is not.
func TestConnectedIfacesLinkLocalOnly(t *testing.T) {
	sys := t.TempDir()
	writeFile(t, filepath.Join(sys, "eth0", "device", "uevent"), "")
	writeFile(t, filepath.Join(sys, "wlan0", "device", "uevent"), "")
	writeFile(t, filepath.Join(sys, "wlan0", "wireless", "x"), "")
	ip := net.ParseIP
	got := connectedIfaces([]ifaceInfo{
		{name: "eth0", running: true, ips: []net.IP{ip("fe80::1")}},
		{name: "veth12", running: true, ips: []net.IP{ip("fe80::2")}},
		{name: "wlan0", running: false, ips: []net.IP{ip("fe80::3")}},
		{name: "wg0", running: true, ips: []net.IP{ip("10.0.0.2"), ip("fe80::4")}},
	}, sys)
	want := []netIface{
		{Name: "eth0", Addrs: []string{"fe80::1%eth0"}, LinkLocalOnly: true},
		{Name: "wg0", Addrs: []string{"10.0.0.2", "fe80::4%wg0"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ifaces = %+v, want %+v", got, want)
	}
	if got := connectedIfaces(nil, sys); got == nil {
		t.Fatal("no interfaces must be [], not null")
	}
}
