package time_test

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

var _ = errors.As // used by ExampleParse only
var _ = os.ReadFile // used by ExampleLoadLocationFromTZData only
var _ testing.B

func ExampleDuration() {
	ds := []time.Duration{0, 1, 999, time.Microsecond, 1500 * time.Microsecond, time.Second, 90 * time.Minute,
		-2*time.Hour - 3*time.Millisecond, 1<<63 - 1, -1 << 63, 26*time.Hour + 3*time.Second + 4}
	for _, d := range ds {
		fmt.Println(d.String(), d.Nanoseconds(), d.Microseconds(), d.Milliseconds())
	}
	d := 3*time.Hour + 20*time.Minute + 30*time.Second + 500*time.Millisecond
	fmt.Println(d.Hours(), d.Minutes(), d.Seconds())
	fmt.Println(time.Nanosecond.String(), time.Microsecond.String(), time.Millisecond.String(), time.Second.String(), time.Minute.String(), time.Hour.String())
	for _, m := range []time.Duration{0, time.Nanosecond, time.Microsecond, time.Millisecond, time.Second, 2 * time.Second, time.Minute, 10 * time.Minute, time.Hour, -7} {
		fmt.Println(m.String(), d.Round(m).String(), d.Truncate(m).String(), (-d).Round(m).String(), (-d).Truncate(m).String())
	}
	fmt.Println((-d).Abs().String(), d.Abs().String(), time.Duration(-1<<63).Abs().String())
	fmt.Println(time.Duration(1<<63-1).Round(time.Hour).String(), time.Duration(-1<<63).Round(time.Hour).String())
	// Output:
	// 0s 0 0 0
	// 1ns 1 0 0
	// 999ns 999 0 0
	// 1µs 1000 1 0
	// 1.5ms 1500000 1500 1
	// 1s 1000000000 1000000 1000
	// 1h30m0s 5400000000000 5400000000 5400000
	// -2h0m0.003s -7200003000000 -7200003000 -7200003
	// 2562047h47m16.854775807s 9223372036854775807 9223372036854775 9223372036854
	// -2562047h47m16.854775808s -9223372036854775808 -9223372036854775 -9223372036854
	// 26h0m3.000000004s 93603000000004 93603000000 93603000
	// 3.3418055555555557 200.50833333333333 12030.5
	// 1ns 1µs 1ms 1s 1m0s 1h0m0s
	// 0s 3h20m30.5s 3h20m30.5s -3h20m30.5s -3h20m30.5s
	// 1ns 3h20m30.5s 3h20m30.5s -3h20m30.5s -3h20m30.5s
	// 1µs 3h20m30.5s 3h20m30.5s -3h20m30.5s -3h20m30.5s
	// 1ms 3h20m30.5s 3h20m30.5s -3h20m30.5s -3h20m30.5s
	// 1s 3h20m31s 3h20m30s -3h20m31s -3h20m30s
	// 2s 3h20m30s 3h20m30s -3h20m30s -3h20m30s
	// 1m0s 3h21m0s 3h20m0s -3h21m0s -3h20m0s
	// 10m0s 3h20m0s 3h20m0s -3h20m0s -3h20m0s
	// 1h0m0s 3h0m0s 3h0m0s -3h0m0s -3h0m0s
	// -7ns 3h20m30.5s 3h20m30.5s -3h20m30.5s -3h20m30.5s
	// 3h20m30.5s 3h20m30.5s 2562047h47m16.854775807s
	// 2562047h47m16.854775807s -2562047h47m16.854775808s
}

func ExampleParseDuration() {
	for _, s := range []string{"0", "1h15m30.918273645s", "1.5h", "-1.5h", "+3ms", "1µs", "1μs", "1us", "300ns", ".5s", "5.s",
		"1h1h", "9223372036854775807ns", "9223372036854775808ns", "-9223372036854775808ns", "2562047h47m16.854775807s",
		"", "3", "1d", "-", "1.2.3s", "x1s", "3000000h", "0.100000000000000000000h"} {
		d, err := time.ParseDuration(s)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(s, "=", d.String())
	}
	// Output:
	// 0 = 0s
	// 1h15m30.918273645s = 1h15m30.918273645s
	// 1.5h = 1h30m0s
	// -1.5h = -1h30m0s
	// +3ms = 3ms
	// 1µs = 1µs
	// 1μs = 1µs
	// 1us = 1µs
	// 300ns = 300ns
	// .5s = 500ms
	// 5.s = 5s
	// 1h1h = 2h0m0s
	// 9223372036854775807ns = 2562047h47m16.854775807s
	// error: time: invalid duration "9223372036854775808ns"
	// -9223372036854775808ns = -2562047h47m16.854775808s
	// 2562047h47m16.854775807s = 2562047h47m16.854775807s
	// error: time: invalid duration ""
	// error: time: missing unit in duration "3"
	// error: time: unknown unit "d" in duration "1d"
	// error: time: invalid duration "-"
	// error: time: missing unit in duration "1.2.3s"
	// error: time: invalid duration "x1s"
	// error: time: invalid duration "3000000h"
	// 0.100000000000000000000h = 6m0s
}

