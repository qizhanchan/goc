package slog_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"
)

var _ = context.Background
var _ = errors.New
var _ = log.SetFlags
var _ = time.Second
var _ = fmt.Sprint
var _ = os.Stdout

func removeTime(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey && len(groups) == 0 {
		return slog.Attr{}
	}
	return a
}

type point struct {
	X, Y int
}

type Token string

func (Token) LogValue() slog.Value {
	return slog.StringValue("REDACTED_TOKEN")
}

var fixed = time.Date(2023, time.March, 4, 5, 6, 7, 891234567, time.UTC)

func ExampleTextHandler() {
	h := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: removeTime})
	logger := slog.New(h)
	logger.Info("hello", slog.String("name", "Al"), slog.Int("count", 3), slog.Bool("ok", true))
	logger.Info("kinds", slog.Float64("f", 1.5), slog.Uint64("u", 7), slog.Int64("i", -9),
		slog.Duration("d", 1500*time.Millisecond), slog.Time("t", fixed))
	logger.Warn("quoting", slog.String("empty", ""), slog.String("sp ace", "a b"), slog.String("eq", "a=b"),
		slog.String("q", `say "hi"`), slog.String("nl", "x\ny"), slog.String("bs", `C:\dir`), slog.String("uni", "héllo"), slog.String("nbsp", "a\u00a0b"))
	logger.Error("groups", slog.Group("req", slog.String("method", "GET"), slog.Int("status", 200)),
		slog.Group("empty"), slog.Group("", slog.String("inlined", "yes")),
		slog.GroupAttrs("nested", slog.Group("inner", slog.Int("x", 1))))
	logger.Info("any", slog.Any("p", point{1, 2}), slog.Any("err", errors.New("boom")), slog.Any("n", 42),
		slog.Any("s", "str"), slog.Any("lvl", slog.LevelWarn), slog.Any("list", []int{1, 2}))
	logger.Debug("not shown")
	logger.Info("secret", slog.Any("token", Token("shhh")))

	l2 := logger.With(slog.String("app", "demo")).WithGroup("g")
	l2.Info("with", slog.Int("a", 1))
	l3 := l2.With(slog.Int("b", 2)).WithGroup("h")
	l3.Info("deeper", slog.Int("c", 3))
	l3.Info("no attrs")
	logger.WithGroup("").Info("empty group name")
	ctx := context.Background()
	logger.Log(ctx, slog.LevelWarn+1, "custom level", slog.Int("k", 1))
	logger.LogAttrs(ctx, slog.LevelError+2, "attrs", slog.String("k", "v"))
	logger.InfoContext(ctx, "ctx")
	logger.WarnContext(ctx, "ctx warn")
	logger.ErrorContext(ctx, "ctx err")
	logger.DebugContext(ctx, "ctx debug")
	fmt.Println(logger.Enabled(ctx, slog.LevelDebug), logger.Enabled(ctx, slog.LevelInfo), logger.Handler().Enabled(ctx, slog.LevelError))
	// Output:
	// level=INFO msg=hello name=Al count=3 ok=true
	// level=INFO msg=kinds f=1.5 u=7 i=-9 d=1.5s t=2023-03-04T05:06:07.891Z
	// level=WARN msg=quoting empty="" "sp ace"="a b" eq="a=b" q="say \"hi\"" nl="x\ny" bs=C:\dir uni=héllo nbsp="a\u00a0b"
	// level=ERROR msg=groups req.method=GET req.status=200 inlined=yes nested.inner.x=1
	// level=INFO msg=any p="{X:1 Y:2}" err=boom n=42 s=str lvl=WARN list="[1 2]"
	// level=INFO msg=secret token=REDACTED_TOKEN
	// level=INFO msg=with app=demo g.a=1
	// level=INFO msg=deeper app=demo g.b=2 g.h.c=3
	// level=INFO msg="no attrs" app=demo g.b=2
	// level=INFO msg="empty group name"
	// level=WARN+1 msg="custom level" k=1
	// level=ERROR+2 msg=attrs k=v
	// level=INFO msg=ctx
	// level=WARN msg="ctx warn"
	// level=ERROR msg="ctx err"
	// false true true
}

