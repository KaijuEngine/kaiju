package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func iosDevice(preferred string) (string, error) {
	raw, err := exec.Command("xcrun", "xcdevice", "list", "--timeout", "5").Output()
	if err != nil {
		return "", fmt.Errorf("list Xcode devices: %w", err)
	}
	return selectIOSDevice(raw, strings.TrimSpace(preferred))
}

func selectIOSDevice(raw []byte, preferred string) (string, error) {
	var devices []struct {
		Name, Identifier, Platform    string
		Available, Simulator, Ignored bool
	}
	if err := json.Unmarshal(raw, &devices); err != nil {
		return "", fmt.Errorf("read Xcode device list: %w", err)
	}
	var id string
	for _, d := range devices {
		if d.Platform != "com.apple.platform.iphoneos" || d.Simulator || d.Ignored || !d.Available || d.Identifier == "" {
			continue
		}
		if preferred != "" && d.Identifier != preferred && d.Name != preferred {
			continue
		}
		if id != "" {
			return "", errors.New("multiple iOS devices available. Select a device by UDID in Settings → Editor → Build tools")
		}
		id = d.Identifier
	}
	if id == "" {
		return "", errors.New("no matching iOS device. Pair and unlock an iPhone or iPad, enable Developer Mode and check the device in Settings → Editor → Build tools")
	}
	return id, nil
}

// Resolve "booted" once so that install and launch target the same simulator
// even if several runtimes (e.g. watchOS and iOS) are running.
func iosSimulator() (string, error) {
	raw, err := exec.Command("xcrun", "simctl", "list", "devices", "booted", "--json").Output()
	if err != nil {
		return "", fmt.Errorf("list running simulators: %w", err)
	}
	var list struct {
		Devices map[string][]struct{ UDID string }
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return "", fmt.Errorf("read running simulators: %w", err)
	}
	var id string
	for runtime, devices := range list.Devices {
		if !strings.HasPrefix(runtime, "com.apple.CoreSimulator.SimRuntime.iOS-") {
			continue
		}
		for _, d := range devices {
			if id != "" {
				return "", errors.New("keep only one iPhone or iPad simulator running and retry")
			}
			id = d.UDID
		}
	}
	if id == "" {
		return "", errors.New("start an iPhone or iPad in Simulator and retry")
	}
	return id, nil
}

// Keep the app and bundle ID together across Retry Run.
func (r IOSBuildResult) Deploy() error {
	if r.Simulator {
		id, err := iosSimulator()
		if err != nil {
			return err
		}
		if err := iosCommand(exec.Command("xcrun", "simctl", "install", id, r.Executable)); err != nil {
			return fmt.Errorf("install in Simulator: %w", err)
		}
		return iosCommand(exec.Command("xcrun", "simctl", "launch", "--terminate-running-process", id, r.Bundle))
	}
	if r.Device == "" {
		return errors.New("no iOS device selected")
	}
	if err := iosCommand(exec.Command("xcrun", "devicectl", "device", "install", "app", "--device", r.Device, r.Executable)); err != nil {
		return fmt.Errorf("install on the paired device: %w", err)
	}
	err := iosCommand(exec.Command("xcrun", "devicectl", "device", "process", "launch", "--device", r.Device, "--terminate-existing", r.Bundle))
	if err != nil && strings.Contains(err.Error(), "BSErrorCodeDescription = Locked") {
		return fmt.Errorf("unlock the iPhone or iPad and retry Run: %w", err)
	}
	return err
}
