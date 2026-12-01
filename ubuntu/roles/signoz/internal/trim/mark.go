package trim

// mark returns the size at which the trim starts to drop days, for a volume of size bytes. The
// size less a headroom gives it: a fifth up to 40 GiB, 8 GiB up to 80 GiB, a tenth above. So it
// falls at 80% to 90% of the size. The headroom serves ClickHouse's merges, which start only where
// the free space is twice their parts, and the inserts of the ten minutes between two runs.
func mark(size int64) int64 {
	return size - max(size/10, min(size/5, 8<<30))
}
