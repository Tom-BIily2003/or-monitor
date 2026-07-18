package aggregate

// TrendRow 是跨颗粒度(分钟/小时/天)统一的趋势行,TS 为桶起始 Unix 秒。
type TrendRow struct {
	TS       int64 `json:"ts"`
	PV       int64 `json:"pv"`
	UV       int64 `json:"uv"`
	Requests int64 `json:"requests"`
	Bytes    int64 `json:"bytes"`
	Spider   int64 `json:"spider"`
}
