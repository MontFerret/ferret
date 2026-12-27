package compiler_test

import (
	"fmt"
	"strings"
)

type (
	// snapshotRand is a splitmix64 generator. A seed yields the same queries on
	// every Go version and platform, which the standard generators do not
	// promise for every constructor.
	snapshotRand struct{ state uint64 }

	snapshotKind int

	snapshotVar struct {
		name string
		kind snapshotKind
		// weight estimates the length of the text a variable holds.
		weight int
		// bits bounds the magnitude of an integer, or of the elements of a list.
		bits    int
		mutable bool
	}

	snapshotFunc struct {
		name   string
		kind   snapshotKind
		arity  int
		weight int
		bits   int
	}

	// snapshotQueryGenerator writes terminating programs that only need the
	// instrumented host functions T, V and FAIL and the parameter @p. Every
	// program runs to its RETURN: operands have the type their operator needs,
	// integers stay within range, and FAIL is only called where the failure is
	// recovered. Loops range over short lists or count to a small constant.
	snapshotQueryGenerator struct {
		rnd *snapshotRand
		// joined holds the expressions and variables whose value arrives from
		// one of several branches: conditional and MATCH expressions, recovery
		// fallbacks and the variables bound to them.
		joined map[string]bool
		vars   []snapshotVar
		funcs  []snapshotFunc
		names  int
		probes int
		// weight estimates the length of the text the expression being written
		// can produce.
		weight int
		// bits bounds the magnitude of the integer expression written last, or
		// of the elements of the list written last.
		bits int
		// linear programs contain no branch, loop or handler, so the optimizer
		// sees a single basic block.
		linear bool
		// joins lets a joined value stand directly to the right of "+". See
		// snapshotJoinsEnv.
		joins bool
	}
)

const (
	snapshotInt snapshotKind = iota
	snapshotString
	snapshotBool
	snapshotList
	snapshotObject
	snapshotAny
)

const (
	// snapshotMaxWeight bounds the text a variable may hold and still be read
	// by a later expression. Without it repeated concatenation doubles string
	// lengths and a long program spends its time copying megabytes.
	snapshotMaxWeight = 96

	// snapshotMaxBits bounds an operand of integer arithmetic. A value that
	// may be larger is reduced modulo 1000 first, so the sum or product of two
	// operands always fits an integer.
	snapshotMaxBits = 30

	// snapshotDigitBits covers a digit and an argument count, and
	// snapshotReducedBits a value reduced modulo 1000.
	snapshotDigitBits   = 4
	snapshotReducedBits = 10

	// snapshotGrownBits bounds a variable that a loop body added to. The body
	// adds at most three operands for each of fewer than 1024 elements.
	snapshotGrownBits = snapshotMaxBits + 12
)

func newSnapshotQueryGenerator(seed uint64, joins bool) *snapshotQueryGenerator {
	g := &snapshotQueryGenerator{rnd: &snapshotRand{state: seed}, joined: map[string]bool{}, joins: joins}
	g.linear = g.rnd.chance(30)

	return g
}

func (r *snapshotRand) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb

	return z ^ (z >> 31)
}

func (r *snapshotRand) intn(n int) int {
	return int(r.next() % uint64(n))
}

func (r *snapshotRand) chance(percent int) bool {
	return r.intn(100) < percent
}