func ExampleMonth() {
	for m := time.Month(0); m <= 13; m++ {
		fmt.Println(int(m), m.String())
	}
	for d := time.Weekday(-1); d <= 7; d++ {
		fmt.Println(int(d), d.String())
	}
	fmt.Println(time.January.String(), time.February.String(), time.March.String(), time.April.String(),
		time.May.String(), time.June.String(), time.July.String(), time.August.String(), time.September.String(),
		time.October.String(), time.November.String(), time.December.String())
	fmt.Println(time.Sunday.String(), time.Monday.String(), time.Tuesday.String(), time.Wednesday.String(),
		time.Thursday.String(), time.Friday.String(), time.Saturday.String())
	// Output:
	// 0 %!Month(0)
	// 1 January
	// 2 February
	// 3 March
	// 4 April
	// 5 May
	// 6 June
	// 7 July
	// 8 August
	// 9 September
	// 10 October
	// 11 November
	// 12 December
	// 13 %!Month(13)
	// -1 %!Weekday(18446744073709551615)
	// 0 Sunday
	// 1 Monday
	// 2 Tuesday
	// 3 Wednesday
	// 4 Thursday
	// 5 Friday
	// 6 Saturday
	// 7 %!Weekday(7)
	// January February March April May June July August September October November December
	// Sunday Monday Tuesday Wednesday Thursday Friday Saturday
}

func ExampleDate() {
	t := time.Date(2009, time.November, 10, 23, 4, 5, 123456789, time.UTC)
	y, m, d := t.Date()
	hh, mm, ss := t.Clock()
	fmt.Println(y, m.String(), d, hh, mm, ss, t.Year(), t.Month().String(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond())
	fmt.Println(t.YearDay(), t.Weekday().String())
	iy, iw := t.ISOWeek()
	fmt.Println(iy, iw)
	// Normalization: October 32 is November 1, hour 25 is the next day...
	fmt.Println(time.Date(2009, time.October, 32, 25, 61, 61, 1000000001, time.UTC).String())
	fmt.Println(time.Date(2000, 0, 0, 0, 0, 0, -1, time.UTC).String())
	fmt.Println(time.Date(2023, time.February, 29, 0, 0, 0, 0, time.UTC).String())
	fmt.Println(time.Date(-44, time.March, 15, 12, 0, 0, 0, time.UTC).String())
	fmt.Println(time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC).String())
	for _, yr := range []int{1900, 1999, 2000, 2004, 2020, 2021, 2100, 2400} {
		dec31 := time.Date(yr, time.December, 31, 0, 0, 0, 0, time.UTC)
		jan1 := time.Date(yr, time.January, 1, 0, 0, 0, 0, time.UTC)
		y1, w1 := jan1.ISOWeek()
		y2, w2 := dec31.ISOWeek()
		fmt.Println(yr, dec31.YearDay(), jan1.Weekday().String(), y1, w1, y2, w2)
	}
	var z time.Time
	fmt.Println(z.IsZero(), t.IsZero(), z.String(), z.Unix(), z.Weekday().String())
	// Output:
	// 2009 November 10 23 4 5 2009 November 10 23 4 5 123456789
	// 314 Tuesday
	// 2009 46
	// 2009-11-02 02:02:02.000000001 +0000 UTC
	// 1999-11-29 23:59:59.999999999 +0000 UTC
	// 2023-03-01 00:00:00 +0000 UTC
	// -0044-03-15 12:00:00 +0000 UTC
	// 10000-01-01 00:00:00 +0000 UTC
	// 1900 365 Monday 1900 1 1901 1
	// 1999 365 Friday 1998 53 1999 52
	// 2000 366 Saturday 1999 52 2000 52
	// 2004 366 Thursday 2004 1 2004 53
	// 2020 366 Wednesday 2020 1 2020 53
	// 2021 365 Friday 2020 53 2021 52
	// 2100 365 Friday 2099 53 2100 52
	// 2400 366 Saturday 2399 52 2400 52
	// true false 0001-01-01 00:00:00 +0000 UTC -62135596800 Monday
}

