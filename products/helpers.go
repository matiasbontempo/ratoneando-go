package products

import "sort"

func Sort(productsList []Schema) []Schema {
	sortedProducts := make([]Schema, len(productsList))
	copy(sortedProducts, productsList)

	// The products that only mention the query go after the ones people are looking for.
	// Without a unit there is no unit price, only the full price in its place: those can't be compared, so
	// they go last.
	sort.SliceStable(sortedProducts, func(i, j int) bool {
		if sortedProducts[i].Related != sortedProducts[j].Related {
			return !sortedProducts[i].Related
		}
		iHasUnit, jHasUnit := sortedProducts[i].Unit != "", sortedProducts[j].Unit != ""
		if iHasUnit != jHasUnit {
			return iHasUnit
		}
		return sortedProducts[i].UnitPrice < sortedProducts[j].UnitPrice
	})

	return sortedProducts
}