// malform damages the first 40 lines of a query with one or two edits:
// truncation, deletion, duplication, a word swap, or stray text.
func (r *snapshotRand) malform(query string) string {
	if lines := strings.SplitAfterN(query, "\n", 41); len(lines) > 40 {
		query = strings.Join(lines[:40], "")
	}

	stray := []string{"(", ")", "{", "}", "[", "]", ",", "+", "'", "`", "?", ":", "=>", "..", "=", "@",
		" RETURN ", " LET ", " FOR ", " IN ", " AND ", " ON ERROR ", "${", "\"", "é", "→"}

	for range 1 + r.intn(2) {
		if query == "" {
			break
		}

		at := r.intn(len(query) + 1)

		switch r.intn(6) {
		case 0:
			query = query[:at]
		case 1:
			end := min(len(query), at+1+r.intn(8))
			query = query[:at] + query[end:]
		case 2:
			end := min(len(query), at+1+r.intn(12))
			query = query[:end] + query[at:end] + query[end:]
		case 3:
			words := strings.Split(query, " ")
			if len(words) > 2 {
				i := r.intn(len(words) - 1)
				words[i], words[i+1] = words[i+1], words[i]
			}

			query = strings.Join(words, " ")
		default:
			// Stray text is all ASCII except the last two entries, which are
			// applied last so that no later edit can split a rune.
			text := stray[r.intn(len(stray)-2)]
			query = query[:at] + text + query[at:]
		}
	}

	if r.chance(8) {
		at := r.intn(len(query) + 1)
		query = query[:at] + stray[len(stray)-2+r.intn(2)] + query[at:]
	}

	return query
}

// weightOf is the weight of a value of a kind built from an expression of the
// given weight. Numbers, booleans and the short lists stay short whatever they
// were computed from.
func (k snapshotKind) weightOf(weight int) int {
	switch k {
	case snapshotInt, snapshotBool:
		return 2
	case snapshotList:
		return 16
	default:
		return weight + 2
	}
}

// program writes the query, 3 to 14 statements long, and reports whether it
// is a long one. With large set, one program in eight has 40 to 119 statements
// and one in 25 has 300 to 699, which needs hundreds of registers. Parsing a
// program of a hundred statements takes a few hundred milliseconds, so the
// default run leaves those out.
func (g *snapshotQueryGenerator) program(large bool) (string, bool) {
	size, long := 3+g.rnd.intn(12), false

	switch roll := g.rnd.intn(100); {
	case !large:
	case roll < 4:
		size, long = 300+g.rnd.intn(400), true
	case roll < 16:
		size, long = 40+g.rnd.intn(80), true
	}

	var out strings.Builder

	for range size {
		g.statement(&out)
	}

	out.WriteString("RETURN [")

	listed := 0

	for i, v := range g.vars {
		if listed == 16 || i > 0 && !g.rnd.chance(50) {
			continue
		}

		if listed > 0 {
			out.WriteString(", ")
		}

		out.WriteString(v.name)
		listed++
	}

	if listed == 0 {
		out.WriteString(g.intExpr(1))
	}

	out.WriteString("]")

	return out.String(), long
}

func (g *snapshotQueryGenerator) name(prefix string) string {
	g.names++

	return fmt.Sprintf("%s%d", prefix, g.names)
}

func (g *snapshotQueryGenerator) pick(match func(snapshotVar) bool) (snapshotVar, bool) {
	count := 0

	for _, v := range g.vars {
		if match(v) {
			count++
		}
	}

	if count == 0 {
		return snapshotVar{}, false
	}

	target := g.rnd.intn(count)

	for _, v := range g.vars {
		if !match(v) {
			continue
		}

		if target == 0 {
			return v, true
		}

		target--
	}

	return snapshotVar{}, false
}

// pickKind chooses a variable of a kind that is short enough to read again,
// adds its weight to the expression being written and takes over its bits.
func (g *snapshotQueryGenerator) pickKind(kind snapshotKind) (string, bool) {
	v, ok := g.pick(func(v snapshotVar) bool { return v.kind == kind && v.weight <= snapshotMaxWeight })
	g.weight += v.weight
	g.bits = v.bits

	return v.name, ok
}

// join records an expression whose value arrives from one of several branches.
func (g *snapshotQueryGenerator) join(expr string) string {
	g.joined[expr] = true

	return expr
}

// addend returns expr as an operand on the right of "+". Unless joins is set, a
// joined value passes through the identity probe first.
func (g *snapshotQueryGenerator) addend(expr string) string {
	if g.joins || !g.joined[expr] {
		return expr
	}

	return g.probe(expr)
}

