package strconv_test

import (
	"errors"
	"fmt"
	"strconv"
	"testing"
)

func numErr(err error) string {
	var ne *strconv.NumError
	if errors.As(err, &ne) {
		return fmt.Sprintf("[%s %q syntax=%v range=%v]", ne.Func, ne.Num, ne.Err == strconv.ErrSyntax, ne.Err == strconv.ErrRange)
	}
	return "[no NumError]"
}

type pi struct {
	s       string
	base    int
	bitSize int
}

type uc struct {
	s string
	q byte
}

func Example_ints() {
	fmt.Println(strconv.IntSize, strconv.Itoa(0), strconv.Itoa(-9223372036854775807-1), strconv.Itoa(123456789))
	for _, b := range []int{2, 8, 10, 16, 36} {
		fmt.Println(b, strconv.FormatInt(-255, b), strconv.FormatUint(^uint64(0), b))
	}
	for _, s := range []string{"0", "42", "-42", "+7", "", "-", "+", "12a", "9223372036854775807", "9223372036854775808", "-9223372036854775808", "-9223372036854775809", "1_000", "123456789012345678", "1234567890123456789"} {
		v, err := strconv.Atoi(s)
		fmt.Printf("Atoi(%q) = %d %v %s\n", s, v, err, numErr(err))
	}
	for _, c := range []pi{{"0x1F", 0, 64}, {"0X_1f", 0, 64}, {"0b101", 0, 8}, {"0o17", 0, 16}, {"017", 0, 32}, {"-0x80", 0, 8}, {"0x80", 0, 8}, {"-129", 10, 8}, {"127", 10, 8}, {"zz", 36, 64}, {"ZZ", 36, 64}, {"1_000", 0, 64}, {"1__0", 0, 64}, {"_10", 0, 64}, {"10_", 0, 64}, {"1_0", 10, 64}, {"12", 1, 64}, {"12", 37, 64}, {"12", 10, 65}, {"12", 10, -1}, {"0x", 0, 64}, {"08", 0, 64}, {"-", 10, 64}, {"99999999999999999999", 10, 64}, {"-99999999999999999999", 10, 64}, {"2147483648", 10, 32}, {"-2147483648", 10, 32}, {"1", 10, 0}} {
		v, err := strconv.ParseInt(c.s, c.base, c.bitSize)
		fmt.Printf("ParseInt(%q,%d,%d) = %d %v %s\n", c.s, c.base, c.bitSize, v, err, numErr(err))
	}
	for _, c := range []pi{{"255", 10, 8}, {"256", 10, 8}, {"18446744073709551615", 10, 64}, {"18446744073709551616", 10, 64}, {"-1", 10, 64}, {"+1", 10, 64}, {"0xFFFF", 0, 16}, {"0x10000", 0, 16}, {"777", 8, 0}, {"1_2", 0, 0}, {"", 10, 64}, {"5", 99, 64}} {
		v, err := strconv.ParseUint(c.s, c.base, c.bitSize)
		fmt.Printf("ParseUint(%q,%d,%d) = %d %v %s\n", c.s, c.base, c.bitSize, v, err, numErr(err))
	}
	for _, s := range []string{"1", "t", "T", "TRUE", "true", "True", "0", "f", "F", "FALSE", "false", "False", "yes", "", "tRUE"} {
		v, err := strconv.ParseBool(s)
		fmt.Printf("ParseBool(%q) = %v %v\n", s, v, err)
	}
	fmt.Println(strconv.FormatBool(true), strconv.FormatBool(false))
	// Output:
	// 64 0 -9223372036854775808 123456789
	// 2 -11111111 1111111111111111111111111111111111111111111111111111111111111111
	// 8 -377 1777777777777777777777
	// 10 -255 18446744073709551615
	// 16 -ff ffffffffffffffff
	// 36 -73 3w5e11264sgsf
	// Atoi("0") = 0 <nil> [no NumError]
	// Atoi("42") = 42 <nil> [no NumError]
	// Atoi("-42") = -42 <nil> [no NumError]
	// Atoi("+7") = 7 <nil> [no NumError]
	// Atoi("") = 0 strconv.Atoi: parsing "": invalid syntax [Atoi "" syntax=true range=false]
	// Atoi("-") = 0 strconv.Atoi: parsing "-": invalid syntax [Atoi "-" syntax=true range=false]
	// Atoi("+") = 0 strconv.Atoi: parsing "+": invalid syntax [Atoi "+" syntax=true range=false]
	// Atoi("12a") = 0 strconv.Atoi: parsing "12a": invalid syntax [Atoi "12a" syntax=true range=false]
	// Atoi("9223372036854775807") = 9223372036854775807 <nil> [no NumError]
	// Atoi("9223372036854775808") = 9223372036854775807 strconv.Atoi: parsing "9223372036854775808": value out of range [Atoi "9223372036854775808" syntax=false range=true]
	// Atoi("-9223372036854775808") = -9223372036854775808 <nil> [no NumError]
	// Atoi("-9223372036854775809") = -9223372036854775808 strconv.Atoi: parsing "-9223372036854775809": value out of range [Atoi "-9223372036854775809" syntax=false range=true]
	// Atoi("1_000") = 0 strconv.Atoi: parsing "1_000": invalid syntax [Atoi "1_000" syntax=true range=false]
	// Atoi("123456789012345678") = 123456789012345678 <nil> [no NumError]
	// Atoi("1234567890123456789") = 1234567890123456789 <nil> [no NumError]
	// ParseInt("0x1F",0,64) = 31 <nil> [no NumError]
	// ParseInt("0X_1f",0,64) = 31 <nil> [no NumError]
	// ParseInt("0b101",0,8) = 5 <nil> [no NumError]
	// ParseInt("0o17",0,16) = 15 <nil> [no NumError]
	// ParseInt("017",0,32) = 15 <nil> [no NumError]
	// ParseInt("-0x80",0,8) = -128 <nil> [no NumError]
	// ParseInt("0x80",0,8) = 127 strconv.ParseInt: parsing "0x80": value out of range [ParseInt "0x80" syntax=false range=true]
	// ParseInt("-129",10,8) = -128 strconv.ParseInt: parsing "-129": value out of range [ParseInt "-129" syntax=false range=true]
	// ParseInt("127",10,8) = 127 <nil> [no NumError]
	// ParseInt("zz",36,64) = 1295 <nil> [no NumError]
	// ParseInt("ZZ",36,64) = 1295 <nil> [no NumError]
	// ParseInt("1_000",0,64) = 1000 <nil> [no NumError]
	// ParseInt("1__0",0,64) = 0 strconv.ParseInt: parsing "1__0": invalid syntax [ParseInt "1__0" syntax=true range=false]
	// ParseInt("_10",0,64) = 0 strconv.ParseInt: parsing "_10": invalid syntax [ParseInt "_10" syntax=true range=false]
	// ParseInt("10_",0,64) = 0 strconv.ParseInt: parsing "10_": invalid syntax [ParseInt "10_" syntax=true range=false]
	// ParseInt("1_0",10,64) = 0 strconv.ParseInt: parsing "1_0": invalid syntax [ParseInt "1_0" syntax=true range=false]
	// ParseInt("12",1,64) = 0 strconv.ParseInt: parsing "12": invalid base 1 [ParseInt "12" syntax=false range=false]
	// ParseInt("12",37,64) = 0 strconv.ParseInt: parsing "12": invalid base 37 [ParseInt "12" syntax=false range=false]
	// ParseInt("12",10,65) = 0 strconv.ParseInt: parsing "12": invalid bit size 65 [ParseInt "12" syntax=false range=false]
	// ParseInt("12",10,-1) = 0 strconv.ParseInt: parsing "12": invalid bit size -1 [ParseInt "12" syntax=false range=false]
	// ParseInt("0x",0,64) = 0 strconv.ParseInt: parsing "0x": invalid syntax [ParseInt "0x" syntax=true range=false]
	// ParseInt("08",0,64) = 0 strconv.ParseInt: parsing "08": invalid syntax [ParseInt "08" syntax=true range=false]
	// ParseInt("-",10,64) = 0 strconv.ParseInt: parsing "-": invalid syntax [ParseInt "-" syntax=true range=false]
	// ParseInt("99999999999999999999",10,64) = 9223372036854775807 strconv.ParseInt: parsing "99999999999999999999": value out of range [ParseInt "99999999999999999999" syntax=false range=true]
	// ParseInt("-99999999999999999999",10,64) = -9223372036854775808 strconv.ParseInt: parsing "-99999999999999999999": value out of range [ParseInt "-99999999999999999999" syntax=false range=true]
	// ParseInt("2147483648",10,32) = 2147483647 strconv.ParseInt: parsing "2147483648": value out of range [ParseInt "2147483648" syntax=false range=true]
	// ParseInt("-2147483648",10,32) = -2147483648 <nil> [no NumError]
	// ParseInt("1",10,0) = 1 <nil> [no NumError]
	// ParseUint("255",10,8) = 255 <nil> [no NumError]
	// ParseUint("256",10,8) = 255 strconv.ParseUint: parsing "256": value out of range [ParseUint "256" syntax=false range=true]
	// ParseUint("18446744073709551615",10,64) = 18446744073709551615 <nil> [no NumError]
	// ParseUint("18446744073709551616",10,64) = 18446744073709551615 strconv.ParseUint: parsing "18446744073709551616": value out of range [ParseUint "18446744073709551616" syntax=false range=true]
	// ParseUint("-1",10,64) = 0 strconv.ParseUint: parsing "-1": invalid syntax [ParseUint "-1" syntax=true range=false]
	// ParseUint("+1",10,64) = 0 strconv.ParseUint: parsing "+1": invalid syntax [ParseUint "+1" syntax=true range=false]
	// ParseUint("0xFFFF",0,16) = 65535 <nil> [no NumError]
	// ParseUint("0x10000",0,16) = 65535 strconv.ParseUint: parsing "0x10000": value out of range [ParseUint "0x10000" syntax=false range=true]
	// ParseUint("777",8,0) = 511 <nil> [no NumError]
	// ParseUint("1_2",0,0) = 12 <nil> [no NumError]
	// ParseUint("",10,64) = 0 strconv.ParseUint: parsing "": invalid syntax [ParseUint "" syntax=true range=false]
	// ParseUint("5",99,64) = 0 strconv.ParseUint: parsing "5": invalid base 99 [ParseUint "5" syntax=false range=false]
	// ParseBool("1") = true <nil>
	// ParseBool("t") = true <nil>
	// ParseBool("T") = true <nil>
	// ParseBool("TRUE") = true <nil>
	// ParseBool("true") = true <nil>
	// ParseBool("True") = true <nil>
	// ParseBool("0") = false <nil>
	// ParseBool("f") = false <nil>
	// ParseBool("F") = false <nil>
	// ParseBool("FALSE") = false <nil>
	// ParseBool("false") = false <nil>
	// ParseBool("False") = false <nil>
	// ParseBool("yes") = false strconv.ParseBool: parsing "yes": invalid syntax
	// ParseBool("") = false strconv.ParseBool: parsing "": invalid syntax
	// ParseBool("tRUE") = false strconv.ParseBool: parsing "tRUE": invalid syntax
	// true false
}

