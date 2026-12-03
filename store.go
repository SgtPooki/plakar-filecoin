// Package filecoin is a Plakar store that keeps packfiles and states as pieces on
// Filecoin warm storage, through the local sidecar in ./sidecar.
package filecoin

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/PlakarKorp/kloset/location"
	"github.com/PlakarKorp/kloset/objects"
	"github.com/PlakarKorp/kloset/connectors/storage"
)

type Store struct{ base string }

func init() { _ = storage.Register("filecoin", 0, NewStore) }

func NewStore(ctx context.Context, proto string, config map[string]string) (storage.Store, error) {
	base := config["sidecar"]
	if base == "" {
		base = "http://127.0.0.1:7878"
	}
	return &Store{base: base}, nil
}

func (s *Store) Origin() string        { return "filecoin" }
func (s *Store) Root() string          { return "/" }
func (s *Store) Type() string          { return "filecoin" }
func (s *Store) Flags() location.Flags { return 0 }

func (s *Store) Mode(context.Context) (storage.Mode, error) {
	return storage.ModeRead | storage.ModeWrite, nil
}
func (s *Store) Size(context.Context) (int64, error) { return -1, nil }
func (s *Store) Close(context.Context) error         { return nil }

func (s *Store) Ping(ctx context.Context) error {
	_, err := s.do(ctx, http.MethodGet, "/l/packfile", nil, nil)
	return err
}

func (s *Store) do(ctx context.Context, method, path string, body io.Reader, rg *storage.Range) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.base+path, body)
	if err != nil {
		return nil, err
	}
	if rg != nil {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", rg.Offset, rg.Offset+uint64(rg.Length)-1))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("filecoin sidecar at %s: %w", s.base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("filecoin sidecar %s %s: %s %s", method, path, resp.Status, data)
	}
	return data, nil
}

func (s *Store) Create(ctx context.Context, config []byte) error {
	_, err := s.do(ctx, http.MethodPut, "/o/config", bytes.NewReader(config), nil)
	return err
}

func (s *Store) Open(ctx context.Context) ([]byte, error) {
	return s.do(ctx, http.MethodGet, "/o/config", nil, nil)
}

// Locks are rewritten every 5 minutes and every write here is an on-chain
// transaction, so they are ignored (as the ptar store does): one writer per repository.
func prefix(res storage.StorageResource) (string, bool) {
	switch res {
	case storage.StorageResourcePackfile:
		return "packfile", true
	case storage.StorageResourceState:
		return "state", true
	}
	return "", false
}

func (s *Store) List(ctx context.Context, res storage.StorageResource) ([]objects.MAC, error) {
	p, ok := prefix(res)
	if !ok {
		if res == storage.StorageResourceLock {
			return nil, nil
		}
		return nil, errors.ErrUnsupported
	}
	data, err := s.do(ctx, http.MethodGet, "/l/"+p, nil, nil)
	if err != nil {
		return nil, err
	}
	var entries []struct{ Mac string }
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	out := make([]objects.MAC, 0, len(entries))
	for _, e := range entries {
		b, err := hex.DecodeString(e.Mac)
		if err != nil || len(b) != 32 {
			continue
		}
		out = append(out, objects.MAC(b))
	}
	return out, nil
}

func (s *Store) Put(ctx context.Context, res storage.StorageResource, mac objects.MAC, rd io.Reader) (int64, error) {
	p, ok := prefix(res)
	if !ok {
		if res == storage.StorageResourceLock {
			return io.Copy(io.Discard, rd)
		}
		return -1, errors.ErrUnsupported
	}
	data, err := io.ReadAll(rd)
	if err != nil {
		return -1, err
	}
	if _, err := s.do(ctx, http.MethodPut, fmt.Sprintf("/o/%s/%x", p, mac), bytes.NewReader(data), nil); err != nil {
		return -1, err
	}
	return int64(len(data)), nil
}

func (s *Store) Get(ctx context.Context, res storage.StorageResource, mac objects.MAC, rg *storage.Range) (io.ReadCloser, error) {
	p, ok := prefix(res)
	if !ok {
		if res == storage.StorageResourceLock {
			return io.NopCloser(bytes.NewReader(nil)), nil
		}
		return nil, errors.ErrUnsupported
	}
	if rg != nil && rg.Length == 0 {
		return io.NopCloser(bytes.NewReader(nil)), nil
	}
	data, err := s.do(ctx, http.MethodGet, fmt.Sprintf("/o/%s/%x", p, mac), nil, rg)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *Store) Delete(ctx context.Context, res storage.StorageResource, mac objects.MAC) error {
	p, ok := prefix(res)
	if !ok {
		return nil
	}
	_, err := s.do(ctx, http.MethodDelete, fmt.Sprintf("/o/%s/%x", p, mac), nil, nil)
	return err
}
