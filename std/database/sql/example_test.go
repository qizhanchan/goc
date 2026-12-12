package sql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var _ = context.Background
var _ = errors.New
var _ = time.Now
var _ = testing.Short

// ---- an in-memory fake driver (a much simplified fakedb_test.go) ----------
//
// Queries are commands separated by '|':
//
//	CREATE|table|col=type,...
//	INSERT|table|col=?,col=literal,...
//	SELECT|table|col,col,...[|col=?]
//	WIPE|table

type table struct {
	cols  []string
	types []string
	rows  [][]driver.Value
}

type store struct {
	tables map[string]*table
	opens  int
	closes int
	nextID int64
}

type fakeDriver struct {
	mu  sync.Mutex
	dbs map[string]*store
}

func (d *fakeDriver) db(name string) *store {
	s := d.dbs[name]
	if s == nil {
		s = &store{tables: map[string]*table{}}
		d.dbs[name] = s
	}
	return s
}

func (d *fakeDriver) Open(name string) (driver.Conn, error) {
	d.mu.Lock()
	d.db(name).opens++
	d.mu.Unlock()
	return &fakeConn{d: d, name: name}, nil
}

type fakeConn struct {
	d    *fakeDriver
	name string
}

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	parts := strings.Split(query, "|")
	cmd := parts[0]
	if cmd != "CREATE" && cmd != "INSERT" && cmd != "SELECT" && cmd != "WIPE" {
		return nil, errors.New("fakedb: unsupported command " + strconv.Quote(cmd))
	}
	return &fakeStmt{d: c.d, name: c.name, parts: parts, nin: strings.Count(query, "?")}, nil
}

func (c *fakeConn) Close() error {
	c.d.mu.Lock()
	c.d.db(c.name).closes++
	c.d.mu.Unlock()
	return nil
}

func cloneTables(src map[string]*table) map[string]*table {
	out := map[string]*table{}
	for k, t := range src {
		nt := &table{cols: slices.Clone(t.cols), types: slices.Clone(t.types)}
		for _, r := range t.rows {
			nt.rows = append(nt.rows, slices.Clone(r))
		}
		out[k] = nt
	}
	return out
}

func (c *fakeConn) Begin() (driver.Tx, error) {
	c.d.mu.Lock()
	snap := cloneTables(c.d.db(c.name).tables)
	c.d.mu.Unlock()
	return &fakeTx{d: c.d, name: c.name, snap: snap}, nil
}

type fakeTx struct {
	d    *fakeDriver
	name string
	snap map[string]*table
}

func (t *fakeTx) Commit() error { return nil }

func (t *fakeTx) Rollback() error {
	t.d.mu.Lock()
	t.d.db(t.name).tables = cloneTables(t.snap)
	t.d.mu.Unlock()
	return nil
}

type fakeStmt struct {
	d     *fakeDriver
	name  string
	parts []string
	nin   int
}

func (s *fakeStmt) Close() error { return nil }

func (s *fakeStmt) NumInput() int { return s.nin }

type fakeResult struct {
	id int64
	n  int64
}

func (r fakeResult) LastInsertId() (int64, error) { return r.id, nil }

func (r fakeResult) RowsAffected() (int64, error) { return r.n, nil }

func literal(typ string, s string) driver.Value {
	switch typ {
	case "int64":
		n, _ := strconv.ParseInt(s, 10, 64)
		return n
	case "bool":
		b, _ := strconv.ParseBool(s)
		return b
	case "float64":
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	return s
}

func indexOf(cols []string, name string) int {
	for i, c := range cols {
		if c == name {
			return i
		}
	}
	return -1
}

func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	st := s.d.db(s.name)
	tname := s.parts[1]
	switch s.parts[0] {
	case "CREATE":
		if st.tables[tname] != nil {
			return nil, errors.New("fakedb: table " + strconv.Quote(tname) + " already exists")
		}
		t := &table{}
		for _, cd := range strings.Split(s.parts[2], ",") {
			n, typ, _ := strings.Cut(cd, "=")
			t.cols = append(t.cols, n)
			t.types = append(t.types, typ)
		}
		st.tables[tname] = t
		return driver.ResultNoRows, nil
	case "INSERT":
		t := st.tables[tname]
		if t == nil {
			return nil, errors.New("fakedb: table " + strconv.Quote(tname) + " does not exist")
		}
		row := make([]driver.Value, len(t.cols))
		ai := 0
		for _, cv := range strings.Split(s.parts[2], ",") {
			n, v, _ := strings.Cut(cv, "=")
			ci := indexOf(t.cols, n)
			if ci < 0 {
				return nil, errors.New("fakedb: unknown column " + strconv.Quote(n))
			}
			if v == "?" {
				row[ci] = args[ai]
				ai++
			} else {
				row[ci] = literal(t.types[ci], v)
			}
		}
		t.rows = append(t.rows, row)
		st.nextID++
		return fakeResult{id: st.nextID, n: 1}, nil
	case "WIPE":
		t := st.tables[tname]
		if t == nil {
			return nil, errors.New("fakedb: table " + strconv.Quote(tname) + " does not exist")
		}
		res := fakeResult{id: 0, n: int64(len(t.rows))}
		t.rows = nil
		return res, nil
	}
	return nil, errors.New("fakedb: SELECT is not an Exec")
}