func Example_floats() {
	vals := []float64{0, 1, -1, 0.1, 1.0 / 3, 2.5, 3.5, -2.5, 123456789, 1e21, 1e20, 1.5e-7, 0.000123, 100, 1e6, 123456.789, 2.2250738585072014e-308, 1.7976931348623157e308, 3.4028234663852886e38, 1e-10, 0.5, 9.999999, 255.255, -0.0}
	// Subnormal literals are miscompiled by goc (bugs/strconv-2): parse them.
	for _, s := range []string{"5e-324", "1e-310", "-2.5e-320"} {
		v, _ := strconv.ParseFloat(s, 64)
		vals = append(vals, v)
	}
	fmts := []byte{'e', 'E', 'f', 'g', 'G', 'b', 'x', 'X'}
	for _, v := range vals {
		for _, f := range fmts {
			fmt.Printf("%s|%s|%s|%s;", strconv.FormatFloat(v, f, -1, 64), strconv.FormatFloat(v, f, 3, 64), strconv.FormatFloat(v, f, 0, 64), strconv.FormatFloat(v, f, -1, 32))
		}
		fmt.Println()
	}
	for _, p := range []int{1, 2, 5, 10, 17, 20} {
		fmt.Println(p, strconv.FormatFloat(1.0/3, 'g', p, 64), strconv.FormatFloat(2.0/3, 'e', p, 64), strconv.FormatFloat(1234.5678, 'f', p, 64), strconv.FormatFloat(0.1, 'x', p, 64), strconv.FormatFloat(1e23, 'G', p, 64))
	}
	big := 1e308
	inf := big * 10
	nan := inf - inf
	for _, f := range fmts {
		fmt.Print(strconv.FormatFloat(inf, f, -1, 64), " ", strconv.FormatFloat(-inf, f, 2, 64), " ", strconv.FormatFloat(nan, f, 2, 32), ";")
	}
	fmt.Println()
	fmt.Println(strconv.FormatFloat(1.5, 'z', -1, 64), strconv.FormatFloat(1.5, 'v', 2, 64), strconv.FormatFloat(1e40, 'g', -1, 32), strconv.FormatFloat(0.1, 'g', -1, 32), strconv.FormatFloat(16777217, 'f', -1, 32))
	for _, s := range []string{"0", "-0", "1", "+1.5", "-2.5e3", ".5", "5.", "1e", "1e+", "e5", ".", "", "-", "1_000.5", "1__0", "0x1p-2", "0x1.8p1", "0X1P+10", "0x1", "0x.8p1", "0x1p", "0x_1p0", "1e400", "-1e400", "1e-400", "4.9e-324", "2e-324", "inf", "+Inf", "-infinity", "INFINITY", "infin", "nan", "NaN", "nAn", "-nan", "1.7976931348623157e308", "1.7976931348623159e308", "179769313486231580793728971405301e276", "0.1", "123456789012345678901234567890", "3.14159265358979323846264338327950288", "1 ", " 1", "1.5.5", "0x1.fffffffffffff8p1023", "0x1.fffffffffffffp1023", "0x1p-1074", "0x1p-1075", "0x3p-1076", "1e23", "8.98846567431158e307", "4.940656458412465441765687928682213723651e-324", "0.0000000000000000000000000000000000000000000001"} {
		v, err := strconv.ParseFloat(s, 64)
		v32, err32 := strconv.ParseFloat(s, 32)
		fmt.Printf("ParseFloat(%q) = %v %v | %v %v %s\n", s, v, err, v32, err32, numErr(err32))
	}
	for _, s := range []string{"3.4028235e38", "3.4028236e38", "3.5e38", "1.401298464324817e-45", "7e-46", "1e-46", "1.000000059604644775390625", "1.0000000596046447753906251", "16777217", "16777219", "0.1", "1e10", "1e11", "123456789", "1.17549435e-38", "1.1754942e-38", "0x1.fffffep127", "0x1.ffffffp127", "0x1p-149", "0x1p-150", "-0x1.8p-149"} {
		v, err := strconv.ParseFloat(s, 32)
		fmt.Printf("ParseFloat32(%q) = %v %s %v\n", s, v, strconv.FormatFloat(v, 'g', -1, 32), err)
	}
	// Output:
	// 0e+00|0.000e+00|0e+00|0e+00;0E+00|0.000E+00|0E+00|0E+00;0|0.000|0|0;0|0|0|0;0|0|0|0;0p-1074|0p-1074|0p-1074|0p-149;0x0p+00|0x0.000p+00|0x0p+00|0x0p+00;0X0P+00|0X0.000P+00|0X0P+00|0X0P+00;
	// 1e+00|1.000e+00|1e+00|1e+00;1E+00|1.000E+00|1E+00|1E+00;1|1.000|1|1;1|1|1|1;1|1|1|1;4503599627370496p-52|4503599627370496p-52|4503599627370496p-52|8388608p-23;0x1p+00|0x1.000p+00|0x1p+00|0x1p+00;0X1P+00|0X1.000P+00|0X1P+00|0X1P+00;
	// -1e+00|-1.000e+00|-1e+00|-1e+00;-1E+00|-1.000E+00|-1E+00|-1E+00;-1|-1.000|-1|-1;-1|-1|-1|-1;-1|-1|-1|-1;-4503599627370496p-52|-4503599627370496p-52|-4503599627370496p-52|-8388608p-23;-0x1p+00|-0x1.000p+00|-0x1p+00|-0x1p+00;-0X1P+00|-0X1.000P+00|-0X1P+00|-0X1P+00;
	// 1e-01|1.000e-01|1e-01|1e-01;1E-01|1.000E-01|1E-01|1E-01;0.1|0.100|0|0.1;0.1|0.1|0.1|0.1;0.1|0.1|0.1|0.1;7205759403792794p-56|7205759403792794p-56|7205759403792794p-56|13421773p-27;0x1.999999999999ap-04|0x1.99ap-04|0x1p-03|0x1.99999ap-04;0X1.999999999999AP-04|0X1.99AP-04|0X1P-03|0X1.99999AP-04;
	// 3.333333333333333e-01|3.333e-01|3e-01|3.3333334e-01;3.333333333333333E-01|3.333E-01|3E-01|3.3333334E-01;0.3333333333333333|0.333|0|0.33333334;0.3333333333333333|0.333|0.3|0.33333334;0.3333333333333333|0.333|0.3|0.33333334;6004799503160661p-54|6004799503160661p-54|6004799503160661p-54|11184811p-25;0x1.5555555555555p-02|0x1.555p-02|0x1p-02|0x1.555556p-02;0X1.5555555555555P-02|0X1.555P-02|0X1P-02|0X1.555556P-02;
	// 2.5e+00|2.500e+00|2e+00|2.5e+00;2.5E+00|2.500E+00|2E+00|2.5E+00;2.5|2.500|2|2.5;2.5|2.5|2|2.5;2.5|2.5|2|2.5;5629499534213120p-51|5629499534213120p-51|5629499534213120p-51|10485760p-22;0x1.4p+01|0x1.400p+01|0x1p+01|0x1.4p+01;0X1.4P+01|0X1.400P+01|0X1P+01|0X1.4P+01;
	// 3.5e+00|3.500e+00|4e+00|3.5e+00;3.5E+00|3.500E+00|4E+00|3.5E+00;3.5|3.500|4|3.5;3.5|3.5|4|3.5;3.5|3.5|4|3.5;7881299347898368p-51|7881299347898368p-51|7881299347898368p-51|14680064p-22;0x1.cp+01|0x1.c00p+01|0x1p+02|0x1.cp+01;0X1.CP+01|0X1.C00P+01|0X1P+02|0X1.CP+01;
	// -2.5e+00|-2.500e+00|-2e+00|-2.5e+00;-2.5E+00|-2.500E+00|-2E+00|-2.5E+00;-2.5|-2.500|-2|-2.5;-2.5|-2.5|-2|-2.5;-2.5|-2.5|-2|-2.5;-5629499534213120p-51|-5629499534213120p-51|-5629499534213120p-51|-10485760p-22;-0x1.4p+01|-0x1.400p+01|-0x1p+01|-0x1.4p+01;-0X1.4P+01|-0X1.400P+01|-0X1P+01|-0X1.4P+01;
	// 1.23456789e+08|1.235e+08|1e+08|1.2345679e+08;1.23456789E+08|1.235E+08|1E+08|1.2345679E+08;123456789|123456789.000|123456789|123456790;1.23456789e+08|1.23e+08|1e+08|1.2345679e+08;1.23456789E+08|1.23E+08|1E+08|1.2345679E+08;8285044862877696p-26|8285044862877696p-26|8285044862877696p-26|15432099p+3;0x1.d6f3454p+26|0x1.d6fp+26|0x1p+27|0x1.d6f346p+26;0X1.D6F3454P+26|0X1.D6FP+26|0X1P+27|0X1.D6F346P+26;
	// 1e+21|1.000e+21|1e+21|1e+21;1E+21|1.000E+21|1E+21|1E+21;1000000000000000000000|1000000000000000000000.000|1000000000000000000000|1000000000000000000000;1e+21|1e+21|1e+21|1e+21;1E+21|1E+21|1E+21|1E+21;7629394531250000p+17|7629394531250000p+17|7629394531250000p+17|14210855p+46;0x1.b1ae4d6e2ef5p+69|0x1.b1bp+69|0x1p+70|0x1.b1ae4ep+69;0X1.B1AE4D6E2EF5P+69|0X1.B1BP+69|0X1P+70|0X1.B1AE4EP+69;
	// 1e+20|1.000e+20|1e+20|1e+20;1E+20|1.000E+20|1E+20|1E+20;100000000000000000000|100000000000000000000.000|100000000000000000000|100000000000000000000;1e+20|1e+20|1e+20|1e+20;1E+20|1E+20|1E+20|1E+20;6103515625000000p+14|6103515625000000p+14|6103515625000000p+14|11368684p+43;0x1.5af1d78b58c4p+66|0x1.5afp+66|0x1p+66|0x1.5af1d8p+66;0X1.5AF1D78B58C4P+66|0X1.5AFP+66|0X1P+66|0X1.5AF1D8P+66;
	// 1.5e-07|1.500e-07|1e-07|1.5e-07;1.5E-07|1.500E-07|1E-07|1.5E-07;0.00000015|0.000|0|0.00000015;1.5e-07|1.5e-07|1e-07|1.5e-07;1.5E-07|1.5E-07|1E-07|1.5E-07;5666839779443574p-75|5666839779443574p-75|5666839779443574p-75|10555312p-46;0x1.421f5f40d8376p-23|0x1.422p-23|0x1p-23|0x1.421f6p-23;0X1.421F5F40D8376P-23|0X1.422P-23|0X1P-23|0X1.421F6P-23;
	// 1.23e-04|1.230e-04|1e-04|1.23e-04;1.23E-04|1.230E-04|1E-04|1.23E-04;0.000123|0.000|0|0.000123;0.000123|0.000123|0.0001|0.000123;0.000123|0.000123|0.0001|0.000123;4537899042132550p-65|4537899042132550p-65|4537899042132550p-65|8452496p-36;0x1.01f31f46ed246p-13|0x1.01fp-13|0x1p-13|0x1.01f32p-13;0X1.01F31F46ED246P-13|0X1.01FP-13|0X1P-13|0X1.01F32P-13;
	// 1e+02|1.000e+02|1e+02|1e+02;1E+02|1.000E+02|1E+02|1E+02;100|100.000|100|100;100|100|1e+02|100;100|100|1E+02|100;7036874417766400p-46|7036874417766400p-46|7036874417766400p-46|13107200p-17;0x1.9p+06|0x1.900p+06|0x1p+07|0x1.9p+06;0X1.9P+06|0X1.900P+06|0X1P+07|0X1.9P+06;
	// 1e+06|1.000e+06|1e+06|1e+06;1E+06|1.000E+06|1E+06|1E+06;1000000|1000000.000|1000000|1000000;1e+06|1e+06|1e+06|1e+06;1E+06|1E+06|1E+06|1E+06;8589934592000000p-33|8589934592000000p-33|8589934592000000p-33|16000000p-4;0x1.e848p+19|0x1.e84p+19|0x1p+20|0x1.e848p+19;0X1.E848P+19|0X1.E84P+19|0X1P+20|0X1.E848P+19;
	// 1.23456789e+05|1.235e+05|1e+05|1.2345679e+05;1.23456789E+05|1.235E+05|1E+05|1.2345679E+05;123456.789|123456.789|123457|123456.79;123456.789|1.23e+05|1e+05|123456.79;123456.789|1.23E+05|1E+05|123456.79;8483885939586761p-36|8483885939586761p-36|8483885939586761p-36|15802469p-7;0x1.e240c9fbe76c9p+16|0x1.e24p+16|0x1p+17|0x1.e240cap+16;0X1.E240C9FBE76C9P+16|0X1.E24P+16|0X1P+17|0X1.E240CAP+16;
	// 2.2250738585072014e-308|2.225e-308|2e-308|0e+00;2.2250738585072014E-308|2.225E-308|2E-308|0E+00;0.000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000022250738585072014|0.000|0|0;2.2250738585072014e-308|2.23e-308|2e-308|0;2.2250738585072014E-308|2.23E-308|2E-308|0;4503599627370496p-1074|4503599627370496p-1074|4503599627370496p-1074|0p-149;0x1p-1022|0x1.000p-1022|0x1p-1022|0x0p+00;0X1P-1022|0X1.000P-1022|0X1P-1022|0X0P+00;
	// 1.7976931348623157e+308|1.798e+308|2e+308|+Inf;1.7976931348623157E+308|1.798E+308|2E+308|+Inf;179769313486231570000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000|179769313486231570814527423731704356798070567525844996598917476803157260780028538760589558632766878171540458953514382464234321326889464182768467546703537516986049910576551282076245490090389328944075868508455133942304583236903222948165808559332123348274797826204144723168738177180919299881250404026184124858368.000|179769313486231570814527423731704356798070567525844996598917476803157260780028538760589558632766878171540458953514382464234321326889464182768467546703537516986049910576551282076245490090389328944075868508455133942304583236903222948165808559332123348274797826204144723168738177180919299881250404026184124858368|+Inf;1.7976931348623157e+308|1.8e+308|2e+308|+Inf;1.7976931348623157E+308|1.8E+308|2E+308|+Inf;9007199254740991p+971|9007199254740991p+971|9007199254740991p+971|+Inf;0x1.fffffffffffffp+1023|0x1.000p+1024|0x1p+1024|+Inf;0X1.FFFFFFFFFFFFFP+1023|0X1.000P+1024|0X1P+1024|+Inf;
	// 3.4028234663852886e+38|3.403e+38|3e+38|3.4028235e+38;3.4028234663852886E+38|3.403E+38|3E+38|3.4028235E+38;340282346638528860000000000000000000000|340282346638528859811704183484516925440.000|340282346638528859811704183484516925440|340282350000000000000000000000000000000;3.4028234663852886e+38|3.4e+38|3e+38|3.4028235e+38;3.4028234663852886E+38|3.4E+38|3E+38|3.4028235E+38;9007198717870080p+75|9007198717870080p+75|9007198717870080p+75|16777215p+104;0x1.fffffep+127|0x1.000p+128|0x1p+128|0x1.fffffep+127;0X1.FFFFFEP+127|0X1.000P+128|0X1P+128|0X1.FFFFFEP+127;
	// 1e-10|1.000e-10|1e-10|1e-10;1E-10|1.000E-10|1E-10|1E-10;0.0000000001|0.000|0|0.0000000001;1e-10|1e-10|1e-10|1e-10;1E-10|1E-10|1E-10|1E-10;7737125245533627p-86|7737125245533627p-86|7737125245533627p-86|14411519p-57;0x1.b7cdfd9d7bdbbp-34|0x1.b7dp-34|0x1p-33|0x1.b7cdfep-34;0X1.B7CDFD9D7BDBBP-34|0X1.B7DP-34|0X1P-33|0X1.B7CDFEP-34;
	// 5e-01|5.000e-01|5e-01|5e-01;5E-01|5.000E-01|5E-01|5E-01;0.5|0.500|0|0.5;0.5|0.5|0.5|0.5;0.5|0.5|0.5|0.5;4503599627370496p-53|4503599627370496p-53|4503599627370496p-53|8388608p-24;0x1p-01|0x1.000p-01|0x1p-01|0x1p-01;0X1P-01|0X1.000P-01|0X1P-01|0X1P-01;
	// 9.999999e+00|1.000e+01|1e+01|9.999999e+00;9.999999E+00|1.000E+01|1E+01|9.999999E+00;9.999999|10.000|10|9.999999;9.999999|10|1e+01|9.999999;9.999999|10|1E+01|9.999999;5629498971263167p-49|5629498971263167p-49|5629498971263167p-49|10485759p-20;0x1.3ffffde7210bfp+03|0x1.400p+03|0x1p+03|0x1.3ffffep+03;0X1.3FFFFDE7210BFP+03|0X1.400P+03|0X1P+03|0X1.3FFFFEP+03;
	// 2.55255e+02|2.553e+02|3e+02|2.55255e+02;2.55255E+02|2.553E+02|3E+02|2.55255E+02;255.255|255.255|255|255.255;255.255|255|3e+02|255.255;255.255|255|3E+02|255.255;8980986897534812p-45|8980986897534812p-45|8980986897534812p-45|16728392p-16;0x1.fe828f5c28f5cp+07|0x1.fe8p+07|0x1p+08|0x1.fe829p+07;0X1.FE828F5C28F5CP+07|0X1.FE8P+07|0X1P+08|0X1.FE829P+07;
	// 0e+00|0.000e+00|0e+00|0e+00;0E+00|0.000E+00|0E+00|0E+00;0|0.000|0|0;0|0|0|0;0|0|0|0;0p-1074|0p-1074|0p-1074|0p-149;0x0p+00|0x0.000p+00|0x0p+00|0x0p+00;0X0P+00|0X0.000P+00|0X0P+00|0X0P+00;
	// 5e-324|4.941e-324|5e-324|0e+00;5E-324|4.941E-324|5E-324|0E+00;0.000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000005|0.000|0|0;5e-324|4.94e-324|5e-324|0;5E-324|4.94E-324|5E-324|0;1p-1074|1p-1074|1p-1074|0p-149;0x1p-1074|0x1.000p-1074|0x1p-1074|0x0p+00;0X1P-1074|0X1.000P-1074|0X1P-1074|0X0P+00;
	// 1e-310|1.000e-310|1e-310|0e+00;1E-310|1.000E-310|1E-310|0E+00;0.0000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000001|0.000|0|0;1e-310|1e-310|1e-310|0;1E-310|1E-310|1E-310|0;20240225330731p-1074|20240225330731p-1074|20240225330731p-1074|0p-149;0x1.2688b70e62bp-1030|0x1.269p-1030|0x1p-1030|0x0p+00;0X1.2688B70E62BP-1030|0X1.269P-1030|0X1P-1030|0X0P+00;
	// -2.5e-320|-2.500e-320|-2e-320|-0e+00;-2.5E-320|-2.500E-320|-2E-320|-0E+00;-0.000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000025|-0.000|-0|-0;-2.5e-320|-2.5e-320|-2e-320|-0;-2.5E-320|-2.5E-320|-2E-320|-0;-5060p-1074|-5060p-1074|-5060p-1074|-0p-149;-0x1.3c4p-1062|-0x1.3c4p-1062|-0x1p-1062|-0x0p+00;-0X1.3C4P-1062|-0X1.3C4P-1062|-0X1P-1062|-0X0P+00;
	// 1 0.3 6.7e-01 1234.6 0x1.ap-04 1E+23
	// 2 0.33 6.67e-01 1234.57 0x1.9ap-04 1E+23
	// 5 0.33333 6.66667e-01 1234.56780 0x1.9999ap-04 1E+23
	// 10 0.3333333333 6.6666666667e-01 1234.5678000000 0x1.999999999ap-04 1E+23
	// 17 0.33333333333333331 6.66666666666666630e-01 1234.56780000000003383 0x1.999999999999a0000p-04 9.9999999999999992E+22
	// 20 0.33333333333333331483 6.66666666666666629659e-01 1234.56780000000003383320 0x1.999999999999a0000000p-04 9.9999999999999991611E+22
	// +Inf -Inf NaN;+Inf -Inf NaN;+Inf -Inf NaN;+Inf -Inf NaN;+Inf -Inf NaN;+Inf -Inf NaN;+Inf -Inf NaN;+Inf -Inf NaN;
	// %z %v +Inf 0.1 16777216
	// ParseFloat("0") = 0 <nil> | 0 <nil> [no NumError]
	// ParseFloat("-0") = -0 <nil> | -0 <nil> [no NumError]
	// ParseFloat("1") = 1 <nil> | 1 <nil> [no NumError]
	// ParseFloat("+1.5") = 1.5 <nil> | 1.5 <nil> [no NumError]
	// ParseFloat("-2.5e3") = -2500 <nil> | -2500 <nil> [no NumError]
	// ParseFloat(".5") = 0.5 <nil> | 0.5 <nil> [no NumError]
	// ParseFloat("5.") = 5 <nil> | 5 <nil> [no NumError]
	// ParseFloat("1e") = 0 strconv.ParseFloat: parsing "1e": invalid syntax | 0 strconv.ParseFloat: parsing "1e": invalid syntax [ParseFloat "1e" syntax=true range=false]
	// ParseFloat("1e+") = 0 strconv.ParseFloat: parsing "1e+": invalid syntax | 0 strconv.ParseFloat: parsing "1e+": invalid syntax [ParseFloat "1e+" syntax=true range=false]
	// ParseFloat("e5") = 0 strconv.ParseFloat: parsing "e5": invalid syntax | 0 strconv.ParseFloat: parsing "e5": invalid syntax [ParseFloat "e5" syntax=true range=false]
	// ParseFloat(".") = 0 strconv.ParseFloat: parsing ".": invalid syntax | 0 strconv.ParseFloat: parsing ".": invalid syntax [ParseFloat "." syntax=true range=false]
	// ParseFloat("") = 0 strconv.ParseFloat: parsing "": invalid syntax | 0 strconv.ParseFloat: parsing "": invalid syntax [ParseFloat "" syntax=true range=false]
	// ParseFloat("-") = 0 strconv.ParseFloat: parsing "-": invalid syntax | 0 strconv.ParseFloat: parsing "-": invalid syntax [ParseFloat "-" syntax=true range=false]
	// ParseFloat("1_000.5") = 1000.5 <nil> | 1000.5 <nil> [no NumError]
	// ParseFloat("1__0") = 0 strconv.ParseFloat: parsing "1__0": invalid syntax | 0 strconv.ParseFloat: parsing "1__0": invalid syntax [ParseFloat "1__0" syntax=true range=false]
	// ParseFloat("0x1p-2") = 0.25 <nil> | 0.25 <nil> [no NumError]
	// ParseFloat("0x1.8p1") = 3 <nil> | 3 <nil> [no NumError]
	// ParseFloat("0X1P+10") = 1024 <nil> | 1024 <nil> [no NumError]
	// ParseFloat("0x1") = 0 strconv.ParseFloat: parsing "0x1": invalid syntax | 0 strconv.ParseFloat: parsing "0x1": invalid syntax [ParseFloat "0x1" syntax=true range=false]
	// ParseFloat("0x.8p1") = 1 <nil> | 1 <nil> [no NumError]
	// ParseFloat("0x1p") = 0 strconv.ParseFloat: parsing "0x1p": invalid syntax | 0 strconv.ParseFloat: parsing "0x1p": invalid syntax [ParseFloat "0x1p" syntax=true range=false]
	// ParseFloat("0x_1p0") = 1 <nil> | 1 <nil> [no NumError]
	// ParseFloat("1e400") = +Inf strconv.ParseFloat: parsing "1e400": value out of range | +Inf strconv.ParseFloat: parsing "1e400": value out of range [ParseFloat "1e400" syntax=false range=true]
	// ParseFloat("-1e400") = -Inf strconv.ParseFloat: parsing "-1e400": value out of range | -Inf strconv.ParseFloat: parsing "-1e400": value out of range [ParseFloat "-1e400" syntax=false range=true]
	// ParseFloat("1e-400") = 0 <nil> | 0 <nil> [no NumError]
	// ParseFloat("4.9e-324") = 5e-324 <nil> | 0 <nil> [no NumError]
	// ParseFloat("2e-324") = 0 <nil> | 0 <nil> [no NumError]
	// ParseFloat("inf") = +Inf <nil> | +Inf <nil> [no NumError]
	// ParseFloat("+Inf") = +Inf <nil> | +Inf <nil> [no NumError]
	// ParseFloat("-infinity") = -Inf <nil> | -Inf <nil> [no NumError]
	// ParseFloat("INFINITY") = +Inf <nil> | +Inf <nil> [no NumError]
	// ParseFloat("infin") = 0 strconv.ParseFloat: parsing "infin": invalid syntax | 0 strconv.ParseFloat: parsing "infin": invalid syntax [ParseFloat "infin" syntax=true range=false]
	// ParseFloat("nan") = NaN <nil> | NaN <nil> [no NumError]
	// ParseFloat("NaN") = NaN <nil> | NaN <nil> [no NumError]
	// ParseFloat("nAn") = NaN <nil> | NaN <nil> [no NumError]
	// ParseFloat("-nan") = 0 strconv.ParseFloat: parsing "-nan": invalid syntax | 0 strconv.ParseFloat: parsing "-nan": invalid syntax [ParseFloat "-nan" syntax=true range=false]
	// ParseFloat("1.7976931348623157e308") = 1.7976931348623157e+308 <nil> | +Inf strconv.ParseFloat: parsing "1.7976931348623157e308": value out of range [ParseFloat "1.7976931348623157e308" syntax=false range=true]
	// ParseFloat("1.7976931348623159e308") = +Inf strconv.ParseFloat: parsing "1.7976931348623159e308": value out of range | +Inf strconv.ParseFloat: parsing "1.7976931348623159e308": value out of range [ParseFloat "1.7976931348623159e308" syntax=false range=true]
	// ParseFloat("179769313486231580793728971405301e276") = 1.7976931348623157e+308 <nil> | +Inf strconv.ParseFloat: parsing "179769313486231580793728971405301e276": value out of range [ParseFloat "179769313486231580793728971405301e276" syntax=false range=true]
	// ParseFloat("0.1") = 0.1 <nil> | 0.10000000149011612 <nil> [no NumError]
	// ParseFloat("123456789012345678901234567890") = 1.2345678901234568e+29 <nil> | 1.2345678918272927e+29 <nil> [no NumError]
	// ParseFloat("3.14159265358979323846264338327950288") = 3.141592653589793 <nil> | 3.1415927410125732 <nil> [no NumError]
	// ParseFloat("1 ") = 0 strconv.ParseFloat: parsing "1 ": invalid syntax | 0 strconv.ParseFloat: parsing "1 ": invalid syntax [ParseFloat "1 " syntax=true range=false]
	// ParseFloat(" 1") = 0 strconv.ParseFloat: parsing " 1": invalid syntax | 0 strconv.ParseFloat: parsing " 1": invalid syntax [ParseFloat " 1" syntax=true range=false]
	// ParseFloat("1.5.5") = 0 strconv.ParseFloat: parsing "1.5.5": invalid syntax | 0 strconv.ParseFloat: parsing "1.5.5": invalid syntax [ParseFloat "1.5.5" syntax=true range=false]
	// ParseFloat("0x1.fffffffffffff8p1023") = +Inf strconv.ParseFloat: parsing "0x1.fffffffffffff8p1023": value out of range | +Inf strconv.ParseFloat: parsing "0x1.fffffffffffff8p1023": value out of range [ParseFloat "0x1.fffffffffffff8p1023" syntax=false range=true]
	// ParseFloat("0x1.fffffffffffffp1023") = 1.7976931348623157e+308 <nil> | +Inf strconv.ParseFloat: parsing "0x1.fffffffffffffp1023": value out of range [ParseFloat "0x1.fffffffffffffp1023" syntax=false range=true]
	// ParseFloat("0x1p-1074") = 5e-324 <nil> | 0 <nil> [no NumError]
	// ParseFloat("0x1p-1075") = 0 <nil> | 0 <nil> [no NumError]
	// ParseFloat("0x3p-1076") = 5e-324 <nil> | 0 <nil> [no NumError]
	// ParseFloat("1e23") = 1e+23 <nil> | 9.999999778196308e+22 <nil> [no NumError]
	// ParseFloat("8.98846567431158e307") = 8.98846567431158e+307 <nil> | +Inf strconv.ParseFloat: parsing "8.98846567431158e307": value out of range [ParseFloat "8.98846567431158e307" syntax=false range=true]
	// ParseFloat("4.940656458412465441765687928682213723651e-324") = 5e-324 <nil> | 0 <nil> [no NumError]
	// ParseFloat("0.0000000000000000000000000000000000000000000001") = 1e-46 <nil> | 0 <nil> [no NumError]
	// ParseFloat32("3.4028235e38") = 3.4028234663852886e+38 3.4028235e+38 <nil>
	// ParseFloat32("3.4028236e38") = +Inf +Inf strconv.ParseFloat: parsing "3.4028236e38": value out of range
	// ParseFloat32("3.5e38") = +Inf +Inf strconv.ParseFloat: parsing "3.5e38": value out of range
	// ParseFloat32("1.401298464324817e-45") = 1.401298464324817e-45 1e-45 <nil>
	// ParseFloat32("7e-46") = 0 0 <nil>
	// ParseFloat32("1e-46") = 0 0 <nil>
	// ParseFloat32("1.000000059604644775390625") = 1 1 <nil>
	// ParseFloat32("1.0000000596046447753906251") = 1.0000001192092896 1.0000001 <nil>
	// ParseFloat32("16777217") = 1.6777216e+07 1.6777216e+07 <nil>
	// ParseFloat32("16777219") = 1.677722e+07 1.677722e+07 <nil>
	// ParseFloat32("0.1") = 0.10000000149011612 0.1 <nil>
	// ParseFloat32("1e10") = 1e+10 1e+10 <nil>
	// ParseFloat32("1e11") = 9.9999997952e+10 1e+11 <nil>
	// ParseFloat32("123456789") = 1.23456792e+08 1.2345679e+08 <nil>
	// ParseFloat32("1.17549435e-38") = 1.1754943508222875e-38 1.1754944e-38 <nil>
	// ParseFloat32("1.1754942e-38") = 1.1754942106924411e-38 1.1754942e-38 <nil>
	// ParseFloat32("0x1.fffffep127") = 3.4028234663852886e+38 3.4028235e+38 <nil>
	// ParseFloat32("0x1.ffffffp127") = +Inf +Inf strconv.ParseFloat: parsing "0x1.ffffffp127": value out of range
	// ParseFloat32("0x1p-149") = 1.401298464324817e-45 1e-45 <nil>
	// ParseFloat32("0x1p-150") = 0 0 <nil>
	// ParseFloat32("-0x1.8p-149") = -2.802596928649634e-45 -3e-45 <nil>
}

