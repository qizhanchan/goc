package driver_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"time"
)

var _ = errors.New
var _ = time.Now
var _ = io.EOF

// show formats a driver value as fmt's "%v (%T)" does.
func show(v driver.Value) string {
	return fmt.Sprintf("%v (%T)", v, v)
}

type demoDriver struct{}

func (d demoDriver) Open(name string) (driver.Conn, error) { return &demoConn{}, nil }

func (d demoDriver) OpenConnector(name string) (driver.Connector, error) {
	return demoConnector{}, nil
}

type demoConnector struct{}

func (c demoConnector) Connect(ctx context.Context) (driver.Conn, error) { return &demoConn{}, nil }

func (c demoConnector) Driver() driver.Driver { return demoDriver{} }

type demoConn struct {
	resets int
}

func (c *demoConn) Prepare(query string) (driver.Stmt, error) { return &demoStmt{}, nil }

func (c *demoConn) Close() error { return nil }

func (c *demoConn) Begin() (driver.Tx, error) { return &demoTx{}, nil }

func (c *demoConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	fmt.Println("BeginTx", int(opts.Isolation), opts.ReadOnly)
	return &demoTx{}, nil
}

func (c *demoConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	return &demoStmt{}, nil
}

func (c *demoConn) Ping(ctx context.Context) error { return nil }

func (c *demoConn) Exec(query string, args []driver.Value) (driver.Result, error) {
	return driver.RowsAffected(len(args)), nil
}

func (c *demoConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(10 + len(args)), nil
}

func (c *demoConn) Query(query string, args []driver.Value) (driver.Rows, error) {
	return &demoRows{}, nil
}

func (c *demoConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return &demoRows{}, nil
}

func (c *demoConn) ResetSession(ctx context.Context) error {
	c.resets++
	return nil
}

func (c *demoConn) IsValid() bool { return true }

func (c *demoConn) CheckNamedValue(nv *driver.NamedValue) error {
	if nv.Name == "skip" {
		return driver.ErrSkip
	}
	if nv.Name == "drop" {
		return driver.ErrRemoveArgument
	}
	nv.Ordinal = 9
	return nil
}

type demoStmt struct{}

func (s *demoStmt) Close() error { return nil }

func (s *demoStmt) NumInput() int { return 1 }

func (s *demoStmt) Exec(args []driver.Value) (driver.Result, error) { return driver.ResultNoRows, nil }

func (s *demoStmt) Query(args []driver.Value) (driver.Rows, error) { return &demoRows{}, nil }

func (s *demoStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(len(args)), nil
}

func (s *demoStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return &demoRows{}, nil
}

func (s *demoStmt) ColumnConverter(idx int) driver.ValueConverter { return driver.Int32 }

type demoRows struct {
	n   int
	set int
}

func (r *demoRows) Columns() []string { return []string{"id"} }

func (r *demoRows) Close() error { return nil }

func (r *demoRows) Next(dest []driver.Value) error {
	if r.n >= 2 {
		return io.EOF
	}
	r.n++
	dest[0] = int64(r.n)
	return nil
}

func (r *demoRows) NextRow() error {
	if r.n >= 2 {
		return io.EOF
	}
	r.n++
	return nil
}

func (r *demoRows) ScanColumn(scanCtx driver.ScanContext, index int, dest any) error {
	*dest.(*driver.Value) = int64(r.n * 100)
	return nil
}

func (r *demoRows) HasNextResultSet() bool { return r.set == 0 }

func (r *demoRows) NextResultSet() error {
	if r.set > 0 {
		return io.EOF
	}
	r.set++
	r.n = 0
	return nil
}

func (r *demoRows) ColumnTypeScanType(index int) reflect.Type { return reflect.TypeFor[int64]() }

func (r *demoRows) ColumnTypeDatabaseTypeName(index int) string { return "BIGINT" }

func (r *demoRows) ColumnTypeLength(index int) (int64, bool) { return 0, false }

func (r *demoRows) ColumnTypeNullable(index int) (bool, bool) { return false, true }

func (r *demoRows) ColumnTypePrecisionScale(index int) (int64, int64, bool) { return 19, 0, true }

type demoTx struct{}

func (t *demoTx) Commit() error { return nil }

func (t *demoTx) Rollback() error { return errors.New("rolled back") }

type money struct{ cents int64 }

func (m money) Value() (driver.Value, error) {
	c := strconv.FormatInt(m.cents%100, 10)
	if len(c) < 2 {
		c = "0" + c
	}
	return strconv.FormatInt(m.cents/100, 10) + "." + c, nil
}

