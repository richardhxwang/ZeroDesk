package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func stubCFCLI(t *testing.T, installed func() bool, plan cfInstallPlan, install func(context.Context, cfPrepared) error) {
	t.Helper()
	oi, op, opp, oin := cfCLIInstalled, cfInstallPlanFor, cfCLIPrepare, cfCLIInstall
	t.Cleanup(func() { cfCLIInstalled, cfInstallPlanFor, cfCLIPrepare, cfCLIInstall = oi, op, opp, oin })
	cfCLIInstalled = installed
	cfInstallPlanFor = func() cfInstallPlan { return plan }
	cfCLIPrepare = func(_ context.Context, p cfInstallPlan) (cfPrepared, error) { return cfPrepared{plan: p}, nil }
	cfCLIInstall = install
}

func TestInstallCloudflaredCLI(t *testing.T) {
	var buf bytes.Buffer
	if rc := runInstallCloudflared(&buf, 1000); rc != 3 {
		t.Fatalf("not root: rc %d", rc)
	}

	stubCFCLI(t, func() bool { return true }, cfInstallPlan{kind: "apt"}, func(context.Context, cfPrepared) error {
		t.Fatal("installs although cloudflared is there")
		return nil
	})
	if rc := runInstallCloudflared(&buf, 0); rc != 0 {
		t.Fatalf("already installed: rc %d", rc)
	}

	stubCFCLI(t, func() bool { return false }, cfInstallPlan{}, nil)
	buf.Reset()
	if rc := runInstallCloudflared(&buf, 0); rc != 2 || !strings.Contains(buf.String(), "not offered") {
		t.Fatalf("unsupported: rc %d %q", rc, buf.String())
	}

	// the install's steps run through `sudo -n …`; as root that must work
	// without sudo itself
	done := false
	stubCFCLI(t, func() bool { return done }, cfInstallPlan{kind: "apt"}, func(ctx context.Context, _ cfPrepared) error {
		out, err := exec.CommandContext(ctx, "sudo", "-n", "echo", "ran").Output()
		if err != nil || strings.TrimSpace(string(out)) != "ran" {
			return errors.New("the sudo stand-in did not run the command")
		}
		done = true
		return nil
	})
	buf.Reset()
	if rc := runInstallCloudflared(&buf, 0); rc != 0 {
		t.Fatalf("install: rc %d %q", rc, buf.String())
	}

	stubCFCLI(t, func() bool { return false }, cfInstallPlan{kind: "apt"}, func(context.Context, cfPrepared) error {
		return &connError{cfErrInstall, "apt-get: no network"}
	})
	buf.Reset()
	if rc := runInstallCloudflared(&buf, 0); rc != 1 || !strings.Contains(buf.String(), "no network") {
		t.Fatalf("failed install: rc %d %q", rc, buf.String())
	}
	stubCFCLI(t, func() bool { return false }, cfInstallPlan{kind: "apt"}, func(context.Context, cfPrepared) error { return nil })
	buf.Reset()
	if rc := runInstallCloudflared(&buf, 0); rc != 1 || !strings.Contains(buf.String(), "not on the PATH") {
		t.Fatalf("installed but missing: rc %d %q", rc, buf.String())
	}
}