func Example_quoting() {
	strs := []string{"", "hello", "héllo, 世界", "tab\there", "nl\n", "quote\"s", "back\\slash", "\x00\x01\x7f", "\xff\xfe", " ­", "\U0001F600", "\a\b\f\r\v", "`raw`", "  nbsp", "\ufeffbom", "\U000E0001x", "͸"}
	for _, s := range strs {
		fmt.Println(strconv.Quote(s), strconv.QuoteToASCII(s), strconv.QuoteToGraphic(s), strconv.CanBackquote(s))
	}
	runes := []rune{'a', '\'', '"', '\\', '\n', 0, 0x7f, 0xe9, 0x4E16, 0xFFFD, 0x1F600, 0xa0, 0x2028, 0xad, -1, 0x110000, 0xD800, 0x10FFFF, 0xE0001}
	for _, r := range runes {
		fmt.Println(r, strconv.QuoteRune(r), strconv.QuoteRuneToASCII(r), strconv.QuoteRuneToGraphic(r), strconv.IsPrint(r), strconv.IsGraphic(r))
	}
	np, ng := 0, 0
	for r := rune(0); r <= 0x10FFFF; r++ {
		if strconv.IsPrint(r) {
			np++
		}
		if strconv.IsGraphic(r) {
			ng++
		}
	}
	fmt.Println("printable", np, "graphic", ng)
	for _, s := range []string{`"hello"`, `"hé\x41\101\n\t\\\""`, "`raw\\n`", "`a\rb`", `'a'`, `'\n'`, `'\''`, `'ab'`, `''`, `"\'"`, `'\"'`, `"unterminated`, `"bad\q"`, `"\400"`, `"\xZZ"`, `"\uD800"`, `"\U00110000"`, `"a"b`, `"nl` + "\n" + `"`, `x`, `"`, `'é'`, `'世'`, `"\xff"`, "\"\xff\"", "'\xff'"} {
		u, err := strconv.Unquote(s)
		p, perr := strconv.QuotedPrefix(s + "rest")
		fmt.Printf("Unquote(%s) = %s %v | prefix %s %v\n", strconv.Quote(s), strconv.Quote(u), err, strconv.Quote(p), perr)
	}
	for _, c := range []uc{{`\n rest`, '"'}, {`\x41`, 0}, {`世x`, '"'}, {`\U0001F600`, 0}, {`\'`, '\''}, {`\'`, '"'}, {`\"`, '"'}, {`"`, '"'}, {`'`, '"'}, {`é!`, 0}, {`\777`, 0}, {`\12`, 0}, {``, 0}, {`\`, 0}, {`\z`, 0}, {`\uDFFF`, 0}} {
		v, mb, tail, err := strconv.UnquoteChar(c.s, c.q)
		fmt.Printf("UnquoteChar(%q,%d) = %d %v %q %v\n", c.s, c.q, v, mb, tail, err)
	}
	// Output:
	// "" "" "" true
	// "hello" "hello" "hello" true
	// "héllo, 世界" "h\u00e9llo, \u4e16\u754c" "héllo, 世界" true
	// "tab\there" "tab\there" "tab\there" true
	// "nl\n" "nl\n" "nl\n" false
	// "quote\"s" "quote\"s" "quote\"s" true
	// "back\\slash" "back\\slash" "back\\slash" true
	// "\x00\x01\x7f" "\x00\x01\x7f" "\x00\x01\x7f" false
	// "\xff\xfe" "\xff\xfe" "\xff\xfe" false
	// "\u2028\u00ad" "\u2028\u00ad" "\u2028\u00ad" true
	// "😀" "\U0001f600" "😀" true
	// "\a\b\f\r\v" "\a\b\f\r\v" "\a\b\f\r\v" false
	// "`raw`" "`raw`" "`raw`" false
	// "\u00a0 nbsp" "\u00a0 nbsp" "  nbsp" true
	// "\ufeffbom" "\ufeffbom" "\ufeffbom" false
	// "\U000e0001x" "\U000e0001x" "\U000e0001x" true
	// "\u0378" "\u0378" "\u0378" true
	// 97 'a' 'a' 'a' true true
	// 39 '\'' '\'' '\'' true true
	// 34 '"' '"' '"' true true
	// 92 '\\' '\\' '\\' true true
	// 10 '\n' '\n' '\n' false false
	// 0 '\x00' '\x00' '\x00' false false
	// 127 '\x7f' '\x7f' '\x7f' false false
	// 233 'é' '\u00e9' 'é' true true
	// 19990 '世' '\u4e16' '世' true true
	// 65533 '�' '\ufffd' '�' true true
	// 128512 '😀' '\U0001f600' '😀' true true
	// 160 '\u00a0' '\u00a0' ' ' false true
	// 8232 '\u2028' '\u2028' '\u2028' false false
	// 173 '\u00ad' '\u00ad' '\u00ad' false false
	// -1 '�' '\ufffd' '�' false false
	// 1114112 '�' '\ufffd' '�' false false
	// 55296 '�' '\ufffd' '�' false false
	// 1114111 '\U0010ffff' '\U0010ffff' '\U0010ffff' false false
	// 917505 '\U000e0001' '\U000e0001' '\U000e0001' false false
	// printable 159613 graphic 159629
	// Unquote("\"hello\"") = "hello" <nil> | prefix "\"hello\"" <nil>
	// Unquote("\"hé\\x41\\101\\n\\t\\\\\\\"\"") = "héAA\n\t\\\"" <nil> | prefix "\"hé\\x41\\101\\n\\t\\\\\\\"\"" <nil>
	// Unquote("`raw\\n`") = "raw\\n" <nil> | prefix "`raw\\n`" <nil>
	// Unquote("`a\rb`") = "ab" <nil> | prefix "`a\rb`" <nil>
	// Unquote("'a'") = "a" <nil> | prefix "'a'" <nil>
	// Unquote("'\\n'") = "\n" <nil> | prefix "'\\n'" <nil>
	// Unquote("'\\''") = "'" <nil> | prefix "'\\''" <nil>
	// Unquote("'ab'") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("''") = "" <nil> | prefix "''" <nil>
	// Unquote("\"\\'\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("'\\\"'") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"unterminated") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"bad\\q\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"\\400\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"\\xZZ\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"\\uD800\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"\\U00110000\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"a\"b") = "" invalid syntax | prefix "\"a\"" <nil>
	// Unquote("\"nl\n\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("x") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("\"") = "" invalid syntax | prefix "" invalid syntax
	// Unquote("'é'") = "é" <nil> | prefix "'é'" <nil>
	// Unquote("'世'") = "世" <nil> | prefix "'世'" <nil>
	// Unquote("\"\\xff\"") = "\xff" <nil> | prefix "\"\\xff\"" <nil>
	// Unquote("\"\xff\"") = "�" <nil> | prefix "\"\xff\"" <nil>
	// Unquote("'\xff'") = "�" <nil> | prefix "'\xff'" <nil>
	// UnquoteChar("\\n rest",34) = 10 false " rest" <nil>
	// UnquoteChar("\\x41",0) = 65 false "" <nil>
	// UnquoteChar("世x",34) = 19990 true "x" <nil>
	// UnquoteChar("\\U0001F600",0) = 128512 true "" <nil>
	// UnquoteChar("\\'",39) = 39 false "" <nil>
	// UnquoteChar("\\'",34) = 0 false "" invalid syntax
	// UnquoteChar("\\\"",34) = 34 false "" <nil>
	// UnquoteChar("\"",34) = 0 false "" invalid syntax
	// UnquoteChar("'",34) = 39 false "" <nil>
	// UnquoteChar("é!",0) = 233 true "!" <nil>
	// UnquoteChar("\\777",0) = 0 false "" invalid syntax
	// UnquoteChar("\\12",0) = 0 false "" invalid syntax
	// UnquoteChar("",0) = 0 false "" invalid syntax
	// UnquoteChar("\\",0) = 0 false "" invalid syntax
	// UnquoteChar("\\z",0) = 0 false "" invalid syntax
	// UnquoteChar("\\uDFFF",0) = 0 false "" invalid syntax
}

func Example_appending() {
	b := []byte("x:")
	b = strconv.AppendInt(b, -42, 10)
	b = append(b, ' ')
	b = strconv.AppendUint(b, 255, 16)
	b = append(b, ' ')
	b = strconv.AppendBool(b, true)
	b = append(b, ' ')
	b = strconv.AppendBool(b, false)
	b = append(b, ' ')
	b = strconv.AppendFloat(b, 3.25, 'g', -1, 64)
	b = append(b, ' ')
	b = strconv.AppendFloat(b, 3.25, 'x', -1, 32)
	b = append(b, ' ')
	b = strconv.AppendQuote(b, "q\"é")
	b = strconv.AppendQuoteToASCII(b, "é")
	b = strconv.AppendQuoteToGraphic(b, " ")
	b = strconv.AppendQuoteRune(b, 0x4E16)
	b = strconv.AppendQuoteRuneToASCII(b, 0x4E16)
	b = strconv.AppendQuoteRuneToGraphic(b, 0xa0)
	fmt.Println(string(b))
	// Output:
	// x:-42 ff true false 3.25 0x1.ap+01 "q\"é""\u00e9"" "'世''\u4e16'' '
}

var sink int

func BenchmarkItoaAtoi(b *testing.B) {
	for i := 0; i < b.N; i++ {
		n, _ := strconv.Atoi(strconv.Itoa(i * 7))
		sink += n
	}
}

func BenchmarkFormatFloat(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += len(strconv.FormatFloat(float64(i)*1.37, 'g', -1, 64))
	}
}

func BenchmarkParseFloat(b *testing.B) {
	for i := 0; i < b.N; i++ {
		v, _ := strconv.ParseFloat("12345.678e-3", 64)
		sink += int(v)
	}
}

func BenchmarkQuote(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += len(strconv.Quote("tab\there é \x01"))
	}
}