func sameValue(a driver.Value, b driver.Value) bool {
	return showValue(a) == showValue(b)
}

func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	st := s.d.db(s.name)
	tname := s.parts[1]
	if s.parts[0] != "SELECT" {
		return nil, errors.New("fakedb: " + s.parts[0] + " is not a query")
	}
	t := st.tables[tname]
	if t == nil {
		return nil, errors.New("fakedb: table " + strconv.Quote(tname) + " does not exist")
	}
	out := &fakeRows{}
	var idx []int
	for _, cn := range strings.Split(s.parts[2], ",") {
		ci := indexOf(t.cols, cn)
		if ci < 0 {
			return nil, errors.New("fakedb: unknown column " + strconv.Quote(cn))
		}
		idx = append(idx, ci)
		out.cols = append(out.cols, cn)
	}
	wc := -1
	if len(s.parts) > 3 {
		n, _, _ := strings.Cut(s.parts[3], "=")
		wc = indexOf(t.cols, n)
	}
	for _, r := range t.rows {
		if wc >= 0 && !sameValue(r[wc], args[0]) {
			continue
		}
		var pr []driver.Value
		for _, ci := range idx {
			pr = append(pr, r[ci])
		}
		out.rows = append(out.rows, pr)
	}
	return out, nil
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *fakeRows) Columns() []string { return slices.Clone(r.cols) }

func (r *fakeRows) Close() error { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	for i := range dest {
		dest[i] = r.rows[r.pos][i]
	}
	r.pos++
	return nil
}

// openDB registers the fake driver once and opens database name.
func openDB(name string) *sql.DB {
	if !slices.Contains(sql.Drivers(), "fakedb") {
		sql.Register("fakedb", &fakeDriver{dbs: map[string]*store{}})
	}
	db, err := sql.Open("fakedb", name)
	if err != nil {
		panic(err)
	}
	return db
}

// showValue formats a driver value as fmt's "%v (%T)" does.
func showValue(v driver.Value) string {
	return fmt.Sprintf("%v (%T)", v, v)
}

func setupPeople(db *sql.DB) {
	db.Exec("CREATE|people|name=string,age=int64,score=float64,photo=bytes,born=time,admin=bool")
	born := time.Date(1990, time.March, 4, 5, 6, 7, 0, time.UTC)
	db.Exec("INSERT|people|name=?,age=?,score=?,photo=?,born=?,admin=?", "Alice", 30, 9.5, []byte("AB"), born, true)
	db.Exec("INSERT|people|name=?,age=?,score=?", "Bob", int8(25), float32(7.25))
	db.Exec("INSERT|people|name=Chris,age=40")
}

func ExampleDB_Query() {
	db := openDB("query")
	defer db.Close()
	setupPeople(db)
	rows, err := db.Query("SELECT|people|name,age,score")
	if err != nil {
		fmt.Println(err)
		return
	}
	cols, _ := rows.Columns()
	fmt.Println(cols)
	for rows.Next() {
		var name string
		var age int
		var score sql.NullFloat64
		if err := rows.Scan(&name, &age, &score); err != nil {
			fmt.Println(err)
		}
		fmt.Println(name, age, score.Float64, score.Valid)
	}
	fmt.Println(rows.Err(), rows.NextResultSet())
	fmt.Println(rows.Close())
	_, err = rows.Columns()
	fmt.Println(err)
	var s string
	fmt.Println(rows.Scan(&s))
	// Output:
	// [name age score]
	// Alice 30 9.5 true
	// Bob 25 7.25 true
	// Chris 40 0 false
	// <nil> false
	// <nil>
	// sql: Rows are closed
	// sql: Rows are closed
}