func ExampleJSONHandler() {
	lvl := slog.LevelDebug
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl, ReplaceAttr: removeTime})
	logger := slog.New(h)
	logger.Debug("hello", slog.String("name", "Al"), slog.Int("count", 3), slog.Bool("ok", true))
	logger.Info("kinds", slog.Float64("f", 1.5), slog.Uint64("u", 7), slog.Int64("i", -9),
		slog.Duration("d", 1500*time.Millisecond), slog.Time("t", fixed), slog.Float64("big", 1e21), slog.Float64("small", 1e-7))
	logger.Warn("escaping", slog.String("q", `say "hi" <b>&`), slog.String("ctl", "x\ny\t\x01"), slog.String("bs", `C:\dir`), slog.String("ls", "a\u2028b"), slog.String("bad", "\xff"))
	logger.Error("groups", slog.Group("req", slog.String("method", "GET"), slog.Int("status", 200)),
		slog.Group("empty"), slog.Group("", slog.String("inlined", "yes")))
	logger.Info("any", slog.Any("p", point{1, 2}), slog.Any("err", errors.New("boom")), slog.Any("lvl", slog.LevelWarn), slog.Any("list", []int{1, 2}))
	l2 := logger.With(slog.String("app", "demo")).WithGroup("g")
	l2.Info("with", slog.Int("a", 1))
	l3 := l2.With(slog.Int("b", 2)).WithGroup("h")
	l3.Info("deeper", slog.Int("c", 3))
	l3.Info("no attrs")
	l4 := logger.WithGroup("only")
	l4.Info("group without attrs")
	// Output:
	// {"level":"DEBUG","msg":"hello","name":"Al","count":3,"ok":true}
	// {"level":"INFO","msg":"kinds","f":1.5,"u":7,"i":-9,"d":1500000000,"t":"2023-03-04T05:06:07.891234567Z","big":1e+21,"small":1e-7}
	// {"level":"WARN","msg":"escaping","q":"say \"hi\" <b>&","ctl":"x\ny\t\u0001","bs":"C:\\dir","ls":"a\u2028b","bad":"�"}
	// {"level":"ERROR","msg":"groups","req":{"method":"GET","status":200},"inlined":"yes"}
	// {"level":"INFO","msg":"any","p":{"X":1,"Y":2},"err":"boom","lvl":"WARN","list":[1,2]}
	// {"level":"INFO","msg":"with","app":"demo","g":{"a":1}}
	// {"level":"INFO","msg":"deeper","app":"demo","g":{"b":2,"h":{"c":3}}}
	// {"level":"INFO","msg":"no attrs","app":"demo","g":{"b":2}}
	// {"level":"INFO","msg":"group without attrs"}
}

func ExampleHandler() {
	ctx := context.Background()
	r := slog.NewRecord(fixed, slog.LevelInfo, "direct", 0)
	r.AddAttrs(slog.Int("n", 1))
	th := slog.NewTextHandler(os.Stdout, nil)
	th.Handle(ctx, r)
	jh := slog.NewJSONHandler(os.Stdout, nil)
	jh.Handle(ctx, r)
	var th2 slog.Handler = th.WithAttrs([]slog.Attr{slog.String("pre", "x")})
	th2.WithGroup("grp").Handle(ctx, r)
	jh.WithAttrs([]slog.Attr{slog.String("pre", "x")}).WithGroup("grp").Handle(ctx, r)
	r2 := slog.NewRecord(fixed.Add(-time.Millisecond*891), slog.LevelWarn, "round", 0)
	th.Handle(ctx, r2)
	jh.Handle(ctx, r2)
	r3 := slog.NewRecord(time.Time{}, slog.LevelError, "no time", 0)
	th.Handle(ctx, r3)
	fmt.Println(th.Enabled(ctx, slog.LevelDebug), jh.Enabled(ctx, slog.LevelInfo))

	var lv slog.LevelVar
	lv.Set(slog.LevelWarn)
	h := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: &lv, ReplaceAttr: removeTime})
	logger := slog.New(h)
	logger.Info("hidden")
	logger.Warn("shown")
	lv.Set(slog.LevelInfo)
	logger.Info("now shown")

	upper := func(groups []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		if a.Key == "drop" {
			return slog.Attr{}
		}
		if a.Value.Kind() == slog.KindString {
			a.Value = slog.StringValue(fmt.Sprint(groups) + ":" + a.Value.String())
		}
		return a
	}
	logger2 := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: upper}))
	logger2.WithGroup("g").Info("replaced", slog.String("a", "x"), slog.Int("drop", 1), slog.Group("sub", slog.String("b", "y"), slog.Int("drop", 2)), slog.Group("gone", slog.Int("drop", 3)))
	logger2.With(slog.Group("w", slog.Int("drop", 1))).Info("all dropped")
	// Output:
	// time=2023-03-04T05:06:07.891Z level=INFO msg=direct n=1
	// {"time":"2023-03-04T05:06:07.891234567Z","level":"INFO","msg":"direct","n":1}
	// time=2023-03-04T05:06:07.891Z level=INFO msg=direct pre=x grp.n=1
	// {"time":"2023-03-04T05:06:07.891234567Z","level":"INFO","msg":"direct","pre":"x","grp":{"n":1}}
	// time=2023-03-04T05:06:07.000Z level=WARN msg=round
	// {"time":"2023-03-04T05:06:07.000234567Z","level":"WARN","msg":"round"}
	// level=ERROR msg="no time"
	// false true
	// level=WARN msg=shown
	// level=INFO msg="now shown"
	// level=INFO msg=[]:replaced g.a=[g]:x g.sub.b="[g sub]:y"
	// level=INFO msg="[]:all dropped"
}

