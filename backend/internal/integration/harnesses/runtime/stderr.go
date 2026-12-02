package runtime

import (
	"bufio"
	"io"
	"log"
	"strings"
)

// DrainStderr consumes every byte, including the remainder of an oversized
// line. Only a bounded prefix of each line is sent to the diagnostic sink.
func DrainStderr(reader io.Reader, maxLine int, line func(string)) {
	input := bufio.NewReaderSize(reader, 8192)
	var prefix []byte
	for {
		fragment, continued, err := input.ReadLine()
		if err != nil {
			if len(prefix) > 0 {
				line(string(prefix))
			}
			return
		}
		keep := min(len(fragment), maxLine-len(prefix))
		prefix = append(prefix, fragment[:keep]...)
		if !continued {
			line(string(prefix))
			prefix = prefix[:0]
		}
	}
}

func CaptureStderr(reader io.Reader, name, logID string, maxLine, limit int) string {
	var captured strings.Builder
	DrainStderr(reader, maxLine, func(line string) {
		log.Printf("%s[%s] stderr: %s", name, logID, line)
		remaining := limit - captured.Len()
		captured.WriteString(line[:min(len(line), remaining)])
		if captured.Len() < limit {
			captured.WriteByte('\n')
		}
	})
	return captured.String()
}
