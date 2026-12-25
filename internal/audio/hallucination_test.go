package audio

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHallucination(t *testing.T) {
	for _, s := range []string{"(C) TV GELDERLAND 2021", "TV GELDERLAND 2021", "Ondertitels ingediend door de Amara.org gemeenschap", "Ondertiteling door TV Nederland"} {
		require.True(t, isHallucination(s), s)
	}
	for _, s := range []string{"Open Excel en maak een spreadsheet", "Ondertitel dit filmpje voor mij", "Ik kijk tv Gelderland soms", "Bedankt"} {
		require.False(t, isHallucination(s), s)
	}
}
