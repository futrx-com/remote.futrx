package antigravity

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"io"
	"log"
	"os/exec"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// streamPrintRun executes one agy print-mode process, forwarding stdout to the
// chat as raw text deltas. Chunked reads (not line scanning) keep blank lines
// intact so markdown paragraphs survive, and text streams as it arrives. The
// combined output tail is returned for error reporting.
func streamPrintRun(
	ctx context.Context,
	cmd *exec.Cmd,
	req harness.RunRequest,
	emit func(harness.Event),
) (string, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("spawn agy: %w", err)
	}

	var tail tailBuffer
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		harnessruntime.DrainStderr(stderr, 1<<20, func(line string) {
			log.Printf("agy[%s] stderr: %s", req.ConversationID, line)
			tail.append(line + "\n")
		})
	}()

	var decoder UTF8StreamDecoder
	reader := bufio.NewReader(stdout)
	chunk := make([]byte, 4096)
	for {
		n, readErr := reader.Read(chunk)
		if n > 0 {
			text := decoder.Decode(chunk[:n])
			if len(text) > 0 {
				tail.append(text)
				emit(harness.Event{
					T:              time.Now().UnixMilli(),
					Type:           harness.EventAssistantTextDelta,
					Provider:       harness.ProviderAntigravity,
					ConversationID: req.ConversationID,
					ItemKind:       harness.ItemMessage,
					Text:           text,
				})
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) && ctx.Err() == nil {
				log.Printf("agy[%s] stdout: %v", req.ConversationID, readErr)
			}
			break
		}
	}
	if remaining := decoder.Flush(); len(remaining) > 0 {
		tail.append(remaining)
		emit(harness.Event{
			T:              time.Now().UnixMilli(),
			Type:           harness.EventAssistantTextDelta,
			Provider:       harness.ProviderAntigravity,
			ConversationID: req.ConversationID,
			ItemKind:       harness.ItemMessage,
			Text:           remaining,
		})
	}

	err = cmd.Wait()
	<-stderrDone
	return tail.String(), err
}

// tailBuffer keeps the last few KB of process output for error messages.
// Appended to from both the stdout loop and the stderr goroutine.
type tailBuffer struct {
	mu   sync.Mutex
	data []byte
}

const tailBufferLimit = 4096

func (b *tailBuffer) append(s string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, s...)
	if len(b.data) > tailBufferLimit {
		b.data = b.data[len(b.data)-tailBufferLimit:]
	}
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}
