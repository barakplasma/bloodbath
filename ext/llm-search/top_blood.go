//go:build blood && cgo

package llmsearch

/*
#cgo noescape vecrank
#cgo nocallback vecrank
#cgo LDFLAGS: ${SRCDIR}/blood/rank/libvecrank.a -lm
#include "blood/rank/vecrank.h"

// One C call, so the trap is read on the thread that ran it.
static int64_t vecrank(const float *rows, size_t rows_len, const float *q, size_t q_len, const uint8_t *skip,
		size_t skip_len, uint32_t *ids, float *scores, size_t n) {
	uint64_t kept = vecrank_top(rows, rows_len, q, q_len, skip, skip_len, ids, n, scores, n);
	int64_t trap = blood_last_trap_code();
	return trap ? -trap : (int64_t)kept;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// topRows is top.go's, in Blood (blood/rank/rank.blood).
func topRows(rows, q []float32, skip []byte, n int) ([]uint32, []float32) {
	if len(q) == 0 || n <= 0 {
		return nil, nil
	}
	ids, scores := make([]uint32, n), make([]float32, n)
	kept := C.vecrank((*C.float)(unsafe.SliceData(rows)), C.size_t(len(rows)), (*C.float)(unsafe.SliceData(q)), C.size_t(len(q)),
		(*C.uint8_t)(unsafe.SliceData(skip)), C.size_t(len(skip)), (*C.uint32_t)(unsafe.SliceData(ids)),
		(*C.float)(unsafe.SliceData(scores)), C.size_t(n))
	if kept < 0 {
		panic(fmt.Sprintf("llm-search: Blood trap %d in vecrank_top", -kept))
	}
	return ids[:kept], scores[:kept]
}
