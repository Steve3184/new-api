// Package asndb looks up the autonomous system of an IP address in a local
// MMDB file. It reads the GeoLite2-ASN layout, which IP2Location ASN LITE,
// MaxMind GeoLite2-ASN and DB-IP ASN Lite all share, and the IPinfo Lite
// layout.
package asndb

import (
	"errors"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

// recheckInterval bounds how often a lookup stats the file for a newer copy.
const recheckInterval = 10 * time.Minute

type Record struct {
	ASN  uint32 `json:"asn"`
	Name string `json:"name"`
}

type Status struct {
	Path         string `json:"path"`
	Loaded       bool   `json:"loaded"`
	DatabaseType string `json:"database_type"`
	BuildTime    int64  `json:"build_time"`
	Error        string `json:"error"`
}

// mmdbRecord covers both supported layouts; fields of the other layout stay
// empty when decoding.
type mmdbRecord struct {
	Number       uint32 `maxminddb:"autonomous_system_number"`
	Organization string `maxminddb:"autonomous_system_organization"`
	IPinfoASN    string `maxminddb:"asn"`
	IPinfoName   string `maxminddb:"as_name"`
}

// normalize returns the ASN and name of a decoded record in either layout.
func (r mmdbRecord) normalize() (Record, bool) {
	if r.Number != 0 {
		return Record{ASN: r.Number, Name: r.Organization}, true
	}
	digits := strings.TrimSpace(r.IPinfoASN)
	if len(digits) > 2 && strings.EqualFold(digits[:2], "AS") {
		digits = digits[2:]
	}
	asn, err := strconv.ParseUint(digits, 10, 32)
	if err != nil || asn == 0 {
		return Record{}, false
	}
	return Record{ASN: uint32(asn), Name: r.IPinfoName}, true
}

// DB keeps one open reader and reopens it when the configured path changes
// or the file is replaced. Lookups hold the read lock, so a reload never
// unmaps a database that another goroutine is still reading.
type DB struct {
	mu        sync.RWMutex
	reader    *maxminddb.Reader
	path      string
	modTime   time.Time
	checkedAt time.Time
	status    Status
}

var Default = &DB{}

var ErrNotConfigured = errors.New("ASN database path is not configured")

// Lookup finds the autonomous system of ip in the database at path. A miss
// (private or unrouted space) returns found=false without an error.
func (d *DB) Lookup(path string, ip netip.Addr) (record Record, found bool, err error) {
	if err := d.refresh(path); err != nil {
		return Record{}, false, err
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.reader == nil {
		return Record{}, false, errors.New(d.status.Error)
	}
	var raw mmdbRecord
	if err := d.reader.Lookup(ip.Unmap()).Decode(&raw); err != nil {
		return Record{}, false, err
	}
	record, found = raw.normalize()
	return record, found, nil
}

// Status reports the database last opened for path.
func (d *DB) Status(path string) Status {
	_ = d.refresh(path)
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.status
}

func (d *DB) refresh(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.closeLocked()
		d.path = ""
		d.status = Status{Error: ErrNotConfigured.Error()}
		return ErrNotConfigured
	}
	d.mu.RLock()
	fresh := path == d.path && time.Since(d.checkedAt) < recheckInterval
	d.mu.RUnlock()
	if fresh {
		return nil
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if path == d.path && time.Since(d.checkedAt) < recheckInterval {
		return nil
	}
	d.checkedAt = time.Now()
	info, err := os.Stat(path)
	if err != nil {
		d.closeLocked()
		d.path = path
		d.status = Status{Path: path, Error: err.Error()}
		return err
	}
	if path == d.path && d.reader != nil && info.ModTime().Equal(d.modTime) {
		return nil
	}
	reader, err := maxminddb.Open(path)
	if err != nil {
		d.closeLocked()
		d.path = path
		d.status = Status{Path: path, Error: err.Error()}
		return err
	}
	d.closeLocked()
	d.reader, d.path, d.modTime = reader, path, info.ModTime()
	d.status = Status{
		Path:         path,
		Loaded:       true,
		DatabaseType: reader.Metadata.DatabaseType,
		BuildTime:    int64(reader.Metadata.BuildEpoch),
	}
	return nil
}

func (d *DB) closeLocked() {
	if d.reader != nil {
		_ = d.reader.Close()
		d.reader = nil
	}
}

// Reload makes the next lookup re-check the file, so a database replaced in
// place is picked up without waiting for the recheck interval.
func (d *DB) Reload() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.checkedAt = time.Time{}
}

// Validate opens the file at path and reports its metadata; it is used to
// check a downloaded database before it replaces the current one.
func Validate(path string) (Status, error) {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return Status{Path: path, Error: err.Error()}, err
	}
	defer reader.Close()
	if reader.Metadata.DatabaseType == "" {
		return Status{Path: path}, errors.New("the MMDB file has no database type")
	}
	return Status{Path: path, Loaded: true, DatabaseType: reader.Metadata.DatabaseType, BuildTime: int64(reader.Metadata.BuildEpoch)}, nil
}