func ExampleTime_Format() {
	t := time.Date(2009, time.November, 10, 23, 4, 5, 123456789, time.UTC)
	pdt := time.FixedZone("PDT", -7*3600)
	odd := time.FixedZone("", 5*3600+30*60+15)
	layouts := []string{time.Layout, time.ANSIC, time.UnixDate, time.RubyDate, time.RFC822, time.RFC822Z, time.RFC850,
		time.RFC1123, time.RFC1123Z, time.RFC3339, time.RFC3339Nano, time.Kitchen, time.Stamp, time.StampMilli,
		time.StampMicro, time.StampNano, time.DateTime, time.DateOnly, time.TimeOnly,
		"Monday January 2 2006 3:4:5 pm", "_2 __2 002 Jan 06", ".0 .00 .999 ,000 ,999999", "Z07 Z0700 Z07:00 Z070000 Z07:00:00",
		"-07 -0700 -07:00 -070000 -07:00:00 MST", "Janet Monk 01/02/2006", "15h04m05s PM", "2006-01-02T15:04:05.000000000Z07:00"}
	for _, l := range layouts {
		fmt.Println(t.Format(l))
		fmt.Println(t.In(pdt).Format(l))
		fmt.Println(t.In(odd).Format(l))
	}
	fmt.Println(time.Date(2009, time.January, 3, 0, 5, 0, 0, time.UTC).Format("3:04 PM Mon _2 Jan 2006 002 __2"))
	fmt.Println(time.Date(-5, time.July, 4, 12, 0, 0, 0, time.UTC).Format("2006 06 01/02"))
	fmt.Println(t.String(), t.In(pdt).String(), t.In(odd).String())
	b := t.AppendFormat([]byte("time: "), time.Kitchen)
	fmt.Println(string(b))
	b = t.AppendFormat([]byte("rfc: "), time.RFC3339)
	fmt.Println(string(b))
	// Output:
	// 11/10 11:04:05PM '09 +0000
	// 11/10 04:04:05PM '09 -0700
	// 11/11 04:34:20AM '09 +0530
	// Tue Nov 10 23:04:05 2009
	// Tue Nov 10 16:04:05 2009
	// Wed Nov 11 04:34:20 2009
	// Tue Nov 10 23:04:05 UTC 2009
	// Tue Nov 10 16:04:05 PDT 2009
	// Wed Nov 11 04:34:20 +0530 2009
	// Tue Nov 10 23:04:05 +0000 2009
	// Tue Nov 10 16:04:05 -0700 2009
	// Wed Nov 11 04:34:20 +0530 2009
	// 10 Nov 09 23:04 UTC
	// 10 Nov 09 16:04 PDT
	// 11 Nov 09 04:34 +0530
	// 10 Nov 09 23:04 +0000
	// 10 Nov 09 16:04 -0700
	// 11 Nov 09 04:34 +0530
	// Tuesday, 10-Nov-09 23:04:05 UTC
	// Tuesday, 10-Nov-09 16:04:05 PDT
	// Wednesday, 11-Nov-09 04:34:20 +0530
	// Tue, 10 Nov 2009 23:04:05 UTC
	// Tue, 10 Nov 2009 16:04:05 PDT
	// Wed, 11 Nov 2009 04:34:20 +0530
	// Tue, 10 Nov 2009 23:04:05 +0000
	// Tue, 10 Nov 2009 16:04:05 -0700
	// Wed, 11 Nov 2009 04:34:20 +0530
	// 2009-11-10T23:04:05Z
	// 2009-11-10T16:04:05-07:00
	// 2009-11-11T04:34:20+05:30
	// 2009-11-10T23:04:05.123456789Z
	// 2009-11-10T16:04:05.123456789-07:00
	// 2009-11-11T04:34:20.123456789+05:30
	// 11:04PM
	// 4:04PM
	// 4:34AM
	// Nov 10 23:04:05
	// Nov 10 16:04:05
	// Nov 11 04:34:20
	// Nov 10 23:04:05.123
	// Nov 10 16:04:05.123
	// Nov 11 04:34:20.123
	// Nov 10 23:04:05.123456
	// Nov 10 16:04:05.123456
	// Nov 11 04:34:20.123456
	// Nov 10 23:04:05.123456789
	// Nov 10 16:04:05.123456789
	// Nov 11 04:34:20.123456789
	// 2009-11-10 23:04:05
	// 2009-11-10 16:04:05
	// 2009-11-11 04:34:20
	// 2009-11-10
	// 2009-11-10
	// 2009-11-11
	// 23:04:05
	// 16:04:05
	// 04:34:20
	// Tuesday November 10 2009 11:4:5 pm
	// Tuesday November 10 2009 4:4:5 pm
	// Wednesday November 11 2009 4:34:20 am
	// 10 314 314 Nov 09
	// 10 314 314 Nov 09
	// 11 315 315 Nov 09
	// .1 .12 .123 ,123 ,123456
	// .1 .12 .123 ,123 ,123456
	// .1 .12 .123 ,123 ,123456
	// Z Z Z Z Z
	// -07 -0700 -07:00 -070000 -07:00:00
	// +05 +0530 +05:30 +053015 +05:30:15
	// +00 +0000 +00:00 +000000 +00:00:00 UTC
	// -07 -0700 -07:00 -070000 -07:00:00 PDT
	// +05 +0530 +05:30 +053015 +05:30:15 +0530
	// Janet Monk 11/10/2009
	// Janet Monk 11/10/2009
	// Janet Monk 11/11/2009
	// 23h04m05s PM
	// 16h04m05s PM
	// 04h34m20s AM
	// 2009-11-10T23:04:05.123456789Z
	// 2009-11-10T16:04:05.123456789-07:00
	// 2009-11-11T04:34:20.123456789+05:30
	// 12:05 AM Sat  3 Jan 2009 003   3
	// -0005 05 07/04
	// 2009-11-10 23:04:05.123456789 +0000 UTC 2009-11-10 16:04:05.123456789 -0700 PDT 2009-11-11 04:34:20.123456789 +0530 +0530
	// time: 11:04PM
	// rfc: 2009-11-10T23:04:05Z
}

func ExampleTime_GoString() {
	t := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
	fmt.Println(t.GoString())
	fmt.Println(t.Add(1 * time.Minute).GoString())
	fmt.Println(t.AddDate(0, 1, 0).In(time.FixedZone("Odd \"zone\"", 3600)).GoString())
	fmt.Println(t.Local().Location().String(), time.Local.String(), time.UTC.String(), t.UTC().Location().String())
	// Output:
	// time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
	// time.Date(2009, time.November, 10, 23, 1, 0, 0, time.UTC)
	// time.Date(2009, time.December, 11, 0, 0, 0, 0, time.Location("Odd \"zone\""))
	// Local Local UTC UTC
}

type pv struct{ layout, value string }