func statsLine(s sql.DBStats) string {
	return fmt.Sprintf("max=%d open=%d inuse=%d idle=%d wait=%d waited=%t maxIdleClosed=%d idleTimeClosed=%d lifetimeClosed=%d",
		s.MaxOpenConnections, s.OpenConnections, s.InUse, s.Idle, s.WaitCount, s.WaitDuration > 0, s.MaxIdleClosed, s.MaxIdleTimeClosed, s.MaxLifetimeClosed)
}

type fakeConnector struct {
	d    *fakeDriver
	name string
}

func (c *fakeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	return c.d.Open(c.name)
}

func (c *fakeConnector) Driver() driver.Driver { return c.d }

func ExampleOpenDB() {
	db := sql.OpenDB(&fakeConnector{d: &fakeDriver{dbs: map[string]*store{}}, name: "other"})
	fmt.Println(db.Ping(), db.Stats().OpenConnections)
	fmt.Println(db.Close(), db.Ping())
	// Output:
	// <nil> 1
	// <nil> sql: database is closed
}

func ExampleDB_QueryRow() {
	db := openDB("row")
	defer db.Close()
	setupPeople(db)
	var age int64
	err := db.QueryRow("SELECT|people|age|name=?", "Bob").Scan(&age)
	fmt.Println(age, err)
	err = db.QueryRow("SELECT|people|age|name=?", "Zed").Scan(&age)
	fmt.Println(err, err == sql.ErrNoRows)
	row := db.QueryRow("SELECT|nosuch|age")
	fmt.Println(row.Err())
	fmt.Println(row.Scan(&age))
	var rb sql.RawBytes
	fmt.Println(db.QueryRow("SELECT|people|name").Scan(&rb))
	var a, b string
	fmt.Println(db.QueryRow("SELECT|people|name").Scan(&a, &b))
	fmt.Println(db.Stats().InUse)
	// Output:
	// 25 <nil>
	// sql: no rows in result set true
	// fakedb: table "nosuch" does not exist
	// fakedb: table "nosuch" does not exist
	// sql: RawBytes isn't allowed on Row.Scan
	// sql: expected 1 destination arguments in Scan, not 2
	// 0
}

func ExampleRows_Scan() {
	db := openDB("conv")
	defer db.Close()
	setupPeople(db)
	db.Exec("INSERT|people|name=Dan,age=300")
	var s string
	var i int
	var i8 int8
	var u16 uint16
	var f32 float32
	var f64 float64
	var b []byte
	var t time.Time
	var ok bool
	var rb sql.RawBytes
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Alice").Scan(&s), s)
	fmt.Println(db.QueryRow("SELECT|people|score|name=?", "Alice").Scan(&s), s)
	fmt.Println(db.QueryRow("SELECT|people|admin|name=?", "Alice").Scan(&s), s)
	fmt.Println(db.QueryRow("SELECT|people|born|name=?", "Alice").Scan(&s), s)
	fmt.Println(db.QueryRow("SELECT|people|photo|name=?", "Alice").Scan(&s), s)
	fmt.Println(db.QueryRow("SELECT|people|photo|name=?", "Alice").Scan(&b), b)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Alice").Scan(&b), string(b))
	fmt.Println(db.QueryRow("SELECT|people|name|name=?", "Alice").Scan(&i), i)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Alice").Scan(&i8), i8)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Dan").Scan(&i8), i8)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Dan").Scan(&u16), u16)
	fmt.Println(db.QueryRow("SELECT|people|score|name=?", "Alice").Scan(&i), i)
	fmt.Println(db.QueryRow("SELECT|people|score|name=?", "Bob").Scan(&f32), f32)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Alice").Scan(&f64), f64)
	fmt.Println(db.QueryRow("SELECT|people|born|name=?", "Alice").Scan(&t), t.String())
	fmt.Println(db.QueryRow("SELECT|people|admin|name=?", "Alice").Scan(&ok), ok)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Alice").Scan(&ok), ok)
	fmt.Println(db.QueryRow("SELECT|people|photo|name=?", "Chris").Scan(&i), i)
	fmt.Println(db.QueryRow("SELECT|people|photo|name=?", "Chris").Scan(&s), s)
	fmt.Println(db.QueryRow("SELECT|people|name|name=?", "Alice").Scan(&t))
	var v any
	fmt.Println(db.QueryRow("SELECT|people|photo|name=?", "Alice").Scan(&v), showValue(v))
	fmt.Println(db.QueryRow("SELECT|people|photo|name=?", "Chris").Scan(&v), showValue(v))
	rows, _ := db.Query("SELECT|people|name,age|name=?", "Bob")
	for rows.Next() {
		fmt.Println(rows.Scan(&rb, &s), string(rb), s)
	}
	fmt.Println(rows.Scan(&rb, &s))
	fmt.Println(sql.ConvertAssign(driver.ScanContext{}, &i, int64(7)), i)
	fmt.Println(sql.ConvertAssign(driver.ScanContext{}, &s, true), s)
	// Output:
	// <nil> 30
	// <nil> 9.5
	// <nil> true
	// <nil> 1990-03-04T05:06:07Z
	// <nil> AB
	// <nil> [65 66]
	// <nil> 30
	// sql: Scan error on column index 0, name "name": converting driver.Value type string ("Alice") to a int: invalid syntax 0
	// <nil> 30
	// sql: Scan error on column index 0, name "age": converting driver.Value type int64 ("300") to a int8: value out of range 30
	// <nil> 300
	// sql: Scan error on column index 0, name "score": converting driver.Value type float64 ("9.5") to a int: invalid syntax 0
	// <nil> 7.25
	// <nil> 30
	// <nil> 1990-03-04 05:06:07 +0000 UTC
	// <nil> true
	// sql: Scan error on column index 0, name "age": sql/driver: couldn't convert 30 into type bool true
	// sql: Scan error on column index 0, name "photo": converting NULL to int is unsupported 0
	// sql: Scan error on column index 0, name "photo": converting NULL to string is unsupported AB
	// sql: Scan error on column index 0, name "name": unsupported Scan, storing driver.Value type string into type *time.Time
	// <nil> [65 66] ([]uint8)
	// <nil> <nil> (<nil>)
	// <nil> Bob 25
	// sql: Rows are closed
	// <nil> 7
	// <nil> true
}

