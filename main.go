package main

import (
	"fmt"
	"os"

	"strict-text-algorithms/wordcount"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: wordcount <file>")
		return
	}

	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Println(err)
		return
	}
	defer f.Close()

	counts, err := wordcount.CountWords(f)
	if err != nil {
		fmt.Println(err)
		return
	}
	for word, n := range counts {
		fmt.Println(word, n)
	}
}