func ExampleLevel() {
	for _, l := range []slog.Level{slog.LevelDebug, slog.LevelDebug - 2, slog.LevelInfo, slog.LevelInfo + 1, slog.LevelWarn, slog.LevelError, slog.LevelError + 4, slog.LevelDebug + 3} {
		j, _ := l.MarshalJSON()
		t, _ := l.MarshalText()
		a, _ := l.AppendText([]byte("x:"))
		fmt.Println(l.String(), string(j), string(t), string(a), l.Level())
	}
	for _, s := range []string{"debug", "INFO+3", "Warn-1", "error+0", "bogus", "INFO+x", "DEBUG-10"} {
		var l slog.Level
		err := l.UnmarshalText([]byte(s))
		fmt.Println(s, l, err)
	}
	var l slog.Level
	fmt.Println(l.UnmarshalJSON([]byte(`"WARN+2"`)), l)
	fmt.Println(l.UnmarshalJSON([]byte(`WARN`)), l)

	var v slog.LevelVar
	fmt.Println(v.Level(), v.String())
	v.Set(slog.LevelError)
	t, _ := v.MarshalText()
	a, _ := v.AppendText([]byte("lv:"))
	fmt.Println(v.Level(), v.String(), string(t), string(a))
	fmt.Println(v.UnmarshalText([]byte("debug+1")), v.String())
	fmt.Println(v.UnmarshalText([]byte("nope")), v.String())
	var lr slog.Leveler = slog.LevelWarn
	fmt.Println(lr.Level())
	// Output:
	// DEBUG "DEBUG" DEBUG x:DEBUG DEBUG
	// DEBUG-2 "DEBUG-2" DEBUG-2 x:DEBUG-2 DEBUG-2
	// INFO "INFO" INFO x:INFO INFO
	// INFO+1 "INFO+1" INFO+1 x:INFO+1 INFO+1
	// WARN "WARN" WARN x:WARN WARN
	// ERROR "ERROR" ERROR x:ERROR ERROR
	// ERROR+4 "ERROR+4" ERROR+4 x:ERROR+4 ERROR+4
	// DEBUG+3 "DEBUG+3" DEBUG+3 x:DEBUG+3 DEBUG+3
	// debug DEBUG <nil>
	// INFO+3 INFO+3 <nil>
	// Warn-1 INFO+3 <nil>
	// error+0 ERROR <nil>
	// bogus INFO slog: level string "bogus": unknown name
	// INFO+x INFO slog: level string "INFO+x": strconv.Atoi: parsing "+x": invalid syntax
	// DEBUG-10 DEBUG-10 <nil>
	// <nil> WARN+2
	// invalid syntax WARN+2
	// INFO LevelVar(INFO)
	// ERROR LevelVar(ERROR) ERROR lv:ERROR
	// <nil> LevelVar(DEBUG+1)
	// slog: level string "nope": unknown name LevelVar(DEBUG+1)
	// WARN
}

