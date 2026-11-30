package core

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/metacubex/mihomo/listener"
)

// savedCoreBootOps keeps the boot sequence testable without opening listeners.
type savedCoreBootOps struct {
	init     func(*InitParams) error
	validate func(string) error
	setup    func(*SetupParams) error
	start    func()
	shutdown func()
}

func bootSavedCore(dataDir string, ops savedCoreBootOps) error {
	configPath := filepath.Join(dataDir, "config.yaml")
	info, err := os.Stat(configPath)
	if err != nil {
		return fmt.Errorf("saved config unavailable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("saved config must be a non-empty regular file")
	}
	if err := ops.init(&InitParams{HomeDir: dataDir, Version: 0}); err != nil {
		return fmt.Errorf("core init: %w", err)
	}
	// Setup normally falls back to a default config when parsing fails. Validate
	// first so a damaged saved config never starts that fallback at boot.
	if err := ops.validate(configPath); err != nil {
		ops.shutdown()
		return fmt.Errorf("saved config rejected: %w", err)
	}
	if err := ops.setup(&SetupParams{SelectedMap: map[string]string{}}); err != nil {
		ops.shutdown()
		return fmt.Errorf("saved config setup: %w", err)
	}
	ops.start()
	return nil
}

// Called once before serving the dashboard. Stopping the core from the UI stays
// effective until another explicit start or a process restart.
func startSavedCoreAtBoot() {
	enabled, _ := strconv.ParseBool(os.Getenv("FLCLASH_AUTO_START"))
	if !enabled {
		return
	}
	err := bootSavedCore(webDataDir, savedCoreBootOps{
		init: handleInit,
		validate: func(path string) error {
			_, err := loadConfig(path)
			return err
		},
		setup:    handleSetupConfig,
		start:    handleStartListener,
		shutdown: handleShutdown,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[FlClash-web] Core autostart skipped: %v; dashboard remains available\n", err)
		return
	}
	webStartTimeMs.Store(time.Now().UnixMilli())
	checked, err := checkSavedCoreListeners()
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "[FlClash-web] Core autostart listener check failed: %v; dashboard remains available\n", err)
	case !checked:
		fmt.Fprintln(os.Stderr, "[FlClash-web] Saved proxy core start requested; no standard proxy ports configured to check")
	default:
		fmt.Fprintln(os.Stderr, "[FlClash-web] Saved proxy core started; configured standard TCP proxy ports are listening")
	}
}

func checkSavedCoreListeners() (bool, error) {
	configMu.Lock()
	if currentConfig == nil || currentConfig.General == nil {
		configMu.Unlock()
		return false, fmt.Errorf("no active core configuration")
	}
	inbound := currentConfig.General.Inbound
	active := *listener.GetPorts()
	configMu.Unlock()

	var mixedProtocol string
	if inbound.MixedPort > 0 && active.MixedPort == 0 {
		mixedProtocol = "TCP"
	} else if inbound.MixedPort > 0 && active.MixedPort == inbound.MixedPort {
		// Mihomo can retain the mixed TCP listener reference after closing it
		// when binding the corresponding UDP port fails.
		host := "127.0.0.1"
		if inbound.AllowLan && inbound.BindAddress != "*" {
			host = strings.Trim(inbound.BindAddress, "[]")
			switch host {
			case "", "0.0.0.0":
				host = "127.0.0.1"
			case "::":
				host = "::1"
			}
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(active.MixedPort)), time.Second)
		if err != nil {
			active.MixedPort = 0
			if errors.Is(err, syscall.ECONNREFUSED) {
				mixedProtocol = "UDP"
			}
		} else {
			_ = conn.Close()
		}
	}
	checked, err := checkSavedCorePorts(listener.Ports{
		Port: inbound.Port, SocksPort: inbound.SocksPort, MixedPort: inbound.MixedPort,
		RedirPort: inbound.RedirPort, TProxyPort: inbound.TProxyPort,
	}, active)
	if issue, ok := err.(*corePortIssue); ok {
		switch issue.Kind {
		case "port":
			issue.Protocol = "TCP"
		case "mixed-port":
			issue.Protocol = mixedProtocol
		}
	}
	return checked, err
}

func checkSavedCorePorts(configured, active listener.Ports) (bool, error) {
	checked := false
	for _, port := range []struct {
		name       string
		configured int
		active     int
	}{
		{"port", configured.Port, active.Port},
		{"socks-port", configured.SocksPort, active.SocksPort},
		{"mixed-port", configured.MixedPort, active.MixedPort},
		{"redir-port", configured.RedirPort, active.RedirPort},
		{"tproxy-port", configured.TProxyPort, active.TProxyPort},
	} {
		if port.configured <= 0 {
			continue
		}
		if port.active != port.configured {
			return false, &corePortIssue{Kind: port.name, Port: port.configured}
		}
		checked = true
	}
	return checked, nil
}

type corePortIssue struct {
	Kind     string `json:"kind"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol,omitempty"`
}

func (issue *corePortIssue) Error() string {
	if issue.Protocol != "" {
		return fmt.Sprintf("%s %s %d is not listening", issue.Kind, issue.Protocol, issue.Port)
	}
	return fmt.Sprintf("%s %d is not listening", issue.Kind, issue.Port)
}
