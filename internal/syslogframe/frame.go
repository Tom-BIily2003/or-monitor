package syslogframe

import "bytes"

// Strip 从 RFC3164(nohostname) 帧 "<PRI>Mmm dd hh:mm:ss tag: payload" 中提取 payload。
// 时间戳固定 15 字符，仅跳过。tag 不匹配返回 ok=false。
func Strip(raw []byte, tag string) ([]byte, bool) {
	// 1. 剥 <PRI>
	if len(raw) == 0 || raw[0] != '<' {
		return nil, false
	}
	end := bytes.IndexByte(raw, '>')
	if end < 0 {
		return nil, false
	}
	rest := raw[end+1:]

	// 2. 定位 tag，最稳健的方式是找 "tag: " 子串（时间戳不含冒号空格组合）
	marker := append([]byte(tag), ':', ' ')
	idx := bytes.Index(rest, marker)
	if idx < 0 {
		return nil, false
	}
	return rest[idx+len(marker):], true
}