func ExampleParse() {
	for _, c := range []pv{
		{time.RFC3339, "2006-01-02T15:04:05Z"},
		{time.RFC3339, "2006-01-02T15:04:05+07:00"},
		{time.RFC3339Nano, "2006-01-02T15:04:05.999999999-07:00"},
		{time.RFC3339, "2006-01-02T15:04:05.123+01:30"},
		{time.RFC1123, "Mon, 02 Jan 2006 15:04:05 UTC"},
		{time.RFC1123Z, "Mon, 02 Jan 2006 15:04:05 -0800"},
		{time.RFC850, "Monday, 02-Jan-06 15:04:05 GMT+3"},
		{time.ANSIC, "Thu Feb  4 21:00:57 2010"},
		{time.Kitchen, "3:04PM"},
		{time.DateOnly, "2023-02-29"},
		{time.DateTime, "2023-12-31 23:59:60"},
		{"Jan _2 2006 __2", "Feb  3 2013  34"},
		{"2006 002", "2012 060"},
		{"2006-01-02 15:04:05.000", "2011-03-04 05:06:07.891"},
		{"2006-01-02 15:04:05", "2011-03-04 05:06:07.891234"},
		{"2006-01-02 15:04:05,999", "2011-03-04 05:06:07,8"},
		{"Jan 2 2006 3:04pm", "jan 5 2010 12:30am"},
		{"2006-01-02", "2006-01-02x"},
		{"2006-01-02", "2006-13-02"},
		{"2006-01-02 15:04", "2006-01-02 25:04"},
		{"2006-01-02 MST", "2006-01-02 EST"},
		{"2006-01-02 -0700", "2006-01-02 +0530"},
		{time.RFC3339, "2006-01-02T15:04:05"},
		{time.RFC3339, "not a time"},
	} {
		t, err := time.Parse(c.layout, c.value)
		if err != nil {
			fmt.Println("error:", err.Error())
			var pe *time.ParseError
			if errors.As(err, &pe) {
				fmt.Println("  layout", pe.Layout, "value", pe.Value, "elems", pe.LayoutElem, "/", pe.ValueElem, "msg["+pe.Message+"]")
			}
			continue
		}
		name, off := t.Zone()
		fmt.Println(t.String(), "|", name, off)
	}
	ny, _ := time.LoadLocation("America/New_York")
	for _, v := range []string{"Jul 9, 2012 at 5:02am (EDT)", "Jan 9, 2012 at 5:02am (EST)", "Jan 9, 2012 at 5:02am (XYZ)"} {
		t, err := time.ParseInLocation("Jan 2, 2006 at 3:04pm (MST)", v, ny)
		fmt.Println(t.String(), err)
	}
	t, err := time.ParseInLocation(time.DateTime, "2012-07-09 05:02:00", ny)
	fmt.Println(t.String(), err)
	t, err = time.ParseInLocation(time.RFC3339, "2012-07-09T05:02:00-04:00", ny)
	fmt.Println(t.String(), t.Location().String(), err)
	// Output:
	// 2006-01-02 15:04:05 +0000 UTC | UTC 0
	// 2006-01-02 15:04:05 +0700 +0700 |  25200
	// 2006-01-02 15:04:05.999999999 -0700 -0700 |  -25200
	// 2006-01-02 15:04:05.123 +0130 +0130 |  5400
	// 2006-01-02 15:04:05 +0000 UTC | UTC 0
	// 2006-01-02 15:04:05 -0800 -0800 |  -28800
	// 2006-01-02 18:04:05 +0300 GMT+3 | GMT+3 10800
	// 2010-02-04 21:00:57 +0000 UTC | UTC 0
	// 0000-01-01 15:04:00 +0000 UTC | UTC 0
	// error: parsing time "2023-02-29": day out of range
	//   layout 2006-01-02 value 2023-02-29 elems  /  msg[: day out of range]
	// error: parsing time "2023-12-31 23:59:60": second out of range
	//   layout 2006-01-02 15:04:05 value 2023-12-31 23:59:60 elems 05 /  msg[: second out of range]
	// 2013-02-03 00:00:00 +0000 UTC | UTC 0
	// 2012-02-29 00:00:00 +0000 UTC | UTC 0
	// 2011-03-04 05:06:07.891 +0000 UTC | UTC 0
	// 2011-03-04 05:06:07.891234 +0000 UTC | UTC 0
	// 2011-03-04 05:06:07.8 +0000 UTC | UTC 0
	// 2010-01-05 00:30:00 +0000 UTC | UTC 0
	// error: parsing time "2006-01-02x": extra text: "x"
	//   layout 2006-01-02 value 2006-01-02x elems  / x msg[: extra text: "x"]
	// error: parsing time "2006-13-02": month out of range
	//   layout 2006-01-02 value 2006-13-02 elems 01 / -02 msg[: month out of range]
	// error: parsing time "2006-01-02 25:04": hour out of range
	//   layout 2006-01-02 15:04 value 2006-01-02 25:04 elems 15 / :04 msg[: hour out of range]
	// 2006-01-02 00:00:00 +0000 EST | EST 0
	// 2006-01-02 00:00:00 +0530 +0530 |  19800
	// error: parsing time "2006-01-02T15:04:05" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "Z07:00"
	//   layout 2006-01-02T15:04:05Z07:00 value 2006-01-02T15:04:05 elems Z07:00 /  msg[]
	// error: parsing time "not a time" as "2006-01-02T15:04:05Z07:00": cannot parse "not a time" as "2006"
	//   layout 2006-01-02T15:04:05Z07:00 value not a time elems 2006 / not a time msg[]
	// 2012-07-09 05:02:00 -0400 EDT <nil>
	// 2012-01-09 05:02:00 -0500 EST <nil>
	// 2012-01-09 05:02:00 +0000 XYZ <nil>
	// 2012-07-09 05:02:00 -0400 EDT <nil>
	// 2012-07-09 05:02:00 -0400 EDT America/New_York <nil>
}

