package main

func componentOrders(names []string) [][]string {
	var result [][]string
	for _, shift := range []int{0, 5, 10, 15} {
		order := make([]string, len(names))
		reverse := make([]string, len(names))
		for i := range names {
			order[i] = names[(i+shift)%len(names)]
		}
		for i := range names {
			reverse[len(names)-1-i] = order[i]
		}
		result = append(result, order, reverse)
	}
	return result
}

// Every treatment occupies every position once in each direction.
func balancedOrders(names []string) [][]string {
	var orders [][]string
	for _, reverse := range []bool{false, true} {
		for shift := range names {
			order := make([]string, len(names))
			for j := range names {
				k := (j + shift) % len(names)
				if reverse {
					k = len(names) - 1 - k
				}
				order[j] = names[k]
			}
			orders = append(orders, order)
		}
	}
	return orders
}
