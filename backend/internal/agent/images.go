package agent

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

// maxImageBytes caps a single download.
const maxImageBytes = 64 << 30

// ImageCache is the local cloud-image cache (<state>/images). Every path is
// confined to the cache dir; file names never come from the network
// unvalidated.
type ImageCache struct {
	dir   string
	httpc *http.Client

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func NewImageCache(dir string) (*ImageCache, error) {
	if err := os.MkdirAll(filepath.Join(dir, ".sha256"), 0o700); err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 2 * time.Minute,
	}
	return &ImageCache{
		dir: dir,
		httpc: &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("redirect to a non-http(s) url refused")
			}
			return nil
		}},
		locks: map[string]*sync.Mutex{},
	}, nil
}

func (c *ImageCache) lock(name string) func() {
	c.mu.Lock()
	l, ok := c.locks[name]
	if !ok {
		l = &sync.Mutex{}
		c.locks[name] = l
	}
	c.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func (c *ImageCache) sidecar(name string) string { return filepath.Join(c.dir, ".sha256", name) }

// Path returns the confined path of a cached file name.
func (c *ImageCache) Path(name string) (string, error) { return confinedPath(c.dir, name) }

// imageFileName picks the cache file name: the given one, or the URL's base.
func imageFileName(fileName, rawURL string) (string, error) {
	if fileName != "" {
		return fileName, validFileName(fileName)
	}
	u, err := validURL(rawURL)
	if err != nil {
		return "", err
	}
	name := path.Base(u.Path)
	if err := validFileName(name); err != nil {
		return "", fmt.Errorf("cannot derive a file name from the url; pass file_name: %w", err)
	}
	return name, nil
}

// Ensure returns the cached image, downloading and verifying it when it is
// missing or does not match the checksum.
func (c *ImageCache) Ensure(ctx context.Context, rawURL, checksum, fileName string, progress func(done, total int64)) (*agentv1.CachedImage, error) {
	u, err := validURL(rawURL)
	if err != nil {
		return nil, err
	}
	algo, want, err := parseChecksum(checksum)
	if err != nil {
		return nil, err
	}
	name, err := imageFileName(fileName, rawURL)
	if err != nil {
		return nil, err
	}
	dst, err := c.Path(name)
	if err != nil {
		return nil, err
	}
	unlock := c.lock(name)
	defer unlock()

	// Reuse a cached copy only when it can be verified against the checksum.
	if want != "" {
		if _, err := os.Stat(dst); err == nil {
			if ok, err := fileMatches(dst, algo, want); err == nil && ok {
				return c.describe(name)
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "astronomican-agent/"+Version)
	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: %s", resp.Status)
	}
	if resp.ContentLength > maxImageBytes {
		return nil, errors.New("download: image too large")
	}

	tmp, err := os.CreateTemp(c.dir, ".partial-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	h256 := sha256.New()
	var hWant hash.Hash
	if algo == "sha512" {
		hWant = sha512.New()
	}
	writers := []io.Writer{tmp, h256}
	if hWant != nil {
		writers = append(writers, hWant)
	}
	pw := &progressWriter{total: resp.ContentLength, fn: progress}
	writers = append(writers, pw)
	n, err := io.Copy(io.MultiWriter(writers...), io.LimitReader(resp.Body, maxImageBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	if n > maxImageBytes {
		return nil, errors.New("download: image too large")
	}
	sum256 := hex.EncodeToString(h256.Sum(nil))
	if want != "" {
		got := sum256
		if hWant != nil {
			got = hex.EncodeToString(hWant.Sum(nil))
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			return nil, fmt.Errorf("checksum mismatch: expected %s:%s, got %s:%s", algo, want, algo, got)
		}
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return nil, err
	}
	_ = writeFileAtomic(c.sidecar(name), []byte(sum256+"\n"), 0o600)
	return c.describe(name)
}

type progressWriter struct {
	total, done int64
	last        time.Time
	fn          func(done, total int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.fn != nil && time.Since(p.last) > 2*time.Second {
		p.last = time.Now()
		p.fn(p.done, p.total)
	}
	return len(b), nil
}

func fileMatches(p, algo, want string) (bool, error) {
	f, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var h hash.Hash = sha256.New()
	if algo == "sha512" {
		h = sha512.New()
	}
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(h.Sum(nil))), []byte(want)) == 1, nil
}

func (c *ImageCache) describe(name string) (*agentv1.CachedImage, error) {
	p, err := c.Path(name)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	img := &agentv1.CachedImage{FileName: name, SizeBytes: st.Size(), ModifiedUnix: st.ModTime().Unix()}
	if raw, err := os.ReadFile(c.sidecar(name)); err == nil {
		img.Sha256 = strings.TrimSpace(string(raw))
	}
	return img, nil
}

// List returns the cached images (regular files only).
func (c *ImageCache) List() ([]*agentv1.CachedImage, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, err
	}
	out := []*agentv1.CachedImage{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || validFileName(name) != nil || !e.Type().IsRegular() {
			continue
		}
		if img, err := c.describe(name); err == nil {
			out = append(out, img)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FileName < out[j].FileName })
	return out, nil
}

// Delete removes a cached image.
func (c *ImageCache) Delete(name string) error {
	p, err := c.Path(name)
	if err != nil {
		return err
	}
	unlock := c.lock(name)
	defer unlock()
	st, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", name)
	}
	_ = os.Remove(c.sidecar(name))
	return os.Remove(p)
}