func ExampleUnix() {
	t := time.Unix(1257894000, 123)
	fmt.Println(t.UTC().String(), t.Unix(), t.UnixMilli(), t.UnixMicro(), t.UnixNano())
	fmt.Println(time.Unix(0, -1).UTC().String(), time.Unix(-1, 2000000000).UTC().String(), time.Unix(1, -3000000000).UTC().String())
	fmt.Println(time.UnixMilli(1257894000123).UTC().String(), time.UnixMicro(-1257894000123456).UTC().String())
	fmt.Println(time.Unix(1257894000, 0).Location().String())
	// Output:
	// 2009-11-10 23:00:00.000000123 +0000 UTC 1257894000 1257894000000 1257894000000000 1257894000000000123
	// 1969-12-31 23:59:59.999999999 +0000 UTC 1970-01-01 00:00:01 +0000 UTC 1969-12-31 23:59:58 +0000 UTC
	// 2009-11-10 23:00:00.123 +0000 UTC 1930-02-21 00:59:59.876544 +0000 UTC
	// Local
}

func ExampleTime_Round() {
	t := time.Date(2009, time.November, 10, 23, 34, 56, 789012345, time.UTC)
	for _, d := range []time.Duration{0, time.Nanosecond, 10 * time.Nanosecond, time.Microsecond, time.Millisecond, time.Second,
		2 * time.Second, time.Minute, 7 * time.Minute, time.Hour, 24 * time.Hour, 1000 * time.Hour, -time.Second} {
		fmt.Println(d.String(), t.Round(d).Format(time.RFC3339Nano), t.Truncate(d).Format(time.RFC3339Nano))
	}
	old := time.Date(-300, time.March, 1, 11, 30, 0, 500, time.UTC)
	fmt.Println(old.Round(time.Hour).String(), old.Truncate(time.Hour).String(), old.Round(3*time.Nanosecond).String())
	// Output:
	// 0s 2009-11-10T23:34:56.789012345Z 2009-11-10T23:34:56.789012345Z
	// 1ns 2009-11-10T23:34:56.789012345Z 2009-11-10T23:34:56.789012345Z
	// 10ns 2009-11-10T23:34:56.78901235Z 2009-11-10T23:34:56.78901234Z
	// 1µs 2009-11-10T23:34:56.789012Z 2009-11-10T23:34:56.789012Z
	// 1ms 2009-11-10T23:34:56.789Z 2009-11-10T23:34:56.789Z
	// 1s 2009-11-10T23:34:57Z 2009-11-10T23:34:56Z
	// 2s 2009-11-10T23:34:56Z 2009-11-10T23:34:56Z
	// 1m0s 2009-11-10T23:35:00Z 2009-11-10T23:34:00Z
	// 7m0s 2009-11-10T23:36:00Z 2009-11-10T23:29:00Z
	// 1h0m0s 2009-11-11T00:00:00Z 2009-11-10T23:00:00Z
	// 24h0m0s 2009-11-11T00:00:00Z 2009-11-10T00:00:00Z
	// 1000h0m0s 2009-10-29T08:00:00Z 2009-10-29T08:00:00Z
	// -1s 2009-11-10T23:34:56.789012345Z 2009-11-10T23:34:56.789012345Z
	// -0300-03-01 12:00:00 +0000 UTC -0300-03-01 11:00:00 +0000 UTC -0300-03-01 11:30:00.000000501 +0000 UTC
}

