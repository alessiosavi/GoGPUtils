package retry

import (
	"cmp"
	"net/http"
	"strings"
	"time"
)

// MaxRetryAfter is the largest delay returned by ParseRetryAfter. A result at
// this limit means the server asked for at least this long.
const MaxRetryAfter = 365 * 24 * time.Hour

// ParseRetryAfter parses an HTTP Retry-After value as decimal seconds or an
// HTTP date relative to now. It trims surrounding ASCII spaces and tabs.
// HTTP dates must match IMF-fixdate, RFC 850 with GMT, or asctime (day as two
// digits or space-padded) exactly.
// An RFC 850 date more than 50 years in the future is taken as 100 years
// earlier. Dates containing leap seconds (:60) are invalid.
// Past dates yield zero, delays above MaxRetryAfter saturate, and invalid
// values return (0, false). The caller applies its own wait budget.
func ParseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	v = strings.Trim(v, " \t")
	if v == "" {
		return 0, false
	}

	const limit = int64(MaxRetryAfter / time.Second)
	var seconds int64
	for i := range len(v) {
		digit := v[i]
		if digit < '0' || digit > '9' {
			return parseRetryAfterDate(v, now)
		}
		// Bound the accumulator before reading the next digit. Every byte
		// still needs to be checked, even after the value saturates.
		seconds = min(seconds*10+int64(digit-'0'), limit)
	}
	return time.Duration(seconds) * time.Second, true
}

func parseRetryAfterDate(value string, now time.Time) (time.Duration, bool) {
	const maxDateLength = 40
	if len(value) > maxDateLength {
		return 0, false
	}

	const rfc850 = "Monday, 02-Jan-06 15:04:05 GMT"
	// RFC 9110 asctime allows the day as two digits or as a space and one digit.
	const asctimeTwoDigitDay = "Mon Jan 02 15:04:05 2006"
	var formatted [maxDateLength]byte
	asctime := time.ANSIC
	if len(value) > 8 && value[8] == '0' {
		asctime = asctimeTwoDigitDay
	}
	for _, layout := range [...]string{http.TimeFormat, rfc850, asctime} {
		date, err := time.Parse(layout, value)
		if err != nil {
			continue
		}
		if layout == rfc850 {
			date = resolveRFC850Year(date, now)
		}
		if string(date.AppendFormat(formatted[:0], layout)) == value {
			return min(max(date.Sub(now), 0), MaxRetryAfter), true
		}
	}
	return 0, false
}

func resolveRFC850Year(date, now time.Time) time.Time {
	cutoff := now.UTC().AddDate(50, 0, 0)
	cutoffYear := cutoff.Year()
	century := cutoffYear - (cutoffYear%100+100)%100
	year := century + date.Year()%100
	// Compare calendar fields before constructing the date, since February 29
	// can be valid in one century and roll over to March 1 in the other.
	if cmp.Or(
		cmp.Compare(year, cutoffYear),
		cmp.Compare(date.Month(), cutoff.Month()),
		cmp.Compare(date.Day(), cutoff.Day()),
		cmp.Compare(date.Hour(), cutoff.Hour()),
		cmp.Compare(date.Minute(), cutoff.Minute()),
		cmp.Compare(date.Second(), cutoff.Second()),
	) > 0 {
		year -= 100
	}
	return date.AddDate(year-date.Year(), 0, 0)
}
