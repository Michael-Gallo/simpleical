package ical

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPutParserCapsRetainedBuffers(t *testing.T) {
	p := getParser(strings.NewReader(""))
	p.buf = make([]byte, maxPooledBufBytes+1024)
	p.unfoldBuf = make([]byte, maxPooledBufBytes+1024)
	p.begins = make([]componentBegin, maxReusableBegins+4)
	p.lastTZID = "America/New_York"

	putParser(p)

	assert.Len(t, p.buf, initialBufSize)
	assert.Equal(t, initialBufSize, cap(p.buf))
	assert.Nil(t, p.unfoldBuf)
	assert.Nil(t, p.begins)
	assert.Empty(t, p.lastTZID)
}

func TestNextLogicalLineGrowsForLongPhysicalLine(t *testing.T) {
	longLine := "DESCRIPTION:" + strings.Repeat("a", initialBufSize*2+123) + "\r\nNEXT:ok\r\n"
	p := getParser(strings.NewReader(longLine))
	defer putParser(p)

	line1, ok := p.nextLogicalLine()
	require.True(t, ok)
	assert.Len(t, line1, len("DESCRIPTION:")+initialBufSize*2+123)
	assert.Equal(t, 1, p.line)

	line2, ok := p.nextLogicalLine()
	require.True(t, ok)
	assert.Equal(t, "NEXT:ok", string(line2))
	assert.Equal(t, 2, p.line)

	_, ok = p.nextLogicalLine()
	assert.False(t, ok)
}

// overwritingReader returns at most chunk bytes per Read and first replaces the
// bytes of the previous Read that are still unread in p with newlines. The parser
// searched those before asking for more, so if it searches any of them again it finds
// a false line end.
type overwritingReader struct {
	p     *parser
	data  []byte
	chunk int
	last  int // bytes returned by the previous Read
}

func (r *overwritingReader) Read(b []byte) (int, error) {
	for i := max(r.p.pos, r.p.end-r.last); i < r.p.end; i++ {
		r.p.buf[i] = '\n'
	}
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(b[:min(len(b), r.chunk)], r.data)
	r.data = r.data[n:]
	r.last = n
	return n, nil
}

// Every byte is searched for a newline once however the reader splits the input,
// so the work grows in line with the input and not with its square.
func TestNextPhysicalLineSearchesEachByteOnce(t *testing.T) {
	lengths := []int{10, initialBufSize - 1, initialBufSize, 5*initialBufSize + 3, 7, initialBufSize + 1}
	var input []byte
	for i, length := range lengths {
		input = append(input, bytes.Repeat([]byte{'a'}, length)...)
		if i < len(lengths)-1 { // the last line has no line ending
			input = append(input, '\n')
		}
	}
	for _, chunk := range []int{1, 7, 1000, len(input)} {
		t.Run(fmt.Sprintf("chunk %d", chunk), func(t *testing.T) {
			p := getParser(nil)
			defer putParser(p)
			p.r = &overwritingReader{p: p, data: input, chunk: chunk}
			for i, length := range lengths {
				line, ok := p.nextPhysicalLine()
				require.True(t, ok)
				require.Len(t, line, length, "line %d", i+1)
			}
			_, ok := p.nextPhysicalLine()
			assert.False(t, ok)
		})
	}
}

// A line over the size limit ends the input with bufio.ErrTooLong, also when most of
// it was searched before the limit was reached.
func TestNextPhysicalLineTooLong(t *testing.T) {
	p := getParser(io.MultiReader(strings.NewReader("ok\n"), strings.NewReader(strings.Repeat("a", maxPhysicalLineBytes+1))))
	defer putParser(p)

	line, ok := p.nextPhysicalLine()
	require.True(t, ok)
	assert.Equal(t, "ok", string(line))

	_, ok = p.nextPhysicalLine()
	assert.False(t, ok)
	assert.ErrorIs(t, p.readErr, bufio.ErrTooLong)
}
