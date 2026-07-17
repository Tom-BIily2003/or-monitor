package geoip

import (
	"hash/fnv"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

type Region struct {
	ID       int64
	Country  string
	Province string
	City     string
}

type DB struct {
	path  string
	mu    sync.RWMutex
	rdr   *maxminddb.Reader
	mtime time.Time
}

func Open(path string) *DB {
	d := &DB{path: path}
	_ = d.Reload()
	return d
}

func (d *DB) Reload() error {
	fi, err := os.Stat(d.path)
	if err != nil {
		d.mu.Lock()
		if d.rdr != nil {
			d.rdr.Close()
			d.rdr = nil
		}
		d.mu.Unlock()
		return err
	}
	d.mu.RLock()
	unchanged := d.rdr != nil && fi.ModTime().Equal(d.mtime)
	d.mu.RUnlock()
	if unchanged {
		return nil
	}
	rdr, err := maxminddb.Open(d.path)
	if err != nil {
		return err
	}
	d.mu.Lock()
	if d.rdr != nil {
		d.rdr.Close()
	}
	d.rdr = rdr
	d.mtime = fi.ModTime()
	d.mu.Unlock()
	return nil
}

func (d *DB) Available() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.rdr != nil
}

type cityRecord struct {
	Country struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
}

func (d *DB) Lookup(ip string) (Region, bool) {
	d.mu.RLock()
	rdr := d.rdr
	d.mu.RUnlock()
	if rdr == nil {
		return Region{}, false
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return Region{}, false
	}
	var rec cityRecord
	if err := rdr.Lookup(addr).Decode(&rec); err != nil {
		return Region{}, false
	}
	pick := func(m map[string]string) string {
		if v, ok := m["zh-CN"]; ok {
			return v
		}
		return m["en"]
	}
	country := pick(rec.Country.Names)
	province := ""
	if len(rec.Subdivisions) > 0 {
		province = pick(rec.Subdivisions[0].Names)
	}
	city := pick(rec.City.Names)
	if country == "" {
		return Region{}, false
	}
	return Region{ID: regionID(country, province, city), Country: country, Province: province, City: city}, true
}

func regionID(country, province, city string) int64 {
	h := fnv.New64a()
	h.Write([]byte(country))
	h.Write([]byte{0})
	h.Write([]byte(province))
	h.Write([]byte{0})
	h.Write([]byte(city))
	return int64(h.Sum64() & 0x7fffffffffffffff)
}
