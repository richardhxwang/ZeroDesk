package main

import (
	"os"
	"path/filepath"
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