func (g *snapshotQueryGenerator) probe(expr string) string {
	g.probes++

	return fmt.Sprintf("T(%d, %s)", g.probes, expr)
}

func (g *snapshotQueryGenerator) fail() string {
	g.probes++

	return fmt.Sprintf("FAIL(%d)", g.probes)
}

// reduced returns an integer expression as an operand of arithmetic.
func (g *snapshotQueryGenerator) reduced(expr string) string {
	if g.bits <= snapshotMaxBits {
		return expr
	}

	g.bits = snapshotReducedBits

	return "(" + expr + " % 1000)"
}

func (g *snapshotQueryGenerator) call(kind snapshotKind, depth int) (string, bool) {
	count := 0

	for _, f := range g.funcs {
		if f.kind == kind {
			count++
		}
	}

	if count == 0 {
		return "", false
	}

	target := g.rnd.intn(count)

	for _, f := range g.funcs {
		if f.kind != kind {
			continue
		}

		if target > 0 {
			target--

			continue
		}

		args := make([]string, f.arity)
		for i := range args {
			args[i] = g.reduced(g.intExpr(depth - 1))
		}

		g.weight += f.weight
		g.bits = f.bits

		return f.name + "(" + strings.Join(args, ", ") + ")", true
	}

	return "", false
}

func (g *snapshotQueryGenerator) intLeaf() string {
	g.weight += 2

	if name, ok := g.pickKind(snapshotInt); ok && g.rnd.chance(70) {
		return g.reduced(name)
	}

	g.bits = snapshotDigitBits

	return fmt.Sprint(g.rnd.intn(10))
}

func (g *snapshotQueryGenerator) intExpr(depth int) string {
	if depth <= 0 || g.rnd.chance(25) {
		return g.intLeaf()
	}

	switch g.rnd.intn(9) {
	case 0:
		return g.sum(depth, " + ")
	case 1:
		return g.sum(depth, " - ")
	case 2:
		left := g.reduced(g.intExpr(depth - 1))
		bits := g.bits
		right := g.intLeaf()
		g.bits += bits

		return "(" + left + " * " + right + ")"
	case 3:
		return g.probe(g.intExpr(depth - 1))
	case 4:
		parts := make([]string, 3+g.rnd.intn(8))
		bits := 0

		for i := range parts {
			parts[i] = g.intLeaf()
			bits = max(bits, g.bits)

			if i > 0 {
				parts[i] = g.addend(parts[i])
			}
		}

		g.bits = bits + snapshotDigitBits

		return "(" + strings.Join(parts, " + ") + ")"
	case 5:
		if text, ok := g.call(snapshotInt, depth); ok {
			return text
		}
	case 6:
		if !g.linear {
			return g.conditional(depth, g.intExpr)
		}
	case 7:
		if !g.linear {
			subject := g.intExpr(depth - 1)

			return g.match(subject, snapshotInt, depth, g.intExpr)
		}
	case 8:
		return "(-" + g.intLeaf() + ")"
	}

	return g.intLeaf()
}

// sum adds or subtracts two integer expressions.
func (g *snapshotQueryGenerator) sum(depth int, operator string) string {
	left := g.reduced(g.intExpr(depth - 1))
	bits := g.bits
	right := g.reduced(g.intExpr(depth - 1))

	if operator == " + " {
		right = g.addend(right)
	}

	g.bits = max(bits, g.bits) + 1

	return "(" + left + operator + right + ")"
}

// conditional writes a conditional expression whose arms come from arm.
func (g *snapshotQueryGenerator) conditional(depth int, arm func(int) string) string {
	test := g.boolExpr(depth - 1)
	first := arm(depth - 1)
	bits := g.bits
	second := arm(depth - 1)
	g.bits = max(bits, g.bits)

	return g.join("(" + test + " ? " + first + " : " + second + ")")
}

