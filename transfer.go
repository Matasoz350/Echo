package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func catalogSize(name string) int64 {
	var data map[string]map[string]string
	json.Unmarshal([]byte(catalog), &data)
	family, tag, _ := strings.Cut(name, ":")
	size := data[family][tag]
	if len(size) < 3 {
		return 0
	}
	n, _ := strconv.ParseFloat(size[:len(size)-2], 64)
	if strings.HasSuffix(size, "GB") {
		return int64(n * 1e9)
	}
	return int64(n * 1e6)
}
func sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func manifestPath(dir, name string) string {
	family, tag, _ := strings.Cut(name, ":")
	return filepath.Join(dir, "registry.ollama.ai", "library", family, tag)
}
func readSmall(root *os.Root, path string) ([]byte, error) {
	f, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 16<<20))
}
func manifest(root *os.Root, item modelItem) ([]byte, string, error) {
	want := strings.TrimPrefix(item.Digest, "sha256:")
	if !validDownload(item.Name) || !digestPattern.MatchString(want) {
		return nil, "", errors.New("Only standard local Ollama library tags can be moved.")
	}
	for _, dir := range []string{"manifests-v2", "manifests"} {
		path := manifestPath(dir, item.Name)
		data, e := readSmall(root, path)
		if e == nil && sum(data) == want {
			return data, path, nil
		}
	}
	return nil, "", errors.New("Cannot verify this model’s local manifest. Check the Ollama model folder or format.")
}
func sourceFolder(ctx context.Context, folder string, item modelItem) string {
	if root, e := os.OpenRoot(folder); e == nil {
		defer root.Close()
		if _, _, e = manifest(root, item); e == nil {
			return folder
		}
	}
	// Some desktop installations override OLLAMA_MODELS. Accept only a local
	// blob path and still require an exact manifest and blob digest match.
	b, e := request(ctx, "show", map[string]string{"model": item.Name})
	if e != nil {
		return folder
	}
	defer b.Close()
	var v struct{ Modelfile string }
	if json.NewDecoder(io.LimitReader(b, 16<<20)).Decode(&v) != nil {
		return folder
	}
	for _, line := range strings.Split(v.Modelfile, "\n") {
		if !strings.HasPrefix(line, "FROM ") {
			continue
		}
		p := strings.Trim(strings.TrimSpace(line[5:]), "\"")
		if filepath.IsAbs(p) && !strings.HasPrefix(p, `\\`) && filepath.Base(filepath.Dir(p)) == "blobs" && strings.HasPrefix(filepath.Base(p), "sha256-") {
			return filepath.Dir(filepath.Dir(p))
		}
		break
	}
	return folder
}

type descriptor struct {
	Digest string
	Size   int64
}
type modelManifest struct {
	Config            descriptor
	Layers, Manifests []descriptor
}
type transfer struct {
	ctx           context.Context
	src, dst      *os.Root
	send          func(event)
	copied, total int64
	last          time.Time
	seen          map[string]bool
}

func (t *transfer) verify(path, want string) error {
	f, e := t.dst.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1024*1024)
	for {
		if e = t.ctx.Err(); e != nil {
			return e
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("Destination checksum mismatch.")
	}
	return nil
}
func (t *transfer) blob(d descriptor) error {
	digest := strings.TrimPrefix(d.Digest, "sha256:")
	if !digestPattern.MatchString(digest) {
		return errors.New("Unrecognized model layer.")
	}
	if t.seen[digest] {
		return nil
	}
	t.seen[digest] = true
	path := filepath.Join("blobs", "sha256-"+digest)
	if _, e := t.dst.Stat(path); e == nil {
		return t.verify(path, digest)
	}
	f, e := t.src.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() != d.Size {
		return errors.New("Layer size changed.")
	}
	out, e := t.dst.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			t.dst.Remove(path)
		}
	}()
	buf := make([]byte, 2<<20)
	for {
		if e = t.ctx.Err(); e != nil {
			return e
		}
		n, err := f.Read(buf)
		if n > 0 {
			if _, e = out.Write(buf[:n]); e != nil {
				return e
			}
			t.copied += int64(n)
			if time.Since(t.last) > 250*time.Millisecond {
				t.last = time.Now()
				t.send(event{Kind: "progress", Text: fmt.Sprintf("Copying %.2f of %.2f GB", float64(t.copied)/1e9, float64(t.total)/1e9)})
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if e = out.Sync(); e != nil {
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	t.send(event{Kind: "progress", Text: "Verifying copied files…"})
	if e = t.verify(path, digest); e != nil {
		return e
	}
	ok = true
	return nil
}
func (t *transfer) layers(data []byte, depth int) error {
	var m modelManifest
	if depth > 3 || json.Unmarshal(data, &m) != nil {
		return errors.New("Unsupported manifest.")
	}
	if len(m.Manifests) > 0 {
		for _, d := range m.Manifests {
			if e := t.blob(d); e != nil {
				return e
			}
			child, e := readSmall(t.dst, filepath.Join("blobs", strings.Replace(d.Digest, ":", "-", 1)))
			if e != nil {
				return e
			}
			if e = t.layers(child, depth+1); e != nil {
				return e
			}
		}
		return nil
	}
	if len(m.Layers) == 0 {
		return errors.New("No local model layers found.")
	}
	for _, d := range append(m.Layers, m.Config) {
		if e := t.blob(d); e != nil {
			return e
		}
	}
	return nil
}
func copyModel(ctx context.Context, from, to string, item modelItem, send func(event)) error {
	a, e := os.Stat(from)
	if e != nil {
		return e
	}
	b, e := os.Stat(to)
	if e != nil {
		return e
	}
	if os.SameFile(a, b) {
		return errors.New("Both locations refer to the same folder.")
	}
	src, e := os.OpenRoot(from)
	if e != nil {
		return e
	}
	defer src.Close()
	dst, e := os.OpenRoot(to)
	if e != nil {
		return e
	}
	defer dst.Close()
	data, path, e := manifest(src, item)
	if e != nil {
		return e
	}
	if _, err := dst.Lstat(path); !os.IsNotExist(err) {
		return errors.New("Destination already exists or is inaccessible.")
	}
	if e = dst.MkdirAll("blobs", 0700); e != nil {
		return e
	}
	t := transfer{ctx: ctx, src: src, dst: dst, total: item.Size, send: send, seen: map[string]bool{}}
	if e = t.layers(data, 0); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = dst.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := dst.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		dst.Remove(path)
		return e
	}
	return t.verify(path, strings.TrimPrefix(item.Digest, "sha256:"))
}
