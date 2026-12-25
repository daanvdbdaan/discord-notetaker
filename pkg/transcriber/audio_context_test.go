package transcriber

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAudioContext(t *testing.T) {
	const second = 192000
	require.Equal(t, "640", audioContext(second))
	require.Equal(t, "792", audioContext(12*second))
	require.Equal(t, "0", audioContext(40*second), "long audio uses the whole window")
}