// match writes a MATCH expression over subject, which the caller has just
// built and which holds a value of the given kind.
func (g *snapshotQueryGenerator) match(subject string, kind snapshotKind, depth int, arm func(int) string) string {
	var out strings.Builder

	subjectBits, bits := g.bits, 0
	next := func() string {
		text := arm(depth - 1)
		bits = max(bits, g.bits)

		return text
	}

	if g.rnd.chance(30) {
		out.WriteString("(MATCH { ")

		for range 1 + g.rnd.intn(2) {
			out.WriteString("WHEN " + g.boolExpr(depth-1) + " => " + next() + ", ")
		}

		out.WriteString("_ => " + next() + " })")
		g.bits = bits

		return g.join(out.String())
	}

	out.WriteString("(MATCH " + subject + " { ")

	for i := range 1 + g.rnd.intn(3) {
		fmt.Fprintf(&out, "%d => %s, ", i, next())
	}

	if g.rnd.chance(40) {
		bound := g.name("k")
		guard := bound + " > 4"

		if kind != snapshotInt {
			guard = bound + " != 's0'"
		}

		g.vars = append(g.vars, snapshotVar{name: bound, kind: kind, bits: subjectBits})
		out.WriteString(bound + " WHEN " + guard + " => " + next() + ", ")
		g.vars = g.vars[:len(g.vars)-1]
	}

	out.WriteString("_ => " + next() + " })")
	g.bits = bits

	return g.join(out.String())
}

func (g *snapshotQueryGenerator) strLeaf() string {
	g.weight += 2

	if name, ok := g.pickKind(snapshotString); ok && g.rnd.chance(70) {
		return name
	}

	return fmt.Sprintf("'s%d'", g.rnd.intn(5))
}

func (g *snapshotQueryGenerator) anyLeaf() string {
	switch g.rnd.intn(6) {
	case 0:
		return "@p"
	case 1:
		if name, ok := g.pickKind(snapshotObject); ok {
			return name + "." + string("abc"[g.rnd.intn(3)])
		}
	case 2:
		if name, ok := g.pickKind(snapshotAny); ok {
			return name
		}
	case 3:
		if name, ok := g.pickKind(snapshotList); ok {
			return name + "[0]"
		}
	case 4:
		return g.intLeaf()
	}

	return g.strLeaf()
}

// concatChain joins operands of known and unknown type with "+". Its first
// operand is a string, so the value is a string whatever the others hold.
func (g *snapshotQueryGenerator) concatChain(depth int) string {
	parts := make([]string, 2+g.rnd.intn(11))
	parts[0] = g.strLeaf()

	for i := 1; i < len(parts); i++ {
		switch g.rnd.intn(8) {
		case 0, 1:
			parts[i] = g.strLeaf()
		case 2:
			parts[i] = g.intLeaf()
		case 3, 4:
			parts[i] = g.anyLeaf()
		case 5:
			parts[i] = g.probe(g.anyLeaf())
		case 6:
			parts[i] = g.strExpr(depth - 1)
		default:
			parts[i] = g.intExpr(depth - 1)
		}

		parts[i] = g.addend(parts[i])
	}

	return "(" + strings.Join(parts, " + ") + ")"
}

func (g *snapshotQueryGenerator) strExpr(depth int) string {
	if depth <= 0 || g.rnd.chance(20) {
		return g.strLeaf()
	}

	switch g.rnd.intn(7) {
	case 0, 1, 2:
		return g.concatChain(depth)
	case 3:
		return "`t${" + g.anyLeaf() + "}-${" + g.intExpr(depth-1) + "}`"
	case 4:
		if text, ok := g.call(snapshotString, depth); ok {
			return text
		}
	case 5:
		if !g.linear {
			return g.conditional(depth, g.strExpr)
		}
	case 6:
		if !g.linear {
			subject := g.intExpr(depth - 1)

			return g.match(subject, snapshotInt, depth, g.strExpr)
		}
	}

	return g.concatChain(depth)
}

