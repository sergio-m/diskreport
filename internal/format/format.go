// Package format renders byte counts and parses human size flags.
package format

import (
	"fmt"
	"strconv"
	"strings"
)

var units = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}

// Bytes renders n with a binary unit, e.g. "1.4 GiB".
func Bytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// Compact renders n without the space or the trailing "B", e.g. "1.4G".
func Compact(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	u := strings.TrimSuffix(units[i], "iB")
	if u == "B" {
		u = ""
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f%s", v, u)
	}
	return fmt.Sprintf("%.1f%s", v, u)
}

// Count renders an integer with thousands separators, e.g. "1,234,567".
func Count(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// ParseSize parses "1024", "500K", "10MB", "1.5GiB" into a byte count.
// Suffixes are binary (K = 1024) and case-insensitive.
func ParseSize(s string) (int64, error) {
	t := strings.TrimSpace(strings.ToUpper(s))
	if t == "" {
		return 0, fmt.Errorf("empty size")
	}
	mult := int64(1)
	for i, suf := range []string{"KIB", "MIB", "GIB", "TIB", "PIB", "KB", "MB", "GB", "TB", "PB", "K", "M", "G", "T", "P", "B"} {
		if strings.HasSuffix(t, suf) {
			exp := []int{1, 2, 3, 4, 5, 1, 2, 3, 4, 5, 1, 2, 3, 4, 5, 0}[i]
			for j := 0; j < exp; j++ {
				mult *= 1024
			}
			t = strings.TrimSpace(strings.TrimSuffix(t, suf))
			break
		}
	}
	if t == "" {
		return 0, fmt.Errorf("missing number in size")
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	if f < 0 {
		return 0, fmt.Errorf("size must not be negative")
	}
	return int64(f * float64(mult)), nil
}
