package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	m "example.com/tunnelconsole/internal/model"
	"fmt"
	"github.com/pelletier/go-toml"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"syscall"
)

const sink = "__closed_registry__"

type pair struct{ Live, Disabled []byte }

func (p pair) fingerprint() string {
	return fmt.Sprintf("%x", sha256.Sum256(append(append(slices.Clone(p.Live), 0), p.Disabled...)))
}

type registry struct {
	root *toml.Tree
	rows []*toml.Tree
}

func parse(data []byte) (registry, error) {
	t, err := toml.LoadBytes(data)
	if err != nil {
		return registry{}, m.Invalid
	}
	rows, ok := t.Get("client").([]*toml.Tree)
	if !ok && t.Has("client") {
		return registry{}, m.Invalid
	}
	return registry{t, rows}, nil
}
func (r registry) encode() ([]byte, error) {
	if len(r.rows) == 0 {
		r.root.Delete("client")
	} else {
		r.root.Set("client", r.rows)
	}
	out, e := r.root.ToTomlString()
	if e != nil {
		return nil, e
	}
	again, e := toml.Load(out)
	if e != nil || !reflect.DeepEqual(again.ToMap(), r.root.ToMap()) {
		return nil, m.Invalid
	}
	return []byte(out), nil
}
func (p pair) inspect() ([]m.Client, error) {
	var clients = []m.Client{}
	seen := map[string]bool{}
	for i, buf := range [][]byte{p.Live, p.Disabled} {
		reg, e := parse(buf)
		if e != nil {
			return nil, e
		}
		for _, row := range reg.rows {
			name, _ := row.Get("username").(string)
			pass, _ := row.Get("password").(string)
			if seen[name] || pass == "" || len(pass) > 4096 {
				return nil, m.Invalid
			}
			seen[name] = true
			if name == sink && i == 0 && len(reg.rows) == 1 {
				continue
			}
			if !m.Valid(name) || len(clients) >= 2000 {
				return nil, m.Invalid
			}
			clients = append(clients, m.Client{Slug: name, Enabled: i == 0})
		}
	}
	return clients, nil
}
func entry(slug string) *toml.Tree {
	t, _ := toml.Load("")
	t.Set("username", slug)
	t.Set("password", rand.Text()+rand.Text())
	return t
}
func (p pair) edit(q m.Request) (pair, error) {
	if !q.Valid() {return p, m.InvalidInput}
 if q.Revision != p.fingerprint() {return p, m.StaleRegistry}
	current, err := p.inspect()
	if err != nil {
		return p, m.RegistryUnavailable
	}
 if q.Action=="create" && len(current)>=2000 {return p,m.ClientLimit}
	for _, c := range current {
		if c.Slug == q.NewSlug || q.Action == "create" && c.Slug == q.Slug {
			return p, m.DuplicateUsername
		}
	}
	a, _ := parse(p.Live)
	b, _ := parse(p.Disabled)
	if len(a.rows) == 1 && a.rows[0].Get("username") == sink {
		a.rows = nil
	}
	var found *registry
	idx := -1
	for _, group := range []*registry{&a, &b} {
		for j, row := range group.rows {
			if row.Get("username") == q.Slug {
				found = group
				idx = j
			}
		}
	}
	touchLive := found == &a || q.Action == "create" || q.Action == "enable"
	touchOff := found == &b || q.Action == "disable"
	if q.Action == "create" {
		a.rows = append(a.rows, entry(q.Slug))
	} else {
		if found == nil {
			return p, m.MissingClient
		}
		item := found.rows[idx]
		switch q.Action {
		case "rotate":
   password := q.Password
   if password == "" { password = rand.Text()+rand.Text() }
   item.Set("password", password)
		case "rename":
			item.Set("username", q.NewSlug)
		case "disable", "enable", "delete":
			if q.Action == "disable" && found != &a || q.Action == "enable" && found != &b {
				return p, m.InvalidClientState
			}
			found.rows = slices.Delete(found.rows, idx, idx+1)
			if q.Action == "disable" {
				b.rows = append(b.rows, item)
			}
			if q.Action == "enable" {
				a.rows = append(a.rows, item)
			}
		default:
			return p, m.Invalid
		}
	}
	if len(a.rows) == 0 {
		a.rows = append(a.rows, entry(sink))
	}
	if touchLive {
		p.Live, err = a.encode()
		if err != nil {
			return p, err
		}
	}
	if touchOff {
		p.Disabled, err = b.encode()
		if err != nil {
			return p, err
		}
	}
	_, err = p.inspect()
	return p, err
}

type store struct {
	path, private string
	verify        func(pair, string) error
	activate      func() error
}