func ExampleNullString() {
	db := openDB("null")
	defer db.Close()
	setupPeople(db)
	rows, _ := db.Query("SELECT|people|name,age,score,photo,born,admin")
	for rows.Next() {
		var name, photo sql.NullString
		var age sql.NullInt64
		var score sql.NullFloat64
		var born sql.NullTime
		var admin sql.NullBool
		fmt.Println(rows.Scan(&name, &age, &score, &photo, &born, &admin))
		fmt.Println(name.String, name.Valid, age.Int64, age.Valid, score.Float64, score.Valid, photo.String, photo.Valid)
		fmt.Println(born.Time.String(), born.Valid, admin.Bool, admin.Valid)
	}
	var i32 sql.NullInt32
	var i16 sql.NullInt16
	var by sql.NullByte
	var ns sql.Null[string]
	var ni sql.Null[int64]
	fmt.Println(db.QueryRow("SELECT|people|age,age,age,name,photo|name=?", "Bob").Scan(&i32, &i16, &by, &ns, &ni))
	fmt.Println(i32.Int32, i32.Valid, i16.Int16, i16.Valid, by.Byte, by.Valid, ns.V, ns.Valid, ni.V, ni.Valid)

	vs := sql.NullString{String: "x", Valid: true}
	v, err := vs.Value()
	fmt.Println(showValue(v), err)
	vi := sql.NullInt64{Int64: 5, Valid: true}
	v, err = vi.Value()
	fmt.Println(showValue(v), err)
	vi32 := sql.NullInt32{Int32: 6, Valid: true}
	v, err = vi32.Value()
	fmt.Println(showValue(v), err)
	vi16 := sql.NullInt16{Int16: 7, Valid: true}
	v, err = vi16.Value()
	fmt.Println(showValue(v), err)
	vb := sql.NullByte{Byte: 8, Valid: true}
	v, err = vb.Value()
	fmt.Println(showValue(v), err)
	vf := sql.NullFloat64{Float64: 1.5, Valid: true}
	v, err = vf.Value()
	fmt.Println(showValue(v), err)
	vbo := sql.NullBool{Bool: true, Valid: true}
	v, err = vbo.Value()
	fmt.Println(showValue(v), err)
	vt := sql.NullTime{Time: time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC), Valid: true}
	v, err = vt.Value()
	fmt.Println(showValue(v), err)
	vg := sql.Null[int16]{V: 9, Valid: true}
	v, err = vg.Value()
	fmt.Println(showValue(v), err)
	var none sql.NullString
	v, err = none.Value()
	fmt.Println(showValue(v), err)
	var noneG sql.Null[string]
	v, err = noneG.Value()
	fmt.Println(showValue(v), err)

	_, err = db.Exec("INSERT|people|name=?,age=?", sql.NullString{String: "Eve", Valid: true}, sql.NullInt64{})
	fmt.Println(err)
	var age sql.NullInt64
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Eve").Scan(&age), age.Valid)
	var bad sql.NullInt64
	fmt.Println(bad.Scan("x1"), bad.Valid)
	// Output:
	// <nil>
	// Alice true 30 true 9.5 true AB true
	// 1990-03-04 05:06:07 +0000 UTC true true true
	// <nil>
	// Bob true 25 true 7.25 true  false
	// 0001-01-01 00:00:00 +0000 UTC false false false
	// <nil>
	// Chris true 40 true 0 false  false
	// 0001-01-01 00:00:00 +0000 UTC false false false
	// <nil>
	// 25 true 25 true 25 true Bob true 0 false
	// x (string) <nil>
	// 5 (int64) <nil>
	// 6 (int64) <nil>
	// 7 (int64) <nil>
	// 8 (int64) <nil>
	// 1.5 (float64) <nil>
	// true (bool) <nil>
	// 2001-02-03 04:05:06 +0000 UTC (time.Time) <nil>
	// 9 (int64) <nil>
	// <nil> (<nil>) <nil>
	// <nil> (<nil>) <nil>
	// <nil>
	// <nil> false
	// converting driver.Value type string ("x1") to a int64: invalid syntax false
}