func ExampleValue() {
	vals := []slog.Value{
		slog.StringValue("s"), slog.IntValue(-3), slog.Int64Value(4), slog.Uint64Value(5),
		slog.Float64Value(2.5), slog.BoolValue(true), slog.DurationValue(90 * time.Second),
		slog.TimeValue(fixed), slog.GroupValue(slog.Int("a", 1), slog.Group("e"), slog.String("b", "x")),
		slog.AnyValue(7), slog.AnyValue(uint8(8)), slog.AnyValue(1.25), slog.AnyValue(false), slog.AnyValue("str"),
		slog.AnyValue(time.Minute), slog.AnyValue(point{3, 4}), slog.AnyValue(errors.New("e")),
		slog.AnyValue(Token("t")),
	}
	for _, v := range vals {
		fmt.Println(v.Kind(), v.Kind().String(), v.String(), v.Resolve().String(), v.Equal(v), v.Equal(slog.IntValue(-3)))
	}
	fmt.Println(slog.StringValue("s").String(), slog.IntValue(-3).Int64(), slog.Uint64Value(5).Uint64(), slog.Float64Value(2.5).Float64(),
		slog.BoolValue(true).Bool(), slog.DurationValue(time.Second).Duration(), slog.TimeValue(fixed).Time().Format(time.RFC3339Nano))
	g := slog.GroupValue(slog.Int("a", 1), slog.String("b", "x"))
	fmt.Println(len(g.Group()), g.Group()[1].Key, g.Group()[1].Value.String())
	lv := slog.AnyValue(Token("t"))
	fmt.Println(lv.LogValuer().LogValue().String(), lv.Resolve().Kind())
	fmt.Println(slog.AnyValue(point{1, 2}).Any(), slog.Kind(42).String(), slog.KindLogValuer, slog.KindAny, slog.KindBool,
		slog.KindDuration, slog.KindFloat64, slog.KindInt64, slog.KindString, slog.KindTime, slog.KindUint64, slog.KindGroup)
	a := slog.Int("k", 1)
	fmt.Println(a.String(), a.Equal(slog.Int("k", 1)), a.Equal(slog.Int("k", 2)), a.Equal(slog.Int64("j", 1)), a.Key, a.Value.Int64())
	fmt.Println(slog.Group("g", slog.Int("a", 1), slog.Group("h", slog.String("b", "c"))).String())
	fmt.Println(slog.TimeKey, slog.LevelKey, slog.MessageKey, slog.SourceKey)
	// Output:
	// String String s s true false
	// Int64 Int64 -3 -3 true true
	// Int64 Int64 4 4 true false
	// Uint64 Uint64 5 5 true false
	// Float64 Float64 2.5 2.5 true false
	// Bool Bool true true true false
	// Duration Duration 1m30s 1m30s true false
	// Time Time 2023-03-04 05:06:07.891234567 +0000 UTC 2023-03-04 05:06:07.891234567 +0000 UTC true false
	// Group Group [a=1 b=x] [a=1 b=x] true false
	// Int64 Int64 7 7 true false
	// Uint64 Uint64 8 8 true false
	// Float64 Float64 1.25 1.25 true false
	// Bool Bool false false true false
	// String String str str true false
	// Duration Duration 1m0s 1m0s true false
	// Any Any {3 4} {3 4} true false
	// Any Any e e true false
	// LogValuer LogValuer t REDACTED_TOKEN true false
	// s -3 5 2.5 true 1s 2023-03-04T05:06:07.891234567Z
	// 2 b x
	// REDACTED_TOKEN String
	// {1 2} <unknown slog.Kind> LogValuer Any Bool Duration Float64 Int64 String Time Uint64 Group
	// k=1 true false false k 1
	// g=[a=1 h=[b=c]]
	// time level msg source
}

func ExampleRecord() {
	r := slog.NewRecord(fixed, slog.LevelWarn, "msg", 0)
	r.AddAttrs(slog.Int("a", 1), slog.Group("empty"), slog.String("b", "two"))
	r.Add(slog.Bool("c", true))
	fmt.Println(r.Message, r.Level, r.Time.Format(time.RFC3339), r.PC, r.NumAttrs(), r.Source() == nil)
	r.Attrs(func(a slog.Attr) bool {
		fmt.Println(a.String())
		return a.Key != "b"
	})
	c := r.Clone()
	c.AddAttrs(slog.Int("d", 4))
	fmt.Println(r.NumAttrs(), c.NumAttrs())
	var src slog.Source
	src.Function, src.File, src.Line = "f", "x.go", 3
	fmt.Println(src.Function, src.File, src.Line)
	// Output:
	// msg WARN 2023-03-04T05:06:07Z 0 3 true
	// a=1
	// b=two
	// 3 4
	// f x.go 3
}