func (g *snapshotQueryGenerator) boolExpr(depth int) string {
	if depth <= 0 || g.rnd.chance(20) {
		if name, ok := g.pickKind(snapshotBool); ok && g.rnd.chance(60) {
			return name
		}

		return []string{"TRUE", "FALSE"}[g.rnd.intn(2)]
	}

	switch g.rnd.intn(8) {
	case 0:
		return "(" + g.intExpr(depth-1) + " < " + g.intExpr(depth-1) + ")"
	case 1:
		return "(" + g.intExpr(depth-1) + " == " + g.intExpr(depth-1) + ")"
	case 2:
		return "(" + g.strExpr(depth-1) + " != " + g.strExpr(depth-1) + ")"
	case 3:
		return g.probe(g.boolExpr(depth - 1))
	case 4:
		if !g.linear {
			return "(" + g.boolExpr(depth-1) + " AND " + g.boolExpr(depth-1) + ")"
		}
	case 5:
		if !g.linear {
			return "(" + g.boolExpr(depth-1) + " OR " + g.boolExpr(depth-1) + ")"
		}
	case 6:
		return "(NOT " + g.boolExpr(depth-1) + ")"
	case 7:
		return "(" + g.intExpr(depth-1) + " IN " + g.listExpr(depth-1) + ")"
	}

	return "(" + g.intLeaf() + " >= " + g.intLeaf() + ")"
}

func (g *snapshotQueryGenerator) listLiteral(depth int) string {
	parts := make([]string, 1+g.rnd.intn(4))
	bits := 0

	for i := range parts {
		parts[i] = g.intExpr(depth - 1)
		bits = max(bits, g.bits)
	}

	g.bits = bits

	return "[" + strings.Join(parts, ", ") + "]"
}

func (g *snapshotQueryGenerator) listExpr(depth int) string {
	if depth <= 0 || g.rnd.chance(25) {
		if name, ok := g.pickKind(snapshotList); ok && g.rnd.chance(60) {
			return name
		}

		return g.listLiteral(1)
	}

	switch g.rnd.intn(5) {
	case 0:
		return g.listLiteral(depth)
	case 1:
		list := g.listExpr(depth - 1)
		bits := g.bits
		item := g.intExpr(depth - 1)
		g.bits = max(bits, g.bits)

		return "[..." + list + ", " + item + "]"
	default:
		if g.linear {
			return g.listLiteral(depth)
		}

		return g.loopExpr(depth)
	}
}

// source returns what a loop iterates: a list or, one time in five, a range.
// A range can be iterated but neither indexed nor spread, so no variable is
// bound to one.
func (g *snapshotQueryGenerator) source(depth int) string {
	if g.rnd.chance(20) {
		g.bits = snapshotDigitBits

		return fmt.Sprintf("%d..%d", g.rnd.intn(3), 3+g.rnd.intn(3))
	}

	return g.listExpr(depth)
}

// loopExpr builds a FOR expression over a short list. Its clauses cover
// filtering, sorting, limiting and both COLLECT forms that replace the row.
func (g *snapshotQueryGenerator) loopExpr(depth int) string {
	item := g.name("x")
	source := g.source(depth - 1)

	g.vars = append(g.vars, snapshotVar{name: item, kind: snapshotInt, bits: g.bits})
	defer func() { g.vars = g.vars[:len(g.vars)-1] }()

	var out strings.Builder

	out.WriteString("(FOR " + item + " IN " + source)

	switch g.rnd.intn(7) {
	case 0:
		out.WriteString(" FILTER " + g.boolExpr(depth-1))
	case 1:
		out.WriteString(" SORT " + item + " DESC")
	case 2:
		out.WriteString(" SORT " + item + " LIMIT 2")
	case 3:
		group := g.name("g")
		out.WriteString(" COLLECT " + group + " = " + item + " % 2")
		g.vars[len(g.vars)-1] = snapshotVar{name: group, kind: snapshotInt, bits: snapshotDigitBits}
	case 4:
		count := g.name("c")
		out.WriteString(" COLLECT WITH COUNT INTO " + count)
		g.vars[len(g.vars)-1] = snapshotVar{name: count, kind: snapshotInt, bits: snapshotReducedBits}
	}

	out.WriteString(" RETURN " + g.intExpr(depth-1) + ")")

	return out.String()
}