func ExampleDB_Exec() {
	db := openDB("exec")
	defer db.Close()
	setupPeople(db)
	res, err := db.Exec("INSERT|people|name=?,age=?", "Dan", 50)
	id, err1 := res.LastInsertId()
	n, err2 := res.RowsAffected()
	fmt.Println(err, id, err1, n, err2)
	res, err = db.Exec("CREATE|pets|name=string")
	_, err1 = res.RowsAffected()
	_, err2 = res.LastInsertId()
	fmt.Println(err, err1, err2)
	_, err = db.Exec("CREATE|pets|name=string")
	fmt.Println(err)
	_, err = db.Exec("INSERT|people|name=?", "x", "y")
	fmt.Println(err)
	_, err = db.Exec("DROP|people")
	fmt.Println(err)
	_, err = db.Exec("INSERT|people|age=?", uint64(1<<63))
	fmt.Println(err)
	_, err = db.Exec("SELECT|people|name")
	fmt.Println(err)
	res, err = db.Exec("WIPE|people")
	n, _ = res.RowsAffected()
	fmt.Println(err, n)
	// Output:
	// <nil> 4 <nil> 1 <nil>
	// <nil> no RowsAffected available after DDL statement no LastInsertId available after DDL statement
	// fakedb: table "pets" already exists
	// sql: expected 1 arguments, got 2
	// fakedb: unsupported command "DROP"
	// sql: converting argument $1 type: uint64 values with high bit set are not supported
	// fakedb: SELECT is not an Exec
	// <nil> 4
}

func ExampleNamed() {
	db := openDB("named")
	defer db.Close()
	setupPeople(db)
	_, err := db.Exec("INSERT|people|name=?", sql.Named("name", "Zoe"))
	fmt.Println(err)
	_, err = db.Exec("INSERT|people|name=?", sql.Named("1x", "Zoe"))
	fmt.Println(err)
	var s string
	o := sql.Out{Dest: &s, In: true}
	_, err = db.Exec("INSERT|people|name=?", sql.Named("out", o))
	fmt.Println(err, o.In)
	na := sql.Named("n", 5)
	fmt.Println(na.Name)
	// Output:
	// sql: driver does not support the use of Named Parameters
	// name "1x" does not begin with a letter
	// sql: converting argument with name "out" type: unsupported type sql.Out, a struct true
	// n
}

