// Command example demonstrates both ways to consume idgen: ranging over a
// push-style Sequence, and pulling one ID at a time from a Generator.
package main

import (
	"fmt"
	"log"

	"github.com/sundayezeilo/go-id-generator/idgen"
)

func main() {
	seq, err := idgen.Sequence(idgen.WithStart(0), idgen.WithEnd(10), idgen.WithStep(2))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print("push style (for id := range seq): ")
	for id := range seq {
		fmt.Printf("%d ", id)
	}
	fmt.Println()

	gen, err := idgen.New(idgen.WithEnd(3))
	if err != nil {
		log.Fatal(err)
	}
	defer gen.Close()

	fmt.Print("pull style (gen.NextID()):        ")
	for {
		id, err := gen.NextID()
		if err != nil {
			fmt.Printf("(%v)\n", err)
			break
		}
		fmt.Printf("%d ", id)
	}
}
