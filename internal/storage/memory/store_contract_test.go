package memory

import (
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/storetest"
)

func TestStoreContract(t *testing.T) {
	storetest.Run(t, func(t testing.TB) storage.Store {
		t.Helper()
		return NewStoreWithClock((&stepClock{
			current: time.Date(2026, 5, 29, 10, 0, 0, 0, time.UTC),
		}).Now)
	})
}
