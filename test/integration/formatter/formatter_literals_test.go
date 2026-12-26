package formatter_test

import (
	"testing"

	. "github.com/MontFerret/ferret/v2/test/spec/format"
)

func TestFormatterLiterals(t *testing.T) {
	RunSpecs(t, []Spec{
		S(`
LET    foo =      10
 return foo
`, `let foo = 10
return foo`+"\n\n"),

		S(`
LET    foo =      
10
 return foo
`, `let foo = 10
return foo`+"\n\n"),

		S(`
LET    foo        =      "bar"
 return foo
`, `let foo = "bar"
return foo`+"\n\n"),

		S(`
LET    foo        =    
     "bar"
 return foo
`, `let foo = "bar"
return foo`+"\n\n"),

		S(`
LET    foo        =      [     ]
 return foo
`, `let foo = []
return foo`+"\n\n"),

		S(`
LET    foo        =      [     
]
 return foo
`, `let foo = []
return foo`+"\n\n"),

		S(`
LET    foo        =     
       [     
]
 return foo
`, `let foo = []
return foo`+"\n\n"),

		S(`
LET    foo        =   {        }
 return foo
`, `let foo = {}
return foo`+"\n\n"),

		S(`
LET    foo        =   {        

}
 return foo
`, `let foo = {}
return foo`+"\n\n"),

		S(`
LET    foo        =   

      {        

}
 return foo
`, `let foo = {}
return foo`+"\n\n"),
	})
}

func TestFormatterReservedWordParams(t *testing.T) {
	RunSpecs(t, []Spec{
		S("RETURN   [@query,@FOR,  @func, @limit]", "return [@query, @FOR, @func, @limit]"),
	})
}
