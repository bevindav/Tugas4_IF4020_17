package client

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

const (
	FileAccount = "account.json"
	FileParams  = "params.bin"
	FileSecret  = "secret.key"
	FilePublic  = "public.key"
	FileRelin   = "relin.key"
	FileIDMap   = "idmap.json"
	Library     = "Lattigo v5.0.7"
	IDTolerance = 0.1
)

var accountFiles = []string{FileAccount, FileParams, FileSecret, FilePublic, FileRelin, FileIDMap}

var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`).MatchString

type Meta struct {
	UserID    string    `json:"user_id"`
	Profile   string    `json:"profile"`
	ServerURL string    `json:"server_url"`
	Library   string    `json:"library"`
	CreatedAt time.Time `json:"created_at"`
}

type IDMap struct {
	Products  map[string]int `json:"products"`
	Discounts map[string]int `json:"discounts"`
}

type Account struct {
	Meta  Meta
	Keys  *Keys
	IDMap *IDMap
}

func NewIDMap() *IDMap {
	return &IDMap{Products: map[string]int{}, Discounts: map[string]int{"": 0}}
}

func (m *IDMap) Extend(products, discounts []string) bool {
	a := assign(m.Products, products)
	return assign(m.Discounts, discounts) || a
}

func assign(table map[string]int, ids []string) bool {
	next := 1
	for _, v := range table {
		next = max(next, v+1)
	}
	var fresh []string
	for _, id := range ids {
		if _, ok := table[id]; !ok && id != "" {
			fresh = append(fresh, id)
		}
	}
	sort.Strings(fresh)
	for _, id := range fresh {
		if _, ok := table[id]; !ok {
			table[id] = next
			next++
		}
	}
	return len(fresh) > 0
}

type Recovered struct {
	Raw   float64 `json:"raw"`
	Int   int64   `json:"int"`
	Clean bool    `json:"clean"`
	ID    string  `json:"id"`
	Known bool    `json:"known"`
}

func Recover(raw float64, table map[string]int) Recovered {
	n := math.Round(raw)
	r := Recovered{Raw: raw, Int: int64(n), Clean: math.Abs(raw-n) <= IDTolerance}
	for id, v := range table {
		if r.Clean && int64(v) == r.Int {
			r.ID, r.Known = id, true
		}
	}
	return r
}

func (a *Account) files() (map[string][]byte, error) {
	f := map[string][]byte{}
	var err error
	if f[FileParams], f[FileSecret], f[FilePublic], f[FileRelin], err = a.Keys.Marshal(); err != nil {
		return nil, err
	}
	if f[FileAccount], err = json.MarshalIndent(a.Meta, "", "  "); err != nil {
		return nil, err
	}
	f[FileIDMap], err = json.MarshalIndent(a.IDMap, "", "  ")
	return f, err
}

func accountFromFiles(f map[string][]byte) (*Account, error) {
	for _, name := range accountFiles {
		if len(f[name]) == 0 {
			return nil, fmt.Errorf("missing %s", name)
		}
	}
	a := &Account{IDMap: NewIDMap()}
	if err := json.Unmarshal(f[FileAccount], &a.Meta); err != nil || !validID(a.Meta.UserID) {
		return nil, fmt.Errorf("invalid %s", FileAccount)
	}
	if err := json.Unmarshal(f[FileIDMap], a.IDMap); err != nil {
		return nil, fmt.Errorf("invalid %s", FileIDMap)
	}
	var err error
	a.Keys, err = UnmarshalKeys(f[FileParams], f[FileSecret], f[FilePublic], f[FileRelin])
	return a, err
}

func SaveAccount(dir string, a *Account) error {
	f, err := a.files()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for name, data := range f {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func LoadAccount(dir string) (*Account, error) {
	f := map[string][]byte{}
	for _, name := range accountFiles {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		f[name] = data
	}
	return accountFromFiles(f)
}

func ListAccounts(root string) []Meta {
	entries, _ := os.ReadDir(root)
	out := []Meta{}
	for _, e := range entries {
		var m Meta
		data, err := os.ReadFile(filepath.Join(root, e.Name(), FileAccount))
		if err == nil && json.Unmarshal(data, &m) == nil && m.UserID == e.Name() {
			out = append(out, m)
		}
	}
	return out
}

func ExportZip(a *Account) ([]byte, error) {
	f, err := a.files()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range accountFiles {
		w, err := zw.Create(a.Meta.UserID + "/" + name)
		if err != nil {
			return nil, err
		}
		w.Write(f[name])
	}
	err = zw.Close()
	return buf.Bytes(), err
}

func ImportZip(data []byte) (*Account, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	f := map[string][]byte{}
	for _, z := range zr.File {
		rc, err := z.Open()
		if err != nil {
			return nil, err
		}
		f[path.Base(z.Name)], err = io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
	}
	return accountFromFiles(f)
}
