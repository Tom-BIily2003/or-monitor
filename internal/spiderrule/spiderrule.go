package spiderrule

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
)

//go:embed default_rules.json
var embedded []byte

type rawRule struct {
	Name       string   `json:"name"`
	UA         string   `json:"ua"`
	RDNSSuffix []string `json:"rdns_suffix"`
}

type Rule struct {
	Name       string
	SpiderID   int
	UARe       *regexp.Regexp
	RDNSSuffix []string
}

type Set struct {
	rules []*Rule
}

func parse(data []byte) (*Set, error) {
	var raws []rawRule
	if err := json.Unmarshal(data, &raws); err != nil {
		return nil, err
	}
	s := &Set{}
	for i, r := range raws {
		re, err := regexp.Compile(r.UA)
		if err != nil {
			return nil, fmt.Errorf("rule %q bad ua regex: %w", r.Name, err)
		}
		s.rules = append(s.rules, &Rule{
			Name:       r.Name,
			SpiderID:   i + 1, // 1-based；0 保留
			UARe:       re,
			RDNSSuffix: r.RDNSSuffix,
		})
	}
	return s, nil
}

func Load(path string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func LoadDefault() *Set {
	s, err := parse(embedded)
	if err != nil {
		panic("embedded spider rules invalid: " + err.Error())
	}
	return s
}

func (s *Set) Match(ua string) (*Rule, bool) {
	for _, r := range s.rules {
		if r.UARe.MatchString(ua) {
			return r, true
		}
	}
	return nil, false
}
