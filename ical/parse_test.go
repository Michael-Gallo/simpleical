package ical

import (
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
