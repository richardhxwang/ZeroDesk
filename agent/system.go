package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type sysInfo struct {
	Hostname   string            `json:"hostname"`
	OS         string            `json:"os"`
	Kernel     string            `json:"kernel"`
	Model      string            `json:"model,omitempty"` // the computer, from the device tree or DMI
	CPU        string            `json:"cpu,omitempty"`   // processor name, from /proc/cpuinfo
	Cores      int               `json:"cores"`
	UptimeSec  int64             `json:"uptimeSec"`
	Load       [3]float64        `json:"load"`
	MemTotalMB int64             `json:"memTotalMB"`
	MemAvailMB int64             `json:"memAvailMB"`
	DiskTotal  uint64            `json:"diskTotal"`
	DiskFree   uint64            `json:"diskFree"`
	TempC      float64           `json:"tempC"`
	Battery    map[string]string `json:"battery,omitempty"`
	Addrs      []ifaceAddr       `json:"addrs"`
	Time       time.Time         `json:"time"`
}

type ifaceAddr struct {
	Iface string `json:"iface"`
	Addr  string `json:"addr"`
}

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func handleSys(w http.ResponseWriter, r *http.Request) {
	var s sysInfo
	s.Hostname, _ = os.Hostname()
	s.Time = time.Now()
	s.Kernel = readTrim("/proc/sys/kernel/osrelease")
	if f, err := os.Open("/etc/os-release"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
				s.OS = strings.Trim(v, `"`)
			}
		}
		f.Close()
	}
	if up := strings.Fields(readTrim("/proc/uptime")); len(up) > 0 {
		f, _ := strconv.ParseFloat(up[0], 64)
		s.UptimeSec = int64(f)
	}
	if l := strings.Fields(readTrim("/proc/loadavg")); len(l) >= 3 {
		for i := 0; i < 3; i++ {
			s.Load[i], _ = strconv.ParseFloat(l[i], 64)
		}
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fs := strings.Fields(sc.Text())
			if len(fs) < 2 {
				continue
			}
			kb, _ := strconv.ParseInt(fs[1], 10, 64)
			switch fs[0] {
			case "MemTotal:":
				s.MemTotalMB = kb / 1024
			case "MemAvailable:":
				s.MemAvailMB = kb / 1024
			}
		}
		f.Close()
	}
	var st syscall.Statfs_t
	if syscall.Statfs("/", &st) == nil {
		s.DiskTotal = st.Blocks * uint64(st.Bsize)
		s.DiskFree = st.Bavail * uint64(st.Bsize)
	}
	if t, err := strconv.ParseFloat(readTrim("/sys/class/thermal/thermal_zone0/temp"), 64); err == nil {
		s.TempC = t / 1000
	}
	s.Model = machineModel("/")
	s.CPU = cpuModel(readTrim("/proc/cpuinfo"))
	s.Cores = runtime.NumCPU()
	if base := firstBattery("/sys/class/power_supply"); base != "" {
		s.Battery = map[string]string{}
		for _, k := range []string{"capacity", "status", "voltage_now", "current_now", "time_to_empty_now"} {
			if v := readTrim(base + k); v != "" {
				s.Battery[k] = v
			}
		}
	}
	var found []ifaceIP
	if ifs, err := net.Interfaces(); err == nil {
		for _, i := range ifs {
			if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
				continue
			}
			addrs, _ := i.Addrs()
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok {
					found = append(found, ifaceIP{i.Name, ipn.IP})
				}
			}
		}
	}
	s.Addrs = usableAddrs(found)
	writeJSON(w, http.StatusOK, s)
}

type ifaceIP struct {
	iface string
	ip    net.IP
}

// usableAddrs lists the addresses another machine can reach this one at:
// every IPv4 address first (the UI shows addrs[0]), then global and unique
// local IPv6 addresses, so an IPv6-only machine is not shown as offline.
// Link-local IPv6 (fe80::/10) needs a zone and is left out. Never nil: an
// empty list means no network, not "not loaded".
func usableAddrs(found []ifaceIP) []ifaceAddr {
	v4, v6 := []ifaceAddr{}, []ifaceAddr{}
	for _, f := range found {
		switch {
		case f.ip.To4() != nil:
			v4 = append(v4, ifaceAddr{f.iface, f.ip.String()})
		case f.ip.IsGlobalUnicast(): // global and ULA (fc00::/7); not link-local, loopback or multicast
			v6 = append(v6, ifaceAddr{f.iface, f.ip.String()})
		}
	}
	return append(v4, v6...)
}

// handleDebInstall installs a .deb as administrator (privileged.go) with
// apt, which also installs the packages it depends on, and streams the output.
func handleDebInstall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path     string `json:"path"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	p, err := cleanPath(body.Path)
	if err != nil || !strings.HasSuffix(p, ".deb") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path must be an absolute .deb file"})
		return
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	err = withAdmin(ctx, body.Password, func() error {
		newLineStream(w).run(ctx, installCmd(ctx, p))
		return nil
	})
	writeAdminError(w, err, nil)
}

// firstBattery returns the first battery among the power supplies (a laptop
// lists its charger too, often first), with a trailing slash, or "".
func firstBattery(dir string) string {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		base := filepath.Join(dir, e.Name()) + "/"
		if t := readTrim(base + "type"); t == "Battery" || (t == "" && readTrim(base+"capacity") != "") {
			return base
		}
	}
	return ""
}

// machineModel names the computer: the device tree's model on ARM boards
// ("Raspberry Pi Compute Module 0"), otherwise the DMI product name.
func machineModel(root string) string {
	if m := strings.TrimRight(readTrim(filepath.Join(root, "sys/firmware/devicetree/base/model")), "\x00"); m != "" {
		return m
	}
	vendor := readTrim(filepath.Join(root, "sys/class/dmi/id/sys_vendor"))
	product := readTrim(filepath.Join(root, "sys/class/dmi/id/product_name"))
	for _, junk := range []string{"To Be Filled By O.E.M.", "System Product Name", "Default string"} {
		if product == junk {
			product = ""
		}
		if vendor == junk {
			vendor = ""
		}
	}
	if product == "" || strings.HasPrefix(product, vendor) {
		return product
	}
	return strings.TrimSpace(vendor + " " + product)
}

// cpuModel reads the processor's name from /proc/cpuinfo: "model name" on
// x86, "Model" or "Hardware" on ARM boards.
func cpuModel(cpuinfo string) string {
	found := map[string]string{}
	for _, line := range strings.Split(cpuinfo, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if _, seen := found[k]; !seen && v != "" {
			found[k] = v
		}
	}
	for _, k := range []string{"model name", "Model", "Hardware", "cpu model"} {
		if v := found[k]; v != "" {
			return strings.Join(strings.Fields(v), " ")
		}
	}
	return ""
}