func ExampleLoadLocation() {
	for _, name := range []string{"", "UTC", "America/New_York", "Asia/Shanghai", "Europe/Berlin", "Australia/Sydney", "Asia/Kolkata", "Etc/GMT+5"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println("loc", loc.String())
		for _, t := range []time.Time{
			time.Date(2009, time.January, 10, 12, 0, 0, 0, time.UTC),
			time.Date(2009, time.July, 10, 12, 0, 0, 0, time.UTC),
			time.Date(1900, time.July, 10, 12, 0, 0, 0, time.UTC),
			time.Date(2077, time.July, 10, 12, 0, 0, 0, time.UTC),
		} {
			lt := t.In(loc)
			zn, off := lt.Zone()
			s, e := lt.ZoneBounds()
			fmt.Println(" ", lt.String(), zn, off, lt.IsDST(), lt.Location().String(), s.String(), e.String())
		}
		d := time.Date(2021, time.March, 14, 2, 30, 0, 0, loc)
		fmt.Println(" ", d.String())
	}
	for _, name := range []string{"Nowhere/Foo", "../etc/passwd", "/etc/localtime", "Local"} {
		loc, err := time.LoadLocation(name)
		fmt.Println(loc.String(), err)
	}
	// Output:
	// loc UTC
	//   2009-01-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2009-07-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   1900-07-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2077-07-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2021-03-14 02:30:00 +0000 UTC
	// loc UTC
	//   2009-01-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2009-07-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   1900-07-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2077-07-10 12:00:00 +0000 UTC UTC 0 false UTC 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2021-03-14 02:30:00 +0000 UTC
	// loc America/New_York
	//   2009-01-10 07:00:00 -0500 EST EST -18000 false America/New_York 2008-11-02 01:00:00 -0500 EST 2009-03-08 03:00:00 -0400 EDT
	//   2009-07-10 08:00:00 -0400 EDT EDT -14400 true America/New_York 2009-03-08 03:00:00 -0400 EDT 2009-11-01 01:00:00 -0500 EST
	//   1900-07-10 07:00:00 -0500 EST EST -18000 false America/New_York 1883-11-18 12:00:00 -0500 EST 1918-03-31 03:00:00 -0400 EDT
	//   2077-07-10 08:00:00 -0400 EDT EDT -14400 true America/New_York 2077-03-14 03:00:00 -0400 EDT 2077-11-07 01:00:00 -0500 EST
	//   2021-03-14 01:30:00 -0500 EST
	// loc Asia/Shanghai
	//   2009-01-10 20:00:00 +0800 CST CST 28800 false Asia/Shanghai 1991-09-15 01:00:00 +0800 CST 0001-01-01 00:00:00 +0000 UTC
	//   2009-07-10 20:00:00 +0800 CST CST 28800 false Asia/Shanghai 1991-09-15 01:00:00 +0800 CST 0001-01-01 00:00:00 +0000 UTC
	//   1900-07-10 20:05:43 +0805 LMT LMT 29143 false Asia/Shanghai 0001-01-01 00:00:00 +0000 UTC 1900-12-31 23:54:17 +0800 CST
	//   2077-07-10 20:00:00 +0800 CST CST 28800 false Asia/Shanghai 1991-09-15 01:00:00 +0800 CST 0001-01-01 00:00:00 +0000 UTC
	//   2021-03-14 02:30:00 +0800 CST
	// loc Europe/Berlin
	//   2009-01-10 13:00:00 +0100 CET CET 3600 false Europe/Berlin 2008-10-26 02:00:00 +0100 CET 2009-03-29 03:00:00 +0200 CEST
	//   2009-07-10 14:00:00 +0200 CEST CEST 7200 true Europe/Berlin 2009-03-29 03:00:00 +0200 CEST 2009-10-25 02:00:00 +0100 CET
	//   1900-07-10 13:00:00 +0100 CET CET 3600 false Europe/Berlin 1893-04-01 00:06:32 +0100 CET 1916-05-01 00:00:00 +0200 CEST
	//   2077-07-10 14:00:00 +0200 CEST CEST 7200 true Europe/Berlin 2077-03-28 03:00:00 +0200 CEST 2077-10-31 02:00:00 +0100 CET
	//   2021-03-14 02:30:00 +0100 CET
	// loc Australia/Sydney
	//   2009-01-10 23:00:00 +1100 AEDT AEDT 39600 true Australia/Sydney 2008-10-05 03:00:00 +1100 AEDT 2009-04-05 02:00:00 +1000 AEST
	//   2009-07-10 22:00:00 +1000 AEST AEST 36000 false Australia/Sydney 2009-04-05 02:00:00 +1000 AEST 2009-10-04 03:00:00 +1100 AEDT
	//   1900-07-10 22:00:00 +1000 AEST AEST 36000 false Australia/Sydney 1895-01-31 23:55:08 +1000 AEST 1917-01-01 03:00:00 +1100 AEDT
	//   2077-07-10 22:00:00 +1000 AEST AEST 36000 false Australia/Sydney 2077-04-04 02:00:00 +1000 AEST 2077-10-03 03:00:00 +1100 AEDT
	//   2021-03-14 02:30:00 +1100 AEDT
	// loc Asia/Kolkata
	//   2009-01-10 17:30:00 +0530 IST IST 19800 false Asia/Kolkata 1945-10-14 23:00:00 +0530 IST 0001-01-01 00:00:00 +0000 UTC
	//   2009-07-10 17:30:00 +0530 IST IST 19800 false Asia/Kolkata 1945-10-14 23:00:00 +0530 IST 0001-01-01 00:00:00 +0000 UTC
	//   1900-07-10 17:21:10 +0521 MMT MMT 19270 false Asia/Kolkata 1869-12-31 23:27:50 +0521 MMT 1906-01-01 00:08:50 +0530 IST
	//   2077-07-10 17:30:00 +0530 IST IST 19800 false Asia/Kolkata 1945-10-14 23:00:00 +0530 IST 0001-01-01 00:00:00 +0000 UTC
	//   2021-03-14 02:30:00 +0530 IST
	// loc Etc/GMT+5
	//   2009-01-10 07:00:00 -0500 -05 -05 -18000 false Etc/GMT+5 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2009-07-10 07:00:00 -0500 -05 -05 -18000 false Etc/GMT+5 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   1900-07-10 07:00:00 -0500 -05 -05 -18000 false Etc/GMT+5 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2077-07-10 07:00:00 -0500 -05 -05 -18000 false Etc/GMT+5 0001-01-01 00:00:00 +0000 UTC 0001-01-01 00:00:00 +0000 UTC
	//   2021-03-14 02:30:00 -0500 -05
	// UTC unknown time zone Nowhere/Foo
	// UTC time: invalid location name
	// UTC time: invalid location name
	// Local <nil>
}

