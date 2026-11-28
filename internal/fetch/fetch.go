// Package fetch downloads files checked against a SHA-256 and unpacks one program from an archive.
package fetch

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MaxSize caps one download.
const MaxSize = 2 << 30

// Get returns the body of url, at most limit bytes. header, when not nil, is added to the request.
func Get(ctx context.Context, url string, header http.Header, limit int64) ([]byte, error) {
	resp, err := do(ctx, url, header)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s: over %d bytes", url, limit)
	}
	return data, nil
}

// File downloads url to dst. dst appears only when the body's SHA-256 is want.
func File(ctx context.Context, url, want, dst string, header http.Header) error {
	if len(want) != 64 {
		return fmt.Errorf("%s: no SHA-256 to check against", url)
	}
	resp, err := do(ctx, url, header)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, MaxSize+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > MaxSize {
		return fmt.Errorf("%s: over %d bytes", url, MaxSize)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return fmt.Errorf("%s: SHA-256 %s, want %s", url, got, want)
	}
	return os.Rename(tmp.Name(), dst)
}

func do(ctx context.Context, url string, header http.Header) (*http.Response, error) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://127.0.0.1") {
		return nil, fmt.Errorf("%s: not https", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", "kaeporal")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp, nil
}

// Unpack writes the archive member named member (slash-separated) to dst, executable. archive is a .zip or .tar.gz.
func Unpack(archive, member, dst string) error {
	if member == "" || path.IsAbs(member) || strings.Contains("/"+member+"/", "/../") {
		return fmt.Errorf("bad member %q", member)
	}
	var r io.Reader
	var closer io.Closer
	switch {
	case strings.HasSuffix(archive, ".zip"):
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			if f.Name == member {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				r, closer = rc, rc
				break
			}
		}
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		f, err := os.Open(archive)
		if err != nil {
			return err
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if strings.TrimPrefix(h.Name, "./") == member && h.Typeflag == tar.TypeReg {
				r = tr
				break
			}
		}
	default:
		return fmt.Errorf("%s: not a .zip or .tar.gz", archive)
	}
	if r == nil {
		return fmt.Errorf("%s: no %s inside", archive, member)
	}
	if closer != nil {
		defer closer.Close()
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".unpack-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, io.LimitReader(r, MaxSize)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
