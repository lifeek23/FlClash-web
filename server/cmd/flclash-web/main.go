package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	server "flclash-web"
)

//go:embed all:web_dist
var embeddedWebDist embed.FS

var Version = "dev"

func defaultDataDir() string {
	if env := os.Getenv("FLCLASH_DATA_DIR"); env != "" {
		return env
	}
	if info, err := os.Stat("/data"); err == nil && info.IsDir() {
		return "/data"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "share", "flclash-web")
	}
	return "./flclash-data"
}

func defaultListenAddr() string {
	if env := os.Getenv("FLCLASH_WEB_LISTEN"); env != "" {
		return env
	}
	return "0.0.0.0:80"
}

// Flutter hashes bundled data filenames just like fonts. Recover the original
// geodata names for the native core, checking the build manifest before copying.
func readEmbeddedGeoData(webFS fs.FS, name string) []byte {
	if webFS == nil {
		return nil
	}
	var manifest struct {
		Version int `json:"version"`
		Assets  map[string]struct {
			SHA256 string `json:"sha256"`
		} `json:"assets"`
	}
	if raw, err := fs.ReadFile(webFS, "flclash-assets.json"); err == nil {
		_ = json.Unmarshal(raw, &manifest)
	}
	for _, root := range []string{"assets/assets/data/", "assets/data/"} {
		// Retain compatibility with custom, unhashed web directories.
		if data, err := fs.ReadFile(webFS, root+name); err == nil && len(data) > 0 {
			return data
		}
		if manifest.Version != 1 {
			continue
		}
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		var candidates []string
		for assetPath, entry := range manifest.Assets {
			if len(entry.SHA256) != sha256.Size*2 {
				continue
			}
			if _, err := hex.DecodeString(entry.SHA256); err != nil {
				continue
			}
			if assetPath == root+stem+"."+entry.SHA256[:8]+ext {
				candidates = append(candidates, assetPath)
			}
		}
		sort.Strings(candidates)
		for _, assetPath := range candidates {
			data, err := fs.ReadFile(webFS, assetPath)
			if err != nil || len(data) == 0 {
				continue
			}
			digest := sha256.Sum256(data)
			if hex.EncodeToString(digest[:]) == manifest.Assets[assetPath].SHA256 {
				return data
			}
		}
	}
	return nil
}

func seedGeoDataFiles(dataDir string, webFS fs.FS) {
	geoFiles := []string{"GEOIP.metadb", "ASN.mmdb", "GEOIP.dat", "GEOSITE.dat"}
	for _, name := range geoFiles {
		dst := filepath.Join(dataDir, name)
		if info, err := os.Stat(dst); err == nil && info.Size() > 0 {
			continue
		}
		sysPath := filepath.Join("/usr/share/flclash", name)
		if data, err := os.ReadFile(sysPath); err == nil && len(data) > 0 {
			_ = os.WriteFile(dst, data, 0o644)
			continue
		}
		// Check embedded Flutter Web assets, including content-hashed names.
		if data := readEmbeddedGeoData(webFS, name); len(data) > 0 {
			_ = os.WriteFile(dst, data, 0o644)
		}
	}
}

func main() {
	listenAddr := flag.String("listen", defaultListenAddr(), "HTTP/WebSocket listen address (env: FLCLASH_WEB_LISTEN)")
	dataDir := flag.String("data-dir", defaultDataDir(), "Data directory for FlClash profiles, config, and SQLite DB (env: FLCLASH_DATA_DIR)")
	webDir := flag.String("web-dir", os.Getenv("FLCLASH_WEB_DIR"), "Optional directory to serve Flutter Web static assets from instead of embedded assets")
	concordBin := flag.String("concord-bin", os.Getenv("FLCLASH_CONCORD_BIN"), "Path to the Concord desktop binary (env: FLCLASH_CONCORD_BIN)")
	showVersion := flag.Bool("version", false, "Print version information and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("FlClash-web v%s (Concord core + native Flutter Web UI)\n", Version)
		return
	}

	_ = os.MkdirAll(*dataDir, 0o755)

	subFS, err := fs.Sub(embeddedWebDist, "web_dist")
	if err != nil {
		subFS = embeddedWebDist
	}

	seedGeoDataFiles(*dataDir, subFS)

	srv, err := server.NewWebServer(server.WebServerOptions{
		ListenAddr: *listenAddr,
		DataDir:    *dataDir,
		WebDir:     *webDir,
		ConcordBin: *concordBin,
		EmbeddedFS: subFS,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[FlClash-web] Failed to initialize server: %v\n", err)
		os.Exit(1)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Println("\n[FlClash-web] Shutting down...")
		srv.Close()
		os.Exit(0)
	}()

	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintf(os.Stderr, "[FlClash-web] Server exited with error: %v\n", err)
		srv.Close()
		os.Exit(1)
	}
}
