package metrics

import "strings"

type params struct {
	Prefix string `json:"prefix"`
	Limit  uint   `json:"limit"`
}

func (p *params) Filter(line string) bool {
	return p.Prefix == "" || strings.HasPrefix(line, p.Prefix)
}

func (p *params) Limited(count uint) bool {
	return p.Limit != 0 && count >= p.Limit
}
