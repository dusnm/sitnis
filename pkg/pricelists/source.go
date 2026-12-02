package pricelists

import (
	"strconv"
	"strings"
)

// datasetPrefix starts every price list dataset's slug on data.gov.rs; the
// rest names the chain.
const datasetPrefix = "cenovnici-proizvoda-prema-pravilniku-o-uslovima-sadrzaju-i-nacinu-objavljivanja-cenovnika-"

// SourceName names a price list source: its data.gov.rs dataset slug
// without the common prefix (the chain, e.g. "idea-marketi-doo"), with
// "-N" for the N-th CSV of a dataset after the first. A source's products
// are replaced whenever it is imported again.
func SourceName(slug string, index int) string {
	name := strings.TrimPrefix(slug, datasetPrefix)
	if index > 0 {
		name += "-" + strconv.Itoa(index)
	}

	return name
}