func ExampleValueConverter() {
	var vc driver.ValueConverter = driver.Bool
	v, err := vc.ConvertValue("true")
	fmt.Println(show(v), err, driver.Bool.String())
	v, err = driver.Bool.ConvertValue(int64(0))
	fmt.Println(show(v), err)
	v, err = driver.Bool.ConvertValue(int64(2))
	fmt.Println(show(v), err)
	v, err = driver.Bool.ConvertValue([]byte("F"))
	fmt.Println(show(v), err)
	v, err = driver.Bool.ConvertValue("maybe")
	fmt.Println(show(v), err)
	v, err = driver.Bool.ConvertValue(1.5)
	fmt.Println(show(v), err)
	v, err = driver.Int32.ConvertValue(int64(5))
	fmt.Println(show(v), err)
	v, err = driver.Int32.ConvertValue(int64(1 << 40))
	fmt.Println(show(v), err)
	v, err = driver.Int32.ConvertValue("42")
	fmt.Println(show(v), err)
	v, err = driver.Int32.ConvertValue("x")
	fmt.Println(show(v), err)
	v, err = driver.Int32.ConvertValue(true)
	fmt.Println(show(v), err)
	v, err = driver.String.ConvertValue(int64(12))
	fmt.Println(show(v), err)
	v, err = driver.String.ConvertValue(2.5)
	fmt.Println(show(v), err)
	v, err = driver.String.ConvertValue("s")
	fmt.Println(show(v), err)
	v, err = driver.DefaultParameterConverter.ConvertValue(int64(3))
	fmt.Println(show(v), err)
	null := driver.Null{Converter: driver.Int32}
	v, err = null.ConvertValue(nil)
	fmt.Println(show(v), err)
	v, err = null.ConvertValue(int64(7))
	_, cerr := null.Converter.ConvertValue("x")
	fmt.Println(show(v), err, cerr)
	notNull := driver.NotNull{Converter: driver.Int32}
	v, err = notNull.ConvertValue(nil)
	_, cerr = notNull.Converter.ConvertValue(true)
	fmt.Println(show(v), err, cerr)
	v, err = notNull.ConvertValue("8")
	fmt.Println(show(v), err)
	// Output:
	// true (bool) <nil> Bool
	// false (bool) <nil>
	// <nil> (<nil>) sql/driver: couldn't convert 2 into type bool
	// false (bool) <nil>
	// <nil> (<nil>) sql/driver: couldn't convert "maybe" into type bool
	// <nil> (<nil>) sql/driver: couldn't convert 1.5 (float64) into type bool
	// 5 (int64) <nil>
	// <nil> (<nil>) sql/driver: value 1099511627776 overflows int32
	// 42 (int64) <nil>
	// <nil> (<nil>) sql/driver: value "x" can't be converted to int32
	// <nil> (<nil>) sql/driver: unsupported value true (type bool) converting to int32
	// 12 (string) <nil>
	// 2.5 (string) <nil>
	// s (string) <nil>
	// 3 (int64) <nil>
	// <nil> (<nil>) <nil>
	// 7 (int64) <nil> sql/driver: value "x" can't be converted to int32
	// <nil> (<nil>) nil value not allowed sql/driver: unsupported value true (type bool) converting to int32
	// 8 (int64) <nil>
}

func ExampleIsValue() {
	fmt.Println(driver.IsValue(int64(3)), driver.IsValue(3), driver.IsValue("x"), driver.IsValue([]byte("x")))
	fmt.Println(driver.IsValue(1.5), driver.IsValue(float32(1.5)), driver.IsValue(true), driver.IsValue(time.Time{}))
	fmt.Println(driver.IsScanValue("x"), driver.IsScanValue(uint8(1)))
	var vr driver.Valuer = money{cents: 1234}
	v, err := vr.Value()
	fmt.Println(show(v), err)
	// Output:
	// true false true true
	// true false true true
	// true false
	// 12.34 (string) <nil>
}

func ExampleRowsAffected() {
	var r driver.Result = driver.RowsAffected(3)
	n, err := r.RowsAffected()
	fmt.Println(n, err)
	_, err = r.LastInsertId()
	fmt.Println(err)
	_, err = driver.ResultNoRows.LastInsertId()
	fmt.Println(err)
	_, err = driver.ResultNoRows.RowsAffected()
	fmt.Println(err)
	fmt.Println(driver.ErrSkip)
	fmt.Println(driver.ErrBadConn)
	fmt.Println(driver.ErrRemoveArgument)
	opts := driver.TxOptions{Isolation: driver.IsolationLevel(2), ReadOnly: true}
	fmt.Println(int(opts.Isolation), opts.ReadOnly)
	nv := driver.NamedValue{Name: "id", Ordinal: 1, Value: int64(5)}
	fmt.Println(nv.Name, nv.Ordinal, show(nv.Value))
	// Output:
	// 3 <nil>
	// LastInsertId is not supported by this driver
	// no LastInsertId available after DDL statement
	// no RowsAffected available after DDL statement
	// driver: skip fast-path; continue as if unimplemented
	// driver: bad connection
	// driver: remove argument from query
	// 2 true
	// id 1 5 (int64)
}