// declare writes a declaration of expr, which the caller has just built, and
// gives the variable the weight and bits that building it left behind.
func (g *snapshotQueryGenerator) declare(out *strings.Builder, keyword, prefix string, kind snapshotKind, expr string) string {
	name := g.name(prefix)

	out.WriteString(keyword + " " + name + " = " + expr + "\n")
	g.vars = append(g.vars, snapshotVar{
		name: name, kind: kind, mutable: keyword == "VAR", weight: kind.weightOf(g.weight), bits: g.bits,
	})
	g.joined[name] = g.joined[expr]
	g.weight = 0

	return name
}

// rebind records what a variable holds after an assignment.
func (g *snapshotQueryGenerator) rebind(name string, kind snapshotKind, weight, bits int, joined bool) {
	for i := range g.vars {
		if g.vars[i].name == name {
			g.vars[i].kind, g.vars[i].weight, g.vars[i].bits = kind, kind.weightOf(weight), bits
		}
	}

	g.joined[name] = joined
	g.weight = 0
}

func (g *snapshotQueryGenerator) statement(out *strings.Builder) {
	const depth = 2

	g.weight = 0

	switch roll := g.rnd.intn(100); {
	case roll < 16:
		g.declare(out, "LET", "i", snapshotInt, g.intExpr(depth))
	case roll < 34:
		g.declare(out, "LET", "s", snapshotString, g.strExpr(depth))
	case roll < 40:
		g.declare(out, "LET", "b", snapshotBool, g.boolExpr(depth))
	case roll < 46:
		g.declare(out, "LET", "l", snapshotList, g.listExpr(depth))
	case roll < 50:
		g.declare(out, "LET", "o", snapshotObject,
			"{a: "+g.intExpr(1)+", b: "+g.strExpr(1)+", c: "+g.listLiteral(1)+"}")
	case roll < 58:
		if g.rnd.chance(50) {
			g.declare(out, "VAR", "m", snapshotInt, g.intExpr(depth))
		} else {
			g.declare(out, "VAR", "m", snapshotString, g.strExpr(depth))
		}
	case roll < 68:
		g.assign(out)
	case roll < 74:
		g.function(out)
	case roll < 79:
		out.WriteString(g.probe(g.anyLeaf()) + "\n")
	case roll < 83:
		args := make([]string, 1+g.rnd.intn(12))
		for i := range args {
			args[i] = g.anyLeaf()
		}

		g.bits = snapshotDigitBits
		g.declare(out, "LET", "i", snapshotInt, "V("+strings.Join(args, ", ")+")")
	case roll < 88:
		g.recovery(out)
	case roll < 93:
		g.loop(out)
	default:
		g.mutatingChain(out)
	}
}

func (g *snapshotQueryGenerator) mutable() (snapshotVar, bool) {
	return g.pick(func(v snapshotVar) bool { return v.mutable })
}

// assign rebinds a mutable variable. A third of the assignments also change
// the kind of value it holds.
func (g *snapshotQueryGenerator) assign(out *strings.Builder) {
	target, ok := g.mutable()
	if !ok {
		g.declare(out, "VAR", "m", snapshotInt, g.intExpr(1))

		return
	}

	g.weight = 0

	switch {
	case g.rnd.chance(33):
		if target.kind == snapshotString {
			g.store(out, target, "=", snapshotInt, g.intExpr(2))
		} else {
			g.store(out, target, "=", snapshotString, g.strExpr(2))
		}
	case target.kind == snapshotInt:
		g.store(out, target, []string{"=", "+=", "-=", "*="}[g.rnd.intn(4)], snapshotInt, g.intExpr(2))
	case target.kind == snapshotString:
		g.store(out, target, []string{"=", "+="}[g.rnd.intn(2)], snapshotString, g.strExpr(2))
	default:
		g.store(out, target, "=", snapshotString, g.strExpr(2))
	}
}

