package blackboard

import (
	"strconv"
	"sync/atomic"
)

var nextTestSource atomic.Uint64

func openTestSource[F any](b *Blackboard) Source[F] {
	source, err := b.Open[F](strconv.FormatUint(nextTestSource.Add(1), 10))
	if err != nil {
		panic(err)
	}

	return source
}
