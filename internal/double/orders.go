package double

func orders(steps, most int) (list [][]int, total int) {
	for blocks := 3; blocks <= steps*2; blocks++ {
		list, total = add(list, total, most, blocks, steps, steps, false)
	}
	return list, total
}

func pairOrders(first, second, most int) (list [][]int, total int) {
	for blocks := 3; blocks <= first+second; blocks++ {
		list, total = add(list, total, most, blocks, first, second, false)
		list, total = add(list, total, most, blocks, second, first, true)
	}
	return list, total
}

func add(list [][]int, total, most, blocks, first, second int, swap bool) ([][]int, int) {
	for _, a := range splits(first, (blocks+1)/2) {
		for _, b := range splits(second, blocks/2) {
			total++
			if len(list) == most {
				continue
			}
			order := weave(a, b)
			for i := range order {
				if swap {
					order[i] = 1 - order[i]
				}
			}
			list = append(list, order)
		}
	}
	return list, total
}

func splits(total, parts int) [][]int {
	if parts == 1 {
		return [][]int{{total}}
	}
	var all [][]int
	for size := 1; size <= total-parts+1; size++ {
		for _, rest := range splits(total-size, parts-1) {
			all = append(all, append([]int{size}, rest...))
		}
	}
	return all
}

func weave(first, second []int) []int {
	var order []int
	for i := range first {
		for range first[i] {
			order = append(order, 0)
		}
		if i < len(second) {
			for range second[i] {
				order = append(order, 1)
			}
		}
	}
	return order
}

func inTurn(steps int) []int {
	return weave([]int{steps}, []int{steps})
}
