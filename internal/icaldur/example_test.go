package icaldur_test

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icaldur"
)

func ExampleParseICalDuration() {
	days, exact, err := icaldur.ParseICalDuration("P15DT5H0M20S")
	if err != nil {
		panic(err)
	}
	fmt.Println(days, exact)
	// Output: 15 5h0m20s
}

func ExampleParseTemporal() {
	temporal, err := icaldur.ParseTemporal("19971102", "DATE")
	if err != nil {
		panic(err)
	}
	fmt.Println(temporal.Form == icaldur.FormDate)
	fmt.Println(temporal.Time.Format("2006-01-02"))
	// Output:
	// true
	// 1997-11-02
}

func ExampleParseTemporalDateTime() {
	temporal, err := icaldur.ParseTemporalDateTime("19980118T230000")
	if err != nil {
		panic(err)
	}
	fmt.Println(temporal.Form == icaldur.FormFloating)
	// Output: true
}

func ExampleParseICalDurationBytes() {
	days, exact, err := icaldur.ParseICalDurationBytes([]byte("-PT15M"))
	if err != nil {
		panic(err)
	}
	fmt.Println(days, exact)
	// Output: 0 -15m0s
}

func ExampleParseTemporalBytes() {
	temporal, err := icaldur.ParseTemporalBytes([]byte("19971102"), "DATE")
	if err != nil {
		panic(err)
	}
	fmt.Println(temporal.Form == icaldur.FormDate)
	fmt.Println(temporal.Time.Format("2006-01-02"))
	// Output:
	// true
	// 1997-11-02
}

func ExampleParseTemporalDateTimeBytes() {
	temporal, err := icaldur.ParseTemporalDateTimeBytes([]byte("19980118T230000Z"))
	if err != nil {
		panic(err)
	}
	fmt.Println(temporal.Form == icaldur.FormUTC)
	// Output: true
}

func ExampleValidateUTCOffsetBytes() {
	err := icaldur.ValidateUTCOffsetBytes([]byte("-0500"))
	fmt.Println(err == nil)
	// Output: true
}

func ExampleParseUTCOffset() {
	offset, err := icaldur.ParseUTCOffset("-0500")
	if err != nil {
		panic(err)
	}
	fmt.Println(offset)
	// Output: -0500
}