func (s store) file(name string) string { return filepath.Join(s.private, name) }
func readFile(path string, optional bool) ([]byte, error) {
	st, e := os.Lstat(path)
	if optional && os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0027 != 0 || st.Size() > 4<<20 || int(st.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
		return nil, m.Invalid
	}
	return os.ReadFile(path)
}
func (s store) load() (pair, error) {
	a, e := readFile(s.path, false)
	if e != nil {
		return pair{}, e
	}
	b, e := readFile(s.file("paused"), true)
	return pair{a, b}, e
}
func syncDir(path string) error {
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func write(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".txn-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() {
			return m.Invalid
		}
		u := st.Sys().(*syscall.Stat_t)
		if e = f.Chown(int(u.Uid), int(u.Gid)); e != nil {
			return e
		}
		if e = f.Chmod(st.Mode().Perm()); e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, e = f.Write(data); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	return syncDir(path)
}
func (s store) place(before, next pair) error {
	if !slices.Equal(before.Disabled, next.Disabled) {
		if e := write(s.file("paused"), next.Disabled); e != nil {
			return e
		}
	}
	if !slices.Equal(before.Live, next.Live) {
		return write(s.path, next.Live)
	}
	return nil
}

type journal struct {
	Old, Next pair
	ID        string
}

func (s store) receipt() string { b, _ := os.ReadFile(s.file("receipt")); return string(b) }
func (s store) recover() error {
	path := s.file("pending")
	b, e := readFile(path, true)
	if e != nil || b == nil {
		return e
	}
	var j journal
	if json.Unmarshal(b, &j) != nil || j.ID == "" {
		return m.Invalid
	}
	if j.ID != s.receipt() {
		now, e := s.load()
		if e != nil {
			return e
		}
		if (!slices.Equal(now.Live, j.Old.Live) && !slices.Equal(now.Live, j.Next.Live)) || (!slices.Equal(now.Disabled, j.Old.Disabled) && !slices.Equal(now.Disabled, j.Next.Disabled)) {
			return m.Invalid
		}
		if e = s.place(now, j.Old); e != nil {
			return e
		}
		if !slices.Equal(j.Old.Live, j.Next.Live) {
			if e = s.activate(); e != nil {
				return e
			}
		}
	}
	if e = os.Remove(path); e != nil {
		return e
	}
	return syncDir(path)
}
// Atomic replacement needs write access to the parent, not just the target.
func registryWritable(path string) error {
	for _, p := range []string{filepath.Dir(path), path} {
		var fs unix.Statfs_t
		if err := unix.Statfs(p, &fs); err != nil { return m.RegistryWriteFailed }
		if fs.Flags & unix.ST_RDONLY != 0 { return m.RegistryReadOnly }
	}
	if err := unix.Access(filepath.Dir(path), unix.W_OK|unix.X_OK); err != nil {
		return m.RegistryWriteFailed
	}
	return nil
}

func (s store) commit(q m.Request) error {
 lock, e := os.OpenFile(s.file("lock"), os.O_CREATE|os.O_RDWR, 0600)
 if e != nil {return m.RegistryWriteFailed}
 defer lock.Close()
 if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {return m.RegistryBusy}
 if e = s.recover(); e != nil {return m.RecoveryRequired}
 old, e := s.load()
 if e != nil {return m.RegistryUnavailable}
 if s.receipt() == q.Nonce || q.Action == "profile" {return m.InvalidInput}
 next, e := old.edit(q)
 if e != nil {return m.PublicFailure(e)}
 liveChanged := !slices.Equal(old.Live,next.Live)
 if liveChanged {
  if err := registryWritable(s.path); err != nil {return err}
  // Validate the affected active client, not an unrelated first registry row.
  // Removing an active client still validates a remaining row (or the sentinel).
  target := q.Slug
  if q.Action=="rename" {target=q.NewSlug}
  if q.Action=="delete" || q.Action=="disable" {target=""}
  if e=s.verify(next,target);e!=nil{return m.ExportRejected}
 }
 now,e:=s.load()
 if e!=nil{return m.RegistryUnavailable}
 if now.fingerprint()!=old.fingerprint(){return m.StaleRegistry}
 b,_:=json.Marshal(journal{old,next,q.Nonce})
 if len(b)>4<<20{return m.ClientLimit}
 if e=write(s.file("pending"),b);e!=nil{return m.RegistryWriteFailed}
 var failure error
 if e=s.place(old,next);e!=nil {
  // No activation has occurred. If both files are unchanged, discard the
  // journal without restarting the endpoint. Ambiguous writes still recover.
  if current, err := s.load(); err == nil && current.fingerprint() == old.fingerprint() {
   if err := os.Remove(s.file("pending")); err != nil {return m.RecoveryRequired}
   if err := syncDir(s.file("pending")); err != nil {return m.RecoveryRequired}
   return m.RegistryWriteFailed
  }
  failure=m.RegistryWriteFailed
 } else if liveChanged {
  if e=s.activate();e!=nil {failure=m.ActivationRolledBack}
 }
 if failure==nil {
  check,err:=s.load()
  if err!=nil||check.fingerprint()!=next.fingerprint(){failure=m.ChangeUnconfirmed}
 }
 if failure==nil {
  if e=write(s.file("receipt"),[]byte(q.Nonce));e!=nil {failure=m.ChangeUnconfirmed}
 }
 if err:=s.recover();err!=nil{return m.RecoveryRequired}
 return failure
}
