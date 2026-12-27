//go:build !(blood && cgo)

package llmsearch

// topRows is the n rows of a row-major matrix, as wide as q, with the highest dot product with q: their numbers and
// scores, best first, the earlier row first when equal. skip is empty, or has a nonzero byte for each row to leave
// out. blood/rank/rank.blood is the same in Blood, for builds with -tags blood.
func topRows(rows, q []float32, skip []byte, n int) ([]uint32, []float32) {
	if len(q) == 0 || n <= 0 {
		return nil, nil
	}
	ids, scores := make([]uint32, 0, n), make([]float32, 0, n)
	for r := range len(rows) / len(q) {
		if len(skip) > 0 && skip[r] != 0 {
			continue
		}
		v := rows[r*len(q):][:len(q)]
		var dot float32
		for j, x := range q {
			dot += v[j] * x
		}
		if dot != dot { // NaN
			continue
		}
		at := len(ids)
		if at < n {
			ids, scores = append(ids, 0), append(scores, 0)
		} else if at--; dot <= scores[at] {
			continue
		}
		for ; at > 0 && dot > scores[at-1]; at-- {
			ids[at], scores[at] = ids[at-1], scores[at-1]
		}
		ids[at], scores[at] = uint32(r), dot
	}
	return ids, scores
}
