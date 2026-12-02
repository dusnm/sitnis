package pricelists

import "testing"

func TestSourceName(t *testing.T) {
	for _, c := range []struct {
		slug  string
		index int
		want  string
	}{
		{datasetPrefix + "lidl", 0, "lidl"},
		{datasetPrefix + "lidl", 1, "lidl-1"},
		{datasetPrefix + "idea-marketi-doo", 0, "idea-marketi-doo"},
		{"some-other-dataset", 2, "some-other-dataset-2"},
	} {
		if got := SourceName(c.slug, c.index); got != c.want {
			t.Errorf("SourceName(%q, %d) = %q, want %q", c.slug, c.index, got, c.want)
		}
	}
}
