package ical

import (
	"testing"

	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppendExtensionProperty(t *testing.T) {
	var xProp, ianaProp []model.ExtensionProperty

	params := paramList{
		{key: "VALUE", val: "URI"},
		{key: "FMTTYPE", val: "audio/basic"},
	}
	appendExtensionProperty(&xProp, &ianaProp, propXExtension, "X-ABC-MMSUBJ", []byte("http://example.org/a.au"), params)
	require.Len(t, xProp, 1)
	assert.Empty(t, ianaProp)
	assert.Equal(t, "X-ABC-MMSUBJ", xProp[0].Name)
	assert.Equal(t, "http://example.org/a.au", xProp[0].Value)
	assert.Equal(t, map[string]string{"VALUE": "URI", "FMTTYPE": "audio/basic"}, xProp[0].Params)

	// Mutating the source params must not affect the stored copy.
	params[0].val = "TEXT"
	assert.Equal(t, "URI", xProp[0].Params["VALUE"])

	appendExtensionProperty(&xProp, &ianaProp, propIANAExtension, "DRESSCODE", []byte("CASUAL"), nil)
	require.Len(t, ianaProp, 1)
	assert.Equal(t, "DRESSCODE", ianaProp[0].Name)
	assert.Equal(t, "CASUAL", ianaProp[0].Value)
	assert.Nil(t, ianaProp[0].Params)

	appendExtensionProperty(&xProp, &ianaProp, propXExtension, "X-FOO", []byte("one"), nil)
	appendExtensionProperty(&xProp, &ianaProp, propXExtension, "X-FOO", []byte("two"), nil)
	require.Len(t, xProp, 3)
	assert.Equal(t, "one", xProp[1].Value)
	assert.Equal(t, "two", xProp[2].Value)
}

func TestResetParamsBoundsReuse(t *testing.T) {
	p := parser{params: make(paramList, 0, 4)}
	p.addParam("LANGUAGE", "en")
	p.resetParams()
	require.Empty(t, p.params)
	assert.Equal(t, 4, cap(p.params), "reuse the small backing slice")

	for i := range maxReusableParams + 2 {
		p.addParam("X-"+string(rune('A'+i)), "val")
	}
	require.Greater(t, cap(p.params), maxReusableParams)
	require.NotNil(t, p.paramSeen)
	p.resetParams()
	require.Empty(t, p.params)
	assert.Zero(t, cap(p.params), "discard oversized backing slice")
	assert.Nil(t, p.paramSeen, "discard overflow duplicate-check map")
}