func ExampleTx() {
	db := openDB("tx")
	defer db.Close()
	setupPeople(db)
	tx, err := db.Begin()
	fmt.Println(err)
	tx.Exec("INSERT|people|name=?,age=?", "Tom", 1)
	var age int
	fmt.Println(tx.QueryRow("SELECT|people|age|name=?", "Tom").Scan(&age), age)
	fmt.Println(tx.Rollback(), tx.Commit())
	_, err = tx.Exec("INSERT|people|name=?", "x")
	fmt.Println(err)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Tom").Scan(&age))
	ctx := context.Background()
	_, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	fmt.Println(err)
	_, err = db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	fmt.Println(err)
	tx3, _ := db.BeginTx(ctx, nil)
	stmt, _ := db.Prepare("INSERT|people|name=?,age=?")
	ts := tx3.Stmt(stmt)
	_, err = ts.Exec("Ann", 2)
	fmt.Println(err)
	ps, _ := tx3.Prepare("SELECT|people|age|name=?")
	fmt.Println(ps.QueryRow("Ann").Scan(&age), age)
	rows, _ := tx3.Query("SELECT|people|name")
	count := 0
	for rows.Next() {
		count++
	}
	fmt.Println(count, rows.Err())
	db2 := openDB("tx2")
	defer db2.Close()
	other, _ := db2.Prepare("SELECT|people|name")
	_, err = tx3.Stmt(other).Exec()
	fmt.Println(err)
	fmt.Println(tx3.Commit())
	_, err = ps.Exec("Ann")
	fmt.Println(err)
	_, err = ts.Exec("Bo", 3)
	fmt.Println(err)
	_, err = tx3.StmtContext(ctx, stmt).Exec("Bo", 3)
	fmt.Println(err)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Ann").Scan(&age), age)
	opts := sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true}
	fmt.Println(opts.Isolation.String(), opts.ReadOnly)
	fmt.Println(db.Stats().InUse)
	// Output:
	// <nil>
	// <nil> 1
	// <nil> sql: transaction has already been committed or rolled back
	// sql: transaction has already been committed or rolled back
	// sql: no rows in result set
	// sql: driver does not support non-default isolation level
	// sql: driver does not support read-only transactions
	// <nil>
	// <nil> 2
	// 4 <nil>
	// sql: Tx.Stmt: statement from different database used
	// <nil>
	// sql: statement is closed
	// sql: statement is closed
	// sql: transaction has already been committed or rolled back
	// <nil> 2
	// Read Committed true
	// 0
}

func ExampleStmt() {
	db := openDB("stmt")
	defer db.Close()
	setupPeople(db)
	ctx := context.Background()
	ins, err := db.Prepare("INSERT|people|name=?,age=?")
	fmt.Println(err)
	for i, n := range []string{"P1", "P2"} {
		res, err := ins.Exec(n, i+60)
		id, _ := res.LastInsertId()
		fmt.Println(err, id)
	}
	res, err := ins.ExecContext(ctx, "P3", 62)
	id, _ := res.LastInsertId()
	fmt.Println(err, id)
	_, err = ins.Exec("only")
	fmt.Println(err)
	sel, _ := db.PrepareContext(ctx, "SELECT|people|name|age=?")
	var name string
	fmt.Println(sel.QueryRow(61).Scan(&name), name)
	fmt.Println(sel.QueryRowContext(ctx, 40).Scan(&name), name)
	rows, err := sel.QueryContext(ctx, 62)
	for rows.Next() {
		rows.Scan(&name)
		fmt.Println(name)
	}
	rows, err = sel.Query(60)
	for rows.Next() {
		rows.Scan(&name)
		fmt.Println(name, err)
	}
	fmt.Println(ins.Close(), ins.Close(), sel.Close())
	_, err = ins.Exec("a", 1)
	fmt.Println(err)
	_, err = db.Prepare("BOGUS|x")
	fmt.Println(err)
	fmt.Println(statsLine(db.Stats()))
	// Output:
	// <nil>
	// <nil> 4
	// <nil> 5
	// <nil> 6
	// sql: expected 2 arguments, got 1
	// <nil> P2
	// <nil> Chris
	// P3
	// P1 <nil>
	// <nil> <nil> <nil>
	// sql: statement is closed
	// fakedb: unsupported command "BOGUS"
	// max=0 open=1 inuse=0 idle=1 wait=0 waited=false maxIdleClosed=0 idleTimeClosed=0 lifetimeClosed=0
}

