package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	m "example.com/tunnelconsole/internal/model"
	_ "github.com/mattn/go-sqlite3"
	"slices"
	"strings"
	"sync"
	"time"
)

type change struct {
	Action, Slug, NewSlug, Label, Type, Notes, Revision string
	Password                                            string `json:",omitempty"`
 Confirm                                             bool
	Retention                                           int
}
type intent struct {
	Op              change
	Actor, Tracking string
	At              int64
}
type catalog struct {
	lock    sync.Mutex
	db      *sql.DB
	inspect func(context.Context) (m.Snapshot, error)
	call    func(context.Context, m.Request) (m.Profile, error)
}

func connect(path string) (*sql.DB, error) {
	db, e := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=4000&_synchronous=FULL")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS clients(slug TEXT PRIMARY KEY,label TEXT,category TEXT,memo TEXT,created INTEGER,modified INTEGER);
 CREATE TABLE IF NOT EXISTS trail(seq INTEGER PRIMARY KEY,stamp INTEGER,identity TEXT,operation TEXT,subject TEXT,outcome TEXT);
 CREATE TABLE IF NOT EXISTS intent(slot INTEGER PRIMARY KEY CHECK(slot=1),packet BLOB);
 CREATE TABLE IF NOT EXISTS prefs(slot INTEGER PRIMARY KEY,retention INTEGER);
 CREATE TABLE IF NOT EXISTS traffic(stamp INTEGER NOT NULL, slug TEXT NOT NULL, epoch TEXT NOT NULL, sessions INTEGER, received INTEGER, sent INTEGER, UNIQUE(slug,stamp));
 INSERT OR IGNORE INTO prefs VALUES(1,90);`)
	if e != nil {
		db.Close()
		return nil, e
	}
	return db, nil
}
func (c *catalog) prune() {
	c.db.Exec("DELETE FROM trail WHERE stamp < unixepoch()-86400*(SELECT retention FROM prefs WHERE slot=1) OR seq<=(SELECT max(seq)-25000 FROM trail)")
}
func (c *catalog) finish(receipt string) error {
	tx, e := c.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var b []byte
	err := tx.QueryRow("SELECT packet FROM intent WHERE slot=1").Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	var j intent
	if err != nil || json.Unmarshal(b, &j) != nil {
		return m.Invalid
	}
	op := j.Op
	result := "rejected"
	subject := op.Slug
	if j.Tracking == receipt {
		result = "applied"
		switch op.Action {
		case "create":
			_, e = tx.Exec("INSERT INTO clients VALUES(?,?,?,?,?,?)", op.Slug, op.Label, op.Type, op.Notes, j.At, j.At)
		case "edit", "rename":
			target := op.Slug
			if op.Action == "rename" {
				target = op.NewSlug
				subject += " → " + target
			}
			_, e = tx.Exec("UPDATE clients SET slug=?,label=?,category=?,memo=?,modified=? WHERE slug=?", target, op.Label, op.Type, op.Notes, j.At, op.Slug)
		case "delete":
			_, e = tx.Exec("DELETE FROM clients WHERE slug=?", op.Slug)
		case "retention":
			_, e = tx.Exec("UPDATE prefs SET retention=? WHERE slot=1", op.Retention)
			subject = "Event history"
		case "profile":
		default:
			_, e = tx.Exec("UPDATE clients SET modified=? WHERE slug=?", j.At, op.Slug)
		}
		if e != nil {
			return e
		}
	}
	if _, e = tx.Exec("INSERT INTO trail(stamp,identity,operation,subject,outcome) VALUES(?,?,?,?,?)", j.At, j.Actor, op.Action, subject, result); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM intent WHERE slot=1"); e != nil {
		return e
	}
	return tx.Commit()
}
func (c *catalog) refresh(ctx context.Context) (m.Snapshot, error) {
	s, e := c.inspect(ctx)
	if e != nil || s.API != m.API {
		return s, m.Invalid
	}
	if e = c.finish(s.Receipt); e != nil {
		return s, e
	}
	s.Receipt = ""
	tx, e := c.db.Begin()
	if e != nil {
		return s, e
	}
	defer tx.Rollback()
	ids := []string{}
	for i := range s.Clients {
		x := &s.Clients[i]
		ids = append(ids, x.Slug)
		e = tx.QueryRow("SELECT label,category,memo,created,modified FROM clients WHERE slug=?", x.Slug).Scan(&x.Label, &x.Type, &x.Notes, &x.Created, &x.Modified)
		if errors.Is(e, sql.ErrNoRows) {
			x.Label = x.Slug
			x.Type = "Other"
			if _, e = tx.Exec("INSERT INTO clients VALUES(?,?,?,'',0,0)", x.Slug, x.Label, x.Type); e != nil {
				return s, e
			}
			if _, e = tx.Exec("INSERT INTO trail(stamp,identity,operation,subject,outcome) VALUES(unixepoch(),'bridge','discover',?,'observed')", x.Slug); e != nil {
				return s, e
			}
		} else if e != nil {
			return s, e
		}
	}
	keys, _ := json.Marshal(ids)
	if _, e = tx.Exec("DELETE FROM clients WHERE slug NOT IN (SELECT value FROM json_each(?))", string(keys)); e != nil {
		return s, e
	}
	return s, tx.Commit()
}
func (c *catalog) update(ctx context.Context, op change, who string) (m.Profile, error) {
	c.lock.Lock()
	defer c.lock.Unlock()
	var empty m.Profile
	snap, e := c.refresh(ctx)
	if e!=nil{return empty,m.RegistryUnavailable}
 if snap.ReadOnly{return empty,m.UnsupportedEndpoint}
 if op.Revision=="" || op.Revision!=snap.Revision{return empty,m.StaleRegistry}
 if op.Password!="" && op.Action!="rotate"{return empty,m.InvalidInput}
	if op.Action == "retention" {
		if !slices.Contains([]int{7, 30, 90, 180}, op.Retention) {
			return empty, m.InvalidInput
		}
		op = change{Action: "retention", Retention: op.Retention}
	} else {
		if !m.Valid(op.Slug) {
			return empty, m.InvalidUsername
		}
		var current *m.Client
		for i := range snap.Clients {
			v := &snap.Clients[i]
			if v.Slug == op.Slug {
				current = v
			}
			if op.NewSlug != "" && op.NewSlug != op.Slug && v.Slug == op.NewSlug {
				return empty, m.DuplicateUsername
			}
		}
		if op.Action=="create" {
   if current!=nil{return empty,m.DuplicateUsername}
   if len(snap.Clients)>=2000{return empty,m.ClientLimit}
  } else if current==nil {return empty,m.MissingClient}
		switch op.Action {
		case "edit", "create":
			op.Label = strings.TrimSpace(op.Label)
			if op.Label == "" || len(op.Label) > 128 || len(op.Notes) > 1500 || !slices.Contains([]string{"Desktop", "Laptop", "Tablet", "Phone", "Router", "Server", "Other"}, op.Type) {
				return empty, m.InvalidInput
			}
			if op.Action == "edit" {
				if !m.Valid(op.NewSlug) {
					return empty, m.InvalidUsername
				}
				if op.NewSlug != op.Slug {
					op.Action = "rename"
				} else {
					op.NewSlug = ""
				}
			}
		case "enable", "disable", "delete", "rotate", "profile":
			if op.NewSlug!=""{return empty,m.InvalidInput}
   if (op.Action=="profile"||op.Action=="disable")&&!current.Enabled || op.Action=="enable"&&current.Enabled {return empty,m.InvalidClientState}
		default:
			return empty, m.InvalidInput
		}
	}
	id := make([]byte, 16)
	if _, e = rand.Read(id); e != nil {
		return empty, e
	}
	password := op.Password
 op.Password = "" // Never persist operator-supplied credentials in SQLite or audit.
 j := intent{op, who, hex.EncodeToString(id), time.Now().Unix()}
 q := m.Request{Action: op.Action, Slug: op.Slug, NewSlug: op.NewSlug, Nonce: j.Tracking, Revision: op.Revision, Confirm: op.Confirm, Password: password}
	local := op.Action == "edit" || op.Action == "retention"
	if !local && q.Action!="profile" && !q.Confirm {return empty,m.ConfirmationRequired}
 if !local && !q.Valid() {return empty,m.InvalidInput}
	b, _ := json.Marshal(j)
	if _, e = c.db.Exec("INSERT INTO intent VALUES(1,?)", b); e != nil {
		return empty, e
	}
	if local {
		return empty, c.finish(j.Tracking)
	}
	out, err := c.call(ctx, q)
	if err != nil {
		// Resolve a lost response using the durable host receipt on the next read.
		return empty, err
	}
	if e = c.finish(j.Tracking); e != nil {
		return empty, e
	}
	return out, nil
}

type record struct {
	When                           int64
	Actor, Action, Subject, Result string
}

func (c *catalog) trail(term string, offset int) ([]record, error) {
	rows, err := c.db.Query("SELECT stamp,identity,operation,subject,outcome FROM trail WHERE instr(lower(operation||' '||subject||' '||identity||' '||outcome),lower(?))>0 ORDER BY seq DESC LIMIT 31 OFFSET ?", term, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []record{}
	for rows.Next() {
		var r record
		if e := rows.Scan(&r.When, &r.Actor, &r.Action, &r.Subject, &r.Result); e != nil {
			return nil, e
		}
		events = append(events, r)
	}
	return events, rows.Err()
}
