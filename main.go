package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"unicode/utf8"
)

const chunkSize = 256 * 1024

func isRussianLetter(r rune) bool {
	return (r >= 'А' && r <= 'я') || r == 'Ё' || r == 'ё'
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// isHyphen: U+002D, U+2010, U+2011.
func isHyphen(r rune) bool {
	return r == '-' || r == '‐' || r == '‑'
}

// isApostrophe: U+0027, U+0060, U+2019, U+2018, U+02BC, U+00B4.
func isApostrophe(r rune) bool {
	switch r {
	case '\'', '`', '’', '‘', 'ʼ', '´':
		return true
	}
	return false
}

// isCombiningMark: ударение, краткая, диерезис.
func isCombiningMark(r rune) bool {
	return r == '\u0301' || r == '\u0306' || r == '\u0308'
}

// isEdgeSymbol — дефисы и апострофы, которые срезаются по краям слова.
func isEdgeSymbol(r rune) bool {
	return isHyphen(r) || isApostrophe(r)
}

// extractRussianWords возвращает слова из text, разделённые одним пробелом.
// Слово — непрерывная последовательность русских букв, цифр, дефисов,
// апострофов и комбинирующих знаков, содержащая хотя бы одну русскую букву.
// Всё остальное служит разделителем. Дефисы и апострофы по краям слова
// срезаются, пробелов в начале и в конце результата нет.
func extractRussianWords(text []byte) []byte {
	out := make([]byte, 0, len(text))

	wordStart := 0       // позиция в out, где начинается текущее слово
	hasLetter := false   // есть ли в слове русская буква
	afterLetter := false // предыдущий символ — русская буква

	flushWord := func() {
		if hasLetter {
			word := bytes.TrimFunc(out[wordStart:], isEdgeSymbol)
			out = append(out[:wordStart], word...)
			out = append(out, ' ')
		} else {
			out = out[:wordStart]
		}
		wordStart = len(out)
		hasLetter = false
		afterLetter = false
	}

	for i := 0; i < len(text); {
		r, size := utf8.DecodeRune(text[i:])
		if r == utf8.RuneError && size <= 1 {
			flushWord()
			i++
			continue
		}

		switch {
		case isRussianLetter(r):
			out = append(out, text[i:i+size]...)
			hasLetter = true
			afterLetter = true
		case isCombiningMark(r):
			if afterLetter {
				out = append(out, text[i:i+size]...)
			}
		case isDigit(r), isHyphen(r), isApostrophe(r):
			out = append(out, text[i:i+size]...)
			afterLetter = false
		default:
			flushWord()
		}
		i += size
	}
	flushWord()

	if n := len(out); n > 0 {
		out = out[:n-1] // завершающий пробел
	}
	return out
}

// readChunks читает r кусками и отправляет их в chunks. Каждый кусок
// заканчивается на границе пробельного символа, поэтому слова не рвутся.
// По завершении закрывает chunks.
func readChunks(r io.Reader, chunks chan<- []byte, bufSize int) error {
	defer close(chunks)

	buf := make([]byte, bufSize)
	var tail []byte // недочитанный конец предыдущего чтения

	for {
		n, err := r.Read(buf)
		if err != nil && err != io.EOF {
			return err
		}

		if cut := bytes.LastIndexAny(buf[:n], " \n\r\t"); cut != -1 {
			chunk := make([]byte, 0, len(tail)+cut)
			chunk = append(chunk, tail...)
			chunk = append(chunk, buf[:cut]...)
			tail = append(tail[:0], buf[cut:n]...)
			chunks <- chunk
		} else {
			tail = append(tail, buf[:n]...)
		}

		if err == io.EOF {
			if len(tail) > 0 {
				chunks <- tail
			}
			return nil
		}
	}
}

// countChunks считает слова во всех кусках из chunks.
func countChunks(chunks <-chan []byte) map[string]int {
	counts := make(map[string]int)
	for chunk := range chunks {
		text := bytes.ToLower(extractRussianWords(chunk))
		for _, word := range bytes.Fields(text) {
			counts[string(word)]++
		}
	}
	return counts
}

// CountWords возвращает частоты русских слов (в нижнем регистре) из r.
func CountWords(r io.Reader) (map[string]int, error) {
	workers := runtime.NumCPU()

	chunks := make(chan []byte, workers)
	partials := make(chan map[string]int)
	readErr := make(chan error, 1)

	go func() { readErr <- readChunks(r, chunks, chunkSize) }()

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			partials <- countChunks(chunks)
		}()
	}
	go func() {
		wg.Wait()
		close(partials)
	}()

	total := make(map[string]int)
	for partial := range partials {
		for word, n := range partial {
			total[word] += n
		}
	}

	if err := <-readErr; err != nil {
		return nil, err
	}
	return total, nil
}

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

	counts, err := CountWords(f)
	if err != nil {
		fmt.Println(err)
		return
	}
	for word, n := range counts {
		fmt.Println(word, n)
	}
}