func ExampleDB_Stats() {
	db := openDB("stats")
	fmt.Println(statsLine(db.Stats()))
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(time.Hour)
	setupPeople(db)
	fmt.Println(statsLine(db.Stats()))
	r1, _ := db.Query("SELECT|people|name")
	r2, _ := db.Query("SELECT|people|name")
	fmt.Println(statsLine(db.Stats()))
	r1.Close()
	r2.Close()
	fmt.Println(statsLine(db.Stats()))
	db.SetMaxIdleConns(0)
	fmt.Println(statsLine(db.Stats()))
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(5)
	db.Ping()
	fmt.Println(statsLine(db.Stats()))
	fmt.Println(db.Close(), db.Ping())
	fmt.Println(statsLine(db.Stats()))
	// Output:
	// max=0 open=0 inuse=0 idle=0 wait=0 waited=false maxIdleClosed=0 idleTimeClosed=0 lifetimeClosed=0
	// max=2 open=1 inuse=0 idle=1 wait=0 waited=false maxIdleClosed=0 idleTimeClosed=0 lifetimeClosed=0
	// max=2 open=2 inuse=2 idle=0 wait=0 waited=false maxIdleClosed=0 idleTimeClosed=0 lifetimeClosed=0
	// max=2 open=1 inuse=0 idle=1 wait=0 waited=false maxIdleClosed=1 idleTimeClosed=0 lifetimeClosed=0
	// max=2 open=0 inuse=0 idle=0 wait=0 waited=false maxIdleClosed=2 idleTimeClosed=0 lifetimeClosed=0
	// max=1 open=1 inuse=0 idle=1 wait=0 waited=false maxIdleClosed=2 idleTimeClosed=0 lifetimeClosed=0
	// <nil> sql: database is closed
	// max=1 open=0 inuse=0 idle=0 wait=0 waited=false maxIdleClosed=2 idleTimeClosed=0 lifetimeClosed=0
}

func ExampleConn() {
	db := openDB("conn")
	defer db.Close()
	setupPeople(db)
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	fmt.Println(err, conn.PingContext(ctx))
	res, err := conn.ExecContext(ctx, "INSERT|people|name=?,age=?", "Cy", 7)
	n, _ := res.RowsAffected()
	fmt.Println(err, n)
	var age int
	fmt.Println(conn.QueryRowContext(ctx, "SELECT|people|age|name=?", "Cy").Scan(&age), age)
	rows, _ := conn.QueryContext(ctx, "SELECT|people|name")
	count := 0
	for rows.Next() {
		count++
	}
	fmt.Println(count)
	st, _ := conn.PrepareContext(ctx, "SELECT|people|age|name=?")
	fmt.Println(st.QueryRowContext(ctx, "Bob").Scan(&age), age)
	tx, _ := conn.BeginTx(ctx, nil)
	tx.ExecContext(ctx, "INSERT|people|name=Dee")
	var c int
	trows, _ := tx.QueryContext(ctx, "SELECT|people|name")
	for trows.Next() {
		c++
	}
	fmt.Println(c, tx.Rollback())
	err = conn.Raw(func(dc any) error {
		s, err := dc.(driver.Conn).Prepare("SELECT|people|name|age=?")
		if err != nil {
			return err
		}
		fmt.Println(s.NumInput())
		return s.Close()
	})
	fmt.Println(err, db.Stats().InUse)
	fmt.Println(conn.Close(), conn.Close())
	fmt.Println(conn.PingContext(ctx))
	_, err = st.QueryContext(ctx, "Bob")
	fmt.Println(err, db.Stats().InUse)
	// Output:
	// <nil> <nil>
	// <nil> 1
	// <nil> 7
	// 4
	// <nil> 25
	// 5 <nil>
	// 1
	// <nil> 1
	// <nil> sql: connection is already closed
	// sql: connection is already closed
	// sql: connection is already closed 0
}

func ExampleDB_QueryContext() {
	db := openDB("ctx")
	defer db.Close()
	setupPeople(db)
	ctx, cancel := context.WithCancel(context.Background())
	rows, err := db.QueryContext(ctx, "SELECT|people|name")
	for rows.Next() {
		var s string
		rows.Scan(&s)
		fmt.Println(s)
	}
	fmt.Println(err, rows.Err())
	cancel()
	_, err = db.QueryContext(ctx, "SELECT|people|name")
	fmt.Println(err)
	_, err = db.ExecContext(ctx, "INSERT|people|name=x")
	fmt.Println(err)
	fmt.Println(db.PingContext(ctx))
	_, err = db.PrepareContext(ctx, "SELECT|people|name")
	fmt.Println(err)
	_, err = db.BeginTx(ctx, nil)
	fmt.Println(err)
	_, err = db.Conn(ctx)
	fmt.Println(err)
	var s string
	fmt.Println(db.QueryRowContext(ctx, "SELECT|people|name").Scan(&s))
	fmt.Println(db.Stats().InUse)
	// Output:
	// Alice
	// Bob
	// Chris
	// <nil> <nil>
	// context canceled
	// context canceled
	// context canceled
	// context canceled
	// context canceled
	// context canceled
	// context canceled
	// 0
}

