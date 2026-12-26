package double

func orders(steps, most int) (list [][]int, total int) {
	for blocks := 3; blocks <= steps*2; blocks++ {
		for _, first := range splits(steps, (blocks+1)/2) {
			for _, second := range splits(steps, blocks/2) {
				total++
				if len(list) < most {
					list = append(list, weave(first, second))
				}
			}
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
