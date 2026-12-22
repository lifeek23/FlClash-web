package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

const webAssetManifestName = "flclash-assets.json"

type webAssetEntry struct {
	SHA256    string `json:"sha256"`
	Immutable bool   `json:"immutable"`
}

type webAssetHandler struct {
	files    fs.FS
	manifest map[string]webAssetEntry
	etags    sync.Map // Embedded files never change during the lifetime of this handler.
}

func newWebAssetHandler(files fs.FS) *webAssetHandler {
	handler := &webAssetHandler{files: files}
	if files != nil {
		var manifest struct {
			Version int                      `json:"version"`
			Assets  map[string]webAssetEntry `json:"assets"`
		}
		if data, err := fs.ReadFile(files, webAssetManifestName); err == nil {
			if json.Unmarshal(data, &manifest) == nil && manifest.Version == 1 {
				handler.manifest = manifest.Assets
			}
		}
	}
	return handler
}

// Encoding preferences are separate from the available representations. An
// absent Accept-Encoding selects identity and an explicit q=0 excludes a codec.
type webEncodingPreferences map[string]float64

func readWebEncodingPreferences(header http.Header) webEncodingPreferences {
	preferences := make(webEncodingPreferences)
	for _, item := range strings.Split(strings.Join(header.Values("Accept-Encoding"), ","), ",") {
		name, parameters, _ := strings.Cut(item, ";")
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		quality := 1.0
		for _, parameter := range strings.Split(parameters, ";") {
			key, value, _ := strings.Cut(parameter, "=")
			if strings.EqualFold(strings.TrimSpace(key), "q") {
				parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil || !(parsed >= 0 && parsed <= 1) {
					parsed = 0
				}
				quality = parsed
			}
		}
		preferences[name] = quality
	}
	return preferences
}

func (preferences webEncodingPreferences) quality(name string) float64 {
	if quality, found := preferences[name]; found {
		return quality
	}
	quality, hasWildcard := preferences["*"]
	if name == "identity" && (!hasWildcard || quality > 0) {
		return 1
	}
	return quality
}

func webNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.NotFound(w, r)
}

func acceptsWebNavigation(r *http.Request, name string) bool {
	first, _, _ := strings.Cut(name, "/")
	switch first {
	case "api", "ws", "assets", "canvaskit", "icons", "flutter-fonts", "_flclash-assets", "_flclash-local":
		return false
	}
	return path.Ext(name) == "" && strings.Contains(r.Header.Get("Accept"), "text/html")
}

func webAssetMIME(name string) string {
	ext := path.Ext(name)
	switch ext {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".wasm":
		return "application/wasm"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".woff", ".woff2":
		return "font/" + ext[1:]
	}
	return mime.TypeByExtension(ext)
}

func (h *webAssetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.files == nil {
		webNotFound(w, r)
		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if strings.HasSuffix(name, ".br") || strings.HasSuffix(name, ".gz") {
		webNotFound(w, r)
		return
	}
	info, err := fs.Stat(h.files, name)
	if (err != nil || info.IsDir()) && acceptsWebNavigation(r, name) {
		name = "index.html"
		info, err = fs.Stat(h.files, name)
	}
	if err != nil || info.IsDir() {
		webNotFound(w, r)
		return
	}

	entry := h.manifest[name]
	validDigest := false
	if len(entry.SHA256) == sha256.Size*2 {
		_, err := hex.DecodeString(entry.SHA256)
		validDigest = err == nil
	}
	alwaysRevalidate := name == "index.html" || name == "flutter_bootstrap.js" ||
		name == "flutter_service_worker.js" || name == webAssetManifestName
	versions, hasVersion := r.URL.Query()["v"]
	if hasVersion && !alwaysRevalidate && (!validDigest || len(versions) != 1 || versions[0] != entry.SHA256) {
		webNotFound(w, r)
		return
	}

	w.Header().Add("Vary", "Accept-Encoding")
	preferences := readWebEncodingPreferences(r.Header)
	nameOnDisk, encoding, representationInfo := h.selectRepresentation(name, info, preferences)
	if nameOnDisk == "" {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "no acceptable asset encoding", http.StatusNotAcceptable)
		return
	}
	file, err := h.files.Open(nameOnDisk)
	if err != nil {
		webNotFound(w, r)
		return
	}
	defer file.Close()
	content, ok := file.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(file)
		if err != nil {
			http.Error(w, "could not read static asset", http.StatusInternalServerError)
			return
		}
		content = bytes.NewReader(data)
	}
	if !alwaysRevalidate && validDigest && (entry.Immutable || hasVersion) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	contentType := webAssetMIME(name)
	if contentType == "" && encoding != "identity" {
		contentType = "application/octet-stream"
	}
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	if encoding != "identity" {
		w.Header().Set("Content-Encoding", encoding)
		// ServeContent otherwise omits the known encoded entity's length.
		if r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", strconv.FormatInt(representationInfo.Size(), 10))
		}
	}
	if etag, err := h.representationETag(nameOnDisk, representationInfo, content); err == nil {
		w.Header().Set("ETag", etag)
	} else {
		w.Header().Del("Content-Encoding")
		w.Header().Del("Content-Length")
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "could not read static asset", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, name, representationInfo.ModTime(), content)
}

func (h *webAssetHandler) selectRepresentation(name string, original fs.FileInfo, preferences webEncodingPreferences) (string, string, fs.FileInfo) {
	bestName, bestEncoding, bestInfo := name, "identity", original
	bestQuality := preferences.quality("identity")
	for _, variant := range []struct{ encoding, suffix string }{{"gzip", ".gz"}, {"br", ".br"}} {
		quality := preferences.quality(variant.encoding)
		if quality == 0 || quality < bestQuality {
			continue
		}
		representation := name + variant.suffix
		info, err := fs.Stat(h.files, representation)
		if err != nil || info.IsDir() || info.ModTime().Before(original.ModTime()) {
			continue
		}
		bestName, bestEncoding, bestInfo, bestQuality = representation, variant.encoding, info, quality
	}
	if bestQuality == 0 {
		return "", "", nil
	}
	return bestName, bestEncoding, bestInfo
}

func (h *webAssetHandler) representationETag(name string, info fs.FileInfo, content io.ReadSeeker) (string, error) {
	if info.ModTime().IsZero() {
		if value, ok := h.etags.Load(name); ok {
			return value.(string), nil
		}
	}
	checksum := sha256.New()
	if _, err := io.Copy(checksum, content); err != nil {
		return "", err
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	etag := `"` + hex.EncodeToString(checksum.Sum(nil)) + `"`
	if info.ModTime().IsZero() {
		h.etags.Store(name, etag)
	}
	return etag, nil
}

func webRuntimeConfigHandler(mode string) http.HandlerFunc {
	if mode != "china" {
		mode = "local"
	}
	body := []byte(`{"assetMode":"` + mode + `"}`)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	}
}
