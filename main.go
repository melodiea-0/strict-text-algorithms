package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

var re = regexp.MustCompile(`\p{L}+(?:['’\-]\p{L}+)*`)

const BUFSIZE = 1024 * 256

func textSlicer(f *os.File, byteText chan<- []byte, bufSize int) error {
	defer close(byteText)
	var pref []byte
	for {
		buf := make([]byte, bufSize)
		n, err := f.Read(buf)
		if err != nil && err != io.EOF {
			return err
		}
		j := bytes.LastIndexAny(buf[:n], " \n\r\t")
		if j != -1 {
			result := make([]byte, 0, len(pref)+j)
			result = append(result, pref...)
			result = append(result, buf[:j]...)
			pref = bytes.Clone(buf[j:n])
			byteText <- result
		} else {
			pref = append(pref, buf[:n]...)
		}
		if err == io.EOF {
			if len(pref) > 0 {
				byteText <- pref
			}
			break
		}
	}
	return nil
}

func sumMaps(maps <-chan map[string]int, result chan map[string]int) {
	summary := make(map[string]int)
	for tmp := range maps {
		for key, value := range tmp {
			summary[key] += value
		}
	}
	result <- summary
}

func parseString(byteText <-chan []byte, maps chan<- map[string]int) {
	words := make(map[string]int)
	for byteLine := range byteText {
		line := string(byteLine)
		indexes := re.FindAllStringIndex(line, -1)
		for _, borders := range indexes {
			key := strings.ToLower(line[borders[0]:borders[1]])
			_, ok := words[key]
			if !ok {
				key = strings.Clone(key)
			}
			words[key] += 1
		}
	}
	maps <- words
}

func readFile(fileName string) (map[string]int, error) {
	f, err := os.Open(fileName)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cntWorkers := runtime.NumCPU()

	byteText := make(chan []byte, cntWorkers)
	maps := make(chan map[string]int)
	result := make(chan map[string]int)

	go textSlicer(f, byteText, BUFSIZE)
	go sumMaps(maps, result)

	var waitGroup sync.WaitGroup
	for range cntWorkers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			parseString(byteText, maps)
		}()
	}
	waitGroup.Wait()
	close(maps)
	words := <-result
	return words, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("need more argument")
		return
	}
	words, err := readFile(os.Args[1])
	if err != nil {
		fmt.Println(err)
		return
	}
	for key, value := range words {
		fmt.Println(key, value)
	}
}