func ExampleFixedZone() {
	loc := time.FixedZone("UTC-8", -8*60*60)
	t := time.Date(2009, time.November, 10, 23, 0, 0, 0, loc)
	fmt.Println("The time is:", t.Format(time.RFC822), loc.String())
	name, off := t.Zone()
	s, e := t.ZoneBounds()
	fmt.Println(name, off, s.IsZero(), e.IsZero(), t.UTC().String())
	fmt.Println("["+time.FixedZone("", 3600).String()+"]", "["+time.FixedZone("", 3600*30).String()+"]")
	t2 := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.FixedZone("", 3600*5+60*45))
	fmt.Println(t2.String(), t2.Format(time.RFC3339))
	// Output:
	// The time is: 10 Nov 09 23:00 UTC-8 UTC-8
	// UTC-8 -28800 true true 2009-11-11 07:00:00 +0000 UTC
	// [] []
	// 2009-11-10 23:00:00 +0545 +0545 2009-11-10T23:00:00+05:45
}

func ExampleTime_Add() {
	start := time.Date(2009, 1, 1, 12, 0, 0, 0, time.UTC)
	afterTenSeconds := start.Add(time.Second * 10)
	afterTenMinutes := start.Add(time.Minute * 10)
	afterTenHours := start.Add(time.Hour * 10)
	afterTenDays := start.Add(time.Hour * 24 * 10)
	fmt.Println(start.String(), afterTenSeconds.String(), afterTenMinutes.String(), afterTenHours.String(), afterTenDays.String())
	fmt.Println(start.Add(-1).String(), start.Add(1<<63-1).String(), start.Add(-1<<63).String())
	fmt.Println(start.AddDate(0, 0, 1).String(), start.AddDate(0, 1, 0).String(), start.AddDate(1, 0, 0).String(),
		time.Date(2023, 1, 31, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0).String(), start.AddDate(-1, -13, -400).String())
	end := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC)
	fmt.Println(end.Sub(start).String(), start.Sub(end).String(),
		time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).Sub(time.Date(2300, 1, 1, 0, 0, 0, 0, time.UTC)).String(),
		time.Date(2300, 1, 1, 0, 0, 0, 0, time.UTC).Sub(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)).String())
	fmt.Println(start.After(end), start.Before(end), end.After(start), end.Before(start), start.Equal(start.In(time.FixedZone("x", 7200))))
	fmt.Println(start.Compare(end), end.Compare(start), start.Compare(start.Add(0)), start.Compare(start.Add(1)))
	// Output:
	// 2009-01-01 12:00:00 +0000 UTC 2009-01-01 12:00:10 +0000 UTC 2009-01-01 12:10:00 +0000 UTC 2009-01-01 22:00:00 +0000 UTC 2009-01-11 12:00:00 +0000 UTC
	// 2009-01-01 11:59:59.999999999 +0000 UTC 2301-04-13 11:47:16.854775807 +0000 UTC 1716-09-22 12:12:43.145224192 +0000 UTC
	// 2009-01-02 12:00:00 +0000 UTC 2009-02-01 12:00:00 +0000 UTC 2010-01-01 12:00:00 +0000 UTC 2023-03-03 00:00:00 +0000 UTC 2005-10-27 12:00:00 +0000 UTC
	// -78912h0m0s 78912h0m0s -2562047h47m16.854775808s 2562047h47m16.854775807s
	// true false false true true
	// 1 -1 0 -1
}

func ExampleTime_MarshalJSON() {
	t := time.Date(2009, time.November, 10, 23, 4, 5, 6000, time.FixedZone("", -3*3600-30*60))
	b, err := t.MarshalJSON()
	fmt.Println(string(b), err)
	var u time.Time
	err = u.UnmarshalJSON(b)
	fmt.Println(u.String(), err, u.Equal(t))
	fmt.Println(u.UnmarshalJSON([]byte("null")), u.UnmarshalJSON([]byte("2009")))
	b, err = t.MarshalText()
	fmt.Println(string(b), err)
	err = u.UnmarshalText([]byte("2001-02-03T04:05:06.007+08:00"))
	// The zone's name is the local zone's when its offset is +08:00.
	fmt.Println(u.Format("2006-01-02 15:04:05.000 -0700"), err)
	b, err = t.AppendText([]byte("at "))
	fmt.Println(string(b), err)
	_, err = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC).MarshalJSON()
	fmt.Println(err)
	_, err = time.Date(2000, 1, 1, 0, 0, 0, 0, time.FixedZone("", 24*3600)).MarshalText()
	fmt.Println(err)
	fmt.Println(u.UnmarshalText([]byte("bad")))
	// Output:
	// "2009-11-10T23:04:05.000006-03:30" <nil>
	// 2009-11-10 23:04:05.000006 -0330 -0330 <nil> true
	// <nil> Time.UnmarshalJSON: input is not a JSON string
	// 2009-11-10T23:04:05.000006-03:30 <nil>
	// 2001-02-03 04:05:06.007 +0800 <nil>
	// at 2009-11-10T23:04:05.000006-03:30 <nil>
	// Time.MarshalJSON: year outside of range [0,9999]
	// Time.MarshalText: timezone hour outside of range [0,23]
	// parsing time "bad" as "2006-01-02T15:04:05Z07:00": cannot parse "bad" as "2006"
}

