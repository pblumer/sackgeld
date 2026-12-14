package integration

import (
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

func idsNew() ids.UUID { return ids.New() }

func ids0() ids.UUID { return ids.New() }

func errNotFound() error { return db.ErrNotFound }
