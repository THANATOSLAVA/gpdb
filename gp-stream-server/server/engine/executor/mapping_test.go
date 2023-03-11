package executor

import (
	"strings"

	"github.com/blang/semver"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var _ = Describe("mapping test", func() {
	It("base mapping test", func() {
		empty := &BaseMapping{}
		Expect(db.JoinExpressions(empty.ToTargetColumnExpressions(""), ",")).To(Equal(""))
		Expect(db.JoinExpressions(empty.ToTargetColumnExpressions("f"), ",")).To(Equal(""))

		targetColumns := []string{"a", "b"}
		b := &BaseMapping{targetColumns: targetColumns}
		Expect(db.JoinExpressions(b.ToTargetColumnExpressions(""), ",")).To(Equal("a,b"))
		Expect(db.JoinExpressions(b.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b"))
	})

	It("simple expression mapping test", func() {
		m := NewSimpleExpressionMapping()
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(""))
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(true), ",")).To(Equal(""))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal(""))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal(""))
		Expect(len(m.GetMapping())).To(Equal(0))
		Expect(m.TargetColumnAlreadyMapped("a")).To(BeFalse())

		sq := m.ToSelectQuery(db.NewTableExpression("", "t"), false, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select * from "t"`))
		sq = m.ToSelectQuery(db.NewTableExpression("s", "t"), false, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select * from "s"."t"`))
		sq = m.ToSelectQuery(db.NewTableExpression("s", "t"), false, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select * from "s"."t" where a!=1`))

		m.AddMapping("a", "(key->>'age')::int")
		m.Append([]string{"b"})
		Expect(m.TargetColumnAlreadyMapped("a")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("b")).To(BeTrue())

		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`(key->>'age')::int,b`))
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(true), ",")).To(Equal(`(key->>'age')::int AS a,b AS b`))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b"))

		sq = m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (key->>'age')::int as a,b as b from "t"`))
		sq = m.ToSelectQuery(db.NewTableExpression("s", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (key->>'age')::int as a,b as b from "s"."t"`))
		sq = m.ToSelectQuery(db.NewTableExpression("s", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (key->>'age')::int as a,b as b from "s"."t" where a!=1`))
	})

	It("user-defined function expression mapping test,gpdb version >= 6", func() {
		version := semver.Version{Major: 6}
		m := NewUserDefinedFunctionMapping("public", "add", []string{"a", "b"}, map[string]string{"k": "v"}, version)
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b"))
		Expect(m.TargetColumnAlreadyMapped("a")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("b")).To(BeTrue())

		sq := m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "t" as s,public.add(s,'{"k":"v"}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "sc"."t" as s,public.add(s,'{"k":"v"}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "sc"."t" as s,public.add(s,'{"k":"v"}'::json) as f where a!=1`))

		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`public.add($1,'{"k":"v"}'::json)`))

		// with schema
		m = NewUserDefinedFunctionMapping("public", "add", []string{"a", "b"}, nil, version)
		sq = m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "t" as s,public.add(s,'{}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "sc"."t" as s,public.add(s,'{}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "sc"."t" as s,public.add(s,'{}'::json) as f where a!=1`))

		// without schema and properties
		m = NewUserDefinedFunctionMapping("", "add", []string{"a", "b"}, nil, version)
		sq = m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "t" as s,add(s,'{}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "sc"."t" as s,add(s,'{}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b from "sc"."t" as s,add(s,'{}'::json) as f where a!=1`))
	})

	It("complex expression mapping test,gpdb version >= 6", func() {
		version := semver.Version{Major: 6}
		simple := NewSimpleExpressionMapping()
		udf := NewUserDefinedFunctionMapping("public", "add", []string{"a", "b"}, map[string]string{"k": "v"}, version)
		m := NewComplexMapping(udf, simple)
		Expect(m.TargetColumnAlreadyMapped("a")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("b")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("c")).To(BeFalse())
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b"))
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`public.add($1,'{"k":"v"}'::json)`))

		m.AddMapping("c", "(key->>'c')::text")
		Expect(m.TargetColumnAlreadyMapped("c")).To(BeTrue())
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b,c"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b,f.c"))

		sq := m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b,s.c from "t" as s,public.add(s,'{"k":"v"}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b,s.c from "sc"."t" as s,public.add(s,'{"k":"v"}'::json) as f`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select f.a,f.b,s.c from "sc"."t" as s,public.add(s,'{"k":"v"}'::json) as f where a!=1`))
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`(key->>'c')::text,public.add($1,'{"k":"v"}'::json)`))
	})

	It("user-defined function expression mapping test,gpdb version < 6", func() {
		version := semver.Version{Major: 5}
		m := NewUserDefinedFunctionMapping("public", "add", []string{"a", "b"}, map[string]string{"k": "v"}, version)
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b"))
		Expect(m.TargetColumnAlreadyMapped("a")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("b")).To(BeTrue())

		sq := m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select public.add(s,'{"k":"v"}'::json) from "t" as s) as sub(f)`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select public.add(s,'{"k":"v"}'::json) from "sc"."t" as s) as sub(f)`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select public.add(s,'{"k":"v"}'::json) from "sc"."t" as s where a!=1) as sub(f)`))

		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`public.add($1,'{"k":"v"}'::json)`))

		// with schema
		m = NewUserDefinedFunctionMapping("public", "add", []string{"a", "b"}, nil, version)
		sq = m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select public.add(s,'{}'::json) from "t" as s) as sub(f)`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select public.add(s,'{}'::json) from "sc"."t" as s where a!=1) as sub(f)`))

		// without schema and properties
		m = NewUserDefinedFunctionMapping("", "add", []string{"a", "b"}, nil, version)
		sq = m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select add(s,'{}'::json) from "t" as s) as sub(f)`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b from (select add(s,'{}'::json) from "sc"."t" as s where a!=1) as sub(f)`))
	})

	It("complex expression mapping test,gpdb version < 6", func() {
		version := semver.Version{Major: 5}
		simple := NewSimpleExpressionMapping()
		udf := NewUserDefinedFunctionMapping("public", "add", []string{"a", "b"}, map[string]string{"k": "v"}, version)
		m := NewComplexMapping(udf, simple)
		Expect(m.TargetColumnAlreadyMapped("a")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("b")).To(BeTrue())
		Expect(m.TargetColumnAlreadyMapped("c")).To(BeFalse())
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b"))
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`public.add($1,'{"k":"v"}'::json)`))

		m.AddMapping("c", "(key->>'c')::text")
		Expect(m.TargetColumnAlreadyMapped("c")).To(BeTrue())
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions(""), ",")).To(Equal("a,b,c"))
		Expect(db.JoinExpressions(m.ToTargetColumnExpressions("f"), ",")).To(Equal("f.a,f.b,f.c"))

		sq := m.ToSelectQuery(db.NewTableExpression("", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b,c from (select public.add(s,'{"k":"v"}'::json),c from "t" as s) as sub(f)`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b,c from (select public.add(s,'{"k":"v"}'::json),c from "sc"."t" as s) as sub(f)`))
		sq = m.ToSelectQuery(db.NewTableExpression("sc", "t"), true, "a!=1", "").Construct()
		Expect(strings.ToLower(sq)).To(Equal(`select (f).a,(f).b,c from (select public.add(s,'{"k":"v"}'::json),c from "sc"."t" as s where a!=1) as sub(f)`))
		Expect(db.JoinExpressions(m.ToSourceColumnExpressions(false), ",")).To(Equal(`(key->>'c')::text,public.add($1,'{"k":"v"}'::json)`))
	})
})