// store writes an assignment of expr, which the caller has just built. A
// compound assignment that could leave the integer range becomes a plain one.
func (g *snapshotQueryGenerator) store(out *strings.Builder, target snapshotVar, operator string, kind snapshotKind, expr string) {
	weight := g.weight

	if kind == snapshotInt && operator != "=" {
		expr = g.reduced(expr)

		switch grown := max(target.bits, g.bits) + 1; {
		case operator == "*=" && target.bits+g.bits <= 2*snapshotMaxBits:
			g.bits += target.bits
		case operator != "*=" && grown <= 2*snapshotMaxBits:
			g.bits = grown
		default:
			operator = "="
		}
	}

	joined := false

	switch operator {
	case "=":
		joined = g.joined[expr]
	case "+=":
		expr = g.addend(expr)
		weight += target.weight
	default:
		weight += target.weight
	}

	out.WriteString(target.name + " " + operator + " " + expr + "\n")
	g.rebind(target.name, kind, weight, g.bits, joined)
}

// enclose opens a body that runs when the mutable variables may hold another
// kind of value than they do where it is written: a function is called later
// and a loop body runs again. Inside, such a variable is read without
// assuming its kind. The returned function closes the body.
func (g *snapshotQueryGenerator) enclose() func() {
	scope := len(g.vars)
	kinds := make([]snapshotKind, scope)

	for i := range g.vars {
		kinds[i] = g.vars[i].kind

		if g.vars[i].mutable {
			g.vars[i].kind = snapshotAny
		}
	}

	return func() {
		g.vars = g.vars[:scope]

		for i, kind := range kinds {
			g.vars[i].kind = kind
		}
	}
}

// function declares a function that reads its parameters and captures the
// variables in scope, including mutable ones and earlier functions. A call
// passes operands of arithmetic, so a parameter is as wide as one.
func (g *snapshotQueryGenerator) function(out *strings.Builder) {
	fn := snapshotFunc{name: g.name("f"), kind: snapshotInt, arity: g.rnd.intn(3)}
	if g.rnd.chance(40) {
		fn.kind = snapshotString
	}

	leave := g.enclose()
	params := make([]string, fn.arity)

	for i := range params {
		params[i] = g.name("a")
		g.vars = append(g.vars, snapshotVar{name: params[i], kind: snapshotInt, bits: snapshotMaxBits})
	}

	body := func() string {
		g.weight = 0

		text := ""
		if fn.kind == snapshotString {
			text = g.strExpr(2)
		} else {
			text = g.intExpr(2)
		}

		fn.weight, fn.bits = g.weight, g.bits

		return text
	}

	out.WriteString("FUNC " + fn.name + "(" + strings.Join(params, ", ") + ")")

	if g.rnd.chance(50) {
		out.WriteString(" => " + body() + "\n")
	} else {
		out.WriteString(" {\n")

		for range 1 + g.rnd.intn(2) {
			out.WriteString("  ")

			g.weight = 0

			if g.rnd.chance(50) {
				g.declare(out, "LET", "i", snapshotInt, g.intExpr(1))
			} else {
				g.declare(out, "LET", "s", snapshotString, g.strExpr(1))
			}
		}

		out.WriteString("  RETURN " + body() + "\n}\n")
	}

	leave()

	g.funcs = append(g.funcs, fn)
}

// recovery covers the three recovery forms: a fallback for a failing call, a
// fallback for a failing group, and suppression. The value of each arrives
// from the handler.
func (g *snapshotQueryGenerator) recovery(out *strings.Builder) {
	if g.linear {
		g.declare(out, "LET", "i", snapshotInt, g.intExpr(2))

		return
	}

	name := ""

	switch g.rnd.intn(3) {
	case 0:
		name = g.declare(out, "LET", "i", snapshotInt, g.fail()+" ON ERROR RETURN "+g.intExpr(1))
	case 1:
		name = g.declare(out, "LET", "i", snapshotInt,
			"("+g.probe(g.intLeaf())+" + "+g.fail()+" + "+g.probe(g.intLeaf())+") ON ERROR RETURN "+g.intExpr(1))
	default:
		name = g.declare(out, "LET", "n", snapshotAny, g.fail()+"?")
	}

	g.joined[name] = true
}

