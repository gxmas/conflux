// Command app prints lib's greeting. It builds only against a lib
// checkout that go.work names, as written by the profile's consumes.
package main

import (
	"fmt"

	"example.com/lib"
)

func main() { fmt.Println(lib.Greeting()) }
