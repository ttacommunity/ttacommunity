// Small helpers for test data, shared by the unit and the integration tests.
package store

import "time"

// day parses a date written YYYY-MM-DD, for test data.
func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

// ptr returns a pointer to a copy of v, for optional fields in test data.
func ptr[T any](v T) *T { return &v }

// orNone returns what p points to, or "none" for nil.
func orNone(p *int) any {
	if p == nil {
		return "none"
	}
	return *p
}

func samePtr(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