// loop writes a statement loop whose body adds to outer variables.
func (g *snapshotQueryGenerator) loop(out *strings.Builder) {
	if g.linear {
		g.declare(out, "LET", "l", snapshotList, g.listLiteral(2))

		return
	}

	if g.rnd.chance(30) {
		g.bits = snapshotDigitBits
		counter := g.declare(out, "VAR", "w", snapshotInt, "0")

		out.WriteString("FOR WHILE " + counter + " < 3 {\n  " + counter + " += 1\n  " + g.probe(counter) + "\n}\n")

		return
	}

	item := g.name("x")
	source := g.source(1)
	itemBits := g.bits

	var targets, grown []string

	for _, v := range g.vars {
		if v.mutable && v.kind == snapshotInt && v.bits <= snapshotMaxBits {
			targets = append(targets, v.name)
		}
	}

	leave := g.enclose()

	out.WriteString("FOR " + item + " IN " + source + " {\n")
	g.vars = append(g.vars, snapshotVar{name: item, kind: snapshotInt, bits: itemBits})

	for range 1 + g.rnd.intn(3) {
		out.WriteString("  ")

		g.weight = 0

		switch {
		case len(targets) > 0 && g.rnd.chance(50):
			target := targets[g.rnd.intn(len(targets))]
			grown = append(grown, target)

			out.WriteString(target + " += " + g.addend(g.reduced(g.intExpr(1))) + "\n")
		case g.rnd.chance(50):
			out.WriteString(g.probe(g.intExpr(1)) + "\n")
		default:
			g.declare(out, "LET", "i", snapshotInt, g.intExpr(1))
		}
	}

	out.WriteString("}\n")
	leave()

	for _, name := range grown {
		g.rebind(name, snapshotInt, 0, snapshotGrownBits, false)
	}
}

// mutatingChain places a nested loop that rebinds a mutable variable to a
// value of another kind in the middle of one "+" chain. The operand
// (variable + 1) stands before and after the loop: it adds while the variable
// holds a number and concatenates while it holds a string, so the chain's
// result depends on the type the compiler assumes at each of the two places.
func (g *snapshotQueryGenerator) mutatingChain(out *strings.Builder) {
	target, ok := g.pick(func(v snapshotVar) bool { return v.mutable && v.weight <= snapshotMaxWeight })
	if !ok || g.linear {
		g.declare(out, "LET", "s", snapshotString, g.concatChain(2))

		return
	}

	item := g.name("x")
	value, kind := g.strLeaf(), snapshotString

	if target.kind == snapshotString {
		value, kind = g.intLeaf(), snapshotInt
	}

	valueBits := g.bits
	held := max(target.weight, g.weight)
	typed := "(" + target.name + " + 1)"

	chain := []string{g.strLeaf(), g.addend(target.name), g.addend(g.anyLeaf()), typed,
		"(FOR " + item + " IN [1, 2] { " + target.name + " = " + value + " RETURN " + item + " })[0]"}

	// The operands after the loop see the variable hold the other kind.
	for i := range g.vars {
		if g.vars[i].name == target.name {
			g.vars[i].kind = snapshotAny
		}
	}

	chain = append(chain, typed, g.addend(g.strLeaf()), target.name)

	if g.rnd.chance(50) {
		g.bits = valueBits
		chain = append(chain, g.addend(g.match(target.name, kind, 2, g.strExpr)), target.name)
	}

	g.weight += len(chain) * held
	g.declare(out, "LET", "s", snapshotString, strings.Join(chain, " + "))
	g.rebind(target.name, snapshotAny, held, 0, false)
}
