package partner

import "fmt"

type (
	closer struct {
		name    string
		body    []byte
		calls   int
		trace   *string
		release func() error
	}

	state struct {
		live  [3]bool
		calls [3]int
	}

	observation struct {
		before, after, repeat                             state
		order, repeatedOrder                              string
		invalidDuringC, reentryOK, invalidAfter, repeatOK bool
		isA, isB                                          bool
		typed                                             string
	}

	expectation struct {
		order string
		isB   bool
		typed string
	}
)

func (c *closer) Close() error {
	*c.trace += c.name
	c.calls++
	c.body = nil

	return c.release()
}

func (o observation) differences(want expectation) (issues []string) {
	if o.before != (state{live: [3]bool{true, true, true}}) {
		issues = append(issues, "before")
	}

	for i, n := range o.after.calls {
		if n != 1 {
			issues = append(issues, fmt.Sprintf("attempts-%c", 'A'+i))
		}

		if o.after.live[i] {
			issues = append(issues, fmt.Sprintf("still-live-%c", 'A'+i))
		}
	}

	if !o.invalidDuringC || !o.reentryOK || !o.invalidAfter {
		issues = append(issues, "reentry/root")
	}

	if !o.repeatOK || o.after != o.repeat || o.order != o.repeatedOrder {
		issues = append(issues, "repeat")
	}

	if o.order != want.order {
		issues = append(issues, "release-order")
	}

	if !o.isA {
		issues = append(issues, "A-identity")
	}

	if o.isB != want.isB {
		issues = append(issues, "B-identity")
	}

	if o.typed != want.typed {
		issues = append(issues, "typed-panic")
	}

	return issues
}
