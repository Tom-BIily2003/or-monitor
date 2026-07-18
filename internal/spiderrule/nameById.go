package spiderrule

// NameByID 反查蜘蛛 spider_id → 名称；未知返回 "unknown"。
func (s *Set) NameByID(id int) string {
	for _, r := range s.rules {
		if r.SpiderID == id {
			return r.Name
		}
	}
	return "unknown"
}