func ExampleSetDefault() {
	log.SetOutput(os.Stdout)
	log.SetFlags(0)
	slog.Info("via log", slog.String("k", "v"), slog.Group("g", slog.Int("n", 1)))
	slog.Debug("hidden")
	old := slog.SetLogLoggerLevel(slog.LevelDebug)
	slog.Debug("debug now", slog.Int("x", 1))
	fmt.Println(old, slog.SetLogLoggerLevel(slog.LevelInfo))
	slog.Warn("warn")
	slog.Error("err")
	slog.With(slog.String("w", "1")).Info("with default")
	slog.Default().WithGroup("dg").Info("group default", slog.Int("a", 1))
	ctx := context.Background()
	slog.InfoContext(ctx, "ictx")
	slog.WarnContext(ctx, "wctx")
	slog.ErrorContext(ctx, "ectx")
	slog.DebugContext(ctx, "dctx")
	slog.Log(ctx, slog.LevelInfo+2, "log")
	slog.LogAttrs(ctx, slog.LevelWarn, "logattrs", slog.Int("z", 26))

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: removeTime})))
	slog.Info("via text", slog.String("k", "v"))
	slog.Default().Info("default text")
	slog.With(slog.Int("n", 2)).Warn("with text")
	// Output:
	// INFO via log k=v g.n=1
	// DEBUG debug now x=1
	// INFO DEBUG
	// WARN warn
	// ERROR err
	// INFO with default w=1
	// INFO group default dg.a=1
	// INFO ictx
	// WARN wctx
	// ERROR ectx
	// INFO+2 log
	// WARN logattrs z=26
	// level=INFO msg="via text" k=v
	// level=INFO msg="default text"
	// level=WARN msg="with text" n=2
}

func ExampleMultiHandler() {
	opts := &slog.HandlerOptions{ReplaceAttr: removeTime}
	t := slog.NewTextHandler(os.Stdout, opts)
	j := slog.NewJSONHandler(os.Stdout, opts)
	lvl := slog.LevelError
	e := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lvl, ReplaceAttr: removeTime})
	m := slog.NewMultiHandler(t, j, e)
	ctx := context.Background()
	fmt.Println(m.Enabled(ctx, slog.LevelDebug), m.Enabled(ctx, slog.LevelInfo))
	m.Handle(ctx, slog.NewRecord(time.Time{}, slog.LevelError, "direct", 0))
	m.WithAttrs([]slog.Attr{slog.Int("p", 1)}).Handle(ctx, slog.NewRecord(time.Time{}, slog.LevelInfo, "pre", 0))
	logger := slog.New(m)
	logger.Info("both", slog.Int("n", 1))
	logger.Error("all three")
	logger.With(slog.String("w", "x")).WithGroup("g").Info("derived", slog.Int("a", 1))

	d := slog.New(slog.DiscardHandler)
	d.Info("discarded")
	fmt.Println(d.Enabled(ctx, slog.LevelError), slog.DiscardHandler.Enabled(ctx, slog.LevelError))
	slog.DiscardHandler.WithGroup("g").WithAttrs(nil).Handle(ctx, slog.NewRecord(time.Time{}, slog.LevelInfo, "x", 0))
	// Output:
	// false true
	// level=ERROR msg=direct
	// {"level":"ERROR","msg":"direct"}
	// level=ERROR msg=direct
	// level=INFO msg=pre p=1
	// {"level":"INFO","msg":"pre","p":1}
	// level=INFO msg=both n=1
	// {"level":"INFO","msg":"both","n":1}
	// level=ERROR msg="all three"
	// {"level":"ERROR","msg":"all three"}
	// level=ERROR msg="all three"
	// level=INFO msg=derived w=x g.a=1
	// {"level":"INFO","msg":"derived","w":"x","g":{"a":1}}
	// false false
}

func dropSource(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey || a.Key == slog.SourceKey {
		return slog.Attr{}
	}
	return a
}

func ExampleLogger() {
	opts := &slog.HandlerOptions{AddSource: true, ReplaceAttr: dropSource}
	var th *slog.TextHandler = slog.NewTextHandler(os.Stdout, opts)
	var jh *slog.JSONHandler = slog.NewJSONHandler(os.Stdout, opts)
	var mh *slog.MultiHandler = slog.NewMultiHandler(th, jh)
	var logger *slog.Logger = slog.New(mh)
	logger.Info("src", slog.Int("n", 1))
	var r slog.Record = slog.NewRecord(time.Time{}, slog.LevelInfo, "rec", 0)
	tok := Token("x")
	var lv slog.LogValuer = tok
	fmt.Println(lv.LogValue().String(), r.Message, opts.AddSource)
	// Output:
	// level=INFO msg=src n=1
	// {"level":"INFO","msg":"src","n":1}
	// REDACTED_TOKEN rec true
}