func ExampleTime_MarshalBinary() {
	t := time.Date(2009, time.November, 10, 23, 4, 5, 6000, time.FixedZone("", 5*3600+30*60))
	b, err := t.MarshalBinary()
	fmt.Println(b, err)
	var u time.Time
	fmt.Println(u.UnmarshalBinary(b), u.String(), u.Equal(t))
	b, _ = time.Date(2009, time.November, 10, 23, 4, 5, 6000, time.UTC).AppendBinary([]byte{9})
	fmt.Println(b)
	b, _ = time.Date(1850, time.November, 10, 23, 4, 5, 6000, time.FixedZone("LMT", 3600+7)).GobEncode()
	fmt.Println(b, u.GobDecode(b), u.String())
	fmt.Println(u.UnmarshalBinary(nil), u.UnmarshalBinary([]byte{3}), u.UnmarshalBinary([]byte{1, 2}))
	_, err = time.Date(2000, 1, 1, 0, 0, 0, 0, time.FixedZone("", -60)).MarshalBinary()
	fmt.Println(err)
	// Output:
	// [1 0 0 0 14 194 139 155 13 0 0 23 112 1 74] <nil>
	// <nil> 2009-11-10 23:04:05.000006 +0530 +0530 true
	// [9 1 0 0 0 14 194 139 232 101 0 0 23 112 255 255]
	// [2 0 0 0 13 151 121 115 78 0 0 23 112 0 60 7] <nil> 1850-11-10 23:04:05.000006 +0100 +0100
	// Time.UnmarshalBinary: no data Time.UnmarshalBinary: unsupported version Time.UnmarshalBinary: invalid length
	// Time.MarshalBinary: unexpected zone offset
}

func ExampleNow() {
	start := time.Now()
	fmt.Println(start.Year() >= 2024, start.Location().String(), time.Since(start) >= 0, time.Until(start) <= 0)
	time.Sleep(2 * time.Millisecond)
	fmt.Println(time.Since(start) >= 2*time.Millisecond, time.Now().After(start), start.Round(0).Equal(start))
	fmt.Println(time.Until(start.Add(time.Hour)) > 59*time.Minute, time.Now().Sub(start) < time.Minute)
	// Output:
	// true Local true true
	// true true true
	// true true
}

func ExampleNewTimer() {
	t := time.NewTimer(5 * time.Millisecond)
	start := time.Now()
	fired := <-t.C
	fmt.Println("fired", fired.After(start.Add(-time.Second)), time.Since(start) < 5*time.Second)
	fmt.Println(t.Stop(), t.Reset(time.Hour), t.Stop(), t.Stop())
	t.Reset(time.Millisecond)
	<-t.C
	fmt.Println("reset fired")
	done := make(chan int, 1)
	time.AfterFunc(time.Millisecond, func() { done <- 7 })
	fmt.Println("AfterFunc", <-done)
	never := time.AfterFunc(time.Hour, func() { done <- 8 })
	fmt.Println(never.Stop(), never.Stop())
	tk := time.NewTicker(2 * time.Millisecond)
	for i := 0; i < 3; i++ {
		<-tk.C
	}
	tk.Reset(time.Millisecond)
	<-tk.C
	tk.Stop()
	fmt.Println("ticked")
	tc := time.Tick(time.Millisecond)
	<-tc
	select {
	case <-time.After(time.Millisecond):
		fmt.Println("after")
	}
	// Output:
	// fired true true
	// false false true false
	// reset fired
	// AfterFunc 7
	// true false
	// ticked
	// after
}

func ExampleLoadLocationFromTZData() {
	data, err := os.ReadFile("/usr/share/zoneinfo/Asia/Tokyo")
	fmt.Println(err)
	loc, err := time.LoadLocationFromTZData("Tokyo", data)
	fmt.Println(loc.String(), err)
	t := time.Date(1950, time.July, 1, 0, 0, 0, 0, loc)
	fmt.Println(t.String(), t.UTC().String())
	_, err = time.LoadLocationFromTZData("bad", []byte("TZif2 not really"))
	fmt.Println(err)
	var tm *time.Timer = time.NewTimer(time.Hour)
	var tk *time.Ticker = time.NewTicker(time.Hour)
	fmt.Println(tm.Stop())
	tk.Stop()
	// Output:
	// <nil>
	// Tokyo <nil>
	// 1950-07-01 00:00:00 +1000 JDT 1950-06-30 14:00:00 +0000 UTC
	// malformed time zone information
	// true
}

var benchSink int

func BenchmarkFormat(b *testing.B) {
	t := time.Date(2009, time.November, 10, 23, 4, 5, 123456789, time.FixedZone("PDT", -7*3600))
	for i := 0; i < b.N; i++ {
		benchSink += len(t.Format(time.RFC1123Z)) + len(t.Format(time.RFC3339Nano))
	}
}

func BenchmarkParse(b *testing.B) {
	for i := 0; i < b.N; i++ {
		t, _ := time.Parse(time.RFC1123Z, "Tue, 10 Nov 2009 23:04:05 -0700")
		u, _ := time.Parse(time.RFC3339, "2009-11-10T23:04:05.123-07:00")
		benchSink += t.Day() + u.Second()
	}
}

func BenchmarkDate(b *testing.B) {
	ny, _ := time.LoadLocation("America/New_York")
	for i := 0; i < b.N; i++ {
		t := time.Date(2009, time.November, 10, 23, i%60, 5, 0, ny)
		y, m, d := t.Date()
		benchSink += y + int(m) + d + t.Hour()
	}
}

func BenchmarkNow(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchSink += time.Now().Nanosecond() & 1
	}
}

func BenchmarkDurationString(b *testing.B) {
	for i := 0; i < b.N; i++ {
		benchSink += len(time.Duration(i * 1234567).String())
	}
}