func ExampleIsolationLevel() {
	for l := sql.LevelDefault; l <= sql.LevelLinearizable+1; l++ {
		fmt.Println(int(l), l.String())
	}
	fmt.Println(sql.LevelReadUncommitted.String(), sql.LevelWriteCommitted.String(), sql.LevelRepeatableRead.String(), sql.LevelSnapshot.String())
	// Output:
	// 0 Default
	// 1 Read Uncommitted
	// 2 Read Committed
	// 3 Write Committed
	// 4 Repeatable Read
	// 5 Snapshot
	// 6 Serializable
	// 7 Linearizable
	// 8 IsolationLevel(8)
	// Read Uncommitted Write Committed Repeatable Read Snapshot
}

func ExampleRows_ColumnTypes() {
	db := openDB("ct")
	defer db.Close()
	setupPeople(db)
	rows, _ := db.Query("SELECT|people|name,age")
	cts, err := rows.ColumnTypes()
	fmt.Println(len(cts), err)
	for _, ct := range cts {
		l, lok := ct.Length()
		nl, nok := ct.Nullable()
		p, sc, dok := ct.DecimalSize()
		fmt.Println(ct.Name(), ct.DatabaseTypeName() == "", ct.ScanType(), l, lok, nl, nok, p, sc, dok)
	}
	rows.Close()
	_, err = rows.ColumnTypes()
	fmt.Println(err)
	// Output:
	// 2 <nil>
	// name true interface {} 0 false false false 0 0 false
	// age true interface {} 0 false false false 0 0 false
	// sql: Rows are closed
}

type upper struct{ s string }

func (u *upper) Scan(src any) error {
	s, ok := src.(string)
	if !ok {
		return errors.New("upper: not a string")
	}
	u.s = strings.ToUpper(s)
	return nil
}

func countRows(rows *sql.Rows) int {
	n := 0
	for rows.Next() {
		n++
	}
	return n
}

func rowErr(row *sql.Row) error { return row.Err() }

func affected(res sql.Result) int64 {
	n, _ := res.RowsAffected()
	return n
}

func stmtRows(st *sql.Stmt) int {
	rows, _ := st.Query()
	return countRows(rows)
}

func endTx(tx *sql.Tx) error { return tx.Rollback() }

func closeConn(c *sql.Conn) error { return c.Close() }

func firstName(cts []*sql.ColumnType) string { return cts[0].Name() }

func level(l sql.IsolationLevel) string { return l.String() }

func argName(a sql.NamedArg) string { return a.Name }

func ExampleScanner() {
	db := openDB("scanner")
	defer db.Close()
	setupPeople(db)
	var u upper
	var sc sql.Scanner = &u
	fmt.Println(db.QueryRow("SELECT|people|name|name=?", "Bob").Scan(sc), u.s)
	fmt.Println(db.QueryRow("SELECT|people|age|name=?", "Bob").Scan(&u), u.s)
	rows, _ := db.Query("SELECT|people|name")
	fmt.Println(countRows(rows))
	fmt.Println(rowErr(db.QueryRow("SELECT|nosuch|x")))
	res, _ := db.Exec("INSERT|people|name=Fay")
	fmt.Println(affected(res))
	st, _ := db.Prepare("SELECT|people|name")
	fmt.Println(stmtRows(st), st.Close())
	tx, _ := db.Begin()
	fmt.Println(endTx(tx), tx.Rollback() == sql.ErrTxDone)
	c, _ := db.Conn(context.Background())
	fmt.Println(closeConn(c), c.Close() == sql.ErrConnDone)
	rows, _ = db.Query("SELECT|people|age,name")
	cts, _ := rows.ColumnTypes()
	fmt.Println(firstName(cts), rows.Close())
	fmt.Println(level(sql.LevelSerializable), argName(sql.Named("who", "me")))
	// Output:
	// <nil> BOB
	// sql: Scan error on column index 0, name "age": upper: not a string BOB
	// 3
	// fakedb: table "nosuch" does not exist
	// 1
	// 4 <nil>
	// <nil> true
	// <nil> true
	// age <nil>
	// Serializable who
}

func BenchmarkQueryRow(b *testing.B) {
	db := openDB("bench")
	defer db.Close()
	setupPeople(db)
	var age int64
	for i := 0; i < b.N; i++ {
		db.QueryRow("SELECT|people|age|name=?", "Bob").Scan(&age)
	}
}
