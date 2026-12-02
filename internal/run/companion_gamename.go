package run

import "strconv"

// splitGameNumber splits a host's game name into the part before the trailing
// number, the number itself, and the width of that number (for zero padding).
// "baal-7" -> ("baal-", 7, 1); "chaos08" -> ("chaos", 8, 2); "mf" -> ("mf", -1, 0).
// A name with no trailing digits returns num -1, which callers treat as
// "cannot auto-increment, wait for a manual join".
func SplitGameNumber(name string) (base string, num int, width int) {
	i := len(name)
	for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
		i--
	}
	if i == len(name) {
		return name, -1, 0
	}
	digits := name[i:]
	n, err := strconv.Atoi(digits)
	if err != nil {
		return name, -1, 0
	}
	return name[:i], n, len(digits)
}

// formatGameNumber rebuilds a game name from a base, number and zero-pad width.
// formatGameNumber("baal-", 8, 1) -> "baal-8"; ("chaos", 8, 2) -> "chaos08".
func FormatGameNumber(base string, num, width int) string {
	s := strconv.Itoa(num)
	for len(s) < width {
		s = "0" + s
	}
	return base + s
}
